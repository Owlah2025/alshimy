//go:build integration

package catalog

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// seedSectionOwner creates a Student holding one SECTION Entitlement on the
// given Section of the fixture Course, ACTIVE or REVOKED, and returns the
// Entitlement identity.
func seedSectionOwner(t *testing.T, f *d5Fixture, sectionID string, revoked bool) string {
	t.Helper()
	studentID, invitationID, entitlementID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	email := studentID + "@example.com"
	now := time.Now().UTC()
	if _, err := f.p.Exec(f.ctx, `
		INSERT INTO accounts (id, normalized_email, email, role, status, display_name)
		VALUES ($1::uuid, $2, $2, 'STUDENT', 'ACTIVE', 'Student')`, studentID, email); err != nil {
		t.Fatalf("seeding student: %v", err)
	}
	if _, err := f.p.Exec(f.ctx, `
		INSERT INTO course_access_invitations (id, course_id, email, normalized_email, created_by_account_id, accepted_by_account_id, decided_by_account_id, state)
		VALUES ($1::uuid, $2::uuid, $3, $3, $4::uuid, $5::uuid, $4::uuid, 'APPROVED')`,
		invitationID, f.courseID, email, f.adminID, studentID); err != nil {
		t.Fatalf("seeding invitation: %v", err)
	}
	state, revokedAt := "ACTIVE", any(nil)
	if revoked {
		state, revokedAt = "REVOKED", now.Add(-time.Minute)
	}
	if _, err := f.p.Exec(f.ctx, `
		INSERT INTO entitlements (id, student_account_id, scope_kind, scope_id, course_id, grant_source, source_invitation_id,
		                          original_access_ends_at, access_ends_at, retirement_eligibility_at, state, revoked_at)
		VALUES ($1::uuid, $2::uuid, 'SECTION', $3::uuid, $4::uuid, 'MANUAL_INVITATION', $5::uuid, $6, $6, $7, $8, $9)`,
		entitlementID, studentID, sectionID, f.courseID, invitationID, now.Add(30*24*time.Hour), now.Add(-time.Hour), state, revokedAt); err != nil {
		t.Fatalf("seeding section entitlement: %v", err)
	}
	return entitlementID
}

type preservationRow struct{ entitlement, lesson, from, to, revision string }

func preservations(t *testing.T, f *d5Fixture) []preservationRow {
	t.Helper()
	rows, err := f.p.Query(f.ctx, `
		SELECT entitlement_id::text, lesson_identity_id::text, from_section_identity_id::text,
		       to_section_identity_id::text, course_revision_id::text
		FROM course_lesson_preservations ORDER BY created_at, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var result []preservationRow
	for rows.Next() {
		var row preservationRow
		if err := rows.Scan(&row.entitlement, &row.lesson, &row.from, &row.to, &row.revision); err != nil {
			t.Fatal(err)
		}
		result = append(result, row)
	}
	return result
}

func sectionLessonOrder(revision *CourseRevision, sectionID string) []string {
	for _, section := range revision.Sections {
		if section.SectionIdentityID == sectionID {
			ids := make([]string, 0, len(section.Lessons))
			for index, lesson := range section.Lessons {
				if lesson.Position != index {
					return append(ids, "position-gap")
				}
				ids = append(ids, lesson.LessonIdentityID)
			}
			return ids
		}
	}
	return nil
}

func equalIDs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range want {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}

// D-119 item 9: a Lesson moves between Sections of its own Course only,
// keeping its identity, video and position bookkeeping; the move is a
// candidate edit, so it preserves nothing until it is published; publication
// preserves the Lesson for the previous Section's owners at that instant and
// for nobody who buys the Section later.
func TestInstructorMovesALessonWithinItsCourse(t *testing.T) {
	f := newD5Fixture(t)
	sectionA := f.sectionIdentityID
	lessonA1 := f.lessonIdentityID

	// Live: Section A {A1, A2}, Section B {B1}.
	first := f.publishableCandidate(t)
	sectionB, err := f.repo.AddSection(f.ctx, AddSectionRequest{
		CourseID: f.courseID, RevisionID: first.ID, OwnerAccountID: f.ownerID, TitleAr: "القسم ب", TitleEn: "Section B",
	}, f.ownerID)
	if err != nil {
		t.Fatalf("AddSection: %v", err)
	}
	addVideoLesson := func(revisionID, sectionID, title string) string {
		lesson, err := f.repo.AddLesson(f.ctx, AddLessonRequest{
			CourseID: f.courseID, RevisionID: revisionID, SectionID: sectionID,
			OwnerAccountID: f.ownerID, TitleAr: title, TitleEn: title,
		}, f.ownerID)
		if err != nil {
			t.Fatalf("AddLesson %s: %v", title, err)
		}
		if _, err := f.repo.SetLessonVideo(f.ctx, f.validator, SetVideoRequest{
			CourseID: f.courseID, RevisionID: revisionID, LessonID: lesson.LessonIdentityID,
			VideoAssetVersionID: f.videoNew, OwnerAccountID: f.ownerID,
		}, f.ownerID); err != nil {
			t.Fatalf("SetLessonVideo %s: %v", title, err)
		}
		return lesson.LessonIdentityID
	}
	lessonA2 := addVideoLesson(first.ID, sectionA, "A2")
	lessonB1 := addVideoLesson(first.ID, sectionB.SectionIdentityID, "B1")
	if err := f.publish(f.ctx, first.ID); err != nil {
		t.Fatalf("publishing two sections: %v", err)
	}

	ownerA := seedSectionOwner(t, f, sectionA, false)
	seedSectionOwner(t, f, sectionA, true) // revoked: keeps nothing
	ownerB := seedSectionOwner(t, f, sectionB.SectionIdentityID, false)

	second := f.publishableCandidate(t)
	move := func(revisionID, lessonID, sectionID, owner string) (*CourseRevision, error) {
		return f.repo.MoveLesson(f.ctx, MoveLessonRequest{
			CourseID: f.courseID, RevisionID: revisionID, LessonID: lessonID,
			DestinationSectionID: sectionID, OwnerAccountID: owner,
		}, owner)
	}
	if _, err := move(second.ID, lessonA2, sectionA, f.ownerID); !errors.Is(err, ErrLessonMoveSameSection) {
		t.Fatalf("move into its own section error = %v", err)
	}
	if _, err := move(second.ID, lessonA2, sectionB.SectionIdentityID, f.adminID); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("non-owner move error = %v", err)
	}
	// A Section of another Course is never a destination.
	foreignSection := uuid.NewString()
	if _, err := f.p.Exec(f.ctx, `INSERT INTO course_section_identities (id, course_id) VALUES ($1::uuid, '60000000-0000-0000-0000-000000000001')`, foreignSection); err != nil {
		t.Fatal(err)
	}
	if _, err := move(second.ID, lessonA2, foreignSection, f.ownerID); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("cross-course move error = %v", err)
	}
	// The live revision is not a candidate.
	if _, err := move(first.ID, lessonA2, sectionB.SectionIdentityID, f.ownerID); err == nil {
		t.Fatal("moving a lesson in the live revision succeeded")
	}

	moved, err := move(second.ID, lessonA2, sectionB.SectionIdentityID, f.ownerID)
	if err != nil {
		t.Fatalf("MoveLesson: %v", err)
	}
	if got := sectionLessonOrder(moved, sectionA); !equalIDs(got, []string{lessonA1}) {
		t.Fatalf("section A after move = %v", got)
	}
	if got := sectionLessonOrder(moved, sectionB.SectionIdentityID); !equalIDs(got, []string{lessonB1, lessonA2}) {
		t.Fatalf("section B after move = %v", got)
	}
	for _, section := range moved.Sections {
		for _, lesson := range section.Lessons {
			if lesson.LessonIdentityID == lessonA2 && (lesson.VideoAssetVersionID == nil || *lesson.VideoAssetVersionID != f.videoNew) {
				t.Fatalf("moved lesson lost its video: %+v", lesson)
			}
		}
	}
	var auditCount int
	if err := f.p.QueryRow(f.ctx, `
		SELECT count(*) FROM audit_events WHERE action = 'LESSON_MOVED' AND target_id = $1
		   AND metadata->>'from_section_id' = $2 AND metadata->>'to_section_id' = $3`,
		lessonA2, sectionA, sectionB.SectionIdentityID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("LESSON_MOVED audit = %d (err=%v)", auditCount, err)
	}

	impacts, err := f.repo.CandidateMoveImpacts(f.ctx, f.courseID, second.ID, f.ownerID)
	if err != nil || len(impacts) != 1 || impacts[0].LessonID != lessonA2 || impacts[0].FromSectionID != sectionA ||
		impacts[0].ToSectionID != sectionB.SectionIdentityID || impacts[0].KeptForStudents != 1 {
		t.Fatalf("move impact = %+v, %v; want A2 A->B kept for 1", impacts, err)
	}
	if _, err := f.repo.CandidateMoveImpacts(f.ctx, f.courseID, second.ID, f.adminID); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("non-owner move impact error = %v", err)
	}
	if got := preservations(t, f); len(got) != 0 {
		t.Fatalf("a candidate move preserved %+v before publication", got)
	}

	if err := f.publish(f.ctx, second.ID); err != nil {
		t.Fatalf("publishing the move: %v", err)
	}
	want := []preservationRow{{ownerA, lessonA2, sectionA, sectionB.SectionIdentityID, second.ID}}
	if got := preservations(t, f); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("preservations after publishing the move = %+v, want %+v", got, want)
	}
	var movedCount, preservedCount string
	if err := f.p.QueryRow(f.ctx, `
		SELECT metadata->>'moved_lessons', metadata->>'preserved_grants' FROM audit_events
		 WHERE action = 'COURSE_REVISION_PUBLISHED' AND metadata->>'revision_id' = $1`, second.ID).Scan(&movedCount, &preservedCount); err != nil ||
		movedCount != "1" || preservedCount != "1" {
		t.Fatalf("publication audit moved/preserved = %s/%s (err=%v)", movedCount, preservedCount, err)
	}

	// A later buyer of Section A gets nothing moved out of it, and republishing
	// an unchanged candidate preserves nothing new.
	seedSectionOwner(t, f, sectionA, false)
	third := f.publishableCandidate(t)
	if impacts, err := f.repo.CandidateMoveImpacts(f.ctx, f.courseID, third.ID, f.ownerID); err != nil || len(impacts) != 0 {
		t.Fatalf("unchanged candidate move impact = %+v, %v", impacts, err)
	}
	if err := f.publish(f.ctx, third.ID); err != nil {
		t.Fatalf("publishing an unchanged candidate: %v", err)
	}
	if got := preservations(t, f); len(got) != 1 {
		t.Fatalf("preservations after an unchanged publication = %+v", got)
	}

	// Moving it back preserves it for Section B's owners; Section A's earlier
	// owner keeps their row.
	fourth := f.publishableCandidate(t)
	if _, err := move(fourth.ID, lessonA2, sectionA, f.ownerID); err != nil {
		t.Fatalf("moving the lesson back: %v", err)
	}
	if err := f.publish(f.ctx, fourth.ID); err != nil {
		t.Fatalf("publishing the move back: %v", err)
	}
	got := preservations(t, f)
	if len(got) != 2 || got[0] != want[0] ||
		got[1] != (preservationRow{ownerB, lessonA2, sectionB.SectionIdentityID, sectionA, fourth.ID}) {
		t.Fatalf("preservations after moving back = %+v", got)
	}

	// Preservation is access evidence: it cannot be edited or deleted.
	if _, err := f.p.Exec(f.ctx, `DELETE FROM course_lesson_preservations`); err == nil {
		t.Fatal("deleting a preservation succeeded")
	}
}
