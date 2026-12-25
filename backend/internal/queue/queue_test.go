package queue

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/hibiken/asynq"
)

// Films have a server of their own with one place (spec 005, research R4), and
// a job that came before its turn is no failure of anything.
func TestTheServerOfFilms(t *testing.T) {
	var written []error
	config := videoConfig(ServerOptions{ErrorHandler: asynq.ErrorHandlerFunc(func(_ context.Context, _ *asynq.Task, err error) {
		written = append(written, err)
	})}, 1)
	if config.Concurrency != 1 || len(config.Queues) != 1 || config.Queues[VideoQueueName] != 1 {
		t.Fatalf("the server has %d places in %v", config.Concurrency, config.Queues)
	}
	task := asynq.NewTask(TypeMediaTranscode, nil)
	early, broken := fmt.Errorf("the disk: %w", ErrNotYet), errors.New("ffmpeg ended")
	if config.IsFailure(early) || !config.IsFailure(broken) {
		t.Error("a job that came too early counts as a failure, or a real one does not")
	}
	if got := config.RetryDelayFunc(0, early, task); got != NotYetDelay {
		t.Errorf("a job that came too early is back after %s", got)
	}
	if got := config.RetryDelayFunc(2, broken, task); got == NotYetDelay || got <= 0 {
		t.Errorf("a failure is back after %s, want asynq's own wait", got)
	}
	config.ErrorHandler.HandleError(context.Background(), task, early)
	config.ErrorHandler.HandleError(context.Background(), task, broken)
	if len(written) != 1 || !errors.Is(written[0], broken) {
		t.Errorf("written into the log: %v, want only the failure", written)
	}
	videoConfig(ServerOptions{}, 1).ErrorHandler.HandleError(context.Background(), task, broken)
}
