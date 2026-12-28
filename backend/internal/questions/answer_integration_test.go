//go:build integration

package questions

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// frozen is everything that the asker and the visitors can read of a question, and
// everything that is on its way to them, as text.
func (f *fixture) frozen(id string) string {
	f.Helper()
	var all string
	if err := f.pool.QueryRow(f.ctx, `
		SELECT (SELECT to_jsonb(q)::text FROM questions q WHERE q.id = $1::uuid) || E'\n'
		    || COALESCE((SELECT to_jsonb(a)::text FROM answers a WHERE a.question_id = $1::uuid), 'no answer') || E'\n'
		    || COALESCE((SELECT string_agg(to_jsonb(d)::text, E'\n' ORDER BY d.id) FROM answer_deliveries d WHERE d.question_id = $1::uuid), 'no sending') || E'\n'
		    || COALESCE((SELECT string_agg(to_jsonb(p)::text, E'\n' ORDER BY p.number) FROM public_questions p), 'nothing public') || E'\n'
		    || COALESCE((SELECT string_agg(to_jsonb(c)::text, E'\n' ORDER BY c.key) FROM public_voice_copies c), 'no copy') || E'\n'
		    || COALESCE((SELECT string_agg(id::text || owner_id::text || COALESCE(retired_at::text, ''), E'\n' ORDER BY id) FROM media_assets WHERE owner_id = $1::uuid), 'no recording')`,
		id).Scan(&all); err != nil {
		f.Fatal(err)
	}
	return all
}

func (f *fixture) retired(recording string) bool {
	f.Helper()
	return f.count(`SELECT count(*) FROM media_assets WHERE id = $1::uuid AND retired_at IS NOT NULL`, recording) == 1
}

// FR-012, FR-023: an answer and its delivery are there together.
func TestSendingAnAnswer(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	lesson, lecture := f.lessons()
	voice, minute := f.recording(), 760

	for name, answer := range map[string]Draft{
		"a text":        {Text: "[نص رد الشيخ]", Visibility: ForAsker},
		"a recording":   {VoiceID: &voice, Visibility: Publishable},
		"a lesson":      {ItemID: &lesson, ItemAtSec: &minute, Visibility: ForAsker},
		"a lecture":     {ItemID: &lecture, Visibility: ForAsker},
		"text and more": {Text: "[نص رد الشيخ]", ItemID: &lesson, Visibility: Publishable},
	} {
		question := f.asked(admin, nil)
		before := len(f.audited())
		sent := f.saved(f.service.Send(f.ctx, admin, question.ID, 1, answer))
		if sent.Status != StatusAnswered || sent.Version != 2 || sent.Answer == nil || sent.Answer.SentAt == nil || !sent.Answer.SentAt.Equal(f.now) ||
			sent.Answer.SentBy == nil || *sent.Answer.SentBy != "مشرف تجريبي" || sent.Answer.Text != answer.Text || sent.Answer.Visibility != answer.Visibility ||
			(sent.Answer.Voice != nil) != (answer.VoiceID != nil) || (sent.Answer.Lesson != nil) != (answer.ItemID != nil) {
			t.Errorf("%s: %+v, %+v", name, sent, sent.Answer)
		}
		if len(sent.Deliveries) != 1 || sent.Deliveries[0].Channel != ByEmail || sent.Deliveries[0].Status != "waiting" || !sent.Deliveries[0].NextAttemptAt.Equal(f.now) {
			t.Errorf("%s is on its way as %+v", name, sent.Deliveries)
		}
		if got := f.audited()[before:]; !slices.Equal(got, []string{"QUESTION_ANSWERED"}) {
			t.Errorf("%s: the audit log has %v", name, got)
		}
		if n := f.count(`SELECT count(*) FROM questions WHERE id = $1::uuid AND finished_at = $2`, question.ID, f.now); n != 1 {
			t.Errorf("%s: the 180 days do not begin", name)
		}
	}

	question := f.asked(admin, nil)
	for name, empty := range map[string]Draft{"nothing": {}, "spaces": {Text: " \n\u200f"}} {
		empty.Visibility = ForAsker
		if _, err := f.service.Send(f.ctx, admin, question.ID, 1, empty); !errors.Is(err, ErrAnswerEmpty) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := f.count(`SELECT count(*) FROM answer_deliveries WHERE question_id = $1::uuid`, question.ID); n != 0 {
		t.Error("an empty answer is on its way")
	}
}

// FR-012: only what a visitor can open now.
func TestALessonThatCannotBeLinked(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	lesson, _ := f.lessons()
	question := f.asked(admin, nil)
	answer := Draft{Text: "[نص]", ItemID: &lesson, Visibility: ForAsker}
	drafted := f.saved(f.service.SaveDraft(f.ctx, admin, question.ID, 1, answer))

	for name, hide := range map[string]string{
		"hidden":            `UPDATE items SET state = 'hidden', hidden_reason = 'manual' WHERE id = $1::uuid`,
		"a draft":           `UPDATE items SET state = 'draft', published_at = NULL WHERE id = $1::uuid`,
		"of a draft series": `UPDATE series SET state = 'draft', published_at = NULL WHERE id = (SELECT series_id FROM items WHERE id = $1::uuid)`,
	} {
		f.exec(hide, lesson)
		if _, err := f.service.Send(f.ctx, admin, question.ID, drafted.Version, answer); !slices.Equal(refused(err), []string{"item_id UNKNOWN_REFERENCE"}) {
			t.Errorf("%s, sent: %v", name, err)
		}
		fresh := f.asked(admin, nil)
		if _, err := f.service.SaveDraft(f.ctx, admin, fresh.ID, 1, answer); !slices.Equal(refused(err), []string{"item_id UNKNOWN_REFERENCE"}) {
			t.Errorf("%s, newly linked: %v", name, err)
		}
		// Who goes on writing does not lose the text because of the lesson.
		answer.Text += " وكمان"
		drafted = f.saved(f.service.SaveDraft(f.ctx, admin, question.ID, drafted.Version, answer))
		if drafted.Answer.Lesson == nil || drafted.Answer.Lesson.Public || drafted.Answer.Lesson.ItemID != lesson || drafted.Answer.Lesson.Title != "درس تجريبي" {
			t.Errorf("%s: the page shows %+v", name, drafted.Answer.Lesson)
		}
		f.exec(`UPDATE items SET state = 'published', hidden_reason = NULL, published_at = now() WHERE id = $1::uuid`, lesson)
		f.exec(`UPDATE series SET state = 'published', published_at = now()`)
	}
	if sent := f.saved(f.service.Send(f.ctx, admin, question.ID, drafted.Version, answer)); !sent.Answer.Lesson.Public || sent.Answer.Lesson.Series == nil || *sent.Answer.Lesson.Number != 4 {
		t.Errorf("published again: %+v", sent.Answer.Lesson)
	}
}

// BR-Q7: Telegram only when it was chosen and connected, and while there is a bot.
func TestTheWayOfAnAnswer(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	const bot = `INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username": "alshimy_example_bot"}') ON CONFLICT DO NOTHING`
	const start = `UPDATE questions SET telegram_chat_id = 991234567, telegram_linked_at = now() WHERE channel = 'telegram' AND telegram_chat_id IS NULL`
	for name, step := range map[string]struct {
		chosen  Channel
		changes []string
		want    Channel
	}{
		"email":                   {ByEmail, nil, ByEmail},
		"Telegram, connected":     {ByTelegram, []string{start}, ByTelegram},
		"Telegram, never started": {ByTelegram, nil, ByEmail},
		"Telegram, without a bot": {ByTelegram, []string{start, `DELETE FROM service_checks`}, ByEmail},
		"Telegram, switched off":  {ByTelegram, []string{start, `UPDATE site_settings SET answers_by_telegram = false`}, ByEmail},
		"Telegram, a silent bot":  {ByTelegram, []string{start, `UPDATE service_checks SET ok = false`}, ByTelegram},
	} {
		f.exec(bot)
		f.set("answers_by_telegram = true")
		question := f.asked(admin, func(s *Submission) { s.Channel = step.chosen })
		for _, change := range step.changes {
			f.exec(change)
		}
		if sent := f.saved(f.service.Send(f.ctx, admin, question.ID, 1, written("[نص]"))); sent.Deliveries[0].Channel != step.want {
			t.Errorf("%s: by %s, want %s", name, sent.Deliveries[0].Channel, step.want)
		}
	}
}

// US3.4: one answer, and the other admin is told.
func TestTwoAdminsSendInOneMoment(t *testing.T) {
	f := newFixture(t)
	admins := []content.Actor{f.admin("مشرف تجريبي"), f.admin("مشرف تاني")}
	for round := range 20 {
		question := f.asked(admins[0], nil)
		_, errs := atOnce(2, func(i int) (Question, error) {
			return f.service.Send(f.ctx, admins[i], question.ID, 1, written(fmt.Sprintf("[نص %d]", i)))
		})
		if (errs[0] == nil) == (errs[1] == nil) || !(errors.Is(errs[0], content.ErrStateTransition) || errors.Is(errs[1], content.ErrStateTransition)) {
			t.Fatalf("round %d: %v", round, errs)
		}
		if n := f.count(`SELECT count(*) FROM answer_deliveries WHERE question_id = $1::uuid`, question.ID); n != 1 {
			t.Fatalf("round %d: %d sendings", round, n)
		}
	}
}

// A draft that is saved while somebody sends never changes what was sent.
func TestADraftInTheMomentOfSending(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	for round := range 30 {
		question := f.asked(admin, nil)
		_, errs := atOnce(2, func(i int) (Question, error) {
			if i == 0 {
				return f.service.Send(f.ctx, admin, question.ID, 1, written("[نص اتبعت]"))
			}
			return f.service.SaveDraft(f.ctx, admin, question.ID, 1, written("[مسودة متأخرة]"))
		})
		after := f.open(admin, question.ID)
		switch {
		case errs[0] == nil && errors.Is(errs[1], content.ErrStateTransition):
			if after.Answer.Text != "[نص اتبعت]" || after.Version != 2 {
				t.Fatalf("round %d: sent, and it reads %q", round, after.Answer.Text)
			}
		case errs[1] == nil && errors.Is(errs[0], content.ErrEditConflict):
			if after.Answer.Text != "[مسودة متأخرة]" || after.Answer.SentAt != nil || len(after.Deliveries) != 0 {
				t.Fatalf("round %d: not sent, and it is %+v", round, after)
			}
		default:
			t.Fatalf("round %d: %v", round, errs)
		}
	}
}

// PR1 of the plan: what people read already is changed by «عدّل» alone, and not by
// the route that saves every two seconds, whatever it brings.
func TestTheDraftOfAFinishedQuestion(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	lesson, _ := f.lessons()
	send := func(visibility string) Question {
		voice := f.recording()
		return f.saved(f.service.Send(f.ctx, admin, f.asked(admin, nil).ID, 1, Draft{Text: "[نص رد الشيخ]", VoiceID: &voice, Visibility: visibility}))
	}
	private, publishable, published := send(ForAsker), send(Publishable), send(Publishable)
	f.publishNow(published.Code, admin)
	key := "answers/" + strings.Repeat("ab", 16) + "/answer.mp3"
	f.exec(`INSERT INTO public_voice_copies (key) VALUES ($1)`, key)
	f.exec(`UPDATE questions SET public_voice_key = $1, featured_at = now() WHERE code = $2`, key, published.Code)
	closed := f.asked(admin, nil)
	if err := f.service.Close(f.ctx, admin, []content.VersionedID{{ID: closed.ID, Version: 1}}, "unclear"); err != nil {
		t.Fatal(err)
	}

	another := f.recording()
	for state, id := range map[string]string{"private": private.ID, "publishable": publishable.ID, "published": published.ID, "closed": closed.ID} {
		before, version, log := f.frozen(id), f.open(admin, id).Version, len(f.audited())
		for name, draft := range map[string]Draft{
			"another text":          {Text: "[نص تاني]", Visibility: ForAsker},
			"nothing":               {Visibility: ForAsker},
			"nothing, publishable":  {Visibility: Publishable},
			"another recording":     {Text: "[نص رد الشيخ]", VoiceID: &another, Visibility: ForAsker},
			"a lesson":              {ItemID: &lesson, Visibility: Publishable},
			"the same, publishable": {Text: "[نص رد الشيخ]", Visibility: Publishable},
		} {
			for _, with := range []int{version, version - 1, version + 1} {
				if _, err := f.service.SaveDraft(f.ctx, admin, id, with, draft); !errors.Is(err, content.ErrStateTransition) {
					t.Errorf("%s, %s, version %d of %d: %v", state, name, with, version, err)
				}
				if _, err := f.service.Send(f.ctx, admin, id, with, written("[نص تالت]")); !errors.Is(err, content.ErrStateTransition) {
					t.Errorf("%s, sent again as new: %v", state, err)
				}
			}
			if after := f.frozen(id); after != before {
				t.Fatalf("%s, %s changed\n%s\nto\n%s", state, name, before, after)
			}
		}
		if n := len(f.audited()); n != log {
			t.Errorf("%s: %d new lines in the audit log", state, n-log)
		}
	}
	if n := f.count(`SELECT count(*) FROM media_assets WHERE id = $1::uuid AND owner_id IS NULL AND retired_at IS NULL`, another); n != 1 {
		t.Error("a refused draft took the recording")
	}
}

// FR-015, BR-N7: a correction.
func TestChangingASentAnswer(t *testing.T) {
	f := newFixture(t)
	admin, other := f.admin("مشرف تجريبي"), f.admin("مشرف تاني")
	voice, again := f.recording(), f.recording()
	question := f.asked(admin, nil)
	sent := f.saved(f.service.Send(f.ctx, admin, question.ID, 1, Draft{Text: "[نص رد الشيخ]", VoiceID: &voice, Visibility: Publishable}))
	f.exec(`UPDATE answer_deliveries SET status = 'sent', sent_at = now()`)
	f.publishNow(question.Code, admin)
	key := "answers/" + strings.Repeat("ab", 16) + "/answer.mp3"
	f.exec(`INSERT INTO public_voice_copies (key) VALUES ($1)`, key)
	f.exec(`UPDATE questions SET public_voice_key = $1, featured_at = now()`, key)
	log := len(f.audited())

	// Nothing new is no change, so what is published stays.
	before := f.frozen(question.ID)
	f.saved(f.service.Change(f.ctx, admin, question.ID, sent.Version, Draft{Text: "[نص رد الشيخ] ", VoiceID: &voice, Visibility: Publishable}, false))
	if after := f.frozen(question.ID); after != before {
		t.Errorf("the same words changed\n%s\nto\n%s", before, after)
	}

	sentAt := f.now
	f.now = f.now.Add(time.Hour)
	changed := f.saved(f.service.Change(f.ctx, other, question.ID, sent.Version, Draft{Text: "[نص متصلّح]", VoiceID: &again, Visibility: Publishable}, false))
	if changed.Answer.Text != "[نص متصلّح]" || changed.Answer.EditedAt == nil || !changed.Answer.EditedAt.Equal(f.now) || !changed.Answer.SentAt.Equal(sentAt) ||
		*changed.Answer.SentBy != "مشرف تجريبي" || changed.Version != sent.Version+1 || changed.Answer.Voice.ID != again {
		t.Errorf("changed: %+v", changed.Answer)
	}
	// Taken back, with its number and its wording (Q9).
	if changed.Published || changed.Publication == nil || changed.Publication.PublishedAt != nil || changed.Publication.Number == nil || changed.Publication.Featured ||
		f.count(`SELECT count(*) FROM public_questions`) != 0 || f.count(`SELECT count(*) FROM public_voice_copies WHERE released_at = $1`, f.now) != 1 {
		t.Errorf("a changed answer is still public: %+v", changed.Publication)
	}
	if len(changed.Deliveries) != 1 {
		t.Errorf("sent again without a tick: %+v", changed.Deliveries)
	}
	if !f.retired(voice) || f.retired(again) {
		t.Error("the old recording is kept, or the new one was let go")
	}
	if n := f.count(`SELECT revision FROM answers`); n != 2 {
		t.Errorf("revision %d, want 2", n)
	}
	if n := f.count(`SELECT count(*) FROM questions WHERE finished_at = $1`, sentAt); n != 1 {
		t.Error("the 180 days began again")
	}

	ticked := f.saved(f.service.Change(f.ctx, admin, question.ID, changed.Version, written("[نص تالت]"), true))
	if len(ticked.Deliveries) != 2 || ticked.Deliveries[0].Status != "waiting" || ticked.Answer.Visibility != ForAsker || ticked.Answer.Voice != nil {
		t.Errorf("sent again: %+v", ticked.Deliveries)
	}
	// The old one is still on its way: it stops, and the new one goes.
	last := f.saved(f.service.Change(f.ctx, admin, question.ID, ticked.Version, written("[نص رابع]"), false))
	if len(last.Deliveries) != 3 || f.count(`SELECT count(*) FROM answer_deliveries WHERE status = 'cancelled'`) != 1 ||
		f.count(`SELECT count(*) FROM answer_deliveries WHERE status = 'waiting' AND revision = 4`) != 1 {
		t.Errorf("a change while it is on its way: %+v", last.Deliveries)
	}

	for name, refusal := range map[string]struct {
		change  Draft
		version int
		want    error
	}{
		"nothing left":          {Draft{Visibility: ForAsker}, last.Version, ErrAnswerEmpty},
		"a private one, public": {Draft{Text: "[نص]", Visibility: Publishable}, last.Version, ErrPrivateStays},
		"another version":       {written("[نص]"), last.Version - 1, content.ErrEditConflict},
	} {
		before := f.frozen(question.ID)
		if _, err := f.service.Change(f.ctx, admin, question.ID, refusal.version, refusal.change, true); !errors.Is(err, refusal.want) {
			t.Errorf("%s: %v", name, err)
		}
		if after := f.frozen(question.ID); after != before {
			t.Errorf("%s left a trace", name)
		}
	}
	if got := f.audited()[log:]; !slices.Equal(got, []string{"QUESTION_ANSWER_CHANGED", "QUESTION_ANSWER_CHANGED", "QUESTION_ANSWER_CHANGED"}) {
		t.Errorf("the audit log has %v", got)
	}
	for state, id := range map[string]string{"a new question": f.asked(admin, nil).ID, "a draft": f.saved(f.service.SaveDraft(f.ctx, admin, f.asked(admin, nil).ID, 1, written("[مسودة]"))).ID} {
		version := f.open(admin, id).Version
		if _, err := f.service.Change(f.ctx, admin, id, version, written("[نص]"), false); !errors.Is(err, content.ErrStateTransition) {
			t.Errorf("changing the answer of %s: %v", state, err)
		}
	}
}

// A text can be corrected although the lesson beside it was hidden since.
func TestChangingBesideAHiddenLesson(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	lesson, lecture := f.lessons()
	sent := f.saved(f.service.Send(f.ctx, admin, f.asked(admin, nil).ID, 1, Draft{Text: "[نص]", ItemID: &lesson, Visibility: ForAsker}))
	f.exec(`UPDATE items SET state = 'hidden', hidden_reason = 'manual'`)
	changed := f.saved(f.service.Change(f.ctx, admin, sent.ID, sent.Version, Draft{Text: "[نص متصلّح]", ItemID: &lesson, Visibility: ForAsker}, false))
	if changed.Answer.Text != "[نص متصلّح]" || changed.Answer.Lesson.Public {
		t.Errorf("changed: %+v", changed.Answer)
	}
	if _, err := f.service.Change(f.ctx, admin, sent.ID, changed.Version, Draft{ItemID: &lecture, Visibility: ForAsker}, false); !slices.Equal(refused(err), []string{"item_id UNKNOWN_REFERENCE"}) {
		t.Errorf("another hidden lesson: %v", err)
	}
}

// FR-024: once more, when nothing is on its way and somebody can be reached.
func TestSendingAgain(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	question := f.asked(admin, nil)
	if _, err := f.service.SendAgain(f.ctx, admin, question.ID, 1); !errors.Is(err, content.ErrStateTransition) {
		t.Errorf("without an answer: %v", err)
	}
	sent := f.saved(f.service.Send(f.ctx, admin, question.ID, 1, written("[نص]")))
	for _, running := range []string{`status = 'waiting'`, `status = 'sending', claim = gen_random_uuid(), claimed_until = now()`} {
		f.exec(`UPDATE answer_deliveries SET ` + running)
		if _, err := f.service.SendAgain(f.ctx, admin, question.ID, sent.Version); !errors.Is(err, content.ErrStateTransition) {
			t.Errorf("while %s: %v", running, err)
		}
	}
	f.exec(`UPDATE answer_deliveries SET status = 'failed', reason = 'email_refused', claim = NULL, claimed_until = NULL`)
	f.now = f.now.Add(time.Minute)
	again := f.saved(f.service.SendAgain(f.ctx, admin, question.ID, sent.Version))
	if len(again.Deliveries) != 2 || again.Deliveries[0].Status != "waiting" || again.Deliveries[1].Status != "failed" || again.Version != sent.Version+1 || again.Answer.EditedAt != nil {
		t.Errorf("sent again: %+v", again.Deliveries)
	}
	f.exec(`UPDATE answer_deliveries SET status = 'sent', sent_at = now(), reason = NULL`)
	f.exec(`UPDATE questions SET email = NULL, name = NULL, personal_deleted_at = now()`)
	if _, err := f.service.SendAgain(f.ctx, admin, question.ID, again.Version); !errors.Is(err, content.ErrStateTransition) {
		t.Errorf("after the details are gone: %v", err)
	}
	if _, err := f.service.Change(f.ctx, admin, question.ID, again.Version, written("[نص متصلّح]"), true); !errors.Is(err, content.ErrStateTransition) {
		t.Errorf("a correction to nobody: %v", err)
	}
	if changed := f.saved(f.service.Change(f.ctx, admin, question.ID, again.Version, written("[نص متصلّح]"), false)); !changed.PersonalDeleted || changed.Name != nil || len(changed.Deliveries) != 2 {
		t.Errorf("a correction for the page: %+v", changed)
	}
}

// FR-016: many at once, all or none.
func TestClosingQuestions(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	voice := f.recording()
	var many []content.VersionedID
	for range 50 {
		question := f.asked(admin, nil)
		many = append(many, content.VersionedID{ID: question.ID, Version: 1})
	}
	drafted := f.saved(f.service.SaveDraft(f.ctx, admin, many[7].ID, 1, Draft{VoiceID: &voice, Visibility: ForAsker}))
	log := len(f.audited())

	refusal := func(name string, questions []content.VersionedID, reason string, want error) {
		t.Helper()
		err := f.service.Close(f.ctx, admin, questions, reason)
		if want == nil && refused(err) == nil || want != nil && !errors.Is(err, want) {
			t.Errorf("%s: %v", name, err)
		}
		if n := f.count(`SELECT count(*) FROM questions WHERE status = 'closed'`); n != 0 || len(f.audited()) != log {
			t.Errorf("%s closed %d", name, n)
		}
	}
	refusal("a changed one among them", many, "duplicate", content.ErrEditConflict)
	many[7].Version = drafted.Version
	refusal("one that is not there", append(slices.Clone(many[:49]), content.VersionedID{ID: uuid.NewString(), Version: 1}), "duplicate", content.ErrNotFound)
	refusal("one of them twice", append(slices.Clone(many[:49]), many[0]), "duplicate", content.ErrStateTransition)
	refusal("51", append(slices.Clone(many), many[0]), "duplicate", nil)
	refusal("none", nil, "duplicate", nil)
	refusal("without a reason", many, "", nil)
	refusal("another reason", many, "spam", nil)

	if err := f.service.Close(f.ctx, admin, many, "out_of_scope"); err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT count(*) FROM questions WHERE status = 'closed' AND close_reason = 'out_of_scope' AND finished_at = $1`, f.now); n != 50 {
		t.Errorf("%d are closed, want 50", n)
	}
	if n := f.count(`SELECT count(*) FROM answers`) + f.count(`SELECT count(*) FROM answer_deliveries`); n != 0 || !f.retired(voice) {
		t.Errorf("closing left %d drafts and sendings, and the recording of one", n)
	}
	if got := f.audited()[log:]; len(got) != 50 || got[0] != "QUESTION_CLOSED" {
		t.Errorf("the audit log has %d new lines", len(got))
	}

	one := f.open(admin, many[0].ID)
	opened := f.saved(f.service.Reopen(f.ctx, admin, one.ID, one.Version))
	if opened.Status != StatusReceived || opened.CloseReason != nil || f.count(`SELECT count(*) FROM questions WHERE finished_at IS NULL`) != 1 {
		t.Errorf("opened again: %+v", opened)
	}
	if _, err := f.service.Reopen(f.ctx, admin, one.ID, opened.Version); !errors.Is(err, content.ErrStateTransition) {
		t.Errorf("opened twice: %v", err)
	}
	f.exec(`UPDATE questions SET email = NULL, name = NULL, personal_deleted_at = now() WHERE id = $1::uuid`, many[1].ID)
	if _, err := f.service.Reopen(f.ctx, admin, many[1].ID, 2); !errors.Is(err, content.ErrStateTransition) {
		t.Errorf("one whose asker nobody can reach: %v", err)
	}
	answered := f.saved(f.service.Send(f.ctx, admin, opened.ID, opened.Version, written("[نص]")))
	if err := f.service.Close(f.ctx, admin, []content.VersionedID{{ID: answered.ID, Version: answered.Version}}, "unclear"); !errors.Is(err, content.ErrStateTransition) {
		t.Errorf("closing an answered one: %v", err)
	}
}

func TestTheCategoryOfAQuestion(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	f.exec(`INSERT INTO categories (name, slug) VALUES ('علم تجريبي', 'علم-تجريبي')`)
	var category string
	if err := f.pool.QueryRow(f.ctx, `SELECT id::text FROM categories`).Scan(&category); err != nil {
		t.Fatal(err)
	}
	question := f.asked(admin, nil)
	for _, unknown := range []string{"", "x", uuid.NewString()} {
		if _, err := f.service.SetCategory(f.ctx, admin, question.ID, 1, &unknown); !slices.Equal(refused(err), []string{"category_id UNKNOWN_REFERENCE"}) {
			t.Errorf("%q: %v", unknown, err)
		}
	}
	set := f.saved(f.service.SetCategory(f.ctx, admin, question.ID, 1, &category))
	if set.Category == nil || set.Category.Name != "علم تجريبي" || set.Version != 2 {
		t.Errorf("set: %+v", set.Category)
	}
	if again := f.saved(f.service.SetCategory(f.ctx, admin, question.ID, 2, &category)); again.Version != 2 {
		t.Error("the same علم is a change")
	}
	sent := f.saved(f.service.Send(f.ctx, admin, question.ID, 2, written("[نص]")))
	if none := f.saved(f.service.SetCategory(f.ctx, admin, question.ID, sent.Version, nil)); none.Category != nil {
		t.Errorf("taken away: %+v", none.Category)
	}
	if got := f.audited(); !slices.Equal(got, []string{"QUESTION_CATEGORY_CHANGED", "QUESTION_ANSWERED", "QUESTION_CATEGORY_CHANGED"}) {
		t.Errorf("the audit log has %v", got)
	}
}
