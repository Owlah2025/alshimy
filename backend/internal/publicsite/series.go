package publicsite

import (
	"context"

	"github.com/jackc/pgx/v5"
)

const (
	sortByTitle  = "title"
	newestFirst  = "newest"
	dateAsText   = `'YYYY-MM-DD'`
	youtubeVideo = "youtube"
	ownVideo     = "r2"
)

// SeriesQuery chooses the cards of one page. An unknown علم or status matches no
// card; an unknown sort is the default, by latest update.
type SeriesQuery struct {
	Category, Status, Sort string
	Page                   int
}

// LessonsQuery chooses one page of a series' lessons, by number unless Order is
// "newest". Around, when set, asks for the page that holds that lesson.
type LessonsQuery struct {
	Order  string
	Page   int
	Around *int
}

// cardTables is every public series with the numbers a visitor may know about
// it. The numbers come from its public lessons alone, and the hours are null
// while one of them has no duration (Q13).
const cardTables = `
	  FROM public_series s
	  JOIN categories c ON c.id = s.category_id
	 CROSS JOIN LATERAL (
	       SELECT count(*)::int AS lesson_count,
	              CASE WHEN count(*) > 0 AND count(*) = count(i.duration_sec) THEN sum(i.duration_sec)::bigint END AS total_duration_sec,
	              max(i.recorded_at) AS last_lesson_on,
	              min(i.number) AS first_number
	         FROM public_items i WHERE i.series_id = s.id) l`

const cardColumns = `s.id::text, s.title, s.slug, c.name, c.slug, s.status, s.award_type,
	       l.lesson_count, l.total_duration_sec, to_char(l.last_lesson_on, ` + dateAsText + `)`

// latestUpdate is the default order of series: the newest lesson first.
const latestUpdate = `l.last_lesson_on DESC, s.published_at DESC, s.id`

func (c *SeriesCard) fields() []any {
	return []any{
		&c.ID, &c.Title, &c.Slug, &c.Category.Name, &c.Category.Slug, &c.Status, &c.AwardType,
		&c.LessonCount, &c.TotalDurationSec, &c.LastLessonOn,
	}
}

func scanCard(row pgx.CollectableRow) (SeriesCard, error) {
	var card SeriesCard
	err := row.Scan(card.fields()...)
	return card, err
}

// rowColumns is a lesson in a list.
const rowColumns = `i.id::text, i.number, ` + mediaColumns

// mediaColumns is what every recording says in a list. A file counts once it is
// published, and a video only from a source this version can play. A lesson
// without a sound file has the sound of our film, if the film has any.
const mediaColumns = `i.title, to_char(i.recorded_at, ` + dateAsText + `), i.duration_sec,
	       i.video_source IN ('` + youtubeVideo + `', '` + ownVideo + `'),
	       EXISTS (SELECT 1 FROM media_asset_versions v WHERE v.id = i.audio_asset_id AND v.public_key IS NOT NULL
	                                                      OR v.id = i.video_asset_id AND v.sound_key IS NOT NULL)`

// soundTables and soundColumns are the sound of a recording: its own file first,
// else the sound of our film (BR-C7), and whether it is the second.
const (
	soundTables = `
		  LEFT JOIN media_asset_versions audio ON audio.id = i.audio_asset_id AND audio.public_key IS NOT NULL
		  LEFT JOIN media_asset_versions film ON film.id = i.video_asset_id AND film.public_key IS NOT NULL`
	soundColumns = `COALESCE(audio.public_key, film.sound_key),
		       CASE WHEN audio.id IS NOT NULL THEN audio.content_type WHEN film.sound_key IS NOT NULL THEN 'audio/mpeg' END,
		       CASE WHEN audio.id IS NOT NULL THEN audio.size_bytes ELSE film.sound_size_bytes END,
		       audio.id IS NULL AND film.sound_key IS NOT NULL`
)

func scanRow(row pgx.CollectableRow) (LessonRow, error) {
	var lesson LessonRow
	err := row.Scan(&lesson.ID, &lesson.Number, &lesson.Title, &lesson.RecordedAt, &lesson.DurationSec, &lesson.HasVideo, &lesson.HasAudio)
	return lesson, err
}

// ListSeries is one page of the listed series: the public ones that have a
// public lesson.
func (s *Store) ListSeries(ctx context.Context, query SeriesQuery) (List[SeriesCard], error) {
	const listed = cardTables + `
	 WHERE l.lesson_count > 0
	   AND ($1 = '' OR c.slug = $1)
	   AND ($2 = '' OR s.status = $2)`
	list := List[SeriesCard]{Page: query.Page, PageSize: PageSize}
	category := address(query.Category)
	err := s.db.QueryRow(ctx, `SELECT count(*)::int`+listed, category, query.Status).Scan(&list.Total)
	if err := one(err, "the number of cards"); err != nil {
		return list, err
	}
	offset, err := offsetOf(query.Page, list.Total)
	if err != nil {
		return list, err
	}
	order := latestUpdate
	if query.Sort == sortByTitle {
		// The normalized title under "C" is in alphabetical order, whatever the
		// locale of the database.
		order = `s.search_title COLLATE "C", s.id`
	}
	list.Data, err = collect(ctx, s.db, "the cards", scanCard,
		`SELECT `+cardColumns+listed+` ORDER BY `+order+` LIMIT $3 OFFSET $4`, category, query.Status, PageSize, offset)
	return list, err
}

func (s *Store) card(ctx context.Context, slug string) (SeriesCard, error) {
	var card SeriesCard
	err := s.db.QueryRow(ctx, `SELECT `+cardColumns+cardTables+` WHERE s.slug = $1`, address(slug)).Scan(card.fields()...)
	return card, one(err, "a card")
}

// Series is the top of a series page. It opens for any public series, also one
// without a public lesson, which no list shows.
func (s *Store) Series(ctx context.Context, slug string) (SeriesHeader, error) {
	var header SeriesHeader
	var matn, cover storedFile
	err := s.db.QueryRow(ctx, `
		SELECT `+cardColumns+`, s.description, l.first_number,
		       matn.public_key, matn.content_type, matn.size_bytes,
		       cover.public_key, cover.content_type, cover.size_bytes`+cardTables+`
		  LEFT JOIN media_asset_versions matn ON matn.id = s.matn_asset_id
		  LEFT JOIN media_asset_versions cover ON cover.id = s.cover_asset_id
		 WHERE s.slug = $1`, address(slug),
	).Scan(append(header.fields(), &header.Description, &header.FirstNumber,
		&matn.key, &matn.contentType, &matn.size, &cover.key, &cover.contentType, &cover.size)...)
	if err := one(err, "a header"); err != nil {
		return header, err
	}
	header.Matn, header.ShareImageURL = s.file(matn), s.shareImage(cover)
	header.Exam, err = s.examOf(ctx, slug)
	return header, err
}

// Lessons is one page of a series' public lessons.
func (s *Store) Lessons(ctx context.Context, slug string, query LessonsQuery) (List[LessonRow], error) {
	card, err := s.card(ctx, slug)
	list := List[LessonRow]{Total: card.LessonCount, Page: query.Page, PageSize: PageSize}
	if err != nil {
		return list, err
	}
	order, before := `i.number`, `<`
	if query.Order == newestFirst {
		order, before = `i.number DESC`, `>`
	}
	if query.Around != nil {
		err := s.db.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM public_items e WHERE e.series_id = i.series_id AND e.number `+before+` i.number)::int / $3 + 1
			  FROM public_items i WHERE i.series_id = $1::uuid AND i.number = $2`, card.ID, *query.Around, PageSize).Scan(&list.Page)
		if err := one(err, "the page of a lesson"); err != nil {
			return list, err
		}
	}
	offset, err := offsetOf(list.Page, list.Total)
	if err != nil {
		return list, err
	}
	list.Data, err = collect(ctx, s.db, "the lessons", scanRow,
		`SELECT `+rowColumns+` FROM public_items i WHERE i.series_id = $1::uuid ORDER BY `+order+` LIMIT $2 OFFSET $3`,
		card.ID, PageSize, offset)
	return list, err
}

// Index is the id and number of every public lesson of a series, for the
// listening marks, which the visitor's device counts by itself (research R8).
func (s *Store) Index(ctx context.Context, slug string) ([]LessonNumber, error) {
	card, err := s.card(ctx, slug)
	if err != nil {
		return nil, err
	}
	return collect(ctx, s.db, "the lesson numbers", func(row pgx.CollectableRow) (LessonNumber, error) {
		var lesson LessonNumber
		err := row.Scan(&lesson.ID, &lesson.Number)
		return lesson, err
	}, `SELECT i.id::text, i.number FROM public_items i WHERE i.series_id = $1::uuid ORDER BY i.number`, card.ID)
}

// Lesson is one public lesson with its files and the public lessons beside it.
func (s *Store) Lesson(ctx context.Context, slug string, number int) (Lesson, error) {
	card, err := s.card(ctx, slug)
	if err != nil {
		return Lesson{}, err
	}
	lesson := Lesson{Series: card, Number: number}
	var cover storedFile
	lesson.Item, err = s.item(ctx, `i.series_id = $1::uuid AND i.number = $2`, card.ID, number)
	if err != nil {
		return Lesson{}, err
	}
	err = s.db.QueryRow(ctx, `
		SELECT cover.public_key, cover.content_type, cover.size_bytes
		  FROM public_series s LEFT JOIN media_asset_versions cover ON cover.id = s.cover_asset_id
		 WHERE s.id = $1::uuid`, card.ID).Scan(&cover.key, &cover.contentType, &cover.size)
	if err := one(err, "a cover"); err != nil {
		return Lesson{}, err
	}
	lesson.ShareImageURL = s.shareImage(cover)
	if lesson.Previous, err = s.neighbour(ctx, card.ID, `i.number < $2 ORDER BY i.number DESC`, number); err != nil {
		return Lesson{}, err
	}
	if lesson.Next, err = s.neighbour(ctx, card.ID, `i.number > $2 ORDER BY i.number`, number); err != nil {
		return Lesson{}, err
	}
	lesson.Exam, err = s.examOf(ctx, slug)
	return lesson, err
}

// neighbour is the nearest public lesson on one side, or nil at the end.
func (s *Store) neighbour(ctx context.Context, seriesID, side string, number int) (*LessonRow, error) {
	found, err := collect(ctx, s.db, "a neighbouring lesson", scanRow,
		`SELECT `+rowColumns+` FROM public_items i WHERE i.series_id = $1::uuid AND `+side+` LIMIT 1`, seriesID, number)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}
