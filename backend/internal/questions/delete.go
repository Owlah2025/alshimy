package questions

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// Delete takes a question away with everything in it, in every state (FR-038): the
// asker, the answer, its sendings and the private link at once, and the files of its
// recordings with the next runs of the worker. The audit log keeps its code. The
// asker's questions of the day are counted as before.
func (s *Service) Delete(ctx context.Context, actor content.Actor, id string, version int) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		question, err := hold(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := question.allows(version, everyState...); err != nil {
			return err
		}
		if _, err := stopSendings(ctx, tx, question.id.String()); err != nil {
			return err
		}
		if err := s.takeBack(ctx, tx, question); err != nil {
			return err
		}
		if err := media.ExpireOwnedTx(ctx, tx, s.now(), ownerQuestion, question.id.String()); err != nil {
			return failed("letting recordings go", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM questions WHERE id = $1`, question.id); err != nil {
			return failed("deleting a question", err)
		}
		return s.audit(ctx, tx, actor, "QUESTION_DELETED", question, nil)
	})
}
