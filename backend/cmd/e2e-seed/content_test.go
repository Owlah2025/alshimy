package main

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// The prototype's sample content (design/prototype/AdminContent.dc.html and
// AdminImport.dc.html), in test data only (constitution VI). The admin pages
// are photographed with it, so it does not change from run to run.
const (
	seededSeriesID = "5e000000-0000-0000-0000-000000000001"
	seededItemID   = "17e00000-0000-0000-0000-000000000001"
)

func seedContent(ctx context.Context, tx pgx.Tx) error {
	categories := map[string]string{}
	for order, name := range []string{"عقيدة", "فقه", "تفسير", "حديث", "رقائق"} {
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO categories (name, slug, sort_order) VALUES ($1, $1, $2) RETURNING id::text`,
			name, order+1).Scan(&id); err != nil {
			return fmt.Errorf("category: %w", err)
		}
		categories[name] = id
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO series (id, title, slug, category_id, status, award_type, state, published_at) VALUES
		  ($1::uuid, 'شرح متن أبي شجاع', 'شرح-متن-أبي-شجاع', $2::uuid, 'ongoing', 'certificate', 'published', '2026-09-02T18:00:00Z')`,
		seededSeriesID, categories["فقه"]); err != nil {
		return fmt.Errorf("series: %w", err)
	}
	// Last changed before the first one, so the list has the same order in every run.
	if _, err := tx.Exec(ctx, `
		INSERT INTO series (title, slug, category_id, status, award_type, state, updated_at) VALUES
		  ('شرح كتاب التوحيد', 'شرح-كتاب-التوحيد', $1::uuid, 'completed', 'ijazah', 'draft', '2026-09-01T18:00:00Z')`,
		categories["عقيدة"]); err != nil {
		return fmt.Errorf("series: %w", err)
	}

	for number, lesson := range []struct{ title, audio, youtube, state, date string }{
		{"مقدمة الكتاب", "abi-shuja-01.mp3", "", "published", "2026-11-23"},
		{"كتاب الطهارة: أقسام المياه", "abi-shuja-02.mp3", "", "published", "2026-11-30"},
		{"باب الآنية", "abi-shuja-03.mp3", "xxxxxxxxxxx", "published", "2026-12-07"},
		{"باب السواك", "", "", "draft", "2026-12-14"},
		{"باب الوضوء", "", "", "draft", "2026-12-15"},
		{"باب المسح على الخفين", "abi-shuja-06.mp3", "", "published", "2026-12-16"},
	} {
		audio, err := seedAudio(ctx, tx, lesson.audio)
		if err != nil {
			return err
		}
		source := "none"
		if lesson.youtube != "" {
			source = "youtube"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, audio_asset_id, duration_sec, state, published_at)
			VALUES ($1::uuid, $2, $3, $4::date, $5, NULLIF($6, ''), $7::uuid, CASE WHEN $7::uuid IS NULL THEN NULL ELSE 2820 END, $8,
			        CASE WHEN $8 = 'published' THEN $4::date::timestamptz END)
		`, seededSeriesID, number+1, lesson.title, lesson.date, source, lesson.youtube, audio, lesson.state); err != nil {
			return fmt.Errorf("lesson %d: %w", number+1, err)
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO items (series_id, number, title, recorded_at, state, deleted_at, deleted_by)
		VALUES ($1::uuid, 7, 'درس تجريبي', '2026-12-16', 'draft', now(), $2::uuid)
	`, seededSeriesID, seededAdminID); err != nil {
		return fmt.Errorf("deleted lesson: %w", err)
	}

	audio, err := seedAudio(ctx, tx, "khutba-01.mp3")
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO items (id, item_type_id, category_id, title, slug, recorded_at, audio_asset_id, duration_sec, state, published_at)
		SELECT $1::uuid, t.id, $2::uuid, '[عنوان الخطبة]', 'عنوان-الخطبة', '2026-12-11', $3::uuid, 1500, 'published', '2026-12-11T12:00:00Z'
		FROM item_types t WHERE t.name = 'خطبة'
	`, seededItemID, categories["رقائق"], audio); err != nil {
		return fmt.Errorf("item: %w", err)
	}
	return nil
}

// seedAudio stores the row of a finished MP3 with no object behind it, or
// nothing for an empty name.
func seedAudio(ctx context.Context, tx pgx.Tx, filename string) (*string, error) {
	if filename == "" {
		return nil, nil
	}
	var id string
	if err := tx.QueryRow(ctx, `
		WITH asset AS (
			INSERT INTO media_assets (kind, owner_account_id, visibility) VALUES ('AUDIO', $1::uuid, 'PUBLIC') RETURNING id
		), version AS (SELECT gen_random_uuid() AS id)
		INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version,
		                                  content_type, size_bytes, duration_sec, public_key, original_filename)
		SELECT version.id, asset.id, 'AUDIO', 'READY', 'quarantine/seed/' || version.id || '/source', 'seed', 'audio/mpeg',
		       22560000, 2820, 'media/' || asset.id || '/' || version.id || '.mp3', $2
		FROM asset, version RETURNING id::text
	`, seededAdminID, filename).Scan(&id); err != nil {
		return nil, fmt.Errorf("audio %s: %w", filename, err)
	}
	return &id, nil
}
