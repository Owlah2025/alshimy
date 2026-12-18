package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CheckLessonReleaseRollbackSafety is the preflight for 61 -> 60.
//
// Schema 60 has no release state, so rolling back with an unreleased or
// Temporarily locked Lesson would make it available to every entitled
// Student. 0061 down refuses on its own, but golang-migrate marks the target
// version dirty before running the SQL; refusing here first keeps the marker
// intact. The condition matches the down migration's exactly.
func CheckLessonReleaseRollbackSafety(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return errors.New("database pool is required")
	}
	var present bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM course_lesson_identities WHERE release_state <> 'RELEASED')
	`).Scan(&present); err != nil {
		return fmt.Errorf("checking lesson release rollback safety: %w", err)
	}
	if present {
		return errors.New("cannot roll back 0061: a Lesson is unreleased or temporarily locked; " +
			"release it through the audited Instructor action first, or retain schema 61")
	}
	return nil
}
