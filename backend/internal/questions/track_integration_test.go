//go:build integration

package questions

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const (
	answered      = `UPDATE questions SET status = 'answered', finished_at = '2026-12-25T12:00:00Z' WHERE code = $code`
	theQuestion   = `(SELECT id FROM questions WHERE code = $code)`
	voiceVersion  = "20000000-0000-4000-8000-000000000001"
	voiceFolder   = "voice/" + voiceVersion + "/0123456789abcdef01234567/"
	storeRecorded = `INSERT INTO media_asset_versions (id, logical_asset_id, kind, storage_object_key, storage_object_version, content_type, size_bytes, state, voice_folder, duration_sec)
		VALUES ('` + voiceVersion + `', '` + voiceVersion + `', 'VOICE', 'source/x', 'v1', 'audio/webm', 1000, 'READY', '` + voiceFolder + `', 108)`
)

// answer writes the row of an answer with these columns, sent when sent is true.
func answer(sent bool, columns, values string) string {
	if sent {
		columns, values = "sent_by, sent_at, "+columns, "'"+uuid.Nil.String()+"', '2026-12-25T12:00:00Z', "+values
	}
	return `INSERT INTO answers (question_id, drafted_by, ` + columns + `) SELECT id, id, ` + values + ` FROM questions WHERE code = $code`
}

// lessons stores a published lesson of a series and a published lecture.
func (f *fixture) lessons() (lesson, lecture string) {
	f.Helper()
	f.exec(`INSERT INTO categories (name, slug) VALUES ('علم تجريبي', 'علم-تجريبي')`)
	f.exec(`INSERT INTO item_types (name, slug) VALUES ('نوع تجريبي', 'type')`)
	f.exec(`INSERT INTO series (title, slug, category_id, state, published_at) SELECT 'سلسلة تجريبية', 'سلسلة-تجريبية', id, 'published', now() FROM categories`)
	f.exec(`INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, state, published_at)
		SELECT id, 4, 'درس تجريبي', '2026-12-01', 'youtube', 'AAAAAAAAAA1', 'published', now() FROM series`)
	f.exec(`INSERT INTO items (item_type_id, category_id, slug, title, recorded_at, video_source, youtube_video_id, state, published_at)
		SELECT t.id, c.id, 'محاضرة-تجريبية', 'محاضرة تجريبية', '2026-12-01', 'youtube', 'BBBBBBBBBB1', 'published', now() FROM item_types t, categories c WHERE t.slug = 'type'`)
	if err := f.pool.QueryRow(f.ctx, `SELECT (SELECT id::text FROM items WHERE number = 4), (SELECT id::text FROM items WHERE number IS NULL)`).Scan(&lesson, &lecture); err != nil {
		f.Fatal(err)
	}
	return lesson, lecture
}

// tracked is the page of a link, as JSON without the parts that every question has.
func (f *fixture) tracked(receipt Receipt) string {
	f.Helper()
	question, err := f.service.Track(f.ctx, receipt.Track)
	if err != nil {
		f.Fatalf("opening the link: %v", err)
	}
	encoded, err := json.Marshal(question)
	if err != nil {
		f.Fatal(err)
	}
	text := string(encoded)
	for _, personal := range []string{"asker@", "example.com", "سائل تجريبي", "991234567"} {
		if strings.Contains(text, personal) {
			f.Errorf("the page has %q: %s", personal, text)
		}
	}
	always := `{"code":"` + receipt.Code + `","status":"`
	if !strings.HasPrefix(text, always) {
		f.Errorf("the page begins otherwise: %s", text)
	}
	return strings.TrimPrefix(text, always)
}

// US2: what the asker sees in every state (FR-010).
func TestTheTrackingPageInEachState(t *testing.T) {
	f := newFixture(t)
	lesson, lecture := f.lessons()
	f.exec(`INSERT INTO categories (name, slug) VALUES ('علم مجهّز', 'علم-مجهز')`)
	email := func() Receipt {
		input := from(uuid.NewString()[:8] + "asker@example.com")
		input.Name = text("سائل تجريبي")
		return f.ask(input)
	}
	const begin = `","received_at":"2026-12-25T10:00:00Z","question":"` + testBody + `","category":null,"channel":"email","telegram":null,`

	for _, step := range []struct {
		name    string
		changes []string
		want    string
	}{
		{"received", nil, `received` + begin + `"close_reason":null,"answer":null,"delivery":null}`},
		{"a draft is no answer", []string{`UPDATE questions SET status = 'in_progress' WHERE code = $code`, answer(false, "body", "'[مسودة]'")},
			`in_progress` + begin + `"close_reason":null,"answer":null,"delivery":null}`},
		{"closed", []string{`UPDATE questions SET status = 'closed', finished_at = now(), close_reason = 'unclear' WHERE code = $code`},
			`closed` + begin + `"close_reason":"unclear","answer":null,"delivery":null}`},
		{"answered with all three", []string{answered, storeRecorded, answer(true, "body, voice_version_id, item_id, item_at_sec", "'[نص رد الشيخ]', '"+voiceVersion+"', '"+lesson+"', 760")},
			`answered` + begin + `"close_reason":null,"answer":{"answered_at":"2026-12-25T12:00:00Z","edited_at":null,"text":"[نص رد الشيخ]","voice":{"duration_sec":108},` +
				`"lesson":{"title":"درس تجريبي","series":{"title":"سلسلة تجريبية","slug":"سلسلة-تجريبية"},"number":4,"slug":null,"at_sec":760},"lesson_gone":false},"delivery":null}`},
		{"a lecture only, changed later", []string{answered, answer(true, "item_id, edited_at, revision", "'"+lecture+"', '2026-12-26T12:00:00Z', 2")},
			`answered` + begin + `"close_reason":null,"answer":{"answered_at":"2026-12-25T12:00:00Z","edited_at":"2026-12-26T12:00:00Z","text":null,"voice":null,` +
				`"lesson":{"title":"محاضرة تجريبية","series":null,"number":null,"slug":"محاضرة-تجريبية","at_sec":null},"lesson_gone":false},"delivery":null}`},
		{"a lesson that was deleted for good", []string{answered, answer(true, "item_id", "NULL")},
			`answered` + begin + `"close_reason":null,"answer":{"answered_at":"2026-12-25T12:00:00Z","edited_at":null,"text":null,"voice":null,"lesson":null,"lesson_gone":true},"delivery":null}`},
		{"the same with a text and a minute", []string{answered, answer(true, "body, item_at_sec", "'[نص]', 60")},
			`answered` + begin + `"close_reason":null,"answer":{"answered_at":"2026-12-25T12:00:00Z","edited_at":null,"text":"[نص]","voice":null,"lesson":null,"lesson_gone":true},"delivery":null}`},
		{"a text and never a lesson", []string{answered, answer(true, "body", "'[نص]'"),
			`INSERT INTO answer_deliveries (question_id, revision, channel, status, reason, created_at) VALUES (` + theQuestion + `, 1, 'telegram', 'failed', 'chat_gone', now() - interval '1 hour')`,
			`INSERT INTO answer_deliveries (question_id, revision, channel, status, sent_at, created_at) VALUES (` + theQuestion + `, 1, 'email', 'sent', now(), now() - interval '1 minute')`,
			`INSERT INTO answer_deliveries (question_id, revision, channel, status) VALUES (` + theQuestion + `, 1, 'telegram', 'cancelled')`},
			`answered` + begin + `"close_reason":null,"answer":{"answered_at":"2026-12-25T12:00:00Z","edited_at":null,"text":"[نص]","voice":null,"lesson":null,"lesson_gone":false},"delivery":{"channel":"email","state":"sent"}}`},
		{"a delivery on its way", []string{answered, answer(true, "body", "'[نص]'"),
			`INSERT INTO answer_deliveries (question_id, revision, channel, status, claim, claimed_until) VALUES (` + theQuestion + `, 1, 'email', 'sending', gen_random_uuid(), now())`},
			`answered` + begin + `"close_reason":null,"answer":{"answered_at":"2026-12-25T12:00:00Z","edited_at":null,"text":"[نص]","voice":null,"lesson":null,"lesson_gone":false},"delivery":{"channel":"email","state":"waiting"}}`},
		{"a delivery that failed", []string{answered, answer(true, "body", "'[نص]'"),
			`INSERT INTO answer_deliveries (question_id, revision, channel, status, reason) VALUES (` + theQuestion + `, 1, 'email', 'failed', 'email_refused')`},
			`answered` + begin + `"close_reason":null,"answer":{"answered_at":"2026-12-25T12:00:00Z","edited_at":null,"text":"[نص]","voice":null,"lesson":null,"lesson_gone":false},"delivery":{"channel":"email","state":"failed"}}`},
		// A name that visitors cannot see yet is not told here either.
		{"in a علم that is only prepared", []string{`UPDATE questions SET category_id = (SELECT id FROM categories WHERE slug = 'علم-مجهز') WHERE code = $code`},
			`received` + begin + `"close_reason":null,"answer":null,"delivery":null}`},
		{"in a علم of the site", []string{`UPDATE questions SET category_id = (SELECT id FROM categories WHERE slug = 'علم-تجريبي') WHERE code = $code`},
			strings.Replace(`received`+begin+`"close_reason":null,"answer":null,"delivery":null}`, `"category":null`, `"category":{"name":"علم تجريبي","slug":"علم-تجريبي"}`, 1)},
		// After 180 days the details of the asker are gone and the page is still there.
		{"without its details", []string{answered, answer(true, "body", "'[نص]'"), `UPDATE questions SET email = NULL, name = NULL, personal_deleted_at = now() WHERE code = $code`},
			`answered` + begin + `"close_reason":null,"answer":{"answered_at":"2026-12-25T12:00:00Z","edited_at":null,"text":"[نص]","voice":null,"lesson":null,"lesson_gone":false},"delivery":null}`},
	} {
		f.exec("DELETE FROM question_counters")
		receipt := email()
		f.change(receipt.Code, step.changes...)
		if got := f.tracked(receipt); got != step.want {
			t.Errorf("%s:\n got %s\nwant %s", step.name, got, step.want)
		}
	}
}

// FR-010: a linked lesson is what a visitor could open, at this moment.
func TestALinkedLessonThatIsHidden(t *testing.T) {
	f := newFixture(t)
	lesson, lecture := f.lessons()
	for _, item := range []string{lesson, lecture} {
		f.exec("DELETE FROM question_counters")
		receipt := f.ask(from("asker@example.com"))
		f.change(receipt.Code, answered, answer(true, "item_id, item_at_sec", "'"+item+"', 60"))
		for _, change := range []struct {
			sql  string
			gone bool
		}{
			{`UPDATE items SET state = 'hidden', hidden_reason = 'manual' WHERE id = $1`, true},
			{`UPDATE items SET state = 'published', hidden_reason = NULL WHERE id = $1`, false},
			{`UPDATE items SET state = 'draft', published_at = NULL WHERE id = $1`, true},
			{`UPDATE items SET state = 'published', published_at = now() WHERE id = $1`, false},
			{`UPDATE items SET deleted_at = now(), deleted_by = id WHERE id = $1`, true},
		} {
			f.change(receipt.Code, strings.ReplaceAll(change.sql, "$1", "'"+item+"'"))
			got := f.tracked(receipt)
			if gone := strings.Contains(got, `"lesson":null,"lesson_gone":true`); gone != change.gone || gone == strings.Contains(got, "تجريبية") {
				t.Errorf("after %s: %s", change.sql, got)
			}
		}
	}
	f.exec(`UPDATE items SET deleted_at = NULL, deleted_by = NULL`)
	receipt := f.ask(from("other@example.com"))
	f.change(receipt.Code, answered, answer(true, "item_id", "'"+lesson+"'"))
	f.exec(`UPDATE series SET state = 'draft', published_at = NULL`)
	if got := f.tracked(receipt); !strings.Contains(got, `"lesson":null,"lesson_gone":true`) {
		t.Errorf("a lesson of a series that is a draft again: %s", got)
	}
}

// D6: the link of the bot is there only while pressing Start would connect.
func TestTheLinkOfTheBot(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username": "alshimy_example_bot"}')`)
	input := from("asker@example.com")
	input.Channel = ByTelegram
	receipt := f.ask(input)
	var id uuid.UUID
	if err := f.pool.QueryRow(f.ctx, `SELECT id FROM questions WHERE code = $1`, receipt.Code).Scan(&id); err != nil {
		t.Fatal(err)
	}
	says := func(when, want string) {
		t.Helper()
		if got := f.tracked(receipt); !strings.Contains(got, `"channel":"telegram","telegram":`+want+`,"close_reason"`) {
			t.Errorf("%s: %s, want %s", when, got, want)
		}
	}
	open := `{"linked":false,"url":"https://t.me/alshimy_example_bot?start=` + f.links.Start(id) + `"}`
	says("before Start", open)
	f.set("answers_by_telegram = false")
	says("the way is closed", "null")
	f.set("answers_by_telegram = true")
	f.exec(`DELETE FROM service_checks`)
	says("without a bot", "null")
	f.exec(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', false, '{"username": "alshimy_example_bot"}')`)
	says("a bot that did not answer the last time", open)

	f.exec(`UPDATE questions SET start_hash = $1`, Digest("another key"))
	says("after a change of the key", `{"linked":false,"url":null}`)
	f.exec(`UPDATE questions SET start_hash = $1, telegram_chat_id = 991234567, telegram_linked_at = now()`, Digest(f.links.Start(id)))
	says("after Start", `{"linked":true,"url":null}`)
	f.change(receipt.Code, answered, answer(true, "body", "'[نص]'"),
		`UPDATE questions SET email = NULL, telegram_chat_id = NULL, telegram_linked_at = NULL, start_hash = NULL, personal_deleted_at = now() WHERE code = $code`)
	says("without the details", `{"linked":false,"url":null}`)
}

// FR-008, FR-010: whatever is no link of a question that is there, is the same.
func TestALinkThatOpensNothing(t *testing.T) {
	f := newFixture(t)
	receipt := f.ask(from("asker@example.com"))
	f.change(receipt.Code, storeRecorded, answered, answer(true, "voice_version_id", "'"+voiceVersion+"'"))
	f.stored[voiceFolder+"answer.mp3"] = "sound"
	f.tracked(receipt)

	var stored []byte
	var start string
	if err := f.pool.QueryRow(f.ctx, `SELECT track_hash, id::text FROM questions`).Scan(&stored, &start); err != nil {
		t.Fatal(err)
	}
	opens := func(name, token string) {
		t.Helper()
		if _, err := f.service.Track(f.ctx, token); !errors.Is(err, ErrNoQuestion) || err.Error() != ErrNoQuestion.Error() {
			t.Errorf("%s: %v", name, err)
		}
		if file, _, err := f.service.Recording(f.ctx, token); file != nil || !errors.Is(err, ErrNoQuestion) {
			t.Errorf("the recording with %s: %v", name, err)
		}
	}
	opens("nothing", "")
	opens("a made up token", strings.Repeat("A", 43))
	opens("a cut token", receipt.Track[:42])
	opens("a longer token", receipt.Track+"A")
	opens("the code", receipt.Code)
	opens("the id", start)
	opens("the stored hash", string(stored))
	opens("the word of the bot", f.links.Start(uuid.MustParse(start)))
	opens("another letter case", swapCase(receipt.Track))
	f.exec("DELETE FROM questions")
	opens("the link of a deleted question", receipt.Track)
}

func swapCase(token string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r - 'a' + 'A'
		}
		if r >= 'A' && r <= 'Z' {
			return r - 'A' + 'a'
		}
		return r
	}, token)
}

// FR-021: a recording is heard with the link of its question, and as soon as the
// answer is sent.
func TestTheRecordingOfALink(t *testing.T) {
	f := newFixture(t)
	receipt := f.ask(from("asker@example.com"))
	other := f.ask(from("other@example.com"))
	f.stored[voiceFolder+"answer.mp3"] = "the recorded answer"
	nothing := func(when string, receipt Receipt) {
		t.Helper()
		if file, _, err := f.service.Recording(f.ctx, receipt.Track); file != nil || !errors.Is(err, ErrNoQuestion) {
			t.Errorf("%s: %v", when, err)
		}
	}
	nothing("without an answer", receipt)
	f.change(receipt.Code, storeRecorded, answer(false, "voice_version_id", "'"+voiceVersion+"'"), `UPDATE questions SET status = 'in_progress' WHERE code = $code`)
	nothing("a draft", receipt)
	f.change(receipt.Code, answered, `UPDATE answers SET sent_by = question_id, sent_at = now()`)
	file, size, err := f.service.Recording(f.ctx, receipt.Track)
	if err != nil {
		t.Fatal(err)
	}
	heard, err := io.ReadAll(file)
	if err != nil || string(heard) != "the recorded answer" || size != int64(len(heard)) {
		t.Errorf("heard %q of %d: %v", heard, size, err)
	}
	f.change(other.Code, answered, answer(true, "body", "'[نص]'"))
	nothing("an answer without a recording", other)

	// An error does not say where the file lies.
	delete(f.stored, voiceFolder+"answer.mp3")
	if _, _, err := f.service.Recording(f.ctx, receipt.Track); err == nil || errors.Is(err, ErrNoQuestion) || strings.Contains(err.Error(), voiceVersion) {
		t.Errorf("a file that is not there: %v", err)
	}
}
