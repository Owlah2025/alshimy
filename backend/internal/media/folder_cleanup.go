package media

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// retiredFilm is a film whose files may go. version is empty when its original
// is gone already.
type retiredFilm struct{ asset, folder, key, version string }

// DeleteRetiredFilms deletes everything of the films that were taken out of use:
// the folder with all that any try has written, its stored copies at Cloudflare
// and the original (spec 005, FR-033, FR-034). A film that was ready is kept for
// RetiredFileRetention, one that never was goes at once. It returns how many are
// finished. A film counts as deleted only when all of it is confirmed gone; until
// then the next run tries again, and none holds up the others.
//
// A film somebody works on waits: only a claim lets anything be written to its
// folder, and a retired film gets no new one. The original of an upload that was
// never finished belongs to the clean-up of uploads, which knows how to find it.
func DeleteRetiredFilms(ctx context.Context, pool *pgxpool.Pool, store RetiredFileStore, now time.Time) (int, error) {
	rows, err := pool.Query(ctx, `
		SELECT ma.id::text, 'media/' || v.id || '/', v.storage_object_key,
		       CASE WHEN ma.original_deleted_at IS NULL AND NOT starts_with(v.storage_object_version, 'pending:')
		            THEN v.storage_object_version ELSE '' END
		  FROM media_assets ma
		  JOIN media_asset_versions v ON v.logical_asset_id = ma.id
		  LEFT JOIN upload_intents ui ON ui.asset_version_id = v.id
		 WHERE ma.kind = 'VIDEO' AND ma.files_deleted_at IS NULL
		   AND ma.retired_at < CASE WHEN v.state = 'READY' THEN $1::timestamptz ELSE $2::timestamptz END
		   AND COALESCE(v.work_lease_expires_at <= now(), true)
		   AND (ui.completed_at IS NOT NULL OR COALESCE(ui.multipart_verification_lease <= now(), true))
		   AND (NOT starts_with(v.storage_object_version, 'pending:') OR ui.multipart_status = 'ABORTED')
		 ORDER BY ma.retired_at, ma.id
	`, now.Add(-RetiredFileRetention), now)
	if err != nil {
		return 0, fmt.Errorf("listing retired films: %w", err)
	}
	films, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (retiredFilm, error) {
		var f retiredFilm
		err := row.Scan(&f.asset, &f.folder, &f.key, &f.version)
		return f, err
	})
	if err != nil {
		return 0, fmt.Errorf("listing retired films: %w", err)
	}
	if len(films) == 0 {
		return 0, nil
	}
	folders := make([]string, len(films))
	of := make(map[string]retiredFilm, len(films))
	for i, film := range films {
		folders[i], of[film.folder] = film.folder, film
	}
	// Cloudflare takes many folders in one request, so they go together.
	gone, err := store.DeletePublicFolders(ctx, folders...)
	var failures []error
	if err != nil {
		failures = append(failures, fmt.Errorf("deleting the folders of retired films: %w", err))
	}
	done := 0
	for _, folder := range gone {
		film := of[folder]
		if film.version != "" {
			if err := store.DeleteMultipartObject(ctx, film.key, film.version); err != nil {
				failures = append(failures, err)
				continue
			}
		}
		if _, err := pool.Exec(ctx, `
			UPDATE media_assets SET files_deleted_at = $2, original_deleted_at = COALESCE(original_deleted_at, $2) WHERE id = $1::uuid
		`, film.asset, now); err != nil {
			failures = append(failures, fmt.Errorf("recording a deleted film: %w", err))
			continue
		}
		done++
	}
	return done, errors.Join(failures...)
}

// DeleteFilmOriginals deletes the originals of films that have been ready for
// FilmOriginalRetention (FR-035). The film plays on from its folder. A film that
// was taken out of use loses its original by the same date.
func DeleteFilmOriginals(ctx context.Context, pool *pgxpool.Pool, store RetiredFileStore, now time.Time) error {
	rows, err := pool.Query(ctx, `
		SELECT ma.id::text, '', v.storage_object_key, v.storage_object_version
		  FROM media_assets ma
		  JOIN media_asset_versions v ON v.logical_asset_id = ma.id
		  JOIN processing_attempts made ON made.id = v.successful_processing_attempt_id
		 WHERE ma.kind = 'VIDEO' AND v.state = 'READY' AND ma.original_deleted_at IS NULL AND ma.files_deleted_at IS NULL
		   AND made.completed_at < $1
		 ORDER BY made.completed_at, ma.id
	`, now.Add(-FilmOriginalRetention))
	if err != nil {
		return fmt.Errorf("listing the originals of films: %w", err)
	}
	films, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (retiredFilm, error) {
		var f retiredFilm
		err := row.Scan(&f.asset, &f.folder, &f.key, &f.version)
		return f, err
	})
	if err != nil {
		return fmt.Errorf("listing the originals of films: %w", err)
	}
	var failures []error
	for _, film := range films {
		if err := store.DeleteMultipartObject(ctx, film.key, film.version); err != nil {
			failures = append(failures, err)
			continue
		}
		if _, err := pool.Exec(ctx, `UPDATE media_assets SET original_deleted_at = $2 WHERE id = $1::uuid`, film.asset, now); err != nil {
			failures = append(failures, fmt.Errorf("recording a deleted original: %w", err))
		}
	}
	return errors.Join(failures...)
}
