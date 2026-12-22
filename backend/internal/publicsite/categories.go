package publicsite

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// CategoryCount is a علم with how much of it a visitor can open.
type CategoryCount struct {
	Term
	SeriesCount int `json:"series_count"`
	ItemCount   int `json:"item_count"`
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
