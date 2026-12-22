//go:build integration

package media

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

// copyProviderUnavailable makes the in-memory provider fail copies the way
// a transient outage does.
var copyProviderUnavailable atomic.Bool

// CopyObjectVersion copies one exact stored version within the in-memory
// store, as the provider does server-side.
func (s *integrationObjectStore) CopyObjectVersion(_ context.Context, sourceKey, sourceVersion, destinationKey, _ string, _ int64) (string, error) {
	if copyProviderUnavailable.Load() {
		return "", errors.New("provider unavailable")
	}
	bytes, ok := s.object(sourceKey, sourceVersion)
	if !ok {
		return "", fmt.Errorf("%w: %s", storage.ErrCopySourceGone, sourceKey)
	}
	version := "copied-" + uuid.NewString()
	s.put(destinationKey, version, bytes)
	return version, nil
}

func scheduleCopy(t *testing.T, f *trustedUploadFixture, request CopyRequest) (string, error) {
	t.Helper()
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(f.ctx)
	target, err := ScheduleCopyTx(f.ctx, tx, request)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(f.ctx); err != nil {
		t.Fatal(err)
	}
	return target, nil
}

// D-119 item 10: a full copy duplicates finished media into a new Asset
// Version bound to the destination owner. The copy is completed through the
// ordinary upload completion, so it is verified and validated against its own
// exact bytes before it is READY; the source is untouched; and a copy that
// cannot be made is recorded FAILED and never becomes READY.
func TestFullCopyDuplicatesMediaIntoTheDestinationOwner(t *testing.T) {
	f := newTrustedUploadFixture(t)
	source := f.mustStage(t, KindDocument, "application/pdf", trustedPDF(), "object-v1")
	if completed, err := f.trusted.CompleteUpload(f.ctx, source); err != nil || completed.State != StateValidated {
		t.Fatalf("source completion = %+v, %v", completed, err)
	}
	publishNow(t, f.mediaFixture, source.AssetVersionID)
	targetOwner := uuid.NewString()
	request := CopyRequest{
		SourceAssetVersionID: source.AssetVersionID, TargetOwnerKind: "lesson",
		TargetOwnerID: targetOwner, OwnerAccountID: f.uploaderID,
	}

	// Refusals: another uploader's source, a source that is not READY, a
	// requester who is not an active admin, and an incomplete target.
	stranger := uuid.NewString()
	if _, err := f.pool.Exec(f.ctx, `
		INSERT INTO accounts (id, normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ($1::uuid, $2, $2, 'ADMIN', 'ACTIVE', 'Other', now())`, stranger, stranger+"@example.test"); err != nil {
		t.Fatal(err)
	}
	foreign := request
	foreign.OwnerAccountID = stranger
	if _, err := scheduleCopy(t, f, foreign); !errors.Is(err, ErrCopySourceUnavailable) {
		t.Fatalf("copying another uploader's media = %v, want ErrCopySourceUnavailable", err)
	}
	pending := f.mustStage(t, KindDocument, "application/pdf", trustedPDF(), "object-v2")
	unready := request
	unready.SourceAssetVersionID = pending.AssetVersionID
	if _, err := scheduleCopy(t, f, unready); !errors.Is(err, ErrCopySourceUnavailable) {
		t.Fatalf("copying unfinished media = %v, want ErrCopySourceUnavailable", err)
	}
	noKind := request
	noKind.TargetOwnerKind = ""
	if _, err := scheduleCopy(t, f, noKind); !errors.Is(err, ErrValidation) {
		t.Fatalf("copying without a target kind = %v, want ErrValidation", err)
	}

	target, err := scheduleCopy(t, f, request)
	if err != nil {
		t.Fatalf("ScheduleCopyTx: %v", err)
	}
	var ownerKind, ownerID, state string
	if err := f.pool.QueryRow(f.ctx, `
		SELECT ma.owner_kind, ma.owner_id::text, mav.state::text
		  FROM media_asset_versions mav JOIN media_assets ma ON ma.id = mav.logical_asset_id
		 WHERE mav.id = $1::uuid`, target).Scan(&ownerKind, &ownerID, &state); err != nil {
		t.Fatal(err)
	}
	if ownerKind != "lesson" || ownerID != targetOwner || state != string(StateUploaded) {
		t.Fatalf("scheduled copy owner/state = %s/%s/%s, want lesson/%s/UPLOADED", ownerKind, ownerID, state, targetOwner)
	}

	// An admin whose account is no longer active cannot schedule a copy.
	if _, err := f.pool.Exec(f.ctx, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1::uuid`, f.uploaderID); err != nil {
		t.Fatal(err)
	}
	if _, err := scheduleCopy(t, f, request); err == nil {
		t.Fatal("a suspended admin scheduled a copy")
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE accounts SET status = 'ACTIVE' WHERE id = $1::uuid`, f.uploaderID); err != nil {
		t.Fatal(err)
	}

	done, err := f.trusted.RunCopyJobs(f.ctx, 5)
	if err != nil || done != 1 {
		t.Fatalf("RunCopyJobs = %d, %v; want one copy", done, err)
	}
	// The copy is validated like an upload, then published (spec 002).
	if got := mediaState(t, f.pool, target); got != StateValidated {
		t.Fatalf("copied version state = %s, want VALIDATED", got)
	}
	publishNow(t, f.mediaFixture, target)
	var jobState string
	var targetObject, sourceObject string
	if err := f.pool.QueryRow(f.ctx, `
		SELECT j.state, dst.storage_object_key, src.storage_object_key
		  FROM media_copy_jobs j
		  JOIN media_asset_versions dst ON dst.id = j.target_asset_version_id
		  JOIN media_asset_versions src ON src.id = j.source_asset_version_id
		 WHERE j.target_asset_version_id = $1::uuid`, target).Scan(&jobState, &targetObject, &sourceObject); err != nil {
		t.Fatal(err)
	}
	if jobState != "COPIED" || targetObject == sourceObject || targetObject != fmt.Sprintf("quarantine/%s/%s/source", f.uploaderID, target) {
		t.Fatalf("copy job = %s, target %s, source %s", jobState, targetObject, sourceObject)
	}
	// The copy carries its own exact-version validation evidence.
	var evidence int
	if err := f.pool.QueryRow(f.ctx, `
		SELECT count(*) FROM validation_attempts va JOIN media_asset_versions mav ON mav.successful_validation_attempt_id = va.id
		 WHERE mav.id = $1::uuid AND va.storage_object_version = mav.storage_object_version AND va.outcome = 'PASSED'`, target).Scan(&evidence); err != nil || evidence != 1 {
		t.Fatalf("copied version validation evidence = %d (err=%v)", evidence, err)
	}
	if got := mediaState(t, f.pool, source.AssetVersionID); got != StateReady {
		t.Fatalf("source state after copy = %s, want READY untouched", got)
	}

	copyOutcome := func(target string) (string, int, string) {
		t.Helper()
		var state, lastError string
		var attempts int
		if err := f.pool.QueryRow(f.ctx, `SELECT state, attempts, COALESCE(last_error, '') FROM media_copy_jobs WHERE target_asset_version_id = $1::uuid`,
			target).Scan(&state, &attempts, &lastError); err != nil {
			t.Fatal(err)
		}
		return state, attempts, lastError
	}

	// A provider outage is retried with backoff, then recorded FAILED; the
	// destination version never becomes READY.
	second, err := scheduleCopy(t, f, request)
	if err != nil {
		t.Fatalf("second ScheduleCopyTx: %v", err)
	}
	copyProviderUnavailable.Store(true)
	t.Cleanup(func() { copyProviderUnavailable.Store(false) })
	if _, err := f.trusted.RunCopyJobs(f.ctx, 1); err != nil {
		t.Fatal(err)
	}
	if state, attempts, _ := copyOutcome(second); state != "PENDING" || attempts != 1 {
		t.Fatalf("copy after one outage = %s after %d attempts, want PENDING to retry", state, attempts)
	}
	if done, err := f.trusted.RunCopyJobs(f.ctx, 1); err != nil || done != 0 {
		t.Fatalf("copy retried inside its backoff: %d, %v", done, err)
	}
	for attempt := 1; attempt < MaxCopyAttempts; attempt++ {
		if _, err := f.pool.Exec(f.ctx, `UPDATE media_copy_jobs SET lease_expires_at = NULL WHERE state = 'PENDING'`); err != nil {
			t.Fatal(err)
		}
		if _, err := f.trusted.RunCopyJobs(f.ctx, 1); err != nil {
			t.Fatalf("RunCopyJobs attempt %d: %v", attempt, err)
		}
	}
	if state, attempts, lastError := copyOutcome(second); state != "FAILED" || attempts != MaxCopyAttempts || lastError == "" {
		t.Fatalf("failed copy = %s after %d attempts (%q)", state, attempts, lastError)
	}
	if got := mediaState(t, f.pool, second); got != StateUploaded {
		t.Fatalf("failed copy version state = %s, want UPLOADED", got)
	}
	copyProviderUnavailable.Store(false)

	// A source whose bytes are gone cannot be copied by any retry: FAILED at once.
	third, err := scheduleCopy(t, f, request)
	if err != nil {
		t.Fatalf("third ScheduleCopyTx: %v", err)
	}
	f.store.mu.Lock()
	delete(f.store.objects, source.StorageObjectKey+"\x00"+source.StorageObjectVersion)
	f.store.mu.Unlock()
	if _, err := f.trusted.RunCopyJobs(f.ctx, 1); err != nil {
		t.Fatal(err)
	}
	if state, attempts, lastError := copyOutcome(third); state != "FAILED" || attempts != 1 || lastError == "" {
		t.Fatalf("copy of a gone source = %s after %d attempts (%q), want FAILED at once", state, attempts, lastError)
	}
	if got := mediaState(t, f.pool, third); got != StateUploaded {
		t.Fatalf("gone-source copy version state = %s, want UPLOADED", got)
	}
}
