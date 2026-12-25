//go:build integration

package content

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/youtube"
	"github.com/Owlah2025/alshimy/backend/internal/youtube/youtubetest"
)

// syncFixture is a series imported from the main playlist, 24 lessons of 26
// videos, and a clock that only moves when a test moves it.
type syncFixture struct {
	*youTubeFixture
	id    string
	clock time.Time
}

func newSyncFixture(t *testing.T, playlist string, change func(*ImportInput)) *syncFixture {
	t.Helper()
	f := &syncFixture{youTubeFixture: newYouTubeFixture(t), clock: time.Now().UTC().Truncate(time.Second)}
	f.service.now = func() time.Time { return f.clock }
	input := f.input(playlist)
	if change != nil {
		change(&input)
	}
	result, err := f.service.ImportPlaylist(f.ctx, f.actor, input)
	f.must(err)
	f.id = result.Series.ID
	return f
}

// due moves the clock to the next sync and runs it.
func (f *syncFixture) due() error {
	f.Helper()
	f.clock = f.clock.Add(defaultSyncInterval)
	found, err := f.service.SyncDue(f.ctx)
	if !found {
		f.Fatalf("no series was due: %v", err)
	}
	return err
}

func (f *syncFixture) synced() {
	f.Helper()
	f.must(f.due())
}

func (f *syncFixture) add(video string, at *int) {
	f.Helper()
	title, published := "درس تجريبي جديد "+video, f.clock
	f.fakeDo(youtubetest.Command{Do: "add", Playlist: f.playlist(), Video: video, At: at, Title: &title, PublishedAt: &published, DurationSec: ptr(1200)})
}

func (f *syncFixture) playlist() (id string) {
	f.Helper()
	f.must(f.pool.QueryRow(f.ctx, `SELECT youtube_playlist_id FROM series WHERE id = $1::uuid`, f.id).Scan(&id))
	return id
}

// lessons are "number video state", in number order, without the trash.
func (f *syncFixture) lessons() []string {
	f.Helper()
	lessons, err := collect(f.ctx, f.pool, pgx.RowTo[string], `
		SELECT number || ' ' || COALESCE(youtube_video_id, '-') || ' ' || state FROM items
		 WHERE series_id = $1::uuid AND deleted_at IS NULL ORDER BY number`, f.id)
	f.must(err)
	return lessons
}

func (f *syncFixture) wantNew(before []string, want ...string) {
	f.Helper()
	after := f.lessons()
	if !slices.Equal(after, append(slices.Clone(before), want...)) {
		f.Errorf("lessons = %v\nwant %v and %v", after, before, want)
	}
}

func (f *syncFixture) lesson(number int) Item {
	f.Helper()
	series, err := f.service.GetSeries(f.ctx, f.id)
	f.must(err)
	for _, lesson := range series.Lessons {
		if *lesson.Number == number {
			return lesson
		}
	}
	f.Fatalf("no lesson %d", number)
	return Item{}
}

func (f *syncFixture) byLink(number int, video string) Item {
	f.Helper()
	item, err := f.service.CreateLesson(f.ctx, f.actor, f.id, ItemInput{
		Number: Some(number), Title: Some("درس تجريبي بالرابط"), RecordedAt: Some("2026-01-01"),
		VideoSource: Some("youtube"), YouTubeURL: Some(YouTubeURL(video)),
	})
	f.must(err)
	return item
}

type syncState struct {
	Problem                  *string
	Failed, Next, LastSynced *time.Time
	Claimed                  bool
}

func (f *syncFixture) state() syncState {
	f.Helper()
	state, err := one(f.ctx, f.pool, pgx.RowToStructByPos[syncState], `
		SELECT sync_problem, sync_failed_at, sync_next_at, last_synced_at, sync_claim IS NOT NULL FROM series WHERE id = $1::uuid`, f.id)
	f.must(err)
	return state
}

func (f *syncFixture) wantNext(want time.Time) {
	f.Helper()
	if next := f.state().Next; next == nil || !next.Equal(want) {
		f.Errorf("next sync = %v, want %v", next, want)
	}
}

func TestSyncAddsNewVideos(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	before := f.lessons()
	f.add("testnew0001", nil)
	f.add("testnew0002", nil)
	if found, err := f.service.SyncDue(f.ctx); found || err != nil {
		t.Fatalf("a series was synced before its time: %v", err)
	}
	f.synced()
	f.wantNew(before, "25 testnew0001 published", "26 testnew0002 published")
	added := f.lesson(25)
	if added.Title != "درس تجريبي جديد testnew0001" || !added.FollowsYouTube || value(added.YouTubeURL) == "" {
		t.Errorf("the new lesson = %+v", added)
	}
	f.wantNext(f.clock.Add(defaultSyncInterval))
	if n := f.count(`SELECT count(*) FROM audit_events WHERE actor_role = 'SYSTEM' AND actor_descriptor = 'youtube-sync'
		AND actor_account_id IS NULL AND action IN ('SERIES_SYNCED', 'LESSON_CREATED')`); n != 3 {
		t.Errorf("%d events by the site, want 3", n)
	}
	if n := f.count(`SELECT count(*) FROM public_items WHERE series_id = $1::uuid AND number = 25 AND duration_sec = 1200`, f.id); n != 1 {
		t.Error("the new lesson is not public with its length")
	}
	// An admin sees at once what was added, before the time has come.
	f.add("testnew0003", nil)
	result, err := f.service.SyncSeries(f.ctx, f.actor, f.id)
	f.must(err)
	if result != (SyncResult{Added: 1, LeftOut: 2}) {
		t.Errorf("result = %+v", result)
	}
	if n := f.count(`SELECT count(*) FROM audit_events WHERE action = 'SERIES_SYNCED' AND actor_account_id = $1::uuid`, f.actor.AccountID); n != 1 {
		t.Error("the admin's sync is not recorded under their name")
	}
}

func TestSyncFromTheEnd(t *testing.T) {
	f := newSyncFixture(t, youtubetest.NewestFirstPlaylist, func(input *ImportInput) { input.FromEnd = true })
	before := f.lessons()
	f.add("testnew0001", ptr(0))
	f.add("testnew0002", ptr(0))
	f.synced()
	f.wantNew(before, "4 testnew0001 published", "5 testnew0002 published")
}

// SC-004: nothing on YouTube, nothing here.
func TestSyncWithoutAChange(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	print := func() (state string) {
		f.must(f.pool.QueryRow(f.ctx, `SELECT concat_ws('|',
			(SELECT string_agg(concat(id, version, updated_at), ',' ORDER BY id) FROM series),
			(SELECT string_agg(concat(id, version, updated_at), ',' ORDER BY id) FROM items),
			(SELECT string_agg(concat(youtube_video_id, handled, left_out, title, position, missing_since, gone), ',' ORDER BY youtube_video_id) FROM series_videos),
			(SELECT count(*) FROM audit_events))`).Scan(&state))
		return state
	}
	before, unitsBefore := print(), f.fake.Units()
	for range 100 {
		f.synced()
	}
	if print() != before {
		t.Error("a sync without a change changed something")
	}
	// The list, and the one closed video that YouTube still describes. The lessons are not read again.
	if units := f.fake.Units() - unitsBefore; units != 300 {
		t.Errorf("%d units for 100 syncs, want 300", units)
	}
	if last := f.state().LastSynced; last == nil || !last.Equal(f.clock) {
		t.Errorf("last synced = %v", last)
	}
}

// FR-012: whatever an admin did with a lesson, its video makes no second one.
func TestSyncMakesNoSecondLesson(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	edited, moved, hidden, deleted, purged, replaced := f.lesson(1), f.lesson(2), f.lesson(3), f.lesson(4), f.lesson(5), f.lesson(6)
	_, err := f.service.UpdateItem(f.ctx, f.actor, edited.ID, edited.Version, ItemInput{Title: Some("عنوان تجريبي من الأدمن")})
	f.must(err)
	_, err = f.service.UpdateItem(f.ctx, f.actor, moved.ID, moved.Version, ItemInput{Number: Some(90)})
	f.must(err)
	_, err = f.service.SetItemState(f.ctx, f.actor, hidden.ID, hidden.Version, StateHidden)
	f.must(err)
	f.must(f.service.DeleteItem(f.ctx, f.actor, deleted.ID, deleted.Version))
	_, err = f.pool.Exec(f.ctx, `DELETE FROM items WHERE id = $1::uuid`, purged.ID)
	f.must(err)
	_, err = f.service.UpdateItem(f.ctx, f.actor, replaced.ID, replaced.Version, ItemInput{YouTubeURL: Some(YouTubeURL("otherchoice"))})
	f.must(err)

	before := f.lessons()
	f.synced()
	f.synced()
	f.wantNew(before)
	// The numbers go on from the highest one.
	f.add("testnew0001", nil)
	f.synced()
	f.wantNew(before, "91 testnew0001 published")
}

func TestSyncKnowsVideosAddedByLink(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	draft := f.byLink(25, "testnew0001")
	chosen := f.lesson(1)
	_, err := f.service.UpdateItem(f.ctx, f.actor, chosen.ID, chosen.Version, ItemInput{YouTubeURL: Some(YouTubeURL("testnew0002"))})
	f.must(err)
	// Video 7 was private at the import, and an admin made its lesson by hand.
	f.byLink(26, youtubetest.VideoID(7))
	f.fakeDo(youtubetest.Command{Do: "set", Video: youtubetest.VideoID(7), Privacy: ptr("public")})
	f.add("testnew0001", nil)
	f.add("testnew0002", nil)

	before := f.lessons()
	f.synced()
	f.wantNew(before)
	if state := f.lesson(25).State; state != StateDraft {
		t.Errorf("the draft became %s", state)
	}
	// From now on the video is known, also when its lesson is deleted.
	f.must(f.service.DeleteItem(f.ctx, f.actor, draft.ID, draft.Version))
	before = f.lessons()
	f.synced()
	f.wantNew(before)

	// A lesson in the trash, or in another series, is not one of this series.
	trashed := f.byLink(27, "testnew0003")
	f.must(f.service.DeleteItem(f.ctx, f.actor, trashed.ID, trashed.Version))
	other := f.series("سلسلة تجريبية تانية", f.category)
	_, err = f.service.CreateLesson(f.ctx, f.actor, other.ID, ItemInput{
		Number: Some(1), Title: Some("درس تجريبي"), RecordedAt: Some("2026-01-01"), VideoSource: Some("youtube"), YouTubeURL: Some(YouTubeURL("testnew0004")),
	})
	f.must(err)
	f.add("testnew0003", nil)
	f.add("testnew0004", nil)
	f.synced()
	f.wantNew(before, "27 testnew0003 published", "28 testnew0004 published")
}

// FR-013: a video that was left out is looked at again.
func TestSyncComesBackToLeftOutVideos(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	before := f.lessons()
	f.add("testnew0001", nil)
	f.fakeDo(youtubetest.Command{Do: "set", Video: "testnew0001", UploadStatus: ptr("uploaded")})
	f.fakeDo(youtubetest.Command{Do: "add", Playlist: youtubetest.MainPlaylist, Video: "testlive001", Title: ptr("درس تجريبي مباشر")})
	f.fakeDo(youtubetest.Command{Do: "start_live", Video: "testlive001"})
	f.synced()
	f.wantNew(before)
	reasons := func() string {
		rows, err := collect(f.ctx, f.pool, pgx.RowTo[string],
			`SELECT youtube_video_id || ':' || left_out FROM series_videos WHERE left_out IS NOT NULL ORDER BY "position"`)
		f.must(err)
		return strings.Join(rows, " ")
	}
	if got := reasons(); got != "testvid0007:private testvid0019:not_embeddable testnew0001:processing testlive001:live" {
		t.Errorf("left out = %s", got)
	}

	f.fakeDo(youtubetest.Command{Do: "set", Video: "testnew0001", UploadStatus: ptr("processed")})
	f.synced()
	f.fakeDo(youtubetest.Command{Do: "end_live", Video: "testlive001", DurationSec: ptr(3600)})
	f.fakeDo(youtubetest.Command{Do: "set", Video: youtubetest.VideoID(7), Privacy: ptr("public")})
	f.fakeDo(youtubetest.Command{Do: "remove", Playlist: youtubetest.MainPlaylist, Video: youtubetest.VideoID(19)})
	f.synced()
	f.wantNew(before, "25 testnew0001 published", "26 testvid0007 published", "27 testlive001 published")
	// One that left the playlist without ever being a lesson is forgotten.
	if got := reasons(); got != "" {
		t.Errorf("left out = %s", got)
	}
	if n := f.count(`SELECT count(*) FROM series_videos WHERE youtube_video_id = 'testvid0019'`); n != 0 {
		t.Error("the video that left is still remembered")
	}
}

func TestWhichSeriesAreSynced(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	f.add("testnew0001", nil)
	before := f.lessons()
	nothingDue := func(name string) {
		t.Helper()
		f.clock = f.clock.Add(24 * time.Hour)
		if found, err := f.service.SyncDue(f.ctx); found || err != nil {
			t.Errorf("%s: a series was synced: %v", name, err)
		}
		f.wantNew(before)
	}
	series, err := f.service.GetSeries(f.ctx, f.id)
	f.must(err)

	f.must(f.service.DeleteSeries(f.ctx, f.actor, f.id, series.Version))
	f.clock = f.clock.Add(24 * time.Hour)
	if found, err := f.service.SyncDue(f.ctx); found || err != nil {
		t.Errorf("in the trash: a series was synced: %v", err)
	}
	_, err = f.service.SyncSeries(f.ctx, f.actor, f.id)
	f.want(err, ErrNotFound)
	series, err = f.service.RestoreSeries(f.ctx, f.actor, f.id, series.Version+1)
	f.must(err)

	_, err = f.pool.Exec(f.ctx, `UPDATE series SET sync_enabled = false, sync_next_at = NULL`)
	f.must(err)
	nothingDue("off")
	_, err = f.service.SyncSeries(f.ctx, f.actor, f.id)
	f.wantField(err, "sync_enabled", CodeInvalid)
	byHand := f.series("سلسلة تجريبية يدوية", f.category)
	_, err = f.service.SyncSeries(f.ctx, f.actor, byHand.ID)
	f.wantField(err, "sync_enabled", CodeInvalid)

	// A hidden series is kept up to date, so it is complete when it comes back.
	_, err = f.service.SetSeriesState(f.ctx, f.actor, f.id, series.Version, StateHidden)
	f.must(err)
	_, err = f.pool.Exec(f.ctx, `UPDATE series SET sync_enabled = true, sync_next_at = $2 WHERE id = $1::uuid`, f.id, f.clock)
	f.must(err)
	f.synced()
	f.wantNew(before, "25 testnew0001 published")
	if n := f.count(`SELECT count(*) FROM public_items`); n != 0 {
		t.Errorf("%d lessons of a hidden series are public", n)
	}
}

func TestCompletedSeriesIsSyncedEverySixHours(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, func(input *ImportInput) { input.Status = "completed" })
	f.wantNext(f.clock.Add(6 * time.Hour))
	f.clock = f.clock.Add(5 * time.Hour)
	if found, _ := f.service.SyncDue(f.ctx); found {
		t.Fatal("synced after five hours")
	}
	f.clock = f.clock.Add(time.Hour)
	f.fakeDo(youtubetest.Command{Do: "remove", Playlist: youtubetest.MainPlaylist, Video: youtubetest.VideoID(3)})
	found, err := f.service.SyncDue(f.ctx)
	if !found || err != nil {
		t.Fatalf("not synced after six hours: %v", err)
	}
	// Something is missing: the second look does not wait six hours.
	f.wantNext(f.clock.Add(defaultSyncInterval))
	f.synced()
	f.wantNext(f.clock.Add(6 * time.Hour))
	if n := f.count(`SELECT count(*) FROM series WHERE status = 'completed' AND version = 1`); n != 1 {
		t.Error("the sync changed the series")
	}
}

func TestVideoIsGoneAfterTwoReadings(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	missing := func() (rows []string) {
		t.Helper()
		rows, err := collect(f.ctx, f.pool, pgx.RowTo[string],
			`SELECT youtube_video_id || CASE WHEN gone THEN ' gone' ELSE '' END FROM series_videos WHERE missing_since IS NOT NULL ORDER BY 1`)
		f.must(err)
		return rows
	}
	press := func() {
		t.Helper()
		_, err := f.service.SyncSeries(f.ctx, f.actor, f.id)
		f.must(err)
	}
	left, private, removed := youtubetest.VideoID(1), youtubetest.VideoID(2), youtubetest.VideoID(3)
	f.fakeDo(youtubetest.Command{Do: "remove", Playlist: youtubetest.MainPlaylist, Video: left})
	f.fakeDo(youtubetest.Command{Do: "set", Video: private, Privacy: ptr("private")})
	f.fakeDo(youtubetest.Command{Do: "delete", Video: removed})
	press()
	if got := missing(); !slices.Equal(got, []string{left, private, removed}) {
		t.Errorf("after one reading: %v", got)
	}
	// Two presses in a row are one look.
	f.clock = f.clock.Add(9 * time.Minute)
	press()
	if got := missing(); !slices.Equal(got, []string{left, private, removed}) {
		t.Errorf("after nine minutes: %v", got)
	}
	f.fakeDo(youtubetest.Command{Do: "set", Video: private, Privacy: ptr("public")})
	f.clock = f.clock.Add(time.Minute)
	press()
	if got := missing(); !slices.Equal(got, []string{left + " gone", removed + " gone"}) {
		t.Errorf("after ten minutes: %v", got)
	}
	f.fakeDo(youtubetest.Command{Do: "add", Playlist: youtubetest.MainPlaylist, Video: left})
	press()
	if got := missing(); !slices.Equal(got, []string{removed + " gone"}) {
		t.Errorf("after one came back: %v", got)
	}
	if n := len(f.lessons()); n != 24 {
		t.Errorf("%d lessons", n)
	}
}

// An old reading that arrives after a newer one is thrown away.
func TestOldReadingIsThrownAway(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	before := f.lessons()
	f.add("testnew0001", nil)
	f.clock = f.clock.Add(defaultSyncInterval)
	old := f.claim()
	places, err := f.service.readChanges(f.ctx, youtube.UseSync, old)
	f.must(err)

	// While it runs, nobody else starts.
	_, err = f.service.SyncSeries(f.ctx, f.actor, f.id)
	f.want(err, ErrSyncRunning)
	if found, err := f.service.SyncDue(f.ctx); found || err != nil {
		t.Errorf("a second sync started: %v", err)
	}

	f.clock = f.clock.Add(syncClaimTime)
	f.fakeDo(youtubetest.Command{Do: "remove", Playlist: youtubetest.MainPlaylist, Video: "testnew0001"})
	_, err = f.service.SyncSeries(f.ctx, f.actor, f.id)
	f.must(err)
	_, err = f.service.storeReading(f.ctx, youTubeSync, old, places)
	f.want(err, ErrSyncRunning)
	f.must(f.service.storeSyncProblem(f.ctx, old, errors.New("late")))
	f.wantNew(before)
	if state := f.state(); state.Problem != nil {
		t.Errorf("the late failure was stored: %s", *state.Problem)
	}
}

func (f *syncFixture) claim() syncClaim {
	f.Helper()
	claim, err := one(f.ctx, f.pool, scanSyncClaim, fmt.Sprintf(claimSeriesSQL, `SELECT id FROM series WHERE id = $3::uuid AND $1::timestamptz IS NOT NULL`),
		f.clock, f.clock.Add(syncClaimTime), f.id)
	f.must(err)
	return claim
}

// The admin turned the sync off, or deleted the series, while YouTube was read.
func TestSyncTurnedOffMeanwhile(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	before := f.lessons()
	f.add("testnew0001", nil)
	claim := f.claim()
	places, err := f.service.readChanges(f.ctx, youtube.UseSync, claim)
	f.must(err)
	_, err = f.pool.Exec(f.ctx, `UPDATE series SET sync_enabled = false, sync_next_at = NULL`)
	f.must(err)
	_, err = f.service.storeReading(f.ctx, youTubeSync, claim, places)
	f.must(err)
	f.wantNew(before)
	if state := f.state(); state.Claimed || state.Next != nil {
		t.Errorf("state = %+v", state)
	}
}

func TestSyncProblems(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	print := func() (state string) {
		f.must(f.pool.QueryRow(f.ctx, `SELECT concat_ws('|', (SELECT string_agg(i::text, ',' ORDER BY i.id) FROM items i),
			(SELECT string_agg(v::text, ',' ORDER BY v.youtube_video_id) FROM series_videos v),
			(SELECT concat(version, updated_at, last_synced_at) FROM series), (SELECT count(*) FROM audit_events))`).Scan(&state))
		return state
	}
	f.fakeDo(youtubetest.Command{Do: "add", Playlist: youtubetest.MainPlaylist, Video: "testnew0001", Title: ptr("درس تجريبي")})
	before, first := print(), f.clock.Add(defaultSyncInterval)
	// "half" needs a second page and has a test of its own.
	for _, c := range []struct{ name, problem string }{{"500", syncUnavailable}, {"rate", syncUnavailable}, {"empty", syncPlaylistGone}} {
		f.fakeDo(youtubetest.Command{Do: "fail", As: c.name})
		if err := f.due(); err == nil {
			t.Errorf("%s: no error for the log", c.name)
		}
		state := f.state()
		if value(state.Problem) != c.problem || state.Failed == nil || !state.Failed.Equal(first) || state.Claimed {
			t.Errorf("%s: state = %+v", c.name, state)
		}
		f.wantNext(f.clock.Add(defaultSyncInterval))
		if print() != before {
			t.Errorf("%s: something else was written", c.name)
		}
	}

	// The playlist answers, and has nothing in it any more.
	f.fakeDo(youtubetest.Command{Do: "work"})
	f.fakeDo(youtubetest.Command{Do: "create_playlist", Playlist: youtubetest.MainPlaylist})
	if err := f.due(); youtube.OutcomeOf(err) != youtube.Unavailable || value(f.state().Problem) != syncUnavailable || print() != before {
		t.Errorf("an empty playlist: %v, %+v", err, f.state())
	}
	f.fakeDo(youtubetest.Command{Do: "delete_playlist", Playlist: youtubetest.MainPlaylist})
	if err := f.due(); youtube.OutcomeOf(err) != youtube.NotFound || value(f.state().Problem) != syncPlaylistGone || print() != before {
		t.Errorf("a deleted playlist: %v, %+v", err, f.state())
	}

	// The day's limit: not again before the next day of YouTube.
	f.fakeDo(youtubetest.Command{Do: "reset"})
	f.fakeDo(youtubetest.Command{Do: "fail", As: "quota"})
	if err := f.due(); youtube.OutcomeOf(err) != youtube.Quota || value(f.state().Problem) != syncQuota {
		t.Errorf("quota: %v, %+v", err, f.state())
	}
	next, err := youtube.NextDay(f.clock)
	f.must(err)
	f.wantNext(next)
	f.fakeDo(youtubetest.Command{Do: "work"})
	_, err = f.pool.Exec(f.ctx, `DELETE FROM youtube_usage`)
	f.must(err)
	f.clock = next
	if found, err := f.service.SyncDue(f.ctx); !found || err != nil {
		t.Fatalf("the next day: %v", err)
	}
	if state := f.state(); state.Problem != nil || state.Failed != nil || !state.LastSynced.Equal(next) {
		t.Errorf("a good sync left the problem: %+v", state)
	}
}

func TestSyncOfALongPlaylistStopsInTheMiddle(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	before := f.lessons()
	for n := range 60 {
		f.fakeDo(youtubetest.Command{Do: "add", Playlist: youtubetest.MainPlaylist, Video: fmt.Sprintf("testmany%03d", n), Title: ptr("درس تجريبي"), DurationSec: ptr(600)})
	}
	f.fakeDo(youtubetest.Command{Do: "fail", As: "half"})
	if err := f.due(); err == nil || value(f.state().Problem) != syncUnavailable {
		t.Errorf("half a list: %v, %+v", err, f.state())
	}
	f.wantNew(before)
	f.fakeDo(youtubetest.Command{Do: "work"})
	f.synced()
	if n := len(f.lessons()); n != 84 {
		t.Errorf("%d lessons, want 84", n)
	}
}

// A worker that is stopped says nothing about YouTube, and its claim ends.
func TestStoppedSyncLeavesAClaimThatEnds(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	f.add("testnew0001", nil)
	f.clock = f.clock.Add(defaultSyncInterval)
	f.fake.SetDelay(time.Second)
	ctx, stop := context.WithCancel(f.ctx)
	time.AfterFunc(200*time.Millisecond, stop)
	if found, err := f.service.SyncDue(ctx); !found || err == nil {
		t.Fatalf("found %t, error %v", found, err)
	}
	f.fake.SetDelay(0)
	if state := f.state(); !state.Claimed || state.Problem != nil {
		t.Errorf("state = %+v", state)
	}
	if found, _ := f.service.SyncDue(f.ctx); found {
		t.Error("the claim was ignored")
	}
	f.clock = f.clock.Add(syncClaimTime)
	if found, err := f.service.SyncDue(f.ctx); !found || err != nil {
		t.Errorf("after the claim: %t, %v", found, err)
	}
	if n := len(f.lessons()); n != 25 {
		t.Errorf("%d lessons", n)
	}
}

// Two workers and ten series: each is synced once.
func TestTwoWorkersSyncEachSeriesOnce(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	for n := range 9 {
		playlist, video := fmt.Sprintf("PLtestmany%03d", n), fmt.Sprintf("testten%04d", n)
		f.fakeDo(youtubetest.Command{Do: "create_playlist", Playlist: playlist})
		f.fakeDo(youtubetest.Command{Do: "add", Playlist: playlist, Video: video, Title: ptr("درس تجريبي"), DurationSec: ptr(600)})
		_, err := f.service.ImportPlaylist(f.ctx, f.actor, f.input(playlist))
		f.must(err)
	}
	f.clock = f.clock.Add(defaultSyncInterval)
	lists := func() (count int) {
		for _, call := range f.fake.Calls() {
			if call.Path == "playlists" {
				count++
			}
		}
		return count
	}
	before := lists()
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() {
			for {
				found, err := f.service.SyncDue(f.ctx)
				if err != nil {
					t.Error(err)
				}
				if !found {
					return
				}
			}
		})
	}
	workers.Wait()
	if n := lists() - before; n != 10 {
		t.Errorf("%d readings for ten series", n)
	}
	if n := f.count(`SELECT count(*) FROM series WHERE last_synced_at = $1 AND sync_claim IS NULL`, f.clock); n != 10 {
		t.Errorf("%d of ten series were synced", n)
	}
}

// An admin works while the sync does: nobody waits for ever, nothing is refused
// that would be allowed alone, and the next sync has nothing left to add.
func TestSyncAndAdminAtTheSameMoment(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	for round := range 100 {
		video := fmt.Sprintf("testrace%03d", round)
		f.fakeDo(youtubetest.Command{Do: "add", Playlist: youtubetest.MainPlaylist, Video: video, Title: ptr("درس تجريبي"), DurationSec: ptr(600)})
		changed, first, second := f.lesson(1), f.lesson(2), f.lesson(3)
		highest := len(f.lessons())
		var all sync.WaitGroup
		all.Go(func() {
			if _, err := f.service.SyncSeries(f.ctx, f.actor, f.id); err != nil {
				t.Errorf("round %d, sync: %v", round, err)
			}
		})
		all.Go(func() {
			// Half of the time the admin gives a lesson the very video that the sync finds.
			if round%2 == 0 {
				video = "otherchoice"
			}
			if _, err := f.service.UpdateItem(f.ctx, f.actor, changed.ID, changed.Version, ItemInput{VideoSource: Some("youtube"), YouTubeURL: Some(YouTubeURL(video))}); err != nil {
				t.Errorf("round %d, edit: %v", round, err)
			}
		})
		all.Go(func() {
			if _, err := f.service.SwapLessons(f.ctx, f.actor, f.id, VersionedID{first.ID, first.Version}, VersionedID{second.ID, second.Version}); err != nil {
				t.Errorf("round %d, swap: %v", round, err)
			}
		})
		all.Go(func() {
			_, err := f.service.CreateLesson(f.ctx, f.actor, f.id, ItemInput{Number: Some(highest + 1), Title: Some("درس تجريبي يدوي"), RecordedAt: Some("2026-01-01")})
			var field *FieldError
			if err != nil && (!errors.As(err, &field) || field.Code != CodeNumberTaken) {
				t.Errorf("round %d, by hand: %v", round, err)
			}
		})
		all.Wait()
		if again, err := f.service.SyncSeries(f.ctx, f.actor, f.id); err != nil || again.Added != 0 {
			t.Errorf("round %d, the next sync: %+v, %v", round, again, err)
		}
		if t.Failed() {
			return
		}
	}
}

func (f *syncFixture) patch(input SeriesInput) Series {
	f.Helper()
	series, err := f.service.GetSeries(f.ctx, f.id)
	f.must(err)
	series, err = f.service.UpdateSeries(f.ctx, f.actor, f.id, series.Version, input)
	f.must(err)
	return series
}

func TestTurningTheSyncOffAndOn(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	title := "درس تجريبي مقفول"
	f.fakeDo(youtubetest.Command{Do: "set", Video: youtubetest.VideoID(19), Title: &title})
	f.fakeDo(youtubetest.Command{Do: "remove", Playlist: youtubetest.MainPlaylist, Video: youtubetest.VideoID(1)})
	f.fakeDo(youtubetest.Command{Do: "remove", Playlist: youtubetest.MainPlaylist, Video: youtubetest.VideoID(2)})
	f.synced()
	series, err := f.service.GetSeries(f.ctx, f.id)
	f.must(err)
	if series.YouTube == nil || len(series.YouTube.LeftOut) != 2 || value(series.YouTube.LeftOut[1].Title) != title ||
		series.YouTube.PlaylistURL != PlaylistURL(youtubetest.MainPlaylist) || series.YouTube.LastSyncedAt == nil {
		t.Errorf("youtube = %+v", series.YouTube)
	}
	// The site dealt with one of the two missing videos already.
	_, err = f.pool.Exec(f.ctx, `UPDATE items SET video_gone = true WHERE youtube_video_id = $1`, youtubetest.VideoID(2))
	f.must(err)
	f.fakeDo(youtubetest.Command{Do: "fail", As: "500"})
	if err := f.due(); err == nil {
		t.Fatal("no failure")
	}
	before := f.lessons()

	off := f.patch(SeriesInput{SyncEnabled: Some(false)})
	if off.SyncEnabled || off.SyncProblem != nil || off.YouTube.NextSyncAt != nil {
		t.Errorf("off = %+v", off.YouTube)
	}
	f.wantNew(before)
	rows, err := collect(f.ctx, f.pool, pgx.RowTo[string], `SELECT youtube_video_id FROM series_videos WHERE missing_since IS NOT NULL OR title IS NOT NULL`)
	f.must(err)
	if !slices.Equal(rows, []string{youtubetest.VideoID(2)}) {
		t.Errorf("still kept for %v", rows)
	}

	// On again: at once, and no lesson twice.
	f.fakeDo(youtubetest.Command{Do: "work"})
	f.add("testnew0001", ptr(0))
	f.add("testnew0002", ptr(0))
	f.patch(SeriesInput{SyncEnabled: Some(true), SyncFromEnd: Some(true)})
	f.wantNext(f.clock)
	if found, err := f.service.SyncDue(f.ctx); !found || err != nil {
		t.Fatalf("not synced at once: %v", err)
	}
	f.wantNew(before, "25 testnew0001 published", "26 testnew0002 published")
	if changed, other := f.count(`SELECT count(*) FROM audit_events WHERE action = 'SERIES_SYNC_CHANGED'`),
		f.count(`SELECT count(*) FROM audit_events WHERE action = 'SERIES_UPDATED'`); changed != 2 || other != 0 {
		t.Errorf("%d events tell about the switch and %d about something else, want 2 and 0", changed, other)
	}
}

func TestTheStatusSetsTheRhythm(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	f.patch(SeriesInput{Status: Some("completed")})
	f.wantNext(f.clock.Add(defaultSyncInterval))
	f.synced()
	f.wantNext(f.clock.Add(completedSyncInterval))
	f.patch(SeriesInput{Status: Some("ongoing")})
	f.wantNext(f.clock.Add(defaultSyncInterval))
	// An edit of something else moves nothing.
	f.clock = f.clock.Add(time.Minute)
	f.patch(SeriesInput{Title: Some("سلسلة تجريبية باسم جديد")})
	f.wantNext(f.clock.Add(defaultSyncInterval - time.Minute))

	byHand := f.series("سلسلة تجريبية يدوية", f.category)
	if byHand.YouTube != nil {
		t.Errorf("youtube = %+v", byHand.YouTube)
	}
	_, err := f.service.UpdateSeries(f.ctx, f.actor, byHand.ID, byHand.Version, SeriesInput{SyncEnabled: Some(true)})
	f.wantField(err, "sync_enabled", CodeInvalid)
}

// SC-006: twenty series of 200 videos, half of them completed. The last video of
// each ongoing one is added in the day. The live check uses 1,920 units
// (internal/live), and both together stay under 5,000.
func TestADayOfSyncs(t *testing.T) {
	const series, videos, liveChecks, limit = 20, 200, 1920, 5000
	f := newYouTubeFixture(t)
	clock := time.Now().UTC().Truncate(time.Second)
	f.service.now = func() time.Time { return clock }
	add := func(list, video int) {
		t.Helper()
		f.fakeDo(youtubetest.Command{Do: "add", Playlist: fmt.Sprintf("PLtestday%04d", list), Video: fmt.Sprintf("day%03d%05d", list, video),
			Title: ptr("درس تجريبي"), DurationSec: ptr(600), PublishedAt: ptr(clock)})
	}
	for list := range series {
		id := fmt.Sprintf("PLtestday%04d", list)
		f.fakeDo(youtubetest.Command{Do: "create_playlist", Playlist: id})
		input, there := f.input(id), videos-1
		if list >= series/2 {
			input.Status, there = "completed", videos
		}
		for video := range there {
			add(list, video)
		}
		_, err := f.service.ImportPlaylist(f.ctx, f.actor, input)
		f.must(err)
	}
	_, err := f.pool.Exec(f.ctx, `DELETE FROM youtube_usage`)
	f.must(err)

	syncs, checked := 0, 0
	for step := range 48 {
		clock = clock.Add(defaultSyncInterval)
		if step < series/2 {
			add(step, videos-1)
		}
		for {
			found, err := f.service.SyncDue(f.ctx)
			f.must(err)
			if !found {
				break
			}
			syncs++
		}
		for {
			asked, err := f.service.CheckVideos(f.ctx)
			f.must(err)
			if asked == 0 {
				break
			}
			checked += asked
		}
	}
	units := f.count(`SELECT sum(units) FROM youtube_usage`)
	t.Logf("%d syncs, %d videos checked, %d units", syncs, checked, units)
	if lessons := f.count(`SELECT count(*) FROM items`); lessons != series*videos {
		t.Errorf("%d lessons", lessons)
	}
	if syncs < 10*48+10*4 || checked < series*videos-10 {
		t.Errorf("%d syncs and %d videos are less than a day's work", syncs, checked)
	}
	if units+liveChecks >= limit {
		t.Errorf("%d units, and %d of the live check", units, liveChecks)
	}
}

// 0004 taken back and run again on a site with imported series: the sync goes on
// by itself, and what an admin deleted or replaced does not come back.
func TestSyncGoesOnAfterTheMigrationWasTakenBack(t *testing.T) {
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	other := f.input(youtubetest.OtherPlaylist)
	other.SyncEnabled = Some(false)
	off, err := f.service.ImportPlaylist(f.ctx, f.actor, other)
	f.must(err)
	trashed, purged, replaced := f.lesson(4), f.lesson(5), f.lesson(6)
	f.must(f.service.DeleteItem(f.ctx, f.actor, trashed.ID, trashed.Version))
	_, err = f.pool.Exec(f.ctx, `DELETE FROM items WHERE id = $1::uuid`, purged.ID)
	f.must(err)
	_, err = f.service.UpdateItem(f.ctx, f.actor, replaced.ID, replaced.Version, ItemInput{YouTubeURL: Some(YouTubeURL("otherchoice"))})
	f.must(err)
	before := f.lessons()

	for _, migration := range []string{"0006_questions.down", "0005_ownvideo.down", "0004_youtube.down", "0004_youtube.up", "0005_ownvideo.up", "0006_questions.up"} {
		statements, err := os.ReadFile("../db/migrations/" + migration + ".sql")
		f.must(err)
		if _, err := f.pool.Exec(f.ctx, string(statements)); err != nil {
			t.Fatalf("%s: %v", migration, err)
		}
	}
	f.pool.Reset()

	if n := f.count(`SELECT count(*) FROM series WHERE sync_enabled AND sync_next_at <= now()`); n != 1 {
		t.Errorf("%d series are due, want the one whose sync is on", n)
	}
	if n := f.count(`SELECT count(*) FROM series WHERE id = $1::uuid AND NOT sync_enabled AND sync_next_at IS NULL`, off.Series.ID); n != 1 {
		t.Error("the series whose sync was off changed")
	}
	f.synced()
	f.wantNew(before)
	if left := f.get(f.id).YouTube.LeftOut; len(left) != 2 {
		t.Errorf("left out = %+v", left)
	}
	f.synced()
	f.wantNew(before)
	f.add("testnew0001", nil)
	f.synced()
	f.wantNew(before, "25 testnew0001 published")
	f.wantHeld("nothing is missing", f.id, 0)
	if n := f.hiddenIn(f.id); n != 0 {
		t.Errorf("%d hidden", n)
	}
}
