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
	"github.com/Owlah2025/alshimy/backend/internal/dashboard"
	"github.com/Owlah2025/alshimy/backend/internal/db"
	"github.com/Owlah2025/alshimy/backend/internal/edgecache"
	transactionalemail "github.com/Owlah2025/alshimy/backend/internal/email"
	"github.com/Owlah2025/alshimy/backend/internal/exams"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
	"github.com/Owlah2025/alshimy/backend/internal/queue"
	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

// reachableWithin is less than what the container's health check waits.
const reachableWithin = 5 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	checkOnly := flag.Bool("check-config", false, "check the settings, name what is wrong, and stop")
	checkReachable := flag.Bool("check-reachable", false, "ask whether PostgreSQL and Redis can be reached, and stop")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		if *checkOnly || *checkReachable {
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
	// The container's health check runs beside a worker at work: nothing below
	// this line is for it.
	if *checkReachable {
		if operation, err := reachable(ctx, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %s\n", operation, logging.ErrorClassOf(err))
			os.Exit(1)
		}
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
	processor.ObserveSteps(func(step media.FilmStep) {
		logger.FilmStep(logging.FilmStepEvent{FilmID: step.AssetVersionID, Step: step.Name, Took: step.Took, Failure: step.Failure()})
	})
	retiredFiles, err := buildRetiredFileStore(cfg, storageClient)
	if err != nil {
		exitWorker(logger, "edge_cache_build", logging.ErrorClassOf(err))
		return
	}
	worker, err := media.NewWorker(media.WorkerOptions{
		DB: pool, Scanner: scanner, Process: processor, Outbox: writer,
		// Validated audio, PDFs and covers are copied to the public bucket,
		// and audio durations read with ffprobe (spec 002). Recorded answers get
		// their two private files in the same step (spec 006).
		Publisher: storageClient, AudioProber: processor, Voices: processor,
		ProcessingTimeout:    cfg.MediaProcessingTimeout(),
		TranscodeConcurrency: cfg.MediaTranscodeConcurrency(),
		ObserveTranscode: func(observation media.TranscodeObservation) {
			logger.WorkerTranscode(logging.WorkerTranscodeEvent{
				Phase: string(observation.Phase), OperationID: observation.OperationID,
				Active: observation.Active, Limit: observation.Limit, Outcome: observation.Outcome,
			})
		},
		Room:    media.RoomFor(cfg.MediaFreeDiskBytes()),
		Folders: retiredFiles,
		CleanupFailed: func(err error) {
			logger.WorkerFailed(logging.WorkerFailureEvent{
				Operation: "film_cleanup", ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: -1,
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

	bot, err := buildBot(cfg)
	if err != nil {
		exitWorker(logger, "telegram_bot_build", logging.ErrorClassOf(err))
		return
	}
	courier, err := buildCourier(pool, cfg, bot, storageClient)
	if err != nil {
		exitWorker(logger, "answer_courier_build", logging.ErrorClassOf(err))
		return
	}

	notices, err := buildNotices(pool, bot, cfg.PublicOrigin())
	if err != nil {
		exitWorker(logger, "exam_notices_build", logging.ErrorClassOf(err))
		return
	}

	mux := asynq.NewServeMux()
	if err := worker.Register(mux); err != nil {
		exitWorker(logger, "worker_registration", logging.ErrorClassOf(err))
		return
	}
	examService, err := exams.NewService(pool)
	if err != nil {
		exitWorker(logger, "exams_build", logging.ErrorClassOf(err))
		return
	}
	contentService, liveService, err := buildYouTubeServices(pool, cfg.YouTube())
	if err != nil {
		exitWorker(logger, "content_service_build", logging.ErrorClassOf(err))
		return
	}
	// Before either queue is served, so that it is never a film at work.
	if err := media.RemoveLeftovers(); err != nil {
		exitWorker(logger, "scratch_cleanup", logging.ErrorClassOf(err))
		return
	}
	serverOptions := queue.ServerOptions{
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
	}
	server := redisConnection.NewServer(serverOptions)
	if err := server.Start(mux); err != nil {
		exitWorker(logger, "worker_start", logging.ErrorClassOf(err))
		return
	}
	filmServer := redisConnection.NewVideoServer(serverOptions, cfg.MediaTranscodeConcurrency())
	if err := filmServer.Start(mux); err != nil {
		exitWorker(logger, "film_worker_start", logging.ErrorClassOf(err))
		return
	}
	logger.WorkerLifecycle(logging.WorkerReady)
	uploadService, err := media.NewService(media.ServiceOptions{DB: pool, Store: storageClient, Outbox: writer, Scanner: scanner,
		UploadURLExpiry: cfg.UploadURLExpiry(), MaxUploadBytes: cfg.MaxUploadSizeBytes(), OperatingMode: media.OperatingMode(cfg.MediaOperatingMode())})
	if err != nil {
		exitWorker(logger, "multipart_verifier_build", logging.ErrorClassOf(err))
		return
	}
	verificationDone := make(chan struct{})
	go func() {
		defer close(verificationDone)
		runUploadChecks(ctx, "multipart_verification", uploadService.VerifyPendingMultipartUpload, logger)
	}()
	// Reading a film takes minutes. Films are checked beside the other files, so
	// that a sound file never waits for one (spec 005).
	filmCheckDone := make(chan struct{})
	go func() {
		defer close(filmCheckDone)
		runUploadChecks(ctx, "film_verification", uploadService.VerifyPendingFilm, logger)
	}()

	accountsDone := make(chan struct{})
	go func() { defer close(accountsDone); runEvery(ctx, time.Hour, logger, accountJobs(pool)) }()
	// Alone, because a student waits for the result: nothing slow goes before it.
	examsDone := make(chan struct{})
	go func() { defer close(examsDone); runEvery(ctx, examsTurn, logger, examJobs(examService)) }()
	contentPurgeDone := make(chan struct{})
	go func() {
		defer close(contentPurgeDone)
		runEvery(ctx, time.Hour, logger, []job{
			{"content_purge", func(ctx context.Context) error {
				_, err := contentService.Purge(ctx, retiredFiles)
				return err
			}},
			{"film_cleanup", worker.RemoveEarlierTries},
			{"question_purge", func(ctx context.Context) error { return questions.Purge(ctx, pool, time.Now()) }},
			{"storage_size", func(ctx context.Context) error { return dashboard.MeasureStorage(ctx, pool, storageClient) }},
		})
	}()
	lostFilmsDone := make(chan struct{})
	go func() {
		defer close(lostFilmsDone)
		runEvery(ctx, 5*time.Minute, logger, []job{{"lost_film_job", func(ctx context.Context) error {
			_, err := worker.ReissueLostFilm(ctx)
			return err
		}}})
	}()
	ownVideosDone := make(chan struct{})
	go func() {
		defer close(ownVideosDone)
		runEvery(ctx, 5*time.Second, logger, []job{{"own_video", contentService.MoveReadyFilms}})
	}()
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
	emailDispatcherDone := make(chan struct{})
	go func() {
		defer close(emailDispatcherDone)
		if emailDispatcher != nil {
			runEmailDispatcher(ctx, emailDispatcher, logger)
		}
	}()
	botDone := make(chan struct{})
	go func() {
		defer close(botDone)
		lookAfterBot(ctx, pool, bot, cfg.PublicOrigin(), logger)
	}()
	answersDone := make(chan struct{})
	go func() {
		defer close(answersDone)
		if courier != nil {
			runEvery(ctx, answersTurn, logger, answerJobs(courier))
		}
	}()
	noticesDone := make(chan struct{})
	go func() { defer close(noticesDone); runEvery(ctx, examsTurn, logger, noticeJobs(notices)) }()
	// Beside the purge, which may take long: an answer that was taken back is gone
	// from the storage and from Cloudflare within five minutes (spec 006, SC-010).
	publicAnswersDone := make(chan struct{})
	go func() {
		defer close(publicAnswersDone)
		runEvery(ctx, time.Minute, logger, []job{{"public_answer_cleanup", func(ctx context.Context) error {
			_, err := questions.DeletePublicCopies(ctx, pool, retiredFiles, time.Now())
			return err
		}}})
	}()

	<-ctx.Done()
	logger.WorkerLifecycle(logging.WorkerDraining)
	// No next film, then the end of the one at work: it needs the time that is
	// left to take away what it wrote.
	filmServer.Stop()
	worker.EndFilms()
	filmServer.Shutdown()
	server.Shutdown()
	<-dispatcherDone
	<-lostFilmsDone
	<-ownVideosDone
	<-mediaRecoveryDone
	<-multipartCleanupDone
	<-verificationDone
	<-filmCheckDone
	<-emailDispatcherDone
	<-botDone
	<-answersDone
	<-noticesDone
	<-accountsDone
	<-examsDone
	<-publicAnswersDone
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
	renderer, sender, err := buildEmail(dependencies.config)
	if err != nil {
		return nil, err
	}
	return transactionalemail.NewDispatcher(transactionalemail.DispatcherOptions{
		Repository: repository, Outbox: dependencies.outbox, Renderer: renderer, Sender: sender,
		Observer: dependencies.observer, LeaseDuration: dependencies.config.Email().Timeout() + time.Minute,
	})
}

// buildEmail is what every email of the site needs: its shell and its way out.
func buildEmail(cfg *config.Config) (*transactionalemail.Renderer, transactionalemail.Sender, error) {
	settings := cfg.Email()
	renderer, err := transactionalemail.NewRenderer(transactionalemail.RendererOptions{
		PublicOrigin: cfg.PublicOrigin(), FromAddress: settings.FromAddress(), FromName: settings.FromName(), ReplyTo: settings.ReplyTo(),
	})
	if err != nil {
		return nil, nil, err
	}
	sender, err := transactionalEmailSender(settings)
	return renderer, sender, err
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

// reachable asks PostgreSQL and Redis for an answer and changes nothing. It names
// the one that gave none.
func reachable(ctx context.Context, cfg *config.Config) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, reachableWithin)
	defer cancel()
	pool, err := db.Connect(ctx, cfg.DatabaseURL().Expose())
	if err != nil {
		return "database_connect", err
	}
	pool.Close()
	connection, err := queue.NewConnection(cfg.Redis())
	if err != nil {
		return "redis_config", err
	}
	client := connection.NewHealthClient()
	defer client.Close()
	return "redis_check", client.Ping(ctx)
}

type job struct {
	operation string
	run       func(context.Context) error
}

// runEvery does the jobs one after the other, at once and then again and again.
// Each is a bounded scan of durable state, like the reconcilers above, so
// several workers, or a worker that dies half-way, change nothing about the
// result. One that fails does not hold up the next.
func runEvery(ctx context.Context, pause time.Duration, logger *logging.Logger, jobs []job) {
	ticker := time.NewTicker(pause)
	defer ticker.Stop()
	for {
		for _, job := range jobs {
			if err := job.run(ctx); err != nil && !errors.Is(err, context.Canceled) {
				logger.WorkerFailed(logging.WorkerFailureEvent{Operation: job.operation, ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: -1})
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func runUploadChecks(ctx context.Context, operation string, check func(context.Context) (bool, error), logger *logging.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		_, err := check(ctx)
		if err != nil && !errors.Is(err, context.Canceled) {
			logger.WorkerFailed(logging.WorkerFailureEvent{Operation: operation, ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: 3})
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
