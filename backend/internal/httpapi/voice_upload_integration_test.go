//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
)

// made lets ffmpeg write a file: a tone, or moving figures beside it.
func made(t *testing.T, name string, arguments ...string) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	command := exec.Command("ffmpeg", append(append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000"}, arguments...), path)...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("making %s: %v\n%s", name, err, output)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func voiceBody(contentType string, size int) string {
	return fmt.Sprintf(`{"kind":"VOICE","filename":"recording","content_type":%q,"size":%d}`, contentType, size)
}

// speaker prepares recordings as the worker does.
func (h *youTubeHTTP) speaker() *media.Worker {
	h.Helper()
	writer, err := outbox.NewWriter("test", bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		h.Fatal(err)
	}
	unavailable, err := media.NewUnavailableScanner("this site has no scanner")
	if err != nil {
		h.Fatal(err)
	}
	scanner, err := media.NewScannerAdapter(unavailable)
	if err != nil {
		h.Fatal(err)
	}
	processor, err := media.NewFFmpegProcessor(h.files, "ffmpeg", "ffprobe", time.Minute)
	if err != nil {
		h.Fatal(err)
	}
	worker, err := media.NewWorker(media.WorkerOptions{DB: h.pool, Outbox: writer, Scanner: scanner, Process: processor, Voices: processor})
	if err != nil {
		h.Fatal(err)
	}
	return worker
}

// recorded sends a file as a recording and gives its id, checked and prepared as
// far as it comes.
func (h *youTubeHTTP) recorded(worker *media.Worker, contentType string, content []byte) string {
	h.Helper()
	ticket := decode[httpTicket](h.T, h.want(http.MethodPost, "/uploads", voiceBody(contentType, len(content)), http.StatusCreated, ""))
	h.send(ticket, contentType, content)
	// A refused file is an answer too: its state says it.
	_, _ = h.media.VerifyPendingMultipartUpload(context.Background())
	if err := worker.Publish(context.Background(), ticket.AssetVersionID, true); err != nil {
		h.Fatal(err)
	}
	return ticket.AssetVersionID
}

// FR-020: the bytes decide what a recording is, and never its name or its type.
func TestWhatIsTakenAsARecording(t *testing.T) {
	h := newYouTubeHTTP(t, "")
	worker := h.speaker()
	sound := []string{"-t", "2"}
	webm := made(t, "a.webm", append(sound, "-c:a", "libopus", "-live", "1")...)
	iPhone := made(t, "a.mp4", append(sound, "-c:a", "aac", "-movflags", "frag_keyframe+empty_moov+default_base_moof")...)
	memo := made(t, "a.m4a", append(sound, "-c:a", "aac", "-f", "ipod")...)
	whatsApp := made(t, "a.ogg", append(sound, "-c:a", "libopus")...)
	mp3 := made(t, "a.mp3", append(sound, "-c:a", "libmp3lame")...)
	figures := []string{"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=10", "-t", "2"}
	film := made(t, "film.mp4", append(figures, "-c:v", "libx264", "-c:a", "aac")...)
	webFilm := made(t, "film.webm", append(figures, "-c:v", "libvpx", "-c:a", "libopus")...)
	pdf := []byte("%PDF-1.7\n1 0 obj\nendobj\n%%EOF\n")

	for _, tc := range []struct {
		name, contentType string
		content           []byte
		status            string
	}{
		{"Chrome", "audio/webm", webm, `"status":"ready"`},
		{"an iPhone", "audio/mp4", iPhone, `"status":"ready"`},
		{"a voice memo", "audio/mp4", memo, `"status":"ready"`},
		{"WhatsApp", "audio/ogg", whatsApp, `"status":"ready"`},
		{"an MP3", "audio/mpeg", mp3, `"status":"ready"`},
		{"a film as MP4", "audio/mp4", film, `"error":"VOICE_FORMAT"`},
		{"a film as WebM", "audio/webm", webFilm, `"error":"VOICE_FORMAT"`},
		{"an MP4 as WebM", "audio/webm", film, `"status":"failed"`},
		{"a WebM as MP4", "audio/mp4", webm, `"status":"failed"`},
		{"a PDF as WebM", "audio/webm", pdf, `"status":"failed"`},
		{"a PDF as MP4", "audio/mp4", pdf, `"status":"failed"`},
		{"an MP3 as WebM", "audio/webm", mp3, `"status":"failed"`},
		{"an MP3 as MP4", "audio/mp4", mp3, `"status":"failed"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			at := *h
			at.T = t
			answer := at.want(http.MethodGet, "/uploads/"+at.recorded(worker, tc.contentType, tc.content), "", http.StatusOK, tc.status)
			if strings.Contains(answer.Body.String(), "voice/") || !strings.Contains(answer.Body.String(), `"public_url":null`) {
				t.Errorf("an address of a private recording: %s", answer.Body)
			}
			if !strings.Contains(answer.Body.String(), `"retryable":false`) {
				t.Errorf("another try with the same recording is offered: %s", answer.Body)
			}
		})
	}
	for name, refused := range map[string]struct{ body, holds string }{
		"a type with its codec": {voiceBody("audio/webm;codecs=opus", 10), `"FILE_TYPE_NOT_ALLOWED"`},
		"a film by its type":    {voiceBody("video/webm", 10), `"FILE_TYPE_NOT_ALLOWED"`},
		"more than 30 MB":       {voiceBody("audio/webm", 30<<20+1), `"FILE_TOO_LARGE"`},
		"a lesson with it":      {strings.Replace(voiceBody("audio/webm", 10), "{", `{"item_id":"00000000-0000-4000-8000-000000000001",`, 1), `"pointer":"#/item_id"`},
	} {
		t.Run(name, func(t *testing.T) {
			at := *h
			at.T = t
			at.want(http.MethodPost, "/uploads", refused.body, http.StatusUnprocessableEntity, refused.holds)
		})
	}
	if public := h.files.PublicFiles(); len(public) != 0 {
		t.Errorf("a recording is in the public storage: %q", public)
	}
}

// US4 from the upload to the hearing in the panel. The page of the asker has its
// own test (question_track_sweep_integration_test.go).
func TestARecordedAnswerOverHTTP(t *testing.T) {
	desk := newQuestionDesk(t)
	question := desk.ask()
	content := made(t, "a.webm", "-t", "3", "-c:a", "libopus", "-live", "1")
	answer := func(voice string) string {
		return `{"text":"","voice_id":"` + voice + `","item_id":null,"item_at_sec":null,"visibility":"private"}`
	}

	ticket := decode[httpTicket](t, desk.want(http.MethodPost, "/uploads", voiceBody("audio/webm", len(content)), http.StatusCreated, ""))
	desk.press(http.MethodPut, "/questions/:id/draft", &question, answer(ticket.AssetVersionID), http.StatusUnprocessableEntity, `"FILE_NOT_ATTACHABLE"`)

	voice := desk.recorded(desk.speaker(), "audio/webm", content)
	desk.want(http.MethodGet, "/uploads/"+voice, "", http.StatusOK, `"duration_sec":3`)
	desk.press(http.MethodPut, "/questions/:id/draft", &question, answer(voice), http.StatusOK, `"voice":{"id":"`+voice+`","duration_sec":3}`)
	for _, state := range []string{"a draft", "sent"} {
		heard := desk.call(http.MethodGet, "/questions/"+question.ID+"/voice", "")
		if heard.Code != http.StatusOK || heard.Header().Get("Content-Type") != "audio/mpeg" || heard.Header().Get("Cache-Control") != "no-store" ||
			heard.Header().Get("Content-Length") != fmt.Sprint(heard.Body.Len()) || !bytes.HasPrefix(heard.Body.Bytes(), []byte("ID3")) {
			t.Errorf("%s: heard %d, %d bytes, %v", state, heard.Code, heard.Body.Len(), heard.Header())
		}
		if state == "a draft" {
			desk.press(http.MethodPost, "/questions/:id/answer", &question, answer(voice), http.StatusOK, `"status":"answered"`)
		}
	}
	// One recording belongs to one answer.
	other := desk.ask()
	desk.press(http.MethodPut, "/questions/:id/draft", &other, answer(voice), http.StatusUnprocessableEntity, `"FILE_NOT_ATTACHABLE"`)
}
