//go:build integration

package questions

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/media/mediatest"
)

const (
	day     = 24 * time.Hour
	aBot    = `INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username": "alshimy_example_bot"}') ON CONFLICT DO NOTHING`
	aChat   = `UPDATE questions SET telegram_chat_id = 991234567, telegram_linked_at = now() WHERE channel = 'telegram' AND telegram_chat_id IS NULL`
	details = `email IS NOT NULL OR name IS NOT NULL OR telegram_chat_id IS NOT NULL OR telegram_linked_at IS NOT NULL OR start_hash IS NOT NULL`
)

func byTelegram(input *Submission) { input.Channel = ByTelegram }

func (f *fixture) purge(later time.Duration) {
	f.Helper()
	if err := Purge(f.ctx, f.pool, f.now.Add(later)); err != nil {
		f.Fatal(err)
	}
}

// kept is everything of a question except the details of who asked it.
func (f *fixture) kept(id string) string {
	f.Helper()
	var all string
	if err := f.pool.QueryRow(f.ctx, `
		SELECT (to_jsonb(q) - '{email,name,telegram_chat_id,telegram_linked_at,start_hash,personal_deleted_at}'::text[])::text
		    || COALESCE((SELECT to_jsonb(a)::text FROM answers a WHERE a.question_id = q.id), '')
		    || (SELECT count(*) FROM media_assets WHERE owner_id = q.id AND retired_at IS NULL)
		  FROM questions q WHERE q.id = $1::uuid`, id).Scan(&all); err != nil {
		f.Fatal(err)
	}
	return all
}

// FR-037, SC-009, BR-D1: 180 days after a question was answered or closed nobody can
// see who asked it. The question, its answer and the private link stay.
func TestTheDetailsOfAnAskerGoAfter180Days(t *testing.T) {
	f := newFixture(t)
	f.exec(aBot)
	admin := f.admin("مشرف تجريبي")
	links := map[string]string{}
	note := func(name string, question Question) Question {
		links[question.ID] = name
		return question
	}
	forgotten := []Question{
		note("answered by email", f.answered(admin, f.spokenForAll(), nil)),
		note("answered on Telegram", f.answered(admin, written("[نص رد الشيخ]"), byTelegram)),
		note("published", f.makePublic(admin, f.answered(admin, forAll("[نص رد الشيخ]"), nil), worded("سؤال عن الصلاة"))),
		note("closed", f.asked(admin, byTelegram)),
	}
	f.exec(aChat)
	if err := f.service.Close(f.ctx, admin, []content.VersionedID{{ID: forgotten[3].ID, Version: 1}}, "duplicate"); err != nil {
		t.Fatal(err)
	}
	reopened := note("opened again", f.asked(admin, nil))
	closedLater := note("closed for a second time", f.asked(admin, nil))
	for _, one := range []Question{reopened, closedLater} {
		if err := f.service.Close(f.ctx, admin, []content.VersionedID{{ID: one.ID, Version: 1}}, "unclear"); err != nil {
			t.Fatal(err)
		}
	}
	note("never answered", f.asked(admin, nil))
	drafted := note("only drafted", f.asked(admin, nil))
	f.saved(f.service.SaveDraft(f.ctx, admin, drafted.ID, 1, written("[نص رد الشيخ]")))
	began := f.now
	f.now = began.Add(100 * day)
	f.saved(f.service.Reopen(f.ctx, admin, reopened.ID, 2))
	f.saved(f.service.Reopen(f.ctx, admin, closedLater.ID, 2))
	if err := f.service.Close(f.ctx, admin, []content.VersionedID{{ID: closedLater.ID, Version: 3}}, "unclear"); err != nil {
		t.Fatal(err)
	}
	f.now = began

	before := map[string]string{}
	for id := range links {
		before[id] = f.kept(id)
	}
	tracked := func(id string) string {
		t.Helper()
		var hash []byte
		if err := f.pool.QueryRow(f.ctx, `SELECT track_hash FROM questions WHERE id = $1::uuid`, id).Scan(&hash); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%x", hash)
	}
	hash := tracked(forgotten[0].ID)

	f.purge(179 * day)
	if n := f.count(`SELECT count(*) FROM questions WHERE personal_deleted_at IS NOT NULL OR email IS NULL`); n != 0 {
		t.Errorf("%d askers were forgotten after 179 days", n)
	}
	f.purge(181 * day)
	for id, name := range links {
		if now := f.kept(id); now != before[id] {
			t.Errorf("%s: more than the asker changed\n%s\n%s", name, before[id], now)
		}
	}
	for _, one := range forgotten {
		name := links[one.ID]
		if n := f.count(`SELECT count(*) FROM questions WHERE id = $1::uuid AND (`+details+`)`, one.ID); n != 0 {
			t.Errorf("%s: a detail of the asker is left", name)
		}
		if n := f.count(`SELECT count(*) FROM questions WHERE id = $1::uuid AND personal_deleted_at = $2`, one.ID, f.now.Add(181*day)); n != 1 {
			t.Errorf("%s: nothing says when the details went", name)
		}
		if n := f.count(`SELECT count(*) FROM answer_deliveries WHERE question_id = $1::uuid AND status <> 'cancelled'`, one.ID); n != 0 {
			t.Errorf("%s: %d sendings go on", name, n)
		}
		seen := f.open(admin, one.ID)
		if !seen.PersonalDeleted || seen.Name != nil {
			t.Errorf("%s: the panel shows %+v", name, seen)
		}
		if one.Status == StatusAnswered {
			if _, err := f.service.SendAgain(f.ctx, admin, one.ID, seen.Version); !errors.Is(err, content.ErrStateTransition) {
				t.Errorf("%s, sent again: %v", name, err)
			}
		}
	}
	if tracked(forgotten[0].ID) != hash {
		t.Error("the private link opens nothing any more")
	}
	if n := f.count(`SELECT count(*) FROM questions WHERE personal_deleted_at IS NULL AND email IS NOT NULL AND name IS NOT NULL`); n != 4 {
		t.Errorf("%d askers are still known, want 4: opened again, closed for a second time, never answered, only drafted", n)
	}

	f.purge(281 * day)
	if n := f.count(`SELECT count(*) FROM questions WHERE id = $1::uuid AND personal_deleted_at IS NOT NULL`, closedLater.ID); n != 1 {
		t.Error("the 180 days of a question that was closed again did not begin anew")
	}
	f.purge(3650 * day)
	if n := f.count(`SELECT count(*) FROM questions WHERE email IS NOT NULL AND status IN ('received', 'in_progress')`); n != 3 {
		t.Errorf("%d waiting questions have an asker, want 3", n)
	}
}

// The link shows the same page as before.
func TestTheLinkOutlivesTheDetails(t *testing.T) {
	f := newFixture(t)
	f.exec(aBot)
	admin := f.admin("مشرف تجريبي")
	input := from("asker@example.com")
	byTelegram(&input)
	receipt := f.ask(input)
	f.exec(aChat)
	var id string
	if err := f.pool.QueryRow(f.ctx, `SELECT id::text FROM questions`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	f.saved(f.service.Send(f.ctx, admin, id, 1, written("[نص رد الشيخ]")))
	f.exec(`UPDATE answer_deliveries SET status = 'sent', sent_at = now()`)
	before := f.tracked(receipt)
	f.purge(181 * day)
	if after := f.tracked(receipt); !strings.Contains(after, "[نص رد الشيخ]") || !strings.Contains(before, "[نص رد الشيخ]") {
		t.Errorf("before %s\nafter %s", before, after)
	}
}

// More than one round, and an admin who holds a question does not hold up the rest.
func TestManyAreForgottenAtOnce(t *testing.T) {
	f := newFixture(t)
	f.replica(`INSERT INTO questions (request_id, code, track_hash, email, body, channel, status, close_reason, finished_at)
		SELECT gen_random_uuid(), 'Q-' || translate(lpad(n::text, 5, '0'), '01', 'AB'), sha256(n::text::bytea), 'asker@example.com', 'سؤال تجريبي عن الصلاة', 'email', 'closed', 'duplicate',
		       '` + f.now.Format(time.RFC3339) + `' FROM generate_series(1, 1201) n`)
	holding, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holding.Rollback(f.ctx) }()
	if _, err := holding.Exec(f.ctx, `SELECT 1 FROM questions WHERE track_hash = sha256('7') FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	f.purge(181 * day)
	if n := f.count(`SELECT count(*) FROM questions WHERE email IS NOT NULL`); n != 1 {
		t.Errorf("%d askers are left, want the one that somebody holds", n)
	}
	if err := holding.Rollback(f.ctx); err != nil {
		t.Fatal(err)
	}
	f.purge(181*day + time.Hour)
	if n := f.count(`SELECT count(*) FROM questions WHERE email IS NOT NULL`); n != 0 {
		t.Errorf("%d askers are left an hour later", n)
	}
}

// FR-038: a question goes with everything in it, in every state, and at once.
func TestDeletingAQuestion(t *testing.T) {
	f := newFixture(t)
	f.exec(aBot)
	admin := f.admin("مشرف تجريبي")
	files := mediatest.New()
	recorded := func(visibility string) Draft {
		id := f.recording()
		f.replica(`UPDATE media_asset_versions SET storage_object_version = '` + files.PutPrivate("source/"+id, []byte("as it came")) + `' WHERE id = '` + id + `'`)
		for _, name := range []string{"answer.mp3", "answer.ogg"} {
			files.PutPrivate("voice/"+id+"/0123456789abcdef01234567/"+name, []byte(name))
		}
		f.stored["voice/"+id+"/0123456789abcdef01234567/answer.mp3"] = "[تسجيل الرد]"
		return Draft{VoiceID: &id, Visibility: visibility}
	}
	untouched := f.answered(admin, recorded(ForAsker), nil)
	kept := f.frozen(untouched.ID)

	states := map[string]func() Question{
		"received": func() Question { return f.asked(admin, nil) },
		"a draft, after another recording": func() Question {
			question := f.asked(admin, byTelegram)
			question = f.saved(f.service.SaveDraft(f.ctx, admin, question.ID, question.Version, recorded(ForAsker)))
			f.now = f.now.Add(time.Minute)
			return f.saved(f.service.SaveDraft(f.ctx, admin, question.ID, question.Version, recorded(ForAsker)))
		},
		"closed": func() Question {
			question := f.asked(admin, nil)
			if err := f.service.Close(f.ctx, admin, []content.VersionedID{{ID: question.ID, Version: 1}}, "unclear"); err != nil {
				t.Fatal(err)
			}
			return f.open(admin, question.ID)
		},
		"answered, on its way": func() Question { return f.answered(admin, recorded(ForAsker), nil) },
		"answered, connected": func() Question {
			question := f.asked(admin, byTelegram)
			f.exec(aChat)
			return f.saved(f.service.Send(f.ctx, admin, question.ID, 1, written("[نص رد الشيخ]")))
		},
		"published": func() Question {
			question := f.makePublic(admin, f.answered(admin, recorded(Publishable), nil), worded("سؤال عن الصلاة"))
			return f.saved(f.service.Feature(f.ctx, admin, question.ID, question.Version, true))
		},
		"forgotten": func() Question {
			question := f.answered(admin, recorded(ForAsker), nil)
			f.exec(`UPDATE questions SET email = NULL, name = NULL, personal_deleted_at = now() WHERE id = $1::uuid`, question.ID)
			return f.open(admin, question.ID)
		},
	}
	for name, make := range states {
		question := make()
		var hash []byte
		if err := f.pool.QueryRow(f.ctx, `SELECT track_hash FROM questions WHERE id = $1::uuid`, question.ID).Scan(&hash); err != nil {
			t.Fatal(err)
		}
		counters, before := f.count(`SELECT COALESCE(sum(used), 0) FROM question_counters`), len(f.audited())
		if err := f.service.Delete(f.ctx, admin, question.ID, question.Version-1); !errors.Is(err, content.ErrEditConflict) {
			t.Errorf("%s, an old page of it: %v", name, err)
		}
		if err := f.service.Delete(f.ctx, admin, question.ID, question.Version); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if n := f.count(`SELECT (SELECT count(*) FROM questions WHERE id = $1::uuid) + (SELECT count(*) FROM answers WHERE question_id = $1::uuid)
			+ (SELECT count(*) FROM answer_deliveries WHERE question_id = $1::uuid) + (SELECT count(*) FROM questions WHERE track_hash = $2)`, question.ID, hash); n != 0 {
			t.Errorf("%s: %d rows are left", name, n)
		}
		if err := f.service.Delete(f.ctx, admin, question.ID, question.Version); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("%s, a second press: %v", name, err)
		}
		if _, err := f.service.Get(f.ctx, admin.AccountID, question.ID); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("%s: the panel opens it: %v", name, err)
		}
		if f.count(`SELECT COALESCE(sum(used), 0) FROM question_counters`) != counters {
			t.Errorf("%s: the asker may ask once more today", name)
		}
		if got := f.audited()[before:]; len(got) != 1 || got[0] != "QUESTION_DELETED" {
			t.Errorf("%s: the audit log has %v", name, got)
		}
		if n := f.count(`SELECT count(*) FROM audit_events WHERE action = 'QUESTION_DELETED' AND metadata = jsonb_build_object('code', $1::text)`, question.Code); n != 1 {
			t.Errorf("%s: the audit log does not name the code alone", name)
		}
		if f.seen() != 0 {
			t.Errorf("%s: visitors still read it", name)
		}
	}

	if got := f.copies(); got != "0 kept, 1 released, 1 files" {
		t.Errorf("the public recording: %s", got)
	}
	if err := f.sweep(f.stored, time.Minute); err != nil || f.copies() != "0 kept, 0 released, 0 files" {
		t.Errorf("a minute later: %s, %v", f.copies(), err)
	}
	// All recordings that ever belonged to one of them, also the replaced one.
	if done, err := media.DeleteRetiredFiles(f.ctx, f.pool, files, f.now.Add(time.Hour)); err != nil || done != 5 {
		t.Errorf("%d recordings were deleted by the next run, want 5: %v", done, err)
	}
	if left := files.PrivateFiles(); len(left) != 3 {
		t.Errorf("what is left in the storage: %q", left)
	}
	if f.frozen(untouched.ID) != kept {
		t.Error("another question changed")
	}
}

// Deleting while an answer goes out: the call ends, and nothing is stored of it.
func TestDeletingAnAnswerThatIsGoingOut(t *testing.T) {
	f := newFixture(t)
	r := newResend(f)
	admin := f.admin("مشرف تجريبي")
	question := r.onItsWay(admin, "[نص رد الشيخ]")
	r.during = func() {
		r.during = nil
		if err := f.service.Delete(f.ctx, admin, question.ID, question.Version); err != nil {
			t.Error(err)
		}
	}
	if n := r.deliver(); n != 1 || len(r.arrived) != 1 {
		t.Errorf("%d sendings, %d emails", n, len(r.arrived))
	}
	if n := f.count(`SELECT count(*) FROM questions`) + f.count(`SELECT count(*) FROM answer_deliveries`); n != 0 {
		t.Errorf("%d rows are left", n)
	}
}

// The worker hands an answer that Telegram refused to the email, and for that it
// needs the question. Whoever changes, deletes or forgets the question in this
// moment waits for the sending, and neither waits for the other.
func TestAChangeInTheMomentOfAnotherWay(t *testing.T) {
	for name, press := range map[string]func(f *fixture, admin content.Actor, question Question) error{
		"changing": func(f *fixture, admin content.Actor, question Question) error {
			_, err := f.service.Change(f.ctx, admin, question.ID, question.Version, written("[النص الجديد]"), false)
			return err
		},
		"deleting": func(f *fixture, admin content.Actor, question Question) error {
			return f.service.Delete(f.ctx, admin, question.ID, question.Version)
		},
		"forgetting": func(f *fixture, _ content.Actor, _ Question) error {
			return Purge(f.ctx, f.pool, f.now.Add(181*day))
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.exec(aBot)
			admin := f.admin("مشرف تجريبي")
			question := f.asked(admin, byTelegram)
			f.exec(aChat)
			question = f.saved(f.service.Send(f.ctx, admin, question.ID, 1, written("[نص رد الشيخ]")))

			var pressed chan error
			if err := pgx.BeginFunc(f.ctx, f.pool, func(tx pgx.Tx) error {
				if _, err := tx.Exec(f.ctx, `UPDATE answer_deliveries SET status = 'failed', reason = 'chat_gone'`); err != nil {
					return err
				}
				pressed = make(chan error, 1)
				go func() { pressed <- press(f, admin, question) }()
				f.waiting(1)
				_, err := tx.Exec(f.ctx, `INSERT INTO answer_deliveries (question_id, revision, channel) VALUES ($1::uuid, 1, 'email')`, question.ID)
				return err
			}); err != nil {
				t.Errorf("the worker: %v", err)
			}
			if err := <-pressed; err != nil {
				t.Errorf("the admin: %v", err)
			}
			if n := f.count(`SELECT count(*) FROM answer_deliveries WHERE revision = 1 AND status IN ('waiting', 'sending')`); n != 0 {
				t.Error("the old answer is still on its way")
			}
		})
	}
}

// waiting returns when so many transactions wait for a lock of another one.
func (f *fixture) waiting(want int) {
	f.Helper()
	for range 200 {
		if f.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = $1 AND wait_event_type = 'Lock'`, dbName) >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.Fatal("nobody waits")
}

// A day's counts are for that day and for the one that has just ended somewhere
// else (research R10). The day is Cairo's, not the server's.
func TestThePurgeTakesTheCountsOfEarlierDays(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct {
		now, left string
	}{
		{"2026-12-25T21:59:00Z", "2026-12-24 2026-12-25"},
		{"2026-12-25T22:01:00Z", "2026-12-25"},
		// Cairo is three hours ahead in summer.
		{"2027-07-01T20:59:00Z", "2027-06-30"},
		{"2027-07-01T21:01:00Z", ""},
	} {
		f.exec(`DELETE FROM question_counters`)
		f.exec(`INSERT INTO question_counters (day, kind, key, used)
			SELECT day, kind, sha256((day || kind)::bytea), 1 FROM unnest('{2026-12-01,2026-12-23,2026-12-24,2026-12-25,2027-06-29,2027-06-30}'::date[]) day,
			       unnest('{email,network}'::text[]) kind WHERE day <= $1::timestamptz AND day > $1::timestamptz - interval '40 days'`, tc.now)
		now, err := time.Parse(time.RFC3339, tc.now)
		if err != nil {
			t.Fatal(err)
		}
		if err := Purge(f.ctx, f.pool, now); err != nil {
			t.Fatal(err)
		}
		var left string
		if err := f.pool.QueryRow(f.ctx, `SELECT COALESCE(string_agg(DISTINCT day::text, ' ' ORDER BY day::text), '') FROM question_counters`).Scan(&left); err != nil {
			t.Fatal(err)
		}
		if left != tc.left {
			t.Errorf("at %s the counts of %q are left, want %q", tc.now, left, tc.left)
		}
	}
}
