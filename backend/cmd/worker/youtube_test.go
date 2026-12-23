package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

func TestTheSameTroubleIsLoggedOnceAnHour(t *testing.T) {
	var log bytes.Buffer
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	failures := newYouTubeFailures(logging.New(&log, "alshimy-worker", "test", slog.LevelInfo))
	failures.now = func() time.Time { return clock }
	refused := fmt.Errorf("syncing: %w", &youtube.Error{Call: "playlists", Outcome: youtube.KeyRefused, Status: 400})

	for range 119 {
		failures.report("youtube_sync", refused)
		clock = clock.Add(30 * time.Second)
	}
	if n := strings.Count(log.String(), "\n"); n != 1 {
		t.Errorf("%d lines in 59 minutes, want 1", n)
	}
	clock = clock.Add(30 * time.Second)
	failures.report("youtube_live", refused)
	// Other failures are always written.
	failures.report("youtube_sync", &youtube.Error{Call: "videos", Outcome: youtube.Unavailable, Status: 500})
	failures.report("youtube_sync", errors.New("a private detail"))
	for range 3 {
		failures.report("youtube_videos", &youtube.Error{Call: "videos", Outcome: youtube.Quota})
	}
	lines := strings.Split(strings.TrimSpace(log.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("%d lines, want 5:\n%s", len(lines), &log)
	}
	for index, wants := range [][]string{
		{`"level":"ERROR"`, `"operation":"youtube_sync"`, `"call":"playlists"`, `"outcome":"key_refused"`, `"http_status":400`},
		{`"level":"ERROR"`, `"operation":"youtube_live"`},
		{`"level":"WARN"`, `"call":"videos"`, `"outcome":"unavailable"`, `"http_status":500`},
		{`"level":"ERROR"`, `"msg":"worker_failure"`},
		{`"level":"WARN"`, `"outcome":"quota"`},
	} {
		for _, want := range wants {
			if !strings.Contains(lines[index], want) {
				t.Errorf("line %d has no %s: %s", index+1, want, lines[index])
			}
		}
	}
	if strings.Contains(log.String(), "private detail") {
		t.Error("the log has the text of an error")
	}
}

func TestALoopThatIsStoppedReportsNothing(t *testing.T) {
	var log bytes.Buffer
	ctx, stop := context.WithCancel(context.Background())
	turns := 0
	runYouTubeLoop(ctx, time.Millisecond, "youtube_sync", newYouTubeFailures(logging.New(&log, "alshimy-worker", "test", slog.LevelInfo)),
		func(ctx context.Context) error {
			if turns++; turns < 3 {
				return nil
			}
			stop()
			return ctx.Err()
		})
	if turns != 3 || log.Len() != 0 {
		t.Errorf("%d turns, log: %s", turns, &log)
	}
}
