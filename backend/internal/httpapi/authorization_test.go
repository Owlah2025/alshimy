package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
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

// fixedPrincipals returns one principal for every identifier, or an error.
type fixedPrincipals struct {
	principal identity.Principal
	err       error
}

func (f fixedPrincipals) ResolvePrincipal(context.Context, string) (identity.Principal, error) {
	if f.err != nil {
		return identity.Principal{}, f.err
	}
	return f.principal, nil
}

func authzRouter(t *testing.T, principals identity.PrincipalResolver) (*gin.Engine, *syncBuffer) {
	now := time.Now().UTC()
	return authzRouterWithSession(t, principals, identity.Session{
		ID:                "fake-session-id",
		AccountID:         "11111111-1111-1111-1111-111111111111",
		State:             identity.SessionActive,
		AuthenticatedAt:   now,
		AdmittedEpoch:     0,
		IdleExpiresAt:     now.Add(24 * time.Hour),
		AbsoluteExpiresAt: now.Add(24 * time.Hour),
	})
}

func authzRouterWithSession(t *testing.T, principals identity.PrincipalResolver, session identity.Session) (*gin.Engine, *syncBuffer) {
	return authzRouterWithSessionAndAuthenticator(t, principals, session, nil)
}

// authzRouterWithSessionAndAuthenticator builds the production router with
// every foundation this feature mounts: sessions, admission, recovery, the
// admin role check and the media pipeline.
func authzRouterWithSessionAndAuthenticator(
	t *testing.T,
	principals identity.PrincipalResolver,
	session identity.Session,
	authenticator auth.Authenticator,
) (*gin.Engine, *syncBuffer) {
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

	buf := &syncBuffer{}
	logger := logging.New(buf, "alshimy-api-test", "development", logging.LevelFromString("info"))
	reporter := health.New(time.Second)
	reporter.MarkStarted()

	limiter, _ := ratelimit.New(fakeRateStore{}, bytes.Repeat([]byte{0x31}, 32), time.Second)

	sessionRepo := &fakeSessionRepository{
		view: identity.SessionView{
			Session: identity.AuthenticatedSession{
				AccountID:         session.AccountID,
				SessionID:         session.ID,
				Role:              identity.RoleAdmin,
				CredentialState:   identity.CredentialActive,
				AuthenticatedAt:   session.AuthenticatedAt,
				ReauthenticatedAt: session.ReauthenticatedAt,
				IdleExpiresAt:     session.IdleExpiresAt,
				AbsoluteExpiresAt: session.AbsoluteExpiresAt,
			},
			// The same token newAuthenticatedRequest sends, so routes that check
			// the session CSRF token reach the capability decision.
			CSRFToken: config.NewSecret(base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x41}, 32))),
		},
	}
	sessionFoundation, err := NewSessionFoundation(SessionFoundationOptions{
		PublicOrigin:        "https://alshimy.example",
		CookieSigningKey:    bytes.Repeat([]byte{0x31}, 32),
		AnonymousCSRFKey:    bytes.Repeat([]byte{0x32}, 32),
		AnonymousSessionTTL: 24 * time.Hour,
		Repository:          sessionRepo,
		Compromised:         testCompromisedSource(t),
		Limiter:             limiter,
		EndpointPolicies:    testSessionEndpointPolicies(),
	})
	if err != nil {
		t.Fatalf("constructing session foundation: %v", err)
	}

	admissionPolicies := make(map[string]ratelimit.Policy)
	for _, endpoint := range []string{
		"student-registrations", "email-verification-requests", "email-verifications",
		"email-verification-codes", "email-verification-code-resends",
		"password-reset-requests", "password-resets",
	} {
		admissionPolicies[endpoint] = ratelimit.DevelopmentAdmissionPolicy(endpoint)
	}
	admissionPolicies["session-bootstrap"] = ratelimit.DevelopmentAnonymousBootstrapPolicy()

	admissionFoundation, err := NewAdmissionFoundation(AdmissionFoundationOptions{
		PublicOrigin:        "https://alshimy.example",
		CookieSigningKey:    bytes.Repeat([]byte{0x31}, 32),
		CSRFKey:             bytes.Repeat([]byte{0x32}, 32),
		AnonymousSessionTTL: 24 * time.Hour,
		Service:             &fakeAdmissionService{},
		Limiter:             limiter,
		EndpointPolicies:    admissionPolicies,
	})
	if err != nil {
		t.Fatalf("constructing admission foundation: %v", err)
	}
	recoveryFoundation, err := NewRecoveryFoundation(RecoveryFoundationOptions{
		Admission: admissionFoundation, Recovery: &fakeRecoveryService{},
	})
	if err != nil {
		t.Fatalf("constructing recovery foundation: %v", err)
	}

	pool, err := pgxpool.New(context.Background(), "postgres://alshimy:alshimy@127.0.0.1:1/alshimy?sslmode=disable")
	if err != nil {
		t.Fatalf("constructing lazy media pool: %v", err)
	}
	t.Cleanup(pool.Close)
	writer, err := outbox.NewWriter("authz-test", bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("constructing outbox writer: %v", err)
	}
	unavailable, err := media.NewUnavailableScanner("test scanner is intentionally unavailable")
	if err != nil {
		t.Fatalf("creating unavailable scanner: %v", err)
	}
	scanner, err := media.NewScannerAdapter(unavailable)
	if err != nil {
		t.Fatalf("creating scanner adapter: %v", err)
	}
	mediaService, err := media.NewService(media.ServiceOptions{
		DB: pool, Store: &mediaRouterStore{}, Outbox: writer, Scanner: scanner,
		UploadURLExpiry: time.Minute, MaxUploadBytes: 1024,
	})
	if err != nil {
		t.Fatalf("creating media service: %v", err)
	}
	mediaFoundation, err := NewMediaFoundation(MediaFoundationOptions{Service: mediaService})
	if err != nil {
		t.Fatalf("creating media foundation: %v", err)
	}

	var routeAuthenticator auth.Authenticator = sessionFoundation.authenticator
	if authenticator != nil {
		routeAuthenticator = authenticator
	}
	r, err := NewRouter(cfg, logger, reporter, routeAuthenticator, principals,
		WithSessionFoundation(sessionFoundation),
		WithAdmissionFoundation(admissionFoundation),
		WithRecoveryFoundation(recoveryFoundation),
		WithMediaFoundation(mediaFoundation),
	)
	if err != nil {
		t.Fatalf("router: %v", err)
	}
	return r, buf
}

func newAuthenticatedRequest(method, path string, body []byte) *http.Request {
	var req *http.Request
	if len(body) > 0 {
		req = httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.Header.Set("Origin", "https://alshimy.example")
	validToken := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x41}, 32))
	req.AddCookie(&http.Cookie{
		Name:  auth.SessionCookieName,
		Value: validToken,
	})
	req.Header.Set("X-CSRF-Token", validToken)
	return req
}

type fakeRateStore struct{}

func (fakeRateStore) Decide(context.Context, []ratelimit.Entry) (bool, error) {
	return true, nil
}

type RouteClass string

const (
	ClassAnonymous                     RouteClass = "ANONYMOUS"
	ClassAuthenticatedSessionLifecycle RouteClass = "AUTHENTICATED_SESSION_LIFECYCLE"
	ClassCapabilityProtected           RouteClass = "CAPABILITY_PROTECTED"
	ClassOwnershipProtected            RouteClass = "OWNERSHIP_PROTECTED"
	ClassRecentAuthRequired            RouteClass = "RECENT_AUTH_REQUIRED"
)

type RouteMatrixEntry struct {
	Method string
	Path   string
	Class  RouteClass
}

var expectedRouteMatrix = map[string]RouteMatrixEntry{
	"GET /healthz":                             {Method: http.MethodGet, Path: "/healthz", Class: ClassAnonymous},
	"GET /readyz":                              {Method: http.MethodGet, Path: "/readyz", Class: ClassAnonymous},
	"GET /api/v1/session/bootstrap":            {Method: http.MethodGet, Path: "/api/v1/session/bootstrap", Class: ClassAnonymous},
	"POST /api/v1/student-registrations":       {Method: http.MethodPost, Path: "/api/v1/student-registrations", Class: ClassAnonymous},
	"POST /api/v1/email-verification-requests": {Method: http.MethodPost, Path: "/api/v1/email-verification-requests", Class: ClassAnonymous},
	"POST /api/v1/email-verifications":         {Method: http.MethodPost, Path: "/api/v1/email-verifications", Class: ClassAnonymous},
	// Proving a verification code is an anonymous request that *produces* a
	// session. It is classed anonymous because that is the authority the caller
	// carries when it arrives; the session it returns is the outcome, not the
	// admission requirement.
	"POST /api/v1/email-verification-codes":        {Method: http.MethodPost, Path: "/api/v1/email-verification-codes", Class: ClassAnonymous},
	"POST /api/v1/email-verification-code-resends": {Method: http.MethodPost, Path: "/api/v1/email-verification-code-resends", Class: ClassAnonymous},
	"POST /api/v1/password-reset-requests":         {Method: http.MethodPost, Path: "/api/v1/password-reset-requests", Class: ClassAnonymous},
	"POST /api/v1/password-resets":                 {Method: http.MethodPost, Path: "/api/v1/password-resets", Class: ClassAnonymous},
	"POST /api/v1/sessions":                        {Method: http.MethodPost, Path: "/api/v1/sessions", Class: ClassAnonymous},

	"GET /api/v1/session":           {Method: http.MethodGet, Path: "/api/v1/session", Class: ClassAuthenticatedSessionLifecycle},
	"POST /api/v1/session-renewals": {Method: http.MethodPost, Path: "/api/v1/session-renewals", Class: ClassAuthenticatedSessionLifecycle},
	"DELETE /api/v1/session":        {Method: http.MethodDelete, Path: "/api/v1/session", Class: ClassAuthenticatedSessionLifecycle},

	// The authenticated password change is session lifecycle, not a product
	// capability: it rotates the caller's own session and is one of the two
	// things a restricted principal may do.
	//
	// The class matters here. Every capability-protected route is swept by
	// TestRestrictedBootstrapAdminIsDeniedOnRealProtectedRoutes, which asserts a
	// CHANGE_REQUIRED principal is refused. This route must NOT be refused, so it
	// belongs with the other lifecycle routes. That it is genuinely reachable in
	// that state is asserted by TestRestrictedPrincipalReachesOnlyThePasswordChangeRoute.
	"POST /api/v1/password-changes": {Method: http.MethodPost, Path: "/api/v1/password-changes", Class: ClassAuthenticatedSessionLifecycle},

	"GET /api/v1/admin/ping": {Method: http.MethodGet, Path: "/api/v1/admin/ping", Class: ClassCapabilityProtected},

	"POST /api/v1/media/uploads":                                 {Method: http.MethodPost, Path: "/api/v1/media/uploads", Class: ClassCapabilityProtected},
	"POST /api/v1/media/uploads/:id/completions":                 {Method: http.MethodPost, Path: "/api/v1/media/uploads/:id/completions", Class: ClassCapabilityProtected},
	"POST /api/v1/media/uploads/multipart":                       {Method: http.MethodPost, Path: "/api/v1/media/uploads/multipart", Class: ClassCapabilityProtected},
	"GET /api/v1/media/uploads/:id/multipart":                    {Method: http.MethodGet, Path: "/api/v1/media/uploads/:id/multipart", Class: ClassCapabilityProtected},
	"GET /api/v1/media/uploads/:id/multipart/verification":       {Method: http.MethodGet, Path: "/api/v1/media/uploads/:id/multipart/verification", Class: ClassCapabilityProtected},
	"GET /api/v1/media/uploads/multipart/requests/:requestID":    {Method: http.MethodGet, Path: "/api/v1/media/uploads/multipart/requests/:requestID", Class: ClassCapabilityProtected},
	"POST /api/v1/media/uploads/:id/multipart/parts/:partNumber": {Method: http.MethodPost, Path: "/api/v1/media/uploads/:id/multipart/parts/:partNumber", Class: ClassCapabilityProtected},
	"POST /api/v1/media/uploads/:id/multipart/completions":       {Method: http.MethodPost, Path: "/api/v1/media/uploads/:id/multipart/completions", Class: ClassCapabilityProtected},
	"DELETE /api/v1/media/uploads/:id/multipart":                 {Method: http.MethodDelete, Path: "/api/v1/media/uploads/:id/multipart", Class: ClassCapabilityProtected},
	"GET /api/v1/media/assets/:id":                               {Method: http.MethodGet, Path: "/api/v1/media/assets/:id", Class: ClassCapabilityProtected},
	"POST /api/v1/media/assets/:id/retries":                      {Method: http.MethodPost, Path: "/api/v1/media/assets/:id/retries", Class: ClassCapabilityProtected},
	"POST /api/v1/media/assets/:id/retry-enhancements":           {Method: http.MethodPost, Path: "/api/v1/media/assets/:id/retry-enhancements", Class: ClassCapabilityProtected},
	"POST /api/v1/media/catalogue-loads":                         {Method: http.MethodPost, Path: "/api/v1/media/catalogue-loads", Class: ClassCapabilityProtected},
	"POST /api/v1/media/catalogue-loads/:id/completions":         {Method: http.MethodPost, Path: "/api/v1/media/catalogue-loads/:id/completions", Class: ClassCapabilityProtected},
	"POST /api/v1/media/assets/:id/out-of-band-scan-evidence":    {Method: http.MethodPost, Path: "/api/v1/media/assets/:id/out-of-band-scan-evidence", Class: ClassCapabilityProtected},
}

func derivedProtectedRoutes(r *gin.Engine) []struct{ method, path string } {
	routes := r.Routes()
	var result []struct{ method, path string }
	for _, rt := range routes {
		key := rt.Method + " " + rt.Path
		entry, ok := expectedRouteMatrix[key]
		if !ok {
			continue
		}
		if entry.Class == ClassAnonymous || entry.Class == ClassAuthenticatedSessionLifecycle {
			continue
		}
		execPath := materializeRouteParameters(rt.Path, "route-99")
		result = append(result, struct{ method, path string }{
			method: rt.Method,
			path:   execPath,
		})
	}
	return result
}

func TestAuthorizationMatrixMatchesMountedRouter(t *testing.T) {
	r, _ := authzRouter(t, fixedPrincipals{})
	routes := r.Routes()

	mountedMap := make(map[string]bool)
	for _, rt := range routes {
		key := rt.Method + " " + rt.Path
		mountedMap[key] = true
		if _, ok := expectedRouteMatrix[key]; !ok {
			t.Fatalf("mounted route %s has no authorization matrix row", key)
		}
	}

	for key := range expectedRouteMatrix {
		if !mountedMap[key] {
			t.Fatalf("matrix row %s references a route no longer mounted", key)
		}
	}
}

// materializeRouteParameters replaces every Gin path parameter, including a
// future parameter whose name this test does not know yet. A protected-route
// sweep must never accidentally test a literal ":newParameter" path.
func materializeRouteParameters(path, replacement string) string {
	for {
		start := strings.IndexByte(path, ':')
		if start < 0 {
			return path
		}
		end := start + 1
		for end < len(path) {
			ch := path[end]
			if (ch < 'a' || ch > 'z') && (ch < 'A' || ch > 'Z') && (ch < '0' || ch > '9') && ch != '_' {
				break
			}
			end++
		}
		path = path[:start] + replacement + path[end:]
	}
}

// Bootstrap close condition 3, initial end-to-end denial evidence.
func TestRestrictedBootstrapAdminIsDeniedOnRealProtectedRoutes(t *testing.T) {
	bootstrapAdmin := identity.Principal{
		AccountID:       "11111111-1111-1111-1111-111111111111",
		Role:            identity.RoleAdmin,
		Status:          identity.StatusActive,
		CredentialState: identity.CredentialChangeRequired,
	}

	r, _ := authzRouter(t, fixedPrincipals{principal: bootstrapAdmin})
	protectedRoutes := derivedProtectedRoutes(r)

	if len(protectedRoutes) == 0 {
		t.Fatal("no protected routes derived from router; this test would pass vacuously")
	}

	for _, route := range protectedRoutes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			r, buf := authzRouter(t, fixedPrincipals{principal: bootstrapAdmin})

			var body []byte
			if route.method == http.MethodPost {
				body = []byte(`{"kind":"VIDEO","content_type":"video/mp4","size_bytes":1}`)
			}
			req := newAuthenticatedRequest(route.method, route.path, body)
			rec := do(r, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403 (body %s)", rec.Code, rec.Body.String())
			}

			p := assertProblemEnvelope(t, rec)
			if p.Code != "NOT_AUTHORIZED" {
				t.Errorf("code = %q, want NOT_AUTHORIZED", p.Code)
			}
			bodyStr := rec.Body.String()
			for _, leak := range []string{
				"PASSWORD_CHANGE_REQUIRED", "CHANGE_REQUIRED", "bootstrap",
				"ADMIN", "suspended", "credential",
			} {
				if strings.Contains(bodyStr, leak) {
					t.Errorf("response leaked policy state %q: %s", leak, bodyStr)
				}
			}

			assertDenyLogged(t, buf, "PASSWORD_CHANGE_REQUIRED")
		})
	}
}

// TestRestrictedPrincipalReachesOnlyThePasswordChangeRoute is the other half of
// the test above, and the one the launch defect needed.
//
// Proving that a CHANGE_REQUIRED Administrator is refused everywhere is only
// half a policy. §4.5 grants it PASSWORD_CHANGE precisely so the restriction is
// escapable, and before this route existed it was not: the bootstrap
// Administrator authenticated, was refused every screen, and had nowhere to go.
// So the same principal, on the same router, must reach this one route.
func TestRestrictedPrincipalReachesOnlyThePasswordChangeRoute(t *testing.T) {
	bootstrapAdmin := identity.Principal{
		AccountID:       "11111111-1111-1111-1111-111111111111",
		Role:            identity.RoleAdmin,
		Status:          identity.StatusActive,
		CredentialState: identity.CredentialChangeRequired,
	}

	r, buf := authzRouter(t, fixedPrincipals{principal: bootstrapAdmin})
	rec := do(r, newAuthenticatedRequest(
		http.MethodPost, "/api/v1/password-changes",
		[]byte(`{"current_password":"the temporary one","new_password":"a replacement passphrase 9"}`),
	))

	if rec.Code == http.StatusForbidden {
		t.Fatalf("the one route that clears CHANGE_REQUIRED was refused to a "+
			"CHANGE_REQUIRED principal, which makes the state terminal: %s", rec.Body.String())
	}
	if strings.Contains(buf.String(), string(identity.DenyPasswordChangeRequired)) {
		t.Errorf("the password-change route logged a PASSWORD_CHANGE_REQUIRED denial: %s", buf.String())
	}

	// And the grant is specific, not a hole: the same principal on the same
	// router is still refused an ordinary Admin route.
	adminRec := do(r, newAuthenticatedRequest(http.MethodGet, "/api/v1/admin/ping", nil))
	if adminRec.Code != http.StatusForbidden {
		t.Fatalf("restricted Admin reached an ADMIN_OPERATIONS route: status %d", adminRec.Code)
	}
}

// The route must not become an unauthenticated password-reset surface. It
// changes a credential, so a caller that cannot prove a session gets nothing —
// checked before any principal is resolved or any body is trusted.
func TestPasswordChangeRouteRefusesAnUnauthenticatedCaller(t *testing.T) {
	r, _ := authzRouter(t, fixedPrincipals{err: identity.ErrPrincipalNotFound})

	request := httptest.NewRequest(http.MethodPost, "/api/v1/password-changes",
		bytes.NewReader([]byte(`{"current_password":"a","new_password":"b"}`)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://alshimy.example")

	rec := do(r, request)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 for a request carrying no session", rec.Code)
	}
}

// The admin role check answers 204 to an active admin and refuses a student
// with the same uniform 403 every capability denial uses (research R13).
func TestSuspendedAccountIsDeniedOnRealProtectedRoutes(t *testing.T) {
	suspended := identity.Principal{
		AccountID:       "11111111-1111-1111-1111-111111111111",
		Role:            identity.RoleAdmin,
		Status:          identity.StatusSuspended,
		CredentialState: identity.CredentialActive,
	}

	r, _ := authzRouter(t, fixedPrincipals{principal: suspended})
	protectedRoutes := derivedProtectedRoutes(r)

	for _, route := range protectedRoutes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			r, buf := authzRouter(t, fixedPrincipals{principal: suspended})
			var body []byte
			if route.method == http.MethodPost {
				body = []byte(`{"kind":"VIDEO","content_type":"video/mp4","size_bytes":1}`)
			}
			req := newAuthenticatedRequest(route.method, route.path, body)
			rec := do(r, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", rec.Code)
			}
			assertDenyLogged(t, buf, "ACCOUNT_SUSPENDED")
		})
	}
}

// SC-007: a student is refused every admin data route, not only the ping.
// Every capability-protected route is swept with an active student whose
// password needs no change, so the only reason left to refuse is the role.
func TestStudentIsDeniedOnEveryProtectedRoute(t *testing.T) {
	student := identity.Principal{
		AccountID:       "22222222-2222-2222-2222-222222222222",
		Role:            identity.RoleStudent,
		Status:          identity.StatusActive,
		CredentialState: identity.CredentialActive,
	}

	r, _ := authzRouter(t, fixedPrincipals{principal: student})
	protectedRoutes := derivedProtectedRoutes(r)
	if len(protectedRoutes) == 0 {
		t.Fatal("no protected route was derived from the mounted router")
	}

	for _, route := range protectedRoutes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			r, buf := authzRouter(t, fixedPrincipals{principal: student})
			var body []byte
			if route.method == http.MethodPost {
				body = []byte(`{"kind":"VIDEO","content_type":"video/mp4","size_bytes":1}`)
			}
			rec := do(r, newAuthenticatedRequest(route.method, route.path, body))

			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403 (body %s)", rec.Code, rec.Body.String())
			}
			if p := assertProblemEnvelope(t, rec); p.Code != "NOT_AUTHORIZED" {
				t.Errorf("code = %q, want NOT_AUTHORIZED", p.Code)
			}
			assertDenyLogged(t, buf, "ROLE_LACKS_CAPABILITY")
		})
	}
}

// SC-007: a caller with no session is refused every admin data route with 401,
// before any principal is resolved. The resolver would hand back an active
// admin, so a route that skipped the session check would answer instead.
func TestSignedOutCallerIsDeniedOnEveryProtectedRoute(t *testing.T) {
	admin := identity.Principal{
		AccountID:       "11111111-1111-1111-1111-111111111111",
		Role:            identity.RoleAdmin,
		Status:          identity.StatusActive,
		CredentialState: identity.CredentialActive,
	}

	r, _ := authzRouter(t, fixedPrincipals{principal: admin})
	protectedRoutes := derivedProtectedRoutes(r)
	if len(protectedRoutes) == 0 {
		t.Fatal("no protected route was derived from the mounted router")
	}

	for _, route := range protectedRoutes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			r, _ := authzRouter(t, fixedPrincipals{principal: admin})
			var req *http.Request
			if route.method == http.MethodPost {
				req = httptest.NewRequest(route.method, route.path,
					bytes.NewReader([]byte(`{"kind":"VIDEO","content_type":"video/mp4","size_bytes":1}`)))
				req.Header.Set("Content-Type", "application/json")
			} else {
				req = httptest.NewRequest(route.method, route.path, nil)
			}
			req.Header.Set("Origin", "https://alshimy.example")

			rec := do(r, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401 (body %s)", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestUnknownPrincipalIsDenied(t *testing.T) {
	r, buf := authzRouter(t, fixedPrincipals{err: identity.ErrPrincipalNotFound})

	req := newAuthenticatedRequest(http.MethodGet, "/api/v1/admin/ping", nil)
	rec := do(r, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	assertDenyLogged(t, buf, "PRINCIPAL_NOT_FOUND")
}

func TestPrincipalResolutionFailureIsAFaultNotADenial(t *testing.T) {
	r, buf := authzRouter(t, fixedPrincipals{
		err: errors.New(`pq: duplicate key value violates unique constraint "videos_lesson_id_key"`),
	})

	req := newAuthenticatedRequest(http.MethodGet, "/api/v1/admin/ping", nil)
	rec := do(r, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if p := assertProblemEnvelope(t, rec); p.Code != "INTERNAL_ERROR" {
		t.Errorf("code = %q, want INTERNAL_ERROR", p.Code)
	}

	logged := buf.String()
	if !strings.Contains(logged, "authorization_fault") {
		t.Errorf("expected an authorization_fault log line, got %s", logged)
	}
	if strings.Contains(logged, "authorization_denied") {
		t.Error("a resolution fault was logged as a denial")
	}
}

func assertDenyLogged(t *testing.T, buf *syncBuffer, wantReason string) {
	t.Helper()

	var found bool
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue
		}
		if rec["msg"] != "authorization_denied" {
			continue
		}
		found = true

		if rec["deny_reason"] != wantReason {
			t.Errorf("deny_reason = %v, want %q", rec["deny_reason"], wantReason)
		}
		if rec["capability"] == nil || rec["capability"] == "" {
			t.Error("the denial log has no capability")
		}
		for _, forbidden := range []string{"account_id", "principal", "email"} {
			if _, present := rec[forbidden]; present {
				t.Errorf("the denial log carries %q", forbidden)
			}
		}
	}

	if !found {
		t.Errorf("no authorization_denied line was logged; got %s", buf.String())
	}
}

func TestRouterRefusesToBuildWithoutAPrincipalResolver(t *testing.T) {
	cfg, err := config.LoadFrom(config.MapLookup(map[string]string{
		"APP_ENV": "development", "REDIS_ADDR": "localhost:6379",
		"S3_ENDPOINT": "http://localhost:9000", "S3_BUCKET": "alshimy-test",
	}), config.MapSecretResolver{
		"DATABASE_URL": "postgres://x", "S3_ACCESS_KEY": "a", "S3_SECRET_KEY": "b",
	})
	if err != nil {
		t.Fatalf("config: %v", err)
	}

	logger := logging.New(&syncBuffer{}, "alshimy-api-test", "development", logging.LevelFromString("info"))
	reporter := health.New(time.Second)

	if _, err := NewRouter(cfg, logger, reporter, fakeAuth{}, nil); err == nil {
		t.Fatal("a router was built with no principal resolver")
	}
}
