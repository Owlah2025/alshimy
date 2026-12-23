// Package live knows whether the sheikh is live now (spec 004, US3, US4): it
// looks at his YouTube channel, keeps the stream that an admin starts by hand,
// and says which of the two the site shows (BR-L1).
package live

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

const (
	defaultCheckInterval = 90 * time.Second
	// freshFor is how long a found stream is believed without a new look
	// (FR-027). Each program can stop alone, so it is compared by the reader.
	freshFor = 5 * time.Minute
)

type Service struct {
	db         *pgxpool.Pool
	youtube    *youtube.Client
	budget     *youtube.Budget
	settings   *settings.Service
	checkEvery time.Duration
	now        func() time.Time
}

type Options struct {
	DB *pgxpool.Pool
	// YouTube may be nil: the site is then not connected.
	YouTube *youtube.Client
	// CheckInterval is LIVE_CHECK_INTERVAL.
	CheckInterval time.Duration
}

func NewService(options Options) (*Service, error) {
	if options.DB == nil {
		return nil, errors.New("live service requires a database")
	}
	budget, err := youtube.NewBudget(options.DB)
	if err != nil {
		return nil, err
	}
	site, err := settings.NewService(options.DB)
	if err != nil {
		return nil, err
	}
	service := &Service{
		db: options.DB, youtube: options.YouTube, budget: budget, settings: site, checkEvery: options.CheckInterval, now: time.Now,
	}
	if service.youtube == nil {
		service.youtube = youtube.Unconnected()
	}
	if service.checkEvery <= 0 {
		service.checkEvery = defaultCheckInterval
	}
	return service, nil
}

// Platforms and the two ways a stream is shown.
const (
	YouTube  = "youtube"
	Facebook = "facebook"
	Telegram = "telegram"
	Other    = "other"

	Player = "player"
	Card   = "card"
)

// Stream is the live stream as any visitor sees it. It does not say who started
// it, nor whether it was found or put there by hand.
type Stream struct {
	// ID is another one for another stream, and stays while only numbers change.
	ID        string    `json:"id"`
	Platform  string    `json:"platform"`
	ShowAs    string    `json:"show_as"`
	YouTubeID *string   `json:"youtube_id"`
	EmbedURL  *string   `json:"embed_url"`
	URL       string    `json:"url"`
	Title     *string   `json:"title"`
	StartedAt time.Time `json:"started_at"`
	Viewers   *int      `json:"viewers"`
}

func streamID(platform, address string) string {
	sum := sha256.Sum256([]byte(platform + "\n" + address))
	return hex.EncodeToString(sum[:8])
}

// Current is the stream the site shows now, or nil: the manual one, then the one
// found on YouTube (BR-L1). It asks only the database.
func (s *Service) Current(ctx context.Context) (*Stream, error) {
	now := s.now()
	var (
		platform, address, manualVideo, showAs, manualTitle *string
		manualStart                                         *time.Time
		foundVideo, foundTitle                              *string
		foundStart                                          *time.Time
		viewers                                             *int
		embeddable                                          *bool
	)
	// The channel has to be the one of the settings still.
	err := s.db.QueryRow(ctx, `
		SELECT o.platform, o.url, o.youtube_video_id, o.show_as, o.title, o.started_at,
		       l.video_id, l.title, l.started_at, l.viewers, l.embeddable
		  FROM site_settings g
		  LEFT JOIN live_overrides o ON o.stopped_at IS NULL AND o.ends_at > $1
		  LEFT JOIN youtube_live l ON l.channel_link = g.youtube_url AND l.video_id IS NOT NULL AND l.checked_at >= $2
		 WHERE g.id = 1`, now, now.Add(-freshFor)).Scan(
		&platform, &address, &manualVideo, &showAs, &manualTitle, &manualStart,
		&foundVideo, &foundTitle, &foundStart, &viewers, &embeddable)
	if err != nil {
		return nil, fmt.Errorf("reading the live stream: %w", err)
	}

	var found *Stream
	if foundVideo != nil {
		found = &Stream{
			ID: streamID(YouTube, *foundVideo), Platform: YouTube, ShowAs: Card, YouTubeID: foundVideo,
			URL: content.YouTubeURL(*foundVideo), Title: foundTitle, StartedAt: *foundStart, Viewers: viewers,
		}
		if embeddable != nil && *embeddable {
			found.ShowAs = Player
		}
	}
	if platform == nil {
		return found, nil
	}
	if manualVideo != nil && foundVideo != nil && *manualVideo == *foundVideo {
		// The same stream twice: what YouTube says of it is better than what an
		// admin typed in a hurry, except for a title that they did type.
		if manualTitle != nil {
			found.Title = manualTitle
		}
		return found, nil
	}
	manual := &Stream{
		ID: streamID(*platform, *address), Platform: *platform, ShowAs: *showAs, YouTubeID: manualVideo,
		URL: *address, Title: manualTitle, StartedAt: *manualStart,
	}
	if manualVideo != nil {
		manual.ID = streamID(YouTube, *manualVideo)
	}
	if *showAs == Player {
		manual.EmbedURL = embedURL(*platform, *address)
	}
	return manual, nil
}
