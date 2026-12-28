//go:build integration

package httpapi

import (
	"context"
	"io"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/humancheck"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
)

// fixtureHumanCheck is the check of development and CI: the real package, which
// accepts Cloudflare's published dummy token and nothing else.
func fixtureHumanCheck(t *testing.T) *HumanCheck {
	t.Helper()
	cfg, err := config.LoadFrom(config.MapLookup(map[string]string{
		"APP_ENV": "development", "REDIS_ADDR": "localhost:6379", "HUMAN_CHECK_MODE": "fixture",
		"S3_ENDPOINT": "http://localhost:9000", "S3_BUCKET": "alshimy-test",
	}), config.MapSecretResolver{
		"DATABASE_URL": "postgres://x", "S3_ACCESS_KEY": "a", "S3_SECRET_KEY": "b",
	})
	if err != nil {
		t.Fatal(err)
	}
	checker, err := humancheck.New(cfg.HumanCheck(), "https://alshimy.example")
	if err != nil {
		t.Fatal(err)
	}
	check := testHumanCheck(t)
	check.checker = checker
	return check
}

// SC-003: a program that sends the forms without the check costs one refusal
// each. No password is compared and no email is queued, for an address that has
// an account and for one that has none, and the answer is the same for both.
func TestFormsWithoutTheCheckCostNothing(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	insertHTTPSessionAccount(t, pool, "known@example.com", identity.StatusActive, true)
	check := fixtureHumanCheck(t)

	_, sessions := realSessionRouterWithFoundation(t, pool, testCompromisedSource(t))
	sessions.humanCheck = check
	compared := 0
	signIn := gin.New()
	signIn.Use(requestIDMiddleware(), func(c *gin.Context) {
		c.Next()
		if c.GetString(passwordVerificationOutcomeContextKey) != "" {
			compared++
		}
	})
	mountSessionRoutes(signIn.Group("/api/v1"), sessions, sessions.authenticator, identity.NewDBPrincipalResolver(pool),
		logging.New(io.Discard, "alshimy-api-test", "development", logging.LevelFromString("info")), nil)
	forms := realAdmissionRouterWithCheck(t, pool, admissionRateStore{allowed: true}, check)
	asking := newAskSite(t, pool, check)

	ofThisRequest := regexp.MustCompile(`"(request_id|instance)":"[^"]*"`)
	send := func(path, email, token string) (int, string) {
		t.Helper()
		router, body := forms, `{"email":"`+email+`"}`
		switch path {
		case "/api/v1/sessions":
			router, body = signIn, `{"email":"`+email+`","password":"a wrong passphrase 1"}`
		case "/api/v1/student-registrations":
			body = `{"full_name":"نورة أحمد محمود","email":"` + email + `","password":"correct horse battery staple"}`
		case "/api/v1/questions":
			router, body = asking.router, questionForm(map[string]any{"email": email})
		}
		request := formRequest(t, router, path, body)
		request.Header.Set(humanCheckHeaderName, token)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response.Code, ofThisRequest.ReplaceAllString(response.Body.String(), "")
	}
	rows := func(table string) int {
		t.Helper()
		var count int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}

	accounts := rows("accounts")
	for _, form := range checkedForms {
		answers := map[string]bool{}
		for range 50 {
			for _, email := range []string{"known@example.com", "unknown@example.com"} {
				status, body := send(form.path, email, "")
				if status != 403 {
					t.Fatalf("%s without a check: %d %s", form.path, status, body)
				}
				answers[body] = true
			}
		}
		if len(answers) != 1 {
			t.Errorf("%s tells a known address from an unknown one: %v", form.path, answers)
		}
	}
	if compared != 0 || rows("outbox_events") != 0 || rows("accounts") != accounts || rows("questions") != 0 || rows("question_counters") != 0 ||
		rows("email_codes") != 0 || rows("email_code_requests") != 0 {
		t.Errorf("without a check: %d passwords compared, %d emails queued, %d new accounts, %d questions, %d counts",
			compared, rows("outbox_events"), rows("accounts")-accounts, rows("questions"), rows("question_counters"))
	}

	// With the check the same requests do their work, so the zeros above mean
	// something. The answer still does not tell the two addresses apart.
	for _, form := range checkedForms {
		knownStatus, known := send(form.path, "known@example.com", humancheck.DummyToken)
		unknownStatus, unknown := send(form.path, "unknown@example.com", humancheck.DummyToken)
		if knownStatus == 403 || knownStatus != unknownStatus {
			t.Errorf("%s with a check: %d for a known address, %d for an unknown one", form.path, knownStatus, unknownStatus)
		}
		if form.action == humancheck.ActionSignIn && known != unknown {
			t.Errorf("sign-in tells a known address from an unknown one: %s, %s", known, unknown)
		}
	}
	if compared != 2 || rows("outbox_events") == 0 || rows("questions") != 2 {
		t.Errorf("with a check: %d passwords compared, %d emails queued, %d questions", compared, rows("outbox_events"), rows("questions"))
	}
}
