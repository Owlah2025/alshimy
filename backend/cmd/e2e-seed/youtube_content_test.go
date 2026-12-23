package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"github.com/jackc/pgx/v5"
)

// The data set `youtube` (spec 004): seedContent, and a series that was
// imported from the fake's main playlist. The pictures are taken at 07:00 UTC
// on 2026-12-18. Nothing here is ever due, so the worker of the run neither
// syncs nor checks it. Three of its lessons wait for an admin: one of a video
// that is gone, one of a video that is back, one that may not be embedded. It has
// four announcements, of which the front page shows one.
const importedSeriesID = "5e000000-0000-0000-0000-000000000002"

// A series made by hand whose videos are missing, three of four, so the site
// asks before it hides anything.
const heldSeriesID = "5e000000-0000-0000-0000-000000000003"

func seedYouTube(ctx context.Context, tx pgx.Tx) error {
	for _, step := range []struct{ what, id, sql string }{
		{"series", importedSeriesID, `
			INSERT INTO series (id, title, slug, category_id, status, state, published_at, updated_at, youtube_playlist_id,
			                    sync_enabled, last_synced_at, sync_next_at)
			SELECT $1::uuid, 'سلسلة تجريبية من يوتيوب', 'سلسلة-تجريبية-من-يوتيوب', id, 'ongoing', 'published', '2026-09-03T18:00:00Z',
			       '2026-09-03T18:00:00Z', 'PLtestmain0001', true, '2026-12-18T06:48:00Z', '2100-01-01'
			  FROM categories WHERE name = 'فقه'`},
		{"lessons", importedSeriesID, `
			INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, state, published_at, locally_edited)
			SELECT $1::uuid, n, 'درس تجريبي ' || n, date '2026-01-01' + n, 'youtube', 'testvid000' || n, 'published', '2026-09-03T18:00:00Z', false
			  FROM generate_series(1, 6) AS n`},
		{"playlist", importedSeriesID, `
			INSERT INTO series_videos (series_id, youtube_video_id, handled, left_out, title, "position")
			SELECT $1::uuid, 'testvid000' || n, n <= 6, CASE n WHEN 7 THEN 'private' WHEN 8 THEN 'not_embeddable' END,
			       CASE n WHEN 8 THEN 'درس تجريبي 8' END, n - 1
			  FROM generate_series(1, 8) AS n`},
		{"videos", importedSeriesID, `
			INSERT INTO youtube_videos (youtube_video_id, duration_sec, embeddable, checked_at, check_next_at)
			SELECT youtube_video_id, 1800 + 60 * number, true, '2026-12-18T06:48:00Z', '2100-01-01' FROM items WHERE series_id = $1::uuid`},
		{"a video that is gone", importedSeriesID, `
			WITH row AS (UPDATE series_videos SET missing_since = '2026-12-18T05:00:00Z', gone = true
			              WHERE series_id = $1::uuid AND youtube_video_id = 'testvid0003')
			UPDATE items SET state = 'hidden', hidden_reason = 'removed_from_youtube', review_reason = 'video_gone', video_gone = true
			 WHERE series_id = $1::uuid AND number = 3`},
		{"a video that is back", importedSeriesID, `
			UPDATE items SET state = 'hidden', hidden_reason = 'removed_from_youtube', review_reason = 'video_back'
			 WHERE series_id = $1::uuid AND number = 4`},
		{"a video that may not be embedded", importedSeriesID, `
			WITH row AS (UPDATE youtube_videos SET embeddable = false WHERE youtube_video_id = 'testvid0005')
			UPDATE items SET review_reason = 'not_embeddable' WHERE series_id = $1::uuid AND number = 5`},
		{"held series", heldSeriesID, `
			INSERT INTO series (id, title, slug, category_id, status, state, published_at, updated_at, missing_held_at)
			SELECT $1::uuid, 'سلسلة تجريبية فيديوهاتها ناقصة', 'سلسلة-تجريبية-فيديوهاتها-ناقصة', id, 'completed', 'published',
			       '2026-09-02T18:00:00Z', '2026-09-02T18:00:00Z', '2026-12-18T05:00:00Z'
			  FROM categories WHERE name = 'فقه'`},
		{"lessons of the held series", heldSeriesID, `
			INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, state, published_at, locally_edited)
			SELECT $1::uuid, n, 'درس تجريبي ناقص ' || n, date '2025-01-01' + n, 'youtube', 'testmiss00' || n, 'published', '2026-09-02T18:00:00Z', true
			  FROM generate_series(1, 4) AS n`},
		{"videos of the held series", heldSeriesID, `
			INSERT INTO youtube_videos (youtube_video_id, missing_since, gone, checked_at, check_next_at)
			SELECT youtube_video_id, CASE WHEN number < 4 THEN timestamptz '2026-12-18T04:00:00Z' END, number < 4, '2026-12-18T05:00:00Z', '2100-01-01'
			  FROM items WHERE series_id = $1::uuid`},
	} {
		if _, err := tx.Exec(ctx, step.sql, step.id); err != nil {
			return fmt.Errorf("youtube %s: %w", step.what, err)
		}
	}
	if err := seedPromos(ctx, tx); err != nil {
		return fmt.Errorf("announcements: %w", err)
	}
	return nil
}

// seedPromos writes one announcement of each kind. The API compares their days
// with the real clock, so the ones of now and of later are far from their ends.
func seedPromos(ctx context.Context, tx pgx.Tx) error {
	store, err := testObjectStore(ctx)
	if err != nil {
		return err
	}
	s := &publicSeeder{ctx: ctx, tx: tx, store: store}
	picture, err := testPicture()
	if err != nil {
		return err
	}
	version, err := s.file("9c0000", "IMAGE", "announcement.png", picture, nil)
	if err != nil {
		return err
	}
	if err := s.exec(`UPDATE media_assets SET owner_kind = 'promo_image', owner_id = $2::uuid
		WHERE id = (SELECT logical_asset_id FROM media_asset_versions WHERE id = $1::uuid)`, version, seededPromoID); err != nil {
		return err
	}
	return s.exec(`
		INSERT INTO promos (id, title, subtitle, image_asset_id, link, button_label, starts_on, ends_on, created_by, updated_by)
		SELECT p.id::uuid, p.title, p.subtitle, p.image::uuid, '/series', p.button, p.starts_on::date, p.ends_on::date, $3::uuid, $3::uuid
		  FROM (VALUES
			($1, 'إعلان تجريبي عن درس جديد', 'سطر تجريبي تحت العنوان، بيقول للزائر إيه الجديد وإمتى.', $2, 'شوف السلسلة', '2026-12-01', '2099-12-31'),
			('9c000000-0000-0000-0000-000000000002', 'إعلان تجريبي أقدم', '', NULL, '', '2026-11-15', '2099-12-31'),
			('9c000000-0000-0000-0000-000000000003', 'إعلان تجريبي جاي', '', NULL, '', '2099-01-01', '2099-01-31'),
			('9c000000-0000-0000-0000-000000000004', 'إعلان تجريبي خلص', '', NULL, '', '2026-10-01', '2026-10-31')
		  ) AS p (id, title, subtitle, image, button, starts_on, ends_on)`, seededPromoID, version, seededAdminID)
}

const seededPromoID = "9c000000-0000-0000-0000-000000000001"

// testPicture is a plain test card, 640 by 480: whoever sees it cut to 16:9
// misses its upper and lower edge.
func testPicture() ([]byte, error) {
	card := image.NewPaletted(image.Rect(0, 0, 640, 480), color.Palette{
		color.RGBA{0x2A, 0x3E, 0x5C, 0xFF}, color.RGBA{0xB8, 0x93, 0x5A, 0xFF}, color.RGBA{0xF6, 0xF4, 0xEF, 0xFF},
	})
	for y := range 480 {
		for x := range 640 {
			switch {
			case y < 60 || y >= 420:
				card.SetColorIndex(x, y, 1)
			case (x-320)*(x-320)+(y-240)*(y-240) < 120*120:
				card.SetColorIndex(x, y, 2)
			}
		}
	}
	var file bytes.Buffer
	err := png.Encode(&file, card)
	return file.Bytes(), err
}
