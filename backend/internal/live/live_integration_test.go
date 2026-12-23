//go:build integration

package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
	"github.com/Owlah2025/alshimy/backend/internal/youtube/youtubetest"
)

const (
	adminDSN = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	dbName   = "alshimy_live_test"
	testDSN  = "postgres://alshimy:alshimy@localhost:5432/" + dbName + "?sslmode=disable"

	channelLink = "https://www.youtube.com/channel/" + youtubetest.ChannelID
)

type fixture struct {
	*testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	service *Service
	fake    *youtubetest.Server
	clock   time.Time
	actor   content.Actor
}

// newFixture is the migrated database, one admin, a fake YouTube, and the link
// of its channel in the settings.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{T: t, ctx: context.Background(), fake: youtubetest.New(), clock: time.Now().UTC().Truncate(time.Second)}
	server, err := pgxpool.New(f.ctx, adminDSN)
	f.must(err)
	defer server.Close()
	for _, statement := range []string{
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '" + dbName + "'",
		"DROP DATABASE IF EXISTS " + dbName, "CREATE DATABASE " + dbName,
	} {
		_, err := server.Exec(f.ctx, statement)
		f.must(err)
	}
	_, file, _, _ := runtime.Caller(0)
	m, err := migrate.New("file://"+filepath.ToSlash(filepath.Join(filepath.Dir(file), "../db/migrations")), testDSN)
	f.must(err)
	f.must(m.Up())
	_, _ = m.Close()
	f.pool, err = pgxpool.New(f.ctx, testDSN)
	f.must(err)
	t.Cleanup(f.pool.Close)

	f.fake.SetClock(func() time.Time { return f.clock })
	address := httptest.NewServer(f.fake)
	t.Cleanup(address.Close)
	f.service = f.newService(address.URL)
	f.actor = content.Actor{AccountID: f.admin("first@example.test", "أدمن أول"), CorrelationID: "test-request"}
	f.link(channelLink)
	return f
}

func (f *fixture) newService(address string) *Service {
	f.Helper()
	budget, err := youtube.NewBudget(f.pool)
	f.must(err)
	client, err := youtube.New(youtube.Options{APIKey: config.NewSecret("test-key"), BaseURL: address, Meter: budget})
	f.must(err)
	service, err := NewService(Options{DB: f.pool, YouTube: client})
	f.must(err)
	service.now = func() time.Time { return f.clock }
	return service
}

func (f *fixture) must(err error) {
	f.Helper()
	if err != nil {
		f.Fatal(err)
	}
}

func (f *fixture) exec(sql string, args ...any) {
	f.Helper()
	_, err := f.pool.Exec(f.ctx, sql, args...)
	f.must(err)
}

func (f *fixture) count(sql string, args ...any) (count int) {
	f.Helper()
	f.must(f.pool.QueryRow(f.ctx, sql, args...).Scan(&count))
	return count
}

func (f *fixture) admin(email, name string) (id string) {
	f.Helper()
	f.must(f.pool.QueryRow(f.ctx, `INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ($1, $1, 'ADMIN', 'ACTIVE', $2, now()) RETURNING id::text`, email, name).Scan(&id))
	return id
}

func (f *fixture) link(link string) {
	f.Helper()
	f.exec(`UPDATE site_settings SET youtube_url = NULLIF($1, '') WHERE id = 1`, link)
}

func (f *fixture) do(command youtubetest.Command) {
	f.Helper()
	f.must(f.fake.Do(command))
}

// look moves the clock to the next check and does it.
func (f *fixture) look() Check {
	f.Helper()
	check, err := f.tryLook()
	f.must(err)
	return check
}

func (f *fixture) tryLook() (Check, error) {
	f.Helper()
	f.clock = f.clock.Add(defaultCheckInterval)
	return f.service.Detect(f.ctx)
}

// shown is the video that the site shows as live, "" for none.
func (f *fixture) shown() string {
	f.Helper()
	stream, err := f.service.Current(f.ctx)
	f.must(err)
	if stream == nil {
		return ""
	}
	if stream.YouTubeID == nil {
		return stream.URL
	}
	return *stream.YouTubeID
}

func (f *fixture) wantShown(when, want string) {
	f.Helper()
	if got := f.shown(); got != want {
		f.Errorf("%s the site shows %q, want %q", when, got, want)
	}
}

func (f *fixture) status() Status {
	f.Helper()
	status, err := f.service.Status(f.ctx)
	f.must(err)
	return status
}

func ptr[T any](value T) *T { return &value }

func stream(id, title string, viewers int) youtubetest.Command {
	return youtubetest.Command{Do: "start_live", Video: id, Title: ptr(title), Viewers: ptr(viewers)}
}

func TestAStreamFromStartToEnd(t *testing.T) {
	f := newFixture(t)
	if check := f.look(); check.Started != "" || check.Ended != "" || !check.Next.Equal(f.clock.Add(90*time.Second)) {
		t.Errorf("a quiet channel gave %+v", check)
	}
	f.wantShown("before the start", "")
	if state := f.status().Detection; state.State != "not_live" || state.Channel == nil || state.Channel.Title != youtubetest.ChannelTitle {
		t.Errorf("a quiet channel is %+v", state)
	}

	f.do(stream("testlive001", "بث تجريبي", 312))
	if check := f.look(); check.Started != "testlive001" || check.Ended != "" {
		t.Errorf("the start gave %+v", check)
	}
	current, err := f.service.Current(f.ctx)
	f.must(err)
	started := f.clock.Add(-defaultCheckInterval)
	if current == nil || current.Platform != YouTube || current.ShowAs != Player || *current.YouTubeID != "testlive001" ||
		*current.Title != "بث تجريبي" || *current.Viewers != 312 || !current.StartedAt.Equal(started) ||
		current.EmbedURL != nil || current.URL != "https://www.youtube.com/watch?v=testlive001" {
		t.Fatalf("the site shows %+v", current)
	}
	if strings.Contains(current.ID, "testlive") {
		t.Error("the id is the video's own")
	}

	// Only the numbers change: it stays the same stream.
	f.do(youtubetest.Command{Do: "set", Video: "testlive001", Viewers: ptr(400)})
	if check := f.look(); check != (Check{Next: check.Next}) {
		t.Errorf("a stream that goes on gave %+v", check)
	}
	again, err := f.service.Current(f.ctx)
	f.must(err)
	if again.ID != current.ID || *again.Viewers != 400 {
		t.Errorf("after a change of numbers the site shows %+v", again)
	}

	f.do(youtubetest.Command{Do: "end_live", Video: "testlive001"})
	if check := f.look(); check.Ended != "testlive001" || check.Started != "" {
		t.Errorf("the end gave %+v", check)
	}
	f.wantShown("after the end", "")
}

// The numbers of SC-003 and SC-006: 90 seconds, two units each.
func TestTheRhythmAndItsPrice(t *testing.T) {
	f := newFixture(t)
	f.do(youtubetest.Command{Do: "schedule_live", Video: "testlater01", StartAt: ptr(f.clock.Add(time.Hour))})
	f.look()
	before := f.fake.Units()
	for range 10 {
		f.look()
	}
	if units := f.fake.Units() - before; units != 20 {
		t.Errorf("ten checks cost %d units, want 20", units)
	}
	// Not due: nothing is asked, and the caller learns when it is.
	due := f.clock.Add(defaultCheckInterval)
	f.clock = f.clock.Add(89 * time.Second)
	check, err := f.service.Detect(f.ctx)
	f.must(err)
	if units := f.fake.Units() - before; units != 20 || !check.Next.Equal(due) {
		t.Errorf("a check too early: %d units, next %s, want %s", units, check.Next, due)
	}
}

func TestTwoWorkersAskOnce(t *testing.T) {
	f := newFixture(t)
	f.do(stream("testlive001", "بث تجريبي", 1))
	f.look()
	before := f.fake.Units()
	f.clock = f.clock.Add(defaultCheckInterval)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			if _, err := f.service.Detect(f.ctx); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	if units := f.fake.Units() - before; units != 2 {
		t.Errorf("eight workers used %d units, want 2", units)
	}
}

func TestAnnouncedStreamIsFoundBehindManyUploads(t *testing.T) {
	f := newFixture(t)
	f.do(youtubetest.Command{Do: "schedule_live", Video: "testlater01", StartAt: ptr(f.clock.Add(time.Hour))})
	f.look()
	f.wantShown("while it is only announced", "")
	f.do(youtubetest.Command{Do: "create_playlist", Playlist: "PLtestmany0001", Title: ptr("قائمة")})
	for number := range 40 {
		published := f.clock.Add(time.Duration(number+1) * time.Second)
		f.do(youtubetest.Command{Do: "add", Playlist: "PLtestmany0001", Video: fmt.Sprintf("testmany%03d", number), PublishedAt: &published})
	}
	f.look()
	f.do(youtubetest.Command{Do: "start_live", Video: "testlater01"})
	f.look()
	f.wantShown("when it begins behind forty newer videos", "testlater01")
	f.look()
	f.wantShown("at the check after that", "testlater01")
}

func TestWhatIsNotShownAsLive(t *testing.T) {
	f := newFixture(t)
	f.do(youtubetest.Command{Do: "premiere", Video: "testfirst01"})
	f.do(youtubetest.Command{Do: "start_live", Video: "testhidden1", Privacy: ptr("unlisted")})
	f.look()
	f.wantShown("with a premiere and an unlisted stream", "")

	f.do(youtubetest.Command{Do: "start_live", Video: "testcard001", Embeddable: ptr(false)})
	f.look()
	current, err := f.service.Current(f.ctx)
	f.must(err)
	if current == nil || current.ShowAs != Card {
		t.Errorf("a stream that may not be embedded is %+v", current)
	}
}

func TestFiveMinutes(t *testing.T) {
	f := newFixture(t)
	f.do(stream("testlive001", "بث تجريبي", 1))
	f.look()
	f.clock = f.clock.Add(5 * time.Minute)
	f.wantShown("five minutes after the last look", "testlive001")
	f.clock = f.clock.Add(time.Second)
	f.wantShown("a second later", "")
	if state := f.status().Detection; state.State != "unknown" || state.Title != nil || state.CheckedAt == nil {
		t.Errorf("an old look is %+v", state)
	}
}

func TestTheChannelOfTheSettings(t *testing.T) {
	f := newFixture(t)
	f.do(stream("testlive001", "بث تجريبي", 1))
	for _, link := range []string{
		channelLink, "https://www.youtube.com/@" + youtubetest.ChannelHandle, "https://www.youtube.com/user/" + youtubetest.ChannelUsername,
	} {
		f.link(link)
		f.wantShown("before the new link was looked at", "")
		f.look()
		f.wantShown("with "+link, "testlive001")
	}
	for _, test := range []struct{ link, problem string }{
		{"", settings.NoLink},
		{"https://www.youtube.com/c/oldname", settings.LinkNotUnderstood},
		{"https://www.youtube.com/@nobodyhere", settings.ChannelNotFound},
	} {
		f.link(test.link)
		f.look()
		f.wantShown("with "+test.link, "")
		state := f.status().Detection
		if state.Channel != nil || state.ChannelProblem == nil || *state.ChannelProblem != test.problem || state.State != "unknown" {
			t.Errorf("with %q the channel is %+v, want %s", test.link, state, test.problem)
		}
		if n := f.count(`SELECT count(*) FROM youtube_live WHERE channel_problem = $1 AND video_id IS NULL AND checked_at IS NULL`, test.problem); n != 1 {
			t.Errorf("with %q the worker did not store %s", test.link, test.problem)
		}
	}

	// A name that nobody has costs one unit an hour, not every time.
	before := f.fake.Units()
	for range 30 {
		f.look()
	}
	if units := f.fake.Units() - before; units != 0 {
		t.Errorf("45 minutes with an unknown channel cost %d units", units)
	}
	for range 10 {
		f.look()
	}
	if units := f.fake.Units() - before; units != 1 {
		t.Errorf("an hour with an unknown channel cost %d units, want 1", units)
	}

	// The right link again, and its channel is asked for once a day.
	f.link(channelLink)
	if check := f.look(); check.Started != "testlive001" {
		t.Errorf("the right link gave %+v", check)
	}
	calls := func() (count int) {
		for _, call := range f.fake.Calls() {
			if strings.HasSuffix(call.Path, "channels") {
				count++
			}
		}
		return count
	}
	asked := calls()
	f.clock = f.clock.Add(23 * time.Hour)
	f.look()
	if calls() != asked {
		t.Error("the channel was asked for twice in a day")
	}
	f.clock = f.clock.Add(time.Hour)
	f.look()
	if calls() != asked+1 {
		t.Error("the channel was not asked for after a day")
	}
	f.wantShown("after the daily question", "testlive001")
}

func TestFailuresOfYouTube(t *testing.T) {
	f := newFixture(t)
	f.do(stream("testlive001", "بث تجريبي", 1))
	f.look()
	seen := f.clock
	for _, test := range []struct {
		as   string
		want youtube.Outcome
		next time.Duration
	}{
		{"500", youtube.Unavailable, 90 * time.Second},
		{"rate", youtube.SlowDown, 90 * time.Second},
		{"quota", youtube.Quota, 15 * time.Minute},
	} {
		f.do(youtubetest.Command{Do: "fail", As: test.as})
		check, err := f.tryLook()
		if youtube.OutcomeOf(err) != test.want {
			t.Fatalf("%s: the check gave %v", test.as, err)
		}
		if next := check.Next.Sub(f.clock); next != test.next && next > 15*time.Minute {
			t.Errorf("%s: the next check is after %s, want %s", test.as, next, test.next)
		}
		if n := f.count(`SELECT count(*) FROM youtube_live WHERE problem = $1 AND failed_at = $2 AND checked_at = $3 AND check_next_at = $4`,
			string(test.want), seen.Add(defaultCheckInterval), seen, check.Next); n != 1 {
			t.Errorf("%s: the failure was not stored", test.as)
		}
	}
	if state := f.status().Detection; state.Problem == nil || *state.Problem != "quota" {
		t.Errorf("the admins read %+v", state)
	}
	f.wantShown("three minutes after the last good look", "testlive001")

	f.do(youtubetest.Command{Do: "work"})
	f.clock = f.clock.Add(15 * time.Minute)
	f.wantShown("long after the last good look", "")
	f.look()
	f.wantShown("when YouTube answers again", "testlive001")
	if n := f.count(`SELECT count(*) FROM youtube_live WHERE problem IS NULL AND failed_at IS NULL`); n != 1 {
		t.Error("the problem stayed after a good look")
	}
}

func TestWithoutAKeyNothingIsAsked(t *testing.T) {
	f := newFixture(t)
	service, err := NewService(Options{DB: f.pool})
	f.must(err)
	check, err := service.Detect(f.ctx)
	f.must(err)
	if check.Next.Before(time.Now()) || f.fake.Units() != 0 {
		t.Errorf("without a key: %+v, %d units", check, f.fake.Units())
	}
	status, err := service.Status(f.ctx)
	f.must(err)
	if status.Detection.Connected || status.Detection.State != "unknown" {
		t.Errorf("without a key the admins read %+v", status.Detection)
	}
}

// BR-L1 with every pair of states: the manual stream, then the found one.
func TestWhichStreamIsShown(t *testing.T) {
	const manualLink = "https://t.me/testchannel/12"
	for _, manual := range []string{"none", "on", "stopped", "over"} {
		for _, found := range []string{"none", "live", "old"} {
			t.Run(manual+" "+found, func(t *testing.T) {
				f := newFixture(t)
				if manual != "none" {
					started, err := f.service.Start(f.ctx, f.actor, ManualInput{Platform: Telegram, URL: manualLink})
					f.must(err)
					switch manual {
					case "stopped":
						f.must(f.service.Stop(f.ctx, f.actor, started.ID))
					case "over":
						f.clock = f.clock.Add(manualLasts)
					}
				}
				if found != "none" {
					f.do(stream("testlive001", "بث تجريبي", 1))
					f.look()
				}
				if found == "old" {
					f.clock = f.clock.Add(freshFor + time.Second)
				}
				want := ""
				switch {
				case manual == "on":
					want = manualLink
				case found == "live":
					want = "testlive001"
				}
				f.wantShown("", want)
			})
		}
	}
}

func TestManualStream(t *testing.T) {
	f := newFixture(t)
	second := content.Actor{AccountID: f.admin("second@example.test", "أدمن تاني")}
	started, err := f.service.Start(f.ctx, f.actor, ManualInput{Platform: Facebook, URL: "https://www.facebook.com/test/videos/1", Title: " درس تجريبي "})
	f.must(err)
	if started.StartedBy != "أدمن أول" || *started.Title != "درس تجريبي" || started.ShowAs != Player || started.EmbedURL == nil ||
		!started.EndsAt.Equal(f.clock.Add(6*time.Hour)) {
		t.Errorf("started %+v", started)
	}
	current, err := f.service.Current(f.ctx)
	f.must(err)
	if current.EmbedURL == nil || *current.EmbedURL != *started.EmbedURL || current.Viewers != nil || current.YouTubeID != nil {
		t.Errorf("the site shows %+v", current)
	}
	// No word of who or how reaches a visitor.
	public, err := json.Marshal(current)
	f.must(err)
	for _, secret := range []string{started.ID, "أدمن", "manual", f.actor.AccountID, "ends_at"} {
		if strings.Contains(string(public), secret) {
			t.Errorf("the public answer has %q: %s", secret, public)
		}
	}

	var on *AlreadyOnError
	if _, err := f.service.Start(f.ctx, second, ManualInput{Platform: Telegram, URL: "https://t.me/x"}); !errors.As(err, &on) || on.On.ID != started.ID {
		t.Fatalf("a second start gave %v", err)
	}
	// Any admin may stop it, and stopping twice is one stop.
	f.must(f.service.Stop(f.ctx, second, started.ID))
	f.must(f.service.Stop(f.ctx, f.actor, started.ID))
	f.wantShown("after the stop", "")
	for action, want := range map[string]int{"LIVE_STARTED": 1, "LIVE_STOPPED": 1} {
		if n := f.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND target_id = $2`, action, started.ID); n != want {
			t.Errorf("%d events %s, want %d", n, action, want)
		}
	}
	if n := f.count(`SELECT count(*) FROM live_overrides WHERE stopped_by = $1::uuid`, second.AccountID); n != 1 {
		t.Error("the second stop changed who stopped it")
	}
	for _, id := range []string{"00000000-0000-0000-0000-000000000009", "x"} {
		if err := f.service.Stop(f.ctx, f.actor, id); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("stopping %q gave %v", id, err)
		}
	}
}

func TestManualStreamEndsAfterSixHours(t *testing.T) {
	f := newFixture(t)
	input := ManualInput{Platform: Telegram, URL: "https://t.me/testchannel/12"}
	first, err := f.service.Start(f.ctx, f.actor, input)
	f.must(err)
	f.clock = f.clock.Add(6*time.Hour - time.Second)
	f.wantShown("a second before six hours", input.URL)
	f.clock = f.clock.Add(time.Second)
	f.wantShown("after six hours", "")
	if status := f.status(); status.Manual != nil {
		t.Errorf("the admins still see %+v", status.Manual)
	}
	// Nobody has to press stop before the next one, and a late press is no news.
	f.must(f.service.Stop(f.ctx, f.actor, first.ID))
	next, err := f.service.Start(f.ctx, f.actor, input)
	f.must(err)
	if next.ID == first.ID {
		t.Error("the old stream was used again")
	}
	if n := f.count(`SELECT count(*) FROM live_overrides WHERE id = $1::uuid AND stopped_at = ends_at AND stopped_by IS NULL`, first.ID); n != 1 {
		t.Error("the old stream was not closed at its own end")
	}
}

func TestTwoAdminsStartAtOnce(t *testing.T) {
	f := newFixture(t)
	for range 5 {
		var mu sync.Mutex
		var wait sync.WaitGroup
		var started []Manual
		refused := 0
		for number := range 6 {
			wait.Go(func() {
				manual, err := f.service.Start(f.ctx, f.actor, ManualInput{Platform: Telegram, URL: fmt.Sprintf("https://t.me/testchannel/%d", number)})
				mu.Lock()
				defer mu.Unlock()
				var on *AlreadyOnError
				switch {
				case err == nil:
					started = append(started, manual)
				case errors.As(err, &on):
					refused++
				default:
					t.Error(err)
				}
			})
		}
		wait.Wait()
		if len(started) != 1 || refused != 5 {
			t.Fatalf("%d started, %d refused", len(started), refused)
		}
		f.must(f.service.Stop(f.ctx, f.actor, started[0].ID))
	}
}

// An admin who puts the channel's own stream on by hand does not hide what
// YouTube says of it, and the page does not change when one replaces the other.
func TestTheSameStreamByHand(t *testing.T) {
	f := newFixture(t)
	f.do(stream("testlive001", "بث تجريبي", 312))
	f.look()
	found, err := f.service.Current(f.ctx)
	f.must(err)
	_, err = f.service.Start(f.ctx, f.actor, ManualInput{Platform: YouTube, URL: "https://youtu.be/testlive001"})
	f.must(err)
	both, err := f.service.Current(f.ctx)
	f.must(err)
	if both.ID != found.ID || *both.Viewers != 312 || *both.Title != "بث تجريبي" {
		t.Errorf("the site shows %+v", both)
	}
	f.clock = f.clock.Add(freshFor + time.Second)
	alone, err := f.service.Current(f.ctx)
	f.must(err)
	if alone == nil || alone.ID != found.ID || alone.ShowAs != Player || alone.Viewers != nil {
		t.Errorf("without an answer of YouTube the site shows %+v", alone)
	}
}

// SC-006: the live check's part of the day, also while there is a stream.
func TestADayOfLiveChecks(t *testing.T) {
	f := newFixture(t)
	f.look()
	f.exec(`DELETE FROM youtube_usage`)
	checks := int(24 * time.Hour / defaultCheckInterval)
	for check := range checks {
		if check == checks/2 {
			f.do(stream("testlive001", "بث تجريبي", 312))
		}
		f.look()
	}
	// The channel itself is read again once a day.
	if units := f.count(`SELECT sum(units) FROM youtube_usage`); units < checks || units > 2*checks+1 {
		t.Errorf("%d checks used %d units", checks, units)
	}
}
