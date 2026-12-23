package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/db"
	"github.com/Owlah2025/alshimy/backend/internal/edgecache"
	transactionalemail "github.com/Owlah2025/alshimy/backend/internal/email"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
	"github.com/Owlah2025/alshimy/backend/internal/queue"
	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	checkOnly := flag.Bool("check-config", false, "check the settings, name what is wrong, and stop")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		if *checkOnly {
			// The error names settings and never their values.
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		bootstrapLogger := logging.New(os.Stderr, "alshimy-worker", "unknown", logging.LevelFromString("info"))
		exitWorker(bootstrapLogger, "config_load", logging.ErrorClassOf(err))
		return
	}
	logger := logging.New(os.Stdout, "alshimy-worker", string(cfg.Environment()), logging.LevelFromString(cfg.LogLevel()))
	if cfg.ServiceRole() != config.RoleWorker {
		exitWorker(logger, "service_role_validation", "invalid_service_role")
		return
	}
	if *checkOnly {
		fmt.Println("configuration ok")
		return
	}
	logger.WorkerLifecycle(logging.WorkerStarting)
	queue.SuppressRedisInternalLogs()

	pool, err := db.Connect(ctx, cfg.DatabaseURL().Expose())
	if err != nil {
		exitWorker(logger, "database_connect", logging.ErrorClassOf(err))
		return
	}
	defer pool.Close()
	// The baseline schema is the only supported version. A worker against any
	// other schema would claim work it cannot record, so it refuses to start.
	{
		startupCtx, cancel := context.WithTimeout(ctx, cfg.ReadinessTimeout())
		err := db.CheckSchemaAtLeast(startupCtx, pool, db.APIRequiredSchemaVersion)
		cancel()
		if err != nil {
			exitWorker(logger, "schema_check", logging.ErrorClassOf(err))
			return
		}
	}
	// The baseline carries the automatic enhancement recovery state.
	autoRecoveryStateAvailable := true

	storageClient, err := storage.New(ctx, storage.Options{
		Endpoint:        cfg.S3Endpoint(),
		PresignEndpoint: cfg.S3PresignEndpoint(),
		AccessKey:       cfg.S3AccessKey().Expose(),
		SecretKey:       cfg.S3SecretKey().Expose(),
		Bucket:          cfg.S3Bucket(),
		Region:          cfg.S3Region(),
		UsePathStyle:    cfg.S3UsePathStyle(),
		PublicBucket:    cfg.S3PublicBucket(),
		PublicBaseURL:   cfg.PublicMediaBaseURL(),
	})
	if err != nil {
		exitWorker(logger, "storage_connect", logging.ErrorClassOf(err))
		return
	}
	startupCtx, cancelStartup := context.WithTimeout(ctx, cfg.ReadinessTimeout())
	if err := storageClient.CheckBucket(startupCtx); err != nil {
		cancelStartup()
		exitWorker(logger, "storage_check", logging.ErrorClassOf(err))
		return
	}

	redisConnection, err := queue.NewConnection(cfg.Redis())
	if err != nil {
		exitWorker(logger, "redis_config", logging.ErrorClassOf(err))
		return
	}
	queueClient := redisConnection.NewClient()
	defer queueClient.Close()
	redisHealth := redisConnection.NewHealthClient()
	defer redisHealth.Close()
	if err := redisHealth.Ping(startupCtx); err != nil {
		cancelStartup()
		exitWorker(logger, "redis_check", logging.ErrorClassOf(err))
		return
	}
	cancelStartup()

	writer, err := outbox.NewWriter(cfg.Admission().ProtectedPayloadKeyVersion(), []byte(cfg.Admission().ProtectedPayloadKey().Expose()))
	if err != nil {
		exitWorker(logger, "outbox_build", logging.ErrorClassOf(err))
		return
	}
	configuredScanner, err := media.NewConfiguredScanner(string(cfg.MediaScannerMode()), string(cfg.Environment()))
	if err != nil {
		exitWorker(logger, "scanner_build", logging.ErrorClassOf(err))
		return
	}
	scanner, err := media.NewScannerAdapter(configuredScanner)
	if err != nil {
		exitWorker(logger, "scanner_adapter_build", logging.ErrorClassOf(err))
		return
	}
	processor, err := media.NewFFmpegProcessor(storageClient, cfg.FFmpegBinaryPath(), cfg.FFprobeBinaryPath(), cfg.MediaProcessingTimeout())
	if err != nil {
		exitWorker(logger, "media_processor_build", logging.ErrorClassOf(err))
		return
	}
	worker, err := media.NewWorker(media.WorkerOptions{
		DB: pool, Scanner: scanner, Process: processor, Outbox: writer,
		// Validated audio, PDFs and covers are copied to the public bucket,
		// and audio durations read with ffprobe (spec 002).
		Publisher: storageClient, AudioProber: processor,
		ProcessingTimeout:    cfg.MediaProcessingTimeout(),
		TranscodeConcurrency: cfg.MediaTranscodeConcurrency(),
		ObserveTranscode: func(observation media.TranscodeObservation) {
			logger.WorkerTranscode(logging.WorkerTranscodeEvent{
				Phase: string(observation.Phase), OperationID: observation.OperationID,
				Active: observation.Active, Limit: observation.Limit, Outcome: observation.Outcome,
			})
		},
		AutoRecoveryStateAvailable:     autoRecoveryStateAvailable,
		AutoEnhancementRecoveryEnabled: cfg.MediaAutoEnhancementRecoveryEnabled(),
		ObserveAutoRecovery: func(observation media.AutoRecoveryObservation) {
			logger.MediaAutoRecovery(logging.MediaAutoRecoveryEvent{
				Phase: string(observation.Phase), AssetVersionID: observation.AssetVersionID,
				IntentID: observation.IntentID, OperationID: observation.OperationID,
				AttemptNumber: observation.AttemptNumber, ConsecutiveFailures: observation.Failures,
				FailureCategory:      observation.FailureCategory,
				NextAttemptInSeconds: int(observation.NextAttemptIn / time.Second),
			})
		},
	})
	if err != nil {
		exitWorker(logger, "media_worker_build", logging.ErrorClassOf(err))
		return
	}
	logger.WorkerConfiguration(logging.WorkerConfigurationEvent{
		MediaTranscodeConcurrency: cfg.MediaTranscodeConcurrency(),
	})
	dispatcher, err := media.NewDispatcher(pool, queueClient, cfg.MediaProcessingTimeout())
	if err != nil {
		exitWorker(logger, "media_dispatcher_build", logging.ErrorClassOf(err))
		return
	}

	emailDispatcher, err := buildTransactionalEmailDispatcher(transactionalEmailDependencies{
		pool: pool, config: cfg, outbox: writer, observer: logger,
	})
	if err != nil {
		exitWorker(logger, "email_dispatcher_build", logging.ErrorClassOf(err))
		return
	}

	mux := asynq.NewServeMux()
	if err := worker.Register(mux); err != nil {
		exitWorker(logger, "worker_registration", logging.ErrorClassOf(err))
		return
	}
	contentService, liveService, err := buildYouTubeServices(pool, cfg.YouTube())
	if err != nil {
		exitWorker(logger, "content_service_build", logging.ErrorClassOf(err))
		return
	}
	retiredFiles, err := buildRetiredFileStore(cfg, storageClient)
	if err != nil {
		exitWorker(logger, "edge_cache_build", logging.ErrorClassOf(err))
		return
	}
	server := redisConnection.NewServer(queue.ServerOptions{
		Logger: workerQueueLogger{logger: logger},
		ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, task *asynq.Task, err error) {
			taskID, _ := asynq.GetTaskID(ctx)
			retryCount, _ := asynq.GetRetryCount(ctx)
			maxRetry, _ := asynq.GetMaxRetry(ctx)
			logger.WorkerFailed(logging.WorkerFailureEvent{
				Operation: "job_process", ErrorClass: logging.ErrorClassOf(err), JobType: task.Type(),
				TaskID: taskID, RetryCount: retryCount, MaxRetry: maxRetry,
			})
		}),
		HealthCheckFunc: func(err error) {
			if err != nil {
				logger.WorkerFailed(logging.WorkerFailureEvent{
					Operation: "redis_health", ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: -1,
				})
			}
		},
	})
	if err := server.Start(mux); err != nil {
		exitWorker(logger, "worker_start", logging.ErrorClassOf(err))
		return
	}
	logger.WorkerLifecycle(logging.WorkerReady)
	uploadService, err := media.NewService(media.ServiceOptions{DB: pool, Store: storageClient, Outbox: writer, Scanner: scanner,
		UploadURLExpiry: cfg.UploadURLExpiry(), MaxUploadBytes: cfg.MaxUploadSizeBytes(), OperatingMode: media.OperatingMode(cfg.MediaOperatingMode()), AutoRecoveryStateAvailable: autoRecoveryStateAvailable})
	if err != nil {
		exitWorker(logger, "multipart_verifier_build", logging.ErrorClassOf(err))
		return
	}
	mediaCopyDone := make(chan struct{})
	go func() {
		defer close(mediaCopyDone)
		runMediaCopies(ctx, uploadService, logger)
	}()
	verificationDone := make(chan struct{})
	go func() { defer close(verificationDone); runMultipartVerification(ctx, uploadService, logger) }()

	thumbnailCleanupDone := make(chan struct{})
	go func() { defer close(thumbnailCleanupDone); runThumbnailCleanup(ctx, pool, storageClient, logger) }()
	contentPurgeDone := make(chan struct{})
	go func() { defer close(contentPurgeDone); runContentPurge(ctx, contentService, retiredFiles, logger) }()
	youTubeFailures := newYouTubeFailures(logger)
	youTubeSyncDone := make(chan struct{})
	go func() { defer close(youTubeSyncDone); runYouTubeSync(ctx, contentService, youTubeFailures) }()
	youTubeVideosDone := make(chan struct{})
	go func() { defer close(youTubeVideosDone); runYouTubeVideos(ctx, contentService, youTubeFailures) }()
	youTubeLiveDone := make(chan struct{})
	go func() { defer close(youTubeLiveDone); runYouTubeLive(ctx, liveService, youTubeFailures, logger) }()
	dispatcherDone := make(chan struct{})
	go func() {
		defer close(dispatcherDone)
		runMediaDispatcher(ctx, dispatcher, logger)
	}()
	mediaRecoveryDone := make(chan struct{})
	go func() {
		defer close(mediaRecoveryDone)
		runMediaRecovery(ctx, worker, logger)
	}()
	multipartCleanupDone := make(chan struct{})
	go func() {
		defer close(multipartCleanupDone)
		runMultipartCleanup(ctx, pool, storageClient, logger)
	}()
	// Sibling of the stale-media recovery loop above, and started ONLY when the
	// flag and the schema both permit it. When it is not started nothing about
	// automatic recovery runs: no candidate query, no scheduler write, no outbox
	// intent.
	autoRecoveryDone := make(chan struct{})
	go func() {
		defer close(autoRecoveryDone)
		if worker.AutoEnhancementRecoveryEnabled() {
			runMediaAutoEnhancementRecovery(ctx, worker, logger)
		}
	}()
	emailDispatcherDone := make(chan struct{})
	go func() {
		defer close(emailDispatcherDone)
		if emailDispatcher != nil {
			runEmailDispatcher(ctx, emailDispatcher, logger)
		}
	}()

	<-ctx.Done()
	logger.WorkerLifecycle(logging.WorkerDraining)
	server.Shutdown()
	<-dispatcherDone
	<-mediaRecoveryDone
	<-multipartCleanupDone
	<-verificationDone
	<-mediaCopyDone
	<-autoRecoveryDone
	<-emailDispatcherDone
	<-thumbnailCleanupDone
	<-contentPurgeDone
	<-youTubeSyncDone
	<-youTubeVideosDone
	<-youTubeLiveDone
	logger.WorkerLifecycle(logging.WorkerStopped)
}

type transactionalEmailDependencies struct {
	pool     *pgxpool.Pool
	config   *config.Config
	outbox   *outbox.Writer
	observer transactionalemail.Observer
}

func buildTransactionalEmailDispatcher(dependencies transactionalEmailDependencies) (*transactionalemail.Dispatcher, error) {
	if !dependencies.config.Email().Enabled() {
		return nil, nil
	}
	repository, err := transactionalemail.NewRepository(dependencies.pool)
	if err != nil {
		return nil, err
	}
	renderer, err := transactionalemail.NewRenderer(transactionalemail.RendererOptions{
		PublicOrigin: dependencies.config.PublicOrigin(), FromAddress: dependencies.config.Email().FromAddress(),
		FromName: dependencies.config.Email().FromName(), ReplyTo: dependencies.config.Email().ReplyTo(),
	})
	if err != nil {
		return nil, err
	}
	sender, err := transactionalEmailSender(dependencies.config.Email())
	if err != nil {
		return nil, err
	}
	return transactionalemail.NewDispatcher(transactionalemail.DispatcherOptions{
		Repository: repository, Outbox: dependencies.outbox, Renderer: renderer, Sender: sender,
		Observer: dependencies.observer, LeaseDuration: dependencies.config.Email().Timeout() + time.Minute,
	})
}

func transactionalEmailSender(settings config.EmailSettings) (transactionalemail.Sender, error) {
	switch settings.Provider() {
	case config.EmailProviderFake:
		return transactionalemail.NewFakeSender(), nil
	case config.EmailProviderMailpit:
		return transactionalemail.NewMailpitSender(transactionalemail.MailpitOptions{Address: settings.SMTPAddress(), Timeout: settings.Timeout()})
	case config.EmailProviderResend:
		return transactionalemail.NewResendSender(transactionalemail.ResendOptions{APIKey: settings.APIKey(), Timeout: settings.Timeout()})
	default:
		return nil, errors.New("unsupported transactional email provider")
	}
}

func runEmailDispatcher(ctx context.Context, dispatcher *transactionalemail.Dispatcher, logger *logging.Logger) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := dispatcher.DispatchPending(ctx, 25); err != nil && !errors.Is(err, context.Canceled) {
			logger.WorkerFailed(logging.WorkerFailureEvent{
				Operation: "transactional_email_dispatch", ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: -1,
			})
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func exitWorker(logger *logging.Logger, operation, errorClass string) {
	logger.WorkerFailed(logging.WorkerFailureEvent{
		Operation: operation, ErrorClass: errorClass, RetryCount: -1, MaxRetry: -1,
	})
	os.Exit(1)
}

type workerQueueLogger struct{ logger *logging.Logger }

func (l workerQueueLogger) Debug(...interface{}) {}
func (l workerQueueLogger) Info(...interface{})  {}
func (l workerQueueLogger) Warn(...interface{}) {
	l.failed("queue_runtime_warning")
}
func (l workerQueueLogger) Error(...interface{}) {
	l.failed("queue_runtime_error")
}
func (l workerQueueLogger) Fatal(...interface{}) {
	l.failed("queue_runtime_fatal")
	os.Exit(1)
}
func (l workerQueueLogger) failed(classification string) {
	l.logger.WorkerFailed(logging.WorkerFailureEvent{
		Operation: "queue_runtime", ErrorClass: classification, RetryCount: -1, MaxRetry: -1,
	})
}

func runMediaDispatcher(ctx context.Context, dispatcher *media.Dispatcher, logger *logging.Logger) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := dispatcher.DispatchPending(ctx, 50); err != nil {
			logger.WorkerFailed(logging.WorkerFailureEvent{
				Operation: "media_outbox_dispatch", ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: -1,
			})
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// runMediaAutoEnhancementRecovery is the 3C-C reconciler: a worker-local sibling
// of runMediaRecovery, on the same interval and batch size, because the work it
// does is the same shape — a bounded scan of durable database state that
// converges whether one worker runs it or several do.
//
// It is never the source of correctness. Every decision it makes is a
// compare-and-set against state 0045 owns, so a second reconciler on another
// worker produces one intent rather than two, and a reconciler that dies mid-pass
// loses nothing.
func runMediaAutoEnhancementRecovery(ctx context.Context, worker *media.Worker, logger *logging.Logger) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if _, err := worker.ScheduleAutoEnhancementRecovery(ctx, 25); err != nil && !errors.Is(err, context.Canceled) {
			logger.WorkerFailed(logging.WorkerFailureEvent{
				Operation: "media_auto_enhancement_recovery", ErrorClass: logging.ErrorClassOf(err),
				RetryCount: -1, MaxRetry: -1,
			})
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func runMultipartCleanup(ctx context.Context, pool *pgxpool.Pool, store media.ObjectStore, logger *logging.Logger) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		if _, err := media.CleanupAbandonedMultipartUploads(ctx, pool, store, 100); err != nil && !errors.Is(err, context.Canceled) {
			logger.WorkerFailed(logging.WorkerFailureEvent{
				Operation: "multipart_abandonment_cleanup", ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: -1,
			})
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// buildRetiredFileStore is where the purge deletes files: the storage alone in
// development, and with Cloudflare in front, its stored copies too (spec 009).
func buildRetiredFileStore(cfg *config.Config, files edgecache.Files) (media.RetiredFileStore, error) {
	if cfg.EdgePurge().Mode() == config.EdgePurgeNone {
		return files, nil
	}
	edge, err := edgecache.NewCloudflare(cfg.EdgePurge(), cfg.PublicOrigin())
	if err != nil {
		return nil, err
	}
	return edgecache.NewStore(files, edge), nil
}

// runContentPurge removes content deleted more than 30 days ago, with its files
// (spec 002, FR-009): at start and then hourly. Like the reconcilers above it is
// a bounded scan of durable state, so several workers, or a worker that dies
// half-way, change nothing about the result.
func runContentPurge(ctx context.Context, service *content.Service, store media.RetiredFileStore, logger *logging.Logger) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if _, err := service.Purge(ctx, store); err != nil && !errors.Is(err, context.Canceled) {
			logger.WorkerFailed(logging.WorkerFailureEvent{Operation: "content_purge", ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: -1})
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func runMediaCopies(ctx context.Context, service *media.Service, logger *logging.Logger) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		if _, err := service.RunCopyJobs(ctx, 5); err != nil && !errors.Is(err, context.Canceled) {
			logger.WorkerFailed(logging.WorkerFailureEvent{Operation: "media_copy", ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: media.MaxCopyAttempts})
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func runMultipartVerification(ctx context.Context, service *media.Service, logger *logging.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		_, err := service.VerifyPendingMultipartUpload(ctx)
		if err != nil && !errors.Is(err, context.Canceled) {
			logger.WorkerFailed(logging.WorkerFailureEvent{Operation: "multipart_verification", ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: 3})
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func runMediaRecovery(ctx context.Context, worker *media.Worker, logger *logging.Logger) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if _, err := worker.RecoverStale(ctx, 25); err != nil && !errors.Is(err, context.Canceled) {
			logger.WorkerFailed(logging.WorkerFailureEvent{
				Operation: "media_stale_work_recovery", ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: -1,
			})
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
