// Package listening keeps how far a student has listened (spec 007, US4). It
// knows an account only by its id, and a lesson only through the views that hold
// the one definition of "public".
package listening

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store reads and writes the listening of one account. The account comes from the
// session and never from a request.
type Store struct {
	db        *pgxpool.Pool
	publicURL func(key string) string
	now       func() time.Time
}

func NewStore(db *pgxpool.Pool, publicURL func(key string) string) (*Store, error) {
	if db == nil || publicURL == nil {
		return nil, errors.New("the listening needs a database and the address of public files")
	}
	return &Store{db: db, publicURL: publicURL, now: time.Now}, nil
}

const (
	// begunAfterSec: whoever only opened a lesson has not begun its series.
	begunAfterSec = 10
	mostSeries    = 50
)

// SeriesProgress is one series that a student began.
type SeriesProgress struct {
	Title string `json:"title"`
	Slug  string `json:"slug"`
	// Image is the cover, when the series has one.
	Image *string `json:"image"`
	// Heard of Lessons: public lessons with the mark «مسموع», and all public ones.
	Heard   int `json:"heard"`
	Lessons int `json:"lessons"`
	// At is the last time that something was heard or marked here. Null: from
	// before the time was kept.
	At *time.Time `json:"at"`
}

// Series lists the public series that the student began, by a mark or by ten
// seconds of a lesson's sound or film, the newest first (FR-009).
func (s *Store) Series(ctx context.Context, accountID string) ([]SeriesProgress, error) {
	rows, err := s.db.Query(ctx, `
		SELECT s.title, s.slug, cover.public_key, p.heard, l.lessons, p.at
		  FROM (SELECT i.series_id,
		               count(*) FILTER (WHERE p.heard)::int AS heard,
		               max(GREATEST(p.position_at, p.film_position_at, p.heard_at)) AS at
		          FROM listening_progress p
		          JOIN public_items i ON i.id = p.item_id
		         WHERE p.account_id = $1::uuid AND i.series_id IS NOT NULL
		         GROUP BY i.series_id
		        HAVING bool_or(p.heard OR p.position_sec >= $2 OR p.film_position_sec >= $2)) p
		  JOIN public_series s ON s.id = p.series_id
		 CROSS JOIN LATERAL (SELECT count(*)::int AS lessons FROM public_items i WHERE i.series_id = s.id) l
		  LEFT JOIN media_asset_versions cover ON cover.id = s.cover_asset_id
		 ORDER BY p.at DESC NULLS LAST, s.id
		 LIMIT $3`, accountID, begunAfterSec, mostSeries)
	if err != nil {
		return nil, fmt.Errorf("reading the begun series: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SeriesProgress, error) {
		var series SeriesProgress
		var cover *string
		err := row.Scan(&series.Title, &series.Slug, &cover, &series.Heard, &series.Lessons, &series.At)
		if cover != nil {
			address := s.publicURL(*cover)
			series.Image = &address
		}
		return series, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading the begun series: %w", err)
	}
	if list == nil {
		list = []SeriesProgress{}
	}
	return list, nil
}
