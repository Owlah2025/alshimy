package exams

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// What an admin can call a publishing of changed words (FR-019).
const (
	// AsCorrection writes the words into the version, so old attempts show them too.
	AsCorrection = "correction"
	// AsVersion leaves the old attempts as they are.
	AsVersion = "version"
)

// Publish brings the draft to the students, or opens a closed exam again (FR-018,
// FR-019, BR-E10). As long as nobody began the version it is replaced. After that
// changed structure makes a new one, and changed words are what the admin says.
//
// A start reads the exam FOR SHARE, so it is either before this change, and
// counted here, or gets what is published by it.
func (s *Service) Publish(ctx context.Context, actor content.Actor, id string, version int, as string) (Exam, error) {
	if as != "" && as != AsCorrection && as != AsVersion {
		return Exam{}, refused("as", content.CodeInvalid)
	}
	return s.change(ctx, id, version, func(tx pgx.Tx, exam held) error {
		next := Content{Questions: exam.questions()}
		if missing := Missing(next, exam.settings); len(missing) > 0 {
			return &IncompleteError{Missing: missing}
		}
		how, versionID, err := s.publish(ctx, tx, actor, exam, next, as)
		if err != nil {
			return err
		}
		if how == "" {
			if exam.published {
				return nil
			}
			how = "opened"
		}
		if err := s.update(ctx, tx, actor, exam, `draft = NULL, published_version_id = $4::uuid,
			published_at = COALESCE(published_at, $3), published_by = COALESCE(published_by, $2::uuid)`, versionID); err != nil {
			return err
		}
		all := next.totals()
		return s.audit(ctx, tx, actor, "EXAM_PUBLISHED", id, version+1,
			map[string]any{"as": how, "version": versionID, "questions": all.Questions, "essays": all.Essays, "points": all.Points})
	})
}

// publish writes the version that students get from now on, and says how: ""
// means that nothing changed.
func (s *Service) publish(ctx context.Context, tx pgx.Tx, actor content.Actor, exam held, next Content, as string) (how, versionID string, err error) {
	if exam.current == nil {
		versionID, err = s.newVersion(ctx, tx, actor, exam, next)
		return "first", versionID, err
	}
	change := Compare(*exam.current, next)
	if change == None {
		return "", *exam.versionID, nil
	}
	var begun bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM exam_attempts WHERE version_id = $1::uuid)`, *exam.versionID).Scan(&begun); err != nil {
		return "", "", failed("looking for attempts", err)
	}
	switch {
	case !begun:
		return "replaced", *exam.versionID, s.rewrite(ctx, tx, exam, next)
	case change == Structure && as == AsCorrection:
		return "", "", refused("as", content.CodeInvalid)
	case change == Structure || as == AsVersion:
		versionID, err = s.newVersion(ctx, tx, actor, exam, next)
		return AsVersion, versionID, err
	case as == AsCorrection:
		return AsCorrection, *exam.versionID, s.rewrite(ctx, tx, exam, next)
	}
	return "", "", ErrChoosePublishing
}

func (s *Service) newVersion(ctx context.Context, tx pgx.Tx, actor content.Actor, exam held, next Content) (string, error) {
	document, err := json.Marshal(next)
	if err != nil {
		return "", failed("writing a version", err)
	}
	all := next.totals()
	var id string
	if err := tx.QueryRow(ctx, `
		INSERT INTO exam_versions (exam_id, number, series_title, content, questions, essays, points, essay_points, created_by, created_at)
		SELECT $1::uuid, COALESCE(max(number), 0) + 1, $2, $3, $4, $5, $6, $7, $8::uuid, $9 FROM exam_versions WHERE exam_id = $1::uuid
		RETURNING id::text`, exam.id, exam.seriesTitle, document, all.Questions, all.Essays, all.Points, all.EssayPoints,
		actor.AccountID, s.now()).Scan(&id); err != nil {
		return "", failed("writing a version", err)
	}
	return id, nil
}

// rewrite puts the content into the version that is there: nobody began it, or
// only words changed.
func (s *Service) rewrite(ctx context.Context, tx pgx.Tx, exam held, next Content) error {
	document, err := json.Marshal(next)
	if err != nil {
		return failed("writing a version", err)
	}
	all := next.totals()
	if _, err := tx.Exec(ctx, `UPDATE exam_versions SET content = $2, questions = $3, essays = $4, points = $5, essay_points = $6, series_title = $7
		WHERE id = $1::uuid`, *exam.versionID, document, all.Questions, all.Essays, all.Points, all.EssayPoints, exam.seriesTitle); err != nil {
		return failed("writing a version", err)
	}
	return nil
}

// Close keeps new attempts out. Those that run go on, and results stay (FR-037).
func (s *Service) Close(ctx context.Context, actor content.Actor, id string, version int) (Exam, error) {
	return s.change(ctx, id, version, func(tx pgx.Tx, exam held) error {
		if !exam.published {
			return nil
		}
		if err := s.update(ctx, tx, actor, exam, `published_at = NULL, published_by = NULL`); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "EXAM_CLOSED", id, version+1, nil)
	})
}

// DiscardDraft goes back to what is published, or was before it was closed.
func (s *Service) DiscardDraft(ctx context.Context, actor content.Actor, id string, version int) (Exam, error) {
	return s.change(ctx, id, version, func(tx pgx.Tx, exam held) error {
		if exam.current == nil {
			return content.ErrStateTransition
		}
		if exam.draft == nil {
			return nil
		}
		if err := s.update(ctx, tx, actor, exam, `draft = NULL`); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "EXAM_DRAFT_DISCARDED", id, version+1, nil)
	})
}
