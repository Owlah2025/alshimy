package questions

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// CloseReasons are why a question gets no answer (BR-Q8). The asker reads the
// reason on the page of the link.
var CloseReasons = []string{"duplicate", "out_of_scope", "unclear"}

// MaxClosedAtOnce is how many questions one press can close.
const MaxClosedAtOnce = 50

var everyState = []string{StatusReceived, StatusInProgress, StatusAnswered, StatusClosed}

// Close ends questions without an answer: all of them or none (FR-016). Nothing is
// sent, and a draft goes.
func (s *Service) Close(ctx context.Context, actor content.Actor, questions []content.VersionedID, reason string) error {
	if !slices.Contains(CloseReasons, reason) {
		return FieldErrors{{Field: "reason", Code: content.CodeInvalid}}
	}
	if len(questions) == 0 {
		return FieldErrors{{Field: "questions", Code: content.CodeRequired}}
	}
	if len(questions) > MaxClosedAtOnce {
		return FieldErrors{{Field: "questions", Code: content.CodeTooLong}}
	}
	// Always in one order, so that two presses cannot wait for each other.
	questions = slices.Clone(questions)
	slices.SortFunc(questions, func(a, b content.VersionedID) int { return strings.Compare(a.ID, b.ID) })
	return s.write(ctx, func(tx pgx.Tx) error {
		for _, one := range questions {
			question, err := hold(ctx, tx, one.ID)
			if err != nil {
				return err
			}
			if err := question.allows(one.Version, notFinished...); err != nil {
				return err
			}
			if err := s.throwAway(ctx, tx, question); err != nil {
				return err
			}
			if err := s.update(ctx, tx, question, `status = 'closed', close_reason = $3, finished_at = $4`, reason, s.now()); err != nil {
				return err
			}
			if err := s.audit(ctx, tx, actor, "QUESTION_CLOSED", question, map[string]any{"reason": reason}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Reopen takes a closed question back into the inbox, while somebody can still get
// its answer.
func (s *Service) Reopen(ctx context.Context, actor content.Actor, id string, version int) (Question, error) {
	return s.changeOne(ctx, actor, id, version, []string{StatusClosed}, func(tx pgx.Tx, question held) error {
		if !question.reachable {
			return content.ErrStateTransition
		}
		if err := s.update(ctx, tx, question, `status = 'received', close_reason = NULL, finished_at = NULL`); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "QUESTION_REOPENED", question, nil)
	})
}

// SetCategory puts a question into a علم, or into none.
func (s *Service) SetCategory(ctx context.Context, actor content.Actor, id string, version int, category *string) (Question, error) {
	unknown := FieldErrors{{Field: "category_id", Code: content.CodeUnknown}}
	return s.changeOne(ctx, actor, id, version, everyState, func(tx pgx.Tx, question held) error {
		if category == nil {
			if question.category == nil {
				return nil
			}
		} else {
			wanted, ok := hyphenated(*category)
			if !ok {
				return unknown
			}
			if question.category != nil && *question.category == wanted {
				return nil
			}
			var held int
			if err := tx.QueryRow(ctx, `SELECT 1 FROM categories WHERE id = $1 FOR KEY SHARE`, wanted).Scan(&held); errors.Is(err, pgx.ErrNoRows) {
				return unknown
			} else if err != nil {
				return failed("looking for the category", err)
			}
		}
		if err := s.update(ctx, tx, question, `category_id = $3::uuid`, category); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "QUESTION_CATEGORY_CHANGED", question, map[string]any{"category_id": category})
	})
}
