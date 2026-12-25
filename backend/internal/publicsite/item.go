package publicsite

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// item reads the one public record that where finds, with its files. A lesson
// and a standalone item share this part.
func (s *Store) item(ctx context.Context, where string, args ...any) (Item, error) {
	var item Item
	var source string
	var youtubeID, filmID, filmKey *string
	var filmSeconds *int
	var soundIsFromVideo bool
	var audio storedFile
	err := s.db.QueryRow(ctx, `
		SELECT i.id::text, i.title, i.description, to_char(i.recorded_at, `+dateAsText+`), i.duration_sec, i.updated_at,
		       i.video_source, i.youtube_video_id, film.id::text, film.public_key, ((film.trusted_duration_ms + 500) / 1000)::int, `+soundColumns+`
		  FROM public_items i`+soundTables+`
		 WHERE `+where, args...,
	).Scan(&item.ID, &item.Title, &item.Description, &item.RecordedAt, &item.DurationSec, &item.UpdatedAt,
		&source, &youtubeID, &filmID, &filmKey, &filmSeconds, &audio.key, &audio.contentType, &audio.size, &soundIsFromVideo)
	if err := one(err, "a lesson"); err != nil {
		return Item{}, err
	}
	switch {
	case source == youtubeVideo && youtubeID != nil:
		item.Video = &Video{Source: youtubeVideo, YouTubeID: *youtubeID}
	case source == ownVideo && filmKey != nil && filmSeconds != nil:
		levels, err := s.levels(ctx, *filmID)
		if err != nil {
			return Item{}, err
		}
		item.Video = &Video{Source: "own", Film: &Film{
			URL: s.publicURL(*filmKey), Levels: levels, DurationSec: *filmSeconds, SoundIsFromVideo: soundIsFromVideo,
		}}
	}
	item.Audio = s.file(audio)
	item.Attachments, err = s.attachments(ctx, item.ID)
	return item, err
}

// levels are the sizes of a film, the largest first.
func (s *Store) levels(ctx context.Context, filmID string) ([]Level, error) {
	return collect(ctx, s.db, "the levels of a film", func(row pgx.CollectableRow) (Level, error) {
		var level Level
		var key string
		err := row.Scan(&level.Lines, &key)
		level.URL = s.publicURL(key)
		return level, err
	}, `
		SELECT rtrim(r.name, 'p')::int AS lines, r.storage_object_key
		  FROM video_renditions r WHERE r.asset_version_id = $1::uuid ORDER BY lines DESC`, filmID)
}

func (s *Store) attachments(ctx context.Context, itemID string) ([]Attachment, error) {
	return collect(ctx, s.db, "the attachments", func(row pgx.CollectableRow) (Attachment, error) {
		var attachment Attachment
		var key string
		err := row.Scan(&attachment.Title, &key, &attachment.ContentType, &attachment.SizeBytes)
		attachment.URL = s.publicURL(key)
		return attachment, err
	}, `
		SELECT a.title, v.public_key, v.content_type, v.size_bytes
		  FROM public_items i
		  JOIN item_attachments a ON a.item_id = i.id
		  JOIN media_asset_versions v ON v.id = a.asset_id AND v.public_key IS NOT NULL
		 WHERE i.id = $1::uuid
		 ORDER BY a.sort_order, a.id`, itemID)
}
