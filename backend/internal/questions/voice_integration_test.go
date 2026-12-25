//go:build integration

package questions

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/media/mediatest"
)

func spoken(voice string) Draft { return Draft{VoiceID: &voice, Visibility: ForAsker} }

// The job for files that nobody took must not find the recording of an answer:
// it would delete it 30 days after the asker got it (data-model.md).
func TestTheCleaningJobsLeaveTheRecordingsOfAnswers(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("أدمن تجريبي")
	files := mediatest.New()
	stored := func() string {
		id := f.recording()
		f.replica(`UPDATE media_asset_versions SET storage_object_version = '` + files.PutPrivate("source/"+id, []byte("as it came")) + `' WHERE id = '` + id + `'`)
		for _, name := range []string{"answer.mp3", "answer.ogg"} {
			files.PutPrivate("voice/"+id+"/0123456789abcdef01234567/"+name, []byte(name))
		}
		// Another try left this one.
		files.PutPrivate("voice/"+id+"/76543210fedcba9876543210/answer.mp3", []byte("left"))
		return id
	}
	sent, drafted, replaced, thrownAway, refused := stored(), stored(), stored(), stored(), stored()
	stored() // Nobody ever saved this one.
	f.replica(`UPDATE media_asset_versions SET state = 'PROCESS_FAILED', voice_folder = NULL, last_failure_category = 'VOICE_SILENT' WHERE id = '` + refused + `'`)

	question := f.asked(admin, nil)
	question = f.saved(f.service.SaveDraft(f.ctx, admin, question.ID, question.Version, spoken(replaced)))
	question = f.saved(f.service.SaveDraft(f.ctx, admin, question.ID, question.Version, spoken(sent)))
	f.saved(f.service.Send(f.ctx, admin, question.ID, question.Version, spoken(sent)))
	waiting := f.asked(admin, nil)
	f.saved(f.service.SaveDraft(f.ctx, admin, waiting.ID, waiting.Version, spoken(drafted)))
	empty := f.asked(admin, nil)
	empty = f.saved(f.service.SaveDraft(f.ctx, admin, empty.ID, empty.Version, spoken(thrownAway)))
	f.saved(f.service.SaveDraft(f.ctx, admin, empty.ID, empty.Version, Draft{Visibility: ForAsker}))

	clean := func(days int) int {
		t.Helper()
		at := time.Now().Add(time.Duration(days) * 24 * time.Hour)
		if err := media.RetireUnattachedFiles(f.ctx, f.pool, at); err != nil {
			t.Fatal(err)
		}
		done, err := media.DeleteRetiredFiles(f.ctx, f.pool, files, at)
		if err != nil {
			t.Fatal(err)
		}
		return done
	}
	if done := clean(29); done != 0 {
		t.Errorf("%d recordings were deleted after 29 days", done)
	}
	if done := clean(31); done != 4 {
		t.Errorf("%d recordings were deleted after 31 days, want 4", done)
	}
	left := files.PrivateFiles()
	for name, id := range map[string]string{"sent": sent, "in a draft": drafted} {
		if count := len(slices.DeleteFunc(slices.Clone(left), func(key string) bool { return !strings.Contains(key, id) })); count != 4 {
			t.Errorf("of the recording %s %d files are left", name, count)
		}
	}
	if len(left) != 8 {
		t.Errorf("what is left: %q", left)
	}
	if public := files.PublicFiles(); len(public) != 0 {
		t.Errorf("a recording is public: %q", public)
	}
}

// Whoever answers hears what the asker will hear.
func TestTheRecordingInThePanel(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("أدمن تجريبي")
	question := f.asked(admin, nil)
	refused := func(id string) {
		t.Helper()
		if file, _, err := f.service.VoiceOf(f.ctx, id); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("a question without a recording gave %v, %v", file, err)
		}
	}
	refused(question.ID)
	refused(uuid.NewString())
	refused("x")

	voice := f.recording()
	f.stored["voice/"+voice+"/0123456789abcdef01234567/answer.mp3"] = "[تسجيل الرد]"
	question = f.saved(f.service.SaveDraft(f.ctx, admin, question.ID, question.Version, spoken(voice)))
	for _, state := range []string{"a draft", "sent"} {
		file, size, err := f.service.VoiceOf(f.ctx, question.ID)
		if err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		heard, err := io.ReadAll(file)
		if err != nil || string(heard) != "[تسجيل الرد]" || int(size) != len(heard) {
			t.Errorf("%s: heard %q of %d, %v", state, heard, size, err)
		}
		_ = file.Close()
		if state == "a draft" {
			question = f.saved(f.service.Send(f.ctx, admin, question.ID, question.Version, spoken(voice)))
		}
	}
}
