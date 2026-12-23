package live

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

var noon = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func running(id string, since time.Duration, change func(*youtube.Video)) youtube.Video {
	video := youtube.Video{
		ID: id, Title: "درس تجريبي", Privacy: youtube.PrivacyPublic, Embeddable: true, Broadcast: youtube.BroadcastLive, ActualStart: noon.Add(-since),
	}
	if change != nil {
		change(&video)
	}
	return video
}

func TestChoose(t *testing.T) {
	announced := func(id string, in time.Duration) youtube.Video {
		return youtube.Video{ID: id, Privacy: youtube.PrivacyPublic, Broadcast: youtube.BroadcastUpcoming, ScheduledStart: noon.Add(in)}
	}
	var many []youtube.Video
	for number := range 12 {
		many = append(many, announced(fmt.Sprintf("later%06d", number), time.Duration(12-number)*time.Hour))
	}
	for name, test := range map[string]struct {
		videos  []youtube.Video
		shown   string
		want    string
		waiting []string
	}{
		"nothing":                      {},
		"a recorded lesson":            {videos: []youtube.Video{{ID: "a", Privacy: youtube.PrivacyPublic, Broadcast: youtube.BroadcastNone, DurationSec: 1800}}},
		"live":                         {videos: []youtube.Video{running("a", time.Minute, nil)}, want: "a"},
		"ended a moment ago":           {videos: []youtube.Video{running("a", time.Hour, func(v *youtube.Video) { v.ActualEnd = noon })}, shown: "a"},
		"not begun":                    {videos: []youtube.Video{running("a", 0, func(v *youtube.Video) { v.ActualStart = time.Time{} })}},
		"announced":                    {videos: []youtube.Video{announced("a", time.Hour)}, waiting: []string{"a"}},
		"a premiere has a length":      {videos: []youtube.Video{running("a", time.Minute, func(v *youtube.Video) { v.DurationSec = 1800 })}},
		"private":                      {videos: []youtube.Video{running("a", time.Minute, func(v *youtube.Video) { v.Privacy = youtube.PrivacyPrivate })}},
		"unlisted":                     {videos: []youtube.Video{running("a", time.Minute, func(v *youtube.Video) { v.Privacy = youtube.PrivacyUnlisted })}},
		"not embeddable is still live": {videos: []youtube.Video{running("a", time.Minute, func(v *youtube.Video) { v.Embeddable = false })}, want: "a"},
		"two at once, the later one":   {videos: []youtube.Video{running("a", time.Hour, nil), running("b", time.Minute, nil)}, want: "b"},
		"the shown one stays":          {videos: []youtube.Video{running("a", time.Hour, nil), running("b", time.Minute, nil)}, shown: "a", want: "a"},
		"the shown one ended": {
			videos: []youtube.Video{running("a", time.Hour, func(v *youtube.Video) { v.ActualEnd = noon }), running("b", time.Minute, nil)}, shown: "a", want: "b",
		},
		"the nearest ten of twelve": {videos: many, waiting: []string{
			"later000011", "later000010", "later000009", "later000008", "later000007", "later000006", "later000005", "later000004", "later000003", "later000002",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			videos := map[string]youtube.Video{}
			for _, video := range test.videos {
				videos[video.ID] = video
			}
			// The order of a map changes; the answer must not.
			for range 20 {
				stream, waiting := choose(videos, test.shown, noon)
				got := ""
				if stream != nil {
					got = stream.ID
				}
				if got != test.want || !slices.Equal(waiting, test.waiting) {
					t.Fatalf("live = %q, waiting = %v; want %q, %v", got, waiting, test.want, test.waiting)
				}
			}
		})
	}
}

func TestLinksOfAManualStream(t *testing.T) {
	const facebook = "https://www.facebook.com/testpage/videos/1234567890"
	for _, test := range []struct {
		platform, link, showAs string
		// want is the stored address, or the code of the refusal.
		want, shown, field string
	}{
		{YouTube, "https://youtu.be/testlive001?si=x", "", "https://www.youtube.com/watch?v=testlive001", Player, ""},
		{YouTube, "https://www.youtube.com/live/testlive001", Card, "https://www.youtube.com/watch?v=testlive001", Card, ""},
		{YouTube, "https://www.youtube.com/@testchannel/live", "", CodeWrongPlatform, "", "url"},
		{YouTube, facebook, "", CodeWrongPlatform, "", "url"},
		{Facebook, facebook, "", facebook, Player, ""},
		{Facebook, " " + facebook + "\n", Card, facebook, Card, ""},
		{Facebook, "https://M.Facebook.com/watch/?v=1", "", "https://m.facebook.com/watch/?v=1", Player, ""},
		{Facebook, "https://web.facebook.com/watch/live/?v=1", Player, "https://web.facebook.com/watch/live/?v=1", Player, ""},
		{Facebook, "https://fb.watch/abc123/", "", "https://fb.watch/abc123/", Card, ""},
		{Facebook, "https://fb.watch/abc123/", Player, content.CodeInvalid, "", "show_as"},
		{Facebook, "https://facebook.com.example.org/videos/1", "", CodeWrongPlatform, "", "url"},
		{Facebook, "https://www.facebook.com@example.org/videos/1", "", settings.CodeNotHTTPS, "", "url"},
		{Facebook, "https://example.org/www.facebook.com", "", CodeWrongPlatform, "", "url"},
		{Facebook, "https://notfacebook.com/videos/1", "", CodeWrongPlatform, "", "url"},
		{Facebook, "https://www.facebook.com:8443/videos/1", "", content.CodeInvalid, "", "url"},
		{Facebook, "https://www.facebook.com:/videos/1", "", content.CodeInvalid, "", "url"},
		{Facebook, "https://www.facebook.com./videos/1", "", CodeWrongPlatform, "", "url"},
		{Facebook, "http://www.facebook.com/videos/1", "", settings.CodeNotHTTPS, "", "url"},
		{Facebook, "javascript:alert(1)//www.facebook.com", "", settings.CodeNotHTTPS, "", "url"},
		{Telegram, "https://t.me/testchannel/12", "", "https://t.me/testchannel/12", Card, ""},
		{Telegram, "https://telegram.me/testchannel", "", "https://telegram.me/testchannel", Card, ""},
		{Telegram, "https://t.me/testchannel/12", Player, content.CodeInvalid, "", "show_as"},
		{Telegram, "https://t.me.example.org/x", "", CodeWrongPlatform, "", "url"},
		{Other, "https://radio.example.org/live?room=1", "", "https://radio.example.org/live?room=1", Card, ""},
		{Other, "https://radio.example.org/live", Player, content.CodeInvalid, "", "show_as"},
		{Other, "https://radio.example.org/" + strings.Repeat("a", 500), "", content.CodeTooLong, "", "url"},
		{Other, "https://radio.example.org/a b", "", settings.CodeNotHTTPS, "", "url"},
		{Other, "https://name:secret@radio.example.org/", "", settings.CodeNotHTTPS, "", "url"},
		{Other, "  ", "", content.CodeRequired, "", "url"},
		{"instagram", "https://example.org/", "", content.CodeInvalid, "", "platform"},
		{Other, "https://radio.example.org/live", "window", content.CodeInvalid, "", "show_as"},
	} {
		t.Run(test.platform+" "+test.link[:min(len(test.link), 50)]+" "+test.showAs, func(t *testing.T) {
			checked, err := ManualInput{Platform: test.platform, URL: test.link, ShowAs: test.showAs}.check()
			if test.field != "" {
				var refused *content.FieldError
				if !errors.As(err, &refused) || refused.Field != test.field || refused.Code != test.want {
					t.Fatalf("got %v, want %s: %s", err, test.field, test.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if checked.url != test.want || checked.showAs != test.shown {
				t.Errorf("got %s as %s, want %s as %s", checked.url, checked.showAs, test.want, test.shown)
			}
		})
	}

	if _, err := (ManualInput{Platform: Telegram, URL: "https://t.me/x", Title: strings.Repeat("ا", 201)}).check(); err == nil {
		t.Error("a title of 201 letters was taken")
	}
}

// The address in the player's frame is Facebook's own and nothing of the pasted
// link gets out of its one parameter.
func TestEmbedURL(t *testing.T) {
	embed := embedURL(Facebook, "https://m.facebook.com/watch/?v=1&autoplay=true#x")
	want := "https://www.facebook.com/plugins/video.php?href=https%3A%2F%2Fwww.facebook.com%2Fwatch%2F%3Fv%3D1%26autoplay%3Dtrue%23x&show_text=false"
	if embed == nil || *embed != want {
		t.Errorf("got %v, want %s", embed, want)
	}
	for _, link := range [][2]string{{YouTube, "https://www.facebook.com/1"}, {Facebook, "https://fb.watch/1"}, {Facebook, "https://example.org/"}} {
		if embed := embedURL(link[0], link[1]); embed != nil {
			t.Errorf("%v has a player: %s", link, *embed)
		}
	}
}
