//go:build integration

package media

import (
	"strings"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	"github.com/Owlah2025/alshimy/backend/internal/queue"
)

const testRedisAddr = "localhost:6379"

// clearPendingMediaEvents takes the events of the fixture's own upload out of
// the way, so that only the events of a test are pending.
func clearPendingMediaEvents(t *testing.T, f *mediaFixture) {
	t.Helper()
	if _, err := f.pool.Exec(f.ctx, `
		INSERT INTO media_outbox_dispatches (event_id)
		SELECT id FROM outbox_events WHERE source_module = 'MEDIA_AND_ASSETS'
		ON CONFLICT (event_id) DO NOTHING
	`); err != nil {
		t.Fatalf("retiring the fixture's events: %v", err)
	}
}

// Films have a queue of their own, and everything else keeps the one it had.
func TestOnlyFilmsGoToTheQueueOfFilms(t *testing.T) {
	f, _, _, assetVersionID := validatedVideoReadyForProcessing(t)
	clearPendingMediaEvents(t, f)
	client := asynq.NewClient(asynq.RedisClientOpt{Addr: testRedisAddr})
	t.Cleanup(func() { _ = client.Close() })
	inspector := asynq.NewInspector(asynq.RedisClientOpt{Addr: testRedisAddr})
	t.Cleanup(func() { _ = inspector.Close() })
	wanted := map[string]string{
		"media.transcode_requested": queue.VideoQueueName,
		"media.publish_requested":   queue.DefaultQueueName,
		"media.scan_requested":      queue.DefaultQueueName,
	}
	ids := map[string]string{}
	for event, name := range wanted {
		var id string
		if err := f.pool.QueryRow(f.ctx, `
			INSERT INTO outbox_events (event_type, schema_version, source_module, aggregate_type,
			                           aggregate_id, aggregate_revision, safe_payload, correlation_id)
			VALUES ($2, 1, 'MEDIA_AND_ASSETS', 'MEDIA_ASSET_VERSION', $1::uuid, 1,
			        jsonb_build_object('asset_version_id', $1::text), 'queues')
			RETURNING id::text
		`, assetVersionID, event).Scan(&id); err != nil {
			t.Fatalf("seeding %s: %v", event, err)
		}
		ids[event] = id
		t.Cleanup(func() { _ = inspector.DeleteTask(name, id) })
	}
	dispatcher, err := NewDispatcher(f.pool, client, 30*time.Second)
	if err != nil {
		t.Fatalf("constructing dispatcher: %v", err)
	}
	if dispatched, err := dispatcher.DispatchPending(f.ctx, 10); err != nil || dispatched != len(wanted) {
		t.Fatalf("dispatched %d events: %v", dispatched, err)
	}
	for event, name := range wanted {
		if info, err := inspector.GetTaskInfo(name, ids[event]); err != nil || info.Queue != name {
			t.Errorf("%s is not in the queue %q: %v", event, name, err)
		}
	}
}

// An event of a type that this build does not know must not be passed over
// without a word: somebody has to see it. dispatchEvent answers "unsupported
// media outbox event", DispatchPending returns the error, and the batch stops.
// The query is ordered by occurred_at and takes only rows without a dispatch
// receipt, so the event is the first row of every later batch too, until an
// operator retires it.
func TestUnsupportedMediaOutboxEventBlocksAllLaterDispatch(t *testing.T) {
	f, _, _, assetVersionID := validatedVideoReadyForProcessing(t)
	clearPendingMediaEvents(t, f)

	var unsupportedID string
	if err := f.pool.QueryRow(f.ctx, `
		INSERT INTO outbox_events (event_type, schema_version, source_module, aggregate_type,
		                           aggregate_id, aggregate_revision, safe_payload, correlation_id, occurred_at)
		VALUES ('media.unsupported_by_this_build', 1, 'MEDIA_AND_ASSETS', 'MEDIA_ASSET_VERSION',
		        $1::uuid, 1, jsonb_build_object('asset_version_id', $1), 'head-of-line-fixture', now() - interval '1 hour')
		RETURNING id::text
	`, assetVersionID).Scan(&unsupportedID); err != nil {
		t.Fatalf("seeding the unsupported media outbox event: %v", err)
	}
	var laterID string
	if err := f.pool.QueryRow(f.ctx, `
		INSERT INTO outbox_events (event_type, schema_version, source_module, aggregate_type,
		                           aggregate_id, aggregate_revision, safe_payload, correlation_id)
		VALUES ('media.transcode_requested', 1, 'MEDIA_AND_ASSETS', 'MEDIA_ASSET_VERSION',
		        $1::uuid, 1, jsonb_build_object('asset_version_id', $1, 'operation_id', 'later-op'), 'head-of-line-fixture')
		RETURNING id::text
	`, assetVersionID).Scan(&laterID); err != nil {
		t.Fatalf("seeding the later ordinary media event: %v", err)
	}

	client := asynq.NewClient(asynq.RedisClientOpt{Addr: testRedisAddr})
	t.Cleanup(func() { _ = client.Close() })
	inspector := asynq.NewInspector(asynq.RedisClientOpt{Addr: testRedisAddr})
	t.Cleanup(func() { _ = inspector.Close() })
	t.Cleanup(func() { _ = inspector.DeleteTask(queue.VideoQueueName, laterID) })
	dispatcher, err := NewDispatcher(f.pool, client, 30*time.Second)
	if err != nil {
		t.Fatalf("constructing dispatcher: %v", err)
	}

	// Every batch stops at the same row: this is head-of-line blocking, not a
	// single skipped event.
	for attempt := 1; attempt <= 3; attempt++ {
		dispatched, err := dispatcher.DispatchPending(f.ctx, 10)
		if err == nil || !strings.Contains(err.Error(), "unsupported media outbox event") {
			t.Fatalf("batch %d error = %v, want the unsupported-event abort", attempt, err)
		}
		if dispatched != 0 {
			t.Fatalf("batch %d dispatched %d events past the unsupported one", attempt, dispatched)
		}
		var receipts int
		if err := f.pool.QueryRow(f.ctx,
			"SELECT count(*) FROM media_outbox_dispatches WHERE event_id IN ($1::uuid, $2::uuid)",
			unsupportedID, laterID).Scan(&receipts); err != nil {
			t.Fatalf("counting dispatch receipts: %v", err)
		}
		if receipts != 0 {
			t.Fatalf("batch %d recorded %d dispatch receipts; the later media event must stay undispatched", attempt, receipts)
		}
	}

	// outbox_events is append-only: the blocking row cannot be deleted or edited.
	if _, err := f.pool.Exec(f.ctx, "DELETE FROM outbox_events WHERE id=$1::uuid", unsupportedID); err == nil {
		t.Fatal("the append-only outbox accepted a delete of the blocking event")
	}
	// The only way past it is an explicit operator decision to record a dispatch
	// receipt, retiring the event without destroying the evidence that it existed.
	// Only then does the later ordinary media event dispatch.
	if _, err := f.pool.Exec(f.ctx,
		"INSERT INTO media_outbox_dispatches (event_id) VALUES ($1::uuid)", unsupportedID); err != nil {
		t.Fatalf("retiring the blocking event by dispatch receipt: %v", err)
	}
	if dispatched, err := dispatcher.DispatchPending(f.ctx, 10); err != nil || dispatched == 0 {
		t.Fatalf("dispatch after clearing count=%d err=%v; want the later media event dispatched", dispatched, err)
	}
	if _, err := inspector.GetTaskInfo(queue.VideoQueueName, laterID); err != nil {
		t.Fatalf("the later media event did not reach the queue: %v", err)
	}
}
