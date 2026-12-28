package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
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
	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/dashboard"
	"github.com/Owlah2025/alshimy/backend/internal/exams"
	"github.com/Owlah2025/alshimy/backend/internal/health"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/listening"
	"github.com/Owlah2025/alshimy/backend/internal/live"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
	"github.com/Owlah2025/alshimy/backend/internal/publicsite"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
	"github.com/Owlah2025/alshimy/backend/internal/schedule"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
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
	// No handler of these tests reaches the database: this address refuses.
	pool, err := pgxpool.New(context.Background(), "postgres://alshimy:alshimy@127.0.0.1:1/alshimy?sslmode=disable")
	if err != nil {
		t.Fatalf("constructing lazy media pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return productionRouter(t, pool, principals, session, authenticator)
}

func productionRouter(
	t *testing.T,
	pool *pgxpool.Pool,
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
		HumanCheck:          testHumanCheck(t),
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
		"student-registrations", "email-verification-codes", "email-verification-code-resends",
		"password-reset-requests", "password-reset-codes", "password-resets",
	} {
		admissionPolicies[endpoint] = ratelimit.AdmissionPolicy(endpoint)
	}
	admissionPolicies["session-bootstrap"] = ratelimit.DevelopmentAnonymousBootstrapPolicy()

	admissionFoundation, err := NewAdmissionFoundation(AdmissionFoundationOptions{
		HumanCheck:          testHumanCheck(t),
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

	publicURL := func(key string) string { return "https://media.example/" + key }
	contentService, err := content.NewService(content.Options{DB: pool, PublicURL: publicURL})
	if err != nil {
		t.Fatalf("creating content service: %v", err)
	}
	contentFoundation, err := NewContentFoundation(contentService, limiter)
	if err != nil {
		t.Fatalf("creating content foundation: %v", err)
	}

	settingsService, err := settings.NewService(pool)
	if err != nil {
		t.Fatalf("creating settings service: %v", err)
	}
	settingsFoundation, err := NewSettingsFoundation(settingsService, "")
	if err != nil {
		t.Fatalf("creating settings foundation: %v", err)
	}

	scheduleService, err := schedule.NewService(pool)
	if err != nil {
		t.Fatalf("creating schedule service: %v", err)
	}
	scheduleFoundation, err := NewScheduleFoundation(scheduleService)
	if err != nil {
		t.Fatalf("creating schedule foundation: %v", err)
	}

	publicStore, err := publicsite.NewStore(pool, publicURL)
	if err != nil {
		t.Fatalf("creating public store: %v", err)
	}
	liveService, err := live.NewService(live.Options{DB: pool})
	if err != nil {
		t.Fatalf("creating live service: %v", err)
	}
	promos, err := live.NewPromos(pool, contentService)
	if err != nil {
		t.Fatalf("creating announcements: %v", err)
	}
	liveFoundation, err := NewLiveFoundation(liveService, promos)
	if err != nil {
		t.Fatalf("creating live foundation: %v", err)
	}
	publicFoundation, err := NewPublicFoundation(publicStore, scheduleService, settingsService, liveService, promos, limiter)
	if err != nil {
		t.Fatalf("creating public foundation: %v", err)
	}

	links, err := questions.NewLinks(config.NewSecret(strings.Repeat("5a", 32)))
	if err != nil {
		t.Fatalf("creating the links of questions: %v", err)
	}
	questionService, err := questions.NewService(pool, links, storedRecordings{})
	if err != nil {
		t.Fatalf("creating question service: %v", err)
	}
	bot, err := questions.NewBot(pool, links, "https://alshimy.example")
	if err != nil {
		t.Fatalf("creating the bot: %v", err)
	}
	questionFoundation, err := NewQuestionFoundation(questionService, bot, testWebhookSecret)
	if err != nil {
		t.Fatalf("creating question foundation: %v", err)
	}

	dashboardService, err := dashboard.NewService(dashboard.Options{
		DB: pool, Films: contentService, Live: liveService, Promos: promos, Site: publicStore,
	})
	if err != nil {
		t.Fatalf("creating the dashboard: %v", err)
	}
	dashboardFoundation, err := NewDashboardFoundation(dashboardService)
	if err != nil {
		t.Fatalf("creating dashboard foundation: %v", err)
	}

	mails, err := outbox.NewWriter("test-v1", bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("creating the outbox: %v", err)
	}
	codes, err := identity.NewEmailCodes(identity.EmailCodesOptions{
		Pool: pool, Outbox: mails, Pepper: config.NewSecret(strings.Repeat("p", 32)), TTL: 10 * time.Minute, Now: time.Now, Random: rand.Reader,
	})
	if err != nil {
		t.Fatalf("creating the codes: %v", err)
	}
	students, err := identity.NewStudents(pool, codes)
	if err != nil {
		t.Fatalf("creating the students: %v", err)
	}
	progress, err := listening.NewStore(pool, publicURL)
	if err != nil {
		t.Fatalf("creating the listening: %v", err)
	}
	examService, err := exams.NewService(pool)
	if err != nil {
		t.Fatalf("creating the exams: %v", err)
	}
	studentFoundation, err := NewStudentFoundation(StudentFoundationOptions{Students: students, Listening: progress, Exams: examService, Limiter: limiter, Fresh: 10 * time.Minute})
	if err != nil {
		t.Fatalf("creating student foundation: %v", err)
	}

	examFoundation, err := NewExamFoundation(examService)
	if err != nil {
		t.Fatalf("creating exam foundation: %v", err)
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
		WithContentFoundation(contentFoundation),
		WithSettingsFoundation(settingsFoundation),
		WithScheduleFoundation(scheduleFoundation),
		WithLiveFoundation(liveFoundation),
		WithPublicFoundation(publicFoundation),
		WithQuestionFoundation(questionFoundation),
		WithDashboardFoundation(dashboardFoundation),
		WithStudentFoundation(studentFoundation),
		WithExamFoundation(examFoundation),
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
	"GET /healthz":                       {Method: http.MethodGet, Path: "/healthz", Class: ClassAnonymous},
	"GET /readyz":                        {Method: http.MethodGet, Path: "/readyz", Class: ClassAnonymous},
	"GET /api/v1/session/bootstrap":      {Method: http.MethodGet, Path: "/api/v1/session/bootstrap", Class: ClassAnonymous},
	"POST /api/v1/student-registrations": {Method: http.MethodPost, Path: "/api/v1/student-registrations", Class: ClassAnonymous},
	// Proving a verification code is an anonymous request that *produces* a
	// session. It is classed anonymous because that is the authority the caller
	// carries when it arrives; the session it returns is the outcome, not the
	// admission requirement.
	"POST /api/v1/email-verification-codes":        {Method: http.MethodPost, Path: "/api/v1/email-verification-codes", Class: ClassAnonymous},
	"POST /api/v1/email-verification-code-resends": {Method: http.MethodPost, Path: "/api/v1/email-verification-code-resends", Class: ClassAnonymous},
	"POST /api/v1/password-reset-requests":         {Method: http.MethodPost, Path: "/api/v1/password-reset-requests", Class: ClassAnonymous},
	"POST /api/v1/password-reset-codes":            {Method: http.MethodPost, Path: "/api/v1/password-reset-codes", Class: ClassAnonymous},
	"POST /api/v1/password-resets":                 {Method: http.MethodPost, Path: "/api/v1/password-resets", Class: ClassAnonymous},
	"POST /api/v1/sessions":                        {Method: http.MethodPost, Path: "/api/v1/sessions", Class: ClassAnonymous},

	// What the header, menu and footer print on every public page (spec 002).
	"GET /api/v1/site-settings": {Method: http.MethodGet, Path: "/api/v1/site-settings", Class: ClassAnonymous},

	// The public pages (spec 003). What they may answer is swept separately, in
	// public_sweep_test.go.
	"GET /api/v1/home":                         {Method: http.MethodGet, Path: "/api/v1/home", Class: ClassAnonymous},
	"GET /api/v1/live":                         {Method: http.MethodGet, Path: "/api/v1/live", Class: ClassAnonymous},
	"GET /api/v1/categories":                   {Method: http.MethodGet, Path: "/api/v1/categories", Class: ClassAnonymous},
	"GET /api/v1/categories/:slug":             {Method: http.MethodGet, Path: "/api/v1/categories/:slug", Class: ClassAnonymous},
	"GET /api/v1/lectures":                     {Method: http.MethodGet, Path: "/api/v1/lectures", Class: ClassAnonymous},
	"GET /api/v1/lectures/:slug":               {Method: http.MethodGet, Path: "/api/v1/lectures/:slug", Class: ClassAnonymous},
	"GET /api/v1/series":                       {Method: http.MethodGet, Path: "/api/v1/series", Class: ClassAnonymous},
	"GET /api/v1/exams":                        {Method: http.MethodGet, Path: "/api/v1/exams", Class: ClassAnonymous},
	"GET /api/v1/exams/:slug":                  {Method: http.MethodGet, Path: "/api/v1/exams/:slug", Class: ClassAnonymous},
	"GET /api/v1/series/:slug":                 {Method: http.MethodGet, Path: "/api/v1/series/:slug", Class: ClassAnonymous},
	"GET /api/v1/series/:slug/lessons":         {Method: http.MethodGet, Path: "/api/v1/series/:slug/lessons", Class: ClassAnonymous},
	"GET /api/v1/series/:slug/index":           {Method: http.MethodGet, Path: "/api/v1/series/:slug/index", Class: ClassAnonymous},
	"GET /api/v1/series/:slug/lessons/:number": {Method: http.MethodGet, Path: "/api/v1/series/:slug/lessons/:number", Class: ClassAnonymous},
	"GET /api/v1/schedule":                     {Method: http.MethodGet, Path: "/api/v1/schedule", Class: ClassAnonymous},
	"GET /api/v1/about":                        {Method: http.MethodGet, Path: "/api/v1/about", Class: ClassAnonymous},
	// Asking the sheikh (spec 006). All belong to people without an account.
	"GET /api/v1/public-questions":         {Method: http.MethodGet, Path: "/api/v1/public-questions", Class: ClassAnonymous},
	"GET /api/v1/public-questions/search":  {Method: http.MethodGet, Path: "/api/v1/public-questions/search", Class: ClassAnonymous},
	"GET /api/v1/public-questions/:number": {Method: http.MethodGet, Path: "/api/v1/public-questions/:number", Class: ClassAnonymous},
	"GET /api/v1/ask":                      {Method: http.MethodGet, Path: "/api/v1/ask", Class: ClassAnonymous},
	"POST /api/v1/questions":               {Method: http.MethodPost, Path: "/api/v1/questions", Class: ClassAnonymous},
	"POST /api/v1/questions/similar":       {Method: http.MethodPost, Path: "/api/v1/questions/similar", Class: ClassAnonymous},
	// The private page of a question. Its link is the right to see it.
	"GET /api/v1/question-track":       {Method: http.MethodGet, Path: "/api/v1/question-track", Class: ClassAnonymous},
	"GET /api/v1/question-track/voice": {Method: http.MethodGet, Path: "/api/v1/question-track/voice", Class: ClassAnonymous},
	// Telegram has no account. The secret in its header stands before everything (telegram_webhook_integration_test.go).
	"POST /api/v1/telegram/webhook": {Method: http.MethodPost, Path: "/api/v1/telegram/webhook", Class: ClassAnonymous},
	// Counts that a lesson began to play, and nothing about who listens.
	"POST /api/v1/plays":             {Method: http.MethodPost, Path: "/api/v1/plays", Class: ClassAnonymous},
	"GET /api/v1/sitemap":            {Method: http.MethodGet, Path: "/api/v1/sitemap", Class: ClassAnonymous},
	"GET /api/v1/search":             {Method: http.MethodGet, Path: "/api/v1/search", Class: ClassAnonymous},
	"GET /api/v1/items/:id/playback": {Method: http.MethodGet, Path: "/api/v1/items/:id/playback", Class: ClassAnonymous},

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

	// The password once more. Like the password change it is about the caller's
	// own session, so a restricted admin may use it.
	"POST /api/v1/session-confirmations": {Method: http.MethodPost, Path: "/api/v1/session-confirmations", Class: ClassAuthenticatedSessionLifecycle},

	// Where the caller's own account is signed in (spec 009), for students too
	// since spec 007. The sweeps still refuse a restricted admin, a stopped account
	// and a signed-out caller here as on every admin route.
	"GET /api/v1/sessions":    {Method: http.MethodGet, Path: "/api/v1/sessions", Class: ClassOwnershipProtected},
	"DELETE /api/v1/sessions": {Method: http.MethodDelete, Path: "/api/v1/sessions", Class: ClassOwnershipProtected},
}

// adminRoutePrefix is where every admin route lives. A route under it is
// protected by definition: the sweeps below cover it from the moment it is
// mounted, without a row anyone could forget to write (FR-020, SC-005).
const adminRoutePrefix = "/api/v1/admin/"

func isAdminRoute(path string) bool { return strings.HasPrefix(path, adminRoutePrefix) }

// studentRoutePrefix is where everything of a student lives (spec 007). Its own
// sweep is in student_sweep_test.go.
const studentRoutePrefix = "/api/v1/me"

func isStudentRoute(path string) bool {
	return path == studentRoutePrefix || strings.HasPrefix(path, studentRoutePrefix+"/")
}

// belongsToAStudent says which protected routes a student may use: those under
// /me, and the ones about the own account that admins use too. An admin route is
// never one of them.
func belongsToAStudent(method, path string) bool {
	return !isAdminRoute(path) && (isStudentRoute(path) || expectedRouteMatrix[method+" "+path].Class == ClassOwnershipProtected)
}

func derivedProtectedRoutes(r *gin.Engine) []struct{ method, path string } {
	var result []struct{ method, path string }
	for _, rt := range r.Routes() {
		entry, classified := expectedRouteMatrix[rt.Method+" "+rt.Path]
		if !isAdminRoute(rt.Path) && classified &&
			(entry.Class == ClassAnonymous || entry.Class == ClassAuthenticatedSessionLifecycle) {
			continue
		}
		result = append(result, struct{ method, path string }{
			method: rt.Method,
			path:   materializeRouteParameters(rt.Path, "route-99"),
		})
	}
	return result
}

// The sweeps are only as good as the list they walk: every mounted admin route
// is on it, and so is a route nobody classified.
func TestProtectedRouteSweepCoversEveryAdminRoute(t *testing.T) {
	r, _ := authzRouter(t, fixedPrincipals{})
	mounted, ofStudents := 0, 0
	for _, rt := range r.Routes() {
		if isAdminRoute(rt.Path) {
			mounted++
		}
		if isStudentRoute(rt.Path) {
			ofStudents++
		}
	}
	if mounted < 2 || ofStudents < 2 {
		t.Fatalf("only %d admin routes and %d of students are mounted; the sweeps would prove almost nothing", mounted, ofStudents)
	}
	protectedElsewhere := 0
	for _, entry := range expectedRouteMatrix {
		if entry.Class == ClassCapabilityProtected || entry.Class == ClassOwnershipProtected {
			protectedElsewhere++
		}
	}
	if swept := len(derivedProtectedRoutes(r)); swept != mounted+ofStudents+protectedElsewhere {
		t.Fatalf("the sweeps cover %d routes; %d admin routes, %d of students and %d others are protected", swept, mounted, ofStudents, protectedElsewhere)
	}

	open := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	r.POST("/api/v1/admin/forgotten/:id", open)
	r.GET("/api/v1/forgotten", open)
	found := make(map[string]bool)
	for _, route := range derivedProtectedRoutes(r) {
		found[route.method+" "+route.path] = true
	}
	for _, route := range []string{"POST /api/v1/admin/forgotten/route-99", "GET /api/v1/forgotten"} {
		if !found[route] {
			t.Errorf("a newly mounted %q would not be swept", route)
		}
	}
}

func TestAuthorizationMatrixMatchesMountedRouter(t *testing.T) {
	r, _ := authzRouter(t, fixedPrincipals{})
	routes := r.Routes()

	mountedMap := make(map[string]bool)
	for _, rt := range routes {
		key := rt.Method + " " + rt.Path
		mountedMap[key] = true
		_, classified := expectedRouteMatrix[key]
		if isAdminRoute(rt.Path) {
			// An admin route is never given a class: a row could only weaken it.
			if classified {
				t.Fatalf("admin route %s has an authorization matrix row", key)
			}
			continue
		}
		if isStudentRoute(rt.Path) {
			// Like an admin route: a row could only weaken it. student_sweep_test.go
			// has their table.
			if classified {
				t.Fatalf("student route %s has an authorization matrix row", key)
			}
			continue
		}
		if !classified {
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
	var protectedRoutes []struct{ method, path string }
	for _, route := range derivedProtectedRoutes(r) {
		if !belongsToAStudent(route.method, route.path) {
			protectedRoutes = append(protectedRoutes, route)
		}
	}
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

// Every admin request that changes something is refused, before its handler,
// when it does not come from the site's own pages: a foreign or missing Origin,
// or a CSRF token that is missing, malformed or another session's. The caller
// is an active admin, so nothing else can be the reason.
func TestEveryAdminMutationRequiresOriginAndSessionCSRF(t *testing.T) {
	admin := identity.Principal{
		AccountID:       "11111111-1111-1111-1111-111111111111",
		Role:            identity.RoleAdmin,
		Status:          identity.StatusActive,
		CredentialState: identity.CredentialActive,
	}
	anotherSessionsToken := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x42}, 32))
	cases := []struct {
		name   string
		change func(*http.Request)
		code   string
	}{
		{"missing origin", func(r *http.Request) { r.Header.Del("Origin") }, "ORIGIN_NOT_ALLOWED"},
		{"foreign origin", func(r *http.Request) { r.Header.Set("Origin", "https://attacker.example") }, "ORIGIN_NOT_ALLOWED"},
		{"missing token", func(r *http.Request) { r.Header.Del("X-CSRF-Token") }, "CSRF_FAILED"},
		{"malformed token", func(r *http.Request) { r.Header.Set("X-CSRF-Token", "malformed") }, "CSRF_FAILED"},
		{"another session's token", func(r *http.Request) { r.Header.Set("X-CSRF-Token", anotherSessionsToken) }, "CSRF_FAILED"},
	}

	r, _ := authzRouter(t, fixedPrincipals{principal: admin})
	swept := 0
	for _, route := range derivedProtectedRoutes(r) {
		if route.method == http.MethodGet {
			continue
		}
		swept++
		for _, tc := range cases {
			t.Run(route.method+" "+route.path+"/"+tc.name, func(t *testing.T) {
				req := newAuthenticatedRequest(route.method, route.path, []byte(`{}`))
				tc.change(req)
				rec := do(r, req)
				if rec.Code != http.StatusForbidden {
					t.Fatalf("status = %d, want 403 (body %s)", rec.Code, rec.Body.String())
				}
				if p := assertProblemEnvelope(t, rec); p.Code != tc.code {
					t.Errorf("code = %q, want %q", p.Code, tc.code)
				}
			})
		}
	}
	if swept == 0 {
		t.Fatal("no admin mutation was derived from the mounted router")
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

func testRouterParts(t *testing.T) (*config.Config, *logging.Logger, *health.Reporter) {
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

	return cfg, logging.New(&syncBuffer{}, "alshimy-api-test", "development", logging.LevelFromString("info")), health.New(time.Second)
}

func TestRouterRefusesToBuildWithoutAPrincipalResolver(t *testing.T) {
	cfg, logger, reporter := testRouterParts(t)
	if _, err := NewRouter(cfg, logger, reporter, fakeAuth{}, nil); err == nil {
		t.Fatal("a router was built with no principal resolver")
	}
}
