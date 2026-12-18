//go:build integration

package catalog

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func (f *d5Fixture) lessonViolations(t *testing.T, courseID, revisionID, lessonID string) []string {
	t.Helper()
	tx, err := f.p.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(f.ctx)
	row, err := f.repo.LockCourse(f.ctx, tx, courseID)
	if err != nil {
		t.Fatal(err)
	}
	revision, err := f.repo.loadRevisionGraphByIDTx(f.ctx, tx, revisionID)
	if err != nil {
		t.Fatal(err)
	}
	validation, err := validateCourseForSubmission(f.ctx, submissionValidationRequest{
		tx: tx, validator: newTxAssetVersionValidator(tx), courseID: courseID, revision: revision, course: row,
	})
	if err != nil {
		t.Fatalf("validation error: %v", err)
	}
	var codes []string
	if validation != nil {
		for _, violation := range validation.Violations {
			if violation.Target == "lesson:"+lessonID {
				codes = append(codes, violation.Code)
			}
		}
	}
	return codes
}

// D-119 item 10: an Instructor copies a Lesson to another of their own
// Courses. The copy is a new Lesson identity in the destination's draft and
// carries no Students, access or progress. Structure only copies the title. A
// full copy duplicates finished media into new Asset Versions owned by the
// destination Course, asynchronously, and the copied Lesson is not publishable
// until they are READY. A copy within one Course, into another owner's Course,
// or by another account is refused.
func TestInstructorCopiesALessonToAnotherCourse(t *testing.T) {
	f := newD5Fixture(t)
	source := f.candidate(t)
	if _, err := f.repo.SetLessonVideo(f.ctx, f.validator, SetVideoRequest{
		CourseID: f.courseID, RevisionID: source.ID, LessonID: f.lessonIdentityID,
		VideoAssetVersionID: f.videoNew, OwnerAccountID: f.ownerID,
	}, f.ownerID); err != nil {
		t.Fatalf("SetLessonVideo: %v", err)
	}
	resourceID := uuid.NewString()
	f.seedReadyProtectedLessonFileAsset(t, FileKindResource, resourceID)
	if _, err := f.repo.AddLessonFile(f.ctx, f.validator, LessonFileRequest{
		CourseID: f.courseID, RevisionID: source.ID, LessonID: f.lessonIdentityID, Kind: FileKindResource,
		AssetVersionID: resourceID, DisplayNameAr: "ملخص", DisplayNameEn: "Summary", OwnerAccountID: f.ownerID,
	}, f.ownerID); err != nil {
		t.Fatalf("AddLessonFile: %v", err)
	}

	target, err := f.repo.CreateCourse(f.ctx, CreateCourseRequest{
		OwnerAccountID: f.ownerID, TitleAr: "مقرر آخر", TitleEn: "Another course",
		DescriptionAr: "وصف", DescriptionEn: "Description",
	}, f.ownerID)
	if err != nil {
		t.Fatalf("CreateCourse: %v", err)
	}
	targetDraft, err := f.repo.CreateCandidate(f.ctx, target.ID, f.ownerID, f.ownerID)
	if err != nil {
		t.Fatalf("target draft: %v", err)
	}
	section, err := f.repo.AddSection(f.ctx, AddSectionRequest{
		CourseID: target.ID, RevisionID: targetDraft.ID, OwnerAccountID: f.ownerID, TitleAr: "قسم", TitleEn: "Section",
	}, f.ownerID)
	if err != nil {
		t.Fatalf("AddSection: %v", err)
	}
	copyLesson := func(mode, targetCourse, owner string) (*LessonCopy, error) {
		return f.repo.CopyLesson(f.ctx, CopyLessonRequest{
			SourceCourseID: f.courseID, LessonIdentityID: f.lessonIdentityID,
			TargetCourseID: targetCourse, TargetSectionID: section.SectionIdentityID, Mode: mode, OwnerAccountID: owner,
		}, owner)
	}

	targets, err := f.repo.ListCopyTargets(f.ctx, f.courseID, f.ownerID)
	if err != nil {
		t.Fatalf("ListCopyTargets: %v", err)
	}
	foundTarget := false
	for _, candidate := range targets {
		if candidate.CourseID == f.courseID {
			t.Fatalf("copy targets include the source course: %+v", targets)
		}
		if candidate.CourseID == target.ID && len(candidate.Sections) == 1 && candidate.Sections[0].SectionID == section.SectionIdentityID {
			foundTarget = true
		}
	}
	if !foundTarget {
		t.Fatalf("copy targets = %+v; want the other course and its section", targets)
	}
	if _, err := f.repo.ListCopyTargets(f.ctx, f.courseID, f.adminID); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("non-owner copy targets = %v, want ErrCourseNotFound", err)
	}

	if _, err := copyLesson("EVERYTHING", target.ID, f.ownerID); !errors.Is(err, ErrCopyModeInvalid) {
		t.Fatalf("invalid mode = %v", err)
	}
	if _, err := copyLesson(CopyStructureOnly, f.courseID, f.ownerID); !errors.Is(err, ErrCopySameCourse) {
		t.Fatalf("same-course copy = %v, want ErrCopySameCourse", err)
	}
	if _, err := copyLesson(CopyStructureOnly, target.ID, f.adminID); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("non-owner copy = %v, want ErrCourseNotFound", err)
	}

	structure, err := copyLesson(CopyStructureOnly, target.ID, f.ownerID)
	if err != nil {
		t.Fatalf("structure copy: %v", err)
	}
	if structure.LessonID == f.lessonIdentityID || structure.TargetRevisionID != targetDraft.ID ||
		structure.MediaCopies != 0 || structure.MediaSkipped != 0 {
		t.Fatalf("structure copy = %+v", structure)
	}
	var title string
	var video *string
	var files int
	if err := f.p.QueryRow(f.ctx, `
		SELECT cl.title_en, cl.video_asset_version_id::text, (SELECT count(*) FROM lesson_files lf WHERE lf.lesson_id = cl.id)
		  FROM course_lessons cl WHERE cl.lesson_identity_id = $1::uuid`, structure.LessonID).Scan(&title, &video, &files); err != nil {
		t.Fatal(err)
	}
	var sourceTitle string
	if err := f.p.QueryRow(f.ctx, `
		SELECT cl.title_en FROM course_lessons cl JOIN course_sections cs ON cs.id = cl.section_id
		 WHERE cl.lesson_identity_id = $1::uuid AND cs.revision_id = $2::uuid`, f.lessonIdentityID, source.ID).Scan(&sourceTitle); err != nil {
		t.Fatal(err)
	}
	if title != sourceTitle || video != nil || files != 0 {
		t.Fatalf("structure copy row = %q video %v files %d; want title %q, no media", title, video, files, sourceTitle)
	}
	if codes := f.lessonViolations(t, target.ID, targetDraft.ID, structure.LessonID); len(codes) != 1 || codes[0] != "LESSON_VIDEO_MISSING" {
		t.Fatalf("structure copy violations = %v, want LESSON_VIDEO_MISSING", codes)
	}

	sourceMedia := map[string]bool{f.videoNew: true}
	sourceFiles, err := f.p.Query(f.ctx, `
		SELECT lf.asset_version_id::text FROM lesson_files lf JOIN course_lessons cl ON cl.id = lf.lesson_id
		  JOIN course_sections cs ON cs.id = cl.section_id
		 WHERE cl.lesson_identity_id = $1::uuid AND cs.revision_id = $2::uuid`, f.lessonIdentityID, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	for sourceFiles.Next() {
		var id string
		if err := sourceFiles.Scan(&id); err != nil {
			t.Fatal(err)
		}
		sourceMedia[id] = true
	}
	sourceFiles.Close()
	if !sourceMedia[resourceID] {
		t.Fatalf("source media %v lacks the attached resource", sourceMedia)
	}

	full, err := copyLesson(CopyFullLesson, target.ID, f.ownerID)
	if err != nil {
		t.Fatalf("full copy: %v", err)
	}
	if full.MediaCopies != len(sourceMedia) || full.MediaSkipped != 0 {
		t.Fatalf("full copy = %+v; want every source media object (%d) copied", full, len(sourceMedia))
	}
	rows, err := f.p.Query(f.ctx, `
		SELECT mav.id::text, mav.course_id::text, mav.state::text, ma.lesson_id::text, j.state, j.source_asset_version_id::text
		  FROM course_lessons cl
		  JOIN media_asset_versions mav ON mav.id = cl.video_asset_version_id
		    OR mav.id IN (SELECT lf.asset_version_id FROM lesson_files lf WHERE lf.lesson_id = cl.id)
		  JOIN media_assets ma ON ma.id = mav.logical_asset_id
		  JOIN media_copy_jobs j ON j.target_asset_version_id = mav.id
		 WHERE cl.lesson_identity_id = $1::uuid`, full.LessonID)
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string]bool{}
	for rows.Next() {
		var id, course, state, lesson, job, from string
		if err := rows.Scan(&id, &course, &state, &lesson, &job, &from); err != nil {
			t.Fatal(err)
		}
		if sourceMedia[id] || course != target.ID || state != "UPLOADED" || lesson != full.LessonID || job != "PENDING" {
			t.Fatalf("copied media %s: course %s state %s lesson %s job %s", id, course, state, lesson, job)
		}
		sources[from] = true
	}
	rows.Close()
	if len(sources) != len(sourceMedia) {
		t.Fatalf("copied media sources = %v; want %v", sources, sourceMedia)
	}
	for id := range sourceMedia {
		if !sources[id] {
			t.Fatalf("source media %s was not copied (copied %v)", id, sources)
		}
	}
	var copiedNames int
	if err := f.p.QueryRow(f.ctx, `
		SELECT count(*) FROM lesson_files lf JOIN course_lessons cl ON cl.id = lf.lesson_id
		 WHERE cl.lesson_identity_id = $1::uuid AND lf.display_name_en = 'Summary' AND lf.display_name_ar = 'ملخص'`, full.LessonID).Scan(&copiedNames); err != nil || copiedNames != 1 {
		t.Fatalf("copied file names = %d (err=%v)", copiedNames, err)
	}
	// The builder is told the media is still being copied.
	graphTx, err := f.p.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	targetGraph, err := f.repo.loadRevisionGraphByIDTx(f.ctx, graphTx, targetDraft.ID)
	_ = graphTx.Rollback(f.ctx)
	if err != nil {
		t.Fatalf("reading the destination draft: %v", err)
	}
	copyStates := map[string]string{}
	for _, sec := range targetGraph.Sections {
		for _, les := range sec.Lessons {
			if les.MediaCopyState != nil {
				copyStates[les.LessonIdentityID] = *les.MediaCopyState
			}
		}
	}
	if copyStates[full.LessonID] != "PENDING" || copyStates[structure.LessonID] != "" {
		t.Fatalf("media copy states = %v; want the full copy PENDING and the structure copy none", copyStates)
	}
	// Until the copies are READY the Lesson is never publishable.
	codes := f.lessonViolations(t, target.ID, targetDraft.ID, full.LessonID)
	if len(codes) != 1 || codes[0] != "LESSON_VIDEO_MISSING" {
		t.Fatalf("incomplete full copy violations = %v, want LESSON_VIDEO_MISSING", codes)
	}

	// No Student, Entitlement, progress or release decision travels with it.
	var carried int
	if err := f.p.QueryRow(f.ctx, `
		SELECT (SELECT count(*) FROM progress WHERE course_lesson_identity_id IN ($1::uuid, $2::uuid))
		     + (SELECT count(*) FROM entitlements WHERE course_id = $3::uuid)
		     + (SELECT count(*) FROM course_lesson_identities WHERE id IN ($1::uuid, $2::uuid) AND (release_state <> 'RELEASED' OR retired_at IS NOT NULL))
	`, structure.LessonID, full.LessonID, target.ID).Scan(&carried); err != nil || carried != 0 {
		t.Fatalf("state carried by the copies = %d (err=%v)", carried, err)
	}
	var audits int
	if err := f.p.QueryRow(f.ctx, `
		SELECT count(*) FROM audit_events WHERE action = 'LESSON_COPIED' AND actor_account_id = $1::uuid
		   AND metadata->>'source_lesson_id' = $2 AND metadata->>'course_id' = $3`, f.ownerID, f.lessonIdentityID, target.ID).Scan(&audits); err != nil || audits != 2 {
		t.Fatalf("copy audits = %d (err=%v)", audits, err)
	}
	// The source Lesson keeps its own media.
	var sourceVideo string
	if err := f.p.QueryRow(f.ctx, `
		SELECT cl.video_asset_version_id::text FROM course_lessons cl JOIN course_sections cs ON cs.id = cl.section_id
		 WHERE cl.lesson_identity_id = $1::uuid AND cs.revision_id = $2::uuid`, f.lessonIdentityID, source.ID).Scan(&sourceVideo); err != nil || sourceVideo != f.videoNew {
		t.Fatalf("source video after copy = %s (err=%v)", sourceVideo, err)
	}
}

// A copy naming a Lesson or Section that does not exist is refused before
// anything is written: the destination gets no new draft.
func TestRefusedCopyCreatesNoDestinationDraft(t *testing.T) {
	f := newD5Fixture(t)
	other, err := f.repo.CreateCourse(f.ctx, CreateCourseRequest{
		OwnerAccountID: f.ownerID, TitleAr: "مقرر المصدر", TitleEn: "Source course",
		DescriptionAr: "وصف", DescriptionEn: "Description",
	}, f.ownerID)
	if err != nil {
		t.Fatalf("CreateCourse: %v", err)
	}
	otherDraft, err := f.repo.CreateCandidate(f.ctx, other.ID, f.ownerID, f.ownerID)
	if err != nil {
		t.Fatal(err)
	}
	section, err := f.repo.AddSection(f.ctx, AddSectionRequest{
		CourseID: other.ID, RevisionID: otherDraft.ID, OwnerAccountID: f.ownerID, TitleAr: "قسم", TitleEn: "Section",
	}, f.ownerID)
	if err != nil {
		t.Fatal(err)
	}
	lesson, err := f.repo.AddLesson(f.ctx, AddLessonRequest{
		CourseID: other.ID, RevisionID: otherDraft.ID, SectionID: section.SectionIdentityID,
		OwnerAccountID: f.ownerID, TitleAr: "درس", TitleEn: "Lesson",
	}, f.ownerID)
	if err != nil {
		t.Fatal(err)
	}
	// The fixture Course is published with no draft: the destination.
	drafts := func() int {
		t.Helper()
		var n int
		if err := f.p.QueryRow(f.ctx, `
			SELECT count(*) FROM course_revisions WHERE course_id = $1::uuid AND state IN ('DRAFT', 'CHANGES_REQUESTED')`, f.courseID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if before := drafts(); before != 0 {
		t.Fatalf("fixture course drafts = %d, want none", before)
	}
	for name, request := range map[string]CopyLessonRequest{
		"unknown section": {SourceCourseID: other.ID, LessonIdentityID: lesson.LessonIdentityID,
			TargetCourseID: f.courseID, TargetSectionID: uuid.NewString(), Mode: CopyStructureOnly, OwnerAccountID: f.ownerID},
		"unknown lesson": {SourceCourseID: other.ID, LessonIdentityID: uuid.NewString(),
			TargetCourseID: f.courseID, TargetSectionID: f.sectionIdentityID, Mode: CopyStructureOnly, OwnerAccountID: f.ownerID},
		"section of the source": {SourceCourseID: other.ID, LessonIdentityID: lesson.LessonIdentityID,
			TargetCourseID: f.courseID, TargetSectionID: section.SectionIdentityID, Mode: CopyStructureOnly, OwnerAccountID: f.ownerID},
	} {
		if _, err := f.repo.CopyLesson(f.ctx, request, f.ownerID); !errors.Is(err, ErrCourseNotFound) {
			t.Fatalf("%s copy = %v, want ErrCourseNotFound", name, err)
		}
	}
	if after := drafts(); after != 0 {
		t.Fatalf("drafts after refused copies = %d, want none", after)
	}
	// The live Section is a valid destination: the copy starts the draft from it.
	copied, err := f.repo.CopyLesson(f.ctx, CopyLessonRequest{
		SourceCourseID: other.ID, LessonIdentityID: lesson.LessonIdentityID, TargetCourseID: f.courseID,
		TargetSectionID: f.sectionIdentityID, Mode: CopyStructureOnly, OwnerAccountID: f.ownerID,
	}, f.ownerID)
	if err != nil || drafts() != 1 {
		t.Fatalf("copy into the live section = %+v, %v (drafts %d)", copied, err, drafts())
	}
}
