//go:build integration

package content

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/edgecache"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/media/mediatest"
)

// maker is the worker's ffmpeg with the files it stores, so that a test can look
// for what is left of them.
type maker struct {
	preparer
	store *mediatest.Storage
	// during runs when the files are stored and the film is not ready yet. An
	// error is the end of the try.
	during func() error
}

func (m maker) Transcode(ctx context.Context, original media.ObjectVersion) (media.TranscodeResult, error) {
	result, err := m.preparer.Transcode(ctx, original)
	if err != nil {
		return result, err
	}
	directory, err := os.MkdirTemp("", "alshimy-film-*")
	if err != nil {
		return result, err
	}
	defer func() { _ = os.RemoveAll(directory) }()
	piece := filepath.Join(directory, "piece")
	if err := os.WriteFile(piece, []byte("a piece of a film"), 0o600); err != nil {
		return result, err
	}
	names := []string{"720p/s00000.ts", "720p/playlist.m3u8", "480p/s00000.ts", "480p/playlist.m3u8", "sound.mp3", "master.m3u8"}
	for _, name := range names {
		if err := m.store.PutPublicFile(ctx, result.OutputPrefix+"/"+name, piece, ""); err != nil {
			return result, err
		}
	}
	if m.during != nil {
		err = m.during()
	}
	return result, err
}

func (m maker) CleanupAttempt(ctx context.Context, assetVersionID, operationID string) error {
	_, err := m.store.DeletePublicFolders(ctx, media.ProcessingOutputPrefix(assetVersionID, operationID)+"/")
	return err
}

// make prepares a film that arrived, with all its files.
func (f *filmFixture) make(sent sentFilm, m maker) error {
	f.Helper()
	m.store = f.store
	worker, err := media.NewWorker(media.WorkerOptions{DB: f.pool, Scanner: f.scanner, Process: m, Outbox: f.outbox})
	f.must(err)
	return worker.Transcode(f.ctx, sent.AssetVersionID, uuid.NewString())
}

// film brings a film with all its files into a lesson.
func (f *filmFixture) film(itemID string, silent bool) string {
	f.Helper()
	sent := f.mustBegin(f.actor, itemID, uuid.NewString())
	f.arrive(sent)
	f.must(f.make(sent, maker{preparer: preparer{silent}}))
	f.move()
	return sent.AssetVersionID
}

// left counts what the two storages hold of a film.
func (f *filmFixture) left(film string) (public, original int) {
	count := func(names []string) (n int) {
		for _, name := range names {
			if strings.Contains(name, film) {
				n++
			}
		}
		return n
	}
	return count(f.store.PublicFiles()), count(f.store.PrivateFiles())
}

func (f *filmFixture) wantLeft(what, film string, public, original int) {
	f.Helper()
	if p, o := f.left(film); p != public || o != original {
		f.Errorf("%s: %d public files and %d originals are left, want %d and %d", what, p, o, public, original)
	}
}

// finished is whether a film counts as deleted.
func (f *filmFixture) finished(film string) bool {
	f.Helper()
	var done bool
	f.must(f.pool.QueryRow(f.ctx, `SELECT a.files_deleted_at IS NOT NULL FROM media_assets a
		JOIN media_asset_versions v ON v.logical_asset_id = a.id WHERE v.id = $1::uuid`, film).Scan(&done))
	return done
}

// in moves the clock of the site and runs the hourly clean-up.
func (f *filmFixture) in(later time.Duration, store media.RetiredFileStore) (PurgeResult, error) {
	real := time.Now
	f.service.now = func() time.Time { return real().Add(later) }
	defer func() { f.service.now = real }()
	return f.service.Purge(f.ctx, store)
}

const (
	filesOfAFilm = 6
	day          = 24 * time.Hour
)

// FR-018, FR-033, SC-008: a film that visitors could see is kept for 30 days
// after it left its lesson, and then nothing of it is left anywhere.
func TestAFilmThatWasReadyIsGoneAfterThirtyDays(t *testing.T) {
	f := newFilmFixture(t)
	category := f.category("فقه")
	series := f.series("سلسلة", category)
	stays := f.film(f.lesson(series, 100).ID, false)
	for n, test := range []struct {
		name string
		away func(item Item)
	}{
		{"replaced", func(item Item) {
			next := f.film(item.ID, false)
			t.Cleanup(func() { f.wantLeft("the film after it", next, filesOfAFilm, 0) })
		}},
		{"changed back to YouTube", func(item Item) {
			_, err := f.update(item, ItemInput{VideoSource: Some("youtube"), YouTubeURL: Some(firstLink), OwnVideoAssetID: Some(item.OwnVideo.AssetID)})
			f.must(err)
		}},
		{"removed", func(item Item) {
			_, err := f.update(item, ItemInput{VideoSource: Some("none"), OwnVideoAssetID: Some(item.OwnVideo.AssetID)})
			f.must(err)
		}},
		{"its lesson was deleted", func(item Item) { f.must(f.service.DeleteItem(f.ctx, f.actor, item.ID, item.Version)) }},
	} {
		lesson := f.lesson(series, n+1)
		film := f.film(lesson.ID, false)
		test.away(f.wantFilm(lesson.ID, film))
		_, err := f.in(30*day-time.Hour, f.store)
		f.must(err)
		f.wantLeft(test.name+", an hour early", film, filesOfAFilm, 1)
		result, err := f.in(30*day+time.Hour, f.store)
		f.must(err)
		f.wantLeft(test.name, film, 0, 0)
		if result.Files != 1 || !f.finished(film) {
			t.Errorf("%s: the run finished %d files", test.name, result.Files)
		}
	}

	// A whole series, and with it a film that waits for a yes.
	whole := f.series("سلسلة تانية", category)
	inPlace := f.film(f.lesson(whole, 1).ID, false)
	asked := f.withVideo(whole, 2, StatePublished)
	silent := f.film(asked.ID, true)
	f.wantAsked(asked.ID, silent)
	f.must(f.service.DeleteSeries(f.ctx, f.actor, whole.ID, whole.Version))
	// Going into the trash lets go of a waiting film. One that hangs on such a
	// lesson all the same is not left behind either.
	left := f.lesson(series, 50)
	hanging := f.film(f.withVideo(series, 51, StatePublished).ID, true)
	f.must(f.service.DeleteItem(f.ctx, f.actor, left.ID, left.Version))
	f.exec(`UPDATE items SET pending_video_asset_id = NULL WHERE pending_video_asset_id = $1::uuid`, hanging)
	f.exec(`UPDATE items SET pending_video_asset_id = $2::uuid WHERE id = $1::uuid`, left.ID, hanging)
	_, err := f.in(30*day-time.Hour, f.store)
	f.must(err)
	f.wantLeft("in the trash", inPlace, filesOfAFilm, 1)
	f.wantLeft("in the trash, without a yes", silent, filesOfAFilm, 1)
	_, err = f.in(30*day+time.Hour, f.store)
	f.must(err)
	f.wantLeft("a series deleted for good", inPlace, 0, 0)
	f.wantLeft("a series deleted for good, without a yes", silent, 0, 0)
	f.wantLeft("hanging on a lesson deleted for good", hanging, 0, 0)

	f.wantLeft("the film of another lesson", stays, filesOfAFilm, 0)
	if result, err := f.in(31*day, f.store); err != nil || result.Files != 0 {
		t.Errorf("a finished film was deleted again: %+v, %v", result, err)
	}
}

// FR-034: a film nobody ever saw is gone after the next run, whatever it was
// doing when it was removed.
func TestAFilmThatNeverWasReadyGoesAtOnce(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	number := 0
	begin := func() (Item, sentFilm) {
		number++
		lesson := f.lesson(series, number)
		return lesson, f.mustBegin(f.actor, lesson.ID, uuid.NewString())
	}
	remove := func(lesson Item, sent sentFilm) {
		f.must(f.service.RemoveVideoUpload(f.ctx, f.actor, lesson.ID, sent.AssetVersionID))
	}
	purge := func(name string, sent sentFilm, finished bool) {
		t.Helper()
		if _, err := f.in(0, f.store); err != nil || f.finished(sent.AssetVersionID) != finished {
			t.Errorf("%s: finished: %v, %v", name, !finished, err)
		}
	}

	lesson, sent := begin()
	address, err := f.address(sent, 1)
	f.must(err)
	_, err = f.store.SendPart(address, sent.body)
	f.must(err)
	remove(lesson, sent)
	purge("uploading, before its upload is ended", sent, false)
	f.clean()
	purge("uploading", sent, true)

	// Refused by the check. It stays with its lesson until somebody removes it.
	lesson, sent = begin()
	f.must(f.finish(sent))
	f.store.PutPrivate(sent.StorageObjectKey, film("something else"))
	if claimed, err := f.media.VerifyPendingFilm(f.ctx); !claimed || err == nil {
		t.Fatalf("a film with other bytes was taken: %v %v", claimed, err)
	}
	f.wantStatus(lesson.ID, media.FilmFailed)
	purge("refused", sent, false)
	remove(lesson, sent)
	f.clean()
	purge("refused and removed", sent, true)

	// Removed during its check: the reading holds a claim.
	lesson, sent = begin()
	f.must(f.finish(sent))
	f.store.Before = func(_ context.Context, operation, _ string) error {
		if operation == "hash" {
			f.store.Before = nil
			remove(lesson, sent)
			f.clean()
			purge("during its check", sent, false)
		}
		return nil
	}
	if claimed, err := f.media.VerifyPendingFilm(f.ctx); !claimed || err == nil {
		t.Fatalf("a film that was removed was taken: %v %v", claimed, err)
	}
	f.exec(`UPDATE upload_intents SET multipart_verification_lease = now() - interval '1 second' WHERE asset_version_id = $1::uuid`, sent.AssetVersionID)
	purge("after its check", sent, true)

	lesson, sent = begin()
	f.arrive(sent)
	purge("waiting", sent, false)
	remove(lesson, sent)
	purge("removed while it waited", sent, true)

	// Removed while it is prepared: its files are there already, and more could come.
	lesson, sent = begin()
	f.arrive(sent)
	_ = f.make(sent, maker{during: func() error {
		remove(lesson, sent)
		purge("being prepared", sent, false)
		f.wantLeft("being prepared", sent.AssetVersionID, filesOfAFilm, 1)
		return nil
	}})
	var state string
	f.must(f.pool.QueryRow(f.ctx, `SELECT state FROM media_asset_versions WHERE id = $1::uuid`, sent.AssetVersionID).Scan(&state))
	if state == "READY" {
		t.Error("a film that was removed became ready")
	}
	f.exec(`UPDATE media_asset_versions SET work_claimed_at = now() - interval '1 hour', work_lease_expires_at = now() - interval '1 second'
		WHERE id = $1::uuid AND work_lease_expires_at IS NOT NULL`, sent.AssetVersionID)
	purge("removed while it was prepared", sent, true)

	// Failed, with a storage that did not even let it take away its own files.
	lesson, sent = begin()
	f.arrive(sent)
	f.store.Before = func(_ context.Context, operation, _ string) error {
		if operation == "delete folder" {
			return errors.New("the storage does not answer")
		}
		return nil
	}
	_ = f.make(sent, maker{during: func() error { return media.ErrInvalidMedia }})
	f.store.Before = nil
	f.wantStatus(lesson.ID, media.FilmFailed)
	purge("failed", sent, false)
	f.wantLeft("failed", sent.AssetVersionID, filesOfAFilm, 1)
	remove(lesson, sent)
	purge("failed and removed", sent, true)

	f.wantNoOriginal()
	if files := f.store.PublicFiles(); len(files) != 0 {
		t.Errorf("the public storage still has %v", files)
	}
}

// A lesson that comes back in time plays (FR-033).
func TestALessonRestoredOnTheLastDayPlays(t *testing.T) {
	f := newFilmFixture(t)
	lesson := f.lesson(f.series("سلسلة", f.category("فقه")), 1)
	film := f.film(lesson.ID, false)
	item := f.wantFilm(lesson.ID, film)
	f.must(f.service.DeleteItem(f.ctx, f.actor, item.ID, item.Version))
	real := time.Now
	f.service.now = func() time.Time { return real().Add(29 * day) }
	defer func() { f.service.now = real }()
	_, err := f.service.Purge(f.ctx, f.store)
	f.must(err)
	_, err = f.service.RestoreItem(f.ctx, f.actor, item.ID, item.Version+1)
	f.must(err)
	f.service.now = func() time.Time { return real().Add(60 * day) }
	_, err = f.service.Purge(f.ctx, f.store)
	f.must(err)
	f.wantFilm(lesson.ID, film)
	f.wantLeft("restored", film, filesOfAFilm, 0)
}

// SC-008: what could not be deleted is not called deleted, does not hold up the
// others, and is tried again.
func TestWhatIsLeftOfAFilmIsTriedAgain(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	var films []string
	for number := 1; number <= 2; number++ {
		lesson := f.lesson(series, number)
		films = append(films, f.film(lesson.ID, false))
		item := f.wantFilm(lesson.ID, films[number-1])
		f.must(f.service.DeleteItem(f.ctx, f.actor, item.ID, item.Version))
	}
	stubborn, other := films[0], films[1]
	var broken []string
	f.store.Before = func(_ context.Context, operation, name string) error {
		if slices.Contains(broken, operation) && strings.Contains(name, stubborn) {
			return errors.New("the storage does not answer")
		}
		return nil
	}
	edge := &clearedEdge{fail: errors.New("Cloudflare is down")}
	store := edgecache.NewStore(f.store, edge)

	broken = []string{"delete original"}
	if result, err := f.in(30*day+time.Hour, store); err == nil || result.Files != 0 || f.finished(stubborn) || f.finished(other) {
		t.Errorf("without Cloudflare: %+v, %v", result, err)
	}
	edge.fail, edge.addresses = nil, nil
	broken = []string{"delete folder", "delete original"}
	if result, err := f.in(30*day+time.Hour, store); err == nil || result.Files != 1 || f.finished(stubborn) || !f.finished(other) {
		t.Errorf("with a folder that stays: %+v, %v", result, err)
	}
	if want := []string{f.store.PublicURL("media/" + other + "/")}; !slices.Equal(edge.addresses, want) {
		t.Errorf("Cloudflare was asked for %v, want %v", edge.addresses, want)
	}
	broken = []string{"delete original"}
	if result, err := f.in(30*day+time.Hour, store); err == nil || result.Files != 0 || f.finished(stubborn) {
		t.Errorf("with an original that stays: %+v, %v", result, err)
	}
	f.wantLeft("with an original that stays", stubborn, 0, 1)
	broken = nil
	if result, err := f.in(30*day+time.Hour, store); err != nil || result.Files != 1 || !f.finished(stubborn) {
		t.Errorf("at last: %+v, %v", result, err)
	}
	f.wantLeft("at last", stubborn, 0, 0)
}

// FR-035: the original of a film goes 30 days after the film was ready, and the
// film plays on.
func TestTheOriginalOfAFilmGoesAfterThirtyDays(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	lesson := f.lesson(series, 1)
	film := f.film(lesson.ID, false)
	waiting := f.mustBegin(f.actor, f.lesson(series, 2).ID, "waiting")
	f.arrive(waiting)
	real := time.Now()

	if _, err := f.in(media.FilmOriginalRetention-time.Hour, f.store); err != nil {
		t.Fatal(err)
	}
	f.wantLeft("an hour early", film, filesOfAFilm, 1)
	if own := f.wantFilm(lesson.ID, film).OwnVideo; own.OriginalGoesOn == nil || own.OriginalDeletedOn != nil {
		t.Errorf("before: %+v", own)
	}
	f.store.Before = func(_ context.Context, operation, _ string) error {
		if operation == "delete original" {
			return errors.New("the storage does not answer")
		}
		return nil
	}
	if _, err := f.in(media.FilmOriginalRetention+time.Hour, f.store); err == nil || f.item(lesson.ID).OwnVideo.OriginalDeletedOn != nil {
		t.Errorf("an original that is still there counts as deleted: %v", err)
	}
	f.store.Before = nil
	if _, err := f.in(media.FilmOriginalRetention+time.Hour, f.store); err != nil {
		t.Fatal(err)
	}
	f.wantLeft("the original", film, filesOfAFilm, 0)
	f.wantLeft("a film that waits", waiting.AssetVersionID, 0, 1)
	own := f.wantFilm(lesson.ID, film).OwnVideo
	if want := f.service.day(real.Add(media.FilmOriginalRetention + time.Hour)); own.OriginalDeletedOn == nil || *own.OriginalDeletedOn != *want || own.OriginalGoesOn != nil {
		t.Errorf("after: %+v, want deleted on %s", own, *want)
	}

	// Its folder goes later, and nobody asks for the original again.
	_, err := f.update(f.item(lesson.ID), ItemInput{VideoSource: Some("none"), OwnVideoAssetID: Some(film)})
	f.must(err)
	f.store.Before = func(_ context.Context, operation, name string) error {
		if operation == "delete original" && strings.Contains(name, film) {
			t.Error("an original that is gone was deleted again")
		}
		return nil
	}
	if _, err := f.in(31*day, f.store); err != nil || !f.finished(film) {
		t.Errorf("the film after its original: %v", err)
	}
	f.wantLeft("all of it", film, 0, 0)
}
