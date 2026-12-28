package content

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/admin"
	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// TrashEntry is a deleted series, lesson or item that can still be restored.
type TrashEntry struct {
	Kind          string    `json:"kind"` // series | lesson | item
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	Number        *int      `json:"number"`
	SeriesTitle   *string   `json:"series_title"`
	LessonCount   int       `json:"lesson_count"`
	DeletedAt     time.Time `json:"deleted_at"`
	DeletedByName string    `json:"deleted_by_name"`
	DaysLeft      int       `json:"days_left"`
	Version       int       `json:"version"`
}

// ListTrash lists what can be restored, the latest deletion first. A series
// stands for the lessons deleted with it; a lesson deleted on its own from a
// series that was deleted later appears again once that series is restored.
func (s *Service) ListTrash(ctx context.Context) ([]TrashEntry, error) {
	now := s.now()
	return collect(ctx, s.db, func(row pgx.CollectableRow) (TrashEntry, error) {
		var e TrashEntry
		err := row.Scan(&e.Kind, &e.ID, &e.Title, &e.Number, &e.SeriesTitle, &e.LessonCount, &e.DeletedAt, &e.DeletedByName, &e.Version)
		e.DaysLeft = int(math.Ceil(e.DeletedAt.Add(RestoreWindow).Sub(now).Hours() / 24))
		return e, err
	}, `
		SELECT 'series', s.id::text, s.title, NULL::int, NULL::text,
		       (SELECT count(*) FROM items i WHERE i.series_id = s.id AND i.deleted_at = s.deleted_at)::int,
		       s.deleted_at AS deleted_at, a.display_name, s.version
		  FROM series s JOIN accounts a ON a.id = s.deleted_by WHERE s.deleted_at > $1
		UNION ALL
		SELECT CASE WHEN i.series_id IS NULL THEN 'item' ELSE 'lesson' END, i.id::text, i.title, i.number, s.title, 0,
		       i.deleted_at, a.display_name, i.version
		  FROM items i JOIN accounts a ON a.id = i.deleted_by LEFT JOIN series s ON s.id = i.series_id
		 WHERE i.deleted_at > $1 AND (i.series_id IS NULL OR s.deleted_at IS NULL)
		 ORDER BY deleted_at DESC
	`, now.Add(-RestoreWindow))
}

// DeleteSeries soft-deletes a series and its live lessons with one time stamp,
// which is what brings exactly those lessons back with it (BR-G5).
func (s *Service) DeleteSeries(ctx context.Context, actor Actor, id string, version int) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		series, err := lockSeries(ctx, tx, id, version)
		if err != nil {
			return err
		}
		at := s.now().Truncate(time.Microsecond)
		lessons, err := collect(ctx, tx, pgx.RowTo[string], `SELECT id::text FROM items
			WHERE series_id = $1::uuid AND deleted_at IS NULL FOR UPDATE`, id)
		if err != nil {
			return err
		}
		// A lesson in the trash prepares nothing (005).
		if err := s.dropPendingVideos(ctx, tx, lessons...); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE items SET deleted_at = $2, deleted_by = $3::uuid, version = version + 1, updated_at = now()
			WHERE series_id = $1::uuid AND deleted_at IS NULL`, id, at, actor.AccountID)
		if err != nil {
			return fmt.Errorf("deleting the lessons: %w", err)
		}
		if err := markDeleted(ctx, tx, "series", id, at, actor); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "SERIES_DELETED", "SERIES", id, version+1,
			map[string]any{"title": series.Title, "lessons": tag.RowsAffected()})
	})
}

func (s *Service) DeleteItem(ctx context.Context, actor Actor, id string, version int) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		item, err := lockItem(ctx, tx, id, version)
		if err != nil {
			return err
		}
		if err := s.dropPendingVideos(ctx, tx, id); err != nil {
			return err
		}
		if err := markDeleted(ctx, tx, "items", id, s.now().Truncate(time.Microsecond), actor); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, item.target()+"_DELETED", item.target(), id, version+1, map[string]any{"title": item.Title})
	})
}

func markDeleted(ctx context.Context, tx pgx.Tx, table, id string, at time.Time, actor Actor) error {
	if _, err := tx.Exec(ctx, `UPDATE `+table+` SET deleted_at = $2, deleted_by = $3::uuid, version = version + 1, updated_at = now() WHERE id = $1::uuid`,
		id, at, actor.AccountID); err != nil {
		return fmt.Errorf("deleting from %s: %w", table, err)
	}
	return nil
}

type deletedRow struct {
	title, slug string
	seriesID    *string
	version     int
	at          time.Time
}

// lockDeleted reads a deleted record that is still inside the restore window.
func (s *Service) lockDeleted(ctx context.Context, tx pgx.Tx, columns, table, id string, version int) (deletedRow, error) {
	if err := knownID(id); err != nil {
		return deletedRow{}, err
	}
	row, err := one(ctx, tx, func(row pgx.CollectableRow) (deletedRow, error) {
		var d deletedRow
		err := row.Scan(&d.title, &d.slug, &d.seriesID, &d.version, &d.at)
		return d, err
	}, `SELECT title, COALESCE(slug, ''), `+columns+`, version, deleted_at FROM `+table+`
		WHERE id = $1::uuid AND deleted_at > $2 FOR UPDATE`, id, s.now().Add(-RestoreWindow))
	if err != nil {
		return deletedRow{}, err
	}
	if row.version != version {
		return deletedRow{}, ErrEditConflict
	}
	return row, nil
}

// RestoreSeries brings a series back in its previous state with the lessons
// deleted with it. If another series took its address meanwhile, it gets the
// next free one.
//
// If its playlist was imported again meanwhile, it stays where it is (004,
// FR-007).
func (s *Service) RestoreSeries(ctx context.Context, actor Actor, id string, version int) (Series, error) {
	playlistID := ""
	err := s.write(ctx, func(tx pgx.Tx) error {
		row, err := s.lockDeleted(ctx, tx, "NULL::text", "series", id, version)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(youtube_playlist_id, '') FROM series WHERE id = $1::uuid`, id).Scan(&playlistID); err != nil {
			return fmt.Errorf("reading the playlist: %w", err)
		}
		slug, err := chooseSlug(Optional[string]{}, row.slug, "سلسلة", seriesSlugTaken(ctx, tx, id))
		if err != nil {
			return err
		}
		if err := markRestored(ctx, tx, "series", id, &slug, actor); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE items SET deleted_at = NULL, deleted_by = NULL, version = version + 1, updated_at = now()
			WHERE series_id = $1::uuid AND deleted_at = $2`, id, row.at)
		if err != nil {
			return fmt.Errorf("restoring the lessons: %w", err)
		}
		return s.audit(ctx, tx, actor, "SERIES_RESTORED", "SERIES", id, version+1,
			map[string]any{"title": row.title, "lessons": tag.RowsAffected()})
	})
	if err != nil {
		return Series{}, s.nameImported(ctx, err, playlistID)
	}
	return s.GetSeries(ctx, id)
}

// RestoreItem brings one lesson or item back in its previous state. A lesson
// whose number was reused is refused: the admin renumbers the other one first.
func (s *Service) RestoreItem(ctx context.Context, actor Actor, id string, version int) (Item, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		if err := knownID(id); err != nil {
			return err
		}
		// The series is locked before the lesson, in the order a delete of the
		// series takes them.
		seriesID, err := one(ctx, tx, pgx.RowTo[*string], `SELECT series_id::text FROM items WHERE id = $1::uuid`, id)
		if err != nil {
			return err
		}
		if seriesID != nil {
			live, err := one(ctx, tx, pgx.RowTo[bool], `SELECT deleted_at IS NULL FROM series WHERE id = $1::uuid FOR SHARE`, *seriesID)
			if err != nil {
				return err
			}
			if !live {
				return ErrSeriesDeleted
			}
		}
		row, err := s.lockDeleted(ctx, tx, "series_id::text", "items", id, version)
		if err != nil {
			return err
		}
		target := "LESSON"
		var slug *string
		if row.seriesID == nil {
			target = "ITEM"
			free, err := chooseSlug(Optional[string]{}, row.slug, "مادة", itemSlugTaken(ctx, tx, id))
			if err != nil {
				return err
			}
			slug = &free
		}
		if err := markRestored(ctx, tx, "items", id, slug, actor); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, target+"_RESTORED", target, id, version+1, map[string]any{"title": row.title})
	})
	if err != nil {
		return Item{}, err
	}
	return s.GetItem(ctx, id)
}

func markRestored(ctx context.Context, tx pgx.Tx, table, id string, slug *string, actor Actor) error {
	if _, err := tx.Exec(ctx, `UPDATE `+table+` SET deleted_at = NULL, deleted_by = NULL, slug = $2, updated_by = $3::uuid,
		version = version + 1, updated_at = now() WHERE id = $1::uuid`, id, slug, actor.AccountID); err != nil {
		return fmt.Errorf("restoring in %s: %w", table, err)
	}
	return nil
}

// PurgeResult counts what one purge run removed.
type PurgeResult struct{ Series, Items, Files int }

// Purge removes content deleted longer than RestoreWindow ago, retires its
// files, and deletes the stored bytes of files retired just as long ago
// (FR-009). Files of purged content were out of use since the deletion, so
// their retirement carries that date and they go in the same run.
func (s *Service) Purge(ctx context.Context, store media.RetiredFileStore) (PurgeResult, error) {
	var result PurgeResult
	limit := s.now().Add(-RestoreWindow)
	if err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		series, err := collect(ctx, tx, pgx.RowTo[string], `SELECT id::text FROM series WHERE deleted_at <= $1 FOR UPDATE`, limit)
		if err != nil {
			return err
		}
		// An exam that nobody took goes with its series. One with attempts stays
		// without it, because the results are the students' (007, FR-037), until the
		// last of them is gone.
		if _, err := tx.Exec(ctx, `DELETE FROM exams e WHERE (e.series_id = ANY($1::uuid[]) OR e.series_id IS NULL)
			AND NOT EXISTS (SELECT 1 FROM exam_attempts a WHERE a.exam_id = e.id)`, series); err != nil {
			return fmt.Errorf("purging exams: %w", err)
		}
		items, err := collect(ctx, tx, pgx.RowTo[string], `SELECT id::text FROM items
			WHERE deleted_at <= $1 OR series_id = ANY($2::uuid[]) FOR UPDATE`, limit, series)
		if err != nil {
			return err
		}
		if len(series)+len(items) == 0 {
			return nil
		}
		assets, err := collect(ctx, tx, pgx.RowTo[string], `
			SELECT asset_id::text FROM item_attachments WHERE item_id = ANY($1::uuid[])
			UNION SELECT audio_asset_id::text FROM items WHERE id = ANY($1::uuid[]) AND audio_asset_id IS NOT NULL
			UNION SELECT video_asset_id::text FROM items WHERE id = ANY($1::uuid[]) AND video_asset_id IS NOT NULL
			UNION SELECT pending_video_asset_id::text FROM items WHERE id = ANY($1::uuid[]) AND pending_video_asset_id IS NOT NULL
			UNION SELECT cover_asset_id::text FROM series WHERE id = ANY($2::uuid[]) AND cover_asset_id IS NOT NULL
			UNION SELECT matn_asset_id::text FROM series WHERE id = ANY($2::uuid[]) AND matn_asset_id IS NOT NULL
		`, items, series)
		if err != nil {
			return err
		}
		for _, statement := range []struct {
			sql string
			ids []string
		}{{`DELETE FROM items WHERE id = ANY($1::uuid[])`, items}, {`DELETE FROM series WHERE id = ANY($1::uuid[])`, series}} {
			if _, err := tx.Exec(ctx, statement.sql, statement.ids); err != nil {
				return fmt.Errorf("purging content: %w", err)
			}
		}
		if err := media.RetireTx(ctx, tx, limit, assets...); err != nil {
			return err
		}
		result.Series, result.Items = len(series), len(items)
		return admin.WriteAuditEvent(ctx, tx, admin.AuditEvent{
			ActorRole: "SYSTEM", ActorDescriptor: "content-purge", Action: "CONTENT_PURGED", Module: admin.AuditModuleContent,
			TargetType: "CONTENT", TargetID: "all", Reason: "Deleted more than 30 days ago",
			Metadata: map[string]any{"series": series, "items": items, "files": len(assets)},
		})
	}); err != nil {
		return PurgeResult{}, err
	}
	now := s.now()
	if err := media.RetireUnattachedFiles(ctx, s.db, now); err != nil {
		return result, err
	}
	// One second past the limit, so the files retired just above are included.
	files, err := media.DeleteRetiredFiles(ctx, s.db, store, now.Add(time.Second))
	films, filmErr := media.DeleteRetiredFilms(ctx, s.db, store, now.Add(time.Second))
	result.Files = files + films
	return result, errors.Join(err, filmErr, media.DeleteFilmOriginals(ctx, s.db, store, now))
}
