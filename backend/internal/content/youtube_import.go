package content

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

// MaxPlaylistVideos is the longest playlist the site takes (004, FR-009). It
// keeps a preview well inside the time an answer may take.
const MaxPlaylistVideos = 1000

// videoCheckEvery is how often a video in use is looked at again.
const videoCheckEvery = 24 * time.Hour

// ErrPlaylistEmpty refuses importing a playlist without one usable video.
var ErrPlaylistEmpty = errors.New("the playlist has no video that can be a lesson")

// PlaylistTooLongError refuses a playlist of more than MaxPlaylistVideos.
type PlaylistTooLongError struct{ Count int }

func (e *PlaylistTooLongError) Error() string {
	return fmt.Sprintf("the playlist has %d videos", e.Count)
}

// PlaylistPreview is what an import would do. Nothing of it is stored.
type PlaylistPreview struct {
	PlaylistID  string          `json:"playlist_id"`
	Title       string          `json:"title"`
	Channel     PlaylistChannel `json:"channel"`
	Total       int             `json:"total"`
	Importable  int             `json:"importable"`
	NewestFirst bool            `json:"newest_first"`
	// ExistingSeries is the live series that has this playlist already.
	ExistingSeries *SeriesRef     `json:"existing_series"`
	Videos         []PreviewVideo `json:"videos"`
}

type PlaylistChannel struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Ours is null while the channel of the settings is not known.
	Ours *bool `json:"ours"`
}

type SeriesRef struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// PreviewVideo is one place of the playlist. Number counts in the playlist's
// own order and is null for a video that is left out.
type PreviewVideo struct {
	YouTubeID    string   `json:"youtube_id"`
	Position     int      `json:"position"`
	Number       *int     `json:"number"`
	Title        *string  `json:"title"`
	RecordedAt   *string  `json:"recorded_at"`
	DurationSec  *int     `json:"duration_sec"`
	LeftOut      *string  `json:"left_out"`
	OtherChannel bool     `json:"other_channel"`
	UsedIn       *VideoIn `json:"used_in"`
}

// VideoIn is a lesson or lecture that has the video already.
type VideoIn struct {
	Title  string `json:"title"`
	Number *int   `json:"number"`
}

// ImportInput holds the admin's own choices. Titles and dates are never taken
// from the browser: the playlist is read again.
type ImportInput struct {
	PlaylistID  string         `json:"playlist_id"`
	FromEnd     bool           `json:"from_end"`
	Title       string         `json:"title"`
	CategoryID  string         `json:"category_id"`
	Status      string         `json:"status"`
	AwardType   string         `json:"award_type"`
	SyncEnabled Optional[bool] `json:"sync_enabled"`
}

type ImportResult struct {
	Series   Series `json:"series"`
	Imported int    `json:"imported"`
	LeftOut  int    `json:"left_out"`
	// WithoutDescription are the numbers of the lessons whose description holds
	// a telephone number or a WhatsApp link (Q5).
	WithoutDescription []int `json:"without_description"`
}

// readPlaylist reads the whole playlist and the details of its videos, or
// fails. The details of the `known` ones are not asked for.
func (s *Service) readPlaylist(ctx context.Context, use youtube.Use, id string, known map[string]bool) (youtube.Playlist, []playlistVideo, error) {
	reader := s.youtube.For(use)
	playlist, err := reader.Playlist(ctx, id)
	if err != nil {
		return youtube.Playlist{}, nil, err
	}
	if playlist.Count > MaxPlaylistVideos {
		return youtube.Playlist{}, nil, &PlaylistTooLongError{playlist.Count}
	}
	entries, err := reader.Entries(ctx, id, MaxPlaylistVideos)
	if errors.Is(err, youtube.ErrTooLong) {
		return youtube.Playlist{}, nil, &PlaylistTooLongError{max(playlist.Count, MaxPlaylistVideos+1)}
	}
	if err != nil {
		return youtube.Playlist{}, nil, err
	}
	videos, err := reader.Videos(ctx, availableIDs(entries, known))
	if err != nil {
		return youtube.Playlist{}, nil, err
	}
	return playlist, choose(entries, videos), nil
}

// availableIDs are the videos worth asking about, each once.
func availableIDs(entries []youtube.Entry, known map[string]bool) []string {
	ids := make([]string, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.Available && !known[entry.VideoID] && !seen[entry.VideoID] {
			seen[entry.VideoID] = true
			ids = append(ids, entry.VideoID)
		}
	}
	return ids
}

// PreviewPlaylist reads a playlist for the admin and stores nothing.
func (s *Service) PreviewPlaylist(ctx context.Context, link string) (PlaylistPreview, error) {
	id, err := ParsePlaylistID(link)
	switch {
	case errors.Is(err, ErrPersonalPlaylist):
		return PlaylistPreview{}, &FieldError{"url", CodePersonalPlaylist}
	case err != nil:
		return PlaylistPreview{}, &FieldError{"url", CodeNotPlaylist}
	}
	playlist, places, err := s.readPlaylist(ctx, youtube.UseAdmin, id, nil)
	if err != nil {
		return PlaylistPreview{}, err
	}
	if len(places) == 0 {
		return PlaylistPreview{}, ErrPlaylistEmpty
	}
	ours, err := s.ownChannel(ctx)
	if err != nil {
		return PlaylistPreview{}, err
	}
	existing, err := s.seriesOfPlaylist(ctx, id)
	if err != nil {
		return PlaylistPreview{}, err
	}
	usedIn, err := s.videosInUse(ctx, places)
	if err != nil {
		return PlaylistPreview{}, err
	}

	preview := PlaylistPreview{
		PlaylistID: id, Title: playlist.Title, Total: len(places), NewestFirst: newestFirst(places), ExistingSeries: existing,
		Channel: PlaylistChannel{ID: playlist.ChannelID, Title: playlist.ChannelTitle}, Videos: make([]PreviewVideo, 0, len(places)),
	}
	if ours != "" {
		same := playlist.ChannelID == ours
		preview.Channel.Ours = &same
	}
	for _, place := range places {
		row := PreviewVideo{YouTubeID: place.entry.VideoID, Position: place.entry.Position}
		if place.video.ID != "" {
			text := s.textOf(place.video)
			row.Title, row.RecordedAt = &text.title, &text.recordedAt
			if place.video.DurationSec > 0 {
				row.DurationSec = &place.video.DurationSec
			}
			row.OtherChannel = ours != "" && place.video.ChannelID != ours
		}
		if place.leftOut != "" {
			row.LeftOut = &place.leftOut
		} else {
			preview.Importable++
			number := preview.Importable
			row.Number = &number
		}
		if lesson, found := usedIn[place.entry.VideoID]; found {
			row.UsedIn = &lesson
		}
		preview.Videos = append(preview.Videos, row)
	}
	return preview, nil
}

// ownChannel is the channel of the link in the settings, "" while it is not
// known: the live check looks up the ones that are named by a handle.
func (s *Service) ownChannel(ctx context.Context) (string, error) {
	var link, found *string
	if err := s.db.QueryRow(ctx, `SELECT g.youtube_url, l.channel_id FROM site_settings g
		LEFT JOIN youtube_live l ON l.channel_link = g.youtube_url WHERE g.id = 1`).Scan(&link, &found); err != nil {
		return "", fmt.Errorf("reading the channel of the settings: %w", err)
	}
	if found != nil {
		return *found, nil
	}
	channel, err := ParseChannel(value(link))
	if err != nil {
		// A link that names no channel is said in the settings, not here.
		return "", nil
	}
	return channel.ID, nil
}

// seriesOfPlaylist is the live series of a playlist, or nil.
func (s *Service) seriesOfPlaylist(ctx context.Context, playlistID string) (*SeriesRef, error) {
	series, err := one(ctx, s.db, pgx.RowToStructByPos[SeriesRef],
		`SELECT id::text, title FROM series WHERE youtube_playlist_id = $1 AND deleted_at IS NULL`, playlistID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &series, nil
}

// nameImported says which series has the playlist, when that is the refusal.
func (s *Service) nameImported(ctx context.Context, err error, playlistID string) error {
	var taken *PlaylistImportedError
	if !errors.As(err, &taken) || taken.SeriesID != "" {
		return err
	}
	existing, findErr := s.seriesOfPlaylist(ctx, playlistID)
	if findErr != nil {
		return findErr
	}
	if existing != nil {
		taken.SeriesID = existing.ID
	}
	return taken
}

// videosInUse finds the lesson or lecture that has a video already, or had it
// before our film (spec 005, FR-023), the oldest one when there are several.
func (s *Service) videosInUse(ctx context.Context, places []playlistVideo) (map[string]VideoIn, error) {
	ids := make([]string, 0, len(places))
	for _, place := range places {
		ids = append(ids, place.entry.VideoID)
	}
	type use struct {
		id string
		in VideoIn
	}
	rows, err := collect(ctx, s.db, func(row pgx.CollectableRow) (use, error) {
		var u use
		err := row.Scan(&u.id, &u.in.Title, &u.in.Number)
		return u, err
	}, `SELECT DISTINCT ON (u.video) u.video, COALESCE(s.title, i.title), i.number
		  FROM items i LEFT JOIN series s ON s.id = i.series_id
		 CROSS JOIN LATERAL (SELECT COALESCE(i.youtube_video_id, i.previous_youtube_video_id) AS video) u
		 WHERE u.video = ANY($1) AND i.deleted_at IS NULL
		 ORDER BY u.video, i.created_at, i.id`, ids)
	if err != nil {
		return nil, err
	}
	used := make(map[string]VideoIn, len(rows))
	for _, row := range rows {
		used[row.id] = row.in
	}
	return used, nil
}

// ImportPlaylist makes a series and all its lessons, or nothing (004, FR-004).
func (s *Service) ImportPlaylist(ctx context.Context, actor Actor, input ImportInput) (ImportResult, error) {
	if !youtube.ValidPlaylistID(input.PlaylistID) {
		return ImportResult{}, &FieldError{"playlist_id", CodeInvalid}
	}
	// Every choice is checked before YouTube is asked.
	series := Series{Status: "ongoing", AwardType: "none"}
	choices := SeriesInput{Title: Some(input.Title), CategoryID: Some(input.CategoryID)}
	if input.Status != "" {
		choices.Status = Some(input.Status)
	}
	if input.AwardType != "" {
		choices.AwardType = Some(input.AwardType)
	}
	if err := choices.apply(&series, true); err != nil {
		return ImportResult{}, err
	}
	series.SyncEnabled = !input.SyncEnabled.Set || input.SyncEnabled.Value
	if existing, err := s.seriesOfPlaylist(ctx, input.PlaylistID); err != nil {
		return ImportResult{}, err
	} else if existing != nil {
		return ImportResult{}, &PlaylistImportedError{existing.ID}
	}

	_, places, err := s.readPlaylist(ctx, youtube.UseAdmin, input.PlaylistID, nil)
	if err != nil {
		return ImportResult{}, err
	}
	lessons := lessonsOf(places, input.FromEnd)
	if len(lessons) == 0 {
		return ImportResult{}, ErrPlaylistEmpty
	}

	result := ImportResult{Imported: len(lessons), LeftOut: len(places) - len(lessons), WithoutDescription: []int{}}
	importAll := func(tx pgx.Tx) error {
		if err := s.insertImported(ctx, tx, actor, &series, input); err != nil {
			return err
		}
		now := s.now()
		if err := s.audit(ctx, tx, actor, "SERIES_IMPORTED", "SERIES", series.ID, 1, map[string]any{
			"title": series.Title, "slug": series.Slug, "playlist_id": input.PlaylistID, "from_end": input.FromEnd,
			"sync_enabled": series.SyncEnabled, "lessons": result.Imported, "left_out": result.LeftOut,
		}); err != nil {
			return err
		}
		result.WithoutDescription, err = s.addLessons(ctx, tx, actor, series.ID, 1, lessons, now)
		if err != nil {
			return err
		}
		return storePlaces(ctx, tx, series.ID, places, series.SyncEnabled, now)
	}
	err = s.write(ctx, importAll)
	var field *FieldError
	if errors.As(err, &field) && field.Code == CodeSlugTaken {
		// Another series took the address name at the same moment. The form has no
		// field for it, so the import chooses the next free one.
		err = s.write(ctx, importAll)
	}
	if err != nil {
		return ImportResult{}, s.nameImported(ctx, err, input.PlaylistID)
	}
	result.Series, err = s.GetSeries(ctx, series.ID)
	return result, err
}

func (s *Service) insertImported(ctx context.Context, tx pgx.Tx, actor Actor, series *Series, input ImportInput) error {
	slug, err := chooseSlug(Optional[string]{}, series.Title, "سلسلة", seriesSlugTaken(ctx, tx, ""))
	if err != nil {
		return err
	}
	series.Slug = slug
	now := s.now()
	var nextSync *time.Time
	if series.SyncEnabled {
		at := now.Add(s.syncEvery(series.Status))
		nextSync = &at
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO series (title, slug, category_id, status, award_type, state, published_at, youtube_playlist_id,
		                    sync_enabled, sync_from_end, sync_next_at, last_synced_at, created_by, updated_by)
		VALUES ($1, $2, $3::uuid, $4, $5, 'published', $6, $7, $8, $9, $10, $6, $11::uuid, $11::uuid) RETURNING id::text
	`, series.Title, slug, series.CategoryID, series.Status, series.AwardType, now, input.PlaylistID,
		series.SyncEnabled, input.FromEnd, nextSync, actor.AccountID).Scan(&series.ID); err != nil {
		return fmt.Errorf("creating the imported series: %w", err)
	}
	return nil
}

const completedSyncInterval = 6 * time.Hour

// syncEvery is how often a series is compared with its playlist: a completed
// one seldom gets a new lesson (Q12).
func (s *Service) syncEvery(status string) time.Duration {
	if status == "completed" {
		return max(completedSyncInterval, s.syncInterval)
	}
	return s.syncInterval
}

// addLessons writes published lessons with the numbers from `first` on, and
// what is known about their videos. It returns the numbers of those whose
// description was not taken.
func (s *Service) addLessons(ctx context.Context, tx pgx.Tx, actor Actor, seriesID string, first int, lessons []playlistVideo, now time.Time) ([]int, error) {
	withoutDescription := []int{}
	for index, lesson := range lessons {
		number, text := first+index, s.textOf(lesson.video)
		var id string
		if err := tx.QueryRow(ctx, `
			INSERT INTO items (series_id, number, title, description, recorded_at, video_source, youtube_video_id,
			                   state, published_at, locally_edited, created_by, updated_by)
			VALUES ($1::uuid, $2, $3, $4, $5::date, 'youtube', $6, 'published', $7, false, $8::uuid, $8::uuid) RETURNING id::text
		`, seriesID, number, text.title, text.description, text.recordedAt, lesson.entry.VideoID, now, actor.account()).Scan(&id); err != nil {
			return nil, fmt.Errorf("creating a lesson from YouTube: %w", err)
		}
		if err := s.audit(ctx, tx, actor, "LESSON_CREATED", "LESSON", id, 1, map[string]any{
			"title": text.title, "series_id": seriesID, "number": number, "youtube_video_id": lesson.entry.VideoID,
		}); err != nil {
			return nil, err
		}
		if text.withoutDescription {
			withoutDescription = append(withoutDescription, number)
		}
	}
	return withoutDescription, storeVideos(ctx, tx, lessons, now)
}

// storeVideos keeps the lengths of videos that were just read. The daily check
// looks at them again a day later.
func storeVideos(ctx context.Context, tx pgx.Tx, places []playlistVideo, now time.Time) error {
	ids, lengths := make([]string, 0, len(places)), make([]int, 0, len(places))
	for _, place := range places {
		ids, lengths = append(ids, place.entry.VideoID), append(lengths, place.video.DurationSec)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO youtube_videos (youtube_video_id, duration_sec, embeddable, checked_at, check_next_at)
		SELECT id, length, true, $3, $4 FROM unnest($1::text[], $2::int[]) AS v (id, length) ORDER BY id
		ON CONFLICT (youtube_video_id) DO UPDATE SET duration_sec = excluded.duration_sec, embeddable = true,
		       missing_since = NULL, gone = false, checked_at = excluded.checked_at, check_next_at = excluded.check_next_at
	`, ids, lengths, now, now.Add(videoCheckEvery)); err != nil {
		return fmt.Errorf("storing the lengths of videos: %w", err)
	}
	return nil
}

// storePlaces remembers the videos that a playlist has, as the last reading
// found them. Titles of the ones left out are kept only while the sync reads
// them again (FR-036).
func storePlaces(ctx context.Context, tx pgx.Tx, seriesID string, places []playlistVideo, titles bool, now time.Time) error {
	ids, positions := make([]string, 0, len(places)), make([]int, 0, len(places))
	reasons, names := make([]*string, 0, len(places)), make([]*string, 0, len(places))
	for _, place := range places {
		if place.leftOut == LeftOutRepeated {
			continue
		}
		var reason, name *string
		if place.leftOut != "" {
			reason = &place.leftOut
			if titles {
				name = titleOf(place.video)
			}
		}
		ids, positions = append(ids, place.entry.VideoID), append(positions, place.entry.Position)
		reasons, names = append(reasons, reason), append(names, name)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO series_videos (series_id, youtube_video_id, handled, left_out, title, "position", created_at, read_at)
		SELECT $1::uuid, id, reason IS NULL, reason, title, place, $6, $6
		  FROM unnest($2::text[], $3::text[], $4::text[], $5::int[]) AS v (id, reason, title, place)
		ON CONFLICT (series_id, youtube_video_id) DO UPDATE SET handled = excluded.handled, left_out = excluded.left_out,
		       title = excluded.title, "position" = excluded."position", read_at = excluded.read_at,
		       missing_since = NULL, gone = false, chosen_by_admin = false
	`, seriesID, ids, reasons, names, positions, now); err != nil {
		return fmt.Errorf("remembering the playlist: %w", err)
	}
	return nil
}

// titleOf is nil for a video YouTube does not show.
func titleOf(video youtube.Video) *string {
	title := []rune(video.Title)
	if len(title) == 0 {
		return nil
	}
	short := string(title[:min(len(title), maxTitle)])
	return &short
}
