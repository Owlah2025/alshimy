package content

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// Owner kinds a media file is bound to (data-model.md).
const (
	ownerSeriesCover    = "series_cover"
	ownerSeriesMatn     = "series_matn"
	ownerItemAudio      = "item_audio"
	ownerItemAttachment = "item_attachment"
)

// File is an attached file as the admin area shows it. URL is the public
// address; it appears only in admin answers until the owner is published
// (FR-014).
type File struct {
	AssetID     string  `json:"asset_id"`
	Filename    *string `json:"filename"`
	ContentType string  `json:"content_type"`
	SizeBytes   int64   `json:"size_bytes"`
	DurationSec *int    `json:"duration_sec"`
	URL         *string `json:"url"`
}

type Series struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Slug         string  `json:"slug"`
	Description  string  `json:"description"`
	CategoryID   string  `json:"category_id"`
	CategoryName string  `json:"category_name"`
	Status       string  `json:"status"`
	AwardType    string  `json:"award_type"`
	State        State   `json:"state"`
	HiddenReason *string `json:"hidden_reason"`
	SyncEnabled  bool    `json:"sync_enabled"`
	// SyncProblem is why the last sync failed, or null.
	SyncProblem *string `json:"sync_problem"`
	// NeedsReview is how many of its lessons have a ReviewReason.
	NeedsReview int `json:"needs_review"`
	// MissingHeld: so many videos are missing that an admin is asked first.
	MissingHeld          bool       `json:"missing_held"`
	PublishedAt          *time.Time `json:"published_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
	Version              int        `json:"version"`
	LessonCount          int        `json:"lesson_count"`
	PublishedLessonCount int        `json:"published_lesson_count"`
	LastLessonOn         *string    `json:"last_lesson_on"`
	// Set only when one series is read.
	Cover   *File          `json:"cover"`
	Matn    *File          `json:"matn"`
	Lessons []Item         `json:"lessons,omitempty"`
	YouTube *SeriesYouTube `json:"youtube"`
	Missing *MissingVideos `json:"missing"`

	coverID, matnID, playlistID *string
	syncFromEnd                 bool
	lastSyncedAt, syncNextAt    *time.Time
	missingHeldAt               *time.Time
}

type SeriesInput struct {
	Title        Optional[string] `json:"title"`
	Slug         Optional[string] `json:"slug"`
	Description  Optional[string] `json:"description"`
	CategoryID   Optional[string] `json:"category_id"`
	Status       Optional[string] `json:"status"`
	AwardType    Optional[string] `json:"award_type"`
	CoverAssetID Optional[string] `json:"cover_asset_id"`
	MatnAssetID  Optional[string] `json:"matn_asset_id"`
	// Only for a series that was imported (spec 004).
	SyncEnabled Optional[bool] `json:"sync_enabled"`
	SyncFromEnd Optional[bool] `json:"sync_from_end"`
}

type SeriesFilter struct{ State, CategoryID, Query string }

const seriesSQL = `SELECT s.id::text, s.title, s.slug, s.description, s.category_id::text, c.name, s.status,
	       s.award_type, s.state, s.hidden_reason, s.sync_enabled, s.sync_problem, s.published_at, s.updated_at, s.version,
	       l.total, l.published, l.last_on, s.cover_asset_id::text, s.matn_asset_id::text,
	       s.youtube_playlist_id, s.sync_from_end, s.last_synced_at, s.sync_next_at, l.review, s.missing_held_at
	  FROM series s JOIN categories c ON c.id = s.category_id
	 CROSS JOIN LATERAL (
		SELECT count(*)::int AS total, count(*) FILTER (WHERE state = 'published')::int AS published,
		       to_char(max(recorded_at), 'YYYY-MM-DD') AS last_on, count(review_reason)::int AS review
		  FROM items WHERE series_id = s.id AND deleted_at IS NULL) l `

func scanSeries(row pgx.CollectableRow) (Series, error) {
	var s Series
	err := row.Scan(&s.ID, &s.Title, &s.Slug, &s.Description, &s.CategoryID, &s.CategoryName, &s.Status,
		&s.AwardType, &s.State, &s.HiddenReason, &s.SyncEnabled, &s.SyncProblem, &s.PublishedAt, &s.UpdatedAt, &s.Version,
		&s.LessonCount, &s.PublishedLessonCount, &s.LastLessonOn, &s.coverID, &s.matnID,
		&s.playlistID, &s.syncFromEnd, &s.lastSyncedAt, &s.syncNextAt, &s.NeedsReview, &s.missingHeldAt)
	s.MissingHeld = s.missingHeldAt != nil
	return s, err
}

// ListSeries lists live series, the most recently changed first.
func (s *Service) ListSeries(ctx context.Context, filter SeriesFilter) ([]Series, error) {
	return collect(ctx, s.db, scanSeries, seriesSQL+`
		WHERE s.deleted_at IS NULL
		  AND ($1 = '' OR s.state = $1) AND ($2 = '' OR s.category_id::text = $2)
		  AND ($3 = '' OR s.title ILIKE '%' || $3 || '%')
		ORDER BY s.updated_at DESC, s.id`, filter.State, filter.CategoryID, escapeLike(filter.Query))
}

func escapeLike(query string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(query))
}

// GetSeries reads one live series with its files and its lessons in number
// order.
func (s *Service) GetSeries(ctx context.Context, id string) (Series, error) {
	if err := knownID(id); err != nil {
		return Series{}, err
	}
	series, err := one(ctx, s.db, scanSeries, seriesSQL+`WHERE s.id = $1::uuid AND s.deleted_at IS NULL`, id)
	if err != nil {
		return Series{}, err
	}
	if series.Lessons, err = s.items(ctx, s.db, `i.series_id = $1::uuid AND i.deleted_at IS NULL ORDER BY i.number`, id); err != nil {
		return Series{}, err
	}
	files, err := s.files(ctx, s.db, series.coverID, series.matnID)
	if err != nil {
		return Series{}, err
	}
	series.Cover, series.Matn = files.get(series.coverID), files.get(series.matnID)
	if series.YouTube, err = s.seriesYouTube(ctx, series); err != nil {
		return Series{}, err
	}
	if series.Missing, err = s.missingVideos(ctx, series); err != nil {
		return Series{}, err
	}
	return series, nil
}

func seriesSlugTaken(ctx context.Context, tx pgx.Tx, exceptID string) func(string) (bool, error) {
	return func(slug string) (bool, error) {
		return exists(ctx, tx, `SELECT 1 FROM series WHERE slug = $1 AND deleted_at IS NULL AND id::text <> $2`, slug, exceptID)
	}
}

func oneOf(field string, value Optional[string], target *string, allowed ...string) error {
	if !value.Set {
		return nil
	}
	for _, candidate := range allowed {
		if value.Value == candidate {
			*target = candidate
			return nil
		}
	}
	return &FieldError{field, CodeInvalid}
}

// apply merges an edit into the series and checks every field but the files.
func (input SeriesInput) apply(series *Series, creating bool) (err error) {
	if input.Title.Set || creating {
		if series.Title, err = requiredText("title", input.Title.Value, maxTitle); err != nil {
			return err
		}
	}
	if input.Description.Set {
		if series.Description, err = description(input.Description.Value); err != nil {
			return err
		}
	}
	if input.CategoryID.Set || creating {
		if err := validID("category_id", input.CategoryID.Value); err != nil {
			return err
		}
		series.CategoryID = input.CategoryID.Value
	}
	if err := oneOf("status", input.Status, &series.Status, "ongoing", "completed"); err != nil {
		return err
	}
	if err := input.applySync(series); err != nil {
		return err
	}
	return oneOf("award_type", input.AwardType, &series.AwardType, "none", "certificate", "ijazah")
}

func (s *Service) CreateSeries(ctx context.Context, actor Actor, input SeriesInput) (Series, error) {
	var id string
	err := s.write(ctx, func(tx pgx.Tx) error {
		series := Series{Status: "ongoing", AwardType: "none"}
		if err := input.apply(&series, true); err != nil {
			return err
		}
		slug, err := chooseSlug(input.Slug, series.Title, "سلسلة", seriesSlugTaken(ctx, tx, ""))
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO series (title, slug, description, category_id, status, award_type, created_by, updated_by)
			VALUES ($1, $2, $3, $4::uuid, $5, $6, $7::uuid, $7::uuid) RETURNING id::text
		`, series.Title, slug, series.Description, series.CategoryID, series.Status, series.AwardType, actor.AccountID).Scan(&id); err != nil {
			return fmt.Errorf("creating series: %w", err)
		}
		cover, err := s.swapFile(ctx, tx, actor, "cover_asset_id", nil, input.CoverAssetID, media.KindImage, ownerSeriesCover, id)
		if err != nil {
			return err
		}
		matn, err := s.swapFile(ctx, tx, actor, "matn_asset_id", nil, input.MatnAssetID, media.KindDocument, ownerSeriesMatn, id)
		if err != nil {
			return err
		}
		if cover.id != nil || matn.id != nil {
			if _, err := tx.Exec(ctx, `UPDATE series SET cover_asset_id = $2::uuid, matn_asset_id = $3::uuid WHERE id = $1::uuid`, id, cover.id, matn.id); err != nil {
				return fmt.Errorf("storing series files: %w", err)
			}
		}
		return s.audit(ctx, tx, actor, "SERIES_CREATED", "SERIES", id, 1, map[string]any{"title": series.Title, "slug": slug})
	})
	if err != nil {
		return Series{}, err
	}
	return s.GetSeries(ctx, id)
}

// lockSeries reads a live series for a change and refuses a stale version.
func lockSeries(ctx context.Context, tx pgx.Tx, id string, version int) (Series, error) {
	if err := knownID(id); err != nil {
		return Series{}, err
	}
	series, err := one(ctx, tx, scanSeries, seriesSQL+`WHERE s.id = $1::uuid AND s.deleted_at IS NULL FOR UPDATE OF s`, id)
	if err != nil {
		return Series{}, err
	}
	if series.Version != version {
		return Series{}, ErrEditConflict
	}
	return series, nil
}

func (s *Service) UpdateSeries(ctx context.Context, actor Actor, id string, version int, input SeriesInput) (Series, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		before, err := lockSeries(ctx, tx, id, version)
		if err != nil {
			return err
		}
		after := before
		if err := input.apply(&after, false); err != nil {
			return err
		}
		// A new title keeps the address, so links to it stay valid; the admin
		// changes the address on its own (FR-003).
		if input.Slug.Set {
			if after.Slug, err = chooseSlug(input.Slug, after.Title, "سلسلة", seriesSlugTaken(ctx, tx, id)); err != nil {
				return err
			}
		}
		cover, err := s.swapFile(ctx, tx, actor, "cover_asset_id", before.coverID, input.CoverAssetID, media.KindImage, ownerSeriesCover, id)
		if err != nil {
			return err
		}
		matn, err := s.swapFile(ctx, tx, actor, "matn_asset_id", before.matnID, input.MatnAssetID, media.KindDocument, ownerSeriesMatn, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE series SET title = $2, slug = $3, description = $4, category_id = $5::uuid, status = $6, award_type = $7,
			       cover_asset_id = $8::uuid, matn_asset_id = $9::uuid, updated_by = $10::uuid, updated_at = now(), version = version + 1
			 WHERE id = $1::uuid
		`, id, after.Title, after.Slug, after.Description, after.CategoryID, after.Status, after.AwardType, cover.id, matn.id, actor.AccountID); err != nil {
			return fmt.Errorf("updating series: %w", err)
		}
		if err := s.changeSync(ctx, tx, before, after); err != nil {
			return err
		}
		sync := changes{}
		sync.add("sync_enabled", before.SyncEnabled, after.SyncEnabled)
		sync.add("sync_from_end", before.syncFromEnd, after.syncFromEnd)
		if len(sync) > 0 {
			if err := s.audit(ctx, tx, actor, "SERIES_SYNC_CHANGED", "SERIES", id, version+1, map[string]any{"changes": sync}); err != nil {
				return err
			}
		}
		diff := changes{}
		diff.add("title", before.Title, after.Title)
		diff.add("slug", before.Slug, after.Slug)
		diff.text("description", before.Description, after.Description)
		diff.add("category_id", before.CategoryID, after.CategoryID)
		diff.add("status", before.Status, after.Status)
		diff.add("award_type", before.AwardType, after.AwardType)
		diff.add("cover_asset_id", value(before.coverID), value(cover.id))
		diff.add("matn_asset_id", value(before.matnID), value(matn.id))
		if len(sync) > 0 && len(diff) == 0 {
			return nil
		}
		return s.audit(ctx, tx, actor, "SERIES_UPDATED", "SERIES", id, version+1, map[string]any{"changes": diff})
	})
	if err != nil {
		return Series{}, err
	}
	return s.GetSeries(ctx, id)
}

func (s *Service) SetSeriesState(ctx context.Context, actor Actor, id string, version int, to State) (Series, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		before, err := lockSeries(ctx, tx, id, version)
		if err != nil || before.State == to {
			return err
		}
		if err := checkTransition(before.State, to); err != nil {
			return err
		}
		if err := setState(ctx, tx, "series", id, to, actor); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "SERIES_"+stateActions[to], "SERIES", id, version+1,
			map[string]any{"title": before.Title, "from": before.State, "to": to})
	})
	if err != nil {
		return Series{}, err
	}
	return s.GetSeries(ctx, id)
}

func setState(ctx context.Context, tx pgx.Tx, table, id string, to State, actor Actor) error {
	var reason *string
	if to == StateHidden {
		manual := HiddenManual
		reason = &manual
	}
	if _, err := tx.Exec(ctx, `
		UPDATE `+table+` SET state = $2, hidden_reason = $3,
		       published_at = CASE WHEN $2 = 'published' THEN COALESCE(published_at, now()) ELSE published_at END,
		       updated_by = $4::uuid, updated_at = now(), version = version + 1
		 WHERE id = $1::uuid
	`, id, string(to), reason, actor.AccountID); err != nil {
		return fmt.Errorf("changing the state in %s: %w", table, err)
	}
	return nil
}

func value(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
