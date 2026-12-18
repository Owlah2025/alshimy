package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CheckLessonMoveRollbackSafety is the preflight for 62 -> 61.
//
// Schema 61 pins every Lesson row to the Section its identity was created in
// and has no preservation. Rolling back with a moved Lesson would fail the
// restored constraint, and dropping preservation would take a kept Lesson away
// from the Students who own it. 0062 down refuses on its own, but
// golang-migrate marks the target version dirty before running the SQL;
// refusing here first keeps the marker intact. The conditions match the down
// migration's exactly.
func CheckLessonMoveRollbackSafety(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return errors.New("database pool is required")
	}
	var preserved, moved bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM course_lesson_preservations),
		       EXISTS (
		           SELECT 1 FROM course_lessons cl
		           JOIN course_lesson_identities cli ON cli.id = cl.lesson_identity_id
		           WHERE cli.section_identity_id <> cl.section_identity_id
		       )
	`).Scan(&preserved, &moved); err != nil {
		return fmt.Errorf("checking lesson move rollback safety: %w", err)
	}
	if preserved {
		return errors.New("cannot roll back 0062: a moved Lesson is preserved for a Student; retain schema 62")
	}
	if moved {
		return errors.New("cannot roll back 0062: a Lesson is in a Section other than the one it was created in; " +
			"move it back or delete the candidate that moved it, or retain schema 62")
	}
	return nil
}
