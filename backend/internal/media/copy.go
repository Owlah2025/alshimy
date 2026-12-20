package media

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

// ErrCopySourceUnavailable refuses copying media that is not a finished,
// exact-version media object of the requesting owner.
var ErrCopySourceUnavailable = errors.New("media copy source is not available")

// MaxCopyAttempts bounds how often one copy is retried before it is recorded
// FAILED. A failed copy leaves its target version UPLOADED, so the Lesson that
// references it is never publishable until the owner replaces the media.
const MaxCopyAttempts = 5

// copyLease is how long a worker owns a claimed copy before another may retry
// it. It covers a provider-side copy plus the exact-version hash of the copy.
const copyLease = 30 * time.Minute

// CopyRequest asks for one finished media object to be duplicated into a new
// asset of the same uploader, bound to the target owner reference.
type CopyRequest struct {
	SourceAssetVersionID string
	TargetOwnerKind      string
	TargetOwnerID        string
	OwnerAccountID       string
}

// ScheduleCopyTx records, in the caller's transaction, a new logical asset and
// Asset Version bound to the target owner and a durable copy job for them.
// The version starts UPLOADED with no object. The copy worker later copies the
// exact source object version server-side and completes the version through
// the ordinary upload completion, so the copy is verified, validated or
// scanned, and processed exactly like an upload before it can be READY.
//
// Only a READY video, audio file, document or image of the same uploader is
// copied; a thumbnail is never.
func ScheduleCopyTx(ctx context.Context, tx pgx.Tx, request CopyRequest) (string, error) {
	if strings.TrimSpace(request.TargetOwnerKind) == "" {
		return "", fmt.Errorf("%w: copy target kind is required", ErrValidation)
	}
	for _, id := range []string{request.SourceAssetVersionID, request.TargetOwnerID, request.OwnerAccountID} {
		if _, err := uuid.Parse(id); err != nil {
			return "", fmt.Errorf("%w: copy identity is invalid", ErrValidation)
		}
	}
	var kind AssetKind
	var contentType string
	var size, maxSize int64
	err := tx.QueryRow(ctx, `
		SELECT mav.kind::text, mav.content_type, mav.size_bytes, COALESCE(ui.max_size_bytes, mav.size_bytes)
		  FROM media_asset_versions mav
		  JOIN media_assets ma ON ma.id = mav.logical_asset_id
		  LEFT JOIN upload_intents ui ON ui.asset_version_id = mav.id
		 WHERE mav.id = $1::uuid AND mav.state = 'READY'
		   AND ma.owner_account_id = $2::uuid AND ma.retired_at IS NULL
		   AND ma.kind IN ('VIDEO', 'AUDIO', 'DOCUMENT', 'IMAGE')
		   AND mav.size_bytes > 0
		   AND mav.storage_object_version NOT LIKE 'pending:%'
		 FOR SHARE OF mav
	`, request.SourceAssetVersionID, request.OwnerAccountID).Scan(&kind, &contentType, &size, &maxSize)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrCopySourceUnavailable
	}
	if err != nil {
		return "", fmt.Errorf("reading media copy source: %w", err)
	}
	if maxSize < size {
		maxSize = size
	}
	var assetID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO media_assets (kind, owner_account_id, owner_kind, owner_id, visibility)
		SELECT $1::media_asset_kind, a.id, $3, $4::uuid, $5::media_asset_visibility
		  FROM accounts a WHERE a.id = $2::uuid AND a.role = 'ADMIN' AND a.status = 'ACTIVE'
		RETURNING id::text
	`, kind, request.OwnerAccountID, request.TargetOwnerKind, request.TargetOwnerID, visibilityForKind(kind)).Scan(&assetID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotAuthorized
		}
		return "", fmt.Errorf("creating copied media asset: %w", err)
	}
	versionID := uuid.NewString()
	key := fmt.Sprintf("quarantine/%s/%s/source", request.OwnerAccountID, versionID)
	if _, err := tx.Exec(ctx, `
		INSERT INTO media_asset_versions (
			id, logical_asset_id, kind, state, storage_object_key, storage_object_version, content_type, size_bytes
		) VALUES ($1::uuid, $2::uuid, $3::media_asset_kind, 'UPLOADED', $4, $5, $6, $7)
	`, versionID, assetID, kind, key, "pending:"+versionID, contentType, size); err != nil {
		return "", fmt.Errorf("creating copied media version: %w", err)
	}
	// The intent is what upload completion verifies the copy against: the same
	// key, type, exact size and the bound the source was admitted under. It is
	// not multipart and never issues an upload URL.
	if _, err := tx.Exec(ctx, `
		INSERT INTO upload_intents (
			asset_version_id, expected_object_key, expected_content_type, expected_size_bytes, max_size_bytes, expires_at
		) VALUES ($1::uuid, $2, $3, $4, $5, now() + interval '30 days')
	`, versionID, key, contentType, size, maxSize); err != nil {
		return "", fmt.Errorf("creating copied media intent: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO media_copy_jobs (source_asset_version_id, target_asset_version_id, requested_by_account_id)
		VALUES ($1::uuid, $2::uuid, $3::uuid)
	`, request.SourceAssetVersionID, versionID, request.OwnerAccountID); err != nil {
		return "", fmt.Errorf("recording media copy job: %w", err)
	}
	return versionID, nil
}

type objectCopier interface {
	CopyObjectVersion(ctx context.Context, sourceKey, sourceVersion, destinationKey, contentType string, sizeBytes int64) (string, error)
}

type copyJob struct {
	id, sourceID, targetID         string
	attempts                       int
	sourceKey, sourceVersion, hash string
	targetKey, contentType, owner  string
	targetState                    AssetVersionState
	size                           int64
}

// RunCopyJobs claims and completes up to limit pending media copies. It
// returns how many it finished, either copied or recorded FAILED.
func (s *Service) RunCopyJobs(ctx context.Context, limit int) (int, error) {
	copier, ok := s.store.(objectCopier)
	if !ok {
		return 0, errors.New("media store cannot copy objects")
	}
	done := 0
	for done < limit {
		job, found, err := s.claimCopyJob(ctx)
		if err != nil || !found {
			return done, err
		}
		if err := s.runCopyJob(ctx, copier, job); err != nil {
			return done, err
		}
		done++
	}
	return done, nil
}

func (s *Service) claimCopyJob(ctx context.Context) (copyJob, bool, error) {
	var job copyJob
	err := s.db.QueryRow(ctx, `
		WITH claimed AS (
			UPDATE media_copy_jobs SET attempts = attempts + 1, lease_expires_at = now() + $1::interval
			 WHERE id = (
				SELECT id FROM media_copy_jobs
				 WHERE state = 'PENDING' AND (lease_expires_at IS NULL OR lease_expires_at <= now())
				 ORDER BY created_at, id LIMIT 1 FOR UPDATE SKIP LOCKED)
			RETURNING id, source_asset_version_id, target_asset_version_id, attempts
		)
		SELECT claimed.id::text, claimed.source_asset_version_id::text, claimed.target_asset_version_id::text, claimed.attempts,
		       src.storage_object_key, src.storage_object_version, COALESCE(src.sha256_hex, ''),
		       dst.storage_object_key, dst.content_type, ma.owner_account_id::text, dst.state::text, dst.size_bytes
		  FROM claimed
		  JOIN media_asset_versions src ON src.id = claimed.source_asset_version_id
		  JOIN media_asset_versions dst ON dst.id = claimed.target_asset_version_id
		  JOIN media_assets ma ON ma.id = dst.logical_asset_id
	`, fmt.Sprintf("%d seconds", int(copyLease.Seconds()))).Scan(
		&job.id, &job.sourceID, &job.targetID, &job.attempts,
		&job.sourceKey, &job.sourceVersion, &job.hash,
		&job.targetKey, &job.contentType, &job.owner, &job.targetState, &job.size)
	if errors.Is(err, pgx.ErrNoRows) {
		return copyJob{}, false, nil
	}
	if err != nil {
		return copyJob{}, false, fmt.Errorf("claiming media copy: %w", err)
	}
	return job, true, nil
}

func (s *Service) runCopyJob(ctx context.Context, copier objectCopier, job copyJob) error {
	// A completion that committed before its job was marked has already moved
	// the target out of UPLOADED; the copy is done.
	if job.targetState != StateUploaded {
		return s.finishCopyJob(ctx, job, "COPIED", "")
	}
	identity, err := copier.CopyObjectVersion(ctx, job.sourceKey, job.sourceVersion, job.targetKey, job.contentType, job.size)
	if err != nil {
		return s.retryOrFailCopyJob(ctx, job, "copy: "+err.Error(), errors.Is(err, storage.ErrCopySourceGone))
	}
	// The source's recorded checksum is the expectation the copy is held to.
	// An older source recorded none; the copy's own hash then stands in, and
	// completion still re-reads and hashes the exact copied version.
	hash := job.hash
	if hash == "" {
		if hash, err = s.store.HashObjectVersion(ctx, job.targetKey, identity); err != nil {
			return s.retryOrFailCopyJob(ctx, job, "hash: "+err.Error(), false)
		}
	}
	_, err = s.CompleteUpload(ctx, CompleteUploadRequest{
		AssetVersionID: job.targetID, OwnerAccountID: job.owner,
		StorageObjectKey: job.targetKey, StorageObjectVersion: identity,
		ContentType: job.contentType, SizeBytes: job.size, SHA256Hex: hash,
		ProviderEventID: "copy:" + job.id,
	})
	if err != nil {
		permanent := errors.Is(err, ErrNotAuthorized) || errors.Is(err, ErrValidation) || errors.Is(err, ErrNotFound)
		var mismatch *ContentTypeMismatchError
		if errors.As(err, &mismatch) {
			permanent = true
		}
		return s.retryOrFailCopyJob(ctx, job, "complete: "+err.Error(), permanent)
	}
	return s.finishCopyJob(ctx, job, "COPIED", "")
}

func (s *Service) retryOrFailCopyJob(ctx context.Context, job copyJob, reason string, permanent bool) error {
	if permanent || job.attempts >= MaxCopyAttempts {
		return s.finishCopyJob(ctx, job, "FAILED", reason)
	}
	backoff := time.Duration(job.attempts) * time.Minute
	if _, err := s.db.Exec(ctx, `
		UPDATE media_copy_jobs SET lease_expires_at = now() + $2::interval, last_error = $3
		 WHERE id = $1::uuid AND state = 'PENDING'
	`, job.id, fmt.Sprintf("%d seconds", int(backoff.Seconds())), boundedCopyError(reason)); err != nil {
		return fmt.Errorf("scheduling media copy retry: %w", err)
	}
	return nil
}

func (s *Service) finishCopyJob(ctx context.Context, job copyJob, state, reason string) error {
	if _, err := s.db.Exec(ctx, `
		UPDATE media_copy_jobs
		   SET state = $2, completed_at = now(), lease_expires_at = NULL, last_error = NULLIF($3, '')
		 WHERE id = $1::uuid AND state = 'PENDING'
	`, job.id, state, boundedCopyError(reason)); err != nil {
		return fmt.Errorf("recording media copy outcome: %w", err)
	}
	return nil
}

// boundedCopyError keeps a diagnostic short and valid UTF-8. Copy requests
// are header-signed, so a provider error may name the endpoint, a key or an
// identity, never a signed capability.
func boundedCopyError(reason string) string {
	reason = strings.ToValidUTF8(strings.TrimSpace(reason), "")
	if len(reason) <= 500 {
		return reason
	}
	cut := 500
	for cut > 0 && !utf8.RuneStart(reason[cut]) {
		cut--
	}
	return reason[:cut]
}
