package publicsite

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// LectureRow is a standalone item in a list.
type LectureRow struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	RecordedAt  string `json:"recorded_at"`
	DurationSec *int   `json:"duration_sec"`
	HasVideo    bool   `json:"has_video"`
	HasAudio    bool   `json:"has_audio"`
	Type        Term   `json:"type"`
	Category    Term   `json:"category"`
}

// LecturesQuery chooses the rows of one page. An unknown type or علم matches none.
type LecturesQuery struct {
	Type, Category string
	Page           int
}

// Lectures is one page of standalone items, with the filters worth offering:
// the types and the علوم that have a public one, whatever is chosen now.
type Lectures struct {
	List[LectureRow]
	Types      []Term `json:"types"`
	Categories []Term `json:"categories"`
}

// Lecture is one standalone item.
type Lecture struct {
	Item
	Slug     string `json:"slug"`
	Type     Term   `json:"type"`
	Category Term   `json:"category"`
}

// lectureTables is every public standalone item.
const lectureTables = `
	  FROM public_items i
	  JOIN item_types t ON t.id = i.item_type_id
	  JOIN categories c ON c.id = i.category_id
	 WHERE i.series_id IS NULL`

func scanLecture(row pgx.CollectableRow) (LectureRow, error) {
	var lecture LectureRow
	err := row.Scan(&lecture.ID, &lecture.Slug, &lecture.Title, &lecture.RecordedAt, &lecture.DurationSec, &lecture.HasVideo, &lecture.HasAudio,
		&lecture.Type.Name, &lecture.Type.Slug, &lecture.Category.Name, &lecture.Category.Slug)
	return lecture, err
}

// ListLectures is one page of the standalone items, by the day they were given.
func (s *Store) ListLectures(ctx context.Context, query LecturesQuery) (Lectures, error) {
	const chosen = lectureTables + ` AND ($1 = '' OR t.slug = $1) AND ($2 = '' OR c.slug = $2)`
	lectures := Lectures{List: List[LectureRow]{Page: query.Page, PageSize: PageSize}}
	itemType, category := address(query.Type), address(query.Category)
	err := s.db.QueryRow(ctx, `SELECT count(*)::int`+chosen, itemType, category).Scan(&lectures.Total)
	if err := one(err, "the number of lectures"); err != nil {
		return lectures, err
	}
	offset, err := offsetOf(query.Page, lectures.Total)
	if err != nil {
		return lectures, err
	}
	lectures.Data, err = collect(ctx, s.db, "the lectures", scanLecture,
		`SELECT i.id::text, i.slug, `+mediaColumns+`, t.name, t.slug, c.name, c.slug`+chosen+`
		  ORDER BY `+newestRecording+` LIMIT $3 OFFSET $4`, itemType, category, PageSize, offset)
	if err != nil {
		return lectures, err
	}
	if lectures.Types, err = collect(ctx, s.db, "the types", pgx.RowToStructByPos[Term],
		`SELECT t.name, t.slug`+lectureTables+` GROUP BY t.id ORDER BY t.sort_order, t.name, t.id`); err != nil {
		return lectures, err
	}
	lectures.Categories, err = collect(ctx, s.db, "the categories of lectures", pgx.RowToStructByPos[Term],
		`SELECT c.name, c.slug`+lectureTables+` GROUP BY c.id ORDER BY c.sort_order, c.name, c.id`)
	return lectures, err
}

// Lecture is one public standalone item with its files.
func (s *Store) Lecture(ctx context.Context, slug string) (Lecture, error) {
	var lecture Lecture
	err := s.db.QueryRow(ctx, `SELECT i.slug, t.name, t.slug, c.name, c.slug`+lectureTables+` AND i.slug = $1`, address(slug)).
		Scan(&lecture.Slug, &lecture.Type.Name, &lecture.Type.Slug, &lecture.Category.Name, &lecture.Category.Slug)
	if err := one(err, "a lecture"); err != nil {
		return lecture, err
	}
	lecture.Item, err = s.item(ctx, `i.series_id IS NULL AND i.slug = $1`, address(slug))
	return lecture, err
}
