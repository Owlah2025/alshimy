package content

import (
	"errors"
	"strings"
	"testing"
)

func TestParseYouTubeIDAcceptsEveryLinkForm(t *testing.T) {
	const id = "aB3_-xYz019"
	links := []string{
		"https://www.youtube.com/watch?v=" + id,
		"https://youtube.com/watch?v=" + id,
		"http://www.youtube.com/watch?v=" + id,
		"https://m.youtube.com/watch?v=" + id,
		"https://music.youtube.com/watch?v=" + id,
		"https://www.youtube.com/watch?v=" + id + "&list=PL123&index=4&t=90s",
		"https://www.youtube.com/watch?app=desktop&v=" + id,
		"https://www.youtube.com/watch/?v=" + id,
		"https://youtu.be/" + id,
		"https://www.youtu.be/" + id,
		"https://youtu.be/" + id + "?si=abcDEF&t=12",
		"https://youtu.be/" + id + "/",
		"https://www.youtube.com/shorts/" + id,
		"https://youtube.com/shorts/" + id + "?feature=share",
		"https://www.youtube.com/live/" + id + "?si=abc",
		"https://www.youtube.com/embed/" + id + "?start=3",
		"https://m.youtube.com/shorts/" + id,
		"HTTPS://WWW.YOUTUBE.COM/watch?v=" + id,
		"www.youtube.com/watch?v=" + id,
		"youtu.be/" + id,
		"  https://youtu.be/" + id + "\n",
		"https://www.youtube.com/watch?v=" + id + "#comments",
	}
	for _, link := range links {
		t.Run(link, func(t *testing.T) {
			got, err := ParseYouTubeID(link)
			if err != nil {
				t.Fatalf("ParseYouTubeID(%q): %v", link, err)
			}
			if got != id {
				t.Errorf("id = %q, want %q", got, id)
			}
		})
	}
}

func TestParseYouTubeIDRefusesEverythingElse(t *testing.T) {
	const id = "aB3_-xYz019"
	links := map[string]string{
		"empty":                     "",
		"spaces":                    "   ",
		"bare id":                   id,
		"id too short":              "https://youtu.be/aB3_-xYz01",
		"id too long":               "https://youtu.be/aB3_-xYz0199",
		"id with a bad character":   "https://youtu.be/aB3_-xYz01!",
		"id with an escaped space":  "https://youtu.be/aB3_-xYz01%20",
		"id with an escaped slash":  "https://youtu.be/aB3_-xYz0%2F",
		"arabic digits in the id":   "https://youtu.be/aB3_-xYz٠١٩",
		"no id":                     "https://www.youtube.com/watch",
		"empty id":                  "https://www.youtube.com/watch?v=",
		"channel":                   "https://www.youtube.com/@some-channel",
		"playlist":                  "https://www.youtube.com/playlist?list=PL1234567890",
		"home page":                 "https://www.youtube.com/",
		"youtu.be home":             "https://youtu.be/",
		"extra path segment":        "https://youtu.be/" + id + "/more",
		"v on another page":         "https://www.youtube.com/results?v=" + id,
		"other host":                "https://vimeo.com/" + id,
		"host that ends the same":   "https://notyoutube.com/watch?v=" + id,
		"host that starts the same": "https://youtube.com.example.test/watch?v=" + id,
		"unknown subdomain":         "https://evil.youtube.com/watch?v=" + id,
		"youtube in the path":       "https://example.test/youtube.com/watch?v=" + id,
		"youtube as user info":      "https://youtube.com@example.test/watch?v=" + id,
		"user info on youtube":      "https://user@youtube.com/watch?v=" + id,
		"explicit port":             "https://youtube.com:8443/watch?v=" + id,
		"javascript scheme":         "javascript://youtube.com/watch?v=" + id,
		"ftp scheme":                "ftp://youtube.com/watch?v=" + id,
		"not a link":                "درس اليوم",
		"too long":                  "https://youtu.be/" + id + "?x=" + strings.Repeat("a", maxYouTubeLinkLength),
	}
	for name, link := range links {
		t.Run(name, func(t *testing.T) {
			if got, err := ParseYouTubeID(link); !errors.Is(err, ErrNotYouTubeVideo) {
				t.Errorf("ParseYouTubeID(%q) = %q, %v; want ErrNotYouTubeVideo", link, got, err)
			}
		})
	}
}

func TestYouTubeURLRoundTrips(t *testing.T) {
	const id = "aB3_-xYz019"
	got, err := ParseYouTubeID(YouTubeURL(id))
	if err != nil || got != id {
		t.Fatalf("ParseYouTubeID(YouTubeURL(id)) = %q, %v", got, err)
	}
}
