package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CheckLessonCopyRollbackSafety is the preflight for 63 -> 62. It refuses on
// the same condition as 0063 down, before golang-migrate marks the version
// dirty.
func CheckLessonCopyRollbackSafety(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return errors.New("database pool is required")
	}
	var copied bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM media_copy_jobs)`).Scan(&copied); err != nil {
		return fmt.Errorf("checking lesson copy rollback safety: %w", err)
	}
	if copied {
		return errors.New("cannot roll back 0063: a lesson media copy exists; retain schema 63")
	}
	return nil
}
