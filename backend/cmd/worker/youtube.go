package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

const (
	syncTurn   = 30 * time.Second
	videosTurn = time.Minute
	// sameLogEvery keeps a refused key and a day without units from filling the
	// log: the next tries come to the same.
	sameLogEvery = time.Hour
)

// buildYouTubeContent is the content service of the loops that ask YouTube.
func buildYouTubeContent(pool *pgxpool.Pool, settings config.YouTubeSettings) (*content.Service, error) {
	budget, err := youtube.NewBudget(pool)
	if err != nil {
		return nil, err
	}
	client, err := youtube.New(youtube.Options{APIKey: settings.APIKey(), BaseURL: settings.APIBaseURL(), Meter: budget})
	if err != nil {
		return nil, err
	}
	return content.NewService(content.Options{DB: pool, YouTube: client, SyncInterval: settings.SyncInterval()})
}

// youTubeFailures writes the failures of all loops that ask YouTube.
type youTubeFailures struct {
	logger *logging.Logger
	now    func() time.Time

	mu     sync.Mutex
	logged map[youtube.Outcome]time.Time
}

func newYouTubeFailures(logger *logging.Logger) *youTubeFailures {
	return &youTubeFailures{logger: logger, now: time.Now, logged: map[youtube.Outcome]time.Time{}}
}

func (f *youTubeFailures) report(operation string, err error) {
	var failure *youtube.Error
	if !errors.As(err, &failure) {
		f.logger.WorkerFailed(logging.WorkerFailureEvent{Operation: operation, ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: -1})
		return
	}
	if !f.isNews(failure.Outcome) {
		return
	}
	f.logger.YouTubeFailed(logging.YouTubeFailureEvent{
		Operation: operation, Call: failure.Call, Outcome: string(failure.Outcome), HTTPStatus: failure.Status,
		NeedsSomeone: failure.Outcome == youtube.KeyRefused || failure.Outcome == youtube.Refused,
	})
}

func (f *youTubeFailures) isNews(outcome youtube.Outcome) bool {
	if outcome != youtube.KeyRefused && outcome != youtube.Quota {
		return true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	if last, known := f.logged[outcome]; known && now.Sub(last) < sameLogEvery {
		return false
	}
	f.logged[outcome] = now
	return true
}

// runYouTubeSync takes one series at each turn whose playlist is due (spec 004,
// research R5).
func runYouTubeSync(ctx context.Context, service *content.Service, failures *youTubeFailures) {
	runYouTubeLoop(ctx, syncTurn, "youtube_sync", failures, func(ctx context.Context) error {
		_, err := service.SyncDue(ctx)
		return err
	})
}

// runYouTubeVideos looks at 50 videos at each turn that nobody has looked at for
// a day (research R7).
func runYouTubeVideos(ctx context.Context, service *content.Service, failures *youTubeFailures) {
	runYouTubeLoop(ctx, videosTurn, "youtube_videos", failures, func(ctx context.Context) error {
		_, err := service.CheckVideos(ctx)
		return err
	})
}

func runYouTubeLoop(ctx context.Context, every time.Duration, operation string, failures *youTubeFailures, turn func(context.Context) error) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		// What fails because the worker stops is no failure.
		if err := turn(ctx); err != nil && ctx.Err() == nil {
			failures.report(operation, err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
