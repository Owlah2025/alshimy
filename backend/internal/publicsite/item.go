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
	var youtubeID *string
	var audio storedFile
	err := s.db.QueryRow(ctx, `
		SELECT i.id::text, i.title, i.description, to_char(i.recorded_at, `+dateAsText+`), i.duration_sec, i.updated_at,
		       i.video_source, i.youtube_video_id, audio.public_key, audio.content_type, audio.size_bytes
		  FROM public_items i
		  LEFT JOIN media_asset_versions audio ON audio.id = i.audio_asset_id
		 WHERE `+where, args...,
	).Scan(&item.ID, &item.Title, &item.Description, &item.RecordedAt, &item.DurationSec, &item.UpdatedAt,
		&source, &youtubeID, &audio.key, &audio.contentType, &audio.size)
	if err := one(err, "a lesson"); err != nil {
		return Item{}, err
	}
	if source == youtubeVideo && youtubeID != nil {
		item.Video = &Video{Source: youtubeVideo, YouTubeID: *youtubeID}
	}
	item.Audio = s.file(audio)
	item.Attachments, err = s.attachments(ctx, item.ID)
	return item, err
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
