//go:build integration

package youtube

import (
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	adminDSN = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	dbName   = "alshimy_youtube_test"
	testDSN  = "postgres://alshimy:alshimy@localhost:5432/" + dbName + "?sslmode=disable"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	admin, err := pgxpool.New(t.Context(), adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	for _, statement := range []string{
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '" + dbName + "'",
		"DROP DATABASE IF EXISTS " + dbName, "CREATE DATABASE " + dbName,
	} {
		if _, err := admin.Exec(t.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	_, file, _, _ := runtime.Caller(0)
	m, err := migrate.New("file://"+filepath.ToSlash(filepath.Join(filepath.Dir(file), "../db/migrations")), testDSN)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Up(); err != nil {
		t.Fatal(err)
	}
	_, _ = m.Close()
	pool, err := pgxpool.New(t.Context(), testDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func budgetAt(t *testing.T, pool *pgxpool.Pool, now *time.Time) *Budget {
	t.Helper()
	budget, err := NewBudget(pool)
	if err != nil {
		t.Fatal(err)
	}
	budget.now = func() time.Time { return *now }
	return budget
}

func TestBudget(t *testing.T) {
	pool := testPool(t)
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	budget := budgetAt(t, pool, &now)

	units := func() int {
		t.Helper()
		units, _, err := budget.Usage(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return units
	}
	setUnits := func(units int) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), `INSERT INTO youtube_usage (day, units) VALUES ($1::date, $2)
			ON CONFLICT (day) DO UPDATE SET units = $2`, budget.day(), units); err != nil {
			t.Fatal(err)
		}
	}
	spend := func(use Use, want Outcome) {
		t.Helper()
		if err := budget.Spend(t.Context(), use); OutcomeOf(err) != want || (want == "" && err != nil) {
			t.Errorf("%s at %d units = %v, want %q", use, units(), err, want)
		}
	}

	if units() != 0 {
		t.Error("a new day does not begin at 0")
	}
	spend(UseSync, "")
	if units() != 1 {
		t.Errorf("units = %d, want 1", units())
	}

	for _, test := range []struct {
		units             int
		sync, admin, live Outcome
	}{
		{4999, "", "", ""},
		{5000, Quota, "", ""},
		{7999, Quota, "", ""},
		{8000, Quota, Quota, ""},
		{20000, Quota, Quota, ""},
	} {
		for use, want := range map[Use]Outcome{UseSync: test.sync, UseAdmin: test.admin, UseLive: test.live} {
			setUnits(test.units)
			spend(use, want)
			after := test.units
			if want == "" {
				after++
			}
			if units() != after {
				t.Errorf("%s at %d left %d units, want %d", use, test.units, units(), after)
			}
		}
	}

	setUnits(100)
	if err := budget.Exhausted(t.Context()); err != nil {
		t.Fatal(err)
	}
	spend(UseSync, Quota)
	spend(UseAdmin, Quota)
	spend(UseLive, "")
	now = now.Add(24 * time.Hour)
	spend(UseSync, "")
	if units() != 1 {
		t.Errorf("the next day has %d units, want 1", units())
	}
	if err := budget.Spend(t.Context(), "other"); err == nil {
		t.Error("an unknown use was counted")
	}

	now = now.Add(60 * 24 * time.Hour)
	if err := budget.Forget(t.Context()); err != nil {
		t.Fatal(err)
	}
	var days int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM youtube_usage`).Scan(&days); err != nil || days != 1 {
		t.Errorf("%d days are kept, want only the one that is 60 days old (%v)", days, err)
	}
}

func TestBudgetDayBeginsInCalifornia(t *testing.T) {
	budget, err := NewBudget(new(pgxpool.Pool))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ now, day, resets string }{
		{"2026-01-10T07:59:59Z", "2026-01-09", "2026-01-10T08:00:00Z"},
		{"2026-01-10T08:00:00Z", "2026-01-10", "2026-01-11T08:00:00Z"},
		{"2026-07-10T06:59:59Z", "2026-07-09", "2026-07-10T07:00:00Z"},
		// The clock goes forward on 8 March 2026: this day has 23 hours.
		{"2026-03-08T08:00:00Z", "2026-03-08", "2026-03-09T07:00:00Z"},
		{"2026-03-09T06:59:59Z", "2026-03-08", "2026-03-09T07:00:00Z"},
		// It goes back on 1 November 2026: this day has 25.
		{"2026-11-01T07:00:00Z", "2026-11-01", "2026-11-02T08:00:00Z"},
		{"2026-11-02T07:59:59Z", "2026-11-01", "2026-11-02T08:00:00Z"},
	} {
		now, err := time.Parse(time.RFC3339, test.now)
		if err != nil {
			t.Fatal(err)
		}
		budget.now = func() time.Time { return now }
		if got := budget.day(); got != test.day {
			t.Errorf("at %s the day is %s, want %s", test.now, got, test.day)
		}
		if got := budget.ResetsAt().Format(time.RFC3339); got != test.resets {
			t.Errorf("at %s the next day begins %s, want %s", test.now, got, test.resets)
		}
	}
}

func TestTwoProgramsCountTogether(t *testing.T) {
	pool := testPool(t)
	now := time.Now()
	var wait sync.WaitGroup
	for range 2 {
		budget := budgetAt(t, pool, &now)
		wait.Go(func() {
			for range 50 {
				if err := budget.Spend(t.Context(), UseSync); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wait.Wait()
	units, _, err := budgetAt(t, pool, &now).Usage(t.Context())
	if err != nil || units != 100 {
		t.Errorf("units = %d, %v; want 100", units, err)
	}
}
