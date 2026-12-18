package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Lesson release states (D-119 item 6), stored on the stable Lesson identity.
const (
	LessonReleased   = "RELEASED"
	LessonUnreleased = "UNRELEASED"
	LessonLocked     = "LOCKED"
)

var (
	// ErrLessonReleaseStateInvalid refuses a state outside the three above.
	ErrLessonReleaseStateInvalid = errors.New("lesson release state must be RELEASED, UNRELEASED or LOCKED")
	// ErrLessonAlreadyServed refuses Coming soon for a Lesson Students have
	// already been served: what was released is locked, never un-released.
	ErrLessonAlreadyServed = errors.New("a lesson that was already published as available can be locked, not marked coming soon")
	// ErrLessonNotLive refuses a lock on a Lesson no published revision has
	// held: Students were never served it, so there is nothing to lock.
	ErrLessonNotLive = errors.New("only a lesson students were served can be locked")
	// ErrLessonNotReleased refuses a lock on a Coming soon Lesson: it was never
	// available, so there is nothing to lock; it is released or left as is.
	ErrLessonNotReleased = errors.New("a coming-soon lesson is released, not locked")
)

// SetLessonReleaseRequest is the Course owner's release decision for one
// stable Lesson identity.
type SetLessonReleaseRequest struct {
	CourseID            string
	LessonIdentityID    string
	InstructorAccountID string
	State               string
}

// LessonRelease is the Lesson's release state after a change.
type LessonRelease struct {
	CourseID     string     `json:"course_id"`
	LessonID     string     `json:"lesson_id"`
	ReleaseState string     `json:"release_state"`
	ChangedAt    *time.Time `json:"release_state_changed_at,omitempty"`
}

// SetLessonRelease applies Coming soon, release, lock or unlock immediately,
// under the Course lock and the same owner authorization as pricing.
//
//   - UNRELEASED only for a Lesson never served as available: no APPROVED or
//     SUPERSEDED revision has held it while RELEASED. A Lesson already
//     published can only be locked.
//   - LOCKED only from RELEASED, and only for a Lesson a published revision has
//     held. That includes one since dropped from the live revision, which the
//     evaluator may still serve to a Student whose access predates the change.
//   - RELEASED from either state; it is both "release" and "unlock".
//
// It changes no revision, price, purchase, Entitlement or Progress. The
// Lesson's row lock serializes with the evaluator's share lock, so a Progress
// write in flight either commits before the lock or is refused after it.
func (r *Repository) SetLessonRelease(ctx context.Context, req SetLessonReleaseRequest) (*LessonRelease, error) {
	if req.CourseID == "" || req.LessonIdentityID == "" || req.InstructorAccountID == "" {
		return nil, ErrCourseNotFound
	}
	switch req.State {
	case LessonReleased, LessonUnreleased, LessonLocked:
	default:
		return nil, ErrLessonReleaseStateInvalid
	}
	var result LessonRelease
	err := r.ExecTx(ctx, func(tx pgx.Tx) error {
		courseRow, err := r.LockCourse(ctx, tx, req.CourseID)
		if err != nil {
			return err
		}
		if err := authorizeInstructorPricing(ctx, tx, courseRow, req.InstructorAccountID); err != nil {
			return err
		}
		var previous string
		var changedAt *time.Time
		var live, servedAvailable bool
		err = tx.QueryRow(ctx, `
			SELECT cli.release_state, cli.release_state_changed_at,
			       EXISTS (SELECT 1 FROM course_lessons cl
			                 JOIN course_sections cs ON cs.id = cl.section_id
			                WHERE cl.lesson_identity_id = cli.id AND cs.revision_id = c.live_revision_id),
			       EXISTS (SELECT 1 FROM course_lessons cl
			                 JOIN course_sections cs ON cs.id = cl.section_id
			                 JOIN course_revisions cr ON cr.id = cs.revision_id
			                WHERE cl.lesson_identity_id = cli.id AND cr.state IN ('APPROVED', 'SUPERSEDED'))
			  FROM course_lesson_identities cli
			  JOIN courses c ON c.id = cli.course_id
			 WHERE cli.id = $1::uuid AND cli.course_id = $2::uuid
			 FOR UPDATE OF cli
		`, req.LessonIdentityID, courseRow.ID).Scan(&previous, &changedAt, &live, &servedAvailable)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCourseNotFound
		}
		if err != nil {
			return fmt.Errorf("locking lesson release: %w", err)
		}
		result = LessonRelease{CourseID: courseRow.ID, LessonID: req.LessonIdentityID, ReleaseState: previous, ChangedAt: changedAt}
		if previous == req.State {
			return nil
		}
		switch req.State {
		case LessonUnreleased:
			// From RELEASED only, and only while no published revision has held
			// the Lesson: once Students were served it, it can be locked, never
			// made "coming soon" again. A LOCKED Lesson was served by definition.
			if previous != LessonReleased || servedAvailable {
				return ErrLessonAlreadyServed
			}
		case LessonLocked:
			if previous != LessonReleased {
				return ErrLessonNotReleased
			}
			if !servedAvailable {
				return ErrLessonNotLive
			}
		}
		var updatedAt time.Time
		if err := tx.QueryRow(ctx, `
			UPDATE course_lesson_identities SET release_state = $2, release_state_changed_at = now()
			 WHERE id = $1::uuid RETURNING release_state_changed_at
		`, req.LessonIdentityID, req.State).Scan(&updatedAt); err != nil {
			return fmt.Errorf("updating lesson release: %w", err)
		}
		result.ReleaseState = req.State
		result.ChangedAt = &updatedAt
		actor := req.InstructorAccountID
		return WriteAuditEvent(ctx, tx, AuditEvent{
			ActorAccountID:  &actor,
			ActorRole:       "INSTRUCTOR",
			ActorDescriptor: actor,
			Action:          "COURSE_LESSON_RELEASE_CHANGED",
			TargetType:      "LESSON",
			TargetID:        req.LessonIdentityID,
			Reason:          lessonReleaseReason(previous, req.State),
			Metadata: map[string]any{
				"course_id": courseRow.ID, "lesson_id": req.LessonIdentityID,
				"from": previous, "to": req.State, "live": live,
			},
		})
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func lessonReleaseReason(from, to string) string {
	switch {
	case to == LessonUnreleased:
		return "Lesson marked coming soon by the Course instructor"
	case to == LessonLocked:
		return "Lesson temporarily locked by the Course instructor"
	case from == LessonLocked:
		return "Lesson unlocked by the Course instructor"
	default:
		return "Lesson released by the Course instructor"
	}
}
