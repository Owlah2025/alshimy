//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/db"
	"github.com/Owlah2025/alshimy/backend/internal/health"
	"github.com/Owlah2025/alshimy/backend/internal/httpapi"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/queue"
	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

const (
	apiAdminDSN   = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	apiTestDBName = "alshimy_api_wiring_test"
	apiTestDSN    = "postgres://alshimy:alshimy@localhost:5432/" + apiTestDBName + "?sslmode=disable"
	apiSourceURL  = "file://../../internal/db/migrations"
	apiOpTimeout  = 30 * time.Second
)

func freshAPISchema(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), apiOpTimeout)
	defer cancel()

	admin, err := pgxpool.New(ctx, apiAdminDSN)
	if err != nil {
		t.Fatalf("connecting to admin db: %v", err)
	}
	defer admin.Close()

	_, _ = admin.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1`, apiTestDBName)
	_, _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+apiTestDBName)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+apiTestDBName); err != nil {
		t.Fatalf("creating test db: %v", err)
	}

	m, err := migrate.New(apiSourceURL, apiTestDSN)
	if err != nil {
		t.Fatalf("creating migrator: %v", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrating up: %v", err)
	}
}

func apiPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), apiOpTimeout)
	t.Cleanup(cancel)

	p, err := pgxpool.New(ctx, apiTestDSN)
	if err != nil {
		t.Fatalf("opening pool: %v", err)
	}
	t.Cleanup(p.Close)
	return p, ctx
}

func developmentAPIConfig(t *testing.T, registration bool) *config.Config {
	t.Helper()
	values := map[string]string{
		"APP_ENV": "development", "REDIS_ADDR": "localhost:6379",
		"PUBLIC_ORIGIN": "https://alshimy.example",
		"S3_ENDPOINT":   "http://localhost:9000", "S3_BUCKET": "alshimy-test",
		"PASSWORD_SCREEN_MODE":                 "deterministic",
		"OUTBOX_PROTECTED_PAYLOAD_KEY_VERSION": "key-v1",
	}
	if registration {
		values["STUDENT_REGISTRATION_ENABLED"] = "true"
	}
	cfg, err := config.LoadFrom(config.MapLookup(values), config.MapSecretResolver{
		"DATABASE_URL":  apiTestDSN,
		"S3_ACCESS_KEY": "a",
		"S3_SECRET_KEY": "b",

		"OUTBOX_PROTECTED_PAYLOAD_KEY": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"SESSION_CSRF_KEY":             "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB",
		"ANONYMOUS_COOKIE_SIGNING_KEY": "CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC",
		"ANONYMOUS_CSRF_KEY":           "DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD",
		"IDENTITY_OTP_PEPPER":          "OOOOOOOOOOOOOOOOOOOOOOOOOOOOOOOO",
		"ADMISSION_LIMITER_HMAC_KEY":   "EEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEE",
	})
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	return cfg
}

func apiStorage(t *testing.T, cfg *config.Config) *storage.Client {
	t.Helper()
	client, err := storage.New(context.Background(), storage.Options{
		Endpoint: cfg.S3Endpoint(), AccessKey: cfg.S3AccessKey().Expose(), SecretKey: cfg.S3SecretKey().Expose(),
		Bucket: cfg.S3Bucket(), Region: cfg.S3Region(), UsePathStyle: cfg.S3UsePathStyle(),
	})
	if err != nil {
		t.Fatalf("building test storage client: %v", err)
	}
	return client
}

func TestProductionRegistrationFoundationsStartWithHIBP(t *testing.T) {
	freshAPISchema(t)
	pool, _ := apiPool(t)
	cfg := productionAdmissionConfig(t)
	redisConnection, err := queue.NewConnection(cfg.Redis())
	if err != nil {
		t.Fatalf("building production Redis configuration: %v", err)
	}
	foundations, err := buildProductionFoundations(cfg, pool, redisConnection, apiStorage(t, cfg))
	if err != nil {
		t.Fatalf("production registration composition did not start: %v", err)
	}
	defer foundations.Close()
	if foundations.AdmissionRedis == nil {
		t.Fatal("production Student admission foundation was not composed")
	}
}

// Closing Student registration must keep password recovery and must not
// re-open the registration routes.
func TestRecoveryMountsWithoutStudentRegistration(t *testing.T) {
	freshAPISchema(t)
	pool, _ := apiPool(t)
	cfg := developmentAPIConfig(t, false)
	if cfg.Admission().Enabled() {
		t.Fatalf("Student admission is enabled; this test must run with it disabled: %s", cfg.Admission().Reason())
	}
	redisConnection, err := queue.NewConnection(cfg.Redis())
	if err != nil {
		t.Fatalf("Redis connection configuration: %v", err)
	}
	pf, err := buildProductionFoundations(cfg, pool, redisConnection, apiStorage(t, cfg))
	if err != nil {
		t.Fatalf("buildProductionFoundations: %v", err)
	}
	defer pf.Close()

	logger := logging.New(&syncBuffer{}, "alshimy-api-test", "development", logging.LevelFromString("info"))
	r, err := httpapi.NewRouter(
		cfg, logger, health.New(time.Second), auth.NewFakeAuthenticator(),
		identity.NewDBPrincipalResolver(pool), pf.Options...,
	)
	if err != nil {
		t.Fatalf("httpapi.NewRouter: %v", err)
	}
	mounted := make(map[string]bool)
	for _, route := range r.Routes() {
		mounted[route.Method+" "+route.Path] = true
	}
	for _, route := range []string{
		"POST /api/v1/password-reset-requests",
		"POST /api/v1/password-reset-codes",
		"POST /api/v1/password-resets",
		// Asking again for the code of a new password.
		"POST /api/v1/email-verification-code-resends",
		"GET /api/v1/session/bootstrap",
		"GET /api/v1/admin/ping",
		"GET /api/v1/ask",
		"POST /api/v1/questions",
	} {
		if !mounted[route] {
			t.Fatalf("route %q is not mounted while Student registration is disabled", route)
		}
	}
	for _, route := range []string{
		"POST /api/v1/student-registrations",
		"POST /api/v1/email-verification-codes",
	} {
		if mounted[route] {
			t.Fatalf("registration route %q is mounted while Student registration is disabled", route)
		}
	}
}

// TestProductionRouterWiringAndMutationSecurity builds the router exactly as
// cmd/api does and sweeps state-changing protected routes through the Origin
// and CSRF boundary.
func TestProductionRouterWiringAndMutationSecurity(t *testing.T) {
	freshAPISchema(t)
	pool, _ := apiPool(t)
	cfg := developmentAPIConfig(t, true)
	redisConnection, err := queue.NewConnection(cfg.Redis())
	if err != nil {
		t.Fatalf("Redis connection configuration: %v", err)
	}
	pf, err := buildProductionFoundations(cfg, pool, redisConnection, apiStorage(t, cfg))
	if err != nil {
		t.Fatalf("buildProductionFoundations: %v", err)
	}
	defer pf.Close()
	mediaFoundation, err := buildMediaFoundation(context.Background(), cfg, pool, apiStorage(t, cfg))
	if err != nil {
		t.Fatalf("building test media foundation: %v", err)
	}

	logger := logging.New(&syncBuffer{}, "alshimy-api-test", "development", logging.LevelFromString("info"))
	routerOptions := append([]httpapi.RouterOption(nil), pf.Options...)
	routerOptions = append(routerOptions, httpapi.WithMediaFoundation(mediaFoundation))
	r, err := httpapi.NewRouter(cfg, logger, health.New(time.Second), auth.NewFakeAuthenticator(),
		identity.NewDBPrincipalResolver(pool), routerOptions...)
	if err != nil {
		t.Fatalf("httpapi.NewRouter: %v", err)
	}

	mounted := make(map[string]bool)
	for _, route := range r.Routes() {
		mounted[route.Method+" "+route.Path] = true
	}
	for _, route := range []string{
		"POST /api/v1/sessions",
		"POST /api/v1/student-registrations",
		"POST /api/v1/password-reset-requests",
		"POST /api/v1/questions",
		"POST /api/v1/password-changes",
		"GET /api/v1/admin/ping",
		"POST /api/v1/admin/uploads",
		"POST /api/v1/admin/uploads/:id/multipart/completions",
		"GET /api/v1/admin/uploads/:id",
		"POST /api/v1/admin/uploads/:id/retry",
	} {
		if !mounted[route] {
			t.Fatalf("production router built by cmd/api is missing %q", route)
		}
	}

	validToken := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x41}, 32))
	securityCases := []struct {
		name       string
		origin     string
		csrf       string
		wantStatus int
		wantCode   string
	}{
		{name: "missing origin", csrf: validToken, wantStatus: http.StatusForbidden, wantCode: "ORIGIN_NOT_ALLOWED"},
		{name: "foreign origin", origin: "https://attacker.example", csrf: validToken, wantStatus: http.StatusForbidden, wantCode: "ORIGIN_NOT_ALLOWED"},
		{name: "missing CSRF", origin: "https://alshimy.example", wantStatus: http.StatusForbidden, wantCode: "CSRF_FAILED"},
		{name: "invalid CSRF", origin: "https://alshimy.example", csrf: "malformed", wantStatus: http.StatusForbidden, wantCode: "CSRF_FAILED"},
		{name: "anonymous", origin: "https://alshimy.example", csrf: validToken, wantStatus: http.StatusUnauthorized, wantCode: "AUTHENTICATION_REQUIRED"},
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/session-renewals"},
		{http.MethodDelete, "/api/v1/session"},
		{http.MethodPost, "/api/v1/admin/uploads"},
		{http.MethodPost, "/api/v1/admin/uploads/:id/multipart/completions"},
		{http.MethodDelete, "/api/v1/admin/uploads/:id/multipart"},
		{http.MethodPost, "/api/v1/admin/uploads/:id/retry"},
	} {
		for _, securityCase := range securityCases {
			t.Run(route.method+" "+route.path+"/"+securityCase.name, func(t *testing.T) {
				request := httptest.NewRequest(route.method, route.path, nil)
				request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: validToken})
				if securityCase.origin != "" {
					request.Header.Set("Origin", securityCase.origin)
				}
				if securityCase.csrf != "" {
					request.Header.Set("X-CSRF-Token", securityCase.csrf)
				}
				response := httptest.NewRecorder()
				r.ServeHTTP(response, request)
				var body struct {
					Code string `json:"code"`
				}
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					t.Fatalf("decoding Problem Details response: %v", err)
				}
				if response.Code != securityCase.wantStatus || body.Code != securityCase.wantCode {
					t.Fatalf("mutation security response = %d/%s, want %d/%s: %s",
						response.Code, body.Code, securityCase.wantStatus, securityCase.wantCode, response.Body.String())
				}
			})
		}
	}
}

func TestRequiredSchemaVersionIsTheAccountsExamsSchema(t *testing.T) {
	if got := requiredSchemaVersion(nil); got != db.AccountsExamsSchemaVersion || got > db.MaxSchemaVersion {
		t.Fatalf("required schema = %d, want 0007_accounts_exams (%d)", got, db.AccountsExamsSchemaVersion)
	}
}

type syncBuffer struct{}

func (b *syncBuffer) Write(p []byte) (n int, err error) {
	return len(p), nil
}
