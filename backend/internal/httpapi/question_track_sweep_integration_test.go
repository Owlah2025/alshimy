//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// answeredQuestion asks a question over HTTP, answers it with a text and a
// recording, and returns the token of its link.
func (s *askSite) answeredQuestion(email string) (code, track string) {
	s.Helper()
	response := s.send(questionForm(map[string]any{"email": email, "name": "سائل تجريبي"}), nil)
	var receipt questionReceipt
	if err := json.Unmarshal(response.Body.Bytes(), &receipt); err != nil || response.Code != http.StatusCreated {
		s.Fatalf("asking: %d %s", response.Code, response.Body)
	}
	const folder = "voice/20000000-0000-4000-8000-000000000001/0123456789abcdef01234567/"
	s.recordings[folder+"answer.mp3"] = "the recorded answer"
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		s.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, statement := range []string{
		// Neither an admin nor an upload is needed here.
		`SET LOCAL session_replication_role = replica`,
		`INSERT INTO media_asset_versions (id, logical_asset_id, kind, storage_object_key, storage_object_version, content_type, size_bytes, state, voice_folder, duration_sec)
			VALUES ('20000000-0000-4000-8000-000000000001', '20000000-0000-4000-8000-000000000001', 'VOICE', 'source/x', 'v1', 'audio/webm', 1000, 'READY', '` + folder + `', 108)
			ON CONFLICT DO NOTHING`,
		`INSERT INTO answers (question_id, drafted_by, body, voice_version_id, sent_by, sent_at)
			SELECT id, id, '[نص رد الشيخ]', '20000000-0000-4000-8000-000000000001', id, now() FROM questions WHERE code = '` + receipt.Code + `'`,
		`UPDATE questions SET status = 'answered', finished_at = now() WHERE code = '` + receipt.Code + `'`,
	} {
		if _, err := tx.Exec(ctx, statement); err != nil {
			s.Fatalf("%s: %v", statement, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		s.Fatal(err)
	}
	return receipt.Code, receipt.Track
}

// TestNothingButAWholeLinkOpensAQuestion asks every route of the list with a link
// that is right and with links that are none (FR-008 to FR-010, FR-039).
func TestNothingButAWholeLinkOpensAQuestion(t *testing.T) {
	site := newAskSite(t, freshHTTPAdmissionPool(t), fixtureHumanCheck(t))
	code, track := site.answeredQuestion("asker@example.com")
	_, deleted := site.answeredQuestion("other@example.com")
	if _, err := site.pool.Exec(context.Background(), `DELETE FROM questions WHERE code <> $1`, code); err != nil {
		t.Fatal(err)
	}
	ask := func(address string, header http.Header) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, address, nil)
		request.Header = header
		response := httptest.NewRecorder()
		site.router.ServeHTTP(response, request)
		return response
	}
	with := func(token string) http.Header { return http.Header{trackingTokenHeader: {token}} }
	private := func(name string, response *httptest.ResponseRecorder) {
		t.Helper()
		if cache, robots := response.Header().Get("Cache-Control"), response.Header().Get("X-Robots-Tag"); cache != "private, no-store" || robots != "noindex, nofollow" {
			t.Errorf("%s: Cache-Control %q, X-Robots-Tag %q", name, cache, robots)
		}
	}

	for path, says := range trackingReads {
		t.Run(path, func(t *testing.T) {
			opened := ask(path, with(track))
			private("the right link", opened)
			if opened.Code != http.StatusOK {
				t.Fatalf("the right link: %d %s", opened.Code, opened.Body)
			}
			for _, text := range says {
				if !strings.Contains(opened.Body.String(), text) {
					t.Errorf("the right link opens %s without %q", opened.Body, text)
				}
			}
			for _, personal := range []string{"asker@", "سائل"} {
				if strings.Contains(opened.Body.String(), personal) {
					t.Errorf("the answer has %q", personal)
				}
			}

			nothing := ask(path, http.Header{})
			if nothing.Code != http.StatusNotFound || nothing.Header().Get("Content-Type") != "application/problem+json" {
				t.Fatalf("without a link: %d %s", nothing.Code, nothing.Body)
			}
			private("without a link", nothing)
			for name, response := range map[string]*httptest.ResponseRecorder{
				"empty":                 ask(path, with("")),
				"made up":               ask(path, with(strings.Repeat("A", 43))),
				"cut":                   ask(path, with(track[:42])),
				"too long":              ask(path, with(track+track)),
				"no letters":            ask(path, with("../../question-track?"+strings.Repeat("%", 20))),
				"the short code":        ask(path, with(code)),
				"a deleted question":    ask(path, with(deleted)),
				"in the query":          ask(path+"?token="+track+"&track="+track+"&"+trackingTokenHeader+"="+track, http.Header{}),
				"as a cookie":           ask(path, http.Header{"Cookie": {"track=" + track + "; " + trackingTokenHeader + "=" + track}}),
				"as an authorization":   ask(path, http.Header{"Authorization": {"Bearer " + track}}),
				"a cut one and a query": ask(path+"?token="+track, with(track[:42])),
			} {
				if response.Code != http.StatusNotFound || withoutRequestID(t, response.Body.String()) != withoutRequestID(t, nothing.Body.String()) {
					t.Errorf("%s: %d %s, want the same as without a link", name, response.Code, response.Body)
				}
				private(name, response)
			}
			if inAddress := ask(path+"/"+track, http.Header{}); inAddress.Code != http.StatusNotFound {
				t.Errorf("in the address: %d %s", inAddress.Code, inAddress.Body)
			}

			if !strings.Contains(site.log.String(), `"`+path+`"`) {
				t.Errorf("the log does not name %s: %s", path, site.log)
			}
			site.limits.allowed = false
			defer func() { site.limits.allowed = true }()
			if limited := ask(path, with(track)); limited.Code != http.StatusTooManyRequests || limited.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("too often: %d %s (%s)", limited.Code, limited.Body, limited.Header().Get("Cache-Control"))
			}
		})
	}
	for _, private := range []string{track, track[:42], deleted, code, "سؤال", "الشيخ", "asker@", "voice/2"} {
		if strings.Contains(site.log.String(), private) {
			t.Errorf("%q is in the log", private)
		}
	}
}

// The recording comes whole and with its length, so a page can say how much of
// it is there; a file that is missing is our fault and not a wrong link.
func TestTheRecordingOfALinkOverHTTP(t *testing.T) {
	site := newAskSite(t, freshHTTPAdmissionPool(t), fixtureHumanCheck(t))
	_, track := site.answeredQuestion("asker@example.com")
	ask := func() *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/question-track/voice", nil)
		request.Header.Set(trackingTokenHeader, track)
		request.Header.Set("Range", "bytes=0-3")
		response := httptest.NewRecorder()
		site.router.ServeHTTP(response, request)
		return response
	}
	heard := ask()
	if heard.Code != http.StatusOK || heard.Body.String() != "the recorded answer" ||
		heard.Header().Get("Content-Type") != "audio/mpeg" || heard.Header().Get("Content-Length") != "19" {
		t.Errorf("heard %d %q, %v", heard.Code, heard.Body, heard.Header())
	}
	for key := range site.recordings {
		delete(site.recordings, key)
	}
	if missing := ask(); missing.Code != http.StatusInternalServerError || strings.Contains(missing.Body.String(), "voice/") {
		t.Errorf("a missing file: %d %s", missing.Code, missing.Body)
	}
}
