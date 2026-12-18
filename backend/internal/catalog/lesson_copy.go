package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/gradex/backend/internal/media"
)

const (
	// CopyStructureOnly copies the Lesson's title alone: no video, no files.
	CopyStructureOnly = "STRUCTURE_ONLY"
	// CopyFullLesson also duplicates the Lesson's finished video and files into
	// media owned by the destination Course.
	CopyFullLesson = "FULL_LESSON"
)

var (
	ErrCopyModeInvalid = errors.New("lesson copy mode must be STRUCTURE_ONLY or FULL_LESSON")
	// ErrCopySameCourse refuses a copy inside one Course: a Lesson moves within
	// its Course, and is copied only to another (D-119 items 9 and 10).
	ErrCopySameCourse = errors.New("a lesson is copied to another course; within a course it is moved")
)

// CopyLessonRequest copies one Lesson of a Course the owner holds into a
// Section of the editable draft of another Course they hold.
type CopyLessonRequest struct {
	SourceCourseID   string
	LessonIdentityID string
	TargetCourseID   string
	TargetSectionID  string
	Mode             string
	OwnerAccountID   string
}

// LessonCopy is the new Lesson a copy created.
type LessonCopy struct {
	SourceCourseID   string `json:"source_course_id"`
	SourceLessonID   string `json:"source_lesson_id"`
	TargetCourseID   string `json:"target_course_id"`
	TargetRevisionID string `json:"target_revision_id"`
	LessonID         string `json:"lesson_id"`
	Mode             string `json:"mode"`
	// MediaCopies counts media objects being duplicated asynchronously; the
	// new Lesson is not publishable until each is READY.
	MediaCopies int `json:"media_copies"`
	// MediaSkipped counts source media that was not finished, so not copied.
	MediaSkipped int `json:"media_skipped"`
}

// CopyLesson copies a Lesson to another Course of the same owner (D-119 item
// 10). The copy is a new Lesson identity in the destination's draft and
// carries no Students, purchases, Entitlements, progress, release state or
// preview intent. A full copy never shares media: each finished source object
// is duplicated into a new Asset Version owned by the destination Course,
// asynchronously, and publication refuses the Lesson until every one of them
// has passed the ordinary pipeline and is READY.
//
// The source is the Lesson as the owner's draft holds it, or as the published
// Course holds it when the draft does not. An archived Lesson may be copied:
// it is the owner's own content, and the copy is a new, unarchived Lesson.
func (r *Repository) CopyLesson(ctx context.Context, req CopyLessonRequest, actorDescriptor string) (*LessonCopy, error) {
	if req.Mode != CopyStructureOnly && req.Mode != CopyFullLesson {
		return nil, ErrCopyModeInvalid
	}
	if req.SourceCourseID == "" || req.TargetCourseID == "" || req.LessonIdentityID == "" ||
		req.TargetSectionID == "" || req.OwnerAccountID == "" {
		return nil, ErrCourseNotFound
	}
	if req.SourceCourseID == req.TargetCourseID {
		return nil, ErrCopySameCourse
	}
	// Both Courses are the owner's before a destination draft is created, so
	// a refused copy leaves nothing behind.
	var owned int
	if err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM courses WHERE id IN ($1::uuid, $2::uuid) AND owner_account_id = $3::uuid
	`, req.SourceCourseID, req.TargetCourseID, req.OwnerAccountID).Scan(&owned); err != nil {
		return nil, fmt.Errorf("checking lesson copy ownership: %w", err)
	}
	if owned != 2 {
		return nil, ErrCourseNotFound
	}
	// The source Lesson and the destination Section must exist too, in a
	// revision the copy could read or write, before a draft is created.
	var sourceExists, sectionExists bool
	if err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
		         SELECT 1 FROM course_lessons cl
		           JOIN course_sections cs ON cs.id = cl.section_id
		           JOIN course_revisions cr ON cr.id = cs.revision_id
		           JOIN courses c ON c.id = cr.course_id
		          WHERE cl.lesson_identity_id = $1::uuid AND c.id = $2::uuid
		            AND (cr.state IN ('DRAFT', 'CHANGES_REQUESTED') OR cr.id = c.live_revision_id)),
		       EXISTS (
		         SELECT 1 FROM course_sections cs
		           JOIN course_revisions cr ON cr.id = cs.revision_id
		           JOIN courses c ON c.id = cr.course_id
		          WHERE cs.section_identity_id = $3::uuid AND c.id = $4::uuid
		            AND (cr.state IN ('DRAFT', 'CHANGES_REQUESTED') OR cr.id = c.live_revision_id))
	`, req.LessonIdentityID, req.SourceCourseID, req.TargetSectionID, req.TargetCourseID).Scan(&sourceExists, &sectionExists); err != nil {
		return nil, fmt.Errorf("checking lesson copy source and destination: %w", err)
	}
	if !sourceExists || !sectionExists {
		return nil, ErrCourseNotFound
	}
	candidate, err := r.CreateCandidate(ctx, req.TargetCourseID, req.OwnerAccountID, actorDescriptor)
	if err != nil {
		return nil, err
	}
	result := LessonCopy{
		SourceCourseID: req.SourceCourseID, SourceLessonID: req.LessonIdentityID,
		TargetCourseID: req.TargetCourseID, Mode: req.Mode,
	}
	err = r.ExecTx(ctx, func(tx pgx.Tx) error {
		// Both Courses are locked in one fixed order so two opposite copies
		// cannot deadlock.
		first, second := req.SourceCourseID, req.TargetCourseID
		if second < first {
			first, second = second, first
		}
		for _, courseID := range []string{first, second} {
			courseRow, err := r.LockCourse(ctx, tx, courseID)
			if err != nil {
				return err
			}
			if courseRow.OwnerAccountID != req.OwnerAccountID {
				return ErrCourseNotFound
			}
		}
		if err := r.checkOwnerActive(ctx, tx, req.OwnerAccountID); err != nil {
			return err
		}
		rev, err := r.LockCandidate(ctx, tx, req.TargetCourseID, candidate.ID)
		if err != nil {
			return err
		}
		result.TargetRevisionID = rev.ID

		var sourceRowID, titleAr, titleEn string
		var sourceVideo *string
		err = tx.QueryRow(ctx, `
			SELECT cl.id::text, cl.title_ar, cl.title_en, cl.video_asset_version_id::text
			  FROM course_lessons cl
			  JOIN course_sections cs ON cs.id = cl.section_id
			  JOIN course_revisions cr ON cr.id = cs.revision_id
			  JOIN courses c ON c.id = cr.course_id
			 WHERE cl.lesson_identity_id = $1::uuid AND c.id = $2::uuid
			   AND (cr.state IN ('DRAFT', 'CHANGES_REQUESTED') OR cr.id = c.live_revision_id)
			 ORDER BY (cr.state IN ('DRAFT', 'CHANGES_REQUESTED')) DESC
			 LIMIT 1
		`, req.LessonIdentityID, req.SourceCourseID).Scan(&sourceRowID, &titleAr, &titleEn, &sourceVideo)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCourseNotFound
		}
		if err != nil {
			return fmt.Errorf("reading lesson copy source: %w", err)
		}

		var sectionRowID string
		err = tx.QueryRow(ctx, `
			SELECT id::text FROM course_sections WHERE revision_id = $1::uuid AND section_identity_id = $2::uuid
		`, rev.ID, req.TargetSectionID).Scan(&sectionRowID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCourseNotFound
		}
		if err != nil {
			return fmt.Errorf("reading lesson copy destination: %w", err)
		}

		if err := tx.QueryRow(ctx, `
			INSERT INTO course_lesson_identities (course_id, section_identity_id)
			VALUES ($1::uuid, $2::uuid) RETURNING id::text
		`, req.TargetCourseID, req.TargetSectionID).Scan(&result.LessonID); err != nil {
			return fmt.Errorf("creating copied lesson identity: %w", err)
		}
		now := time.Now().UTC()
		var lessonRowID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO course_lessons (section_id, course_id, section_identity_id, lesson_identity_id, title_ar, title_en, position, created_at, updated_at)
			SELECT $1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, COALESCE(MAX(position), -1) + 1, $7, $7
			  FROM course_lessons WHERE section_id = $1::uuid
			RETURNING id::text
		`, sectionRowID, req.TargetCourseID, req.TargetSectionID, result.LessonID, titleAr, titleEn, now).Scan(&lessonRowID); err != nil {
			return fmt.Errorf("creating copied lesson: %w", err)
		}

		if req.Mode == CopyFullLesson {
			if err := r.copyLessonMedia(ctx, tx, req, sourceRowID, sourceVideo, lessonRowID, &result); err != nil {
				return err
			}
		}
		return writeInstructorAudit(ctx, tx, instructorAuditRequest{
			accountID: req.OwnerAccountID, actorDescriptor: actorDescriptor,
			action: "LESSON_COPIED", targetType: "LESSON", targetID: result.LessonID,
			reason: "Lesson copied from another course", metadata: map[string]any{
				"course_id": req.TargetCourseID, "section_id": req.TargetSectionID, "revision_id": rev.ID,
				"source_course_id": req.SourceCourseID, "source_lesson_id": req.LessonIdentityID,
				"mode": req.Mode, "media_copies": result.MediaCopies, "media_skipped": result.MediaSkipped,
			},
		})
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (r *Repository) copyLessonMedia(ctx context.Context, tx pgx.Tx, req CopyLessonRequest, sourceRowID string, sourceVideo *string, lessonRowID string, result *LessonCopy) error {
	schedule := func(sourceVersionID string) (string, bool, error) {
		target, err := media.ScheduleCopyTx(ctx, tx, media.CopyRequest{
			SourceAssetVersionID: sourceVersionID, TargetCourseID: req.TargetCourseID,
			TargetLessonIdentityID: result.LessonID, OwnerAccountID: req.OwnerAccountID,
		})
		if errors.Is(err, media.ErrCopySourceUnavailable) {
			result.MediaSkipped++
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		result.MediaCopies++
		return target, true, nil
	}
	if sourceVideo != nil && *sourceVideo != "" {
		target, ok, err := schedule(*sourceVideo)
		if err != nil {
			return err
		}
		if ok {
			if _, err := tx.Exec(ctx, `UPDATE course_lessons SET video_asset_version_id = $2::uuid WHERE id = $1::uuid`,
				lessonRowID, target); err != nil {
				return fmt.Errorf("binding copied lesson video: %w", err)
			}
		}
	}
	rows, err := tx.Query(ctx, `
		SELECT kind::text, asset_version_id::text, display_name_ar, display_name_en
		  FROM lesson_files WHERE lesson_id = $1::uuid ORDER BY kind, position, id
	`, sourceRowID)
	if err != nil {
		return fmt.Errorf("reading copied lesson files: %w", err)
	}
	type sourceFile struct{ kind, version, nameAr, nameEn string }
	var files []sourceFile
	for rows.Next() {
		var file sourceFile
		if err := rows.Scan(&file.kind, &file.version, &file.nameAr, &file.nameEn); err != nil {
			rows.Close()
			return err
		}
		files = append(files, file)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	positions := map[string]int{}
	for _, file := range files {
		target, ok, err := schedule(file.version)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO lesson_files (lesson_id, kind, asset_version_id, display_name_ar, display_name_en, position)
			VALUES ($1::uuid, $2, $3::uuid, $4, $5, $6)
		`, lessonRowID, file.kind, target, file.nameAr, file.nameEn, positions[file.kind]); err != nil {
			return fmt.Errorf("attaching copied lesson file: %w", err)
		}
		positions[file.kind]++
	}
	return nil
}

// CopyTargetSection is one Section a copy may land in.
type CopyTargetSection struct {
	SectionID string `json:"section_id"`
	TitleAr   string `json:"title_ar"`
	TitleEn   string `json:"title_en"`
}

// CopyTarget is another Course of the owner and its Sections, as its editable
// draft holds them, or as the published Course does when there is no draft (a
// copy then starts the draft from it, keeping the same Section identities).
type CopyTarget struct {
	CourseID string              `json:"course_id"`
	TitleAr  string              `json:"title_ar"`
	TitleEn  string              `json:"title_en"`
	Sections []CopyTargetSection `json:"sections"`
}

// ListCopyTargets lists the owner's other Courses a Lesson of courseID may be
// copied to. It refuses a Course the account does not own.
func (r *Repository) ListCopyTargets(ctx context.Context, courseID, ownerAccountID string) ([]CopyTarget, error) {
	var owned bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM courses WHERE id = $1::uuid AND owner_account_id = $2::uuid)`,
		courseID, ownerAccountID).Scan(&owned); err != nil {
		return nil, fmt.Errorf("checking copy source ownership: %w", err)
	}
	if !owned {
		return nil, ErrCourseNotFound
	}
	rows, err := r.pool.Query(ctx, `
		WITH working AS (
			SELECT DISTINCT ON (c.id) c.id AS course_id, cr.id AS revision_id, cr.title_ar, cr.title_en
			  FROM courses c
			  JOIN course_revisions cr ON cr.course_id = c.id
			 WHERE c.owner_account_id = $2::uuid AND c.id <> $1::uuid
			   AND (cr.state IN ('DRAFT', 'CHANGES_REQUESTED') OR cr.id = c.live_revision_id)
			 ORDER BY c.id, (cr.state IN ('DRAFT', 'CHANGES_REQUESTED')) DESC
		)
		SELECT w.course_id::text, w.title_ar, w.title_en,
		       cs.section_identity_id::text, cs.title_ar, cs.title_en
		  FROM working w
		  LEFT JOIN course_sections cs ON cs.revision_id = w.revision_id
		 ORDER BY w.title_en, w.course_id, cs.position
	`, courseID, ownerAccountID)
	if err != nil {
		return nil, fmt.Errorf("listing copy targets: %w", err)
	}
	defer rows.Close()
	targets := []CopyTarget{}
	for rows.Next() {
		var target CopyTarget
		var sectionID, sectionAr, sectionEn *string
		if err := rows.Scan(&target.CourseID, &target.TitleAr, &target.TitleEn, &sectionID, &sectionAr, &sectionEn); err != nil {
			return nil, err
		}
		if len(targets) == 0 || targets[len(targets)-1].CourseID != target.CourseID {
			target.Sections = []CopyTargetSection{}
			targets = append(targets, target)
		}
		if sectionID != nil {
			last := &targets[len(targets)-1]
			last.Sections = append(last.Sections, CopyTargetSection{SectionID: *sectionID, TitleAr: *sectionAr, TitleEn: *sectionEn})
		}
	}
	return targets, rows.Err()
}
