//go:build integration

package exams

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// essays is an exam with two essays of 5 points beside a question of each other
// kind: 12 points, and 8 pass.
func (f *fixture) essays(slug string) Exam {
	f.Helper()
	exam := f.must(f.service.Create(f.ctx, f.first, f.series(slug)))
	exam = f.put(f.settings(exam), choice(1), trueFalse(2), essay(3, 5), essay(4, 5))
	return f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""))
}

// submitted is an attempt that its student ended, a minute after it began.
func (f *fixture) submitted(account, slug string, answers ...Answer) string {
	f.Helper()
	id := f.begun(account, slug)
	holder := f.open(account, id).Holder
	f.now = f.now.Add(time.Minute)
	if _, err := f.service.Submit(f.ctx, account, id, Sheet{Holder: holder, Seq: 1, Answers: answers}); err != nil {
		f.Fatalf("submitting is refused: %v", err)
	}
	return id
}

func (f *fixture) read(id string) Whole {
	f.Helper()
	whole, err := f.service.Whole(f.ctx, f.first.AccountID, id)
	if err != nil {
		f.Fatalf("reading an attempt is refused: %v", err)
	}
	return whole
}

// marked is a step of grading that a test only needs.
func (f *fixture) marked(whole Whole, err error) Whole {
	f.Helper()
	if err != nil {
		f.Fatalf("grading is refused: %v", err)
	}
	return whole
}

func gave(question, points int, comment string) Scoring {
	scoring := Scoring{Question: testID(question), Points: &points}
	if comment != "" {
		scoring.Comment = &comment
	}
	return scoring
}

// score gives points to both essays, as the page does: one after the other.
func (f *fixture) score(whole Whole, third, fourth int) Whole {
	f.Helper()
	whole = f.marked(f.service.Score(f.ctx, f.first, whole.ID, whole.Version, gave(3, third, "[تعليق المصحح]")))
	return f.marked(f.service.Score(f.ctx, f.first, whole.ID, whole.Version, gave(4, fourth, "")))
}

// asStudent is what the student sees of an attempt, as it goes out.
func (f *fixture) asStudent(account, id string) string {
	f.Helper()
	view, err := f.service.Attempt(f.ctx, account, id)
	if err != nil {
		f.Fatal(err)
	}
	encoded, err := json.Marshal(view)
	if err != nil {
		f.Fatal(err)
	}
	return string(encoded)
}

func both(third, fourth string) []Answer {
	return []Answer{picked(1, testID(102)), picked(2, "true"), wrote(3, third), wrote(4, fourth)}
}

// SC-008 and scenarios 1 to 3 of US8: from the list to the result.
func TestGradingAnAttempt(t *testing.T) {
	f := newFixture(t)
	exam := f.essays("graded")
	account := f.student("graded")
	id := f.submitted(account, "graded", both("نص تجريبي 3", "نص تجريبي 4")...)
	submitted := f.now

	list, err := f.service.Grading(f.ctx, f.first.AccountID, 1)
	if err != nil || list.Total != 1 || len(list.Data) != 1 {
		t.Fatalf("the list is %+v, %v", list, err)
	}
	row := list.Data[0]
	if row.ID != id || row.Student != (StudentRef{ID: account, Name: "محمد أحمد السيد"}) || row.Series.Title != "سلسلة تجريبية" || *row.Series.ID != exam.Series.ID ||
		row.Number != 1 || row.Attempts != 3 || row.State != StateWaiting || !row.SubmittedAt.Equal(submitted) || *row.SubmittedBy != byStudent ||
		*row.Auto != (Score{2, 2}) || row.Points != nil || row.Total != 12 || row.Percent != nil || row.Passed != nil || row.GradedBy != nil || row.Reopened || row.Own {
		t.Errorf("the row is %+v", row)
	}

	whole := f.read(id)
	if len(whole.Questions) != 4 || whole.PassPct != 60 || whole.Notice != nil || whole.GradedAt != nil {
		t.Fatalf("the attempt is %+v", whole)
	}
	for i, question := range whole.Questions {
		if question.Question.ID != testID(i+1) || question.Points != nil || question.Comment != nil {
			t.Errorf("question %d is %+v", i+1, question)
		}
	}
	if *whole.Questions[0].Mine != testID(102) || *whole.Questions[2].Mine != "نص تجريبي 3" || *whole.Questions[2].Question.Notes != "[نقاط الإجابة النموذجية]" {
		t.Errorf("the answers are %+v", whole.Questions)
	}

	waiting := f.asStudent(account, id)
	first := f.marked(f.service.Score(f.ctx, f.first, id, whole.Version, gave(3, 4, "  [تعليق المصحح]\n")))
	if got := first.Questions[2]; *got.Points != 4 || *got.Comment != "[تعليق المصحح]" || first.Version != whole.Version+1 || first.Points != nil {
		t.Errorf("after one score: %+v", first)
	}
	// Closed and opened again, the points are there, and the student sees nothing (FR-038).
	if got := f.read(id); *got.Questions[2].Points != 4 || got.Questions[3].Points != nil {
		t.Errorf("read again: %+v", got.Questions)
	}
	if got := f.asStudent(account, id); got != waiting {
		t.Errorf("the student sees something of the grading: %s", got)
	}

	if _, err := f.service.Release(f.ctx, f.first, id, first.Version, 6); !errors.Is(err, ErrNotAllScored) {
		t.Errorf("released with one essay open: %v", err)
	}
	second := f.marked(f.service.Score(f.ctx, f.second, id, first.Version, gave(4, 2, "")))
	for _, total := range []int{7, 9, 0} {
		if _, err := f.service.Release(f.ctx, f.first, id, second.Version, total); !errors.Is(err, ErrTotalChanged) {
			t.Errorf("released with the total %d: %v", total, err)
		}
	}
	if got := f.asStudent(account, id); got != waiting {
		t.Errorf("a refused release shows something: %s", got)
	}

	f.now = f.now.Add(time.Hour)
	released := f.marked(f.service.Release(f.ctx, f.second, id, second.Version, 8))
	if released.State != StateGraded || *released.Points != 8 || released.Total != 12 || *released.Percent != 66 || !*released.Passed ||
		*released.GradedBy != "محمد أحمد السيد" || !released.GradedAt.Equal(f.now) {
		t.Errorf("released: %+v", released)
	}
	if got := f.text(`SELECT concat_ws(' ', status, auto_points, essay_points, passed, release, graded_by = $2::uuid, graded_at = $3) FROM exam_attempts WHERE id = $1::uuid`,
		id, f.second.AccountID, f.now); got != "graded 2 6 t 1 t t" {
		t.Errorf("the row says %s", got)
	}
	view, err := f.service.Attempt(f.ctx, account, id)
	graded, is := view.(Graded)
	if err != nil || !is || graded.Points != 8 || !graded.Passed || *graded.Essays != (Score{6, 10}) || *graded.EssayMarks[0].Comment != "[تعليق المصحح]" || graded.Review == nil {
		t.Errorf("the student sees %+v, %v", view, err)
	}
	if list, err := f.service.Grading(f.ctx, f.first.AccountID, 1); err != nil || list.Total != 0 || list.Data == nil || len(list.Data) != 0 {
		t.Errorf("after it the list is %+v, %v", list, err)
	}
	if _, err := f.service.Score(f.ctx, f.first, id, released.Version, gave(3, 5, "")); !errors.Is(err, content.ErrStateTransition) {
		t.Errorf("points after the release: %v", err)
	}
	if _, err := f.service.Release(f.ctx, f.first, id, released.Version, 8); !errors.Is(err, content.ErrStateTransition) {
		t.Errorf("a second release: %v", err)
	}
}

// FR-038: whole points from 0 to the most, for an essay of this attempt.
func TestThePointsOfAnEssay(t *testing.T) {
	f := newFixture(t)
	f.essays("points")
	id := f.submitted(f.student("points"), "points", both("نص تجريبي", "")...)
	whole := f.read(id)
	if got := whole.Questions[3]; got.Mine != nil || *got.Points != 0 {
		t.Errorf("an essay that was left empty is %+v", got)
	}
	long := strings.Repeat("ح", 1000)
	for _, test := range []struct {
		name    string
		scoring Scoring
		field   string
		code    string
	}{
		{"below nothing", gave(3, -1, ""), "points", content.CodeInvalid},
		{"above the most", gave(3, 6, ""), "points", content.CodeInvalid},
		{"a comment that is too long", gave(3, 5, long+"ح"), "comment", content.CodeTooLong},
		{"a null in the comment", gave(3, 5, "نص\x00"), "comment", content.CodeInvalid},
		{"a question with options", gave(1, 1, ""), "question", content.CodeInvalid},
		{"true or false", gave(2, 0, ""), "question", content.CodeInvalid},
		{"a question of another exam", gave(9, 1, ""), "question", content.CodeInvalid},
		{"no question", Scoring{}, "question", content.CodeInvalid},
	} {
		var refusal *content.FieldError
		if _, err := f.service.Score(f.ctx, f.first, id, whole.Version, test.scoring); !errors.As(err, &refusal) || refusal.Field != test.field || refusal.Code != test.code {
			t.Errorf("%s: %v", test.name, err)
		}
	}
	if got := f.read(id); got.Version != whole.Version || got.Questions[2].Points != nil {
		t.Errorf("a refused score changed the attempt: %+v", got)
	}

	whole = f.marked(f.service.Score(f.ctx, f.first, id, whole.Version, gave(3, 5, long)))
	if got := f.marked(f.service.Score(f.ctx, f.first, id, whole.Version, gave(3, 5, long))); got.Version != whole.Version {
		t.Error("the same points again raise the version")
	}
	// Points and comment can be taken back, and then the result waits again.
	whole = f.marked(f.service.Score(f.ctx, f.first, id, whole.Version, Scoring{Question: testID(3)}))
	if got := whole.Questions[2]; got.Points != nil || got.Comment != nil {
		t.Errorf("taken back: %+v", got)
	}
	if _, err := f.service.Release(f.ctx, f.first, id, whole.Version, 2); !errors.Is(err, ErrNotAllScored) {
		t.Errorf("released after the points were taken back: %v", err)
	}
	// 0 is a score, and an empty essay has it beforehand (D16, Q15).
	whole = f.marked(f.service.Score(f.ctx, f.first, id, whole.Version, gave(3, 0, "")))
	if released := f.marked(f.service.Release(f.ctx, f.first, id, whole.Version, 2)); *released.Passed || *released.Percent != 16 {
		t.Errorf("released with nothing for the essays: %+v", released)
	}
	for _, unknown := range []string{uuid.NewString(), "x", ""} {
		if _, err := f.service.Score(f.ctx, f.first, unknown, 1, gave(3, 1, "")); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("the attempt %q: %v", unknown, err)
		}
		if _, err := f.service.Whole(f.ctx, f.first.AccountID, unknown); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("reading the attempt %q: %v", unknown, err)
		}
	}
}

// Nobody reads along: an attempt that runs shows an admin only when it ends.
func TestAnAttemptThatRunsIsNotShown(t *testing.T) {
	f := newFixture(t)
	f.essays("runs")
	account := f.student("runs")
	id := f.begun(account, "runs")
	if _, err := f.service.Store(f.ctx, account, id, Sheet{Holder: f.open(account, id).Holder, Seq: 1, Answers: both("نص تجريبي", "")}); err != nil {
		t.Fatal(err)
	}
	ends := f.now.Add(20 * time.Minute)
	for _, after := range []time.Duration{0, 20*time.Minute + Grace} {
		f.now = ends.Add(after - 20*time.Minute)
		var running *RunningError
		if whole, err := f.service.Whole(f.ctx, f.first.AccountID, id); !errors.As(err, &running) || !running.Ends.Equal(ends) || whole.ID != "" || whole.Questions != nil {
			t.Errorf("after %v an admin gets %+v, %v", after, whole, err)
		}
		if _, err := f.service.Score(f.ctx, f.first, id, 1, gave(3, 1, "")); !errors.As(err, &running) {
			t.Errorf("after %v points: %v", after, err)
		}
		if _, err := f.service.Reopen(f.ctx, f.first, id, 1); !errors.As(err, &running) {
			t.Errorf("after %v taken back: %v", after, err)
		}
	}
	// The worker is away, and the time is over: reading ends it.
	f.now = f.now.Add(time.Second)
	if whole := f.read(id); whole.State != StateWaiting || *whole.SubmittedBy != byDeadline || *whole.Questions[3].Points != 0 {
		t.Errorf("after the end an admin gets %+v", whole)
	}
}

// Scenario 4 of US8: one release, whatever two admins do in the same moment, and
// no score in between (SC-008).
func TestTwoAdminsGradeOneAttempt(t *testing.T) {
	f := newFixture(t)
	f.essays("two")
	for round := range 20 {
		account := f.student(fmt.Sprintf("two%d", round))
		id := f.submitted(account, "two", both("نص تجريبي", "نص تجريبي")...)
		whole := f.score(f.read(id), 3, 3)
		errs := make([]error, 3)
		var all sync.WaitGroup
		for i, do := range []func() error{
			func() error { _, err := f.service.Release(f.ctx, f.first, id, whole.Version, 8); return err },
			func() error { _, err := f.service.Release(f.ctx, f.second, id, whole.Version, 8); return err },
			func() error {
				_, err := f.service.Score(f.ctx, f.second, id, whole.Version, gave(3, 0, ""))
				return err
			},
		} {
			all.Go(func() { errs[i] = do() })
		}
		all.Wait()
		done := 0
		for _, err := range errs {
			if err == nil {
				done++
			} else if !errors.Is(err, content.ErrEditConflict) {
				t.Errorf("round %d: %v", round, err)
			}
		}
		row := f.text(`SELECT concat_ws(' ', status, essay_points, passed, release, version) FROM exam_attempts WHERE id = $1::uuid`, id)
		released := fmt.Sprintf("graded 6 t 1 %d", whole.Version+1)
		scored := fmt.Sprintf("pending_grading 0 %d", whole.Version+1)
		if done != 1 || (errs[2] != nil) != (row == released) || (errs[2] == nil) != (row == scored) {
			t.Errorf("round %d: %v, and the row says %s", round, errs, row)
		}
		if n := f.count(`SELECT count(*) FROM audit_events WHERE target_id = $1 AND action = 'ATTEMPT_RELEASED'`, id); (n == 1) != (row == released) || n > 1 {
			t.Errorf("round %d: %d releases in the audit log", round, n)
		}
	}
	// The one who was late reads who was faster.
	f.exec(`UPDATE accounts SET display_name = 'أدمن تجريبي ثاني' WHERE id = $1::uuid`, f.second.AccountID)
	id := f.submitted(f.student("late"), "two", both("نص تجريبي", "نص تجريبي")...)
	whole := f.score(f.read(id), 1, 1)
	f.marked(f.service.Release(f.ctx, f.second, id, whole.Version, 4))
	if _, err := f.service.Release(f.ctx, f.first, id, whole.Version, 4); !errors.Is(err, content.ErrEditConflict) || *f.read(id).GradedBy != "أدمن تجريبي ثاني" {
		t.Errorf("the second release: %v, graded by %s", err, *f.read(id).GradedBy)
	}
}

// Scenario 5 of US8, FR-040.
func TestTakingAResultBack(t *testing.T) {
	f := newFixture(t)
	f.essays("back")
	account := f.student("back")
	id := f.submitted(account, "back", both("نص تجريبي", "نص تجريبي")...)
	whole := f.score(f.read(id), 5, 5)
	if _, err := f.service.Reopen(f.ctx, f.first, id, whole.Version); !errors.Is(err, content.ErrStateTransition) {
		t.Errorf("one that waits was taken back: %v", err)
	}
	whole = f.marked(f.service.Release(f.ctx, f.first, id, whole.Version, 12))
	if _, err := f.service.Reopen(f.ctx, f.first, id, whole.Version-1); !errors.Is(err, content.ErrEditConflict) {
		t.Errorf("taken back from an old page: %v", err)
	}
	if _, _, err := f.begin(account, "back"); !errors.Is(err, ErrAlreadyPassed) {
		t.Errorf("a start after passing: %v", err)
	}

	f.now = f.now.Add(time.Minute)
	whole = f.marked(f.service.Reopen(f.ctx, f.second, id, whole.Version))
	if whole.State != StateWaiting || !whole.Reopened || whole.Points != nil || whole.Passed != nil || whole.GradedBy != nil || whole.GradedAt != nil ||
		*whole.Questions[2].Points != 5 || *whole.Questions[2].Comment != "[تعليق المصحح]" {
		t.Errorf("taken back: %+v", whole)
	}
	view, err := f.service.Attempt(f.ctx, account, id)
	waiting, is := view.(Waiting)
	if err != nil || !is || !waiting.Reopened {
		t.Errorf("the student sees %+v, %v", view, err)
	}
	if text := f.asStudent(account, id); strings.Contains(text, "تعليق") || strings.Contains(text, "سؤال") {
		t.Errorf("the student sees something of the old result: %s", text)
	}
	mine, err := f.service.MineAt(f.ctx, account, "back")
	if err != nil || mine.State != StandingWaiting || mine.Best != nil {
		t.Errorf("the exam counts as %+v, %v", mine, err)
	}
	if _, _, err := f.begin(account, "back"); !errors.Is(err, ErrAwaitingGrading) {
		t.Errorf("a start while it is looked at again: %v", err)
	}

	// Released again, with other points: a second release and another verdict.
	whole = f.marked(f.service.Score(f.ctx, f.second, id, whole.Version, gave(3, 0, "")))
	whole = f.marked(f.service.Release(f.ctx, f.second, id, whole.Version, 7))
	if whole.Reopened || *whole.Passed || f.text(`SELECT concat_ws(' ', release, reopened_at IS NULL) FROM exam_attempts WHERE id = $1::uuid`, id) != "2 t" {
		t.Errorf("released again: %+v", whole)
	}

	// While another attempt runs or waits it is refused; a graded one is not in the way.
	other := f.begun(account, "back")
	holder := f.open(account, other).Holder
	if _, err := f.service.Reopen(f.ctx, f.first, id, whole.Version); !errors.Is(err, ErrAnotherAttemptOpen) {
		t.Errorf("another one runs: %v", err)
	}
	if _, err := f.service.Submit(f.ctx, account, other, Sheet{Holder: holder, Seq: 1, Answers: both("نص تجريبي", "")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Reopen(f.ctx, f.first, id, whole.Version); !errors.Is(err, ErrAnotherAttemptOpen) {
		t.Errorf("another one waits: %v", err)
	}
	second := f.marked(f.service.Score(f.ctx, f.first, other, f.read(other).Version, gave(3, 1, "")))
	f.marked(f.service.Release(f.ctx, f.first, other, second.Version, 3))
	whole = f.marked(f.service.Reopen(f.ctx, f.first, id, whole.Version))
	f.marked(f.service.Release(f.ctx, f.first, id, whole.Version, 7))

	// The time of the other one is over, and the worker is away. Without essays it
	// is graded with its end, and then nothing is in the way.
	plain := f.essays("plain")
	old := f.submitted(account, "plain", both("نص تجريبي", "")...)
	done := f.marked(f.service.Score(f.ctx, f.first, old, f.read(old).Version, gave(3, 1, "")))
	done = f.marked(f.service.Release(f.ctx, f.first, old, done.Version, 3))
	plain = f.must(f.service.RemoveQuestion(f.ctx, f.first, plain.ID, plain.Version, testID(3)))
	plain = f.must(f.service.RemoveQuestion(f.ctx, f.first, plain.ID, plain.Version, testID(4)))
	f.must(f.service.Publish(f.ctx, f.first, plain.ID, plain.Version, ""))
	auto := f.begun(account, "plain")
	f.now = f.now.Add(time.Hour)
	f.marked(f.service.Reopen(f.ctx, f.first, old, done.Version))
	if _, err := f.service.Reopen(f.ctx, f.first, auto, f.read(auto).Version); !errors.Is(err, ErrNothingToGrade) {
		t.Errorf("one without essays was taken back: %v", err)
	}
}

// Taken back in the moment of a start: one of the two, never both, and the
// student never hears of an error (BR-E12).
func TestTakingBackInTheMomentOfAStart(t *testing.T) {
	f := newFixture(t)
	f.essays("moment")
	started, taken := 0, 0
	for round := range 30 {
		account := f.student(fmt.Sprintf("moment%d", round))
		id := f.submitted(account, "moment", both("نص تجريبي", "")...)
		whole := f.marked(f.service.Score(f.ctx, f.first, id, f.read(id).Version, gave(3, 0, "")))
		whole = f.marked(f.service.Release(f.ctx, f.first, id, whole.Version, 2))
		var all sync.WaitGroup
		var begin, back error
		all.Go(func() { _, _, begin = f.begin(account, "moment") })
		all.Go(func() { _, back = f.service.Reopen(f.ctx, f.first, id, whole.Version) })
		all.Wait()
		switch {
		case begin == nil && errors.Is(back, ErrAnotherAttemptOpen):
			started++
		case back == nil && errors.Is(begin, ErrAwaitingGrading):
			taken++
		default:
			t.Errorf("round %d: the start says %v, taking back says %v", round, begin, back)
		}
		if n := f.count(`SELECT count(*) FROM exam_attempts WHERE account_id = $1::uuid AND status <> 'graded'`, account); n != 1 {
			t.Errorf("round %d: %d attempts are open", round, n)
		}
	}
	t.Logf("%d starts and %d taken back", started, taken)
}

// Research R13: a student who became an admin.
func TestNobodyGradesTheirOwnAttempt(t *testing.T) {
	f := newFixture(t)
	f.essays("own")
	account := f.student("own")
	id := f.submitted(account, "own", both("نص تجريبي", "نص تجريبي")...)
	f.exec(`UPDATE accounts SET role = 'ADMIN' FROM (SELECT set_config('alshimy.admin_list_change', 'on', true)) allowed WHERE id = $1::uuid`, account)
	self := content.Actor{AccountID: account}
	whole, err := f.service.Whole(f.ctx, account, id)
	if err != nil || !whole.Own {
		t.Fatalf("the own attempt is %+v, %v", whole, err)
	}
	if list, err := f.service.Grading(f.ctx, account, 1); err != nil || !list.Data[0].Own {
		t.Errorf("the list is %+v, %v", list, err)
	}
	refusedEverywhere := func(version int) {
		t.Helper()
		if _, err := f.service.Score(f.ctx, self, id, version, gave(3, 5, "")); !errors.Is(err, ErrOwnAttempt) {
			t.Errorf("own points: %v", err)
		}
		if _, err := f.service.Release(f.ctx, self, id, version, 12); !errors.Is(err, ErrOwnAttempt) {
			t.Errorf("an own release: %v", err)
		}
		if _, err := f.service.Reopen(f.ctx, self, id, version); !errors.Is(err, ErrOwnAttempt) {
			t.Errorf("the own result taken back: %v", err)
		}
	}
	refusedEverywhere(whole.Version)
	whole = f.score(f.read(id), 1, 1)
	whole = f.marked(f.service.Release(f.ctx, f.first, id, whole.Version, 4))
	refusedEverywhere(whole.Version)
}

// FR-038: the oldest first, 50 on a page, from every exam, also a closed one and
// one whose series is gone.
func TestTheOrderOfWhatWaits(t *testing.T) {
	f := newFixture(t)
	exam, gone := f.essays("order"), f.essays("gone")
	begun := f.now
	var want []string
	for i := range 53 {
		account := f.student(fmt.Sprintf("order%d", i))
		of := exam
		if i == 1 {
			of = gone
		}
		id := f.attempt(of, account, "pending_grading")
		// Every second one was submitted before the one that is next to it.
		f.exec(`UPDATE exam_attempts SET submitted_at = $2, started_at = $3 WHERE id = $1::uuid`, id, begun.Add(time.Duration(i^1)*time.Second), begun.Add(-time.Hour))
		want = append(want, id)
	}
	for i := 0; i+1 < len(want); i += 2 {
		want[i], want[i+1] = want[i+1], want[i]
	}
	f.attempt(exam, f.student("graded"), "passed")
	f.attempt(exam, f.student("running"), "in_progress")
	f.must(f.service.Close(f.ctx, f.first, exam.ID, exam.Version))
	f.exec(`UPDATE series SET deleted_at = now(), deleted_by = $2::uuid WHERE id = $1::uuid`, gone.Series.ID, f.first.AccountID)
	f.exec(`DELETE FROM series WHERE id = $1::uuid`, gone.Series.ID)

	var got []string
	for page, rows := range map[int]int{0: 50, 1: 50, 2: 3, 3: 0, -5: 50, 1 << 40: 0} {
		list, err := f.service.Grading(f.ctx, f.first.AccountID, page)
		if err != nil || list.Total != 53 || list.PageSize != 50 || len(list.Data) != rows {
			t.Fatalf("page %d has %d rows of %d, %v", page, len(list.Data), list.Total, err)
		}
	}
	for page := range 2 {
		list, err := f.service.Grading(f.ctx, f.first.AccountID, page+1)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range list.Data {
			got = append(got, row.ID)
			if row.ID == want[0] && (row.Series.ID != nil || row.Series.Title != "سلسلة تجريبية") {
				t.Errorf("an attempt whose series is gone is %+v", row)
			}
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("the order is %v, not %v", got, want)
	}
}

// FR-045, FR-046: who did it, when, both totals, and no word.
func TestTheAuditLogOfGrading(t *testing.T) {
	f := newFixture(t)
	exam := f.essays("audit")
	account := f.student("audit")
	id := f.submitted(account, "audit", both("نص تجريبي", "نص تجريبي")...)
	whole := f.score(f.read(id), 3, 3)
	whole = f.marked(f.service.Release(f.ctx, f.first, id, whole.Version, 8))
	whole = f.marked(f.service.Reopen(f.ctx, f.second, id, whole.Version))
	whole = f.marked(f.service.Score(f.ctx, f.second, id, whole.Version, gave(3, 1, "[تعليق آخر]")))
	f.marked(f.service.Release(f.ctx, f.second, id, whole.Version, 6))
	f.wantAudits(id, "ATTEMPT_SCORED", "ATTEMPT_SCORED", "ATTEMPT_RELEASED", "ATTEMPT_REOPENED", "ATTEMPT_SCORED", "ATTEMPT_RELEASED")
	for _, test := range []struct{ action, want string }{
		{"ATTEMPT_SCORED", `[null, 3] [null, 3] [3, 1]`},
		{"ATTEMPT_RELEASED", `[null, 8] [null, 6]`},
		{"ATTEMPT_REOPENED", `[8, null]`},
	} {
		if got := f.text(`SELECT string_agg(metadata ->> 'points', ' ' ORDER BY occurred_at, id) FROM audit_events WHERE target_id = $1 AND action = $2`, id, test.action); got != test.want {
			t.Errorf("%s says the points %s, not %s", test.action, got, test.want)
		}
	}
	if n := f.count(`SELECT count(*) FROM audit_events WHERE target_id = $1 AND target_type = 'EXAM_ATTEMPT' AND metadata ->> 'exam' = $2
		AND actor_account_id = CASE WHEN target_revision <= 5 THEN $3::uuid ELSE $4::uuid END`, id, exam.ID, f.first.AccountID, f.second.AccountID); n != 6 {
		t.Errorf("%d of 6 entries say whose, which exam and which state", n)
	}
	log := f.text(`SELECT string_agg(to_jsonb(e)::text, ' ') FROM audit_events e`)
	for _, word := range []string{"نص تجريبي", "تعليق", "محمد", "audit@example.com", "سؤال", account} {
		if strings.Contains(log, word) {
			t.Errorf("the audit log says %q", word)
		}
	}
}
