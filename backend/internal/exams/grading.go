package exams

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/admin"
	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// maxComment is how long the words to a student about one essay may be.
const maxComment = 1000

// Why an attempt is not graded, released or taken back (contracts/attempts.md, "Grading").
var (
	// ErrOwnAttempt: a student became an admin later, and somebody else grades (BR-E11).
	ErrOwnAttempt   = errors.New("the attempt is the admin's own")
	ErrNotAllScored = errors.New("an essay has no points yet")
	// ErrTotalChanged: the page announced another total than the server has (FR-039).
	ErrTotalChanged       = errors.New("the total is another one")
	ErrNothingToGrade     = errors.New("the attempt has no essay")
	ErrAnotherAttemptOpen = errors.New("another attempt of this student runs or waits")
)

// RunningError: nobody reads along while a student writes.
type RunningError struct{ Ends time.Time }

func (*RunningError) Error() string { return "the attempt runs" }

// Row is an attempt in a list of the panel. It has a name and no email (Q8).
type Row struct {
	ID          string     `json:"id"`
	Version     int        `json:"version"`
	Student     StudentRef `json:"student"`
	Series      ExamSeries `json:"series"`
	Number      int        `json:"number"`
	Attempts    int        `json:"attempts"`
	State       string     `json:"state"`
	StartedAt   time.Time  `json:"started_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
	SubmittedBy *string    `json:"submitted_by"`
	// Auto are the points that the server counted, of those it can count.
	Auto *Score `json:"auto"`
	// Points, Percent and Passed are of a released result.
	Points   *int    `json:"points"`
	Total    int     `json:"total"`
	Percent  *int    `json:"percent"`
	Passed   *bool   `json:"passed"`
	GradedBy *string `json:"graded_by"`
	Reopened bool    `json:"reopened"`
	// Own: the admin who reads was the student.
	Own bool `json:"own"`
	// Notice is what became of the message about the last release, if there is one.
	Notice *string `json:"notice"`
}

type StudentRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ExamSeries is the series of an attempt. ID is nil when the series is gone.
type ExamSeries struct {
	ID    *string `json:"id"`
	Title string  `json:"title"`
}

// Marked is a question as the admins have it, with what the student answered.
type Marked struct {
	Question Question `json:"question"`
	Mine     *string  `json:"mine"`
	// Points and Comment are what an admin gave for an essay.
	Points  *int    `json:"points"`
	Comment *string `json:"comment"`
}

// Whole is an attempt that is submitted, with everything in it.
type Whole struct {
	Row
	Questions []Marked   `json:"questions"`
	PassPct   int        `json:"pass_pct"`
	GradedAt  *time.Time `json:"graded_at"`
}

// Rows is one page of attempts.
type Rows struct {
	Data     []Row `json:"data"`
	Total    int   `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

const (
	rowsOnPage = 50
	maxPage    = 100_000
)

// rowColumns need the attempt a, its version v, exam e and student u, the series s,
// the admin g and the notice n. The number of an attempt is its place among all
// that this student began at the exam (BR-E7).
const (
	rowColumns = `a.id::text, a.version, u.id::text, u.display_name, s.id::text, COALESCE(s.title, v.series_title),
		(SELECT count(*) FROM exam_attempts o WHERE o.exam_id = a.exam_id AND o.account_id = a.account_id AND (o.started_at, o.id) <= (a.started_at, a.id)),
		GREATEST(e.max_attempts, (SELECT count(*) FROM exam_attempts o WHERE o.exam_id = a.exam_id AND o.account_id = a.account_id)),
		a.status, a.started_at, a.submitted_at, a.submitted_by, a.auto_points, a.essay_points, v.points, v.essay_points, a.passed,
		g.display_name, a.reopened_at IS NOT NULL, n.status, a.pass_pct, a.graded_at, a.deadline_at`
	rowTables = ` FROM exam_attempts a JOIN exam_versions v ON v.id = a.version_id JOIN exams e ON e.id = a.exam_id JOIN accounts u ON u.id = a.account_id
		LEFT JOIN series s ON s.id = e.series_id LEFT JOIN accounts g ON g.id = a.graded_by
		LEFT JOIN exam_notices n ON n.attempt_id = a.id AND n.release = a.release `
)

// scanRow reads one row, and with it what only the whole attempt says. first are
// columns in front of rowColumns.
func scanRow(row pgx.CollectableRow, viewer string, first ...any) (Whole, time.Time, error) {
	var one Whole
	var status string
	var deadlineAt time.Time
	var auto, essays *int
	var essaysOf int
	if err := row.Scan(append(first, &one.ID, &one.Version, &one.Student.ID, &one.Student.Name, &one.Series.ID, &one.Series.Title, &one.Number, &one.Attempts,
		&status, &one.StartedAt, &one.SubmittedAt, &one.SubmittedBy, &auto, &essays, &one.Total, &essaysOf, &one.Passed,
		&one.GradedBy, &one.Reopened, &one.Notice, &one.PassPct, &one.GradedAt, &deadlineAt)...); err != nil {
		return Whole{}, deadlineAt, err
	}
	one.State, one.Own = try{status: status}.state(), one.Student.ID == viewer
	if auto != nil {
		one.Auto = &Score{*auto, one.Total - essaysOf}
	}
	if status == statusGraded {
		points := *auto + *essays
		percent := Percent(points, one.Total)
		one.Points, one.Percent = &points, &percent
	}
	return one, deadlineAt, nil
}

// Grading is one page of what waits for an admin, the oldest first, from every
// exam: also from one that is closed or whose series is gone (FR-038). viewer is
// the admin who reads.
func (s *Service) Grading(ctx context.Context, viewer string, page int) (Rows, error) {
	list := Rows{Page: min(max(page, 1), maxPage), PageSize: rowsOnPage}
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM exam_attempts WHERE status = 'pending_grading'`).Scan(&list.Total); err != nil {
		return Rows{}, failed("counting what waits", err)
	}
	var err error
	list.Data, err = s.rows(ctx, viewer, `WHERE a.status = 'pending_grading' ORDER BY a.submitted_at, a.id LIMIT $1 OFFSET $2`, rowsOnPage, (list.Page-1)*rowsOnPage)
	return list, err
}

// Whole is one attempt for an admin. One that runs is refused, and one whose time
// is over is submitted first, like at every reading.
func (s *Service) Whole(ctx context.Context, viewer, id string) (Whole, error) {
	if !known(id) {
		return Whole{}, content.ErrNotFound
	}
	if _, err := s.end(ctx, id, wait); err != nil {
		return Whole{}, err
	}
	var whole Whole
	var refusal error
	err := pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		whole, refusal = readWhole(ctx, tx, viewer, id)
		return refusal
	})
	if refusal != nil {
		return Whole{}, refusal
	}
	if err != nil {
		return Whole{}, failed("beginning or ending", err)
	}
	return whole, nil
}

func readWhole(ctx context.Context, tx pgx.Tx, viewer, id string) (Whole, error) {
	rows, err := tx.Query(ctx, `SELECT `+rowColumns+rowTables+`WHERE a.id = $1::uuid`, id)
	if err != nil {
		return Whole{}, failed("reading an attempt", err)
	}
	var deadlineAt time.Time
	whole, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (one Whole, err error) {
		one, deadlineAt, err = scanRow(row, viewer)
		return one, err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Whole{}, content.ErrNotFound
	}
	if err != nil {
		return Whole{}, failed("reading an attempt", err)
	}
	if whole.State == StateRunning {
		return Whole{}, &RunningError{Ends: deadlineAt}
	}
	a, err := holdAttempt(ctx, tx, `a.id = $1::uuid`, id)
	if err != nil {
		return Whole{}, err
	}
	answers, err := answersOf(ctx, tx, id)
	if err != nil {
		return Whole{}, err
	}
	whole.Questions = []Marked{}
	for _, question := range a.document.Questions {
		answer := answers[question.ID]
		whole.Questions = append(whole.Questions, Marked{Question: question, Mine: answer.text(), Points: answer.points, Comment: answer.comment})
	}
	return whole, nil
}

// grade does one step of grading and answers with the attempt after it.
func (s *Service) grade(ctx context.Context, actor content.Actor, id string, version int, do func(tx pgx.Tx, a *attempt) error) (Whole, error) {
	if err := s.onAttempt(ctx, actor, id, version, do); err != nil {
		return Whole{}, err
	}
	return s.Whole(ctx, actor.AccountID, id)
}

// onAttempt does something to a submitted attempt under its lock: not to the admin's
// own, and only to the version that the page shows.
func (s *Service) onAttempt(ctx context.Context, actor content.Actor, id string, version int, do func(tx pgx.Tx, a *attempt) error) error {
	if !known(id) {
		return content.ErrNotFound
	}
	if _, err := s.end(ctx, id, wait); err != nil {
		return err
	}
	return s.write(ctx, func(tx pgx.Tx) error {
		// The student first, then the attempt, as in a start: taking a result back in
		// the moment of a start is before it or after it.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM accounts WHERE id = (SELECT account_id FROM exam_attempts WHERE id = $1::uuid) FOR NO KEY UPDATE`, id); err != nil {
			return failed("reading the student", err)
		}
		a, err := holdAttempt(ctx, tx, `a.id = $1::uuid FOR UPDATE OF a`, id)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return content.ErrNotFound
		case err != nil:
			return err
		case a.accountID == actor.AccountID:
			return ErrOwnAttempt
		case a.status == statusRunning:
			return &RunningError{Ends: a.deadlineAt}
		case a.version != version:
			return content.ErrEditConflict
		}
		return do(tx, a)
	})
}

// Scoring is what an admin gives for one essay. Without points it is open again.
type Scoring struct {
	Question string  `json:"question"`
	Points   *int    `json:"points"`
	Comment  *string `json:"comment"`
}

// Score keeps the points and the comment of one essay (FR-038). The student sees
// nothing of them before the release.
func (s *Service) Score(ctx context.Context, actor content.Actor, id string, version int, scoring Scoring) (Whole, error) {
	comment, err := tidyOptional("comment", scoring.Comment, maxComment)
	if err != nil {
		return Whole{}, err
	}
	return s.grade(ctx, actor, id, version, func(tx pgx.Tx, a *attempt) error {
		if a.status != statusWaiting {
			return content.ErrStateTransition
		}
		at := place(a.document.Questions, scoring.Question)
		if at < 0 || a.document.Questions[at].Kind != KindEssay {
			return refused("question", content.CodeInvalid)
		}
		if scoring.Points != nil {
			if err := between("points", scoring.Points, 0, a.document.Questions[at].value()); err != nil {
				return err
			}
		}
		answers, err := answersOf(ctx, tx, a.id)
		if err != nil {
			return err
		}
		before := answers[scoring.Question]
		if same(before.points, scoring.Points) && same(before.comment, comment) {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE attempt_answers SET points = $3, comment = $4 WHERE attempt_id = $1::uuid AND question_id = $2::uuid`,
			a.id, scoring.Question, scoring.Points, comment); err != nil {
			return failed("giving points", err)
		}
		if err := s.step(ctx, tx, a, ``); err != nil {
			return err
		}
		return s.auditAttempt(ctx, tx, actor, "ATTEMPT_SCORED", a, map[string]any{
			"question": scoring.Question, "points": []*int{before.points, scoring.Points}, "comment": !same(before.comment, comment),
		})
	})
}

// Release shows the result to its student (FR-039). total is what the page
// announced: what is released is that, or nothing.
func (s *Service) Release(ctx context.Context, actor content.Actor, id string, version, total int) (Whole, error) {
	return s.grade(ctx, actor, id, version, func(tx pgx.Tx, a *attempt) error {
		if a.status != statusWaiting {
			return content.ErrStateTransition
		}
		answers, err := answersOf(ctx, tx, a.id)
		if err != nil {
			return err
		}
		essays := 0
		for _, question := range a.document.Questions {
			if question.Kind != KindEssay {
				continue
			}
			points := answers[question.ID].points
			if points == nil {
				return ErrNotAllScored
			}
			essays += *points
		}
		points := *a.auto + essays
		if points != total {
			return ErrTotalChanged
		}
		passed := Passes(points, a.totals.Points, a.passPct)
		if err := s.step(ctx, tx, a, `status = 'graded', essay_points = $2, passed = $3, graded_by = $4::uuid, graded_at = $5, release = release + 1,
			reopened_at = NULL, `, essays, passed, actor.AccountID, s.now()); err != nil {
			return err
		}
		if err := announce(ctx, tx, a, a.release+1, s.now()); err != nil {
			return err
		}
		return s.auditAttempt(ctx, tx, actor, "ATTEMPT_RELEASED", a, map[string]any{
			"points": []*int{nil, &points}, "of": a.totals.Points, "passed": passed, "release": a.release + 1,
		})
	})
}

// Reopen takes a released result back (FR-040): the attempt waits again, with its
// points and comments. From spec 008 on not while an award came from it.
func (s *Service) Reopen(ctx context.Context, actor content.Actor, id string, version int) (Whole, error) {
	// Another attempt whose time is over is not in the way when its end graded it.
	if err := s.endOthers(ctx, id); err != nil {
		return Whole{}, err
	}
	return s.grade(ctx, actor, id, version, func(tx pgx.Tx, a *attempt) error {
		if a.status != statusGraded {
			return content.ErrStateTransition
		}
		if a.totals.Essays == 0 {
			return ErrNothingToGrade
		}
		var open bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM exam_attempts WHERE exam_id = $1::uuid AND account_id = $2::uuid AND status <> 'graded')`,
			a.examID, a.accountID).Scan(&open); err != nil {
			return failed("looking for another attempt", err)
		}
		if open {
			return ErrAnotherAttemptOpen
		}
		points := *a.auto + *a.essays
		if err := s.step(ctx, tx, a, `status = 'pending_grading', essay_points = NULL, passed = NULL, graded_by = NULL, graded_at = NULL, reopened_at = $2, `,
			s.now()); err != nil {
			return err
		}
		if err := withdraw(ctx, tx, a.id); err != nil {
			return err
		}
		return s.auditAttempt(ctx, tx, actor, "ATTEMPT_REOPENED", a, map[string]any{"points": []*int{&points, nil}, "of": a.totals.Points, "release": a.release})
	})
}

func (s *Service) endOthers(ctx context.Context, id string) error {
	if !known(id) {
		return content.ErrNotFound
	}
	var accountID string
	err := s.db.QueryRow(ctx, `SELECT account_id::text FROM exam_attempts WHERE id = $1::uuid`, id).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return content.ErrNotFound
	}
	if err != nil {
		return failed("reading an attempt", err)
	}
	return s.endOf(ctx, accountID)
}

// step writes columns of an attempt that is locked, and raises its version. The
// first argument of `set` is its id.
func (s *Service) step(ctx context.Context, tx pgx.Tx, a *attempt, set string, args ...any) error {
	if _, err := tx.Exec(ctx, `UPDATE exam_attempts SET `+set+`version = version + 1 WHERE id = $1::uuid`, append([]any{a.id}, args...)...); err != nil {
		return failed("grading an attempt", err)
	}
	return nil
}

// auditAttempt says who did what to which attempt. The id of the attempt leads to
// its student as long as there is one; no name, address or word of an answer is
// in the audit log (FR-045, FR-046).
func (s *Service) auditAttempt(ctx context.Context, tx pgx.Tx, actor content.Actor, action string, a *attempt, details map[string]any) error {
	details["exam"] = a.examID
	return s.record(ctx, tx, actor, admin.AuditEvent{Action: action, TargetType: "EXAM_ATTEMPT", TargetID: a.id, TargetRevision: new(a.version + 1), Metadata: details})
}
