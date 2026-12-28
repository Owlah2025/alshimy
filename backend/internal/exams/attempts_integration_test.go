//go:build integration

package exams

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// longSession ends after every exam of these tests.
const longSession = 30 * 24 * time.Hour

func (f *fixture) begin(account, slug string) (string, bool, error) {
	return f.service.Start(f.ctx, account, slug, f.now.Add(longSession))
}

func (f *fixture) begun(account, slug string) string {
	f.Helper()
	id, _, err := f.begin(account, slug)
	if err != nil {
		f.Fatalf("starting is refused: %v", err)
	}
	return id
}

// short is an exam without essays: two questions, 60%, 20 minutes, 3 attempts.
func (f *fixture) short(slug string) Exam {
	f.Helper()
	exam := f.must(f.service.Create(f.ctx, f.first, f.series(slug)))
	exam = f.put(f.settings(exam), choice(1), trueFalse(2))
	return f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""))
}

// open gives the attempt to a page, as loading it does.
func (f *fixture) open(account, id string) Paper {
	f.Helper()
	paper, err := f.service.Open(f.ctx, account, id, Page{})
	if err != nil {
		f.Fatalf("opening is refused: %v", err)
	}
	return paper
}

func picked(question int, choice string) Answer {
	return Answer{Question: testID(question), Choice: &choice}
}

func wrote(question int, essay string) Answer {
	return Answer{Question: testID(question), Essay: &essay}
}

// stored are the answers of an attempt as they stand in the database.
func (f *fixture) stored(id string) map[string]string {
	f.Helper()
	rows, err := f.pool.Query(f.ctx, `SELECT question_id::text, COALESCE(choice, essay, '-') FROM attempt_answers WHERE attempt_id = $1::uuid`, id)
	if err != nil {
		f.Fatal(err)
	}
	answers := map[string]string{}
	var question, answer string
	if _, err := pgx.ForEachRow(rows, []any{&question, &answer}, func() error { answers[question] = answer; return nil }); err != nil {
		f.Fatal(err)
	}
	return answers
}

func (f *fixture) wantStored(id, when string, want map[string]string) {
	f.Helper()
	if got := f.stored(id); !maps.Equal(got, want) {
		f.Errorf("%s: stored are %v, not %v", when, got, want)
	}
}

// result is the state of an attempt in one line.
func (f *fixture) result(id string) string {
	f.Helper()
	return f.text(`SELECT concat_ws(' ', status, submitted_by, auto_points, essay_points, passed, round(extract(epoch FROM submitted_at - started_at))) FROM exam_attempts WHERE id = $1::uuid`, id)
}

// FR-025, FR-026: the table "Starting" of contracts/attempts.md. Each case fits one
// line and, where it can, the lines below it as well: the first one is the answer.
func TestStartingAnAttempt(t *testing.T) {
	f := newFixture(t)
	noName := func(account string) {
		f.exec(`UPDATE accounts SET display_name = 'طالب العلم' WHERE id = $1::uuid`, account)
	}
	closed := func(exam Exam) { f.must(f.service.Close(f.ctx, f.first, exam.ID, exam.Version)) }
	one := func(exam Exam) { f.exec(`UPDATE exams SET max_attempts = 1 WHERE id = $1::uuid`, exam.ID) }
	const shortest = 20*time.Minute + Grace
	for i, test := range []struct {
		name  string
		setup func(exam Exam, account string)
		// session is how long the session lasts from now.
		session time.Duration
		want    error
	}{
		{"nothing in the way", func(Exam, string) {}, longSession, nil},
		{"the session ends with the last second that takes answers", func(Exam, string) {}, shortest, nil},
		{"the session ends too early", func(Exam, string) {}, shortest - time.Millisecond, ErrSignInAgain},
		{"no full name, and the session ends too early", func(_ Exam, account string) { noName(account) }, 0, ErrNameIncomplete},
		{"one failed, one left", func(exam Exam, account string) {
			f.exec(`UPDATE exams SET max_attempts = 2 WHERE id = $1::uuid`, exam.ID)
			f.attempt(exam, account, "failed")
		}, longSession, nil},
		{"none left, and no full name", func(exam Exam, account string) {
			one(exam)
			f.attempt(exam, account, "failed")
			noName(account)
		}, 0, ErrNoAttemptsLeft},
		{"passed, and none left", func(exam Exam, account string) {
			one(exam)
			f.attempt(exam, account, "passed")
			noName(account)
		}, 0, ErrAlreadyPassed},
		{"passed once and failed after it", func(exam Exam, account string) {
			f.attempt(exam, account, "passed")
			f.attempt(exam, account, "failed")
		}, longSession, ErrAlreadyPassed},
		{"one waits, and another is passed", func(exam Exam, account string) {
			f.attempt(exam, account, "passed")
			f.attempt(exam, account, "pending_grading")
			one(exam)
		}, 0, ErrAwaitingGrading},
		{"closed, and one waits", func(exam Exam, account string) {
			f.attempt(exam, account, "pending_grading")
			closed(exam)
		}, 0, ErrExamClosed},
		{"closed, and passed", func(exam Exam, account string) {
			f.attempt(exam, account, "passed")
			closed(exam)
		}, longSession, ErrExamClosed},
		{"the series goes on again", func(exam Exam, _ string) {
			f.exec(`UPDATE series SET status = 'ongoing' WHERE id = $1::uuid`, exam.Series.ID)
		}, longSession, ErrExamClosed},
		{"the series is hidden", func(exam Exam, _ string) {
			f.exec(`UPDATE series SET state = 'hidden', hidden_reason = 'manual' WHERE id = $1::uuid`, exam.Series.ID)
		}, longSession, ErrExamClosed},
		{"the series is deleted", func(exam Exam, _ string) {
			f.exec(`UPDATE series SET deleted_at = now(), deleted_by = $2::uuid WHERE id = $1::uuid`, exam.Series.ID, f.first.AccountID)
		}, longSession, ErrExamClosed},
	} {
		slug := fmt.Sprintf("start-%d", i)
		exam, account := f.short(slug), f.student(slug)
		test.setup(exam, account)
		before := f.count(`SELECT count(*) FROM exam_attempts`)
		id, created, err := f.service.Start(f.ctx, account, slug, f.now.Add(test.session))
		if !errors.Is(err, test.want) || created != (test.want == nil) || (id != "") != (test.want == nil) {
			t.Errorf("%s: %q, %v, %v, want %v", test.name, id, created, err, test.want)
		}
		if after := f.count(`SELECT count(*) FROM exam_attempts`); (after == before+1) != (test.want == nil) || after > before+1 {
			t.Errorf("%s: %d attempts before and %d after", test.name, before, after)
		}
	}
	if _, _, err := f.begin(f.student("nowhere"), "no-such-series"); !errors.Is(err, ErrExamClosed) {
		t.Errorf("a series that is not there: %v", err)
	}
	draft := f.must(f.service.Create(f.ctx, f.first, f.series("draft")))
	f.put(f.settings(draft), choice(1))
	if _, _, err := f.begin(f.student("early"), "draft"); !errors.Is(err, ErrExamClosed) {
		t.Errorf("an exam that was never published: %v", err)
	}
	if _, _, err := f.begin(f.first.AccountID, "start-0"); !errors.Is(err, ErrNoStudent) {
		t.Errorf("an admin: %v", err)
	}
	stopped := f.student("stopped")
	f.exec(`UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1::uuid`, stopped)
	if _, _, err := f.begin(stopped, "start-0"); !errors.Is(err, ErrNoStudent) {
		t.Errorf("a stopped student: %v", err)
	}
}

// A running attempt is the answer to every start, whatever changed since (BR-E11).
func TestStartingWhileAnAttemptRuns(t *testing.T) {
	f := newFixture(t)
	exam, account := f.short("runs"), f.student("runs")
	id := f.begun(account, "runs")
	if got := f.text(`SELECT concat_ws(' ', status, started_at = $2, deadline_at = $3, pass_pct, saved_seq, holder IS NULL) FROM exam_attempts WHERE id = $1::uuid`,
		id, f.now, f.now.Add(20*time.Minute)); got != "in_progress t t 60 0 t" {
		t.Errorf("an attempt begins as %s", got)
	}
	// The answer was lost, and the button is pressed again.
	f.now = f.now.Add(time.Minute)
	if again, created, err := f.begin(account, "runs"); again != id || created || err != nil {
		t.Errorf("pressed again: %s %v %v", again, created, err)
	}
	f.exec(`UPDATE exams SET max_attempts = 1, pass_pct = 90, duration_min = 5 WHERE id = $1::uuid`, exam.ID)
	f.exec(`UPDATE accounts SET display_name = 'س' WHERE id = $1::uuid`, account)
	exam = f.must(f.service.Close(f.ctx, f.first, exam.ID, exam.Version))
	if again, created, err := f.service.Start(f.ctx, account, "runs", f.now); again != id || created || err != nil {
		t.Errorf("closed meanwhile: %s %v %v", again, created, err)
	}
	if got := f.text(`SELECT concat_ws(' ', deadline_at - started_at, pass_pct) FROM exam_attempts WHERE id = $1::uuid`, id); got != "00:20:00 60" {
		t.Errorf("the settings of today changed an attempt that runs: %s", got)
	}

	// Over, it is submitted first, and only then the table is asked.
	f.now = f.now.Add(time.Hour)
	if _, _, err := f.begin(account, "runs"); !errors.Is(err, ErrExamClosed) || f.result(id) != "graded deadline 0 0 f 1200" {
		t.Errorf("after the end: %v, %s", err, f.result(id))
	}
	f.exec(`UPDATE accounts SET display_name = 'محمد أحمد السيد' WHERE id = $1::uuid`, account)
	exam = f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""))
	if _, _, err := f.begin(account, "runs"); !errors.Is(err, ErrNoAttemptsLeft) {
		t.Errorf("the attempt that was over does not count: %v", err)
	}
	f.exec(`UPDATE exams SET max_attempts = 3 WHERE id = $1::uuid`, exam.ID)
	second := f.begun(account, "runs")
	f.now = f.now.Add(5*time.Minute + Grace + time.Second)
	third, created, err := f.begin(account, "runs")
	if err != nil || !created || third == second || f.result(second) != "graded deadline 0 0 f 300" {
		t.Errorf("a start after the end of the one before: %s %v %v, %s", third, created, err, f.result(second))
	}
}

// Twenty presses in the same moment are one attempt (BR-E12).
func TestTwentyStartsAtOnce(t *testing.T) {
	f := newFixture(t)
	f.short("together")
	account := f.student("together")
	ids, made := make([]string, 20), make([]bool, 20)
	var all sync.WaitGroup
	for i := range ids {
		all.Go(func() {
			id, created, err := f.begin(account, "together")
			if err != nil {
				t.Errorf("start %d: %v", i, err)
			}
			ids[i], made[i] = id, created
		})
	}
	all.Wait()
	slices.Sort(ids)
	created := 0
	for _, one := range made {
		if one {
			created++
		}
	}
	if len(slices.Compact(ids)) != 1 || created != 1 || f.count(`SELECT count(*) FROM exam_attempts`) != 1 {
		t.Errorf("%d attempts were made: %v", created, ids)
	}
}

// BR-E7: attempts count over every version, and one that an admin deleted does not.
func TestTheNumberOfAttempts(t *testing.T) {
	f := newFixture(t)
	exam, account := f.short("counted"), f.student("counted")
	f.exec(`UPDATE exams SET max_attempts = 2 WHERE id = $1::uuid`, exam.ID)
	fail := func() string {
		id := f.begun(account, "counted")
		if _, err := f.service.Submit(f.ctx, account, id, Sheet{Holder: f.open(account, id).Holder, Seq: 1}); err != nil {
			t.Fatal(err)
		}
		f.now = f.now.Add(time.Minute)
		return id
	}
	first := fail()
	exam = f.put(exam, choice(3))
	exam = f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""))
	fail()
	if versions := f.count(`SELECT count(DISTINCT version_id) FROM exam_attempts`); versions != 2 {
		t.Fatalf("the attempts are about %d versions", versions)
	}
	if _, _, err := f.begin(account, "counted"); !errors.Is(err, ErrNoAttemptsLeft) {
		t.Errorf("a third attempt of two: %v", err)
	}
	f.exec(`DELETE FROM exam_attempts WHERE id = $1::uuid`, first)
	fail()
	if _, _, err := f.begin(account, "counted"); !errors.Is(err, ErrNoAttemptsLeft) {
		t.Errorf("one attempt was given back, and there are more: %v", err)
	}
	mine, err := f.service.MineAt(f.ctx, account, "counted")
	if err != nil || mine.AttemptsUsed != 2 || mine.AttemptsLeft != 0 || len(mine.Attempts) != 2 || mine.Attempts[1].Number != 2 {
		t.Errorf("the student sees %+v, %v", mine, err)
	}
}

// Research R9: a start has the settings of one moment, never half of a change, and
// none begins after an exam was closed.
func TestStartingWhileAnAdminChangesTheExam(t *testing.T) {
	f := newFixture(t)
	exam := f.short("busy")
	accounts := make([]string, 60)
	for i := range accounts {
		accounts[i] = f.student(fmt.Sprintf("busy%d", i))
	}
	var all sync.WaitGroup
	all.Go(func() {
		for i := range 20 {
			minutes, pass := 10, 50
			if i%2 == 1 {
				minutes, pass = 30, 80
			}
			changed, err := f.service.ChangeSettings(f.ctx, f.first, exam.ID, exam.Version, SettingsInput{DurationMin: content.Some(minutes), PassPct: content.Some(pass)})
			if err != nil {
				t.Errorf("change %d: %v", i, err)
				return
			}
			exam = changed
		}
		closed, err := f.service.Close(f.ctx, f.first, exam.ID, exam.Version)
		if err != nil {
			t.Error(err)
		}
		exam = closed
	})
	for _, account := range accounts {
		all.Go(func() {
			if _, _, err := f.begin(account, "busy"); err != nil && !errors.Is(err, ErrExamClosed) {
				t.Errorf("a start: %v", err)
			}
		})
	}
	all.Wait()
	if mixed := f.count(`SELECT count(*) FROM exam_attempts WHERE (extract(epoch FROM deadline_at - started_at) / 60, pass_pct) NOT IN ((20, 60), (10, 50), (30, 80))`); mixed != 0 {
		t.Errorf("%d attempts have half of a change", mixed)
	}
	if _, _, err := f.begin(f.student("late"), "busy"); !errors.Is(err, ErrExamClosed) {
		t.Errorf("after closing: %v", err)
	}
}

// FR-028 to FR-030: the table "While it runs" of contracts/attempts.md.
func TestStoringAnswers(t *testing.T) {
	f := newFixture(t)
	f.published("stored")
	account, other := f.student("stored"), f.student("other")
	id := f.begun(account, "stored")
	paper := f.open(account, id)
	if paper.Seq != 0 || paper.Continues || len(paper.Answers) != 0 || paper.RemainingMS != 20*60*1000 || paper.DurationMin != 20 || len(paper.Questions) != 3 {
		t.Errorf("a new paper is %+v", paper)
	}
	send := func(seq int, answers ...Answer) (Stored, error) {
		return f.service.Store(f.ctx, account, id, Sheet{Holder: paper.Holder, Seq: seq, Answers: answers})
	}
	want := func(when string, seq int, err, wanted error, got Stored) {
		t.Helper()
		if !errors.Is(err, wanted) || err == nil && got.Seq != seq {
			t.Errorf("%s: %+v, %v", when, got, err)
		}
	}
	f.now = f.now.Add(90 * time.Second)
	got, err := send(3, picked(1, testID(101)), picked(2, "true"), wrote(3, "نص تجريبي"))
	want("three answers", 3, err, nil, got)
	if got.RemainingMS != (20*60-90)*1000 {
		t.Errorf("%d ms are left", got.RemainingMS)
	}
	now := map[string]string{testID(1): testID(101), testID(2): "true", testID(3): "نص تجريبي"}
	f.wantStored(id, "three answers", now)

	// A request without an answer is a sign of life, and one that was under way for long
	// says something old: nothing is written, whatever it holds.
	got, err = send(4)
	want("nothing new", 4, err, nil, got)
	for _, seq := range []int{1, 3, 4} {
		got, err = send(seq, picked(1, testID(103)), wrote(3, ""))
		want(fmt.Sprintf("number %d again", seq), 4, err, nil, got)
	}
	f.wantStored(id, "old numbers", now)

	// The same essay, emptied; and a choice that is taken back.
	got, err = send(5, wrote(3, " \n\t"), Answer{Question: testID(1)})
	want("two answers taken back", 5, err, nil, got)
	delete(now, testID(3))
	delete(now, testID(1))
	f.wantStored(id, "two answers taken back", now)

	// The longest text, counted in characters and not in bytes, with the marks and the
	// lines as they were typed. A null, which PostgreSQL cannot store, is left out.
	f.exec(`UPDATE exam_versions SET content = jsonb_set(content, '{questions,2,max_length}', '5000')`)
	long := strings.Repeat("نصٌّ ", 900) + "آ\r\nب ۝"
	long += strings.Repeat("ة", 5000-len([]rune(long)))
	got, err = send(6, wrote(3, "\x00"+long[:20]+"\x00"+long[20:]))
	want("5,000 characters", 6, err, nil, got)
	now[testID(3)] = long
	f.wantStored(id, "5,000 characters", now)

	// Refused as a whole: the good answer in the same request is not stored either.
	for name, answers := range map[string][]Answer{
		"a character too many":              {picked(2, "false"), wrote(3, long+"ة")},
		"a question of another exam":        {picked(2, "false"), picked(9, "true")},
		"no id at all":                      {picked(2, "false"), {Question: "' OR 1=1", Choice: optional("true")}},
		"an option of another question":     {picked(2, "false"), picked(1, testID(201))},
		"an option for true or false":       {picked(1, testID(101)), picked(2, testID(101))},
		"a text for a question with choice": {picked(2, "false"), wrote(1, "نص تجريبي")},
		"a choice for an essay":             {picked(2, "false"), picked(3, "true")},
		"both for one question":             {{Question: testID(2), Choice: optional("false"), Essay: optional("نص تجريبي")}},
		"one question twice":                {picked(2, "false"), picked(2, "true")},
	} {
		var field *content.FieldError
		if _, err := send(7, answers...); !errors.As(err, &field) || field.Field != "answers" || strings.Contains(err.Error(), "نص") {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, seq := range []int{0, -1, 1 << 40} {
		var field *content.FieldError
		if _, err := send(seq); !errors.As(err, &field) || field.Field != "seq" {
			t.Errorf("the number %d: %v", seq, err)
		}
	}
	f.wantStored(id, "after the refusals", now)
	if seq := f.count(`SELECT saved_seq FROM exam_attempts WHERE id = $1::uuid`, id); seq != 6 {
		t.Errorf("a refused request moved the number to %d", seq)
	}

	// Another student, with everything that belongs to this one.
	sheet := Sheet{Holder: paper.Holder, Seq: 8, Answers: []Answer{picked(2, "false")}}
	for _, foreign := range []string{id, uuid.NewString(), "x"} {
		_, storing := f.service.Store(f.ctx, other, foreign, sheet)
		_, opening := f.service.Open(f.ctx, other, foreign, reopened(paper.Holder))
		_, submitting := f.service.Submit(f.ctx, other, foreign, sheet)
		_, reading := f.service.Attempt(f.ctx, other, foreign)
		for what, err := range map[string]error{"storing": storing, "opening": opening, "submitting": submitting, "reading": reading} {
			if !errors.Is(err, content.ErrNotFound) {
				t.Errorf("%s the attempt of another student: %v", what, err)
			}
		}
	}
	f.wantStored(id, "after another student", now)
	if got := f.text(`SELECT status || ' ' || (holder = $2::uuid) FROM exam_attempts WHERE id = $1::uuid`, id, paper.Holder); got != "in_progress true" {
		t.Errorf("another student made it %s", got)
	}
}

func text(words string) *string { return &words }

// reopened is a page that had this holder and was loaded again.
func reopened(holder string) Page { return Page{After: &holder, As: text(uuid.NewString())} }

// swap puts one text in the place of another.
func swap(at *string, one, other string) *string {
	if at != nil && *at == one {
		return &other
	}
	return at
}

// FR-030: one page has the attempt. Which texts of a page that was loaded again
// count depends on whether another page had it in between.
func TestTakingAnAttemptOver(t *testing.T) {
	f := newFixture(t)
	f.published("held")
	account := f.student("held")
	id := f.begun(account, "held")
	store := func(holder string, seq int, answers ...Answer) error {
		_, err := f.service.Store(f.ctx, account, id, Sheet{Holder: holder, Seq: seq, Answers: answers})
		return err
	}
	if err := store("", 1); !errors.Is(err, ErrHeldElsewhere) {
		t.Errorf("before a page had it: %v", err)
	}
	phone := f.open(account, id)
	if err := store(phone.Holder, 1, picked(2, "true")); err != nil {
		t.Fatal(err)
	}
	// Loaded again: what the page still knew is the newest.
	loaded := reopened(phone.Holder)
	again, err := f.service.Open(f.ctx, account, id, loaded)
	if err != nil || !again.Continues || again.Holder != *loaded.As || again.Seq != 1 || !maps.Equal(again.Answers, map[string]string{testID(2): "true"}) {
		t.Errorf("loaded again: %+v, %v", again, err)
	}
	// The answer got lost on the way to the phone, so the page asks the same again.
	if repeated, err := f.service.Open(f.ctx, account, id, loaded); err != nil || !repeated.Continues || repeated.Holder != again.Holder {
		t.Errorf("asked again: %+v, %v", repeated, err)
	}
	// A copy of that tab knows the same holder, and is too late with it.
	copied, err := f.service.Open(f.ctx, account, id, reopened(phone.Holder))
	if err != nil || copied.Continues {
		t.Errorf("a copied tab: %+v, %v", copied, err)
	}
	laptop := f.open(account, id)
	if laptop.Continues {
		t.Error("another browser knew something")
	}
	// Asked once more by the phone, the question is too late now.
	if late, err := f.service.Open(f.ctx, account, id, loaded); err != nil || late.Continues || late.Holder == *loaded.As {
		t.Errorf("asked again after the laptop: %+v, %v", late, err)
	}
	for name, page := range map[string]Page{
		"without the new one": {After: &laptop.Holder}, "without the old one": {As: &laptop.Holder},
		"no id": {After: &laptop.Holder, As: new(string)}, "another spelling": {After: &laptop.Holder, As: text(strings.ToUpper(uuid.NewString()))},
	} {
		before := f.open(account, id)
		page.After = swap(page.After, laptop.Holder, before.Holder)
		page.As = swap(page.As, laptop.Holder, before.Holder)
		if opened, err := f.service.Open(f.ctx, account, id, page); err != nil || opened.Continues || opened.Holder == before.Holder {
			t.Errorf("%s: %+v, %v", name, opened, err)
		}
	}
	laptop = f.open(account, id)
	for name, holder := range map[string]string{"the phone": phone.Holder, "the page before": copied.Holder, "nobody": "", "no id": "x", "a made-up one": uuid.NewString()} {
		if err := store(holder, 9, picked(2, "false")); !errors.Is(err, ErrHeldElsewhere) {
			t.Errorf("%s stores after the laptop took over: %v", name, err)
		}
		if _, err := f.service.Submit(f.ctx, account, id, Sheet{Holder: holder, Seq: 9}); !errors.Is(err, ErrHeldElsewhere) {
			t.Errorf("%s submits after the laptop took over: %v", name, err)
		}
	}
	if err := store(strings.ToUpper(laptop.Holder), 2, wrote(3, "نص تجريبي")); err != nil {
		t.Errorf("the laptop: %v", err)
	}
	// Back on the phone: what the laptop stored is newer than what the phone knew.
	back, err := f.service.Open(f.ctx, account, id, reopened(copied.Holder))
	if err != nil || back.Continues || back.Seq != 2 || back.Answers[testID(3)] != "نص تجريبي" {
		t.Errorf("back on the phone: %+v, %v", back, err)
	}

	// Submitted, it opens for nobody, and a page that lost it is told so first.
	if _, err := f.service.Submit(f.ctx, account, id, Sheet{Holder: back.Holder, Seq: 3}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Open(f.ctx, account, id, reopened(back.Holder)); !errors.Is(err, ErrSubmitted) {
		t.Errorf("opening a submitted attempt: %v", err)
	}
	if err := store(laptop.Holder, 4); !errors.Is(err, ErrHeldElsewhere) {
		t.Errorf("the laptop after the end: %v", err)
	}
	if err := store(back.Holder, 4); !errors.Is(err, ErrSubmitted) {
		t.Errorf("the phone after the end: %v", err)
	}
}

// dying is a service whose connection is cut at one step: before a statement is
// sent, or after it was done and before its answer arrived.
type dying struct {
	at    int
	after bool
	steps int
	cut   context.CancelFunc
}

type cutting struct{}

func (d *dying) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	d.steps++
	switch {
	case d.steps < d.at:
		return ctx
	case d.steps == d.at && d.after:
		return context.WithValue(ctx, cutting{}, true)
	}
	// Nothing goes out any more, also from code that goes on after a cut.
	d.cut()
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	return ctx
}

func (d *dying) TraceQueryEnd(ctx context.Context, conn *pgx.Conn, _ pgx.TraceQueryEndData) {
	if d.after && ctx.Value(cutting{}) != nil {
		d.cut()
		_ = conn.PgConn().Conn().Close()
	}
}

// killing does something again and again, and cuts it at each of its steps, until
// it was cut 100 times. do gets the service that dies and says whether it was told
// that all went well; check looks at what is there then.
func (f *fixture) killing(prepare func(), do func(context.Context, *Service) error, check func(told bool)) {
	f.Helper()
	killed := 0
	for killed < 100 {
		for _, after := range []bool{false, true} {
			for step := 1; ; step++ {
				prepare()
				d := &dying{at: step, after: after}
				settings, err := pgxpool.ParseConfig(testDSN)
				if err != nil {
					f.Fatal(err)
				}
				settings.MaxConns, settings.ConnConfig.Tracer = 1, d
				settings.ConnConfig.RuntimeParams["application_name"] = "dying"
				// Without a round trip that prepares a statement each statement is one step.
				settings.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
				pool, err := pgxpool.NewWithConfig(f.ctx, settings)
				if err != nil {
					f.Fatal(err)
				}
				service, err := NewService(pool)
				if err != nil {
					f.Fatal(err)
				}
				service.now = func() time.Time { return f.now }
				ctx, cut := context.WithCancel(f.ctx)
				d.cut = cut
				told := do(ctx, service) == nil
				cut()
				pool.Close()
				// The server takes a moment to see that nobody is there any more. Until then
				// it holds what the dead one had locked.
				for f.text(`SELECT count(*)::text FROM pg_stat_activity WHERE application_name = 'dying' AND datname = current_database()`) != "0" {
					time.Sleep(time.Millisecond)
				}
				check(told)
				if f.Failed() {
					f.Fatalf("killed at step %d, after it: %v", step, after)
				}
				if d.steps < step {
					break // It has no such step: all of them were tried.
				}
				killed++
			}
		}
	}
}

// SC-003: the API is killed at every step of storing. What it confirmed is there,
// and a request is stored as a whole or not at all.
func TestTheAPIDiesWhileItStores(t *testing.T) {
	f := newFixture(t)
	f.published("dies")
	account := f.student("dies")
	id := f.begun(account, "dies")
	holder := f.open(account, id).Holder
	seq, before, sent := 0, map[string]string{}, map[string]string{}
	confirmed := 0
	f.killing(func() {
		seq = f.count(`SELECT saved_seq FROM exam_attempts WHERE id = $1::uuid`, id) + 1
		before = f.stored(id)
	}, func(ctx context.Context, service *Service) error {
		text := fmt.Sprintf("نص تجريبي %d", seq)
		answers := []Answer{wrote(3, text), picked(1, testID(101+seq%3)), picked(2, "true")}
		sent = map[string]string{testID(3): text, testID(1): testID(101 + seq%3), testID(2): "true"}
		if seq%2 == 0 {
			answers[2] = Answer{Question: testID(2)}
			delete(sent, testID(2))
		}
		_, err := service.Store(ctx, account, id, Sheet{Holder: holder, Seq: seq, Answers: answers})
		return err
	}, func(told bool) {
		now, there := f.stored(id), f.count(`SELECT saved_seq FROM exam_attempts WHERE id = $1::uuid`, id) == seq
		if told && !there {
			t.Error("an answer was confirmed and is not there")
		}
		if there && !maps.Equal(now, sent) || !there && !maps.Equal(now, before) {
			t.Errorf("half a request is stored: %v", now)
		}
		if told {
			confirmed++
		}
	})
	if confirmed == 0 {
		t.Error("nothing was ever confirmed")
	}
}

// FR-027, FR-029, BR-E6: 30 seconds after the end, by the server's clock.
func TestTheEndOfTheTime(t *testing.T) {
	f := newFixture(t)
	f.published("ends")
	for name, end := range map[string]func(account, id, holder string) error{
		"the worker": func(string, string, string) error {
			_, err := f.service.EndOverdue(f.ctx)
			return err
		},
		"reading it": func(account, id, _ string) error {
			_, err := f.service.Attempt(f.ctx, account, id)
			return err
		},
		"the list": func(account, _, _ string) error {
			_, err := f.service.Mine(f.ctx, account)
			return err
		},
		"the exam": func(account, _, _ string) error {
			_, err := f.service.MineAt(f.ctx, account, "ends")
			return err
		},
		"starting": func(account, _, _ string) error {
			if _, _, err := f.begin(account, "ends"); err != nil && !errors.Is(err, ErrAwaitingGrading) {
				return err
			}
			return nil
		},
		"opening it": func(account, id, _ string) error {
			if _, err := f.service.Open(f.ctx, account, id, Page{}); err != nil && !errors.Is(err, ErrSubmitted) {
				return err
			}
			return nil
		},
		"an answer": func(account, id, holder string) error {
			if _, err := f.service.Store(f.ctx, account, id, Sheet{Holder: holder, Seq: 9, Answers: []Answer{picked(1, testID(102))}}); err != nil && !errors.Is(err, ErrSubmitted) {
				return err
			}
			return nil
		},
		"submitting": func(account, id, holder string) error {
			_, err := f.service.Submit(f.ctx, account, id, Sheet{Holder: holder, Seq: 9, Answers: []Answer{picked(1, testID(102))}})
			return err
		},
	} {
		account := f.student(strings.ReplaceAll(name, " ", "."))
		id := f.begun(account, "ends")
		holder := f.open(account, id).Holder
		started := f.now
		f.now = started.Add(20*time.Minute + 29*time.Second)
		stored, err := f.service.Store(f.ctx, account, id, Sheet{Holder: holder, Seq: 1, Answers: []Answer{picked(2, "true"), wrote(3, "نص تجريبي")}})
		if err != nil || stored.Seq != 1 || stored.RemainingMS != 0 {
			t.Errorf("%s: an answer after 29 seconds: %+v, %v", name, stored, err)
		}
		if name != "submitting" && name != "an answer" {
			if err := end(account, id, holder); err != nil || f.result(id) != "in_progress" {
				t.Errorf("%s after 29 seconds: %v, %s", name, err, f.result(id))
			}
			holder = f.text(`SELECT holder::text FROM exam_attempts WHERE id = $1::uuid`, id)
		}
		f.now = started.Add(20*time.Minute + 31*time.Second)
		if err := end(account, id, holder); err != nil {
			t.Errorf("%s after 31 seconds: %v", name, err)
		}
		// Submitted at the end itself, with what was stored: the last answer came too late.
		if got := f.result(id); got != "pending_grading deadline 1 1200" {
			t.Errorf("%s after 31 seconds: %s", name, got)
		}
		f.wantStored(id, name, map[string]string{testID(2): "true", testID(3): "نص تجريبي"})
	}
}

// FR-031, FR-034, FR-035: what submitting does.
func TestSubmitting(t *testing.T) {
	f := newFixture(t)
	f.short("auto")
	f.published("graded")
	account := f.student("submits")
	right, wrong := []Answer{picked(1, testID(102)), picked(2, "true")}, []Answer{picked(1, testID(101)), picked(2, "true")}
	for _, test := range []struct {
		slug    string
		answers []Answer
		want    string
	}{
		{"auto", wrong, "graded student 1 0 f 60"},
		{"auto", nil, "graded student 0 0 f 60"},
		{"auto", right, "graded student 2 0 t 60"},
		{"graded", append(slices.Clone(right), wrote(3, "نص تجريبي")), "pending_grading student 2 60"},
	} {
		id := f.begun(account, test.slug)
		holder := f.open(account, id).Holder
		f.now = f.now.Add(time.Minute)
		if test.answers != nil {
			if _, err := f.service.Store(f.ctx, account, id, Sheet{Holder: holder, Seq: 5, Answers: test.answers[:1]}); err != nil {
				t.Fatal(err)
			}
		}
		// A request that is older than what is stored ends nothing.
		if test.answers != nil {
			if view, err := f.service.Submit(f.ctx, account, id, Sheet{Holder: holder, Seq: 5}); err != nil || f.result(id) != "in_progress" {
				t.Errorf("an old submission: %+v, %v, %s", view, err, f.result(id))
			} else if _, runs := view.(Running); !runs {
				t.Errorf("after an old submission the attempt is %+v", view)
			}
		}
		// One that is refused ends nothing either: its student still has the time.
		if _, err := f.service.Submit(f.ctx, account, id, Sheet{Holder: holder, Seq: 6, Answers: []Answer{picked(9, "true")}}); err == nil || f.result(id) != "in_progress" {
			t.Errorf("a refused submission: %v, %s", err, f.result(id))
		}
		sheet := Sheet{Holder: holder, Seq: 6, Answers: test.answers}
		for range 2 {
			if _, err := f.service.Submit(f.ctx, account, id, sheet); err != nil {
				t.Fatal(err)
			}
			if got := f.result(id); got != test.want {
				t.Errorf("%s with %d answers: %s, want %s", test.slug, len(test.answers), got, test.want)
			}
			// Repeated after an hour, from any page, it changes nothing.
			f.now = f.now.Add(time.Hour)
			sheet = Sheet{Holder: uuid.NewString(), Seq: 7, Answers: wrong}
		}
	}

	// An essay without an answer has a row with 0 points, so an admin sees all of them.
	exam := f.published("empty")
	f.put(exam, essay(4, 3))
	exam = f.must(f.service.OfSeries(f.ctx, exam.Series.ID))
	f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""))
	id := f.begun(account, "empty")
	if _, err := f.service.Submit(f.ctx, account, id, Sheet{Holder: f.open(account, id).Holder, Seq: 1, Answers: []Answer{wrote(3, "نص تجريبي")}}); err != nil {
		t.Fatal(err)
	}
	if got := f.text(`SELECT string_agg(concat_ws(' ', right(question_id::text, 1), essay IS NOT NULL, points), ', ' ORDER BY question_id) FROM attempt_answers WHERE attempt_id = $1::uuid`, id); got != "3 t, 4 f 0" {
		t.Errorf("the essays are %s", got)
	}
}

// The student, the worker and a reading in the same moment: one of them submits.
func TestThreeEndAnAttemptAtOnce(t *testing.T) {
	f := newFixture(t)
	f.published("race")
	for round := range 25 {
		account := f.student(fmt.Sprintf("race%d", round))
		id := f.begun(account, "race")
		holder := f.open(account, id).Holder
		started := f.now
		// Every other round the student is in time.
		f.now = started.Add(20*time.Minute + 29*time.Second + time.Duration(round%2)*2*time.Second)
		var all sync.WaitGroup
		for range 3 {
			all.Go(func() {
				if _, err := f.service.Submit(f.ctx, account, id, Sheet{Holder: holder, Seq: 1, Answers: []Answer{picked(1, testID(102))}}); err != nil {
					t.Errorf("submitting: %v", err)
				}
			})
			all.Go(func() {
				if _, err := f.service.EndOverdue(f.ctx); err != nil {
					t.Errorf("the worker: %v", err)
				}
			})
			all.Go(func() {
				view, err := f.service.Attempt(f.ctx, account, id)
				if _, runs := view.(Running); err != nil || runs && round%2 == 1 {
					t.Errorf("reading: %+v, %v", view, err)
				}
			})
		}
		all.Wait()
		want := "pending_grading student 1 1229"
		if round%2 == 1 {
			want = "pending_grading deadline 0 1200"
		}
		if got := f.result(id); got != want {
			t.Errorf("round %d: %s, want %s", round, got, want)
		}
		if n := f.count(`SELECT version FROM exam_attempts WHERE id = $1::uuid`, id); n != 2 {
			t.Errorf("round %d: submitted %d times", round, n-1)
		}
	}
}

// SC-003: the worker is killed at every step. The attempt is submitted as a whole
// or runs, and the next turn submits it.
func TestTheWorkerDiesWhileItEnds(t *testing.T) {
	f := newFixture(t)
	f.published("killed")
	account, id := "", ""
	n := 0
	f.killing(func() {
		n++
		account = f.student(fmt.Sprintf("killed%d", n))
		id = f.begun(account, "killed")
		if _, err := f.service.Store(f.ctx, account, id, Sheet{Holder: f.open(account, id).Holder, Seq: 1, Answers: []Answer{picked(1, testID(102))}}); err != nil {
			t.Fatal(err)
		}
		f.now = f.now.Add(time.Hour)
	}, func(ctx context.Context, service *Service) error {
		_, err := service.EndOverdue(ctx)
		return err
	}, func(told bool) {
		const whole = "pending_grading deadline 1 1200"
		if got := f.result(id); got != whole && (told || got != "in_progress") {
			t.Errorf("the attempt is %s", got)
		}
		if _, err := f.service.EndOverdue(f.ctx); err != nil || f.result(id) != whole {
			t.Errorf("the next turn: %v, %s", err, f.result(id))
		}
		f.wantStored(id, "the next turn", map[string]string{testID(1): testID(102), testID(3): "-"})
	})
}

// 200 attempts end in the same second while the worker was away for an hour, some of
// students who are stopped or who deleted their account meanwhile. One that cannot be
// ended does not hold up the others.
func TestTwoHundredEndAtOnce(t *testing.T) {
	f := newFixture(t)
	exam := f.published("many")
	version := f.text(`SELECT published_version_id::text FROM exams WHERE id = $1::uuid`, exam.ID)
	f.exec(`WITH students AS (
			INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
			SELECT n || '@example.org', n || '@example.org', 'STUDENT', (CASE WHEN n % 10 = 0 THEN 'SUSPENDED' ELSE 'ACTIVE' END)::account_status, 'محمد أحمد السيد', now()
			  FROM generate_series(1, 200) n RETURNING id)
		INSERT INTO exam_attempts (exam_id, version_id, account_id, started_at, deadline_at, pass_pct, question_order)
		SELECT $1::uuid, $2::uuid, id, $3, $4, 60, '[]' FROM students`, exam.ID, version, f.now, f.now.Add(20*time.Minute))
	f.exec(`INSERT INTO attempt_answers (attempt_id, question_id, choice) SELECT id, $1::uuid, 'true' FROM exam_attempts`, testID(2))
	broken := f.text(`SELECT id::text FROM exam_attempts ORDER BY id LIMIT 1`)
	f.exec(`UPDATE exam_attempts SET question_order = '[{"id": 5}]' WHERE id = $1::uuid`, broken)
	if ended, err := f.service.EndOverdue(f.ctx); ended != 0 || err != nil {
		t.Errorf("before the end: %d, %v", ended, err)
	}

	f.now = f.now.Add(80 * time.Minute)
	began := time.Now()
	var both sync.WaitGroup
	var count [2]int
	for i := range count {
		both.Go(func() { count[i], _ = f.service.EndOverdue(f.ctx) })
	}
	both.Wait()
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("200 attempts took %s", took)
	}
	if count[0]+count[1] != 199 {
		t.Errorf("two workers ended %d and %d", count[0], count[1])
	}
	if n := f.count(`SELECT count(*) FROM exam_attempts WHERE status = 'pending_grading' AND submitted_at = deadline_at AND submitted_by = 'deadline' AND auto_points = 1 AND version = 2`); n != 199 {
		t.Errorf("%d attempts are submitted", n)
	}
	if ended, err := f.service.EndOverdue(f.ctx); ended != 0 || err == nil || strings.Contains(err.Error(), "سؤال") {
		t.Errorf("one that cannot be read: %d, %v", ended, err)
	}
	f.exec(`UPDATE exam_attempts SET question_order = '[]' WHERE id = $1::uuid`, broken)
	if ended, err := f.service.EndOverdue(f.ctx); ended != 1 || err != nil {
		t.Errorf("repaired: %d, %v", ended, err)
	}
}
