//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/dashboard"
)

// The whole board over the real session and services. Its numbers are tested in
// internal/dashboard; here it is what the panel is told.
func TestTheBoardOverHTTP(t *testing.T) {
	desk := newQuestionDesk(t)
	question := desk.ask()
	desk.exec(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username": "alshimy_example_bot", "waiting": 0}')`)
	response := desk.press(http.MethodGet, "/dashboard", nil, "", http.StatusOK, "")
	var board map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &board); err != nil {
		t.Fatal(err)
	}
	for name, holds := range map[string]string{
		"live":      `null`,
		"hero":      `null`,
		"attention": `{"questions":1,"to_publish":0,"failed_deliveries":0,"lessons":0,"grading":0,"oldest_question_at":"`,
		"week":      `{"plays":0,"plays_before":null,"questions_answered":0,"questions_received":1,"accounts":0,"accounts_before":0,"exams_submitted":0,"exams_passed":0}`,
		"activity":  `"kind":"question_received","by":null,"text":null,"link":"/admin/questions/` + question.ID + `"}]`,
		"services":  `"telegram":{"state":"ok","waiting":0,"since":null,`,
	} {
		if !strings.Contains(string(board[name]), holds) {
			t.Errorf("%s = %s, want %s", name, board[name], holds)
		}
	}
	// The name of the bot belongs to the form, and the board has no use for it.
	for _, word := range []string{"سائل", "الصلاة", question.Code, "alshimy_example_bot"} {
		if strings.Contains(response.Body.String(), word) {
			t.Errorf("the board shows %q", word)
		}
	}
}

// FR-042: a play is counted from our own pages, without a cookie, and nothing about
// who listens is kept.
func TestPlaysOverHTTP(t *testing.T) {
	desk := newQuestionDesk(t)
	service, err := dashboard.NewService(desk.boardOf(desk.content))
	if err != nil {
		t.Fatal(err)
	}
	foundation, err := NewDashboardFoundation(service)
	if err != nil {
		t.Fatal(err)
	}
	site := newAskSite(t, desk.pool, fixtureHumanCheck(t))
	mountPlays(site.router.Group("/api/v1"), foundation, site.boundary)

	var lesson string
	if err := desk.pool.QueryRow(context.Background(), `
		WITH s AS (INSERT INTO series (title, slug, category_id, state, published_at) VALUES ('سلسلة تجريبية', 'سلسلة-تجريبية', $1, 'published', now()) RETURNING id)
		INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, state, published_at)
		SELECT id, 1, 'درس تجريبي', '2027-01-01', 'youtube', 'AAAAAAAAAA1', 'published', now() FROM s RETURNING id::text`, desk.category).Scan(&lesson); err != nil {
		t.Fatal(err)
	}
	play := func(body string, change func(*http.Request)) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/plays", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "https://alshimy.example")
		if change != nil {
			change(request)
		}
		response := httptest.NewRecorder()
		site.router.ServeHTTP(response, request)
		return response
	}
	of := func(id string) string { return `{"item_id":"` + id + `"}` }

	for _, id := range []string{lesson, lesson, uuid.NewString(), "x"} {
		response := play(of(id), nil)
		site.want(response, http.StatusNoContent, "")
		if response.Body.Len() != 0 || len(response.Header().Values("Set-Cookie")) != 0 {
			t.Errorf("%s: %s, %v", id, response.Body, response.Header())
		}
	}
	site.want(play(of(lesson), func(r *http.Request) { r.Header.Set("Origin", "https://another.example") }), http.StatusForbidden, "ORIGIN_NOT_ALLOWED")
	site.want(play(of(lesson), func(r *http.Request) { r.Header.Del("Origin") }), http.StatusForbidden, "ORIGIN_NOT_ALLOWED")
	site.want(play(`{"item_id":"`+lesson+`","who":"x"}`, nil), http.StatusBadRequest, "MALFORMED")
	site.want(play(of(strings.Repeat("a", 300)), nil), http.StatusRequestEntityTooLarge, "CONTENT_TOO_LARGE")
	site.want(play(of(lesson), func(*http.Request) { site.limits.allowed = false }), http.StatusTooManyRequests, "RATE_LIMITED")

	var counted string
	if err := desk.pool.QueryRow(context.Background(), `SELECT string_agg(plays || ' ' || (item_id = $1), ',') FROM play_counts`, lesson).Scan(&counted); err != nil || counted != "2 true" {
		t.Errorf("counted: %s, %v", counted, err)
	}
	if strings.Contains(site.log.String(), lesson) {
		t.Errorf("the log says what was played: %s", site.log)
	}
}
