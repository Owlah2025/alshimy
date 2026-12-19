package media

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ThumbnailCleanupStore interface {
	DeleteThumbnailObjects(context.Context, string, string) error
}

// CleanupThumbnails retires thumbnails that were never bound to an owner. A
// thumbnail with an owner reference is kept; an unbound one is eligible seven
// days after upload.
func CleanupThumbnails(ctx context.Context, pool *pgxpool.Pool, store ThumbnailCleanupStore, now time.Time) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT ma.id::text,v.id::text FROM media_assets ma JOIN media_asset_versions v ON v.logical_asset_id=ma.id
 WHERE ma.kind='THUMBNAIL' AND ma.retired_at IS NULL AND v.created_at<$1
 AND ma.owner_id IS NULL
 ORDER BY ma.id LIMIT 100 FOR UPDATE OF ma SKIP LOCKED`, now.Add(-7*24*time.Hour))
	if err != nil {
		return err
	}
	type candidate struct{ asset, version string }
	candidates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (candidate, error) {
		var c candidate
		err := row.Scan(&c.asset, &c.version)
		return c, err
	})
	if err != nil {
		return err
	}
	for _, c := range candidates {
		// Recheck on a fresh statement snapshot after acquiring the same asset lock
		// used by attachment. A concurrent attach must either win or be refused.
		tag, err := tx.Exec(ctx, `UPDATE media_assets SET retired_at=now() WHERE id=$1::uuid
   AND owner_id IS NULL`, c.asset)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		if _, err = tx.Exec(ctx, `INSERT INTO media_thumbnail_cleanup(asset_version_id) VALUES($1::uuid) ON CONFLICT DO NOTHING`, c.version); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	rows, err = pool.Query(ctx, `SELECT c.asset_version_id::text,ma.owner_account_id::text FROM media_thumbnail_cleanup c
 JOIN media_asset_versions v ON v.id=c.asset_version_id JOIN media_assets ma ON ma.id=v.logical_asset_id
 WHERE c.deleted_at IS NULL ORDER BY c.claimed_at LIMIT 100`)
	if err != nil {
		return err
	}
	type deletion struct{ version, uploader string }
	deletions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (deletion, error) {
		var d deletion
		err := row.Scan(&d.version, &d.uploader)
		return d, err
	})
	if err != nil {
		return err
	}
	for _, d := range deletions {
		if err = store.DeleteThumbnailObjects(ctx, d.uploader, d.version); err != nil {
			return fmt.Errorf("thumbnail cleanup storage: %w", err)
		}
		if _, err = pool.Exec(ctx, `UPDATE media_thumbnail_cleanup SET deleted_at=now() WHERE asset_version_id=$1::uuid`, d.version); err != nil {
			return err
		}
	}
	return nil
}
