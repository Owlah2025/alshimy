package content

import (
	"strings"
	"time"
	"unicode"

	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

// Why a video of a playlist is no lesson (004, FR-003).
const (
	LeftOutPrivate       = "private"
	LeftOutDeleted       = "deleted"
	LeftOutUnlisted      = "unlisted"
	LeftOutNotEmbeddable = "not_embeddable"
	LeftOutLive          = "live"
	LeftOutProcessing    = "processing"
	// LeftOutRepeated is only for the preview: the video has one row, at its
	// first place.
	LeftOutRepeated = "repeated"
)

// playlistVideo is one place of a playlist and what becomes of it.
type playlistVideo struct {
	entry youtube.Entry
	// video is empty when YouTube does not show it.
	video youtube.Video
	// leftOut is "" for a video that becomes a lesson.
	leftOut string
}

// whyNot is the first reason that fits, "" for a video that can be a lesson. A
// stream comes before "processing", because YouTube has not processed it either
// while it runs.
func whyNot(entry youtube.Entry, video youtube.Video, shown bool) string {
	switch {
	case !entry.Available && entry.Private:
		return LeftOutPrivate
	case !entry.Available, !shown:
		return LeftOutDeleted
	case video.Privacy == youtube.PrivacyUnlisted:
		return LeftOutUnlisted
	case video.Privacy != youtube.PrivacyPublic:
		return LeftOutPrivate
	case !video.Embeddable:
		return LeftOutNotEmbeddable
	case video.Broadcast != youtube.BroadcastNone:
		return LeftOutLive
	case !video.Processed || video.DurationSec <= 0:
		return LeftOutProcessing
	}
	return ""
}

func choose(entries []youtube.Entry, videos map[string]youtube.Video) []playlistVideo {
	chosen := make([]playlistVideo, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		video, shown := videos[entry.VideoID]
		place := playlistVideo{entry: entry, video: video, leftOut: whyNot(entry, video, shown)}
		if seen[entry.VideoID] {
			place.leftOut = LeftOutRepeated
		}
		seen[entry.VideoID] = true
		chosen = append(chosen, place)
	}
	return chosen
}

// lessonsOf are the videos that become lessons, in the order they are counted.
func lessonsOf(places []playlistVideo, fromEnd bool) []playlistVideo {
	var lessons []playlistVideo
	for _, place := range places {
		if place.leftOut == "" {
			lessons = append(lessons, place)
		}
	}
	if fromEnd {
		for left, right := 0, len(lessons)-1; left < right; left, right = left+1, right-1 {
			lessons[left], lessons[right] = lessons[right], lessons[left]
		}
	}
	return lessons
}

// newestFirst is true when at least three of four neighbours have a falling
// date, so that the first lesson is probably at the end (Q2).
func newestFirst(places []playlistVideo) bool {
	lessons := lessonsOf(places, false)
	falling := 0
	for index := 1; index < len(lessons); index++ {
		if lessons[index].video.PublishedAt.Before(lessons[index-1].video.PublishedAt) {
			falling++
		}
	}
	return falling > 0 && falling*4 >= (len(lessons)-1)*3
}

// videoText is what a lesson takes from its video (004, FR-005).
type videoText struct {
	title, description, recordedAt string
	// withoutDescription: YouTube has one, and the site does not take it (Q5).
	withoutDescription bool
}

func (s *Service) textOf(video youtube.Video) videoText {
	text := videoText{
		title: strings.TrimSpace(video.Title), description: strings.TrimSpace(video.Description),
		recordedAt: video.PublishedAt.In(s.cairo).Format(time.DateOnly),
	}
	// The site neither cuts nor rewrites a text, so one with a contact in it, or
	// one that does not fit, is not taken at all.
	if hasContact(text.description) || len([]rune(text.description)) > maxDescription {
		text.description, text.withoutDescription = "", true
	}
	return text
}

// contactDigits is the shortest run of digits taken for a telephone number.
const contactDigits = 9

// hasContact finds a WhatsApp link or a telephone number, however its digits
// are spaced and in whichever digits it is written.
func hasContact(text string) bool {
	lower := strings.ToLower(text)
	for _, word := range []string{"wa.me", "whatsapp", "واتس"} {
		if strings.Contains(lower, word) {
			return true
		}
	}
	run := 0
	for _, r := range text {
		switch {
		case unicode.IsDigit(r):
			if run++; run >= contactDigits {
				return true
			}
		// What people write between the digits of one number, and the invisible
		// marks that Arabic text has around it.
		case r == ' ', r == '\t', r == ' ', r == ' ', strings.ContainsRune("-–.()+_", r), unicode.Is(unicode.Cf, r):
		default:
			run = 0
		}
	}
	return false
}
