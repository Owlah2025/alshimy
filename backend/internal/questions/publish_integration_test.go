//go:build integration

package questions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

const public = "public "

// CopyAnswerToPublic and DeletePublicObject are the public storage, whose files
// stand beside the private ones with a word in front.
func (files storedFiles) CopyAnswerToPublic(_ context.Context, from, to string) error {
	file, found := files[from]
	if !found {
		return fmt.Errorf("no file %q", from)
	}
	files[public+to] = file
	return nil
}

func (files storedFiles) DeletePublicObject(_ context.Context, key string) error {
	delete(files, public+key)
	return nil
}

func (files storedFiles) public() int {
	count := 0
	for key := range files {
		if strings.HasPrefix(key, public) {
			count++
		}
	}
	return count
}

// failing is a storage that stops somewhere.
type failing struct {
	storedFiles
	copying  func(from, to string) error
	deleting func(key string) error
}

func (f failing) CopyAnswerToPublic(_ context.Context, from, to string) error {
	return f.copying(from, to)
}

func (f failing) DeletePublicObject(_ context.Context, key string) error { return f.deleting(key) }

var _ interface {
	Recordings
	OpenObject(ctx context.Context, key string) (io.ReadCloser, int64, error)
} = failing{}

func worded(title string) Wording { return Wording{Title: title} }

// answered is a question that was answered with this.
func (f *fixture) answered(admin content.Actor, answer Draft, change func(*Submission)) Question {
	f.Helper()
	question := f.asked(admin, change)
	return f.saved(f.service.Send(f.ctx, admin, question.ID, question.Version, answer))
}

func forAll(text string) Draft { return Draft{Text: text, Visibility: Publishable} }

func (f *fixture) makePublic(admin content.Actor, question Question, wording Wording) Question {
	f.Helper()
	return f.saved(f.service.Publish(f.ctx, admin, question.ID, question.Version, wording, true, nil))
}

// spokenForAll is an answer for everybody that was said, with its private file.
func (f *fixture) spokenForAll() Draft {
	voice := f.recording()
	f.stored["voice/"+voice+"/0123456789abcdef01234567/answer.mp3"] = "[تسجيل الرد]"
	return Draft{VoiceID: &voice, Visibility: Publishable}
}

func (f *fixture) copies() string {
	f.Helper()
	return fmt.Sprint(f.count("SELECT count(*) FROM public_voice_copies WHERE released_at IS NULL"), " kept, ",
		f.count("SELECT count(*) FROM public_voice_copies WHERE released_at IS NOT NULL"), " released, ", f.stored.public(), " files")
}

func (f *fixture) seen() int { f.Helper(); return f.count("SELECT count(*) FROM public_questions") }

func (f *fixture) sweep(files PublicCopies, later time.Duration) error {
	_, err := DeletePublicCopies(f.ctx, f.pool, files, f.now.Add(later))
	return err
}

// FR-031, BR-N4: what was sent to the asker alone becomes public by no request.
func TestWhatIsNeverPublished(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	private := f.answered(admin, written("[نص رد الشيخ]"), nil)
	draft := f.asked(admin, nil)
	draft = f.saved(f.service.SaveDraft(f.ctx, admin, draft.ID, draft.Version, forAll("[نص رد الشيخ]")))
	untouched := f.asked(admin, nil)
	closed := f.asked(admin, nil)
	if err := f.service.Close(f.ctx, admin, []content.VersionedID{{ID: closed.ID, Version: closed.Version}}, "unclear"); err != nil {
		t.Fatal(err)
	}
	closed = f.open(admin, closed.ID)
	turned := f.answered(admin, forAll("[نص رد الشيخ]"), nil)
	turned = f.saved(f.service.Change(f.ctx, admin, turned.ID, turned.Version, written("[نص رد الشيخ]"), false))

	for name, refused := range map[string]struct {
		question Question
		want     error
	}{
		"private": {private, ErrAnswerPrivate}, "a draft": {draft, content.ErrStateTransition}, "new": {untouched, content.ErrStateTransition},
		"closed": {closed, content.ErrStateTransition}, "private since a change": {turned, ErrAnswerPrivate},
		"of another version": {Question{Row: Row{ID: private.ID, Version: private.Version + 1}}, content.ErrEditConflict},
		"nowhere":            {Question{Row: Row{ID: uuid.NewString(), Version: 1}}, content.ErrNotFound},
	} {
		if _, err := f.service.Publish(f.ctx, admin, refused.question.ID, refused.question.Version, worded("سؤال منشور"), true, nil); !errors.Is(err, refused.want) {
			t.Errorf("%s: %v, want %v", name, err, refused.want)
		}
	}
	for name, change := range map[string]func(context.Context, content.Actor, string, int) (Question, error){
		"taking back": f.service.Unpublish,
		"putting first": func(ctx context.Context, actor content.Actor, id string, version int) (Question, error) {
			return f.service.Feature(ctx, actor, id, version, true)
		},
	} {
		if _, err := change(f.ctx, admin, private.ID, private.Version); !errors.Is(err, content.ErrStateTransition) {
			t.Errorf("%s what is not public: %v", name, err)
		}
	}
	if f.seen() != 0 || f.count(`SELECT count(*) FROM questions WHERE public_title IS NOT NULL OR public_number IS NOT NULL`) != 0 {
		t.Error("a refusal left something")
	}
	if got := f.open(admin, private.ID); got.Version != private.Version {
		t.Errorf("a refusal counted a change: %d, %d", got.Version, private.Version)
	}
}

// FR-032: a title, the box, and what was found was seen.
func TestWhatPublishingNeeds(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	question := f.answered(admin, forAll("[نص رد الشيخ] يا سائل"), nil)
	nowhere, broken := uuid.NewString(), "x"
	for name, refused := range map[string]struct {
		wording Wording
		field   string
		code    string
	}{
		"no title":          {Wording{}, "title", content.CodeRequired},
		"spaces":            {worded(" \n\t "), "title", content.CodeRequired},
		"a short title":     {worded("سؤال"), "title", CodeTooShort},
		"a long title":      {worded(strings.Repeat("س", 151)), "title", content.CodeTooLong},
		"a long text":       {Wording{Title: "سؤال منشور", Body: strings.Repeat("س", 1501)}, "body", content.CodeTooLong},
		"an unknown علم":    {Wording{Title: "سؤال منشور", CategoryID: &nowhere}, "category_id", content.CodeUnknown},
		"a علم without key": {Wording{Title: "سؤال منشور", CategoryID: &broken}, "category_id", content.CodeUnknown},
	} {
		var fields FieldErrors
		if _, err := f.service.Publish(f.ctx, admin, question.ID, question.Version, refused.wording, true, nil); !errors.As(err, &fields) ||
			len(fields) != 1 || fields[0].Field != refused.field || fields[0].Code != refused.code {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.service.Publish(f.ctx, admin, question.ID, question.Version, worded("سؤال منشور"), false, nil); !errors.Is(err, ErrNotReviewed) {
		t.Errorf("without the box: %v", err)
	}

	wording := Wording{Title: "سؤال منشور للسائل", Body: "كلمني على 0100 123 4567"}
	all := []Finding{{"title", FoundName, "للسائل"}, {"body", FoundPhone, "0100 123 4567"}, {"answer", FoundName, "سائل"}}
	unseen := func(seen []Finding) []Finding {
		t.Helper()
		var refusal *PersonalDetailsError
		if _, err := f.service.Publish(f.ctx, admin, question.ID, question.Version, wording, true, seen); !errors.As(err, &refusal) {
			t.Fatalf("with %d places seen: %v", len(seen), err)
		}
		return refusal.Findings
	}
	if got := unseen(nil); fmt.Sprint(got) != fmt.Sprint(all) {
		t.Errorf("found %+v", got)
	}
	// What the admin saw stands. Another place, or the same word in another text, does not.
	other := []Finding{all[0], all[1], {"body", FoundName, "سائل"}}
	if got := unseen(other); fmt.Sprint(got) != fmt.Sprint(all[2:]) {
		t.Errorf("a new place: %+v", got)
	}
	if f.seen() != 0 {
		t.Fatal("it is public")
	}
	published := f.saved(f.service.Publish(f.ctx, admin, question.ID, question.Version, wording, true, all))
	if !published.Published || published.Publication == nil || published.Publication.Title != wording.Title || f.seen() != 1 {
		t.Errorf("published: %+v", published.Publication)
	}
	// The audit log only grows, so it holds how many stand and not what they say.
	var details string
	if err := f.pool.QueryRow(f.ctx, `SELECT metadata::text FROM audit_events WHERE action = 'QUESTION_PUBLISHED'`).Scan(&details); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(details, `"findings_let_stand": 3`) || strings.Contains(details, "0100") || strings.Contains(details, "سائل") || strings.Contains(details, "منشور") {
		t.Errorf("the audit log says %s", details)
	}
}

// FR-031, FR-034: number and words stay, whatever happens to the question.
func TestPublishedAndTakenBack(t *testing.T) {
	f := newFixture(t)
	admin, other := f.admin("مشرف تجريبي"), f.admin("مشرف تاني")
	var category string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO categories (name, slug) VALUES ('علم تجريبي', 'علم-تجريبي') RETURNING id::text`).Scan(&category); err != nil {
		t.Fatal(err)
	}
	question := f.answered(admin, forAll("[نص رد الشيخ]"), nil)
	if got := f.list(admin, TabToPublish, "", 1); got.Total != 1 || got.Counts.Published != 0 {
		t.Errorf("the queue: %+v", got.Counts)
	}
	question = f.makePublic(admin, question, Wording{Title: "  سؤال \n منشور  ", Body: " نص\r\nأطول ", CategoryID: &category})
	first := *question.Publication
	if first.Number == nil || first.Title != "سؤال منشور" || first.Body != "نص\nأطول" || first.PublishedAt == nil || !first.PublishedAt.Equal(f.now) ||
		first.PublishedBy == nil || *first.PublishedBy != "مشرف تجريبي" || first.Featured || question.Category == nil || question.Category.ID != category {
		t.Fatalf("published: %+v in %+v", first, question.Category)
	}
	if got := f.list(admin, TabPublished, "", 1); got.Total != 1 || got.Counts.ToPublish != 0 {
		t.Errorf("published: %+v", got.Counts)
	}

	// Other words, and the same again, which is no change.
	f.now = f.now.Add(time.Hour)
	question = f.saved(f.service.Feature(f.ctx, admin, question.ID, question.Version, true))
	question = f.saved(f.service.Publish(f.ctx, other, question.ID, question.Version, worded("سؤال منشور تاني"), true, nil))
	again := f.saved(f.service.Publish(f.ctx, other, question.ID, question.Version, worded("سؤال منشور تاني"), true, nil))
	if again.Version != question.Version {
		t.Error("the same words count as a change")
	}
	if now := *question.Publication; *now.Number != *first.Number || now.Title != "سؤال منشور تاني" || now.Body != "" || !now.PublishedAt.Equal(*first.PublishedAt) ||
		*now.PublishedBy != *first.PublishedBy || !now.Featured || question.Category != nil {
		t.Errorf("with other words: %+v", now)
	}

	question = f.saved(f.service.Unpublish(f.ctx, admin, question.ID, question.Version))
	if now := *question.Publication; f.seen() != 0 || question.Published || now.PublishedAt != nil || now.PublishedBy != nil || now.Featured ||
		*now.Number != *first.Number || now.Title != "سؤال منشور تاني" {
		t.Errorf("taken back: %+v", now)
	}
	question = f.makePublic(other, question, worded("سؤال منشور تالت"))
	if now := *question.Publication; *now.Number != *first.Number || *now.PublishedBy != "مشرف تاني" || !now.PublishedAt.Equal(f.now) || f.seen() != 1 {
		t.Errorf("published again: %+v", now)
	}

	// BR-N7, Q9: nobody read the new answer for everybody yet.
	question = f.saved(f.service.Change(f.ctx, admin, question.ID, question.Version, forAll("[نص رد الشيخ] تاني"), false))
	if f.seen() != 0 || question.Published || *question.Publication.Number != *first.Number {
		t.Errorf("after a change: %+v", question.Publication)
	}
	if got := f.list(admin, TabToPublish, "", 1); got.Total != 1 {
		t.Errorf("a changed answer waits for nobody: %+v", got.Counts)
	}
	// The next question has the next number, not that of one that is away.
	if next := f.makePublic(admin, f.answered(admin, forAll("[نص رد الشيخ]"), nil), worded("سؤال منشور جديد")); *next.Publication.Number == *first.Number {
		t.Errorf("two questions have the number %d", *first.Number)
	}
	for action, want := range map[string]int{"QUESTION_PUBLISHED": 3, "QUESTION_WORDING_CHANGED": 1, "QUESTION_FEATURED": 1, "QUESTION_UNPUBLISHED": 1} {
		if got := f.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND module = 'QUESTIONS'`, action); got != want {
			t.Errorf("%s stands %d times in the audit log, want %d", action, got, want)
		}
	}
}

func TestFirstOnTheFrontPage(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	question := f.makePublic(admin, f.answered(admin, forAll("[نص رد الشيخ]"), nil), worded("سؤال منشور"))
	on := f.saved(f.service.Feature(f.ctx, admin, question.ID, question.Version, true))
	if again := f.saved(f.service.Feature(f.ctx, admin, on.ID, on.Version, true)); !on.Publication.Featured || again.Version != on.Version {
		t.Errorf("put first: %+v", on.Publication)
	}
	if _, err := f.service.Feature(f.ctx, admin, question.ID, question.Version, false); !errors.Is(err, content.ErrEditConflict) {
		t.Errorf("with the version of before: %v", err)
	}
	if off := f.saved(f.service.Feature(f.ctx, admin, on.ID, on.Version, false)); off.Publication.Featured {
		t.Error("it stays first")
	}
}

// FR-021, FR-034: a recording has a public address while its question is public,
// and no other time has.
func TestARecordingForEverybody(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	question := f.answered(admin, f.spokenForAll(), nil)
	if got := f.copies(); got != "0 kept, 0 released, 0 files" {
		t.Fatalf("before: %s", got)
	}
	key := func() string {
		t.Helper()
		var key string
		if err := f.pool.QueryRow(f.ctx, `SELECT COALESCE(voice_key, '') FROM public_questions`).Scan(&key); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		return key
	}
	question = f.makePublic(admin, question, worded("سؤال منشور"))
	first := key()
	if !regexp.MustCompile(`^answers/[0-9a-f]{32}/answer\.mp3$`).MatchString(first) || f.stored[public+first] != "[تسجيل الرد]" || f.copies() != "1 kept, 0 released, 1 files" {
		t.Fatalf("published as %q: %s", first, f.copies())
	}
	// An error after everything was done, as when the answer of the database gets lost.
	if f.service.dropCopy(f.ctx, first); f.copies() != "1 kept, 0 released, 1 files" {
		t.Errorf("a recording that everybody hears was given away: %s", f.copies())
	}
	// Other words need no other file.
	question = f.saved(f.service.Publish(f.ctx, admin, question.ID, question.Version, worded("سؤال منشور تاني"), true, nil))
	if err := f.sweep(f.stored, 24*time.Hour); err != nil || key() != first || f.copies() != "1 kept, 0 released, 1 files" {
		t.Errorf("with other words: %q, %s, %v", key(), f.copies(), err)
	}

	question = f.saved(f.service.Unpublish(f.ctx, admin, question.ID, question.Version))
	if got := f.copies(); got != "0 kept, 1 released, 1 files" {
		t.Errorf("taken back: %s", got)
	}
	if err := f.sweep(f.stored, 0); err != nil || f.copies() != "0 kept, 0 released, 0 files" {
		t.Errorf("after the look: %s, %v", f.copies(), err)
	}
	question = f.makePublic(admin, question, worded("سؤال منشور"))
	second := key()
	if second == "" || second == first {
		t.Errorf("published again as %q, before %q", second, first)
	}
	// Another recording: the one that everybody hears goes with the question.
	question = f.saved(f.service.Change(f.ctx, admin, question.ID, question.Version, f.spokenForAll(), false))
	if err := f.sweep(f.stored, 0); err != nil || key() != "" || f.copies() != "0 kept, 0 released, 0 files" {
		t.Errorf("after a change: %q, %s, %v", key(), f.copies(), err)
	}
}

// data-model.md, "Publishing with a recording": whatever stops it in between, the
// worker finds what is left.
func TestPublishingThatIsCutOff(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	question := f.answered(admin, f.spokenForAll(), nil)
	try := func(copying func(from, to string) error) error {
		t.Helper()
		f.service.recordings = failing{storedFiles: f.stored, copying: copying}
		defer func() { f.service.recordings = f.stored }()
		_, err := f.service.Publish(f.ctx, admin, question.ID, question.Version, worded("سؤال منشور"), true, nil)
		if f.seen() != 0 {
			t.Fatal("it is public")
		}
		return err
	}
	gone := func(when string, later time.Duration) {
		t.Helper()
		if err := f.sweep(f.stored, later); err != nil || f.copies() != "0 kept, 0 released, 0 files" {
			t.Errorf("%s: %s, %v", when, f.copies(), err)
		}
	}

	// The storage refuses, or gives up when the file is there already.
	if err := try(func(string, string) error { return errors.New("no storage") }); err == nil || f.copies() != "0 kept, 1 released, 0 files" {
		t.Errorf("a refusing storage: %s, %v", f.copies(), err)
	}
	gone("a refusing storage", 0)
	if err := try(func(from, to string) error {
		_ = f.stored.CopyAnswerToPublic(f.ctx, from, to)
		return errors.New("no answer")
	}); err == nil || f.copies() != "0 kept, 1 released, 1 files" {
		t.Errorf("a storage without an answer: %s, %v", f.copies(), err)
	}
	gone("a storage without an answer", 0)

	// Somebody corrects the answer while its recording is copied.
	if err := try(func(from, to string) error {
		f.saved(f.service.SetCategory(f.ctx, admin, question.ID, question.Version, nil))
		f.exec(`UPDATE questions SET version = version + 1 WHERE id = $1::uuid`, question.ID)
		return f.stored.CopyAnswerToPublic(f.ctx, from, to)
	}); !errors.Is(err, content.ErrEditConflict) || f.copies() != "0 kept, 1 released, 1 files" {
		t.Errorf("a change in between: %s, %v", f.copies(), err)
	}
	gone("a change in between", 0)
	question = f.open(admin, question.ID)

	// The program ends before the copy, and after it. Nobody released those.
	for name, stop := range map[string]func(from, to string) error{
		"before the copy": func(string, string) error { panic("the program ends") },
		"after the copy": func(from, to string) error {
			_ = f.stored.CopyAnswerToPublic(f.ctx, from, to)
			panic("the program ends")
		},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: it went on", name)
				}
			}()
			_ = try(stop)
		}()
		// Not a try that still runs.
		if err := f.sweep(f.stored, 9*time.Minute); err != nil || !strings.HasPrefix(f.copies(), "1 kept, 0 released") {
			t.Errorf("%s, too early: %s, %v", name, f.copies(), err)
		}
		gone(name, 11*time.Minute)
	}

	// A copy that took so long that the worker may have it already is not used.
	if err := try(func(from, to string) error {
		f.now = f.now.Add(6 * time.Minute)
		return f.stored.CopyAnswerToPublic(f.ctx, from, to)
	}); err == nil {
		t.Error("a copy of six minutes was used")
	}
	gone("a slow copy", 0)
}

// FR-034: the key of a public file outlives its question while the storage, or
// Cloudflare behind it, does not confirm.
func TestTheStorageDoesNotAnswer(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	question := f.makePublic(admin, f.answered(admin, f.spokenForAll(), nil), worded("سؤال منشور"))
	fine := f.makePublic(admin, f.answered(admin, f.spokenForAll(), nil), worded("سؤال منشور تاني"))
	var stubborn string
	if err := f.pool.QueryRow(f.ctx, `SELECT public_voice_key FROM questions WHERE id = $1::uuid`, question.ID).Scan(&stubborn); err != nil {
		t.Fatal(err)
	}
	if err := f.service.write(f.ctx, func(tx pgx.Tx) error {
		one, err := hold(f.ctx, tx, question.ID)
		if err != nil {
			return err
		}
		if err := f.service.takeBack(f.ctx, tx, one); err != nil {
			return err
		}
		_, err = tx.Exec(f.ctx, `DELETE FROM questions WHERE id = $1`, one.id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f.saved(f.service.Unpublish(f.ctx, admin, fine.ID, fine.Version))

	broken := failing{storedFiles: f.stored, deleting: func(key string) error {
		if key == stubborn {
			return errors.New("no answer")
		}
		return f.stored.DeletePublicObject(f.ctx, key)
	}}
	for range 2 {
		if err := f.sweep(broken, 0); err == nil || f.copies() != "0 kept, 1 released, 1 files" {
			t.Fatalf("one file does not go: %s, %v", f.copies(), err)
		}
	}
	if err := f.sweep(f.stored, 0); err != nil || f.copies() != "0 kept, 0 released, 0 files" {
		t.Errorf("when it answers again: %s, %v", f.copies(), err)
	}
}

func TestTwoAdminsPublishAtOnce(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	question := f.answered(admin, f.spokenForAll(), nil)
	// The two copies are made one after the other, because the files here are a map.
	var one sync.Mutex
	f.service.recordings = failing{storedFiles: f.stored, copying: func(from, to string) error {
		one.Lock()
		defer one.Unlock()
		return f.stored.CopyAnswerToPublic(f.ctx, from, to)
	}}
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := f.service.Publish(f.ctx, admin, question.ID, question.Version, worded("سؤال منشور"), true, nil)
			results <- err
		}()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, content.ErrEditConflict) {
		t.Fatalf("two presses: %v, %v", first, second)
	}
	if err := f.sweep(f.stored, 0); err != nil || f.copies() != "1 kept, 0 released, 1 files" || f.seen() != 1 {
		t.Errorf("afterwards: %s, %v", f.copies(), err)
	}
}
