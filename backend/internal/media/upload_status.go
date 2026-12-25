package media

import (
	"context"
	"fmt"
	"time"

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
	status, failure, retryable = s.upload()
	if s.Kind == KindVideo && failure != "" {
		failure, retryable = filmReason(failure)
	}
	switch failureCategory(failure) {
	case failureVoiceFormat, failureVoiceTooLong, failureVoiceSilent:
		// The same recording would be refused again.
		retryable = false
	}
	return status, failure, retryable
}

func (s AssetStatus) upload() (status UploadStatus, failure string, retryable bool) {
	switch s.State {
	case StateReady:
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

// ---------------------------------------------------------------------------
// A film on its way to its lesson (spec 005)
// ---------------------------------------------------------------------------

// FilmStatus is how far a film on its way has got (005, contracts/http-api.md).
type FilmStatus string

const (
	FilmUploading FilmStatus = "uploading"
	FilmStopped   FilmStatus = "stopped"
	FilmChecking  FilmStatus = "checking"
	FilmWaiting   FilmStatus = "waiting"
	FilmPreparing FilmStatus = "preparing"
	FilmNoSound   FilmStatus = "no_sound"
	FilmFailed    FilmStatus = "failed"
)

// filmStoppedAfter is how long nobody may have asked for the address of a part
// before an upload counts as stopped for the other admins (FR-006).
const filmStoppedAfter = 10 * time.Minute

// Film is a film that a lesson waits for.
type Film struct {
	VersionID string
	Filename  string
	SizeBytes int64
	// StartedBy is the account of the admin who began the upload: only they can
	// go on with it, under ClientRequestID and until ExpiresAt, while Open.
	StartedBy       string
	ClientRequestID string
	ExpiresAt       time.Time
	Open            bool
	// PublicKey and HasSound are known once the film is ready.
	PublicKey string
	HasSound  bool

	state             AssetVersionState
	percent           *int
	before            *int
	failure           string
	multipartStatus   string
	verificationError string
	expired, stopped  bool
}

// filmQueueSQL is the one order in which films are prepared: the one in work,
// then those that were cut off, then the others as their uploads were checked
// (data-model.md). The claim asks it too, so what an admin reads is what
// happens.
const filmQueueSQL = `
	SELECT v.id, v.state, row_number() OVER (
	           ORDER BY v.state <> 'PROCESSING', v.processing_attempt_count = 0, ui.completed_at, v.id) AS place
	  FROM media_asset_versions v
	  JOIN media_assets a ON a.id = v.logical_asset_id
	  JOIN upload_intents ui ON ui.asset_version_id = v.id
	 WHERE v.kind = 'VIDEO' AND a.retired_at IS NULL AND v.state IN ('PROCESSING', 'VALIDATED', 'SCAN_PASSED')`

type filmQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// LoadFilms reads films by the ids of their versions.
func LoadFilms(ctx context.Context, db filmQuerier, versionIDs ...string) (map[string]Film, error) {
	films := map[string]Film{}
	if len(versionIDs) == 0 {
		return films, nil
	}
	rows, err := db.Query(ctx, `
		SELECT v.id::text, COALESCE(v.original_filename, ''), v.size_bytes, a.owner_account_id::text,
		       COALESCE(ui.multipart_client_request_id::text, ''), ui.expires_at,
		       ui.multipart_status = 'ACTIVE' AND ui.completed_at IS NULL AND ui.expires_at > now(),
		       COALESCE(v.public_key, ''), v.sound_key IS NOT NULL,
		       v.state, v.processing_progress_percent::int, q.place::int - 1, COALESCE(v.last_failure_category, ''),
		       ui.multipart_status, ui.multipart_verification_error,
		       ui.completed_at IS NULL AND ui.expires_at <= now(),
		       COALESCE(ui.last_part_at, ui.created_at) < now() - make_interval(secs => $2)
		  FROM media_asset_versions v
		  JOIN media_assets a ON a.id = v.logical_asset_id
		  JOIN upload_intents ui ON ui.asset_version_id = v.id
		  LEFT JOIN (`+filmQueueSQL+`) q ON q.id = v.id
		 WHERE v.id = ANY($1::uuid[]) AND v.kind = 'VIDEO'
	`, versionIDs, filmStoppedAfter.Seconds())
	if err != nil {
		return nil, fmt.Errorf("reading films: %w", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Film, error) {
		var f Film
		err := row.Scan(&f.VersionID, &f.Filename, &f.SizeBytes, &f.StartedBy, &f.ClientRequestID, &f.ExpiresAt, &f.Open,
			&f.PublicKey, &f.HasSound, &f.state, &f.percent, &f.before, &f.failure,
			&f.multipartStatus, &f.verificationError, &f.expired, &f.stopped)
		return f, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading films: %w", err)
	}
	for _, film := range found {
		films[film.VersionID] = film
	}
	return films, nil
}

// FilmProgress is what an admin reads about a film on its way.
type FilmProgress struct {
	Status FilmStatus
	// Percent is set while the film is prepared, Before while it waits: how many
	// films are prepared first.
	Percent, Before *int
	// Reason is why it failed, and Retryable whether trying again can help
	// without another file.
	Reason    string
	Retryable bool
}

// Progress reduces the stored state. asksFirst says that a film without sound
// is not put into the lesson before an admin agrees (FR-019).
func (f Film) Progress(asksFirst bool) FilmProgress {
	failed := func(stored string) FilmProgress {
		reason, retryable := filmReason(stored)
		return FilmProgress{Status: FilmFailed, Reason: reason, Retryable: retryable}
	}
	switch f.state {
	case StateReady:
		if !f.HasSound && asksFirst {
			return FilmProgress{Status: FilmNoSound}
		}
		// Its lesson gets it within seconds.
		whole := 100
		return FilmProgress{Status: FilmPreparing, Percent: &whole}
	case StateProcessing:
		percent := 0
		if f.percent != nil {
			percent = *f.percent
		}
		return FilmProgress{Status: FilmPreparing, Percent: &percent}
	case StateValidated, StateScanPassed:
		return FilmProgress{Status: FilmWaiting, Before: f.before}
	case StateProcessFailed, StateScanFailed, StateScanError:
		return failed(f.failure)
	case StateUploaded:
		// Nobody removed a film that a lesson still waits for, so an upload that
		// was ended has run out.
		ended := f.expired || f.multipartStatus == "ABORTING" || f.multipartStatus == "ABORTED"
		switch {
		case f.verificationError != "" && (f.verificationError != verificationUnavailable || !ended):
			return failed(f.verificationError)
		case ended:
			return failed(failureUploadExpired)
		case f.multipartStatus == "COMPLETING" || f.multipartStatus == "ASSEMBLED":
			return FilmProgress{Status: FilmChecking}
		case f.stopped:
			return FilmProgress{Status: FilmStopped}
		default:
			return FilmProgress{Status: FilmUploading}
		}
	default:
		return FilmProgress{Status: FilmChecking}
	}
}

// filmReason turns a stored reason into the word of the contract and says
// whether trying again can help with the file that is there (data-model.md,
// "Which failures can be tried again"). A reason that nobody listed never
// offers another try.
func filmReason(stored string) (reason string, retryable bool) {
	switch stored {
	case "WORKER_INTERRUPTED":
		return "INTERRUPTED", true
	case "STORAGE_UNAVAILABLE", verificationUnavailable:
		return "STORAGE", true
	case "VIDEO_STALLED":
		return "STALLED", true
	case "TRANSCODE_FAILED":
		return "FAILED", true
	case "CONTENT_TYPE_MISMATCH":
		return "NOT_A_VIDEO", false
	case "INVALID_OBJECT", "ORIGINAL_CHANGED":
		return "BYTES_DIFFER", false
	case "VIDEO_FORMAT", "INVALID_MEDIA":
		return "FORMAT", false
	case "VIDEO_NO_PICTURE":
		return "NO_PICTURE", false
	case "VIDEO_SOUND":
		return "SOUND", false
	case "VIDEO_TOO_LONG":
		return "TOO_LONG", false
	case "VIDEO_TOO_BIG":
		return "TOO_BIG", false
	case "PROCESS_TIMEOUT":
		return "TOO_SLOW", false
	case failureUploadExpired, failureUploadAborted:
		return failureUploadExpired, false
	default:
		return "FAILED", false
	}
}
