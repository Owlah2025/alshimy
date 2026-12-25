//go:build integration

package questions

import (
	"testing"
	"time"
)

// A day's counts are for that day and for the one that has just ended somewhere
// else (research R10). The day is Cairo's, not the server's.
func TestThePurgeTakesTheCountsOfEarlierDays(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct {
		now, left string
	}{
		{"2026-12-25T21:59:00Z", "2026-12-24 2026-12-25"},
		{"2026-12-25T22:01:00Z", "2026-12-25"},
		// Cairo is three hours ahead in summer.
		{"2027-07-01T20:59:00Z", "2027-06-30"},
		{"2027-07-01T21:01:00Z", ""},
	} {
		f.exec(`DELETE FROM question_counters`)
		f.exec(`INSERT INTO question_counters (day, kind, key, used)
			SELECT day, kind, sha256((day || kind)::bytea), 1 FROM unnest('{2026-12-01,2026-12-23,2026-12-24,2026-12-25,2027-06-29,2027-06-30}'::date[]) day,
			       unnest('{email,network}'::text[]) kind WHERE day <= $1::timestamptz AND day > $1::timestamptz - interval '40 days'`, tc.now)
		now, err := time.Parse(time.RFC3339, tc.now)
		if err != nil {
			t.Fatal(err)
		}
		if err := Purge(f.ctx, f.pool, now); err != nil {
			t.Fatal(err)
		}
		var left string
		if err := f.pool.QueryRow(f.ctx, `SELECT COALESCE(string_agg(DISTINCT day::text, ' ' ORDER BY day::text), '') FROM question_counters`).Scan(&left); err != nil {
			t.Fatal(err)
		}
		if left != tc.left {
			t.Errorf("at %s the counts of %q are left, want %q", tc.now, left, tc.left)
		}
	}
}
