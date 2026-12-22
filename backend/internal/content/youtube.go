package content

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// ErrNotYouTubeVideo is returned for a link that does not name one YouTube
// video.
var ErrNotYouTubeVideo = errors.New("the link is not a YouTube video link")

var youTubeIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// maxYouTubeLinkLength bounds the input before it is parsed. Real links with
// every sharing and playlist parameter stay far below it.
const maxYouTubeLinkLength = 2048

// ParseYouTubeID reads the video id out of a YouTube link (research R6). It
// accepts watch, youtu.be, shorts, live and embed links on youtube.com,
// www., m. and music., with any extra parameters, and nothing else. It makes
// no network call (FR-007): whether the video can be embedded is spec 004.
func ParseYouTubeID(link string) (string, error) {
	link = strings.TrimSpace(link)
	if link == "" || len(link) > maxYouTubeLinkLength {
		return "", ErrNotYouTubeVideo
	}
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	parsed, err := url.Parse(link)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil || parsed.Port() != "" {
		return "", ErrNotYouTubeVideo
	}

	id := ""
	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	switch strings.ToLower(parsed.Hostname()) {
	case "youtu.be", "www.youtu.be":
		if len(segments) == 1 {
			id = segments[0]
		}
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com":
		switch {
		case len(segments) == 1 && segments[0] == "watch":
			id = parsed.Query().Get("v")
		case len(segments) == 2 && (segments[0] == "shorts" || segments[0] == "live" || segments[0] == "embed"):
			id = segments[1]
		}
	}
	if !youTubeIDPattern.MatchString(id) {
		return "", ErrNotYouTubeVideo
	}
	return id, nil
}

// YouTubeURL is the link shown back to the admin for a stored id.
func YouTubeURL(id string) string {
	return "https://www.youtube.com/watch?v=" + id
}
