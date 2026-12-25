package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/humancheck"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
)

// checkedForms are the four forms that anyone can send, with a body that each
// of them accepts.
var checkedForms = []struct {
	path   string
	action humancheck.Action
	body   string
}{
	{"/api/v1/sessions", humancheck.ActionSignIn, `{"email":"visitor@example.com","password":"correct password"}`},
	{"/api/v1/student-registrations", humancheck.ActionSignUp, `{"full_name":"نورة أحمد محمود","email":"visitor@example.com","password":"correct horse battery staple"}`},
	{"/api/v1/password-reset-requests", humancheck.ActionReset, `{"email":"visitor@example.com"}`},
	{"/api/v1/questions", humancheck.ActionAsk, `{"request_id":"6b1f0f7e-4a57-4c0e-9d0a-111111111111","email":"visitor@example.com","body":"سؤال تجريبي عن الصلاة","channel":"email"}`},
}

type countingStore struct {
	allowed bool
	asked   int
}

func (s *countingStore) Decide(context.Context, []ratelimit.Entry) (bool, error) {
	s.asked++
	return s.allowed, nil
}

type countingAdmissions struct {
	fakeAdmissionService
	calls int
}

func (s *countingAdmissions) RegisterStudent(ctx context.Context, r identity.StudentRegistration) (identity.VerificationChallenge, error) {
	s.calls++
	return s.fakeAdmissionService.RegisterStudent(ctx, r)
}

type countingQuestions struct {
	refusingQuestions
	asked []questions.Submission
}

func (s *countingQuestions) Ask(_ context.Context, input questions.Submission) (questions.Receipt, error) {
	s.asked = append(s.asked, input)
	return questions.Receipt{Code: "Q-7K3M9", Track: "track-canary", LeftToday: 1}, nil
}

// checkedSite is the four forms with everything around the check counted.
type checkedSite struct {
	router     *gin.Engine
	log        *syncBuffer
	checker    *countingChecker
	checks     *countingStore // the limit of checks
	routes     *countingStore // the limits of the routes
	admissions *countingAdmissions
	recoveries *fakeRecoveryService
	sessions   *fakeSessionRepository
	questions  *countingQuestions
}

func (s *checkedSite) handled() int {
	return s.admissions.calls + s.recoveries.requests + s.sessions.loginCalls + len(s.questions.asked)
}

func newCheckedSite(t *testing.T, outcome humancheck.Outcome) *checkedSite {
	t.Helper()
	session, credential, csrf := sessionFixture()
	site := &checkedSite{
		log: &syncBuffer{}, checker: &countingChecker{outcome: outcome},
		checks: &countingStore{allowed: true}, routes: &countingStore{allowed: true},
		admissions: &countingAdmissions{}, recoveries: &fakeRecoveryService{},
		sessions:  &fakeSessionRepository{loginGrant: identity.SessionGrant{Session: session, Credential: credential, CSRFToken: csrf}},
		questions: &countingQuestions{},
	}
	limiter := func(store ratelimit.Store) *ratelimit.Limiter {
		made, err := ratelimit.New(store, bytes.Repeat([]byte{0x31}, 32), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return made
	}
	check, err := NewHumanCheck(HumanCheckOptions{
		Checker: site.checker, SiteKey: "site-key", Limiter: limiter(site.checks),
	})
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := NewSessionFoundation(SessionFoundationOptions{
		PublicOrigin: "https://alshimy.example", CookieSigningKey: bytes.Repeat([]byte("a"), 32),
		AnonymousCSRFKey: bytes.Repeat([]byte("b"), 32), AnonymousSessionTTL: time.Hour,
		Repository: site.sessions, Compromised: testCompromisedSource(t), HumanCheck: check,
		Limiter: limiter(site.routes), EndpointPolicies: testSessionEndpointPolicies(),
	})
	if err != nil {
		t.Fatal(err)
	}
	policies := map[string]ratelimit.Policy{"session-bootstrap": ratelimit.DevelopmentAnonymousBootstrapPolicy()}
	for _, endpoint := range []string{
		"student-registrations", "email-verification-codes", "email-verification-code-resends",
		"password-reset-requests", "password-reset-codes", "password-resets",
	} {
		policies[endpoint] = ratelimit.AdmissionPolicy(endpoint)
	}
	admission, err := NewAdmissionFoundation(AdmissionFoundationOptions{
		PublicOrigin: "https://alshimy.example", CookieSigningKey: bytes.Repeat([]byte("a"), 32),
		CSRFKey: bytes.Repeat([]byte("b"), 32), AnonymousSessionTTL: time.Hour,
		Service: site.admissions, HumanCheck: check, Limiter: limiter(site.routes), EndpointPolicies: policies,
	})
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := NewRecoveryFoundation(RecoveryFoundationOptions{Admission: admission, Recovery: site.recoveries})
	if err != nil {
		t.Fatal(err)
	}
	logger := logging.New(site.log, "alshimy-api-test", "development", logging.LevelFromString("info"))
	site.router = gin.New()
	site.router.Use(requestIDMiddleware(), requestLogger(logger))
	v1 := site.router.Group("/api/v1")
	mountSessionRoutes(v1, sessions, fakeAuth{}, fixedPrincipals{}, logger, site.recoveries.EmailUntil)
	mountStudentAdmissionRoutes(v1, admission)
	mountRecoveryRoutes(v1, recovery)
	mountQuestionRoutes(v1, &QuestionFoundation{service: site.questions}, admission)
	return site
}

// formRequest is what a browser sends: with the cookie and the form protection
// that the bootstrap gave it, and a token of the human check.
func formRequest(t *testing.T, router *gin.Engine, path, body string) *http.Request {
	t.Helper()
	cookie, csrf := bootstrapAdmissionBrowser(t, router)
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://alshimy.example")
	request.Header.Set(csrfHeaderName, csrf)
	request.Header.Set(humanCheckHeaderName, "token-canary")
	request.AddCookie(cookie)
	return request
}

// The order of specs/009-deployment/contracts/http-api.md. Each step stops the
// request before the next one is asked.
func TestAFormAsksInTheOrderOfTheContract(t *testing.T) {
	for _, form := range checkedForms {
		t.Run(strings.TrimPrefix(form.path, "/api/v1/"), func(t *testing.T) {
			for _, step := range []struct {
				name    string
				change  func(*checkedSite, *http.Request)
				body    string
				status  int
				code    string
				limited int // how often the limit of checks was asked
				checked int
				routed  int
				handled int
			}{
				{name: "a broken body", body: `{"email":`, status: 400, code: "MALFORMED_REQUEST"},
				{name: "an old form token", change: func(_ *checkedSite, r *http.Request) { r.Header.Set(csrfHeaderName, "old") },
					status: 403, code: "CSRF_VALIDATION_FAILED"},
				{name: "too many checks", change: func(s *checkedSite, _ *http.Request) { s.checks.allowed = false },
					status: 429, code: "RATE_LIMITED", limited: 1},
				{name: "a refused check", change: func(s *checkedSite, _ *http.Request) { s.checker.outcome = humancheck.Refused },
					status: 403, code: "HUMAN_CHECK_FAILED", limited: 1, checked: 1},
				{name: "too many tries", change: func(s *checkedSite, _ *http.Request) { s.routes.allowed = false },
					status: 429, code: "RATE_LIMITED", limited: 1, checked: 1, routed: 1},
				{name: "a person", limited: 1, checked: 1, routed: 1, handled: 1},
			} {
				t.Run(step.name, func(t *testing.T) {
					site := newCheckedSite(t, humancheck.Passed)
					body := form.body
					if step.body != "" {
						body = step.body
					}
					request := formRequest(t, site.router, form.path, body)
					if step.change != nil {
						step.change(site, request)
					}
					site.checks.asked, site.routes.asked = 0, 0
					response := httptest.NewRecorder()
					site.router.ServeHTTP(response, request)

					if step.status == 0 {
						if response.Code >= 300 {
							t.Errorf("answer = %d %s", response.Code, response.Body)
						}
					} else {
						if response.Code != step.status {
							t.Errorf("status = %d, want %d", response.Code, step.status)
						}
						if problem := assertProblemEnvelope(t, response); step.status != 400 && problem.Code != step.code {
							t.Errorf("code = %s, want %s", problem.Code, step.code)
						}
						if got := response.Header().Get("Cache-Control"); step.status != 400 && got != "no-store" {
							t.Errorf("Cache-Control = %q", got)
						}
					}
					if site.checks.asked != step.limited || len(site.checker.asked) != step.checked ||
						site.routes.asked != step.routed || site.handled() != step.handled {
						t.Errorf("limit of checks %d, checks %d, limit of the route %d, handler %d; want %d, %d, %d, %d",
							site.checks.asked, len(site.checker.asked), site.routes.asked, site.handled(),
							step.limited, step.checked, step.routed, step.handled)
					}
					for _, asked := range site.checker.asked {
						if want := (checkedToken{"token-canary", form.action, "192.0.2.1"}); asked != want {
							t.Errorf("asked %+v, want %+v", asked, want)
						}
					}
				})
			}
		})
	}
}

// The visitor learns that the check failed or that it could not be made, and
// nothing more. The log says which of the reasons it was, without the token.
func TestTheReasonOfARefusalIsOnlyInTheLog(t *testing.T) {
	ofThisRequest := regexp.MustCompile(`"(request_id|instance)":"[^"]*"`)
	bodies := map[string]string{}
	for outcome, want := range map[humancheck.Outcome]struct {
		status int
		code   string
		retry  string
		level  string
	}{
		humancheck.Missing:       {403, "HUMAN_CHECK_FAILED", "", "WARN"},
		humancheck.Refused:       {403, "HUMAN_CHECK_FAILED", "", "WARN"},
		humancheck.Spent:         {403, "HUMAN_CHECK_FAILED", "", "WARN"},
		humancheck.WrongAction:   {403, "HUMAN_CHECK_FAILED", "", "WARN"},
		humancheck.WrongHost:     {403, "HUMAN_CHECK_FAILED", "", "WARN"},
		humancheck.Unavailable:   {503, "HUMAN_CHECK_UNAVAILABLE", "30", "ERROR"},
		humancheck.Misconfigured: {503, "HUMAN_CHECK_UNAVAILABLE", "30", "ERROR"},
	} {
		site := newCheckedSite(t, outcome)
		request := formRequest(t, site.router, checkedForms[0].path, checkedForms[0].body)
		response := httptest.NewRecorder()
		site.router.ServeHTTP(response, request)

		if problem := assertProblemEnvelope(t, response); response.Code != want.status || problem.Code != want.code {
			t.Errorf("%s: %d %s", outcome, response.Code, problem.Code)
		}
		if got := response.Header().Get("Retry-After"); got != want.retry {
			t.Errorf("%s: Retry-After = %q, want %q", outcome, got, want.retry)
		}
		body := ofThisRequest.ReplaceAllString(response.Body.String(), "")
		if before, ok := bodies[want.code]; ok && before != body {
			t.Errorf("%s: the answer differs from the one for another reason: %s", outcome, body)
		}
		bodies[want.code] = body

		records := site.log.records(t)
		line := records[len(records)-1]
		if line["human_check"] != string(outcome) || line["level"] != want.level || line["admission_failure_stage"] != "HUMAN_CHECK" {
			t.Errorf("%s: logged %+v", outcome, line)
		}
		if strings.Contains(site.log.String(), "canary") {
			t.Errorf("%s: the token is in the log", outcome)
		}
	}
}

func TestTheBootstrapGivesTheSiteKeyInEveryComposition(t *testing.T) {
	check := testHumanCheck(t)
	for name, router := range map[string]*gin.Engine{
		"with sessions":  newCheckedSite(t, humancheck.Passed).router,
		"admission only": mountedAdmissionRouter(t, admissionRateStore{allowed: true}, 64),
		"recovery only":  recoveryOnlyRouter(t, check),
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/session/bootstrap", nil))
		var body struct {
			CSRF  string `json:"csrf_token"`
			Check struct {
				SiteKey string `json:"site_key"`
			} `json:"human_check"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if body.CSRF == "" || (body.Check.SiteKey != "site-key" && body.Check.SiteKey != config.TurnstileTestSiteKey) {
			t.Errorf("%s: bootstrap = %s", name, response.Body)
		}
		if !strings.Contains(response.Body.String(), `"email_until":null`) {
			t.Errorf("%s: the bootstrap does not say that codes go out: %s", name, response.Body)
		}
	}
}

func recoveryOnlyRouter(t *testing.T, check *HumanCheck) *gin.Engine {
	t.Helper()
	limiter, err := ratelimit.New(admissionRateStore{allowed: true}, bytes.Repeat([]byte{0x31}, 32), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := NewAnonymousBoundaryFoundation(AnonymousBoundaryOptions{
		PublicOrigin: "https://alshimy.example", CookieSigningKey: bytes.Repeat([]byte("a"), 32),
		CSRFKey: bytes.Repeat([]byte("b"), 32), AnonymousSessionTTL: time.Hour, HumanCheck: check, Limiter: limiter,
		EndpointPolicies: map[string]ratelimit.Policy{
			"password-reset-requests":         ratelimit.AdmissionPolicy("password-reset-requests"),
			"password-reset-codes":            ratelimit.AdmissionPolicy("password-reset-codes"),
			"email-verification-code-resends": ratelimit.AdmissionPolicy("email-verification-code-resends"),
			"password-resets":                 ratelimit.PasswordResetCompletionPolicy(),
			"session-bootstrap":               ratelimit.DevelopmentAnonymousBootstrapPolicy(),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := NewRecoveryFoundation(RecoveryFoundationOptions{Admission: boundary, Recovery: &fakeRecoveryService{}})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	v1 := router.Group("/api/v1")
	mountAnonymousBootstrap(v1, boundary, recovery.recovery.EmailUntil)
	mountRecoveryRoutes(v1, recovery)
	return router
}

func TestNoFoundationIsBuiltWithoutTheCheck(t *testing.T) {
	limiter, err := ratelimit.New(admissionRateStore{allowed: true}, bytes.Repeat([]byte{0x31}, 32), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	key, other := bytes.Repeat([]byte("a"), 32), bytes.Repeat([]byte("b"), 32)
	if _, err := NewSessionFoundation(SessionFoundationOptions{
		PublicOrigin: "https://alshimy.example", CookieSigningKey: key, AnonymousCSRFKey: other, AnonymousSessionTTL: time.Hour,
		Repository: &fakeSessionRepository{}, Compromised: testCompromisedSource(t), Limiter: limiter,
		EndpointPolicies: testSessionEndpointPolicies(),
	}); err == nil || !strings.Contains(err.Error(), "human check") {
		t.Errorf("sessions: %v", err)
	}
	if _, err := NewAnonymousBoundaryFoundation(AnonymousBoundaryOptions{
		PublicOrigin: "https://alshimy.example", CookieSigningKey: key, CSRFKey: other, AnonymousSessionTTL: time.Hour, Limiter: limiter,
	}); err == nil || !strings.Contains(err.Error(), "human check") {
		t.Errorf("recovery only: %v", err)
	}
	for name, options := range map[string]HumanCheckOptions{
		"no checker":  {SiteKey: "k", Limiter: limiter},
		"no site key": {Checker: &countingChecker{}, Limiter: limiter},
		"no limiter":  {Checker: &countingChecker{}, SiteKey: "k"},
	} {
		if _, err := NewHumanCheck(options); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}

// contractRoutes reads the `POST /…` rows of the two tables in 009's contract:
// the routes with the check, and the ones without it and why.
func contractRoutes(t *testing.T) (checked, exempt map[string]bool) {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../specs/009-deployment/contracts/http-api.md"))
	if err != nil {
		t.Fatal(err)
	}
	section, _, _ := strings.Cut(string(raw), "### Order on such a route")
	with, without, found := strings.Cut(section, "Routes that anyone can call without the check")
	if !found {
		t.Fatal("the contract has no list of routes without the check")
	}
	rows := func(text string) map[string]bool {
		routes := map[string]bool{}
		for _, row := range regexp.MustCompile("(?m)^\\| `POST (/[^`]+)` \\|").FindAllStringSubmatch(text, -1) {
			routes["/api/v1"+row[1]] = true
		}
		return routes
	}
	return rows(with), rows(without)
}

// Every route that changes something and that a visitor without an account can
// call is in one of the two tables of the contract, and the router does what
// the table says. A new form that forgets the check fails here.
func TestEveryAnonymousRouteIsInOneOfTheTwoTables(t *testing.T) {
	checked, exempt := contractRoutes(t)
	if len(checked) != len(checkedForms) || len(exempt) == 0 {
		t.Fatalf("the contract lists %d routes with the check and %d without", len(checked), len(exempt))
	}
	bodies := map[string]string{
		"/api/v1/password-changes":                `{"current_password":"correct password","new_password":"correct horse battery staple"}`,
		"/api/v1/email-verification-codes":        `{"challenge_id":"00000000-0000-0000-0000-000000000001","code":"123456"}`,
		"/api/v1/email-verification-code-resends": `{"challenge_id":"00000000-0000-0000-0000-000000000001"}`,
		"/api/v1/session-confirmations":           `{"password":"correct password"}`,
		"/api/v1/password-reset-codes":            `{"challenge_id":"00000000-0000-0000-0000-000000000001","code":"123456"}`,
		"/api/v1/questions/similar":               `{"text":"سؤال تجريبي"}`,
		"/api/v1/password-resets":                 `{"token":"x","new_password":"correct horse battery staple"}`,
	}
	for _, form := range checkedForms {
		bodies[form.path] = form.body
	}

	router, log := authzRouter(t, fixedPrincipals{})
	seen := 0
	for _, route := range router.Routes() {
		if route.Method == http.MethodGet {
			continue
		}
		request := formRequest(t, router, materializeRouteParameters(route.Path, "1"), bodies[route.Path])
		request.Method = route.Method
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		records := log.records(t)
		check := records[len(records)-1]["human_check"]
		name := route.Method + " " + route.Path
		// The tables hold POST routes; another method on the same path is not in them.
		post := route.Method == http.MethodPost
		switch {
		case post && checked[route.Path]:
			seen++
			if check != string(humancheck.Passed) {
				t.Errorf("%s is served without the check that the contract names: %d %s", name, response.Code, response.Body)
			}
		case post && exempt[route.Path]:
			seen++
			if check != nil {
				t.Errorf("%s asks for the check; the contract says that it does not", name)
			}
		case response.Code != http.StatusUnauthorized && response.Code != http.StatusForbidden:
			t.Errorf("%s answers a visitor without an account with %d and is in neither table of specs/009-deployment/contracts/http-api.md", name, response.Code)
		}
	}
	if seen != len(checked)+len(exempt) {
		t.Errorf("the router has %d of the %d routes in the tables", seen, len(checked)+len(exempt))
	}
}
