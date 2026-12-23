package content

import (
	"errors"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

func TestParsePlaylistID(t *testing.T) {
	const id = "PLtestmain0001"
	for _, link := range []string{
		"https://www.youtube.com/playlist?list=" + id,
		"https://youtube.com/playlist?list=" + id + "&si=abc",
		"http://m.youtube.com/playlist?list=" + id,
		"https://music.youtube.com/playlist?list=" + id,
		"https://www.youtube.com/watch?v=testvid0001&list=" + id + "&index=3",
		"https://youtu.be/testvid0001?list=" + id,
		"youtube.com/playlist?list=" + id,
		"  https://www.youtube.com/playlist/?list=" + id + "\n",
	} {
		if got, err := ParsePlaylistID(link); err != nil || got != id {
			t.Errorf("%s = %q, %v", link, got, err)
		}
	}
	for link, want := range map[string]error{
		"https://www.youtube.com/watch?v=testvid0001&list=RDtestvid0001": ErrPersonalPlaylist,
		"https://www.youtube.com/playlist?list=LL":                       ErrPersonalPlaylist,
		"https://www.youtube.com/playlist?list=WL":                       ErrPersonalPlaylist,
		"":                                       ErrNotPlaylist,
		id:                                       ErrNotPlaylist,
		"https://www.youtube.com/playlist":       ErrNotPlaylist,
		"https://www.youtube.com/playlist?list=": ErrNotPlaylist,
		"https://www.youtube.com/playlist?list=PL%20test%20main": ErrNotPlaylist,
		"https://www.youtube.com/watch?v=testvid0001":            ErrNotPlaylist,
		"https://www.youtube.com/@test/playlists?list=" + id:     ErrNotPlaylist,
		"https://youtube.com.example.org/playlist?list=" + id:    ErrNotPlaylist,
		"https://example.org/playlist?list=" + id:                ErrNotPlaylist,
		"https://user@www.youtube.com/playlist?list=" + id:       ErrNotPlaylist,
		"https://www.youtube.com:8443/playlist?list=" + id:       ErrNotPlaylist,
		"javascript://www.youtube.com/playlist?list=" + id:       ErrNotPlaylist,
	} {
		if got, err := ParsePlaylistID(link); !errors.Is(err, want) || got != "" {
			t.Errorf("%s = %q, %v; want %v", link, got, err, want)
		}
	}
}

func TestParseChannel(t *testing.T) {
	const id = "UCtestchannel00000000001"
	for link, want := range map[string]ChannelRef{
		"https://www.youtube.com/channel/" + id:             {ID: id},
		"https://youtube.com/channel/" + id + "/videos":     {ID: id},
		"https://www.youtube.com/@test-channel":             {Handle: "test-channel"},
		"https://m.youtube.com/@test.channel/streams?si=x":  {Handle: "test.channel"},
		"https://www.youtube.com/@قناة_تجريبية":             {Handle: "قناة_تجريبية"},
		"https://www.youtube.com/@%D9%82%D9%86%D8%A7%D8%A9": {Handle: "قناة"},
		"https://www.youtube.com/user/testchannel":          {Username: "testchannel"},
	} {
		if got, err := ParseChannel(link); err != nil || got != want {
			t.Errorf("%s = %+v, %v; want %+v", link, got, err, want)
		}
	}
	for _, link := range []string{
		"", "https://www.youtube.com", "https://www.youtube.com/", "https://www.youtube.com/c/testchannel",
		"https://www.youtube.com/testchannel", "https://www.youtube.com/channel/short", "https://www.youtube.com/channel",
		"https://www.youtube.com/@", "https://www.youtube.com/@a%20b", "https://www.youtube.com/watch?v=testvid0001",
		"https://youtu.be/@test-channel", "https://example.org/@test-channel",
	} {
		if got, err := ParseChannel(link); !errors.Is(err, ErrNotChannel) {
			t.Errorf("%s = %+v, %v; want a refusal", link, got, err)
		}
	}
}

// good is a video that can be a lesson.
func good(id string) youtube.Video {
	return youtube.Video{
		ID: id, Title: "درس تجريبي", PublishedAt: time.Date(2026, 1, 1, 18, 0, 0, 0, time.UTC),
		Privacy: youtube.PrivacyPublic, Embeddable: true, Processed: true, Broadcast: youtube.BroadcastNone, DurationSec: 60,
	}
}

func TestWhyAVideoIsNoLesson(t *testing.T) {
	entry := youtube.Entry{VideoID: "testvid0001", Available: true}
	for name, test := range map[string]struct {
		entry  youtube.Entry
		change func(*youtube.Video)
		shown  bool
		want   string
	}{
		"fine":                       {entry, func(*youtube.Video) {}, true, ""},
		"private in the list":        {youtube.Entry{Private: true}, func(*youtube.Video) {}, false, LeftOutPrivate},
		"deleted in the list":        {youtube.Entry{}, func(*youtube.Video) {}, false, LeftOutDeleted},
		"not shown any more":         {entry, func(*youtube.Video) {}, false, LeftOutDeleted},
		"unlisted":                   {entry, func(v *youtube.Video) { v.Privacy = youtube.PrivacyUnlisted }, true, LeftOutUnlisted},
		"private":                    {entry, func(v *youtube.Video) { v.Privacy = youtube.PrivacyPrivate }, true, LeftOutPrivate},
		"an unknown privacy":         {entry, func(v *youtube.Video) { v.Privacy = "" }, true, LeftOutPrivate},
		"not embeddable":             {entry, func(v *youtube.Video) { v.Embeddable = false }, true, LeftOutNotEmbeddable},
		"live":                       {entry, func(v *youtube.Video) { v.Broadcast = youtube.BroadcastLive }, true, LeftOutLive},
		"announced":                  {entry, func(v *youtube.Video) { v.Broadcast = youtube.BroadcastUpcoming }, true, LeftOutLive},
		"live and not processed":     {entry, func(v *youtube.Video) { v.Broadcast, v.Processed = youtube.BroadcastLive, false }, true, LeftOutLive},
		"processing":                 {entry, func(v *youtube.Video) { v.Processed = false }, true, LeftOutProcessing},
		"no length yet":              {entry, func(v *youtube.Video) { v.DurationSec = 0 }, true, LeftOutProcessing},
		"unlisted and not embedable": {entry, func(v *youtube.Video) { v.Privacy, v.Embeddable = youtube.PrivacyUnlisted, false }, true, LeftOutUnlisted},
	} {
		video := good("testvid0001")
		test.change(&video)
		if got := whyNot(test.entry, video, test.shown); got != test.want {
			t.Errorf("%s = %q, want %q", name, got, test.want)
		}
	}
}

func TestNumbersHaveNoHoles(t *testing.T) {
	var entries []youtube.Entry
	videos := map[string]youtube.Video{}
	for position, id := range []string{"testvid0001", "testvid0002", "testvid0001", "testvid0003", "testvid0004"} {
		entries = append(entries, youtube.Entry{VideoID: id, Position: position, Available: true})
		videos[id] = good(id)
	}
	closed := good("testvid0003")
	closed.Embeddable = false
	videos["testvid0003"] = closed

	places := choose(entries, videos)
	reasons := []string{}
	for _, place := range places {
		reasons = append(reasons, place.leftOut)
	}
	if want := []string{"", "", LeftOutRepeated, LeftOutNotEmbeddable, ""}; !equal(reasons, want) {
		t.Errorf("reasons = %v, want %v", reasons, want)
	}
	ids := func(fromEnd bool) (ids []string) {
		for _, lesson := range lessonsOf(places, fromEnd) {
			ids = append(ids, lesson.entry.VideoID)
		}
		return ids
	}
	if got, want := ids(false), []string{"testvid0001", "testvid0002", "testvid0004"}; !equal(got, want) {
		t.Errorf("in order = %v, want %v", got, want)
	}
	if got, want := ids(true), []string{"testvid0004", "testvid0002", "testvid0001"}; !equal(got, want) {
		t.Errorf("from the end = %v, want %v", got, want)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func TestNewestFirst(t *testing.T) {
	for name, test := range map[string]struct {
		days []int
		want bool
	}{
		"nothing":               {nil, false},
		"one":                   {[]int{1}, false},
		"rising":                {[]int{1, 2, 3, 4, 5}, false},
		"falling":               {[]int{5, 4, 3, 2, 1}, true},
		"three of four falling": {[]int{5, 4, 3, 2, 9}, true},
		"half falling":          {[]int{5, 4, 6, 3, 9}, false},
		"all on one day":        {[]int{3, 3, 3, 3}, false},
	} {
		var places []playlistVideo
		for _, day := range test.days {
			video := good("testvid0001")
			video.PublishedAt = time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC)
			places = append(places, playlistVideo{video: video})
		}
		if got := newestFirst(places); got != test.want {
			t.Errorf("%s = %t, want %t", name, got, test.want)
		}
	}
}

func TestTextOfAVideo(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatal(err)
	}
	service := &Service{cairo: cairo}
	video := good("testvid0001")
	video.Title, video.Description = "  درس تجريبي  ", " وصف تجريبي \n"
	video.PublishedAt = time.Date(2026, 1, 1, 23, 30, 0, 0, time.UTC)
	if got, want := service.textOf(video), (videoText{title: "درس تجريبي", description: "وصف تجريبي", recordedAt: "2026-01-02"}); got != want {
		t.Errorf("text = %+v, want %+v", got, want)
	}

	for description, contact := range map[string]bool{
		"":                                 false,
		"تابعنا على https://wa.me/201":     true,
		"https://chat.WhatsApp.com/x":      true,
		"كلمنا واتساب":                     true,
		"للتواصل: 0100 000 0000":           true,
		"للتواصل: (010) 0000-0000":         true,
		"للتواصل: ٠١٠٠٠٠٠٠٠٠٠":             true,
		"للتواصل: ‪+20 100‬ 00000":         true,
		"شرح كتاب طُبع سنة 1445، صفحة 123": false,
		"00:00 مقدمة\n12:30 الباب الأول\n45:10 الباب التاني": false,
		"من 2023-2024": false,
	} {
		video.Description = description
		got := service.textOf(video)
		if got.withoutDescription != contact || (got.description == "") != (contact || description == "") {
			t.Errorf("%q: kept %q, dropped %t; want dropped %t", description, got.description, got.withoutDescription, contact)
		}
	}
}
