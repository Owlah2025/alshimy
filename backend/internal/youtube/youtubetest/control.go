package youtubetest

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"
)

// Command changes the fake (contracts/youtube.md, "The fake"). Fields that are
// nil or empty stay as they are.
type Command struct {
	Do string `json:"do"`

	Playlist string `json:"playlist,omitempty"`
	Video    string `json:"video,omitempty"`
	// At is a place in the playlist, from 0. Without it a video goes to the end.
	At *int `json:"at,omitempty"`

	Title        *string    `json:"title,omitempty"`
	Description  *string    `json:"description,omitempty"`
	Channel      *string    `json:"channel,omitempty"`
	Privacy      *string    `json:"privacy,omitempty"`
	Embeddable   *bool      `json:"embeddable,omitempty"`
	UploadStatus *string    `json:"upload_status,omitempty"`
	DurationSec  *int       `json:"duration_sec,omitempty"`
	PublishedAt  *time.Time `json:"published_at,omitempty"`

	Viewers *int       `json:"viewers,omitempty"`
	StartAt *time.Time `json:"start_at,omitempty"`

	As    string `json:"as,omitempty"`
	Calls int    `json:"calls,omitempty"`
}

// Do applies one command.
func (s *Server) Do(command Command) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch command.Do {
	case "reset":
		s.clear()
		s.startSet()
		return nil
	case "clear":
		s.clear()
		return nil
	case "create_playlist":
		if command.Playlist == "" {
			return errors.New("a playlist is required")
		}
		list := &playlist{id: command.Playlist, title: "سلسلة تجريبية", channel: ChannelID}
		s.playlists[command.Playlist] = list
		return s.setPlaylist(list, command)
	case "delete_playlist":
		delete(s.playlists, command.Playlist)
		return nil
	case "set_playlist":
		list := s.playlists[command.Playlist]
		if list == nil {
			return fmt.Errorf("no playlist %q", command.Playlist)
		}
		return s.setPlaylist(list, command)
	case "add", "move", "remove":
		return s.place(command)
	case "set":
		if s.videos[command.Video] == nil {
			return fmt.Errorf("no video %q", command.Video)
		}
		s.set(command)
		return nil
	case "delete":
		video := s.videos[command.Video]
		if video == nil {
			return fmt.Errorf("no video %q", command.Video)
		}
		video.deleted = true
		return nil
	case "start_live", "end_live", "schedule_live", "premiere":
		return s.stream(command)
	case "fail":
		if !slices.Contains([]string{"quota", "rate", "500", "timeout", "half", "empty"}, command.As) {
			return fmt.Errorf("no failure %q", command.As)
		}
		s.fail = &failure{as: command.As, calls: command.Calls}
		return nil
	case "work":
		s.fail = nil
		return nil
	}
	return fmt.Errorf("no command %q", command.Do)
}

func (s *Server) setPlaylist(list *playlist, command Command) error {
	if command.Title != nil {
		list.title = *command.Title
	}
	if command.Channel != nil {
		list.channel = *command.Channel
		s.knowChannel(*command.Channel)
	}
	if command.Privacy != nil {
		list.private = *command.Privacy == "private"
	}
	return nil
}

func (s *Server) knowChannel(id string) {
	if s.channelTitle(id) == "" {
		s.channels = append(s.channels, &channel{id: id, title: "قناة تجريبية تانية"})
	}
}

func (s *Server) place(command Command) error {
	list := s.playlists[command.Playlist]
	if list == nil {
		return fmt.Errorf("no playlist %q", command.Playlist)
	}
	if command.Do != "add" {
		at := slices.Index(list.videos, command.Video)
		if at < 0 {
			return fmt.Errorf("no video %q in %q", command.Video, command.Playlist)
		}
		list.videos = slices.Delete(list.videos, at, at+1)
		if command.Do == "remove" {
			return nil
		}
	} else {
		s.set(command)
	}
	at := len(list.videos)
	if command.At != nil {
		at = min(max(*command.At, 0), at)
	}
	list.videos = slices.Insert(list.videos, at, command.Video)
	return nil
}

// set changes a video, and makes it when it is new.
func (s *Server) set(command Command) *Video {
	video := s.videos[command.Video]
	if video == nil {
		video = &Video{
			ID: command.Video, Title: "درس تجريبي", Channel: ChannelID, Privacy: "public", Embeddable: true,
			UploadStatus: "processed", DurationSec: 1800, PublishedAt: s.now(), broadcast: "none",
		}
		s.videos[command.Video] = video
	}
	assign(&video.Title, command.Title)
	assign(&video.Description, command.Description)
	if command.Channel != nil {
		video.Channel = *command.Channel
		s.knowChannel(*command.Channel)
	}
	assign(&video.Privacy, command.Privacy)
	assign(&video.Embeddable, command.Embeddable)
	assign(&video.UploadStatus, command.UploadStatus)
	assign(&video.DurationSec, command.DurationSec)
	assign(&video.PublishedAt, command.PublishedAt)
	if command.Viewers != nil {
		video.viewers = command.Viewers
	}
	return video
}

func assign[T any](to *T, from *T) {
	if from != nil {
		*to = *from
	}
}

func (s *Server) stream(command Command) error {
	if command.Do == "end_live" {
		video := s.videos[command.Video]
		if video == nil || video.broadcast != "live" {
			return fmt.Errorf("no stream %q", command.Video)
		}
		video.broadcast, video.ended = "none", s.now()
		if video.DurationSec == 0 {
			video.DurationSec = max(1, int(video.ended.Sub(video.started).Seconds()))
		}
		assign(&video.DurationSec, command.DurationSec)
		return nil
	}
	if command.Video == "" {
		return errors.New("a video is required")
	}
	video := s.set(command)
	at := s.now()
	assign(&at, command.StartAt)
	switch command.Do {
	case "schedule_live":
		video.broadcast, video.scheduled = "upcoming", at
	case "start_live", "premiere":
		video.broadcast, video.started, video.ended = "live", at, time.Time{}
	}
	// A stream has no length while it runs; a premiere is a finished recording.
	if command.Do != "premiere" {
		video.DurationSec = 0
	}
	return nil
}

func (s *Server) control(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		calls, units := slices.Clone(s.calls), s.units
		s.mu.Unlock()
		if calls == nil {
			calls = []Call{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"calls": calls, "units": units})
	case http.MethodPost:
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		decoder.DisallowUnknownFields()
		var command Command
		if err := decoder.Decode(&command); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.Do(command); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}
