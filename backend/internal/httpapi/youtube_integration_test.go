//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/live"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/media/mediatest"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
	"github.com/Owlah2025/alshimy/backend/internal/youtube/youtubetest"
)

// youTubeHTTP is the content admin behind the real session, boundary and
// database, with a fake YouTube behind it.
type youTubeHTTP struct {
	*testing.T
	pool     *pgxpool.Pool
	fake     *youtubetest.Server
	live     *live.Service
	promos   *live.Promos
	files    *mediatest.Storage
	media    *media.Service
	content  *content.Service
	boundary adminBoundary
	router   *gin.Engine
	cookie   *http.Cookie
	csrf     string
	category string
}

func newYouTubeHTTP(t *testing.T, key string) *youTubeHTTP {
	t.Helper()
	return newYouTubeHTTPOn(t, key, freshHTTPAdmissionPool(t))
}

func newYouTubeHTTPOn(t *testing.T, key string, pool *pgxpool.Pool) *youTubeHTTP {
	t.Helper()
	h := &youTubeHTTP{T: t, pool: pool, fake: youtubetest.New(), files: mediatest.New()}
	ctx := context.Background()
	if err := h.fake.Do(youtubetest.Command{Do: "reset"}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(h.fake)
	t.Cleanup(server.Close)

	insertHTTPAdmin(t, h.pool, "admin@example.com")
	if err := h.pool.QueryRow(ctx, `INSERT INTO categories (name, slug) VALUES ('علم تجريبي', 'علم-تجريبي') RETURNING id::text`).Scan(&h.category); err != nil {
		t.Fatal(err)
	}

	budget, err := youtube.NewBudget(h.pool)
	if err != nil {
		t.Fatal(err)
	}
	client, err := youtube.New(youtube.Options{APIKey: config.NewSecret(key), BaseURL: server.URL, Meter: budget})
	if err != nil {
		t.Fatal(err)
	}
	service, err := content.NewService(content.Options{DB: h.pool, YouTube: client, PublicURL: h.files.PublicURL})
	if err != nil {
		t.Fatal(err)
	}
	// Without Redis the limiter counts in this process, under the same numbers.
	limiter, err := ratelimit.New(noRedis{}, bytes.Repeat([]byte{0x31}, 32), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	foundation, err := NewContentFoundation(service, limiter)
	if err != nil {
		t.Fatal(err)
	}
	h.live, err = live.NewService(live.Options{DB: h.pool, YouTube: client})
	if err != nil {
		t.Fatal(err)
	}
	h.promos, err = live.NewPromos(h.pool, service)
	if err != nil {
		t.Fatal(err)
	}
	liveFoundation, err := NewLiveFoundation(h.live, h.promos)
	if err != nil {
		t.Fatal(err)
	}
	router, sessions := realSessionRouterWithFoundation(t, h.pool, testCompromisedSource(t))
	h.content = service
	h.boundary = adminBoundary{
		sessions: sessions, authenticator: sessions.authenticator, principals: identity.NewDBPrincipalResolver(h.pool),
		logger: logging.New(io.Discard, "alshimy-api-test", "development", logging.LevelFromString("info")),
	}
	boundary := h.boundary
	v1 := router.Group("/api/v1")
	mountContentRoutes(v1.Group("/admin"), foundation, boundary)
	h.media = trustedMediaService(t, h.pool, h.files)
	mediaFoundation, err := NewMediaFoundation(MediaFoundationOptions{Service: h.media, PublicURL: h.files.PublicURL})
	if err != nil {
		t.Fatal(err)
	}
	mountUploadRoutes(v1.Group("/admin"), mediaFoundation, foundation, boundary)
	mountLiveRoutes(v1.Group("/admin"), liveFoundation, boundary)
	mountPublicLive(v1, h.live)
	h.router = router
	h.signIn("admin@example.com")
	return h
}

func (h *youTubeHTTP) signIn(email string) {
	h.Helper()
	login := postSessionLogin(h.T, h.router, email, httpSessionPassword)
	if login.status != http.StatusCreated {
		h.Fatalf("signing in: %d %s", login.status, login.body)
	}
	h.cookie, h.csrf = authenticatedCookie(h.T, login.setCookie), csrfFromSessionResponse(h.T, login.body)
}

// anotherAdmin is the same site as a second admin sees it.
func (h *youTubeHTTP) anotherAdmin(email string) *youTubeHTTP {
	h.Helper()
	insertHTTPAdmin(h.T, h.pool, email)
	other := *h
	other.signIn(email)
	return &other
}

func insertHTTPAdmin(t *testing.T, pool *pgxpool.Pool, email string) {
	t.Helper()
	ctx := context.Background()
	insertHTTPSessionAccount(t, pool, email, identity.StatusActive, true)
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO admin_entries (email, status, account_id, activated_at)
			SELECT normalized_email, 'active', id, now() FROM accounts WHERE normalized_email = $1 RETURNING account_id::text`, email).Scan(&id); err != nil {
			return err
		}
		return identity.SetRoleInTransaction(ctx, tx, id, identity.RoleAdmin, time.Now().UTC())
	}); err != nil {
		t.Fatal(err)
	}
}

// trustedMediaService is the upload pipeline as the site runs it.
func trustedMediaService(t *testing.T, pool *pgxpool.Pool, files *mediatest.Storage) *media.Service {
	t.Helper()
	writer, err := outbox.NewWriter("test", bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatal(err)
	}
	unavailable, err := media.NewUnavailableScanner("this site has no scanner")
	if err != nil {
		t.Fatal(err)
	}
	scanner, err := media.NewScannerAdapter(unavailable)
	if err != nil {
		t.Fatal(err)
	}
	service, err := media.NewService(media.ServiceOptions{
		DB: pool, Store: files, Outbox: writer, Scanner: scanner, UploadURLExpiry: time.Hour,
		MaxUploadBytes: 5 << 30, OperatingMode: media.OperatingModeTrustedUpload,
	})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

type noRedis struct{}

func (noRedis) Decide(context.Context, []ratelimit.Entry) (bool, error) {
	return false, io.ErrClosedPipe
}

func (h *youTubeHTTP) call(method, path, payload string) *httptest.ResponseRecorder {
	h.Helper()
	return h.callWith(method, path, payload, 0)
}

// callWith names the version that is changed.
func (h *youTubeHTTP) callWith(method, path, payload string, version int) *httptest.ResponseRecorder {
	h.Helper()
	request := sessionRequest(method, "/api/v1/admin"+path, h.cookie, h.csrf)
	if version > 0 {
		request.Header.Set("If-Match", strconv.Quote(strconv.Itoa(version)))
	}
	if payload != "" {
		request.Body = io.NopCloser(strings.NewReader(payload))
		request.ContentLength = int64(len(payload))
		request.Header.Set("Content-Type", "application/json")
	}
	return serveSessionRequest(h.router, request)
}

// want calls and fails unless the answer has this status and holds this text.
func (h *youTubeHTTP) want(method, path, payload string, status int, holds string) *httptest.ResponseRecorder {
	h.Helper()
	response := h.call(method, path, payload)
	if response.Code != status || !strings.Contains(response.Body.String(), holds) {
		h.Fatalf("%s %s = %d %s, want %d %s", method, path, response.Code, response.Body, status, holds)
	}
	return response
}

func previewBody(playlist string) string {
	return `{"url":"https://www.youtube.com/playlist?list=` + playlist + `"}`
}

func (h *youTubeHTTP) importBody(playlist string) string {
	return `{"playlist_id":"` + playlist + `","from_end":false,"title":"سلسلة تجريبية","category_id":"` + h.category +
		`","status":"ongoing","award_type":"none","sync_enabled":true}`
}

const (
	previews = "/youtube/playlist-previews"
	imports  = "/youtube/series-imports"
)

func TestImportOverHTTP(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	h.want(http.MethodPost, previews, previewBody(youtubetest.MainPlaylist), http.StatusOK, `"importable":24`)

	// The browser sends its choices and nothing that YouTube says.
	withTitles := strings.Replace(h.importBody(youtubetest.MainPlaylist), `"from_end"`, `"videos":[{"title":"x"}],"from_end"`, 1)
	h.want(http.MethodPost, imports, withTitles, http.StatusBadRequest, "MALFORMED")

	var result struct {
		Series struct {
			ID          string `json:"id"`
			SyncEnabled bool   `json:"sync_enabled"`
		} `json:"series"`
		Imported           int   `json:"imported"`
		LeftOut            int   `json:"left_out"`
		WithoutDescription []int `json:"without_description"`
	}
	response := h.want(http.MethodPost, imports, h.importBody(youtubetest.MainPlaylist), http.StatusCreated, "")
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Imported != 24 || result.LeftOut != 2 || result.WithoutDescription == nil || !result.Series.SyncEnabled {
		t.Errorf("result = %+v", result)
	}
	h.want(http.MethodPost, imports, h.importBody(youtubetest.MainPlaylist), http.StatusConflict, `"series_id":"`+result.Series.ID+`"`)
	h.want(http.MethodPost, previews, previewBody(youtubetest.MainPlaylist), http.StatusOK, result.Series.ID)
}

func TestEachRefusalOfYouTube(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	for link, code := range map[string]string{
		"https://example.org":                         "NOT_A_PLAYLIST",
		"https://www.youtube.com/playlist?list=LL":    "PERSONAL_PLAYLIST",
		"https://www.youtube.com/watch?v=testvid0001": "NOT_A_PLAYLIST",
	} {
		response := h.want(http.MethodPost, previews, `{"url":"`+link+`"}`, http.StatusUnprocessableEntity, code)
		if !strings.Contains(response.Body.String(), `"pointer":"#/url"`) {
			t.Errorf("%s: %s", link, response.Body)
		}
	}
	h.want(http.MethodPost, previews, `{}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	h.want(http.MethodPost, previews, previewBody("PLtestunknown1"), http.StatusUnprocessableEntity, "PLAYLIST_NOT_AVAILABLE")
	for _, command := range []youtubetest.Command{{Do: "create_playlist", Playlist: "PLtestempty001"}} {
		if err := h.fake.Do(command); err != nil {
			t.Fatal(err)
		}
	}
	h.want(http.MethodPost, previews, previewBody("PLtestempty001"), http.StatusUnprocessableEntity, "PLAYLIST_EMPTY")

	for failure, code := range map[string]string{"500": "YOUTUBE_UNAVAILABLE", "rate": "YOUTUBE_UNAVAILABLE"} {
		if err := h.fake.Do(youtubetest.Command{Do: "fail", As: failure}); err != nil {
			t.Fatal(err)
		}
		h.want(http.MethodPost, imports, h.importBody(youtubetest.MainPlaylist), http.StatusServiceUnavailable, code)
	}
	if err := h.fake.Do(youtubetest.Command{Do: "fail", As: "quota"}); err != nil {
		t.Fatal(err)
	}
	response := h.want(http.MethodPost, previews, previewBody(youtubetest.MainPlaylist), http.StatusServiceUnavailable, "YOUTUBE_LIMIT_REACHED")
	if seconds, err := strconv.Atoi(response.Header().Get("Retry-After")); err != nil || seconds < 1 || seconds > 25*60*60 {
		t.Errorf("Retry-After = %q", response.Header().Get("Retry-After"))
	}
	var series int
	if err := h.pool.QueryRow(context.Background(), `SELECT count(*) FROM series`).Scan(&series); err != nil || series != 0 {
		t.Errorf("%d series were stored, %v", series, err)
	}
}

func TestYouTubeWithoutAWorkingKey(t *testing.T) {
	for name, key := range map[string]string{"none": "", "refused": youtubetest.RefusedKey} {
		t.Run(name, func(t *testing.T) {
			h := newYouTubeHTTP(t, key)
			response := h.want(http.MethodPost, previews, previewBody(youtubetest.MainPlaylist), http.StatusServiceUnavailable, "YOUTUBE_NOT_CONNECTED")
			if key != "" && strings.Contains(response.Body.String(), key) {
				t.Error("the answer shows the key")
			}
			// The rest of the content admin goes on.
			h.want(http.MethodPost, "/series", `{"title":"سلسلة تجريبية","category_id":"`+h.category+`"}`, http.StatusCreated, "")
		})
	}
}

func TestOneAdminAsksYouTubeTwentyTimesAMinute(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	for n := range 20 {
		path, payload := previews, `{"url":"https://example.org"}`
		if n%2 == 1 {
			path, payload = imports, h.importBody("LL")
		}
		h.want(http.MethodPost, path, payload, http.StatusUnprocessableEntity, "")
	}
	response := h.want(http.MethodPost, previews, previewBody(youtubetest.MainPlaylist), http.StatusTooManyRequests, "RATE_LIMITED")
	if response.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	h.want(http.MethodGet, "/series", "", http.StatusOK, "")
}

func TestSyncOverHTTP(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	var imported struct {
		Series struct {
			ID      string `json:"id"`
			Version int    `json:"version"`
		} `json:"series"`
	}
	response := h.want(http.MethodPost, imports, h.importBody(youtubetest.MainPlaylist), http.StatusCreated, `"problem":null`)
	if err := json.Unmarshal(response.Body.Bytes(), &imported); err != nil {
		t.Fatal(err)
	}
	series := "/series/" + imported.Series.ID
	h.want(http.MethodPost, series+"/sync", "", http.StatusOK, `{"added":0,"hidden":0,"updated":0,"left_out":2}`)
	h.want(http.MethodGet, series, "", http.StatusOK, `"left_out":[{"youtube_id":"testvid0007","title":null,"reason":"private"}`)

	// Someone else is at it.
	if _, err := h.pool.Exec(context.Background(), `UPDATE series SET sync_claim = gen_random_uuid(), sync_claim_until = now() + interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	h.want(http.MethodPost, series+"/sync", "", http.StatusConflict, "SYNC_RUNNING")
	if _, err := h.pool.Exec(context.Background(), `UPDATE series SET sync_claim_until = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}

	if err := h.fake.Do(youtubetest.Command{Do: "fail", As: "500"}); err != nil {
		t.Fatal(err)
	}
	h.want(http.MethodPost, series+"/sync", "", http.StatusServiceUnavailable, "YOUTUBE_UNAVAILABLE")
	h.want(http.MethodGet, "/series", "", http.StatusOK, `"sync_problem":"unavailable"`)
	if err := h.fake.Do(youtubetest.Command{Do: "work"}); err != nil {
		t.Fatal(err)
	}

	off := h.callWith(http.MethodPatch, series, `{"sync_enabled":false,"sync_from_end":true}`, imported.Series.Version)
	if off.Code != http.StatusOK || !strings.Contains(off.Body.String(), `"sync_enabled":false,"from_end":true`) || !strings.Contains(off.Body.String(), `"next_sync_at":null,"problem":null`) {
		t.Fatalf("off: %d %s", off.Code, off.Body)
	}
	h.want(http.MethodPost, series+"/sync", "", http.StatusUnprocessableEntity, "#/sync_enabled")
	h.want(http.MethodPost, "/series/00000000-0000-0000-0000-000000000000/sync", "", http.StatusNotFound, "NOT_FOUND")
	h.want(http.MethodPost, "/series", `{"title":"سلسلة تجريبية","category_id":"`+h.category+`","sync_enabled":true}`, http.StatusUnprocessableEntity, "#/sync_enabled")
}

// US5: the question above the lessons, and the decision about one of them.
func TestMissingVideosOverHTTP(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := h.pool.Exec(context.Background(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	var imported struct {
		Series struct {
			ID      string `json:"id"`
			Missing any    `json:"missing"`
			Lessons []struct {
				ID        string `json:"id"`
				YouTubeID string `json:"youtube_video_id"`
				Version   int    `json:"version"`
			} `json:"lessons"`
		} `json:"series"`
	}
	response := h.want(http.MethodPost, imports, h.importBody(youtubetest.MainPlaylist), http.StatusCreated, `"missing":null`)
	if err := json.Unmarshal(response.Body.Bytes(), &imported); err != nil {
		t.Fatal(err)
	}
	private := "private"
	for _, lesson := range imported.Series.Lessons[:20] {
		if err := h.fake.Do(youtubetest.Command{Do: "set", Video: lesson.YouTubeID, Privacy: &private}); err != nil {
			t.Fatal(err)
		}
	}
	series := "/series/" + imported.Series.ID
	h.want(http.MethodPost, series+"/sync", "", http.StatusOK, `"hidden":0`)
	exec(`UPDATE series_videos SET missing_since = missing_since - interval '1 hour'`)
	h.want(http.MethodPost, series+"/sync", "", http.StatusOK, `"hidden":0`)
	h.want(http.MethodGet, series, "", http.StatusOK, `"missing":{"held_since":"`)
	h.want(http.MethodGet, "/series", "", http.StatusOK, `"missing_held":true`)

	confirm := series + "/confirm-missing"
	h.want(http.MethodPost, confirm, `{}`, http.StatusUnprocessableEntity, "#/expected")
	h.want(http.MethodPost, confirm, `{"expected":0}`, http.StatusUnprocessableEntity, "#/expected")
	h.want(http.MethodPost, "/series/00000000-0000-0000-0000-000000000000/confirm-missing", `{"expected":1}`, http.StatusNotFound, "NOT_FOUND")
	changed := h.want(http.MethodPost, confirm, `{"expected":19}`, http.StatusConflict, "MISSING_CHANGED")
	if !strings.Contains(changed.Body.String(), `"count":20`) {
		t.Errorf("the new number is not in %s", changed.Body)
	}
	exec(`UPDATE series SET sync_claim = gen_random_uuid(), sync_claim_until = now() + interval '1 minute'`)
	h.want(http.MethodPost, confirm, `{"expected":20}`, http.StatusConflict, "SYNC_RUNNING")
	exec(`UPDATE series SET sync_claim_until = now() - interval '1 second'`)
	h.want(http.MethodPost, confirm, `{"expected":20}`, http.StatusOK, `{"hidden":20}`)
	h.want(http.MethodGet, series, "", http.StatusOK, `"missing":null`)
	h.want(http.MethodGet, "/series", "", http.StatusOK, `"needs_review":20,"missing_held":false`)

	lesson := imported.Series.Lessons[0]
	review := "/items/" + lesson.ID + "/video-review"
	h.want(http.MethodGet, "/items/"+lesson.ID, "", http.StatusOK, `"review_reason":"video_gone"`)
	h.want(http.MethodPost, review, `{"decision":"publish"}`, http.StatusUnprocessableEntity, "If-Match")
	for _, test := range []struct {
		decision, want string
		version        int
		status         int
	}{
		{"delete", "#/decision", lesson.Version + 1, http.StatusUnprocessableEntity},
		{"publish", "EDIT_CONFLICT", lesson.Version, http.StatusConflict},
		{"audio_only", "NO_PLAYABLE_MEDIA", lesson.Version + 1, http.StatusUnprocessableEntity},
		{"keep_hidden", `"hidden_reason":"manual"`, lesson.Version + 1, http.StatusOK},
		{"publish", `"state":"published"`, lesson.Version + 2, http.StatusOK},
	} {
		response := h.callWith(http.MethodPost, review, `{"decision":"`+test.decision+`"}`, test.version)
		if response.Code != test.status || !strings.Contains(response.Body.String(), test.want) {
			t.Errorf("%s: %d %s", test.decision, response.Code, response.Body)
		}
	}
	h.want(http.MethodGet, "/series", "", http.StatusOK, `"needs_review":19`)
}

// FR-018: the question about the whole site.
func TestConfirmUnfoundOverHTTP(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	exec := func(statement string) {
		t.Helper()
		if _, err := h.pool.Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	const missing, confirm = "/youtube/missing", "/youtube/confirm-missing"
	h.want(http.MethodGet, missing, "", http.StatusOK, `{"limit":3,"lessons":[]}`)
	h.want(http.MethodPost, confirm, `{"expected":1}`, http.StatusOK, `{"hidden":0}`)

	// Videos that the fake does not have, in lectures.
	exec(`INSERT INTO items (item_type_id, category_id, title, slug, recorded_at, video_source, youtube_video_id, state, published_at)
		SELECT (SELECT id FROM item_types ORDER BY sort_order LIMIT 1), '` + h.category + `', 'محاضرة تجريبية ' || n, 'محاضرة-' || n, '2026-01-01',
		       'youtube', 'testnone00' || n, 'published', now() FROM generate_series(1, 5) AS n`)
	exec(`INSERT INTO youtube_videos (youtube_video_id, missing_since, gone)
		SELECT 'testnone00' || n, now() - interval '2 hours', true FROM generate_series(1, 3) AS n`)
	h.want(http.MethodGet, missing, "", http.StatusOK, `{"limit":3,"lessons":[]}`)
	exec(`INSERT INTO youtube_videos (youtube_video_id, missing_since, gone)
		SELECT 'testnone00' || n, now() - interval '2 hours', true FROM generate_series(4, 5) AS n`)
	h.want(http.MethodGet, missing, "", http.StatusOK, `"series_title":null,"number":null,"title":"محاضرة تجريبية 5"}]}`)

	h.want(http.MethodPost, confirm, `{}`, http.StatusUnprocessableEntity, "#/expected")
	h.want(http.MethodPost, confirm, `{"expected":0}`, http.StatusUnprocessableEntity, "#/expected")
	changed := h.want(http.MethodPost, confirm, `{"expected":4}`, http.StatusConflict, "MISSING_CHANGED")
	if !strings.Contains(changed.Body.String(), `"count":5`) {
		t.Errorf("the new number is not in %s", changed.Body)
	}
	if err := h.fake.Do(youtubetest.Command{Do: "fail", As: "500"}); err != nil {
		t.Fatal(err)
	}
	h.want(http.MethodPost, confirm, `{"expected":5}`, http.StatusServiceUnavailable, "YOUTUBE_UNAVAILABLE")
	if err := h.fake.Do(youtubetest.Command{Do: "work"}); err != nil {
		t.Fatal(err)
	}
	h.want(http.MethodPost, confirm, `{"expected":5}`, http.StatusOK, `{"hidden":5}`)
	h.want(http.MethodGet, missing, "", http.StatusOK, `{"limit":3,"lessons":[]}`)

	// It is counted with the other questions to YouTube.
	for range 14 {
		h.want(http.MethodPost, previews, `{"url":"https://example.org"}`, http.StatusUnprocessableEntity, "")
	}
	h.want(http.MethodPost, confirm, `{"expected":5}`, http.StatusTooManyRequests, "RATE_LIMITED")
	h.want(http.MethodGet, missing, "", http.StatusOK, "")
}

// US7: the line under a link in the lesson panel.
func TestLinkCheckOverHTTP(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	const checks = "/youtube/video-checks"
	unlisted, uploaded := "unlisted", "uploaded"
	for _, command := range []youtubetest.Command{
		{Do: "set", Video: youtubetest.VideoID(2), Privacy: &unlisted},
		{Do: "set", Video: youtubetest.VideoID(3), UploadStatus: &uploaded},
		{Do: "delete", Video: youtubetest.VideoID(4)},
		{Do: "start_live", Video: "testlive001"},
	} {
		if err := h.fake.Do(command); err != nil {
			t.Fatal(err)
		}
	}
	link := func(id string) string { return `{"url":"https://youtu.be/` + id + `?si=abc"}` }
	for name, test := range map[string]struct{ id, want string }{
		"playable":       {youtubetest.VideoID(1), `{"youtube_id":"testvid0001","title":"درس تجريبي 1","duration_sec":1860,"playable":true,"reason":null}`},
		"unlisted":       {youtubetest.VideoID(2), `"playable":true,"reason":null`},
		"processing":     {youtubetest.VideoID(3), `"playable":false,"reason":"processing"`},
		"deleted":        {youtubetest.VideoID(4), `{"youtube_id":"testvid0004","title":null,"duration_sec":null,"playable":false,"reason":"deleted"}`},
		"private":        {youtubetest.VideoID(7), `"playable":false,"reason":"deleted"`},
		"not embeddable": {youtubetest.VideoID(19), `"playable":false,"reason":"not_embeddable"`},
		"live":           {"testlive001", `"playable":false,"reason":"live"`},
	} {
		t.Run(name, func(t *testing.T) { h.want(http.MethodPost, checks, link(test.id), http.StatusOK, test.want) })
	}
	h.want(http.MethodPost, checks, `{"url":"https://example.org/watch?v=testvid0001"}`, http.StatusUnprocessableEntity, "NOT_A_YOUTUBE_VIDEO")

	// It is counted apart: typing does not use up what an import needs.
	for range 52 {
		h.want(http.MethodPost, checks, `{"url":"x"}`, http.StatusUnprocessableEntity, "#/url")
	}
	h.want(http.MethodPost, checks, link(youtubetest.VideoID(1)), http.StatusTooManyRequests, "RATE_LIMITED")
	h.want(http.MethodPost, previews, `{"url":"https://example.org"}`, http.StatusUnprocessableEntity, "")

	without := newYouTubeHTTP(t, "")
	without.want(http.MethodPost, checks, link(youtubetest.VideoID(1)), http.StatusServiceUnavailable, "YOUTUBE_NOT_CONNECTED")
}

func TestSyncsAndPreviewsShareOneLimit(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	unknown := "/series/00000000-0000-0000-0000-000000000000/sync"
	for n := range 20 {
		if n%2 == 0 {
			h.want(http.MethodPost, unknown, "", http.StatusNotFound, "")
		} else {
			h.want(http.MethodPost, previews, `{"url":"https://example.org"}`, http.StatusUnprocessableEntity, "")
		}
	}
	h.want(http.MethodPost, unknown, "", http.StatusTooManyRequests, "RATE_LIMITED")
	h.want(http.MethodGet, "/series", "", http.StatusOK, "")
}
