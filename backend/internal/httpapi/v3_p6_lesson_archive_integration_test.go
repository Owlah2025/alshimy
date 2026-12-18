//go:build integration

package httpapi

import (
	"context"
	"net/http"
	"testing"
)

// D-119 archive, Student side. An archived Lesson stays with every Student
// whose access was authorized before the archive — listed, marked archived,
// counted. A Student authorized after it never sees it: not listed, not
// counted, not navigable, refused if asked for, never used to classify the
// Course, and never in the way of Course completion.
func TestV3ArchivedLessonStaysOnlyWithStudentsWhoAlreadyHadIt(t *testing.T) {
	f := newLearningIntegrationFixture(t)
	ctx := context.Background()
	lessonA := f.lessonID
	lessonB := addLearningSectionLesson(t, f, 1, "B")
	// Lesson B's Section comes first, so the archived Lesson is the Course's
	// first Lesson: the case that must not decide the whole Course.
	if _, err := f.pool.Exec(ctx, `
		UPDATE course_sections cs SET position = CASE WHEN cl.lesson_identity_id = $1::uuid THEN 0 ELSE 2 END
		  FROM course_lessons cl WHERE cl.section_id = cs.id AND cl.course_id = $2::uuid`, lessonB, f.courseID); err != nil {
		t.Fatalf("reordering sections: %v", err)
	}
	archive := func(beforeEligibility bool) {
		t.Helper()
		instant := `now()`
		if beforeEligibility {
			instant = `(SELECT retirement_eligibility_at - interval '1 minute' FROM entitlements
			            WHERE student_account_id = $2::uuid AND course_id = $3::uuid)`
		}
		if _, err := f.pool.Exec(ctx, `UPDATE course_lesson_identities SET retired_at = `+instant+`
		  WHERE id = $1::uuid AND ($2::uuid IS NOT NULL) AND ($3::uuid IS NOT NULL)`, lessonB, f.studentID, f.courseID); err != nil {
			t.Fatalf("archiving lesson B: %v", err)
		}
	}

	// A Student who already had the Course keeps the archived Lesson.
	archive(false)
	home := p5CourseHome(t, f)
	if len(home.Sections) != 2 || home.Sections[0].Lessons[0].LessonID != lessonB || !home.Sections[0].Lessons[0].Archived ||
		home.Sections[1].Lessons[0].Archived || home.Progress.TotalLessons != 2 {
		t.Fatalf("keeper course home = %+v; want both lessons, B archived, 2 counted", home)
	}
	if lesson := p5Lesson(t, f, lessonB); !lesson.Archived || lesson.Navigation.NextLessonID == nil || *lesson.Navigation.NextLessonID != lessonA {
		t.Fatalf("keeper lesson B = %+v; want archived, next lesson A", lesson)
	}

	// A Student authorized after the archive never gains it.
	archive(true)
	home = p5CourseHome(t, f)
	if len(home.Sections) != 1 || home.Sections[0].Lessons[0].LessonID != lessonA || home.Progress.TotalLessons != 1 ||
		home.LearningStatus != learningStatusActive || home.ReportContext == "" {
		t.Fatalf("later buyer course home = %+v; want only lesson A, 1 counted, active, reportable", home)
	}
	assertProtectedUnavailable(t, f.request(http.MethodGet, "/api/v1/learn/courses/"+f.courseID+"/lessons/"+lessonB, ""))
	assertProtectedUnavailable(t, f.request(http.MethodPost, "/api/v1/learn/lessons/"+lessonB+"/playback", ""))
	if lesson := p5Lesson(t, f, lessonA); lesson.Navigation.PreviousLessonID != nil {
		t.Fatalf("later buyer lesson A previous = %v; want none", *lesson.Navigation.PreviousLessonID)
	}
	dashboard := p5Dashboard(t, f)
	if len(dashboard.Courses) != 1 || dashboard.Courses[0].Progress.TotalLessons != 1 ||
		dashboard.Resume == nil || dashboard.Resume.LessonID != lessonA {
		t.Fatalf("later buyer dashboard = %+v; want the course, 1 counted, resume A", dashboard)
	}

	// Finishing every Lesson they can read completes the Course.
	if response := f.request(http.MethodPut, "/api/v1/learn/lessons/"+lessonA+"/progress",
		`{"position_seconds":54,"asset_version_id":"`+f.versionID+`"}`); response.Code != http.StatusOK {
		t.Fatalf("completing lesson A = %d %s", response.Code, response.Body.String())
	}
	var required, completed int
	if err := f.pool.QueryRow(ctx, `
		SELECT required_lesson_count, completed_lesson_count FROM course_completions cc
		  JOIN enrollments e ON e.id = cc.enrollment_id
		 WHERE e.student_account_id = $1::uuid AND e.course_id = $2::uuid`, f.studentID, f.courseID).Scan(&required, &completed); err != nil {
		t.Fatalf("reading the course completion: %v", err)
	}
	if required != 1 || completed != 1 {
		t.Fatalf("completion = %d/%d, want 1/1", completed, required)
	}
}
