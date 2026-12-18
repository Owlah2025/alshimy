package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CheckActivityReviewRollbackSafety is the preflight for 59 -> 58.
//
// 0059 down refuses on its own while any Admin activity review or note exists,
// but golang-migrate marks the target version dirty before running the SQL, so
// a refusal there would leave a dirty marker over an intact schema 59. Refusing
// here first keeps the marker exactly as it was.
func CheckActivityReviewRollbackSafety(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return errors.New("database pool is required")
	}
	var reviews, notes bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM admin_activity_reviews),
		       EXISTS (SELECT 1 FROM admin_activity_review_notes)
	`).Scan(&reviews, &notes); err != nil {
		return fmt.Errorf("checking activity review rollback safety: %w", err)
	}
	if reviews || notes {
		return errors.New("cannot roll back 0059: Admin activity reviews or notes exist; " +
			"retain schema 59, or export them through an approved, audited operation first")
	}
	return nil
}
