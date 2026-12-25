//go:build integration

package media

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var errStorageGone = errors.New("the storage does not answer")

// tryOf is a worker with the ffmpeg of the machine, and a test that can break
// into its work.
type tryOf struct {
	*Worker
	mu     sync.Mutex
	untold []error // what could not be deleted
	steps  []FilmStep
}

func (r *filmRow) realWorker(t *testing.T, afterStep func(*Worker, string)) *tryOf {
	t.Helper()
	processor, err := NewFFmpegProcessor(r.files, "ffmpeg", "ffprobe", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	try := &tryOf{Worker: r.anotherWorker(t)}
	try.process = processor
	try.folders = r.files
	try.cleanupFailed = func(err error) {
		try.mu.Lock()
		defer try.mu.Unlock()
		try.untold = append(try.untold, err)
	}
	processor.ObserveSteps(func(step FilmStep) {
		try.steps = append(try.steps, step)
		if afterStep != nil {
			afterStep(try.Worker, step.Name)
		}
	})
	return try
}

// realFilm is a drawn film that was sent and checked.
func (r *filmRow) realFilm(t *testing.T, content []byte) string {
	t.Helper()
	id := r.arrived(t, KindVideo, "video/mp4", content)
	if claimed, err := r.service.VerifyPendingFilm(r.ctx); !claimed || err != nil {
		t.Fatalf("checking a film: %v %v", claimed, err)
	}
	r.wantState(t, id, StateValidated)
	return id
}

// stored are the files of a film that visitors could read.
func (r *filmRow) stored(id string) []string {
	return slices.DeleteFunc(r.files.PublicFiles(), func(name string) bool { return !strings.HasPrefix(name, "media/"+id+"/") })
}

// told is everything that a visitor or an admin could learn of a film.
func (r *filmRow) told(t *testing.T, id string) (publicKey, soundKey string, levels int) {
	t.Helper()
	if err := r.pool.QueryRow(r.ctx, `
		SELECT COALESCE(public_key, ''), COALESCE(sound_key, ''), (SELECT count(*) FROM video_renditions WHERE asset_version_id = v.id)
		  FROM media_asset_versions v WHERE id = $1::uuid`, id).Scan(&publicKey, &soundKey, &levels); err != nil {
		t.Fatal(err)
	}
	return publicKey, soundKey, levels
}

// wantOneFilm: the film is ready, and beside its folder there is nothing.
func (r *filmRow) wantOneFilm(t *testing.T, id string) {
	t.Helper()
	r.wantState(t, id, StateReady)
	publicKey, soundKey, levels := r.told(t, id)
	folder := strings.TrimSuffix(publicKey, "master.m3u8")
	if folder == publicKey || soundKey != folder+"sound.mp3" || levels != 1 {
		t.Fatalf("the film has the addresses %q and %q and %d levels", publicKey, soundKey, levels)
	}
	files := r.stored(id)
	if !slices.Contains(files, publicKey) || !slices.Contains(files, soundKey) {
		t.Fatalf("an address without its file: %v", files)
	}
	for _, name := range files {
		if !strings.HasPrefix(name, folder) {
			t.Errorf("%s is no part of the film", name)
		}
	}
}

// goOnAfter gives a film out again whose worker is gone.
func (r *filmRow) goOnAfter(t *testing.T, try *tryOf) *tryOf {
	t.Helper()
	r.later(t, 4)
	r.recover(t, 1)
	return try
}

// FR-010: whatever step a worker is stopped in, nobody was told anything, and
// the next try makes the film.
func TestAStopAtEachStepLeavesNothingAndTheNextTrySucceeds(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	r := newFilmRow(t)
	content := fileBytes(t, plainFilm(t, small, 7))
	for _, stop := range []string{"fetch", "look", "transcode", "check", "s00000.ts", "480p/playlist.m3u8", "sound.mp3", "master.m3u8"} {
		film := r.realFilm(t, content)
		stopped := r.realWorker(t, func(worker *Worker, step string) {
			if step == stop {
				worker.EndFilms()
			}
		})
		r.files.Before = func(ctx context.Context, operation, name string) error {
			if operation == "publish" && strings.HasSuffix(name, stop) {
				stopped.EndFilms()
			}
			select {
			case <-stopped.ending:
				// The deletion has a context of its own.
				if operation == "publish" {
					<-ctx.Done()
					return ctx.Err()
				}
			default:
			}
			return nil
		}
		if err := stopped.Transcode(r.ctx, film, r.job(t, film)); err != nil {
			t.Fatalf("%s: the end of a worker is no failure: %v", stop, err)
		}
		r.files.Before = nil
		r.wantState(t, film, StateProcessing)
		if publicKey, soundKey, levels := r.told(t, film); publicKey != "" || soundKey != "" || levels != 0 {
			t.Errorf("%s: after the stop the film has the addresses %q and %q and %d levels", stop, publicKey, soundKey, levels)
		}
		if left := r.stored(film); len(left) != 0 {
			t.Errorf("%s: the stopped try left %v", stop, left)
		}
		if left := scratchLeft(t); len(left) != 0 {
			t.Errorf("%s: the scratch folder holds %v", stop, left)
		}
		if len(stopped.untold) != 0 {
			t.Errorf("%s: %v", stop, stopped.untold)
		}

		next := r.goOnAfter(t, r.realWorker(t, nil))
		if err := next.Transcode(r.ctx, film, r.job(t, film)); err != nil {
			t.Fatalf("%s: the next try: %v", stop, err)
		}
		r.wantOneFilm(t, film)
	}
}

// A killed worker cleans up nothing. What it left is not told to anybody, and it
// goes when the film becomes ready, at the latest with the hourly run.
func TestAKilledWorkerLeavesNothingBesideTheFilm(t *testing.T) {
	for name, deletionFails := range map[string]bool{"at once": false, "in the hourly run": true} {
		t.Run(name, func(t *testing.T) {
			r := newFilmRow(t)
			film := r.realFilm(t, fileBytes(t, plainFilm(t, small, 7)))
			killed := r.realWorker(t, nil)
			r.files.Before = func(ctx context.Context, operation, name string) error {
				switch {
				case operation == "delete folder":
					return errStorageGone
				case operation == "publish" && strings.HasSuffix(name, "master.m3u8"):
					killed.EndFilms()
					<-ctx.Done()
					return ctx.Err()
				}
				return nil
			}
			if err := killed.Transcode(r.ctx, film, r.job(t, film)); err != nil {
				t.Fatal(err)
			}
			if left := r.stored(film); len(left) < 4 {
				t.Fatalf("the killed worker left only %v", left)
			}
			if len(killed.untold) != 1 || !errors.Is(killed.untold[0], errStorageGone) {
				t.Fatalf("nobody heard that the folder is still there: %v", killed.untold)
			}

			next := r.goOnAfter(t, r.realWorker(t, nil))
			r.files.Before = func(_ context.Context, operation, _ string) error {
				if operation == "delete folder" && deletionFails {
					return errStorageGone
				}
				return nil
			}
			if err := next.Transcode(r.ctx, film, r.job(t, film)); err != nil {
				t.Fatalf("a film that is ready is no failure: %v", err)
			}
			r.wantState(t, film, StateReady)
			if deletionFails {
				if len(next.untold) != 1 || !errors.Is(next.untold[0], errStorageGone) {
					t.Fatalf("nobody heard that the folder is still there: %v", next.untold)
				}
				if err := next.RemoveEarlierTries(r.ctx); !errors.Is(err, errStorageGone) {
					t.Fatalf("the hourly run hides that it failed: %v", err)
				}
				r.files.Before = nil
				for range 2 {
					if err := next.RemoveEarlierTries(r.ctx); err != nil {
						t.Fatal(err)
					}
				}
			}
			r.wantOneFilm(t, film)
		})
	}
}

// The hourly run asks for the films of one day, not for all there ever were.
func TestTheHourlyRunLooksOnlyAtNewFilms(t *testing.T) {
	r := newFilmRow(t)
	var asked []string
	r.files.Before = func(_ context.Context, operation, folder string) error {
		if operation == "delete folder" {
			asked = append(asked, folder)
		}
		return nil
	}
	r.worker.folders = r.files
	film, first := r.film(t), ""
	first = r.job(t, film)
	finish, ended := r.inWork(t, film)
	r.worker.EndFilms()
	defer finish()
	if err := ended(); err != nil {
		t.Fatal(err)
	}
	r.worker = r.anotherWorker(t)
	r.worker.folders = r.files
	r.later(t, 4)
	r.recover(t, 1)
	if err := r.prepare(t, film); err != nil {
		t.Fatal(err)
	}
	want := []string{processingOutputPrefix(film, first) + "/"}
	if !slices.Equal(asked, want) {
		t.Fatalf("the film deleted %v, want %v", asked, want)
	}
	if err := r.worker.RemoveEarlierTries(r.ctx); err != nil || len(asked) != 2 || asked[1] != want[0] {
		t.Fatalf("the hourly run deleted %v (%v)", asked[1:], err)
	}
	tx, err := r.pool.Begin(r.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(r.ctx)
	// These rows never change on the site.
	for _, sql := range []string{`SET LOCAL session_replication_role = replica`, `UPDATE processing_attempts SET completed_at = completed_at - interval '25 hours'`} {
		if _, err := tx.Exec(r.ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(r.ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.worker.RemoveEarlierTries(r.ctx); err != nil || len(asked) != 2 {
		t.Fatalf("a day later the hourly run still deleted %v (%v)", asked[2:], err)
	}
}

// FR-015: what lies in the file ends in the same place at every try, so there is
// no second one. Only a storage that did not answer gets one by itself.
func TestOnlyTheStorageGetsAnotherTryByItself(t *testing.T) {
	r := newFilmRow(t)
	for want, cause := range map[failureCategory]error{
		failureVideoFormat:     fault(failureVideoFormat, "it ends too early"),
		failureVideoTooLong:    fault(failureVideoTooLong, "five hours"),
		failureVideoTooBig:     fault(failureVideoTooBig, "8K"),
		failureVideoNoPicture:  fault(failureVideoNoPicture, "sound only"),
		failureVideoSound:      fault(failureVideoSound, "Opus"),
		failureOriginalChanged: fmt.Errorf("fetching: %w", ErrOriginalChanged),
		failureTranscode:       fmt.Errorf("ffmpeg: %w", ErrTranscodeFailed),
	} {
		film := r.film(t)
		r.double.does(func(context.Context, ObjectVersion, ProgressSink) error { return cause })
		if err := r.prepare(t, film); !errors.Is(err, cause) {
			t.Fatalf("%s: the queue heard %v", want, err)
		}
		r.wantFailure(t, film, want)
		if got := r.jobs(t, film); got != 1 {
			t.Errorf("%s: the film has %d jobs, want 1", want, got)
		}
	}
	film := r.film(t)
	r.double.does(func(context.Context, ObjectVersion, ProgressSink) error { return ErrStorageUnavailable })
	if err := r.prepare(t, film); !errors.Is(err, ErrRetryScheduled) {
		t.Fatalf("a storage that did not answer: %v", err)
	}
	r.wantState(t, film, StateValidated)
	if got := r.jobs(t, film); got != 2 {
		t.Errorf("the film has %d jobs, want 2", got)
	}
}

// The original is the one that was checked, or it is not prepared.
func TestAnOriginalThatWasExchangedIsNotPrepared(t *testing.T) {
	r := newFilmRow(t)
	content := fileBytes(t, plainFilm(t, small, 2))
	film := r.realFilm(t, content)
	for _, name := range r.files.PrivateFiles() {
		r.files.PutPrivate(name, fileBytes(t, plainFilm(t, small, 3)))
	}
	try := r.realWorker(t, nil)
	if err := try.Transcode(r.ctx, film, r.job(t, film)); !errors.Is(err, ErrOriginalChanged) {
		t.Fatalf("an exchanged original: %v", err)
	}
	r.wantFailure(t, film, failureOriginalChanged)
	if got := r.jobs(t, film); got != 1 || len(r.stored(film)) != 0 {
		t.Fatalf("%d jobs and %v", got, r.stored(film))
	}
	var names []string
	for _, step := range try.steps {
		names = append(names, step.Name+":"+step.Failure())
	}
	if want := []string{"fetch:ORIGINAL_CHANGED", "clean_up:"}; !slices.Equal(names, want) {
		t.Fatalf("the log says %v, want %v", names, want)
	}
}
