package content

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hibiken/asynq"

	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/queue"
)

type taskEnqueuer interface {
	EnqueueContext(ctx context.Context, task *asynq.Task, options ...asynq.Option) (*asynq.TaskInfo, error)
}

// SchedulePurge queues the purge of the given day. The task is named after the
// day and kept for two, so however often and from however many workers it is
// asked for, one purge runs per day.
func SchedulePurge(ctx context.Context, client taskEnqueuer, now time.Time) error {
	_, err := client.EnqueueContext(ctx, asynq.NewTask(queue.TypeContentPurge, nil),
		asynq.TaskID(queue.TypeContentPurge+":"+now.UTC().Format(time.DateOnly)),
		asynq.Queue(queue.DefaultQueueName), asynq.Retention(48*time.Hour),
		asynq.MaxRetry(5), asynq.Timeout(30*time.Minute))
	if err != nil && !errors.Is(err, asynq.ErrTaskIDConflict) {
		return fmt.Errorf("queueing the content purge: %w", err)
	}
	return nil
}

// RegisterPurge handles the queued purge.
func (s *Service) RegisterPurge(mux *asynq.ServeMux, store media.RetiredFileStore) {
	mux.HandleFunc(queue.TypeContentPurge, func(ctx context.Context, _ *asynq.Task) error {
		_, err := s.Purge(ctx, store)
		return err
	})
}
