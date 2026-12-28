package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/outbox"
)

// The publish step (spec 002, research R2, T008).
//
// Lesson audio, PDFs and series covers are served from a public bucket
// (BR-C6). Every upload still lands in the private bucket first. Only once the
// exact stored version holds its safety evidence — VALIDATED under the
// trusted-upload profile, or SCAN_PASSED where a scanner is configured — does
// this step copy it to the public bucket under a random key, read the duration
// of an audio file with ffprobe, and record both in the same update that makes
// the version READY. The database trigger refuses a public key on any other
// state, and a READY audio file, PDF or image without one, so no unvalidated
// byte is ever made public and nothing reaches READY without its public copy.
//
// The key is two random UUIDs, so the address is unguessable; it appears only
// in admin responses until the owning lesson, item or series is published
// (FR-014). Publishing an owner is the content module's decision, not this
// one's.
//
// A recorded answer takes the same step and stays private: voice.go makes its two
// files in the private bucket.

// PublicCopier copies one exact private object version to the public bucket.
type PublicCopier interface {
	CopyToPublic(ctx context.Context, sourceKey, sourceVersion, publicKey, contentType string, sizeBytes int64, filename string) error
}

// AudioDurationProber reads the duration, in seconds, of one exact stored
// audio object version.
type AudioDurationProber interface {
	ProbeAudioDuration(ctx context.Context, object ObjectVersion) (int, error)
}

// PublishWork is the immutable payload of one publish intent.
type PublishWork struct {
	AssetVersionID string `json:"asset_version_id"`
	PublishID      string `json:"publish_id"`
}

// Failure categories recorded by the publish step. Both are retryable by an
// admin through the ordinary retry, which re-proves the bytes first.
const (
	failureAudioUnreadable = "AUDIO_UNREADABLE"
	failurePublishFailed   = "PUBLISH_FAILED"
)

// appendPublishWork writes one publish intent in the caller's transaction.
func appendPublishWork(ctx context.Context, tx pgx.Tx, writer *outbox.Writer, assetVersionID, correlation string) error {
	eventID := uuid.NewString()
	_, err := writer.Append(ctx, tx, outbox.Event{
		ID: eventID, Type: "media.publish_requested", SchemaVersion: 1,
		SourceModule: mediaSourceModule, AggregateType: "MEDIA_ASSET_VERSION",
		AggregateID: assetVersionID, AggregateRevision: 1, CorrelationID: correlation,
		SafePayload: map[string]any{"asset_version_id": assetVersionID, "publish_id": eventID},
	}, PublishWork{AssetVersionID: assetVersionID, PublishID: eventID})
	if err != nil {
		return fmt.Errorf("writing media publish outbox intent: %w", err)
	}
	return nil
}

// publicKeyFor returns a fresh unguessable public key for one content type.
func publicKeyFor(contentType string) (string, error) {
	extension, ok := publicExtensions[strings.ToLower(strings.TrimSpace(contentType))]
	if !ok {
		return "", fmt.Errorf("%w: %q has no public form", ErrValidation, contentType)
	}
	return "media/" + uuid.NewString() + "/" + uuid.NewString() + "." + extension, nil
}

var publicExtensions = map[string]string{
	"audio/mpeg":      "mp3",
	"application/pdf": "pdf",
	"image/jpeg":      "jpg",
	"image/png":       "png",
	"image/webp":      "webp",
}

type publishTarget struct {
	state         AssetVersionState
	kind          AssetKind
	ownerID       string
	objectKey     string
	objectVersion string
	contentType   string
	sizeBytes     int64
	sha256Hex     string
	filename      string
}

// errPublishTransient marks a failure worth retrying (storage, timeouts).
var errPublishTransient = errors.New("media publish failed transiently")

// Publish runs the publish step for one version. It is idempotent: a version
// that is already READY, has failed, or has gone back to quarantine is left
// alone. finalAttempt says whether the queue will deliver this work again; on
// the last attempt a transient failure is recorded as PUBLISH_FAILED so the
// version never waits forever.
func (w *Worker) Publish(ctx context.Context, assetVersionID string, finalAttempt bool) error {
	target, ok, err := w.loadPublishTarget(ctx, assetVersionID)
	if err != nil || !ok {
		return err
	}
	object := ObjectVersion{
		AssetVersionID: assetVersionID, StorageObjectKey: target.objectKey,
		StorageObjectVersion: target.objectVersion, ExpectedSHA256Hex: target.sha256Hex, SizeBytes: target.sizeBytes,
	}
	if target.kind == KindVoice {
		return w.prepareVoice(ctx, target, object, finalAttempt)
	}
	if w.publisher == nil || (target.kind == KindAudio && w.audioProber == nil) {
		return w.publishFailure(ctx, target, assetVersionID, finalAttempt,
			fmt.Errorf("%w: the public bucket or the audio probe is not configured", errPublishTransient))
	}
	var duration *int
	if target.kind == KindAudio {
		seconds, err := w.audioProber.ProbeAudioDuration(ctx, object)
		if err != nil {
			if errors.Is(err, ErrInvalidMedia) || errors.Is(err, ErrStaleScanEvidence) {
				return w.recordPublishFailure(ctx, target, assetVersionID, failureAudioUnreadable, err)
			}
			return w.publishFailure(ctx, target, assetVersionID, finalAttempt, fmt.Errorf("%w: %v", errPublishTransient, err))
		}
		duration = &seconds
	}
	publicKey, err := publicKeyFor(target.contentType)
	if err != nil {
		return w.recordPublishFailure(ctx, target, assetVersionID, failurePublishFailed, err)
	}
	if err := w.publisher.CopyToPublic(ctx, target.objectKey, target.objectVersion, publicKey, target.contentType, target.sizeBytes, target.filename); err != nil {
		return w.publishFailure(ctx, target, assetVersionID, finalAttempt, fmt.Errorf("%w: %v", errPublishTransient, err))
	}
	return w.recordPublished(ctx, target, assetVersionID, publicKey, duration)
}

func (w *Worker) loadPublishTarget(ctx context.Context, assetVersionID string) (publishTarget, bool, error) {
	if _, err := uuid.Parse(assetVersionID); err != nil {
		return publishTarget{}, false, fmt.Errorf("%w: publish asset version is invalid", ErrValidation)
	}
	var target publishTarget
	var retired bool
	err := w.db.QueryRow(ctx, `
		SELECT mav.state, mav.kind, ma.owner_account_id::text, mav.storage_object_key,
		       mav.storage_object_version, mav.content_type, mav.size_bytes,
		       COALESCE(mav.sha256_hex, ''), COALESCE(mav.original_filename, ''), ma.retired_at IS NOT NULL
		FROM media_asset_versions mav
		JOIN media_assets ma ON ma.id = mav.logical_asset_id
		WHERE mav.id = $1::uuid
	`, assetVersionID).Scan(&target.state, &target.kind, &target.ownerID, &target.objectKey,
		&target.objectVersion, &target.contentType, &target.sizeBytes, &target.sha256Hex, &target.filename, &retired)
	if errors.Is(err, pgx.ErrNoRows) {
		return publishTarget{}, false, nil
	}
	if err != nil {
		return publishTarget{}, false, fmt.Errorf("%w: loading publish target: %v", ErrUnavailable, err)
	}
	if !target.kind.passesPublishStep() {
		return publishTarget{}, false, fmt.Errorf("%w: a %s is never published", ErrValidation, target.kind)
	}
	// Only a version holding its safety evidence is published. Anything else
	// (already READY, failed, back in quarantine, retired) has nothing to do.
	if retired || (target.state != StateValidated && target.state != StateScanPassed) {
		return publishTarget{}, false, nil
	}
	return target, true, nil
}

func (w *Worker) publishFailure(ctx context.Context, target publishTarget, assetVersionID string, finalAttempt bool, cause error) error {
	if !finalAttempt {
		return cause
	}
	return w.recordPublishFailure(ctx, target, assetVersionID, failurePublishFailed, cause)
}

func (w *Worker) recordPublishFailure(ctx context.Context, target publishTarget, assetVersionID, category string, cause error) error {
	return pgx.BeginFunc(ctx, w.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE media_asset_versions
			SET state = 'PROCESS_FAILED', last_failure_category = $1
			WHERE id = $2::uuid AND state IN ('VALIDATED', 'SCAN_PASSED')
		`, category, assetVersionID)
		if err != nil {
			return fmt.Errorf("recording publish failure: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return nil
		}
		return appendMediaAudit(ctx, tx, target.ownerID, "ADMIN", "MEDIA_PUBLISH_FAILED", assetVersionID,
			"The file could not be made ready", map[string]any{
				"failure_category": category, "kind": string(target.kind), "detail": truncateMediaOutput(cause.Error(), 300),
			})
	})
}

func (w *Worker) recordPublished(ctx context.Context, target publishTarget, assetVersionID, publicKey string, duration *int) error {
	return pgx.BeginFunc(ctx, w.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE media_asset_versions
			SET public_key = $1, duration_sec = $2, state = 'READY', last_failure_category = NULL
			WHERE id = $3::uuid AND state IN ('VALIDATED', 'SCAN_PASSED')
		`, publicKey, duration, assetVersionID)
		if err != nil {
			return fmt.Errorf("recording the public copy: %w", err)
		}
		if tag.RowsAffected() != 1 {
			// Another delivery finished first, or an admin retried meanwhile.
			// The copy just made is an orphan under an unguessable key.
			return nil
		}
		metadata := map[string]any{"state": string(StateReady), "kind": string(target.kind)}
		if duration != nil {
			metadata["duration_sec"] = *duration
		}
		return appendMediaAudit(ctx, tx, target.ownerID, "ADMIN", "MEDIA_PUBLISHED", assetVersionID,
			"Validated file copied to the public bucket", metadata)
	})
}

func decodePublishWork(payload []byte) (PublishWork, error) {
	var work PublishWork
	if err := json.Unmarshal(payload, &work); err != nil {
		return PublishWork{}, fmt.Errorf("decoding media publish work: %w", err)
	}
	if strings.TrimSpace(work.AssetVersionID) == "" {
		return PublishWork{}, fmt.Errorf("%w: media publish work identity is required", ErrValidation)
	}
	return work, nil
}
