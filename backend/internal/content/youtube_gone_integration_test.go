//go:build integration

package content

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/youtube"
	"github.com/Owlah2025/alshimy/backend/internal/youtube/youtubetest"
)

const (
	published = "published - - false"
	hidden    = "hidden removed_from_youtube video_gone true"
	isBack    = "hidden removed_from_youtube video_back false"
)

// status is "state reason mark dealt-with" of a lesson or lecture.
func (f *syncFixture) status(id string) (status string) {
	f.Helper()
	f.must(f.pool.QueryRow(f.ctx, `SELECT concat_ws(' ', state, COALESCE(hidden_reason, '-'), COALESCE(review_reason, '-'), video_gone::text)
		FROM items WHERE id = $1::uuid`, id).Scan(&status))
	return status
}

func (f *syncFixture) wantStatus(when, id, want string) {
	f.Helper()
	if got := f.status(id); got != want {
		f.Errorf("%s: %q, want %q", when, got, want)
	}
}

func (f *syncFixture) press() SyncResult {
	f.Helper()
	result, err := f.service.SyncSeries(f.ctx, f.actor, f.id)
	f.must(err)
	return result
}

// looks lets the daily check run until nothing is due, as the worker does.
func (f *syncFixture) looks() {
	f.Helper()
	for {
		asked, err := f.service.CheckVideos(f.ctx)
		f.must(err)
		if asked == 0 {
			return
		}
	}
}

// days lets the worker run for some days, one look every hour.
func (f *syncFixture) days(n int) {
	f.Helper()
	for range n * 24 {
		f.clock = f.clock.Add(time.Hour)
		_, err := f.service.SyncDue(f.ctx)
		f.must(err)
		f.looks()
	}
}

func (f *syncFixture) privacy(as string, videos ...string) {
	f.Helper()
	for _, video := range videos {
		f.fakeDo(youtubetest.Command{Do: "set", Video: video, Privacy: &as})
	}
}

func (f *syncFixture) newVideo(playlist string, n int) string {
	f.Helper()
	video := fmt.Sprintf("testhand%03d", n)
	f.fakeDo(youtubetest.Command{Do: "add", Playlist: playlist, Video: video, Title: ptr("درس تجريبي"), DurationSec: ptr(600)})
	return video
}

// byHand makes a series of lessons with a link each, which no playlist knows.
func (f *syncFixture) byHand(lessons int) (seriesID string, videos []string) {
	f.Helper()
	f.fakeDo(youtubetest.Command{Do: "create_playlist", Playlist: "PLtestbyhand1"})
	seriesID = f.series("سلسلة تجريبية يدوية", f.category).ID
	for n := range lessons {
		videos = append(videos, f.newVideo("PLtestbyhand1", n))
		f.addLesson(seriesID, n+1, videos[n])
	}
	return seriesID, videos
}

func (f *syncFixture) addLesson(seriesID string, number int, video string) Item {
	f.Helper()
	item, err := f.service.CreateLesson(f.ctx, f.actor, seriesID, ItemInput{
		Number: Some(number), Title: Some("درس تجريبي بالرابط"), RecordedAt: Some("2026-01-01"),
		VideoSource: Some("youtube"), YouTubeURL: Some(YouTubeURL(video)),
	})
	f.must(err)
	return f.setState(item.ID, StatePublished)
}

func (f *syncFixture) setState(id string, to State) Item {
	f.Helper()
	item, err := f.service.GetItem(f.ctx, id)
	f.must(err)
	if item.State == to {
		return item
	}
	item, err = f.service.SetItemState(f.ctx, f.actor, id, item.Version, to)
	f.must(err)
	return item
}

func (f *syncFixture) using(seriesID, video string) (id string) {
	f.Helper()
	f.must(f.pool.QueryRow(f.ctx, `SELECT id::text FROM items WHERE series_id = $1::uuid AND youtube_video_id = $2 AND deleted_at IS NULL`,
		seriesID, video).Scan(&id))
	return id
}

func (f *syncFixture) hiddenIn(seriesID string) int {
	f.Helper()
	return f.count(`SELECT count(*) FROM items WHERE series_id = $1::uuid AND state = 'hidden'`, seriesID)
}

func (f *syncFixture) get(seriesID string) Series {
	f.Helper()
	series, err := f.service.GetSeries(f.ctx, seriesID)
	f.must(err)
	return series
}

// wantHeld checks the question to the admin: 0 when there is none.
func (f *syncFixture) wantHeld(when, seriesID string, missing int) {
	f.Helper()
	series := f.get(seriesID)
	if missing == 0 {
		if series.MissingHeld || series.Missing != nil {
			f.Errorf("%s: the brake holds %+v", when, series.Missing)
		}
		return
	}
	if !series.MissingHeld || series.Missing == nil || len(series.Missing.Lessons) != missing {
		f.Errorf("%s: missing = %+v, want %d lessons", when, series.Missing, missing)
	}
}

// US5: what leaves the playlist, or YouTube, is hidden after two readings and
// waits for an admin when it is back.
func TestSyncHidesLessonsOfVideosThatAreGone(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	left, private, removed := youtubetest.VideoID(1), youtubetest.VideoID(2), youtubetest.VideoID(3)
	videos := []string{left, private, removed}
	ids := []string{}
	for _, video := range videos {
		ids = append(ids, f.using(f.id, video))
	}
	want := func(when, status string) {
		t.Helper()
		for _, id := range ids {
			f.wantStatus(when, id, status)
		}
	}
	version := f.get(f.id).Version
	f.fakeDo(youtubetest.Command{Do: "remove", Playlist: youtubetest.MainPlaylist, Video: left})
	f.privacy("private", private)
	f.fakeDo(youtubetest.Command{Do: "delete", Video: removed})
	f.press()
	want("after one reading", published)
	f.clock = f.clock.Add(9 * time.Minute)
	f.press()
	want("nine minutes later", published)
	f.clock = f.clock.Add(time.Minute)
	if result := f.press(); result != (SyncResult{Hidden: 3, LeftOut: 2}) {
		t.Errorf("result = %+v", result)
	}
	want("ten minutes later", hidden)
	if n := f.count(`SELECT count(*) FROM public_items WHERE youtube_video_id = ANY($1)`, videos); n != 0 {
		t.Errorf("visitors still see %d of them", n)
	}
	if series := f.get(f.id); series.NeedsReview != 3 || series.PublishedLessonCount != 21 || series.Version != version {
		t.Errorf("series = %+v", series)
	}
	if n := f.count(`SELECT count(*) FROM audit_events WHERE action = 'LESSON_HIDDEN' AND actor_descriptor = 'youtube-sync'`); n != 3 {
		t.Errorf("%d events", n)
	}
	if result := f.press(); result.Hidden+result.Updated != 0 {
		t.Errorf("again: %+v", result)
	}

	f.privacy("public", private)
	f.fakeDo(youtubetest.Command{Do: "add", Playlist: youtubetest.MainPlaylist, Video: left})
	if result := f.press(); result.Hidden != 0 || result.Updated != 2 {
		t.Errorf("result = %+v", result)
	}
	for _, id := range ids[:2] {
		f.wantStatus("back", id, isBack)
	}
	f.wantStatus("still gone", ids[2], hidden)
	f.days(2)
	f.wantStatus("nobody publishes it but an admin", ids[0], isBack)
}

// The daily check reaches what the sync does not: a series made by hand, one
// whose sync is off, and a lecture.
func TestDailyCheckHidesLessonsOfVideosThatAreGone(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, func(input *ImportInput) { input.SyncEnabled = Some(false) })
	byHand, videos := f.byHand(3)
	lecture := f.lecture(f.newVideo("PLtestbyhand1", 100))
	f.looks()

	ids := []string{f.using(byHand, videos[0]), f.using(f.id, youtubetest.VideoID(1)), lecture}
	gone := []string{videos[0], youtubetest.VideoID(1), "testhand100"}
	f.privacy("private", gone...)
	f.clock = f.clock.Add(videoCheckEvery)
	f.looks()
	for _, id := range ids {
		f.wantStatus("after one look", id, published)
	}
	f.clock = f.clock.Add(secondLook)
	f.looks()
	for _, id := range ids {
		f.wantStatus("after two looks", id, hidden)
	}
	if n := f.count(`SELECT count(*) FROM audit_events WHERE action = 'ITEM_HIDDEN' AND target_id = $1`, lecture); n != 1 {
		t.Errorf("%d events about the lecture", n)
	}
	f.privacy("public", gone...)
	f.clock = f.clock.Add(videoCheckEvery)
	f.looks()
	for _, id := range ids {
		f.wantStatus("back", id, isBack)
	}
}

// SC-007: whatever YouTube does wrong, no lesson is hidden.
func TestFailuresHideNothing(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	// The budget counts with the clock of the wall, and "quota" ends its day.
	newDay := func() {
		t.Helper()
		_, err := f.pool.Exec(f.ctx, `DELETE FROM youtube_usage`)
		f.must(err)
	}
	for _, as := range []string{"500", "quota", "half", "empty"} {
		newDay()
		f.fakeDo(youtubetest.Command{Do: "fail", As: as})
		for range 30 {
			f.clock = f.clock.Add(time.Hour)
			_, _ = f.service.SyncDue(f.ctx)
			_, _ = f.service.CheckVideos(f.ctx)
		}
		if n := f.hiddenIn(f.id); n != 0 {
			t.Errorf("%s hid %d lessons", as, n)
		}
	}
	newDay()
	f.fakeDo(youtubetest.Command{Do: "work"})
	f.fakeDo(youtubetest.Command{Do: "delete_playlist", Playlist: youtubetest.MainPlaylist})
	for range 30 {
		f.clock = f.clock.Add(time.Hour)
		_, _ = f.service.SyncDue(f.ctx)
		f.looks()
	}
	if n := f.hiddenIn(f.id); n != 0 {
		t.Errorf("the playlist is gone, its videos are not: %d hidden", n)
	}
	f.wantHeld("everything works again", f.id, 0)
	if n := f.get(f.id).NeedsReview; n != 0 {
		t.Errorf("%d marks", n)
	}
}

// FR-016: more than half of four or more is a question to an admin.
func TestBrake(t *testing.T) {
	type run struct {
		name string
		f    *syncFixture
		id   string
		// again is one look at the videos that are due, long enough after the last.
		again func()
	}
	start := func(t *testing.T, how string, lessons int) (run, []string) {
		f := newSyncFixture(t, youtubetest.MainPlaylist, func(input *ImportInput) { input.SyncEnabled = Some(how == "sync") })
		if how == "sync off" || how == "sync" {
			// The playlist has 24 lessons; the last ones are deleted here.
			f.must(func() error {
				_, err := f.pool.Exec(f.ctx, `UPDATE items SET deleted_at = now(), deleted_by = $2::uuid WHERE series_id = $1::uuid AND number > $3`,
					f.id, f.actor.AccountID, lessons)
				return err
			}())
			videos, err := collect(f.ctx, f.pool, pgx.RowTo[string],
				`SELECT youtube_video_id FROM items WHERE series_id = $1::uuid AND deleted_at IS NULL ORDER BY number`, f.id)
			f.must(err)
			if how == "sync" {
				return run{how, f, f.id, func() { f.clock = f.clock.Add(goneAfter); f.press() }}, videos
			}
			return run{how, f, f.id, func() { f.clock = f.clock.Add(videoCheckEvery); f.looks() }}, videos
		}
		id, videos := f.byHand(lessons)
		f.looks()
		return run{how, f, id, func() { f.clock = f.clock.Add(videoCheckEvery); f.looks() }}, videos
	}
	for _, how := range []string{"sync", "sync off", "by hand"} {
		for _, test := range []struct {
			lessons, missing int
			held             bool
		}{{4, 3, true}, {4, 2, false}, {3, 3, false}, {20, 11, true}, {20, 10, false}} {
			t.Run(fmt.Sprintf("%s: %d of %d", how, test.missing, test.lessons), func(t *testing.T) {
				r, videos := start(t, how, test.lessons)
				f := r.f
				f.privacy("private", videos[:test.missing]...)
				r.again()
				if n := f.hiddenIn(r.id); n != 0 {
					t.Errorf("%d hidden after one look", n)
				}
				// From now on the check asks only for the missing ones.
				f.clock = f.clock.Add(secondLook)
				if how == "sync" {
					f.press()
				}
				f.looks()
				if !test.held {
					f.wantHeld("half or fewer", r.id, 0)
					if how != "sync" && test.missing > checkMayHide {
						// The series lets them go, and the limit for one day does not.
						f.wantUnfound("more than a day hides", test.missing)
						if n := f.hiddenIn(r.id); n != 0 {
							t.Errorf("%d hidden", n)
						}
						return
					}
					if n := f.hiddenIn(r.id); n != test.missing {
						t.Errorf("%d hidden, want %d", n, test.missing)
					}
					return
				}
				for range 3 {
					f.wantHeld("held", r.id, test.missing)
					if n := f.hiddenIn(r.id); n != 0 {
						t.Fatalf("%d hidden", n)
					}
					f.clock = f.clock.Add(heldLook)
					if how == "sync" {
						f.press()
					}
					f.looks()
				}
				series := f.get(r.id)
				if since := series.Missing.HeldSince; since.After(f.clock.Add(-3 * heldLook)) {
					t.Errorf("held since %s, and now it is %s", since, f.clock)
				}
				list, err := f.service.ListSeries(f.ctx, SeriesFilter{})
				f.must(err)
				if !slices.ContainsFunc(list, func(s Series) bool { return s.ID == r.id && s.MissingHeld }) {
					t.Error("the list does not say it")
				}

				// They come back, and the look every six hours sees it.
				f.privacy("public", videos[:test.missing]...)
				f.clock = f.clock.Add(heldLook)
				if how == "sync" {
					f.press()
				}
				f.looks()
				f.wantHeld("back", r.id, 0)
				if n := f.count(`SELECT count(*) FROM items WHERE series_id = $1::uuid AND (state <> 'published' OR review_reason IS NOT NULL OR video_gone) AND deleted_at IS NULL`, r.id); n != 0 {
					t.Errorf("%d lessons are not as before", n)
				}
			})
		}
	}
}

// 120 lessons need three calls. The first one misses 50 and may not hide them
// before the others were looked at.
func TestBrakeOfALongSeries(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, func(input *ImportInput) { input.SyncEnabled = Some(false) })
	id, videos := f.byHand(120)
	f.looks()
	f.privacy("private", videos...)
	// The checks of one series drift apart, so spread them over the day.
	_, err := f.pool.Exec(f.ctx, `UPDATE youtube_videos SET check_next_at = $1::timestamptz + (row_number || ' minutes')::interval
		FROM (SELECT youtube_video_id AS id, row_number() OVER (ORDER BY youtube_video_id) FROM youtube_videos) AS n WHERE id = youtube_video_id`, f.clock.Add(videoCheckEvery))
	f.must(err)
	f.clock = f.clock.Add(videoCheckEvery)
	for range 4 * 60 {
		f.clock = f.clock.Add(time.Minute)
		_, err := f.service.CheckVideos(f.ctx)
		f.must(err)
		if n := f.hiddenIn(id); n != 0 {
			t.Fatalf("%d hidden after %s", n, f.clock)
		}
	}
	f.wantHeld("all of them", id, 120)
}

func (f *syncFixture) confirm(seriesID string, expected, hide int) {
	f.Helper()
	n, err := f.service.ConfirmMissing(f.ctx, f.actor, seriesID, expected)
	f.must(err)
	if n != hide {
		f.Errorf("%d hidden, want %d", n, hide)
	}
}

func (f *syncFixture) held(lessons, missing int) (seriesID string, videos []string) {
	f.Helper()
	seriesID, videos = f.byHand(lessons)
	f.looks()
	f.privacy("private", videos[:missing]...)
	f.clock = f.clock.Add(videoCheckEvery)
	f.looks()
	f.clock = f.clock.Add(secondLook)
	f.looks()
	f.wantHeld("held", seriesID, missing)
	return seriesID, videos
}

func TestAdminConfirmsMissingVideos(t *testing.T) {
	t.Run("hides", func(t *testing.T) {
		f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
		id, videos := f.held(5, 4)
		f.confirm(id, 4, 4)
		f.wantHeld("confirmed", id, 0)
		for _, video := range videos[:4] {
			f.wantStatus("confirmed", f.using(id, video), hidden)
		}
		f.wantStatus("the fifth", f.using(id, videos[4]), published)
		if n := f.count(`SELECT count(*) FROM audit_events WHERE action = 'SERIES_MISSING_CONFIRMED' AND target_id = $1 AND actor_account_id = $2::uuid`,
			id, f.actor.AccountID); n != 1 {
			t.Errorf("%d events", n)
		}
		f.days(2)
		f.wantStatus("days later", f.using(id, videos[0]), hidden)
		f.privacy("public", videos[0])
		f.days(2)
		f.wantStatus("back", f.using(id, videos[0]), isBack)
	})
	t.Run("they are back", func(t *testing.T) {
		f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
		id, videos := f.held(4, 4)
		f.privacy("public", videos...)
		f.confirm(id, 4, 0)
		f.wantHeld("back", id, 0)
		if n := f.hiddenIn(id); n != 0 {
			t.Errorf("%d hidden", n)
		}
	})
	t.Run("more than the admin saw", func(t *testing.T) {
		f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
		// In the playlist, so the reading of the confirmation finds a new one.
		videos := []string{}
		for n := 1; n <= 24; n++ {
			videos = append(videos, value(f.lesson(n).YouTubeVideoID))
		}
		f.privacy("private", videos[:20]...)
		f.press()
		f.clock = f.clock.Add(goneAfter)
		f.press()
		f.wantHeld("held", f.id, 20)
		f.privacy("private", videos[20])
		f.privacy("public", videos[0], videos[1])
		_, err := f.service.ConfirmMissing(f.ctx, f.actor, f.id, 18)
		var changed *MissingChangedError
		if !errors.As(err, &changed) || changed.Count != 19 {
			t.Fatalf("err = %v", err)
		}
		if n := f.hiddenIn(f.id); n != 0 {
			t.Errorf("%d hidden", n)
		}
		f.wantHeld("asked again", f.id, 19)
		if f.state().Claimed {
			t.Error("the series is still taken")
		}
		f.confirm(f.id, 19, 19)
	})
	t.Run("no answer", func(t *testing.T) {
		f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
		id, _ := f.held(4, 3)
		// In this order: after "quota" the rest of the day is refused here, and the
		// fake is not asked again.
		for _, failure := range []struct {
			as      string
			outcome youtube.Outcome
		}{{"500", youtube.Unavailable}, {"quota", youtube.Quota}} {
			f.fakeDo(youtubetest.Command{Do: "fail", As: failure.as})
			if _, err := f.service.ConfirmMissing(f.ctx, f.actor, id, 3); youtube.OutcomeOf(err) != failure.outcome {
				t.Errorf("%s: %v", failure.as, err)
			}
		}
		f.wantHeld("no answer", id, 3)
		if n := f.count(`SELECT count(*) FROM series WHERE sync_claim IS NOT NULL`); n != 0 {
			t.Error("the series is still taken")
		}
		f.fakeDo(youtubetest.Command{Do: "work"})
		_, err := f.pool.Exec(f.ctx, `UPDATE series SET sync_claim = gen_random_uuid(), sync_claim_until = $1`, f.clock.Add(time.Minute))
		f.must(err)
		_, err = f.service.ConfirmMissing(f.ctx, f.actor, id, 3)
		f.want(err, ErrSyncRunning)
		_, err = f.service.ConfirmMissing(f.ctx, f.actor, "00000000-0000-0000-0000-000000000000", 3)
		f.want(err, ErrNotFound)
	})
}

// The loop counts again without asking YouTube: the admin solved it by hand. The
// others are hidden after their next look, which is never more than heldLook away.
func TestBrakeEndsWhenTheAdminSolvesIt(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	id, videos := f.held(4, 3)
	f.setState(f.using(id, videos[0]), StateHidden)
	units := f.fake.Units()
	f.check(0)
	// Two of three are left: too small for a brake.
	f.wantHeld("one hidden by hand", id, 0)
	if f.fake.Units() != units {
		t.Error("YouTube was asked")
	}
	f.wantStatus("by hand", f.using(id, videos[0]), "hidden manual - false")
	f.wantStatus("not without a look", f.using(id, videos[1]), published)
	f.clock = f.clock.Add(heldLook)
	f.looks()
	f.wantStatus("by the site", f.using(id, videos[1]), hidden)
	f.wantStatus("by hand", f.using(id, videos[0]), "hidden manual - false")
}

func TestSyncTurnedOffWhileTheBrakeHolds(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	for n := 1; n <= 24; n++ {
		if n > 10 {
			f.fakeDo(youtubetest.Command{Do: "remove", Playlist: youtubetest.MainPlaylist, Video: value(f.lesson(n).YouTubeVideoID)})
		}
	}
	f.press()
	f.clock = f.clock.Add(goneAfter)
	f.press()
	f.wantHeld("left the playlist", f.id, 14)
	// Without the sync, the playlist has no say: the videos themselves play.
	f.patch(SeriesInput{SyncEnabled: Some(false)})
	f.days(2)
	f.wantHeld("the sync is off", f.id, 0)
	if n := f.hiddenIn(f.id); n != 0 {
		t.Errorf("%d hidden", n)
	}
}

// One video in two series: one is held, the other hides it, and the answer for
// one is no answer for the other.
func TestVideoInTwoSeries(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	id, videos := f.byHand(4)
	shared, other := f.addLesson(f.id, 100, videos[0]), f.using(id, videos[0])
	f.looks()
	f.privacy("private", videos[:3]...)
	f.clock = f.clock.Add(videoCheckEvery)
	f.looks()
	f.clock = f.clock.Add(secondLook)
	f.looks()
	f.wantStatus("in the long series", shared.ID, hidden)
	f.wantStatus("in the held one", other, published)
	f.wantHeld("three of four", id, 3)
	f.confirm(id, 3, 3)
	f.wantStatus("confirmed", other, hidden)
	f.wantStatus("in the long series", shared.ID, hidden)
}

// Only a lesson that uses the video now is touched.
func TestReplacedVideoIsNoConcern(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	f.fakeDo(youtubetest.Command{Do: "create_playlist", Playlist: "PLtestbyhand1"})
	better := f.newVideo("PLtestbyhand1", 1)
	replaced, soundOnly := f.using(f.id, youtubetest.VideoID(1)), f.using(f.id, youtubetest.VideoID(2))
	item, err := f.service.GetItem(f.ctx, replaced)
	f.must(err)
	_, err = f.service.UpdateItem(f.ctx, f.actor, replaced, item.Version, ItemInput{YouTubeURL: Some(YouTubeURL(better))})
	f.must(err)
	item, err = f.service.GetItem(f.ctx, soundOnly)
	f.must(err)
	_, err = f.service.UpdateItem(f.ctx, f.actor, soundOnly, item.Version, ItemInput{VideoSource: Some("none"), AudioAssetID: Some(f.file("AUDIO"))})
	f.must(err)

	f.fakeDo(youtubetest.Command{Do: "remove", Playlist: youtubetest.MainPlaylist, Video: youtubetest.VideoID(1)})
	f.privacy("private", youtubetest.VideoID(2))
	f.days(2)
	f.wantStatus("the old video left", replaced, published)
	f.wantStatus("the old video left", soundOnly, published)
	f.fakeDo(youtubetest.Command{Do: "add", Playlist: youtubetest.MainPlaylist, Video: youtubetest.VideoID(1)})
	f.privacy("public", youtubetest.VideoID(2))
	f.days(2)
	f.wantStatus("the old video is back", replaced, published)
	f.wantStatus("the old video is back", soundOnly, published)
	if n := len(f.lessons()); n != 24 {
		t.Errorf("%d lessons", n)
	}
}

// An admin who picks a video that left the playlist knows better.
func TestVideoChosenAfterItLeftThePlaylist(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	added, changed := youtubetest.VideoID(1), youtubetest.VideoID(2)
	f.must(func() error {
		_, err := f.pool.Exec(f.ctx, `UPDATE items SET deleted_at = now(), deleted_by = $1::uuid WHERE youtube_video_id = ANY($2)`,
			f.actor.AccountID, []string{added, changed})
		return err
	}())
	for _, video := range []string{added, changed} {
		f.fakeDo(youtubetest.Command{Do: "remove", Playlist: youtubetest.MainPlaylist, Video: video})
	}
	f.days(1)

	lessons := []string{f.addLesson(f.id, 100, added).ID, f.using(f.id, youtubetest.VideoID(3))}
	item, err := f.service.GetItem(f.ctx, lessons[1])
	f.must(err)
	_, err = f.service.UpdateItem(f.ctx, f.actor, item.ID, item.Version, ItemInput{YouTubeURL: Some(YouTubeURL(changed))})
	f.must(err)
	for range 10 {
		f.synced()
	}
	f.days(2)
	for _, id := range lessons {
		f.wantStatus("ten readings", id, published)
	}
	f.patch(SeriesInput{SyncEnabled: Some(false)})
	f.days(2)
	f.patch(SeriesInput{SyncEnabled: Some(true)})
	f.days(2)
	for _, id := range lessons {
		f.wantStatus("the sync was off", id, published)
	}

	// The playlist has one of them again, so it counts again.
	f.fakeDo(youtubetest.Command{Do: "add", Playlist: youtubetest.MainPlaylist, Video: added})
	f.synced()
	f.fakeDo(youtubetest.Command{Do: "remove", Playlist: youtubetest.MainPlaylist, Video: added})
	f.synced()
	f.synced()
	f.wantStatus("it left once more", lessons[0], hidden)
	f.wantStatus("the other one", lessons[1], published)

	f.privacy("private", changed)
	f.days(2)
	f.wantStatus("really gone", lessons[1], hidden)
}

// Research R7, the table, and FR-017: a decision stays until the video changes.
func TestDecisionsStay(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	videos := []string{}
	for n := 1; n <= 6; n++ {
		videos = append(videos, value(f.lesson(n).YouTubeVideoID))
	}
	draft, byHand, asItIs, sound, stays, late := f.using(f.id, videos[0]), f.using(f.id, videos[1]), f.using(f.id, videos[2]),
		f.using(f.id, videos[3]), f.using(f.id, videos[4]), f.using(f.id, videos[5])
	f.setState(draft, StateHidden)
	f.setState(draft, StateDraft)
	f.setState(byHand, StateHidden)
	item, err := f.service.GetItem(f.ctx, sound)
	f.must(err)
	_, err = f.service.UpdateItem(f.ctx, f.actor, sound, item.Version, ItemInput{AudioAssetID: Some(f.file("AUDIO"))})
	f.must(err)

	f.privacy("private", videos...)
	f.days(2)
	f.wantStatus("draft", draft, "draft - video_gone true")
	f.wantStatus("by hand", byHand, "hidden manual - false")
	for _, id := range []string{asItIs, sound, stays, late} {
		f.wantStatus("published", id, hidden)
	}

	review := func(id string, decision VideoDecision) error {
		t.Helper()
		item, err := f.service.GetItem(f.ctx, id)
		f.must(err)
		_, err = f.service.ReviewVideo(f.ctx, f.actor, id, item.Version, decision)
		return err
	}
	f.want(review(asItIs, DecideAudioOnly), ErrNoPlayableMedia)
	f.wantField(review(asItIs, "delete"), "decision", CodeInvalid)
	_, err = f.service.ReviewVideo(f.ctx, f.actor, asItIs, 1, DecidePublish)
	f.want(err, ErrEditConflict)
	bare, err := f.service.CreateLesson(f.ctx, f.actor, f.id, lessonInput(200))
	f.must(err)
	f.want(review(bare.ID, DecidePublish), ErrNoPlayableMedia)
	f.must(review(asItIs, DecidePublish))
	f.must(review(sound, DecideAudioOnly))
	f.must(review(stays, DecideKeepHidden))
	f.must(review(draft, DecideKeepHidden))
	decided := map[string]string{
		asItIs: "published - - true", sound: "published - - false", stays: "hidden manual - true", draft: "draft - - true",
	}
	want := func(when string) {
		t.Helper()
		for id, status := range decided {
			f.wantStatus(when, id, status)
		}
	}
	want("decided")
	if item, err := f.service.GetItem(f.ctx, sound); err != nil || item.YouTubeVideoID != nil || item.VideoSource != "none" || item.Audio == nil {
		t.Errorf("sound only = %+v, %v", item, err)
	}
	f.days(10)
	want("ten days later")
	if n := f.count(`SELECT count(*) FROM audit_events WHERE action = 'LESSON_VIDEO_REVIEWED'`); n != 4 {
		t.Errorf("%d events", n)
	}

	// The videos change: they are back, and go once more.
	f.privacy("public", videos...)
	f.days(2)
	f.wantStatus("back", late, isBack)
	f.wantStatus("back", draft, "draft - video_back false")
	f.wantStatus("back", asItIs, published)
	f.wantStatus("back", stays, "hidden manual - false")
	f.wantStatus("back", byHand, "hidden manual - false")
	f.must(review(late, DecidePublish))
	f.privacy("private", videos...)
	f.days(2)
	f.wantStatus("gone again", late, hidden)
	f.wantStatus("gone again", asItIs, hidden)
	f.wantStatus("gone again", draft, "draft - video_gone true")
	f.wantStatus("gone again", stays, "hidden manual - false")

	// Published by hand later: the next look says what is wrong.
	f.setState(byHand, StatePublished)
	f.days(1)
	f.wantStatus("published too late", byHand, hidden)
}

func TestVideoThatMayNotBeEmbedded(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	video := youtubetest.VideoID(1)
	id := f.using(f.id, video)
	f.fakeDo(youtubetest.Command{Do: "set", Video: video, Embeddable: ptr(false)})
	f.days(2)
	const marked = "published - not_embeddable false"
	f.wantStatus("closed", id, marked)
	item, err := f.service.GetItem(f.ctx, id)
	f.must(err)
	f.wantField(func() error {
		_, err := f.service.ReviewVideo(f.ctx, f.actor, id, item.Version, DecideKeepHidden)
		return err
	}(), "decision", CodeInvalid)
	_, err = f.service.ReviewVideo(f.ctx, f.actor, id, item.Version, DecidePublish)
	f.must(err)
	f.days(3)
	f.wantStatus("the admin knows", id, published)
	f.fakeDo(youtubetest.Command{Do: "set", Video: video, Embeddable: ptr(true)})
	f.days(2)
	f.fakeDo(youtubetest.Command{Do: "set", Video: video, Embeddable: ptr(false)})
	f.days(2)
	f.wantStatus("closed again", id, marked)
	f.fakeDo(youtubetest.Command{Do: "set", Video: video, Embeddable: ptr(true)})
	f.days(2)
	f.wantStatus("open again", id, published)
}

// A lesson out of the trash is not called "back" before anybody looked.
func TestGoneVideoOutOfTheTrash(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, func(input *ImportInput) { input.SyncEnabled = Some(false) })
	video := youtubetest.VideoID(1)
	id := f.using(f.id, video)
	f.privacy("private", video)
	f.days(2)
	f.wantStatus("gone", id, hidden)
	item, err := f.service.GetItem(f.ctx, id)
	f.must(err)
	f.must(f.service.DeleteItem(f.ctx, f.actor, id, item.Version))
	f.days(1)
	_, err = f.service.RestoreItem(f.ctx, f.actor, id, item.Version+1)
	f.must(err)
	// Its neighbour brings the whole series up, before its own turn.
	_, err = f.pool.Exec(f.ctx, `INSERT INTO youtube_videos (youtube_video_id, check_next_at) VALUES ($1, $2)`, video, f.clock.Add(time.Hour))
	f.must(err)
	_, err = f.pool.Exec(f.ctx, `UPDATE youtube_videos SET check_next_at = $2 WHERE youtube_video_id = $1`, youtubetest.VideoID(2), f.clock)
	f.must(err)
	f.looks()
	f.wantStatus("nobody looked", id, hidden)
	f.days(2)
	f.wantStatus("still gone", id, hidden)
}
