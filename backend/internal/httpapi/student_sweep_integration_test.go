//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/exams"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/listening"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
)

// studentSite is the routes of the sessions and of /me on a real database.
type studentSite struct {
	*testing.T
	pool   *pgxpool.Pool
	router *gin.Engine
	exams  *exams.Service
	// logs is what the routes of the admins wrote.
	logs *syncBuffer
}

func newStudentSite(t *testing.T) *studentSite {
	t.Helper()
	return newStudentSiteCounting(t, admissionRateStore{allowed: true})
}

// newStudentSiteCounting has the store that its limits ask.
func newStudentSiteCounting(t *testing.T, store ratelimit.Store) *studentSite {
	t.Helper()
	pool := freshHTTPAdmissionPool(t)
	router, sessions := realSessionRouterWithFoundation(t, pool, testCompromisedSource(t))
	limiter, err := ratelimit.New(store, bytes.Repeat([]byte{0x33}, 32), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	students, err := identity.NewStudents(pool, realEmailCodes(t, pool))
	if err != nil {
		t.Fatal(err)
	}
	progress, err := listening.NewStore(pool, func(key string) string { return "https://media.example/" + key })
	if err != nil {
		t.Fatal(err)
	}
	service, err := exams.NewService(pool)
	if err != nil {
		t.Fatal(err)
	}
	foundation, err := NewStudentFoundation(StudentFoundationOptions{Students: students, Listening: progress, Exams: service, Limiter: limiter, Fresh: 10 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	mountStudentRoutes(router.Group("/api/v1"), foundation, studentBoundary{
		sessions: sessions, authenticator: sessions.authenticator, principals: identity.NewDBPrincipalResolver(pool),
		logger: logging.New(io.Discard, "alshimy-api-test", "development", logging.LevelFromString("info")),
	})
	logs := &syncBuffer{}
	logger := logging.New(logs, "alshimy-api-test", "development", logging.LevelFromString("debug"))
	router.Use(requestLogger(logger))
	mountStudentAdminRoutes(router.Group("/api/v1/admin"), foundation, adminBoundary{
		sessions: sessions, authenticator: sessions.authenticator, principals: identity.NewDBPrincipalResolver(pool), logger: logger,
	})
	return &studentSite{t, pool, router, service, logs}
}

func (s *studentSite) exec(sql string, args ...any) {
	s.Helper()
	if _, err := s.pool.Exec(context.Background(), sql, args...); err != nil {
		s.Fatal(err)
	}
}

// browser is somebody who is signed in.
type browser struct {
	site    *studentSite
	account string
	cookie  *http.Cookie
	csrf    string
}

// student makes an account with that name and signs in.
func (s *studentSite) student(email, name string) *browser {
	s.Helper()
	insertHTTPSessionAccount(s.T, s.pool, email, identity.StatusActive, true)
	var id string
	if err := s.pool.QueryRow(context.Background(), `UPDATE accounts SET display_name = $2 WHERE email = $1 RETURNING id::text`, email, name).Scan(&id); err != nil {
		s.Fatal(err)
	}
	return s.signIn(id, email)
}

func (s *studentSite) signIn(account, email string) *browser {
	s.Helper()
	login := postSessionLogin(s.T, s.router, email, httpSessionPassword)
	if login.status != http.StatusCreated {
		s.Fatalf("signing in = %d: %s", login.status, login.body)
	}
	return &browser{s, account, authenticatedCookie(s.T, login.setCookie), csrfFromSessionResponse(s.T, login.body)}
}

func (b *browser) ask(method, path, body string) *httptest.ResponseRecorder {
	request := sessionRequest(method, "/api/v1"+path, b.cookie, b.csrf)
	if body != "" {
		request.Body = io.NopCloser(strings.NewReader(body))
		request.ContentLength = int64(len(body))
		request.Header.Set("Content-Type", "application/json")
	}
	return serveSessionRequest(b.site.router, request)
}

// FR-009, FR-046: a route without an id in its request answers about the account
// of the session alone, whatever stands in the database about others.
func TestNothingUnderMeShowsAnotherStudent(t *testing.T) {
	site := newStudentSite(t)
	const theirs, mine = "منى سعيد إبراهيم", "سارة أحمد محمود"
	first := site.student("first@example.com", theirs)
	second := site.student("second@example.com", mine)
	const heard = "سلسلة سمعها طالب تاني"
	site.exec(`INSERT INTO categories (name, slug) VALUES ('فقه', 'فقه')`)
	site.exec(`WITH heard AS (
			INSERT INTO series (title, slug, category_id, status, state, published_at)
			SELECT $1, 'heard', id, 'ongoing', 'published', now() FROM categories WHERE slug = 'فقه' RETURNING id),
		lesson AS (
			INSERT INTO items (series_id, number, title, recorded_at, duration_sec, video_source, youtube_video_id, state, published_at)
			SELECT id, 1, 'درس 1', '2026-01-01', 60, 'youtube', 'abcdefghijk', 'published', now() FROM heard RETURNING id)
		INSERT INTO listening_progress (account_id, item_id, heard, heard_at) SELECT $2::uuid, id, true, now() FROM lesson`, heard, first.account)
	site.exec(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username":"alshimy_example_bot"}')`)
	for _, route := range studentRoutes(t, site.router) {
		if route.foreign != ownAccountOnly || route.key == deleteOwn {
			continue
		}
		rec := second.ask(route.method, strings.TrimPrefix(route.path, "/api/v1"), route.body)
		if rec.Code >= http.StatusBadRequest {
			t.Errorf("%s = %d: %s", route.key, rec.Code, rec.Body.String())
		}
		for _, secret := range []string{theirs, heard, "first@example.com", first.account} {
			if strings.Contains(rec.Body.String(), secret) {
				t.Errorf("%s shows another student", route.key)
			}
		}
	}
	if rec := first.ask(http.MethodGet, "/me", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), theirs) {
		t.Errorf("after the second student's requests the first one has %s", rec.Body.String())
	}
	if rec := first.ask(http.MethodGet, "/me/series", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `{"data":[{"title":"`+heard+`","slug":"heard","image":null,"heard":1,"lessons":1,"at":"`) {
		t.Errorf("the first student's series = %d: %s", rec.Code, rec.Body.String())
	}
	for _, path := range []string{"/me/series", "/me/listening"} {
		if rec := second.ask(http.MethodGet, path, ""); rec.Body.String() != `{"data":[]}` {
			t.Errorf("%s of a student who heard nothing is %s", path, rec.Body.String())
		}
	}

	// The last of them ends the account, and no other one.
	if rec := second.ask(http.MethodDelete, "/me", ""); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Errorf("%s = %d: %s", deleteOwn, rec.Code, rec.Body.String())
	}
	if rec := first.ask(http.MethodGet, "/me/series", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), heard) {
		t.Errorf("after another account was deleted: %d %s", rec.Code, rec.Body.String())
	}
}

const deleteOwn = "DELETE /api/v1/me"

// FR-013, FR-014: what one device sends is there on the next one, in the shape of
// contracts/http-api.md.
func TestListeningOverHTTP(t *testing.T) {
	site := newStudentSite(t)
	phone := site.student("student@example.com", "سارة أحمد محمود")
	laptop := site.signIn(phone.account, "student@example.com")
	other := site.student("other@example.com", "منى سعيد إبراهيم")
	site.exec(`INSERT INTO categories (name, slug) VALUES ('فقه', 'فقه')`)
	const series, lesson, film = "66666666-6666-4666-8666-666666666666", "77777777-7777-4777-8777-777777777771", "77777777-7777-4777-8777-777777777772"
	site.exec(`INSERT INTO series (id, title, slug, category_id, status, state, published_at)
		SELECT $1::uuid, 'سلسلة', 'series', id, 'ongoing', 'published', now() FROM categories WHERE slug = 'فقه'`, series)
	for number, id := range []string{lesson, film} {
		site.exec(`INSERT INTO items (id, series_id, number, title, recorded_at, duration_sec, video_source, youtube_video_id, state, published_at)
			VALUES ($1::uuid, $2::uuid, $3::int, 'درس', '2026-01-01', 3000, 'youtube', 'abcdefghijk', 'published', now())`, id, series, number+1)
	}

	rec := phone.ask(http.MethodPost, "/me/listening", `{"changes":[
		{"item":"`+lesson+`","sound":{"sec":1800,"duration":3000,"ago":0.25},"film":null,"heard":null},
		{"item":"`+film+`","sound":{"sec":300,"duration":3000,"ago":null},"film":{"sec":750,"duration":2900,"ago":60},"heard":{"value":true,"ago":90}},
		{"item":"88888888-8888-4888-8888-888888888888","heard":{"value":true,"ago":0}}]}`)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("sending = %d: %s", rec.Code, rec.Body.String())
	}
	rec = laptop.ask(http.MethodGet, "/me/listening", "")
	for _, part := range []string{
		`{"data":[{"item":"` + lesson + `","series":"` + series + `","sound":{"sec":1800,"duration":3000},"film":null,"last":"sound","heard":false,"at":"`,
		`{"item":"` + film + `","series":"` + series + `","sound":{"sec":300,"duration":3000},"film":{"sec":750,"duration":2900},"last":"film","heard":true,"at":"`,
	} {
		if !strings.Contains(rec.Body.String(), part) {
			t.Errorf("the laptop is missing %s in %s", part, rec.Body.String())
		}
	}
	if rec.Code != http.StatusOK || strings.Count(rec.Body.String(), `"item"`) != 2 || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("fetching = %d, %q: %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
	}
	if rec := other.ask(http.MethodGet, "/me/listening", ""); rec.Body.String() != `{"data":[]}` {
		t.Errorf("another student sees %s", rec.Body.String())
	}

	for name, body := range map[string]string{
		"nothing":               `{"changes":[]}`,
		"a mark without value":  `{"changes":[{"item":"` + lesson + `","heard":{"ago":1}}]}`,
		"a place without place": `{"changes":[{"item":"` + lesson + `","sound":{"duration":3000,"ago":1}}]}`,
	} {
		if rec := phone.ask(http.MethodPost, "/me/listening", body); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"#/changes"`) {
			t.Errorf("%s = %d: %s", name, rec.Code, rec.Body.String())
		}
	}
	for name, body := range map[string]string{
		"a time of the device": `{"changes":[{"item":"` + lesson + `","sound":{"sec":1,"duration":3000,"ago":1,"at":"2026-01-01T00:00:00Z"}}]}`,
		"somebody else":        `{"account":"` + other.account + `","changes":[{"item":"` + lesson + `","heard":{"value":true,"ago":1}}]}`,
		"words for a number":   `{"changes":[{"item":"` + lesson + `","sound":{"sec":"60","duration":3000,"ago":1}}]}`,
	} {
		if rec := phone.ask(http.MethodPost, "/me/listening", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d: %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := laptop.ask(http.MethodGet, "/me/listening", ""); strings.Count(rec.Body.String(), `"sec":1800`) != 1 {
		t.Errorf("after the refusals: %s", rec.Body.String())
	}
}

// FR-009, FR-010, BR-A3.
func TestMyAccountOverHTTP(t *testing.T) {
	site := newStudentSite(t)
	me := site.student("student@example.com", "سارة")
	if rec := me.ask(http.MethodGet, "/me", ""); rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "private, no-store" ||
		rec.Body.String() != `{"name":"سارة","name_complete":false,"name_locked":false,"email":"student@example.com","telegram":null}` {
		t.Fatalf("GET /me = %d, %q: %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
	}
	for name, code := range map[string]string{
		"سارة أحمد": "TOO_FEW_WORDS", "Sara Ahmed Mahmoud": "LETTERS_ONLY", "ا ب ت": "TOO_SHORT", strings.Repeat("سارة ", 13): "TOO_LONG",
	} {
		rec := me.ask(http.MethodPatch, "/me", `{"name":"`+name+`"}`)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), code) ||
			!strings.Contains(rec.Body.String(), "#/name") || strings.Contains(rec.Body.String(), strings.TrimSpace(name)) {
			t.Errorf("%s = %d: %s", code, rec.Code, rec.Body.String())
		}
	}
	if rec := me.ask(http.MethodPatch, "/me", `{"name":" سارة  أحمد محمود"}`); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"name":"سارة أحمد محمود","name_complete":true`) {
		t.Errorf("a complete name = %d: %s", rec.Code, rec.Body.String())
	}
	site.exec(`UPDATE accounts SET name_locked_at = now() WHERE id = $1::uuid`, me.account)
	if rec := me.ask(http.MethodPatch, "/me", `{"name":"سارة أحمد علي"}`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "NAME_LOCKED") {
		t.Errorf("a locked name = %d: %s", rec.Code, rec.Body.String())
	}
	// A stopped account is refused with the next request, without a new sign-in.
	site.exec(`UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1::uuid`, me.account)
	if rec := me.ask(http.MethodGet, "/me", ""); rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
		t.Errorf("a stopped account = %d", rec.Code)
	}
}

// FR-009: a student sees the own open devices, and ends all of them at once.
func TestAStudentsOwnDevices(t *testing.T) {
	site := newStudentSite(t)
	phone := site.student("student@example.com", "سارة أحمد محمود")
	laptop := site.signIn(phone.account, "student@example.com")
	other := site.student("other@example.com", "منى سعيد إبراهيم")
	rec := phone.ask(http.MethodGet, "/sessions", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || strings.Count(rec.Body.String(), `"id"`) != 2 ||
		strings.Count(rec.Body.String(), `"current":true`) != 1 {
		t.Fatalf("the open devices = %d, %q: %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
	}
	if rec := phone.ask(http.MethodDelete, "/sessions", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("ending all = %d: %s", rec.Code, rec.Body.String())
	}
	for name, gone := range map[string]*browser{"this device": phone, "the other device": laptop} {
		if rec := gone.ask(http.MethodGet, "/me", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s after ending all = %d", name, rec.Code)
		}
	}
	if rec := other.ask(http.MethodGet, "/me", ""); rec.Code != http.StatusOK {
		t.Errorf("another student was signed out as well: %d", rec.Code)
	}
}
