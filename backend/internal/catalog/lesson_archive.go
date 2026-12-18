package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

var (
	// ErrLessonPublished refuses deleting a Lesson — or a Section holding one —
	// that a published revision has held (D-119 item 9 / prototype 3.7).
	// Students may own it; it is archived instead, never removed.
	ErrLessonPublished = errors.New("a published lesson is archived, not deleted")
	// ErrLessonNotInLiveCourse refuses archiving a Lesson the live revision
	// does not hold: only what Students are served now can be archived.
	ErrLessonNotInLiveCourse = errors.New("only a lesson in the published course can be archived")
	// ErrLastCurriculumLesson refuses archiving the published Course's last
	// lesson that is not archived: a Course always offers something.
	ErrLastCurriculumLesson = errors.New("the last lesson of the published course cannot be archived")
	// ErrLastListedSectionLesson refuses archiving the last open Lesson of a
	// Section listed for sale: the Section would be sold with nothing a new
	// buyer could open. The Instructor unlists the Section first.
	ErrLastListedSectionLesson = errors.New("the last open lesson of a section listed for sale cannot be archived")
	// ErrLessonFileNameInvalid refuses a blank or overlong file display name.
	ErrLessonFileNameInvalid = errors.New("lesson file display names must be 1 to 200 characters")
)

// ArchiveLessonRequest is the Course owner's decision to archive one live
// Lesson identity.
type ArchiveLessonRequest struct {
	CourseID            string
	LessonIdentityID    string
	InstructorAccountID string
}

// LessonArchive is the Lesson's archive state after the action.
type LessonArchive struct {
	CourseID   string    `json:"course_id"`
	LessonID   string    `json:"lesson_id"`
	ArchivedAt time.Time `json:"archived_at"`
}

// ArchiveLesson archives a published Lesson immediately (D-119, prototype
// 3.7). The Lesson stays in every revision, so delivery is untouched; its
// stable identity is retired at this instant. BR-027 then does the rest: a
// Student whose access was authorized before the archive keeps the Lesson,
// one authorized after it never gains it, and the public catalogue, previews,
// Course progress and completion stop counting it. Archiving is permanent and
// idempotent; it changes no price, purchase, Entitlement or Progress.
func (r *Repository) ArchiveLesson(ctx context.Context, req ArchiveLessonRequest) (*LessonArchive, error) {
	if req.CourseID == "" || req.LessonIdentityID == "" || req.InstructorAccountID == "" {
		return nil, ErrCourseNotFound
	}
	var result LessonArchive
	err := r.ExecTx(ctx, func(tx pgx.Tx) error {
		courseRow, err := r.LockCourse(ctx, tx, req.CourseID)
		if err != nil {
			return err
		}
		if err := authorizeInstructorPricing(ctx, tx, courseRow, req.InstructorAccountID); err != nil {
			return err
		}
		var archivedAt *time.Time
		var live bool
		var remaining int
		var lastOfListedSection bool
		err = tx.QueryRow(ctx, `
			WITH live_row AS (
				SELECT cs.id AS section_row_id, cs.section_identity_id
				  FROM course_lessons cl
				  JOIN course_sections cs ON cs.id = cl.section_id
				  JOIN courses c ON c.id = cs.course_id
				 WHERE cl.lesson_identity_id = $1::uuid AND cs.revision_id = c.live_revision_id
			)
			SELECT cli.retired_at,
			       EXISTS (SELECT 1 FROM live_row),
			       (SELECT count(*) FROM course_lessons cl
			          JOIN course_sections cs ON cs.id = cl.section_id
			          JOIN course_lesson_identities other ON other.id = cl.lesson_identity_id
			         WHERE cs.revision_id = c.live_revision_id AND other.retired_at IS NULL
			           AND other.id <> cli.id)::int,
			       EXISTS (
			         SELECT 1 FROM live_row lr
			           JOIN course_section_identities csi ON csi.id = lr.section_identity_id
			          WHERE csi.listed_for_sale
			            AND NOT EXISTS (
			              SELECT 1 FROM course_lessons cl
			                JOIN course_lesson_identities other ON other.id = cl.lesson_identity_id
			               WHERE cl.section_id = lr.section_row_id AND other.retired_at IS NULL
			                 AND other.id <> cli.id))
			  FROM course_lesson_identities cli
			  JOIN courses c ON c.id = cli.course_id
			 WHERE cli.id = $1::uuid AND cli.course_id = $2::uuid
			 FOR UPDATE OF cli
		`, req.LessonIdentityID, courseRow.ID).Scan(&archivedAt, &live, &remaining, &lastOfListedSection)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCourseNotFound
		}
		if err != nil {
			return fmt.Errorf("locking lesson archive: %w", err)
		}
		result = LessonArchive{CourseID: courseRow.ID, LessonID: req.LessonIdentityID}
		if archivedAt != nil {
			result.ArchivedAt = archivedAt.UTC()
			return nil
		}
		if !live {
			return ErrLessonNotInLiveCourse
		}
		if remaining == 0 {
			return ErrLastCurriculumLesson
		}
		if lastOfListedSection {
			return ErrLastListedSectionLesson
		}
		if err := tx.QueryRow(ctx, `
			UPDATE course_lesson_identities SET retired_at = now()
			 WHERE id = $1::uuid RETURNING retired_at
		`, req.LessonIdentityID).Scan(&result.ArchivedAt); err != nil {
			return fmt.Errorf("archiving lesson: %w", err)
		}
		result.ArchivedAt = result.ArchivedAt.UTC()
		actor := req.InstructorAccountID
		return WriteAuditEvent(ctx, tx, AuditEvent{
			ActorAccountID: &actor, ActorRole: "INSTRUCTOR", ActorDescriptor: actor,
			Action: "COURSE_LESSON_ARCHIVED", TargetType: "LESSON", TargetID: req.LessonIdentityID,
			Reason:   "Lesson archived by the Course instructor",
			Metadata: map[string]any{"course_id": courseRow.ID, "lesson_id": req.LessonIdentityID},
		})
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// publishedLessonInSet reports whether any of the Lesson identities was held
// by a published (APPROVED or SUPERSEDED) revision of the Course.
func publishedLessonInSet(ctx context.Context, tx pgx.Tx, courseID string, lessonIdentityIDs []string) (bool, error) {
	if len(lessonIdentityIDs) == 0 {
		return false, nil
	}
	var published bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM course_lessons cl
			JOIN course_sections cs ON cs.id = cl.section_id
			JOIN course_revisions cr ON cr.id = cs.revision_id
			WHERE cl.course_id = $1::uuid AND cl.lesson_identity_id = ANY($2::uuid[])
			  AND cr.state IN ('APPROVED', 'SUPERSEDED')
		)`, courseID, lessonIdentityIDs).Scan(&published); err != nil {
		return false, fmt.Errorf("checking published lessons: %w", err)
	}
	return published, nil
}

// RenameLessonFileRequest renames one file of a candidate Lesson in place.
type RenameLessonFileRequest struct {
	CourseID       string
	RevisionID     string
	LessonID       string
	FileID         string
	OwnerAccountID string
	DisplayNameAr  string
	DisplayNameEn  string
}

// RenameLessonFile changes a file's display names in the candidate without a
// new upload: the attached Asset Version, kind and position are untouched.
// Students see the new name once the candidate is published.
func (r *Repository) RenameLessonFile(ctx context.Context, req RenameLessonFileRequest, actorDescriptor string) (*LessonFile, error) {
	if req.CourseID == "" || req.RevisionID == "" || req.LessonID == "" || req.FileID == "" || req.OwnerAccountID == "" {
		return nil, ErrCourseNotFound
	}
	nameAr, nameEn := strings.TrimSpace(req.DisplayNameAr), strings.TrimSpace(req.DisplayNameEn)
	for _, name := range []string{nameAr, nameEn} {
		if name == "" || utf8.RuneCountInString(name) > 200 {
			return nil, ErrLessonFileNameInvalid
		}
	}
	var file LessonFile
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
		rev, err := r.LockCandidate(ctx, tx, req.CourseID, req.RevisionID)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `
			UPDATE lesson_files lf
			SET display_name_ar = $4, display_name_en = $5, updated_at = now()
			FROM course_lessons cl, course_sections cs
			WHERE lf.lesson_id = cl.id AND cl.section_id = cs.id
			  AND cs.revision_id = $1::uuid AND cl.lesson_identity_id = $2::uuid AND lf.id = $3::uuid
			RETURNING lf.id, lf.lesson_id, lf.kind, lf.asset_version_id, lf.display_name_ar, lf.display_name_en,
			          lf.position, lf.created_at, lf.updated_at
		`, rev.ID, req.LessonID, req.FileID, nameAr, nameEn).Scan(
			&file.ID, &file.LessonID, &file.Kind, &file.AssetVersionID, &file.DisplayNameAr, &file.DisplayNameEn,
			&file.Position, &file.CreatedAt, &file.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCourseNotFound
		}
		if err != nil {
			return fmt.Errorf("renaming lesson file: %w", err)
		}
		return writeInstructorAudit(ctx, tx, instructorAuditRequest{
			accountID: req.OwnerAccountID, actorDescriptor: actorDescriptor,
			action: "LESSON_FILE_RENAMED", targetType: "LESSON_FILE", targetID: file.ID,
			reason: "Lesson file renamed", metadata: map[string]any{
				"course_id": req.CourseID, "revision_id": rev.ID, "lesson_id": req.LessonID,
			},
		})
	})
	if err != nil {
		return nil, err
	}
	return &file, nil
}
