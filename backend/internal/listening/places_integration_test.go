//go:build integration

package listening

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

// ago is a time before now, as a device sends it.
func ago(by time.Duration) *float64 {
	seconds := by.Seconds()
	return &seconds
}

func moved(sec int, by time.Duration) *Moved {
	return &Moved{Sec: &sec, Duration: &whole, Ago: ago(by)}
}

var whole = 3000

// undated is a place whose time the device does not know.
func undated(sec int) *Moved { return &Moved{Sec: &sec, Duration: &whole} }

func marked(value bool, by time.Duration) *Marked { return &Marked{Value: &value, Ago: ago(by)} }

// send writes changes of one account at noon.
func (s *site) send(account string, changes ...Change) {
	s.Helper()
	s.sendAt(noon, account, changes...)
}

func (s *site) sendAt(now time.Time, account string, changes ...Change) {
	s.Helper()
	s.store.now = func() time.Time { return now }
	if err := s.store.Write(s.ctx, account, changes); err != nil {
		s.Fatal(err)
	}
}

func (s *site) places(account string) []Place {
	s.Helper()
	places, err := s.store.Places(s.ctx, account)
	if err != nil {
		s.Fatal(err)
	}
	return places
}

// one is the only place of an account.
func (s *site) one(account string) Place {
	s.Helper()
	places := s.places(account)
	if len(places) != 1 {
		s.Fatalf("%d places, want one: %+v", len(places), places)
	}
	return places[0]
}

func (s *site) want(account, when string, sound, film *Spot, last string, heard bool) {
	s.Helper()
	got := s.one(account)
	if !reflect.DeepEqual(got.Sound, sound) || !reflect.DeepEqual(got.Film, film) || got.Last != last || got.Heard != heard {
		s.Fatalf("%s: %s, want sound %v, film %v, last %s, heard %v", when, show(got), sound, film, last, heard)
	}
}

func show(p Place) string {
	text := "sound "
	for i, spot := range []*Spot{p.Sound, p.Film} {
		if i == 1 {
			text += ", film "
		}
		if spot == nil {
			text += "none"
		} else {
			text += (time.Duration(spot.Sec) * time.Second).String() + " of " + (time.Duration(spot.Duration) * time.Second).String()
		}
	}
	text += ", last " + p.Last
	if p.Heard {
		text += ", heard"
	}
	return text
}

func at(sec int) *Spot { return &Spot{Sec: sec, Duration: whole} }

// cleared is what the taking back of a mark leaves of a place.
var cleared = &Spot{}

// FR-013, FR-014: the sound, the film and the mark each keep what is newest,
// whatever order the devices are heard in.
func TestTheNewestPlaceWinsForSoundFilmAndMarkApart(t *testing.T) {
	s := newSite(t)
	mine := s.student("mine@example.com")
	_, lessons := s.series("سلسلة", 1)
	lesson := lessons[0]

	s.send(mine, Change{Item: lesson, Sound: moved(1800, time.Minute)})
	s.want(mine, "the phone at 30:00", at(1800), nil, "sound", false)
	s.send(mine, Change{Item: lesson, Sound: moved(60, time.Hour)})
	s.want(mine, "an older place of a laptop", at(1800), nil, "sound", false)
	s.send(mine, Change{Item: lesson, Sound: moved(60, time.Minute)})
	s.want(mine, "a place of the same moment", at(1800), nil, "sound", false)
	s.send(mine, Change{Item: lesson, Film: moved(750, 2*time.Minute)})
	s.want(mine, "the film before the sound", at(1800), at(750), "sound", false)
	s.send(mine, Change{Item: lesson, Film: moved(900, time.Second)})
	s.want(mine, "the film after the sound", at(1800), at(900), "film", false)
	s.send(mine, Change{Item: lesson, Heard: marked(true, 3*time.Hour)})
	s.want(mine, "a mark of three hours ago", at(1800), at(900), "film", true)
	// An old tab that never knew of the mark sends none, and takes none away.
	s.send(mine, Change{Item: lesson, Sound: moved(1900, 0)})
	s.want(mine, "a place after the mark", at(1900), at(900), "sound", true)
	// Back in a lesson is a place like another.
	s.sendAt(noon.Add(time.Minute), mine, Change{Item: lesson, Sound: moved(12, 0)})
	s.want(mine, "somebody who went back", at(12), at(900), "sound", true)
}

// Which was used last is the one with the newer time, and the sound when both
// are the same. Parts of a second count, so two that changed one after the other
// are not the same.
func TestWhichWasUsedLast(t *testing.T) {
	for name, test := range map[string]struct {
		change Change
		last   string
	}{
		"the same moment":               {Change{Sound: moved(60, time.Second), Film: moved(70, time.Second)}, "sound"},
		"the film a little later":       {Change{Sound: moved(60, 1400*time.Millisecond), Film: moved(70, 1200*time.Millisecond)}, "film"},
		"the sound a little later":      {Change{Sound: moved(60, 1200*time.Millisecond), Film: moved(70, 1400*time.Millisecond)}, "sound"},
		"only the film has a time":      {Change{Sound: undated(60), Film: moved(70, time.Hour)}, "film"},
		"only the sound has a time":     {Change{Sound: moved(60, time.Hour), Film: undated(70)}, "sound"},
		"neither has a time":            {Change{Sound: undated(60), Film: undated(70)}, "sound"},
		"only the film":                 {Change{Film: moved(70, time.Hour)}, "film"},
		"only the film, without a time": {Change{Film: undated(70)}, "film"},
		"only a mark":                   {Change{Heard: marked(true, 0)}, "sound"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			mine := s.student("mine@example.com")
			_, lessons := s.series("سلسلة", 1)
			test.change.Item = lessons[0]
			s.send(mine, test.change)
			if got := s.one(mine); got.Last != test.last {
				t.Fatalf("%s, want last %s", show(got), test.last)
			}
		})
	}
}

// A place without a time is older than every other: the account takes it only
// when it has none there.
func TestAPlaceWithoutATime(t *testing.T) {
	s := newSite(t)
	mine := s.student("mine@example.com")
	_, lessons := s.series("سلسلة", 1)
	lesson := lessons[0]
	s.send(mine, Change{Item: lesson, Sound: undated(300), Film: moved(750, time.Hour)})
	s.want(mine, "beside none", at(300), at(750), "film", false)
	s.send(mine, Change{Item: lesson, Sound: undated(400), Film: undated(800)})
	s.want(mine, "beside stored ones", at(300), at(750), "film", false)
	s.send(mine, Change{Item: lesson, Sound: moved(20, 9*365*24*time.Hour)})
	s.want(mine, "a dated one, however old", at(20), at(750), "film", false)
}

// BR of 003: taking a mark back forgets both places, except one that is newer;
// and an old place that arrives later does not bring the lesson back.
func TestAMarkTakenBack(t *testing.T) {
	s := newSite(t)
	mine := s.student("mine@example.com")
	_, lessons := s.series("سلسلة", 3)
	both := func(lesson string) Change {
		return Change{Item: lesson, Sound: moved(300, time.Hour), Film: moved(750, 50*time.Minute), Heard: marked(true, 45*time.Minute)}
	}
	s.send(mine, both(lessons[0]))
	s.send(mine, Change{Item: lessons[0], Heard: marked(false, 10*time.Minute)})
	s.want(mine, "taken back", cleared, cleared, "sound", false)
	s.send(mine, Change{Item: lessons[0], Sound: moved(310, 20*time.Minute), Film: undated(5), Heard: marked(true, 30*time.Minute)})
	s.want(mine, "what an old tab sends afterwards", cleared, cleared, "sound", false)
	s.send(mine, Change{Item: lessons[0], Sound: moved(40, time.Minute)})
	s.want(mine, "listening again", at(40), cleared, "sound", false)
	s.exec(`DELETE FROM listening_progress`)

	// Newer than the taking back, so it stays; in one call too.
	s.send(mine, both(lessons[1]))
	s.send(mine, Change{Item: lessons[1], Sound: moved(500, time.Minute), Heard: marked(false, 10*time.Minute)})
	s.want(mine, "a newer place beside the taking back", at(500), cleared, "sound", false)
	s.exec(`DELETE FROM listening_progress`)

	// The taking back is the first that the account hears of the lesson.
	s.send(mine, Change{Item: lessons[2], Heard: marked(false, 10*time.Minute)})
	s.send(mine, Change{Item: lessons[2], Sound: moved(1000, 20*time.Minute)})
	if got := s.one(mine); got.Heard || got.Sound == nil || got.Sound.Sec != 0 {
		t.Fatalf("an old place after a taking back that came first: %s", show(got))
	}
}

// Every order of the same changes, and each of them twice, ends in the same
// place: a phone that was offline sends late.
func TestTheOrderOfArrivingDoesNotMatter(t *testing.T) {
	s := newSite(t)
	mine := s.student("mine@example.com")
	_, lessons := s.series("سلسلة", 1)
	changes := []Change{
		{Sound: moved(100, 50*time.Minute)},
		{Sound: moved(200, 40*time.Minute), Film: moved(210, 30*time.Minute)},
		{Heard: marked(true, 25*time.Minute)},
		{Heard: marked(false, 20*time.Minute)},
		{Film: moved(90, 10*time.Minute)},
		{Heard: marked(true, 5*time.Minute)},
	}
	orders := [][]int{{0, 1, 2, 3, 4, 5}, {5, 4, 3, 2, 1, 0}, {4, 0, 5, 1, 3, 2}, {3, 3, 5, 5, 0, 1, 2, 4, 4}, {5, 3, 1, 4, 2, 0, 3, 5}}
	for _, order := range orders {
		s.exec(`DELETE FROM listening_progress`)
		for _, i := range order {
			change := changes[i]
			change.Item = lessons[0]
			s.send(mine, change)
		}
		s.want(mine, "one order of all", cleared, at(90), "film", true)
	}
}

// Many lessons in one call, from two devices at the same moment.
func TestTwoDevicesAtOnce(t *testing.T) {
	s := newSite(t)
	mine := s.student("mine@example.com")
	_, lessons := s.series("سلسلة", 100)
	s.store.now = func() time.Time { return noon }
	var devices sync.WaitGroup
	failures := make([]error, 8)
	for device := range failures {
		devices.Add(1)
		go func() {
			defer devices.Done()
			changes := make([]Change, len(lessons))
			for i, lesson := range lessons {
				if device%2 == 1 {
					i = len(lessons) - 1 - i
				}
				changes[i] = Change{Item: lesson, Sound: moved(100+device, time.Duration(device)*time.Second)}
			}
			failures[device] = s.store.Write(s.ctx, mine, changes)
		}()
	}
	devices.Wait()
	if err := errors.Join(failures...); err != nil {
		t.Fatal(err)
	}
	for _, place := range s.places(mine) {
		if place.Sound.Sec != 100 {
			t.Fatalf("%s, want the place of the newest device", show(place))
		}
	}
}

// A time is only how long ago it was: below nothing is now, and above ten years
// is ten years.
func TestTimesOutsideTheirBounds(t *testing.T) {
	s := newSite(t)
	mine := s.student("mine@example.com")
	_, lessons := s.series("سلسلة", 2)
	huge, negative := 1e300, -1e300
	now, longAgo := undated(60), undated(70)
	now.Ago, longAgo.Ago = &negative, &huge
	s.send(mine, Change{Item: lessons[0], Sound: now}, Change{Item: lessons[1], Sound: longAgo})
	places := s.places(mine)
	if len(places) != 2 || !places[0].At.Equal(noon) || !places[1].At.Equal(noon.Add(-tenYears)) {
		t.Fatalf("the times are %+v", places)
	}
}

// What a device does not know: the series, also after the lesson was moved; and
// what it may not know: a hidden lesson, and whether it exists.
func TestPlacesAreOfPublicLessonsWithTheirSeries(t *testing.T) {
	s := newSite(t)
	mine, theirs := s.student("mine@example.com"), s.student("theirs@example.com")
	if places := s.places(mine); places == nil || len(places) != 0 {
		t.Fatalf("a new account has %v, want an empty list", places)
	}
	first, lessons := s.series("سلسلة", 2)
	second, hidden := s.series("سلسلة تانية", 2)
	s.send(mine, Change{Item: lessons[0], Sound: moved(60, 0)})
	s.send(theirs, Change{Item: lessons[1], Sound: moved(70, 0)})
	if got := s.one(mine); got.Series == nil || *got.Series != first || got.Item != lessons[0] || !got.At.Equal(noon) {
		t.Fatalf("the place is %+v, want the lesson of the first series at noon", got)
	}
	if got := s.one(theirs); got.Item != lessons[1] {
		t.Fatalf("the other student has %+v", got)
	}
	s.exec(`UPDATE items SET series_id = $1::uuid, number = 9 WHERE id = $2::uuid`, second, lessons[0])
	if got := s.one(mine); got.Series == nil || *got.Series != second {
		t.Fatalf("after moving the lesson its series is %v", got.Series)
	}

	s.exec(`UPDATE items SET state = 'hidden', hidden_reason = 'manual' WHERE id = $1::uuid`, hidden[0])
	s.send(mine,
		Change{Item: hidden[0], Sound: moved(60, 0)},
		Change{Item: "00000000-0000-4000-8000-000000000000", Sound: moved(60, 0)},
		Change{Item: "not-an-id", Heard: marked(true, 0)},
		Change{Item: hidden[1], Sound: moved(80, 0)})
	if places := s.places(mine); len(places) != 2 {
		t.Fatalf("%d places, want the two of public lessons: %+v", len(places), places)
	}
	s.exec(`UPDATE items SET state = 'hidden', hidden_reason = 'manual' WHERE id = $1::uuid`, hidden[1])
	if places := s.places(mine); len(places) != 1 {
		t.Fatalf("a lesson that was hidden later is given out: %+v", places)
	}
}

func TestTheNewestTwoThousandPlacesAreGivenOut(t *testing.T) {
	s := newSite(t)
	mine := s.student("mine@example.com")
	series, _ := s.series("سلسلة", 1)
	s.exec(`INSERT INTO items (series_id, number, title, recorded_at, duration_sec, video_source, youtube_video_id, state, published_at)
		SELECT $1::uuid, n, 'درس ' || n, '2026-01-01', 3000, 'youtube', 'abcdefghijk', 'published', now() FROM generate_series(2, 2005) n`, series)
	s.exec(`INSERT INTO listening_progress (account_id, item_id, position_sec, duration_sec, position_at)
		SELECT $1::uuid, id, number, 3000, $2::timestamptz + number * interval '1 second' FROM items`, mine, noon)
	places := s.places(mine)
	if len(places) != 2000 || places[0].Sound.Sec != 2005 || places[1999].Sound.Sec != 6 {
		t.Fatalf("%d places from %d to %d", len(places), places[0].Sound.Sec, places[len(places)-1].Sound.Sec)
	}
}

// FR-047: deleting an account empties its listening, and a tab that sends one
// more place at that moment does not bring it back. Nor does an admin have any.
func TestNothingIsWrittenForAnAccountThatIsGone(t *testing.T) {
	s := newSite(t)
	_, lessons := s.series("سلسلة", 1)
	change := Change{Item: lessons[0], Sound: moved(60, 0)}
	admin := s.id(`INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ('admin@example.com', 'admin@example.com', 'ADMIN', 'ACTIVE', 'مشرف', now())`)
	stopped := s.student("stopped@example.com")
	s.exec(`UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1::uuid`, stopped)
	for name, account := range map[string]string{"an admin": admin, "a stopped student": stopped, "nobody": "00000000-0000-4000-8000-000000000000"} {
		if err := s.store.Write(s.ctx, account, []Change{change}); !errors.Is(err, ErrNoStudent) {
			t.Errorf("%s: %v, want ErrNoStudent", name, err)
		}
	}

	// Whatever ends an account holds its row, and the write waits for that.
	mine := s.student("mine@example.com")
	ending, err := s.pool.Begin(s.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ending.Rollback(s.ctx) }()
	if _, err := ending.Exec(s.ctx, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1::uuid`, mine); err != nil {
		t.Fatal(err)
	}
	late := make(chan error, 1)
	go func() { late <- s.store.Write(s.ctx, mine, []Change{change}) }()
	select {
	case err := <-late:
		t.Fatalf("the write did not wait: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := ending.Commit(s.ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-late; !errors.Is(err, ErrNoStudent) {
		t.Fatalf("the late write: %v, want ErrNoStudent", err)
	}
	var rows int
	if err := s.pool.QueryRow(s.ctx, `SELECT count(*) FROM listening_progress`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("%d rows, %v, want none", rows, err)
	}
}

// What no page of ours sends is refused as a whole, before anything is written.
func TestChangesThatAreRefused(t *testing.T) {
	s := newSite(t)
	mine := s.student("mine@example.com")
	_, lessons := s.series("سلسلة", 201)
	many := make([]Change, len(lessons))
	for i, lesson := range lessons {
		many[i] = Change{Item: lesson, Sound: moved(60, 0)}
	}
	negative, tooFar, yes := -1, mostSeconds+1, true
	for name, changes := range map[string][]Change{
		"none":                          {},
		"201":                           many,
		"one lesson twice":              {many[0], many[0]},
		"a place below nothing":         {many[0], {Item: lessons[1], Sound: &Moved{Sec: &negative, Duration: &whole}}},
		"a place beyond every lesson":   {many[0], {Item: lessons[1], Film: &Moved{Sec: &tooFar, Duration: &whole}}},
		"a length below nothing":        {many[0], {Item: lessons[1], Film: &Moved{Sec: &whole, Duration: &negative}}},
		"a place without a number":      {many[0], {Item: lessons[1], Sound: &Moved{Duration: &whole}}},
		"a place without a length":      {many[0], {Item: lessons[1], Sound: &Moved{Sec: &whole}}},
		"a mark that says nothing":      {many[0], {Item: lessons[1], Heard: &Marked{Ago: ago(0)}}},
		"a mark without a time":         {many[0], {Item: lessons[1], Heard: &Marked{Value: &yes}}},
		"a lesson that changed nowhere": {many[0], {Item: lessons[1]}},
	} {
		if err := s.store.Write(s.ctx, mine, changes); !errors.Is(err, ErrChanges) {
			t.Errorf("%s: %v, want ErrChanges", name, err)
		}
	}
	if places := s.places(mine); len(places) != 0 {
		t.Fatalf("a refused call wrote %+v", places)
	}
	s.send(mine, many[:200]...)
	if places := s.places(mine); len(places) != 200 {
		t.Fatalf("200 changes left %d places", len(places))
	}
}
