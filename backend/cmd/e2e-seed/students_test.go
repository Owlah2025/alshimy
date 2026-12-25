//go:build !production

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// The students of spec 007, with invented names and the throwaway password of
// every seeded account. seededStudentID is one of before: two words, nothing
// heard, and no test changes it.
var seededStudents = []struct {
	id, email, name string
	locked          bool
}{
	{"a7000000-0000-0000-0000-000000000002", "listener@example.test", "سارة أحمد محمود", false},
	{"a7000000-0000-0000-0000-000000000003", "locked@example.test", "خالد سعيد عمر", true},
	// One test corrects this name.
	{"a7000000-0000-0000-0000-000000000004", "short@example.test", "منى سالم", false},
}

// listenerID heard the first lessons of two series and stopped in the next one.
var listenerID = seededStudents[0].id

func seedStudents(ctx context.Context, tx pgx.Tx, passwordHash string, now time.Time) error {
	for _, student := range seededStudents {
		if _, err := tx.Exec(ctx, `
			INSERT INTO accounts (id, normalized_email, email, role, status, display_name, email_verified_at, name_locked_at)
			VALUES ($1::uuid, $2, $2, 'STUDENT', 'ACTIVE', $3, $4, CASE WHEN $5 THEN $4::timestamptz END)`,
			student.id, student.email, student.name, now, student.locked); err != nil {
			return fmt.Errorf("student %s: %w", student.email, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO password_credentials (account_id, password_hash, state) VALUES ($1::uuid, $2, 'ACTIVE')`,
			student.id, passwordHash); err != nil {
			return fmt.Errorf("credential of %s: %w", student.email, err)
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO listening_progress (account_id, item_id, position_sec, duration_sec, position_at, heard, heard_at)
		SELECT $1::uuid, id, CASE WHEN place <= heard THEN duration_sec ELSE duration_sec / 3 END, duration_sec, at, place <= heard,
		       CASE WHEN place <= heard THEN at END
		  FROM (SELECT i.id, COALESCE(i.duration_sec, 2700) AS duration_sec,
		               row_number() OVER lessons AS place,
		               GREATEST(1, count(*) OVER (PARTITION BY i.series_id) * 3 / 8) AS heard,
		               timestamptz '2026-12-01T18:00:00Z' + row_number() OVER lessons * interval '1 day'
		                 - CASE WHEN s.slug = 'شرح-متن-أبي-شجاع' THEN interval '12 hours' ELSE interval '0' END AS at
		          FROM public_items i JOIN public_series s ON s.id = i.series_id
		         WHERE s.slug IN ('شرح-كتاب-التوحيد', 'شرح-متن-أبي-شجاع')
		        WINDOW lessons AS (PARTITION BY i.series_id ORDER BY i.number)) lesson
		 WHERE place <= heard + 1`, listenerID); err != nil {
		return fmt.Errorf("what %s heard: %w", listenerID, err)
	}
	return nil
}
