//go:build integration

package catalog

import (
	"errors"
	"testing"
)

func lessonReleaseState(t *testing.T, f *d5Fixture, lessonIdentityID string) string {
	t.Helper()
	var state string
	if err := f.p.QueryRow(f.ctx,
		`SELECT release_state FROM course_lesson_identities WHERE id = $1::uuid`, lessonIdentityID,
	).Scan(&state); err != nil {
		t.Fatalf("reading release state: %v", err)
	}
	return state
}

// D-119 item 6: the Course owner releases, locks and unlocks a Lesson as an
// immediate audited action. A Lesson Students were already served can only be
// locked, never made unreleased again; a never-served Lesson can be held back
// until it is released; a Lesson outside the live Course cannot be locked.
func TestInstructorReleasesAndLocksLessons(t *testing.T) {
	f := newD5Fixture(t)
	set := func(lessonID, state string) (*LessonRelease, error) {
		return f.repo.SetLessonRelease(f.ctx, SetLessonReleaseRequest{
			CourseID: f.courseID, LessonIdentityID: lessonID, InstructorAccountID: f.ownerID, State: state,
		})
	}

	if got := lessonReleaseState(t, f, f.lessonIdentityID); got != LessonReleased {
		t.Fatalf("published lesson release state = %s, want RELEASED by default", got)
	}
	if _, err := set(f.lessonIdentityID, "HIDDEN"); !errors.Is(err, ErrLessonReleaseStateInvalid) {
		t.Fatalf("invalid state error = %v", err)
	}
	if _, err := f.repo.SetLessonRelease(f.ctx, SetLessonReleaseRequest{
		CourseID: f.courseID, LessonIdentityID: f.lessonIdentityID, InstructorAccountID: f.adminID, State: LessonLocked,
	}); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("non-owner lock error = %v, want ErrCourseNotFound", err)
	}

	// The live Lesson was served: it can be locked, not marked unreleased.
	if _, err := set(f.lessonIdentityID, LessonUnreleased); !errors.Is(err, ErrLessonAlreadyServed) {
		t.Fatalf("unreleasing a served lesson error = %v, want ErrLessonAlreadyServed", err)
	}
	locked, err := set(f.lessonIdentityID, LessonLocked)
	if err != nil || locked.ReleaseState != LessonLocked || locked.ChangedAt == nil {
		t.Fatalf("lock = %+v, %v", locked, err)
	}
	// Repeating the same decision changes and audits nothing.
	again, err := set(f.lessonIdentityID, LessonLocked)
	if err != nil || again.ChangedAt == nil || !again.ChangedAt.Equal(*locked.ChangedAt) {
		t.Fatalf("repeated lock = %+v, %v", again, err)
	}
	if _, err := set(f.lessonIdentityID, LessonUnreleased); !errors.Is(err, ErrLessonAlreadyServed) {
		t.Fatalf("unreleasing a locked lesson error = %v, want ErrLessonAlreadyServed", err)
	}
	if unlocked, err := set(f.lessonIdentityID, LessonReleased); err != nil || unlocked.ReleaseState != LessonReleased {
		t.Fatalf("unlock = %+v, %v", unlocked, err)
	}

	// A Lesson added in a candidate was never served: it can be held back,
	// cannot be locked while held back, and cannot be locked until it is live.
	candidate := f.candidate(t)
	added, err := f.repo.AddLesson(f.ctx, AddLessonRequest{
		CourseID: f.courseID, RevisionID: candidate.ID, SectionID: f.sectionIdentityID,
		OwnerAccountID: f.ownerID, TitleAr: "درس جديد", TitleEn: "New lesson",
	}, f.ownerID)
	if err != nil {
		t.Fatalf("AddLesson: %v", err)
	}
	if held, err := set(added.LessonIdentityID, LessonUnreleased); err != nil || held.ReleaseState != LessonUnreleased {
		t.Fatalf("hold back new lesson = %+v, %v", held, err)
	}
	if _, err := set(added.LessonIdentityID, LessonLocked); !errors.Is(err, ErrLessonNotReleased) {
		t.Fatalf("locking an unreleased lesson error = %v, want ErrLessonNotReleased", err)
	}
	if _, err := set(added.LessonIdentityID, LessonReleased); err != nil {
		t.Fatalf("releasing the new lesson: %v", err)
	}
	if _, err := set(added.LessonIdentityID, LessonLocked); !errors.Is(err, ErrLessonNotLive) {
		t.Fatalf("locking a lesson outside the live course error = %v, want ErrLessonNotLive", err)
	}
	// Released again while still never served, it can still be held back.
	if _, err := set(added.LessonIdentityID, LessonUnreleased); err != nil {
		t.Fatalf("holding back a never-served lesson again: %v", err)
	}

	rows, err := f.p.Query(f.ctx, `
		SELECT actor_role, actor_account_id::text, target_type, target_id, metadata->>'from', metadata->>'to'
		  FROM audit_events WHERE action = 'COURSE_LESSON_RELEASE_CHANGED' ORDER BY occurred_at, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type change struct{ lesson, from, to string }
	var changes []change
	for rows.Next() {
		var role, actor, targetType string
		var c change
		if err := rows.Scan(&role, &actor, &targetType, &c.lesson, &c.from, &c.to); err != nil {
			t.Fatal(err)
		}
		if role != "INSTRUCTOR" || actor != f.ownerID || targetType != "LESSON" {
			t.Fatalf("release audit actor/target = %s/%s/%s", role, actor, targetType)
		}
		changes = append(changes, c)
	}
	want := []change{
		{f.lessonIdentityID, LessonReleased, LessonLocked},
		{f.lessonIdentityID, LessonLocked, LessonReleased},
		{added.LessonIdentityID, LessonReleased, LessonUnreleased},
		{added.LessonIdentityID, LessonUnreleased, LessonReleased},
		{added.LessonIdentityID, LessonReleased, LessonUnreleased},
	}
	if len(changes) != len(want) {
		t.Fatalf("release audit = %+v, want %+v", changes, want)
	}
	for index := range want {
		if changes[index] != want[index] {
			t.Fatalf("release audit[%d] = %+v, want %+v", index, changes[index], want[index])
		}
	}
}

// A Lesson dropped from the live revision may still be served from the
// published revision that held it, so it can still be locked; a Lesson no
// published revision ever held cannot.
func TestInstructorLocksALessonDroppedFromTheLiveRevision(t *testing.T) {
	f := newD5Fixture(t)
	first := f.publishableCandidate(t)
	added, err := f.repo.AddLesson(f.ctx, AddLessonRequest{
		CourseID: f.courseID, RevisionID: first.ID, SectionID: f.sectionIdentityID,
		OwnerAccountID: f.ownerID, TitleAr: "درس مؤقت", TitleEn: "Interim lesson",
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
	if err := f.publish(f.ctx, first.ID); err != nil {
		t.Fatalf("publishing the added lesson: %v", err)
	}
	second := f.publishableCandidate(t)
	// D-119 refuses deleting a published Lesson ...
	if err := f.repo.DeleteLesson(f.ctx, DeleteLessonRequest{
		CourseID: f.courseID, RevisionID: second.ID, LessonID: added.LessonIdentityID, OwnerAccountID: f.ownerID,
	}, f.ownerID); !errors.Is(err, ErrLessonPublished) {
		t.Fatalf("DeleteLesson of a published lesson = %v, want ErrLessonPublished", err)
	}
	dropFrom := func(revisionID string) {
		t.Helper()
		if _, err := f.p.Exec(f.ctx, `
			DELETE FROM course_lessons cl USING course_sections cs
			WHERE cl.section_id = cs.id AND cs.revision_id = $1::uuid AND cl.lesson_identity_id = $2::uuid
		`, revisionID, added.LessonIdentityID); err != nil {
			t.Fatalf("dropping the lesson: %v", err)
		}
	}
	if err := f.publish(f.ctx, second.ID); err != nil {
		t.Fatalf("publishing the second revision: %v", err)
	}
	// ... but revisions published before D-119 may already have dropped one.
	// That history is reproduced directly on the live revision.
	dropFrom(f.liveRevisionID(t))

	locked, err := f.repo.SetLessonRelease(f.ctx, SetLessonReleaseRequest{
		CourseID: f.courseID, LessonIdentityID: added.LessonIdentityID, InstructorAccountID: f.ownerID, State: LessonLocked,
	})
	if err != nil || locked.ReleaseState != LessonLocked {
		t.Fatalf("locking a lesson dropped from the live revision = %+v, %v", locked, err)
	}
	var live bool
	if err := f.p.QueryRow(f.ctx, `
		SELECT metadata->>'live' = 'true' FROM audit_events
		 WHERE action = 'COURSE_LESSON_RELEASE_CHANGED' AND target_id = $1`, added.LessonIdentityID).Scan(&live); err != nil || live {
		t.Fatalf("audit live flag = %v (err=%v), want false for a dropped lesson", live, err)
	}
}

func (f *d5Fixture) liveRevisionID(t *testing.T) string {
	t.Helper()
	var id string
	if err := f.p.QueryRow(f.ctx, `SELECT live_revision_id::text FROM courses WHERE id = $1::uuid`, f.courseID).Scan(&id); err != nil {
		t.Fatalf("reading live revision: %v", err)
	}
	return id
}
