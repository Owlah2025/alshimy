package content

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// Item is a lesson of a series or a standalone lecture, sermon or admonition
// (BR-C1). A lesson has SeriesID and Number; a standalone item has a type, a
// علم and an address name.
type Item struct {
	ID             string       `json:"id"`
	SeriesID       *string      `json:"series_id"`
	Number         *int         `json:"number"`
	ItemTypeID     *string      `json:"item_type_id"`
	ItemTypeName   *string      `json:"item_type_name"`
	CategoryID     *string      `json:"category_id"`
	CategoryName   *string      `json:"category_name"`
	Title          string       `json:"title"`
	Slug           *string      `json:"slug"`
	Description    string       `json:"description"`
	RecordedAt     string       `json:"recorded_at"`
	DurationSec    *int         `json:"duration_sec"`
	VideoSource    string       `json:"video_source"`
	YouTubeVideoID *string      `json:"youtube_video_id"`
	YouTubeURL     *string      `json:"youtube_url"`
	Audio          *File        `json:"audio"`
	State          State        `json:"state"`
	HiddenReason   *string      `json:"hidden_reason"`
	PublishedAt    *time.Time   `json:"published_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
	Version        int          `json:"version"`
	Attachments    []Attachment `json:"attachments"`
	// ReviewReason is what happened to the video that an admin has to look at.
	ReviewReason *string `json:"review_reason"`
	// VideoDurationSec is apart from DurationSec, the length of the sound:
	// UpdateItem writes DurationSec back, and would store one as the other.
	VideoDurationSec *int `json:"video_duration_sec"`
	// FollowsYouTube is true until an admin edits what came from YouTube.
	FollowsYouTube bool `json:"follows_youtube"`
	// Sound says where the lesson's sound comes from: its own "file", our
	// "video", or nowhere (spec 005).
	Sound *string `json:"sound"`
	// OwnVideo is our film, VideoUpload the one on its way.
	OwnVideo    *OwnVideo    `json:"own_video"`
	VideoUpload *VideoUpload `json:"video_upload"`
	// PreviousYouTubeURL is the link the lesson had before our film.
	PreviousYouTubeURL *string `json:"previous_youtube_url"`

	audioID, videoID, pendingID *string
	// videoGone: the lesson was hidden or marked because its video is gone.
	videoGone bool
}

func (i Item) target() string {
	if i.SeriesID != nil {
		return "LESSON"
	}
	return "ITEM"
}

// ItemInput is a new item or a partial edit. Number belongs to lessons; type,
// علم and slug to standalone items.
type ItemInput struct {
	Number       Optional[int]    `json:"number"`
	ItemTypeID   Optional[string] `json:"item_type_id"`
	CategoryID   Optional[string] `json:"category_id"`
	Slug         Optional[string] `json:"slug"`
	Title        Optional[string] `json:"title"`
	Description  Optional[string] `json:"description"`
	RecordedAt   Optional[string] `json:"recorded_at"`
	VideoSource  Optional[string] `json:"video_source"`
	YouTubeURL   Optional[string] `json:"youtube_url"`
	AudioAssetID Optional[string] `json:"audio_asset_id"`
	// OwnVideoAssetID names our film that another source takes away.
	OwnVideoAssetID Optional[string] `json:"own_video_asset_id"`
}

const itemSQL = `SELECT i.id::text, i.series_id::text, i.number, i.item_type_id::text, t.name, i.category_id::text, c.name,
	       i.title, i.slug, i.description, to_char(i.recorded_at, 'YYYY-MM-DD'), i.duration_sec, i.video_source,
	       i.youtube_video_id, i.audio_asset_id::text, i.state, i.hidden_reason, i.published_at, i.updated_at, i.version,
	       i.review_reason, v.duration_sec, NOT i.locally_edited, i.video_gone,
	       i.video_asset_id::text, i.pending_video_asset_id::text, i.previous_youtube_video_id
	  FROM items i LEFT JOIN item_types t ON t.id = i.item_type_id LEFT JOIN categories c ON c.id = i.category_id
	  LEFT JOIN youtube_videos v ON v.youtube_video_id = i.youtube_video_id `

func scanItem(row pgx.CollectableRow) (Item, error) {
	var i Item
	err := row.Scan(&i.ID, &i.SeriesID, &i.Number, &i.ItemTypeID, &i.ItemTypeName, &i.CategoryID, &i.CategoryName,
		&i.Title, &i.Slug, &i.Description, &i.RecordedAt, &i.DurationSec, &i.VideoSource,
		&i.YouTubeVideoID, &i.audioID, &i.State, &i.HiddenReason, &i.PublishedAt, &i.UpdatedAt, &i.Version,
		&i.ReviewReason, &i.VideoDurationSec, &i.FollowsYouTube, &i.videoGone,
		&i.videoID, &i.pendingID, &i.PreviousYouTubeURL)
	for _, link := range []struct {
		videoID *string
		url     **string
	}{{i.YouTubeVideoID, &i.YouTubeURL}, {i.PreviousYouTubeURL, &i.PreviousYouTubeURL}} {
		if link.videoID != nil {
			address := YouTubeURL(*link.videoID)
			*link.url = &address
		}
	}
	i.Attachments = []Attachment{}
	return i, err
}

// items reads items with their files, their films and their attachments.
func (s *Service) items(ctx context.Context, db querier, where string, args ...any) ([]Item, error) {
	items, err := collect(ctx, db, scanItem, itemSQL+`WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(items))
	assets := make([]*string, 0, len(items))
	for n, item := range items {
		ids[n] = item.ID
		assets = append(assets, item.audioID)
	}
	attachments, err := collect(ctx, db, scanAttachment, attachmentSQL+`WHERE item_id = ANY($1::uuid[]) ORDER BY sort_order, created_at, id`, ids)
	if err != nil {
		return nil, err
	}
	for n := range attachments {
		assets = append(assets, &attachments[n].assetID)
	}
	files, err := s.files(ctx, db, assets...)
	if err != nil {
		return nil, err
	}
	byItem := map[string][]Attachment{}
	for _, a := range attachments {
		a.File = files.get(&a.assetID)
		byItem[a.ItemID] = append(byItem[a.ItemID], a)
	}
	for n := range items {
		items[n].Audio = files.get(items[n].audioID)
		if own := byItem[items[n].ID]; own != nil {
			items[n].Attachments = own
		}
	}
	return items, s.addVideos(ctx, db, items)
}

func (s *Service) GetItem(ctx context.Context, id string) (Item, error) {
	if err := knownID(id); err != nil {
		return Item{}, err
	}
	items, err := s.items(ctx, s.db, `i.id = $1::uuid AND i.deleted_at IS NULL`, id)
	if err != nil {
		return Item{}, err
	}
	if len(items) == 0 {
		return Item{}, ErrNotFound
	}
	return items[0], nil
}

// ItemPageSize is how many standalone items one page of the admin list holds.
const ItemPageSize = 50

type ItemFilter struct {
	ItemTypeID, CategoryID, State string
	Page                          int
}

// ListStandalone lists live standalone items, newest first, and how many match.
func (s *Service) ListStandalone(ctx context.Context, filter ItemFilter) ([]Item, int, error) {
	const where = `i.series_id IS NULL AND i.deleted_at IS NULL
		AND ($1 = '' OR i.item_type_id::text = $1) AND ($2 = '' OR i.category_id::text = $2) AND ($3 = '' OR i.state = $3)`
	var total int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM items i WHERE `+where, filter.ItemTypeID, filter.CategoryID, filter.State).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting items: %w", err)
	}
	items, err := s.items(ctx, s.db, where+` ORDER BY i.recorded_at DESC, i.created_at DESC, i.id LIMIT $4 OFFSET $5`,
		filter.ItemTypeID, filter.CategoryID, filter.State, ItemPageSize, max(filter.Page-1, 0)*ItemPageSize)
	return items, total, err
}

const maxLessonNumber = 100000

// apply merges an edit into the item and checks every field but the slug and
// the audio file, which need the transaction.
func (input ItemInput) apply(item *Item, creating bool) (err error) {
	lesson := item.SeriesID != nil
	if input.Title.Set || creating {
		if item.Title, err = requiredText("title", input.Title.Value, maxTitle); err != nil {
			return err
		}
	}
	if input.Description.Set {
		if item.Description, err = description(input.Description.Value); err != nil {
			return err
		}
	}
	if input.RecordedAt.Set || creating {
		if input.RecordedAt.Value == "" {
			return &FieldError{"recorded_at", CodeRequired}
		}
		date, err := time.Parse(time.DateOnly, input.RecordedAt.Value)
		if err != nil || date.Year() < 1900 || date.Year() > 2200 {
			return &FieldError{"recorded_at", CodeInvalid}
		}
		item.RecordedAt = input.RecordedAt.Value
	}
	if input.Number.Set || (creating && lesson) {
		if !lesson {
			return &FieldError{"number", CodeInvalid}
		}
		if !input.Number.Set || input.Number.Null {
			return &FieldError{"number", CodeRequired}
		}
		if input.Number.Value < 0 || input.Number.Value > maxLessonNumber {
			return &FieldError{"number", CodeInvalid}
		}
		number := input.Number.Value
		item.Number = &number
	}
	for _, reference := range []struct {
		field  string
		value  Optional[string]
		target **string
	}{{"item_type_id", input.ItemTypeID, &item.ItemTypeID}, {"category_id", input.CategoryID, &item.CategoryID}} {
		if !reference.value.Set && (lesson || !creating) {
			continue
		}
		if lesson {
			return &FieldError{reference.field, CodeInvalid}
		}
		if err := validID(reference.field, reference.value.Value); err != nil {
			return err
		}
		id := reference.value.Value
		*reference.target = &id
	}
	if lesson && input.Slug.Set {
		return &FieldError{"slug", CodeInvalid}
	}
	return input.applyVideo(item)
}

// applyVideo holds BR-C4: one source per item. Our film comes into a lesson when
// it is ready and never by a form, which can only keep it or take it away.
// Choosing none clears the stored link.
func (input ItemInput) applyVideo(item *Item) error {
	source := item.VideoSource
	if input.VideoSource.Set {
		source = input.VideoSource.Value
	}
	switch source {
	case "none", "youtube":
	case ownVideo:
		if item.VideoSource != ownVideo {
			return &FieldError{"video_source", CodeOwnVideoNotReady}
		}
		if input.YouTubeURL.Set {
			return ErrEditConflict
		}
		return nil
	default:
		return &FieldError{"video_source", CodeInvalid}
	}
	// A form that was opened before our film arrived knows nothing of it and may
	// not take it away unseen (spec 005, FR-022).
	if item.VideoSource == ownVideo && input.OwnVideoAssetID.Value != value(item.videoID) {
		return ErrEditConflict
	}
	item.VideoSource, item.videoID, item.PreviousYouTubeURL = source, nil, nil
	if source == "none" {
		item.YouTubeVideoID = nil
		return nil
	}
	if input.YouTubeURL.Set {
		if strings.TrimSpace(input.YouTubeURL.Value) == "" {
			return &FieldError{"youtube_url", CodeRequired}
		}
		id, err := ParseYouTubeID(input.YouTubeURL.Value)
		if err != nil {
			return &FieldError{"youtube_url", CodeNotYouTube}
		}
		item.YouTubeVideoID = &id
	}
	if item.YouTubeVideoID == nil {
		return &FieldError{"youtube_url", CodeRequired}
	}
	return nil
}

func itemSlugTaken(ctx context.Context, tx pgx.Tx, exceptID string) func(string) (bool, error) {
	return func(slug string) (bool, error) {
		return exists(ctx, tx, `SELECT 1 FROM items WHERE slug = $1 AND series_id IS NULL AND deleted_at IS NULL AND id::text <> $2`, slug, exceptID)
	}
}

// CreateLesson adds a draft lesson to a live series.
func (s *Service) CreateLesson(ctx context.Context, actor Actor, seriesID string, input ItemInput) (Item, error) {
	if err := knownID(seriesID); err != nil {
		return Item{}, err
	}
	return s.createItem(ctx, actor, Item{SeriesID: &seriesID}, input)
}

// CreateStandalone adds a draft standalone item.
func (s *Service) CreateStandalone(ctx context.Context, actor Actor, input ItemInput) (Item, error) {
	return s.createItem(ctx, actor, Item{}, input)
}

func (s *Service) createItem(ctx context.Context, actor Actor, item Item, input ItemInput) (Item, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		if item.SeriesID != nil {
			// Deleting the series locks this row, so a lesson cannot slip into a
			// series that is being deleted.
			if _, err := one(ctx, tx, pgx.RowTo[string], `SELECT id::text FROM series WHERE id = $1::uuid AND deleted_at IS NULL FOR SHARE`, *item.SeriesID); err != nil {
				return err
			}
		}
		item.VideoSource = "none"
		if err := input.apply(&item, true); err != nil {
			return err
		}
		if item.SeriesID == nil {
			slug, err := chooseSlug(input.Slug, item.Title, "مادة", itemSlugTaken(ctx, tx, ""))
			if err != nil {
				return err
			}
			item.Slug = &slug
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO items (series_id, number, item_type_id, category_id, title, slug, description, recorded_at,
			                   video_source, youtube_video_id, locally_edited, created_by, updated_by)
			VALUES ($1::uuid, $2, $3::uuid, $4::uuid, $5, $6, $7, $8::date, $9, $10, true, $11::uuid, $11::uuid)
			RETURNING id::text
		`, item.SeriesID, item.Number, item.ItemTypeID, item.CategoryID, item.Title, item.Slug, item.Description,
			item.RecordedAt, item.VideoSource, item.YouTubeVideoID, actor.AccountID).Scan(&item.ID); err != nil {
			return fmt.Errorf("creating item: %w", err)
		}
		audio, err := s.swapFile(ctx, tx, actor, "audio_asset_id", nil, input.AudioAssetID, media.KindAudio, ownerItemAudio, item.ID)
		if err != nil {
			return err
		}
		if audio.changed {
			if _, err := tx.Exec(ctx, `UPDATE items SET audio_asset_id = $2::uuid, duration_sec = $3 WHERE id = $1::uuid`, item.ID, audio.id, audio.duration); err != nil {
				return fmt.Errorf("storing the audio: %w", err)
			}
		}
		if err := choseVideo(ctx, tx, item); err != nil {
			return err
		}
		metadata := map[string]any{"title": item.Title}
		if item.SeriesID != nil {
			metadata["series_id"], metadata["number"] = *item.SeriesID, *item.Number
		}
		return s.audit(ctx, tx, actor, item.target()+"_CREATED", item.target(), item.ID, 1, metadata)
	})
	if err != nil {
		return Item{}, err
	}
	return s.GetItem(ctx, item.ID)
}

// lockLiveItem reads a live item for a change that no version guards: what
// happens to the film on its way is no edit of the lesson.
func lockLiveItem(ctx context.Context, tx pgx.Tx, id string) (Item, error) {
	if err := knownID(id); err != nil {
		return Item{}, err
	}
	return one(ctx, tx, scanItem, itemSQL+`WHERE i.id = $1::uuid AND i.deleted_at IS NULL FOR UPDATE OF i`, id)
}

// lockItem reads a live item for a change and refuses a stale version.
func lockItem(ctx context.Context, tx pgx.Tx, id string, version int) (Item, error) {
	item, err := lockLiveItem(ctx, tx, id)
	if err != nil {
		return Item{}, err
	}
	if item.Version != version {
		return Item{}, ErrEditConflict
	}
	return item, nil
}

// lockSeriesOfItem holds the series of a lesson as it is until the end of the
// transaction. A lesson never changes its series, and a lecture has none.
func lockSeriesOfItem(ctx context.Context, tx pgx.Tx, id string) error {
	if err := knownID(id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM series WHERE id = (SELECT series_id FROM items WHERE id = $1::uuid) FOR SHARE`, id); err != nil {
		return fmt.Errorf("locking the series of a lesson: %w", err)
	}
	return nil
}

func (s *Service) UpdateItem(ctx context.Context, actor Actor, id string, version int, input ItemInput) (Item, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		if input.VideoSource.Set || input.YouTubeURL.Set {
			// The sync looks which videos the lessons have before it adds one, so it
			// and a change of video wait for each other: here at the series, before
			// the lesson is locked, as the sync does.
			if err := lockSeriesOfItem(ctx, tx, id); err != nil {
				return err
			}
		}
		before, err := lockItem(ctx, tx, id, version)
		if err != nil {
			return err
		}
		after := before
		if err := input.apply(&after, false); err != nil {
			return err
		}
		if input.Slug.Set {
			slug, err := chooseSlug(input.Slug, after.Title, "مادة", itemSlugTaken(ctx, tx, id))
			if err != nil {
				return err
			}
			after.Slug = &slug
		}
		audio, err := s.swapFile(ctx, tx, actor, "audio_asset_id", before.audioID, input.AudioAssetID, media.KindAudio, ownerItemAudio, id)
		if err != nil {
			return err
		}
		if audio.changed {
			after.audioID, after.DurationSec = audio.id, audio.duration
		}
		after.followAdmin(before)
		// Taking the last playable medium off a published lesson is refused, as
		// publishing it without one is (BR-C3).
		if after.State == StatePublished && after.VideoSource == "none" && after.audioID == nil {
			return ErrNoPlayableMedia
		}
		if _, err := tx.Exec(ctx, `
			UPDATE items SET number = $2, item_type_id = $3::uuid, category_id = $4::uuid, title = $5, slug = $6, description = $7,
			       recorded_at = $8::date, video_source = $9, youtube_video_id = $10, audio_asset_id = $11::uuid, duration_sec = $12,
			       locally_edited = $14, review_reason = $15, video_gone = $16, updated_by = $13::uuid, updated_at = now(), version = version + 1,
			       video_asset_id = $17::uuid, previous_youtube_video_id = CASE WHEN $9 = 'r2' THEN previous_youtube_video_id END
			 WHERE id = $1::uuid
		`, id, after.Number, after.ItemTypeID, after.CategoryID, after.Title, after.Slug, after.Description, after.RecordedAt,
			after.VideoSource, after.YouTubeVideoID, after.audioID, after.DurationSec, actor.AccountID,
			!after.FollowsYouTube, after.ReviewReason, after.videoGone, after.videoID); err != nil {
			return fmt.Errorf("updating item: %w", err)
		}
		if before.videoID != nil && after.videoID == nil {
			// The film goes with its sound, 30 days from now (FR-018, FR-033).
			if err := media.RetireTx(ctx, tx, s.now(), *before.videoID); err != nil {
				return err
			}
		}
		if value(after.YouTubeVideoID) != value(before.YouTubeVideoID) {
			if err := choseVideo(ctx, tx, after); err != nil {
				return err
			}
		}
		diff := changes{}
		diff.add("title", before.Title, after.Title)
		diff.add("slug", value(before.Slug), value(after.Slug))
		diff.text("description", before.Description, after.Description)
		diff.add("recorded_at", before.RecordedAt, after.RecordedAt)
		diff.add("item_type_id", value(before.ItemTypeID), value(after.ItemTypeID))
		diff.add("category_id", value(before.CategoryID), value(after.CategoryID))
		diff.add("video_source", before.VideoSource, after.VideoSource)
		diff.add("youtube_video_id", value(before.YouTubeVideoID), value(after.YouTubeVideoID))
		diff.add("video_asset_id", value(before.videoID), value(after.videoID))
		diff.add("audio_asset_id", value(before.audioID), value(after.audioID))
		if before.Number != nil {
			diff.add("number", *before.Number, *after.Number)
		}
		return s.audit(ctx, tx, actor, before.target()+"_UPDATED", before.target(), id, version+1, map[string]any{"changes": diff})
	})
	if err != nil {
		return Item{}, err
	}
	return s.GetItem(ctx, id)
}

// followAdmin records what an admin's edit means for the video (data-model.md):
// a text, a date or a video of their own is never replaced by YouTube's, and
// another video, or none, ends what was said about the one before.
func (i *Item) followAdmin(before Item) {
	otherVideo := value(i.YouTubeVideoID) != value(before.YouTubeVideoID)
	if otherVideo || i.Title != before.Title || i.Description != before.Description || i.RecordedAt != before.RecordedAt {
		i.FollowsYouTube = false
	}
	if otherVideo {
		i.ReviewReason, i.videoGone = nil, false
	}
}

func (s *Service) SetItemState(ctx context.Context, actor Actor, id string, version int, to State) (Item, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		before, err := lockItem(ctx, tx, id, version)
		if err != nil || before.State == to {
			return err
		}
		if err := checkTransition(before.State, to); err != nil {
			return err
		}
		if to == StatePublished && before.VideoSource == "none" && before.audioID == nil {
			return ErrNoPlayableMedia
		}
		if err := setState(ctx, tx, "items", id, to, actor); err != nil {
			return err
		}
		// The admin decided, so there is nothing left to look at (FR-017).
		if _, err := tx.Exec(ctx, `UPDATE items SET review_reason = NULL WHERE id = $1::uuid`, id); err != nil {
			return fmt.Errorf("clearing the review: %w", err)
		}
		return s.audit(ctx, tx, actor, before.target()+"_"+stateActions[to], before.target(), id, version+1,
			map[string]any{"title": before.Title, "from": before.State, "to": to})
	})
	if err != nil {
		return Item{}, err
	}
	return s.GetItem(ctx, id)
}

// VersionedID names a record and the version the admin saw.
type VersionedID struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}

// SwapLessons exchanges the numbers of two lessons of one series.
func (s *Service) SwapLessons(ctx context.Context, actor Actor, seriesID string, a, b VersionedID) (Series, error) {
	if a.ID == b.ID {
		return Series{}, &FieldError{"b", CodeInvalid}
	}
	err := s.write(ctx, func(tx pgx.Tx) error {
		// Whoever locks several lessons of a series holds the series first.
		if err := lockSeriesOfItem(ctx, tx, a.ID); err != nil {
			return err
		}
		// Lock in id order, so two swaps of the same pair cannot deadlock.
		first, second := a, b
		if second.ID < first.ID {
			first, second = second, first
		}
		one, err := lockItem(ctx, tx, first.ID, first.Version)
		if err != nil {
			return err
		}
		two, err := lockItem(ctx, tx, second.ID, second.Version)
		if err != nil {
			return err
		}
		if value(one.SeriesID) != seriesID || value(two.SeriesID) != seriesID {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `SET CONSTRAINTS items_lesson_number_unique DEFERRED`); err != nil {
			return fmt.Errorf("deferring the lesson number check: %w", err)
		}
		for _, move := range []struct {
			item Item
			to   int
		}{{one, *two.Number}, {two, *one.Number}} {
			if _, err := tx.Exec(ctx, `UPDATE items SET number = $2, updated_by = $3::uuid, updated_at = now(), version = version + 1 WHERE id = $1::uuid`,
				move.item.ID, move.to, actor.AccountID); err != nil {
				return fmt.Errorf("swapping lesson numbers: %w", err)
			}
			if err := s.audit(ctx, tx, actor, "LESSON_UPDATED", "LESSON", move.item.ID, move.item.Version+1,
				map[string]any{"changes": map[string]any{"number": []int{*move.item.Number, move.to}}, "swap": true}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Series{}, err
	}
	return s.GetSeries(ctx, seriesID)
}
