package live

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

const (
	// newestUploads is how far back a stream is looked for in the channel's list.
	newestUploads = 40
	// maxWaiting is how many announced streams are remembered.
	maxWaiting = 10
	// videosPerCall is what YouTube answers for one unit.
	videosPerCall = 50
	// channelKept is when the channel of an unchanged link is asked for again,
	// and channelRetry when YouTube did not know it.
	channelKept  = 24 * time.Hour
	channelRetry = time.Hour
	// quotaRetry is the rhythm after YouTube said that the day is used up.
	quotaRetry = 15 * time.Minute
)

// Check is what one look at the channel came to.
type Check struct {
	// Next is when the channel is due again.
	Next time.Time
	// Started and Ended are videos whose stream was first seen, or seen no more.
	Started, Ended string
}

// known is the row of youtube_live with the link of the settings.
type known struct {
	link, channelLink  *string
	channelID, uploads *string
	channelProblem     *string
	channelCheckedAt   *time.Time
	waiting            []string
	shown              string
}

// Detect looks at the channel when it is due (FR-021, FR-022, research R8). One
// worker does it: moving the time on is the claim.
func (s *Service) Detect(ctx context.Context) (Check, error) {
	now := s.now()
	check := Check{Next: now.Add(s.checkEvery)}
	if !s.youtube.Connected() {
		return check, nil
	}
	var row known
	err := s.db.QueryRow(ctx, `
		UPDATE youtube_live l SET check_next_at = $2 FROM site_settings g
		 WHERE l.id = 1 AND g.id = 1 AND l.check_next_at <= $1
		RETURNING g.youtube_url, l.channel_link, l.channel_id, l.uploads_playlist_id, l.channel_problem, l.channel_checked_at,
		          l.waiting_video_ids, COALESCE(l.video_id, '')`, now, check.Next).Scan(
		&row.link, &row.channelLink, &row.channelID, &row.uploads, &row.channelProblem, &row.channelCheckedAt, &row.waiting, &row.shown)
	if errors.Is(err, pgx.ErrNoRows) {
		if err := s.db.QueryRow(ctx, `SELECT check_next_at FROM youtube_live WHERE id = 1`).Scan(&check.Next); err != nil {
			return check, fmt.Errorf("reading when the channel is due: %w", err)
		}
		return check, nil
	}
	if err != nil {
		return check, fmt.Errorf("taking the live check: %w", err)
	}

	reader := s.youtube.For(youtube.UseLive)
	before := row.shown
	found, err := s.channelOf(ctx, reader, &row, now)
	var stream *youtube.Video
	if err == nil && found {
		stream, err = s.look(ctx, reader, row, now)
	}
	if err != nil {
		return check, s.failed(ctx, &check, now, err)
	}
	if stream != nil && stream.ID != before {
		check.Started = stream.ID
	}
	if before != "" && (stream == nil || stream.ID != before) {
		check.Ended = before
	}
	return check, nil
}

// channelOf makes sure that row has the channel of the link in the settings. It
// is false when there is none; the row then says why.
func (s *Service) channelOf(ctx context.Context, reader *youtube.Reader, row *known, now time.Time) (bool, error) {
	same := row.link != nil && row.channelLink != nil && *row.link == *row.channelLink
	if same && row.channelCheckedAt != nil {
		keep := channelKept
		if row.channelID == nil {
			keep = channelRetry
		}
		if now.Sub(*row.channelCheckedAt) < keep {
			return row.channelID != nil, nil
		}
	}
	if row.link == nil {
		return false, s.noChannel(ctx, row, settings.NoLink, now)
	}
	ref, err := content.ParseChannel(*row.link)
	if err != nil {
		return false, s.noChannel(ctx, row, settings.LinkNotUnderstood, now)
	}
	var channel youtube.Channel
	switch {
	case ref.ID != "":
		channel, err = reader.ChannelByID(ctx, ref.ID)
	case ref.Handle != "":
		channel, err = reader.ChannelByHandle(ctx, ref.Handle)
	default:
		channel, err = reader.ChannelByUsername(ctx, ref.Username)
	}
	if youtube.OutcomeOf(err) == youtube.NotFound {
		return false, s.noChannel(ctx, row, settings.ChannelNotFound, now)
	}
	if err != nil {
		return false, err
	}
	if row.channelID == nil || *row.channelID != channel.ID {
		// What was found belongs to another channel.
		if err := s.forget(ctx); err != nil {
			return false, err
		}
		row.waiting, row.shown = nil, ""
	}
	if _, err := s.db.Exec(ctx, `
		UPDATE youtube_live SET channel_link = $1, channel_id = $2, channel_title = $3, uploads_playlist_id = $4,
		       channel_problem = NULL, channel_checked_at = $5
		 WHERE id = 1`, *row.link, channel.ID, channel.Title, channel.UploadsPlaylist, now); err != nil {
		return false, fmt.Errorf("storing the channel: %w", err)
	}
	row.channelID, row.uploads = &channel.ID, &channel.UploadsPlaylist
	return true, nil
}

func (s *Service) noChannel(ctx context.Context, row *known, problem string, now time.Time) error {
	if err := s.forget(ctx); err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `
		UPDATE youtube_live SET channel_link = $1, channel_id = NULL, channel_title = NULL, uploads_playlist_id = NULL,
		       channel_problem = $2, channel_checked_at = $3
		 WHERE id = 1`, row.link, problem, now); err != nil {
		return fmt.Errorf("storing why there is no channel: %w", err)
	}
	return nil
}

// forget drops everything that was seen on the channel so far.
func (s *Service) forget(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, `
		UPDATE youtube_live SET waiting_video_ids = '{}', video_id = NULL, title = NULL, started_at = NULL, viewers = NULL,
		       embeddable = NULL, checked_at = NULL, failed_at = NULL, problem = NULL
		 WHERE id = 1`); err != nil {
		return fmt.Errorf("forgetting the old channel: %w", err)
	}
	return nil
}

// look asks for the newest uploads and the announced streams, and stores the one
// that is live.
func (s *Service) look(ctx context.Context, reader *youtube.Reader, row known, now time.Time) (*youtube.Video, error) {
	ids, err := reader.Newest(ctx, *row.uploads, newestUploads)
	// A channel without any upload has no list yet.
	if err != nil && youtube.OutcomeOf(err) != youtube.NotFound {
		return nil, err
	}
	if row.shown != "" {
		ids = append(ids, row.shown)
	}
	ids = unique(append(ids, row.waiting...))
	ids = ids[:min(len(ids), videosPerCall)]
	videos := map[string]youtube.Video{}
	if len(ids) > 0 {
		if videos, err = reader.Videos(ctx, ids); err != nil {
			return nil, err
		}
	}

	stream, waiting := choose(videos, row.shown, now)
	var id, title *string
	var startedAt *time.Time
	var viewers *int
	var embeddable *bool
	if stream != nil {
		id, title, startedAt, viewers, embeddable = &stream.ID, &stream.Title, &stream.ActualStart, stream.Viewers, &stream.Embeddable
	}
	// An older look that ends later changes nothing.
	if _, err := s.db.Exec(ctx, `
		UPDATE youtube_live SET video_id = $1, title = $2, started_at = $3, viewers = $4, embeddable = $5, waiting_video_ids = $6,
		       checked_at = $7, failed_at = NULL, problem = NULL
		 WHERE id = 1 AND channel_id = $8 AND (checked_at IS NULL OR checked_at <= $7)`,
		id, title, startedAt, viewers, embeddable, waiting, now, *row.channelID); err != nil {
		return nil, fmt.Errorf("storing the live check: %w", err)
	}
	return stream, nil
}

func unique(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	return slices.DeleteFunc(ids, func(id string) bool {
		again := seen[id]
		seen[id] = true
		return again
	})
}

// choose finds the stream that is on: the one that is shown already as long as
// it runs, else the one that began last (FR-022). The announced ones are
// returned with the nearest start first.
func choose(videos map[string]youtube.Video, shown string, now time.Time) (*youtube.Video, []string) {
	var stream *youtube.Video
	var announced []youtube.Video
	for _, video := range videos {
		if video.Broadcast == youtube.BroadcastUpcoming {
			announced = append(announced, video)
		}
		if !isLive(video) || (stream != nil && stream.ID == shown) {
			continue
		}
		if stream == nil || video.ID == shown || video.ActualStart.After(stream.ActualStart) ||
			(video.ActualStart.Equal(stream.ActualStart) && video.ID < stream.ID) {
			stream = &video
		}
	}
	slices.SortFunc(announced, func(a, b youtube.Video) int {
		if order := a.ScheduledStart.Sub(now).Abs() - b.ScheduledStart.Sub(now).Abs(); order != 0 {
			return int(order / order.Abs())
		}
		return strings.Compare(a.ID, b.ID)
	})
	waiting := make([]string, 0, maxWaiting)
	for _, video := range announced[:min(len(announced), maxWaiting)] {
		waiting = append(waiting, video.ID)
	}
	return stream, waiting
}

// isLive is true for a public stream that has begun and not ended. YouTube also
// says "live" of a premiere, but that one has the length of its recording, and
// a running stream has none (Q14).
func isLive(video youtube.Video) bool {
	return video.Broadcast == youtube.BroadcastLive && video.Privacy == youtube.PrivacyPublic &&
		!video.ActualStart.IsZero() && video.ActualEnd.IsZero() && video.DurationSec == 0
}

// failed writes since when YouTube has given no answer. What was seen last
// stays, and is not believed after five minutes.
func (s *Service) failed(ctx context.Context, check *Check, now time.Time, err error) error {
	outcome := youtube.OutcomeOf(err)
	if outcome == "" || ctx.Err() != nil {
		return err
	}
	if outcome == youtube.Quota {
		newDay, dayErr := youtube.NextDay(now)
		if dayErr != nil {
			return dayErr
		}
		check.Next = now.Add(quotaRetry)
		if newDay.Before(check.Next) {
			check.Next = newDay
		}
	}
	if _, writeErr := s.db.Exec(ctx, `
		UPDATE youtube_live SET failed_at = COALESCE(failed_at, $1), problem = $2, check_next_at = $3 WHERE id = 1`,
		now, string(outcome), check.Next); writeErr != nil {
		return fmt.Errorf("storing the failed live check: %w", writeErr)
	}
	return err
}
