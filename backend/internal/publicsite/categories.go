package publicsite

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
)

// CategoryCount is a علم with how much of it a visitor can open.
type CategoryCount struct {
	Term
	SeriesCount int `json:"series_count"`
	ItemCount   int `json:"item_count"`
}

// Category is one علم with the first page of its series and of its standalone items.
type Category struct {
	CategoryCount
	Series   []SeriesCard `json:"series"`
	Lectures []LectureRow `json:"lectures"`
}

// Category finds a علم by its address name. One without public content is not
// found: that it was prepared is not public either.
func (s *Store) Category(ctx context.Context, slug string) (Category, error) {
	var category Category
	categories, err := s.Categories(ctx)
	if err != nil {
		return category, err
	}
	at := slices.IndexFunc(categories, func(c CategoryCount) bool { return c.Slug == address(slug) })
	if at < 0 {
		return category, ErrNotFound
	}
	category.CategoryCount = categories[at]
	series, err := s.ListSeries(ctx, SeriesQuery{Category: slug, Page: 1})
	if err != nil {
		return category, err
	}
	lectures, err := s.ListLectures(ctx, LecturesQuery{Category: slug, Page: 1})
	category.Series, category.Lectures = series.Data, lectures.Data
	return category, err
}

// Categories lists the علوم that have public content, in the admins' order. A
// name an admin has only prepared is not public yet, so it is not here.
func (s *Store) Categories(ctx context.Context) ([]CategoryCount, error) {
	return collect(ctx, s.db, "the categories", func(row pgx.CollectableRow) (CategoryCount, error) {
		var category CategoryCount
		err := row.Scan(&category.Name, &category.Slug, &category.SeriesCount, &category.ItemCount)
		return category, err
	}, `
		SELECT c.name, c.slug, l.listed, l.standalone
		  FROM categories c
		 CROSS JOIN LATERAL (
		       SELECT (SELECT count(*) FROM public_series s
		                WHERE s.category_id = c.id AND EXISTS (SELECT 1 FROM public_items i WHERE i.series_id = s.id))::int AS listed,
		              (SELECT count(*) FROM public_items i WHERE i.series_id IS NULL AND i.category_id = c.id)::int AS standalone) l
		 WHERE l.listed + l.standalone > 0
		 ORDER BY c.sort_order, c.name, c.id`)
}
