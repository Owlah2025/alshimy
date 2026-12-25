//go:build integration

package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// The trusted-upload launch profile, end to end.
//
// Every test here asserts two things at once: that the approved MP4 video, MP3
// audio, PDF documents and JPEG/PNG/WebP images actually reach the admin's
// intended outcome, and that
// nothing on the way records or implies malware scanning. Anything outside the
// profile must stay refused or scanner-gated.

// trustedFixture wraps the shared media fixture with a TRUSTED_UPLOAD
// Service over the same database and object store, so a single run can compare
// the two operating modes against identical data.
type trustedUploadFixture struct {
	*mediaFixture
	trusted  *Service
	lessonID string
}

func newTrustedUploadFixture(t *testing.T) *trustedUploadFixture {
	t.Helper()
	base := newMediaFixture(t)
	return &trustedUploadFixture{
		mediaFixture: base,
		trusted:      trustedServiceOver(t, base, ServiceOptions{}),
		lessonID:     uuid.NewString(),
	}
}

// trustedServiceOver builds a TRUSTED_UPLOAD Service sharing the fixture's
// pool, store and outbox. The scanner boundary is deliberately one that always
// errors: a trusted deployment has no scanner, so any test that accidentally
// reached a scan would fail rather than quietly pass.
func trustedServiceOver(t *testing.T, base *mediaFixture, overrides ServiceOptions) *Service {
	t.Helper()
	unavailable, err := NewUnavailableScanner("no scanner is configured in the trusted-upload launch profile")
	if err != nil {
		t.Fatalf("constructing the unavailable scanner: %v", err)
	}
	adapter, err := NewScannerAdapter(unavailable)
	if err != nil {
		t.Fatalf("constructing the scanner adapter: %v", err)
	}
	options := ServiceOptions{
		DB: base.pool, Store: base.store, Outbox: base.writer, Scanner: adapter,
		UploadURLExpiry: 15 * time.Minute, MaxUploadBytes: 10 * 1024 * 1024,
		OperatingMode:    OperatingModeTrustedUpload,
		AudioMaxBytes:    overrides.AudioMaxBytes,
		DocumentMaxBytes: overrides.DocumentMaxBytes,
		ImageMaxBytes:    overrides.ImageMaxBytes,
	}
	service, err := NewService(options)
	if err != nil {
		t.Fatalf("constructing the trusted media service: %v", err)
	}
	return service
}

func trustedMP4() []byte {
	header := append([]byte{0, 0, 0, 24}, []byte("ftypisom")...)
	return append(header, make([]byte, 32)...)
}

func trustedPDF() []byte {
	return []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\ntrailer\n%%EOF\n")
}

// trustedFixtureFile reads one of the committed upload fixtures (T003).
func trustedFixtureFile(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("reading testdata/%s: %v", name, err)
	}
	return body
}

// stage issues an upload intent through the given Service, puts the bytes in
// the fake store under the returned quarantine key, and returns the completion
// evidence a browser would send.
func (f *trustedUploadFixture) stage(
	t *testing.T, service *Service, kind AssetKind, contentType string, body []byte, objectVersion string,
) (CompleteUploadRequest, error) {
	t.Helper()
	ticket, err := service.BeginUpload(f.ctx, UploadRequest{
		OwnerAccountID: f.uploaderID, OwnerKind: "lesson", OwnerID: f.lessonID,
		Kind: kind, ContentType: contentType, SizeBytes: int64(len(body)),
	})
	if err != nil {
		return CompleteUploadRequest{}, err
	}
	key := fmt.Sprintf("quarantine/%s/%s/source", f.uploaderID, ticket.AssetVersionID)
	f.store.put(key, objectVersion, body)
	sum := sha256.Sum256(body)
	return CompleteUploadRequest{
		OwnerAccountID: f.uploaderID, AssetVersionID: ticket.AssetVersionID,
		ProviderEventID: "upload-" + ticket.AssetVersionID, StorageObjectKey: key,
		StorageObjectVersion: objectVersion, ContentType: contentType,
		SizeBytes: int64(len(body)), SHA256Hex: hex.EncodeToString(sum[:]),
	}, nil
}

func (f *trustedUploadFixture) mustStage(
	t *testing.T, kind AssetKind, contentType string, body []byte, objectVersion string,
) CompleteUploadRequest {
	t.Helper()
	request, err := f.stage(t, f.trusted, kind, contentType, body, objectVersion)
	if err != nil {
		t.Fatalf("staging a trusted %s upload: %v", kind, err)
	}
	return request
}

func countEvents(t *testing.T, f *trustedUploadFixture, eventType, assetVersionID string) int {
	t.Helper()
	var count int
	if err := f.pool.QueryRow(f.ctx, `
		SELECT count(*) FROM outbox_events
		WHERE source_module = 'MEDIA_AND_ASSETS' AND event_type = $1 AND aggregate_id = $2::uuid
	`, eventType, assetVersionID).Scan(&count); err != nil {
		t.Fatalf("counting %s events: %v", eventType, err)
	}
	return count
}

// assertNoScanEvidence is the trusted-upload §5 assertion, applied everywhere the
// trusted path runs: no scan attempt row, no scan provenance, no scan work.
func assertNoScanEvidence(t *testing.T, f *trustedUploadFixture, assetVersionID string) {
	t.Helper()
	var scanAttempts int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM scan_attempts WHERE asset_version_id = $1::uuid`, assetVersionID).Scan(&scanAttempts); err != nil {
		t.Fatalf("counting scan attempts: %v", err)
	}
	if scanAttempts != 0 {
		t.Fatalf("scan attempts = %d, want 0: the trusted path fabricated scan evidence", scanAttempts)
	}
	var scanProvenance *string
	if err := f.pool.QueryRow(f.ctx, `SELECT successful_scan_attempt_id::text FROM media_asset_versions WHERE id = $1::uuid`, assetVersionID).Scan(&scanProvenance); err != nil {
		t.Fatalf("reading scan provenance: %v", err)
	}
	if scanProvenance != nil {
		t.Fatal("the trusted path recorded successful scan provenance")
	}
	if scans := countEvents(t, f, "media.scan_requested", assetVersionID); scans != 0 {
		t.Fatalf("media.scan_requested events = %d, want 0", scans)
	}
}

func assertValidationEvidence(t *testing.T, f *trustedUploadFixture, request CompleteUploadRequest) {
	t.Helper()
	var outcome, validator, profile, declaredType, objectVersion, sha string
	var verifiedSize int64
	if err := f.pool.QueryRow(f.ctx, `
		SELECT va.outcome::text, va.validator_identity, va.profile, va.declared_content_type,
		       va.storage_object_version, va.sha256_hex, va.verified_size_bytes
		FROM validation_attempts va
		JOIN media_asset_versions mav ON mav.successful_validation_attempt_id = va.id
		WHERE mav.id = $1::uuid
	`, request.AssetVersionID).Scan(&outcome, &validator, &profile, &declaredType, &objectVersion, &sha, &verifiedSize); err != nil {
		t.Fatalf("reading validation evidence: %v", err)
	}
	if outcome != "PASSED" || profile != TrustedValidationProfile {
		t.Fatalf("validation evidence = %s/%s, want PASSED/%s", outcome, profile, TrustedValidationProfile)
	}
	if strings.Contains(strings.ToLower(validator), "scan") {
		t.Fatalf("validator identity %q reads as a scanner", validator)
	}
	if objectVersion != request.StorageObjectVersion || !strings.EqualFold(sha, request.SHA256Hex) {
		t.Fatal("validation evidence is not bound to the exact stored object version")
	}
	if verifiedSize != request.SizeBytes || !strings.EqualFold(declaredType, request.ContentType) {
		t.Fatal("validation evidence does not record the verified size and declared type")
	}
}

func TestTrustedVideoValidatesThenProcessesToReady(t *testing.T) {
	f := newTrustedUploadFixture(t)
	request := f.mustStage(t, KindVideo, "video/mp4", trustedMP4(), "object-v1")

	completed, err := f.trusted.CompleteUpload(f.ctx, request)
	if err != nil {
		t.Fatalf("completing a trusted video upload: %v", err)
	}
	if completed.State != StateValidated {
		t.Fatalf("state after completion = %q, want VALIDATED", completed.State)
	}
	if got := mediaState(t, f.pool, request.AssetVersionID); got != StateValidated {
		t.Fatalf("persisted state = %q, want VALIDATED", got)
	}
	assertNoScanEvidence(t, f, request.AssetVersionID)
	assertValidationEvidence(t, f, request)
	if transcodes := countEvents(t, f, "media.transcode_requested", request.AssetVersionID); transcodes != 1 {
		t.Fatalf("media.transcode_requested events = %d, want exactly 1", transcodes)
	}

	// The worker is mode-agnostic: it claims the version on its validation
	// provenance and still demands real FFmpeg evidence before READY.
	var operationID string
	if err := f.pool.QueryRow(f.ctx, `
		SELECT safe_payload->>'operation_id' FROM outbox_events
		WHERE event_type = 'media.transcode_requested' AND aggregate_id = $1::uuid
	`, request.AssetVersionID).Scan(&operationID); err != nil {
		t.Fatalf("reading the transcode operation ID: %v", err)
	}
	worker := trustedWorker(t, f, func(_ context.Context, object ObjectVersion) (TranscodeResult, error) {
		prefix := processingOutputPrefix(object.AssetVersionID, object.ProcessingOperationID)
		return TranscodeResult{
			TrustedDurationMS: 90000,
			OutputPrefix:      prefix,
			PublicKey:         testFilmAddress(object.AssetVersionID),
			Renditions: []Rendition{{
				Name: "720p", StorageObjectKey: prefix + "/720p/playlist.m3u8",
				Width: 1280, Height: 720, BitrateKbps: 2800, DurationMS: 90000,
			}},
			ExpectedRenditions: []string{"720p"},
		}, nil
	})
	if err := worker.Transcode(f.ctx, request.AssetVersionID, operationID); err != nil {
		t.Fatalf("transcoding a validated video: %v", err)
	}
	if got := mediaState(t, f.pool, request.AssetVersionID); got != StateReady {
		t.Fatalf("state after processing = %q, want READY", got)
	}
	assertNoScanEvidence(t, f, request.AssetVersionID)

	var processingAttempt *string
	var duration *int64
	if err := f.pool.QueryRow(f.ctx, `
		SELECT successful_processing_attempt_id::text, trusted_duration_ms
		FROM media_asset_versions WHERE id = $1::uuid
	`, request.AssetVersionID).Scan(&processingAttempt, &duration); err != nil {
		t.Fatalf("reading processing evidence: %v", err)
	}
	if processingAttempt == nil || duration == nil || *duration != 90000 {
		t.Fatal("a READY trusted video lacks trusted processing evidence")
	}
}

// A trusted audio file, PDF or image is VALIDATED with one publish intent: it
// is made READY only by the publish step, which copies it to the public bucket
// (publish_integration_test.go). Nothing is scanned or transcoded.
func TestTrustedFilesAreValidatedThenScheduledForPublishing(t *testing.T) {
	cases := map[string]struct {
		kind        AssetKind
		contentType string
		body        func(*testing.T) []byte
	}{
		"MP3": {KindAudio, "audio/mpeg", func(t *testing.T) []byte { return trustedFixtureFile(t, "silent-3s.mp3") }},
		"PDF": {KindDocument, "application/pdf", func(t *testing.T) []byte { return trustedFixtureFile(t, "one-page.pdf") }},
		"PNG": {KindImage, "image/png", func(t *testing.T) []byte { return trustedFixtureFile(t, "cover.png") }},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newTrustedUploadFixture(t)
			request := f.mustStage(t, tc.kind, tc.contentType, tc.body(t), "object-v1")

			completed, err := f.trusted.CompleteUpload(f.ctx, request)
			if err != nil {
				t.Fatalf("completing a trusted %s upload: %v", name, err)
			}
			if completed.State != StateValidated {
				t.Fatalf("state after completion = %q, want VALIDATED", completed.State)
			}
			if got := mediaState(t, f.pool, request.AssetVersionID); got != StateValidated {
				t.Fatalf("persisted state = %q, want VALIDATED", got)
			}
			assertNoScanEvidence(t, f, request.AssetVersionID)
			assertValidationEvidence(t, f, request)
			if transcodes := countEvents(t, f, "media.transcode_requested", request.AssetVersionID); transcodes != 0 {
				t.Fatalf("media.transcode_requested events = %d, want 0", transcodes)
			}
			if publishes := countEvents(t, f, "media.publish_requested", request.AssetVersionID); publishes != 1 {
				t.Fatalf("media.publish_requested events = %d, want 1", publishes)
			}
			// It is not READY without its public copy.
			if _, err := f.pool.Exec(f.ctx, `UPDATE media_asset_versions SET state = 'READY' WHERE id = $1::uuid`, request.AssetVersionID); err == nil {
				t.Fatal("a validated file was made READY without its public copy")
			}
		})
	}
}

func TestTrustedModeRefusesEverythingOutsideTheProfile(t *testing.T) {
	f := newTrustedUploadFixture(t)
	cases := map[string]struct {
		kind        AssetKind
		contentType string
	}{
		"webm video":        {KindVideo, "video/webm"},
		"wav audio":         {KindAudio, "audio/wav"},
		"image as document": {KindDocument, "image/png"},
		"gif image":         {KindImage, "image/gif"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := f.trusted.BeginUpload(f.ctx, UploadRequest{
				OwnerAccountID: f.uploaderID, OwnerKind: "lesson", OwnerID: f.lessonID,
				Kind: tc.kind, ContentType: tc.contentType, SizeBytes: 1024,
			})
			if !errors.Is(err, ErrValidation) || !errors.Is(err, ErrFileTypeNotAllowed) {
				t.Fatalf("BeginUpload(%s, %s) = %v, want a validation refusal that names the type", tc.kind, tc.contentType, err)
			}
		})
	}
}

func TestTrustedCompletionAuthorizesTheUploadingActiveAdmin(t *testing.T) {
	f := newTrustedUploadFixture(t)

	t.Run("another admin cannot complete", func(t *testing.T) {
		request := f.mustStage(t, KindDocument, "application/pdf", trustedPDF(), "object-other-admin")
		other := seedAccount(t, f, "ADMIN", "ACTIVE")
		request.OwnerAccountID = other
		if _, err := f.trusted.CompleteUpload(f.ctx, request); !errors.Is(err, ErrNotAuthorized) {
			t.Fatalf("completion by another admin = %v, want ErrNotAuthorized", err)
		}
	})

	t.Run("a student cannot complete", func(t *testing.T) {
		request := f.mustStage(t, KindDocument, "application/pdf", trustedPDF(), "object-student")
		request.OwnerAccountID = seedAccount(t, f, "STUDENT", "ACTIVE")
		if _, err := f.trusted.CompleteUpload(f.ctx, request); !errors.Is(err, ErrNotAuthorized) {
			t.Fatalf("completion by a Student = %v, want ErrNotAuthorized", err)
		}
	})

	t.Run("a suspended owner cannot complete", func(t *testing.T) {
		request := f.mustStage(t, KindDocument, "application/pdf", trustedPDF(), "object-suspended")
		if _, err := f.pool.Exec(f.ctx, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1::uuid`, f.uploaderID); err != nil {
			t.Fatalf("suspending the admin: %v", err)
		}
		defer func() {
			if _, err := f.pool.Exec(f.ctx, `UPDATE accounts SET status = 'ACTIVE' WHERE id = $1::uuid`, f.uploaderID); err != nil {
				t.Fatalf("restoring the admin: %v", err)
			}
		}()
		if _, err := f.trusted.CompleteUpload(f.ctx, request); !errors.Is(err, ErrNotAuthorized) {
			t.Fatalf("completion by a suspended admin = %v, want ErrNotAuthorized", err)
		}
	})

	t.Run("a student cannot begin an upload", func(t *testing.T) {
		_, err := f.trusted.BeginUpload(f.ctx, UploadRequest{
			OwnerAccountID: seedAccount(t, f, "STUDENT", "ACTIVE"), OwnerKind: "lesson", OwnerID: f.lessonID,
			Kind: KindDocument, ContentType: "application/pdf", SizeBytes: 1024,
		})
		if !errors.Is(err, ErrNotAuthorized) {
			t.Fatalf("upload by a student = %v, want ErrNotAuthorized", err)
		}
	})
}

func TestTrustedValidationRefusesEveryEvidenceMismatch(t *testing.T) {
	cases := map[string]struct {
		kind        AssetKind
		contentType string
		body        []byte
		mutate      func(*CompleteUploadRequest)
	}{
		"actual size mismatch": {
			KindDocument, "application/pdf", trustedPDF(),
			func(r *CompleteUploadRequest) { r.SizeBytes += 8 },
		},
		"checksum mismatch": {
			KindDocument, "application/pdf", trustedPDF(),
			func(r *CompleteUploadRequest) { r.SHA256Hex = strings.Repeat("a", 64) },
		},
		"wrong object version": {
			KindDocument, "application/pdf", trustedPDF(),
			func(r *CompleteUploadRequest) { r.StorageObjectVersion = "object-does-not-exist" },
		},
		"declared PDF is really an MP3": {
			KindDocument, "application/pdf", trustedFixtureFile(t, "silent-3s.mp3"), nil,
		},
		"declared MP4 is really a PDF": {
			KindVideo, "video/mp4", trustedPDF(), nil,
		},
		"declared MP3 is really a WAV renamed .mp3": {
			KindAudio, "audio/mpeg", trustedFixtureFile(t, "not-audio.mp3"), nil,
		},
		"declared MP3 is really a PDF": {
			KindAudio, "audio/mpeg", trustedPDF(), nil,
		},
		"declared PNG is really a PDF": {
			KindImage, "image/png", trustedPDF(), nil,
		},
		"declared JPEG is really a PNG": {
			KindImage, "image/jpeg", trustedFixtureFile(t, "cover.png"), nil,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newTrustedUploadFixture(t)
			request := f.mustStage(t, tc.kind, tc.contentType, tc.body, "object-v1")
			if tc.mutate != nil {
				tc.mutate(&request)
			}
			_, err := f.trusted.CompleteUpload(f.ctx, request)
			if err == nil {
				t.Fatal("invalid completion evidence was accepted")
			}
			if !errors.Is(err, ErrValidation) && !errors.Is(err, ErrConflict) && !errors.Is(err, ErrNotFound) {
				t.Fatalf("refusal = %v, want a validation, conflict or not-found refusal", err)
			}
			// A refused object is non-deliverable and carries no evidence at all.
			if got := mediaState(t, f.pool, request.AssetVersionID); got == StateReady || got == StateValidated {
				t.Fatalf("state after a refused completion = %q, want a non-deliverable state", got)
			}
			var validations int
			if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM validation_attempts WHERE asset_version_id = $1::uuid`, request.AssetVersionID).Scan(&validations); err != nil {
				t.Fatalf("counting validation attempts: %v", err)
			}
			if validations != 0 {
				t.Fatalf("validation attempts = %d, want 0 after a refusal", validations)
			}
			assertNoScanEvidence(t, f, request.AssetVersionID)
		})
	}
}

func TestTrustedScannerModeIsUnchangedByTheTrustedProfile(t *testing.T) {
	f := newTrustedUploadFixture(t)
	// f.service is the ordinary SCANNER-mode Service over the same database.
	request, _ := f.beginUpload(KindVideo, "object-scanner-v1")
	completed, err := f.service.CompleteUpload(f.ctx, request)
	if err != nil {
		t.Fatalf("completing a scanner-mode upload: %v", err)
	}
	if completed.State != StateQuarantined {
		t.Fatalf("scanner-mode completion state = %q, want QUARANTINED", completed.State)
	}
	if scans := countEvents(t, f, "media.scan_requested", request.AssetVersionID); scans != 1 {
		t.Fatalf("media.scan_requested events = %d, want exactly 1 in scanner mode", scans)
	}
	var validations int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM validation_attempts WHERE asset_version_id = $1::uuid`, request.AssetVersionID).Scan(&validations); err != nil {
		t.Fatalf("counting validation attempts: %v", err)
	}
	if validations != 0 {
		t.Fatalf("validation attempts = %d, want 0 in scanner mode", validations)
	}
}

func TestTrustedCompletionIsIdempotentUnderReplay(t *testing.T) {
	f := newTrustedUploadFixture(t)
	request := f.mustStage(t, KindDocument, "application/pdf", trustedPDF(), "object-v1")

	first, err := f.trusted.CompleteUpload(f.ctx, request)
	if err != nil || first.State != StateValidated {
		t.Fatalf("first completion = %+v, err=%v; want VALIDATED", first, err)
	}
	replay, err := f.trusted.CompleteUpload(f.ctx, request)
	if err != nil {
		t.Fatalf("replaying the completion: %v", err)
	}
	if !replay.Duplicate || replay.State != StateValidated {
		t.Fatalf("replay = %+v, want a duplicate still VALIDATED", replay)
	}
	if publishes := countEvents(t, f, "media.publish_requested", request.AssetVersionID); publishes != 1 {
		t.Fatalf("media.publish_requested events after replay = %d, want 1", publishes)
	}
	var validations int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM validation_attempts WHERE asset_version_id = $1::uuid`, request.AssetVersionID).Scan(&validations); err != nil {
		t.Fatalf("counting validation attempts: %v", err)
	}
	if validations != 1 {
		t.Fatalf("validation attempts after replay = %d, want exactly 1", validations)
	}

	// The same provider event carrying different evidence is a conflict, not a
	// second pass.
	tampered := request
	tampered.SHA256Hex = strings.Repeat("b", 64)
	if _, err := f.trusted.CompleteUpload(f.ctx, tampered); !errors.Is(err, ErrConflict) {
		t.Fatalf("replay with different evidence = %v, want ErrConflict", err)
	}
}

// FR-011, FR-012, FR-013: each kind has its own per-file cap, and the intent
// records that cap so completion re-checks the same number.
func TestTrustedFileSizeBoundsAreEnforced(t *testing.T) {
	f := newTrustedUploadFixture(t)
	pdf := trustedPDF()
	// Bounds tightened to the size of the fixture bytes so the rule can be
	// proven without materialising 50 MB objects.
	bounded := trustedServiceOver(t, f.mediaFixture, ServiceOptions{
		AudioMaxBytes: 64, DocumentMaxBytes: int64(len(pdf)), ImageMaxBytes: 32,
	})

	for _, tc := range []struct {
		kind        AssetKind
		contentType string
		limit       int64
	}{
		{KindDocument, "application/pdf", int64(len(pdf))},
		{KindAudio, "audio/mpeg", 64},
		{KindImage, "image/png", 32},
	} {
		t.Run(string(tc.kind), func(t *testing.T) {
			_, err := bounded.BeginUpload(f.ctx, UploadRequest{
				OwnerAccountID: f.uploaderID, Kind: tc.kind, ContentType: tc.contentType, SizeBytes: tc.limit + 1,
			})
			if !errors.Is(err, ErrValidation) {
				t.Fatalf("oversized %s = %v, want a validation refusal", tc.kind, err)
			}
			ticket, err := bounded.BeginUpload(f.ctx, UploadRequest{
				OwnerAccountID: f.uploaderID, Kind: tc.kind, ContentType: tc.contentType, SizeBytes: tc.limit,
			})
			if err != nil {
				t.Fatalf("a %s at its limit was refused: %v", tc.kind, err)
			}
			var maxSize int64
			if err := f.pool.QueryRow(f.ctx, `SELECT max_size_bytes FROM upload_intents WHERE asset_version_id = $1::uuid`, ticket.AssetVersionID).Scan(&maxSize); err != nil {
				t.Fatalf("reading the intent bound: %v", err)
			}
			if maxSize != tc.limit {
				t.Fatalf("intent max_size_bytes = %d, want the %s bound %d", maxSize, tc.kind, tc.limit)
			}
		})
	}

	t.Run("the default caps", func(t *testing.T) {
		limits := resolveUploadLimits(ServiceOptions{MaxUploadBytes: 5 * 1024 * 1024 * 1024})
		if limits.perFile(KindAudio) != 500*1024*1024 || limits.perFile(KindDocument) != 50*1024*1024 || limits.perFile(KindImage) != 5*1024*1024 {
			t.Fatalf("default caps = %d/%d/%d", limits.perFile(KindAudio), limits.perFile(KindDocument), limits.perFile(KindImage))
		}
		// Spec 005: a film has 4 GB of its own below the site's ceiling, and a
		// lower ceiling still wins.
		if limits.perFile(KindVideo) != 4*1024*1024*1024 {
			t.Fatalf("default cap of a film = %d", limits.perFile(KindVideo))
		}
		if low := resolveUploadLimits(ServiceOptions{MaxUploadBytes: 1024}).perFile(KindVideo); low != 1024 {
			t.Fatalf("a film below a ceiling of 1024 bytes may have %d", low)
		}
	})
}

func TestTrustedRetryRevalidatesAndNeverSchedulesAScan(t *testing.T) {
	f := newTrustedUploadFixture(t)
	request := f.mustStage(t, KindVideo, "video/mp4", trustedMP4(), "object-v1")
	if _, err := f.trusted.CompleteUpload(f.ctx, request); err != nil {
		t.Fatalf("completing a trusted video upload: %v", err)
	}
	var operationID string
	if err := f.pool.QueryRow(f.ctx, `
		SELECT safe_payload->>'operation_id' FROM outbox_events
		WHERE event_type = 'media.transcode_requested' AND aggregate_id = $1::uuid
	`, request.AssetVersionID).Scan(&operationID); err != nil {
		t.Fatalf("reading the transcode operation ID: %v", err)
	}

	failing := trustedWorker(t, f, func(context.Context, ObjectVersion) (TranscodeResult, error) {
		return TranscodeResult{}, errors.New("ffmpeg exited non-zero")
	})
	if err := failing.Transcode(f.ctx, request.AssetVersionID, operationID); err == nil {
		t.Fatal("a failing processor reported success")
	}
	if got := mediaState(t, f.pool, request.AssetVersionID); got != StateProcessFailed {
		t.Fatalf("state after a processing failure = %q, want PROCESS_FAILED", got)
	}

	if err := f.trusted.Retry(f.ctx, RetryRequest{
		AssetVersionID: request.AssetVersionID, AdminAccountID: f.adminID, ActorDescriptor: f.adminID,
	}); err != nil {
		t.Fatalf("retrying a trusted video: %v", err)
	}
	if got := mediaState(t, f.pool, request.AssetVersionID); got != StateValidated {
		t.Fatalf("state after a trusted retry = %q, want VALIDATED", got)
	}
	assertNoScanEvidence(t, f, request.AssetVersionID)
	if transcodes := countEvents(t, f, "media.transcode_requested", request.AssetVersionID); transcodes != 2 {
		t.Fatalf("media.transcode_requested events = %d, want 2 after one retry", transcodes)
	}
	// A film goes back on the proof that it has: the worker compares the original
	// with it when it fetches it (spec 005, FR-015).
	if proofs := passedProofs(t, f, request); proofs != 1 {
		t.Fatalf("a film has %d proofs after a retry, want the one of its first check", proofs)
	}

	// The retry of every other kind re-proves the exact object version rather than
	// inheriting the earlier pass, so a second immutable attempt exists for the
	// same bytes.
	sound := f.mustStage(t, KindAudio, "audio/mpeg", trustedFixtureFile(t, "silent-3s.mp3"), "object-v2")
	if _, err := f.trusted.CompleteUpload(f.ctx, sound); err != nil {
		t.Fatalf("completing a trusted MP3 upload: %v", err)
	}
	unreadable := publishWorker(t, f.mediaFixture, &fakePublicBucket{store: f.store}, &fakeAudioProber{err: ErrAudioUnreadable})
	if err := unreadable.Publish(f.ctx, sound.AssetVersionID, false); err != nil {
		t.Fatalf("an unreadable MP3: %v", err)
	}
	if err := f.trusted.Retry(f.ctx, RetryRequest{
		AssetVersionID: sound.AssetVersionID, AdminAccountID: f.adminID, ActorDescriptor: f.adminID,
	}); err != nil {
		t.Fatalf("retrying a trusted MP3: %v", err)
	}
	if got := mediaState(t, f.pool, sound.AssetVersionID); got != StateValidated {
		t.Fatalf("state of an MP3 after a trusted retry = %q, want VALIDATED", got)
	}
	assertNoScanEvidence(t, f, sound.AssetVersionID)
	if proofs := passedProofs(t, f, sound); proofs != 2 {
		t.Fatalf("an MP3 has %d proofs after a retry, want 2", proofs)
	}
}

func passedProofs(t *testing.T, f *trustedUploadFixture, request CompleteUploadRequest) (proofs int) {
	t.Helper()
	if err := f.pool.QueryRow(f.ctx, `
		SELECT count(*) FROM validation_attempts
		WHERE asset_version_id = $1::uuid AND storage_object_version = $2 AND outcome = 'PASSED'
	`, request.AssetVersionID, request.StorageObjectVersion).Scan(&proofs); err != nil {
		t.Fatalf("counting validation attempts: %v", err)
	}
	return proofs
}

func TestTrustedRetryIsRefusedWhenTheDeploymentLeavesTheProfile(t *testing.T) {
	f := newTrustedUploadFixture(t)
	request := f.mustStage(t, KindVideo, "video/mp4", trustedMP4(), "object-v1")
	if _, err := f.trusted.CompleteUpload(f.ctx, request); err != nil {
		t.Fatalf("completing a trusted video upload: %v", err)
	}
	// With a reason that another try can help, or the retry would be refused for that.
	if _, err := f.pool.Exec(f.ctx, `UPDATE media_asset_versions SET state = 'PROCESS_FAILED', last_failure_category = 'TRANSCODE_FAILED' WHERE id = $1::uuid`, request.AssetVersionID); err != nil {
		t.Fatalf("forcing PROCESS_FAILED: %v", err)
	}

	// f.service runs in SCANNER mode. Routing this asset into a scan it never
	// had would be a lie about what happened, so the retry is refused instead.
	err := f.service.Retry(f.ctx, RetryRequest{
		AssetVersionID: request.AssetVersionID, AdminAccountID: f.adminID, ActorDescriptor: f.adminID,
	})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("scanner-mode retry of a trusted asset = %v, want ErrConflict", err)
	}
	if scans := countEvents(t, f, "media.scan_requested", request.AssetVersionID); scans != 0 {
		t.Fatalf("media.scan_requested events = %d, want 0: a trusted asset was routed to a scanner", scans)
	}
}

func TestTrustedWorkerRefusesToProcessAnAssetWithoutProvenance(t *testing.T) {
	f := newTrustedUploadFixture(t)
	request := f.mustStage(t, KindVideo, "video/mp4", trustedMP4(), "object-v1")

	worker := trustedWorker(t, f, func(context.Context, ObjectVersion) (TranscodeResult, error) {
		t.Fatal("the processor ran for an asset with no safety provenance")
		return TranscodeResult{}, nil
	})
	// UPLOADED: no completion, no quarantine, no evidence of any kind.
	if err := worker.Transcode(f.ctx, request.AssetVersionID, uuid.NewString()); err != nil {
		t.Fatalf("transcoding an unprepared asset should be a no-op, got: %v", err)
	}
	if got := mediaState(t, f.pool, request.AssetVersionID); got != StateUploaded {
		t.Fatalf("state = %q, want UPLOADED to be left untouched", got)
	}

	if _, err := f.trusted.CompleteUpload(f.ctx, request); err != nil {
		t.Fatalf("completing a trusted video upload: %v", err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE media_asset_versions SET state = 'PROCESS_FAILED' WHERE id = $1::uuid`, request.AssetVersionID); err != nil {
		t.Fatalf("forcing PROCESS_FAILED: %v", err)
	}
	// A failed asset is not claimable either, so a stale queue item cannot
	// resurrect it.
	if err := worker.Transcode(f.ctx, request.AssetVersionID, uuid.NewString()); err != nil {
		t.Fatalf("transcoding a failed asset should be a no-op, got: %v", err)
	}
	if got := mediaState(t, f.pool, request.AssetVersionID); got != StateProcessFailed {
		t.Fatalf("state = %q, want PROCESS_FAILED to be left untouched", got)
	}
}

func trustedWorker(t *testing.T, f *trustedUploadFixture, process integrationProcessorFunc) *Worker {
	t.Helper()
	unavailable, err := NewUnavailableScanner("no scanner is configured in the trusted-upload launch profile")
	if err != nil {
		t.Fatalf("constructing the unavailable scanner: %v", err)
	}
	adapter, err := NewScannerAdapter(unavailable)
	if err != nil {
		t.Fatalf("constructing the scanner adapter: %v", err)
	}
	worker, err := NewWorker(WorkerOptions{DB: f.pool, Scanner: adapter, Process: process, Outbox: f.writer})
	if err != nil {
		t.Fatalf("constructing the media worker: %v", err)
	}
	return worker
}

func seedAccount(t *testing.T, f *trustedUploadFixture, role, status string) string {
	t.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx, `
		INSERT INTO accounts (normalized_email, email, role, status, display_name, locale, email_verified_at)
		VALUES ($1, $1, $2, $3, 'Seeded', 'ar', now()) RETURNING id::text
	`, "seeded-"+uuid.NewString()+"@example.test", role, status).Scan(&id); err != nil {
		t.Fatalf("seeding a %s/%s account: %v", role, status, err)
	}
	return id
}
