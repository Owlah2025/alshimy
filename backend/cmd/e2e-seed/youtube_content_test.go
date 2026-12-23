package main

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// The data set `youtube` (spec 004): seedContent, and a series that was
// imported from the fake's main playlist. The pictures are taken at 07:00 UTC
// on 2026-12-18. Nothing here is ever due, so the worker of the run neither
// syncs nor checks it.
const importedSeriesID = "5e000000-0000-0000-0000-000000000002"

func seedYouTube(ctx context.Context, tx pgx.Tx) error {
	for _, step := range []struct{ what, sql string }{
		{"series", `
			INSERT INTO series (id, title, slug, category_id, status, state, published_at, updated_at, youtube_playlist_id,
			                    sync_enabled, last_synced_at, sync_next_at)
			SELECT $1::uuid, 'سلسلة تجريبية من يوتيوب', 'سلسلة-تجريبية-من-يوتيوب', id, 'ongoing', 'published', '2026-09-03T18:00:00Z',
			       '2026-09-03T18:00:00Z', 'PLtestmain0001', true, '2026-12-18T06:48:00Z', '2100-01-01'
			  FROM categories WHERE name = 'فقه'`},
		{"lessons", `
			INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, state, published_at, locally_edited)
			SELECT $1::uuid, n, 'درس تجريبي ' || n, date '2026-01-01' + n, 'youtube', 'testvid000' || n, 'published', '2026-09-03T18:00:00Z', false
			  FROM generate_series(1, 6) AS n`},
		{"playlist", `
			INSERT INTO series_videos (series_id, youtube_video_id, handled, left_out, title, "position")
			SELECT $1::uuid, 'testvid000' || n, n <= 6, CASE n WHEN 7 THEN 'private' WHEN 8 THEN 'not_embeddable' END,
			       CASE n WHEN 8 THEN 'درس تجريبي 8' END, n - 1
			  FROM generate_series(1, 8) AS n`},
		{"videos", `
			INSERT INTO youtube_videos (youtube_video_id, duration_sec, embeddable, checked_at, check_next_at)
			SELECT youtube_video_id, 1800 + 60 * number, true, '2026-12-18T06:48:00Z', '2100-01-01' FROM items WHERE series_id = $1::uuid`},
	} {
		if _, err := tx.Exec(ctx, step.sql, importedSeriesID); err != nil {
			return fmt.Errorf("youtube %s: %w", step.what, err)
		}
	}
	return nil
}
