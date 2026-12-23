package youtubetest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func ask(t *testing.T, server http.Handler, method, target, body string) (int, map[string]any) {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("X-Goog-Api-Key", "any")
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)
	raw, _ := io.ReadAll(recorder.Body)
	answer := map[string]any{}
	_ = json.Unmarshal(raw, &answer)
	return recorder.Code, answer
}

func TestPagesAndFields(t *testing.T) {
	server := New()
	if code, _ := ask(t, server, http.MethodPost, "/_control", `{"do":"reset"}`); code != http.StatusNoContent {
		t.Fatalf("reset = %d", code)
	}
	target := "/playlistItems?part=contentDetails&maxResults=20&playlistId=" + MainPlaylist +
		"&fields=nextPageToken,items(contentDetails(videoId))"
	_, first := ask(t, server, http.MethodGet, target, "")
	if items := first["items"].([]any); len(items) != 20 || first["kind"] != nil {
		t.Fatalf("first page = %v", first)
	}
	// Number 7 is private: its entry stays, and what was not asked for is not there.
	seventh := first["items"].([]any)[6].(map[string]any)
	if len(seventh) != 1 || len(seventh["contentDetails"].(map[string]any)) != 1 {
		t.Errorf("entry = %v", seventh)
	}
	_, second := ask(t, server, http.MethodGet, target+"&pageToken="+first["nextPageToken"].(string), "")
	if items := second["items"].([]any); len(items) != 6 || second["nextPageToken"] != nil {
		t.Errorf("second page = %v", second)
	}
}

func TestHiddenEntriesAndOmittedVideos(t *testing.T) {
	server := New()
	server.startSet()
	if code, _ := ask(t, server, http.MethodPost, "/_control", `{"do":"delete","video":"`+VideoID(3)+`"}`); code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	_, page := ask(t, server, http.MethodGet, "/playlistItems?part=contentDetails,status&maxResults=50&playlistId="+MainPlaylist, "")
	for index, status := range map[int]string{2: "privacyStatusUnspecified", 6: "private"} {
		entry := page["items"].([]any)[index].(map[string]any)
		if entry["contentDetails"].(map[string]any)["videoPublishedAt"] != nil || entry["status"].(map[string]any)["privacyStatus"] != status {
			t.Errorf("entry %d = %v", index, entry)
		}
	}
	_, videos := ask(t, server, http.MethodGet, "/videos?part=status&id="+VideoID(3)+","+VideoID(7)+","+VideoID(4), "")
	if items := videos["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != VideoID(4) {
		t.Errorf("videos = %v", videos)
	}
}

func TestEachFailure(t *testing.T) {
	for as, want := range map[string]int{"quota": 403, "rate": 403, "500": 500} {
		server := New()
		server.startSet()
		ask(t, server, http.MethodPost, "/_control", `{"do":"fail","as":"`+as+`","calls":1}`)
		target := "/playlists?part=snippet&id=" + MainPlaylist
		if code, _ := ask(t, server, http.MethodGet, target, ""); code != want {
			t.Errorf("%s = %d, want %d", as, code, want)
		}
		if code, _ := ask(t, server, http.MethodGet, target, ""); code != http.StatusOK {
			t.Errorf("the call after %s = %d", as, code)
		}
	}
	server := New()
	server.startSet()
	ask(t, server, http.MethodPost, "/_control", `{"do":"fail","as":"empty"}`)
	if _, answer := ask(t, server, http.MethodGet, "/playlists?part=snippet&id="+MainPlaylist, ""); len(answer["items"].([]any)) != 0 {
		t.Errorf("empty = %v", answer)
	}
}

func TestControlRefusesNonsenseAndNeverShowsTheKey(t *testing.T) {
	server := New()
	for _, body := range []string{`{"do":"nothing"}`, `{"do":"set","video":"unknown"}`, `{"doo":"reset"}`, `{"do":"fail","as":"x"}`, ``} {
		if code, _ := ask(t, server, http.MethodPost, "/_control", body); code != http.StatusBadRequest {
			t.Errorf("%s = %d", body, code)
		}
	}
	ask(t, server, http.MethodGet, "/videos?part=snippet&id="+VideoID(1), "")
	_, seen := ask(t, server, http.MethodGet, "/_control", "")
	if text, _ := json.Marshal(seen); seen["units"] != float64(1) || strings.Contains(string(text), "any") {
		t.Errorf("control = %v", seen)
	}
}
