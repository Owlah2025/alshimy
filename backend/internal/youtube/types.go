// Package youtube reads public data from the YouTube Data API (spec 004,
// contracts/youtube.md): four read-only calls and nothing else. It knows
// nothing about lessons or the home page.
package youtube

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

var (
	videoIDPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	playlistIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{12,64}$`)
	channelIDPattern  = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
)

func ValidVideoID(id string) bool    { return videoIDPattern.MatchString(id) }
func ValidPlaylistID(id string) bool { return playlistIDPattern.MatchString(id) }
func ValidChannelID(id string) bool  { return channelIDPattern.MatchString(id) }

type Playlist struct {
	ID           string
	Title        string
	ChannelID    string
	ChannelTitle string
	Count        int
}

// Entry is one place in a playlist. A deleted or private video keeps its place
// but has no publication time, so it is not Available.
type Entry struct {
	VideoID   string
	Position  int
	Available bool
	// Private tells the two reasons for a missing video apart.
	Private bool
}

type Privacy string

const (
	PrivacyPublic   Privacy = "public"
	PrivacyUnlisted Privacy = "unlisted"
	PrivacyPrivate  Privacy = "private"
)

type Broadcast string

const (
	BroadcastNone     Broadcast = "none"
	BroadcastLive     Broadcast = "live"
	BroadcastUpcoming Broadcast = "upcoming"
)

type Video struct {
	ID           string
	Title        string
	Description  string
	PublishedAt  time.Time
	ChannelID    string
	ChannelTitle string
	Privacy      Privacy
	Embeddable   bool
	Processed    bool
	Broadcast    Broadcast
	// DurationSec is 0 for a running stream and when YouTube names no length.
	DurationSec    int
	ActualStart    time.Time
	ActualEnd      time.Time
	ScheduledStart time.Time
	// Viewers is nil when YouTube does not say it.
	Viewers *int
}

type Channel struct {
	ID              string
	Title           string
	UploadsPlaylist string
}

// Outcome is why a call gave no answer (contracts/youtube.md, "Failures").
type Outcome string

const (
	NotFound    Outcome = "not_found"
	Quota       Outcome = "quota"
	SlowDown    Outcome = "slow_down"
	KeyRefused  Outcome = "key_refused"
	Refused     Outcome = "refused"
	Unavailable Outcome = "unavailable"
)

// ErrTooLong means that a playlist has more entries than the caller takes.
var ErrTooLong = errors.New("youtube: the playlist is too long")

// Error names the call and the outcome. It never holds the address, the key, a
// header or the answer, so it is safe to log.
type Error struct {
	Call    string
	Outcome Outcome
	// Status is the HTTP status, 0 without an answer.
	Status int
	cause  error
}

func (e *Error) Error() string {
	return fmt.Sprintf("youtube: %s: %s (HTTP %d)", e.Call, e.Outcome, e.Status)
}

// Unwrap gives only a cancelled or expired context of the caller. An error of
// the network carries the address, so it is dropped where it happens.
func (e *Error) Unwrap() error { return e.cause }

// OutcomeOf is "" for an error that did not come from YouTube.
func OutcomeOf(err error) Outcome {
	var failure *Error
	if errors.As(err, &failure) {
		return failure.Outcome
	}
	return ""
}
