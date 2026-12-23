package content

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// SeriesYouTube is what an admin sees of the playlist behind a series.
type SeriesYouTube struct {
	PlaylistURL string `json:"playlist_url"`
	SyncEnabled bool   `json:"sync_enabled"`
	// FromEnd: new videos are added at the start of the playlist.
	FromEnd      bool       `json:"from_end"`
	LastSyncedAt *time.Time `json:"last_synced_at"`
	NextSyncAt   *time.Time `json:"next_sync_at"`
	Problem      *string    `json:"problem"`
	// LeftOut are the videos of the last reading that are no lesson.
	LeftOut []LeftOutVideo `json:"left_out"`
}

type LeftOutVideo struct {
	YouTubeID string  `json:"youtube_id"`
	Title     *string `json:"title"`
	Reason    string  `json:"reason"`
}

// seriesYouTube is nil for a series that was not imported.
func (s *Service) seriesYouTube(ctx context.Context, series Series) (*SeriesYouTube, error) {
	if series.playlistID == nil {
		return nil, nil
	}
	leftOut, err := collect(ctx, s.db, pgx.RowToStructByPos[LeftOutVideo],
		`SELECT youtube_video_id, title, left_out FROM series_videos WHERE series_id = $1::uuid AND NOT handled ORDER BY "position", youtube_video_id`, series.ID)
	if err != nil {
		return nil, err
	}
	return &SeriesYouTube{
		PlaylistURL: PlaylistURL(*series.playlistID), SyncEnabled: series.SyncEnabled, FromEnd: series.syncFromEnd,
		LastSyncedAt: series.lastSyncedAt, NextSyncAt: series.syncNextAt, Problem: series.SyncProblem, LeftOut: leftOut,
	}, nil
}

// applySync merges the choices about the sync. There is nothing to choose for a
// series without a playlist.
func (input SeriesInput) applySync(series *Series) error {
	for _, choice := range []struct {
		field string
		given Optional[bool]
		to    *bool
	}{{"sync_enabled", input.SyncEnabled, &series.SyncEnabled}, {"sync_from_end", input.SyncFromEnd, &series.syncFromEnd}} {
		if !choice.given.Set {
			continue
		}
		if series.playlistID == nil || choice.given.Null {
			return &FieldError{choice.field, CodeInvalid}
		}
		*choice.to = choice.given.Value
	}
	return nil
}

// changeSync follows an admin's edit of the series: the sync goes on or off, or
// its rhythm changes with the status (FR-010, FR-015).
func (s *Service) changeSync(ctx context.Context, tx pgx.Tx, before, after Series) error {
	if after.playlistID == nil || (before.SyncEnabled == after.SyncEnabled && before.syncFromEnd == after.syncFromEnd && before.Status == after.Status) {
		return nil
	}
	var next *time.Time
	if after.SyncEnabled {
		at := s.now()
		if before.SyncEnabled {
			at = at.Add(s.syncEvery(after.Status))
		}
		next = &at
		if before.syncNextAt != nil && before.syncNextAt.Before(at) {
			next = before.syncNextAt
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE series SET sync_enabled = $2, sync_from_end = $3, sync_next_at = $4,
		       sync_problem = CASE WHEN $2 THEN sync_problem END, sync_failed_at = CASE WHEN $2 THEN sync_failed_at END
		 WHERE id = $1::uuid
	`, after.ID, after.SyncEnabled, after.syncFromEnd, next); err != nil {
		return fmt.Errorf("changing the sync: %w", err)
	}
	if after.SyncEnabled || !before.SyncEnabled {
		return nil
	}
	// No reading corrects these any more. What a lesson was hidden or marked for
	// stays, and so does the list of videos that make no second lesson.
	if _, err := tx.Exec(ctx, `
		WITH dealt AS (
			SELECT DISTINCT youtube_video_id FROM items WHERE series_id = $1::uuid AND deleted_at IS NULL AND video_gone)
		UPDATE series_videos v SET title = NULL,
		       missing_since = CASE WHEN EXISTS (SELECT 1 FROM dealt d WHERE d.youtube_video_id = v.youtube_video_id) THEN missing_since END,
		       gone = gone AND EXISTS (SELECT 1 FROM dealt d WHERE d.youtube_video_id = v.youtube_video_id)
		 WHERE v.series_id = $1::uuid
	`, after.ID); err != nil {
		return fmt.Errorf("forgetting what only the sync refreshes: %w", err)
	}
	return nil
}
