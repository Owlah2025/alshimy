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
	syncTurn = 30 * time.Second
	// refusedKeyLogEvery keeps a key that YouTube refuses from filling the log:
	// nothing changes until somebody puts in another one.
	refusedKeyLogEvery = time.Hour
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

	mu           sync.Mutex
	refusedKeyAt time.Time
}

func newYouTubeFailures(logger *logging.Logger) *youTubeFailures {
	return &youTubeFailures{logger: logger, now: time.Now}
}

func (f *youTubeFailures) report(operation string, err error) {
	var failure *youtube.Error
	if !errors.As(err, &failure) {
		f.logger.WorkerFailed(logging.WorkerFailureEvent{Operation: operation, ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: -1})
		return
	}
	if failure.Outcome == youtube.KeyRefused && !f.firstInAWhile() {
		return
	}
	f.logger.YouTubeFailed(logging.YouTubeFailureEvent{
		Operation: operation, Call: failure.Call, Outcome: string(failure.Outcome), HTTPStatus: failure.Status,
		NeedsSomeone: failure.Outcome == youtube.KeyRefused || failure.Outcome == youtube.Refused,
	})
}

func (f *youTubeFailures) firstInAWhile() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	if !f.refusedKeyAt.IsZero() && now.Sub(f.refusedKeyAt) < refusedKeyLogEvery {
		return false
	}
	f.refusedKeyAt = now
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
