//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func p5SetLessonRelease(t *testing.T, f learningIntegrationFixture, lessonID, state string) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `
		UPDATE course_lesson_identities SET release_state = $1, release_state_changed_at = now()
		 WHERE id = $2::uuid`, state, lessonID); err != nil {
		t.Fatalf("setting lesson release state: %v", err)
	}
}

func p5CourseHome(t *testing.T, f learningIntegrationFixture) courseHomeResponse {
	t.Helper()
	response := f.request(http.MethodGet, "/api/v1/learn/courses/"+f.courseID, "")
	assertReadSuccess(t, response)
	var home courseHomeResponse
	if err := json.Unmarshal(response.Body.Bytes(), &home); err != nil {
		t.Fatal(err)
	}
	return home
}

func p5Lesson(t *testing.T, f learningIntegrationFixture, lessonID string) lessonResponse {
	t.Helper()
	response := f.request(http.MethodGet, "/api/v1/learn/courses/"+f.courseID+"/lessons/"+lessonID, "")
	assertReadSuccess(t, response)
	var lesson lessonResponse
	if err := json.Unmarshal(response.Body.Bytes(), &lesson); err != nil {
		t.Fatal(err)
	}
	return lesson
}

func p5Dashboard(t *testing.T, f learningIntegrationFixture) dashboardResponse {
	t.Helper()
	response := f.request(http.MethodGet, "/api/v1/learn/dashboard", "")
	assertReadSuccess(t, response)
	var dashboard dashboardResponse
	if err := json.Unmarshal(response.Body.Bytes(), &dashboard); err != nil {
		t.Fatal(err)
	}
	return dashboard
}

// D-119 item 6: a locked or unreleased Lesson issues no content to a Student
// who owns it — no playback, no progress write, no materials, no report
// context, never a "continue" target — while the Lesson stays listed, the
// Student's ownership and recorded progress are untouched, and unlocking
// restores everything at once.
func TestV3LockedLessonRefusesContentButKeepsOwnershipAndProgress(t *testing.T) {
	f := newLearningIntegrationFixture(t)
	lessonB := addLearningSectionLesson(t, f, 1, "B")
	seedLearningProgress(t, f, f.lessonID, 30, false)
	playbackPath := "/api/v1/learn/lessons/" + f.lessonID + "/playback"
	progressPath := "/api/v1/learn/lessons/" + f.lessonID + "/progress"
	progressBody := `{"position_seconds":45,"asset_version_id":"` + f.versionID + `"}`

	if response := f.request(http.MethodPost, playbackPath, ""); response.Code != http.StatusOK {
		t.Fatalf("playback before the lock = %d %s", response.Code, response.Body.String())
	}
	if lesson := p5Lesson(t, f, f.lessonID); lesson.Availability != "available" || lesson.ReportContexts == nil {
		t.Fatalf("lesson before the lock = %+v; want available with report contexts", lesson)
	}

	p5SetLessonRelease(t, f, f.lessonID, "LOCKED")
	assertProtectedUnavailable(t, f.request(http.MethodPost, playbackPath, ""))
	assertProtectedUnavailable(t, f.request(http.MethodPut, progressPath, progressBody))

	lesson := p5Lesson(t, f, f.lessonID)
	if lesson.Availability != "locked" || lesson.LearningStatus != learningStatusActive || lesson.ReportContexts != nil ||
		len(lesson.Resources) != 0 || len(lesson.LabMaterials) != 0 || lesson.Progress.PositionSeconds != 30 {
		t.Fatalf("locked lesson = %+v; want listed, locked, progress kept, no materials or report contexts", lesson)
	}
	home := p5CourseHome(t, f)
	if home.LearningStatus != learningStatusActive || len(home.Sections) != 2 ||
		home.Sections[0].Lessons[0].Availability != "locked" || home.Sections[0].Lessons[0].Progress.PositionSeconds != 30 ||
		home.Sections[1].Lessons[0].Availability != "available" || home.Progress.TotalLessons != 2 {
		t.Fatalf("course home with a locked lesson = %+v", home)
	}
	// The part-watched Lesson is locked, so "continue" moves to the next one.
	dashboard := p5Dashboard(t, f)
	if dashboard.Resume == nil || dashboard.Resume.LessonID != lessonB || dashboard.Resume.Started {
		t.Fatalf("dashboard resume with a locked lesson = %+v; want lesson B, not started", dashboard.Resume)
	}

	// With the only other Lesson held back too, nothing is offered to continue.
	p5SetLessonRelease(t, f, lessonB, "UNRELEASED")
	if got := p5Lesson(t, f, lessonB); got.Availability != "unreleased" {
		t.Fatalf("held-back lesson availability = %s", got.Availability)
	}
	assertProtectedUnavailable(t, f.request(http.MethodPost, "/api/v1/learn/lessons/"+lessonB+"/playback", ""))
	if dashboard := p5Dashboard(t, f); dashboard.Resume != nil {
		t.Fatalf("dashboard resume with every lesson unavailable = %+v; want none", dashboard.Resume)
	}

	var position float64
	if err := f.pool.QueryRow(context.Background(), `
		SELECT last_position_seconds FROM progress WHERE course_lesson_identity_id = $1::uuid`, f.lessonID).Scan(&position); err != nil {
		t.Fatal(err)
	}
	if position != 30 {
		t.Fatalf("recorded progress while locked = %v, want 30 untouched", position)
	}

	p5SetLessonRelease(t, f, f.lessonID, "RELEASED")
	if response := f.request(http.MethodPost, playbackPath, ""); response.Code != http.StatusOK {
		t.Fatalf("playback after unlock = %d %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodPut, progressPath, progressBody); response.Code != http.StatusOK {
		t.Fatalf("progress after unlock = %d %s", response.Code, response.Body.String())
	}
	if lesson := p5Lesson(t, f, f.lessonID); lesson.Availability != "available" || lesson.ReportContexts == nil {
		t.Fatalf("lesson after unlock = %+v", lesson)
	}
	if dashboard := p5Dashboard(t, f); dashboard.Resume == nil || dashboard.Resume.LessonID != f.lessonID || !dashboard.Resume.Started {
		t.Fatalf("dashboard resume after unlock = %+v; want the part-watched lesson", dashboard.Resume)
	}
}

// A COURSE report is about the Course, not about one Lesson's release state: a
// locked first Lesson does not refuse it, it is authorized against the first
// released Lesson the Student can read. With nothing released there is no
// such Lesson, so Course home mints no COURSE context and an earlier one is
// refused at submission.
func TestV3CourseReportSurvivesALockedFirstLesson(t *testing.T) {
	f := newLearningIntegrationFixture(t)
	lessonB := addLearningSectionLesson(t, f, 1, "B")
	p5SetLessonRelease(t, f, f.lessonID, "LOCKED")

	if response := submitReport(f, courseContextOf(t, f), "inaccurate"); response.Code != http.StatusCreated {
		t.Fatalf("course report with the first lesson locked = %d %s", response.Code, response.Body.String())
	}

	staleContext := courseContextOf(t, f)
	p5SetLessonRelease(t, f, lessonB, "UNRELEASED")
	if home := p5CourseHome(t, f); home.ReportContext != "" || home.LearningStatus != learningStatusActive {
		t.Fatalf("course home with every lesson unavailable = status %s, report context present %t", home.LearningStatus, home.ReportContext != "")
	}
	assertProtectedUnavailable(t, submitReport(f, staleContext, "inappropriate"))
}
