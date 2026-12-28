package dashboard

import (
	"context"
	"fmt"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// Attention are the numbers of what waits for an admin (PRD §5.1).
type Attention struct {
	// Questions that nobody has begun to answer.
	Questions int `json:"questions"`
	// ToPublish are answers for everybody that are not on the site.
	ToPublish int `json:"to_publish"`
	// FailedDeliveries are answers whose last sending did not arrive for certain,
	// while the address is there to send them again.
	FailedDeliveries int `json:"failed_deliveries"`
	// Lessons that need a look, for one of the reasons of LessonsWhy.
	Lessons int `json:"lessons"`
	// Grading are attempts whose essays wait for points (spec 007, FR-044).
	Grading int `json:"grading"`
}

// LessonsWhy says why lessons need a look.
type LessonsWhy struct {
	// Marked are lessons of a series with a review_reason, and Lectures those
	// without a series, which stand in another list.
	Marked   int `json:"marked"`
	Lectures int `json:"lectures"`
	// Missing are series whose missing lessons wait for a word.
	Missing int `json:"missing"`
	// Films are films of ours that could not be prepared.
	Films int `json:"films"`
}

// Waiting is Attention with what the board says beside its numbers.
type Waiting struct {
	Attention
	// OldestQuestionAt is of all questions without an answer, also of those that
	// somebody began: the asker's details stay as long as it waits (Q1).
	OldestQuestionAt *time.Time `json:"oldest_question_at"`
	// OldestGradingAt is when the attempt that waits longest was handed in.
	OldestGradingAt *time.Time `json:"oldest_grading_at"`
	LessonsWhy      LessonsWhy `json:"lessons_why"`
	// Guessed are the admins for whose new password somebody used up the tries of a
	// code in the last 24 hours: they have no second factor (research R2).
	Guessed []string `json:"guessed"`
}

func (s *Service) Attention(ctx context.Context) (Attention, error) {
	films, err := s.filmsOnTheirWay(ctx)
	if err != nil {
		return Attention{}, err
	}
	waiting, err := s.waiting(ctx, films)
	return waiting.Attention, err
}

func (s *Service) waiting(ctx context.Context, films filmCounts) (Waiting, error) {
	waiting := Waiting{LessonsWhy: LessonsWhy{Films: films.failed}}
	if err := s.from.DB.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM questions WHERE status = 'received'),
		       (SELECT min(created_at) FROM questions WHERE status IN ('received', 'in_progress')),
		       (SELECT count(*) FROM questions q JOIN answers a ON a.question_id = q.id
		         WHERE q.status = 'answered' AND a.visibility = 'publishable' AND q.published_at IS NULL),
		       (SELECT count(*) FROM (
		            SELECT DISTINCT ON (d.question_id) d.question_id, d.status FROM answer_deliveries d
		             WHERE d.status <> 'cancelled' ORDER BY d.question_id, d.created_at DESC, d.id DESC) last
		          JOIN questions q ON q.id = last.question_id
		         WHERE last.status = 'failed' AND q.personal_deleted_at IS NULL),
		       (SELECT count(series_id) FROM items WHERE review_reason IS NOT NULL AND deleted_at IS NULL),
		       (SELECT count(*) FROM items WHERE review_reason IS NOT NULL AND deleted_at IS NULL AND series_id IS NULL),
		       (SELECT count(*) FROM series WHERE missing_held_at IS NOT NULL AND deleted_at IS NULL),
		       (SELECT count(*) FROM exam_attempts WHERE status = 'pending_grading'),
		       (SELECT min(submitted_at) FROM exam_attempts WHERE status = 'pending_grading'),
		       ARRAY(SELECT a.display_name FROM accounts a WHERE a.role = 'ADMIN' AND EXISTS (
		            SELECT 1 FROM identity_security_events e WHERE e.account_id = a.id
		               AND e.event_type = 'PASSWORD_RESET_CODE_EXHAUSTED' AND e.occurred_at > $1::timestamptz - interval '24 hours')
		          ORDER BY a.display_name, a.id)`, s.now()).Scan(
		&waiting.Questions, &waiting.OldestQuestionAt, &waiting.ToPublish, &waiting.FailedDeliveries,
		&waiting.LessonsWhy.Marked, &waiting.LessonsWhy.Lectures, &waiting.LessonsWhy.Missing, &waiting.Grading, &waiting.OldestGradingAt, &waiting.Guessed); err != nil {
		return Waiting{}, fmt.Errorf("counting what waits for an admin: %w", err)
	}
	why := waiting.LessonsWhy
	waiting.Lessons = why.Marked + why.Lectures + why.Missing + why.Films
	return waiting, nil
}

func (s *Service) filmsOnTheirWay(ctx context.Context) (filmCounts, error) {
	var films filmCounts
	uploads, err := s.from.Films.VideoUploads(ctx)
	if err != nil {
		return films, fmt.Errorf("looking for films on their way: %w", err)
	}
	for _, upload := range uploads {
		switch upload.Upload.Status {
		case media.FilmFailed:
			films.failed++
			if films.firstFailed == nil {
				page := "/admin/items/" + upload.ItemID
				films.firstFailed = &page
			}
		case media.FilmPreparing:
			films.preparing++
		case media.FilmWaiting:
			films.waiting++
		}
	}
	return films, nil
}
