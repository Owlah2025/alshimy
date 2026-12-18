//go:build integration

package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// p6LiveSectionOf returns the live Section identity and row of a Lesson.
func p6LiveSectionOf(t *testing.T, f learningIntegrationFixture, lessonID string) (string, string) {
	t.Helper()
	var sectionID, sectionRow string
	if err := f.pool.QueryRow(context.Background(), `
		SELECT cl.section_identity_id::text, cl.section_id::text
		FROM course_lessons cl
		JOIN course_sections cs ON cs.id = cl.section_id
		JOIN courses c ON c.live_revision_id = cs.revision_id
		WHERE c.id = $1::uuid AND cl.lesson_identity_id = $2::uuid`, f.courseID, lessonID).Scan(&sectionID, &sectionRow); err != nil {
		t.Fatalf("reading live section: %v", err)
	}
	return sectionID, sectionRow
}

// D-119 item 9, Student side. After a published move takes a Lesson out of
// the Section a Student owns, the Student keeps that one Lesson — shown in
// its new Section, marked kept, with its Progress — and nothing else of the
// new Section. The Lesson is reached only through the preservation of that
// Student's own Section record: without one (a later buyer) it is refused,
// and it ends with the record.
func TestV3MovedLessonIsKeptOnlyThroughPreservation(t *testing.T) {
	f := newLearningIntegrationFixture(t)
	ctx := context.Background()
	lessonA1 := f.lessonID
	sectionA, sectionARow := p6LiveSectionOf(t, f, lessonA1)
	lessonB1 := addLearningSectionLesson(t, f, 1, "B")
	sectionB, sectionBRow := p6LiveSectionOf(t, f, lessonB1)
	lessonA2 := uuid.NewString()
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO course_lesson_identities (id, course_id, section_identity_id) VALUES ($1::uuid, $2::uuid, $3::uuid)`, []any{lessonA2, f.courseID, sectionA}},
		{`INSERT INTO course_lessons (id, section_id, course_id, section_identity_id, lesson_identity_id, title_ar, title_en, position)
		  VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, 'درس أ٢', 'Lesson A2', 1)`, []any{uuid.NewString(), sectionARow, f.courseID, sectionA, lessonA2}},
	} {
		if _, err := f.pool.Exec(ctx, statement.query, statement.args...); err != nil {
			t.Fatalf("seeding lesson A2: %v", err)
		}
	}
	seedLearningProgress(t, f, lessonA1, 30, false)
	var entitlementID string
	if err := f.pool.QueryRow(ctx, `
		UPDATE entitlements SET scope_kind = 'SECTION', scope_id = $1::uuid
		 WHERE student_account_id = $2::uuid AND course_id = $3::uuid RETURNING id::text`,
		sectionA, f.studentID, f.courseID).Scan(&entitlementID); err != nil {
		t.Fatalf("scoping the student to section A: %v", err)
	}

	// The live revision now holds A1 in Section B, as a published move leaves it.
	if _, err := f.pool.Exec(ctx, `
		UPDATE course_lessons SET section_id = $1::uuid, section_identity_id = $2::uuid, position = 1
		 WHERE section_id = $3::uuid AND lesson_identity_id = $4::uuid`, sectionBRow, sectionB, sectionARow, lessonA1); err != nil {
		t.Fatalf("moving A1 to section B: %v", err)
	}
	playbackA1 := "/api/v1/learn/lessons/" + lessonA1 + "/playback"

	// Without preservation — a Student who bought Section A after the move —
	// the Lesson is out of reach.
	assertProtectedUnavailable(t, f.request(http.MethodPost, playbackA1, ""))
	home := p5CourseHome(t, f)
	if len(home.Sections) != 2 || home.Sections[0].Access != sectionAccessOwned || home.Sections[1].Access != sectionAccessNotOwned {
		t.Fatalf("course home without preservation = %+v", home.Sections)
	}

	if _, err := f.pool.Exec(ctx, `
		INSERT INTO course_lesson_preservations (course_id, lesson_identity_id, entitlement_id, from_section_identity_id, to_section_identity_id, course_revision_id)
		SELECT $1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, live_revision_id FROM courses WHERE id = $1::uuid`,
		f.courseID, lessonA1, entitlementID, sectionA, sectionB); err != nil {
		t.Fatalf("preserving A1: %v", err)
	}

	if response := f.request(http.MethodPost, playbackA1, ""); response.Code != http.StatusOK {
		t.Fatalf("kept lesson playback = %d %s", response.Code, response.Body.String())
	}
	assertProtectedUnavailable(t, f.request(http.MethodPost, "/api/v1/learn/lessons/"+lessonB1+"/playback", ""))
	if lesson := p5Lesson(t, f, lessonA1); !lesson.Kept || lesson.Section.SectionID != sectionB || lesson.Progress.PositionSeconds != 30 {
		t.Fatalf("kept lesson read = %+v; want kept in section B with progress 30", lesson)
	}
	if lesson := p5Lesson(t, f, lessonA2); lesson.Kept {
		t.Fatalf("owned-section lesson marked kept: %+v", lesson)
	}
	home = p5CourseHome(t, f)
	if len(home.Sections) != 2 {
		t.Fatalf("course home sections = %+v", home.Sections)
	}
	owned, kept := home.Sections[0], home.Sections[1]
	if owned.SectionID != sectionA || owned.Access != sectionAccessOwned || len(owned.Lessons) != 1 ||
		owned.Lessons[0].LessonID != lessonA2 || owned.Lessons[0].Kept {
		t.Fatalf("owned section = %+v", owned)
	}
	if kept.SectionID != sectionB || kept.Access != sectionAccessKept || kept.LessonCount != 2 || len(kept.Lessons) != 1 ||
		kept.Lessons[0].LessonID != lessonA1 || !kept.Lessons[0].Kept || kept.Lessons[0].Progress.PositionSeconds != 30 {
		t.Fatalf("kept section = %+v; want B listing only A1, kept, of 2 lessons", kept)
	}
	if home.Progress.TotalLessons != 2 {
		t.Fatalf("course progress counts %d lessons, want the 2 the student can read", home.Progress.TotalLessons)
	}
	if dashboard := p5Dashboard(t, f); len(dashboard.Courses) != 1 || dashboard.Resume == nil || dashboard.Resume.LessonID != lessonA1 {
		t.Fatalf("dashboard = %+v; want the course with the part-watched kept lesson to continue", dashboard)
	}
	// A Section reached only through a kept Lesson is not counted as owned.
	if access := p5Dashboard(t, f).Courses[0].Access; access.Scope != dashboardAccessSections || access.OwnedSections == nil ||
		*access.OwnedSections != 1 || access.TotalSections == nil || *access.TotalSections != 2 {
		t.Fatalf("dashboard access = %+v; want SECTIONS, 1 of 2 (the kept Section is not owned)", access)
	}

	// Preservation grants nothing on its own: it ends with the Section record.
	if _, err := f.pool.Exec(ctx, `UPDATE entitlements SET state = 'REVOKED', revoked_at = now() WHERE id = $1::uuid`, entitlementID); err != nil {
		t.Fatal(err)
	}
	assertProtectedUnavailable(t, f.request(http.MethodPost, playbackA1, ""))
}
