package media

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Only the durable worker claim may admit a multipart object to quarantine.
type multipartVerificationKey struct{}
type multipartVerificationProofKey struct{}

// checkLane is one of the two lanes in which uploads are checked. Reading a film
// takes minutes, and a sound file must not wait for that (spec 005).
type checkLane struct {
	films bool
	// lease is how long a claim lasts. The check of a film renews its own, so a
	// worker that was killed is replaced within minutes; a claim that nobody
	// renews has to be longer than the longest check.
	lease time.Duration
}

var (
	laneFiles = checkLane{lease: verificationTimeout + time.Minute}
	laneFilms = checkLane{films: true, lease: filmClaimLease}
)

// verificationTimeout is the longest that one check may take.
const verificationTimeout = 15 * time.Minute

// VerifyPendingMultipartUpload checks one upload that is no film.
func (s *Service) VerifyPendingMultipartUpload(ctx context.Context) (bool, error) {
	return s.verifyPending(ctx, laneFiles)
}

// VerifyPendingFilm checks one film.
func (s *Service) VerifyPendingFilm(ctx context.Context) (bool, error) {
	return s.verifyPending(ctx, laneFilms)
}

func (s *Service) verifyPending(ctx context.Context, lane checkLane) (bool, error) {
	request, claim, err := s.claimMultipartVerification(ctx, lane)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	verifyCtx, cancel := context.WithTimeout(context.WithValue(ctx, multipartVerificationKey{}, claim), verificationTimeout)
	defer cancel()
	if lane.films {
		var release func()
		verifyCtx, release = keepClaim(verifyCtx, s.filmClaimRenewal, func(ctx context.Context) (bool, error) {
			return s.renewFilmCheck(ctx, request.AssetVersionID, claim)
		})
		defer release()
	}
	verifyErr := s.verifyClaimedMultipart(verifyCtx, request)
	if verifyErr == nil {
		proofCtx := context.WithValue(verifyCtx, multipartVerificationProofKey{}, completionFingerprint(request))
		_, verifyErr = s.CompleteUpload(proofCtx, request)
	}
	if verifyErr == nil {
		return true, nil
	}
	failure := multipartVerificationFailure(verifyErr)
	retry := s.now().UTC().Add(time.Minute)
	if failure != "UNAVAILABLE" {
		retry = s.now().UTC().Add(multipartLifetime)
	}
	// A request cancellation must still release its durable claim when the DB is reachable.
	recoveryCtx, recoveryCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer recoveryCancel()
	_, err = s.db.Exec(recoveryCtx, `UPDATE upload_intents SET multipart_verification_claim=NULL,multipart_verification_lease=NULL,
 multipart_verification_retry_at=$3, multipart_verification_error=CASE WHEN $2='UNAVAILABLE' AND multipart_verification_attempts<3 THEN '' ELSE $2 END
 WHERE asset_version_id=$1::uuid AND multipart_verification_claim=$4::uuid AND multipart_status='ASSEMBLED' AND completed_at IS NULL`, request.AssetVersionID, failure, retry, claim)
	if err != nil {
		return true, errors.Join(verifyErr, err)
	}
	return true, fmt.Errorf("multipart verification %s: %w", request.AssetVersionID, verifyErr)
}

func (s *Service) verifyClaimedMultipart(ctx context.Context, request CompleteUploadRequest) error {
	var kind AssetKind
	var maxSize int64
	if err := s.db.QueryRow(ctx, `SELECT v.kind,ui.max_size_bytes FROM upload_intents ui JOIN media_asset_versions v ON v.id=ui.asset_version_id WHERE ui.asset_version_id=$1::uuid`, request.AssetVersionID).Scan(&kind, &maxSize); err != nil {
		return err
	}
	// Exact immutable reads run without a PostgreSQL transaction or row lock.
	return s.verifyCompletedObject(ctx, request, kind, maxSize)
}

func multipartVerificationFailure(err error) string {
	switch {
	case errors.Is(err, ErrContentTypeMismatch):
		return "CONTENT_TYPE_MISMATCH"
	case errors.Is(err, ErrValidation), errors.Is(err, ErrNotFound):
		return "INVALID_OBJECT"
	case errors.Is(err, ErrUnavailable), errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "UNAVAILABLE"
	default:
		return "CONFLICT"
	}
}

// renewFilmCheck keeps the claim on the check of a film, unless the film was
// removed or somebody else has the claim by now.
func (s *Service) renewFilmCheck(ctx context.Context, assetVersionID, claim string) (bool, error) {
	tag, err := s.db.Exec(ctx, `
		UPDATE upload_intents ui SET multipart_verification_lease = now() + make_interval(secs => $3)
		  FROM media_asset_versions v JOIN media_assets a ON a.id = v.logical_asset_id
		 WHERE v.id = ui.asset_version_id AND ui.asset_version_id = $1::uuid AND a.retired_at IS NULL
		   AND ui.multipart_verification_claim = $2::uuid AND ui.completed_at IS NULL
	`, assetVersionID, claim, filmClaimLease.Seconds())
	return tag.RowsAffected() == 1, err
}

func (s *Service) claimMultipartVerification(ctx context.Context, lane checkLane) (CompleteUploadRequest, string, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return CompleteUploadRequest{}, "", err
	}
	defer tx.Rollback(ctx)
	var request CompleteUploadRequest
	err = tx.QueryRow(ctx, `
 SELECT ui.asset_version_id::text,a.owner_account_id::text,ui.expected_object_key,ui.multipart_object_version,
 ui.expected_content_type,ui.expected_size_bytes,ui.multipart_sha256
 FROM upload_intents ui JOIN media_asset_versions v ON v.id=ui.asset_version_id JOIN media_assets a ON a.id=v.logical_asset_id
 WHERE ui.is_multipart AND ui.multipart_status='ASSEMBLED' AND ui.completed_at IS NULL
 AND ui.multipart_verification_error='' AND ui.multipart_verification_retry_at<=now()
 AND (v.kind='VIDEO')=$1 AND NOT (v.kind='VIDEO' AND a.retired_at IS NOT NULL)
 AND (ui.multipart_verification_claim IS NULL OR ui.multipart_verification_lease<=now())
 ORDER BY ui.created_at,ui.id LIMIT 1 FOR UPDATE OF ui SKIP LOCKED`, lane.films).Scan(&request.AssetVersionID, &request.OwnerAccountID, &request.StorageObjectKey,
		&request.StorageObjectVersion, &request.ContentType, &request.SizeBytes, &request.SHA256Hex)
	if err != nil {
		return CompleteUploadRequest{}, "", err
	}
	claim := uuid.NewString()
	_, err = tx.Exec(ctx, `UPDATE upload_intents SET multipart_verification_claim=$2::uuid,multipart_verification_lease=now()+make_interval(secs=>$3),multipart_verification_attempts=multipart_verification_attempts+1 WHERE asset_version_id=$1::uuid`, request.AssetVersionID, claim, lane.lease.Seconds())
	if err != nil {
		return CompleteUploadRequest{}, "", err
	}
	request.ProviderEventID = "multipart:" + request.AssetVersionID
	return request, claim, tx.Commit(ctx)
}
