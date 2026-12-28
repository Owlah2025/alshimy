//go:build integration

package questions

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// admin stores an admin with this name.
func (f *fixture) admin(name string) content.Actor {
	f.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx, `
		INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ($1, $1, 'ADMIN', 'ACTIVE', $2, now()) RETURNING id::text`, uuid.NewString()+"@example.com", name).Scan(&id); err != nil {
		f.Fatal(err)
	}
	return content.Actor{AccountID: id, CorrelationID: "test"}
}

// recording stores a prepared recording that nobody has taken yet.
func (f *fixture) recording() string {
	f.Helper()
	id := uuid.NewString()
	f.replica(`INSERT INTO media_assets (id, kind, owner_account_id, created_at) VALUES ('`+id+`', 'VOICE', '`+id+`', '`+f.now.Format(time.RFC3339)+`')`,
		`INSERT INTO media_asset_versions (id, logical_asset_id, kind, storage_object_key, storage_object_version, content_type, size_bytes, state, voice_folder, duration_sec)
			VALUES ('`+id+`', '`+id+`', 'VOICE', 'source/`+id+`', 'v1', 'audio/webm', 1000, 'READY', 'voice/`+id+`/0123456789abcdef01234567/', 108)`)
	return id
}

// replica runs statements about no question in particular.
func (f *fixture) replica(statements ...string) {
	f.Helper()
	f.change("none", statements...)
}

// asked stores a question of its own address and gives it as the panel sees it.
func (f *fixture) asked(viewer content.Actor, change func(*Submission)) Question {
	f.Helper()
	input := from(uuid.NewString()[:8] + "asker@example.com")
	input.Name = text("سائل تجريبي")
	if change != nil {
		change(&input)
	}
	f.exec("DELETE FROM question_counters")
	receipt := f.ask(input)
	var id string
	if err := f.pool.QueryRow(f.ctx, `SELECT id::text FROM questions WHERE code = $1`, receipt.Code).Scan(&id); err != nil {
		f.Fatal(err)
	}
	return f.open(viewer, id)
}

func (f *fixture) open(viewer content.Actor, id string) Question {
	f.Helper()
	question, err := f.service.Get(f.ctx, viewer.AccountID, id)
	if err != nil {
		f.Fatalf("opening a question: %v", err)
	}
	f.withoutAsker(question)
	return question
}

// withoutAsker fails when an answer of the panel has a mark of the asker's address.
func (f *fixture) withoutAsker(value any) {
	f.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		f.Fatal(err)
	}
	for _, mark := range []string{"asker@", "example.com", "991234567", "email\":\""} {
		if strings.Contains(string(encoded), mark) {
			f.Errorf("the panel shows %q: %s", mark, encoded)
		}
	}
}

func written(text string) Draft { return Draft{Text: text, Visibility: ForAsker} }

func (f *fixture) saved(question Question, err error) Question {
	f.Helper()
	if err != nil {
		f.Fatalf("refused: %v", err)
	}
	f.withoutAsker(question)
	return question
}

func (f *fixture) list(viewer content.Actor, tab Tab, category string, page int) Inbox {
	f.Helper()
	inbox, err := f.service.List(f.ctx, viewer.AccountID, tab, category, page)
	if err != nil {
		f.Fatalf("listing %s: %v", tab, err)
	}
	f.withoutAsker(inbox)
	return inbox
}

func codes(inbox Inbox) []string {
	list := make([]string, len(inbox.Data))
	for i, row := range inbox.Data {
		list[i] = row.Code
	}
	return list
}

// FR-011: the tabs, their numbers and their order.
func TestTheTabsOfTheInbox(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	f.exec(`INSERT INTO categories (name, slug) VALUES ('علم تجريبي', 'علم-تجريبي')`)
	var category string
	if err := f.pool.QueryRow(f.ctx, `SELECT id::text FROM categories`).Scan(&category); err != nil {
		t.Fatal(err)
	}
	at := func(hour int) { f.now = time.Date(2026, 12, 25, hour, 0, 0, 0, time.UTC) }

	at(8)
	first := f.asked(admin, func(s *Submission) { s.CategoryID = &category })
	at(9)
	second := f.asked(admin, nil)
	made := map[string]Question{}
	for i, name := range []string{"draft", "private", "publishable", "published", "closed"} {
		at(10 + i)
		made[name] = f.asked(admin, nil)
	}
	at(15)
	f.saved(f.service.SaveDraft(f.ctx, admin, made["draft"].ID, 1, written("[مسودة]")))
	f.saved(f.service.Send(f.ctx, admin, made["private"].ID, 1, written("[نص رد الشيخ]")))
	at(16)
	for _, name := range []string{"publishable", "published"} {
		f.saved(f.service.Send(f.ctx, admin, made[name].ID, 1, Draft{Text: "[نص رد الشيخ]", Visibility: Publishable}))
	}
	f.publishNow(made["published"].Code, admin)
	if err := f.service.Close(f.ctx, admin, []content.VersionedID{{ID: made["closed"].ID, Version: 1}}, "duplicate"); err != nil {
		t.Fatal(err)
	}

	counts := Counts{New: 2, Drafts: 1, Answered: 3, Closed: 1, ToPublish: 1, Published: 1}
	for _, tab := range []struct {
		name Tab
		want []string
	}{
		// The oldest first: who waits longest.
		{TabNew, []string{first.Code, second.Code}},
		{TabDrafts, []string{made["draft"].Code}},
		{TabClosed, []string{made["closed"].Code}},
		{TabToPublish, []string{made["publishable"].Code}},
		{TabPublished, []string{made["published"].Code}},
	} {
		inbox := f.list(admin, tab.name, "", 1)
		if got := codes(inbox); !slices.Equal(got, tab.want) || inbox.Total != len(tab.want) || inbox.Counts != counts {
			t.Errorf("%s has %v of %d, want %v; numbers %+v", tab.name, got, inbox.Total, tab.want, inbox.Counts)
		}
	}
	// What was answered last comes first.
	if got := codes(f.list(admin, TabAnswered, "", 1)); len(got) != 3 || got[2] != made["private"].Code {
		t.Errorf("answered: %v, want %s at the end", got, made["private"].Code)
	}
	// Before them what did not arrive, while somebody can send it again.
	f.exec(`UPDATE answer_deliveries SET status = 'failed', reason = 'network' WHERE question_id = $1`, made["private"].ID)
	if got := codes(f.list(admin, TabAnswered, "", 1)); len(got) != 3 || got[0] != made["private"].Code {
		t.Errorf("answered: %v, want %s first", got, made["private"].Code)
	}
	f.exec(`UPDATE questions SET email = NULL, name = NULL, personal_deleted_at = now() WHERE id = $1`, made["private"].ID)
	if got := codes(f.list(admin, TabAnswered, "", 1)); len(got) != 3 || got[2] != made["private"].Code {
		t.Errorf("answered: %v, want %s at the end: its address is gone", got, made["private"].Code)
	}

	of := f.list(admin, TabNew, category, 1)
	if got := codes(of); !slices.Equal(got, []string{first.Code}) || of.Total != 1 || of.Counts != (Counts{New: 1}) {
		t.Errorf("of a علم: %v, %+v", got, of.Counts)
	}
	if got := f.list(admin, TabNew, uuid.NewString(), 1); len(got.Data) != 0 || got.Total != 0 {
		t.Errorf("of a علم that is not there: %+v", got)
	}
	if beyond := f.list(admin, TabNew, "", 7); len(beyond.Data) != 0 || beyond.Total != 2 || beyond.Page != 7 {
		t.Errorf("behind the last page: %+v", beyond)
	}
	var refused FieldErrors
	if _, err := f.service.List(f.ctx, admin.AccountID, "everything", "", 1); !errors.As(err, &refused) {
		t.Errorf("a tab that is not there: %v", err)
	}
}

// publishNow makes a sent answer public, as publishing will.
func (f *fixture) publishNow(code string, by content.Actor) {
	f.Helper()
	f.exec(`UPDATE questions SET public_title = 'سؤال تجريبي منشور', published_at = $2, published_by = $3::uuid,
		public_number = COALESCE(public_number, nextval('question_public_numbers')) WHERE code = $1`, code, f.now, by.AccountID)
}

func TestAPageOfTheInbox(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	f.exec(`INSERT INTO questions (request_id, code, track_hash, email, body, channel, created_at)
		SELECT gen_random_uuid(), 'Q-222' || substr('23456789ABCDEFGHJKMNPQRSTVWXYZ', n % 30 + 1, 1) || substr('23456789ABCDEFGHJKMNPQRSTVWXYZ', n / 30 + 1, 1),
		       sha256(n::text::bytea), 'asker@example.com', 'سؤال تجريبي رقم ' || n, 'email', timestamptz '2026-12-01' + n * interval '1 minute'
		  FROM generate_series(1, 65) n`)
	seen := map[string]bool{}
	for page, want := range map[int]int{1: 30, 2: 30, 3: 5} {
		inbox := f.list(admin, TabNew, "", page)
		if len(inbox.Data) != want || inbox.Total != 65 || inbox.PageSize != 30 {
			t.Errorf("page %d has %d of %d", page, len(inbox.Data), inbox.Total)
		}
		for _, row := range inbox.Data {
			seen[row.Code] = true
		}
	}
	if len(seen) != 65 {
		t.Errorf("the pages show %d questions, want 65", len(seen))
	}
}

// What a line says (D12, D13).
func TestALineOfTheInbox(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username": "alshimy_example_bot"}')`)
	admin, other := f.admin("مشرف تجريبي"), f.admin("مشرف تاني")
	long := strings.Repeat("كلمة ", 60)
	question := f.asked(admin, func(s *Submission) { s.Channel, s.Body = ByTelegram, "سؤال تجريبي\nعلى سطرين "+long })
	line := func(viewer content.Actor, tab Tab) Row {
		t.Helper()
		inbox := f.list(viewer, tab, "", 1)
		if len(inbox.Data) != 1 {
			t.Fatalf("%s has %d lines", tab, len(inbox.Data))
		}
		return inbox.Data[0]
	}
	row := line(admin, TabNew)
	if !strings.HasPrefix(row.Excerpt, "سؤال تجريبي على سطرين كلمة") || !strings.HasSuffix(row.Excerpt, "كلمة…") || len([]rune(row.Excerpt)) > 161 {
		t.Errorf("the beginning of the question: %q", row.Excerpt)
	}
	if row.Channel != ByTelegram || row.TelegramLinked || row.Drafting != nil || row.Visibility != nil || row.Delivery != nil || row.Voice {
		t.Errorf("a new one: %+v", row)
	}
	f.exec(`UPDATE questions SET telegram_chat_id = 991234567, telegram_linked_at = now()`)
	voice := f.recording()
	f.saved(f.service.SaveDraft(f.ctx, admin, question.ID, 1, Draft{VoiceID: &voice, Visibility: ForAsker}))
	row = line(admin, TabDrafts)
	if !row.TelegramLinked || !row.Voice || row.Drafting == nil || *row.Drafting != (Drafting{Name: "مشرف تجريبي", Since: row.Drafting.Since, Self: true}) || !row.Drafting.Since.Equal(f.now) {
		t.Errorf("a draft: %+v, %+v", row, row.Drafting)
	}
	if seen := line(other, TabDrafts); seen.Drafting == nil || seen.Drafting.Self || seen.Drafting.Name != "مشرف تجريبي" {
		t.Errorf("the draft of another admin: %+v", seen.Drafting)
	}
	f.saved(f.service.Send(f.ctx, other, question.ID, 2, Draft{VoiceID: &voice, Visibility: ForAsker}))
	row = line(admin, TabAnswered)
	if row.Drafting != nil || row.Visibility == nil || *row.Visibility != ForAsker || row.Delivery == nil || row.Delivery.Channel != ByTelegram || row.Delivery.Status != "waiting" {
		t.Errorf("a sent one: %+v, %+v", row, row.Delivery)
	}
	f.exec(`UPDATE answer_deliveries SET status = 'failed', reason = 'chat_gone'`)
	if row = line(admin, TabAnswered); row.Delivery.Status != "failed" || row.Delivery.Reason == nil || *row.Delivery.Reason != "chat_gone" {
		t.Errorf("one that did not arrive: %+v", row.Delivery)
	}
}

// FR-011: by the code and by words in every spelling, and never by who asked.
func TestSearchingTheInbox(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	prayer := f.asked(admin, func(s *Submission) { s.Body = "سؤال تجريبي عن الصَّلاة في الطائرة" })
	fasting := f.asked(admin, func(s *Submission) { s.Body = "سؤال تجريبي عن صيام المسافر" })
	f.saved(f.service.SaveDraft(f.ctx, admin, fasting.ID, 1, written("[نص الرد] عن الإفطار")))
	f.exec(`UPDATE questions SET public_title = 'عنوان تجريبي للقصر' WHERE code = $1`, prayer.Code)

	find := func(query, category string) []string {
		t.Helper()
		inbox, err := f.service.Search(f.ctx, admin.AccountID, query, category, 1)
		if err != nil {
			t.Fatalf("searching for %q: %v", query, err)
		}
		f.withoutAsker(inbox)
		if inbox.Total != len(inbox.Data) || inbox.Counts != (Counts{New: 1, Drafts: 1}) {
			t.Errorf("%q: %d of %d, numbers %+v", query, len(inbox.Data), inbox.Total, inbox.Counts)
		}
		return codes(inbox)
	}
	for query, want := range map[string][]string{
		prayer.Code:                             {prayer.Code},
		strings.ToLower(prayer.Code):            {prayer.Code},
		" " + prayer.Code[2:] + " ":             {prayer.Code},
		prayer.Code[:2] + " " + prayer.Code[2:]: {prayer.Code},
		"صلاه":                                  {prayer.Code},
		"الصلاة طائره":                          {prayer.Code},
		"القصر":                                 {prayer.Code},
		"افطار":                                 {fasting.Code},
		"الصلاة المسافر":                        {},
		"سائل":                                  {},
		"example":                               {},
		"asker":                                 {},
		"asker@example.com":                     {},
		"%":                                     {},
		"":                                      {},
		"س":                                     {},
	} {
		if got := find(query, ""); !slices.Equal(got, want) {
			t.Errorf("%q finds %v, want %v", query, got, want)
		}
	}
	// The newest first, over all tabs.
	f.exec(`UPDATE questions SET created_at = created_at + interval '1 hour' WHERE code = $1`, fasting.Code)
	if got := find("سؤال", ""); !slices.Equal(got, []string{fasting.Code, prayer.Code}) {
		t.Errorf("a word of both: %v", got)
	}
}

// FR-013: a draft is on the server, and there is one for a question.
func TestADraft(t *testing.T) {
	f := newFixture(t)
	first, second := f.admin("مشرف تجريبي"), f.admin("مشرف تاني")
	question := f.asked(first, nil)

	// Opening a question and typing nothing is no answer.
	untouched := f.saved(f.service.SaveDraft(f.ctx, first, question.ID, 1, Draft{Text: " \n", Visibility: Publishable}))
	if untouched.Status != StatusReceived || untouched.Version != 1 || untouched.Answer != nil {
		t.Errorf("an empty draft: %+v", untouched)
	}

	began := f.saved(f.service.SaveDraft(f.ctx, first, question.ID, 1, written(" [مسودة]\r\nسطر تاني ")))
	if began.Status != StatusInProgress || began.Version != 2 || began.Answer == nil || began.Answer.Text != "[مسودة]\nسطر تاني" ||
		began.Answer.SentAt != nil || began.Answer.Visibility != ForAsker {
		t.Fatalf("the first draft: %+v, %+v", began, began.Answer)
	}
	if again := f.saved(f.service.SaveDraft(f.ctx, first, question.ID, 2, written("[مسودة]\nسطر تاني"))); again.Version != 2 {
		t.Errorf("the same draft made version %d", again.Version)
	}

	// The second admin goes on with it, and the first is told.
	f.now = f.now.Add(5 * time.Minute)
	goesOn := f.saved(f.service.SaveDraft(f.ctx, second, question.ID, 2, written("[مسودة تانية]")))
	if goesOn.Drafting == nil || goesOn.Drafting.Name != "مشرف تجريبي" || goesOn.Drafting.Self || !goesOn.Drafting.Since.Equal(f.now.Add(-5*time.Minute)) {
		t.Errorf("who began: %+v", goesOn.Drafting)
	}
	if _, err := f.service.SaveDraft(f.ctx, first, question.ID, 2, written("[نص الأول]")); !errors.Is(err, content.ErrEditConflict) {
		t.Errorf("over the draft of another admin: %v", err)
	}
	if kept := f.open(first, question.ID); kept.Answer.Text != "[مسودة تانية]" || kept.Version != 3 {
		t.Errorf("after the conflict: %+v", kept.Answer)
	}

	thrown := f.saved(f.service.SaveDraft(f.ctx, second, question.ID, 3, Draft{Visibility: Publishable}))
	if thrown.Status != StatusReceived || thrown.Answer != nil || thrown.Drafting != nil || f.count("SELECT count(*) FROM answers") != 0 {
		t.Errorf("thrown away: %+v", thrown)
	}
	if got := f.audited(); !slices.Equal(got, []string{"QUESTION_DRAFT_STARTED", "QUESTION_DRAFT_DISCARDED"}) {
		t.Errorf("the audit log has %v", got)
	}
}

func TestTwoAdminsBeginInOneMoment(t *testing.T) {
	f := newFixture(t)
	admins := []content.Actor{f.admin("مشرف تجريبي"), f.admin("مشرف تاني")}
	for round := range 20 {
		question := f.asked(admins[0], nil)
		_, errs := atOnce(2, func(i int) (Question, error) {
			return f.service.SaveDraft(f.ctx, admins[i], question.ID, 1, written(fmt.Sprintf("[مسودة %d]", i)))
		})
		slices.SortFunc(errs, func(a, b error) int {
			if a == nil {
				return -1
			}
			return 1
		})
		if errs[0] != nil || !errors.Is(errs[1], content.ErrEditConflict) {
			t.Fatalf("round %d: %v", round, errs)
		}
	}
}

func TestARefusedDraft(t *testing.T) {
	f := newFixture(t)
	admin := f.admin("مشرف تجريبي")
	lesson, _ := f.lessons()
	question := f.asked(admin, nil)
	id, minute, below := func(value string) *string { return &value }, 60, -1
	taken := f.recording()
	other := f.asked(admin, nil)
	f.saved(f.service.SaveDraft(f.ctx, admin, other.ID, 1, Draft{VoiceID: &taken, Visibility: ForAsker}))
	f.exec(`INSERT INTO youtube_videos (youtube_video_id, duration_sec) VALUES ('AAAAAAAAAA1', 59)`)

	for name, refusal := range map[string]struct {
		draft Draft
		want  []string
	}{
		"too long":                            {written(strings.Repeat("ن", 10001)), []string{"text TOO_LONG"}},
		"without who may read it":             {Draft{Text: "[نص]"}, []string{"visibility REQUIRED"}},
		"for somebody else":                   {Draft{Text: "[نص]", Visibility: "public"}, []string{"visibility INVALID_VALUE"}},
		"a minute without a lesson":           {Draft{Text: "[نص]", ItemAtSec: &minute, Visibility: ForAsker}, []string{"item_at_sec INVALID_VALUE"}},
		"before the lesson":                   {Draft{ItemID: &lesson, ItemAtSec: &below, Visibility: ForAsker}, []string{"item_at_sec INVALID_VALUE"}},
		"behind the lesson":                   {Draft{ItemID: &lesson, ItemAtSec: &minute, Visibility: ForAsker}, []string{"item_at_sec INVALID_VALUE"}},
		"no lesson":                           {Draft{ItemID: id(uuid.NewString()), Visibility: ForAsker}, []string{"item_id UNKNOWN_REFERENCE"}},
		"no id of a lesson":                   {Draft{ItemID: id("x"), Visibility: ForAsker}, []string{"item_id UNKNOWN_REFERENCE"}},
		"no recording":                        {Draft{VoiceID: id(uuid.NewString()), Visibility: ForAsker}, []string{"voice_id FILE_NOT_ATTACHABLE"}},
		"the recording of another question":   {Draft{VoiceID: &taken, Visibility: ForAsker}, []string{"voice_id FILE_NOT_ATTACHABLE"}},
		"no id of a recording, and too long ": {Draft{Text: strings.Repeat("ن", 10001), VoiceID: id("x"), Visibility: ForAsker}, []string{"text TOO_LONG", "voice_id FILE_NOT_ATTACHABLE"}},
	} {
		for way, send := range map[string]func(Draft) (Question, error){
			"saved": func(d Draft) (Question, error) { return f.service.SaveDraft(f.ctx, admin, question.ID, 1, d) },
			"sent":  func(d Draft) (Question, error) { return f.service.Send(f.ctx, admin, question.ID, 1, d) },
		} {
			if _, err := send(refusal.draft); !slices.Equal(refused(err), refusal.want) {
				t.Errorf("%s, %s: %v, want %v", name, way, err, refusal.want)
			}
		}
	}
	if left := f.open(admin, question.ID); left.Version != 1 || left.Answer != nil || left.Status != StatusReceived {
		t.Errorf("a refusal left %+v", left)
	}
	for _, id := range []string{"", "x", uuid.NewString()} {
		if _, err := f.service.SaveDraft(f.ctx, admin, id, 1, written("[نص]")); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("a question %q that is not there: %v", id, err)
		}
		if _, err := f.service.Get(f.ctx, admin.AccountID, id); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("opening %q: %v", id, err)
		}
	}
}

// audited are the actions of the audit log in their order. None may have a word of
// a question, an answer or an asker.
func (f *fixture) audited() []string {
	f.Helper()
	rows, err := f.pool.Query(f.ctx, `SELECT action, module::text || target_type || target_id || reason || metadata::text, actor_account_id IS NOT NULL
		FROM audit_events ORDER BY occurred_at, target_revision`)
	if err != nil {
		f.Fatal(err)
	}
	defer rows.Close()
	actions := []string{}
	for rows.Next() {
		var action, rest string
		var byAdmin bool
		if err := rows.Scan(&action, &rest, &byAdmin); err != nil {
			f.Fatal(err)
		}
		for _, private := range []string{"تجريبي", "مسودة", "نص", "asker", "example"} {
			if strings.Contains(rest, private) {
				f.Errorf("the audit log has %q: %s", private, rest)
			}
		}
		if !strings.HasPrefix(rest, "QUESTIONSQUESTION") || !byAdmin {
			f.Errorf("%s is written as %s, by an admin: %v", action, rest, byAdmin)
		}
		actions = append(actions, action)
	}
	if err := rows.Err(); err != nil {
		f.Fatal(err)
	}
	return actions
}
