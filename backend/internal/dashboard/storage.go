package dashboard

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Buckets are the two storages of the site. The backups have one of their own, which
// no program here can open.
type Buckets interface {
	Sizes(ctx context.Context) (public, private int64, err error)
}

const storageCountedEvery = 24 * time.Hour

// MeasureStorage writes down how much both storages hold, once a day (research R13).
// While it does not work the old numbers stay, and the board says how old they are.
func MeasureStorage(ctx context.Context, db *pgxpool.Pool, buckets Buckets) error {
	var fresh bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM service_checks WHERE name = 'storage' AND checked_at > now() - make_interval(secs => $1))`,
		storageCountedEvery.Seconds()).Scan(&fresh); err != nil {
		return fmt.Errorf("looking for the size of the storage: %w", err)
	}
	if fresh {
		return nil
	}
	public, private, err := buckets.Sizes(ctx)
	if err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO service_checks (name, ok, detail) VALUES ('storage', true, jsonb_build_object('public_bytes', $1::bigint, 'private_bytes', $2::bigint))
		ON CONFLICT (name) DO UPDATE SET ok = true, detail = excluded.detail, checked_at = now()`, public, private); err != nil {
		return fmt.Errorf("writing down the size of the storage: %w", err)
	}
	return nil
}
