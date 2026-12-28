package exams

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// What a student gets to see. This is the only file that builds an answer to one,
// field by field: a type of the stored question is never written into an answer,
// because it holds the right answer and the notes (FR-032, research R11). Paper
// and Reviewed are the only two shapes with the text of a question, and Reviewed
// is the only one with a right answer. TestTheShapesOfAStudent compares every
// name here with contracts/http-api.md.

// Named is the series of an exam. Slug is nil when it is not public now.
type Named struct {
	Title string  `json:"title"`
	Slug  *string `json:"slug"`
}

// Paper is the exam in front of the student while the attempt runs.
type Paper struct {
	Holder string `json:"holder"`
	// Continues: nobody held the attempt since the page that asks.
	Continues   bool    `json:"continues"`
	Seq         int     `json:"seq"`
	RemainingMS int64   `json:"remaining_ms"`
	DurationMin int     `json:"duration_min"`
	Series      Named   `json:"series"`
	Questions   []Asked `json:"questions"`
	// Answers are the own ones that are stored, by the id of the question.
	Answers map[string]string `json:"answers"`
}

// Asked is a question without anything that belongs to its answer.
type Asked struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Text      string   `json:"text"`
	Points    int      `json:"points"`
	Options   []Choice `json:"options,omitempty"`
	MaxLength *int     `json:"max_length,omitempty"`
}

type Choice struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

func choicesOf(question Question) []Choice {
	var choices []Choice
	for _, option := range question.Options {
		choices = append(choices, Choice{ID: option.ID, Text: option.Text})
	}
	return choices
}

func paperOf(a *attempt, series Named, answers map[string]given, now time.Time) Paper {
	paper := Paper{
		Seq: a.seq, RemainingMS: remaining(a.deadlineAt, now), DurationMin: int(a.deadlineAt.Sub(a.startedAt).Minutes()),
		Series: series, Questions: []Asked{}, Answers: map[string]string{},
	}
	for _, question := range a.inOrder() {
		paper.Questions = append(paper.Questions, Asked{
			ID: question.ID, Kind: question.Kind, Text: question.Text, Points: question.value(),
			Options: choicesOf(question), MaxLength: question.MaxLength,
		})
		if answer := answers[question.ID].text(); answer != nil {
			paper.Answers[question.ID] = *answer
		}
	}
	return paper
}

func (g given) text() *string {
	if g.essay != nil {
		return g.essay
	}
	return g.choice
}

// The states of an attempt as its student sees it.
const (
	StateRunning = "running"
	StateWaiting = "waiting"
	StateGraded  = "graded"
)

// The states of an exam for one student.
const (
	StandingOpen       = "open"
	StandingRunning    = "running"
	StandingWaiting    = "waiting"
	StandingPassed     = "passed"
	StandingNoAttempts = "no_attempts"
	StandingClosed     = "closed"
)

// Best is the graded attempt that counts (FR-034).
type Best struct {
	ID      string `json:"id"`
	Points  int    `json:"points"`
	Total   int    `json:"total"`
	Percent int    `json:"percent"`
	Passed  bool   `json:"passed"`
}

// Standing is where a student is with an exam.
type Standing struct {
	State        string  `json:"state"`
	AttemptsUsed int     `json:"attempts_used"`
	AttemptsLeft int     `json:"attempts_left"`
	Best         *Best   `json:"best"`
	Running      *string `json:"running"`
}

// Line is one attempt in a list.
type Line struct {
	ID          string     `json:"id"`
	Number      int        `json:"number"`
	State       string     `json:"state"`
	RemainingMS *int64     `json:"remaining_ms"`
	SubmittedAt *time.Time `json:"submitted_at"`
	Percent     *int       `json:"percent"`
	Passed      *bool      `json:"passed"`
	Reopened    bool       `json:"reopened"`
}

// Mine is an exam with everything of one student in it.
type Mine struct {
	Series Named `json:"series"`
	Standing
	Attempts []Line `json:"attempts"`
}

// Running, Waiting and Graded are an attempt by its state. Each has what a
// student may know in that state and nothing else.
type Running struct {
	State       string `json:"state"`
	ID          string `json:"id"`
	Series      Named  `json:"series"`
	Number      int    `json:"number"`
	Attempts    int    `json:"attempts"`
	RemainingMS int64  `json:"remaining_ms"`
}

type Waiting struct {
	State       string    `json:"state"`
	ID          string    `json:"id"`
	Series      Named     `json:"series"`
	Number      int       `json:"number"`
	Attempts    int       `json:"attempts"`
	SubmittedAt time.Time `json:"submitted_at"`
	SubmittedBy string    `json:"submitted_by"`
	// Reopened: a released result was taken back, and somebody looks at it again.
	Reopened bool  `json:"reopened"`
	Auto     Score `json:"auto"`
	EssaysOf int   `json:"essays_of"`
}

type Score struct {
	Points int `json:"points"`
	Of     int `json:"of"`
}

type Graded struct {
	State       string    `json:"state"`
	ID          string    `json:"id"`
	Series      Named     `json:"series"`
	Number      int       `json:"number"`
	Attempts    int       `json:"attempts"`
	SubmittedAt time.Time `json:"submitted_at"`
	SubmittedBy string    `json:"submitted_by"`
	Standing    Standing  `json:"standing"`
	Points      int       `json:"points"`
	Total       int       `json:"total"`
	Percent     int       `json:"percent"`
	Passed      bool      `json:"passed"`
	Auto        Score     `json:"auto"`
	Essays      *Score    `json:"essays"`
	EssayMarks  []Mark    `json:"essay_marks"`
	// Review is nil until the right answers may be seen, and ReviewAfter says when.
	Review      []Reviewed `json:"review"`
	ReviewAfter *string    `json:"review_after"`
}

// Mark is what an essay got. It does not say which question it was: while the
// right answers are closed, another attempt may ask it again.
type Mark struct {
	Points  int     `json:"points"`
	Of      int     `json:"of"`
	Comment *string `json:"comment"`
}

// When the right answers open, while they are closed.
const (
	AfterPassOrLast = "pass_or_last"
	AfterRunning    = "running"
)

type Reviewed struct {
	Kind        string   `json:"kind"`
	Text        string   `json:"text"`
	Options     []Choice `json:"options,omitempty"`
	Mine        *string  `json:"mine"`
	Right       *string  `json:"right,omitempty"`
	Explanation *string  `json:"explanation"`
	Points      int      `json:"points"`
	Of          int      `json:"of"`
	Comment     *string  `json:"comment"`
}

// try is one attempt among those of a student at an exam, without its answers.
type try struct {
	ID          string
	status      string
	number      int
	submittedAt *time.Time
	submittedBy *string
	auto        *int
	essays      *int
	total       int
	essaysOf    int
	passed      *bool
	reopened    bool
	deadlineAt  time.Time
	seriesTitle string
}

// tries are all attempts of a student at one exam, over all its versions, in the
// order of their starts (BR-E7).
type tries []try

func triesOf(ctx context.Context, tx pgx.Tx, accountID, examID string) (tries, error) {
	all, err := readTries(ctx, tx, accountID, `a.exam_id = $2::uuid`, examID)
	return all[examID], err
}

// readTries are attempts of one student by the exam they are at.
func readTries(ctx context.Context, tx pgx.Tx, accountID, where string, args ...any) (map[string]tries, error) {
	rows, err := tx.Query(ctx, `
		SELECT a.exam_id::text, a.id::text, a.status, a.submitted_at, a.submitted_by, a.auto_points, a.essay_points, v.points, v.essay_points,
		       a.passed, a.reopened_at IS NOT NULL, a.deadline_at, v.series_title
		  FROM exam_attempts a JOIN exam_versions v ON v.id = a.version_id
		 WHERE a.account_id = $1::uuid AND `+where+` ORDER BY a.started_at, a.id`, append([]any{accountID}, args...)...)
	if err != nil {
		return nil, failed("reading attempts", err)
	}
	all := map[string]tries{}
	var exam string
	var one try
	if _, err := pgx.ForEachRow(rows, []any{&exam, &one.ID, &one.status, &one.submittedAt, &one.submittedBy, &one.auto, &one.essays, &one.total, &one.essaysOf,
		&one.passed, &one.reopened, &one.deadlineAt, &one.seriesTitle}, func() error {
		one.number = len(all[exam]) + 1
		all[exam] = append(all[exam], one)
		return nil
	}); err != nil {
		return nil, failed("reading attempts", err)
	}
	return all, nil
}

func (t tries) in(status string) *try {
	at := slices.IndexFunc(t, func(one try) bool { return one.status == status })
	if at < 0 {
		return nil
	}
	return &t[at]
}

func (t tries) running() *try { return t.in(statusRunning) }
func (t tries) waiting() *try { return t.in(statusWaiting) }

func (t try) hasPassed() bool { return t.status == statusGraded && t.passed != nil && *t.passed }

func (t tries) passed() bool { return slices.ContainsFunc(t, try.hasPassed) }

// points are those of a graded attempt.
func (t try) points() int { return *t.auto + *t.essays }

// best is one that is passed before one that is not, then the larger part of the
// points, then the earlier one.
func (t tries) best() *Best {
	var best *try
	for i := range t {
		one := &t[i]
		if one.status != statusGraded {
			continue
		}
		if best == nil || one.hasPassed() && !best.hasPassed() ||
			one.hasPassed() == best.hasPassed() && one.points()*best.total > best.points()*one.total {
			best = one
		}
	}
	if best == nil {
		return nil
	}
	return &Best{ID: best.ID, Points: best.points(), Total: best.total, Percent: Percent(best.points(), best.total), Passed: best.hasPassed()}
}

func (t tries) lines(now time.Time) []Line {
	lines := []Line{}
	for _, one := range t {
		line := Line{ID: one.ID, Number: one.number, State: one.state(), SubmittedAt: one.submittedAt, Reopened: one.reopened}
		if one.status == statusGraded {
			percent, passed := Percent(one.points(), one.total), one.hasPassed()
			line.Percent, line.Passed = &percent, &passed
		}
		if one.status == statusRunning {
			left := remaining(one.deadlineAt, now)
			line.RemainingMS = &left
		}
		lines = append(lines, line)
	}
	return lines
}

func (t try) state() string {
	switch t.status {
	case statusRunning:
		return StateRunning
	case statusWaiting:
		return StateWaiting
	default:
		return StateGraded
	}
}

// terms is what an exam says today about attempts and right answers.
type terms struct {
	series Named
	open   bool
	// maxAttempts is nil for a closed exam whose number an admin took away.
	maxAttempts *int
	reveal      string
}

func (e terms) left(used int) int {
	if e.maxAttempts == nil {
		return 0
	}
	return max(0, *e.maxAttempts-used)
}

func (t tries) standing(exam terms) Standing {
	standing := Standing{AttemptsUsed: len(t), AttemptsLeft: exam.left(len(t)), Best: t.best()}
	switch running := t.running(); {
	case running != nil:
		standing.State, standing.Running = StandingRunning, &running.ID
	case t.waiting() != nil:
		standing.State = StandingWaiting
	case t.passed():
		standing.State = StandingPassed
	case exam.maxAttempts != nil && standing.AttemptsLeft == 0:
		standing.State = StandingNoAttempts
	case !exam.open:
		standing.State = StandingClosed
	default:
		standing.State = StandingOpen
	}
	return standing
}

// answersOpen says whether the right answers may be seen, and else what they wait
// for (FR-036, research R12). While an attempt runs, nobody sees those of an
// earlier one: the questions are the same.
func (t tries) answersOpen(exam terms) (bool, string) {
	switch {
	case t.running() != nil:
		return false, AfterRunning
	case exam.reveal == RevealEach, t.passed(), exam.maxAttempts != nil && exam.left(len(t)) == 0:
		return true, ""
	}
	return false, AfterPassOrLast
}

// seen reads what a student sees in one snapshot. "Is an attempt left" and "does
// one run" have to be true of the same moment, or a start in between would open
// the right answers to the attempt that it began.
func (s *Service) seen(ctx context.Context, accountID string, read func(tx pgx.Tx) error) error {
	if err := s.endOf(ctx, accountID); err != nil {
		return err
	}
	var refusal error
	err := pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		refusal = read(tx)
		return refusal
	})
	if refusal != nil {
		return refusal
	}
	if err != nil {
		return failed("beginning or ending", err)
	}
	return nil
}

const seriesOfAttempt = `
	SELECT COALESCE(p.title, v.series_title), p.slug
	  FROM exam_attempts a JOIN exam_versions v ON v.id = a.version_id JOIN exams e ON e.id = a.exam_id
	  LEFT JOIN public_series p ON p.id = e.series_id
	 WHERE a.id = $1::uuid`

func seriesOf(ctx context.Context, tx pgx.Tx, attemptID string) (Named, error) {
	var series Named
	if err := tx.QueryRow(ctx, seriesOfAttempt, attemptID).Scan(&series.Title, &series.Slug); err != nil {
		return series, failed("reading the series of an attempt", err)
	}
	return series, nil
}

func termsOf(ctx context.Context, tx pgx.Tx, examID string) (terms, error) {
	var exam terms
	var title *string
	if err := tx.QueryRow(ctx, `
		SELECT p.title, p.slug, COALESCE(x.open, false), e.max_attempts, e.reveal
		  FROM exams e LEFT JOIN public_series p ON p.id = e.series_id LEFT JOIN public_exams x ON x.series_id = e.series_id
		 WHERE e.id = $1::uuid`, examID).Scan(&title, &exam.series.Slug, &exam.open, &exam.maxAttempts, &exam.reveal); err != nil {
		return exam, failed("reading an exam", err)
	}
	if title != nil {
		exam.series.Title = *title
	}
	return exam, nil
}

// Attempt is one attempt of this student: Running, Waiting or Graded.
func (s *Service) Attempt(ctx context.Context, accountID, id string) (any, error) {
	if !known(id) {
		return nil, content.ErrNotFound
	}
	var view any
	err := s.seen(ctx, accountID, func(tx pgx.Tx) error {
		a, err := holdAttempt(ctx, tx, `a.id = $1::uuid AND a.account_id = $2::uuid`, id, accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return content.ErrNotFound
		}
		if err != nil {
			return err
		}
		all, err := triesOf(ctx, tx, accountID, a.examID)
		if err != nil {
			return err
		}
		exam, err := termsOf(ctx, tx, a.examID)
		if err != nil {
			return err
		}
		one := all[slices.IndexFunc(all, func(one try) bool { return one.ID == a.id })]
		if exam.series.Slug == nil {
			exam.series.Title = one.seriesTitle
		}
		allowed := len(all) + exam.left(len(all))
		switch a.status {
		case statusRunning:
			view = Running{State: StateRunning, ID: a.id, Series: exam.series, Number: one.number, Attempts: allowed, RemainingMS: remaining(a.deadlineAt, s.now())}
		case statusWaiting:
			view = Waiting{
				State: StateWaiting, ID: a.id, Series: exam.series, Number: one.number, Attempts: allowed,
				SubmittedAt: *one.submittedAt, SubmittedBy: *one.submittedBy, Reopened: one.reopened,
				Auto: Score{*one.auto, one.total - one.essaysOf}, EssaysOf: one.essaysOf,
			}
		default:
			answers, err := answersOf(ctx, tx, a.id)
			if err != nil {
				return err
			}
			graded := Graded{
				State: StateGraded, ID: a.id, Series: exam.series, Number: one.number, Attempts: allowed,
				SubmittedAt: *one.submittedAt, SubmittedBy: *one.submittedBy, Standing: all.standing(exam),
				Points: one.points(), Total: one.total, Percent: Percent(one.points(), one.total), Passed: one.hasPassed(),
				Auto: Score{*one.auto, one.total - one.essaysOf}, EssayMarks: marksOf(a, answers),
			}
			if a.totals.Essays > 0 {
				graded.Essays = &Score{*one.essays, one.essaysOf}
			}
			if open, after := all.answersOpen(exam); open {
				graded.Review = reviewOf(a, answers)
			} else {
				graded.ReviewAfter = &after
			}
			view = graded
		}
		return nil
	})
	return view, err
}

func marksOf(a *attempt, answers map[string]given) []Mark {
	marks := []Mark{}
	for _, question := range a.inOrder() {
		if question.Kind != KindEssay {
			continue
		}
		mark := Mark{Of: question.value(), Comment: answers[question.ID].comment}
		if points := answers[question.ID].points; points != nil {
			mark.Points = *points
		}
		marks = append(marks, mark)
	}
	return marks
}

func reviewOf(a *attempt, answers map[string]given) []Reviewed {
	review := []Reviewed{}
	for _, question := range a.inOrder() {
		answer := answers[question.ID]
		one := Reviewed{Kind: question.Kind, Text: question.Text, Options: choicesOf(question), Mine: answer.text(), Of: question.value()}
		if question.Kind == KindEssay {
			one.Comment = answer.comment
			if answer.points != nil {
				one.Points = *answer.points
			}
		} else {
			one.Right, one.Explanation = question.Right, question.Explanation
			if question.isRight(answer.choice) {
				one.Points = question.value()
			}
		}
		review = append(review, one)
	}
	return review
}

// Mine has every exam that this student took, the one with the last start first.
// Results stay when the exam is closed or its series is gone (FR-037).
func (s *Service) Mine(ctx context.Context, accountID string) ([]Mine, error) {
	mine := []Mine{}
	err := s.seen(ctx, accountID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT exam_id::text FROM exam_attempts WHERE account_id = $1::uuid GROUP BY exam_id ORDER BY max(started_at) DESC, exam_id`, accountID)
		if err != nil {
			return failed("listing the exams of a student", err)
		}
		exams, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return failed("listing the exams of a student", err)
		}
		all, err := readTries(ctx, tx, accountID, `true`)
		if err != nil {
			return err
		}
		for _, id := range exams {
			exam, err := termsOf(ctx, tx, id)
			if err != nil {
				return err
			}
			mine = append(mine, mineOf(exam, all[id], s.now()))
		}
		return nil
	})
	return mine, err
}

func mineOf(exam terms, tried tries, now time.Time) Mine {
	if exam.series.Slug == nil && len(tried) > 0 {
		exam.series.Title = tried[len(tried)-1].seriesTitle
	}
	return Mine{Series: exam.series, Standing: tried.standing(exam), Attempts: tried.lines(now)}
}

// MineAt is where this student is with the published exam of a series, also
// without an attempt.
func (s *Service) MineAt(ctx context.Context, accountID, slug string) (Mine, error) {
	var mine Mine
	err := s.seen(ctx, accountID, func(tx pgx.Tx) error {
		var id string
		err := tx.QueryRow(ctx, `SELECT e.id::text FROM exams e JOIN public_exams x ON x.series_id = e.series_id JOIN public_series p ON p.id = e.series_id
			WHERE p.slug = $1`, slug).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return content.ErrNotFound
		}
		if err != nil {
			return failed("looking for an exam", err)
		}
		tried, err := triesOf(ctx, tx, accountID, id)
		if err != nil {
			return err
		}
		exam, err := termsOf(ctx, tx, id)
		if err != nil {
			return err
		}
		mine = mineOf(exam, tried, s.now())
		return nil
	})
	return mine, err
}
