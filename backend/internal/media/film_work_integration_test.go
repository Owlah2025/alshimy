//go:build integration

package media

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/queue"
)

// filmDouble stands for ffmpeg: it prepares films as slowly, or as badly, as a
// test wants, and remembers which ones it was given.
type filmDouble struct {
	mu      sync.Mutex
	given   []string
	cleaned []string
	work    func(ctx context.Context, object ObjectVersion, sink ProgressSink) error
}

func (d *filmDouble) Transcode(ctx context.Context, object ObjectVersion) (TranscodeResult, error) {
	return d.TranscodeWithProgress(ctx, object, nil)
}

func (d *filmDouble) TranscodeWithProgress(ctx context.Context, object ObjectVersion, sink ProgressSink) (TranscodeResult, error) {
	d.mu.Lock()
	d.given = append(d.given, object.AssetVersionID)
	work := d.work
	d.mu.Unlock()
	if work != nil {
		if err := work(ctx, object, sink); err != nil {
			return TranscodeResult{}, err
		}
	}
	return successfulAttemptProcessor(ctx, object)
}

func (d *filmDouble) CleanupAttempt(_ context.Context, versionID, _ string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cleaned = append(d.cleaned, versionID)
	return nil
}

func (d *filmDouble) order() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.given)
}

func (d *filmDouble) does(work func(context.Context, ObjectVersion, ProgressSink) error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.work = work
}

// filmRow is a row of films that were checked and wait to be prepared, and the
// worker that prepares them.
type filmRow struct {
	*filmLanes
	double *filmDouble
	worker *Worker
	full   bool
}

func newFilmRow(t *testing.T) *filmRow {
	t.Helper()
	r := &filmRow{filmLanes: newFilmLanes(t), double: &filmDouble{}}
	clearPendingMediaEvents(t, r.mediaFixture)
	r.worker = r.anotherWorker(t)
	return r
}

func (r *filmRow) anotherWorker(t *testing.T) *Worker {
	t.Helper()
	scanner, err := NewUnavailableScanner("films are not scanned")
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := NewScannerAdapter(scanner)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := NewWorker(WorkerOptions{
		DB: r.pool, Scanner: adapter, Process: r.double, Outbox: r.writer,
		Publisher: r.files, AudioProber: &fakeAudioProber{seconds: 3},
		// The general limit. No film may be held to it.
		ProcessingTimeout: time.Second,
		Room: func(int64) error {
			if r.full {
				return queue.ErrNotYet
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return worker
}

func (r *filmRow) film(t *testing.T) string {
	t.Helper()
	id := r.arrived(t, KindVideo, "video/mp4", trustedMP4())
	if claimed, err := r.service.VerifyPendingFilm(r.ctx); !claimed || err != nil {
		t.Fatalf("checking a film: %v %v", claimed, err)
	}
	r.wantState(t, id, StateValidated)
	return id
}

func (r *filmRow) films(t *testing.T, count int) []string {
	t.Helper()
	ids := make([]string, count)
	for index := range ids {
		ids[index] = r.film(t)
	}
	return ids
}

// job is the newest job that a film was given.
func (r *filmRow) job(t *testing.T, id string) string {
	t.Helper()
	var job string
	if err := r.pool.QueryRow(r.ctx, `
		SELECT safe_payload->>'operation_id' FROM outbox_events
		 WHERE event_type = 'media.transcode_requested' AND aggregate_id = $1::uuid
		 ORDER BY occurred_at DESC, id LIMIT 1`, id).Scan(&job); err != nil {
		t.Fatal(err)
	}
	return job
}

func (r *filmRow) jobs(t *testing.T, id string) int {
	t.Helper()
	return mediaEventCount(t, r.mediaFixture, "media.transcode_requested", id)
}

func (r *filmRow) prepare(t *testing.T, id string) error {
	t.Helper()
	return r.worker.Transcode(r.ctx, id, r.job(t, id))
}

// before is what an admin reads: how many films are prepared before this one.
func (r *filmRow) before(t *testing.T, ids ...string) []int {
	t.Helper()
	films, err := LoadFilms(r.ctx, r.pool, ids...)
	if err != nil {
		t.Fatal(err)
	}
	places := make([]int, len(ids))
	for index, id := range ids {
		progress := films[id].Progress(false)
		if progress.Before == nil {
			t.Fatalf("film %d is %s and not waiting", index, progress.Status)
		}
		places[index] = *progress.Before
	}
	return places
}

func (r *filmRow) wantBefore(t *testing.T, want []int, ids ...string) {
	t.Helper()
	if got := r.before(t, ids...); !slices.Equal(got, want) {
		t.Fatalf("films before = %v, want %v", got, want)
	}
}

func (r *filmRow) wantFailure(t *testing.T, id string, want failureCategory) {
	t.Helper()
	r.wantState(t, id, StateProcessFailed)
	var got string
	if err := r.pool.QueryRow(r.ctx, `SELECT last_failure_category FROM media_asset_versions WHERE id = $1::uuid`, id).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("the film failed with %s, want %s", got, want)
	}
}

// later moves everything that a clock decides about jobs and claims into the past.
func (r *filmRow) later(t *testing.T, minutes int) {
	t.Helper()
	tx, err := r.pool.Begin(r.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(r.ctx)
	// The rows of the outbox and of finished uploads never change on the site.
	if _, err := tx.Exec(r.ctx, `SET LOCAL session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`UPDATE media_asset_versions SET work_claimed_at = work_claimed_at - make_interval(mins => $1),
			work_lease_expires_at = work_lease_expires_at - make_interval(mins => $1) WHERE work_claim_token IS NOT NULL`,
		`UPDATE outbox_events SET occurred_at = occurred_at - make_interval(mins => $1), available_at = available_at - make_interval(mins => $1)`,
		`UPDATE upload_intents SET completed_at = completed_at - make_interval(mins => $1)`,
		`UPDATE media_outbox_dispatches SET dispatched_at = dispatched_at - make_interval(mins => $1)`,
	} {
		if _, err := tx.Exec(r.ctx, sql, minutes); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(r.ctx); err != nil {
		t.Fatal(err)
	}
}

func (r *filmRow) recover(t *testing.T, want int) {
	t.Helper()
	if got, err := r.worker.RecoverStale(r.ctx, 10); err != nil || got != want {
		t.Fatalf("recovered %d films (%v), want %d", got, err, want)
	}
}

func (r *filmRow) remove(t *testing.T, id string) {
	t.Helper()
	r.exec(t, `UPDATE media_assets SET retired_at = now() WHERE id = (SELECT logical_asset_id FROM media_asset_versions WHERE id = $1::uuid)`, id)
}

// inWork begins a film whose work goes on until finish is called, or until it is
// stopped. ended waits for that and gives what Transcode returned.
func (r *filmRow) inWork(t *testing.T, id string) (finish func(), ended func() error) {
	t.Helper()
	began, goOn := make(chan struct{}), make(chan struct{})
	r.double.does(func(ctx context.Context, _ ObjectVersion, _ ProgressSink) error {
		close(began)
		select {
		case <-goOn:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	done := make(chan error, 1)
	job := r.job(t, id)
	go func() { done <- r.worker.Transcode(r.ctx, id, job) }()
	select {
	case <-began:
	case err := <-done:
		t.Fatalf("the film was not begun: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("nobody began the film")
	}
	r.double.does(nil)
	finish = sync.OnceFunc(func() { close(goOn) })
	t.Cleanup(finish)
	return finish, func() error {
		t.Helper()
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("the work did not end")
			return nil
		}
	}
}

// FR-012: one film after the other, in the order in which they were checked,
// whichever job comes first.
func TestFilmsArePreparedOneAtATimeInTheirOrder(t *testing.T) {
	r := newFilmRow(t)
	films := r.films(t, 3)
	r.wantBefore(t, []int{0, 1, 2}, films...)
	if err := r.prepare(t, films[2]); !errors.Is(err, queue.ErrNotYet) {
		t.Fatalf("the third film first: %v", err)
	}
	finish, ended := r.inWork(t, films[0])
	r.wantBefore(t, []int{1, 2}, films[1], films[2])
	other := r.anotherWorker(t)
	for _, film := range films[1:] {
		if err := other.Transcode(r.ctx, film, r.job(t, film)); !errors.Is(err, queue.ErrNotYet) {
			t.Fatalf("a second film beside the first, in another worker: %v", err)
		}
	}
	finish()
	if err := ended(); err != nil {
		t.Fatal(err)
	}
	for _, film := range films[1:] {
		if err := r.prepare(t, film); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.double.order(); !slices.Equal(got, films) {
		t.Fatalf("prepared %v, want %v", got, films)
	}
}

// The job of a film that waits comes back in a minute, keeps its tries and is no
// failure, while sound goes its own way (FR-008, FR-012).
func TestTenWaitingFilmsStopNoSoundAndFillNoLog(t *testing.T) {
	r := newFilmRow(t)
	settings, err := config.LoadFrom(config.MapLookup(map[string]string{
		"APP_ENV": "development", "REDIS_ADDR": testRedisAddr,
		"S3_ENDPOINT": "http://localhost:9000", "S3_BUCKET": "unused", "S3_PUBLIC_BUCKET": "unused-too",
	}), config.MapSecretResolver{
		"DATABASE_URL": "postgres://unused:unused@localhost:5432/unused", "S3_ACCESS_KEY": "unused", "S3_SECRET_KEY": "unused",
	})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := queue.NewConnection(settings.Redis())
	if err != nil {
		t.Fatal(err)
	}
	client := connection.NewClient()
	t.Cleanup(func() { _ = client.Close() })
	inspector := asynq.NewInspector(asynq.RedisClientOpt{Addr: testRedisAddr})
	t.Cleanup(func() { _ = inspector.Close() })
	empty := func() {
		for _, name := range []string{queue.DefaultQueueName, queue.VideoQueueName} {
			_ = inspector.DeleteQueue(name, true)
		}
	}
	empty()
	t.Cleanup(empty)

	films := r.films(t, 11)
	began, goOn := make(chan struct{}, 20), make(chan struct{})
	r.double.does(func(ctx context.Context, _ ObjectVersion, _ ProgressSink) error {
		began <- struct{}{}
		select {
		case <-goOn:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})

	var mu sync.Mutex
	var written []string
	handler := asynq.ErrorHandlerFunc(func(_ context.Context, task *asynq.Task, err error) {
		mu.Lock()
		defer mu.Unlock()
		written = append(written, task.Type()+": "+err.Error())
	})
	mux := asynq.NewServeMux()
	if err := r.worker.Register(mux); err != nil {
		t.Fatal(err)
	}
	for _, server := range []*asynq.Server{
		connection.NewServer(queue.ServerOptions{ErrorHandler: handler}),
		connection.NewVideoServer(queue.ServerOptions{ErrorHandler: handler}, 1),
	} {
		if err := server.Start(mux); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(server.Shutdown)
	}
	dispatcher, err := NewDispatcher(r.pool, client, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	dispatch := func() {
		t.Helper()
		if _, err := dispatcher.DispatchPending(r.ctx, 50); err != nil {
			t.Fatal(err)
		}
	}
	eventually := func(what string, done func() bool) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); !done(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s did not happen", what)
			}
		}
	}
	dispatch()
	<-began
	mp3 := r.arrived(t, KindAudio, "audio/mpeg", trustedFixtureFile(t, "silent-3s.mp3"))
	if claimed, err := r.service.VerifyPendingMultipartUpload(r.ctx); !claimed || err != nil {
		t.Fatalf("checking the MP3: %v %v", claimed, err)
	}
	dispatch()
	eventually("the MP3", func() bool { return mediaState(t, r.pool, mp3) == StateReady })
	r.wantState(t, films[0], StateProcessing)

	// The one place is taken, so the others are still in the queue: none was tried.
	info, err := inspector.GetQueueInfo(queue.VideoQueueName)
	if err != nil {
		t.Fatal(err)
	}
	if info.Active != 1 || info.Pending != 10 {
		t.Fatalf("the queue of films has %d active and %d pending jobs, want 1 and 10", info.Active, info.Pending)
	}
	// A job that comes before its turn goes back.
	r.full = true
	close(goOn)
	eventually("sending ten jobs back", func() bool {
		waiting, err := inspector.ListRetryTasks(queue.VideoQueueName, asynq.PageSize(50))
		return err == nil && len(waiting) == 10
	})
	r.wantState(t, films[0], StateReady)
	waiting, err := inspector.ListRetryTasks(queue.VideoQueueName, asynq.PageSize(50))
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range waiting {
		if job.Retried != 0 || time.Until(job.NextProcessAt) > queue.NotYetDelay {
			t.Errorf("a waiting job lost %d tries and comes back at %s", job.Retried, job.NextProcessAt)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(written) != 0 {
		t.Errorf("waiting was written into the log: %s", strings.Join(written, "; "))
	}
}

// FR-013: the 12 hours begin with the work, and the general limit is not for films.
func TestTheClockOfAFilmStartsWithItsWork(t *testing.T) {
	r := newFilmRow(t)
	film := r.film(t)
	r.later(t, 20*60)
	r.double.does(func(ctx context.Context, _ ObjectVersion, _ ProgressSink) error {
		deadline, ok := ctx.Deadline()
		if left := time.Until(deadline); !ok || left < filmTimeLimit-time.Minute || left > filmTimeLimit {
			t.Errorf("the film has %s, want 12 hours", left)
		}
		// Longer than the general limit of this worker.
		time.Sleep(1200 * time.Millisecond)
		return ctx.Err()
	})
	payload := `{"asset_version_id":"` + film + `","operation_id":"` + r.job(t, film) + `"}`
	if err := r.worker.handleTranscodeTask(r.ctx, asynq.NewTask(queue.TypeMediaTranscode, []byte(payload))); err != nil {
		t.Fatal(err)
	}
	r.wantState(t, film, StateReady)
}

func TestTheClaimOnAFilmIsRenewedAndALateWorkerIsRefused(t *testing.T) {
	r := newFilmRow(t)
	r.worker.films.renewal = 10 * time.Millisecond
	film := r.film(t)
	_, ended := r.inWork(t, film)
	left := func() (seconds float64) {
		if err := r.pool.QueryRow(r.ctx, `SELECT extract(epoch FROM work_lease_expires_at - now())::float8 FROM media_asset_versions WHERE id = $1::uuid`, film).Scan(&seconds); err != nil {
			t.Fatal(err)
		}
		return seconds
	}
	r.exec(t, `UPDATE media_asset_versions SET work_lease_expires_at = now() + interval '5 seconds' WHERE id = $1::uuid`, film)
	for deadline := time.Now().Add(5 * time.Second); left() < 170; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("nobody renewed the claim")
		}
	}
	// Another worker has the film: this one stops at its next renewal and writes nothing.
	r.exec(t, `UPDATE media_asset_versions SET work_claim_token = 'other', processing_attempt_token = 'other' WHERE id = $1::uuid`, film)
	if err := ended(); err != nil {
		t.Fatalf("losing a film is no error of the job: %v", err)
	}
	r.wantState(t, film, StateProcessing)
	if got := processingAttemptRows(t, r.mediaFixture, film); got != 0 {
		t.Fatalf("a worker that lost its film wrote %d tries", got)
	}
}

// SC-009: the worker is killed in the middle, and two more films wait.
func TestAFilmThatWasCutOffIsTheNextOne(t *testing.T) {
	r := newFilmRow(t)
	films := r.films(t, 3)
	first := r.job(t, films[0])
	if _, claimed, err := r.worker.beginTranscode(r.ctx, films[0], first); !claimed || err != nil {
		t.Fatalf("beginning: %v %v", claimed, err)
	}
	// Its old job comes back while the dead worker's claim still lives.
	if err := r.worker.Transcode(r.ctx, films[0], first); err != nil {
		t.Fatal(err)
	}
	r.recover(t, 0)
	r.later(t, 3)
	r.exec(t, `UPDATE media_asset_versions SET work_lease_expires_at = work_lease_expires_at - interval '1 second' WHERE work_claim_token IS NOT NULL`)
	// Nobody takes its place before the recovery has seen it.
	if err := r.prepare(t, films[1]); !errors.Is(err, queue.ErrNotYet) {
		t.Fatalf("the second film took the place: %v", err)
	}
	r.recover(t, 1)
	r.wantBefore(t, []int{0, 1, 2}, films...)
	if err := r.prepare(t, films[1]); !errors.Is(err, queue.ErrNotYet) {
		t.Fatalf("the second film went before the one that was cut off: %v", err)
	}
	var wait time.Duration
	if err := r.pool.QueryRow(r.ctx, `SELECT max(available_at) - now() FROM outbox_events WHERE aggregate_id = $1::uuid`, films[0]).Scan(&wait); err != nil {
		t.Fatal(err)
	}
	if total := filmClaimLease + filmClaimRenewal + wait; total > 5*time.Minute {
		t.Fatalf("the film starts again after %s", total)
	}
	if err := r.prepare(t, films[0]); err != nil {
		t.Fatal(err)
	}
	r.wantState(t, films[0], StateReady)
}

func TestThreeCutTriesAndTheFilmHasFailed(t *testing.T) {
	r := newFilmRow(t)
	film := r.film(t)
	for try := 1; try <= MaxWorkAttempts; try++ {
		if _, claimed, err := r.worker.beginTranscode(r.ctx, film, r.job(t, film)); !claimed || err != nil {
			t.Fatalf("try %d: %v %v", try, claimed, err)
		}
		r.later(t, 4)
		r.recover(t, 1)
	}
	r.wantFailure(t, film, failureWorkerInterrupted)
	if got := r.jobs(t, film); got != MaxWorkAttempts {
		t.Fatalf("the film got %d jobs, want %d", got, MaxWorkAttempts)
	}
}

// FR-014 in the row: a film that waits for room stays the first.
func TestAFilmThatWaitsForRoomKeepsItsPlace(t *testing.T) {
	r := newFilmRow(t)
	films := r.films(t, 3)
	r.full = true
	for range 6 {
		for _, film := range films {
			if err := r.prepare(t, film); !errors.Is(err, queue.ErrNotYet) {
				t.Fatalf("without room: %v", err)
			}
		}
		r.later(t, 10)
		if again, err := r.worker.ReissueLostFilm(r.ctx); again || err != nil {
			t.Fatalf("a film that waits for room got another job: %v %v", again, err)
		}
		r.wantBefore(t, []int{0, 1, 2}, films...)
	}
	var tries int
	if err := r.pool.QueryRow(r.ctx, `SELECT sum(processing_attempt_count) FROM media_asset_versions`).Scan(&tries); err != nil || tries != 0 {
		t.Fatalf("waiting cost %d tries (%v)", tries, err)
	}
	r.full = false
	for _, film := range films {
		if err := r.prepare(t, film); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.double.order(); !slices.Equal(got, films) {
		t.Fatalf("prepared %v, want %v", got, films)
	}
}

func TestALostJobIsGivenOutAgain(t *testing.T) {
	r := newFilmRow(t)
	films := r.films(t, 2)
	clearPendingMediaEvents(t, r.mediaFixture)
	reissued := func(want bool) {
		t.Helper()
		if got, err := r.worker.ReissueLostFilm(r.ctx); got != want || err != nil {
			t.Fatalf("a new job: %v %v, want %v", got, err, want)
		}
	}
	reissued(false)
	r.later(t, 9)
	reissued(false)
	r.later(t, 2)
	reissued(true)
	reissued(false)
	if first, second := r.jobs(t, films[0]), r.jobs(t, films[1]); first != 2 || second != 1 {
		t.Fatalf("the films have %d and %d jobs, want 2 and 1", first, second)
	}
	r.wantBefore(t, []int{0, 1}, films...)

	// Two jobs for one film do no harm: the second finds it done.
	var both []string
	if err := r.pool.QueryRow(r.ctx, `SELECT array_agg(id::text ORDER BY occurred_at) FROM outbox_events
		WHERE event_type = 'media.transcode_requested' AND aggregate_id = $1::uuid`, films[0]).Scan(&both); err != nil {
		t.Fatal(err)
	}
	r.worker.films.lease = time.Hour
	finish, ended := r.inWork(t, films[0])
	r.later(t, 11)
	reissued(false) // a film is being prepared
	finish()
	if err := ended(); err != nil {
		t.Fatal(err)
	}
	for _, job := range both {
		if err := r.worker.Transcode(r.ctx, films[0], job); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.double.order(); !slices.Equal(got, films[:1]) {
		t.Fatalf("prepared %v, want the first film once", got)
	}
	// Between two films the search changes nothing about the order.
	reissued(true)
	r.wantBefore(t, []int{0}, films[1])
}

func TestAFilmWithoutProgressStopsAtOnceAndSaysSo(t *testing.T) {
	r := newFilmRow(t)
	r.worker.films.stalled = 100 * time.Millisecond
	film := r.film(t)
	r.double.does(func(ctx context.Context, _ ObjectVersion, sink ProgressSink) error {
		// Slow, and moving: five times as long as nothing may move.
		for range 10 {
			time.Sleep(50 * time.Millisecond)
			sink.Progress(ctx, StageTranscoding, 1)
		}
		if ctx.Err() != nil {
			t.Error("a film that moves was stopped")
		}
		<-ctx.Done()
		return ctx.Err()
	})
	if err := r.prepare(t, film); !errors.Is(err, ErrFilmStalled) {
		t.Fatalf("the film ended with %v", err)
	}
	r.wantFailure(t, film, failureVideoStalled)
	if got := r.jobs(t, film); got != 1 {
		t.Fatalf("the film got %d jobs, want no other", got)
	}
	if !slices.Equal(r.double.cleaned, []string{film}) {
		t.Fatalf("the folders of %v were taken away", r.double.cleaned)
	}
}

func TestAFilmThatTakesTooLongSaysSo(t *testing.T) {
	r := newFilmRow(t)
	r.worker.films.total = 50 * time.Millisecond
	film := r.film(t)
	r.double.does(func(ctx context.Context, _ ObjectVersion, _ ProgressSink) error {
		<-ctx.Done()
		return errors.New("signal: killed")
	})
	if err := r.prepare(t, film); !errors.Is(err, ErrProcessTimeout) {
		t.Fatalf("the film ended with %v", err)
	}
	r.wantFailure(t, film, failureProcessTimeout)
}

// FR-011: what is removed is never prepared, and the next one starts.
func TestARemovedFilmLeavesTheRow(t *testing.T) {
	r := newFilmRow(t)
	r.worker.films.renewal = 10 * time.Millisecond
	films := r.films(t, 4)
	job := r.job(t, films[0])
	r.remove(t, films[0])
	r.wantBefore(t, []int{0, 1, 2}, films[1:]...)
	if err := r.worker.Transcode(r.ctx, films[0], job); err != nil {
		t.Fatal(err)
	}

	_, ended := r.inWork(t, films[1])
	r.remove(t, films[1])
	r.wantBefore(t, []int{0, 1}, films[2:]...)
	if err := ended(); err != nil {
		t.Fatalf("a film that was removed is no failure: %v", err)
	}
	r.wantState(t, films[1], StateProcessing)
	if !slices.Equal(r.double.cleaned, []string{films[1]}) {
		t.Fatalf("the folders of %v were taken away", r.double.cleaned)
	}
	r.later(t, 15)
	r.recover(t, 0)
	if got := r.jobs(t, films[1]); got != 1 {
		t.Fatalf("a removed film got %d jobs", got)
	}

	// Removed in the last moment, when its files are stored.
	r.worker.films.renewal = time.Hour
	r.double.does(func(context.Context, ObjectVersion, ProgressSink) error {
		r.remove(t, films[2])
		return nil
	})
	if err := r.prepare(t, films[2]); err != nil {
		t.Fatal(err)
	}
	r.wantState(t, films[2], StateProcessing)
	r.double.does(nil)
	if err := r.prepare(t, films[3]); err != nil {
		t.Fatal(err)
	}
	r.wantState(t, films[3], StateReady)
	if got := r.double.order(); !slices.Equal(got, films[1:]) {
		t.Fatalf("prepared %v, want %v", got, films[1:])
	}
}

// Research R4: without the value of the first check there is nothing to compare
// the original with.
func TestAFilmWithoutItsChecksumIsRefused(t *testing.T) {
	r := newFilmRow(t)
	film := r.film(t)
	r.double.does(func(_ context.Context, object ObjectVersion, _ ProgressSink) error {
		if len(object.ExpectedSHA256Hex) != 64 {
			t.Errorf("the original came without its checksum")
		}
		return errors.New("enough")
	})
	version, claimed, err := r.worker.beginTranscode(r.ctx, film, uuid.NewString())
	if !claimed || err != nil {
		t.Fatalf("claiming: %v %v", claimed, err)
	}
	version.Object.ExpectedSHA256Hex = ""
	if err := r.worker.prepareFilm(r.ctx, version, version.Object.ProcessingOperationID); !errors.Is(err, ErrOriginalChanged) {
		t.Fatalf("a film without a checksum: %v", err)
	}
	r.wantFailure(t, film, failureOriginalChanged)
	if len(r.double.order()) != 0 {
		t.Fatal("the film was fetched")
	}
}

// A release stops the worker: the film ends at once, takes its folder away and
// begins again after its claim has run out.
func TestTheEndOfTheWorkerLeavesTheFilmToTheRecovery(t *testing.T) {
	r := newFilmRow(t)
	film := r.film(t)
	r.double.does(func(ctx context.Context, _ ObjectVersion, _ ProgressSink) error {
		r.worker.EndFilms()
		<-ctx.Done()
		return ctx.Err()
	})
	if err := r.prepare(t, film); err != nil {
		t.Fatalf("the end of the worker is no failure: %v", err)
	}
	r.wantState(t, film, StateProcessing)
	if !slices.Equal(r.double.cleaned, []string{film}) {
		t.Fatalf("the folders of %v were taken away", r.double.cleaned)
	}
	r.later(t, 4)
	r.worker = r.anotherWorker(t)
	r.recover(t, 1)
	r.double.does(nil)
	if err := r.prepare(t, film); err != nil {
		t.Fatal(err)
	}
	r.wantState(t, film, StateReady)
}
