//go:build integration

package admin

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/gradex/backend/internal/identity"
)

const (
	activityAdminDSN = "postgres://gradex:gradex@localhost:5432/postgres?sslmode=disable"
	activityDBName   = "gradex_admin_activity_review_test"
	activityTestDSN  = "postgres://gradex:gradex@localhost:5432/" + activityDBName + "?sslmode=disable"
)

type activityFixture struct {
	ctx        context.Context
	pool       *pgxpool.Pool
	repo       *Repository
	admin      identity.Principal
	instructor string
	course     string
}

func newActivityFixture(t *testing.T) *activityFixture {
	t.Helper()
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, activityAdminDSN)
	if err != nil {
		t.Fatalf("opening admin pool: %v", err)
	}
	t.Cleanup(admin.Close)
	if _, err := admin.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1", activityDBName); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+activityDBName); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+activityDBName); err != nil {
		t.Fatal(err)
	}
	_, file, _, _ := runtime.Caller(0)
	m, err := migrate.New("file://"+filepath.ToSlash(filepath.Join(filepath.Dir(file), "../db/migrations")), activityTestDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.Close() })
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrating: %v", err)
	}
	pool, err := pgxpool.New(ctx, activityTestDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	repo, err := NewRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	f := &activityFixture{ctx: ctx, pool: pool, repo: repo, instructor: uuid.NewString(), course: uuid.NewString()}
	adminID := uuid.NewString()
	for id, role := range map[string]string{adminID: "ADMIN", f.instructor: "INSTRUCTOR"} {
		if _, err := pool.Exec(ctx, `INSERT INTO accounts (id, normalized_email, email, role, status, display_name, locale, email_verified_at)
			VALUES ($1::uuid, $2, $2, $3, 'ACTIVE', $4, 'en', now())`, id, id+"@example.test", role, role); err != nil {
			t.Fatal(err)
		}
	}
	f.admin = identity.Principal{AccountID: adminID, Role: identity.RoleAdmin, Status: identity.StatusActive, CredentialState: identity.CredentialActive}
	if _, err := pool.Exec(ctx, `INSERT INTO courses (id, owner_account_id, lifecycle) VALUES ($1::uuid, $2::uuid, 'DRAFT')`, f.course, f.instructor); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *activityFixture) event(t *testing.T, role, action, targetType, targetID string, metadata string) string {
	t.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx, `
		INSERT INTO audit_events (actor_account_id, actor_role, actor_descriptor, action, module, target_type, target_id, reason, metadata)
		VALUES ($1::uuid, $2, 'fixture', $3, 'CATALOG_AND_AUTHORING', $4, $5, 'fixture', $6::jsonb)
		RETURNING id::text`, f.instructor, role, action, targetType, targetID, metadata).Scan(&id); err != nil {
		t.Fatalf("seeding audit event: %v", err)
	}
	return id
}

func (f *activityFixture) list(t *testing.T, req AuditEventRequest) map[string]AuditEvent {
	t.Helper()
	req.Principal, req.Page, req.Limit = f.admin, 1, 50
	result, err := f.repo.ListAuditEvents(f.ctx, req)
	if err != nil {
		t.Fatalf("ListAuditEvents: %v", err)
	}
	byID := map[string]AuditEvent{}
	for _, event := range result.Events {
		byID[event.ID] = event
	}
	return byID
}

func TestActivityReviewDefaultsAndFiltersAreReadSide(t *testing.T) {
	f := newActivityFixture(t)
	first := f.event(t, "INSTRUCTOR", "COURSE_REVISION_PUBLISHED", "COURSE", f.course, `{"first_publication": true}`)
	later := f.event(t, "INSTRUCTOR", "COURSE_REVISION_PUBLISHED", "COURSE", f.course, `{"first_publication": false}`)
	price := f.event(t, "INSTRUCTOR", "COURSE_PRICE_CHANGED", "SECTION", uuid.NewString(), `{"course_id": "`+f.course+`"}`)
	adminFirst := f.event(t, "ADMIN", "COURSE_PUBLISHED", "COURSE", f.course, `{"first_publication": true}`)

	all := f.list(t, AuditEventRequest{})
	if got := all[first].Review; got.State != ActivityReviewNeedsAttention || got.Explicit {
		t.Fatalf("Instructor first publication review = %+v, want derived NEEDS_ATTENTION", got)
	}
	for _, id := range []string{later, price, adminFirst} {
		if got := all[id].Review.State; got != "" {
			t.Fatalf("event %s review state = %q, want none", id, got)
		}
	}

	needs := f.list(t, AuditEventRequest{ReviewState: ActivityReviewNeedsAttention})
	if _, ok := needs[first]; !ok || len(needs) != 1 {
		t.Fatalf("NEEDS_ATTENTION filter = %d events, want only the first publication", len(needs))
	}
	byCourse := f.list(t, AuditEventRequest{CourseID: f.course})
	for _, id := range []string{first, later, price, adminFirst} {
		if _, ok := byCourse[id]; !ok {
			t.Fatalf("course filter missed event %s (target or metadata course_id)", id)
		}
	}
	if _, err := f.repo.ListAuditEvents(f.ctx, AuditEventRequest{Principal: f.admin, Page: 1, Limit: 10, ReviewState: "APPROVED"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown review filter = %v, want ErrInvalidInput", err)
	}
}

func TestActivityReviewNeverEditsTheEventAndDetectsConcurrentChanges(t *testing.T) {
	f := newActivityFixture(t)
	eventID := f.event(t, "INSTRUCTOR", "COURSE_REVISION_PUBLISHED", "COURSE", f.course, `{"first_publication": true}`)
	var before string
	if err := f.pool.QueryRow(f.ctx, `SELECT row_to_json(ae)::text FROM audit_events ae WHERE id = $1::uuid`, eventID).Scan(&before); err != nil {
		t.Fatal(err)
	}

	zero := int64(0)
	review, err := f.repo.SetActivityReview(f.ctx, SetActivityReviewRequest{Principal: f.admin, AuditEventID: eventID, State: ActivityReviewReviewed, ExpectedRevision: &zero})
	if err != nil || review.State != ActivityReviewReviewed || !review.Explicit || review.Revision != 1 {
		t.Fatalf("SetActivityReview = %+v (err %v), want explicit REVIEWED revision 1", review, err)
	}
	// A second Admin working from the stale revision is refused.
	if _, err := f.repo.SetActivityReview(f.ctx, SetActivityReviewRequest{Principal: f.admin, AuditEventID: eventID, State: ActivityReviewIntervened, ExpectedRevision: &zero}); !errors.Is(err, ErrActivityReviewConflict) {
		t.Fatalf("stale SetActivityReview = %v, want ErrActivityReviewConflict", err)
	}
	note, err := f.repo.AddActivityReviewNote(f.ctx, AddActivityReviewNoteRequest{Principal: f.admin, AuditEventID: eventID, Body: "  Checked with the instructor.  "})
	if err != nil || note.Body != "Checked with the instructor." {
		t.Fatalf("AddActivityReviewNote = %+v (err %v)", note, err)
	}
	notes, err := f.repo.ListActivityReviewNotes(f.ctx, ActivityReviewNotesRequest{Principal: f.admin, AuditEventID: eventID})
	if err != nil || len(notes) != 1 {
		t.Fatalf("ListActivityReviewNotes = %d (err %v), want 1", len(notes), err)
	}

	var after string
	if err := f.pool.QueryRow(f.ctx, `SELECT row_to_json(ae)::text FROM audit_events ae WHERE id = $1::uuid`, eventID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("audit event changed by its review:\nbefore %s\nafter  %s", before, after)
	}
	listed := f.list(t, AuditEventRequest{})[eventID].Review
	if listed.State != ActivityReviewReviewed || listed.NoteCount != 1 || listed.UpdatedByAccountID == nil {
		t.Fatalf("listed review = %+v, want REVIEWED with one note and a reviewer", listed)
	}

	// Notes are append-only in the database itself.
	if _, err := f.pool.Exec(f.ctx, `UPDATE admin_activity_review_notes SET body = 'edited'`); err == nil {
		t.Fatal("review note update succeeded")
	}
}

func TestActivityReviewRefusesNonAdminsAndUnknownEvents(t *testing.T) {
	f := newActivityFixture(t)
	eventID := f.event(t, "INSTRUCTOR", "COURSE_PRICE_CHANGED", "COURSE", f.course, `{}`)
	instructor := identity.Principal{AccountID: f.instructor, Role: identity.RoleInstructor, Status: identity.StatusActive, CredentialState: identity.CredentialActive}
	zero := int64(0)
	if _, err := f.repo.SetActivityReview(f.ctx, SetActivityReviewRequest{Principal: instructor, AuditEventID: eventID, State: ActivityReviewReviewed, ExpectedRevision: &zero}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("Instructor SetActivityReview = %v, want ErrUnauthorized", err)
	}
	if _, err := f.repo.AddActivityReviewNote(f.ctx, AddActivityReviewNoteRequest{Principal: instructor, AuditEventID: eventID, Body: "x"}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("Instructor AddActivityReviewNote = %v, want ErrUnauthorized", err)
	}
	if _, err := f.repo.SetActivityReview(f.ctx, SetActivityReviewRequest{Principal: f.admin, AuditEventID: uuid.NewString(), State: ActivityReviewReviewed, ExpectedRevision: &zero}); !errors.Is(err, ErrActivityEventNotFound) {
		t.Fatalf("unknown event = %v, want ErrActivityEventNotFound", err)
	}
	if _, err := f.repo.SetActivityReview(f.ctx, SetActivityReviewRequest{Principal: f.admin, AuditEventID: eventID, State: "APPROVED", ExpectedRevision: &zero}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown state = %v, want ErrInvalidInput", err)
	}
	// The concurrency token is required: a blind write could overwrite another Admin.
	if _, err := f.repo.SetActivityReview(f.ctx, SetActivityReviewRequest{Principal: f.admin, AuditEventID: eventID, State: ActivityReviewReviewed}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing expected revision = %v, want ErrInvalidInput", err)
	}
	if _, err := f.repo.AddActivityReviewNote(f.ctx, AddActivityReviewNoteRequest{Principal: f.admin, AuditEventID: eventID, Body: "   "}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("blank note = %v, want ErrInvalidInput", err)
	}
}

// Review finding: with no stored review, two Admins both working from revision
// 0 must not both succeed. This is a stress check, not a proof: without the
// advisory lock in SetActivityReview the race exists by PostgreSQL semantics
// (both read no row; the second upsert waits on the first and then updates),
// but it did not reproduce locally in repeated runs, so this test passing does
// not by itself demonstrate the lock.
func TestActivityReviewFirstWritesAreSerialized(t *testing.T) {
	f := newActivityFixture(t)
	eventID := f.event(t, "INSTRUCTOR", "COURSE_REVISION_PUBLISHED", "COURSE", f.course, `{"first_publication": true}`)
	zero := int64(0)
	const writers = 16
	results := make(chan error, writers)
	for i := 0; i < writers; i++ {
		state := ActivityReviewReviewed
		if i%2 == 1 {
			state = ActivityReviewIntervened
		}
		go func(state string) {
			_, err := f.repo.SetActivityReview(f.ctx, SetActivityReviewRequest{Principal: f.admin, AuditEventID: eventID, State: state, ExpectedRevision: &zero})
			results <- err
		}(state)
	}
	succeeded, conflicted := 0, 0
	for i := 0; i < writers; i++ {
		switch err := <-results; {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrActivityReviewConflict):
			conflicted++
		default:
			t.Fatalf("concurrent first review: %v", err)
		}
	}
	if succeeded != 1 || conflicted != writers-1 {
		t.Fatalf("concurrent first reviews: %d succeeded, %d conflicted; want exactly one success", succeeded, conflicted)
	}
	var revision int64
	if err := f.pool.QueryRow(f.ctx, `SELECT revision FROM admin_activity_reviews WHERE audit_event_id = $1::uuid`, eventID).Scan(&revision); err != nil || revision != 1 {
		t.Fatalf("stored revision = %d (err %v), want 1", revision, err)
	}
}

// The Activity Center names the Course, Lesson and Sections an event is about
// (D-119 Activity Center): the live title wins over a newer draft, a Section or
// Lesson reads by its latest revision, and an identifier that is malformed or no
// longer resolves leaves the row without context rather than failing the read.
func TestActivityEventsCarryCourseLessonAndSectionNames(t *testing.T) {
	f := newActivityFixture(t)
	live, draft := uuid.NewString(), uuid.NewString()
	sectionA, sectionB, lesson := uuid.NewString(), uuid.NewString(), uuid.NewString()
	liveRowA, liveRowB, draftRowB := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO course_revisions (id, course_id, state, revision_number, title_ar, title_en, description_ar, description_en)
		  VALUES ($1::uuid, $2::uuid, 'APPROVED', 1, 'المقرر المنشور', 'Live Course', 'و', 'd')`, []any{live, f.course}},
		{`INSERT INTO course_revisions (id, course_id, state, revision_number, title_ar, title_en, description_ar, description_en)
		  VALUES ($1::uuid, $2::uuid, 'DRAFT', 2, 'مسودة', 'Draft Title', 'و', 'd')`, []any{draft, f.course}},
		{`UPDATE courses SET live_revision_id = $1::uuid, lifecycle = 'PUBLISHED' WHERE id = $2::uuid`, []any{live, f.course}},
		{`INSERT INTO course_section_identities (id, course_id) VALUES ($1::uuid, $3::uuid), ($2::uuid, $3::uuid)`, []any{sectionA, sectionB, f.course}},
		{`INSERT INTO course_sections (id, revision_id, course_id, section_identity_id, title_ar, title_en, position)
		  VALUES ($1::uuid, $3::uuid, $4::uuid, $5::uuid, 'أ', 'Section A', 0), ($2::uuid, $3::uuid, $4::uuid, $6::uuid, 'ب', 'Section B', 1)`,
			[]any{liveRowA, liveRowB, live, f.course, sectionA, sectionB}},
		{`INSERT INTO course_sections (id, revision_id, course_id, section_identity_id, title_ar, title_en, position)
		  VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'ب الجديد', 'Section B renamed', 0)`, []any{draftRowB, draft, f.course, sectionB}},
		{`INSERT INTO course_lesson_identities (id, course_id, section_identity_id) VALUES ($1::uuid, $2::uuid, $3::uuid)`, []any{lesson, f.course, sectionB}},
		{`INSERT INTO course_lessons (id, section_id, course_id, section_identity_id, lesson_identity_id, title_ar, title_en, position)
		  VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, 'الدرس', 'The Lesson', 0)`, []any{uuid.NewString(), draftRowB, f.course, sectionB, lesson}},
	} {
		if _, err := f.pool.Exec(f.ctx, statement.query, statement.args...); err != nil {
			t.Fatalf("seeding catalogue: %v", err)
		}
	}
	moved := f.event(t, "INSTRUCTOR", "LESSON_MOVED", "LESSON", lesson,
		`{"course_id": "`+f.course+`", "from_section_id": "`+sectionA+`", "to_section_id": "`+sectionB+`"}`)
	published := f.event(t, "INSTRUCTOR", "COURSE_REVISION_PUBLISHED", "COURSE", f.course, `{}`)
	listed := f.event(t, "INSTRUCTOR", "COURSE_SECTION_LISTING_CHANGED", "SECTION", sectionA, `{"course_id": "`+f.course+`", "section_id": "`+sectionA+`"}`)
	malformed := f.event(t, "INSTRUCTOR", "COURSE_PRICE_CHANGED", "COURSE", "not-a-uuid", `{"course_id": 7, "section_id": "nope"}`)
	gone := f.event(t, "INSTRUCTOR", "COURSE_PRICE_CHANGED", "COURSE", uuid.NewString(), `{}`)

	events := f.list(t, AuditEventRequest{})
	move := events[moved].Context
	if move == nil || move.Course == nil || move.Course.TitleEn != "Live Course" || move.Course.ID != f.course {
		t.Fatalf("moved lesson course context = %+v; want the live title, not the draft's", move)
	}
	if move.Lesson == nil || move.Lesson.TitleEn != "The Lesson" || move.Lesson.ID != lesson {
		t.Fatalf("moved lesson context = %+v", move.Lesson)
	}
	if move.Sections[sectionA].TitleEn != "Section A" || move.Sections[sectionB].TitleEn != "Section B renamed" || len(move.Sections) != 2 {
		t.Fatalf("moved lesson sections = %+v; want both, each by its latest revision", move.Sections)
	}
	if got := events[published].Context; got == nil || got.Course == nil || got.Course.TitleAr != "المقرر المنشور" || got.Lesson != nil || got.Sections != nil {
		t.Fatalf("course event context = %+v", got)
	}
	if got := events[listed].Context; got == nil || got.Sections[sectionA].TitleEn != "Section A" || len(got.Sections) != 1 {
		t.Fatalf("section event context = %+v; want Section A once though both target and metadata name it", got)
	}
	for _, id := range []string{malformed, gone} {
		if got := events[id].Context; got != nil {
			t.Fatalf("event %s context = %+v; want none for an unresolvable identifier", id, got)
		}
	}
}

// An academic-catalogue event names the university and subject it is about, by their current
// names: an Instructor-added subject must be recognisable in the Activity Center, not shown as
// "Academic subject" with nothing to tell one from another.
func TestActivityEventsNameTheUniversityAndSubject(t *testing.T) {
	f := newActivityFixture(t)
	var institution, subject string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO institutions (country_code, slug, name_ar, name_en)
		VALUES ('KW', $1, 'جامعة النشاط', 'Activity University') RETURNING id::text`, "activity-"+uuid.NewString()[:8]).Scan(&institution); err != nil {
		t.Fatalf("inserting institution: %v", err)
	}
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO subjects (institution_id, official_code, title_ar, title_en)
		VALUES ($1::uuid, 'ACT-101', 'مادة أُضيفت', 'Added Subject') RETURNING id::text`, institution).Scan(&subject); err != nil {
		t.Fatalf("inserting subject: %v", err)
	}
	created := f.event(t, "INSTRUCTOR", "ACADEMIC_SUBJECT_CREATED", "ACADEMIC_SUBJECT", subject,
		`{"institution_id": "`+institution+`", "title_en": "Added Subject"}`)
	university := f.event(t, "INSTRUCTOR", "ACADEMIC_INSTITUTION_CREATED", "ACADEMIC_INSTITUTION", institution, `{}`)
	if _, err := f.pool.Exec(f.ctx, `UPDATE subjects SET title_en = 'Renamed Subject' WHERE id = $1::uuid`, subject); err != nil {
		t.Fatalf("renaming subject: %v", err)
	}

	events := f.list(t, AuditEventRequest{})
	got := events[created].Context
	if got == nil || got.Subject == nil || got.Subject.TitleEn != "Renamed Subject" || got.Subject.Code != "ACT-101" || got.Subject.ID != subject {
		t.Fatalf("subject event context = %+v; want the subject's current name and its code", got)
	}
	if got.Institution == nil || got.Institution.TitleEn != "Activity University" || got.Institution.TitleAr != "جامعة النشاط" {
		t.Fatalf("subject event university = %+v", got.Institution)
	}
	if other := events[university].Context; other == nil || other.Institution == nil || other.Institution.ID != institution || other.Subject != nil {
		t.Fatalf("university event context = %+v", other)
	}
}
