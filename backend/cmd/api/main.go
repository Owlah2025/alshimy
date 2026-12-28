package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/dashboard"
	"github.com/Owlah2025/alshimy/backend/internal/db"
	"github.com/Owlah2025/alshimy/backend/internal/exams"
	"github.com/Owlah2025/alshimy/backend/internal/health"
	"github.com/Owlah2025/alshimy/backend/internal/httpapi"
	"github.com/Owlah2025/alshimy/backend/internal/humancheck"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/listening"
	"github.com/Owlah2025/alshimy/backend/internal/live"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
	"github.com/Owlah2025/alshimy/backend/internal/publicsite"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
	"github.com/Owlah2025/alshimy/backend/internal/queue"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
	"github.com/Owlah2025/alshimy/backend/internal/schedule"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
	"github.com/Owlah2025/alshimy/backend/internal/storage"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func main() {
	ctx := context.Background()
	checkOnly := flag.Bool("check-config", false, "check the settings, name what is wrong, and stop")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("loading config: %v", err)
	}
	if cfg.ServiceRole() != config.RoleAPI {
		log.Fatalf("SERVICE_ROLE=%s cannot run the API process; expected %s", cfg.ServiceRole(), config.RoleAPI)
	}
	if *checkOnly {
		fmt.Println("configuration ok")
		return
	}
	if cfg.Environment() != config.EnvDevelopment {
		gin.SetMode(gin.ReleaseMode)
	}

	logger := logging.New(os.Stdout, "alshimy-api", string(cfg.Environment()), logging.LevelFromString(cfg.LogLevel()))

	pool, err := db.Connect(ctx, cfg.DatabaseURL().Expose())
	if err != nil {
		log.Fatalf("connecting to database: %v", err)
	}
	defer pool.Close()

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
		log.Fatalf("connecting to storage: %v", err)
	}

	redisConnection, err := queue.NewConnection(cfg.Redis())
	if err != nil {
		log.Fatalf("configuring Redis: %v", err)
	}
	queueClient := redisConnection.NewClient()
	defer queueClient.Close()

	redisHealth := redisConnection.NewHealthClient()
	defer redisHealth.Close()

	var sessionRepository *identity.SessionRepository
	pf, err := buildProductionFoundations(cfg, pool, redisConnection, storageClient)
	if err != nil {
		log.Fatalf("building production router foundations: %v", err)
	}
	defer pf.Close()

	routerOptions := pf.Options
	sessionRepository = pf.SessionRepository

	mediaFoundation, err := buildMediaFoundation(ctx, cfg, pool, storageClient)
	if err != nil {
		log.Fatalf("building media foundation: %v", err)
	}
	youTubeBudget, err := youtube.NewBudget(pool)
	if err != nil {
		log.Fatalf("building the YouTube budget: %v", err)
	}
	youTubeClient, err := youtube.New(youtube.Options{
		APIKey: cfg.YouTube().APIKey(), BaseURL: cfg.YouTube().APIBaseURL(), Meter: youTubeBudget,
	})
	if err != nil {
		log.Fatalf("building the YouTube client: %v", err)
	}
	contentService, err := content.NewService(content.Options{
		DB: pool, PublicURL: storageClient.PublicURL, YouTube: youTubeClient, SyncInterval: cfg.YouTube().SyncInterval(),
	})
	if err != nil {
		log.Fatalf("building content service: %v", err)
	}
	limiterRedis := redisConnection.NewRedisClient()
	defer limiterRedis.Close()
	limiter, err := ratelimit.New(
		ratelimit.NewRedisStore(limiterRedis),
		[]byte(cfg.Admission().LimiterHMACKey().Expose()),
		cfg.Admission().RateLimitTimeout(),
	)
	if err != nil {
		log.Fatalf("building the limiter of search and YouTube: %v", err)
	}
	contentFoundation, err := httpapi.NewContentFoundation(contentService, limiter)
	if err != nil {
		log.Fatalf("building content foundation: %v", err)
	}
	settingsService, err := settings.NewService(pool)
	if err != nil {
		log.Fatalf("building settings service: %v", err)
	}
	settingsFoundation, err := httpapi.NewSettingsFoundation(settingsService, cfg.Email().ReplyTo())
	if err != nil {
		log.Fatalf("building settings foundation: %v", err)
	}
	scheduleService, err := schedule.NewService(pool)
	if err != nil {
		log.Fatalf("building schedule service: %v", err)
	}
	scheduleFoundation, err := httpapi.NewScheduleFoundation(scheduleService)
	if err != nil {
		log.Fatalf("building schedule foundation: %v", err)
	}
	publicStore, err := publicsite.NewStore(pool, storageClient.PublicURL)
	if err != nil {
		log.Fatalf("building public store: %v", err)
	}
	liveService, err := live.NewService(live.Options{DB: pool, YouTube: youTubeClient, CheckInterval: cfg.YouTube().LiveCheckInterval()})
	if err != nil {
		log.Fatalf("building live service: %v", err)
	}
	promos, err := live.NewPromos(pool, contentService)
	if err != nil {
		log.Fatalf("building the announcements: %v", err)
	}
	liveFoundation, err := httpapi.NewLiveFoundation(liveService, promos)
	if err != nil {
		log.Fatalf("building live foundation: %v", err)
	}
	publicFoundation, err := httpapi.NewPublicFoundation(publicStore, scheduleService, settingsService, liveService, promos, limiter)
	if err != nil {
		log.Fatalf("building public foundation: %v", err)
	}
	dashboardService, err := dashboard.NewService(dashboard.Options{
		DB: pool, Films: contentService, Live: liveService, Promos: promos, Site: publicStore,
		EmailsOn: cfg.Email().Enabled(), EmailDailyLimit: cfg.Questions().EmailDailyLimit(),
	})
	if err != nil {
		log.Fatalf("building the dashboard: %v", err)
	}
	dashboardFoundation, err := httpapi.NewDashboardFoundation(dashboardService)
	if err != nil {
		log.Fatalf("building dashboard foundation: %v", err)
	}
	examService, err := exams.NewService(pool)
	if err != nil {
		log.Fatalf("building the exams: %v", err)
	}
	examFoundation, err := httpapi.NewExamFoundation(examService)
	if err != nil {
		log.Fatalf("building exam foundation: %v", err)
	}
	studentRedis := redisConnection.NewRedisClient()
	defer studentRedis.Close()
	studentFoundation, err := buildStudentFoundation(cfg, pool, studentRedis, storageClient.PublicURL, examService)
	if err != nil {
		log.Fatalf("building student foundation: %v", err)
	}
	routerOptions = append(routerOptions,
		httpapi.WithStudentFoundation(studentFoundation),
		httpapi.WithExamFoundation(examFoundation),
		httpapi.WithDashboardFoundation(dashboardFoundation),
		httpapi.WithMediaFoundation(mediaFoundation),
		httpapi.WithContentFoundation(contentFoundation),
		httpapi.WithSettingsFoundation(settingsFoundation),
		httpapi.WithScheduleFoundation(scheduleFoundation),
		httpapi.WithLiveFoundation(liveFoundation),
		httpapi.WithPublicFoundation(publicFoundation),
	)

	var authenticator auth.Authenticator
	if cfg.AuthFakeMode() {
		authenticator = auth.NewFakeAuthenticator()
	} else {
		if sessionRepository == nil {
			log.Fatal("SESSION_CSRF_KEY is required when AUTH_FAKE_MODE=false")
		}
		authenticator, err = auth.NewSessionAuthenticator(sessionRepository)
		if err != nil {
			log.Fatalf("building session authenticator: %v", err)
		}
	}
	reporter := health.New(cfg.ReadinessTimeout(),
		health.Check{
			Name:     "postgres",
			Required: true,
			Probe:    func(ctx context.Context) error { return db.Ping(ctx, pool) },
		},
		health.Check{
			Name:     "schema",
			Required: true,
			Probe: func(ctx context.Context) error {
				return db.CheckSchemaAtLeast(ctx, pool, requiredSchemaVersion(cfg))
			},
		},
		health.Check{
			Name: "redis",
			// Required by role, not by a generic flag: this becomes false for
			// the API once command admission is durable in PostgreSQL alone.
			Required: cfg.ServiceRole().RequiresRedis(),
			Probe:    redisHealth.Ping,
		},
	)

	// Authorization reads Account and credential state from PostgreSQL on every
	// protected request rather than trusting anything carried in the session.
	principals := identity.NewDBPrincipalResolver(pool)

	router, err := httpapi.NewRouter(
		cfg,
		logger,
		reporter,
		authenticator,
		principals,
		routerOptions...,
	)
	if err != nil {
		log.Fatalf("building router: %v", err)
	}

	server := &http.Server{
		Addr:         ":" + cfg.Port(),
		Handler:      router,
		ReadTimeout:  cfg.HTTPReadTimeout(),
		WriteTimeout: cfg.HTTPWriteTimeout(),
		IdleTimeout:  cfg.HTTPIdleTimeout(),
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("alshimy API listening on :%s (env=%s, role=%s, email=%v, fake_auth=%v)",
			cfg.Port(), cfg.Environment(), cfg.ServiceRole(),
			cfg.Email().Enabled(), cfg.AuthFakeMode())
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	// Readiness opens only once configuration, dependencies, and routing are
	// all constructed. Before this the process answers liveness but takes no
	// traffic.
	reporter.MarkStarted()

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		log.Fatalf("server error: %v", err)
	case sig := <-shutdown:
		log.Printf("received %s, draining", sig)
	}

	// Fail readiness first so the load balancer stops sending new requests,
	// then finish what is already in flight. Liveness stays healthy throughout
	// — a draining process should be removed from the pool, not killed.
	reporter.MarkDraining()

	drainCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout())
	defer cancel()

	if err := server.Shutdown(drainCtx); err != nil {
		log.Printf("graceful shutdown did not complete: %v", err)
	}
	log.Println("alshimy API stopped")
}

// buildHumanCheck composes the one check that stands before every form that
// anyone can send.
func buildHumanCheck(
	cfg *config.Config,
	redisConnection *queue.Connection,
) (*httpapi.HumanCheck, *redis.Client, error) {
	checker, err := humancheck.New(cfg.HumanCheck(), cfg.PublicOrigin())
	if err != nil {
		return nil, nil, fmt.Errorf("building human check: %w", err)
	}
	redisClient := redisConnection.NewRedisClient()
	limiter, err := ratelimit.New(
		ratelimit.NewRedisStore(redisClient),
		[]byte(cfg.Admission().LimiterHMACKey().Expose()),
		cfg.Admission().RateLimitTimeout(),
	)
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, err
	}
	check, err := httpapi.NewHumanCheck(httpapi.HumanCheckOptions{
		Checker: checker, SiteKey: cfg.HumanCheck().SiteKey(), Limiter: limiter,
	})
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, err
	}
	return check, redisClient, nil
}

func buildSessionFoundation(
	cfg *config.Config,
	pool *pgxpool.Pool,
	redisConnection *queue.Connection,
	humanCheck *httpapi.HumanCheck,
) (*httpapi.SessionFoundation, *identity.SessionRepository, *redis.Client, error) {
	loginAdmission := cfg.LoginAdmission()
	passwordGate, err := identity.NewPasswordVerificationGate(identity.PasswordVerificationGateOptions{
		Concurrency: loginAdmission.VerificationConcurrency(),
		Queue:       loginAdmission.VerificationQueue(),
		QueueWait:   loginAdmission.VerificationQueueWait(),
	})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("building password verification gate: %w", err)
	}
	repository, err := identity.NewSessionRepository(identity.SessionRepositoryOptions{
		Pool: pool, Settings: cfg.Sessions(),
		CSRFKey: []byte(cfg.Sessions().CSRFKey().Expose()), Now: time.Now,
		PasswordVerificationGate: passwordGate,
	})
	if err != nil {
		return nil, nil, nil, err
	}

	admission := cfg.Admission()
	redisClient := redisConnection.NewRedisClient()
	limiter, err := ratelimit.New(
		ratelimit.NewRedisStore(redisClient),
		[]byte(admission.LimiterHMACKey().Expose()),
		admission.RateLimitTimeout(),
	)
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}

	compromisedSource, err := buildCompromisedPasswordSource(cfg)
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}

	endpointPolicies := sessionPolicies(cfg.Environment())
	for endpoint, policy := range map[string]ratelimit.Policy{
		"session-resolution":    ratelimit.SessionReadPolicy("session-resolution"),
		"admin-ping":            ratelimit.SessionPolicy("admin-ping"),
		"session-confirmations": ratelimit.SessionConfirmationPolicy(),
		"session-renewals":      ratelimit.SessionPolicy("session-renewals"),
		"session-logout":        ratelimit.SessionPolicy("session-logout"),
		"password-changes":      ratelimit.SessionPolicy("password-changes"),
		"session-list":          ratelimit.SessionReadPolicy("session-list"),
		"session-end-all":       ratelimit.SessionPolicy("session-end-all"),
	} {
		endpointPolicies[endpoint] = policy
	}
	foundation, err := httpapi.NewSessionFoundation(httpapi.SessionFoundationOptions{
		PublicOrigin:        cfg.PublicOrigin(),
		CookieSigningKey:    []byte(admission.AnonymousCookieSigningKey().Expose()),
		AnonymousCSRFKey:    []byte(admission.AnonymousCSRFKey().Expose()),
		AnonymousSessionTTL: admission.AnonymousSessionTTL(),
		Repository:          repository,
		Compromised:         compromisedSource,
		HumanCheck:          humanCheck,
		Limiter:             limiter,
		EndpointPolicies:    endpointPolicies,
		LoginRequestTimeout: loginAdmission.RequestTimeout(),
	})
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}
	return foundation, repository, redisClient, nil
}

// buildStudentFoundation composes everything under /me, with a limiter of its own
// (spec 007, research R18).
func buildStudentFoundation(cfg *config.Config, pool *pgxpool.Pool, redisClient *redis.Client, publicURL func(key string) string, examService *exams.Service) (*httpapi.StudentFoundation, error) {
	limiter, err := ratelimit.New(
		ratelimit.NewRedisStore(redisClient),
		[]byte(cfg.Admission().LimiterHMACKey().Expose()),
		cfg.Admission().RateLimitTimeout(),
	)
	if err != nil {
		return nil, err
	}
	codes, err := buildEmailCodes(cfg, pool)
	if err != nil {
		return nil, err
	}
	students, err := identity.NewStudents(pool, codes)
	if err != nil {
		return nil, err
	}
	progress, err := listening.NewStore(pool, publicURL)
	if err != nil {
		return nil, err
	}
	return httpapi.NewStudentFoundation(httpapi.StudentFoundationOptions{Students: students, Listening: progress, Exams: examService, Limiter: limiter,
		Fresh: cfg.Sessions().GeneralRecentAuthWindow()})
}

func sessionPolicies(environment config.Environment) map[string]ratelimit.Policy {
	if environment == config.EnvDevelopment {
		return map[string]ratelimit.Policy{
			"session-bootstrap": ratelimit.DevelopmentAnonymousBootstrapPolicy(),
			"sessions":          ratelimit.DevelopmentLoginPolicy(),
		}
	}
	return map[string]ratelimit.Policy{
		"session-bootstrap": ratelimit.ProductionAnonymousBootstrapPolicy(),
		"sessions":          ratelimit.ProductionLoginPolicy(),
	}
}

// requiredSchemaVersion is the migration floor this build's routes read: the
// content admin and site settings need 0002_content.
func requiredSchemaVersion(cfg *config.Config) int64 {
	return db.APIRequiredSchemaVersion
}

func buildMediaFoundation(
	ctx context.Context,
	cfg *config.Config,
	pool *pgxpool.Pool,
	storageClient *storage.Client,
) (*httpapi.MediaFoundation, error) {
	admission := cfg.Admission()
	writer, err := outbox.NewWriter(
		admission.ProtectedPayloadKeyVersion(),
		[]byte(admission.ProtectedPayloadKey().Expose()),
	)
	if err != nil {
		return nil, fmt.Errorf("building media outbox writer: %w", err)
	}
	configuredScanner, err := media.NewConfiguredScanner(string(cfg.MediaScannerMode()), string(cfg.Environment()))
	if err != nil {
		return nil, err
	}
	scanner, err := media.NewScannerAdapter(configuredScanner)
	if err != nil {
		return nil, err
	}
	service, err := media.NewService(media.ServiceOptions{
		DB: pool, Store: storageClient, Outbox: writer, Scanner: scanner,
		UploadURLExpiry: cfg.UploadURLExpiry(), MaxUploadBytes: cfg.MaxUploadSizeBytes(),
		OperatingMode: media.OperatingMode(cfg.MediaOperatingMode()),
	})
	if err != nil {
		return nil, err
	}
	return httpapi.NewMediaFoundation(httpapi.MediaFoundationOptions{Service: service, PublicURL: storageClient.PublicURL})
}

func buildAdmissionFoundation(
	cfg *config.Config,
	pool *pgxpool.Pool,
	redisConnection *queue.Connection,
	sessions *identity.SessionRepository,
	humanCheck *httpapi.HumanCheck,
) (*httpapi.AdmissionFoundation, *httpapi.RecoveryFoundation, *redis.Client, error) {
	admission := cfg.Admission()
	// The code signs in the Student whose Account it makes, so public Student
	// registration cannot be composed without the session authority.
	// Failing here is the point: a deployment that accepts registrations it
	// cannot complete would strand every new Student at the code screen.
	if sessions == nil {
		return nil, nil, nil, errors.New(
			"STUDENT_REGISTRATION_ENABLED=true requires the session foundation (set SESSION_CSRF_KEY)")
	}
	compromisedSource, err := buildCompromisedPasswordSource(cfg)
	if err != nil {
		return nil, nil, nil, err
	}

	redisClient := redisConnection.NewRedisClient()
	limiter, err := ratelimit.New(
		ratelimit.NewRedisStore(redisClient),
		[]byte(admission.LimiterHMACKey().Expose()),
		admission.RateLimitTimeout(),
	)
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}

	endpoints := []string{
		"student-registrations",
		"email-verification-codes",
		"email-verification-code-resends",
		"password-reset-requests",
		"password-reset-codes",
	}
	endpointPolicies := make(map[string]ratelimit.Policy, len(endpoints)+2)
	for _, endpoint := range endpoints {
		endpointPolicies[endpoint] = ratelimit.AdmissionPolicy(endpoint)
	}
	// Completion gets its own stricter policy rather than the generic
	// admission one: it is the only anonymous route that reaches Argon2id.
	endpointPolicies["password-resets"] = ratelimit.PasswordResetCompletionPolicy()
	endpointPolicies["session-bootstrap"] = sessionPolicies(cfg.Environment())["session-bootstrap"]

	codes, err := buildEmailCodes(cfg, pool)
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}
	service, err := identity.NewAdmissionService(identity.AdmissionServiceOptions{
		Codes: codes, Compromised: compromisedSource, Sessions: sessions,
	})
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}
	recovery, err := identity.NewRecoveryService(identity.RecoveryServiceOptions{
		Codes: codes, Compromised: compromisedSource, ResetTTL: admission.PasswordResetTokenTTL(),
	})
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}

	foundation, err := httpapi.NewAdmissionFoundation(httpapi.AdmissionFoundationOptions{
		PublicOrigin:        cfg.PublicOrigin(),
		CookieSigningKey:    []byte(admission.AnonymousCookieSigningKey().Expose()),
		CSRFKey:             []byte(admission.AnonymousCSRFKey().Expose()),
		AnonymousSessionTTL: admission.AnonymousSessionTTL(),
		Service:             service,
		HumanCheck:          humanCheck,
		Limiter:             limiter,
		EndpointPolicies:    endpointPolicies,
	})
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}
	recoveryFoundation, err := httpapi.NewRecoveryFoundation(httpapi.RecoveryFoundationOptions{
		Admission: foundation, Recovery: recovery,
	})
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}
	return foundation, recoveryFoundation, redisClient, nil
}

// buildRecoveryOnlyFoundation composes password recovery in deployments where
// Student registration is intentionally disabled. It uses the same anonymous
// admission and rate-limit primitives without registration dependencies: an
// existing Account must never lose credential recovery because public Student
// creation is closed.
func buildRecoveryOnlyFoundation(
	cfg *config.Config,
	pool *pgxpool.Pool,
	redisConnection *queue.Connection,
	humanCheck *httpapi.HumanCheck,
) (*httpapi.AdmissionFoundation, *httpapi.RecoveryFoundation, *redis.Client, error) {
	admission := cfg.Admission()
	compromisedSource, err := buildCompromisedPasswordSource(cfg)
	if err != nil {
		return nil, nil, nil, err
	}
	redisClient := redisConnection.NewRedisClient()
	limiter, err := ratelimit.New(
		ratelimit.NewRedisStore(redisClient),
		[]byte(admission.LimiterHMACKey().Expose()),
		admission.RateLimitTimeout(),
	)
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}
	endpointPolicies := map[string]ratelimit.Policy{
		"password-reset-requests":         ratelimit.AdmissionPolicy("password-reset-requests"),
		"password-reset-codes":            ratelimit.AdmissionPolicy("password-reset-codes"),
		"email-verification-code-resends": ratelimit.AdmissionPolicy("email-verification-code-resends"),
		"password-resets":                 ratelimit.PasswordResetCompletionPolicy(),
		"session-bootstrap":               sessionPolicies(cfg.Environment())["session-bootstrap"],
	}
	foundation, err := httpapi.NewAnonymousBoundaryFoundation(httpapi.AnonymousBoundaryOptions{
		PublicOrigin:        cfg.PublicOrigin(),
		CookieSigningKey:    []byte(admission.AnonymousCookieSigningKey().Expose()),
		CSRFKey:             []byte(admission.AnonymousCSRFKey().Expose()),
		AnonymousSessionTTL: admission.AnonymousSessionTTL(),
		HumanCheck:          humanCheck,
		Limiter:             limiter,
		EndpointPolicies:    endpointPolicies,
	})
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}
	codes, err := buildEmailCodes(cfg, pool)
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}
	recovery, err := identity.NewRecoveryService(identity.RecoveryServiceOptions{
		Codes: codes, Compromised: compromisedSource, ResetTTL: admission.PasswordResetTokenTTL(),
	})
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}
	recoveryFoundation, err := httpapi.NewRecoveryFoundation(httpapi.RecoveryFoundationOptions{
		Admission: foundation, Recovery: recovery,
	})
	if err != nil {
		_ = redisClient.Close()
		return nil, nil, nil, err
	}
	return foundation, recoveryFoundation, redisClient, nil
}

// buildEmailCodes composes the codes by email of signing up and of a new password.
// The day's emails are counted with the answers of the questions, so both parts of
// the site read one limit (spec 007, FR-005).
func buildEmailCodes(cfg *config.Config, pool *pgxpool.Pool) (*identity.EmailCodes, error) {
	admission := cfg.Admission()
	// A deliberate encryption boundary: the key goes directly from its redacting
	// wrapper into the primitive that owns it.
	writer, err := outbox.NewWriter(admission.ProtectedPayloadKeyVersion(), []byte(admission.ProtectedPayloadKey().Expose()))
	if err != nil {
		return nil, err
	}
	return identity.NewEmailCodes(identity.EmailCodesOptions{
		Pool: pool, Outbox: writer, Pepper: admission.EmailOTPPepper(), TTL: admission.EmailOTPTTL(),
		DailyLimit: cfg.Questions().EmailDailyLimit(), Now: time.Now, Random: rand.Reader,
	})
}

func buildCompromisedPasswordSource(cfg *config.Config) (identity.CompromisedRangeSource, error) {
	if cfg == nil {
		return nil, errors.New("configuration is required for compromised-password screening")
	}
	source, err := identity.NewRuntimeCompromisedSource(cfg.Environment(), cfg.Admission())
	if err != nil {
		return nil, fmt.Errorf("building compromised-password source: %w", err)
	}
	return source, nil
}

// ProductionFoundations is everything the API router mounts, built once at
// startup and closed on shutdown.
type ProductionFoundations struct {
	Options           []httpapi.RouterOption
	SessionRepository *identity.SessionRepository
	SessionRedis      *redis.Client
	AdmissionRedis    *redis.Client
	HumanCheckRedis   *redis.Client
}

func (f *ProductionFoundations) Close() {
	if f.SessionRedis != nil {
		_ = f.SessionRedis.Close()
	}
	if f.AdmissionRedis != nil {
		_ = f.AdmissionRedis.Close()
	}
	if f.HumanCheckRedis != nil {
		_ = f.HumanCheckRedis.Close()
	}
}

func buildQuestionFoundation(cfg *config.Config, pool *pgxpool.Pool, storageClient *storage.Client) (*httpapi.QuestionFoundation, error) {
	links, err := questions.NewLinks(cfg.Questions().Key())
	if err != nil {
		return nil, err
	}
	service, err := questions.NewService(pool, links, storageClient)
	if err != nil {
		return nil, err
	}
	bot, err := questions.NewBot(pool, links, cfg.PublicOrigin())
	if err != nil {
		return nil, err
	}
	return httpapi.NewQuestionFoundation(service, bot, cfg.Questions().WebhookSecret())
}

func buildProductionFoundations(
	cfg *config.Config,
	pool *pgxpool.Pool,
	redisConnection *queue.Connection,
	storageClient *storage.Client,
) (*ProductionFoundations, error) {
	pf := &ProductionFoundations{}
	humanCheck, humanCheckRedis, err := buildHumanCheck(cfg, redisConnection)
	if err != nil {
		return nil, err
	}
	pf.HumanCheckRedis = humanCheckRedis

	if cfg.Sessions().Enabled() {
		sessionFoundation, sessionRepo, sessionRedis, err := buildSessionFoundation(cfg, pool, redisConnection, humanCheck)
		if err != nil {
			pf.Close()
			return nil, err
		}
		pf.SessionRepository = sessionRepo
		pf.SessionRedis = sessionRedis
		pf.Options = append(pf.Options, httpapi.WithSessionFoundation(sessionFoundation))
	}

	// Recovery is composed whether or not public Student registration is open.
	var admissionFoundation *httpapi.AdmissionFoundation
	var recoveryFoundation *httpapi.RecoveryFoundation
	var limiterClient *redis.Client
	if cfg.Admission().Enabled() {
		admissionFoundation, recoveryFoundation, limiterClient, err = buildAdmissionFoundation(cfg, pool, redisConnection, pf.SessionRepository, humanCheck)
	} else {
		admissionFoundation, recoveryFoundation, limiterClient, err = buildRecoveryOnlyFoundation(cfg, pool, redisConnection, humanCheck)
	}
	if err != nil {
		pf.Close()
		return nil, err
	}
	pf.AdmissionRedis = limiterClient
	if cfg.Admission().Enabled() {
		pf.Options = append(pf.Options, httpapi.WithAdmissionFoundation(admissionFoundation))
	} else {
		pf.Options = append(pf.Options, httpapi.WithAdmissionSecurityFoundation(admissionFoundation))
	}
	pf.Options = append(pf.Options, httpapi.WithRecoveryFoundation(recoveryFoundation))
	questionFoundation, err := buildQuestionFoundation(cfg, pool, storageClient)
	if err != nil {
		pf.Close()
		return nil, err
	}
	pf.Options = append(pf.Options, httpapi.WithQuestionFoundation(questionFoundation))
	return pf, nil
}
