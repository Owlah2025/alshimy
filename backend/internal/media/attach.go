package media

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotAttachable means the file is not a finished, unused file of the kind
// the owner needs: still uploading, refused, of another kind, already used
// somewhere else, or retired (spec 002, FR-015).
var ErrNotAttachable = errors.New("media file cannot be attached")

// RetiredFileRetention is how long the stored bytes of a retired file are kept,
// the same 30 days deleted content can be restored in (FR-009).
const RetiredFileRetention = 30 * 24 * time.Hour

// FilmOriginalRetention is how long the original of a film is kept after the
// film became ready (spec 005, FR-035).
const FilmOriginalRetention = 30 * 24 * time.Hour

// AttachTx binds one READY file to its owner in the caller's transaction and
// returns its measured duration (audio only). Any admin's upload may be
// attached: admins have equal rights (BR-A6). One file has one owner, so a file
// is retired exactly when its one owner lets it go.
func AttachTx(ctx context.Context, tx pgx.Tx, versionID string, kind AssetKind, ownerKind, ownerID string) (*int, error) {
	if _, err := uuid.Parse(versionID); err != nil {
		return nil, ErrNotAttachable
	}
	var assetID string
	var duration *int
	err := tx.QueryRow(ctx, `
		SELECT ma.id::text, v.duration_sec
		  FROM media_asset_versions v JOIN media_assets ma ON ma.id = v.logical_asset_id
		 WHERE v.id = $1::uuid AND v.kind = $2::media_asset_kind AND v.state = 'READY'
		   AND ma.retired_at IS NULL AND ma.owner_id IS NULL
		   FOR UPDATE OF ma
	`, versionID, kind).Scan(&assetID, &duration)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotAttachable
	}
	if err != nil {
		return nil, fmt.Errorf("reading the file to attach: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE media_assets SET owner_kind = $2, owner_id = $3::uuid WHERE id = $1::uuid`,
		assetID, ownerKind, ownerID); err != nil {
		return nil, fmt.Errorf("attaching the file: %w", err)
	}
	return duration, nil
}

// RetireTx takes files out of use. Their stored objects are deleted by
// DeleteRetiredFiles once RetiredFileRetention has passed since `at`.
func RetireTx(ctx context.Context, tx pgx.Tx, at time.Time, versionIDs ...string) error {
	if len(versionIDs) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE media_assets SET retired_at = $2
		 WHERE retired_at IS NULL
		   AND id IN (SELECT logical_asset_id FROM media_asset_versions WHERE id = ANY($1::uuid[]))
	`, versionIDs, at); err != nil {
		return fmt.Errorf("retiring media files: %w", err)
	}
	return nil
}

// ExpireOwnedTx takes every sound, PDF, picture and recording of an owner out of use
// whose files may not wait: the next run of DeleteRetiredFiles deletes them, also
// those that the owner let go of earlier.
func ExpireOwnedTx(ctx context.Context, tx pgx.Tx, at time.Time, ownerKind, ownerID string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE media_assets SET retired_at = $3
		 WHERE owner_kind = $1 AND owner_id = $2::uuid AND kind IN ('AUDIO', 'DOCUMENT', 'IMAGE', 'VOICE')
		   AND files_deleted_at IS NULL AND (retired_at IS NULL OR retired_at > $3)
	`, ownerKind, ownerID, at.Add(-RetiredFileRetention)); err != nil {
		return fmt.Errorf("letting the files of an owner go: %w", err)
	}
	return nil
}

// RemoveFilmsTx takes films out of use that are on their way, and ends the
// uploads that have not finished, whoever began them: the next address for a
// part is refused, and the clean-up of abandoned uploads deletes what arrived
// (spec 005, data-model.md).
func RemoveFilmsTx(ctx context.Context, tx pgx.Tx, at time.Time, versionIDs ...string) error {
	if len(versionIDs) == 0 {
		return nil
	}
	if err := RetireTx(ctx, tx, at, versionIDs...); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE upload_intents SET multipart_status = 'ABORTING'
		 WHERE asset_version_id = ANY($1::uuid[]) AND is_multipart AND completed_at IS NULL AND multipart_status <> 'ABORTED'
	`, versionIDs); err != nil {
		return fmt.Errorf("ending the uploads of films: %w", err)
	}
	return nil
}

// RetiredFileStore deletes the two copies of a file: the public one and the
// private upload it was made from. What is made of a recorded answer is private
// too (voice.go).
type RetiredFileStore interface {
	DeletePublicObject(ctx context.Context, publicKey string) error
	// DeletePublicFolders deletes the folders of films and returns those that
	// are gone whole. Each stands for itself: the error tells of the others.
	DeletePublicFolders(ctx context.Context, folders ...string) (gone []string, err error)
	DeleteMultipartObject(ctx context.Context, key, version string) error
	// DeletePrefix deletes a folder of the private storage.
	DeletePrefix(ctx context.Context, prefix string) error
}

// RetireUnattachedFiles retires audio files, PDFs, images and recorded answers
// that no lesson, item, series or question took within the retention time: an
// admin uploaded the file and never saved the form, or its check failed and nobody
// retried it. A file still
// being checked is left until it ends in one of these states.
func RetireUnattachedFiles(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	if _, err := pool.Exec(ctx, `
		UPDATE media_assets ma SET retired_at = ma.created_at
		 WHERE ma.kind IN ('AUDIO', 'DOCUMENT', 'IMAGE', 'VOICE') AND ma.owner_id IS NULL
		   AND ma.retired_at IS NULL AND ma.created_at < $1
		   AND EXISTS (SELECT 1 FROM media_asset_versions v WHERE v.logical_asset_id = ma.id
		                AND v.state IN ('READY', 'SCAN_FAILED', 'SCAN_ERROR', 'PROCESS_FAILED'))
	`, now.Add(-RetiredFileRetention)); err != nil {
		return fmt.Errorf("retiring unattached files: %w", err)
	}
	return nil
}

// DeleteRetiredFiles deletes the stored objects of sounds, PDFs, pictures and
// recorded answers retired longer than RetiredFileRetention ago; films have DeleteRetiredFilms. It
// returns how many files it finished. A file whose deletion fails does not hold
// up the others: every failure is returned, and the next run tries again, because
// a file is marked only after both its copies are gone.
func DeleteRetiredFiles(ctx context.Context, pool *pgxpool.Pool, store RetiredFileStore, now time.Time) (int, error) {
	rows, err := pool.Query(ctx, `
		SELECT ma.id::text, ma.kind, v.id::text, v.storage_object_key, v.storage_object_version, COALESCE(v.public_key, '')
		  FROM media_assets ma JOIN media_asset_versions v ON v.logical_asset_id = ma.id
		 WHERE ma.kind IN ('AUDIO', 'DOCUMENT', 'IMAGE', 'VOICE')
		   AND ma.retired_at < $1 AND ma.files_deleted_at IS NULL
		 ORDER BY ma.retired_at, ma.id
	`, now.Add(-RetiredFileRetention))
	if err != nil {
		return 0, fmt.Errorf("listing retired files: %w", err)
	}
	type file struct {
		asset, id, key, version, publicKey string
		kind                               AssetKind
	}
	files, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (file, error) {
		var f file
		err := row.Scan(&f.asset, &f.kind, &f.id, &f.key, &f.version, &f.publicKey)
		return f, err
	})
	if err != nil {
		return 0, fmt.Errorf("listing retired files: %w", err)
	}
	remove := func(f file) error {
		if f.publicKey != "" {
			if err := store.DeletePublicObject(ctx, f.publicKey); err != nil {
				return err
			}
		}
		if f.kind == KindVoice {
			// All that was ever made of it, also by a try that was cut off.
			if err := store.DeletePrefix(ctx, voicesOf(f.id)); err != nil {
				return err
			}
		}
		if err := store.DeleteMultipartObject(ctx, f.key, f.version); err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, `UPDATE media_assets SET files_deleted_at = $2 WHERE id = $1::uuid`, f.asset, now); err != nil {
			return fmt.Errorf("recording deleted files: %w", err)
		}
		return nil
	}
	done := 0
	var failures []error
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return done, errors.Join(append(failures, err)...)
		}
		if err := remove(f); err != nil {
			failures = append(failures, err)
			continue
		}
		done++
	}
	return done, errors.Join(failures...)
}
