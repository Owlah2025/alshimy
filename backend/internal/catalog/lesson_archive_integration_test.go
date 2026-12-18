//go:build integration

package catalog

import (
	"errors"
	"testing"
)

// D-119 (prototype 3.7): a published Lesson is archived, never deleted. The
// archive is an immediate, audited, permanent owner action on a live Lesson;
// the Course always keeps one Lesson that is not archived.
func TestInstructorArchivesAPublishedLesson(t *testing.T) {
	f := newD5Fixture(t)
	archive := func(lessonID, actor string) (*LessonArchive, error) {
		return f.repo.ArchiveLesson(f.ctx, ArchiveLessonRequest{
			CourseID: f.courseID, LessonIdentityID: lessonID, InstructorAccountID: actor,
		})
	}

	if _, err := archive(f.lessonIdentityID, f.ownerID); !errors.Is(err, ErrLastCurriculumLesson) {
		t.Fatalf("archiving the only lesson = %v, want ErrLastCurriculumLesson", err)
	}

	first := f.publishableCandidate(t)
	added, err := f.repo.AddLesson(f.ctx, AddLessonRequest{
		CourseID: f.courseID, RevisionID: first.ID, SectionID: f.sectionIdentityID,
		OwnerAccountID: f.ownerID, TitleAr: "درس ثان", TitleEn: "Second lesson",
	}, f.ownerID)
	if err != nil {
		t.Fatalf("AddLesson: %v", err)
	}
	if _, err := f.repo.SetLessonVideo(f.ctx, f.validator, SetVideoRequest{
		CourseID: f.courseID, RevisionID: first.ID, LessonID: added.LessonIdentityID,
		VideoAssetVersionID: f.videoNew, OwnerAccountID: f.ownerID,
	}, f.ownerID); err != nil {
		t.Fatalf("SetLessonVideo: %v", err)
	}
	if _, err := archive(added.LessonIdentityID, f.ownerID); !errors.Is(err, ErrLessonNotInLiveCourse) {
		t.Fatalf("archiving a lesson outside the live course = %v, want ErrLessonNotInLiveCourse", err)
	}
	if err := f.publish(f.ctx, first.ID); err != nil {
		t.Fatalf("publishing the second lesson: %v", err)
	}

	if _, err := archive(f.lessonIdentityID, f.adminID); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("non-owner archive = %v, want ErrCourseNotFound", err)
	}
	archived, err := archive(f.lessonIdentityID, f.ownerID)
	if err != nil || archived.ArchivedAt.IsZero() {
		t.Fatalf("archive = %+v, %v", archived, err)
	}
	again, err := archive(f.lessonIdentityID, f.ownerID)
	if err != nil || !again.ArchivedAt.Equal(archived.ArchivedAt) {
		t.Fatalf("repeated archive = %+v, %v; want the original instant", again, err)
	}
	if _, err := archive(added.LessonIdentityID, f.ownerID); !errors.Is(err, ErrLastCurriculumLesson) {
		t.Fatalf("archiving the last unarchived lesson = %v, want ErrLastCurriculumLesson", err)
	}

	var audits int
	var role, target string
	if err := f.p.QueryRow(f.ctx, `
		SELECT count(*), min(actor_role), min(target_id) FROM audit_events WHERE action = 'COURSE_LESSON_ARCHIVED'
	`).Scan(&audits, &role, &target); err != nil || audits != 1 || role != "INSTRUCTOR" || target != f.lessonIdentityID {
		t.Fatalf("archive audit = %d %s %s (err=%v), want one instructor event on the lesson", audits, role, target, err)
	}

	// The archived Lesson stays in the live revision and in the next candidate,
	// flagged, and still cannot be deleted from either.
	candidate := f.publishableCandidate(t)
	graph, err := f.repo.GetCourseRevisionGraph(f.ctx, f.courseID, candidate.ID)
	if err != nil {
		t.Fatal(err)
	}
	flagged := false
	for _, section := range graph.EditableRevision.Sections {
		for _, lesson := range section.Lessons {
			if lesson.LessonIdentityID == f.lessonIdentityID {
				flagged = lesson.Archived && lesson.Published
			}
		}
	}
	if !flagged {
		t.Fatal("the candidate does not report the archived lesson as archived and published")
	}
	if err := f.repo.DeleteLesson(f.ctx, DeleteLessonRequest{
		CourseID: f.courseID, RevisionID: candidate.ID, LessonID: f.lessonIdentityID, OwnerAccountID: f.ownerID,
	}, f.ownerID); !errors.Is(err, ErrLessonPublished) {
		t.Fatalf("deleting an archived lesson = %v, want ErrLessonPublished", err)
	}

	// Frozen, it no longer gates publishing: a legacy archived Lesson with no
	// video does not block the Course, while the same gap on a live Lesson does.
	if _, err := f.p.Exec(f.ctx, `
		UPDATE course_lessons cl SET video_asset_version_id = NULL FROM course_sections cs
		 WHERE cl.section_id = cs.id AND cs.revision_id = $1::uuid AND cl.lesson_identity_id = $2::uuid`,
		candidate.ID, f.lessonIdentityID); err != nil {
		t.Fatalf("clearing the archived lesson's video: %v", err)
	}
	if err := f.publish(f.ctx, candidate.ID); err != nil {
		t.Fatalf("publishing with an incomplete archived lesson: %v", err)
	}
	next := f.publishableCandidate(t)
	if _, err := f.p.Exec(f.ctx, `
		UPDATE course_lessons cl SET video_asset_version_id = NULL FROM course_sections cs
		 WHERE cl.section_id = cs.id AND cs.revision_id = $1::uuid AND cl.lesson_identity_id = $2::uuid`,
		next.ID, added.LessonIdentityID); err != nil {
		t.Fatalf("clearing the live lesson's video: %v", err)
	}
	if err := f.publish(f.ctx, next.ID); err == nil {
		t.Fatal("published a course whose unarchived lesson has no video")
	}
}

// A file is renamed in the candidate in place: same Asset Version, kind and
// position, new display names, one audit event.
func TestInstructorRenamesALessonFile(t *testing.T) {
	f := newD5Fixture(t)
	candidate := f.candidate(t)
	original := candidate.Sections[0].Lessons[0].Files[0]
	rename := func(revisionID, actor, ar, en string) (*LessonFile, error) {
		return f.repo.RenameLessonFile(f.ctx, RenameLessonFileRequest{
			CourseID: f.courseID, RevisionID: revisionID, LessonID: f.lessonIdentityID,
			FileID: original.ID, OwnerAccountID: actor, DisplayNameAr: ar, DisplayNameEn: en,
		}, actor)
	}
	if _, err := rename(candidate.ID, f.ownerID, "  ", "Notes"); !errors.Is(err, ErrLessonFileNameInvalid) {
		t.Fatalf("blank name = %v, want ErrLessonFileNameInvalid", err)
	}
	if _, err := rename(candidate.ID, f.adminID, "ملاحظات", "Notes"); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("non-owner rename = %v, want ErrCourseNotFound", err)
	}
	if _, err := rename(f.liveID, f.ownerID, "ملاحظات", "Notes"); err == nil {
		t.Fatal("the live revision accepted a file rename")
	}
	renamed, err := rename(candidate.ID, f.ownerID, " ملاحظات الدرس ", "Lesson notes")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if renamed.DisplayNameAr != "ملاحظات الدرس" || renamed.DisplayNameEn != "Lesson notes" ||
		renamed.AssetVersionID != original.AssetVersionID || renamed.Kind != original.Kind || renamed.Position != original.Position {
		t.Fatalf("renamed file = %+v, original %+v", renamed, original)
	}
	var audits int
	if err := f.p.QueryRow(f.ctx, `SELECT count(*) FROM audit_events WHERE action = 'LESSON_FILE_RENAMED' AND target_id = $1`,
		original.ID).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("rename audits = %d (err=%v), want 1", audits, err)
	}
}

// D-119: the publication gate behind the delete refusal and restore. A
// revision that would drop a Lesson the published Course holds is never
// published, however the row went missing.
func TestPublicationRefusesARevisionThatDropsAPublishedLesson(t *testing.T) {
	f := newD5Fixture(t)
	candidate := f.publishableCandidate(t)
	if _, err := f.p.Exec(f.ctx, `
		DELETE FROM course_lessons cl USING course_sections cs
		WHERE cl.section_id = cs.id AND cs.revision_id = $1::uuid AND cl.lesson_identity_id = $2::uuid
	`, candidate.ID, f.lessonIdentityID); err != nil {
		t.Fatalf("dropping the published lesson from the candidate: %v", err)
	}
	err := f.publish(f.ctx, candidate.ID)
	var validation *SubmissionValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("publishing a revision that drops a published lesson = %v, want a validation refusal", err)
	}
	found := false
	for _, violation := range validation.Violations {
		found = found || (violation.Code == "PUBLISHED_LESSON_MISSING" && violation.Target == "lesson:"+f.lessonIdentityID)
	}
	if !found {
		t.Fatalf("violations = %+v, want PUBLISHED_LESSON_MISSING for the lesson", validation.Violations)
	}
}

// A Section listed for sale must keep a Lesson a new buyer could open, so its
// last open Lesson is not archived until the Section is withdrawn from sale.
func TestArchiveKeepsAnOpenLessonInASectionListedForSale(t *testing.T) {
	f := newD5Fixture(t)
	candidate := f.publishableCandidate(t)
	section, err := f.repo.AddSection(f.ctx, AddSectionRequest{
		CourseID: f.courseID, RevisionID: candidate.ID, OwnerAccountID: f.ownerID,
		TitleAr: "قسم للبيع", TitleEn: "Section for sale",
	}, f.ownerID)
	if err != nil {
		t.Fatalf("AddSection: %v", err)
	}
	lesson, err := f.repo.AddLesson(f.ctx, AddLessonRequest{
		CourseID: f.courseID, RevisionID: candidate.ID, SectionID: section.SectionIdentityID,
		OwnerAccountID: f.ownerID, TitleAr: "درس القسم", TitleEn: "Section lesson",
	}, f.ownerID)
	if err != nil {
		t.Fatalf("AddLesson: %v", err)
	}
	if _, err := f.repo.SetLessonVideo(f.ctx, f.validator, SetVideoRequest{
		CourseID: f.courseID, RevisionID: candidate.ID, LessonID: lesson.LessonIdentityID,
		VideoAssetVersionID: f.videoNew, OwnerAccountID: f.ownerID,
	}, f.ownerID); err != nil {
		t.Fatalf("SetLessonVideo: %v", err)
	}
	if err := f.publish(f.ctx, candidate.ID); err != nil {
		t.Fatalf("publishing the section: %v", err)
	}
	setListed := func(listed bool) {
		t.Helper()
		if _, err := f.p.Exec(f.ctx, `UPDATE course_section_identities SET listed_for_sale = $2 WHERE id = $1::uuid`,
			section.SectionIdentityID, listed); err != nil {
			t.Fatal(err)
		}
	}
	archive := func() (*LessonArchive, error) {
		return f.repo.ArchiveLesson(f.ctx, ArchiveLessonRequest{
			CourseID: f.courseID, LessonIdentityID: lesson.LessonIdentityID, InstructorAccountID: f.ownerID,
		})
	}

	setListed(true)
	if _, err := archive(); !errors.Is(err, ErrLastListedSectionLesson) {
		t.Fatalf("archiving the last open lesson of a listed section = %v, want ErrLastListedSectionLesson", err)
	}
	var retired bool
	if err := f.p.QueryRow(f.ctx, `SELECT retired_at IS NOT NULL FROM course_lesson_identities WHERE id = $1::uuid`,
		lesson.LessonIdentityID).Scan(&retired); err != nil || retired {
		t.Fatalf("refused archive retired the lesson = %v (err=%v)", retired, err)
	}
	setListed(false)
	if archived, err := archive(); err != nil || archived.ArchivedAt.IsZero() {
		t.Fatalf("archive after withdrawing the section = %+v, %v", archived, err)
	}
}
