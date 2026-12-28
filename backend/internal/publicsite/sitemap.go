package publicsite

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// SitemapPage is a page for search engines and the last change of what it shows.
// Exactly one of the four kinds of address is set.
type SitemapPage struct {
	// Page is a lesson, a standalone item, or a series when it has no number.
	Page Page
	// Category is the address name of a علم.
	Category *string
	// Exam is the address name of the series of an open exam.
	Exam      *string
	UpdatedAt time.Time
}

// Sitemap is every page of public content: the series, lectures and علوم that
// the lists show, every lesson and every open exam.
func (s *Store) Sitemap(ctx context.Context) ([]SitemapPage, error) {
	return collect(ctx, s.db, "the site map", func(row pgx.CollectableRow) (SitemapPage, error) {
		var page SitemapPage
		err := row.Scan(&page.Category, &page.Exam, &page.Page.SeriesSlug, &page.Page.Number, &page.Page.Slug, &page.UpdatedAt)
		return page, err
	}, `
		WITH lesson AS (
		       SELECT s.slug AS series_slug, s.category_id, i.number, GREATEST(s.updated_at, i.updated_at) AS updated_at
		         FROM public_items i JOIN public_series s ON s.id = i.series_id),
		     single AS (
		       SELECT slug, category_id, updated_at FROM public_items WHERE series_id IS NULL)
		SELECT category, exam, series_slug, number, slug, updated_at FROM (
		       SELECT 1 AS kind, c.slug AS category, NULL AS exam, NULL AS series_slug, NULL::int AS number, NULL AS slug, max(p.updated_at) AS updated_at
		         FROM (SELECT category_id, updated_at FROM lesson UNION ALL SELECT category_id, updated_at FROM single) p
		         JOIN categories c ON c.id = p.category_id GROUP BY c.slug
		       UNION ALL
		       SELECT 2, NULL, NULL, series_slug, NULL, NULL, max(updated_at) FROM lesson GROUP BY series_slug
		       UNION ALL
		       SELECT 3, NULL, NULL, series_slug, number, NULL, updated_at FROM lesson
		       UNION ALL
		       SELECT 4, NULL, NULL, NULL, NULL, slug, updated_at FROM single
		       UNION ALL
		       SELECT 5, NULL, s.slug, NULL, NULL, NULL, GREATEST(s.updated_at, e.published_at)
		         FROM public_exams e JOIN public_series s ON s.id = e.series_id WHERE e.open) pages
		 ORDER BY kind, category, exam, series_slug, number, slug`)
}
