//go:build integration

package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/media/mediatest"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
)

// filmFixture is the content admin with the real upload pipeline of the site
// behind it, and a storage in memory.
type filmFixture struct {
	*fixture
	media   *media.Service
	store   *mediatest.Storage
	outbox  *outbox.Writer
	scanner *media.ScannerAdapter
}

func newFilmFixture(t *testing.T) *filmFixture {
	t.Helper()
	return withFilms(newFixture(t))
}

func withFilms(base *fixture) *filmFixture {
	base.Helper()
	f := &filmFixture{fixture: base, store: mediatest.New()}
	writer, err := outbox.NewWriter("test", bytes.Repeat([]byte{0x42}, 32))
	f.must(err)
	unavailable, err := media.NewUnavailableScanner("this site has no scanner")
	f.must(err)
	scanner, err := media.NewScannerAdapter(unavailable)
	f.must(err)
	f.media, err = media.NewService(media.ServiceOptions{
		DB: f.pool, Store: f.store, Outbox: writer, Scanner: scanner, UploadURLExpiry: time.Hour,
		MaxUploadBytes: 5 << 30, OperatingMode: media.OperatingModeTrustedUpload,
	})
	f.must(err)
	f.outbox, f.scanner = writer, scanner
	return f
}

// film is a small file with the first bytes of an MP4 and nothing that plays:
// nothing here looks further.
func film(content string) []byte {
	return append([]byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 2, 0, 'i', 's', 'o', 'm', 'm', 'p', '4', '1'}, content...)
}

type sentFilm struct {
	media.MultipartUploadTicket
	request string
	owner   Actor
	body    []byte
}

func (f *filmFixture) begin(actor Actor, itemID, requestID string, body []byte) (sentFilm, error) {
	f.Helper()
	request, err := f.service.ForLesson(f.ctx, actor, itemID, media.UploadRequest{
		ClientRequestID: requestID, OwnerAccountID: actor.AccountID, Kind: media.KindVideo,
		ContentType: "video/mp4", SizeBytes: int64(len(body)), Filename: "درس تجريبي.mp4",
	})
	if err != nil {
		return sentFilm{}, err
	}
	ticket, err := f.media.BeginMultipartUpload(f.ctx, request)
	return sentFilm{ticket, requestID, actor, body}, err
}

func (f *filmFixture) mustBegin(actor Actor, itemID, content string) sentFilm {
	f.Helper()
	sent, err := f.begin(actor, itemID, uuid.NewString(), film(content))
	f.must(err)
	return sent
}

func (f *filmFixture) address(sent sentFilm, number int32) (string, error) {
	return f.media.PresignUploadPart(f.ctx, media.MultipartSessionRequest{OwnerAccountID: sent.owner.AccountID, AssetVersionID: sent.AssetVersionID}, number)
}

// finish sends the one part of a film and presses the last step.
func (f *filmFixture) finish(sent sentFilm) error {
	f.Helper()
	address, err := f.address(sent, 1)
	if err != nil {
		return err
	}
	etag, err := f.store.SendPart(address, sent.body)
	if err != nil {
		return err
	}
	return f.complete(sent, etag)
}

func (f *filmFixture) complete(sent sentFilm, etag string) error {
	_, err := f.media.CompleteMultipartUpload(f.ctx, completion(sent, etag))
	return err
}

func completion(sent sentFilm, etag string) media.CompleteMultipartRequest {
	sum := sha256.Sum256(sent.body)
	return media.CompleteMultipartRequest{
		OwnerAccountID: sent.owner.AccountID, AssetVersionID: sent.AssetVersionID, UploadID: sent.UploadID,
		StorageObjectKey: sent.StorageObjectKey, ContentType: "video/mp4", SizeBytes: int64(len(sent.body)),
		SHA256Hex: hex.EncodeToString(sum[:]), Parts: []media.MultipartCompletedPart{{PartNumber: 1, ETag: etag}},
	}
}

// arrive brings a film as far as «مستني دوره».
func (f *filmFixture) arrive(sent sentFilm) {
	f.Helper()
	f.must(f.finish(sent))
	f.arriveNow()
}

// arriveNow checks the next film.
func (f *filmFixture) arriveNow() {
	f.Helper()
	if claimed, err := f.media.VerifyPendingFilm(f.ctx); err != nil || !claimed {
		f.Fatalf("checking the film: %v %v", claimed, err)
	}
}

func (f *filmFixture) upload(viewer Actor, itemID string) *VideoUpload {
	f.Helper()
	item, err := f.service.GetItem(SeenBy(f.ctx, viewer.AccountID), itemID)
	f.must(err)
	return item.VideoUpload
}

func (f *filmFixture) wantStatus(itemID string, want media.FilmStatus) *VideoUpload {
	f.Helper()
	upload := f.upload(f.actor, itemID)
	if upload == nil || upload.Status != want {
		f.Fatalf("the film reads %+v, want %s", upload, want)
	}
	return upload
}

func (f *filmFixture) exec(sql string, args ...any) {
	f.Helper()
	if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
		f.Fatal(err)
	}
}

// age moves an upload into the past, which the database allows nobody else: an
// intent's times never change (0001). Only this test's own transaction goes
// around the trigger.
func (f *filmFixture) age(sent sentFilm, by string) {
	f.Helper()
	f.must(pgx.BeginFunc(f.ctx, f.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(f.ctx, `SET LOCAL session_replication_role = replica`); err != nil {
			return err
		}
		_, err := tx.Exec(f.ctx, `UPDATE upload_intents SET created_at = created_at - $2::interval, expires_at = expires_at - $2::interval,
			last_part_at = last_part_at - $2::interval WHERE asset_version_id = $1::uuid`, sent.AssetVersionID, by)
		return err
	}))
}

func (f *filmFixture) clean() {
	f.Helper()
	_, err := media.CleanupAbandonedMultipartUploads(f.ctx, f.pool, f.store, 100)
	f.must(err)
}

func (f *filmFixture) wantNoOriginal() {
	f.Helper()
	if files := f.store.PrivateFiles(); f.store.OpenUploads() != 0 || len(files) != 0 {
		f.Fatalf("%d uploads and the files %v are left", f.store.OpenUploads(), files)
	}
}

// FR-004: the lesson waits for its film from the first answer on, and nothing
// about that is an edit of the lesson.
func TestAFilmBelongsToItsLessonFromTheFirstAnswer(t *testing.T) {
	f := newFilmFixture(t)
	lesson := f.lesson(f.series("سلسلة", f.category("فقه")), 1)
	sent := f.mustBegin(f.actor, lesson.ID, "one")

	item, err := f.service.GetItem(SeenBy(f.ctx, f.actor.AccountID), lesson.ID)
	f.must(err)
	if item.VideoUpload == nil || item.VideoUpload.AssetID != sent.AssetVersionID || item.VideoUpload.Status != media.FilmUploading ||
		item.VideoUpload.Filename != "درس تجريبي.mp4" || item.VideoUpload.SizeBytes != int64(len(sent.body)) {
		t.Fatalf("the lesson waits for %+v", item.VideoUpload)
	}
	if item.Version != lesson.Version || !item.UpdatedAt.Equal(lesson.UpdatedAt) || item.VideoSource != "none" || item.OwnVideo != nil || item.Sound != nil {
		t.Fatalf("the lesson itself changed: %+v", item)
	}
	var kind, owner string
	f.must(f.pool.QueryRow(f.ctx, `SELECT a.owner_kind, a.owner_id::text FROM media_assets a JOIN media_asset_versions v ON v.logical_asset_id = a.id
		WHERE v.id = $1::uuid`, sent.AssetVersionID).Scan(&kind, &owner))
	if kind != "item_video" || owner != lesson.ID {
		t.Errorf("the film belongs to %s %s", kind, owner)
	}
	f.wantAudits(lesson.ID, "LESSON_CREATED", "VIDEO_UPLOAD_STARTED")
	var details string
	f.must(f.pool.QueryRow(f.ctx, `SELECT metadata::text FROM audit_events WHERE action = 'VIDEO_UPLOAD_STARTED'`).Scan(&details))
	if !strings.Contains(details, lesson.Title) || strings.Contains(details, "quarantine") {
		t.Errorf("the audit event says %s", details)
	}
	_, err = f.service.SetItemState(f.ctx, f.actor, lesson.ID, lesson.Version, StatePublished)
	f.want(err, ErrNoPlayableMedia)

	// An admin who had the form open saves without a conflict.
	edited, err := f.service.UpdateItem(f.ctx, f.second, lesson.ID, lesson.Version, ItemInput{Title: Some("عنوان آخر")})
	f.must(err)
	if edited.VideoUpload == nil || edited.VideoUpload.AssetID != sent.AssetVersionID {
		t.Fatalf("saving the lesson lost its film: %+v", edited.VideoUpload)
	}
}

func TestAFilmNeedsALessonThatIsThere(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	deleted := f.lesson(series, 1)
	f.must(f.service.DeleteItem(f.ctx, f.actor, deleted.ID, deleted.Version))
	for itemID, code := range map[string]string{"": CodeRequired, "x": CodeInvalid, uuid.NewString(): CodeUnknown, deleted.ID: CodeUnknown, series.ID: CodeUnknown} {
		_, err := f.begin(f.actor, itemID, uuid.NewString(), film("x"))
		f.wantField(err, "item_id", code)
	}
	// The lesson is deleted between the question and the transaction.
	lesson := f.lesson(series, 2)
	request, err := f.service.ForLesson(f.ctx, f.actor, lesson.ID, media.UploadRequest{
		ClientRequestID: uuid.NewString(), OwnerAccountID: f.actor.AccountID, Kind: media.KindVideo, ContentType: "video/mp4", SizeBytes: 100,
	})
	f.must(err)
	f.must(f.service.DeleteItem(f.ctx, f.actor, lesson.ID, lesson.Version))
	_, err = f.media.BeginMultipartUpload(f.ctx, request)
	f.wantField(err, "item_id", CodeUnknown)
	var films int
	f.must(f.pool.QueryRow(f.ctx, `SELECT count(*) FROM media_assets`).Scan(&films))
	if films != 0 || f.store.OpenUploads() != 0 {
		t.Errorf("%d films and %d uploads were left by refusals", films, f.store.OpenUploads())
	}
}

// FR-001, FR-002: up to 4 GB in 512 parts, going on under the same request.
func TestGoingOnWithAFilm(t *testing.T) {
	f := newFilmFixture(t)
	lesson := f.lesson(f.series("سلسلة", f.category("فقه")), 1)
	const whole = int64(4) << 30
	open := func(size int64, requestID string) (media.MultipartUploadTicket, error) {
		request, err := f.service.ForLesson(f.ctx, f.actor, lesson.ID, media.UploadRequest{
			ClientRequestID: requestID, OwnerAccountID: f.actor.AccountID, Kind: media.KindVideo, ContentType: "video/quicktime", SizeBytes: size,
		})
		f.must(err)
		return f.media.BeginMultipartUpload(f.ctx, request)
	}
	_, err := open(whole+1, uuid.NewString())
	f.want(err, media.ErrFileTooLarge)
	if f.upload(f.actor, lesson.ID) != nil {
		t.Fatal("a refused film is on its way")
	}
	requestID := uuid.NewString()
	first, err := open(whole, requestID)
	f.must(err)
	sent := sentFilm{MultipartUploadTicket: first, owner: f.actor}
	last, err := f.address(sent, 512)
	f.must(err)
	if !strings.Contains(last, "size=8388608") {
		t.Errorf("the last part of 4 GB is signed as %s", last)
	}
	_, err = f.address(sent, 513)
	f.want(err, media.ErrValidation)
	_, err = f.store.SendPart(last, make([]byte, 8<<20))
	f.must(err)

	again, err := open(whole, requestID)
	f.must(err)
	if again.AssetVersionID != first.AssetVersionID || again.UploadID != first.UploadID || len(again.Parts) != 1 || again.Parts[0].PartNumber != 512 {
		t.Fatalf("going on opened %+v", again)
	}
	f.wantAudits(lesson.ID, "LESSON_CREATED", "VIDEO_UPLOAD_STARTED")
	// The request of one lesson is not a way to the film of another.
	other := f.lesson(f.series("أخرى", f.category("نحو")), 1)
	request, err := f.service.ForLesson(f.ctx, f.actor, other.ID, media.UploadRequest{
		ClientRequestID: requestID, OwnerAccountID: f.actor.AccountID, Kind: media.KindVideo, ContentType: "video/quicktime", SizeBytes: whole,
	})
	f.must(err)
	_, err = f.media.BeginMultipartUpload(f.ctx, request)
	f.want(err, media.ErrConflict)
	if f.upload(f.actor, other.ID) != nil {
		t.Error("the other lesson waits for a film")
	}
}

// FR-004: the second film takes the place of the first, whoever began it.
func TestASecondFilmTakesThePlaceOfTheFirst(t *testing.T) {
	f := newFilmFixture(t)
	lesson := f.lesson(f.series("سلسلة", f.category("فقه")), 1)
	first := f.mustBegin(f.actor, lesson.ID, "first")
	address, err := f.address(first, 1)
	f.must(err)
	second := f.mustBegin(f.second, lesson.ID, "second")

	if !f.retired(first.AssetVersionID) || f.retired(second.AssetVersionID) {
		t.Fatal("the wrong film was taken out of use")
	}
	_, err = f.address(first, 1)
	f.want(err, media.ErrConflict)
	// An address from before still takes its part until the clean-up ends the
	// upload; then nothing of it is left.
	_, err = f.store.SendPart(address, first.body)
	f.must(err)
	f.want(f.complete(first, `"x"`), media.ErrConflict)
	_, err = f.begin(f.actor, lesson.ID, first.request, first.body)
	f.want(err, ErrEditConflict)
	f.clean()
	if n := f.store.OpenUploads(); n != 1 {
		t.Fatalf("%d uploads are open, want the second one", n)
	}
	_, err = f.begin(f.actor, lesson.ID, first.request, first.body)
	f.want(err, ErrEditConflict)

	// The admin whose upload it is not sees it, and removes it.
	seen := f.upload(f.actor, lesson.ID)
	if seen.AssetID != second.AssetVersionID || seen.Mine || seen.Resume != nil {
		t.Fatalf("another admin's upload reads %+v", seen)
	}
	own := f.upload(f.second, lesson.ID)
	if !own.Mine || own.Resume == nil || own.Resume.ClientRequestID != second.request || !own.Resume.ExpiresAt.After(time.Now().Add(6*24*time.Hour)) {
		t.Fatalf("their own upload reads %+v", own)
	}
	if nobody, err := f.service.GetItem(f.ctx, lesson.ID); err != nil || nobody.VideoUpload.Mine || nobody.VideoUpload.Resume != nil {
		t.Fatalf("without a reader it reads %+v, %v", nobody.VideoUpload, err)
	}
	_, err = f.media.PresignUploadPart(f.ctx, media.MultipartSessionRequest{OwnerAccountID: f.actor.AccountID, AssetVersionID: second.AssetVersionID}, 1)
	f.want(err, media.ErrNotAuthorized)
	f.must(f.service.RemoveVideoUpload(f.ctx, f.actor, lesson.ID, second.AssetVersionID))
	_, err = f.address(second, 1)
	f.want(err, media.ErrConflict)
	f.clean()
	f.wantNoOriginal()
}

// Two admins send a film to one lesson at the same moment: one of the films is
// on its way, the other one is taken away.
func TestTwoFilmsAtTheSameMoment(t *testing.T) {
	f := newFilmFixture(t)
	lesson := f.lesson(f.series("سلسلة", f.category("فقه")), 1)
	type result struct {
		film sentFilm
		err  error
	}
	results := make(chan result, 2)
	for _, actor := range []Actor{f.actor, f.second} {
		go func() {
			sent, err := f.begin(actor, lesson.ID, uuid.NewString(), film(actor.AccountID))
			results <- result{sent, err}
		}()
	}
	both := []result{<-results, <-results}
	waiting := 0
	for _, got := range both {
		f.must(got.err)
		if f.upload(f.actor, lesson.ID).AssetID == got.film.AssetVersionID {
			waiting++
		} else if !f.retired(got.film.AssetVersionID) {
			t.Error("a film that no lesson waits for is still in use")
		}
	}
	if waiting != 1 {
		t.Errorf("the lesson waits for %d of the two films", waiting)
	}
}

// Every state of data-model.md, in the words of the contract.
func TestWhatAnAdminReadsAboutAFilm(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	lesson := f.lesson(series, 1)
	sent := f.mustBegin(f.actor, lesson.ID, "one")
	id := sent.AssetVersionID
	f.wantStatus(lesson.ID, media.FilmUploading)

	f.age(sent, "11 minutes")
	if stopped := f.wantStatus(lesson.ID, media.FilmStopped); stopped.Resume == nil {
		t.Error("an upload that stopped cannot go on")
	}
	_, err := f.address(sent, 1)
	f.must(err)
	f.wantStatus(lesson.ID, media.FilmUploading)
	f.exec(`UPDATE upload_intents SET last_part_at = now() - interval '9 minutes' WHERE asset_version_id = $1::uuid`, id)
	f.wantStatus(lesson.ID, media.FilmUploading)
	f.exec(`UPDATE upload_intents SET last_part_at = now() - interval '11 minutes' WHERE asset_version_id = $1::uuid`, id)
	f.wantStatus(lesson.ID, media.FilmStopped)

	f.must(f.finish(sent))
	if checking := f.wantStatus(lesson.ID, media.FilmChecking); checking.Resume != nil {
		t.Error("a film that arrived can be gone on with")
	}
	// The same last step again, as after a lost answer.
	f.must(f.complete(sent, etagOf(f, sent)))
	if claimed, err := f.media.VerifyPendingFilm(f.ctx); err != nil || !claimed {
		t.Fatalf("checking: %v %v", claimed, err)
	}
	f.must(f.complete(sent, etagOf(f, sent)))

	waiting := f.wantStatus(lesson.ID, media.FilmWaiting)
	if waiting.Before == nil || *waiting.Before != 0 || waiting.Percent != nil || waiting.URL != nil || waiting.Reason != nil || waiting.Retryable {
		t.Fatalf("waiting reads %+v", waiting)
	}
	// The place: the one in work, then one that was cut off, then as they came.
	second, third := f.lesson(series, 2), f.lesson(series, 3)
	f.arrive(f.mustBegin(f.second, second.ID, "two"))
	cutOff := f.mustBegin(f.second, third.ID, "three")
	f.arrive(cutOff)
	before := func(want ...int) {
		t.Helper()
		var got []int
		for _, itemID := range []string{lesson.ID, second.ID, third.ID} {
			if upload := f.upload(f.actor, itemID); upload.Before != nil {
				got = append(got, *upload.Before)
			} else {
				got = append(got, -1)
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("before = %v, want %v", got, want)
		}
	}
	before(0, 1, 2)
	f.exec(`UPDATE media_asset_versions SET processing_attempt_count = 1 WHERE id = $1::uuid`, cutOff.AssetVersionID)
	before(1, 2, 0)

	f.exec(`UPDATE media_asset_versions SET state = 'PROCESSING', processing_progress_percent = 40, processing_stage = 'TRANSCODING',
		processing_updated_at = now(), processing_attempt_token = 'x' WHERE id = $1::uuid`, id)
	before(-1, 2, 1)
	if preparing := f.wantStatus(lesson.ID, media.FilmPreparing); *preparing.Percent != 40 {
		t.Fatalf("preparing reads %+v", preparing)
	}
	// A film that was removed is not counted.
	f.must(f.service.RemoveVideoUpload(f.ctx, f.second, third.ID, cutOff.AssetVersionID))
	if upload := f.upload(f.actor, second.ID); *upload.Before != 1 {
		t.Errorf("%d films are before the second", *upload.Before)
	}
	f.exec(`UPDATE media_asset_versions SET state = 'PROCESS_FAILED', last_failure_category = 'WORKER_INTERRUPTED' WHERE id = $1::uuid`, id)
	if failed := f.wantStatus(lesson.ID, media.FilmFailed); value(failed.Reason) != "INTERRUPTED" || !failed.Retryable || failed.Percent != nil {
		t.Fatalf("failed reads %+v", failed)
	}
	item, err := f.service.GetItem(f.ctx, lesson.ID)
	f.must(err)
	if item.Version != lesson.Version {
		t.Errorf("the version rose to %d", item.Version)
	}
}

func etagOf(f *filmFixture, sent sentFilm) string {
	sum := sha256.Sum256(sent.body)
	return `"` + hex.EncodeToString(sum[:])[:32] + `"`
}

// The last step is cut off: by a browser that is closed at 100%, by a storage
// that does not answer, and by a server that stops after the storage is done.
// Nothing is sent again.
func TestTheLastStepCutOff(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	stored := func(number int) sentFilm {
		sent := f.mustBegin(f.actor, f.lesson(series, number).ID, "film")
		address, err := f.address(sent, 1)
		f.must(err)
		_, err = f.store.SendPart(address, sent.body)
		f.must(err)
		return sent
	}
	during := func(happens func() error) {
		f.store.Before = func(_ context.Context, operation, _ string) error {
			if operation == "complete upload" {
				return happens()
			}
			return nil
		}
	}
	itemOf := func(sent sentFilm) string {
		var id string
		f.must(f.pool.QueryRow(f.ctx, `SELECT id::text FROM items WHERE pending_video_asset_id = $1::uuid`, sent.AssetVersionID).Scan(&id))
		return id
	}

	closed := stored(1)
	request, closePage := context.WithCancel(f.ctx)
	during(func() error { closePage(); return nil })
	_, _ = f.media.CompleteMultipartUpload(request, completion(closed, etagOf(f, closed)))
	f.arriveNow()
	f.wantStatus(itemOf(closed), media.FilmWaiting)

	silent := stored(2)
	during(func() error { return errors.New("the storage does not answer") })
	f.want(f.complete(silent, etagOf(f, silent)), media.ErrUnavailable)
	f.store.Before = nil
	again, err := f.begin(f.actor, itemOf(silent), silent.request, silent.body)
	f.must(err)
	if again.Status != "COMPLETING" || len(again.Parts) != 1 || again.Parts[0].ETag != etagOf(f, silent) {
		t.Fatalf("going on after the storage was silent: %+v", again.MultipartUploadTicket)
	}
	f.must(f.complete(silent, again.Parts[0].ETag))
	f.arriveNow()
	f.wantStatus(itemOf(silent), media.FilmWaiting)

	stopped := stored(3)
	f.must(f.complete(stopped, etagOf(f, stopped)))
	f.exec(`UPDATE upload_intents SET multipart_status = 'COMPLETING', multipart_object_version = NULL WHERE asset_version_id = $1::uuid`, stopped.AssetVersionID)
	again, err = f.begin(f.actor, itemOf(stopped), stopped.request, stopped.body)
	f.must(err)
	if again.Status != "ASSEMBLED" {
		t.Fatalf("going on after the server stopped: %+v", again.MultipartUploadTicket)
	}
	f.arriveNow()
	f.wantStatus(itemOf(stopped), media.FilmWaiting)
}

// What an upload is refused for, and an upload that ran out: before the clean-up
// and after it.
func TestUploadsThatDoNotArrive(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))

	expired := f.lesson(series, 1)
	sent := f.mustBegin(f.actor, expired.ID, "one")
	address, err := f.address(sent, 1)
	f.must(err)
	_, err = f.store.SendPart(address, sent.body)
	f.must(err)
	f.age(sent, "8 days")
	for _, moment := range []string{"before the clean-up", "after it"} {
		got := f.wantStatus(expired.ID, media.FilmFailed)
		if value(got.Reason) != "UPLOAD_EXPIRED" || got.Retryable || got.Resume != nil {
			t.Fatalf("%s: %+v", moment, got)
		}
		f.clean()
	}
	f.wantNoOriginal()

	refused := f.lesson(series, 2)
	picture := f.mustBegin(f.actor, refused.ID, "")
	picture.body = append([]byte("<!doctype html>"), make([]byte, len(picture.body)-15)...)
	f.must(f.finish(picture))
	if claimed, err := f.media.VerifyPendingFilm(f.ctx); !claimed || !errors.Is(err, media.ErrContentTypeMismatch) {
		t.Fatalf("checking a page: %v %v", claimed, err)
	}
	// Refused stays refused with its reason, also when its week is over.
	for range 2 {
		if got := f.wantStatus(refused.ID, media.FilmFailed); value(got.Reason) != "NOT_A_VIDEO" || got.Retryable {
			t.Fatalf("a page reads %+v", got)
		}
		f.age(picture, "8 days")
		f.clean()
	}
	f.wantNoOriginal()

	unread := f.lesson(series, 3)
	third := f.mustBegin(f.actor, unread.ID, "three")
	f.must(f.finish(third))
	f.store.Before = func(_ context.Context, operation, _ string) error {
		if operation == "hash" {
			return errors.New("the storage does not answer")
		}
		return nil
	}
	for range media.MaxWorkAttempts {
		f.exec(`UPDATE upload_intents SET multipart_verification_retry_at = now() WHERE asset_version_id = $1::uuid`, third.AssetVersionID)
		if claimed, err := f.media.VerifyPendingFilm(f.ctx); !claimed || err == nil {
			t.Fatalf("checking without a storage: %v %v", claimed, err)
		}
	}
	if got := f.wantStatus(unread.ID, media.FilmFailed); value(got.Reason) != "STORAGE" || !got.Retryable {
		t.Fatalf("three times without a storage reads %+v", got)
	}
	f.store.Before = nil
	f.must(f.media.Retry(f.ctx, media.RetryRequest{AssetVersionID: third.AssetVersionID, AdminAccountID: f.second.AccountID, ActorDescriptor: f.second.AccountID}))
	f.wantStatus(unread.ID, media.FilmChecking)
	if claimed, err := f.media.VerifyPendingFilm(f.ctx); err != nil || !claimed {
		t.Fatalf("checking again: %v %v", claimed, err)
	}
	f.wantStatus(unread.ID, media.FilmWaiting)
}

// FR-007: «شيل» works in every state, twice, and by whoever presses it.
func TestRemovingAFilmInEveryState(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	states := []struct {
		name  string
		reach func(sentFilm)
	}{
		{"uploading", func(sentFilm) {}},
		{"arrived", func(s sentFilm) { f.must(f.finish(s)) }},
		{"waiting", f.arrive},
		{"preparing", func(s sentFilm) {
			f.arrive(s)
			f.exec(`UPDATE media_asset_versions SET state = 'PROCESSING' WHERE id = $1::uuid`, s.AssetVersionID)
		}},
		{"failed", func(s sentFilm) {
			f.arrive(s)
			f.exec(`UPDATE media_asset_versions SET state = 'PROCESS_FAILED', last_failure_category = 'VIDEO_FORMAT' WHERE id = $1::uuid`, s.AssetVersionID)
		}},
	}
	for n, state := range states {
		lesson := f.lesson(series, n+1)
		sent := f.mustBegin(f.actor, lesson.ID, state.name)
		state.reach(sent)
		for range 2 {
			if err := f.service.RemoveVideoUpload(f.ctx, f.second, lesson.ID, sent.AssetVersionID); err != nil {
				t.Fatalf("%s: %v", state.name, err)
			}
		}
		if upload := f.upload(f.actor, lesson.ID); upload != nil || !f.retired(sent.AssetVersionID) {
			t.Errorf("%s: the lesson still waits for %+v", state.name, upload)
		}
		f.wantAudits(lesson.ID, "LESSON_CREATED", "VIDEO_UPLOAD_STARTED", "VIDEO_REMOVED")
		// Another film came meanwhile: the old button does not take it away.
		next := f.mustBegin(f.actor, lesson.ID, "next")
		f.want(f.service.RemoveVideoUpload(f.ctx, f.second, lesson.ID, sent.AssetVersionID), ErrEditConflict)
		f.must(f.service.RemoveVideoUpload(f.ctx, f.second, lesson.ID, next.AssetVersionID))
	}
	lesson := f.lesson(series, 20)
	for _, ids := range [][2]string{{lesson.ID, uuid.NewString()}, {uuid.NewString(), uuid.NewString()}, {lesson.ID, "x"}, {"x", uuid.NewString()}} {
		f.want(f.service.RemoveVideoUpload(f.ctx, f.actor, ids[0], ids[1]), ErrNotFound)
	}
	// The film of another lesson is not this lesson's to remove.
	other := f.lesson(series, 21)
	theirs := f.mustBegin(f.actor, other.ID, "theirs")
	f.want(f.service.RemoveVideoUpload(f.ctx, f.actor, lesson.ID, theirs.AssetVersionID), ErrNotFound)
	f.wantStatus(other.ID, media.FilmUploading)

	f.clean()
	if n := f.store.OpenUploads(); n != 1 {
		t.Errorf("%d uploads are open, want only the film of the other lesson", n)
	}
}

// A lesson in the trash prepares nothing, alone or with its series, and what
// was sent of its film is gone after one clean-up.
func TestDeletingALessonTakesTheFilmOnItsWay(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	alone, with := f.lesson(series, 1), f.lesson(series, 2)
	first, second := f.mustBegin(f.actor, alone.ID, "alone"), f.mustBegin(f.second, with.ID, "with")
	for _, sent := range []sentFilm{first, second} {
		address, err := f.address(sent, 1)
		f.must(err)
		_, err = f.store.SendPart(address, sent.body)
		f.must(err)
	}
	f.must(f.service.DeleteItem(f.ctx, f.actor, alone.ID, alone.Version))
	_, err := f.address(first, 1)
	f.want(err, media.ErrConflict)
	f.must(f.service.DeleteSeries(f.ctx, f.actor, series.ID, series.Version))
	_, err = f.address(second, 1)
	f.want(err, media.ErrConflict)
	f.clean()
	f.wantNoOriginal()

	restored, err := f.service.RestoreSeries(SeenBy(f.ctx, f.second.AccountID), f.actor, series.ID, series.Version+1)
	f.must(err)
	if len(restored.Lessons) != 1 || restored.Lessons[0].VideoUpload != nil || !f.retired(first.AssetVersionID) || !f.retired(second.AssetVersionID) {
		t.Fatalf("restored = %+v", restored.Lessons)
	}
	if uploads, err := f.service.VideoUploads(f.ctx); err != nil || len(uploads) != 0 {
		t.Fatalf("on their way = %+v, %v", uploads, err)
	}
}

// Removed in the middle of the check: the check goes to its end and changes
// nothing.
func TestAFilmRemovedDuringItsCheckIsNeverReady(t *testing.T) {
	f := newFilmFixture(t)
	lesson := f.lesson(f.series("سلسلة", f.category("فقه")), 1)
	sent := f.mustBegin(f.actor, lesson.ID, "one")
	f.must(f.finish(sent))
	f.store.Before = func(_ context.Context, operation, _ string) error {
		if operation == "hash" {
			return f.service.RemoveVideoUpload(f.ctx, f.second, lesson.ID, sent.AssetVersionID)
		}
		return nil
	}
	if claimed, err := f.media.VerifyPendingFilm(f.ctx); !claimed || err == nil {
		t.Fatalf("checking a film that was removed: %v %v", claimed, err)
	}
	f.store.Before = nil
	if claimed, err := f.media.VerifyPendingFilm(f.ctx); claimed || err != nil {
		t.Fatalf("a removed film was checked again: %v %v", claimed, err)
	}
	var state string
	var jobs int
	f.must(f.pool.QueryRow(f.ctx, `SELECT state, (SELECT count(*) FROM outbox_events WHERE source_module = 'MEDIA_AND_ASSETS')
		FROM media_asset_versions WHERE id = $1::uuid`, sent.AssetVersionID).Scan(&state, &jobs))
	if state != "UPLOADED" || jobs != 0 {
		t.Errorf("the removed film is %s with %d jobs", state, jobs)
	}
	f.clean()
	f.wantNoOriginal()
}

// The page asks one address for every film on its way: the oldest first, the
// same words as the lesson, and only what the contract names.
func TestTheListOfFilmsOnTheirWay(t *testing.T) {
	f := newFilmFixture(t)
	category := f.category("فقه")
	series := f.series("سلسلة", category)
	lesson := f.lesson(series, 7)
	types, err := f.service.ListTerms(f.ctx, ItemTypes)
	f.must(err)
	lecture, err := f.service.CreateStandalone(f.ctx, f.actor, ItemInput{
		Title: Some("درس تجريبي مفرد"), RecordedAt: Some("2026-12-14"), ItemTypeID: Some(types[0].ID), CategoryID: Some(category.ID),
	})
	f.must(err)
	first := f.mustBegin(f.second, lecture.ID, "one")
	second := f.mustBegin(f.actor, lesson.ID, "two")

	ctx := SeenBy(f.ctx, f.actor.AccountID)
	uploads, err := f.service.VideoUploads(ctx)
	f.must(err)
	if len(uploads) != 2 || uploads[0].ItemID != lecture.ID || uploads[0].Upload.AssetID != first.AssetVersionID || uploads[0].SeriesID != nil ||
		uploads[0].Number != nil || uploads[0].Upload.Mine {
		t.Fatalf("films on their way = %+v", uploads)
	}
	if got := uploads[1]; got.ItemID != lesson.ID || value(got.SeriesID) != series.ID || value(got.SeriesTitle) != series.Title || *got.Number != 7 ||
		got.Title != lesson.Title || !got.Upload.Mine {
		t.Fatalf("the film of the lesson = %+v", got)
	}

	// The lesson inside its series, in the list of single items and alone says
	// the same.
	whole, err := f.service.GetSeries(ctx, series.ID)
	f.must(err)
	alone, err := f.service.GetItem(ctx, lesson.ID)
	f.must(err)
	if !reflect.DeepEqual(whole.Lessons[0], alone) || !reflect.DeepEqual(alone.VideoUpload, uploads[1].Upload) {
		t.Errorf("in the series %+v, alone %+v", whole.Lessons[0], alone)
	}
	items, _, err := f.service.ListStandalone(ctx, ItemFilter{})
	f.must(err)
	single, err := f.service.GetItem(ctx, lecture.ID)
	f.must(err)
	if !reflect.DeepEqual(items[0], single) {
		t.Errorf("in the list %+v, alone %+v", items[0], single)
	}

	encoded, err := json.Marshal(uploads[1])
	f.must(err)
	var fields map[string]any
	f.must(json.Unmarshal(encoded, &fields))
	upload := fields["upload"].(map[string]any)
	for _, name := range []string{"asset_id", "filename", "size_bytes", "status", "percent", "before", "reason", "retryable", "mine", "resume", "url"} {
		if _, ok := upload[name]; !ok {
			t.Errorf("*upload* has no %s", name)
		}
		delete(upload, name)
	}
	if len(upload) != 0 || strings.Contains(string(encoded), second.StorageObjectKey) || strings.Contains(string(encoded), "UPLOADED") {
		t.Errorf("*upload* says more than the contract: %s", encoded)
	}
}
