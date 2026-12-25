//go:build integration

package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/media/mediatest"
)

// filmLanes is the upload pipeline over a storage in memory that a test can make
// slow.
type filmLanes struct {
	*mediaFixture
	files   *mediatest.Storage
	service *Service
}

func newFilmLanes(t *testing.T) *filmLanes {
	t.Helper()
	base := newMediaFixture(t)
	f := &filmLanes{mediaFixture: base, files: mediatest.New(), service: trustedServiceOver(t, base, ServiceOptions{})}
	f.service.store = f.files
	return f
}

// arrived is an upload whose bytes are all there and not yet checked.
func (f *filmLanes) arrived(t *testing.T, kind AssetKind, contentType string, body []byte) string {
	t.Helper()
	ticket, err := f.service.BeginMultipartUpload(f.ctx, UploadRequest{
		ClientRequestID: uuid.NewString(), OwnerAccountID: f.uploaderID, Kind: kind, ContentType: contentType, SizeBytes: int64(len(body)),
	})
	if err != nil {
		t.Fatal(err)
	}
	address, err := f.service.PresignUploadPart(f.ctx, MultipartSessionRequest{f.uploaderID, ticket.AssetVersionID}, 1)
	if err != nil {
		t.Fatal(err)
	}
	etag, err := f.files.SendPart(address, body)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	if _, err := f.service.CompleteMultipartUpload(f.ctx, CompleteMultipartRequest{
		OwnerAccountID: f.uploaderID, AssetVersionID: ticket.AssetVersionID, UploadID: ticket.UploadID, StorageObjectKey: ticket.StorageObjectKey,
		ContentType: contentType, SizeBytes: int64(len(body)), SHA256Hex: hex.EncodeToString(sum[:]), Parts: []MultipartCompletedPart{{PartNumber: 1, ETag: etag}},
	}); err != nil {
		t.Fatal(err)
	}
	return ticket.AssetVersionID
}

// leaseSeconds is how long the claim on a check still lasts.
func (f *filmLanes) leaseSeconds(t *testing.T, id string) float64 {
	t.Helper()
	var seconds float64
	if err := f.pool.QueryRow(f.ctx, `SELECT COALESCE(extract(epoch FROM multipart_verification_lease - now()), 0)::float8
		FROM upload_intents WHERE asset_version_id = $1::uuid`, id).Scan(&seconds); err != nil {
		t.Fatal(err)
	}
	return seconds
}

func (f *filmLanes) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (f *filmLanes) wantState(t *testing.T, id string, want AssetVersionState) {
	t.Helper()
	if got := mediaState(t, f.pool, id); got != want {
		t.Fatalf("the file is %s, want %s", got, want)
	}
}

type checked struct {
	claimed bool
	err     error
}

// checkSlowly begins to check a film and returns once its bytes are read. The
// reading ends with the channel, or when the check is stopped.
func (f *filmLanes) checkSlowly(t *testing.T, goOn <-chan struct{}) <-chan checked {
	t.Helper()
	reading := make(chan struct{})
	f.files.Before = func(ctx context.Context, operation, _ string) error {
		if operation != "hash" {
			return nil
		}
		close(reading)
		select {
		case <-goOn:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	done := make(chan checked, 1)
	go func() {
		claimed, err := f.service.VerifyPendingFilm(f.ctx)
		done <- checked{claimed, err}
	}()
	select {
	case <-reading:
	case result := <-done:
		t.Fatalf("the film was not read: %+v", result)
	case <-time.After(10 * time.Second):
		t.Fatal("nobody read the film")
	}
	f.files.Before = nil
	return done
}

func (f *filmLanes) wait(t *testing.T, done <-chan checked) checked {
	t.Helper()
	select {
	case result := <-done:
		return result
	case <-time.After(10 * time.Second):
		t.Fatal("the check did not end")
		return checked{}
	}
}

// 005, research R4: a sound file never waits for a film.
func TestAnMP3IsCheckedAndReadyWhileAFilmIsRead(t *testing.T) {
	f := newFilmLanes(t)
	film := f.arrived(t, KindVideo, "video/mp4", trustedMP4())
	if claimed, err := f.service.VerifyPendingMultipartUpload(f.ctx); claimed || err != nil {
		t.Fatalf("the lane of the other files took a film: %v %v", claimed, err)
	}
	goOn := make(chan struct{})
	done := f.checkSlowly(t, goOn)

	mp3 := f.arrived(t, KindAudio, "audio/mpeg", trustedFixtureFile(t, "silent-3s.mp3"))
	if claimed, err := f.service.VerifyPendingFilm(f.ctx); claimed || err != nil {
		t.Fatalf("the lane of films took a sound file, or the film a second time: %v %v", claimed, err)
	}
	if claimed, err := f.service.VerifyPendingMultipartUpload(f.ctx); !claimed || err != nil {
		t.Fatalf("checking the MP3: %v %v", claimed, err)
	}
	// A claim that nobody renews is longer than the longest check.
	f.wantState(t, mp3, StateValidated)
	worker := publishWorker(t, f.mediaFixture, nil, &fakeAudioProber{seconds: 3})
	worker.publisher = f.files
	if err := worker.Publish(f.ctx, mp3, true); err != nil {
		t.Fatal(err)
	}
	f.wantState(t, mp3, StateReady)
	f.wantState(t, film, StateUploaded)

	close(goOn)
	if result := f.wait(t, done); !result.claimed || result.err != nil {
		t.Fatalf("checking the film: %+v", result)
	}
	f.wantState(t, film, StateValidated)
}

func TestEachLaneHasTheClaimItNeeds(t *testing.T) {
	f := newFilmLanes(t)
	film := f.arrived(t, KindVideo, "video/mp4", trustedMP4())
	mp3 := f.arrived(t, KindAudio, "audio/mpeg", trustedFixtureFile(t, "silent-3s.mp3"))
	for _, lane := range []checkLane{laneFilms, laneFiles} {
		if _, _, err := f.service.claimMultipartVerification(f.ctx, lane); err != nil {
			t.Fatal(err)
		}
	}
	if left := f.leaseSeconds(t, film); left <= 170 || left > 180 {
		t.Errorf("the claim on a film lasts %.0f seconds, want 3 minutes", left)
	}
	if left := f.leaseSeconds(t, mp3); left <= verificationTimeout.Seconds() || left > verificationTimeout.Seconds()+60 {
		t.Errorf("the claim on an MP3 lasts %.0f seconds, want one more minute than its check may take", left)
	}
}

// FR-011: the server stops in the middle of the check.
func TestTheCheckOfAFilmRunsAgainAfterItsWorkerWasKilled(t *testing.T) {
	f := newFilmLanes(t)
	film := f.arrived(t, KindVideo, "video/mp4", trustedMP4())
	if _, _, err := f.service.claimMultipartVerification(f.ctx, laneFilms); err != nil {
		t.Fatal(err)
	}
	if claimed, err := f.service.VerifyPendingFilm(f.ctx); claimed || err != nil {
		t.Fatalf("two checks of one film: %v %v", claimed, err)
	}
	f.exec(t, `UPDATE upload_intents SET multipart_verification_lease = multipart_verification_lease - interval '3 minutes 1 second' WHERE asset_version_id = $1::uuid`, film)
	if claimed, err := f.service.VerifyPendingFilm(f.ctx); !claimed || err != nil {
		t.Fatalf("the check after the stop: %v %v", claimed, err)
	}
	f.wantState(t, film, StateValidated)
}

func TestTheClaimOnALongCheckIsRenewed(t *testing.T) {
	f := newFilmLanes(t)
	f.service.filmClaimRenewal = 10 * time.Millisecond
	film := f.arrived(t, KindVideo, "video/mp4", trustedMP4())
	goOn := make(chan struct{})
	done := f.checkSlowly(t, goOn)
	f.exec(t, `UPDATE upload_intents SET multipart_verification_lease = now() + interval '5 seconds' WHERE asset_version_id = $1::uuid`, film)
	for deadline := time.Now().Add(5 * time.Second); f.leaseSeconds(t, film) < 170; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("nobody renewed the claim")
		}
	}
	close(goOn)
	if result := f.wait(t, done); result.err != nil {
		t.Fatal(result.err)
	}
	f.wantState(t, film, StateValidated)
}

func TestTheCheckEndsWhenItsFilmIsRemovedOrTaken(t *testing.T) {
	for name, take := range map[string]string{
		"removed": `UPDATE media_assets SET retired_at = now() WHERE id = (SELECT logical_asset_id FROM media_asset_versions WHERE id = $1::uuid)`,
		"taken":   `UPDATE upload_intents SET multipart_verification_claim = gen_random_uuid() WHERE asset_version_id = $1::uuid`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFilmLanes(t)
			f.service.filmClaimRenewal = 10 * time.Millisecond
			film := f.arrived(t, KindVideo, "video/mp4", trustedMP4())
			done := f.checkSlowly(t, nil)
			f.exec(t, take, film)
			if result := f.wait(t, done); !errors.Is(result.err, context.Canceled) && !errors.Is(result.err, ErrUnavailable) {
				t.Fatalf("the check ended with %v", result.err)
			}
			f.wantState(t, film, StateUploaded)
			if claimed, err := f.service.VerifyPendingFilm(f.ctx); claimed || err != nil {
				t.Fatalf("a second check: %v %v", claimed, err)
			}
		})
	}
}
