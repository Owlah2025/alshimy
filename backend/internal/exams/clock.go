package exams

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Who submitted an attempt.
const (
	byStudent  = "student"
	byDeadline = "deadline"
)

// The states of an attempt in the database.
const (
	statusRunning = "in_progress"
	statusWaiting = "pending_grading"
	statusGraded  = "graded"
)

// attempt is one attempt with the version it is about.
type attempt struct {
	id, examID, accountID string
	status                string
	startedAt, deadlineAt time.Time
	passPct               int
	order                 []placed
	holder                *string
	seq                   int
	version, release      int
	// auto and essays are the points: of the server, and of a released result.
	auto, essays *int
	document     Content
	totals       totals
}

const attemptColumns = `a.id::text, a.exam_id::text, a.account_id::text, a.status, a.started_at, a.deadline_at, a.pass_pct, a.question_order,
	a.holder::text, a.saved_seq, a.version, a.release, a.auto_points, a.essay_points, v.content`

func (a *attempt) targets() []any {
	return []any{&a.id, &a.examID, &a.accountID, &a.status, &a.startedAt, &a.deadlineAt, &a.passPct, &a.order, &a.holder, &a.seq,
		&a.version, &a.release, &a.auto, &a.essays, &a.document}
}

// over says that the time to store answers is up. The student has until
// deadlineAt; what was on its way then is taken for the grace after it (BR-E6).
// Until that is over too, nobody submits the attempt but its student.
func over(deadlineAt, now time.Time) bool { return now.After(deadlineAt.Add(Grace)) }

// remaining is what the page counts down, never below nothing.
func remaining(deadlineAt, now time.Time) int64 { return max(0, deadlineAt.Sub(now).Milliseconds()) }

// errTimeIsUp: the attempt runs in the database, and its time is over.
var errTimeIsUp = errors.New("the time of the attempt is up")

// holdAttempt locks one attempt.
func holdAttempt(ctx context.Context, tx pgx.Tx, where string, args ...any) (*attempt, error) {
	var a attempt
	err := tx.QueryRow(ctx, `SELECT `+attemptColumns+` FROM exam_attempts a JOIN exam_versions v ON v.id = a.version_id WHERE `+where,
		args...).Scan(a.targets()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, pgx.ErrNoRows
	}
	if err != nil {
		return nil, failed("reading an attempt", err)
	}
	a.totals = a.document.totals()
	return &a, nil
}

// What to do about an attempt that another caller has in hand: a reading waits,
// because it has to say what became of it, and the worker comes back later.
const (
	wait    = ""
	skipped = " SKIP LOCKED"
)

// end submits one attempt whose time is over, as its student left it. It does
// nothing to an attempt that is submitted or gone.
func (s *Service) end(ctx context.Context, id, held string) (bool, error) {
	ended := false
	err := s.write(ctx, func(tx pgx.Tx) error {
		a, err := holdAttempt(ctx, tx, `a.id = $1::uuid AND a.status = 'in_progress' FOR UPDATE OF a`+held, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil || !over(a.deadlineAt, s.now()) {
			return err
		}
		ended = true
		return s.finish(ctx, tx, a, byDeadline)
	})
	return ended && err == nil, err
}

// atOnce is how many ended attempts the worker reads in one go.
const atOnce = 50

// EndOverdue submits every attempt whose time is over (FR-029). The worker asks
// every few seconds. There is no task for the end of an attempt: one could be
// lost, and a look at the table cannot (research R9). An attempt that cannot be
// ended does not keep the others from it.
func (s *Service) EndOverdue(ctx context.Context) (int, error) {
	ended := 0
	var failures []error
	var after time.Time
	tried := []string{} // and not nil, which is NULL: nothing would be unlike it
	for {
		rows, err := s.db.Query(ctx, `SELECT id::text, deadline_at FROM exam_attempts
			WHERE status = 'in_progress' AND deadline_at < $1 AND deadline_at >= $2 AND id <> ALL($3::uuid[]) ORDER BY deadline_at, id LIMIT $4`,
			s.now().Add(-Grace), after, tried, atOnce)
		if err != nil {
			return ended, failed("looking for ended attempts", err)
		}
		found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (id string, err error) { return id, row.Scan(&id, &after) })
		if err != nil {
			return ended, failed("looking for ended attempts", err)
		}
		if len(found) == 0 {
			return ended, errors.Join(failures...)
		}
		for _, id := range found {
			done, err := s.end(ctx, id, skipped)
			if ctx.Err() != nil {
				return ended, ctx.Err()
			}
			if err != nil {
				failures = append(failures, err)
			}
			if done {
				ended++
			}
		}
		tried = append(tried, found...)
	}
}

// endOf submits the attempts of one student whose time is over, before anything
// is read of them: a result is right when the worker is away.
func (s *Service) endOf(ctx context.Context, accountID string) error {
	return s.endThose(ctx, `account_id = $1::uuid`, accountID)
}

func (s *Service) endThose(ctx context.Context, where, id string) error {
	rows, err := s.db.Query(ctx, `SELECT id::text FROM exam_attempts WHERE `+where+` AND status = 'in_progress' AND deadline_at < $2`,
		id, s.now().Add(-Grace))
	if err != nil {
		return failed("looking for ended attempts", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return failed("looking for ended attempts", err)
	}
	for _, id := range found {
		if _, err := s.end(ctx, id, wait); err != nil {
			return err
		}
	}
	return nil
}

// finish is the one end of an attempt, under its lock: whoever submits it, the
// points of the questions with a right answer are counted once, here, and an
// attempt without essays gets its verdict (FR-034, FR-035).
func (s *Service) finish(ctx context.Context, tx pgx.Tx, a *attempt, by string) error {
	answers, err := answersOf(ctx, tx, a.id)
	if err != nil {
		return err
	}
	auto := 0
	var empty []string
	for _, question := range a.document.Questions {
		given := answers[question.ID]
		if question.Kind == KindEssay {
			if given.essay == nil {
				empty = append(empty, question.ID)
			}
			continue
		}
		if question.isRight(given.choice) {
			auto += question.value()
		}
	}
	at := s.now()
	if by == byDeadline {
		at = a.deadlineAt
	}
	a.status = statusWaiting
	var essayPoints *int
	var passed *bool
	if a.totals.Essays == 0 {
		none, verdict := 0, Passes(auto, a.totals.Points, a.passPct)
		a.status, essayPoints, passed = statusGraded, &none, &verdict
	}
	// Every essay has a row to grade; an empty one begins with 0 (D16, Q15).
	if len(empty) > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO attempt_answers (attempt_id, question_id, points) SELECT $1::uuid, question, 0 FROM unnest($2::uuid[]) question`,
			a.id, empty); err != nil {
			return failed("writing empty essays", err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE exam_attempts SET status = $2, submitted_at = $3, submitted_by = $4, auto_points = $5, essay_points = $6,
		passed = $7, version = version + 1 WHERE id = $1::uuid`, a.id, a.status, at, by, auto, essayPoints, passed); err != nil {
		return failed("submitting an attempt", err)
	}
	return nil
}

// isRight compares with the right answer of the first two kinds.
func (q Question) isRight(choice *string) bool {
	return q.Right != nil && choice != nil && *choice == *q.Right
}

// given is what a student answered to one question, and what an admin gave for it.
type given struct {
	choice, essay, comment *string
	points                 *int
}

func answersOf(ctx context.Context, tx pgx.Tx, attemptID string) (map[string]given, error) {
	rows, err := tx.Query(ctx, `SELECT question_id::text, choice, essay, points, comment FROM attempt_answers WHERE attempt_id = $1::uuid`, attemptID)
	if err != nil {
		return nil, failed("reading answers", err)
	}
	answers := map[string]given{}
	var id string
	var one given
	if _, err := pgx.ForEachRow(rows, []any{&id, &one.choice, &one.essay, &one.points, &one.comment}, func() error {
		answers[id] = one
		return nil
	}); err != nil {
		return nil, failed("reading answers", err)
	}
	return answers, nil
}

// placed is a question in the order of one attempt.
type placed struct {
	ID      string   `json:"id"`
	Options []string `json:"options,omitempty"`
}

// inOrder are the questions as this attempt has them (FR-033). A question that
// its order does not name comes at the end: nothing of a version is left out.
func (a *attempt) inOrder() []Question {
	left := slices.Clone(a.document.Questions)
	questions := make([]Question, 0, len(left))
	for _, next := range a.order {
		at := place(left, next.ID)
		if at < 0 {
			continue
		}
		question := left[at]
		left = slices.Delete(left, at, at+1)
		var options []Option
		for _, id := range next.Options {
			if o := slices.IndexFunc(question.Options, func(option Option) bool { return option.ID == id }); o >= 0 {
				options = append(options, question.Options[o])
			}
		}
		if len(options) == len(question.Options) {
			question.Options = options
		}
		questions = append(questions, question)
	}
	return append(questions, left...)
}
