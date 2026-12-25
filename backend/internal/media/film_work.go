package media

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/queue"
)

// Preparing a film takes minutes to hours, one film after the other (spec 005,
// research R4). Its limits belong to the site and are no settings.
const (
	filmTimeLimit  = 12 * time.Hour
	filmStallLimit = 10 * time.Minute
	// filmJobTimeout is what the queue is told. The work ends itself earlier,
	// and then it can say why.
	filmJobTimeout = filmTimeLimit + time.Hour
	// filmJobLostAfter is how long the job of the film whose turn it is may be
	// out before it counts as lost.
	filmJobLostAfter = 10 * time.Minute
)

// filmLimits are fields only so that no test has to wait for hours.
type filmLimits struct {
	total, stalled, lease, renewal time.Duration
}

var defaultFilmLimits = filmLimits{total: filmTimeLimit, stalled: filmStallLimit, lease: filmClaimLease, renewal: filmClaimRenewal}

// Why a try ended is said by the one who ended it, as the cause of its context.
var (
	ErrFilmStalled     = errors.New("nothing of the film moved for too long")
	ErrOriginalChanged = errors.New("the original is not the file that was checked")

	errWorkerEnds = errors.New("the worker ends")
)

// Transcode prepares one film, from the claim to READY.
//
// It takes only a version that holds its own safety evidence, SCAN_PASSED from
// the scanner path or VALIDATED from the trusted-upload path, and only when it
// is the turn of this film: otherwise it returns queue.ErrNotYet, and the job
// comes back in a minute. A film that was removed meanwhile, or that another
// worker has, is no error.
func (w *Worker) Transcode(ctx context.Context, assetVersionID, operationID string) error {
	if strings.TrimSpace(operationID) == "" {
		return fmt.Errorf("%w: transcode operation ID is required", ErrValidation)
	}
	err := w.transcodeGate.run(ctx, func() error {
		select {
		case <-w.ending:
			return queue.ErrNotYet
		default:
		}
		version, claimed, err := w.beginTranscode(ctx, assetVersionID, operationID)
		if err != nil || !claimed {
			return err
		}
		w.notifyTranscode(TranscodeObservation{
			Phase: TranscodeStarted, OperationID: operationID,
			Active: w.transcodeGate.Active(), Limit: w.transcodeGate.Limit(),
		})
		err = w.prepareFilm(ctx, version, operationID)
		w.notifyTranscode(TranscodeObservation{
			Phase: TranscodeFinished, OperationID: operationID,
			Active: w.transcodeGate.Active(), Limit: w.transcodeGate.Limit(),
			Outcome: transcodeOutcome(err),
		})
		return err
	})
	if errors.Is(err, errClaimLost) || errors.Is(err, errWorkerEnds) {
		return nil
	}
	return err
}

// EndFilms stops the film that is being prepared, so that there is time to take
// away what it left before the program ends. Its claim stays: when it runs out,
// the film starts again from the beginning, as after a worker that was killed.
func (w *Worker) EndFilms() { w.end.Do(func() { close(w.ending) }) }

func (w *Worker) prepareFilm(ctx context.Context, version versionRecord, operationID string) error {
	if version.Object.ExpectedSHA256Hex == "" {
		return w.failTranscode(ctx, version.ID, operationID, fmt.Errorf("%w: no SHA-256 was recorded for it", ErrOriginalChanged))
	}
	claimed, release := keepClaim(ctx, w.films.renewal, func(ctx context.Context) (bool, error) {
		return w.renewFilmClaim(ctx, version.ID, operationID)
	})
	defer release()
	limited, cancel := context.WithTimeoutCause(claimed, w.films.total, ErrProcessTimeout)
	defer cancel()
	work, stop := context.WithCancelCause(limited)
	defer stop(context.Canceled)
	stalled := time.AfterFunc(w.films.stalled, func() { stop(ErrFilmStalled) })
	defer stalled.Stop()
	go func() {
		select {
		case <-w.ending:
			stop(errWorkerEnds)
		case <-work.Done():
		}
	}()

	var result TranscodeResult
	var err error
	if reporting, ok := w.process.(ProgressProcessor); ok {
		result, err = reporting.TranscodeWithProgress(work, version.Object, moving{
			again: func() { stalled.Reset(w.films.stalled) },
			// Progress is persisted against this exact operation identity, so a report
			// that arrives late from an abandoned try cannot overwrite the current one.
			next: newProgressWriter(w.db, version.ID, operationID),
		})
	} else {
		result, err = w.process.Transcode(work, version.Object)
	}
	if err != nil {
		switch cause := context.Cause(work); {
		case cause == nil:
		case errors.Is(cause, ErrFilmStalled), errors.Is(cause, ErrProcessTimeout):
			err = fmt.Errorf("%w: %v", cause, err)
		default:
			// Removed, taken over, or the end of the worker: nothing is recorded.
			w.cleanUp(ctx, version.ID, operationID)
			return cause
		}
		return w.failTranscode(ctx, version.ID, operationID, err)
	}
	if result.OperationID != "" && result.OperationID != operationID {
		return w.failTranscode(ctx, version.ID, operationID, errors.New("processor operation identity mismatch"))
	}
	if err := validateTranscodeCompletion(version.ID, operationID, result); err != nil {
		return w.failTranscode(ctx, version.ID, operationID, err)
	}
	if err := w.CompleteTranscode(ctx, version.ID, operationID, result); err != nil {
		w.cleanUp(ctx, version.ID, operationID)
		return err
	}
	// The film is ready whatever comes of this. The hourly run does it again.
	if err := w.removeEarlierTries(ctx, &version.ID); err != nil {
		w.tellCleanupFailed(err)
	}
	return nil
}

// moving starts the clock for "nothing moves" anew with every report. A
// processor reports only what really moved: bytes that arrived or were stored,
// time in the film.
type moving struct {
	again func()
	next  ProgressSink
}

func (m moving) Progress(ctx context.Context, stage ProcessingStage, percent int) {
	m.again()
	m.next.Progress(ctx, stage, percent)
}

// renewFilmClaim answers false when the film was removed or is no longer ours.
func (w *Worker) renewFilmClaim(ctx context.Context, assetVersionID, operationID string) (bool, error) {
	tag, err := w.db.Exec(ctx, `
		UPDATE media_asset_versions v SET work_lease_expires_at = now() + make_interval(secs => $3)
		  FROM media_assets a
		 WHERE a.id = v.logical_asset_id AND a.retired_at IS NULL
		   AND v.id = $1::uuid AND v.state = 'PROCESSING' AND v.work_claim_token = $2
	`, assetVersionID, operationID, w.films.lease.Seconds())
	return tag.RowsAffected() == 1, err
}

// lockFilmOrder lets one worker at a time ask whose turn it is and act on the
// answer. It is taken before any row.
func lockFilmOrder(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('media.films', 0))`); err != nil {
		return fmt.Errorf("locking the order of films: %w", err)
	}
	return nil
}

func (w *Worker) beginTranscode(ctx context.Context, assetVersionID, operationID string) (versionRecord, bool, error) {
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return versionRecord{}, false, fmt.Errorf("beginning transcode claim: %w", err)
	}
	defer tx.Rollback(ctx)
	if err := lockFilmOrder(ctx, tx); err != nil {
		return versionRecord{}, false, err
	}
	var version versionRecord
	var sizeBytes int64
	var removed bool
	err = tx.QueryRow(ctx, `
		SELECT mav.id::text, mav.kind, mav.state, mav.storage_object_key,
		       mav.storage_object_version, COALESCE(mav.sha256_hex, ''), mav.size_bytes,
		       ma.owner_account_id::text, ma.retired_at IS NOT NULL,
		       COALESCE((SELECT i.title FROM items i WHERE i.pending_video_asset_id = mav.id), '')
		FROM media_asset_versions mav
		JOIN media_assets ma ON ma.id = mav.logical_asset_id
		WHERE mav.id = $1::uuid
		FOR UPDATE OF mav
	`, assetVersionID).Scan(&version.ID, &version.Kind, &version.State, &version.Object.StorageObjectKey,
		&version.Object.StorageObjectVersion, &version.Object.ExpectedSHA256Hex, &sizeBytes, &version.OwnerID, &removed, &version.Object.Title)
	if errors.Is(err, pgx.ErrNoRows) {
		return versionRecord{}, false, ErrNotFound
	}
	if err != nil {
		return versionRecord{}, false, fmt.Errorf("loading media version for transcode: %w", err)
	}
	version.Object.AssetVersionID, version.Object.SizeBytes = version.ID, sizeBytes
	// Only a version that already holds its own safety evidence may be claimed.
	// A quarantined, scanning, failed, removed or arbitrary version is left alone.
	if removed || (version.State != StateScanPassed && version.State != StateValidated) {
		return version, false, nil
	}
	// The row lock is held by the SELECT ... FOR UPDATE above, so this question
	// is answered against a snapshot that includes everything the previous lock
	// holder committed — including a recovery pass that has just superseded this
	// operation and queued a replacement. Asking before the lock, or asking in
	// the same statement that takes it, would let a stale answer through.
	spent, err := processingOperationSpentLocked(ctx, tx, assetVersionID, operationID)
	if err != nil {
		return versionRecord{}, false, err
	}
	if spent {
		// A harmless refusal: no state change, no lease, no attempt consumed.
		return version, false, nil
	}
	if err := w.itsTurn(ctx, tx, version.ID, sizeBytes); err != nil {
		return versionRecord{}, false, err
	}
	// The claim also opens this attempt's progress observation. Resetting it to
	// zero under a fresh operation identity is what makes a retry start from
	// zero rather than inheriting a previous attempt's abandoned percentage.
	//
	// The lease window is generated by PostgreSQL, not by w.now(). A lease
	// created from the worker's clock and later judged against the database's
	// clock is only as correct as the skew between them: a worker running ahead
	// would mint leases that are already expired to the database, and one
	// running behind would mint leases the database still honours long after the
	// worker believed they had lapsed. Both ends of the lease lifecycle now read
	// the same clock.
	// The operation-identity fence (D-103 H1). State and safety evidence alone
	// cannot tell a first delivery apart from a redelivery of an operation that
	// recovery has already superseded: recovery returns the row to VALIDATED or
	// QUARANTINED, which is exactly the shape the claim predicate accepts. A
	// terminal `processing_attempts` row is the authoritative, already-durable
	// record that an operation identity has been spent — recovery, failure, and
	// completion all write one — so requiring its absence inside the claiming
	// UPDATE makes reacquisition unrepresentable rather than merely unlikely.
	// It is evaluated by PostgreSQL in the same statement that takes the row,
	// under the FOR UPDATE lock above, so it cannot be raced; it deliberately
	// does not depend on any queue or broker deduplication.
	claimed, err := tx.Exec(ctx, `
		UPDATE media_asset_versions
		SET state = 'PROCESSING',
		    processing_stage = 'CHECKING',
		    processing_progress_percent = 0,
		    processing_updated_at = now(),
		    processing_attempt_token = $3,
		    active_processing_attempt_kind = 'FULL',
		    work_claim_token = $3,
		    work_claimed_at = now(),
		    work_lease_expires_at = now() + make_interval(secs => $4),
		    processing_attempt_count = processing_attempt_count + 1,
		    last_failure_category = NULL
		WHERE id = $1::uuid AND state = $2::media_asset_version_state
		  AND (successful_scan_attempt_id IS NOT NULL OR successful_validation_attempt_id IS NOT NULL)
		  AND NOT EXISTS (
		      SELECT 1 FROM processing_attempts pa
		      WHERE pa.asset_version_id = media_asset_versions.id
		        AND pa.operation_id = $3
		  )
	`, assetVersionID, version.State, operationID, w.films.lease.Seconds())
	if err != nil {
		return versionRecord{}, false, fmt.Errorf("claiming media version for transcode: %w", err)
	}
	if claimed.RowsAffected() != 1 {
		return version, false, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return versionRecord{}, false, fmt.Errorf("committing transcode claim: %w", err)
	}
	version.Object.ProcessingOperationID = operationID
	return version, true, nil
}

// itsTurn asks the one order of films (filmQueueSQL), the one that an admin
// reads too: a film is prepared when it is the first that waits, a place is free
// and the disk has room for it. A film whose claim ran out still has its place,
// until the recovery has given it back.
func (w *Worker) itsTurn(ctx context.Context, tx pgx.Tx, versionID string, sizeBytes int64) error {
	var preparing int
	var first string
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE q.state = 'PROCESSING'),
		       COALESCE((array_agg(q.id::text ORDER BY q.place) FILTER (WHERE q.state <> 'PROCESSING'))[1], '')
		  FROM (`+filmQueueSQL+`) q
	`).Scan(&preparing, &first); err != nil {
		return fmt.Errorf("reading whose turn it is: %w", err)
	}
	if preparing >= w.transcodeGate.Limit() || first != versionID {
		return queue.ErrNotYet
	}
	if w.room != nil {
		return w.room(sizeBytes)
	}
	return nil
}

// ReissueLostFilm gives the film whose turn it is a new job when its last one
// was given out long ago and nothing is being prepared. Jobs live in Redis,
// which may lose them; a second job for one film does no harm.
func (w *Worker) ReissueLostFilm(ctx context.Context) (bool, error) {
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("beginning the search for lost films: %w", err)
	}
	defer tx.Rollback(ctx)
	if err := lockFilmOrder(ctx, tx); err != nil {
		return false, err
	}
	var versionID string
	var sizeBytes int64
	err = tx.QueryRow(ctx, `
		SELECT q.id::text, v.size_bytes
		  FROM (`+filmQueueSQL+`) q JOIN media_asset_versions v ON v.id = q.id
		 WHERE q.place = 1 AND q.state <> 'PROCESSING'
		   AND NOT EXISTS (
		       SELECT 1 FROM outbox_events e LEFT JOIN media_outbox_dispatches d ON d.event_id = e.id
		        WHERE e.source_module = $1 AND e.event_type = 'media.transcode_requested' AND e.aggregate_id = q.id
		          AND COALESCE(d.dispatched_at, e.available_at) > now() - make_interval(secs => $2))
	`, mediaSourceModule, filmJobLostAfter.Seconds()).Scan(&versionID, &sizeBytes)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("looking for lost films: %w", err)
	}
	if w.room != nil {
		if err := w.room(sizeBytes); errors.Is(err, queue.ErrNotYet) {
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
	if err := appendTranscodeWork(ctx, tx, w.outbox, versionID, "lost-film-job"); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("committing the new job of a film: %w", err)
	}
	return true, nil
}
