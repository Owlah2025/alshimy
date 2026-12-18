package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrLessonMoveSameSection refuses moving a Lesson into the Section it is
// already in: nothing would change and nothing is audited.
var ErrLessonMoveSameSection = errors.New("lesson is already in that section")

// MoveLessonRequest moves one Lesson of a candidate revision into another
// Section of the same candidate (D-119 item 9). The Lesson keeps its stable
// identity, its media, its files, its release state and every Student's
// Progress: only its Section and position in this candidate change. Both
// Sections must belong to this candidate, so a Lesson can never leave its
// Course.
type MoveLessonRequest struct {
	CourseID             string
	RevisionID           string
	LessonID             string
	DestinationSectionID string
	OwnerAccountID       string
}

// MoveLesson places the Lesson last in the destination Section and closes the
// gap it leaves in its previous one. Like every candidate edit it changes
// nothing a Student sees until the candidate is published; the publication
// then preserves the Lesson for the previous Section's owners.
func (r *Repository) MoveLesson(ctx context.Context, req MoveLessonRequest, actorDescriptor string) (*CourseRevision, error) {
	if req.CourseID == "" || req.RevisionID == "" || req.LessonID == "" ||
		req.DestinationSectionID == "" || req.OwnerAccountID == "" {
		return nil, ErrCourseNotFound
	}
	var canonical *CourseRevision
	err := r.ExecTx(ctx, func(tx pgx.Tx) error {
		courseRow, err := r.LockCourse(ctx, tx, req.CourseID)
		if err != nil {
			return err
		}
		if courseRow.OwnerAccountID != req.OwnerAccountID {
			return ErrCourseNotFound
		}
		if err := r.checkOwnerActive(ctx, tx, req.OwnerAccountID); err != nil {
			return err
		}
		revision, err := r.LockCandidate(ctx, tx, req.CourseID, req.RevisionID)
		if err != nil {
			return err
		}

		var lessonRowID, sourceSectionRowID, sourceSectionID string
		err = tx.QueryRow(ctx, `
			SELECT cl.id::text, cl.section_id::text, cl.section_identity_id::text
			FROM course_lessons cl
			JOIN course_sections cs ON cs.id = cl.section_id
			WHERE cs.revision_id = $1::uuid AND cl.lesson_identity_id = $2::uuid
			FOR UPDATE OF cl
		`, revision.ID, req.LessonID).Scan(&lessonRowID, &sourceSectionRowID, &sourceSectionID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCourseNotFound
		}
		if err != nil {
			return fmt.Errorf("locking lesson to move: %w", err)
		}
		// The destination is looked up inside this candidate only: a Section of
		// another Course — or of another revision — is simply not found.
		var destinationRowID string
		err = tx.QueryRow(ctx, `
			SELECT id::text FROM course_sections
			WHERE revision_id = $1::uuid AND section_identity_id = $2::uuid
			FOR UPDATE
		`, revision.ID, req.DestinationSectionID).Scan(&destinationRowID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCourseNotFound
		}
		if err != nil {
			return fmt.Errorf("locking destination section: %w", err)
		}
		if destinationRowID == sourceSectionRowID {
			return ErrLessonMoveSameSection
		}

		var position int
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(MAX(position), -1) + 1 FROM course_lessons WHERE section_id = $1::uuid
		`, destinationRowID).Scan(&position); err != nil {
			return fmt.Errorf("reading destination lesson position: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE course_lessons
			SET section_id = $1::uuid, section_identity_id = $2::uuid, position = $3, updated_at = $4
			WHERE id = $5::uuid
		`, destinationRowID, req.DestinationSectionID, position, time.Now().UTC(), lessonRowID); err != nil {
			return fmt.Errorf("moving lesson: %w", err)
		}

		remaining, maxPosition, err := lockedIdentityOrder(ctx, tx, `
			SELECT lesson_identity_id::text, position
			FROM course_lessons
			WHERE section_id = $1::uuid
			ORDER BY position, id
			FOR UPDATE
		`, sourceSectionRowID)
		if err != nil {
			return fmt.Errorf("locking remaining lessons: %w", err)
		}
		if err := rewritePositions(ctx, tx, positionRewrite{
			table: "course_lessons", identityColumn: "lesson_identity_id", scopeColumn: "section_id",
			scopeID: sourceSectionRowID, authoritative: remaining, requested: remaining, maxPosition: maxPosition,
		}); err != nil {
			return err
		}

		if err := writeInstructorAudit(ctx, tx, instructorAuditRequest{
			accountID: req.OwnerAccountID, actorDescriptor: actorDescriptor,
			action: "LESSON_MOVED", targetType: "LESSON", targetID: req.LessonID,
			reason: "Lesson moved to another section of the course", metadata: map[string]any{
				"course_id": req.CourseID, "revision_id": revision.ID,
				"from_section_id": sourceSectionID, "to_section_id": req.DestinationSectionID,
			},
		}); err != nil {
			return err
		}
		canonical, err = r.loadRevisionGraphByIDTx(ctx, tx, revision.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return canonical, nil
}

// LessonMoveImpact is what publishing a candidate's moves would do, for the
// Instructor to see before publishing (D-119 item 9). Counts only: no
// Student is identified.
type LessonMoveImpact struct {
	LessonID string `json:"lesson_id"`
	// FromSectionID is the Section Students are served the Lesson in now.
	FromSectionID string `json:"from_section_id"`
	// ToSectionID is the Section the candidate places it in.
	ToSectionID string `json:"to_section_id"`
	// KeptForStudents counts the Students whose Section access to FromSectionID
	// will keep this one Lesson after publication.
	KeptForStudents int `json:"kept_for_students"`
}

// CandidateMoveImpacts lists every Lesson the candidate places in a different
// Section than the live revision does, with how many Students will keep it.
// It applies exactly the selection publication applies.
func (r *Repository) CandidateMoveImpacts(ctx context.Context, courseID, revisionID, ownerAccountID string) ([]LessonMoveImpact, error) {
	if courseID == "" || revisionID == "" || ownerAccountID == "" {
		return nil, ErrCourseNotFound
	}
	var owned bool
	if err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM courses c JOIN course_revisions cr ON cr.course_id = c.id
			WHERE c.id = $1::uuid AND cr.id = $2::uuid AND c.owner_account_id = $3::uuid
		)`, courseID, revisionID, ownerAccountID).Scan(&owned); err != nil {
		return nil, fmt.Errorf("checking move impact ownership: %w", err)
	}
	if !owned {
		return nil, ErrCourseNotFound
	}
	rows, err := r.pool.Query(ctx, movedLessonsSQL+`
		SELECT m.lesson_identity_id::text, m.from_section::text, m.to_section::text,
		       count(DISTINCT e.student_account_id)::int
		FROM moved m
		LEFT JOIN entitlements e
		  ON e.course_id = $1::uuid AND e.scope_kind = 'SECTION' AND e.state = 'ACTIVE'
		 AND e.scope_id = m.from_section
		GROUP BY m.lesson_identity_id, m.from_section, m.to_section
		ORDER BY m.lesson_identity_id`, courseID, revisionID)
	if err != nil {
		return nil, fmt.Errorf("reading move impact: %w", err)
	}
	defer rows.Close()
	impacts := []LessonMoveImpact{}
	for rows.Next() {
		var impact LessonMoveImpact
		if err := rows.Scan(&impact.LessonID, &impact.FromSectionID, &impact.ToSectionID, &impact.KeptForStudents); err != nil {
			return nil, fmt.Errorf("scanning move impact: %w", err)
		}
		impacts = append(impacts, impact)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating move impact: %w", err)
	}
	return impacts, nil
}

// movedLessonsSQL selects, for Course $1 and candidate revision $2, every
// Lesson the candidate places in a different Section than the Course's live
// revision. A Lesson that is not live has no Students to preserve it for.
const movedLessonsSQL = `
	WITH moved AS (
		SELECT cl.lesson_identity_id, live_cl.section_identity_id AS from_section,
		       cl.section_identity_id AS to_section
		FROM course_lessons cl
		JOIN course_sections cs ON cs.id = cl.section_id AND cs.revision_id = $2::uuid
		JOIN courses c ON c.id = $1::uuid
		JOIN course_sections live_cs ON live_cs.revision_id = c.live_revision_id
		JOIN course_lessons live_cl
		  ON live_cl.section_id = live_cs.id AND live_cl.lesson_identity_id = cl.lesson_identity_id
		WHERE cl.course_id = $1::uuid AND live_cl.section_identity_id <> cl.section_identity_id
	)
`

// preserveMovedLessons runs inside the publication transaction, before the
// live pointer moves. Every ACTIVE SECTION record for a moved Lesson's
// previous Section keeps that one Lesson (D-119 item 9). A record created
// after this publication never gains a row, so later buyers of the previous
// Section do not get the Lesson. A Student who also owns the Course or the
// destination Section gains nothing from the row while those grants last; it
// keeps what their Section purchase already covered should they lapse.
func preserveMovedLessons(ctx context.Context, tx pgx.Tx, pub *publicationContext) error {
	if pub.course.LiveRevisionID == nil || *pub.course.LiveRevisionID == "" {
		return nil
	}
	var moved, preserved int
	err := tx.QueryRow(ctx, movedLessonsSQL+`,
		inserted AS (
			INSERT INTO course_lesson_preservations (
				course_id, lesson_identity_id, entitlement_id,
				from_section_identity_id, to_section_identity_id, course_revision_id
			)
			SELECT $1::uuid, m.lesson_identity_id, e.id, m.from_section, m.to_section, $2::uuid
			FROM moved m
			JOIN entitlements e
			  ON e.course_id = $1::uuid AND e.scope_kind = 'SECTION' AND e.state = 'ACTIVE'
			 AND e.scope_id = m.from_section
			ON CONFLICT (entitlement_id, lesson_identity_id) DO NOTHING
			RETURNING 1
		)
		SELECT (SELECT count(*) FROM moved)::int, (SELECT count(*) FROM inserted)::int`,
		pub.courseID, pub.candidate.ID).Scan(&moved, &preserved)
	if err != nil {
		return fmt.Errorf("preserving moved lessons: %w", err)
	}
	pub.movedLessons, pub.preservedGrants = moved, preserved
	return nil
}
