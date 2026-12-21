package content

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hibiken/asynq"
)

type recordedEnqueue struct {
	ids []string
	err error
}

func (r *recordedEnqueue) EnqueueContext(_ context.Context, task *asynq.Task, options ...asynq.Option) (*asynq.TaskInfo, error) {
	for _, option := range options {
		if option.Type() == asynq.TaskIDOpt {
			r.ids = append(r.ids, task.Type()+"|"+option.Value().(string))
		}
	}
	return nil, r.err
}

func TestPurgeIsQueuedOncePerDay(t *testing.T) {
	now := time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC)
	client := &recordedEnqueue{}
	for _, at := range []time.Time{now, now.Add(30 * time.Minute), now.Add(2 * time.Hour)} {
		if err := SchedulePurge(context.Background(), client, at); err != nil {
			t.Fatal(err)
		}
	}
	if client.ids[0] != "content:purge|content:purge:2026-12-21" || client.ids[1] != client.ids[0] || client.ids[2] == client.ids[0] {
		t.Fatalf("task ids = %v", client.ids)
	}
	client.err = asynq.ErrTaskIDConflict
	if err := SchedulePurge(context.Background(), client, now); err != nil {
		t.Fatalf("a purge already queued today is not a failure: %v", err)
	}
	client.err = errors.New("redis is down")
	if err := SchedulePurge(context.Background(), client, now); err == nil {
		t.Fatal("a queue failure was hidden")
	}
}
