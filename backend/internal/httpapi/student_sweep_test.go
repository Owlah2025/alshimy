package httpapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
)

// studentCase is what the sweeps know about one route under /me. A new route
// fails until it is here with its case (FR-046, SC-011).
type studentCase struct {
	// body is one that the route understands; empty for a route without one.
	body string
	// foreign says what is another student's here, and which test asks for it.
	foreign string
}

const (
	anAttempt     = "404, as for an id that was never given (TestTheExamOfAnotherStudent)"
	emptySheet    = `{"holder":"55555555-5555-4555-8555-555555555555","seq":1,"answers":[{"question":"55555555-5555-4555-8555-555555555555","choice":"true","essay":null}]}`
	examOfAccount = "the id in the request is that of a series, and the account is the session's (TestTheExamOfAnotherStudent)"
)

const ownAccountOnly = "no id in the request: the account is the session's (TestNothingUnderMeShowsAnotherStudent)"

var studentCases = map[string]studentCase{
	"GET /api/v1/me":             {foreign: ownAccountOnly},
	"DELETE /api/v1/me":          {foreign: ownAccountOnly},
	"POST /api/v1/me/telegram":   {foreign: ownAccountOnly},
	"DELETE /api/v1/me/telegram": {foreign: ownAccountOnly},
	"GET /api/v1/me/listening":   {foreign: ownAccountOnly},
	"GET /api/v1/me/series":      {foreign: ownAccountOnly},
	// An id of a lesson is everybody's, and says nothing of who heard it.
	"POST /api/v1/me/listening": {
		body:    `{"changes":[{"item":"55555555-5555-4555-8555-555555555555","sound":{"sec":60,"duration":3000,"ago":1}}]}`,
		foreign: ownAccountOnly,
	},
	"GET /api/v1/me/exams":                    {foreign: ownAccountOnly},
	"GET /api/v1/me/exams/:slug":              {foreign: examOfAccount},
	"POST /api/v1/me/attempts":                {body: `{"series":"slug"}`, foreign: examOfAccount},
	"GET /api/v1/me/attempts/:id":             {foreign: anAttempt},
	"POST /api/v1/me/attempts/:id/holder":     {body: `{"after":null,"as":null}`, foreign: anAttempt},
	"PUT /api/v1/me/attempts/:id/answers":     {body: emptySheet, foreign: anAttempt},
	"POST /api/v1/me/attempts/:id/submission": {body: emptySheet, foreign: anAttempt},
	"PATCH /api/v1/me":                        {body: `{"name":"سارة أحمد محمود"}`, foreign: ownAccountOnly},
}

var activeStudent = identity.Principal{
	AccountID: "22222222-2222-2222-2222-222222222222", Role: identity.RoleStudent,
	Status: identity.StatusActive, CredentialState: identity.CredentialActive,
}

type sweptRoute struct {
	key, method, path string
	studentCase
}

// studentRoutes are the mounted routes under /me with their cases, and fails when
// the table and the router are not the same.
func studentRoutes(t *testing.T, r *gin.Engine) []sweptRoute {
	t.Helper()
	mounted := map[string]bool{}
	var routes []sweptRoute
	for _, route := range r.Routes() {
		if !isStudentRoute(route.Path) {
			continue
		}
		key := route.Method + " " + route.Path
		mounted[key] = true
		known, ok := studentCases[key]
		if !ok || known.foreign == "" {
			t.Fatalf("%s has no case about another student in studentCases", key)
		}
		routes = append(routes, sweptRoute{key, route.Method, materializeRouteParameters(route.Path, "33333333-3333-4333-8333-333333333333"), known})
	}
	for key := range studentCases {
		if !mounted[key] {
			t.Fatalf("studentCases has %s, which is not mounted", key)
		}
	}
	return routes
}

// Nobody, an admin, and a student who is stopped, deleted or has to change the
// password first: refused on every route, before the body is looked at, and
// nothing of any answer is stored on the way.
func TestStudentRoutesAreOnlyForActiveStudents(t *testing.T) {
	as := func(change func(*identity.Principal)) identity.Principal {
		principal := activeStudent
		change(&principal)
		return principal
	}
	callers := map[string]identity.Principal{
		"an admin":             as(func(p *identity.Principal) { p.Role = identity.RoleAdmin }),
		"a stopped student":    as(func(p *identity.Principal) { p.Status = identity.StatusSuspended }),
		"a deleted student":    as(func(p *identity.Principal) { p.Status = identity.StatusDeleted }),
		"a restricted student": as(func(p *identity.Principal) { p.CredentialState = identity.CredentialChangeRequired }),
	}
	r, _ := authzRouter(t, fixedPrincipals{principal: activeStudent})
	for _, route := range studentRoutes(t, r) {
		signedOut := httptest.NewRequest(route.method, route.path, strings.NewReader(`{"unknown":1}`))
		signedOut.Header.Set("Content-Type", "application/json")
		signedOut.Header.Set("Origin", "https://alshimy.example")
		if rec := do(r, signedOut); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
			t.Errorf("%s signed out = %d, %q", route.key, rec.Code, rec.Header().Get("Cache-Control"))
		}
		for name, principal := range callers {
			refusing, _ := authzRouter(t, fixedPrincipals{principal: principal})
			rec := do(refusing, newAuthenticatedRequest(route.method, route.path, []byte(`{"unknown":1}`)))
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
				t.Errorf("%s for %s = %d, %q", route.key, name, rec.Code, rec.Header().Get("Cache-Control"))
				continue
			}
			if p := assertProblemEnvelope(t, rec); p.Code != "NOT_AUTHORIZED" {
				t.Errorf("%s for %s: code %q", route.key, name, p.Code)
			}
		}
	}
}

// An active student gets through the door. The database of this test refuses, so
// the answer is a failure of the server and never one of the door.
func TestStudentRoutesLetAStudentIn(t *testing.T) {
	r, _ := authzRouter(t, fixedPrincipals{principal: activeStudent})
	for _, route := range studentRoutes(t, r) {
		rec := do(r, newAuthenticatedRequest(route.method, route.path, []byte(route.body)))
		if rec.Code != http.StatusInternalServerError || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s = %d, %q: %s", route.key, rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
		}
		if route.body == "" {
			continue
		}
		unknown := strings.Replace(route.body, "{", `{"student_id":"44444444-4444-4444-8444-444444444444",`, 1)
		if rec := do(r, newAuthenticatedRequest(route.method, route.path, []byte(unknown))); rec.Code != http.StatusBadRequest {
			t.Errorf("%s with an unknown field = %d", route.key, rec.Code)
		}
	}
}

// Research R18: a number for the site or for a network would let the students of
// one exam refuse each other while their time runs.
func TestStudentLimitsCountOneAccountOnly(t *testing.T) {
	routes := (&StudentFoundation{}).routes()
	if len(routes) != len(studentCases) {
		t.Fatalf("%d routes, %d cases", len(routes), len(studentCases))
	}
	for _, route := range routes {
		if err := route.limit.policy.Validate(); err != nil {
			t.Errorf("%s /me%s: %v", route.method, route.path, err)
		}
		for _, rule := range route.limit.policy.Rules {
			if rule.Dimension != ratelimit.DimensionIdentifier || rule.LocalLimit != rule.Limit {
				t.Errorf("%s /me%s has the rule %+v", route.method, route.path, rule)
			}
		}
		if reads := studentCases[route.method+" "+studentRoutePrefix+route.path].body != ""; reads != (route.body != nil) {
			t.Errorf("%s /me%s reads a body: %v, and its case says %v", route.method, route.path, route.body != nil, reads)
		}
		attempt := strings.HasPrefix(route.path, "/attempts/:id")
		if route.limit.letThrough != attempt {
			t.Errorf("%s /me%s goes on when nothing can count: %v", route.method, route.path, route.limit.letThrough)
		}
	}
}

// Research R18: the numbers of the routes that have one of their own.
func TestHowOftenAStudentMayAsk(t *testing.T) {
	own := map[string]int64{
		"POST /listening":           12,
		"PUT /attempts/:id/answers": 120, "POST /attempts/:id/holder": 20, "POST /attempts/:id/submission": 20,
	}
	limiter, err := ratelimit.New(awayRateStore{}, bytes.Repeat([]byte{0x31}, 32), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	foundation := &StudentFoundation{limiter: limiter}
	for _, route := range foundation.routes() {
		key := route.method + " " + route.path
		want, ok := own[key]
		if !ok {
			want = 120
		}
		if got := route.limit.policy.Rules[0].Limit; got != want {
			t.Errorf("%s answers %d times a minute, want %d", key, got, want)
		}
		if !ok {
			continue
		}
		router := gin.New()
		router.Use(requestIDMiddleware(), func(c *gin.Context) { c.Set(ctxUserIDKey, c.Query("as")) })
		router.GET("/", foundation.requireStudentRate(route.limit), func(c *gin.Context) { c.Status(http.StatusNoContent) })
		for call := int64(1); call <= want+1; call++ {
			rec := do(router, httptest.NewRequest(http.MethodGet, "/?as=first", nil))
			if refused := rec.Code == http.StatusTooManyRequests; refused != (call > want) || refused != (rec.Header().Get("Retry-After") != "") {
				t.Errorf("%s, call %d = %d, Retry-After %q", key, call, rec.Code, rec.Header().Get("Retry-After"))
			}
		}
		if rec := do(router, httptest.NewRequest(http.MethodGet, "/?as=second", nil)); rec.Code != http.StatusNoContent {
			t.Errorf("%s for a second student = %d", key, rec.Code)
		}
	}
}

type awayRateStore struct{}

func (awayRateStore) Decide(context.Context, []ratelimit.Entry) (bool, error) {
	return false, errors.New("away")
}

// When neither Redis nor the process can count, a route of an attempt goes on and
// the others wait.
func TestStudentLimitWhenNothingCanCount(t *testing.T) {
	limiter, err := ratelimit.New(awayRateStore{}, bytes.Repeat([]byte{0x31}, 32), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	foundation := &StudentFoundation{limiter: limiter}
	full := ratelimit.StudentPolicy("me", 2)
	full.LocalMaxKeys = 1
	router := gin.New()
	router.Use(requestIDMiddleware(), func(c *gin.Context) { c.Set(ctxUserIDKey, c.Query("as")) })
	done := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	router.GET("/wait", foundation.requireStudentRate(studentLimit{policy: full, of: signedInAccount}), done)
	router.GET("/attempt", foundation.requireStudentRate(studentLimit{policy: full, of: signedInAccount, letThrough: true}), done)
	ask := func(path string) *httptest.ResponseRecorder {
		return do(router, httptest.NewRequest(http.MethodGet, path, nil))
	}

	for i, want := range []int{http.StatusNoContent, http.StatusNoContent, http.StatusTooManyRequests} {
		if rec := ask("/wait?as=first"); rec.Code != want || (want == http.StatusTooManyRequests) != (rec.Header().Get("Retry-After") != "") {
			t.Errorf("request %d = %d, Retry-After %q", i+1, rec.Code, rec.Header().Get("Retry-After"))
		}
	}
	if rec := ask("/attempt?as=first"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("an attempt over its number = %d", rec.Code)
	}
	if rec := ask("/wait?as=second"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("a full list = %d", rec.Code)
	}
	if rec := ask("/attempt?as=second"); rec.Code != http.StatusNoContent {
		t.Errorf("an attempt with a full list = %d", rec.Code)
	}
}
