//go:build integration

package content

import (
	"errors"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/youtube"
	"github.com/Owlah2025/alshimy/backend/internal/youtube/youtubetest"
)

// lecture makes a published lecture of a video.
func (f *syncFixture) lecture(video string) (id string) {
	f.Helper()
	types, err := f.service.ListTerms(f.ctx, ItemTypes)
	f.must(err)
	item, err := f.service.CreateStandalone(f.ctx, f.actor, ItemInput{
		ItemTypeID: Some(types[0].ID), CategoryID: Some(f.category.ID), Title: Some("محاضرة تجريبية"), RecordedAt: Some("2026-01-01"),
		VideoSource: Some("youtube"), YouTubeURL: Some(YouTubeURL(video)),
	})
	f.must(err)
	return f.setState(item.ID, StatePublished).ID
}

func (f *syncFixture) lectures(n int) (ids, videos []string) {
	f.Helper()
	f.fakeDo(youtubetest.Command{Do: "create_playlist", Playlist: "PLtestlecture1"})
	for index := range n {
		videos = append(videos, f.newVideo("PLtestlecture1", 500+index))
		ids = append(ids, f.lecture(videos[index]))
	}
	f.looks()
	return ids, videos
}

// twoLooks lets a day pass and then the time between two looks.
func (f *syncFixture) twoLooks() {
	f.Helper()
	f.clock = f.clock.Add(videoCheckEvery)
	f.looks()
	f.clock = f.clock.Add(secondLook)
	f.looks()
}

func (f *syncFixture) hiddenByTheSite() int {
	f.Helper()
	return f.count(`SELECT count(*) FROM items WHERE hidden_reason = 'removed_from_youtube'`)
}

// wantUnfound checks the question about the whole site: 0 when there is none.
func (f *syncFixture) wantUnfound(when string, lessons int) UnfoundVideos {
	f.Helper()
	question, err := f.service.UnfoundVideos(f.ctx)
	f.must(err)
	if question.Limit != checkMayHide || question.Lessons == nil || len(question.Lessons) != lessons {
		f.Errorf("%s: %+v, want %d lessons", when, question, lessons)
	}
	return question
}

func (f *syncFixture) wantHidden(when string, want int) {
	f.Helper()
	if n := f.hiddenByTheSite(); n != want {
		f.Errorf("%s: %d hidden, want %d", when, n, want)
	}
}

func (f *syncFixture) confirmUnfound(expected, hide int) {
	f.Helper()
	n, err := f.service.ConfirmUnfound(f.ctx, f.actor, expected)
	f.must(err)
	if n != hide {
		f.Errorf("%d hidden, want %d", n, hide)
	}
}

// FR-018: three go by themselves, and from the fourth on none does.
func TestOneRunOfTheCheckHidesAFewLessons(t *testing.T) {
	t.Run("as many as it may", func(t *testing.T) {
		f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
		ids, videos := f.lectures(checkMayHide)
		f.privacy("private", videos...)
		f.twoLooks()
		f.wantUnfound("hidden", 0)
		for _, id := range ids {
			f.wantStatus("three lectures", id, hidden)
		}
	})
	t.Run("one more, of every kind together", func(t *testing.T) {
		f := newSyncFixture(t, youtubetest.MainPlaylist, func(input *ImportInput) { input.SyncEnabled = Some(false) })
		small, videos := f.byHand(3)
		lectures, spoken := f.lectures(1)
		f.privacy("private", videos[0], videos[1], youtubetest.VideoID(1), spoken[0])
		f.clock = f.clock.Add(videoCheckEvery)
		f.looks()
		f.wantHidden("one look", 0)
		f.clock = f.clock.Add(secondLook)
		f.looks()
		f.wantHidden("two looks", 0)
		f.wantHeld("no brake in a small series", small, 0)
		question := f.wantUnfound("four", 4)
		last := question.Lessons[3]
		if last.ID != lectures[0] || last.SeriesTitle != nil || last.Number != nil || last.Title != "محاضرة تجريبية" {
			t.Errorf("the lecture = %+v", last)
		}
		if first := question.Lessons[0]; first.SeriesTitle == nil || first.Number == nil {
			t.Errorf("a lesson = %+v", first)
		}
		f.days(3)
		f.wantHidden("nobody answered for three days", 0)
		f.wantUnfound("nobody answered for three days", 4)

		f.confirmUnfound(4, 4)
		f.wantUnfound("confirmed", 0)
		f.wantHidden("confirmed", 4)
		if n := f.count(`SELECT count(*) FROM audit_events WHERE action IN ('LESSON_HIDDEN', 'ITEM_HIDDEN') AND actor_account_id = $1::uuid`, f.actor.AccountID); n != 4 {
			t.Errorf("%d events of the admin", n)
		}
		// The admin's answer takes nothing from what the check may do.
		f.privacy("private", videos[2])
		f.twoLooks()
		f.wantHidden("one more", 5)
	})
	t.Run("they come back", func(t *testing.T) {
		f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
		ids, videos := f.lectures(checkMayHide + 1)
		f.privacy("private", videos...)
		f.twoLooks()
		f.wantUnfound("missing", checkMayHide+1)
		f.privacy("public", videos...)
		f.clock = f.clock.Add(heldLook)
		f.looks()
		f.wantUnfound("back", 0)
		for _, id := range ids {
			f.wantStatus("back", id, published)
		}
	})
}

// YouTube answers for a day and a half, well formed, that nothing is there. The
// lectures are looked at one after another, so at first there are never more
// than two that wait: only counting what the run has hidden stops it.
func TestWrongAnswerCannotEmptyTheSitePartByPart(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	const lectures = 12
	f.lectures(lectures)
	_, err := f.pool.Exec(f.ctx, `UPDATE youtube_videos SET check_next_at = $1::timestamptz + (2 * n.place || ' hours')::interval
		FROM (SELECT youtube_video_id AS id, row_number() OVER (ORDER BY youtube_video_id) AS place FROM youtube_videos WHERE youtube_video_id LIKE 'testhand5%') AS n
		WHERE id = youtube_video_id`, f.clock)
	f.must(err)
	f.fakeDo(youtubetest.Command{Do: "fail", As: "empty"})
	most := 0
	for range 36 {
		f.clock = f.clock.Add(time.Hour)
		f.looks()
		most = max(most, f.hiddenByTheSite())
	}
	if most != checkMayHide {
		t.Errorf("%d hidden, want %d", most, checkMayHide)
	}
	f.wantUnfound("the others wait", lectures-checkMayHide)

	f.fakeDo(youtubetest.Command{Do: "work"})
	f.days(1)
	f.wantUnfound("YouTube is right again", 0)
	f.wantHidden("nothing more", checkMayHide)
	if n := f.count(`SELECT count(*) FROM items WHERE review_reason = 'video_back'`); n != checkMayHide {
		t.Errorf("%d lectures are called back", n)
	}
}

func TestEveryDayHasItsOwnRun(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	_, videos := f.lectures(8)
	f.privacy("private", videos[:3]...)
	f.twoLooks()
	f.wantHidden("the first three", 3)
	f.privacy("private", videos[3:5]...)
	f.twoLooks()
	f.wantHidden("two on the next day", 5)

	f.privacy("private", videos[5:7]...)
	_, err := f.pool.Exec(f.ctx, `UPDATE youtube_videos SET check_next_at = $2 WHERE youtube_video_id = ANY($1)`, videos[5:7], f.clock)
	f.must(err)
	f.looks()
	f.clock = f.clock.Add(secondLook)
	f.looks()
	f.wantHidden("two more on the same day", 5)
	f.wantUnfound("two more on the same day", 2)

	// Tomorrow is no answer, and one that goes missing meanwhile joins them.
	f.days(3)
	f.wantHidden("three days later", 5)
	f.wantUnfound("three days later", 2)
	f.privacy("private", videos[7])
	f.days(2)
	f.wantUnfound("one more", 3)
	f.confirmUnfound(3, 3)
	f.wantHidden("confirmed", 8)
}

// Four are missing and one is back. The other three are few enough now, but
// what was seen of them is old: they are hidden after their next look, not before.
func TestFewerLessonsAreLookedAtAgainFirst(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	_, videos := f.lectures(checkMayHide + 1)
	f.privacy("private", videos...)
	f.twoLooks()
	f.wantUnfound("all", checkMayHide+1)
	f.privacy("public", videos...)
	_, err := f.pool.Exec(f.ctx, `UPDATE youtube_videos SET check_next_at = $2 WHERE youtube_video_id = $1`, videos[0], f.clock)
	f.must(err)
	f.looks()
	f.wantUnfound("one is back", 0)
	f.wantHidden("one is back", 0)
	f.privacy("private", videos[1])
	f.clock = f.clock.Add(heldLook)
	f.looks()
	f.wantHidden("two more are back", 1)
}

// A series whose brake holds asks for itself, and the sync works by its own rule.
func TestWhatTheRunDoesNotCount(t *testing.T) {
	t.Run("a held series", func(t *testing.T) {
		f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
		id, videos := f.byHand(5)
		_, spoken := f.lectures(checkMayHide)
		f.privacy("private", append(videos, spoken...)...)
		f.twoLooks()
		f.wantHeld("all five", id, 5)
		f.wantUnfound("only the lectures", 0)
		f.wantHidden("only the lectures", checkMayHide)
	})
	t.Run("what the sync hides", func(t *testing.T) {
		f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
		_, spoken := f.lectures(checkMayHide)
		for n := 1; n <= 5; n++ {
			f.fakeDo(youtubetest.Command{Do: "remove", Playlist: youtubetest.MainPlaylist, Video: value(f.lesson(n).YouTubeVideoID)})
		}
		f.privacy("private", spoken...)
		f.press()
		f.twoLooks()
		f.press()
		f.wantUnfound("both", 0)
		f.wantHidden("both", 5+checkMayHide)
	})
}

// The sync reads the same series every half hour. What the check only asks about
// is not hidden behind its back.
func TestSyncLeavesTheQuestionAlone(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	f.fakeDo(youtubetest.Command{Do: "create_playlist", Playlist: "PLtestbyhand1"})
	videos := []string{}
	for n := range 4 {
		videos = append(videos, f.newVideo("PLtestbyhand1", n))
		f.addLesson(f.id, 100+n, videos[n])
	}
	f.looks()
	f.privacy("private", videos...)
	f.twoLooks()
	f.press()
	f.days(1)
	f.wantHeld("four of 28", f.id, 0)
	f.wantUnfound("four", 4)
	f.wantHidden("four", 0)
}

func TestAdminConfirmsUnfoundVideos(t *testing.T) {
	missing := func(t *testing.T, lectures, missing int) (*syncFixture, []string) {
		f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
		_, videos := f.lectures(lectures)
		f.privacy("private", videos[:missing]...)
		f.twoLooks()
		f.wantUnfound("missing", missing)
		return f, videos
	}
	t.Run("one is back", func(t *testing.T) {
		f, videos := missing(t, 5, 5)
		f.privacy("public", videos[0])
		f.confirmUnfound(5, 4)
		f.wantUnfound("confirmed", 0)
	})
	t.Run("all are back", func(t *testing.T) {
		f, videos := missing(t, 4, 4)
		f.privacy("public", videos...)
		f.confirmUnfound(4, 0)
		f.wantHidden("back", 0)
		f.confirmUnfound(4, 0)
	})
	t.Run("more than the admin saw", func(t *testing.T) {
		f, _ := missing(t, 5, 5)
		_, err := f.service.ConfirmUnfound(f.ctx, f.actor, 4)
		var changed *MissingChangedError
		if !errors.As(err, &changed) || changed.Count != 5 {
			t.Fatalf("err = %v", err)
		}
		f.wantHidden("asked again", 0)
		f.wantUnfound("asked again", 5)
	})
	t.Run("no answer", func(t *testing.T) {
		f, _ := missing(t, 4, 4)
		for _, failure := range []struct {
			as      string
			outcome youtube.Outcome
		}{{"500", youtube.Unavailable}, {"quota", youtube.Quota}} {
			f.fakeDo(youtubetest.Command{Do: "fail", As: failure.as})
			if _, err := f.service.ConfirmUnfound(f.ctx, f.actor, 4); youtube.OutcomeOf(err) != failure.outcome {
				t.Errorf("%s: %v", failure.as, err)
			}
		}
		f.wantHidden("no answer", 0)
		f.wantUnfound("no answer", 4)
	})
}
