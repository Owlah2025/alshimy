package media

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// UploadStatus is the four-step account of a file the content admin shows
// (contracts/http-api.md). The full state machine stays behind it.
type UploadStatus string

const (
	UploadUploading  UploadStatus = "uploading"
	UploadProcessing UploadStatus = "processing"
	UploadReady      UploadStatus = "ready"
	UploadFailed     UploadStatus = "failed"
)

// Failure codes reported for an upload that never reached quarantine. The
// others are the recorded failure categories.
const (
	failureUploadAborted = "UPLOAD_ABORTED"
	failureUploadExpired = "UPLOAD_EXPIRED"
	failureUnknown       = "PROCESSING_FAILED"

	verificationUnavailable = "UNAVAILABLE"
)

// Upload reduces the version's state to what the admin needs: how far the file
// has got, the failure code if it failed, and whether Retry can help without
// sending the file again.
func (s AssetStatus) Upload() (status UploadStatus, failure string, retryable bool) {
	switch s.State {
	case StateReady, StatePlayable:
		return UploadReady, "", false
	case StateScanFailed, StateScanError, StateProcessFailed:
		failure = failureUnknown
		if s.FailureCategory != nil && *s.FailureCategory != "" {
			failure = *s.FailureCategory
		}
		return UploadFailed, failure, true
	case StateUploaded:
		return s.unfinishedUpload()
	default:
		return UploadProcessing, "", false
	}
}

func (s AssetStatus) unfinishedUpload() (UploadStatus, string, bool) {
	switch {
	case s.multipartStatus == "ABORTING" || s.multipartStatus == "ABORTED":
		return UploadFailed, failureUploadAborted, false
	case s.verificationError != "":
		return UploadFailed, s.verificationError, s.verificationError == verificationUnavailable
	case s.multipartStatus == "COMPLETING" || s.multipartStatus == "ASSEMBLED":
		return UploadProcessing, "", false
	case s.intentExpired:
		return UploadFailed, failureUploadExpired, false
	default:
		return UploadUploading, "", false
	}
}

// retryUnavailableVerification re-queues the verification of an assembled
// upload that storage could not answer for. The worker proves the same stored
// bytes from the start; a file that was refused for what it holds is not
// retryable and must be sent again.
func retryUnavailableVerification(ctx context.Context, tx pgx.Tx, request RetryRequest) error {
	tag, err := tx.Exec(ctx, `
		UPDATE upload_intents
		SET multipart_verification_error = '', multipart_verification_attempts = 0,
		    multipart_verification_retry_at = now()
		WHERE asset_version_id = $1::uuid AND is_multipart AND completed_at IS NULL
		  AND multipart_status = 'ASSEMBLED' AND multipart_verification_error = $2
		  AND multipart_verification_claim IS NULL
	`, request.AssetVersionID, verificationUnavailable)
	if err != nil {
		return fmt.Errorf("retrying upload verification: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("%w: the upload has no verification to retry", ErrConflict)
	}
	return appendMediaAudit(ctx, tx, request.AdminAccountID, "ADMIN", "MEDIA_PROCESSING_RETRIED", request.AssetVersionID,
		"Admin retried upload verification", map[string]any{
			"from_state": string(StateUploaded), "to_state": string(StateUploaded), "actor": request.ActorDescriptor,
		})
}
