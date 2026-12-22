//go:build integration

package media

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// fakePublicBucket stands in for the public bucket: it records each copy and
// can be told to fail, so the tests can prove what reaches it and when.
type fakePublicBucket struct {
	mu     sync.Mutex
	copies map[string]string // public key -> source key
	names  []string          // the file names given with the copies
	fail   error
	store  *integrationObjectStore
}

func (b *fakePublicBucket) CopyToPublic(_ context.Context, sourceKey, sourceVersion, publicKey, _ string, sizeBytes int64, filename string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail != nil {
		return b.fail
	}
	body, ok := b.store.object(sourceKey, sourceVersion)
	if !ok || int64(len(body)) != sizeBytes {
		return errors.New("source object version is gone")
	}
	if b.copies == nil {
		b.copies = map[string]string{}
	}
	b.copies[publicKey] = sourceKey
	b.names = append(b.names, filename)
	return nil
}

func (b *fakePublicBucket) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.copies)
}

type fakeAudioProber struct {
	seconds int
	err     error
	calls   int
}

func (p *fakeAudioProber) ProbeAudioDuration(_ context.Context, object ObjectVersion) (int, error) {
	p.calls++
	if object.ExpectedSHA256Hex == "" {
		return 0, errors.New("the probe was not bound to the recorded checksum")
	}
	return p.seconds, p.err
}

func publishWorker(t *testing.T, f *mediaFixture, bucket *fakePublicBucket, prober *fakeAudioProber) *Worker {
	t.Helper()
	unavailable, err := NewUnavailableScanner("not used by the publish step")
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := NewScannerAdapter(unavailable)
	if err != nil {
		t.Fatal(err)
	}
	options := WorkerOptions{
		DB: f.pool, Scanner: adapter, Outbox: f.writer,
		Process: integrationProcessorFunc(func(context.Context, ObjectVersion) (TranscodeResult, error) {
			t.Fatal("the publish step transcoded")
			return TranscodeResult{}, nil
		}),
	}
	if bucket != nil {
		options.Publisher = bucket
	}
	if prober != nil {
		options.AudioProber = prober
	}
	worker, err := NewWorker(options)
	if err != nil {
		t.Fatal(err)
	}
	return worker
}

// publishNow runs the publish step with a working public bucket, for tests
// that need a READY audio file, document or image.
func publishNow(t *testing.T, f *mediaFixture, assetVersionID string) {
	t.Helper()
	worker := publishWorker(t, f, &fakePublicBucket{store: f.store}, &fakeAudioProber{seconds: 3})
	if err := worker.Publish(f.ctx, assetVersionID, true); err != nil {
		t.Fatalf("publishing %s: %v", assetVersionID, err)
	}
	if got := mediaState(t, f.pool, assetVersionID); got != StateReady {
		t.Fatalf("state after publishing = %s, want READY", got)
	}
}

var publicKeyPattern = regexp.MustCompile(`^media/[0-9a-f-]{36}/[0-9a-f-]{36}\.(mp3|pdf|png)$`)

func readPublication(t *testing.T, f *mediaFixture, assetVersionID string) (string, *int) {
	t.Helper()
	var key *string
	var duration *int
	if err := f.pool.QueryRow(f.ctx, `SELECT public_key, duration_sec FROM media_asset_versions WHERE id = $1::uuid`, assetVersionID).Scan(&key, &duration); err != nil {
		t.Fatal(err)
	}
	if key == nil {
		return "", duration
	}
	return *key, duration
}

// T008, T009, T010: a validated audio file, PDF or image is copied to the public
// bucket under a random key and becomes READY with that key (and the audio
// duration) in the same update; nothing is copied before validation.
func TestPublishCopiesValidatedFilesToThePublicBucket(t *testing.T) {
	for _, tc := range []struct {
		name        string
		kind        AssetKind
		contentType string
		fixture     string
		extension   string
	}{
		{"audio", KindAudio, "audio/mpeg", "silent-3s.mp3", ".mp3"},
		{"document", KindDocument, "application/pdf", "one-page.pdf", ".pdf"},
		{"image", KindImage, "image/png", "cover.png", ".png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTrustedUploadFixture(t)
			bucket := &fakePublicBucket{store: f.store}
			prober := &fakeAudioProber{seconds: 3}
			worker := publishWorker(t, f.mediaFixture, bucket, prober)

			request := f.mustStage(t, tc.kind, tc.contentType, trustedFixtureFile(t, tc.fixture), "object-v1")
			const filename = "الدرس الأول"
			if _, err := f.pool.Exec(f.ctx, `UPDATE media_asset_versions SET original_filename = $2 WHERE id = $1::uuid`, request.AssetVersionID, filename); err != nil {
				t.Fatal(err)
			}

			// Before completion (UPLOADED) the publish step does nothing.
			if err := worker.Publish(f.ctx, request.AssetVersionID, true); err != nil {
				t.Fatalf("publishing an unvalidated upload: %v", err)
			}
			if bucket.count() != 0 {
				t.Fatal("an unvalidated upload reached the public bucket")
			}

			if _, err := f.trusted.CompleteUpload(f.ctx, request); err != nil {
				t.Fatalf("completing: %v", err)
			}
			if bucket.count() != 0 {
				t.Fatal("completion copied to the public bucket before the publish step")
			}
			if err := worker.Publish(f.ctx, request.AssetVersionID, false); err != nil {
				t.Fatalf("Publish: %v", err)
			}
			if got := mediaState(t, f.pool, request.AssetVersionID); got != StateReady {
				t.Fatalf("state = %s, want READY", got)
			}
			key, duration := readPublication(t, f.mediaFixture, request.AssetVersionID)
			if !publicKeyPattern.MatchString(key) || !strings.HasSuffix(key, tc.extension) {
				t.Fatalf("public key = %q", key)
			}
			if bucket.copies[key] != request.StorageObjectKey {
				t.Fatalf("the public copy came from %q, want %q", bucket.copies[key], request.StorageObjectKey)
			}
			if bucket.names[0] != filename {
				t.Fatalf("the copy was given the name %q, want %q", bucket.names[0], filename)
			}
			if tc.kind == KindAudio {
				if duration == nil || *duration != 3 || prober.calls != 1 {
					t.Fatalf("audio duration = %v after %d probes, want 3 s from one probe", duration, prober.calls)
				}
			} else if duration != nil || prober.calls != 0 {
				t.Fatalf("a %s was probed for a duration", tc.kind)
			}
			var visibility string
			if err := f.pool.QueryRow(f.ctx, `SELECT ma.visibility::text FROM media_assets ma JOIN media_asset_versions v ON v.logical_asset_id = ma.id WHERE v.id = $1::uuid`, request.AssetVersionID).Scan(&visibility); err != nil || visibility != "PUBLIC" {
				t.Fatalf("visibility = %q, %v", visibility, err)
			}
			var audits int
			if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM audit_events WHERE action = 'MEDIA_PUBLISHED' AND target_id = $1`, request.AssetVersionID).Scan(&audits); err != nil || audits != 1 {
				t.Fatalf("MEDIA_PUBLISHED audits = %d, %v", audits, err)
			}

			// A second delivery of the same work changes nothing.
			if err := worker.Publish(f.ctx, request.AssetVersionID, true); err != nil {
				t.Fatalf("replaying Publish: %v", err)
			}
			if bucket.count() != 1 {
				t.Fatalf("public copies after a replay = %d, want 1", bucket.count())
			}
		})
	}
}

// The database refuses a public key on a version that is not READY, and a READY
// public kind without one, whatever the application asks.
func TestPublicCopyIsRecordedOnlyWithReady(t *testing.T) {
	f := newTrustedUploadFixture(t)
	request := f.mustStage(t, KindDocument, "application/pdf", trustedFixtureFile(t, "one-page.pdf"), "object-v1")
	if _, err := f.trusted.CompleteUpload(f.ctx, request); err != nil {
		t.Fatal(err)
	}
	key := "media/" + uuid.NewString() + "/" + uuid.NewString() + ".pdf"
	if _, err := f.pool.Exec(f.ctx, `UPDATE media_asset_versions SET public_key = $1 WHERE id = $2::uuid`, key, request.AssetVersionID); err == nil {
		t.Fatal("a public key was recorded on a VALIDATED version")
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE media_asset_versions SET state = 'READY' WHERE id = $1::uuid`, request.AssetVersionID); err == nil {
		t.Fatal("a PDF became READY without its public copy")
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE media_asset_versions SET state = 'READY', public_key = 'media/not-a-key.pdf' WHERE id = $1::uuid`, request.AssetVersionID); err == nil {
		t.Fatal("a malformed public key was accepted")
	}

	audio := f.mustStage(t, KindAudio, "audio/mpeg", trustedFixtureFile(t, "silent-3s.mp3"), "object-v2")
	if _, err := f.trusted.CompleteUpload(f.ctx, audio); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE media_asset_versions SET state = 'READY', public_key = $1 WHERE id = $2::uuid`,
		"media/"+uuid.NewString()+"/"+uuid.NewString()+".mp3", audio.AssetVersionID); err == nil {
		t.Fatal("an audio file became READY without its duration")
	}
}

// T009: an MP3 the probe cannot read fails with AUDIO_UNREADABLE and is never
// copied; an admin retry re-validates and schedules a new publish.
func TestUnreadableAudioFailsAndCanBeRetried(t *testing.T) {
	f := newTrustedUploadFixture(t)
	bucket := &fakePublicBucket{store: f.store}
	prober := &fakeAudioProber{err: ErrAudioUnreadable}
	worker := publishWorker(t, f.mediaFixture, bucket, prober)

	request := f.mustStage(t, KindAudio, "audio/mpeg", trustedFixtureFile(t, "silent-3s.mp3"), "object-v1")
	if _, err := f.trusted.CompleteUpload(f.ctx, request); err != nil {
		t.Fatal(err)
	}
	if err := worker.Publish(f.ctx, request.AssetVersionID, false); err != nil {
		t.Fatalf("an unreadable file is a recorded outcome, not a retry: %v", err)
	}
	if got := mediaState(t, f.pool, request.AssetVersionID); got != StateProcessFailed {
		t.Fatalf("state = %s, want PROCESS_FAILED", got)
	}
	var category string
	if err := f.pool.QueryRow(f.ctx, `SELECT last_failure_category FROM media_asset_versions WHERE id = $1::uuid`, request.AssetVersionID).Scan(&category); err != nil || category != "AUDIO_UNREADABLE" {
		t.Fatalf("failure category = %q, %v", category, err)
	}
	if bucket.count() != 0 {
		t.Fatal("an unreadable file reached the public bucket")
	}

	if err := f.trusted.Retry(f.ctx, RetryRequest{
		AssetVersionID: request.AssetVersionID, AdminAccountID: f.adminID, ActorDescriptor: f.adminID,
	}); err != nil {
		t.Fatalf("Retry: %v", err)
	}
	if got := mediaState(t, f.pool, request.AssetVersionID); got != StateValidated {
		t.Fatalf("state after retry = %s, want VALIDATED", got)
	}
	if publishes := countEvents(t, f, "media.publish_requested", request.AssetVersionID); publishes != 2 {
		t.Fatalf("publish intents after a retry = %d, want 2", publishes)
	}
	assertNoScanEvidence(t, f, request.AssetVersionID)
}

// A transient copy failure is retried by the queue, and recorded as
// PUBLISH_FAILED only on the last attempt.
func TestTransientPublishFailureRetriesThenFails(t *testing.T) {
	f := newTrustedUploadFixture(t)
	bucket := &fakePublicBucket{store: f.store, fail: errors.New("provider unavailable")}
	worker := publishWorker(t, f.mediaFixture, bucket, &fakeAudioProber{seconds: 1})
	request := f.mustStage(t, KindImage, "image/png", trustedFixtureFile(t, "cover.png"), "object-v1")
	if _, err := f.trusted.CompleteUpload(f.ctx, request); err != nil {
		t.Fatal(err)
	}
	if err := worker.Publish(f.ctx, request.AssetVersionID, false); err == nil {
		t.Fatal("a transient failure was not returned for a queue retry")
	}
	if got := mediaState(t, f.pool, request.AssetVersionID); got != StateValidated {
		t.Fatalf("state after a retryable failure = %s, want VALIDATED", got)
	}
	if err := worker.Publish(f.ctx, request.AssetVersionID, true); err != nil {
		t.Fatalf("the last attempt should record the failure: %v", err)
	}
	var category string
	if err := f.pool.QueryRow(f.ctx, `SELECT last_failure_category FROM media_asset_versions WHERE id = $1::uuid`, request.AssetVersionID).Scan(&category); err != nil || category != "PUBLISH_FAILED" {
		t.Fatalf("failure category = %q, %v", category, err)
	}
	if got := mediaState(t, f.pool, request.AssetVersionID); got != StateProcessFailed {
		t.Fatalf("state = %s, want PROCESS_FAILED", got)
	}

	// A worker built without a public bucket never publishes.
	second := f.mustStage(t, KindImage, "image/png", trustedFixtureFile(t, "cover.png"), "object-v2")
	if _, err := f.trusted.CompleteUpload(f.ctx, second); err != nil {
		t.Fatal(err)
	}
	unconfigured := publishWorker(t, f.mediaFixture, nil, nil)
	if err := unconfigured.Publish(f.ctx, second.AssetVersionID, false); err == nil {
		t.Fatal("a worker with no public bucket reported success")
	}
}

// In scanner mode the publish step waits for the passed scan: a scanned PDF is
// SCAN_PASSED with one publish intent, never READY straight from the scan.
func TestScannerModePublishesOnlyAfterTheScanPasses(t *testing.T) {
	f := newMediaFixture(t)
	request, _ := f.beginUploadOfKind(t, KindDocument, "application/pdf", trustedFixtureFile(t, "one-page.pdf"), "object-v1")
	if _, err := f.service.CompleteUpload(f.ctx, request); err != nil {
		t.Fatal(err)
	}
	worker := f.scanningWorker(t, ScanPassed)
	if err := worker.Scan(f.ctx, request.AssetVersionID); err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if got := mediaState(t, f.pool, request.AssetVersionID); got != StateScanPassed {
		t.Fatalf("state after a passed scan = %s, want SCAN_PASSED", got)
	}
	var publishes int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM outbox_events WHERE event_type = 'media.publish_requested' AND aggregate_id = $1::uuid`, request.AssetVersionID).Scan(&publishes); err != nil || publishes != 1 {
		t.Fatalf("publish intents = %d, %v", publishes, err)
	}
	publishNow(t, f, request.AssetVersionID)
}

// FR-015: an abandoned multipart upload of a new kind is cleaned up like any
// other: the provider upload is aborted, the half-assembled object deleted, and
// the version never leaves UPLOADED, so nothing can attach or publish it.
func TestAbandonedAudioAndDocumentUploadsAreCleanedUpAndNeverReady(t *testing.T) {
	for _, tc := range []struct {
		kind        AssetKind
		contentType string
		fixture     string
	}{
		{KindAudio, "audio/mpeg", "silent-3s.mp3"},
		{KindDocument, "application/pdf", "one-page.pdf"},
	} {
		t.Run(string(tc.kind), func(t *testing.T) {
			f := newMediaFixture(t)
			body := trustedFixtureFile(t, tc.fixture)
			store := &multipartTestStore{integrationObjectStore: f.store, bytes: body}
			f.service.now = func() time.Time { return time.Now().Add(-multipartLifetime - time.Hour) }
			request := UploadRequest{ClientRequestID: uuid.NewString(), OwnerAccountID: f.uploaderID, Kind: tc.kind, ContentType: tc.contentType, SizeBytes: int64(len(body))}
			record := newUploadRecord(request, f.service.now, multipartLifetime)
			record.multipart = true
			if err := f.service.persistUpload(f.ctx, request, record); err != nil {
				t.Fatal(err)
			}
			id, err := store.CreateMultipartUpload(f.ctx, record.objectKey, tc.contentType)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.CompleteMultipartUpload(f.ctx, record.objectKey, id, []int32{1}, []string{"\"part-1\""}); err != nil {
				t.Fatal(err)
			}
			if count, err := CleanupAbandonedMultipartUploads(f.ctx, f.pool, store, 10); count != 1 || err != nil {
				t.Fatalf("cleanup = %d, %v", count, err)
			}
			if store.version != "" || store.aborts != 1 {
				t.Fatal("the abandoned object or provider upload survived cleanup")
			}
			if got := mediaState(t, f.pool, record.assetVersionID); got != StateUploaded {
				t.Fatalf("an abandoned upload reached %s", got)
			}
			bucket := &fakePublicBucket{store: f.store}
			if err := publishWorker(t, f, bucket, &fakeAudioProber{seconds: 1}).Publish(f.ctx, record.assetVersionID, true); err != nil {
				t.Fatal(err)
			}
			if bucket.count() != 0 {
				t.Fatal("an abandoned upload was published")
			}
		})
	}
}
