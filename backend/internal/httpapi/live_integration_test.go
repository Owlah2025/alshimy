//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/live"
	"github.com/Owlah2025/alshimy/backend/internal/youtube/youtubetest"
)

func (h *youTubeHTTP) wantPublicLive(holds string) {
	h.Helper()
	request, err := http.NewRequest(http.MethodGet, "/api/v1/live", nil)
	if err != nil {
		h.Fatal(err)
	}
	response := do(h.router, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), holds) || response.Header().Get("Cache-Control") != "no-store" {
		h.Fatalf("GET /live = %d %s (%s), want %s", response.Code, response.Body, response.Header().Get("Cache-Control"), holds)
	}
}

func TestManualStreamOverHTTP(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	h.wantPublicLive(`{"live":null}`)
	h.want(http.MethodGet, "/live", "", http.StatusOK, `"manual":null,"shown":null,"usage":{"units":0,"limit":10000,`)

	const facebook = `{"platform":"facebook","url":"https://www.facebook.com/test/videos/1","title":"درس تجريبي"}`
	h.want(http.MethodPost, "/live/previews", facebook, http.StatusOK, `"show_as":"player"`)
	h.wantPublicLive(`{"live":null}`)

	for body, want := range map[string]string{
		`{"platform":"facebook","url":"https://facebook.com.example.org/1"}`:                           `"code":"WRONG_PLATFORM","location":"body","pointer":"#/url"`,
		`{"platform":"telegram","url":"https://t.me/x","show_as":"player"}`:                            `"pointer":"#/show_as"`,
		`{"platform":"other","url":"http://example.org/"}`:                                             `NOT_AN_HTTPS_LINK`,
		`{"platform":"other","url":"https://example.org/","title":"` + strings.Repeat("x", 201) + `"}`: `"pointer":"#/title"`,
	} {
		h.want(http.MethodPost, "/live/manual", body, http.StatusUnprocessableEntity, want)
	}
	// The browser cannot say who, or for how long.
	h.want(http.MethodPost, "/live/manual", `{"platform":"other","url":"https://example.org/","ends_at":"2030-01-01T00:00:00Z"}`, http.StatusBadRequest, "MALFORMED")

	var started live.Manual
	response := h.want(http.MethodPost, "/live/manual", facebook, http.StatusCreated, `"embed_url":"https://www.facebook.com/plugins/video.php?`)
	if err := json.Unmarshal(response.Body.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	h.wantPublicLive(`"title":"درس تجريبي"`)
	h.want(http.MethodPost, "/live/manual", facebook, http.StatusConflict, `"current":{"id":"`+started.ID+`"`)
	for range 2 {
		h.want(http.MethodPost, "/live/manual/"+started.ID+"/stop", "", http.StatusOK, `"manual":null`)
	}
	h.wantPublicLive(`{"live":null}`)
	h.want(http.MethodPost, "/live/manual/00000000-0000-0000-0000-000000000009/stop", "", http.StatusNotFound, "NOT_FOUND")
}

func TestFoundStreamOverHTTP(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	if _, err := h.pool.Exec(context.Background(), `UPDATE site_settings SET youtube_url = $1`, "https://www.youtube.com/channel/"+youtubetest.ChannelID); err != nil {
		t.Fatal(err)
	}
	if err := h.fake.Do(youtubetest.Command{Do: "start_live", Video: "testlive001"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.live.Detect(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.wantPublicLive(`"youtube_id":"testlive001"`)
	h.want(http.MethodGet, "/live", "", http.StatusOK, `"detection":{"connected":true,"channel":{"title":"`+youtubetest.ChannelTitle+`"},"channel_problem":null,"state":"live"`)
}

func TestAnnouncementsOverHTTP(t *testing.T) {
	h := newYouTubeHTTP(t, "")
	h.want(http.MethodGet, "/promos", "", http.StatusOK, `{"data":[]}`)
	body := func(link, from, to string) string {
		return `{"title":"درس تجريبي","link":"` + link + `","starts_on":"` + from + `","ends_on":"` + to + `"}`
	}
	for payload, want := range map[string]string{
		body("javascript:alert(1)", "2026-12-01", "2026-12-02"): `"code":"NOT_A_PAGE_OR_HTTPS","location":"body","pointer":"#/link"`,
		body("//example.org", "2026-12-01", "2026-12-02"):       `"code":"NOT_A_PAGE_OR_HTTPS"`,
		body("http://example.org", "2026-12-01", "2026-12-02"):  `"code":"NOT_A_PAGE_OR_HTTPS"`,
		body("/series", "2026-12-02", "2026-12-01"):             `"code":"BEFORE_START","location":"body","pointer":"#/ends_on"`,
	} {
		h.want(http.MethodPost, "/promos", payload, http.StatusUnprocessableEntity, want)
	}
	var created live.Promo
	response := h.want(http.MethodPost, "/promos", body("/series", "2000-01-01", "2999-12-31"), http.StatusCreated, `"when":"now","shown":true,"version":1`)
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	path := "/promos/" + created.ID
	h.want(http.MethodPatch, path, `{"title":"x"}`, http.StatusUnprocessableEntity, `"parameter":"If-Match"`)
	h.want(http.MethodDelete, path, "", http.StatusUnprocessableEntity, `"parameter":"If-Match"`)
	if response := h.callWith(http.MethodPatch, path, `{"button_label":"شوف"}`, 1); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"button_label":"شوف"`) {
		t.Fatalf("changing = %d %s", response.Code, response.Body)
	}
	if response := h.callWith(http.MethodDelete, path, "", 1); response.Code != http.StatusConflict {
		t.Fatalf("deleting an old version = %d %s", response.Code, response.Body)
	}
	if response := h.callWith(http.MethodDelete, path, "", 2); response.Code != http.StatusNoContent {
		t.Fatalf("deleting = %d %s", response.Code, response.Body)
	}
	h.want(http.MethodGet, "/promos", "", http.StatusOK, `{"data":[]}`)
}
