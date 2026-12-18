//go:build integration

package catalog

import (
	"errors"
	"testing"
)

// D-119 item 11: restore rewrites the draft only, from a published revision,
// previewed first with the same plan. It never touches prices, release
// state, archive state or anything outside the revision, and it keeps every
// published Lesson so publishing the result is an ordinary publication.
func TestInstructorRestoresTheDraftFromVersionHistory(t *testing.T) {
	f := newD5Fixture(t)
	first := f.liveRevisionID(t)

	// Revision 2 adds Lesson B and renames Lesson A.
	second := f.publishableCandidate(t)
	added, err := f.repo.AddLesson(f.ctx, AddLessonRequest{
		CourseID: f.courseID, RevisionID: second.ID, SectionID: f.sectionIdentityID,
		OwnerAccountID: f.ownerID, TitleAr: "درس ب", TitleEn: "Lesson B",
	}, f.ownerID)
	if err != nil {
		t.Fatalf("AddLesson: %v", err)
	}
	if _, err := f.repo.SetLessonVideo(f.ctx, f.validator, SetVideoRequest{
		CourseID: f.courseID, RevisionID: second.ID, LessonID: added.LessonIdentityID,
		VideoAssetVersionID: f.videoNew, OwnerAccountID: f.ownerID,
	}, f.ownerID); err != nil {
		t.Fatalf("SetLessonVideo: %v", err)
	}
	if _, err := f.repo.UpdateLesson(f.ctx, UpdateLessonRequest{
		CourseID: f.courseID, RevisionID: second.ID, LessonID: f.lessonIdentityID,
		OwnerAccountID: f.ownerID, TitleAr: "عنوان جديد", TitleEn: "RENAMED A",
	}, f.ownerID); err != nil {
		t.Fatalf("UpdateLesson: %v", err)
	}
	if err := f.publish(f.ctx, second.ID); err != nil {
		t.Fatalf("publishing revision 2: %v", err)
	}
	history, err := f.repo.ListPublishedRevisions(f.ctx, f.courseID, f.ownerID)
	if err != nil || len(history) != 2 || history[0].ID != second.ID || !history[0].Live || history[1].ID != first ||
		history[1].Live || history[0].PublishedAt == nil || history[0].Lessons != 2 || history[1].Lessons != 1 {
		t.Fatalf("history = %+v (err=%v); want revision 2 live then revision 1, with publish times and counts", history, err)
	}
	if others, err := f.repo.ListPublishedRevisions(f.ctx, f.courseID, f.adminID); err != nil || len(others) != 0 {
		t.Fatalf("history for a non-owner = %+v (err=%v), want none", others, err)
	}
	// Live state that belongs to stable identities, not revisions.
	if _, err := f.repo.SetLessonRelease(f.ctx, SetLessonReleaseRequest{
		CourseID: f.courseID, LessonIdentityID: added.LessonIdentityID, InstructorAccountID: f.ownerID, State: LessonLocked,
	}); err != nil {
		t.Fatalf("locking lesson B: %v", err)
	}
	var priceChanges int
	countPrices := func() int {
		t.Helper()
		var n int
		if err := f.p.QueryRow(f.ctx, `SELECT count(*) FROM course_price_changes WHERE course_id = $1::uuid`, f.courseID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	priceChanges = countPrices()

	// An unpublished draft edit exists.
	draft := f.candidate(t)
	if _, err := f.p.Exec(f.ctx, `UPDATE course_revisions SET title_en = 'DRAFT TITLE' WHERE id = $1::uuid`, draft.ID); err != nil {
		t.Fatal(err)
	}

	request := func(source, mode, owner string) RestoreRevisionRequest {
		return RestoreRevisionRequest{CourseID: f.courseID, SourceRevisionID: source, Mode: mode, OwnerAccountID: owner}
	}
	if _, err := f.repo.PreviewRestore(f.ctx, request(first, "EVERYTHING", f.ownerID)); !errors.Is(err, ErrRestoreModeInvalid) {
		t.Fatalf("invalid mode = %v", err)
	}
	if _, err := f.repo.PreviewRestore(f.ctx, request(draft.ID, RestoreFullContent, f.ownerID)); !errors.Is(err, ErrRestoreSourceInvalid) {
		t.Fatalf("restoring from the draft itself = %v, want ErrRestoreSourceInvalid", err)
	}
	if _, err := f.repo.RestoreRevision(f.ctx, request(first, RestoreFullContent, f.adminID), f.adminID); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("non-owner restore = %v, want ErrCourseNotFound", err)
	}

	preview, err := f.repo.PreviewRestore(f.ctx, request(first, RestoreFullContent, f.ownerID))
	if err != nil {
		t.Fatalf("PreviewRestore: %v", err)
	}
	if preview.Sections != 1 || preview.Lessons != 2 || preview.KeptLessons != 1 || preview.MovedLessons != 0 || !preview.ReplacesDraftChanges {
		t.Fatalf("preview = %+v; want 1 section, 2 lessons, B kept, draft changes replaced", preview)
	}
	var audits int
	if err := f.p.QueryRow(f.ctx, `SELECT count(*) FROM audit_events WHERE action = 'COURSE_REVISION_RESTORED'`).Scan(&audits); err != nil || audits != 0 {
		t.Fatalf("preview wrote %d restore audits (err=%v)", audits, err)
	}

	restored, err := f.repo.RestoreRevision(f.ctx, request(first, RestoreFullContent, f.ownerID), f.ownerID)
	if err != nil {
		t.Fatalf("RestoreRevision: %v", err)
	}
	if restored.ID != draft.ID || restored.State != "DRAFT" {
		t.Fatalf("restore wrote %s (%s), want the draft %s", restored.ID, restored.State, draft.ID)
	}
	var firstTitle string
	if err := f.p.QueryRow(f.ctx, `SELECT title_en FROM course_revisions WHERE id = $1::uuid`, first).Scan(&firstTitle); err != nil {
		t.Fatal(err)
	}
	if restored.TitleEn != firstTitle {
		t.Fatalf("restored course title = %q, want revision 1's %q", restored.TitleEn, firstTitle)
	}
	lessons := restored.Sections[0].Lessons
	if len(restored.Sections) != 1 || len(lessons) != 2 ||
		lessons[0].LessonIdentityID != f.lessonIdentityID || lessons[0].TitleEn == "RENAMED A" ||
		lessons[1].LessonIdentityID != added.LessonIdentityID {
		t.Fatalf("restored curriculum = %+v; want A with its revision 1 title, then kept B", restored.Sections)
	}
	if got := lessonReleaseState(t, f, added.LessonIdentityID); got != LessonLocked {
		t.Fatalf("lesson B release state after restore = %s, want LOCKED untouched", got)
	}
	if countPrices() != priceChanges {
		t.Fatal("restore wrote a price change")
	}
	var mode, source string
	if err := f.p.QueryRow(f.ctx, `
		SELECT metadata->>'mode', metadata->>'source_revision_id' FROM audit_events
		 WHERE action = 'COURSE_REVISION_RESTORED' AND target_id = $1`, draft.ID).Scan(&mode, &source); err != nil ||
		mode != RestoreFullContent || source != first {
		t.Fatalf("restore audit = %s %s (err=%v)", mode, source, err)
	}

	// Structure only keeps the draft's content for Lessons it still holds.
	if _, err := f.p.Exec(f.ctx, `
		UPDATE course_lessons cl SET allow_public_preview = true FROM course_sections cs
		 WHERE cl.section_id = cs.id AND cs.revision_id = $1::uuid AND cl.lesson_identity_id = $2::uuid`,
		draft.ID, f.lessonIdentityID); err != nil {
		t.Fatal(err)
	}
	structure, err := f.repo.RestoreRevision(f.ctx, request(second.ID, RestoreStructureOnly, f.ownerID), f.ownerID)
	if err != nil {
		t.Fatalf("structure-only restore: %v", err)
	}
	if got := structure.Sections[0].Lessons[0]; got.TitleEn != "RENAMED A" || !got.AllowPublicPreview {
		t.Fatalf("structure-only lesson A = %+v; want revision 2's title with the draft's preview intent", got)
	}
	if structure.TitleEn != firstTitle {
		t.Fatalf("structure-only restore changed the course text to %q", structure.TitleEn)
	}

	// The restored draft publishes as any draft does.
	if err := f.publish(f.ctx, draft.ID); err != nil {
		t.Fatalf("publishing the restored draft: %v", err)
	}
}

// A refused restore leaves nothing behind: no draft is created for a source
// that is not a published revision of this Course.
func TestRefusedRestoreCreatesNoDraft(t *testing.T) {
	f := newD5Fixture(t)
	count := func() int {
		t.Helper()
		var n int
		if err := f.p.QueryRow(f.ctx, `SELECT count(*) FROM course_revisions WHERE course_id = $1::uuid`, f.courseID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()
	for name, source := range map[string]string{
		"unknown": "00000000-0000-0000-0000-00000000dead", "other course": f.otherCourseRevisionForRestore(t),
	} {
		if _, err := f.repo.RestoreRevision(f.ctx, RestoreRevisionRequest{
			CourseID: f.courseID, SourceRevisionID: source, Mode: RestoreFullContent, OwnerAccountID: f.ownerID,
		}, f.ownerID); !errors.Is(err, ErrRestoreSourceInvalid) {
			t.Fatalf("%s source restore = %v, want ErrRestoreSourceInvalid", name, err)
		}
	}
	if after := count(); after != before {
		t.Fatalf("revisions after refused restores = %d, want %d", after, before)
	}
}

func (f *d5Fixture) otherCourseRevisionForRestore(t *testing.T) string {
	t.Helper()
	var id string
	if err := f.p.QueryRow(f.ctx, `
		SELECT cr.id::text FROM course_revisions cr
		 WHERE cr.course_id <> $1::uuid AND cr.state IN ('APPROVED', 'SUPERSEDED') LIMIT 1`, f.courseID).Scan(&id); err != nil {
		return "00000000-0000-0000-0000-00000000beef"
	}
	return id
}
