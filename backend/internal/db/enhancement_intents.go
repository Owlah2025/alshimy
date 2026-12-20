package db

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PendingEnhancementIntent is one durable manual-enhancement request that the
// media dispatcher has not yet turned into a queue task.
type PendingEnhancementIntent struct {
	EventID        string
	AssetVersionID string
}

// pendingEnhancementIntentSample bounds what a refusal prints. The count it
// reports alongside is exact; the identifiers are a sample, because an operator
// needs enough to begin resolving the work, not an entire backlog in a shell.
const pendingEnhancementIntentSample = 20

// PendingEnhancementIntents reports every committed media.enhancement_requested
// outbox event with no dispatch receipt, as an exact count plus a bounded
// sample. It is read-only and mutates no processing evidence.
//
// It deliberately ignores available_at. A future-dated intent is still durable:
// it survives a downgrade and becomes dispatchable later, which is exactly the
// case a rollback gate must catch rather than defer.
func PendingEnhancementIntents(ctx context.Context, pool *pgxpool.Pool) (int, []PendingEnhancementIntent, error) {
	if pool == nil {
		return 0, nil, errors.New("database pool is required")
	}
	var total int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM outbox_events e
		LEFT JOIN media_outbox_dispatches md ON md.event_id = e.id
		WHERE e.source_module = 'MEDIA_AND_ASSETS'
		  AND e.event_type = 'media.enhancement_requested'
		  AND md.event_id IS NULL
	`).Scan(&total); err != nil {
		return 0, nil, fmt.Errorf("counting pending enhancement intents: %w", err)
	}
	if total == 0 {
		return 0, nil, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT e.id::text, e.aggregate_id::text
		FROM outbox_events e
		LEFT JOIN media_outbox_dispatches md ON md.event_id = e.id
		WHERE e.source_module = 'MEDIA_AND_ASSETS'
		  AND e.event_type = 'media.enhancement_requested'
		  AND md.event_id IS NULL
		ORDER BY e.occurred_at, e.id
		LIMIT $1
	`, pendingEnhancementIntentSample)
	if err != nil {
		return 0, nil, fmt.Errorf("listing pending enhancement intents: %w", err)
	}
	defer rows.Close()
	var pending []PendingEnhancementIntent
	for rows.Next() {
		var intent PendingEnhancementIntent
		if err := rows.Scan(&intent.EventID, &intent.AssetVersionID); err != nil {
			return 0, nil, fmt.Errorf("reading pending enhancement intents: %w", err)
		}
		pending = append(pending, intent)
	}
	if err := rows.Err(); err != nil {
		return 0, nil, fmt.Errorf("iterating pending enhancement intents: %w", err)
	}
	return total, pending, nil
}

// CheckNoPendingEnhancementIntents refuses while undispatched manual
// enhancement work remains. The enhancement drain uses it to prove the queue
// is empty before it reports success. It never deletes or reschedules intents:
// work an Administrator asked for is not discarded quietly.
func CheckNoPendingEnhancementIntents(ctx context.Context, pool *pgxpool.Pool) error {
	total, pending, err := PendingEnhancementIntents(ctx, pool)
	if err != nil {
		return err
	}
	if total == 0 {
		return nil
	}
	described := make([]string, 0, len(pending))
	for _, intent := range pending {
		described = append(described, intent.EventID+" (asset version "+intent.AssetVersionID+")")
	}
	return fmt.Errorf("%d undispatched media.enhancement_requested outbox event(s) remain (%s); resolve them first; this command will not delete them",
		total, strings.Join(described, ", "))
}
