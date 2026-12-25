//go:build integration

package media

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
)

// A film becomes ready in one step (005, research R3): all its levels, the
// evidence and READY are written in one transaction, or none of them. These
// tests hold the rules that the storing of one level after the other held
// before, for the one step that is left.

func renditionFixture(versionID, operationID, name string, width, height, bitrate int, durationMS int64) Rendition {
	prefix := processingOutputPrefix(versionID, operationID)
	return Rendition{
		Name:             name,
		StorageObjectKey: prefix + "/" + name + "/playlist.m3u8",
		Width:            width,
		Height:           height,
		BitrateKbps:      bitrate,
		DurationMS:       durationMS,
	}
}

// twoLevels is a complete result of one try: 720p and 480p.
func twoLevels(versionID, operationID string) TranscodeResult {
	return TranscodeResult{
		OutputPrefix:      processingOutputPrefix(versionID, operationID),
		PublicKey:         testFilmAddress(versionID),
		TrustedDurationMS: 10000,
		Renditions: []Rendition{
			renditionFixture(versionID, operationID, "720p", 1280, 720, 2800, 10000),
			renditionFixture(versionID, operationID, "480p", 854, 480, 1400, 10000),
		},
		ExpectedRenditions: []string{"720p", "480p"},
	}
}

func processingVideo(t *testing.T) (*mediaFixture, *Worker, *time.Time, string, string) {
	t.Helper()
	f, worker, now, versionID := validatedVideoReadyForProcessing(t)
	operationID := uuid.NewString()
	_, applied, err := worker.beginTranscode(f.ctx, versionID, operationID)
	if err != nil || !applied {
		t.Fatalf("beginTranscode: applied=%t, err=%v", applied, err)
	}
	return f, worker, now, versionID, operationID
}

func levelRows(t *testing.T, f *mediaFixture, versionID string) int {
	t.Helper()
	var count int
	if err := f.pool.QueryRow(f.ctx, "SELECT count(*) FROM video_renditions WHERE asset_version_id = $1::uuid", versionID).Scan(&count); err != nil {
		t.Fatalf("counting levels: %v", err)
	}
	return count
}

// nothingStored asserts that a refused completion left no trace: no level, no
// success, no receipt, and the state it found.
func nothingStored(t *testing.T, f *mediaFixture, versionID, operationID string, state AssetVersionState) {
	t.Helper()
	if got := mediaState(t, f.pool, versionID); got != state {
		t.Fatalf("state = %s, want %s", got, state)
	}
	if got := levelRows(t, f, versionID); got != 0 {
		t.Fatalf("a refused completion left %d levels", got)
	}
	var successes, receipts int
	if err := f.pool.QueryRow(f.ctx, `
		SELECT (SELECT count(*) FROM processing_attempts WHERE asset_version_id = $1::uuid AND state = 'SUCCEEDED'),
		       (SELECT count(*) FROM media_callback_receipts WHERE asset_version_id = $1::uuid
		                                                       AND callback_kind = $3 AND provider_event_id = $2)
	`, versionID, operationID, callbackTranscode).Scan(&successes, &receipts); err != nil {
		t.Fatalf("counting evidence: %v", err)
	}
	if successes != 0 || receipts != 0 {
		t.Fatalf("a refused completion left %d successes and %d receipts", successes, receipts)
	}
}

func TestCompletionStoresAllLevelsAndReadyTogether(t *testing.T) {
	f, worker, _, versionID, operationID := processingVideo(t)
	if got := levelRows(t, f, versionID); got != 0 {
		t.Fatalf("%d levels are told while the film is still being prepared", got)
	}
	result := twoLevels(versionID, operationID)
	if err := worker.CompleteTranscode(f.ctx, versionID, operationID, result); err != nil {
		t.Fatalf("CompleteTranscode: %v", err)
	}

	var state AssetVersionState
	var progress int
	var token, attemptID *string
	if err := f.pool.QueryRow(f.ctx, `
		SELECT state, processing_progress_percent, work_claim_token, successful_processing_attempt_id::text
		FROM media_asset_versions WHERE id = $1::uuid
	`, versionID).Scan(&state, &progress, &token, &attemptID); err != nil {
		t.Fatalf("reading the version: %v", err)
	}
	if state != StateReady || progress != 100 || token != nil || attemptID == nil {
		t.Fatalf("version = %s, %d%%, token %v, attempt %v; want READY, 100%%, no token, an attempt", state, progress, token, attemptID)
	}
	for _, want := range result.Renditions {
		var got Rendition
		var provenance *string
		if err := f.pool.QueryRow(f.ctx, `
			SELECT name, storage_object_key, width, height, bitrate_kbps, duration_ms, processing_operation_id
			FROM video_renditions WHERE asset_version_id = $1::uuid AND name = $2
		`, versionID, want.Name).Scan(&got.Name, &got.StorageObjectKey, &got.Width, &got.Height, &got.BitrateKbps, &got.DurationMS, &provenance); err != nil {
			t.Fatalf("reading level %s: %v", want.Name, err)
		}
		if got != want {
			t.Fatalf("level = %+v, want %+v", got, want)
		}
		if provenance == nil || *provenance != operationID {
			t.Fatalf("level %s names the try %v, want %s", want.Name, provenance, operationID)
		}
	}
	if got := levelRows(t, f, versionID); got != 2 {
		t.Fatalf("%d levels, want 2", got)
	}

	// The same answer a second time changes nothing.
	if err := worker.CompleteTranscode(f.ctx, versionID, operationID, result); err != nil {
		t.Fatalf("the same completion again: %v", err)
	}
	if got := levelRows(t, f, versionID); got != 2 {
		t.Fatalf("a repeated completion left %d levels, want 2", got)
	}
	if got := processingAttemptRows(t, f, versionID); got != 1 {
		t.Fatalf("a repeated completion left %d attempts, want 1", got)
	}
}

func TestCompletionIsRefusedWithoutAnyTrace(t *testing.T) {
	cases := []struct {
		name string
		// before changes the database after the claim.
		before func(t *testing.T, f *mediaFixture, versionID, operationID string)
		// operation is the try that completes, when it is another one than claimed.
		operation string
		result    func(versionID, operationID string) TranscodeResult
		want      []error
	}{
		{
			name: "another try than the one that holds the claim", operation: uuid.NewString(),
			want: []error{ErrConcurrentModification},
		},
		{
			name: "the claim has run out",
			before: func(t *testing.T, f *mediaFixture, versionID, _ string) {
				expireLease(t, f, versionID)
			},
			want: []error{ErrLeaseExpired},
		},
		{
			name: "the try is over already",
			before: func(t *testing.T, f *mediaFixture, versionID, operationID string) {
				if _, err := f.pool.Exec(f.ctx, `
					INSERT INTO processing_attempts (asset_version_id, operation_id, state, error_reason)
					VALUES ($1::uuid, $2, 'FAILED', 'spent attempt')
				`, versionID, operationID); err != nil {
					t.Fatalf("inserting a spent attempt: %v", err)
				}
			},
			want: []error{ErrConcurrentModification},
		},
		{
			name: "a folder that is not the one of this try",
			result: func(versionID, operationID string) TranscodeResult {
				result := twoLevels(versionID, operationID)
				result.OutputPrefix = "media/" + versionID + "/hls/wrong-prefix"
				return result
			},
			want: []error{ErrValidation},
		},
		{
			name: "a level in the folder of something else",
			result: func(versionID, operationID string) TranscodeResult {
				result := twoLevels(versionID, operationID)
				result.Renditions[0].StorageObjectKey = "media/other-asset/hls/rogue/720p/playlist.m3u8"
				return result
			},
			want: []error{ErrValidation},
		},
		{
			name: "an expected level is missing",
			result: func(versionID, operationID string) TranscodeResult {
				result := twoLevels(versionID, operationID)
				result.ExpectedRenditions = []string{"720p", "480p", "240p"}
				return result
			},
			want: []error{ErrValidation},
		},
		{
			name: "a level that nobody expected",
			result: func(versionID, operationID string) TranscodeResult {
				result := twoLevels(versionID, operationID)
				result.ExpectedRenditions = []string{"720p"}
				return result
			},
			want: []error{ErrValidation},
		},
		{
			name: "levels under other names",
			result: func(versionID, operationID string) TranscodeResult {
				result := twoLevels(versionID, operationID)
				result.ExpectedRenditions = []string{"720p", "360p"}
				return result
			},
			want: []error{ErrValidation},
		},
		{
			name: "no level at all",
			result: func(versionID, operationID string) TranscodeResult {
				result := twoLevels(versionID, operationID)
				result.Renditions, result.ExpectedRenditions = nil, nil
				return result
			},
			want: []error{ErrValidation},
		},
		{
			name: "a level without a size",
			result: func(versionID, operationID string) TranscodeResult {
				result := twoLevels(versionID, operationID)
				result.Renditions[1].Width = 0
				return result
			},
			want: []error{ErrValidation},
		},
		{
			name: "a level without a length",
			result: func(versionID, operationID string) TranscodeResult {
				result := twoLevels(versionID, operationID)
				result.Renditions[1].DurationMS = 0
				return result
			},
			want: []error{ErrValidation},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, worker, _, versionID, operationID := processingVideo(t)
			if tc.before != nil {
				tc.before(t, f, versionID, operationID)
			}
			completing := operationID
			if tc.operation != "" {
				completing = tc.operation
			}
			result := twoLevels(versionID, completing)
			if tc.result != nil {
				result = tc.result(versionID, completing)
			}
			err := worker.CompleteTranscode(f.ctx, versionID, completing, result)
			refused := false
			for _, want := range tc.want {
				refused = refused || errors.Is(err, want)
			}
			if !refused {
				t.Fatalf("err = %v, want one of %v", err, tc.want)
			}
			nothingStored(t, f, versionID, completing, StateProcessing)
		})
	}
}

// A row of a level that is there already belongs to nobody: the storing of one
// level after the other is gone, so it is never completed, skipped or replaced.
// The first level of the refused try must not stay either.
func TestCompletionIsRefusedWhenALevelIsThereAlready(t *testing.T) {
	f, worker, _, versionID, operationID := processingVideo(t)
	foreign := renditionFixture(versionID, "foreign-operation", "480p", 854, 480, 1400, 10000)
	if _, err := f.pool.Exec(f.ctx, `
		INSERT INTO video_renditions (asset_version_id, name, storage_object_key, width, height, bitrate_kbps, duration_ms, processing_operation_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, 'foreign-operation')
	`, versionID, foreign.Name, foreign.StorageObjectKey, foreign.Width, foreign.Height, foreign.BitrateKbps, foreign.DurationMS); err != nil {
		t.Fatalf("inserting a foreign level: %v", err)
	}
	if err := worker.CompleteTranscode(f.ctx, versionID, operationID, twoLevels(versionID, operationID)); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	if got := mediaState(t, f.pool, versionID); got != StateProcessing {
		t.Fatalf("state = %s, want PROCESSING", got)
	}
	var provenance string
	if err := f.pool.QueryRow(f.ctx, `
		SELECT string_agg(processing_operation_id, ',') FROM video_renditions WHERE asset_version_id = $1::uuid
	`, versionID).Scan(&provenance); err != nil {
		t.Fatalf("reading the levels: %v", err)
	}
	if provenance != "foreign-operation" {
		t.Fatalf("levels of %q, want only the one that was there", provenance)
	}
}

// A second answer of the same try that says something else is refused, and what
// is stored stays as it was.
func TestCompletionRefusesAnotherAnswerOfTheSameTry(t *testing.T) {
	changes := map[string]func(*TranscodeResult){
		"width":    func(r *TranscodeResult) { r.Renditions[1].Width += 10 },
		"height":   func(r *TranscodeResult) { r.Renditions[1].Height += 10 },
		"bitrate":  func(r *TranscodeResult) { r.Renditions[1].BitrateKbps += 100 },
		"duration": func(r *TranscodeResult) { r.Renditions[1].DurationMS += 500 },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			f, worker, _, versionID, operationID := processingVideo(t)
			if err := worker.CompleteTranscode(f.ctx, versionID, operationID, twoLevels(versionID, operationID)); err != nil {
				t.Fatalf("CompleteTranscode: %v", err)
			}
			other := twoLevels(versionID, operationID)
			change(&other)
			if err := worker.CompleteTranscode(f.ctx, versionID, operationID, other); !errors.Is(err, ErrConflict) {
				t.Fatalf("err = %v, want ErrConflict", err)
			}
			var width, height, bitrate int
			var duration int64
			if err := f.pool.QueryRow(f.ctx, `
				SELECT width, height, bitrate_kbps, duration_ms FROM video_renditions
				WHERE asset_version_id = $1::uuid AND name = '480p'
			`, versionID).Scan(&width, &height, &bitrate, &duration); err != nil {
				t.Fatalf("reading the level: %v", err)
			}
			if width != 854 || height != 480 || bitrate != 1400 || duration != 10000 {
				t.Fatalf("the stored level changed: %dx%d %dkbps %dms", width, height, bitrate, duration)
			}
		})
	}
}

// The answer that was received first for a try is the only one, also when
// nothing else of it was stored.
func TestCompletionIsRefusedAfterAnotherReceiptOfTheSameTry(t *testing.T) {
	f, worker, _, versionID, operationID := processingVideo(t)
	if _, err := f.pool.Exec(f.ctx, `
		INSERT INTO media_callback_receipts (provider_event_id, callback_kind, asset_version_id, request_fingerprint)
		VALUES ($1, $2, $3::uuid, 'conflicting-fingerprint')
	`, operationID, callbackTranscode, versionID); err != nil {
		t.Fatalf("inserting a receipt: %v", err)
	}
	if err := worker.CompleteTranscode(f.ctx, versionID, operationID, twoLevels(versionID, operationID)); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	if got := mediaState(t, f.pool, versionID); got != StateProcessing || levelRows(t, f, versionID) != 0 {
		t.Fatalf("state = %s with %d levels, want PROCESSING with none", got, levelRows(t, f, versionID))
	}
}

// Another try cannot complete a film that is ready.
func TestCompletionOfAnotherTryAfterReadyIsRefused(t *testing.T) {
	f, worker, _, versionID, operationID := processingVideo(t)
	if err := worker.CompleteTranscode(f.ctx, versionID, operationID, twoLevels(versionID, operationID)); err != nil {
		t.Fatalf("CompleteTranscode: %v", err)
	}
	late := uuid.NewString()
	if err := worker.CompleteTranscode(f.ctx, versionID, late, twoLevels(versionID, late)); !errors.Is(err, ErrConflict) && !errors.Is(err, ErrConcurrentModification) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if got := levelRows(t, f, versionID); got != 2 {
		t.Fatalf("%d levels, want the 2 of the try that won", got)
	}
}

func TestFailedTryLeavesNoLevel(t *testing.T) {
	t.Run("for good", func(t *testing.T) {
		f, worker, _, versionID, operationID := processingVideo(t)
		_ = worker.recordProcessingFailure(f.ctx, versionID, operationID, errors.New("simulated early non-retryable failure"))
		nothingStored(t, f, versionID, operationID, StateProcessFailed)

		// The worker that failed cannot come back with a result.
		if err := worker.CompleteTranscode(f.ctx, versionID, operationID, twoLevels(versionID, operationID)); !errors.Is(err, ErrConflict) && !errors.Is(err, ErrConcurrentModification) {
			t.Fatalf("err = %v, want a refusal", err)
		}
		nothingStored(t, f, versionID, operationID, StateProcessFailed)
	})
	t.Run("because of the storage, so it is tried again", func(t *testing.T) {
		f, worker, _, versionID, operationID := processingVideo(t)
		err := worker.recordProcessingFailure(f.ctx, versionID, operationID, fmt.Errorf("%w: simulated storage failure", ErrStorageUnavailable))
		if !errors.Is(err, ErrRetryScheduled) {
			t.Fatalf("err = %v, want ErrRetryScheduled", err)
		}
		nothingStored(t, f, versionID, operationID, StateValidated)
	})
}

// The folder of a try may be deleted until the film is ready, and never after.
func TestFolderOfATryIsNamedByItsLevelsOnlyWhenReady(t *testing.T) {
	f, worker, _, versionID, operationID := processingVideo(t)
	named, err := HasAttemptRenditionReferences(f.ctx, f.pool, versionID, operationID)
	if err != nil || named {
		t.Fatalf("before: named=%t err=%v, want not named", named, err)
	}
	if err := worker.CompleteTranscode(f.ctx, versionID, operationID, twoLevels(versionID, operationID)); err != nil {
		t.Fatalf("CompleteTranscode: %v", err)
	}
	named, err = HasAttemptRenditionReferences(f.ctx, f.pool, versionID, operationID)
	if err != nil || !named {
		t.Fatalf("after: named=%t err=%v, want named", named, err)
	}
}

func TestStaleWorkerCannotFinishAfterRecovery(t *testing.T) {
	f, worker, now, versionID, operationID := processingVideo(t)
	expireLease(t, f, versionID)
	*now = now.Add(3 * time.Second)
	recovered, err := worker.RecoverStale(f.ctx, 10)
	if err != nil || recovered != 1 {
		t.Fatalf("RecoverStale: recovered=%d, err=%v", recovered, err)
	}
	if err := worker.CompleteTranscode(f.ctx, versionID, operationID, twoLevels(versionID, operationID)); !errors.Is(err, ErrConflict) && !errors.Is(err, ErrConcurrentModification) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	nothingStored(t, f, versionID, operationID, StateValidated)
}

// ladderStubProcessor returns the levels that the real choice gives for a film
// of this size, without making any.
type ladderStubProcessor struct{ width, height int }

func (p ladderStubProcessor) Transcode(_ context.Context, object ObjectVersion) (TranscodeResult, error) {
	prefix := processingOutputPrefix(object.AssetVersionID, object.ProcessingOperationID)
	result := TranscodeResult{OutputPrefix: prefix, PublicKey: testFilmAddress(object.AssetVersionID), TrustedDurationMS: 60000}
	for _, rung := range levelsOf(film{width: p.width, height: p.height}) {
		result.ExpectedRenditions = append(result.ExpectedRenditions, rung.Name)
		result.Renditions = append(result.Renditions, Rendition{
			Name: rung.Name, StorageObjectKey: prefix + "/" + rung.Name + "/playlist.m3u8",
			Width: rung.Width, Height: rung.Height, BitrateKbps: rung.MaxKbps, DurationMS: 60000,
		})
	}
	return result, nil
}

// A small original gets fewer levels, and becomes ready with exactly these.
func TestSmallOriginalsBecomeReadyWithFewerLevels(t *testing.T) {
	cases := []struct {
		width, height int
		want          []string
	}{
		{426, 240, []string{"480p"}},
		{854, 480, []string{"480p"}},
		{1280, 720, []string{"720p", "480p"}},
		{1920, 1080, []string{"720p", "480p"}},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%d lines", tc.height), func(t *testing.T) {
			f := newMediaFixture(t)
			now := time.Now().UTC()
			worker := recoveryWorker(t, f, &now, ladderStubProcessor{width: tc.width, height: tc.height})
			request, _ := f.beginVideoUpload("object-v1")
			if _, err := f.service.CompleteUpload(f.ctx, request); err != nil {
				t.Fatalf("CompleteUpload: %v", err)
			}
			markValidated(t, f, request.AssetVersionID)
			if err := worker.Transcode(f.ctx, request.AssetVersionID, uuid.NewString()); err != nil {
				t.Fatalf("worker.Transcode: %v", err)
			}
			if got := mediaState(t, f.pool, request.AssetVersionID); got != StateReady {
				t.Fatalf("state = %s, want READY", got)
			}
			var names []string
			if err := f.pool.QueryRow(f.ctx, `
				SELECT array_agg(name ORDER BY height DESC) FROM video_renditions WHERE asset_version_id = $1::uuid
			`, request.AssetVersionID).Scan(&names); err != nil {
				t.Fatalf("reading the levels: %v", err)
			}
			if fmt.Sprint(names) != fmt.Sprint(tc.want) {
				t.Fatalf("levels = %v, want %v", names, tc.want)
			}
		})
	}
}
