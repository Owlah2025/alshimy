package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/telegram"
)

var testWebhookSecret = config.NewSecret("a-made-up-secret-of-the-webhook-_1")

// hearingBot remembers what reached it, and answers or fails.
type hearingBot struct {
	heard []telegram.Heard
	err   error
}

func (b *hearingBot) Hear(_ context.Context, heard telegram.Heard) (*telegram.Answer, error) {
	b.heard = append(b.heard, heard)
	if b.err != nil {
		return nil, b.err
	}
	return telegram.NewAnswer(heard.Chat, "نص", nil), nil
}

// callWebhook calls it as Telegram does.
func callWebhook(router http.Handler, body string, secret ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/telegram/webhook", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	for _, value := range secret {
		request.Header.Set(telegram.SecretHeader, value)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

// FR-028: the secret stands before everything, and after it nothing but a database
// that is away makes Telegram call again.
func TestWhoMayCallTheWebhook(t *testing.T) {
	const secret = "a-made-up-secret-of-the-webhook-_1"
	update := `{"update_id":1,"message":{"chat":{"id":7,"type":"private"},"text":"x"}}`
	sized := func(bytes int) string { return update[:len(update)-1] + strings.Repeat(" ", bytes-len(update)) + "}" }
	for name, test := range map[string]struct {
		configured config.Secret
		shown      []string
		body       string
		fails      error
		status     int
		heard      int
	}{
		"right":                           {testWebhookSecret, []string{secret}, update, nil, 200, 1},
		"64 KB":                           {testWebhookSecret, []string{secret}, sized(64 << 10), nil, 200, 1},
		"65 KB":                           {testWebhookSecret, []string{secret}, sized(65 << 10), nil, 413, 0},
		"no secret":                       {testWebhookSecret, nil, update, nil, 401, 0},
		"an empty one":                    {testWebhookSecret, []string{""}, update, nil, 401, 0},
		"a wrong one":                     {testWebhookSecret, []string{secret[:len(secret)-1] + "2"}, update, nil, 401, 0},
		"half of it":                      {testWebhookSecret, []string{secret[:10]}, update, nil, 401, 0},
		"65 KB without a secret":          {testWebhookSecret, nil, sized(65 << 10), nil, 401, 0},
		"no secret is configured":         {config.Secret{}, nil, update, nil, 404, 0},
		"nor with an empty one":           {config.Secret{}, []string{""}, update, nil, 404, 0},
		"something that means nothing":    {testWebhookSecret, []string{secret}, `{"poll":{}}`, nil, 200, 0},
		"something that is no JSON":       {testWebhookSecret, []string{secret}, `poll`, nil, 200, 0},
		"while the database is not there": {testWebhookSecret, []string{secret}, update, errors.New("away"), 503, 1},
	} {
		bot := &hearingBot{err: test.fails}
		router := gin.New()
		router.POST("/api/v1/telegram/webhook", (&telegramHandlers{bot: bot, secret: test.configured}).webhook)
		response := callWebhook(router, test.body, test.shown...)
		if response.Code != test.status || len(bot.heard) != test.heard {
			t.Errorf("%s: %d %s, heard %d", name, response.Code, response.Body, len(bot.heard))
		}
		if response.Code == http.StatusOK && test.heard == 0 && response.Body.Len() != 0 {
			t.Errorf("%s: the bot says %s", name, response.Body)
		}
		if strings.Contains(response.Body.String(), secret) {
			t.Errorf("%s: the answer has the secret", name)
		}
	}
}

// studentsOnly answers starts with the word of a student, or fails.
type studentsOnly struct{ err error }

func (s studentsOnly) HearBot(_ context.Context, heard telegram.Heard, _ string) (*telegram.Answer, bool, error) {
	if !strings.HasPrefix(heard.Word, "me_") {
		return nil, false, nil
	}
	return telegram.NewAnswer(heard.Chat, "طالب", nil), true, s.err
}

// 007, research R14: the students are asked first, and the questions hear only what
// is not about a student. A database that is away makes Telegram call again.
func TestTheWebhookAsksTheStudentsFirst(t *testing.T) {
	for name, test := range map[string]struct {
		text   string
		fails  error
		status int
		says   string
		heard  int
	}{
		"the word of a student":                 {"/start me_x", nil, 200, "طالب", 0},
		"the word of a question":                {"/start x", nil, 200, "نص", 1},
		"a student while the database is away":  {"/start me_x", errors.New("away"), 503, "", 0},
		"a question while the database is away": {"/start x", errors.New("away"), 200, "نص", 1},
	} {
		bot := &hearingBot{}
		router := gin.New()
		router.POST("/api/v1/telegram/webhook", (&telegramHandlers{bot: bot, students: studentsOnly{test.fails}, secret: testWebhookSecret}).webhook)
		response := callWebhook(router, `{"message":{"chat":{"id":7,"type":"private"},"text":"`+test.text+`"}}`, testWebhookSecret.Expose())
		if response.Code != test.status || len(bot.heard) != test.heard || !strings.Contains(response.Body.String(), test.says) {
			t.Errorf("%s: %d %s, the questions heard %d", name, response.Code, response.Body, len(bot.heard))
		}
	}

	// The whole site has both: this word is no student's, and only the students say so.
	site, _ := authzRouter(t, fixedPrincipals{})
	if response := callWebhook(site, `{"message":{"chat":{"id":7,"type":"private"},"text":"/start me_x"}}`, testWebhookSecret.Expose()); response.Code != http.StatusOK ||
		!strings.Contains(response.Body.String(), "افتح حسابي") {
		t.Errorf("the whole site: %d %s", response.Code, response.Body)
	}
}
