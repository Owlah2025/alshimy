//go:build integration

package identity

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// FR-010, BR-A3: a student's own name, and what is written down about it.
func TestAStudentCorrectsTheName(t *testing.T) {
	desk := newCodeDesk(t, 0)
	pool, ctx := desk.pool, context.Background()
	id := insertSessionAccount(t, pool, "student@example.com", StatusActive, true)
	students, err := NewStudents(pool, desk.codes)
	if err != nil {
		t.Fatal(err)
	}
	before, err := students.Profile(ctx, id)
	if err != nil || before.Name != "Session Student" || before.NameComplete || before.NameLocked || before.Email != "student@example.com" || before.Telegram != nil {
		t.Fatalf("the profile of an old account = %+v, %v", before, err)
	}

	for typed, want := range map[string]NameError{"سارة أحمد": NameTooFewWords, "Sara Ahmed Mahmoud": NameLettersOnly} {
		var refused NameError
		if _, err := students.Rename(ctx, id, typed, "request-name"); !errors.As(err, &refused) || refused != want {
			t.Errorf("%q was answered %v", typed, err)
		}
	}
	const name = "سارة أحمد محمود"
	for range 2 {
		if got, err := students.Rename(ctx, id, "  سارة  أحمد محمود\u200f", "request-name"); err != nil || got.Name != name || !got.NameComplete {
			t.Fatalf("the new name = %+v, %v", got, err)
		}
	}

	rows, err := pool.Query(ctx, `SELECT event_type || ' ' || account_revision || ' ' || evidence::text FROM identity_security_events
		WHERE account_id = $1::uuid AND event_type = 'STUDENT_NAME_CHANGED'`, id)
	if err != nil {
		t.Fatal(err)
	}
	events, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(events) != 1 || strings.Contains(events[0], "سارة") || strings.Contains(events[0], "Session") {
		t.Errorf("one change and one repeat left %q, %v", events, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE accounts SET name_locked_at = now() WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := students.Rename(ctx, id, "سارة أحمد علي", "request-name"); !errors.Is(err, ErrNameLocked) {
		t.Errorf("a locked name was answered %v", err)
	}
	if got, err := students.Profile(ctx, id); err != nil || got.Name != name || !got.NameLocked {
		t.Errorf("after the refusal %+v, %v", got, err)
	}

	stopped := insertSessionAccount(t, pool, "stopped@example.com", StatusSuspended, true)
	for _, account := range []string{stopped, "00000000-0000-4000-8000-000000000001"} {
		if _, err := students.Profile(ctx, account); !errors.Is(err, ErrAccountNotFound) {
			t.Errorf("the profile of %s: %v", account, err)
		}
		if _, err := students.Rename(ctx, account, name, "request-name"); !errors.Is(err, ErrAccountNotFound) {
			t.Errorf("the name of %s: %v", account, err)
		}
	}
}
