//go:build integration

package content

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// preparer is the worker's ffmpeg. It makes nothing and says how the film came
// out: two levels, 61.4 seconds, with its sound or silent.
type preparer struct{ silent bool }

func (p preparer) Transcode(_ context.Context, original media.ObjectVersion) (media.TranscodeResult, error) {
	folder := media.ProcessingOutputPrefix(original.AssetVersionID, original.ProcessingOperationID)
	result := media.TranscodeResult{
		OutputPrefix: folder, PublicKey: folder + "/master.m3u8", TrustedDurationMS: 61_400, ExpectedRenditions: []string{"720p", "480p"},
		Renditions: []media.Rendition{
			{Name: "720p", StorageObjectKey: folder + "/720p/playlist.m3u8", Width: 1280, Height: 720, BitrateKbps: 1500, DurationMS: 61_400},
			{Name: "480p", StorageObjectKey: folder + "/480p/playlist.m3u8", Width: 854, Height: 480, BitrateKbps: 700, DurationMS: 61_400},
		},
	}
	if !p.silent {
		result.SoundKey, result.SoundSizeBytes = folder+"/sound.mp3", 491_200
	}
	return result, nil
}

// ready brings a film to the end of its preparation, through the site's own
// upload and worker.
func (f *filmFixture) ready(actor Actor, itemID string, silent bool) string {
	f.Helper()
	sent := f.mustBegin(actor, itemID, uuid.NewString())
	f.arrive(sent)
	worker, err := media.NewWorker(media.WorkerOptions{DB: f.pool, Scanner: f.scanner, Process: preparer{silent}, Outbox: f.outbox})
	f.must(err)
	f.must(worker.Transcode(f.ctx, sent.AssetVersionID, uuid.NewString()))
	return sent.AssetVersionID
}

func (f *filmFixture) move() {
	f.Helper()
	f.must(f.service.MoveReadyFilms(f.ctx))
}

func (f *filmFixture) item(id string) Item {
	f.Helper()
	item, err := f.service.GetItem(SeenBy(f.ctx, f.actor.AccountID), id)
	f.must(err)
	return item
}

func (f *filmFixture) wantFilm(itemID, filmID string) Item {
	f.Helper()
	item := f.item(itemID)
	if item.VideoSource != "r2" || item.OwnVideo == nil || item.OwnVideo.AssetID != filmID || item.VideoUpload != nil || item.YouTubeURL != nil {
		f.Fatalf("the lesson shows %s %+v and waits for %+v, want the film %s", item.VideoSource, item.OwnVideo, item.VideoUpload, filmID)
	}
	return item
}

// wantAsked: the film is ready and waits for an admin's yes, and visitors see
// what they saw.
func (f *filmFixture) wantAsked(itemID, filmID string) *VideoUpload {
	f.Helper()
	f.move()
	upload := f.wantStatus(itemID, media.FilmNoSound)
	if upload.AssetID != filmID || upload.URL == nil {
		f.Fatalf("the question is about %+v, want the film %s", upload, filmID)
	}
	return upload
}

const (
	firstLink  = "https://youtu.be/testvid0001"
	firstVideo = "https://www.youtube.com/watch?v=testvid0001"
)

// withVideo is a lesson with a video of YouTube in one of its states.
func (f *filmFixture) withVideo(series Series, number int, state State) Item {
	f.Helper()
	input := lessonInput(number)
	input.VideoSource, input.YouTubeURL = Some("youtube"), Some(firstLink)
	item, err := f.service.CreateLesson(f.ctx, f.actor, series.ID, input)
	f.must(err)
	return f.reach(item, state)
}

func (f *filmFixture) reach(item Item, state State) Item {
	f.Helper()
	var steps []State
	switch state {
	case StatePublished:
		steps = []State{StatePublished}
	case StateHidden:
		steps = []State{StatePublished, StateHidden}
	}
	for _, step := range steps {
		var err error
		item, err = f.service.SetItemState(f.ctx, f.actor, item.ID, item.Version, step)
		f.must(err)
	}
	return item
}

// FR-020, FR-021, FR-023: a film that is ready becomes the lesson's video, on a
// draft and on what visitors see, and nothing about that is an edit.
func TestAReadyFilmBecomesTheVideoOfItsLesson(t *testing.T) {
	f := newFilmFixture(t)
	category := f.category("فقه")
	series := f.series("سلسلة", category)
	types, err := f.service.ListTerms(f.ctx, ItemTypes)
	f.must(err)
	lecture, err := f.service.CreateStandalone(f.ctx, f.actor, ItemInput{
		Title: Some("درس تجريبي مفرد"), RecordedAt: Some("2026-12-14"), ItemTypeID: Some(types[0].ID), CategoryID: Some(category.ID),
	})
	f.must(err)
	for name, before := range map[string]Item{
		"a draft":                          f.withVideo(series, 1, StateDraft),
		"a published lesson":               f.withVideo(series, 2, StatePublished),
		"a hidden lesson":                  f.withVideo(series, 3, StateHidden),
		"a draft that had nothing":         f.lesson(series, 4),
		"a lecture that stands for itself": lecture,
	} {
		filmID := f.ready(f.second, before.ID, false)
		if waiting := f.item(before.ID); waiting.VideoUpload.Status != media.FilmPreparing || *waiting.VideoUpload.Percent != 100 || waiting.VideoSource != before.VideoSource {
			t.Fatalf("%s: before the move it reads %+v", name, waiting)
		}
		f.move()
		after := f.wantFilm(before.ID, filmID)
		if after.Version != before.Version || after.State != before.State || value(after.HiddenReason) != value(before.HiddenReason) || after.DurationSec != nil {
			t.Errorf("%s: the move changed %+v into %+v", name, before, after)
		}
		if after.UpdatedAt.After(before.UpdatedAt) != (before.State == StatePublished) {
			t.Errorf("%s: updated at %s, before %s", name, after.UpdatedAt, before.UpdatedAt)
		}
		if value(after.PreviousYouTubeURL) != value(before.YouTubeURL) || value(after.Sound) != "video" {
			t.Errorf("%s: the link before is %q, the sound %q", name, value(after.PreviousYouTubeURL), value(after.Sound))
		}
		film := after.OwnVideo
		if !reflect.DeepEqual(film.Levels, []string{"720", "480"}) || film.DurationSec != 61 || film.SoundURL == nil || film.OriginalGoesOn == nil {
			t.Errorf("%s: the film reads %+v", name, film)
		}

		var actor, details string
		f.must(f.pool.QueryRow(f.ctx, `SELECT actor_role || ' ' || actor_descriptor || ' ' || reason || ' ' || target_type, metadata::text FROM audit_events
			WHERE action = 'VIDEO_READY' AND target_id = $1 AND actor_account_id IS NULL`, before.ID).Scan(&actor, &details))
		if want := "SYSTEM own-video The film is ready " + before.target(); actor != want {
			t.Errorf("%s: the audit log names %q, want %q", name, actor, want)
		}
		var logged map[string]any
		f.must(json.Unmarshal([]byte(details), &logged))
		if logged["uploaded_by"] != f.second.AccountID || logged["title"] != before.Title || logged["asset_id"] != filmID || strings.Contains(details, "media/") {
			t.Errorf("%s: the audit event says %s", name, details)
		}

		// The form that was open all the time saves, and the length of the film is
		// not taken for the one of a sound file.
		saved, err := f.service.UpdateItem(f.ctx, f.actor, before.ID, before.Version, ItemInput{Title: Some("عنوان آخر")})
		f.must(err)
		var seconds *int
		f.must(f.pool.QueryRow(f.ctx, `SELECT duration_sec FROM items WHERE id = $1::uuid`, before.ID).Scan(&seconds))
		if saved.OwnVideo == nil || saved.OwnVideo.AssetID != filmID || seconds != nil {
			t.Errorf("%s: saving left %+v and %v seconds", name, saved.OwnVideo, seconds)
		}
		// It knew nothing of the film, so it cannot take it away unseen.
		for change, input := range map[string]ItemInput{
			"no video": {VideoSource: Some("none")}, "YouTube": {VideoSource: Some("youtube"), YouTubeURL: Some(firstLink)},
			"another link": {YouTubeURL: Some("https://youtu.be/testvid0002")},
		} {
			if _, err := f.service.UpdateItem(f.ctx, f.actor, before.ID, saved.Version, input); err != ErrEditConflict {
				t.Errorf("%s: %s from a form that does not know the film: %v", name, change, err)
			}
		}
		_, err = f.service.ReviewVideo(f.ctx, f.actor, before.ID, saved.Version, DecideAudioOnly)
		f.wantField(err, "decision", CodeInvalid)

		// A second film takes the place of the first. The link before stays.
		second := f.ready(f.actor, before.ID, false)
		if !f.retired(filmID) {
			f.wantFilmBeside(before.ID, filmID, second)
		} else {
			t.Errorf("%s: the film was retired before the next one was ready", name)
		}
		f.move()
		again := f.wantFilm(before.ID, second)
		if !f.retired(filmID) || f.retired(second) || value(again.PreviousYouTubeURL) != value(before.YouTubeURL) {
			t.Errorf("%s: after the second film: %+v", name, again)
		}
		f.move()
		if f.item(before.ID).UpdatedAt != again.UpdatedAt {
			t.Errorf("%s: a run with nothing to do changed the lesson", name)
		}
	}
}

// wantFilmBeside: the lesson shows the one film while the next is on its way.
func (f *filmFixture) wantFilmBeside(itemID, shown, next string) {
	f.Helper()
	item := f.item(itemID)
	if item.OwnVideo == nil || item.OwnVideo.AssetID != shown || item.VideoUpload == nil || item.VideoUpload.AssetID != next {
		f.Fatalf("the lesson shows %+v and waits for %+v", item.OwnVideo, item.VideoUpload)
	}
}

// The marks of 004 end with our film, also those that came while it was
// prepared, or the database refuses the move for exactly these lessons.
func TestOurFilmEndsWhatWasSaidAboutTheVideoOfYouTube(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	hidden := `UPDATE items SET state = 'hidden', hidden_reason = 'removed_from_youtube', review_reason = 'video_gone', video_gone = true, locally_edited = false WHERE id = $1::uuid`
	number := 0
	for name, test := range map[string]struct {
		state State
		marks string
		after State
	}{
		"hidden, because the video is gone": {StatePublished, hidden, StateHidden},
		"a draft whose video is gone":       {StateDraft, `UPDATE items SET review_reason = 'video_gone', video_gone = true, locally_edited = false WHERE id = $1::uuid`, StateDraft},
		"published, not to be embedded":     {StatePublished, `UPDATE items SET review_reason = 'not_embeddable', locally_edited = false WHERE id = $1::uuid`, StatePublished},
	} {
		for _, meanwhile := range []bool{false, true} {
			number++
			lesson := f.withVideo(series, number, test.state)
			if !meanwhile {
				f.exec(test.marks, lesson.ID)
			}
			filmID := f.ready(f.actor, lesson.ID, false)
			if meanwhile {
				f.exec(test.marks, lesson.ID)
			}
			f.move()
			after := f.wantFilm(lesson.ID, filmID)
			if got := f.marks(lesson.ID); got != (marks{edited: true}) || after.State != test.after || value(after.PreviousYouTubeURL) != firstVideo {
				t.Errorf("%s, marked meanwhile %t: %+v, %s, before %q", name, meanwhile, got, after.State, value(after.PreviousYouTubeURL))
			}
			if test.after == StateHidden {
				if value(after.HiddenReason) != HiddenRemoved {
					t.Errorf("%s: hidden for %q", name, value(after.HiddenReason))
				}
				if _, err := f.service.SetItemState(f.ctx, f.actor, lesson.ID, after.Version, StatePublished); err != nil {
					t.Errorf("%s: publishing it with our film: %v", name, err)
				}
			}
		}
	}
}

// FR-019: a film without any sound takes nothing from the visitors of a lesson
// that was published once. An admin is asked, whatever happens to the lesson
// meanwhile, and only their yes is an answer.
func TestAFilmWithoutSoundWaitsForAYes(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	sound := func(number int) Item {
		input := lessonInput(number)
		input.AudioAssetID = Some(f.file("AUDIO"))
		item, err := f.service.CreateLesson(f.ctx, f.actor, series.ID, input)
		f.must(err)
		return item
	}
	ours := func(number int) Item {
		lesson := f.lesson(series, number)
		f.ready(f.actor, lesson.ID, false)
		f.move()
		return f.reach(f.item(lesson.ID), StatePublished)
	}
	for name, before := range map[string]Item{
		"with a video of YouTube": f.withVideo(series, 1, StatePublished),
		"with sound only":         f.reach(sound(2), StatePublished),
		"with a film of ours":     ours(3),
		"hidden by an admin":      f.withVideo(series, 4, StateHidden),
	} {
		filmID := f.ready(f.second, before.ID, true)
		for range 3 {
			f.wantAsked(before.ID, filmID)
		}
		shown := f.item(before.ID)
		if shown.VideoSource != before.VideoSource || value(shown.YouTubeURL) != value(before.YouTubeURL) || value(shown.Sound) != value(before.Sound) ||
			!reflect.DeepEqual(shown.OwnVideo, before.OwnVideo) || !shown.UpdatedAt.Equal(before.UpdatedAt) {
			t.Fatalf("%s: visitors saw %+v and see %+v", name, before, shown)
		}

		accepted, err := f.service.AcceptVideoUpload(f.ctx, f.second, before.ID, filmID)
		f.must(err)
		f.wantFilm(before.ID, filmID)
		if accepted.State != before.State || accepted.Version != before.Version || accepted.OwnVideo.SoundURL != nil {
			t.Errorf("%s: after the yes: %+v", name, accepted)
		}
		if before.OwnVideo != nil && !f.retired(before.OwnVideo.AssetID) {
			t.Errorf("%s: the film before is still in use", name)
		}
		again, err := f.service.AcceptVideoUpload(f.ctx, f.actor, before.ID, filmID)
		f.must(err)
		if !again.UpdatedAt.Equal(accepted.UpdatedAt) {
			t.Errorf("%s: a second yes changed the lesson", name)
		}
		var yeses int
		var who string
		f.must(f.pool.QueryRow(f.ctx, `SELECT count(*), min(actor_account_id::text) FROM audit_events
			WHERE action = 'VIDEO_READY' AND target_id = $1 AND metadata->>'asset_id' = $2`, before.ID, filmID).Scan(&yeses, &who))
		if yeses != 1 || who != f.second.AccountID {
			t.Errorf("%s: %d moves by %s", name, yeses, who)
		}
	}

	// Never published: nobody loses anything, so nobody is asked.
	draft := f.withVideo(series, 10, StateDraft)
	silent := f.ready(f.actor, draft.ID, true)
	f.move()
	if after := f.wantFilm(draft.ID, silent); after.Sound != nil {
		t.Errorf("a silent film has the sound %q", *after.Sound)
	}
}

// Neither hiding a lesson nor publishing it again is a yes, also by way of a
// draft and when the daily check hides it.
func TestHidingALessonIsNoYesToASilentFilm(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	lesson := f.withVideo(series, 1, StatePublished)
	filmID := f.ready(f.actor, lesson.ID, true)
	f.wantAsked(lesson.ID, filmID)
	for _, to := range []State{StateHidden, StatePublished, StateHidden, StateDraft, StatePublished} {
		var err error
		lesson, err = f.service.SetItemState(f.ctx, f.actor, lesson.ID, lesson.Version, to)
		f.must(err)
		f.wantAsked(lesson.ID, filmID)
	}
	f.exec(`UPDATE items SET state = 'hidden', hidden_reason = 'removed_from_youtube', review_reason = 'video_gone', video_gone = true WHERE id = $1::uuid`, lesson.ID)
	f.wantAsked(lesson.ID, filmID)
	if seen := f.item(lesson.ID); value(seen.YouTubeURL) != firstVideo {
		t.Fatalf("visitors see %+v", seen)
	}
	accepted, err := f.service.AcceptVideoUpload(f.ctx, f.actor, lesson.ID, filmID)
	f.must(err)
	if accepted.State != StateHidden || f.marks(lesson.ID).gone {
		t.Errorf("after the yes the lesson is %s", accepted.State)
	}
}

func TestAYesThatComesTooEarlyOrTooLate(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	lesson := f.withVideo(series, 1, StatePublished)
	yes := func(itemID, filmID string) error {
		_, err := f.service.AcceptVideoUpload(f.ctx, f.actor, itemID, filmID)
		return err
	}
	sent := f.mustBegin(f.actor, lesson.ID, "on its way")
	f.want(yes(lesson.ID, sent.AssetVersionID), ErrStateTransition)
	f.arrive(sent)
	f.want(yes(lesson.ID, sent.AssetVersionID), ErrStateTransition)
	f.must(f.service.RemoveVideoUpload(f.ctx, f.actor, lesson.ID, sent.AssetVersionID))
	f.want(yes(lesson.ID, sent.AssetVersionID), ErrEditConflict)

	// «شيل» is the no: the film is out of use and the lesson as it was.
	refused := f.ready(f.actor, lesson.ID, true)
	f.wantAsked(lesson.ID, refused)
	f.must(f.service.RemoveVideoUpload(f.ctx, f.second, lesson.ID, refused))
	f.want(yes(lesson.ID, refused), ErrEditConflict)
	// So is another file.
	replaced := f.ready(f.actor, lesson.ID, true)
	next := f.mustBegin(f.second, lesson.ID, "next")
	f.want(yes(lesson.ID, replaced), ErrEditConflict)
	if !f.retired(refused) || !f.retired(replaced) || f.retired(next.AssetVersionID) {
		t.Error("the wrong films are out of use")
	}
	if seen := f.item(lesson.ID); value(seen.YouTubeURL) != firstVideo || seen.OwnVideo != nil {
		t.Errorf("visitors see %+v", seen)
	}

	other := f.withVideo(series, 2, StatePublished)
	theirs := f.ready(f.actor, other.ID, true)
	f.want(yes(lesson.ID, theirs), ErrEditConflict)
	f.wantAsked(other.ID, theirs)
	for _, ids := range [][2]string{{uuid.NewString(), theirs}, {"x", theirs}, {other.ID, "x"}} {
		f.want(yes(ids[0], ids[1]), ErrNotFound)
	}
	f.must(f.service.DeleteItem(f.ctx, f.actor, other.ID, other.Version))
	f.want(yes(other.ID, theirs), ErrNotFound)
}

// duringTheMove changes a lesson in the moment in which the loop has chosen it
// and waits for whoever holds it.
func (f *filmFixture) duringTheMove(itemID string, change func(pgx.Tx) error) {
	f.Helper()
	tx, err := f.pool.Begin(f.ctx)
	f.must(err)
	defer func() { _ = tx.Rollback(f.ctx) }()
	_, err = tx.Exec(f.ctx, `SELECT 1 FROM items WHERE id = $1::uuid FOR UPDATE`, itemID)
	f.must(err)
	moved := make(chan error, 1)
	go func() { moved <- f.service.MoveReadyFilms(f.ctx) }()
	for until := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var waits bool
		f.must(f.pool.QueryRow(f.ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&waits))
		if waits {
			break
		}
		if time.Now().After(until) {
			f.Fatal("the loop does not wait for the lesson")
		}
	}
	f.must(change(tx))
	f.must(tx.Commit(f.ctx))
	f.must(<-moved)
}

// What happens to a lesson in the very moment of the move comes first.
func TestALessonThatChangesDuringTheMove(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))

	published := f.withVideo(series, 1, StateDraft)
	silent := f.ready(f.actor, published.ID, true)
	f.duringTheMove(published.ID, func(tx pgx.Tx) error { return setState(f.ctx, tx, "items", published.ID, StatePublished, f.actor) })
	f.wantAsked(published.ID, silent)
	f.must(f.service.RemoveVideoUpload(f.ctx, f.actor, published.ID, silent))

	replaced := f.withVideo(series, 2, StatePublished)
	first := f.ready(f.actor, replaced.ID, false)
	f.duringTheMove(replaced.ID, func(tx pgx.Tx) error { return f.service.dropPendingVideos(f.ctx, tx, replaced.ID) })
	if seen := f.item(replaced.ID); seen.OwnVideo != nil || value(seen.YouTubeURL) != firstVideo || !f.retired(first) {
		t.Errorf("a film that was removed is in the lesson: %+v", seen)
	}

	deleted := f.withVideo(series, 3, StatePublished)
	f.ready(f.actor, deleted.ID, false)
	f.duringTheMove(deleted.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE items SET deleted_at = now(), deleted_by = $2::uuid WHERE id = $1::uuid`, deleted.ID, f.actor.AccountID)
		return err
	})
	var source string
	f.must(f.pool.QueryRow(f.ctx, `SELECT video_source FROM items WHERE id = $1::uuid`, deleted.ID).Scan(&source))
	if source != "youtube" {
		t.Errorf("a deleted lesson got %s", source)
	}
}

// Two workers, as during a release, move a film once.
func TestTwoWorkersMoveAFilmOnce(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	var films, lessons []string
	for number := 1; number <= 3; number++ {
		lesson := f.withVideo(series, number, StatePublished)
		lessons, films = append(lessons, lesson.ID), append(films, f.ready(f.actor, lesson.ID, false))
	}
	done := make(chan error, 4)
	for range cap(done) {
		go func() { done <- f.service.MoveReadyFilms(f.ctx) }()
	}
	for range cap(done) {
		f.must(<-done)
	}
	for n, lesson := range lessons {
		f.wantFilm(lesson, films[n])
	}
	var moves int
	f.must(f.pool.QueryRow(f.ctx, `SELECT count(*) FROM audit_events WHERE action = 'VIDEO_READY'`).Scan(&moves))
	if moves != len(films) {
		t.Errorf("%d moves for %d films", moves, len(films))
	}
}
