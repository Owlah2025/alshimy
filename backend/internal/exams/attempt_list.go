package exams

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// AttemptCounts are the numbers beside the filters of the list.
type AttemptCounts struct {
	All     int `json:"all"`
	Running int `json:"running"`
	Waiting int `json:"waiting"`
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
}

// AttemptList is one page of the attempts of an exam.
type AttemptList struct {
	Rows
	Counts AttemptCounts `json:"counts"`
}

// The filters of the list (contracts/ui-routes.md, "Attempts").
var attemptFilters = map[string]string{
	"":        `true`,
	"running": `a.status = 'in_progress'`,
	"waiting": `a.status = 'pending_grading'`,
	"passed":  `a.passed`,
	"failed":  `NOT a.passed`,
}

// Attempts is one page of the attempts of one exam, the newest first (FR-042).
func (s *Service) Attempts(ctx context.Context, viewer, exam, state string, page int) (AttemptList, error) {
	where, filters := attemptFilters[state]
	if !filters {
		return AttemptList{}, refused("state", content.CodeInvalid)
	}
	if err := s.examIsThere(ctx, exam); err != nil {
		return AttemptList{}, err
	}
	if err := s.endThose(ctx, `exam_id = $1::uuid`, exam); err != nil {
		return AttemptList{}, err
	}
	list := AttemptList{Rows: Rows{Page: min(max(page, 1), maxPage), PageSize: rowsOnPage}}
	if err := s.db.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE status = 'in_progress'), count(*) FILTER (WHERE status = 'pending_grading'),
		       count(*) FILTER (WHERE passed), count(*) FILTER (WHERE NOT passed), count(*) FILTER (WHERE `+where+`)
		  FROM exam_attempts a WHERE exam_id = $1::uuid`, exam).Scan(
		&list.Counts.All, &list.Counts.Running, &list.Counts.Waiting, &list.Counts.Passed, &list.Counts.Failed, &list.Total); err != nil {
		return AttemptList{}, failed("counting attempts", err)
	}
	var err error
	list.Data, err = s.rows(ctx, viewer, `WHERE a.exam_id = $1::uuid AND `+where+` ORDER BY a.started_at DESC, a.id DESC LIMIT $2 OFFSET $3`,
		exam, rowsOnPage, (list.Page-1)*rowsOnPage)
	return list, err
}

// StudentExam is an exam that a student took, for the admins.
type StudentExam struct {
	Series   ExamSeries `json:"series"`
	Attempts []Row      `json:"attempts"`
}

// OfStudent is every attempt of one student by exam, the newest first (FR-043).
func (s *Service) OfStudent(ctx context.Context, viewer, accountID string) ([]StudentExam, error) {
	if !known(accountID) {
		return nil, content.ErrNotFound
	}
	if err := s.endOf(ctx, accountID); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT a.exam_id::text, `+rowColumns+rowTables+`WHERE a.account_id = $1::uuid ORDER BY a.started_at DESC, a.id DESC`, accountID)
	if err != nil {
		return nil, failed("listing the attempts of a student", err)
	}
	exams, places := []StudentExam{}, map[string]int{}
	_, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{}, error) {
		var exam string
		one, _, err := scanRow(row, viewer, &exam)
		if err != nil {
			return struct{}{}, err
		}
		at, begun := places[exam]
		if !begun {
			at, places[exam] = len(exams), len(exams)
			exams = append(exams, StudentExam{Series: one.Series})
		}
		exams[at].Attempts = append(exams[at].Attempts, one.Row)
		return struct{}{}, nil
	})
	if err != nil {
		return nil, failed("listing the attempts of a student", err)
	}
	return exams, nil
}

// DeleteAttempt takes an attempt away with its answers, its result and its message,
// so that it does not count any more (Q7). One that runs is refused: the page of
// its student would lose its ground.
func (s *Service) DeleteAttempt(ctx context.Context, actor content.Actor, id string, version int) error {
	return s.onAttempt(ctx, actor, id, version, func(tx pgx.Tx, a *attempt) error {
		if _, err := tx.Exec(ctx, `DELETE FROM exam_attempts WHERE id = $1::uuid`, a.id); err != nil {
			return failed("deleting an attempt", err)
		}
		points := *a.auto
		if a.essays != nil {
			points += *a.essays
		}
		return s.auditAttempt(ctx, tx, actor, "ATTEMPT_DELETED", a, map[string]any{
			"state": try{status: a.status}.state(), "points": []*int{&points, nil}, "of": a.totals.Points,
		})
	})
}

func (s *Service) examIsThere(ctx context.Context, id string) error {
	if !known(id) {
		return content.ErrNotFound
	}
	var there bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM exams WHERE id = $1::uuid)`, id).Scan(&there); err != nil {
		return failed("looking for an exam", err)
	}
	if !there {
		return content.ErrNotFound
	}
	return nil
}

// rows are attempts as the lists of the panel have them. rest is what follows the
// tables.
func (s *Service) rows(ctx context.Context, viewer, rest string, args ...any) ([]Row, error) {
	rows, err := s.db.Query(ctx, `SELECT `+rowColumns+rowTables+rest, args...)
	if err != nil {
		return nil, failed("listing attempts", err)
	}
	list, err := pgx.AppendRows([]Row{}, rows, func(row pgx.CollectableRow) (Row, error) {
		one, _, err := scanRow(row, viewer)
		return one.Row, err
	})
	if err != nil {
		return nil, failed("listing attempts", err)
	}
	return list, nil
}
