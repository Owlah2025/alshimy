package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Restore modes (D-119 item 11).
const (
	RestoreFullContent   = "FULL_CONTENT"
	RestoreStructureOnly = "STRUCTURE_ONLY"
)

var (
	// ErrRestoreModeInvalid refuses a mode outside the two above.
	ErrRestoreModeInvalid = errors.New("restore mode must be FULL_CONTENT or STRUCTURE_ONLY")
	// ErrRestoreSourceInvalid refuses a source that is not a published
	// (APPROVED or SUPERSEDED) revision of the same Course.
	ErrRestoreSourceInvalid = errors.New("only a published revision of this course can be restored")
)

// RestoreRevisionRequest names the published revision to restore into the
// Course's draft, and how.
type RestoreRevisionRequest struct {
	CourseID         string
	SourceRevisionID string
	Mode             string
	OwnerAccountID   string
}

// RestorePreview is what a restore would do, computed exactly as the restore
// itself computes it. Counts only.
type RestorePreview struct {
	SourceRevisionID     string `json:"source_revision_id"`
	SourceRevisionNumber int    `json:"source_revision_number"`
	Mode                 string `json:"mode"`
	Sections             int    `json:"sections"`
	Lessons              int    `json:"lessons"`
	// KeptLessons are published Lessons the source does not hold. They stay
	// in the draft — Students may own them — after the restored curriculum.
	KeptLessons int `json:"kept_lessons"`
	// MovedLessons are Lessons the draft would place in a different Section
	// than the published Course does.
	MovedLessons int `json:"moved_lessons"`
	// ReplacesDraftChanges says the current draft differs from the published
	// Course, so restoring replaces unpublished work.
	ReplacesDraftChanges bool `json:"replaces_draft_changes"`
}

type restoreLesson struct {
	identityID   string
	titleAr      string
	titleEn      string
	video        *string
	allowPreview bool
	files        []LessonFile
}

type restoreSection struct {
	identityID string
	titleAr    string
	titleEn    string
	lessons    []restoreLesson
}

func restoreLessonFrom(lesson Lesson) restoreLesson {
	return restoreLesson{
		identityID: lesson.LessonIdentityID, titleAr: lesson.TitleAr, titleEn: lesson.TitleEn,
		video: lesson.VideoAssetVersionID, allowPreview: lesson.AllowPublicPreview, files: lesson.Files,
	}
}

// restorePlan builds the draft curriculum a restore writes. It is pure: the
// same three graphs always give the same plan.
//
//   - The source revision decides Sections, their order and titles, and which
//     Section holds which Lesson in what order.
//   - FULL_CONTENT also takes each Lesson's title, video, files and preview
//     intent from the source. STRUCTURE_ONLY keeps the content the current
//     draft has for a Lesson it still holds, and takes the source's only for
//     a Lesson the draft no longer has.
//   - Every Lesson of the published Course the source does not hold is kept
//     (D-119: a published Lesson is never dropped), in its live Section when
//     the plan has that Section, otherwise in that Section appended at the
//     end, with the content the current draft (or else the live revision)
//     gives it.
func restorePlan(source, draft, live *CourseRevision, mode string) []restoreSection {
	draftLessons := map[string]Lesson{}
	for _, section := range draft.Sections {
		for _, lesson := range section.Lessons {
			draftLessons[lesson.LessonIdentityID] = lesson
		}
	}
	placed := map[string]bool{}
	sectionIndex := map[string]int{}
	plan := make([]restoreSection, 0, len(source.Sections))
	for _, section := range source.Sections {
		planned := restoreSection{identityID: section.SectionIdentityID, titleAr: section.TitleAr, titleEn: section.TitleEn}
		for _, lesson := range section.Lessons {
			chosen := lesson
			if current, ok := draftLessons[lesson.LessonIdentityID]; ok && mode == RestoreStructureOnly {
				chosen = current
				chosen.TitleAr, chosen.TitleEn = lesson.TitleAr, lesson.TitleEn
			}
			planned.lessons = append(planned.lessons, restoreLessonFrom(chosen))
			placed[lesson.LessonIdentityID] = true
		}
		sectionIndex[section.SectionIdentityID] = len(plan)
		plan = append(plan, planned)
	}
	if live == nil {
		return plan
	}
	for _, section := range live.Sections {
		for _, lesson := range section.Lessons {
			if placed[lesson.LessonIdentityID] {
				continue
			}
			kept := lesson
			if current, ok := draftLessons[lesson.LessonIdentityID]; ok {
				kept = current
			}
			index, ok := sectionIndex[section.SectionIdentityID]
			if !ok {
				index = len(plan)
				sectionIndex[section.SectionIdentityID] = index
				plan = append(plan, restoreSection{identityID: section.SectionIdentityID, titleAr: section.TitleAr, titleEn: section.TitleEn})
			}
			plan[index].lessons = append(plan[index].lessons, restoreLessonFrom(kept))
			placed[lesson.LessonIdentityID] = true
		}
	}
	return plan
}

// summarizeRestore counts a plan against the live and draft revisions.
func summarizeRestore(plan []restoreSection, source, draft, live *CourseRevision, mode string) RestorePreview {
	preview := RestorePreview{SourceRevisionID: source.ID, SourceRevisionNumber: source.RevisionNumber, Mode: mode, Sections: len(plan)}
	inSource := map[string]bool{}
	for _, section := range source.Sections {
		for _, lesson := range section.Lessons {
			inSource[lesson.LessonIdentityID] = true
		}
	}
	liveSection := map[string]string{}
	if live != nil {
		for _, section := range live.Sections {
			for _, lesson := range section.Lessons {
				liveSection[lesson.LessonIdentityID] = section.SectionIdentityID
			}
		}
	}
	for _, section := range plan {
		for _, lesson := range section.lessons {
			preview.Lessons++
			if !inSource[lesson.identityID] {
				preview.KeptLessons++
			}
			if from, ok := liveSection[lesson.identityID]; ok && from != section.identityID {
				preview.MovedLessons++
			}
		}
	}
	if live != nil && draft != nil {
		preview.ReplacesDraftChanges = authoredGraphFingerprint(draft) != authoredGraphFingerprint(live)
	}
	return preview
}

// authoredGraphFingerprint is the curriculum and content a Student could be
// served, in order; it ignores row ids and timestamps.
func authoredGraphFingerprint(rev *CourseRevision) string {
	out := rev.TitleAr + "|" + rev.TitleEn + "|" + rev.DescriptionAr + "|" + rev.DescriptionEn
	for _, section := range rev.Sections {
		out += "\nS:" + section.SectionIdentityID + "|" + section.TitleAr + "|" + section.TitleEn
		for _, lesson := range section.Lessons {
			video := ""
			if lesson.VideoAssetVersionID != nil {
				video = *lesson.VideoAssetVersionID
			}
			out += fmt.Sprintf("\nL:%s|%s|%s|%s|%t", lesson.LessonIdentityID, lesson.TitleAr, lesson.TitleEn, video, lesson.AllowPublicPreview)
			for _, file := range lesson.Files {
				out += fmt.Sprintf("\nF:%s|%s|%s|%s", file.Kind, file.AssetVersionID, file.DisplayNameAr, file.DisplayNameEn)
			}
		}
	}
	return out
}

// loadRestoreInputs locks nothing beyond what the caller holds and reads the
// source, the draft and the live revision graphs.
func (r *Repository) loadRestoreInputs(ctx context.Context, tx pgx.Tx, courseRow *CourseRow, draftID, sourceID string) (source, draft, live *CourseRevision, err error) {
	var state string
	if err := tx.QueryRow(ctx, `SELECT state::text FROM course_revisions WHERE id = $1::uuid AND course_id = $2::uuid`,
		sourceID, courseRow.ID).Scan(&state); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, nil, ErrRestoreSourceInvalid
		}
		return nil, nil, nil, fmt.Errorf("reading restore source: %w", err)
	}
	if state != "APPROVED" && state != "SUPERSEDED" {
		return nil, nil, nil, ErrRestoreSourceInvalid
	}
	if source, err = r.loadRevisionGraphByIDTx(ctx, tx, sourceID); err != nil {
		return nil, nil, nil, err
	}
	if draft, err = r.loadRevisionGraphByIDTx(ctx, tx, draftID); err != nil {
		return nil, nil, nil, err
	}
	if courseRow.LiveRevisionID != nil && *courseRow.LiveRevisionID != "" {
		if live, err = r.loadRevisionGraphByIDTx(ctx, tx, *courseRow.LiveRevisionID); err != nil {
			return nil, nil, nil, err
		}
	}
	return source, draft, live, nil
}

func validRestoreMode(mode string) bool {
	return mode == RestoreFullContent || mode == RestoreStructureOnly
}

// PreviewRestore answers what RestoreRevision would do, without writing.
func (r *Repository) PreviewRestore(ctx context.Context, req RestoreRevisionRequest) (*RestorePreview, error) {
	if !validRestoreMode(req.Mode) {
		return nil, ErrRestoreModeInvalid
	}
	if req.CourseID == "" || req.SourceRevisionID == "" || req.OwnerAccountID == "" {
		return nil, ErrCourseNotFound
	}
	var preview RestorePreview
	err := r.ExecTx(ctx, func(tx pgx.Tx) error {
		courseRow, err := r.LockCourse(ctx, tx, req.CourseID)
		if err != nil {
			return err
		}
		if courseRow.OwnerAccountID != req.OwnerAccountID {
			return ErrCourseNotFound
		}
		draftID, err := currentDraftID(ctx, tx, courseRow)
		if err != nil {
			return err
		}
		source, draft, live, err := r.loadRestoreInputs(ctx, tx, courseRow, draftID, req.SourceRevisionID)
		if err != nil {
			return err
		}
		preview = summarizeRestore(restorePlan(source, draft, live, req.Mode), source, draft, live, req.Mode)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &preview, nil
}

// currentDraftID is the Course's editable candidate, or the live revision
// when none exists yet (a restore would start from a clone of it).
func currentDraftID(ctx context.Context, tx pgx.Tx, courseRow *CourseRow) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `
		SELECT id::text FROM course_revisions
		WHERE course_id = $1::uuid AND state IN ('DRAFT', 'CHANGES_REQUESTED', 'PENDING_REVIEW')
		LIMIT 1`, courseRow.ID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("reading draft: %w", err)
	}
	if courseRow.LiveRevisionID == nil || *courseRow.LiveRevisionID == "" {
		return "", ErrCourseNotFound
	}
	return *courseRow.LiveRevisionID, nil
}

// RestoreRevision rewrites the Course's draft from a published revision
// (D-119 item 11). Only the draft changes; publishing it is a separate,
// ordinary publication. Prices, listings, purchases, Entitlements, release
// and lock states, archive state and Progress are never read or written:
// they belong to stable identities, not to revisions. Every published Lesson
// stays in the draft, so a restore can never take a Lesson from a Student.
func (r *Repository) RestoreRevision(ctx context.Context, req RestoreRevisionRequest, actorDescriptor string) (*CourseRevision, error) {
	if !validRestoreMode(req.Mode) {
		return nil, ErrRestoreModeInvalid
	}
	if req.CourseID == "" || req.SourceRevisionID == "" || req.OwnerAccountID == "" {
		return nil, ErrCourseNotFound
	}
	// The source is checked before a candidate is created, so a refused
	// restore leaves no draft behind. It is checked again under the locks.
	var owned bool
	var sourceState *string
	if err := r.pool.QueryRow(ctx, `
		SELECT c.owner_account_id = $3::uuid,
		       (SELECT cr.state::text FROM course_revisions cr WHERE cr.id = $1::uuid AND cr.course_id = c.id)
		  FROM courses c WHERE c.id = $2::uuid
	`, req.SourceRevisionID, req.CourseID, req.OwnerAccountID).Scan(&owned, &sourceState); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrCourseNotFound
		}
		return nil, fmt.Errorf("reading restore source: %w", err)
	}
	if !owned {
		return nil, ErrCourseNotFound
	}
	if sourceState == nil || (*sourceState != "APPROVED" && *sourceState != "SUPERSEDED") {
		return nil, ErrRestoreSourceInvalid
	}
	candidate, err := r.CreateCandidate(ctx, req.CourseID, req.OwnerAccountID, actorDescriptor)
	if err != nil {
		return nil, err
	}
	var restored *CourseRevision
	err = r.ExecTx(ctx, func(tx pgx.Tx) error {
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
		rev, err := r.LockCandidate(ctx, tx, req.CourseID, candidate.ID)
		if err != nil {
			return err
		}
		source, draft, live, err := r.loadRestoreInputs(ctx, tx, courseRow, rev.ID, req.SourceRevisionID)
		if err != nil {
			return err
		}
		plan := restorePlan(source, draft, live, req.Mode)
		summary := summarizeRestore(plan, source, draft, live, req.Mode)
		now := time.Now().UTC()

		if req.Mode == RestoreFullContent {
			if _, err := tx.Exec(ctx, `
				UPDATE course_revisions SET title_ar = $2, title_en = $3, description_ar = $4, description_en = $5, updated_at = $6
				WHERE id = $1::uuid`, rev.ID, source.TitleAr, source.TitleEn, source.DescriptionAr, source.DescriptionEn, now); err != nil {
				return fmt.Errorf("restoring course text: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM course_sections WHERE revision_id = $1::uuid`, rev.ID); err != nil {
			return fmt.Errorf("clearing draft curriculum: %w", err)
		}
		for sectionPosition, section := range plan {
			var sectionRowID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO course_sections (revision_id, course_id, section_identity_id, title_ar, title_en, position, created_at, updated_at)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $7) RETURNING id`,
				rev.ID, req.CourseID, section.identityID, section.titleAr, section.titleEn, sectionPosition, now).Scan(&sectionRowID); err != nil {
				return fmt.Errorf("restoring section %s: %w", section.identityID, err)
			}
			for lessonPosition, lesson := range section.lessons {
				var lessonRowID string
				if err := tx.QueryRow(ctx, `
					INSERT INTO course_lessons (section_id, course_id, section_identity_id, lesson_identity_id,
					                            title_ar, title_en, position, video_asset_version_id, allow_public_preview, created_at, updated_at)
					VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9, $10, $10) RETURNING id`,
					sectionRowID, req.CourseID, section.identityID, lesson.identityID, lesson.titleAr, lesson.titleEn,
					lessonPosition, lesson.video, lesson.allowPreview, now).Scan(&lessonRowID); err != nil {
					return fmt.Errorf("restoring lesson %s: %w", lesson.identityID, err)
				}
				for _, file := range lesson.files {
					if _, err := tx.Exec(ctx, `
						INSERT INTO lesson_files (lesson_id, kind, asset_version_id, display_name_ar, display_name_en, position, created_at, updated_at)
						VALUES ($1::uuid, $2, $3::uuid, $4, $5, $6, $7, $7)`,
						lessonRowID, file.Kind, file.AssetVersionID, file.DisplayNameAr, file.DisplayNameEn, file.Position, now); err != nil {
						return fmt.Errorf("restoring lesson file: %w", err)
					}
				}
			}
		}
		if err := writeInstructorAudit(ctx, tx, instructorAuditRequest{
			accountID: req.OwnerAccountID, actorDescriptor: actorDescriptor,
			action: "COURSE_REVISION_RESTORED", targetType: "COURSE_REVISION", targetID: rev.ID,
			reason: "Draft restored from a published revision",
			metadata: map[string]any{
				"course_id": req.CourseID, "source_revision_id": source.ID, "source_revision_number": source.RevisionNumber,
				"mode": req.Mode, "sections": summary.Sections, "lessons": summary.Lessons,
				"kept_lessons": summary.KeptLessons, "moved_lessons": summary.MovedLessons,
			},
		}); err != nil {
			return err
		}
		restored, err = r.loadRevisionGraphByIDTx(ctx, tx, rev.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return restored, nil
}

// PublishedRevision is one entry of a Course's version history: a revision
// Students were once served, newest first.
type PublishedRevision struct {
	ID             string     `json:"id"`
	RevisionNumber int        `json:"revision_number"`
	Live           bool       `json:"live"`
	PublishedAt    *time.Time `json:"published_at,omitempty"`
	Sections       int        `json:"sections"`
	Lessons        int        `json:"lessons"`
}

// ListPublishedRevisions is the owner's version history: every APPROVED or
// SUPERSEDED revision of the Course, with when it was published.
func (r *Repository) ListPublishedRevisions(ctx context.Context, courseID, ownerAccountID string) ([]PublishedRevision, error) {
	if courseID == "" || ownerAccountID == "" {
		return nil, ErrCourseNotFound
	}
	rows, err := r.pool.Query(ctx, `
		SELECT cr.id::text, cr.revision_number, cr.id = c.live_revision_id,
		       (SELECT max(ae.occurred_at) FROM audit_events ae
		         WHERE ae.target_type = 'COURSE' AND ae.target_id = c.id::text
		           AND ae.action IN ('COURSE_PUBLISHED', 'COURSE_REVISION_PUBLISHED')
		           AND ae.metadata->>'revision_id' = cr.id::text),
		       (SELECT count(*) FROM course_sections cs WHERE cs.revision_id = cr.id)::int,
		       (SELECT count(*) FROM course_lessons cl JOIN course_sections cs ON cs.id = cl.section_id
		         WHERE cs.revision_id = cr.id)::int
		FROM courses c
		JOIN course_revisions cr ON cr.course_id = c.id
		WHERE c.id = $1::uuid AND c.owner_account_id = $2::uuid
		  AND cr.state IN ('APPROVED', 'SUPERSEDED')
		ORDER BY cr.revision_number DESC`, courseID, ownerAccountID)
	if err != nil {
		return nil, fmt.Errorf("listing published revisions: %w", err)
	}
	defer rows.Close()
	history := make([]PublishedRevision, 0)
	for rows.Next() {
		var entry PublishedRevision
		if err := rows.Scan(&entry.ID, &entry.RevisionNumber, &entry.Live, &entry.PublishedAt, &entry.Sections, &entry.Lessons); err != nil {
			return nil, fmt.Errorf("scanning published revision: %w", err)
		}
		if entry.PublishedAt != nil {
			at := entry.PublishedAt.UTC()
			entry.PublishedAt = &at
		}
		history = append(history, entry)
	}
	return history, rows.Err()
}
