//go:build integration

package media

import (
	"context"
	"errors"
	"testing"
)

func (r *filmRow) tryAgain(id string) error {
	return r.service.Retry(r.ctx, RetryRequest{AssetVersionID: id, AdminAccountID: r.adminID, ActorDescriptor: r.adminID})
}

// FR-015, data-model.md "Which failures can be tried again": «أعد المحاولة»
// answers at once, on the proof of the first check, and only when it can help.
func TestTryingAgainWithAFilm(t *testing.T) {
	r := newFilmRow(t)
	// The database knows every reason that is written today. The answer has to be
	// safe also for one that somebody adds later.
	r.exec(t, `ALTER TABLE media_asset_versions DROP CONSTRAINT media_asset_versions_failure_category_known`)
	r.files.Before = func(_ context.Context, operation, name string) error {
		t.Errorf("trying again asked the storage: %s %s", operation, name)
		return nil
	}
	proofs := func(id string) (count int) {
		t.Helper()
		if err := r.pool.QueryRow(r.ctx, `SELECT count(*) FROM validation_attempts WHERE asset_version_id = $1::uuid`, id).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	for stored, helps := range map[string]bool{
		"WORKER_INTERRUPTED": true, "STORAGE_UNAVAILABLE": true, "VIDEO_STALLED": true, "TRANSCODE_FAILED": true,
		"ORIGINAL_CHANGED": false, "VIDEO_FORMAT": false, "INVALID_MEDIA": false, "VIDEO_NO_PICTURE": false, "VIDEO_TOO_LONG": false,
		"VIDEO_TOO_BIG": false, "VIDEO_SOUND": false, "PROCESS_TIMEOUT": false, "CONFLICT": false, "SOMETHING_NEW": false, "": false,
	} {
		before := r.files.Before
		r.files.Before = nil
		film := r.film(t)
		r.files.Before = before
		r.exec(t, `UPDATE media_asset_versions SET state = 'PROCESS_FAILED', last_failure_category = NULLIF($2, ''),
			processing_attempt_count = 3 WHERE id = $1::uuid`, film, stored)
		films, err := LoadFilms(r.ctx, r.pool, film)
		if err != nil {
			t.Fatal(err)
		}
		if said := films[film].Progress(false); said.Status != FilmFailed || said.Retryable != helps {
			t.Errorf("%q: the admin reads %+v", stored, said)
		}

		err = r.tryAgain(film)
		if !helps {
			if !errors.Is(err, ErrConflict) {
				t.Errorf("%q: trying again ends with %v, want a conflict", stored, err)
			}
			r.wantState(t, film, StateProcessFailed)
			if got := r.jobs(t, film); got != 1 {
				t.Errorf("%q: the film got %d jobs", stored, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: %v", stored, err)
		}
		r.wantState(t, film, StateValidated)
		if jobs, proofs, tries := r.jobs(t, film), proofs(film), processingAttemptCount(t, r.mediaFixture, film); jobs != 2 || proofs != 1 || tries != 0 {
			t.Errorf("%q: %d jobs, %d proofs and %d tries, want 2, 1 and 0", stored, jobs, proofs, tries)
		}
		var audited int
		if err := r.pool.QueryRow(r.ctx, `SELECT count(*) FROM audit_events
			WHERE action = 'MEDIA_PROCESSING_RETRIED' AND target_id = $1 AND actor_account_id = $2::uuid`, film, r.adminID).Scan(&audited); err != nil {
			t.Fatal(err)
		}
		if audited != 1 {
			t.Errorf("%q: %d lines in the audit log", stored, audited)
		}
		if err := r.tryAgain(film); !errors.Is(err, ErrConflict) {
			t.Errorf("%q: trying again twice ends with %v", stored, err)
		}
		r.remove(t, film)
	}
}

// The three new tries are real ones, and the film keeps its place in the row.
func TestAFilmThatIsTriedAgainKeepsItsPlaceAndGetsThreeTries(t *testing.T) {
	r := newFilmRow(t)
	films := r.films(t, 2)
	fails := errors.New("ffmpeg broke")
	r.double.does(func(context.Context, ObjectVersion, ProgressSink) error { return fails })
	if err := r.prepare(t, films[0]); !errors.Is(err, fails) {
		t.Fatal(err)
	}
	r.wantFailure(t, films[0], failureTranscode)
	r.wantBefore(t, []int{0}, films[1])
	if err := r.tryAgain(films[0]); err != nil {
		t.Fatal(err)
	}
	r.wantBefore(t, []int{0, 1}, films...)
	r.double.does(func(context.Context, ObjectVersion, ProgressSink) error { return ErrStorageUnavailable })
	for range MaxWorkAttempts - 1 {
		if err := r.prepare(t, films[0]); !errors.Is(err, ErrRetryScheduled) {
			t.Fatal(err)
		}
	}
	if err := r.prepare(t, films[0]); !errors.Is(err, ErrStorageUnavailable) {
		t.Fatal(err)
	}
	r.wantFailure(t, films[0], failureStorageUnavailable)
}

// A film that somebody removed is not given out again.
func TestARemovedFilmIsNotTriedAgain(t *testing.T) {
	r := newFilmRow(t)
	film := r.film(t)
	r.exec(t, `UPDATE media_asset_versions SET state = 'PROCESS_FAILED', last_failure_category = 'VIDEO_STALLED' WHERE id = $1::uuid`, film)
	r.remove(t, film)
	if err := r.tryAgain(film); !errors.Is(err, ErrConflict) {
		t.Fatalf("a removed film: %v", err)
	}
	if got := r.jobs(t, film); got != 1 {
		t.Fatalf("a removed film got %d jobs", got)
	}
}

// What the check of the upload refused: only a storage that did not answer can be
// asked again.
func TestTryingAgainWithTheCheckOfAFilm(t *testing.T) {
	r := newFilmRow(t)
	for stored, helps := range map[string]bool{
		"UNAVAILABLE": true, "CONTENT_TYPE_MISMATCH": false, "INVALID_OBJECT": false, "CONFLICT": false,
	} {
		film := r.arrived(t, KindVideo, "video/mp4", trustedMP4())
		r.exec(t, `UPDATE upload_intents SET multipart_status = 'ASSEMBLED', multipart_verification_error = $2,
			multipart_verification_attempts = 3 WHERE asset_version_id = $1::uuid`, film, stored)
		if err := r.tryAgain(film); (err == nil) != helps || (err != nil && !errors.Is(err, ErrConflict)) {
			t.Errorf("%s: %v", stored, err)
		}
		if claimed, err := r.service.VerifyPendingFilm(r.ctx); claimed != helps || err != nil {
			t.Errorf("%s: the check began again: %v (%v), want %v", stored, claimed, err, helps)
		}
	}
	expired := r.arrived(t, KindVideo, "video/mp4", trustedMP4())
	r.exec(t, `UPDATE upload_intents SET multipart_status = 'ABORTED' WHERE asset_version_id = $1::uuid`, expired)
	if err := r.tryAgain(expired); !errors.Is(err, ErrConflict) {
		t.Errorf("an upload that ran out: %v", err)
	}
}
