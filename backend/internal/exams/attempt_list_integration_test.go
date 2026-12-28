//go:build integration

package exams

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

func (f *fixture) list(exam, state string, page int) AttemptList {
	f.Helper()
	list, err := f.service.Attempts(f.ctx, f.first.AccountID, exam, state, page)
	if err != nil {
		f.Fatalf("the list is refused: %v", err)
	}
	return list
}

func ids(rows []Row) (ids []string) {
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids
}

// FR-042: every attempt of one exam, the newest first, and each filter alone.
func TestTheAttemptsOfAnExam(t *testing.T) {
	f := newFixture(t)
	exam, other := f.essays("listed"), f.essays("other")
	f.attempt(other, f.student("elsewhere"), "passed")
	again := f.student("again")
	var newest []string
	by := map[string][]string{}
	for i, step := range []struct{ account, status, state string }{
		{again, "failed", "failed"}, {f.student("passed"), "passed", "passed"}, {f.student("waits"), "pending_grading", "waiting"},
		{again, "passed", "passed"}, {f.student("runs"), "in_progress", "running"},
	} {
		f.now = f.now.Add(time.Duration(i) * time.Minute)
		id := f.attempt(exam, step.account, step.status)
		newest = append([]string{id}, newest...)
		by[step.state] = append([]string{id}, by[step.state]...)
	}
	list := f.list(exam.ID, "", 1)
	if want := (AttemptCounts{All: 5, Running: 1, Waiting: 1, Passed: 2, Failed: 1}); list.Counts != want || list.Total != 5 || list.Page != 1 || list.PageSize != 50 {
		t.Errorf("the numbers are %+v and %d", list.Counts, list.Total)
	}
	if !slices.Equal(ids(list.Data), newest) {
		t.Errorf("the order is %v, want %v", ids(list.Data), newest)
	}
	if row := list.Data[1]; row.Number != 2 || row.Student.ID != again || *row.Passed != true || row.State != StateGraded || list.Data[4].Number != 1 {
		t.Errorf("the second attempt of a student is %+v", row)
	}
	for state, want := range by {
		if got := f.list(exam.ID, state, 1); !slices.Equal(ids(got.Data), want) || got.Total != len(want) || got.Counts != list.Counts {
			t.Errorf("%s: %v of %d, want %v", state, ids(got.Data), got.Total, want)
		}
	}
	var field *content.FieldError
	if _, err := f.service.Attempts(f.ctx, f.first.AccountID, exam.ID, "graded", 1); !errors.As(err, &field) || field.Field != "state" {
		t.Errorf("an unknown filter: %v", err)
	}
	for _, id := range []string{uuid.NewString(), "no-id"} {
		if _, err := f.service.Attempts(f.ctx, f.first.AccountID, id, "", 1); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("an exam that is not there: %v", err)
		}
	}

	// No address and no answer in a list (Q8).
	encoded, _ := json.Marshal(list)
	if strings.Contains(string(encoded), "example.com") {
		t.Errorf("the list has an address: %s", encoded)
	}

	// One whose time is over is submitted before it is shown, as at every reading.
	f.now = f.now.Add(21 * time.Minute)
	if got := f.list(exam.ID, "running", 1); got.Counts.Running != 0 || got.Counts.Waiting != 2 || len(got.Data) != 0 {
		t.Errorf("after the end of the time: %+v", got)
	}
}

func TestTheAttemptsHavePages(t *testing.T) {
	f := newFixture(t)
	exam := f.essays("pages")
	f.many(exam, 120)
	seen := map[string]bool{}
	for page, want := range map[int]int{1: 50, 2: 50, 3: 20, 4: 0} {
		list := f.list(exam.ID, "", page)
		if len(list.Data) != want || list.Total != 120 || list.Page != page {
			t.Errorf("page %d has %d of %d", page, len(list.Data), list.Total)
		}
		for _, id := range ids(list.Data) {
			seen[id] = true
		}
	}
	if len(seen) != 120 {
		t.Errorf("the pages have %d attempts", len(seen))
	}
	if list := f.list(exam.ID, "passed", 2); list.Total != 60 || len(list.Data) != 10 {
		t.Errorf("the second page of a filter has %d of %d", len(list.Data), list.Total)
	}
}

// many are attempts of as many students, released, every second one passed.
func (f *fixture) many(exam Exam, n int) {
	f.Helper()
	version := f.text(`SELECT published_version_id::text FROM exams WHERE id = $1::uuid`, exam.ID)
	f.exec(`WITH people AS (INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
			SELECT 'many-' || n || '@example.com', 'many-' || n || '@example.com', 'STUDENT', 'ACTIVE', 'طالب تجريبي ' || n, now() FROM generate_series(1, $4::int) n
			RETURNING id, substring(email from '\d+')::int AS n)
		INSERT INTO exam_attempts (exam_id, version_id, account_id, started_at, deadline_at, pass_pct, question_order, status, submitted_at, submitted_by, auto_points, essay_points, passed)
		SELECT $1::uuid, $2::uuid, id, $3::timestamptz - n * interval '1 minute', $3::timestamptz + interval '20 minutes', 60, '[]', 'graded', $3::timestamptz, 'student', 2, 6 * (n % 2), n % 2 = 1 FROM people`,
		exam.ID, version, f.now, n)
}

// inSpreadsheet reads the file as a program for spreadsheets does.
func inSpreadsheet(t *testing.T, file []byte) [][]string {
	t.Helper()
	text, marked := bytes.CutPrefix(file, []byte("\ufeff"))
	if !marked || bytes.Contains(text, []byte("\ufeff")) {
		t.Fatal("the file does not begin with the mark of UTF-8, once")
	}
	cells, err := csv.NewReader(bytes.NewReader(text)).ReadAll()
	if err != nil {
		t.Fatalf("the file cannot be read: %v", err)
	}
	return cells
}

func (f *fixture) file(exam string) []byte {
	f.Helper()
	var file bytes.Buffer
	if err := f.service.WriteResults(f.ctx, f.first, exam, func() io.Writer { return &file }); err != nil {
		f.Fatalf("the file is refused: %v", err)
	}
	return file.Bytes()
}

// FR-042, research R15: Arabic letters arrive, no cell runs as a formula, and no answer is in it.
func TestTheFileOfResults(t *testing.T) {
	f := newFixture(t)
	exam := f.essays("file")
	f.now = time.Date(2026, 7, 14, 21, 59, 0, 0, time.UTC) // summer in Cairo: 00:59 of the next day
	named := func(account, name, email string) string {
		f.exec(`UPDATE accounts SET display_name = $2, email = $3, normalized_email = lower($3) WHERE id = $1::uuid`, account, name, email)
		return account
	}
	first := named(f.student("a"), "محمد أحمد السيد", "a@example.com")
	id := f.submitted(first, "file", both("إجابة سرية", "إجابة سرية تانية")...)
	whole := f.score(f.read(id), 4, 3)
	f.exec(`UPDATE accounts SET display_name = 'أدمن، "الأول"' WHERE id = $1::uuid`, f.first.AccountID)
	f.marked(f.service.Release(f.ctx, f.first, id, whole.Version, 9))
	f.submitted(named(f.student("b"), "سارة علي حسن", "waits@example.com"), "file", both("", "")...)
	f.begun(named(f.student("c"), "لسه بيكتب دلوقتي", "runs@example.com"), "file")

	raw := f.file(exam.ID)
	want := [][]string{
		{"الاسم", "الإيميل", "المحاولة", "بدأ", "سلّم", "الدرجة", "من", "النسبة %", "النتيجة", "الحالة", "اعتمد النتيجة"},
		{"محمد أحمد السيد", "a@example.com", "1", "2026-07-15 00:59", "2026-07-15 01:00", "9", "12", "75", "ناجح", "معتمدة", `أدمن، "الأول"`},
		{"سارة علي حسن", "waits@example.com", "1", "2026-07-15 01:00", "2026-07-15 01:01", "", "12", "", "", "مستنية التصحيح", ""},
	}
	if got := inSpreadsheet(t, raw); !reflect.DeepEqual(got, want) {
		t.Errorf("the file is\n%q\nwant\n%q", got, want)
	}
	if bytes.Contains(raw, []byte("سرية")) || bytes.Contains(raw, []byte("تعليق")) || bytes.Contains(raw, []byte("سؤال")) {
		t.Error("the file has an answer, a comment or a question")
	}
	if lines := bytes.Count(raw, []byte("\r\n")); lines != 3 || bytes.Count(raw, []byte("\n")) != 3 {
		t.Errorf("%d lines end with CR LF", lines)
	}

	// Q8: who took it out is written down, and nothing of what it has.
	if got := f.text(`SELECT module || ' ' || target_type || ' ' || target_id || ' ' || actor_account_id || ' ' || metadata FROM audit_events WHERE action = 'EXAM_RESULTS_DOWNLOADED'`); got != "EXAMS EXAM "+exam.ID+" "+f.first.AccountID+" {}" {
		t.Errorf("the audit log has %q", got)
	}
}

func TestNoCellOfTheFileRuns(t *testing.T) {
	f := newFixture(t)
	exam := f.essays("cells")
	names := []string{"=1+1", "+1", "-1", "@SUM(1)", "\t=1", "\r=1", "\n=1", `a "quoted" name`, "two\r\nlines", "comma, semicolon; tab\there", " =1", "'=1"}
	emails := []string{"=a@example.com", "+b@example.com", "-c@example.com"}
	for i, name := range names {
		email := fmt.Sprintf("cell-%d@example.com", i)
		if i < len(emails) {
			email = emails[i]
		}
		account := f.student(fmt.Sprint(i))
		f.exec(`UPDATE accounts SET display_name = $2, email = $3, normalized_email = $3 WHERE id = $1::uuid`, account, name, email)
		f.attempt(exam, account, "passed")
		f.now = f.now.Add(time.Minute)
	}
	raw := f.file(exam.ID)
	cells := inSpreadsheet(t, raw)
	if len(cells) != len(names)+1 {
		t.Fatalf("the file has %d lines", len(cells))
	}
	for i, name := range names {
		// A reader takes a CR LF inside a cell as LF. A cell that would run has an apostrophe in front.
		want := strings.ReplaceAll(name, "\r\n", "\n")
		if strings.ContainsRune("=+-@\t\r\n", rune(name[0])) {
			want = "'" + want
		}
		if got := cells[i+1][0]; got != want {
			t.Errorf("the name %q is the cell %q", name, got)
		}
		if i < len(emails) && cells[i+1][1] != "'"+emails[i] {
			t.Errorf("the address %q is the cell %q", emails[i], cells[i+1][1])
		}
	}
	for _, line := range cells {
		for _, cell := range line {
			if cell != "" && strings.ContainsRune("=+-@\t\r\n", rune(cell[0])) {
				t.Errorf("the cell %q runs", cell)
			}
		}
	}
}

// piecemeal is somebody who downloads slowly.
type piecemeal struct {
	bytes.Buffer
	largest int
	before  func()
}

func (p *piecemeal) Write(piece []byte) (int, error) {
	if p.before != nil {
		p.before()
		p.before = nil
	}
	p.largest = max(p.largest, len(piece))
	return p.Buffer.Write(piece)
}

// 2,000 students: the file goes out while it is read, and nobody holds all of it.
func TestALongFileGoesOutInPieces(t *testing.T) {
	f := newFixture(t)
	exam := f.essays("long")
	f.many(exam, 2000)
	out := &piecemeal{}
	out.before = func() {
		if held := f.pool.Stat().AcquiredConns(); held != 1 {
			t.Errorf("the first piece goes out while %d connections read", held)
		}
	}
	if err := f.service.WriteResults(f.ctx, f.first, exam.ID, func() io.Writer { return out }); err != nil {
		t.Fatal(err)
	}
	if cells := inSpreadsheet(t, out.Bytes()); len(cells) != 2001 || cells[2000][0] == "" {
		t.Errorf("the file has %d lines", len(cells))
	}
	if out.largest > 64<<10 || out.Len() < 2*out.largest {
		t.Errorf("a file of %d goes out in pieces of up to %d", out.Len(), out.largest)
	}

	// Nobody asks for the rest of a download that was cancelled, and it is no whole file.
	ctx, cancel := context.WithCancel(f.ctx)
	out = &piecemeal{before: cancel}
	if err := f.service.WriteResults(ctx, f.first, exam.ID, func() io.Writer { return out }); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled download ends with %v after %d", err, out.Len())
	}
	// The pool closes its connection a moment later.
	for end := time.Now().Add(5 * time.Second); f.pool.Stat().AcquiredConns() != 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("a cancelled download keeps %d connections", f.pool.Stat().AcquiredConns())
		}
	}
}

func TestAFileThatIsRefusedBeginsNothing(t *testing.T) {
	f := newFixture(t)
	begin := func() io.Writer { t.Error("the file begins"); return io.Discard }
	for _, id := range []string{uuid.NewString(), "no-id"} {
		if err := f.service.WriteResults(f.ctx, f.first, id, begin); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("an exam that is not there: %v", err)
		}
	}
	// An exam that nobody took has its first line.
	if cells := inSpreadsheet(t, f.file(f.essays("empty").ID)); len(cells) != 1 {
		t.Errorf("the file of an empty exam has %d lines", len(cells))
	}
}

// Scenario 5 of US10 (Q7): the attempt is gone with its answers, and does not count any more.
func TestDeletingAnAttempt(t *testing.T) {
	f := newFixture(t)
	exam := f.essays("deleted")
	f.exec(`UPDATE exams SET max_attempts = 1 WHERE id = $1::uuid`, exam.ID)
	account := f.student("deleted")
	id := f.begun(account, "deleted")
	var running *RunningError
	if err := f.service.DeleteAttempt(f.ctx, f.first, id, 1); !errors.As(err, &running) {
		t.Errorf("a running attempt: %v", err)
	}
	holder := f.open(account, id).Holder
	if _, err := f.service.Submit(f.ctx, account, id, Sheet{Holder: holder, Seq: 1, Answers: both("نص تجريبي 3", "نص تجريبي 4")}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.begin(account, "deleted"); !errors.Is(err, ErrAwaitingGrading) {
		t.Errorf("a second attempt while the first waits: %v", err)
	}
	whole := f.score(f.read(id), 0, 0)
	whole = f.marked(f.service.Release(f.ctx, f.first, id, whole.Version, 2))
	if _, _, err := f.begin(account, "deleted"); !errors.Is(err, ErrNoAttemptsLeft) {
		t.Errorf("a second attempt of one: %v", err)
	}
	if err := f.service.DeleteAttempt(f.ctx, f.second, id, whole.Version-1); !errors.Is(err, content.ErrEditConflict) {
		t.Errorf("with an old version: %v", err)
	}
	if err := f.service.DeleteAttempt(f.ctx, f.second, id, whole.Version); err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT (SELECT count(*) FROM exam_attempts) + (SELECT count(*) FROM attempt_answers) + (SELECT count(*) FROM exam_notices)`); n != 0 {
		t.Errorf("%d rows of it stay", n)
	}
	for _, gone := range []string{id, uuid.NewString(), "no-id"} {
		if err := f.service.DeleteAttempt(f.ctx, f.second, gone, whole.Version); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("deleting what is gone: %v", err)
		}
	}
	if _, err := f.service.Attempt(f.ctx, account, id); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("the student reads what is gone: %v", err)
	}
	if next, created, err := f.begin(account, "deleted"); err != nil || !created || next == id {
		t.Errorf("the attempt was not given back: %v", err)
	}
	if got := f.text(`SELECT actor_account_id || ' ' || target_type || ' ' || metadata FROM audit_events WHERE action = 'ATTEMPT_DELETED'`); got != f.second.AccountID+` EXAM_ATTEMPT {"of": 12, "exam": "`+exam.ID+`", "state": "graded", "points": [2, null]}` {
		t.Errorf("the audit log has %s", got)
	}
}

// Whoever became an admin deletes no own attempt (BR-E11).
func TestNobodyDeletesTheirOwnAttempt(t *testing.T) {
	f := newFixture(t)
	account := f.student("own")
	exam := f.essays("own")
	id := f.attempt(exam, account, "failed")
	f.exec(`UPDATE accounts SET role = 'ADMIN' FROM (SELECT set_config('alshimy.admin_list_change','on',true)) allowed WHERE id = $1::uuid`, account)
	if err := f.service.DeleteAttempt(f.ctx, content.Actor{AccountID: account}, id, 1); !errors.Is(err, ErrOwnAttempt) {
		t.Errorf("an own attempt: %v", err)
	}
	if err := f.service.DeleteAttempt(f.ctx, f.first, id, 1); err != nil {
		t.Errorf("another admin: %v", err)
	}
}

// What an admin sees of one student, also of an exam whose series is gone.
func TestTheAttemptsOfAStudent(t *testing.T) {
	f := newFixture(t)
	account, other := f.student("one"), f.student("two")
	first, second := f.essays("first"), f.essays("second")
	f.attempt(first, other, "passed")
	var made []string
	for i, exam := range []Exam{first, second, first} {
		f.now = f.now.Add(time.Duration(i) * time.Minute)
		made = append(made, f.attempt(exam, account, []string{"failed", "pending_grading", "passed"}[i]))
	}
	got, err := f.service.OfStudent(f.ctx, f.first.AccountID, account)
	if err != nil || len(got) != 2 {
		t.Fatalf("the exams are %+v, %v", got, err)
	}
	// The exam with the newest attempt first, and in it the newest attempt first.
	if *got[0].Series.ID != first.Series.ID || !slices.Equal(ids(got[0].Attempts), []string{made[2], made[0]}) || !slices.Equal(ids(got[1].Attempts), []string{made[1]}) {
		t.Errorf("the exams are %+v", got)
	}
	if got, err := f.service.OfStudent(f.ctx, f.first.AccountID, f.student("new")); err != nil || got == nil || len(got) != 0 {
		t.Errorf("without an attempt: %+v, %v", got, err)
	}
	f.now = f.now.Add(time.Hour)
	runs := f.attempt(second, other, "in_progress")
	f.now = f.now.Add(time.Hour)
	if got, err := f.service.OfStudent(f.ctx, f.first.AccountID, other); err != nil || got[0].Attempts[0].ID != runs || got[0].Attempts[0].State != StateWaiting {
		t.Errorf("one whose time is over: %+v, %v", got, err)
	}
}
