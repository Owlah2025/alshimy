package dashboard

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Week is the last seven days in Cairo, today included.
type Week struct {
	Plays int `json:"plays"`
	// PlaysBefore are the seven days before. It is null until plays were counted for
	// fourteen days, so that no week is compared with a part of one.
	PlaysBefore       *int `json:"plays_before"`
	QuestionsAnswered int  `json:"questions_answered"`
	QuestionsReceived int  `json:"questions_received"`
	// Accounts are new students, those of them who left again not counted.
	Accounts       int `json:"accounts"`
	AccountsBefore int `json:"accounts_before"`
	// ExamsSubmitted are attempts that were handed in, and ExamsPassed those of them
	// that are passed by now.
	ExamsSubmitted int `json:"exams_submitted"`
	ExamsPassed    int `json:"exams_passed"`
}

func (s *Service) week(ctx context.Context, now time.Time) (Week, error) {
	var week Week
	today := now.In(s.cairo)
	began := time.Date(today.Year(), today.Month(), today.Day()-6, 0, 0, 0, 0, s.cairo)
	before := time.Date(today.Year(), today.Month(), today.Day()-13, 0, 0, 0, 0, s.cairo)
	if err := s.from.DB.QueryRow(ctx, `
		SELECT COALESCE(sum(plays) FILTER (WHERE day > $1::date - 7), 0),
		       CASE WHEN (SELECT min(day) FROM play_counts) <= $1::date - 13
		            THEN COALESCE(sum(plays) FILTER (WHERE day <= $1::date - 7), 0) END,
		       (SELECT count(*) FROM answers WHERE sent_at >= $2),
		       (SELECT count(*) FROM questions WHERE created_at >= $2),
		       (SELECT count(*) FROM accounts WHERE role = 'STUDENT' AND status <> 'DELETED' AND created_at >= $2),
		       (SELECT count(*) FROM accounts WHERE role = 'STUDENT' AND status <> 'DELETED' AND created_at >= $3 AND created_at < $2),
		       (SELECT count(*) FROM exam_attempts WHERE submitted_at >= $2),
		       (SELECT count(*) FROM exam_attempts WHERE submitted_at >= $2 AND passed)
		  FROM play_counts WHERE day BETWEEN $1::date - 13 AND $1::date`, today.Format(time.DateOnly), began, before).Scan(
		&week.Plays, &week.PlaysBefore, &week.QuestionsAnswered, &week.QuestionsReceived,
		&week.Accounts, &week.AccountsBefore, &week.ExamsSubmitted, &week.ExamsPassed); err != nil {
		return Week{}, fmt.Errorf("counting the last seven days: %w", err)
	}
	return week, nil
}

// CountPlay counts that a lesson began to play today, in Cairo, and nothing about
// who listens (BR-D3). A lesson that visitors do not see is not counted, and nobody
// is told.
func (s *Service) CountPlay(ctx context.Context, itemID string) error {
	id, err := uuid.Parse(itemID)
	if err != nil {
		return nil
	}
	if _, err := s.from.DB.Exec(ctx, `
		INSERT INTO play_counts AS c (day, item_id, plays) SELECT $1::date, i.id, 1 FROM public_items i WHERE i.id = $2
		ON CONFLICT (day, item_id) DO UPDATE SET plays = c.plays + 1`, s.now().In(s.cairo).Format(time.DateOnly), id); err != nil {
		return fmt.Errorf("counting a play: %w", err)
	}
	return nil
}
