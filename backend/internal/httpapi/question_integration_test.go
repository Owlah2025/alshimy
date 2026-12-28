//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/humancheck"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
)

// askSite is the routes about questions as a visitor meets them: the service and
// the database are real, and the intake is open.
type askSite struct {
	*testing.T
	router     *gin.Engine
	pool       *pgxpool.Pool
	log        *syncBuffer
	limits     *countingStore
	recordings storedRecordings
	links      *questions.Links
	boundary   *AdmissionFoundation
}

func newAskSite(t *testing.T, pool *pgxpool.Pool, check *HumanCheck) *askSite {
	t.Helper()
	site := &askSite{T: t, pool: pool, log: &syncBuffer{}, limits: &countingStore{allowed: true}, recordings: storedRecordings{}}
	limiter, err := ratelimit.New(site.limits, bytes.Repeat([]byte{0x31}, 32), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := NewAnonymousBoundaryFoundation(AnonymousBoundaryOptions{
		PublicOrigin: "https://alshimy.example", CookieSigningKey: bytes.Repeat([]byte("a"), 32),
		CSRFKey: bytes.Repeat([]byte("b"), 32), AnonymousSessionTTL: time.Hour, HumanCheck: check, Limiter: limiter,
		EndpointPolicies: map[string]ratelimit.Policy{"session-bootstrap": ratelimit.DevelopmentAnonymousBootstrapPolicy()},
	})
	if err != nil {
		t.Fatal(err)
	}
	links, err := questions.NewLinks(config.NewSecret(strings.Repeat("5a", 32)))
	if err != nil {
		t.Fatal(err)
	}
	service, err := questions.NewService(pool, links, site.recordings)
	if err != nil {
		t.Fatal(err)
	}
	bot, err := questions.NewBot(pool, links, "https://alshimy.example")
	if err != nil {
		t.Fatal(err)
	}
	foundation, err := NewQuestionFoundation(service, bot, testWebhookSecret)
	if err != nil {
		t.Fatal(err)
	}
	site.links, site.boundary = links, boundary
	site.router = gin.New()
	site.router.Use(requestIDMiddleware(), requestLogger(
		logging.New(site.log, "alshimy-api-test", "development", logging.LevelFromString("info"))))
	v1 := site.router.Group("/api/v1")
	v1.GET("/session/bootstrap", boundary.security.bootstrapHandler(check, nil))
	mountQuestionRoutes(v1, foundation, boundary)
	site.set("question_intake_open = true")
	return site
}

func (s *askSite) set(change string) {
	s.Helper()
	if _, err := s.pool.Exec(context.Background(), "UPDATE site_settings SET "+change+" WHERE id = 1"); err != nil {
		s.Fatal(err)
	}
}

// stored is what a refused request must leave as it was.
func (s *askSite) stored() string {
	s.Helper()
	var asked, counted int
	if err := s.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM questions),
		(SELECT COALESCE(sum(used), 0) FROM question_counters)`).Scan(&asked, &counted); err != nil {
		s.Fatal(err)
	}
	return fmt.Sprintf("%d questions, %d counted", asked, counted)
}

// questionForm is a filled form with some fields changed; nil leaves one out.
func questionForm(changed map[string]any) string {
	form := map[string]any{
		"request_id": uuid.NewString(), "email": "asker@example.com", "body": "سؤال تجريبي عن الصلاة", "channel": "email",
	}
	for field, value := range changed {
		if form[field] = value; value == nil {
			delete(form, field)
		}
	}
	encoded, err := json.Marshal(form)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func (s *askSite) send(body string, change func(*http.Request)) *httptest.ResponseRecorder {
	s.Helper()
	request := formRequest(s.T, s.router, "/api/v1/questions", body)
	request.Header.Set(humanCheckHeaderName, humancheck.DummyToken)
	if change != nil {
		change(request)
	}
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

func (s *askSite) want(response *httptest.ResponseRecorder, status int, says string) {
	s.Helper()
	if response.Code != status || !strings.Contains(response.Body.String(), says) || response.Header().Get("Cache-Control") != "no-store" {
		s.Errorf("answer = %d %s (%s), want %d with %s", response.Code, response.Body, response.Header().Get("Cache-Control"), status, says)
	}
}

// tokenOfForm is a human check whose token was made on one form.
type tokenOfForm humancheck.Action

func (made tokenOfForm) Check(_ context.Context, _ string, action humancheck.Action, _ string) humancheck.Outcome {
	if action != humancheck.Action(made) {
		return humancheck.WrongAction
	}
	return humancheck.Passed
}

// FR-002, FR-006: what stands before a question, in its order, and that a
// refused one leaves neither a row nor a count.
func TestARefusedQuestionLeavesNothing(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	check := fixtureHumanCheck(t)
	site := newAskSite(t, pool, check)
	real := check.checker

	filled := questionForm(nil)
	tooLarge := questionForm(map[string]any{"body": strings.Repeat("س", 4<<10)})
	for _, step := range []struct {
		name   string
		body   string
		change func(*http.Request)
		before func()
		status int
		code   string
	}{
		{name: "more than 8 KB", body: tooLarge, status: 413, code: "CONTENT_TOO_LARGE"},
		{name: "a field that the form does not have", body: questionForm(map[string]any{"code": "Q-22222"}), status: 400, code: "MALFORMED_JSON"},
		// Everything after it is wrong as well, so the form protection comes first.
		{name: "without the form protection", body: questionForm(map[string]any{"email": "x"}), status: 403, code: "CSRF_VALIDATION_FAILED",
			change: func(r *http.Request) { r.Header.Del(csrfHeaderName); r.Header.Del(humanCheckHeaderName) }},
		{name: "from another site", body: filled, status: 403, code: "CSRF_VALIDATION_FAILED",
			change: func(r *http.Request) { r.Header.Set("Origin", "https://another.example") }},
		{name: "without the human check", body: questionForm(map[string]any{"email": "x"}), status: 403, code: "HUMAN_CHECK_FAILED",
			change: func(r *http.Request) { r.Header.Del(humanCheckHeaderName) }},
		{name: "a check made on another form", body: filled, status: 403, code: "HUMAN_CHECK_FAILED",
			before: func() { check.checker = tokenOfForm(humancheck.ActionSignIn) }},
		{name: "too many tries", body: questionForm(map[string]any{"email": "x"}), status: 429, code: "RATE_LIMITED",
			before: func() { site.limits.allowed = false }},
		{name: "fields that are wrong", body: questionForm(map[string]any{"email": "x", "body": "قصير", "channel": "telegram"}), status: 422, code: `"pointer":"#/email"`},
		{name: "closed", body: filled, status: 409, code: "INTAKE_CLOSED",
			before: func() {
				site.set("question_intake_open = false, question_closed_message = 'رسالة تجريبية'")
			}},
	} {
		t.Run(step.name, func(t *testing.T) {
			check.checker, site.limits.allowed = real, true
			site.set("question_intake_open = true, question_closed_message = ''")
			if step.before != nil {
				step.before()
			}
			// The bootstrap of the form is limited by the same store, so it comes first.
			response := site.send(step.body, step.change)
			if response.Code != step.status || !strings.Contains(response.Body.String(), step.code) {
				t.Errorf("answer = %d %s, want %d with %s", response.Code, response.Body, step.status, step.code)
			}
			if got := site.stored(); got != "0 questions, 0 counted" {
				t.Errorf("after a refusal: %s", got)
			}
		})
	}
	check.checker, site.limits.allowed = tokenOfForm(humancheck.ActionAsk), true
	site.set("question_intake_open = true")
	site.want(site.send(filled, nil), http.StatusCreated, `"code":"Q-`)
}

// US1: two questions of the day, the third refused, the same press again, and
// what the page may show before.
func TestAskingOverHTTP(t *testing.T) {
	site := newAskSite(t, freshHTTPAdmissionPool(t), fixtureHumanCheck(t))
	read := func() string {
		response := httptest.NewRecorder()
		site.router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/ask", nil))
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET /ask = %d (%s)", response.Code, response.Header().Get("Cache-Control"))
		}
		return response.Body.String()
	}
	if got, want := read(), `{"open":true,"message":null,"intro":null,"daily_limit":2,"telegram":false,"bot_name":null,"categories":[]}`; got != want {
		t.Errorf("GET /ask = %s", got)
	}

	// The longest question in characters of four bytes still fits.
	first := questionForm(map[string]any{"body": strings.Repeat("🌙", 1500), "name": "سائل تجريبي"})
	answered := site.send(first, nil)
	site.want(answered, http.StatusCreated, `"left_today":1`)
	repeated := site.send(first, nil)
	site.want(repeated, http.StatusOK, `"left_today":1`)
	if answered.Body.String() != repeated.Body.String() {
		t.Errorf("the same press got %s and %s", answered.Body, repeated.Body)
	}
	site.want(site.send(questionForm(nil), nil), http.StatusCreated, `"left_today":0`)
	site.want(site.send(questionForm(nil), nil), http.StatusConflict, `"limit":2}`)
	var sent struct{ Request_id string }
	if err := json.Unmarshal([]byte(first), &sent); err != nil {
		t.Fatal(err)
	}
	site.want(site.send(questionForm(map[string]any{"request_id": sent.Request_id}), nil), http.StatusConflict, `"code":"REQUEST_ID_REUSED"`)
	if got := site.stored(); got != "2 questions, 4 counted" {
		t.Errorf("stored: %s", got)
	}

	site.set("question_intake_open = false, question_closed_message = 'رسالة تجريبية'")
	if got := read(); !strings.Contains(got, `"open":false,"message":"رسالة تجريبية"`) {
		t.Errorf("GET /ask = %s", got)
	}
	site.want(site.send(questionForm(map[string]any{"email": "another@example.com"}), nil), http.StatusConflict, `"message":"رسالة تجريبية"`)

	// FR-039: neither the address nor the name, the words or the link are in a log.
	for _, word := range []string{"asker@", "سائل", "سؤال تجريبي", "🌙", "رسالة", "Q-"} {
		if strings.Contains(site.log.String(), word) {
			t.Errorf("%q is in the log", word)
		}
	}
}

// FR-005, FR-039: what somebody types is looked for and nothing of it stays.
func TestSimilarQuestionsOverHTTP(t *testing.T) {
	site := newAskSite(t, freshHTTPAdmissionPool(t), fixtureHumanCheck(t))
	const typed = `{"text":"كلام تجريبي لم يُرسل بعد"}`
	ask := func(body string, change func(*http.Request)) *httptest.ResponseRecorder {
		// No human check: it would be a question to Cloudflare for every pause.
		request := formRequest(t, site.router, "/api/v1/questions/similar", body)
		request.Header.Del(humanCheckHeaderName)
		if change != nil {
			change(request)
		}
		response := httptest.NewRecorder()
		site.router.ServeHTTP(response, request)
		return response
	}
	site.want(ask(typed, nil), http.StatusOK, `{"questions":[]}`)
	site.want(ask(typed, func(r *http.Request) { r.Header.Del(csrfHeaderName) }), http.StatusForbidden, "CSRF_VALIDATION_FAILED")
	site.want(ask(`{"text":"قصير"}`, nil), http.StatusUnprocessableEntity, `{"code":"TOO_SHORT","location":"body","pointer":"#/text"}`)
	site.want(ask(typed, func(*http.Request) { site.limits.allowed = false }), http.StatusTooManyRequests, "RATE_LIMITED")
	if got := site.stored(); got != "0 questions, 0 counted" {
		t.Errorf("after looking: %s", got)
	}
	if strings.Contains(site.log.String(), "كلام") || !strings.Contains(site.log.String(), "/api/v1/questions/similar") {
		t.Errorf("the log: %s", site.log)
	}
}

// 20 questions a day from one network, counted by the address that the proxy
// gives, whatever a visitor claims.
func TestANetworkHasItsOwnLimit(t *testing.T) {
	site := newAskSite(t, freshHTTPAdmissionPool(t), fixtureHumanCheck(t))
	from := func(network string) func(*http.Request) {
		return func(r *http.Request) {
			r.RemoteAddr = network + ":4000"
			r.Header.Set("X-Forwarded-For", uuid.NewString())
		}
	}
	for i := range questions.NetworkDailyLimit {
		response := site.send(questionForm(map[string]any{"email": fmt.Sprintf("asker%d@example.com", i)}), from("192.0.2.9"))
		if response.Code != http.StatusCreated {
			t.Fatalf("question %d: %d %s", i+1, response.Code, response.Body)
		}
	}
	site.want(site.send(questionForm(nil), from("192.0.2.9")), http.StatusConflict, `"code":"QUESTION_LIMIT_NETWORK"`)
	site.want(site.send(questionForm(nil), from("192.0.2.10")), http.StatusCreated, `"left_today":1`)
}
