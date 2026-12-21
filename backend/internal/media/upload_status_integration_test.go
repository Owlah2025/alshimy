//go:build integration

package media

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

// TestUploadStatusFollowsAnAudioUpload walks one MP3 from its intent to its
// public address the way the content admin polls it (GET /admin/uploads/:id).
func TestUploadStatusFollowsAnAudioUpload(t *testing.T) {
	f := newMediaFixture(t)
	f.service.operatingMode = OperatingModeTrustedUpload
	content, body := "audio/mpeg", trustedFixtureFile(t, "silent-3s.mp3")
	store := &multipartTestStore{
		integrationObjectStore: f.store, bytes: body,
		parts: []storage.MultipartPart{{PartNumber: 1, ETag: `"part-1"`, SizeBytes: int64(len(body))}},
	}
	f.service.store = store
	const name = "الدرس ٠٣.mp3"
	request := UploadRequest{
		ClientRequestID: uuid.NewString(), OwnerAccountID: f.uploaderID,
		Kind: KindAudio, ContentType: content, SizeBytes: int64(len(body)), Filename: name,
	}
	ticket, err := f.service.BeginMultipartUpload(f.ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	expect := func(step string, want UploadStatus, wantFailure string, wantRetryable bool) AssetStatus {
		t.Helper()
		// Any admin may follow the upload, not only the one who started it.
		status, err := f.service.GetStatus(f.ctx, ticket.AssetVersionID, Viewer{AccountID: f.adminID, Role: "ADMIN"})
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if got, failure, retryable := status.Upload(); got != want || failure != wantFailure || retryable != wantRetryable {
			t.Fatalf("%s: status = %s/%q/%v, want %s/%q/%v", step, got, failure, retryable, want, wantFailure, wantRetryable)
		}
		if status.Filename != name || status.ContentType != "audio/mpeg" {
			t.Fatalf("%s: file = %q %q", step, status.Filename, status.ContentType)
		}
		if want != UploadReady && (status.PublicKey != "" || status.DurationSec != nil) {
			t.Fatalf("%s: a file that is not ready has key %q and duration %v", step, status.PublicKey, status.DurationSec)
		}
		return status
	}
	expect("intent", UploadUploading, "", false)

	// Storage is down for longer than the worker's own attempts.
	sum := sha256.Sum256(body)
	if _, err := f.service.CompleteMultipartUpload(f.ctx, CompleteMultipartRequest{
		OwnerAccountID: f.uploaderID, AssetVersionID: ticket.AssetVersionID, UploadID: ticket.UploadID,
		StorageObjectKey: ticket.StorageObjectKey, ContentType: content, SizeBytes: int64(len(body)),
		SHA256Hex: hex.EncodeToString(sum[:]), Parts: []MultipartCompletedPart{{PartNumber: 1, ETag: `"part-1"`}},
	}); err != nil {
		t.Fatal(err)
	}
	expect("assembled", UploadProcessing, "", false)
	retry := RetryRequest{AssetVersionID: ticket.AssetVersionID, AdminAccountID: f.adminID, ActorDescriptor: f.adminID}
	if err := f.service.Retry(f.ctx, retry); !errors.Is(err, ErrConflict) {
		t.Fatalf("retry of an upload that has not failed = %v, want ErrConflict", err)
	}
	store.failHash = true
	for attempt := 0; attempt < 3; attempt++ {
		if _, err := f.pool.Exec(f.ctx, `UPDATE upload_intents SET multipart_verification_retry_at = now() WHERE asset_version_id = $1::uuid`, ticket.AssetVersionID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.service.VerifyPendingMultipartUpload(f.ctx); err == nil {
			t.Fatal("verification passed while storage was down")
		}
	}
	expect("storage outage", UploadFailed, "UNAVAILABLE", true)

	// Retry proves the same stored bytes again; nothing is sent twice.
	store.failHash = false
	if err := f.service.Retry(f.ctx, RetryRequest{
		AssetVersionID: ticket.AssetVersionID, AdminAccountID: uuid.NewString(), ActorDescriptor: "stranger",
	}); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("retry by a stranger = %v, want ErrNotAuthorized", err)
	}
	if err := f.service.Retry(f.ctx, retry); err != nil {
		t.Fatal(err)
	}
	expect("retried", UploadProcessing, "", false)
	if done, err := f.service.VerifyPendingMultipartUpload(f.ctx); err != nil || !done {
		t.Fatalf("verification after the retry = %v, %v", done, err)
	}
	expect("validated", UploadProcessing, "", false)
	publishNow(t, f, ticket.AssetVersionID)
	ready := expect("published", UploadReady, "", false)
	if !publicKeyPattern.MatchString(ready.PublicKey) || ready.DurationSec == nil || *ready.DurationSec != 3 {
		t.Fatalf("ready file has key %q and duration %v", ready.PublicKey, ready.DurationSec)
	}
}

// TestUploadStatusTellsWhyAnUploadFailed covers the failures that need the file
// sent again: refused bytes, a cancelled upload and one that ran out of time.
func TestUploadStatusTellsWhyAnUploadFailed(t *testing.T) {
	f := newMediaFixture(t)
	f.service.operatingMode = OperatingModeTrustedUpload
	fake := []byte("this is not an MP3 file, whatever its name says")
	store := &multipartTestStore{
		integrationObjectStore: f.store, bytes: fake,
		parts: []storage.MultipartPart{{PartNumber: 1, ETag: `"part-1"`, SizeBytes: int64(len(fake))}},
	}
	f.service.store = store
	begin := func() MultipartUploadTicket {
		t.Helper()
		store.version = ""
		ticket, err := f.service.BeginMultipartUpload(f.ctx, UploadRequest{
			ClientRequestID: uuid.NewString(), OwnerAccountID: f.uploaderID,
			Kind: KindAudio, ContentType: "audio/mpeg", SizeBytes: int64(len(fake)), Filename: "renamed.mp3",
		})
		if err != nil {
			t.Fatal(err)
		}
		return ticket
	}
	expectFailure := func(id, want string) {
		t.Helper()
		status, err := f.service.GetStatus(f.ctx, id, Viewer{AccountID: f.uploaderID, Role: "ADMIN"})
		if err != nil {
			t.Fatal(err)
		}
		if got, failure, retryable := status.Upload(); got != UploadFailed || failure != want || retryable {
			t.Fatalf("status = %s/%q/%v, want failed/%q/false", got, failure, retryable, want)
		}
		if err := f.service.Retry(f.ctx, RetryRequest{AssetVersionID: id, AdminAccountID: f.adminID, ActorDescriptor: f.adminID}); !errors.Is(err, ErrConflict) {
			t.Fatalf("retry = %v, want ErrConflict: these bytes cannot pass", err)
		}
	}

	refused := begin()
	sum := sha256.Sum256(fake)
	if _, err := f.service.CompleteMultipartUpload(f.ctx, CompleteMultipartRequest{
		OwnerAccountID: f.uploaderID, AssetVersionID: refused.AssetVersionID, UploadID: refused.UploadID,
		StorageObjectKey: refused.StorageObjectKey, ContentType: "audio/mpeg", SizeBytes: int64(len(fake)),
		SHA256Hex: hex.EncodeToString(sum[:]), Parts: []MultipartCompletedPart{{PartNumber: 1, ETag: `"part-1"`}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.VerifyPendingMultipartUpload(f.ctx); !errors.Is(err, ErrValidation) {
		t.Fatalf("verification of a renamed file = %v, want ErrValidation", err)
	}
	expectFailure(refused.AssetVersionID, "INVALID_OBJECT")

	cancelled := begin()
	if err := f.service.AbortMultipartUpload(f.ctx, MultipartSessionRequest{OwnerAccountID: f.uploaderID, AssetVersionID: cancelled.AssetVersionID}); err != nil {
		t.Fatal(err)
	}
	expectFailure(cancelled.AssetVersionID, "UPLOAD_ABORTED")

	// An intent's terms never change, so the expired one is created in the past.
	f.service.now = func() time.Time { return time.Now().Add(-multipartLifetime - time.Hour) }
	request := UploadRequest{
		ClientRequestID: uuid.NewString(), OwnerAccountID: f.uploaderID,
		Kind: KindAudio, ContentType: "audio/mpeg", SizeBytes: int64(len(fake)), Filename: "late.mp3",
	}
	expired := newUploadRecord(request, f.service.now, multipartLifetime)
	expired.multipart = true
	if err := f.service.persistUpload(f.ctx, request, expired); err != nil {
		t.Fatal(err)
	}
	expectFailure(expired.assetVersionID, "UPLOAD_EXPIRED")
}
