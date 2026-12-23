package live

import (
	"context"
	"fmt"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/settings"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

// Status is the live screen of the admin area.
type Status struct {
	Detection Detection `json:"detection"`
	Manual    *Manual   `json:"manual"`
	// Shown is what the site shows now.
	Shown *Stream `json:"shown"`
	Usage Usage   `json:"usage"`
}

// Detection is what the check of the channel knows.
type Detection struct {
	Connected      bool              `json:"connected"`
	Channel        *settings.Channel `json:"channel"`
	ChannelProblem *string           `json:"channel_problem"`
	State          string            `json:"state"`
	Title          *string           `json:"title"`
	CheckedAt      *time.Time        `json:"checked_at"`
	Problem        *string           `json:"problem"`
}

// Usage is what was asked of YouTube today, by its own day.
type Usage struct {
	Units    int       `json:"units"`
	Limit    int       `json:"limit"`
	ResetsAt time.Time `json:"resets_at"`
}

func (s *Service) Status(ctx context.Context) (Status, error) {
	var status Status
	site, err := s.settings.Get(ctx)
	if err != nil {
		return status, err
	}
	status.Detection = Detection{
		Connected: s.youtube.Connected(), Channel: site.YouTubeChannel, ChannelProblem: site.YouTubeChannelProblem, State: "unknown",
	}
	if status.Detection.Channel != nil {
		detection := &status.Detection
		if err := s.db.QueryRow(ctx, `SELECT title, checked_at, problem FROM youtube_live WHERE id = 1`).Scan(
			&detection.Title, &detection.CheckedAt, &detection.Problem); err != nil {
			return status, fmt.Errorf("reading the live check: %w", err)
		}
		switch {
		case detection.CheckedAt == nil || detection.CheckedAt.Before(s.now().Add(-freshFor)):
			detection.Title = nil
		case detection.Title != nil:
			detection.State = "live"
		default:
			detection.State = "not_live"
		}
	}
	if status.Manual, err = s.manualOn(ctx); err != nil {
		return status, err
	}
	if status.Shown, err = s.Current(ctx); err != nil {
		return status, err
	}
	units, resetsAt, err := s.budget.Usage(ctx)
	status.Usage = Usage{Units: units, Limit: youtube.DailyUnits, ResetsAt: resetsAt}
	return status, err
}
