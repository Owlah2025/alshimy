package media

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The trusted-upload launch profile.
//
// It defers production malware scanning for one deliberately narrow set of
// media uploaded by an active admin: MP4 and MOV video (spec 005), MP3 audio, PDF
// documents and JPEG, PNG or WebP cover images (spec 002). Those uploads still enter private
// quarantine and must pass exact-version validation — configured size bound,
// actual stored object size, declared type against the real file format, and
// SHA-256 over the exact stored version — before they may progress.
//
// Nothing here claims, records, or implies that malware scanning happened.
// Trusted validation is a separate honest evidence path with its own state,
// its own attempt table, and its own provenance column. Every other kind or
// content type remains scanner-gated in every operating mode, and this profile
// is the only place that boundary is decided.
//
// Audio, documents and images become publicly readable once READY (BR-C6).
// They reach the public bucket only through the publish step, which runs only
// from VALIDATED or SCAN_PASSED, so no unvalidated byte is ever public.

// trustedProfileTypes is the complete trusted-upload allowlist. Adding a kind or
// type here broadens the accepted-risk boundary and needs a product decision;
// §9 names the reconsideration triggers.
var trustedProfileTypes = map[AssetKind]map[string]struct{}{
	KindVideo:    {"video/mp4": {}, "video/quicktime": {}},
	KindAudio:    {"audio/mpeg": {}},
	KindDocument: {"application/pdf": {}},
	KindImage:    {"image/jpeg": {}, "image/png": {}, "image/webp": {}},
	// Q17 of spec 006. Nobody ever gets a recording as it came: both files that
	// are heard are made anew.
	KindVoice: {"audio/mpeg": {}, "audio/mp4": {}, "audio/ogg": {}, "audio/webm": {}},
}

// TrustedProfileAdmits reports whether this exact kind and declared content
// type may use the trusted-upload no-malware-scan validation path. It fails
// closed: an unknown kind and an unlisted type both return false.
func TrustedProfileAdmits(kind AssetKind, contentType string) bool {
	if !kind.Valid() {
		return false
	}
	_, ok := trustedProfileTypes[kind][strings.ToLower(strings.TrimSpace(contentType))]
	return ok
}

// trustedRequiresProcessing reports whether a validated asset of this kind
// still owes trusted FFmpeg evidence before READY. The profile keeps video
// processing integrity intact.
//
// This is the Go half of the rule. The lifecycle trigger enforces the same
// thing in the database, so a regression here cannot make an unprocessed
// trusted video deliverable.
func trustedRequiresProcessing(kind AssetKind) bool {
	return kind == KindVideo
}

// TrustedValidationProfile labels the validation evidence the site records, so a
// reader of the attempt row can tell which authority admitted the object.
const TrustedValidationProfile = "TRUSTED-ADMIN-UPLOAD-V1"

// trustedValidatorIdentity names what performed the validation. It is
// deliberately not a scanner name: no malware inspection took place, and
// nothing downstream may read this as a scanner identity.
const trustedValidatorIdentity = "alshimy-media-exact-version-validator"

// applyTrustedValidation records the trusted-upload evidence for one exact object
// version and moves the Asset Version onto the trusted path.
//
// The caller has already proved the bytes: configured size bound, actual stored
// object size, declared type against the real file format, and SHA-256 over the
// exact stored version. This writes that proof down as validation — never as a
// scan — and then progresses:
//
//	video                 QUARANTINED -> VALIDATED, one committed transcode intent
//	every other kind       QUARANTINED -> VALIDATED, one committed publish intent
//
// No scan attempt, scanner identity, or SCAN_PASSED state is created anywhere
// on this path.
func (s *Service) applyTrustedValidation(ctx context.Context, tx pgx.Tx, completion uploadCompletion, correlation string) (AssetVersionState, error) {
	request := completion.request
	attemptID, err := recordTrustedValidationAttempt(ctx, tx, completion)
	if err != nil {
		return "", err
	}
	commandTag, err := tx.Exec(ctx, `
		UPDATE media_asset_versions
		SET state = 'VALIDATED', successful_validation_attempt_id = $1::uuid
		WHERE id = $2::uuid AND state = 'QUARANTINED'
	`, attemptID, request.AssetVersionID)
	if err != nil {
		return "", fmt.Errorf("applying trusted validation evidence: %w", err)
	}
	if commandTag.RowsAffected() != 1 {
		return "", ErrConcurrentModification
	}

	audit := map[string]any{
		"state":          string(StateValidated),
		"profile":        TrustedValidationProfile,
		"validator":      trustedValidatorIdentity,
		"object_version": request.StorageObjectVersion,
		"content_type":   request.ContentType,
		"malware_scan":   "NOT_PERFORMED",
	}
	if err := appendMediaAudit(ctx, tx, request.OwnerAccountID, "ADMIN",
		"MEDIA_UPLOAD_VALIDATED", request.AssetVersionID,
		"Exact-version validation passed under the trusted-upload profile; no malware scan was performed",
		audit); err != nil {
		return "", err
	}

	if trustedRequiresProcessing(completion.kind) {
		if err := appendTranscodeWork(ctx, tx, s.outbox, request.AssetVersionID, correlation); err != nil {
			return "", err
		}
		return StateValidated, nil
	}

	// Audio, PDFs and images are made READY by the publish step, which copies
	// the validated bytes to the public bucket first (spec 002), and recorded
	// answers by the same step, which makes their two private files (spec 006). No
	// other kind is in the trusted profile.
	if !completion.kind.passesPublishStep() {
		return "", fmt.Errorf("%w: %s has no trusted path to READY", ErrValidation, completion.kind)
	}
	if err := appendPublishWork(ctx, tx, s.outbox, request.AssetVersionID, correlation); err != nil {
		return "", err
	}
	return StateValidated, nil
}

// recordTrustedValidationAttempt appends immutable evidence for this exact
// object version. Attempt numbers are allocated per object version, so a retry
// adds a new attempt rather than rewriting the one that already exists.
func recordTrustedValidationAttempt(ctx context.Context, tx pgx.Tx, completion uploadCompletion) (string, error) {
	request := completion.request
	var attemptNumber int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(attempt_number), 0) + 1
		FROM validation_attempts
		WHERE asset_version_id = $1::uuid AND storage_object_version = $2
	`, request.AssetVersionID, request.StorageObjectVersion).Scan(&attemptNumber); err != nil {
		return "", fmt.Errorf("allocating a validation attempt: %w", err)
	}
	var attemptID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO validation_attempts (
			asset_version_id, attempt_number, work_id, storage_object_version, outcome,
			validator_identity, profile, declared_content_type, verified_size_bytes,
			max_size_bytes, sha256_hex
		) VALUES ($1::uuid, $2, $3, $4, 'PASSED', $5, $6, $7, $8, $9, $10)
		RETURNING id::text
	`, request.AssetVersionID, attemptNumber, "validation:"+uuid.NewString(),
		request.StorageObjectVersion, trustedValidatorIdentity, TrustedValidationProfile,
		strings.ToLower(strings.TrimSpace(request.ContentType)), request.SizeBytes,
		completion.maxSize, strings.ToLower(request.SHA256Hex)).Scan(&attemptID); err != nil {
		return "", fmt.Errorf("recording trusted validation evidence: %w", err)
	}
	return attemptID, nil
}
