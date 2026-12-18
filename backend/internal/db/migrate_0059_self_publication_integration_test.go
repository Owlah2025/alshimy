//go:build integration

package db

import (
	"context"
	"strings"
	"testing"
)

// D-119: 0059 returns review-era PENDING_REVIEW candidates to DRAFT without
// publishing, approving, or deleting anything, leaves CHANGES_REQUESTED and
// published Courses alone, and refuses to roll back over Admin review state.
func TestSelfPublicationMigrationConvertsReviewEraState(t *testing.T) {
	freshDatabase(t)
	m := openMigrator(t)
	if err := m.Migrate(58); err != nil {
		t.Fatalf("migrating to 58: %v", err)
	}
	pool := openPool(t)
	ctx := context.Background()

	const (
		instructorID   = "71000000-0000-0000-0000-000000000001"
		adminID        = "71000000-0000-0000-0000-000000000002"
		pendingCourse  = "71000000-0000-0000-0000-000000000010"
		changesCourse  = "71000000-0000-0000-0000-000000000011"
		pendingRev     = "71000000-0000-0000-0000-000000000020"
		changesRev     = "71000000-0000-0000-0000-000000000021"
		publishedCours = "71000000-0000-0000-0000-000000000012"
		publishedRev   = "71000000-0000-0000-0000-000000000022"
	)
	for _, statement := range []string{
		`INSERT INTO accounts (id, normalized_email, email, role, status, display_name, email_verified_at) VALUES
		 ('` + instructorID + `', 'v3-i@example.com', 'v3-i@example.com', 'INSTRUCTOR', 'ACTIVE', 'Instructor', now()),
		 ('` + adminID + `', 'v3-a@example.com', 'v3-a@example.com', 'ADMIN', 'ACTIVE', 'Admin', now())`,
		`INSERT INTO courses (id, owner_account_id, lifecycle) VALUES
		 ('` + pendingCourse + `', '` + instructorID + `', 'PENDING_REVIEW'),
		 ('` + changesCourse + `', '` + instructorID + `', 'CHANGES_REQUESTED'),
		 ('` + publishedCours + `', '` + instructorID + `', 'DRAFT')`,
		`INSERT INTO course_revisions (id, course_id, state, revision_number, title_ar, title_en, submitted_at, review_reason) VALUES
		 ('` + pendingRev + `', '` + pendingCourse + `', 'PENDING_REVIEW', 1, 'مقرر', 'Course', now(), NULL),
		 ('` + changesRev + `', '` + changesCourse + `', 'CHANGES_REQUESTED', 1, 'مقرر', 'Course', now(), 'Fix the audio'),
		 ('` + publishedRev + `', '` + publishedCours + `', 'APPROVED', 1, 'مقرر', 'Course', now(), NULL)`,
		`UPDATE courses SET lifecycle = 'PUBLISHED', live_revision_id = '` + publishedRev + `' WHERE id = '` + publishedCours + `'`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("seeding schema 58: %v", err)
		}
	}

	if err := m.Migrate(59); err != nil {
		t.Fatalf("migrating 58 -> 59: %v", err)
	}

	expect := map[string][2]string{
		pendingCourse:  {"DRAFT", "DRAFT"},
		changesCourse:  {"CHANGES_REQUESTED", "CHANGES_REQUESTED"},
		publishedCours: {"PUBLISHED", "APPROVED"},
	}
	for course, want := range expect {
		var lifecycle, state string
		var live *string
		if err := pool.QueryRow(ctx, `SELECT c.lifecycle, r.state, c.live_revision_id::text FROM courses c
			JOIN course_revisions r ON r.course_id = c.id WHERE c.id = $1::uuid`, course).Scan(&lifecycle, &state, &live); err != nil {
			t.Fatal(err)
		}
		if lifecycle != want[0] || state != want[1] {
			t.Fatalf("course %s after 0059 = %s/%s, want %s/%s", course, lifecycle, state, want[0], want[1])
		}
		if course == pendingCourse && live != nil {
			t.Fatalf("0059 published the pending course: live %s", *live)
		}
	}
	var reason string
	if err := pool.QueryRow(ctx, `SELECT review_reason FROM course_revisions WHERE id = $1::uuid`, changesRev).Scan(&reason); err != nil || reason != "Fix the audio" {
		t.Fatalf("CHANGES_REQUESTED reason = %q (err %v), want kept", reason, err)
	}

	// Admin review state blocks the rollback, first in the preflight, then in SQL.
	var eventID string
	if err := pool.QueryRow(ctx, `INSERT INTO audit_events (actor_role, actor_descriptor, action, module, target_type, target_id, reason)
		VALUES ('ADMIN', 'fixture', 'COURSE_PRICE_CHANGED', 'CATALOG_AND_AUTHORING', 'COURSE', $1, 'fixture') RETURNING id::text`, pendingCourse).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO admin_activity_reviews (audit_event_id, state, updated_by_account_id) VALUES ($1::uuid, 'REVIEWED', $2::uuid)`, eventID, adminID); err != nil {
		t.Fatalf("storing a review: %v", err)
	}
	if err := CheckActivityReviewRollbackSafety(ctx, pool); err == nil || !strings.Contains(err.Error(), "cannot roll back 0059") {
		t.Fatalf("preflight with reviews present: err = %v, want refusal", err)
	}
	if err := m.Steps(-1); err == nil || !strings.Contains(err.Error(), "cannot roll back 0059") {
		t.Fatalf("down with reviews present: err = %v, want refusal", err)
	}
}

// With no review state, 0059 down restores the schema-58 shape and leaves the
// converted drafts as drafts.
func TestSelfPublicationMigrationDownIsCleanWhenEmpty(t *testing.T) {
	freshDatabase(t)
	m := openMigrator(t)
	if err := m.Migrate(59); err != nil {
		t.Fatalf("migrating to 59: %v", err)
	}
	if err := m.Steps(-1); err != nil {
		t.Fatalf("0059 down with no reviews: %v", err)
	}
	version, dirty, err := m.Version()
	if err != nil || version != 58 || dirty {
		t.Fatalf("version after down = %d dirty=%v err=%v, want clean 58", version, dirty, err)
	}
	pool := openPool(t)
	var exists bool
	if err := pool.QueryRow(context.Background(), `SELECT to_regclass('admin_activity_reviews') IS NOT NULL OR to_regclass('admin_activity_review_notes') IS NOT NULL`).Scan(&exists); err != nil || exists {
		t.Fatalf("review tables after down: exists=%v err=%v", exists, err)
	}
}
