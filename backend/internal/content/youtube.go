package content

import (
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

// ErrNotYouTubeVideo is returned for a link that does not name one YouTube
// video.
var ErrNotYouTubeVideo = errors.New("the link is not a YouTube video link")

var (
	// ErrNotPlaylist is a link that names no playlist.
	ErrNotPlaylist = errors.New("the link is not a YouTube playlist link")
	// ErrPersonalPlaylist is a mix, or a list only its owner can open.
	ErrPersonalPlaylist = errors.New("the playlist belongs to one person's account")
	// ErrNotChannel is a link that names no channel the API can find.
	ErrNotChannel = errors.New("the link is not a YouTube channel link")

	errNotYouTube = errors.New("the link is not on YouTube")
)

var (
	youTubeIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	// Handles may be written in Arabic.
	channelNamePattern = regexp.MustCompile(`^[\p{L}\p{M}\p{N}_.\x{00B7}\x{200C}-]{1,60}$`)
)

// maxYouTubeLinkLength bounds the input before it is parsed. Real links with
// every sharing and playlist parameter stay far below it.
const maxYouTubeLinkLength = 2048

// youTubeLink reads an address of YouTube's own hosts and the parts of its
// path. short is true for youtu.be, whose path is the id of a video.
func youTubeLink(link string) (parsed *url.URL, segments []string, short bool, err error) {
	link = strings.TrimSpace(link)
	if link == "" || len(link) > maxYouTubeLinkLength {
		return nil, nil, false, errNotYouTube
	}
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	parsed, err = url.Parse(link)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil || parsed.Port() != "" {
		return nil, nil, false, errNotYouTube
	}
	segments = strings.Split(strings.Trim(parsed.Path, "/"), "/")
	switch strings.ToLower(parsed.Hostname()) {
	case "youtu.be", "www.youtu.be":
		return parsed, segments, true, nil
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com":
		return parsed, segments, false, nil
	}
	return nil, nil, false, errNotYouTube
}

// ParseYouTubeID reads the video id out of a YouTube link (research R6). It
// accepts watch, youtu.be, shorts, live and embed links on youtube.com,
// www., m. and music., with any extra parameters, and nothing else. It makes
// no network call: whether the video plays on the site is asked by its own
// route, and saving never waits for the answer (004, FR-019).
func ParseYouTubeID(link string) (string, error) {
	parsed, segments, short, err := youTubeLink(link)
	if err != nil {
		return "", ErrNotYouTubeVideo
	}
	id := ""
	switch {
	case short:
		if len(segments) == 1 {
			id = segments[0]
		}
	case len(segments) == 1 && segments[0] == "watch":
		id = parsed.Query().Get("v")
	case len(segments) == 2 && (segments[0] == "shorts" || segments[0] == "live" || segments[0] == "embed"):
		id = segments[1]
	}
	if !youTubeIDPattern.MatchString(id) {
		return "", ErrNotYouTubeVideo
	}
	return id, nil
}

// ParsePlaylistID reads the playlist out of its own link or out of the link of
// a video that was opened inside it (004, FR-001). An automatic mix and the
// personal lists are refused without asking YouTube: only their owner sees
// them.
func ParsePlaylistID(link string) (string, error) {
	parsed, segments, short, err := youTubeLink(link)
	if err != nil || len(segments) != 1 || (!short && segments[0] != "watch" && segments[0] != "playlist") {
		return "", ErrNotPlaylist
	}
	id := parsed.Query().Get("list")
	if id == "LL" || id == "WL" || strings.HasPrefix(id, "RD") {
		return "", ErrPersonalPlaylist
	}
	if !youtube.ValidPlaylistID(id) {
		return "", ErrNotPlaylist
	}
	return id, nil
}

// ChannelRef is how a link names a channel: exactly one field is set.
type ChannelRef struct{ ID, Handle, Username string }

// ParseChannel reads the channel out of the link in the settings (004,
// FR-021). The old addresses /c/name and youtube.com/name cannot be asked for,
// so they are refused.
func ParseChannel(link string) (ChannelRef, error) {
	_, segments, short, err := youTubeLink(link)
	if err != nil || short {
		return ChannelRef{}, ErrNotChannel
	}
	if handle, found := strings.CutPrefix(segments[0], "@"); found && channelNamePattern.MatchString(handle) {
		return ChannelRef{Handle: handle}, nil
	}
	if len(segments) >= 2 {
		switch {
		case segments[0] == "channel" && youtube.ValidChannelID(segments[1]):
			return ChannelRef{ID: segments[1]}, nil
		case segments[0] == "user" && channelNamePattern.MatchString(segments[1]):
			return ChannelRef{Username: segments[1]}, nil
		}
	}
	return ChannelRef{}, ErrNotChannel
}

// PlaylistURL is the playlist's own page.
func PlaylistURL(id string) string {
	return "https://www.youtube.com/playlist?list=" + id
}

// YouTubeURL is the link shown back to the admin for a stored id.
func YouTubeURL(id string) string {
	return "https://www.youtube.com/watch?v=" + id
}
