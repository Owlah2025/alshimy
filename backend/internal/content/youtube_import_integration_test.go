//go:build integration

package content

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
	"github.com/Owlah2025/alshimy/backend/internal/youtube/youtubetest"
)

// youTubeFixture is the content service with a fake YouTube behind it.
type youTubeFixture struct {
	*fixture
	fake     *youtubetest.Server
	category Term
}

func newYouTubeFixture(t *testing.T) *youTubeFixture {
	t.Helper()
	f := &youTubeFixture{fixture: newFixture(t), fake: youtubetest.New()}
	server := httptest.NewServer(f.fake)
	t.Cleanup(server.Close)
	budget, err := youtube.NewBudget(f.pool)
	f.must(err)
	client, err := youtube.New(youtube.Options{APIKey: config.NewSecret("test-key"), BaseURL: server.URL, Meter: budget})
	f.must(err)
	f.service, err = NewService(Options{DB: f.pool, YouTube: client})
	f.must(err)
	f.fakeDo(youtubetest.Command{Do: "reset"})
	f.category = f.fixture.category("علم تجريبي")
	return f
}

func (f *youTubeFixture) fakeDo(command youtubetest.Command) {
	f.Helper()
	f.must(f.fake.Do(command))
}

func (f *youTubeFixture) input(playlist string) ImportInput {
	return ImportInput{PlaylistID: playlist, Title: "سلسلة من يوتيوب", CategoryID: f.category.ID}
}

func (f *youTubeFixture) count(query string, args ...any) (count int) {
	f.Helper()
	f.must(f.pool.QueryRow(f.ctx, query, args...).Scan(&count))
	return count
}

// nothingStored fails when a refused or failed request left a trace.
func (f *youTubeFixture) nothingStored() {
	f.Helper()
	if n := f.count(`SELECT (SELECT count(*) FROM series) + (SELECT count(*) FROM items) + (SELECT count(*) FROM series_videos)
		+ (SELECT count(*) FROM youtube_videos)`); n != 0 {
		f.Errorf("%d rows were written", n)
	}
}

func playlistLink(id string) string { return "https://www.youtube.com/playlist?list=" + id }

func ptr[T any](value T) *T { return &value }

func TestPreviewWritesNothing(t *testing.T) {
	f := newYouTubeFixture(t)
	preview, err := f.service.PreviewPlaylist(f.ctx, playlistLink(youtubetest.MainPlaylist))
	f.must(err)
	if preview.Total != 26 || preview.Importable != 24 || preview.NewestFirst || preview.ExistingSeries != nil || preview.Channel.Ours != nil {
		t.Errorf("preview = %d of %d, newest first %t, existing %v, ours %v",
			preview.Importable, preview.Total, preview.NewestFirst, preview.ExistingSeries, preview.Channel.Ours)
	}
	seventh, eighth, nineteenth := preview.Videos[6], preview.Videos[7], preview.Videos[18]
	if value(seventh.LeftOut) != LeftOutPrivate || seventh.Title != nil || seventh.Number != nil {
		t.Errorf("the private video = %+v", seventh)
	}
	if eighth.LeftOut != nil || *eighth.Number != 7 || value(eighth.Title) != "درس تجريبي 8" || *eighth.DurationSec != 2280 || value(eighth.RecordedAt) != "2026-02-19" {
		t.Errorf("the eighth video = %+v", eighth)
	}
	if value(nineteenth.LeftOut) != LeftOutNotEmbeddable || value(nineteenth.Title) == "" {
		t.Errorf("the closed video = %+v", nineteenth)
	}
	f.nothingStored()
}

func TestPreviewWarns(t *testing.T) {
	f := newYouTubeFixture(t)
	preview, err := f.service.PreviewPlaylist(f.ctx, playlistLink(youtubetest.NewestFirstPlaylist))
	f.must(err)
	if !preview.NewestFirst {
		t.Error("the falling dates were not noticed")
	}

	_, err = f.pool.Exec(f.ctx, `UPDATE site_settings SET youtube_url = $1`, "https://www.youtube.com/channel/"+youtubetest.ChannelID)
	f.must(err)
	for playlist, ours := range map[string]bool{youtubetest.MainPlaylist: true, youtubetest.OtherPlaylist: false} {
		preview, err := f.service.PreviewPlaylist(f.ctx, playlistLink(playlist))
		f.must(err)
		if preview.Channel.Ours == nil || *preview.Channel.Ours != ours || preview.Videos[0].OtherChannel == ours {
			t.Errorf("%s: ours %v, other channel %t", playlist, preview.Channel.Ours, preview.Videos[0].OtherChannel)
		}
	}
	// A handle is known once the live check has found its channel, and only for
	// the link that stands in the settings now.
	_, err = f.pool.Exec(f.ctx, `UPDATE site_settings SET youtube_url = 'https://www.youtube.com/@test-channel'`)
	f.must(err)
	for _, link := range []string{"https://www.youtube.com/@other", "https://www.youtube.com/@test-channel"} {
		_, err = f.pool.Exec(f.ctx, `UPDATE youtube_live SET channel_link = $1, channel_id = $2, channel_title = 'x', uploads_playlist_id = $3`,
			link, youtubetest.ChannelID, youtubetest.UploadsID)
		f.must(err)
		preview, err := f.service.PreviewPlaylist(f.ctx, playlistLink(youtubetest.MainPlaylist))
		f.must(err)
		if known := preview.Channel.Ours != nil; known != strings.HasSuffix(link, "@test-channel") {
			t.Errorf("found for %s: known = %t", link, known)
		}
	}

	result, err := f.service.ImportPlaylist(f.ctx, f.actor, f.input(youtubetest.MainPlaylist))
	f.must(err)
	preview, err = f.service.PreviewPlaylist(f.ctx, playlistLink(youtubetest.MainPlaylist))
	f.must(err)
	if preview.ExistingSeries == nil || preview.ExistingSeries.ID != result.Series.ID {
		t.Errorf("existing series = %+v", preview.ExistingSeries)
	}
	if used := preview.Videos[7].UsedIn; used == nil || used.Title != "سلسلة من يوتيوب" || *used.Number != 7 {
		t.Errorf("used in = %+v", used)
	}
}

func TestImport(t *testing.T) {
	f := newYouTubeFixture(t)
	f.fakeDo(youtubetest.Command{Do: "set", Video: youtubetest.VideoID(4), Description: ptr("للتواصل ٠١٠٠ ٠٠٠ ٠٠٠٠")})
	f.fakeDo(youtubetest.Command{Do: "set", Video: youtubetest.VideoID(5), Description: ptr("وصف تجريبي")})

	result, err := f.service.ImportPlaylist(f.ctx, f.actor, f.input(youtubetest.MainPlaylist))
	f.must(err)
	series := result.Series
	if result.Imported != 24 || result.LeftOut != 2 || !slices.Equal(result.WithoutDescription, []int{4}) {
		t.Errorf("result = %d imported, %d left out, without description %v", result.Imported, result.LeftOut, result.WithoutDescription)
	}
	if series.State != StatePublished || !series.SyncEnabled || series.Status != "ongoing" || series.AwardType != "none" ||
		series.Description != "" || len(series.Lessons) != 24 {
		t.Errorf("series = %+v", series)
	}
	for index, lesson := range series.Lessons {
		if *lesson.Number != index+1 || lesson.State != StatePublished || !lesson.FollowsYouTube || lesson.DurationSec != nil || *lesson.VideoDurationSec == 0 {
			t.Errorf("lesson %d = %+v", index+1, lesson)
		}
	}
	if fourth, fifth := series.Lessons[3], series.Lessons[4]; fourth.Description != "" || fifth.Description != "وصف تجريبي" {
		t.Errorf("descriptions = %q, %q", fourth.Description, fifth.Description)
	}
	if n := f.count(`SELECT count(*) FROM public_items WHERE series_id = $1::uuid AND duration_sec > 0`, series.ID); n != 24 {
		t.Errorf("%d lessons are public with a length, want 24", n)
	}
	if n := f.count(`SELECT count(*) FROM series_videos WHERE series_id = $1::uuid AND handled`, series.ID); n != 24 {
		t.Errorf("%d videos are remembered as lessons", n)
	}
	var leftOut string
	f.must(f.pool.QueryRow(f.ctx, `SELECT string_agg(left_out || ':' || COALESCE(title, ''), ',' ORDER BY position) FROM series_videos
		WHERE NOT handled`).Scan(&leftOut))
	if leftOut != "private:,not_embeddable:درس تجريبي 19" {
		t.Errorf("left out = %s", leftOut)
	}
	var next time.Duration
	f.must(f.pool.QueryRow(f.ctx, `SELECT sync_next_at - last_synced_at FROM series`).Scan(&next))
	if next != 30*time.Minute {
		t.Errorf("the next sync is %s after the import", next)
	}
	f.wantAudits(series.ID, "SERIES_IMPORTED")
	f.wantAudits(series.Lessons[0].ID, "LESSON_CREATED")
}

func TestImportChoices(t *testing.T) {
	f := newYouTubeFixture(t)
	input := f.input(youtubetest.MainPlaylist)
	input.FromEnd, input.SyncEnabled, input.Status, input.AwardType = true, Some(false), "completed", "ijazah"
	result, err := f.service.ImportPlaylist(f.ctx, f.actor, input)
	f.must(err)
	series := result.Series
	if first, last := series.Lessons[0], series.Lessons[23]; first.Title != "درس تجريبي 26" || last.Title != "درس تجريبي 1" {
		t.Errorf("from the end: first %q, last %q", first.Title, last.Title)
	}
	if series.SyncEnabled || series.Status != "completed" || series.AwardType != "ijazah" {
		t.Errorf("series = %+v", series)
	}
	if n := f.count(`SELECT count(*) FROM series WHERE sync_from_end AND sync_next_at IS NULL`); n != 1 {
		t.Error("the direction is not kept, or a sync is due although it is off")
	}
	// Without a sync nobody would read the titles again (FR-036).
	if n := f.count(`SELECT count(*) FROM series_videos WHERE title IS NOT NULL`); n != 0 {
		t.Errorf("%d titles of left-out videos are kept", n)
	}
}

func TestImportReadsThePlaylistAgain(t *testing.T) {
	f := newYouTubeFixture(t)
	preview, err := f.service.PreviewPlaylist(f.ctx, playlistLink(youtubetest.MainPlaylist))
	f.must(err)
	f.fakeDo(youtubetest.Command{Do: "set", Video: youtubetest.VideoID(1), Privacy: ptr("private")})
	result, err := f.service.ImportPlaylist(f.ctx, f.actor, f.input(preview.PlaylistID))
	f.must(err)
	if result.Imported != 23 || result.Series.Lessons[0].Title != "درس تجريبي 2" {
		t.Errorf("%d imported, the first is %q", result.Imported, result.Series.Lessons[0].Title)
	}
}

func TestImportRefuses(t *testing.T) {
	f := newYouTubeFixture(t)
	f.fakeDo(youtubetest.Command{Do: "create_playlist", Playlist: "PLtestempty001"})
	f.fakeDo(youtubetest.Command{Do: "create_playlist", Playlist: "PLtestclosed01"})
	f.fakeDo(youtubetest.Command{Do: "add", Playlist: "PLtestclosed01", Video: youtubetest.VideoID(7)})

	for name, change := range map[string]func(*ImportInput){
		"title":       func(i *ImportInput) { i.Title = " " },
		"category_id": func(i *ImportInput) { i.CategoryID = "" },
		"status":      func(i *ImportInput) { i.Status = "x" },
		"award_type":  func(i *ImportInput) { i.AwardType = "x" },
		"playlist_id": func(i *ImportInput) { i.PlaylistID = "LL" },
	} {
		input := f.input(youtubetest.MainPlaylist)
		change(&input)
		_, err := f.service.ImportPlaylist(f.ctx, f.actor, input)
		var field *FieldError
		if !errors.As(err, &field) || field.Field != name {
			t.Errorf("%s: error = %v", name, err)
		}
	}
	if calls := f.fake.Units(); calls != 0 {
		t.Errorf("YouTube was asked %d times for a refused form", calls)
	}
	unknown := f.input(youtubetest.MainPlaylist)
	unknown.CategoryID = f.actor.AccountID
	_, err := f.service.ImportPlaylist(f.ctx, f.actor, unknown)
	f.wantField(err, "category_id", CodeUnknown)

	for playlist, want := range map[string]error{"PLtestempty001": ErrPlaylistEmpty, "PLtestclosed01": ErrPlaylistEmpty} {
		_, err := f.service.ImportPlaylist(f.ctx, f.actor, f.input(playlist))
		f.want(err, want)
	}
	if _, err := f.service.ImportPlaylist(f.ctx, f.actor, f.input("PLtestunknown1")); youtube.OutcomeOf(err) != youtube.NotFound {
		t.Errorf("an unknown playlist = %v", err)
	}
	for link, code := range map[string]string{"https://example.org": CodeNotPlaylist, playlistLink("WL"): CodePersonalPlaylist} {
		_, err := f.service.PreviewPlaylist(f.ctx, link)
		f.wantField(err, "url", code)
	}
	f.nothingStored()
}

func TestAFailureImportsNothing(t *testing.T) {
	f := newYouTubeFixture(t)
	f.fakeDo(youtubetest.Command{Do: "create_playlist", Playlist: "PLtestlong0001"})
	for number := 301; number <= 360; number++ {
		f.fakeDo(youtubetest.Command{Do: "add", Playlist: "PLtestlong0001", Video: youtubetest.VideoID(number)})
	}
	for failure, want := range map[string]youtube.Outcome{
		"quota": youtube.Quota, "rate": youtube.SlowDown, "500": youtube.Unavailable, "half": youtube.Unavailable,
	} {
		f.fakeDo(youtubetest.Command{Do: "fail", As: failure})
		if _, err := f.service.ImportPlaylist(f.ctx, f.actor, f.input("PLtestlong0001")); youtube.OutcomeOf(err) != want {
			t.Errorf("%s: error = %v, want %s", failure, err, want)
		}
		f.fakeDo(youtubetest.Command{Do: "work"})
		// "quota" marks the day as used up.
		_, err := f.pool.Exec(f.ctx, `DELETE FROM youtube_usage`)
		f.must(err)
	}
	ctx, cancel := context.WithTimeout(f.ctx, 50*time.Millisecond)
	defer cancel()
	f.fake.SetDelay(200 * time.Millisecond)
	if _, err := f.service.ImportPlaylist(ctx, f.actor, f.input("PLtestlong0001")); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a slow YouTube = %v", err)
	}
	f.nothingStored()
}

func TestOnePlaylistTwice(t *testing.T) {
	f := newYouTubeFixture(t)
	results, failures := make([]ImportResult, 2), make([]error, 2)
	var wait sync.WaitGroup
	for index, actor := range []Actor{f.actor, f.second} {
		wait.Go(func() {
			results[index], failures[index] = f.service.ImportPlaylist(f.ctx, actor, f.input(youtubetest.MainPlaylist))
		})
	}
	wait.Wait()
	winner := 0
	if failures[0] != nil {
		winner = 1
	}
	f.must(failures[winner])
	var taken *PlaylistImportedError
	if !errors.As(failures[1-winner], &taken) || taken.SeriesID != results[winner].Series.ID {
		t.Errorf("the slower admin got %v, want the series %s", failures[1-winner], results[winner].Series.ID)
	}
	if n := f.count(`SELECT count(*) FROM items`); n != 24 {
		t.Errorf("%d lessons, want 24", n)
	}

	_, err := f.service.ImportPlaylist(f.ctx, f.actor, f.input(youtubetest.MainPlaylist))
	if !errors.As(err, &taken) {
		t.Errorf("a later import = %v", err)
	}
	// In the trash it does not count (FR-007), and then the old one stays there.
	series := results[winner].Series
	f.must(f.service.DeleteSeries(f.ctx, f.actor, series.ID, series.Version))
	again, err := f.service.ImportPlaylist(f.ctx, f.actor, f.input(youtubetest.MainPlaylist))
	f.must(err)
	if _, err := f.service.RestoreSeries(f.ctx, f.actor, series.ID, series.Version+1); !errors.As(err, &taken) || taken.SeriesID != again.Series.ID {
		t.Errorf("restoring the old series = %v", err)
	}
}

func TestALongPlaylist(t *testing.T) {
	f := newYouTubeFixture(t)
	fill := func(id string, count int) {
		f.fakeDo(youtubetest.Command{Do: "create_playlist", Playlist: id})
		for number := range count {
			f.fakeDo(youtubetest.Command{Do: "add", Playlist: id, Video: fmt.Sprintf("longvid%04d", number)})
		}
	}
	fill("PLtest1000full", 1000)
	fill("PLtest1001over", 1001)

	_, err := f.service.PreviewPlaylist(f.ctx, playlistLink("PLtest1001over"))
	var long *PlaylistTooLongError
	if !errors.As(err, &long) || long.Count != 1001 {
		t.Errorf("1,001 videos = %v", err)
	}
	f.fake.SetDelay(150 * time.Millisecond)
	start := time.Now()
	result, err := f.service.ImportPlaylist(f.ctx, f.actor, f.input("PLtest1000full"))
	f.must(err)
	if took := time.Since(start); result.Imported != 1000 || took > 15*time.Second {
		t.Errorf("%d lessons in %s, want 1,000 under 15 s", result.Imported, took)
	} else {
		t.Logf("1,000 lessons in %s", took)
	}
}
