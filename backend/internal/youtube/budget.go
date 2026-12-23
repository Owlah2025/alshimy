package youtube

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DailyUnits is what YouTube gives a project in one day.
const DailyUnits = 10000

// Where each use stops by itself (BR-Y8, research R10). The live check never
// does: it is what the budget is kept for.
var limits = map[Use]int{UseSync: 5000, UseAdmin: 8000, UseLive: math.MaxInt32}

const usageKept = 60 * 24 * time.Hour

// Budget counts units in the database, so the API and the worker count
// together.
type Budget struct {
	db      *pgxpool.Pool
	now     func() time.Time
	pacific *time.Location
}

func NewBudget(db *pgxpool.Pool) (*Budget, error) {
	if db == nil {
		return nil, errors.New("youtube: the budget requires a database")
	}
	pacific, err := californiaTime()
	if err != nil {
		return nil, err
	}
	return &Budget{db: db, now: time.Now, pacific: pacific}, nil
}

// californiaTime is where YouTube's day begins at midnight.
var californiaTime = sync.OnceValues(func() (*time.Location, error) {
	pacific, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		return nil, fmt.Errorf("youtube: loading the time zone of the budget: %w", err)
	}
	return pacific, nil
})

func (b *Budget) day() string { return b.now().In(b.pacific).Format(time.DateOnly) }

// Spend counts one unit, before the call it is for.
func (b *Budget) Spend(ctx context.Context, use Use) error {
	limit, known := limits[use]
	if !known {
		return fmt.Errorf("youtube: unknown use %q", use)
	}
	var units int
	err := b.db.QueryRow(ctx, `
		INSERT INTO youtube_usage AS u (day, units) VALUES ($1::date, 1)
		ON CONFLICT (day) DO UPDATE SET units = u.units + 1 WHERE u.units < $2
		RETURNING units
	`, b.day(), limit).Scan(&units)
	if errors.Is(err, pgx.ErrNoRows) {
		return &Error{Call: "budget", Outcome: Quota}
	}
	if err != nil {
		return fmt.Errorf("youtube: counting a unit: %w", err)
	}
	return nil
}

// Exhausted marks the day as used up, because YouTube said so. The syncs and
// the admins' questions stop until the next day.
func (b *Budget) Exhausted(ctx context.Context) error {
	_, err := b.db.Exec(ctx, `
		INSERT INTO youtube_usage AS u (day, units) VALUES ($1::date, $2)
		ON CONFLICT (day) DO UPDATE SET units = GREATEST(u.units, $2)
	`, b.day(), DailyUnits)
	if err != nil {
		return fmt.Errorf("youtube: marking the day as used up: %w", err)
	}
	return nil
}

// Usage is what was used today, and when the next day begins.
func (b *Budget) Usage(ctx context.Context) (units int, resetsAt time.Time, err error) {
	err = b.db.QueryRow(ctx, `SELECT COALESCE((SELECT units FROM youtube_usage WHERE day = $1::date), 0)`, b.day()).Scan(&units)
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("youtube: reading the budget: %w", err)
	}
	return units, b.ResetsAt(), nil
}

func (b *Budget) ResetsAt() time.Time { return nextDay(b.now(), b.pacific) }

// NextDay is when the day's units are given again.
func NextDay(now time.Time) (time.Time, error) {
	pacific, err := californiaTime()
	if err != nil {
		return time.Time{}, err
	}
	return nextDay(now, pacific), nil
}

// nextDay is the next midnight in California, also on the two days a year that
// have 23 or 25 hours there.
func nextDay(now time.Time, pacific *time.Location) time.Time {
	year, month, day := now.In(pacific).Date()
	return time.Date(year, month, day+1, 0, 0, 0, 0, pacific).UTC()
}

// Forget deletes the numbers of days long past.
func (b *Budget) Forget(ctx context.Context) error {
	oldest := b.now().Add(-usageKept).In(b.pacific).Format(time.DateOnly)
	if _, err := b.db.Exec(ctx, `DELETE FROM youtube_usage WHERE day < $1::date`, oldest); err != nil {
		return fmt.Errorf("youtube: deleting old usage: %w", err)
	}
	return nil
}
