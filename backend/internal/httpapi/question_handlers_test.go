package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/humancheck"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
)

// The way of one submission through the form, without a database.
func TestAQuestionGoesIntoTheServiceAsItWasSent(t *testing.T) {
	site := newCheckedSite(t, humancheck.Passed)
	response := httptest.NewRecorder()
	site.router.ServeHTTP(response, formRequest(t, site.router, "/api/v1/questions",
		`{"request_id":"r","email":"E","name":"n","category_id":"c","body":"b","channel":"telegram"}`))

	if want := `{"code":"Q-7K3M9","track":"track-canary","left_today":1}`; response.Code != http.StatusCreated || response.Body.String() != want {
		t.Errorf("answer = %d %s", response.Code, response.Body)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	name, category := "n", "c"
	want := questions.Submission{RequestID: "r", Email: "E", Name: &name, CategoryID: &category, Body: "b", Channel: questions.ByTelegram}
	if len(site.questions.asked) != 1 {
		t.Fatalf("%d questions", len(site.questions.asked))
	}
	got := site.questions.asked[0]
	if got.Network != netip.MustParseAddr("192.0.2.1") {
		t.Errorf("network = %s", got.Network)
	}
	if got.RequestID != want.RequestID || got.Email != want.Email || *got.Name != name || *got.CategoryID != category ||
		got.Body != want.Body || got.Channel != want.Channel {
		t.Errorf("submission = %+v", got)
	}
	if log := site.log.String(); strings.Contains(log, "canary") || strings.Contains(log, "Q-7K3M9") {
		t.Errorf("the private link is in the log: %s", log)
	}
}

type refusingQuestions struct{ err error }

func (s refusingQuestions) Intake(context.Context) (questions.Intake, error) {
	return questions.Intake{}, s.err
}

func (s refusingQuestions) Ask(context.Context, questions.Submission) (questions.Receipt, error) {
	return questions.Receipt{}, s.err
}

func (s refusingQuestions) Similar(context.Context, string) ([]questions.Similar, error) {
	return nil, s.err
}

func (s refusingQuestions) Track(context.Context, string) (questions.Tracked, error) {
	return questions.Tracked{}, s.err
}

func (s refusingQuestions) Recording(context.Context, string) (io.ReadCloser, int64, error) {
	return nil, 0, s.err
}

// contracts/http-api.md, the table of refusals.
func TestTheRefusalsOfAQuestion(t *testing.T) {
	for name, test := range map[string]struct {
		err    error
		status int
		code   string
		says   string
	}{
		"fields": {questions.FieldErrors{{Field: "email", Code: content.CodeInvalid}, {Field: "body", Code: questions.CodeTooShort}}, 422, "VALIDATION_FAILED",
			`"errors":[{"code":"INVALID_VALUE","location":"body","pointer":"#/email"},{"code":"TOO_SHORT","location":"body","pointer":"#/body"}]`},
		"closed":            {&questions.ClosedError{Message: "رسالة تجريبية"}, 409, "INTAKE_CLOSED", `"message":"رسالة تجريبية"`},
		"closed, no words":  {&questions.ClosedError{}, 409, "INTAKE_CLOSED", ""},
		"the third one":     {&questions.LimitError{Kind: questions.LimitEmail, Limit: 2}, 409, "QUESTION_LIMIT_EMAIL", `"limit":2`},
		"a full network":    {&questions.LimitError{Kind: questions.LimitNetwork, Limit: 20}, 409, "QUESTION_LIMIT_NETWORK", ""},
		"another content":   {questions.ErrPressReused, 409, "REQUEST_ID_REUSED", ""},
		"a broken database": {errors.New("questions: error-canary"), 500, "INTERNAL_ERROR", ""},
	} {
		t.Run(name, func(t *testing.T) {
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/questions", nil)
			c.Set(strictJSONBodyContextKey, &questionRequest{})
			(&questionHandlers{service: refusingQuestions{test.err}}).ask(c)

			var body map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || body["code"] != test.code || !strings.Contains(response.Body.String(), test.says) {
				t.Errorf("answer = %d %s", response.Code, response.Body)
			}
			if _, says := body["message"]; says != strings.Contains(test.says, "message") {
				t.Errorf("message in %s", response.Body)
			}
			if _, says := body["limit"]; says != strings.Contains(test.says, "limit") {
				t.Errorf("limit in %s", response.Body)
			}
			if strings.Contains(response.Body.String(), "canary") {
				t.Errorf("the error of the service is in the answer: %s", response.Body)
			}
		})
	}
}

func TestAVisitorWithoutAnAddressIsNotCounted(t *testing.T) {
	service := &countingQuestions{}
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/questions", nil)
	c.Request.RemoteAddr = ""
	c.Set(strictJSONBodyContextKey, &questionRequest{})
	(&questionHandlers{service: service}).ask(c)
	if response.Code != http.StatusInternalServerError || len(service.asked) != 0 {
		t.Errorf("answer = %d, %d questions", response.Code, len(service.asked))
	}
}

// The form protection and the human check come from the anonymous boundary, so
// no router offers the form without one.
func TestNoRouterTakesQuestionsWithoutTheFormProtection(t *testing.T) {
	if err := WithQuestionFoundation(nil)(&routerOptions{}); err == nil {
		t.Error("no foundation is accepted")
	}
	if _, err := NewQuestionFoundation(nil, &questions.Bot{}, testWebhookSecret); err == nil {
		t.Error("no service is accepted")
	}
	if _, err := NewQuestionFoundation(&questions.Service{}, nil, testWebhookSecret); err == nil {
		t.Error("no bot is accepted")
	}
	questionsOnly := WithQuestionFoundation(&QuestionFoundation{service: &countingQuestions{}})
	cfg, logger, reporter := testRouterParts(t)
	if _, err := NewRouter(cfg, logger, reporter, fakeAuth{}, fixedPrincipals{}, questionsOnly); err == nil || !strings.Contains(err.Error(), "anonymous admission boundary") {
		t.Errorf("a router without the boundary: %v", err)
	}
}
