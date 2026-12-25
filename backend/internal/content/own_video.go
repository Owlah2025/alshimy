package content

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// ownerItemVideo is the owner kind of a film. It is set when the upload begins,
// so a film always belongs to a lesson and is never attached later (spec 005).
const ownerItemVideo = "item_video"

// ownVideo is the video_source of a lesson that shows our film.
const ownVideo = "r2"

// ownVideoLoop is the site putting films into their lessons (research R8).
var ownVideoLoop = Actor{System: "own-video", reason: "The film is ready"}

// OwnVideo is our film in its lesson. Both addresses are public files, as the
// address of a sound file is; an admin can watch the film before the lesson is
// published.
type OwnVideo struct {
	AssetID     string   `json:"asset_id"`
	Filename    string   `json:"filename"`
	SizeBytes   int64    `json:"size_bytes"`
	DurationSec int      `json:"duration_sec"`
	URL         string   `json:"url"`
	SoundURL    *string  `json:"sound_url"`
	Levels      []string `json:"levels"`
	// The day the original was deleted, or the day it will be.
	OriginalDeletedOn *string `json:"original_deleted_on"`
	OriginalGoesOn    *string `json:"original_goes_on"`
}

// VideoUpload is a film on its way (contracts/http-api.md, *upload*). It holds no
// address and no internal state, except the address of a film that waits for an
// admin's yes.
type VideoUpload struct {
	AssetID   string           `json:"asset_id"`
	Filename  string           `json:"filename"`
	SizeBytes int64            `json:"size_bytes"`
	Status    media.FilmStatus `json:"status"`
	Percent   *int             `json:"percent"`
	Before    *int             `json:"before"`
	Reason    *string          `json:"reason"`
	Retryable bool             `json:"retryable"`
	// Mine is false for the upload of another admin, who can remove it and not
	// go on with it. Resume is there only for the one who began it.
	Mine   bool         `json:"mine"`
	Resume *VideoResume `json:"resume"`
	URL    *string      `json:"url"`
}

type VideoResume struct {
	ClientRequestID string    `json:"client_request_id"`
	ExpiresAt       time.Time `json:"expires_at"`
}

// LessonVideoUpload is a film on its way with the lesson that waits for it.
type LessonVideoUpload struct {
	ItemID      string       `json:"item_id"`
	SeriesID    *string      `json:"series_id"`
	SeriesTitle *string      `json:"series_title"`
	Number      *int         `json:"number"`
	Title       string       `json:"title"`
	Upload      *VideoUpload `json:"upload"`

	filmID    string
	asksFirst bool
}

type viewerKey struct{}

// SeenBy names the admin who reads. Without it every upload is somebody else's.
func SeenBy(ctx context.Context, accountID string) context.Context {
	return context.WithValue(ctx, viewerKey{}, accountID)
}

func (s *Service) videoUpload(ctx context.Context, film media.Film, asksFirst bool) *VideoUpload {
	progress := film.Progress(asksFirst)
	viewer, _ := ctx.Value(viewerKey{}).(string)
	upload := &VideoUpload{
		AssetID: film.VersionID, Filename: film.Filename, SizeBytes: film.SizeBytes,
		Status: progress.Status, Percent: progress.Percent, Before: progress.Before, Retryable: progress.Retryable,
		Mine: viewer != "" && viewer == film.StartedBy,
	}
	if progress.Reason != "" {
		upload.Reason = &progress.Reason
	}
	if upload.Mine && film.Open {
		upload.Resume = &VideoResume{ClientRequestID: film.ClientRequestID, ExpiresAt: film.ExpiresAt}
	}
	if progress.Status == media.FilmNoSound {
		if address := s.publicURL(film.PublicKey); address != "" {
			upload.URL = &address
		}
	}
	return upload
}

// asksFirst says that visitors saw this lesson once. A film without any sound
// does not take the place of what they saw before an admin agrees (FR-019). It
// is asked of the date and not of the state: a lesson that was published can be
// hidden, and even a draft again.
func (i Item) asksFirst() bool { return i.PublishedAt != nil }

// addVideos fills in the film of each lesson and the one on its way.
func (s *Service) addVideos(ctx context.Context, db querier, items []Item) error {
	var pending, own []string
	for _, item := range items {
		if item.pendingID != nil {
			pending = append(pending, *item.pendingID)
		}
		if item.videoID != nil {
			own = append(own, *item.videoID)
		}
	}
	films, err := media.LoadFilms(ctx, db, pending...)
	if err != nil {
		return err
	}
	videos, err := s.ownVideos(ctx, db, own)
	if err != nil {
		return err
	}
	for n := range items {
		item := &items[n]
		if item.pendingID != nil {
			if film, ok := films[*item.pendingID]; ok {
				item.VideoUpload = s.videoUpload(ctx, film, item.asksFirst())
			}
		}
		if item.videoID != nil {
			item.OwnVideo = videos[*item.videoID]
		}
		switch sound := "file"; {
		case item.audioID != nil:
			item.Sound = &sound
		case item.OwnVideo != nil && item.OwnVideo.SoundURL != nil:
			sound = "video"
			item.Sound = &sound
		}
	}
	return nil
}

func (s *Service) ownVideos(ctx context.Context, db querier, ids []string) (map[string]*OwnVideo, error) {
	videos := map[string]*OwnVideo{}
	if len(ids) == 0 {
		return videos, nil
	}
	found, err := collect(ctx, db, func(row pgx.CollectableRow) (*OwnVideo, error) {
		var v OwnVideo
		var key, sound string
		var ready time.Time
		var deleted *time.Time
		err := row.Scan(&v.AssetID, &v.Filename, &v.SizeBytes, &v.DurationSec, &key, &sound, &v.Levels, &ready, &deleted)
		v.URL = s.publicURL(key)
		if address := s.publicURL(sound); sound != "" && address != "" {
			v.SoundURL = &address
		}
		if deleted != nil {
			v.OriginalDeletedOn = s.day(*deleted)
		} else {
			v.OriginalGoesOn = s.day(ready.Add(media.FilmOriginalRetention))
		}
		return &v, err
	}, `SELECT v.id::text, COALESCE(v.original_filename, ''), v.size_bytes, ((v.trusted_duration_ms + 500) / 1000)::int,
		       v.public_key, COALESCE(v.sound_key, ''),
		       ARRAY(SELECT rtrim(r.name, 'p') FROM video_renditions r WHERE r.asset_version_id = v.id ORDER BY r.height DESC, r.name),
		       p.completed_at, a.original_deleted_at
		  FROM media_asset_versions v
		  JOIN media_assets a ON a.id = v.logical_asset_id
		  JOIN processing_attempts p ON p.id = v.successful_processing_attempt_id
		 WHERE v.id = ANY($1::uuid[]) AND v.kind = 'VIDEO' AND v.state = 'READY'`, ids)
	if err != nil {
		return nil, err
	}
	for _, video := range found {
		videos[video.AssetID] = video
	}
	return videos, nil
}

// day is a date as a reader in Cairo sees it.
func (s *Service) day(at time.Time) *string {
	day := at.In(s.cairo).Format(time.DateOnly)
	return &day
}

// VideoUploads lists every film on its way, the oldest upload first.
func (s *Service) VideoUploads(ctx context.Context) ([]LessonVideoUpload, error) {
	uploads, err := collect(ctx, s.db, func(row pgx.CollectableRow) (LessonVideoUpload, error) {
		var u LessonVideoUpload
		err := row.Scan(&u.ItemID, &u.SeriesID, &u.SeriesTitle, &u.Number, &u.Title, &u.filmID, &u.asksFirst)
		return u, err
	}, `SELECT i.id::text, i.series_id::text, s.title, i.number, i.title, i.pending_video_asset_id::text, i.published_at IS NOT NULL
		  FROM items i
		  JOIN upload_intents ui ON ui.asset_version_id = i.pending_video_asset_id
		  LEFT JOIN series s ON s.id = i.series_id
		 WHERE i.deleted_at IS NULL
		 ORDER BY ui.created_at, i.id`)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(uploads))
	for n, upload := range uploads {
		ids[n] = upload.filmID
	}
	films, err := media.LoadFilms(ctx, s.db, ids...)
	if err != nil {
		return nil, err
	}
	for n := range uploads {
		uploads[n].Upload = s.videoUpload(ctx, films[uploads[n].filmID], uploads[n].asksFirst)
	}
	return uploads, nil
}

// VideoUploadOf is the film on its way with this id, or nil when no lesson waits
// for it: it is in its lesson already, or somebody removed it.
func (s *Service) VideoUploadOf(ctx context.Context, assetID string) (*VideoUpload, error) {
	if knownID(assetID) != nil {
		return nil, nil
	}
	items, err := s.items(ctx, s.db, `i.pending_video_asset_id = $1::uuid AND i.deleted_at IS NULL`, assetID)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return items[0].VideoUpload, nil
}

// ForLesson completes the request for the upload of a film with the lesson it
// belongs to. Whoever opens the upload with it leaves both or neither: the
// lesson waits for the film from the same transaction on, and the film that was
// on its way before is taken away, whoever began it (FR-004).
func (s *Service) ForLesson(ctx context.Context, actor Actor, itemID string, request media.UploadRequest) (media.UploadRequest, error) {
	if err := validID("item_id", itemID); err != nil {
		return request, err
	}
	live, err := exists(ctx, s.db, `SELECT 1 FROM items WHERE id = $1::uuid AND deleted_at IS NULL`, itemID)
	if err != nil {
		return request, err
	}
	if !live {
		return request, &FieldError{"item_id", CodeUnknown}
	}
	// Going on with an upload that another one took the place of.
	replaced, err := exists(ctx, s.db, `
		SELECT 1 FROM upload_intents ui JOIN media_asset_versions v ON v.id = ui.asset_version_id
		  JOIN media_assets a ON a.id = v.logical_asset_id
		 WHERE ui.multipart_client_request_id = NULLIF($1, '')::uuid AND a.owner_id = $2::uuid AND a.retired_at IS NOT NULL
	`, request.ClientRequestID, itemID)
	if err != nil {
		return request, err
	}
	if replaced {
		return request, ErrEditConflict
	}
	request.OwnerKind, request.OwnerID = ownerItemVideo, itemID
	request.Bind = func(ctx context.Context, tx pgx.Tx, filmID string) error {
		return s.waitForVideo(ctx, tx, actor, itemID, filmID, request)
	}
	return request, nil
}

func (s *Service) waitForVideo(ctx context.Context, tx pgx.Tx, actor Actor, itemID, filmID string, request media.UploadRequest) error {
	item, err := lockLiveItem(ctx, tx, itemID)
	if errors.Is(err, ErrNotFound) {
		return &FieldError{"item_id", CodeUnknown}
	}
	if err != nil {
		return err
	}
	if item.pendingID != nil {
		if err := media.RemoveFilmsTx(ctx, tx, s.now(), *item.pendingID); err != nil {
			return err
		}
	}
	// The version stays: an admin who has the form open loses nothing by it.
	if _, err := tx.Exec(ctx, `UPDATE items SET pending_video_asset_id = $2::uuid WHERE id = $1::uuid`, itemID, filmID); err != nil {
		return fmt.Errorf("letting a lesson wait for its film: %w", err)
	}
	return s.audit(ctx, tx, actor, "VIDEO_UPLOAD_STARTED", item.target(), itemID, 0, map[string]any{
		"title": item.Title, "asset_id": filmID, "size_bytes": request.SizeBytes, "replaces": value(item.pendingID),
	})
}

// RemoveVideoUpload takes away a film on its way, in whatever state it is and
// whoever began it. Removing it again changes nothing.
func (s *Service) RemoveVideoUpload(ctx context.Context, actor Actor, itemID, filmID string) error {
	if err := errors.Join(knownID(itemID), knownID(filmID)); err != nil {
		return ErrNotFound
	}
	return s.write(ctx, func(tx pgx.Tx) error {
		item, err := lockLiveItem(ctx, tx, itemID)
		if err != nil {
			return err
		}
		if value(item.pendingID) != filmID {
			if item.pendingID != nil || value(item.videoID) == filmID {
				return ErrEditConflict
			}
			known, err := exists(ctx, tx, `SELECT 1 FROM media_asset_versions v JOIN media_assets a ON a.id = v.logical_asset_id
				WHERE v.id = $1::uuid AND a.owner_kind = $2 AND a.owner_id = $3::uuid`, filmID, ownerItemVideo, itemID)
			if err == nil && !known {
				err = ErrNotFound
			}
			return err
		}
		if err := s.dropPendingVideos(ctx, tx, itemID); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "VIDEO_REMOVED", item.target(), itemID, 0, map[string]any{"title": item.Title, "asset_id": filmID})
	})
}

// dropPendingVideos takes away the films that these lessons wait for. The caller
// holds the lessons.
func (s *Service) dropPendingVideos(ctx context.Context, tx pgx.Tx, itemIDs ...string) error {
	films, err := collect(ctx, tx, pgx.RowTo[string], `SELECT pending_video_asset_id::text FROM items
		WHERE id = ANY($1::uuid[]) AND pending_video_asset_id IS NOT NULL`, itemIDs)
	if err != nil || len(films) == 0 {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE items SET pending_video_asset_id = NULL WHERE id = ANY($1::uuid[])`, itemIDs); err != nil {
		return fmt.Errorf("letting go of films on their way: %w", err)
	}
	return media.RemoveFilmsTx(ctx, tx, s.now(), films...)
}

// MoveReadyFilms puts each film that became ready into the lesson that waits
// for it (research R8). A film without any sound stays beside a lesson that
// visitors saw once, until an admin agrees (FR-019).
func (s *Service) MoveReadyFilms(ctx context.Context) error {
	type arrival struct{ ItemID, FilmID string }
	arrivals, err := collect(ctx, s.db, pgx.RowToStructByPos[arrival], `
		SELECT i.id::text, v.id::text FROM items i JOIN media_asset_versions v ON v.id = i.pending_video_asset_id
		 WHERE i.deleted_at IS NULL AND v.state = 'READY' AND (v.sound_key IS NOT NULL OR i.published_at IS NULL)
		 ORDER BY i.id`)
	if err != nil {
		return err
	}
	var failures []error
	for _, film := range arrivals {
		err := s.write(ctx, func(tx pgx.Tx) error { return s.moveFilm(ctx, tx, ownVideoLoop, film.ItemID, film.FilmID) })
		// The lesson changed since the question: it was deleted or published, or
		// it waits for another film. The next run asks again.
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrEditConflict) || errors.Is(err, ErrStateTransition) {
			continue
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// AcceptVideoUpload is an admin's yes to a film without any sound (FR-019): the
// film goes into the lesson at once, and the lesson stays as public as it is. A
// second yes changes nothing.
func (s *Service) AcceptVideoUpload(ctx context.Context, actor Actor, itemID, filmID string) (Item, error) {
	if err := errors.Join(knownID(itemID), knownID(filmID)); err != nil {
		return Item{}, ErrNotFound
	}
	if err := s.write(ctx, func(tx pgx.Tx) error { return s.moveFilm(ctx, tx, actor, itemID, filmID) }); err != nil {
		return Item{}, err
	}
	return s.GetItem(ctx, itemID)
}

// moveFilm makes the film on its way the video of its lesson. It means the same
// as an admin's choice of another video (data-model.md), and it locks in the
// order of every other change: the series, the lesson, the film. The version
// stays, so an admin who has the form open can save.
func (s *Service) moveFilm(ctx context.Context, tx pgx.Tx, actor Actor, itemID, filmID string) error {
	if err := lockSeriesOfItem(ctx, tx, itemID); err != nil {
		return err
	}
	item, err := lockLiveItem(ctx, tx, itemID)
	if err != nil {
		return err
	}
	if value(item.videoID) == filmID {
		return nil
	}
	if value(item.pendingID) != filmID {
		return ErrEditConflict
	}
	film, err := one(ctx, tx, pgx.RowToStructByPos[struct {
		Ready, HasSound bool
		SizeBytes       int64
		StartedBy       string
	}], `SELECT v.state = 'READY', v.sound_key IS NOT NULL, v.size_bytes, a.owner_account_id::text
		   FROM media_asset_versions v JOIN media_assets a ON a.id = v.logical_asset_id
		  WHERE v.id = $1::uuid AND a.owner_kind = $2 AND a.owner_id = $3::uuid AND a.retired_at IS NULL`, filmID, ownerItemVideo, itemID)
	if errors.Is(err, ErrNotFound) {
		return ErrEditConflict
	}
	if err != nil {
		return err
	}
	// Asked under the lock of the lesson, so that publishing a draft in this very
	// moment does not slip through.
	if !film.Ready || actor.System != "" && !film.HasSound && item.asksFirst() {
		return ErrStateTransition
	}
	if _, err := tx.Exec(ctx, `
		UPDATE items SET video_source = $3, video_asset_id = $2::uuid, pending_video_asset_id = NULL,
		       previous_youtube_video_id = COALESCE(youtube_video_id, previous_youtube_video_id), youtube_video_id = NULL,
		       video_gone = false, review_reason = NULL, locally_edited = true,
		       updated_by = COALESCE($4::uuid, updated_by), updated_at = CASE WHEN state = 'published' THEN now() ELSE updated_at END
		 WHERE id = $1::uuid`, itemID, filmID, ownVideo, actor.account()); err != nil {
		return fmt.Errorf("putting a film into its lesson: %w", err)
	}
	if item.videoID != nil {
		if err := media.RetireTx(ctx, tx, s.now(), *item.videoID); err != nil {
			return err
		}
	}
	return s.audit(ctx, tx, actor, "VIDEO_READY", item.target(), itemID, 0, map[string]any{
		"title": item.Title, "asset_id": filmID, "size_bytes": film.SizeBytes, "uploaded_by": film.StartedBy, "has_sound": film.HasSound,
		"replaces": value(item.videoID), "youtube_video_id": value(item.YouTubeVideoID),
	})
}
