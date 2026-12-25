//go:build integration

package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func decode[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatalf("%v: %s", err, response.Body)
	}
	return value
}

// lecture is a draft that waits for its media.
func (h *youTubeHTTP) lecture(title string) (id string, version int) {
	h.Helper()
	var itemType string
	if err := h.pool.QueryRow(context.Background(), `SELECT id::text FROM item_types ORDER BY sort_order LIMIT 1`).Scan(&itemType); err != nil {
		h.Fatal(err)
	}
	item := decode[struct {
		ID      string `json:"id"`
		Version int    `json:"version"`
	}](h.T, h.want(http.MethodPost, "/items",
		fmt.Sprintf(`{"title":%q,"recorded_at":"2026-12-14","item_type_id":%q,"category_id":%q}`, title, itemType, h.category), http.StatusCreated, ""))
	return item.ID, item.Version
}

type httpTicket struct {
	AssetVersionID   string `json:"asset_version_id"`
	UploadID         string `json:"upload_id"`
	StorageObjectKey string `json:"storage_object_key"`
}

func filmBody(itemID, requestID string, size int) string {
	return fmt.Sprintf(`{"kind":"VIDEO","item_id":%q,"client_request_id":%q,"filename":"درس تجريبي.mp4","content_type":"video/mp4","size":%d}`, itemID, requestID, size)
}

// send goes the way of the browser: an address, the bytes, the last step.
func (h *youTubeHTTP) send(ticket httpTicket, contentType string, body []byte) {
	h.Helper()
	address := decode[struct {
		URL string `json:"url"`
	}](h.T, h.want(http.MethodPost, "/uploads/"+ticket.AssetVersionID+"/multipart/parts/1", "", http.StatusOK, `"url"`))
	etag, err := h.files.SendPart(address.URL, body)
	if err != nil {
		h.Fatal(err)
	}
	sum := sha256.Sum256(body)
	completion, err := json.Marshal(map[string]any{
		"upload_id": ticket.UploadID, "storage_object_key": ticket.StorageObjectKey, "content_type": contentType, "size_bytes": len(body),
		"sha256_hex": hex.EncodeToString(sum[:]), "parts": []map[string]any{{"part_number": 1, "etag": etag}},
	})
	if err != nil {
		h.Fatal(err)
	}
	if response := h.call(http.MethodPost, "/uploads/"+ticket.AssetVersionID+"/multipart/completions", string(completion)); response.Code >= 300 {
		h.Fatalf("the last step = %d %s", response.Code, response.Body)
	}
}

func (h *youTubeHTTP) check(lane func(context.Context) (bool, error)) {
	h.Helper()
	if claimed, err := lane(context.Background()); err != nil || !claimed {
		h.Fatalf("checking an upload: %v %v", claimed, err)
	}
}

// 005, contracts/http-api.md: beginning, watching and removing a film.
func TestAFilmOverHTTP(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	other := h.anotherAdmin("second@example.com")
	lesson, version := h.lecture("درس تجريبي للرفع")
	body := append([]byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 2, 0, 'i', 's', 'o', 'm', 'm', 'p', '4', '1'}, "film"...)

	for name, refused := range map[string]struct{ body, holds string }{
		"no lesson":            {`{"kind":"VIDEO","filename":"a.mp4","content_type":"video/mp4","size":10}`, `"REQUIRED"`},
		"an unknown lesson":    {filmBody(uuid.NewString(), uuid.NewString(), 10), `"UNKNOWN_REFERENCE"`},
		"another type of file": {strings.Replace(filmBody(lesson, uuid.NewString(), 10), "video/mp4", "video/webm", 1), `"FILE_TYPE_NOT_ALLOWED"`},
		"too large":            {filmBody(lesson, uuid.NewString(), 4<<30+1), `"FILE_TOO_LARGE"`},
	} {
		t.Run(name, func(t *testing.T) {
			at := *h
			at.T = t
			at.want(http.MethodPost, "/uploads", refused.body, http.StatusUnprocessableEntity, refused.holds)
		})
	}
	h.want(http.MethodGet, "/video-uploads", "", http.StatusOK, `{"data":[]}`)

	request := uuid.NewString()
	ticket := decode[httpTicket](t, h.want(http.MethodPost, "/uploads", filmBody(lesson, request, len(body)), http.StatusCreated, `"asset_version_id"`))
	upload := "/uploads/" + ticket.AssetVersionID
	h.want(http.MethodGet, "/items/"+lesson, "", http.StatusOK, `"resume":{"client_request_id":"`+request+`"`)
	h.want(http.MethodGet, "/video-uploads", "", http.StatusOK, `"mine":true`)
	other.want(http.MethodGet, "/video-uploads", "", http.StatusOK, `"mine":false,"resume":null`)
	other.want(http.MethodPost, upload+"/multipart/parts/1", "", http.StatusForbidden, "")
	// The lesson waits for this film: it is removed there and not ended here.
	h.want(http.MethodDelete, upload+"/multipart", "", http.StatusConflict, "")

	h.send(ticket, "video/mp4", body)
	h.want(http.MethodGet, upload, "", http.StatusOK, `"status":"checking"`)
	h.check(h.media.VerifyPendingFilm)
	answer := h.want(http.MethodGet, upload, "", http.StatusOK, `"status":"waiting"`)
	if strings.Contains(answer.Body.String(), ticket.StorageObjectKey) || !strings.Contains(answer.Body.String(), `"public_url":null`) {
		t.Errorf("the film reads %s", answer.Body)
	}

	// The second admin's film takes its place, and its old request is over.
	second := decode[httpTicket](t, other.want(http.MethodPost, "/uploads", filmBody(lesson, uuid.NewString(), len(body)), http.StatusCreated, ""))
	h.want(http.MethodPost, "/uploads", filmBody(lesson, request, len(body)), http.StatusConflict, "")
	h.want(http.MethodGet, upload, "", http.StatusOK, `"upload":null`)
	h.want(http.MethodDelete, "/items/"+lesson+"/video-upload/"+ticket.AssetVersionID, "", http.StatusConflict, "")
	remove := "/items/" + lesson + "/video-upload/" + second.AssetVersionID
	h.want(http.MethodDelete, remove, "", http.StatusNoContent, "")
	h.want(http.MethodDelete, remove, "", http.StatusNoContent, "")
	h.want(http.MethodDelete, "/items/"+lesson+"/video-upload/"+uuid.NewString(), "", http.StatusNotFound, "")
	h.want(http.MethodGet, "/video-uploads", "", http.StatusOK, `{"data":[]}`)

	// None of it was an edit of the lesson.
	if saved := h.callWith(http.MethodPatch, "/items/"+lesson, `{"title":"درس تجريبي آخر"}`, version); saved.Code != http.StatusOK {
		t.Errorf("saving the form that was open = %d %s", saved.Code, saved.Body)
	}
}

// prepared ends the preparation of a film without any sound, and the lesson was
// public once.
func (h *youTubeHTTP) prepared(lesson, film string) {
	h.Helper()
	ctx := context.Background()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		h.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, change := range []struct{ query, id string }{
		{`SET LOCAL session_replication_role = replica`, ""},
		{`UPDATE media_asset_versions SET state = 'READY', trusted_duration_ms = 60000, public_key = 'media/' || id || '/hls/0123456789abcdef01234567/master.m3u8' WHERE id = $1::uuid`, film},
		{`UPDATE items SET state = 'hidden', hidden_reason = 'manual', published_at = now() WHERE id = $1::uuid`, lesson},
	} {
		var arguments []any
		if change.id != "" {
			arguments = append(arguments, change.id)
		}
		if _, err := tx.Exec(ctx, change.query, arguments...); err != nil {
			h.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		h.Fatal(err)
	}
}

// 005, FR-019: the yes to a film without any sound.
func TestAcceptingAFilmWithoutSoundOverHTTP(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	lesson, version := h.lecture("درس تجريبي بلا صوت")
	body := []byte("\x00\x00\x00\x18ftypisom\x00\x00\x02\x00isommp41film")
	ticket := decode[httpTicket](t, h.want(http.MethodPost, "/uploads", filmBody(lesson, uuid.NewString(), len(body)), http.StatusCreated, ""))
	yes := "/items/" + lesson + "/video-upload/" + ticket.AssetVersionID + "/acceptance"
	h.want(http.MethodPost, yes, "", http.StatusConflict, "unsupported-state-transition")
	h.send(ticket, "video/mp4", body)
	h.check(h.media.VerifyPendingFilm)
	h.want(http.MethodPost, yes, "", http.StatusConflict, "unsupported-state-transition")

	h.prepared(lesson, ticket.AssetVersionID)
	h.want(http.MethodGet, "/items/"+lesson, "", http.StatusOK, `"status":"no_sound"`)
	h.want(http.MethodPost, "/items/"+lesson+"/video-upload/"+uuid.NewString()+"/acceptance", "", http.StatusConflict, "edit-conflict")
	h.want(http.MethodPost, "/items/"+uuid.NewString()+"/video-upload/"+ticket.AssetVersionID+"/acceptance", "", http.StatusNotFound, "")
	for range 2 {
		answer := h.want(http.MethodPost, yes, "", http.StatusOK, `"video_source":"r2"`)
		if text := answer.Body.String(); !strings.Contains(text, `"state":"hidden"`) || strings.Contains(text, ticket.StorageObjectKey) {
			t.Errorf("the lesson reads %s", text)
		}
	}
	// The form that was open all the time saves, and cannot take the film away.
	if saved := h.callWith(http.MethodPatch, "/items/"+lesson, `{"title":"درس تجريبي آخر"}`, version); saved.Code != http.StatusOK {
		t.Errorf("saving the form that was open = %d %s", saved.Code, saved.Body)
	}
	if taken := h.callWith(http.MethodPatch, "/items/"+lesson, `{"video_source":"none"}`, version+1); taken.Code != http.StatusConflict {
		t.Errorf("taking the film away unseen = %d %s", taken.Code, taken.Body)
	}
}

// The other files of a lesson go the way they went before films came.
func TestSoundAndPDFStillArriveWithoutALesson(t *testing.T) {
	h := newYouTubeHTTP(t, "test-key")
	for kind, file := range map[string]struct {
		contentType, name string
		body              []byte
	}{
		"AUDIO":    {"audio/mpeg", "a.mp3", append([]byte{0xff, 0xfb, 0x90, 0x00}, make([]byte, 413)...)},
		"DOCUMENT": {"application/pdf", "a.pdf", []byte("%PDF-1.7\n1 0 obj\nendobj\n%%EOF\n")},
	} {
		ticket := decode[httpTicket](t, h.want(http.MethodPost, "/uploads",
			fmt.Sprintf(`{"kind":%q,"filename":%q,"content_type":%q,"size":%d}`, kind, file.name, file.contentType, len(file.body)), http.StatusCreated, ""))
		h.send(ticket, file.contentType, file.body)
		h.check(h.media.VerifyPendingMultipartUpload)
		answer := h.want(http.MethodGet, "/uploads/"+ticket.AssetVersionID, "", http.StatusOK, `"status":"processing"`)
		if strings.Contains(answer.Body.String(), `"upload"`) {
			t.Errorf("%s reads as a film: %s", kind, answer.Body)
		}
		h.want(http.MethodDelete, "/uploads/"+ticket.AssetVersionID+"/multipart", "", http.StatusConflict, "")
	}
	// An upload of theirs that has not finished is still ended by its own address.
	ticket := decode[httpTicket](t, h.want(http.MethodPost, "/uploads", `{"kind":"AUDIO","filename":"b.mp3","content_type":"audio/mpeg","size":99}`, http.StatusCreated, ""))
	h.want(http.MethodDelete, "/uploads/"+ticket.AssetVersionID+"/multipart", "", http.StatusOK, `"aborted"`)
}
