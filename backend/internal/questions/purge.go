package questions

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Purge takes away what is not needed any more (research R10). It runs every hour,
// so that a restored backup does not keep it for a day.
func Purge(ctx context.Context, db *pgxpool.Pool, now time.Time) error {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		return errors.New("questions: the time of Cairo is not known here")
	}
	if _, err := db.Exec(ctx, `DELETE FROM question_counters WHERE day < $1::date - 1`, dayIn(cairo, now)); err != nil {
		return failed("deleting earlier counts", err)
	}
	return nil
}
