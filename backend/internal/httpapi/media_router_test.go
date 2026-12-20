package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/health"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
)

type mediaRouterStore struct {
	mu           sync.Mutex
	presignCalls int
}

func (s *mediaRouterStore) PresignPutURL(context.Context, string, string, time.Duration) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.presignCalls++
	return "", errors.New("handler reached test storage")
}

func (*mediaRouterStore) HeadObjectVersion(context.Context, string, string) (int64, bool, error) {
	return 0, false, errors.New("handler reached test storage")
}

func (*mediaRouterStore) DownloadPrefixVersion(context.Context, string, string, int64) ([]byte, error) {
	return nil, errors.New("handler reached test storage")
}

func (*mediaRouterStore) HashObjectVersion(context.Context, string, string) (string, error) {
	return "", errors.New("handler reached test storage")
}

func (s *mediaRouterStore) CreateMultipartUpload(context.Context, string, string) (string, error) {
	return "test-upload-id", nil
}

func (s *mediaRouterStore) PresignUploadPartURL(context.Context, string, string, int32, time.Duration) (string, error) {
	return "https://test-bucket/part", nil
}

func (s *mediaRouterStore) CompleteMultipartUpload(context.Context, string, string, []int32, []string) (string, error) {
	return "test-etag", nil
}

func (s *mediaRouterStore) AbortMultipartUpload(context.Context, string, string) error {
	return nil
}
func (s *mediaRouterStore) presignCallCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.presignCalls
}

func mediaRouterUnderTest(t *testing.T, principal identity.Principal) (*gin.Engine, *mediaRouterStore) {
	t.Helper()
	cfg, err := config.LoadFrom(config.MapLookup(map[string]string{
		"APP_ENV": "development", "REDIS_ADDR": "localhost:6379",
		"S3_ENDPOINT": "http://localhost:9000", "S3_BUCKET": "alshimy-test",
	}), config.MapSecretResolver{
		"DATABASE_URL": "postgres://x", "S3_ACCESS_KEY": "a", "S3_SECRET_KEY": "b",
	})
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), "postgres://alshimy:alshimy@127.0.0.1:1/alshimy?sslmode=disable")
	if err != nil {
		t.Fatalf("creating lazy media pool: %v", err)
	}
	t.Cleanup(pool.Close)
	writer, err := outbox.NewWriter("media-router-test", []byte("01234567890123456789012345678901"))
	if err != nil {
		t.Fatalf("creating media outbox writer: %v", err)
	}
	unavailable, err := media.NewUnavailableScanner("test scanner is intentionally unavailable")
	if err != nil {
		t.Fatalf("creating unavailable scanner: %v", err)
	}
	scanner, err := media.NewScannerAdapter(unavailable)
	if err != nil {
		t.Fatalf("creating scanner adapter: %v", err)
	}
	store := &mediaRouterStore{}
	service, err := media.NewService(media.ServiceOptions{
		DB: pool, Store: store, Outbox: writer, Scanner: scanner,
		UploadURLExpiry: time.Minute, MaxUploadBytes: 1024,
	})
	if err != nil {
		t.Fatalf("creating media service: %v", err)
	}
	foundation, err := NewMediaFoundation(MediaFoundationOptions{Service: service})
	if err != nil {
		t.Fatalf("creating media foundation: %v", err)
	}
	logger := logging.New(&syncBuffer{}, "alshimy-api-test", "development", logging.LevelFromString("info"))
	reporter := health.New(time.Second)
	reporter.MarkStarted()
	limiter, err := ratelimit.New(admissionRateStore{allowed: true}, bytes.Repeat([]byte{0x31}, 32), time.Second)
	if err != nil {
		t.Fatalf("creating session limiter: %v", err)
	}
	sessionFoundation, err := NewSessionFoundation(SessionFoundationOptions{
		PublicOrigin:        "https://alshimy.example",
		CookieSigningKey:    bytes.Repeat([]byte("a"), 32),
		AnonymousCSRFKey:    bytes.Repeat([]byte("b"), 32),
		AnonymousSessionTTL: time.Hour,
		Repository:          &fakeSessionRepository{},
		Compromised:         testCompromisedSource(t),
		Limiter:             limiter,
		EndpointPolicies:    testSessionEndpointPolicies(),
	})
	if err != nil {
		t.Fatalf("creating session foundation: %v", err)
	}
	router, err := NewRouter(
		cfg, logger, reporter, fakeAuth{}, fixedPrincipals{principal: principal},
		WithSessionFoundation(sessionFoundation),
		WithMediaFoundation(foundation),
	)
	if err != nil {
		t.Fatalf("building production media router: %v", err)
	}
	return router, store
}

func TestD7ProductionMediaRoutesRequireCapabilitiesBeforeHandlers(t *testing.T) {
	restrictedAdmin := identity.Principal{
		AccountID: "11111111-1111-1111-1111-111111111111", Role: identity.RoleAdmin,
		Status: identity.StatusActive, CredentialState: identity.CredentialChangeRequired,
	}
	router, store := mediaRouterUnderTest(t, restrictedAdmin)

	mounted := make(map[string]bool)
	for _, route := range router.Routes() {
		mounted[route.Method+" "+route.Path] = true
		if route.Path == "/api/v1/lessons/:lessonID/video/upload-url" || route.Path == "/api/v1/lessons/:lessonID/video/complete" ||
			route.Path == "/api/v1/lessons/:lessonID/video/retry" || route.Path == "/api/v1/lessons/:lessonID/video/publish" ||
			route.Path == "/api/v1/lessons/:lessonID/video/playback-url" || route.Path == "/api/v1/videos/:videoID/manifest/*filepath" {
			t.Fatalf("retired legacy media route is mounted in production router: %s %s", route.Method, route.Path)
		}
	}
	for _, route := range []string{
		"POST /api/v1/media/uploads",
		"POST /api/v1/media/uploads/:id/completions",
		"GET /api/v1/media/assets/:id",
		"POST /api/v1/media/assets/:id/retries",
		"POST /api/v1/media/assets/:id/retry-enhancements",
	} {
		if !mounted[route] {
			t.Fatalf("production router is missing D7 media route %q", route)
		}
	}

	upload := httptest.NewRequest(http.MethodPost, "/api/v1/media/uploads", strings.NewReader(`{"owner_kind":"lesson","owner_id":"11111111-1111-1111-1111-111111111111","kind":"VIDEO","content_type":"video/mp4","size_bytes":1}`))
	upload.Header.Set("Content-Type", "application/json")
	uploadResponse := httptest.NewRecorder()
	router.ServeHTTP(uploadResponse, upload)
	if uploadResponse.Code != http.StatusForbidden {
		t.Fatalf("restricted Admin upload status=%d, want capability denial 403: %s", uploadResponse.Code, uploadResponse.Body.String())
	}
	if store.presignCallCount() != 0 {
		t.Fatal("upload handler reached storage before the content-management capability decision")
	}

	student := identity.Principal{
		AccountID: "22222222-2222-2222-2222-222222222222", Role: identity.RoleStudent,
		Status: identity.StatusActive, CredentialState: identity.CredentialActive,
	}
	studentRouter, studentStore := mediaRouterUnderTest(t, student)
	studentUpload := httptest.NewRequest(http.MethodPost, "/api/v1/media/uploads", strings.NewReader(`{"kind":"VIDEO","content_type":"video/mp4","size_bytes":1}`))
	studentUpload.Header.Set("Content-Type", "application/json")
	studentResponse := httptest.NewRecorder()
	studentRouter.ServeHTTP(studentResponse, studentUpload)
	if studentResponse.Code != http.StatusForbidden || studentStore.presignCallCount() != 0 {
		t.Fatalf("student upload status=%d presigns=%d, want 403 before storage", studentResponse.Code, studentStore.presignCallCount())
	}

	retryRouter, retryStore := mediaRouterUnderTest(t, restrictedAdmin)
	retry := httptest.NewRequest(http.MethodPost, "/api/v1/media/assets/33333333-3333-3333-3333-333333333333/retries", nil)
	validToken := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x41}, 32))
	retry.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: validToken})
	retry.Header.Set("Origin", "https://alshimy.example")
	retry.Header.Set("X-CSRF-Token", validToken)
	retryResponse := httptest.NewRecorder()
	retryRouter.ServeHTTP(retryResponse, retry)
	if retryResponse.Code != http.StatusForbidden {
		t.Fatalf("restricted Admin retry status=%d, want capability denial 403: %s", retryResponse.Code, retryResponse.Body.String())
	}
	if problem := assertProblemEnvelope(t, retryResponse); problem.Code != "NOT_AUTHORIZED" {
		t.Fatalf("restricted Admin retry problem code=%q, want NOT_AUTHORIZED", problem.Code)
	}
	if retryStore.presignCallCount() != 0 {
		t.Fatal("retry handler reached media storage before the admin capability decision")
	}
}
