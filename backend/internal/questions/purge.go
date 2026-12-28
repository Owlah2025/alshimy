package questions

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DetailsDays is how many days after a question was answered or closed its asker is
// known (BR-D1, Q1). «الخصوصية» promises this number, and a test of the web compares
// the two.
const DetailsDays = 180

// forgottenAtOnce is how many askers one transaction forgets.
const forgottenAtOnce = 500

// Purge takes away what is not needed any more (research R10). It runs every hour,
// so that a restored backup does not keep it for a day. A part that fails does not
// hold up the other.
func Purge(ctx context.Context, db *pgxpool.Pool, now time.Time) error {
	return errors.Join(forgetAskers(ctx, db, now), forgetCounts(ctx, db, now))
}

func forgetCounts(ctx context.Context, db *pgxpool.Pool, now time.Time) error {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		return errors.New("questions: the time of Cairo is not known here")
	}
	if _, err := db.Exec(ctx, `DELETE FROM question_counters WHERE day < $1::date - 1`, dayIn(cairo, now)); err != nil {
		return failed("deleting earlier counts", err)
	}
	return nil
}

// forgetAskers empties the address, the name and the chat of questions that are over
// for DetailsDays (FR-037). A sending that has not ended by then ends. The question,
// its answer and the private link stay; one that nobody finished keeps its asker,
// because without them the answer would not arrive.
func forgetAskers(ctx context.Context, db *pgxpool.Pool, now time.Time) error {
	for {
		forgotten := 0
		if err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			// One that an admin holds in this moment waits for the next run.
			rows, err := tx.Query(ctx, `
				SELECT id::text FROM questions WHERE finished_at < $1 AND personal_deleted_at IS NULL
				 ORDER BY finished_at LIMIT $2 FOR NO KEY UPDATE SKIP LOCKED`, now.Add(-DetailsDays*24*time.Hour), forgottenAtOnce)
			if err != nil {
				return err
			}
			due, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || len(due) == 0 {
				return err
			}
			forgotten = len(due)
			if _, err := stopSendings(ctx, tx, due...); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
				UPDATE questions SET email = NULL, name = NULL, telegram_chat_id = NULL, telegram_linked_at = NULL, start_hash = NULL,
				       personal_deleted_at = $2
				 WHERE id = ANY($1::uuid[])`, due, now)
			return err
		}); err != nil {
			return failed("forgetting askers", err)
		}
		if forgotten < forgottenAtOnce {
			return nil
		}
	}
}

// stopSendings ends the sendings of these questions that have not ended, and says how
// many there were. The worker may be ending one in this moment and handing the answer
// to another way: the first statement waits for it, so that the second finds what it
// left. Whoever calls this holds the questions.
func stopSendings(ctx context.Context, tx pgx.Tx, questions ...string) (int64, error) {
	if _, err := tx.Exec(ctx, `
		SELECT 1 FROM answer_deliveries WHERE question_id = ANY($1::uuid[]) AND status IN ('waiting', 'sending') ORDER BY id FOR UPDATE`,
		questions); err != nil {
		return 0, failed("waiting for a sending", err)
	}
	stopped, err := tx.Exec(ctx, `
		UPDATE answer_deliveries SET status = 'cancelled', claim = NULL, claimed_until = NULL
		 WHERE question_id = ANY($1::uuid[]) AND status IN ('waiting', 'sending')`, questions)
	if err != nil {
		return 0, failed("stopping a sending", err)
	}
	return stopped.RowsAffected(), nil
}
