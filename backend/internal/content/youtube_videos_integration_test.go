//go:build integration

package content

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/youtube"
	"github.com/Owlah2025/alshimy/backend/internal/youtube/youtubetest"
)

func (f *syncFixture) check(want int) {
	f.Helper()
	asked, err := f.service.CheckVideos(f.ctx)
	f.must(err)
	if asked != want {
		f.Errorf("asked for %d videos, want %d", asked, want)
	}
}

type facts struct {
	Length     *int
	Embeddable *bool
	Missing    bool
	Gone       bool
	Next       time.Time
}

func (f *syncFixture) facts(video string) facts {
	f.Helper()
	row, err := one(f.ctx, f.pool, pgx.RowToStructByPos[facts], `
		SELECT duration_sec, embeddable, missing_since IS NOT NULL, gone, check_next_at FROM youtube_videos WHERE youtube_video_id = $1`, video)
	f.must(err)
	return row
}

// SC-006: a video costs one fiftieth of a unit a day.
func TestVideosAreCheckedOnceADay(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	f.check(0)
	units := f.fake.Units()
	f.fakeDo(youtubetest.Command{Do: "set", Video: youtubetest.VideoID(1), DurationSec: ptr(4000)})
	f.fakeDo(youtubetest.Command{Do: "set", Video: youtubetest.VideoID(2), Embeddable: ptr(false)})
	f.clock = f.clock.Add(videoCheckEvery)
	f.check(24)
	f.check(0)
	if used := f.fake.Units() - units; used != 1 {
		t.Errorf("%d units for 24 videos", used)
	}
	if got := f.facts(youtubetest.VideoID(1)); got.Length == nil || *got.Length != 4000 || !got.Next.Equal(f.clock.Add(videoCheckEvery)) {
		t.Errorf("facts = %+v", got)
	}
	if got := f.facts(youtubetest.VideoID(2)); got.Embeddable == nil || *got.Embeddable {
		t.Errorf("facts = %+v", got)
	}
	if n := f.count(`SELECT count(*) FROM public_items WHERE youtube_video_id = $1 AND duration_sec = 4000`, youtubetest.VideoID(1)); n != 1 {
		t.Error("the new length is not on the site")
	}
	if n := f.count(`SELECT count(*) FROM items WHERE version > 1`); n != 0 {
		t.Errorf("a length changed the version of %d lessons", n)
	}
}

// FR-018: also a lecture and a lesson made by hand, at once.
func TestVideosAddedByHandAreChecked(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	f.fakeDo(youtubetest.Command{Do: "create_playlist", Playlist: "PLtestbyhand1"})
	for n := range 60 {
		f.fakeDo(youtubetest.Command{Do: "add", Playlist: "PLtestbyhand1", Video: fmt.Sprintf("testhand%03d", n), Title: ptr("درس تجريبي"), DurationSec: ptr(600 + n)})
	}
	byHand := f.series("سلسلة تجريبية يدوية", f.category)
	var last Item
	for n := range 60 {
		var err error
		last, err = f.service.CreateLesson(f.ctx, f.actor, byHand.ID, ItemInput{
			Number: Some(n + 1), Title: Some("عنوان من الأدمن"), RecordedAt: Some("2026-01-01"),
			VideoSource: Some("youtube"), YouTubeURL: Some(YouTubeURL(fmt.Sprintf("testhand%03d", n))),
		})
		f.must(err)
	}
	f.check(50)
	f.check(10)
	f.check(0)
	last, err := f.service.GetItem(f.ctx, last.ID)
	f.must(err)
	if last.VideoDurationSec == nil || *last.VideoDurationSec != 659 || last.Title != "عنوان من الأدمن" || last.Version != 1 {
		t.Errorf("the lesson = %+v", last)
	}

	// A video that no lesson uses any more leaves nothing behind.
	_, err = f.service.UpdateItem(f.ctx, f.actor, last.ID, last.Version, ItemInput{VideoSource: Some("none")})
	f.must(err)
	f.check(0)
	if n := f.count(`SELECT count(*) FROM youtube_videos WHERE youtube_video_id = 'testhand059'`); n != 0 {
		t.Error("the unused video is still there")
	}
}

// FR-014: YouTube's text, until an admin writes one.
func TestTextsFollowYouTubeUntilAnAdminEdits(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	followed, edited, open := f.lesson(1), f.lesson(2), f.lesson(3)
	edited, err := f.service.UpdateItem(f.ctx, f.actor, edited.ID, edited.Version, ItemInput{Description: Some("وصف من الأدمن")})
	f.must(err)
	at := time.Date(2025, 3, 1, 23, 30, 0, 0, time.UTC)
	for n := 1; n <= 3; n++ {
		title, text := fmt.Sprintf("درس تجريبي مصحّح %d", n), "وصف تجريبي مصحّح"
		if n == 3 {
			text = "للحجز 0100 000 0000"
		}
		f.fakeDo(youtubetest.Command{Do: "set", Video: youtubetest.VideoID(n), Title: &title, Description: &text, PublishedAt: &at})
	}
	f.clock = f.clock.Add(videoCheckEvery)
	f.check(24)

	got := f.lesson(1)
	if got.Title != "درس تجريبي مصحّح 1" || got.Description != "وصف تجريبي مصحّح" || got.RecordedAt != "2025-03-02" || got.Version != followed.Version+1 || !got.FollowsYouTube {
		t.Errorf("the followed lesson = %+v", got)
	}
	if got := f.lesson(2); got.Title != edited.Title || got.Description != "وصف من الأدمن" || got.Version != edited.Version {
		t.Errorf("the edited lesson = %+v", got)
	}
	if got := f.lesson(3); got.Title != "درس تجريبي مصحّح 3" || got.Description != "" {
		t.Errorf("the lesson with a telephone number = %+v", got)
	}
	if n := f.count(`SELECT count(*) FROM audit_events WHERE action = 'LESSON_UPDATED' AND actor_descriptor = 'youtube-sync'`); n != 2 {
		t.Errorf("%d events, want 2", n)
	}

	// The admin had this lesson open.
	_, err = f.service.UpdateItem(f.ctx, f.actor, open.ID, open.Version, ItemInput{Title: Some("عنوان من الأدمن")})
	f.want(err, ErrEditConflict)

	f.clock = f.clock.Add(videoCheckEvery)
	f.check(24)
	if n := f.count(`SELECT count(*) FROM items WHERE version > 2`); n != 0 {
		t.Errorf("%d lessons changed without a change on YouTube", n)
	}
}

func TestVideoThatIsNotFoundTwiceIsGone(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	private, removed := youtubetest.VideoID(1), youtubetest.VideoID(2)
	f.fakeDo(youtubetest.Command{Do: "set", Video: private, Privacy: ptr("private")})
	f.fakeDo(youtubetest.Command{Do: "delete", Video: removed})
	f.clock = f.clock.Add(videoCheckEvery)
	f.check(24)
	for _, video := range []string{private, removed} {
		if got := f.facts(video); !got.Missing || got.Gone || got.Length == nil || !got.Next.Equal(f.clock.Add(secondLook)) {
			t.Errorf("%s after one look: %+v", video, got)
		}
	}
	f.fakeDo(youtubetest.Command{Do: "set", Video: private, Privacy: ptr("unlisted")})
	f.clock = f.clock.Add(secondLook)
	f.check(2)
	if got := f.facts(private); got.Missing || got.Gone || got.Length == nil {
		t.Errorf("an unlisted video plays: %+v", got)
	}
	if got := f.facts(removed); !got.Gone || got.Length != nil || got.Embeddable != nil || !got.Next.Equal(f.clock.Add(videoCheckEvery)) {
		t.Errorf("after two looks: %+v", got)
	}
}

func TestFailedCheckChangesNothing(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	before := f.facts(youtubetest.VideoID(1))
	f.fakeDo(youtubetest.Command{Do: "set", Video: youtubetest.VideoID(1), DurationSec: ptr(4000), Title: ptr("درس تجريبي مصحّح")})
	f.clock = f.clock.Add(videoCheckEvery)
	fail := func(as string, outcome youtube.Outcome, next time.Time) {
		t.Helper()
		f.fakeDo(youtubetest.Command{Do: "fail", As: as})
		if asked, err := f.service.CheckVideos(f.ctx); asked != 24 || youtube.OutcomeOf(err) != outcome {
			t.Errorf("%s: asked for %d, %v", as, asked, err)
		}
		got := f.facts(youtubetest.VideoID(1))
		if got.Length == nil || *got.Length != *before.Length || got.Missing || !got.Next.Equal(next) {
			t.Errorf("%s: facts = %+v", as, got)
		}
	}
	fail("500", youtube.Unavailable, f.clock.Add(checkRetry))
	f.clock = f.clock.Add(checkRetry)
	day, err := youtube.NextDay(f.clock)
	f.must(err)
	fail("quota", youtube.Quota, day)
	if n := f.count(`SELECT count(*) FROM items WHERE version > 1`); n != 0 {
		t.Errorf("%d lessons changed", n)
	}
}

// FR-036: what nobody could refresh for 30 days is deleted; the lessons stay.
func TestOldFactsAreForgotten(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	before := f.lessons()
	f.synced()
	f.fakeDo(youtubetest.Command{Do: "fail", As: "500"})
	left := func() int { return f.count(`SELECT count(*) FROM series_videos WHERE title IS NOT NULL`) }
	if left() == 0 {
		t.Fatal("no title of a video that was left out")
	}
	f.clock = f.clock.Add(factsKept - 2*time.Hour)
	_, _ = f.service.CheckVideos(f.ctx)
	if n := f.count(`SELECT count(*) FROM youtube_videos WHERE duration_sec IS NOT NULL`); n != 24 || left() == 0 {
		t.Errorf("forgotten too early: %d lengths, %d titles", n, left())
	}

	// Without a key nothing is asked, and it is forgotten all the same.
	f.service.youtube = youtube.Unconnected()
	f.clock = f.clock.Add(3 * time.Hour)
	units := f.fake.Units()
	f.check(0)
	if n := f.count(`SELECT count(*) FROM youtube_videos WHERE duration_sec IS NOT NULL OR embeddable IS NOT NULL`); n != 0 || left() != 0 {
		t.Errorf("still there after 30 days: %d lengths, %d titles", n, left())
	}
	if f.fake.Units() != units {
		t.Error("YouTube was asked without a key")
	}
	if after := f.lessons(); !slices.Equal(before, after) || f.lesson(1).Title == "" {
		t.Errorf("the lessons changed: %v", after)
	}
}
