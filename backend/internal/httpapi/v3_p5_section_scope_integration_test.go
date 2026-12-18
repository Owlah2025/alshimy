//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Owlah2025/gradex/backend/internal/access"
	"github.com/Owlah2025/gradex/backend/internal/outbox"
	"github.com/google/uuid"
)

// p5SectionScopedStudent turns the fixture Student's Course-wide grant into a
// grant on one new Section only. The live revision gains Section B (positions
// after the fixture's Section A) with two Lessons; the Student's Course grant
// is revoked and a Section grant on B is added. It returns B's identity and
// its two Lesson identities in authored order.
func p5SectionScopedStudent(t *testing.T, f learningIntegrationFixture) (string, []string) {
	t.Helper()
	ctx := context.Background()
	var revisionID string
	if err := f.pool.QueryRow(ctx, `SELECT live_revision_id::text FROM courses WHERE id = $1::uuid`, f.courseID).Scan(&revisionID); err != nil {
		t.Fatal(err)
	}
	sectionB, sectionRow := uuid.NewString(), uuid.NewString()
	lessons := []string{uuid.NewString(), uuid.NewString()}
	statements := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO course_section_identities (id, course_id) VALUES ($1::uuid, $2::uuid)`, []any{sectionB, f.courseID}},
		{`INSERT INTO course_sections (id, revision_id, course_id, section_identity_id, title_ar, title_en, position)
		  VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'القسم ب', 'Section B', 1)`, []any{sectionRow, revisionID, f.courseID, sectionB}},
	}
	for index, lessonID := range lessons {
		statements = append(statements,
			struct {
				query string
				args  []any
			}{`INSERT INTO course_lesson_identities (id, course_id, section_identity_id) VALUES ($1::uuid, $2::uuid, $3::uuid)`, []any{lessonID, f.courseID, sectionB}},
			struct {
				query string
				args  []any
			}{`INSERT INTO course_lessons (id, section_id, course_id, section_identity_id, lesson_identity_id, title_ar, title_en, position)
			   VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, 'درس ب', 'Lesson B', $6)`, []any{uuid.NewString(), sectionRow, f.courseID, sectionB, lessonID, index}},
		)
	}
	invitationID := uuid.NewString()
	now := f.clock.Now()
	statements = append(statements,
		struct {
			query string
			args  []any
		}{`UPDATE entitlements SET state = 'REVOKED', revoked_at = $2 WHERE student_account_id = $1::uuid AND scope_kind = 'COURSE'`, []any{f.studentID, now.Add(-time.Minute)}},
		struct {
			query string
			args  []any
		}{`INSERT INTO course_access_invitations (id, course_id, email, normalized_email, created_by_account_id, accepted_by_account_id, decided_by_account_id, state)
		   VALUES ($1::uuid, $2::uuid, 'section@example.com', 'section@example.com', $3::uuid, $3::uuid, $3::uuid, 'APPROVED')`, []any{invitationID, f.courseID, f.studentID}},
		struct {
			query string
			args  []any
		}{`INSERT INTO entitlements (id, student_account_id, scope_kind, scope_id, course_id, grant_source, source_invitation_id, original_access_ends_at, access_ends_at, retirement_eligibility_at, state)
		   VALUES ($1::uuid, $2::uuid, 'SECTION', $3::uuid, $4::uuid, 'MANUAL_INVITATION', $5::uuid, $6, $6, $7, 'ACTIVE')`,
			[]any{uuid.NewString(), f.studentID, sectionB, f.courseID, invitationID, now.Add(48 * time.Hour), now.Add(-time.Hour)}},
	)
	for _, statement := range statements {
		if _, err := f.pool.Exec(ctx, statement.query, statement.args...); err != nil {
			t.Fatalf("seeding section-scoped student: %v", err)
		}
	}
	return sectionB, lessons
}

// D-119 item 4: a Student who owns one Section of a Course reads that Section
// and nothing else of it. Course home renders the Course with the other
// Section shown as not owned; Lessons outside the Section are refused; the
// Lesson navigation stays inside what they can read; and the Dashboard lists
// the Course with progress and a "continue" Lesson counted over their Section.
func TestV3SectionScopedStudentReadsExactlyTheirSection(t *testing.T) {
	f := newLearningIntegrationFixture(t)
	sectionB, lessonsB := p5SectionScopedStudent(t, f)
	headers := map[string]string{"Accept-Language": "en"}

	response := f.requestWithHeaders(http.MethodGet, "/api/v1/learn/courses/"+f.courseID, "", headers)
	if response.Code != http.StatusOK {
		t.Fatalf("course home = %d %s", response.Code, response.Body.String())
	}
	var home courseHomeResponse
	if err := json.Unmarshal(response.Body.Bytes(), &home); err != nil {
		t.Fatal(err)
	}
	if home.LearningStatus != learningStatusActive || home.Completion != nil ||
		home.Progress.TotalLessons != 2 || home.ReportContext == "" || len(home.Sections) != 2 {
		t.Fatalf("course home = %+v", home)
	}
	notOwned, owned := home.Sections[0], home.Sections[1]
	if notOwned.Access != sectionAccessNotOwned || notOwned.LessonCount != 1 || len(notOwned.Lessons) != 0 {
		t.Fatalf("unowned section = %+v; want not_owned, 1 lesson, none listed", notOwned)
	}
	if owned.SectionID != sectionB || owned.Access != sectionAccessOwned || owned.LessonCount != 2 || len(owned.Lessons) != 2 ||
		owned.Lessons[0].LessonID != lessonsB[0] || owned.Lessons[1].LessonID != lessonsB[1] {
		t.Fatalf("owned section = %+v", owned)
	}

	// The Lesson outside the owned Section is refused, by the page and by playback.
	if response := f.request(http.MethodGet, "/api/v1/learn/courses/"+f.courseID+"/lessons/"+f.lessonID, ""); response.Code == http.StatusOK {
		t.Fatalf("unowned lesson read = %d, want refusal", response.Code)
	}
	if response := f.request(http.MethodPost, "/api/v1/learn/lessons/"+f.lessonID+"/playback", ""); response.Code == http.StatusOK {
		t.Fatalf("unowned lesson playback = %d, want refusal", response.Code)
	}

	// Inside the Section, navigation never points at the unowned Lesson.
	response = f.request(http.MethodGet, "/api/v1/learn/courses/"+f.courseID+"/lessons/"+lessonsB[0], "")
	if response.Code != http.StatusOK {
		t.Fatalf("owned lesson read = %d %s", response.Code, response.Body.String())
	}
	var lesson lessonResponse
	if err := json.Unmarshal(response.Body.Bytes(), &lesson); err != nil {
		t.Fatal(err)
	}
	if lesson.Navigation.PreviousLessonID != nil || lesson.Navigation.NextLessonID == nil || *lesson.Navigation.NextLessonID != lessonsB[1] {
		t.Fatalf("owned lesson navigation = %+v; want no previous, next %s", lesson.Navigation, lessonsB[1])
	}

	response = f.request(http.MethodGet, "/api/v1/learn/dashboard", "")
	if response.Code != http.StatusOK {
		t.Fatalf("dashboard = %d %s", response.Code, response.Body.String())
	}
	var dashboard dashboardResponse
	if err := json.Unmarshal(response.Body.Bytes(), &dashboard); err != nil {
		t.Fatal(err)
	}
	if len(dashboard.Courses) != 1 {
		t.Fatalf("dashboard courses = %+v; want the Section-scoped Course listed", dashboard.Courses)
	}
	course := dashboard.Courses[0]
	if course.CourseID != f.courseID || course.LearningStatus != learningStatusActive || course.Progress.TotalLessons != 2 ||
		course.ResumeLessonID == nil || *course.ResumeLessonID != lessonsB[0] || course.Completion != nil {
		t.Fatalf("dashboard course = %+v", course)
	}
	if dashboard.Resume == nil || dashboard.Resume.CourseID != f.courseID || dashboard.Resume.LessonID != lessonsB[0] || dashboard.Resume.Started {
		t.Fatalf("dashboard resume = %+v; want first owned Lesson, not started", dashboard.Resume)
	}
	// P8 (D-119 item 13): My Learning says what the Student owns of the Course.
	if access := course.Access; access.Scope != dashboardAccessSections || access.OwnedSections == nil || *access.OwnedSections != 1 ||
		access.TotalSections == nil || *access.TotalSections != 2 {
		t.Fatalf("dashboard access = %+v; want SECTIONS, 1 of 2", access)
	}

	response = f.request(http.MethodGet, "/api/v1/learn/history", "")
	if response.Code != http.StatusOK {
		t.Fatalf("history = %d %s", response.Code, response.Body.String())
	}
	var history learningHistoryResponse
	if err := json.Unmarshal(response.Body.Bytes(), &history); err != nil {
		t.Fatal(err)
	}
	if len(history.InProgress) != 1 || history.InProgress[0].Progress.TotalLessons != 2 {
		t.Fatalf("history in progress = %+v", history.InProgress)
	}
}

// A Student with no access at all to the Course still meets the single
// protected refusal on Course home, exactly as before Section commerce.
func TestV3CourseHomeRefusesWithoutAnyScope(t *testing.T) {
	f := newLearningIntegrationFixture(t)
	if _, err := f.pool.Exec(context.Background(), `UPDATE entitlements SET state = 'REVOKED', revoked_at = $2 WHERE student_account_id = $1::uuid`, f.studentID, f.clock.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if response := f.request(http.MethodGet, "/api/v1/learn/courses/"+f.courseID, ""); response.Code == http.StatusOK {
		t.Fatalf("course home without access = %d, want refusal", response.Code)
	}
}

// P8 (D-119 item 13): a Course-wide Student's card says Full course, with no
// Section counts, because Course-wide access covers every current and future
// Section.
func TestV3DashboardNamesCourseWideOwnership(t *testing.T) {
	f := newLearningIntegrationFixture(t)
	response := f.request(http.MethodGet, "/api/v1/learn/dashboard", "")
	if response.Code != http.StatusOK {
		t.Fatalf("dashboard = %d %s", response.Code, response.Body.String())
	}
	var dashboard dashboardResponse
	if err := json.Unmarshal(response.Body.Bytes(), &dashboard); err != nil {
		t.Fatal(err)
	}
	if len(dashboard.Courses) != 1 {
		t.Fatalf("dashboard courses = %+v", dashboard.Courses)
	}
	if access := dashboard.Courses[0].Access; access.Scope != dashboardAccessCourse || access.OwnedSections != nil || access.TotalSections != nil {
		t.Fatalf("dashboard access = %+v; want COURSE without counts", access)
	}
	if !strings.Contains(response.Body.String(), `"access":{"scope":"COURSE"}`) {
		t.Fatalf("dashboard body = %s; want the access object on the wire", response.Body.String())
	}
}

// D-119 item 4 on the Student's access record: a Student who owns one Section
// of a Course is neither told they hold the whole Course nor that their access
// ended. has_active_access stays Course-wide; has_section_access names the
// Section ownership, with the Section's end as access_ends_at. An expired
// Section record names nothing, and a Course-wide Student never carries it.
func TestV3AccessHistoryNamesSectionOwnership(t *testing.T) {
	type historyItem struct {
		CourseID         string     `json:"course_id"`
		HasActiveAccess  bool       `json:"has_active_access"`
		HasSectionAccess bool       `json:"has_section_access"`
		AccessEndsAt     *time.Time `json:"access_ends_at"`
	}
	// The repository read GET /me/course-access serves, held to its wire shape: the learning
	// fixture's router carries no access routes, so the record is encoded as the handler encodes it.
	read := func(t *testing.T, f learningIntegrationFixture) (historyItem, bool) {
		t.Helper()
		writer, err := outbox.NewWriter("key-v1", bytes.Repeat([]byte{0x42}, 32))
		if err != nil {
			t.Fatal(err)
		}
		repository, err := access.NewRepository(f.pool, writer)
		if err != nil {
			t.Fatal(err)
		}
		history, err := repository.GetStudentAccessHistory(context.Background(), f.studentID, f.clock.Now())
		if err != nil {
			t.Fatal(err)
		}
		wire, err := json.Marshal(history)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Items []historyItem `json:"items"`
		}
		if err := json.Unmarshal(wire, &body); err != nil {
			t.Fatal(err)
		}
		for _, item := range body.Items {
			if item.CourseID == f.courseID {
				return item, true
			}
		}
		return historyItem{}, false
	}

	t.Run("course-wide", func(t *testing.T) {
		f := newLearningIntegrationFixture(t)
		item, found := read(t, f)
		if !found || !item.HasActiveAccess || item.HasSectionAccess {
			t.Fatalf("course-wide item = %+v; want has_active_access only", item)
		}
	})

	t.Run("one section", func(t *testing.T) {
		f := newLearningIntegrationFixture(t)
		p5SectionScopedStudent(t, f)
		item, found := read(t, f)
		if !found || item.HasActiveAccess || !item.HasSectionAccess {
			t.Fatalf("section item = %+v (found %v); want has_section_access and not has_active_access", item, found)
		}
		if want := f.clock.Now().Add(48 * time.Hour); item.AccessEndsAt == nil || !item.AccessEndsAt.Equal(want) {
			t.Fatalf("section item access_ends_at = %v; want %v", item.AccessEndsAt, want)
		}
	})

	t.Run("expired section", func(t *testing.T) {
		f := newLearningIntegrationFixture(t)
		p5SectionScopedStudent(t, f)
		if _, err := f.pool.Exec(context.Background(),
			`UPDATE entitlements SET access_ends_at = $2 WHERE student_account_id = $1::uuid AND scope_kind = 'SECTION'`,
			f.studentID, f.clock.Now().Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
		// With the Course record revoked and the Section record expired, nothing is held: the
		// Course has no record at all, as for any Student without access.
		if item, found := read(t, f); found {
			t.Fatalf("expired section item = %+v; want no record", item)
		}
	})
}
