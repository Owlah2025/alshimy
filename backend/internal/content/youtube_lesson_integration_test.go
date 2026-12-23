//go:build integration

package content

import (
	"testing"

	"github.com/jackc/pgx/v5"
)

// marks reads the three columns that say what a lesson has to do with YouTube.
type marks struct {
	edited bool
	review string
	gone   bool
}

func (f *fixture) marks(id string) (m marks) {
	f.Helper()
	f.must(f.pool.QueryRow(f.ctx, `SELECT locally_edited, COALESCE(review_reason, ''), video_gone FROM items WHERE id = $1::uuid`, id).
		Scan(&m.edited, &m.review, &m.gone))
	return m
}

// TestWhatAnEditMeansForTheVideo holds the table of data-model.md, "items".
func TestWhatAnEditMeansForTheVideo(t *testing.T) {
	f := newFixture(t)
	series := f.series("سلسلة تجريبية", f.category("علم تجريبي"))
	const video = "https://youtu.be/testvid0001"

	number := 0
	fromYouTube := func() Item {
		f.Helper()
		number++
		input := lessonInput(number)
		input.VideoSource, input.YouTubeURL = Some("youtube"), Some(video)
		item, err := f.service.CreateLesson(f.ctx, f.actor, series.ID, input)
		f.must(err)
		if !f.marks(item.ID).edited || item.FollowsYouTube {
			f.Error("a lesson an admin made follows YouTube")
		}
		_, err = f.pool.Exec(f.ctx, `UPDATE items SET locally_edited = false, review_reason = 'video_gone', video_gone = true WHERE id = $1::uuid`, item.ID)
		f.must(err)
		return item
	}

	untouched, decided := marks{false, "video_gone", true}, marks{false, "", true}
	for name, test := range map[string]struct {
		input ItemInput
		want  marks
	}{
		"nothing new":          {ItemInput{Title: Some("درس تجريبي")}, untouched},
		"another number":       {ItemInput{Number: Some(900)}, untouched},
		"the same video again": {ItemInput{YouTubeURL: Some("https://www.youtube.com/watch?v=testvid0001")}, untouched},
		"another title":        {ItemInput{Title: Some("عنوان تاني")}, marks{true, "video_gone", true}},
		"another description":  {ItemInput{Description: Some("وصف")}, marks{true, "video_gone", true}},
		"another date":         {ItemInput{RecordedAt: Some("2020-01-01")}, marks{true, "video_gone", true}},
		"another video":        {ItemInput{YouTubeURL: Some("https://youtu.be/testvid0002")}, marks{true, "", false}},
		"no video":             {ItemInput{VideoSource: Some("none")}, marks{true, "", false}},
	} {
		t.Run(name, func(t *testing.T) {
			item := fromYouTube()
			if _, err := f.pool.Exec(f.ctx, `UPDATE items SET title = 'درس تجريبي' WHERE id = $1::uuid`, item.ID); err != nil {
				t.Fatal(err)
			}
			after, err := f.service.UpdateItem(f.ctx, f.actor, item.ID, item.Version, test.input)
			if err != nil {
				t.Fatal(err)
			}
			if got := f.marks(item.ID); got != test.want {
				t.Errorf("marks = %+v, want %+v", got, test.want)
			}
			if after.FollowsYouTube == test.want.edited || value(after.ReviewReason) != test.want.review {
				t.Errorf("answer: follows %t, review %q", after.FollowsYouTube, value(after.ReviewReason))
			}
		})
	}

	t.Run("a change of the state is a decision", func(t *testing.T) {
		item := fromYouTube()
		item, err := f.service.SetItemState(f.ctx, f.actor, item.ID, item.Version, StatePublished)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.marks(item.ID); got != decided {
			t.Errorf("marks = %+v, want %+v", got, decided)
		}
	})
}

// TestTheLengthOfAVideoIsNotStoredAsSound is the trap of data-model.md.
func TestTheLengthOfAVideoIsNotStoredAsSound(t *testing.T) {
	f := newFixture(t)
	input := lessonInput(1)
	input.VideoSource, input.YouTubeURL = Some("youtube"), Some("https://youtu.be/testvid0001")
	item, err := f.service.CreateLesson(f.ctx, f.actor, f.series("سلسلة تجريبية", f.category("علم تجريبي")).ID, input)
	f.must(err)
	_, err = f.pool.Exec(f.ctx, `INSERT INTO youtube_videos (youtube_video_id, duration_sec) VALUES ('testvid0001', 1800)`)
	f.must(err)

	item, err = f.service.UpdateItem(f.ctx, f.actor, item.ID, item.Version, ItemInput{Title: Some("عنوان تاني")})
	f.must(err)
	if item.VideoDurationSec == nil || *item.VideoDurationSec != 1800 {
		t.Errorf("the video's length = %v, want 1800", item.VideoDurationSec)
	}
	var stored *int
	f.must(f.pool.QueryRow(f.ctx, `SELECT duration_sec FROM items WHERE id = $1::uuid`, item.ID).Scan(&stored))
	if stored != nil || item.DurationSec != nil {
		t.Errorf("a lesson without sound has the length %v", stored)
	}
}

func TestTheSiteWritesWithoutAnAccount(t *testing.T) {
	f := newFixture(t)
	lesson := f.lesson(f.series("سلسلة تجريبية", f.category("علم تجريبي")), 1)
	f.must(f.service.write(f.ctx, func(tx pgx.Tx) error {
		return f.service.audit(f.ctx, tx, youTubeSync, "LESSON_HIDDEN", "LESSON", lesson.ID, 2, nil)
	}))
	var account *string
	var role, descriptor string
	f.must(f.pool.QueryRow(f.ctx, `SELECT actor_account_id::text, actor_role, actor_descriptor FROM audit_events
		WHERE target_id = $1 AND action = 'LESSON_HIDDEN'`, lesson.ID).Scan(&account, &role, &descriptor))
	if account != nil || role != "SYSTEM" || descriptor != "youtube-sync" {
		t.Errorf("actor = %v, %s, %s", account, role, descriptor)
	}
}

func TestOnePlaylistIsOneLiveSeries(t *testing.T) {
	f := newFixture(t)
	category := f.category("علم تجريبي")
	first, second := f.series("سلسلة تجريبية", category), f.series("سلسلة تجريبية تانية", category)
	give := func(id string) error {
		return f.service.write(f.ctx, func(tx pgx.Tx) error {
			_, err := tx.Exec(f.ctx, `UPDATE series SET youtube_playlist_id = 'PLtestmain0001' WHERE id = $1::uuid`, id)
			return err
		})
	}
	f.must(give(first.ID))
	if _, refused := give(second.ID).(*PlaylistImportedError); !refused {
		t.Error("two live series have one playlist")
	}
}
