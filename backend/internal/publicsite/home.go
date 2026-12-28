package publicsite

import (
	"context"

	"github.com/jackc/pgx/v5"
)

const (
	ongoingOnHome = 4
	latestOnHome  = 5
)

// Home is what the front page shows. An empty part is left out by the page.
type Home struct {
	Hero       *HeroSeries
	Ongoing    []SeriesCard
	Latest     []LatestRow
	Categories []CategoryCount
	Questions  []QuestionLine
}

// HeroSeries is the series the front page opens with.
type HeroSeries struct {
	SeriesCard
	Description string `json:"description"`
	FirstNumber *int   `json:"first_number"`
}

// SeriesName is a series that is only mentioned.
type SeriesName struct {
	Title string `json:"title"`
	Slug  string `json:"slug"`
}

// LatestRow is a lesson, with its number and series, or a standalone item, with
// its own address name, type and علم.
type LatestRow struct {
	Kind        string      `json:"kind"`
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	RecordedAt  string      `json:"recorded_at"`
	DurationSec *int        `json:"duration_sec"`
	HasVideo    bool        `json:"has_video"`
	HasAudio    bool        `json:"has_audio"`
	Series      *SeriesName `json:"series"`
	Number      *int        `json:"number,omitempty"`
	Slug        *string     `json:"slug,omitempty"`
	Type        *Term       `json:"type,omitempty"`
	Category    *Term       `json:"category,omitempty"`
}

// Lessons and standalone items together, as a LatestRow has them.
const (
	latestColumns = rowColumns + `, i.slug, s.title, s.slug, t.name, t.slug, c.name, c.slug`
	latestTables  = `
		  FROM public_items i
		  LEFT JOIN public_series s ON s.id = i.series_id
		  LEFT JOIN item_types t ON t.id = i.item_type_id
		  LEFT JOIN categories c ON c.id = i.category_id`

	// newestRecording is the order of recordings: by the day they were given.
	newestRecording = `i.recorded_at DESC, i.published_at DESC, i.id`
)

// scanLatest reads the latestColumns, and into more what a query adds to them.
func scanLatest(more ...any) func(pgx.CollectableRow) (LatestRow, error) {
	return func(row pgx.CollectableRow) (LatestRow, error) {
		var latest LatestRow
		var series, seriesSlug, itemType, typeSlug, category, categorySlug *string
		err := row.Scan(append([]any{
			&latest.ID, &latest.Number, &latest.Title, &latest.RecordedAt, &latest.DurationSec, &latest.HasVideo, &latest.HasAudio,
			&latest.Slug, &series, &seriesSlug, &itemType, &typeSlug, &category, &categorySlug,
		}, more...)...)
		if err != nil {
			return latest, err
		}
		if series != nil && seriesSlug != nil {
			latest.Kind, latest.Series, latest.Slug = "lesson", &SeriesName{Title: *series, Slug: *seriesSlug}, nil
			return latest, nil
		}
		latest.Kind = "lecture"
		latest.Type, latest.Category = term(itemType, typeSlug), term(category, categorySlug)
		return latest, nil
	}
}

func term(name, slug *string) *Term {
	if name == nil || slug == nil {
		return nil
	}
	return &Term{Name: *name, Slug: *slug}
}

// Hero is the ongoing series with the newest lesson; without an ongoing one, the
// completed series with the newest lesson (BR-L1, state 4; FR-013). It is nil on a
// site without a lesson.
func (s *Store) Hero(ctx context.Context) (*HeroSeries, error) {
	heroes, err := collect(ctx, s.db, "the hero", func(row pgx.CollectableRow) (HeroSeries, error) {
		var hero HeroSeries
		err := row.Scan(append(hero.fields(), &hero.Description, &hero.FirstNumber)...)
		return hero, err
	}, `SELECT `+cardColumns+`, s.description, l.first_number`+cardTables+`
		 WHERE l.lesson_count > 0
		 ORDER BY (s.status = 'ongoing') DESC, `+latestUpdate+` LIMIT 1`)
	if err != nil || len(heroes) == 0 {
		return nil, err
	}
	return &heroes[0], nil
}

// Home reads the front page. Latest mixes lessons and standalone items by the day
// they were given.
func (s *Store) Home(ctx context.Context) (Home, error) {
	var home Home
	var err error
	if home.Hero, err = s.Hero(ctx); err != nil {
		return home, err
	}
	home.Ongoing, err = collect(ctx, s.db, "the ongoing cards", scanCard,
		`SELECT `+cardColumns+cardTables+` WHERE l.lesson_count > 0 AND s.status = 'ongoing' ORDER BY `+latestUpdate+` LIMIT $1`, ongoingOnHome)
	if err != nil {
		return home, err
	}
	home.Latest, err = collect(ctx, s.db, "the latest lessons", scanLatest(),
		`SELECT `+latestColumns+latestTables+` ORDER BY `+newestRecording+` LIMIT $1`, latestOnHome)
	if err != nil {
		return home, err
	}
	if home.Categories, err = s.Categories(ctx); err != nil {
		return home, err
	}
	home.Questions, err = s.questionsForHome(ctx)
	return home, err
}
