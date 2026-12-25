package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/health"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

// mediaRouterStore refuses and counts every storage call, so a test can prove
// that a refused request never reached storage.
type mediaRouterStore struct {
	mu    sync.Mutex
	calls int
}

func (s *mediaRouterStore) reached() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return errors.New("handler reached test storage")
}

func (s *mediaRouterStore) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func (s *mediaRouterStore) PresignPutURL(context.Context, string, string, time.Duration) (string, error) {
	return "", s.reached()
}

func (s *mediaRouterStore) HeadObjectVersion(context.Context, string, string) (int64, bool, error) {
	return 0, false, s.reached()
}

func (s *mediaRouterStore) DownloadPrefixVersion(context.Context, string, string, int64) ([]byte, error) {
	return nil, s.reached()
}

func (s *mediaRouterStore) HashObjectVersion(context.Context, string, string) (string, error) {
	return "", s.reached()
}

func (s *mediaRouterStore) CreateMultipartUpload(context.Context, string, string) (string, error) {
	return "", s.reached()
}

func (s *mediaRouterStore) PresignUploadPartURL(context.Context, storage.MultipartPartUpload) (string, error) {
	return "", s.reached()
}

func (s *mediaRouterStore) CompleteMultipartUpload(context.Context, string, string, []int32, []string) (string, error) {
	return "", s.reached()
}

func (s *mediaRouterStore) AbortMultipartUpload(context.Context, string, string) error {
	return s.reached()
}

func (s *mediaRouterStore) ListMultipartParts(context.Context, string, string) ([]storage.MultipartPart, error) {
	return nil, s.reached()
}

func (s *mediaRouterStore) MultipartObjectIdentity(context.Context, string) (string, error) {
	return "", s.reached()
}

func (s *mediaRouterStore) DeleteMultipartObject(context.Context, string, string) error {
	return s.reached()
}

func (s *mediaRouterStore) AbortMultipartKey(context.Context, string) error {
	return s.reached()
}

func (s *mediaRouterStore) FindMultipartUpload(context.Context, string) (string, error) {
	return "", s.reached()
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
		HumanCheck:          testHumanCheck(t),
		PublicOrigin:        "https://alshimy.example",
		CookieSigningKey:    bytes.Repeat([]byte("a"), 32),
		AnonymousCSRFKey:    bytes.Repeat([]byte("b"), 32),
		AnonymousSessionTTL: time.Hour,
		// The token newAuthenticatedRequest sends, so a request reaches the
		// capability decision instead of stopping at the CSRF check.
		Repository: &fakeSessionRepository{view: identity.SessionView{
			CSRFToken: config.NewSecret(base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x41}, 32))),
		}},
		Compromised:      testCompromisedSource(t),
		Limiter:          limiter,
		EndpointPolicies: testSessionEndpointPolicies(),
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
	router, _ := mediaRouterUnderTest(t, restrictedAdmin)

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
		"POST /api/v1/admin/uploads",
		"POST /api/v1/admin/uploads/:id/multipart/completions",
		"GET /api/v1/admin/uploads/:id",
		"POST /api/v1/admin/uploads/:id/retry",
	} {
		if !mounted[route] {
			t.Fatalf("production router is missing D7 media route %q", route)
		}
	}

	const upload = `{"kind":"AUDIO","filename":"lesson.mp3","content_type":"audio/mpeg","size":1}`
	student := identity.Principal{
		AccountID: "22222222-2222-2222-2222-222222222222", Role: identity.RoleStudent,
		Status: identity.StatusActive, CredentialState: identity.CredentialActive,
	}
	for _, tc := range []struct {
		name, method, path, body string
		principal                identity.Principal
	}{
		{"restricted Admin upload", http.MethodPost, "/api/v1/admin/uploads", upload, restrictedAdmin},
		{"student upload", http.MethodPost, "/api/v1/admin/uploads", upload, student},
		{"restricted Admin retry", http.MethodPost, "/api/v1/admin/uploads/33333333-3333-3333-3333-333333333333/retry", "", restrictedAdmin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router, store := mediaRouterUnderTest(t, tc.principal)
			response := do(router, newAuthenticatedRequest(tc.method, tc.path, []byte(tc.body)))
			if response.Code != http.StatusForbidden {
				t.Fatalf("status=%d, want capability denial 403: %s", response.Code, response.Body.String())
			}
			if problem := assertProblemEnvelope(t, response); problem.Code != "NOT_AUTHORIZED" {
				t.Fatalf("problem code=%q, want NOT_AUTHORIZED", problem.Code)
			}
			if store.callCount() != 0 {
				t.Fatal("the handler reached media storage before the capability decision")
			}
		})
	}
}

// The upload body is the contract's: the three kinds of the content admin, a
// file name, a type and a size. Everything here is refused before the database.
func TestUploadIntentRefusesABadBody(t *testing.T) {
	admin := identity.Principal{
		AccountID: "11111111-1111-1111-1111-111111111111", Role: identity.RoleAdmin,
		Status: identity.StatusActive, CredentialState: identity.CredentialActive,
	}
	long := strings.Repeat("ش", 256)
	for name, tc := range map[string]struct {
		body      string
		status    int
		violation string
	}{
		"a film of no lesson":    {`{"kind":"VIDEO","filename":"a.mp4","content_type":"video/mp4","size":1}`, 422, "REQUIRED"},
		"a lesson for a sound":   {`{"kind":"AUDIO","filename":"a.mp3","content_type":"audio/mpeg","size":1,"item_id":"33333333-3333-3333-3333-333333333333"}`, 422, "INVALID_VALUE"},
		"a lesson that is no id": {`{"kind":"VIDEO","filename":"a.mp4","content_type":"video/mp4","size":1,"item_id":"x"}`, 422, "INVALID_VALUE"},
		"unknown kind":           {`{"kind":"FONT","filename":"a.ttf","content_type":"font/ttf","size":1}`, 422, "INVALID_VALUE"},
		"no name":                {`{"kind":"AUDIO","content_type":"audio/mpeg","size":1}`, 422, "REQUIRED"},
		"name too long":          {`{"kind":"AUDIO","filename":"` + long + `","content_type":"audio/mpeg","size":1}`, 422, "INVALID_VALUE"},
		"no size":                {`{"kind":"AUDIO","filename":"a.mp3","content_type":"audio/mpeg"}`, 422, "REQUIRED"},
		"bad request id":         {`{"kind":"AUDIO","filename":"a.mp3","content_type":"audio/mpeg","size":1,"client_request_id":"x"}`, 422, "INVALID_VALUE"},
		"an unknown field":       {`{"kind":"AUDIO","filename":"a.mp3","content_type":"audio/mpeg","size":1,"owner_id":"x"}`, 400, ""},
		"over the limit":         {`{"kind":"AUDIO","filename":"a.mp3","content_type":"audio/mpeg","size":1025}`, 422, "FILE_TOO_LARGE"},
		"a type of other kind":   {`{"kind":"AUDIO","filename":"a.pdf","content_type":"application/pdf","size":1}`, 422, "FILE_TYPE_NOT_ALLOWED"},
		"control characters":     {`{"kind":"AUDIO","filename":"a\u0000.mp3","content_type":"audio/mpeg","size":1}`, 422, ""},
	} {
		t.Run(name, func(t *testing.T) {
			router, store := mediaRouterUnderTest(t, admin)
			response := do(router, newAuthenticatedRequest(http.MethodPost, "/api/v1/admin/uploads", []byte(tc.body)))
			if response.Code != tc.status {
				t.Fatalf("status=%d, want %d: %s", response.Code, tc.status, response.Body.String())
			}
			envelope := assertProblemEnvelope(t, response)
			if tc.violation != "" && (len(envelope.Violations) != 1 || envelope.Violations[0].Code != tc.violation) {
				t.Errorf("violations=%+v, want one %s", envelope.Violations, tc.violation)
			}
			if store.callCount() != 0 {
				t.Error("a refused intent reached storage")
			}
		})
	}
}
