package publicsite

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Exam is what anybody may know about the exam of a series: numbers. No id and
// no text of a question, and not whether there are changes (spec 007, FR-022).
type Exam struct {
	Series ExamSeries `json:"series"`
	// Open is false while the series goes on: then nobody can begin (BR-E2).
	Open        bool `json:"open"`
	Questions   int  `json:"questions"`
	Essays      int  `json:"essays"`
	Points      int  `json:"points"`
	DurationMin int  `json:"duration_min"`
	MaxAttempts int  `json:"max_attempts"`
	PassPct     int  `json:"pass_pct"`
}

// ExamSeries is the series of an exam, on its card and its page.
type ExamSeries struct {
	Title string `json:"title"`
	Slug  string `json:"slug"`
	// Image is the cover, when the series has one that a shared link can show.
	Image *string `json:"image"`
	Award string  `json:"award"`
}

// Exams are the open ones, the newest first.
func (s *Store) Exams(ctx context.Context) ([]Exam, error) {
	return s.exams(ctx, `e.open`)
}

// Exam is the exam of a series, also while the series goes on.
func (s *Store) Exam(ctx context.Context, slug string) (Exam, error) {
	exam, err := s.examOf(ctx, slug)
	if err == nil && exam == nil {
		return Exam{}, ErrNotFound
	}
	if err != nil {
		return Exam{}, err
	}
	return *exam, nil
}

// examOf is the exam of a series, or nil when a visitor may not know of one.
func (s *Store) examOf(ctx context.Context, slug string) (*Exam, error) {
	found, err := s.exams(ctx, `s.slug = $1`, address(slug))
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

func (s *Store) exams(ctx context.Context, where string, args ...any) ([]Exam, error) {
	return collect(ctx, s.db, "a public exam", func(row pgx.CollectableRow) (Exam, error) {
		var exam Exam
		var cover storedFile
		err := row.Scan(&exam.Series.Title, &exam.Series.Slug, &exam.Series.Award, &exam.Open, &exam.Questions, &exam.Essays, &exam.Points,
			&exam.DurationMin, &exam.MaxAttempts, &exam.PassPct, &cover.key, &cover.contentType, &cover.size)
		exam.Series.Image = s.shareImage(cover)
		return exam, err
	}, `
		SELECT s.title, s.slug, s.award_type, e.open, e.question_count, e.essay_count, e.points,
		       e.duration_min, e.max_attempts, e.pass_pct, cover.public_key, cover.content_type, cover.size_bytes
		  FROM public_exams e
		  JOIN public_series s ON s.id = e.series_id
		  LEFT JOIN media_asset_versions cover ON cover.id = s.cover_asset_id
		 WHERE `+where+`
		 ORDER BY e.published_at DESC, s.id`, args...)
}
