//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/dashboard"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/publicsite"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
)

// questionDesk is the inbox of the panel behind the real session, boundary and
// database. It keeps every answer that it gives.
type questionDesk struct {
	*youTubeHTTP
	service *questions.Service
	used    map[string]bool
	answers *strings.Builder
}

func newQuestionDesk(t *testing.T) *questionDesk {
	t.Helper()
	desk := &questionDesk{youTubeHTTP: newYouTubeHTTP(t, ""), used: map[string]bool{}, answers: &strings.Builder{}}
	links, err := questions.NewLinks(config.NewSecret(strings.Repeat("5a", 32)))
	if err != nil {
		t.Fatal(err)
	}
	if desk.service, err = questions.NewService(desk.pool, links, desk.files); err != nil {
		t.Fatal(err)
	}
	bot, err := questions.NewBot(desk.pool, links, "https://alshimy.example")
	if err != nil {
		t.Fatal(err)
	}
	foundation, err := NewQuestionFoundation(desk.service, bot, testWebhookSecret)
	if err != nil {
		t.Fatal(err)
	}
	site, err := settings.NewService(desk.pool)
	if err != nil {
		t.Fatal(err)
	}
	siteFoundation, err := NewSettingsFoundation(site, "")
	if err != nil {
		t.Fatal(err)
	}
	numbers, err := dashboard.NewService(desk.boardOf(desk.content))
	if err != nil {
		t.Fatal(err)
	}
	board, err := NewDashboardFoundation(numbers)
	if err != nil {
		t.Fatal(err)
	}
	admin := desk.router.Group("/api/v1/admin")
	mountQuestionAdminRoutes(admin, foundation, desk.boundary)
	mountSettingsRoutes(admin, siteFoundation, desk.boundary)
	mountDashboardRoutes(admin, board, desk.boundary)
	desk.exec(`UPDATE site_settings SET question_intake_open = true`)
	return desk
}

// boardOf is what the dashboard is read from, with these films on their way.
func (d *questionDesk) boardOf(films interface {
	VideoUploads(ctx context.Context) ([]content.LessonVideoUpload, error)
}) dashboard.Options {
	d.Helper()
	site, err := publicsite.NewStore(d.pool, d.files.PublicURL)
	if err != nil {
		d.Fatal(err)
	}
	return dashboard.Options{DB: d.pool, Films: films, Live: d.live, Promos: d.promos, Site: site, EmailsOn: true, EmailDailyLimit: 100}
}

func (d *questionDesk) exec(statement string, args ...any) {
	d.Helper()
	if _, err := d.pool.Exec(context.Background(), statement, args...); err != nil {
		d.Fatalf("%s: %v", statement, err)
	}
}

// deskQuestion is what the tests need of a question as the panel sees it.
type deskQuestion struct {
	ID      string
	Version int
	Code    string
	Status  string
}

// ask stores a question with marks that no answer of the panel may show, and one,
// the name, that only the whole question shows.
func (d *questionDesk) ask() deskQuestion {
	d.Helper()
	name := "سائل تجريبي"
	receipt, err := d.service.Ask(context.Background(), questions.Submission{
		RequestID: uuid.NewString(), Email: uuid.NewString()[:8] + ".marked-asker@example.net", Name: &name,
		Body: "سؤال تجريبي عن الصلاة", Channel: "email", Network: netip.MustParseAddr("203.0.113.77"),
	})
	if err != nil {
		d.Fatal(err)
	}
	question := deskQuestion{Version: 1, Code: receipt.Code, Status: questions.StatusReceived}
	if err := d.pool.QueryRow(context.Background(), `UPDATE questions SET channel = 'telegram', telegram_chat_id = 9912345678, telegram_linked_at = now()
		WHERE code = $1 RETURNING id::text, version`, receipt.Code).Scan(&question.ID, &question.Version); err != nil {
		d.Fatal(err)
	}
	return question
}

// press calls a route by its name in the list of routes, for one question.
func (d *questionDesk) press(method, route string, question *deskQuestion, payload string, status int, holds string) *httptest.ResponseRecorder {
	d.Helper()
	d.used[method+" /api/v1/admin"+route] = true
	path, version := route, 0
	if question != nil {
		path = strings.Replace(route, ":id", question.ID, 1)
		if method != http.MethodGet {
			version = question.Version
		}
	}
	response := d.callWith(method, path, payload, version)
	d.answers.WriteString(response.Body.String())
	if response.Code != status || !strings.Contains(response.Body.String(), holds) || response.Header().Get("Cache-Control") != "no-store" {
		d.Fatalf("%s %s = %d %s (%s), want %d %s", method, path, response.Code, response.Body, response.Header().Get("Cache-Control"), status, holds)
	}
	if question != nil && response.Code == http.StatusOK {
		if err := json.Unmarshal(response.Body.Bytes(), question); err != nil {
			d.Fatal(err)
		}
	}
	return response
}

func deskAnswer(text, visibility string) string {
	return `{"text":"` + text + `","voice_id":null,"item_id":null,"item_at_sec":null,"visibility":"` + visibility + `"}`
}

func deskPublication(title, despite string) string {
	return `{"title":"` + title + `","body":"","category_id":null,"reviewed":true,"despite":` + despite + `}`
}

// US3 from the list to the correction, and US7 to the public and back. FR-039, Q6: no answer of any of these
// routes has the address, the chat or the network of the asker.
func TestAnsweringOverHTTP(t *testing.T) {
	desk := newQuestionDesk(t)
	question, spam := desk.ask(), desk.ask()

	list := desk.press(http.MethodGet, "/questions", nil, "", http.StatusOK, `"counts":{"new":2,"drafts":0,"answered":0,"closed":0,"to_publish":0,"published":0}`)
	if strings.Contains(list.Body.String(), "سائل") {
		t.Errorf("the list shows a name: %s", list.Body)
	}
	desk.press(http.MethodPost, "/questions/search", nil, `{"q":"الصلاه","category":null,"page":1}`, http.StatusOK, `"total":2`)
	desk.press(http.MethodPost, "/questions/search", nil, `{"q":"marked-asker"}`, http.StatusOK, `"total":0`)
	desk.press(http.MethodGet, "/questions/:id", &question, "", http.StatusOK, `"name":"سائل تجريبي"`)

	desk.press(http.MethodPut, "/questions/:id/draft", &question, deskAnswer("[نص رد الشيخ]", "publishable"), http.StatusOK, `"self":true`)
	desk.press(http.MethodGet, "/questions/:id/voice", &question, "", http.StatusNotFound, "NOT_FOUND")
	desk.press(http.MethodPut, "/questions/:id/category", &question, `{"category_id":"`+desk.category+`"}`, http.StatusOK, `"name":"علم تجريبي"`)
	desk.press(http.MethodPost, "/questions/:id/answer", &question, deskAnswer("[نص رد الشيخ]", "publishable"), http.StatusOK, `"status":"answered"`)
	desk.press(http.MethodGet, "/attention", nil, "", http.StatusOK, `{"questions":1,"to_publish":1,"failed_deliveries":0,"lessons":0,"grading":0}`)
	desk.press(http.MethodGet, "/dashboard", nil, "", http.StatusOK, `"activity":[{"at":"`)
	desk.exec(`UPDATE answer_deliveries SET status = 'failed', reason = 'email_refused'`)
	desk.press(http.MethodGet, "/attention", nil, "", http.StatusOK, `"failed_deliveries":1`)
	desk.press(http.MethodPost, "/questions/:id/deliveries", &question, "", http.StatusOK, `"reason":"email_refused"`)
	// The places that may say who asked come back, and the same request with them passes.
	found := desk.press(http.MethodPut, "/questions/:id/publication", &question, deskPublication("سؤال لسائل عن الصلاة", "[]"), 422, `"code":"PERSONAL_DETAILS_FOUND"`)
	places := `[{"where":"title","kind":"name","text":"لسائل"}]`
	if !strings.Contains(found.Body.String(), `"findings":`+places) {
		t.Errorf("the places are %s", found.Body)
	}
	desk.press(http.MethodPut, "/questions/:id/publication", &question, deskPublication("سؤال لسائل عن الصلاة", places), http.StatusOK, `"publication":{"number":1,"title":"سؤال لسائل عن الصلاة"`)
	desk.press(http.MethodPut, "/questions/:id/featured", &question, `{"featured":true}`, http.StatusOK, `"featured":true`)
	desk.press(http.MethodGet, "/questions?tab=published", nil, "", http.StatusOK, `"total":1`)
	desk.press(http.MethodDelete, "/questions/:id/publication", &question, "", http.StatusOK, `"published_at":null`)
	desk.press(http.MethodPatch, "/questions/:id/answer", &question,
		`{"text":"[نص رد الشيخ] بعد التعديل","voice_id":null,"item_id":null,"item_at_sec":null,"visibility":"private","resend":true}`, http.StatusOK, `"visibility":"private"`)
	desk.press(http.MethodGet, "/attention", nil, "", http.StatusOK, `{"questions":1,"to_publish":0,"failed_deliveries":0,"lessons":0,"grading":0}`)

	closing := fmt.Sprintf(`{"questions":[{"id":%q,"version":%d}],"reason":"duplicate"}`, spam.ID, spam.Version)
	if gone := desk.press(http.MethodPost, "/questions/close", nil, closing, http.StatusNoContent, ""); gone.Body.Len() != 0 {
		t.Errorf("closing answered %s", gone.Body)
	}
	desk.press(http.MethodGet, "/questions/:id", &spam, "", http.StatusOK, `"close_reason":"duplicate"`)
	desk.press(http.MethodPost, "/questions/:id/reopen", &spam, "", http.StatusOK, `"status":"received"`)
	if gone := desk.press(http.MethodDelete, "/questions/:id", &spam, "", http.StatusNoContent, ""); gone.Body.Len() != 0 {
		t.Errorf("deleting answered %s", gone.Body)
	}
	desk.press(http.MethodGet, "/questions/:id", &spam, "", http.StatusNotFound, "NOT_FOUND")

	desk.press(http.MethodPut, "/question-intake", nil, `{"open":false,"message":" رسالة تجريبية "}`, http.StatusOK, `{"open":false,"message":"رسالة تجريبية"}`)

	for _, mark := range []string{"marked-asker", "example.net", "9912345678", "203.0.113"} {
		if strings.Contains(desk.answers.String(), mark) {
			t.Errorf("an answer of the panel shows %q", mark)
		}
	}
	// A route that is added later has to be walked here as well.
	for _, route := range frozenRoutes(t) {
		path := strings.SplitN(route, " ", 2)[1]
		ofQuestions := strings.HasPrefix(path, "/api/v1/admin/question") || path == "/api/v1/admin/attention" || path == "/api/v1/admin/dashboard"
		if ofQuestions && !desk.used[route] {
			t.Errorf("%s was not looked through for the asker's address", route)
		}
	}
}

func TestWhatTheInboxRefuses(t *testing.T) {
	desk := newQuestionDesk(t)
	fresh, sent, open := desk.ask(), desk.ask(), desk.ask()
	desk.press(http.MethodPost, "/questions/:id/answer", &open, deskAnswer("[نص رد الشيخ]", "publishable"), http.StatusOK, `"status":"answered"`)
	desk.press(http.MethodPost, "/questions/:id/answer", &sent, deskAnswer("[نص رد الشيخ]", "private"), http.StatusOK, `"status":"answered"`)
	stale := fresh
	stale.Version = 7
	nobody := deskQuestion{ID: uuid.NewString(), Version: 1}
	broken := deskQuestion{ID: "x", Version: 1}
	many := slices.Repeat([]string{`{"id":"` + fresh.ID + `","version":1}`}, 51)

	for _, refused := range []struct {
		name, method, route string
		question            *deskQuestion
		payload             string
		status              int
		holds               string
	}{
		{"a tab that is none", http.MethodGet, "/questions?tab=all", nil, "", 422, `"pointer":"#/tab"`},
		{"a question that is none", http.MethodGet, "/questions/:id", &nobody, "", 404, "NOT_FOUND"},
		{"an id that is none", http.MethodPut, "/questions/:id/draft", &broken, deskAnswer("x", "private"), 404, "NOT_FOUND"},
		{"deleting an old version", http.MethodDelete, "/questions/:id", &stale, "", 409, "EDIT_CONFLICT"},
		{"deleting a question that is none", http.MethodDelete, "/questions/:id", &nobody, "", 404, "NOT_FOUND"},
		{"an answer without a part", http.MethodPost, "/questions/:id/answer", &fresh, deskAnswer("", "private"), 422, "ANSWER_EMPTY"},
		{"a visibility that is none", http.MethodPost, "/questions/:id/answer", &fresh, deskAnswer("x", "public"), 422, `"pointer":"#/visibility"`},
		{"two wrong fields", http.MethodPut, "/questions/:id/draft", &fresh, `{"text":"x","item_at_sec":3}`, 422, `"pointer":"#/visibility"`},
		{"a field that the page does not send", http.MethodPut, "/questions/:id/draft", &fresh, `{"text":"x","visibility":"private","resend":true}`, 400, "MALFORMED"},
		{"more than 64 KB", http.MethodPut, "/questions/:id/draft", &fresh, deskAnswer(strings.Repeat("س", 33<<10), "private"), 413, "CONTENT_TOO_LARGE"},
		{"an old version", http.MethodPut, "/questions/:id/draft", &stale, deskAnswer("x", "private"), 409, "EDIT_CONFLICT"},
		{"the draft route on a sent answer", http.MethodPut, "/questions/:id/draft", &sent, deskAnswer("x", "private"), 409, "UNSUPPORTED_STATE_TRANSITION"},
		{"a second answer", http.MethodPost, "/questions/:id/answer", &sent, deskAnswer("x", "private"), 409, "UNSUPPORTED_STATE_TRANSITION"},
		{"opening a private answer", http.MethodPatch, "/questions/:id/answer", &sent, deskAnswer("x", "publishable"), 422, "PRIVATE_STAYS_PRIVATE"},
		{"sending again while it is on its way", http.MethodPost, "/questions/:id/deliveries", &sent, "", 409, "UNSUPPORTED_STATE_TRANSITION"},
		{"a علم that is none", http.MethodPut, "/questions/:id/category", &fresh, `{"category_id":"` + uuid.NewString() + `"}`, 422, `"pointer":"#/category_id"`},
		{"publishing a private answer", http.MethodPut, "/questions/:id/publication", &sent, deskPublication("سؤال تجريبي", "[]"), 422, "ANSWER_IS_PRIVATE"},
		{"publishing without an answer", http.MethodPut, "/questions/:id/publication", &fresh, deskPublication("سؤال تجريبي", "[]"), 409, "UNSUPPORTED_STATE_TRANSITION"},
		{"publishing without having looked", http.MethodPut, "/questions/:id/publication", &open, `{"title":"سؤال تجريبي","body":"","category_id":null,"despite":[]}`, 422, "NOT_REVIEWED"},
		{"publishing without a title", http.MethodPut, "/questions/:id/publication", &open, deskPublication("", "[]"), 422, `"pointer":"#/title"`},
		{"publishing with a name", http.MethodPut, "/questions/:id/publication", &open, deskPublication("سؤال ولسائل", "[]"), 422, `"findings":[{"where":"title","kind":"name","text":"ولسائل"}]`},
		{"taking back what is not public", http.MethodDelete, "/questions/:id/publication", &open, "", 409, "UNSUPPORTED_STATE_TRANSITION"},
		{"putting first what is not public", http.MethodPut, "/questions/:id/featured", &open, `{"featured":true}`, 409, "UNSUPPORTED_STATE_TRANSITION"},
		{"closing nothing", http.MethodPost, "/questions/close", nil, `{"questions":[],"reason":"duplicate"}`, 422, `"pointer":"#/questions"`},
		{"closing 51", http.MethodPost, "/questions/close", nil, `{"questions":[` + strings.Join(many, ",") + `],"reason":"duplicate"}`, 422, `"pointer":"#/questions"`},
		{"closing without a reason", http.MethodPost, "/questions/close", nil, `{"questions":[{"id":"` + fresh.ID + `","version":1}]}`, 422, `"pointer":"#/reason"`},
		{"an intake that says nothing", http.MethodPut, "/question-intake", nil, `{"message":""}`, 422, `"pointer":"#/open"`},
		{"a long message", http.MethodPut, "/question-intake", nil, `{"open":true,"message":"` + strings.Repeat("م", 301) + `"}`, 422, `"pointer":"#/message"`},
	} {
		t.Run(refused.name, func(t *testing.T) {
			own := *desk
			http := *desk.youTubeHTTP
			http.T = t
			own.youTubeHTTP = &http
			own.press(refused.method, refused.route, refused.question, refused.payload, refused.status, refused.holds)
		})
	}
	// Whoever changes something has to say which version was seen.
	for _, route := range []string{"PUT draft", "POST answer", "PATCH answer", "POST deliveries", "PUT category", "POST reopen",
		"PUT publication", "DELETE publication", "PUT featured"} {
		method, end, _ := strings.Cut(route, " ")
		payload := map[string]string{"category": `{"category_id":null}`, "featured": `{"featured":true}`}[end]
		if route == "PUT publication" {
			payload = deskPublication("سؤال تجريبي", "[]")
		}
		if end == "draft" || end == "answer" {
			payload = deskAnswer("x", "private")
		}
		response := desk.call(method, "/questions/"+fresh.ID+"/"+end, payload)
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"parameter":"If-Match"`) {
			t.Errorf("%s without a version = %d %s", route, response.Code, response.Body)
		}
	}
	desk.press(http.MethodGet, "/questions/:id", &fresh, "", http.StatusOK, `"answer":null`)
	if fresh.Version != 1 {
		t.Errorf("refused requests made version %d", fresh.Version)
	}
}

// The numbers beside the entries of the panel (PRD §5.1).
func TestWhatWaitsForAnAdmin(t *testing.T) {
	desk := newQuestionDesk(t)
	desk.exec(`INSERT INTO series (title, slug, category_id, status, award_type, missing_held_at)
		SELECT 'سلسلة تجريبية ' || n, 'سلسلة-تجريبية-' || n, $1, 'ongoing', 'none', now() FROM generate_series(1, 2) n`, desk.category)
	desk.exec(`UPDATE series SET deleted_at = now(), deleted_by = (SELECT id FROM accounts LIMIT 1) WHERE slug = 'سلسلة-تجريبية-2'`)
	var itemType string
	if err := desk.pool.QueryRow(context.Background(), `SELECT id::text FROM item_types LIMIT 1`).Scan(&itemType); err != nil {
		t.Fatal(err)
	}
	for n := range 3 {
		desk.want(http.MethodPost, "/items", `{"title":"درس تجريبي `+fmt.Sprint(n)+`","category_id":"`+desk.category+`","item_type_id":"`+itemType+`","recorded_at":"2026-01-02"}`, http.StatusCreated, "")
	}
	desk.exec(`UPDATE items SET review_reason = 'video_back' WHERE title <> 'درس تجريبي 2'`)
	desk.exec(`UPDATE items SET deleted_at = now(), deleted_by = (SELECT id FROM accounts LIMIT 1) WHERE title = 'درس تجريبي 1'`)
	desk.press(http.MethodGet, "/attention", nil, "", http.StatusOK, `{"questions":0,"to_publish":0,"failed_deliveries":0,"lessons":2,"grading":0}`)

	// Of the films on their way, only one that failed needs somebody.
	numbers, err := dashboard.NewService(desk.boardOf(filmsOnTheirWay{media.FilmUploading, media.FilmPreparing, media.FilmFailed, media.FilmStopped}))
	if err != nil {
		t.Fatal(err)
	}
	if waiting, err := numbers.Attention(context.Background()); err != nil || waiting.Lessons != 3 {
		t.Errorf("with a film that failed: %+v, %v", waiting, err)
	}
}

type filmsOnTheirWay []media.FilmStatus

func (films filmsOnTheirWay) VideoUploads(context.Context) ([]content.LessonVideoUpload, error) {
	uploads := make([]content.LessonVideoUpload, len(films))
	for i, status := range films {
		uploads[i].Upload = &content.VideoUpload{Status: status}
	}
	return uploads, nil
}
