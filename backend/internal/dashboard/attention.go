// Package dashboard reads what an admin has to know at a glance (spec 006, US9). It
// owns no question, no lesson and no file, and changes none.
package dashboard

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// films are the films on their way into lessons, as the content admin lists them.
type films interface {
	VideoUploads(ctx context.Context) ([]content.LessonVideoUpload, error)
}

type Service struct {
	db    *pgxpool.Pool
	films films
}

func NewService(db *pgxpool.Pool, films films) (*Service, error) {
	if db == nil || films == nil {
		return nil, errors.New("the dashboard needs the database and the films")
	}
	return &Service{db: db, films: films}, nil
}

// Attention are the numbers of what waits for an admin (PRD §5.1).
type Attention struct {
	// Questions that nobody has begun to answer.
	Questions int `json:"questions"`
	// ToPublish are answers for everybody that are not on the site.
	ToPublish int `json:"to_publish"`
	// FailedDeliveries are answers whose last sending did not arrive for certain.
	FailedDeliveries int `json:"failed_deliveries"`
	// Lessons that need a look: marked ones, series whose missing lessons wait for
	// a word, and films that could not be prepared.
	Lessons int `json:"lessons"`
}

func (s *Service) Attention(ctx context.Context) (Attention, error) {
	var waiting Attention
	if err := s.db.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM questions WHERE status = 'received'),
		       (SELECT count(*) FROM questions q JOIN answers a ON a.question_id = q.id
		         WHERE q.status = 'answered' AND a.visibility = 'publishable' AND q.published_at IS NULL),
		       (SELECT count(*) FROM (
		            SELECT DISTINCT ON (d.question_id) d.status FROM answer_deliveries d
		             WHERE d.status <> 'cancelled' ORDER BY d.question_id, d.created_at DESC, d.id DESC) last
		         WHERE last.status = 'failed'),
		       (SELECT count(*) FROM items WHERE review_reason IS NOT NULL AND deleted_at IS NULL)
		     + (SELECT count(*) FROM series WHERE missing_held_at IS NOT NULL AND deleted_at IS NULL)`).Scan(
		&waiting.Questions, &waiting.ToPublish, &waiting.FailedDeliveries, &waiting.Lessons); err != nil {
		return Attention{}, fmt.Errorf("counting what waits for an admin: %w", err)
	}
	uploads, err := s.films.VideoUploads(ctx)
	if err != nil {
		return Attention{}, fmt.Errorf("looking for films that failed: %w", err)
	}
	for _, upload := range uploads {
		if upload.Upload.Status == media.FilmFailed {
			waiting.Lessons++
		}
	}
	return waiting, nil
}
