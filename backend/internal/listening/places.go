package listening

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	mostChanges = 200
	mostPlaces  = 2000
	// mostSeconds is far beyond every recording: it only keeps nonsense out.
	mostSeconds = 1_000_000
	tenYears    = 10 * 365 * 24 * time.Hour
)

var (
	// ErrChanges: the changes are not ones that a page of ours sends.
	ErrChanges = errors.New("the changes of the listening do not fit")
	// ErrNoStudent: the account is not, or no longer, that of an active student.
	ErrNoStudent = errors.New("no active student has this account")
)

// Moved is a new place, in the sound of a lesson or in its film. Ago is how many
// seconds ago somebody was there: no clock of a device is used. Without it the
// time is not known, and the account takes the place only when it has none there.
type Moved struct {
	Sec      *int     `json:"sec"`
	Duration *int     `json:"duration"`
	Ago      *float64 `json:"ago"`
}

// Marked is a change of the mark «مسموع».
type Marked struct {
	Value *bool    `json:"value"`
	Ago   *float64 `json:"ago"`
}

// Change is what one device has to say about one lesson.
type Change struct {
	Item  string  `json:"item"`
	Sound *Moved  `json:"sound"`
	Film  *Moved  `json:"film"`
	Heard *Marked `json:"heard"`
}

// Spot is a place that the account knows.
type Spot struct {
	Sec      int `json:"sec"`
	Duration int `json:"duration"`
}

// Place is what the account knows of one lesson.
type Place struct {
	Item   string  `json:"item"`
	Series *string `json:"series"`
	Sound  *Spot   `json:"sound"`
	Film   *Spot   `json:"film"`
	// Last is "sound" or "film", whichever was used last.
	Last  string     `json:"last"`
	Heard bool       `json:"heard"`
	At    *time.Time `json:"at"`
}

func (m *Moved) fits() bool {
	within := func(number *int) bool { return number != nil && *number >= 0 && *number <= mostSeconds }
	return m == nil || within(m.Sec) && within(m.Duration)
}

func (c Change) fits() bool {
	mark := c.Heard == nil || c.Heard.Value != nil && c.Heard.Ago != nil
	return c.Sound.fits() && c.Film.fits() && mark && (c.Sound != nil || c.Film != nil || c.Heard != nil)
}

// timeOf turns "so many seconds ago" into a time of the server.
func timeOf(now time.Time, ago float64) time.Time {
	seconds := math.Min(math.Max(ago, 0), tenYears.Seconds())
	return now.Add(-time.Duration(seconds * float64(time.Second)))
}

// columns are the changes as the arrays that one statement writes.
type columns struct {
	items          []uuid.UUID
	sound, soundOf []*int
	soundAt        []*time.Time
	film, filmOf   []*int
	filmAt         []*time.Time
	heard          []*bool
	heardAt        []*time.Time
}

// columnsOf leaves out what cannot be a lesson. Taking a mark back is three
// changes of the same moment: the mark, and both places to nothing. Each of them
// wins or loses by itself, so the order in which devices are heard does not matter.
func columnsOf(changes []Change, now time.Time) (columns, error) {
	var all columns
	seen := make(map[uuid.UUID]bool, len(changes))
	for _, change := range changes {
		if !change.fits() {
			return all, ErrChanges
		}
		item, err := uuid.Parse(change.Item)
		if err != nil {
			continue
		}
		if seen[item] {
			return all, ErrChanges
		}
		seen[item] = true

		var heard *bool
		var heardAt, takenBack *time.Time
		if change.Heard != nil {
			at := timeOf(now, *change.Heard.Ago)
			heard, heardAt = change.Heard.Value, &at
			if !*heard {
				takenBack = &at
			}
		}
		place := func(moved *Moved) (sec, of *int, at *time.Time) {
			if moved != nil {
				sec, of = moved.Sec, moved.Duration
				if moved.Ago != nil {
					when := timeOf(now, *moved.Ago)
					at = &when
				}
			}
			if takenBack != nil && (at == nil || !at.After(*takenBack)) {
				return new(int), new(int), takenBack
			}
			return sec, of, at
		}
		sound, soundOf, soundAt := place(change.Sound)
		film, filmOf, filmAt := place(change.Film)
		all.items = append(all.items, item)
		all.sound, all.soundOf, all.soundAt = append(all.sound, sound), append(all.soundOf, soundOf), append(all.soundAt, soundAt)
		all.film, all.filmOf, all.filmAt = append(all.film, film), append(all.filmOf, filmOf), append(all.filmAt, filmAt)
		all.heard, all.heardAt = append(all.heard, heard), append(all.heardAt, heardAt)
	}
	return all, nil
}

// newer is the rule of FR-014 for one of the two places, with its prefix in the
// table: it is taken when none is stored, or when its time is newer. A stored one
// without a time is older than every other.
func newer(prefix string) string {
	return fmt.Sprintf(`EXCLUDED.%[1]sposition_sec IS NOT NULL
		AND (p.%[1]sposition_sec IS NULL OR EXCLUDED.%[1]sposition_at > COALESCE(p.%[1]sposition_at, '-infinity'))`, prefix)
}

func takeNewer(prefix string) string {
	set := ""
	for _, column := range []string{"position_sec", "duration_sec", "position_at"} {
		set += fmt.Sprintf("%[1]s%[2]s = CASE WHEN %[3]s THEN EXCLUDED.%[1]s%[2]s ELSE p.%[1]s%[2]s END,\n", prefix, column, newer(prefix))
	}
	return set
}

var writePlaces = `
	INSERT INTO listening_progress AS p (account_id, item_id, position_sec, duration_sec, position_at,
	       film_position_sec, film_duration_sec, film_position_at, heard, heard_at)
	SELECT $1::uuid, i.id, c.sound, c.sound_of, c.sound_at, c.film, c.film_of, c.film_at, COALESCE(c.heard, false), c.heard_at
	  FROM unnest($2::uuid[], $3::int[], $4::int[], $5::timestamptz[], $6::int[], $7::int[], $8::timestamptz[], $9::boolean[], $10::timestamptz[])
	       AS c (item, sound, sound_of, sound_at, film, film_of, film_at, heard, heard_at)
	  JOIN public_items i ON i.id = c.item
	 ORDER BY i.id
	ON CONFLICT (account_id, item_id) DO UPDATE SET ` + takeNewer("") + takeNewer("film_") + `
	       heard = CASE WHEN EXCLUDED.heard_at > COALESCE(p.heard_at, '-infinity') THEN EXCLUDED.heard ELSE p.heard END,
	       heard_at = CASE WHEN EXCLUDED.heard_at > COALESCE(p.heard_at, '-infinity') THEN EXCLUDED.heard_at ELSE p.heard_at END`

// Write adds what a device says to what the account knows (FR-013, FR-014). A
// lesson that is not public, or does not exist, is left out without a word. The
// lessons are locked in one order, so two devices at once cannot block each other.
func (s *Store) Write(ctx context.Context, accountID string, changes []Change) error {
	if len(changes) == 0 || len(changes) > mostChanges {
		return ErrChanges
	}
	all, err := columnsOf(changes, s.now())
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// Deleting an account changes its row first and its listening after that. The
		// lock makes a late write wait, and then find nobody (FR-047).
		var held int
		err := tx.QueryRow(ctx, `SELECT 1 FROM accounts WHERE id = $1::uuid AND role = 'STUDENT' AND status = 'ACTIVE' FOR SHARE`, accountID).Scan(&held)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoStudent
		}
		if err != nil {
			return fmt.Errorf("holding the account: %w", err)
		}
		if _, err := tx.Exec(ctx, writePlaces, accountID, all.items, all.sound, all.soundOf, all.soundAt,
			all.film, all.filmOf, all.filmAt, all.heard, all.heardAt); err != nil {
			return fmt.Errorf("writing the listening: %w", err)
		}
		return nil
	})
}

// Places lists what the account knows of public lessons, the newest first.
func (s *Store) Places(ctx context.Context, accountID string) ([]Place, error) {
	rows, err := s.db.Query(ctx, `
		SELECT i.id::text, i.series_id::text, p.position_sec, p.duration_sec, p.film_position_sec, p.film_duration_sec,
		       p.film_position_sec IS NOT NULL AND (p.position_sec IS NULL
		         OR COALESCE(p.film_position_at, '-infinity') > COALESCE(p.position_at, '-infinity')),
		       p.heard, GREATEST(p.position_at, p.film_position_at, p.heard_at) AS at
		  FROM listening_progress p JOIN public_items i ON i.id = p.item_id
		 WHERE p.account_id = $1::uuid
		 ORDER BY at DESC NULLS LAST, i.id
		 LIMIT $2`, accountID, mostPlaces)
	if err != nil {
		return nil, fmt.Errorf("reading the listening: %w", err)
	}
	places, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Place, error) {
		place := Place{Last: "sound"}
		var sound, soundOf, film, filmOf *int
		var filmLast bool
		if err := row.Scan(&place.Item, &place.Series, &sound, &soundOf, &film, &filmOf, &filmLast, &place.Heard, &place.At); err != nil {
			return place, err
		}
		if filmLast {
			place.Last = "film"
		}
		place.Sound, place.Film = spot(sound, soundOf), spot(film, filmOf)
		return place, nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading the listening: %w", err)
	}
	if places == nil {
		places = []Place{}
	}
	return places, nil
}

func spot(sec, duration *int) *Spot {
	if sec == nil || duration == nil {
		return nil
	}
	return &Spot{Sec: *sec, Duration: *duration}
}
