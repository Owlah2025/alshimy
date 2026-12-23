package youtube_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
	"github.com/Owlah2025/alshimy/backend/internal/youtube/youtubetest"
)

const keyCanary = "key-canary-that-must-not-be-printed"

type meter struct {
	mu        sync.Mutex
	spent     map[youtube.Use]int
	exhausted int
	refuse    error
}

func (m *meter) Spend(_ context.Context, use youtube.Use) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.refuse != nil {
		return m.refuse
	}
	if m.spent == nil {
		m.spent = map[youtube.Use]int{}
	}
	m.spent[use]++
	return nil
}

func (m *meter) Exhausted(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.exhausted++
	return nil
}

func newClient(t *testing.T, address, key string, counted *meter) *youtube.Client {
	t.Helper()
	client, err := youtube.New(youtube.Options{
		APIKey: config.NewSecret(key), BaseURL: address, Meter: counted, Timeout: 300 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func fake(t *testing.T) (*youtubetest.Server, *youtube.Reader, *meter) {
	t.Helper()
	server := youtubetest.New()
	do(t, server, youtubetest.Command{Do: "reset"})
	web := httptest.NewServer(server)
	t.Cleanup(web.Close)
	counted := &meter{}
	return server, newClient(t, web.URL, keyCanary, counted).For(youtube.UseAdmin), counted
}

func do(t *testing.T, server *youtubetest.Server, command youtubetest.Command) {
	t.Helper()
	if err := server.Do(command); err != nil {
		t.Fatal(err)
	}
}

func ptr[T any](value T) *T { return &value }

func wantOutcome(t *testing.T, err error, want youtube.Outcome) {
	t.Helper()
	if got := youtube.OutcomeOf(err); got != want {
		t.Fatalf("outcome = %q (%v), want %q", got, err, want)
	}
}

func TestPlaylist(t *testing.T) {
	_, reader, _ := fake(t)
	got, err := reader.Playlist(t.Context(), youtubetest.MainPlaylist)
	if err != nil {
		t.Fatal(err)
	}
	want := youtube.Playlist{
		ID: youtubetest.MainPlaylist, Title: "سلسلة تجريبية", ChannelID: youtubetest.ChannelID,
		ChannelTitle: youtubetest.ChannelTitle, Count: 26,
	}
	if got != want {
		t.Errorf("playlist = %+v", got)
	}
	_, err = reader.Playlist(t.Context(), "PLunknown00001")
	wantOutcome(t, err, youtube.NotFound)
}

func TestEntriesReadsEveryPageAndNamesWhatIsHidden(t *testing.T) {
	server, reader, counted := fake(t)
	for number := 301; number <= 401; number++ {
		do(t, server, youtubetest.Command{Do: "add", Playlist: youtubetest.MainPlaylist, Video: youtubetest.VideoID(number)})
	}
	do(t, server, youtubetest.Command{Do: "delete", Video: youtubetest.VideoID(8)})

	entries, err := reader.Entries(t.Context(), youtubetest.MainPlaylist, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 127 || counted.spent[youtube.UseAdmin] != 3 {
		t.Fatalf("%d entries in %d calls, want 127 in 3", len(entries), counted.spent[youtube.UseAdmin])
	}
	for index, entry := range entries {
		if entry.Position != index {
			t.Fatalf("entry %d has position %d", index, entry.Position)
		}
		available, private := index != 6 && index != 7, index == 6
		if entry.Available != available || entry.Private != private {
			t.Errorf("entry %d = %+v", index, entry)
		}
	}

	if _, err := reader.Entries(t.Context(), youtubetest.MainPlaylist, 126); !errors.Is(err, youtube.ErrTooLong) {
		t.Errorf("a playlist over the limit gave %v", err)
	}
	do(t, server, youtubetest.Command{Do: "fail", As: "half"})
	entries, err = reader.Entries(t.Context(), youtubetest.MainPlaylist, 1000)
	wantOutcome(t, err, youtube.Unavailable)
	if entries != nil {
		t.Error("half of a playlist was returned")
	}
	do(t, server, youtubetest.Command{Do: "work"})
	do(t, server, youtubetest.Command{Do: "delete_playlist", Playlist: youtubetest.MainPlaylist})
	_, err = reader.Entries(t.Context(), youtubetest.MainPlaylist, 1000)
	wantOutcome(t, err, youtube.NotFound)
}

func TestVideos(t *testing.T) {
	server, reader, counted := fake(t)
	published := time.Date(2026, 3, 4, 21, 30, 0, 0, time.UTC)
	do(t, server, youtubetest.Command{
		Do: "set", Video: youtubetest.VideoID(1), Description: ptr("وصف تجريبي"), DurationSec: ptr(3723), PublishedAt: &published,
	})
	do(t, server, youtubetest.Command{Do: "set", Video: youtubetest.VideoID(2), Privacy: ptr("unlisted")})
	do(t, server, youtubetest.Command{Do: "set", Video: youtubetest.VideoID(3), UploadStatus: ptr("uploaded")})
	ids := []string{"unknownvid1"}
	for number := 1; number <= 26; number++ {
		ids = append(ids, youtubetest.VideoID(number))
	}
	for number := 301; number <= 380; number++ {
		do(t, server, youtubetest.Command{Do: "add", Playlist: youtubetest.MainPlaylist, Video: youtubetest.VideoID(number)})
		ids = append(ids, youtubetest.VideoID(number))
	}

	videos, err := reader.Videos(t.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(videos) != 105 || counted.spent[youtube.UseAdmin] != 3 {
		t.Fatalf("%d videos in %d calls, want 105 in 3", len(videos), counted.spent[youtube.UseAdmin])
	}
	want := youtube.Video{
		ID: youtubetest.VideoID(1), Title: "درس تجريبي 1", Description: "وصف تجريبي", PublishedAt: published,
		ChannelID: youtubetest.ChannelID, ChannelTitle: youtubetest.ChannelTitle, Privacy: youtube.PrivacyPublic,
		Embeddable: true, Processed: true, Broadcast: youtube.BroadcastNone, DurationSec: 3723,
	}
	if got := videos[youtubetest.VideoID(1)]; got != want {
		t.Errorf("video = %+v\nwant    %+v", got, want)
	}
	if videos[youtubetest.VideoID(2)].Privacy != youtube.PrivacyUnlisted || videos[youtubetest.VideoID(3)].Processed ||
		videos[youtubetest.VideoID(19)].Embeddable {
		t.Error("unlisted, still processing or not embeddable was not read")
	}
	if _, hidden := videos[youtubetest.VideoID(7)]; hidden {
		t.Error("a private video was returned")
	}
}

func TestStream(t *testing.T) {
	server, reader, _ := fake(t)
	start := time.Date(2026, 5, 1, 17, 0, 0, 0, time.UTC)
	id := youtubetest.VideoID(500)
	read := func() youtube.Video {
		t.Helper()
		videos, err := reader.Videos(t.Context(), []string{id})
		if err != nil {
			t.Fatal(err)
		}
		return videos[id]
	}

	do(t, server, youtubetest.Command{Do: "schedule_live", Video: id, StartAt: &start})
	if got := read(); got.Broadcast != youtube.BroadcastUpcoming || !got.ScheduledStart.Equal(start) || !got.ActualStart.IsZero() {
		t.Errorf("planned = %+v", got)
	}
	do(t, server, youtubetest.Command{Do: "start_live", Video: id, StartAt: &start, Viewers: ptr(212)})
	if got := read(); got.Broadcast != youtube.BroadcastLive || got.DurationSec != 0 || !got.ActualStart.Equal(start) ||
		!got.ActualEnd.IsZero() || got.Viewers == nil || *got.Viewers != 212 {
		t.Errorf("running = %+v", got)
	}
	newest, err := reader.Newest(t.Context(), youtubetest.UploadsID, 40)
	if err != nil || len(newest) == 0 || newest[0] != id {
		t.Errorf("newest = %v, %v", newest, err)
	}
	do(t, server, youtubetest.Command{Do: "end_live", Video: id})
	if got := read(); got.Broadcast != youtube.BroadcastNone || got.DurationSec == 0 || got.ActualEnd.IsZero() || got.Viewers != nil {
		t.Errorf("ended = %+v", got)
	}
	do(t, server, youtubetest.Command{Do: "premiere", Video: id, DurationSec: ptr(900)})
	if got := read(); got.Broadcast != youtube.BroadcastLive || got.DurationSec != 900 {
		t.Errorf("premiere = %+v", got)
	}
}

func TestChannel(t *testing.T) {
	_, reader, _ := fake(t)
	want := youtube.Channel{ID: youtubetest.ChannelID, Title: youtubetest.ChannelTitle, UploadsPlaylist: youtubetest.UploadsID}
	for name, ask := range map[string]func() (youtube.Channel, error){
		"id": func() (youtube.Channel, error) { return reader.ChannelByID(t.Context(), youtubetest.ChannelID) },
		"handle": func() (youtube.Channel, error) {
			return reader.ChannelByHandle(t.Context(), "@"+youtubetest.ChannelHandle)
		},
		"username": func() (youtube.Channel, error) {
			return reader.ChannelByUsername(t.Context(), youtubetest.ChannelUsername)
		},
	} {
		if got, err := ask(); err != nil || got != want {
			t.Errorf("by %s = %+v, %v", name, got, err)
		}
	}
	_, err := reader.ChannelByHandle(t.Context(), "@nobody")
	wantOutcome(t, err, youtube.NotFound)
}

func TestFailuresOfTheFake(t *testing.T) {
	for _, test := range []struct {
		as        string
		want      youtube.Outcome
		calls     int
		exhausted int
	}{
		{"quota", youtube.Quota, 1, 1},
		{"rate", youtube.SlowDown, 1, 0},
		{"500", youtube.Unavailable, 2, 0},
		{"timeout", youtube.Unavailable, 2, 0},
	} {
		t.Run(test.as, func(t *testing.T) {
			server, reader, counted := fake(t)
			do(t, server, youtubetest.Command{Do: "fail", As: test.as})
			_, err := reader.Playlist(t.Context(), youtubetest.MainPlaylist)
			wantOutcome(t, err, test.want)
			if counted.spent[youtube.UseAdmin] != test.calls || counted.exhausted != test.exhausted {
				t.Errorf("counted %d calls and told %d times, want %d and %d",
					counted.spent[youtube.UseAdmin], counted.exhausted, test.calls, test.exhausted)
			}
		})
	}
	t.Run("the second try succeeds", func(t *testing.T) {
		server, reader, counted := fake(t)
		do(t, server, youtubetest.Command{Do: "fail", As: "500", Calls: 1})
		if _, err := reader.Playlist(t.Context(), youtubetest.MainPlaylist); err != nil {
			t.Fatal(err)
		}
		if counted.spent[youtube.UseAdmin] != 2 {
			t.Errorf("counted %d calls, want 2", counted.spent[youtube.UseAdmin])
		}
	})
}

func TestFailuresByAnswer(t *testing.T) {
	reasons := func(list, detail string) string {
		return fmt.Sprintf(`{"error":{"errors":[{"reason":%q}],"details":[{"reason":%q}]}}`, list, detail)
	}
	const good = `{"items":[{"id":"PLtestmain0001","snippet":{"channelId":"UCtestchannel00000000001"}}]}`
	for name, test := range map[string]struct {
		status int
		body   string
		want   youtube.Outcome
		calls  int32
	}{
		"404":                    {404, reasons("playlistNotFound", ""), youtube.NotFound, 1},
		"403 quota":              {403, reasons("quotaExceeded", ""), youtube.Quota, 1},
		"403 rate":               {403, reasons("rateLimitExceeded", ""), youtube.SlowDown, 1},
		"429":                    {429, "", youtube.SlowDown, 1},
		"400 invalid key":        {400, reasons("badRequest", "API_KEY_INVALID"), youtube.KeyRefused, 1},
		"403 other":              {403, reasons("forbidden", ""), youtube.KeyRefused, 1},
		"403 not JSON":           {403, "<html>", youtube.KeyRefused, 1},
		"400 other":              {400, reasons("invalidParameter", ""), youtube.Refused, 1},
		"401":                    {401, "", youtube.Refused, 1},
		"500":                    {500, "", youtube.Unavailable, 2},
		"503":                    {503, "", youtube.Unavailable, 2},
		"a redirect":             {302, "", youtube.Unavailable, 2},
		"not JSON":               {200, "<html>", youtube.Unavailable, 1},
		"an id that is none":     {200, `{"items":[{"id":"<script>"}]}`, youtube.Unavailable, 1},
		"an answer over 4 MB":    {200, good + strings.Repeat(" ", 4<<20), youtube.Unavailable, 1},
		"a channel that is none": {200, `{"items":[{"id":"PLtestmain0001","snippet":{"channelId":"x"}}]}`, youtube.Unavailable, 1},
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Location", "/elsewhere")
				w.WriteHeader(test.status)
				fmt.Fprint(w, test.body)
			}))
			defer web.Close()
			_, err := newClient(t, web.URL, keyCanary, &meter{}).For(youtube.UseSync).Playlist(t.Context(), "PLtestmain0001")
			wantOutcome(t, err, test.want)
			if calls.Load() != test.calls {
				t.Errorf("%d calls, want %d", calls.Load(), test.calls)
			}
		})
	}
}

func TestAPageThatNamesAnotherForEverEnds(t *testing.T) {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"nextPageToken":"again","items":[]}`)
	}))
	defer web.Close()
	_, err := newClient(t, web.URL, keyCanary, &meter{}).For(youtube.UseSync).Entries(t.Context(), youtubetest.MainPlaylist, 1000)
	wantOutcome(t, err, youtube.Unavailable)
}

func TestKeyTravelsInTheHeaderAndIsPrintedNowhere(t *testing.T) {
	var address, header string
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		address, header = r.URL.String(), r.Header.Get("X-Goog-Api-Key")
		// An answer that repeats the key must not carry it into the error.
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, `{"error":{"message":%q}}`, header)
	}))
	client := newClient(t, web.URL, keyCanary, &meter{})
	_, refused := client.For(youtube.UseSync).Playlist(t.Context(), youtubetest.MainPlaylist)
	if header != keyCanary {
		t.Fatalf("header = %q", header)
	}
	if strings.Contains(address, keyCanary) {
		t.Error("the key is in the address")
	}
	web.Close()
	_, gone := client.For(youtube.UseSync).Playlist(t.Context(), youtubetest.MainPlaylist)
	wantOutcome(t, gone, youtube.Unavailable)

	for _, err := range []error{refused, gone} {
		for _, format := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
			text := fmt.Sprintf(format, err)
			if strings.Contains(text, keyCanary) || strings.Contains(text, "127.0.0.1") || strings.Contains(text, youtubetest.MainPlaylist) {
				t.Errorf("%s prints %s", format, text)
			}
		}
	}
	if strings.Contains(fmt.Sprintf("%+v %#v", client, client), keyCanary) {
		t.Error("printing the client prints the key")
	}
}

func TestWithoutAKeyNothingIsAsked(t *testing.T) {
	counted := &meter{}
	client := newClient(t, "http://127.0.0.1:1", "", counted)
	if client.Connected() {
		t.Error("connected without a key")
	}
	_, err := client.For(youtube.UseLive).ChannelByID(t.Context(), youtubetest.ChannelID)
	wantOutcome(t, err, youtube.KeyRefused)
	if len(counted.spent) != 0 {
		t.Error("a unit was counted")
	}
}

func TestTheMeterStopsACallBeforeItIsMade(t *testing.T) {
	server, reader, counted := fake(t)
	counted.refuse = &youtube.Error{Call: "budget", Outcome: youtube.Quota}
	_, err := reader.Videos(t.Context(), []string{youtubetest.VideoID(1)})
	wantOutcome(t, err, youtube.Quota)
	if server.Units() != 0 {
		t.Error("YouTube was asked")
	}
}

func TestACancelledRequestIsNotTriedAgain(t *testing.T) {
	server, reader, counted := fake(t)
	do(t, server, youtubetest.Command{Do: "fail", As: "timeout"})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := reader.Playlist(ctx, youtubetest.MainPlaylist)
	if !errors.Is(err, context.DeadlineExceeded) || counted.spent[youtube.UseAdmin] != 1 {
		t.Errorf("%v after %d calls", err, counted.spent[youtube.UseAdmin])
	}
}
