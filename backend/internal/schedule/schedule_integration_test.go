//go:build integration

package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

const (
	adminDSN = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	dbName   = "alshimy_schedule_test"
	testDSN  = "postgres://alshimy:alshimy@localhost:5432/" + dbName + "?sslmode=disable"
)

type fixture struct {
	*testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	service *Service
	actor   content.Actor
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{T: t, ctx: context.Background()}
	server, err := pgxpool.New(f.ctx, adminDSN)
	f.must(err)
	defer server.Close()
	for _, statement := range []string{
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '" + dbName + "'",
		"DROP DATABASE IF EXISTS " + dbName, "CREATE DATABASE " + dbName,
	} {
		_, err := server.Exec(f.ctx, statement)
		f.must(err)
	}
	_, file, _, _ := runtime.Caller(0)
	m, err := migrate.New("file://"+filepath.ToSlash(filepath.Join(filepath.Dir(file), "../db/migrations")), testDSN)
	f.must(err)
	f.must(m.Up())
	_, _ = m.Close()
	f.pool, err = pgxpool.New(f.ctx, testDSN)
	f.must(err)
	t.Cleanup(f.pool.Close)
	f.service, err = NewService(f.pool)
	f.must(err)
	f.actor = content.Actor{CorrelationID: "test-request"}
	f.must(f.pool.QueryRow(f.ctx, `INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ('first@example.test', 'first@example.test', 'ADMIN', 'ACTIVE', 'اسم الاختبار', now()) RETURNING id::text`).Scan(&f.actor.AccountID))
	return f
}

func (f *fixture) must(err error) {
	f.Helper()
	if err != nil {
		f.Fatal(err)
	}
}

func (f *fixture) exec(sql string, args ...any) {
	f.Helper()
	_, err := f.pool.Exec(f.ctx, sql, args...)
	f.must(err)
}

// clock fixes the time, written as Cairo's or any other zone's.
func (f *fixture) clock(at string) {
	f.Helper()
	now, err := time.Parse(time.RFC3339, at)
	f.must(err)
	f.service.now = func() time.Time { return now }
}

func (f *fixture) series(title, state string) string {
	f.Helper()
	id := uuid.NewString()
	f.exec(`INSERT INTO categories (name, slug) VALUES ('فقه', 'فقه') ON CONFLICT DO NOTHING`)
	f.exec(`INSERT INTO series (id, title, slug, category_id, state, published_at, created_by, updated_by)
		SELECT $1::uuid, $2, replace($2, ' ', '-'), c.id, $3, now(), $4::uuid, $4::uuid FROM categories c WHERE c.slug = 'فقه'`, id, title, state, f.actor.AccountID)
	return id
}

func input(weekday int, title string) Input {
	return Input{Weekday: content.Some(weekday), TimeText: content.Some("بعد المغرب"), Title: content.Some(title)}
}

func (f *fixture) create(in Input) Entry {
	f.Helper()
	created, err := f.service.Create(f.ctx, f.actor, in)
	f.must(err)
	return created
}

func (f *fixture) week() []Lesson {
	f.Helper()
	week, err := f.service.Week(f.ctx)
	f.must(err)
	return week
}

// audited proves one event per change, naming the admin who made it (BR-G6).
func (f *fixture) audited(action string, want int) {
	f.Helper()
	var got int
	f.must(f.pool.QueryRow(f.ctx, `SELECT count(*) FROM audit_events WHERE action = $1 AND module = 'SETTINGS'
		AND target_type = 'SCHEDULE_ENTRY' AND actor_account_id = $2::uuid AND actor_role = 'ADMIN' AND correlation_id = 'test-request'`,
		action, f.actor.AccountID).Scan(&got))
	if got != want {
		f.Errorf("%d %s events, want %d", got, action, want)
	}
}

func titles(week []Lesson) []string {
	list := []string{}
	for _, lesson := range week {
		list = append(list, lesson.Title)
	}
	return list
}

// US7 1: the week goes from Saturday to Friday, and an order is kept inside a day.
func TestWeekOrder(t *testing.T) {
	f := newFixture(t)
	if week := f.week(); week == nil || len(week) != 0 {
		t.Fatalf("an empty week is %#v, want an empty list", week)
	}
	friday, first, second, saturday := f.create(input(7, "الجمعة")), f.create(input(3, "الأول")), f.create(input(3, "الثاني")), f.create(input(1, "السبت"))
	if got, want := titles(f.week()), []string{"السبت", "الأول", "الثاني", "الجمعة"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the week is %v, want %v", got, want)
	}
	ordered, err := f.service.Order(f.ctx, f.actor, []string{friday.ID, second.ID, first.ID, saturday.ID})
	f.must(err)
	if len(ordered) != 4 || ordered[1].Title != "الثاني" {
		t.Errorf("the answer of an order is %+v", ordered)
	}
	if got, want := titles(f.week()), []string{"السبت", "الثاني", "الأول", "الجمعة"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after ordering the week is %v, want %v", got, want)
	}
	f.audited("SCHEDULE_REORDERED", 1)

	// An order made before another admin's change is refused.
	for _, ids := range [][]string{{friday.ID, second.ID, first.ID}, {friday.ID, second.ID, first.ID, saturday.ID, uuid.NewString()}, {friday.ID, friday.ID, first.ID, saturday.ID}} {
		if _, err := f.service.Order(f.ctx, f.actor, ids); !errors.Is(err, content.ErrEditConflict) {
			t.Errorf("an order of %d entries: %v, want a conflict", len(ids), err)
		}
	}
	f.audited("SCHEDULE_REORDERED", 1)
}

// US7 2, FR-029, BR-G4: a notice shows until the end of its last day in Cairo.
func TestNoticeEnds(t *testing.T) {
	f := newFixture(t)
	in := input(6, "درس الخميس")
	in.Notice, in.NoticeUntil, in.Cancelled = content.Some("درس الخميس ملغي هذا الأسبوع."), content.Some("2026-12-24"), content.Some(true)
	f.clock("2026-12-20T12:00:00+02:00")
	f.create(in)
	for at, shown := range map[string]bool{
		"2026-12-24T23:59:59+02:00": true, "2026-12-25T00:00:00+02:00": false,
		// The same two moments on the clock of a server in UTC.
		"2026-12-24T21:59:59Z": true, "2026-12-24T22:00:00Z": false,
	} {
		f.clock(at)
		lesson := f.week()[0]
		if (lesson.Notice != nil) != shown || lesson.Cancelled != shown {
			t.Errorf("at %s the lesson is %+v, want its notice shown: %v", at, lesson, shown)
		}
		entries, err := f.service.List(f.ctx)
		f.must(err)
		// The admin still sees the old notice, and that it has ended.
		if entry := entries[0]; entry.Notice == nil || !entry.Cancelled || entry.NoticeEnded == shown || *entry.NoticeUntil != "2026-12-24" {
			t.Errorf("at %s the admin sees %+v", at, entry)
		}
	}
	// In summer Cairo is three hours ahead.
	f.exec(`UPDATE schedule_entries SET notice_until = '2026-07-01'`)
	for at, shown := range map[string]bool{"2026-07-01T20:59:59Z": true, "2026-07-01T21:00:00Z": false} {
		f.clock(at)
		if f.week()[0].Cancelled != shown {
			t.Errorf("at %s, want the notice shown: %v", at, shown)
		}
	}
}

// US7 3: an entry stays when its series is not public, without a link or a علم,
// and names nothing of it. It also outlives the purge of the series.
func TestEntryOfASeriesThatIsNotPublic(t *testing.T) {
	f := newFixture(t)
	id := f.series("سلسلة الفقه", "published")
	in := input(1, "درس الفقه")
	in.SeriesID = content.Some(id)
	entry := f.create(in)
	want := &LessonSeries{Slug: "سلسلة-الفقه", Category: Category{Name: "فقه", Slug: "فقه"}}
	if got := f.week()[0].Series; !reflect.DeepEqual(got, want) || !entry.Series.Public {
		t.Fatalf("the public series is %+v, and the admin sees %+v", got, entry.Series)
	}
	for _, change := range []string{`state = 'draft'`, `state = 'hidden', hidden_reason = 'manual'`, `state = 'published', hidden_reason = NULL, deleted_at = now(), deleted_by = created_by`} {
		f.exec(`UPDATE series SET ` + change)
		week := f.week()
		data, err := json.Marshal(week)
		f.must(err)
		if len(week) != 1 || week[0].Series != nil || strings.Contains(string(data), "سلسلة") {
			t.Errorf("with %s the week is %s", change, data)
		}
		entries, err := f.service.List(f.ctx)
		f.must(err)
		if series := entries[0].Series; series == nil || series.Public || series.Title != "سلسلة الفقه" {
			t.Errorf("with %s the admin sees %+v", change, series)
		}
	}
	// Another field can change while the series is away, and the series is kept.
	updated, err := f.service.Update(f.ctx, f.actor, entry.ID, entry.Version, Input{SeriesID: content.Some(id), Note: content.Some("كل أسبوع")})
	f.must(err)
	if updated.Series == nil || updated.Series.ID != id || updated.Note != "كل أسبوع" {
		t.Errorf("after another change the entry is %+v", updated)
	}
	f.exec(`DELETE FROM series`)
	if week := f.week(); len(week) != 1 || week[0].Series != nil || week[0].Title != "درس الفقه" {
		t.Errorf("after the purge the week is %+v", week)
	}
}

func TestInactiveEntryIsNotPublic(t *testing.T) {
	f := newFixture(t)
	entry := f.create(input(1, "درس السبت"))
	_, err := f.service.Update(f.ctx, f.actor, entry.ID, entry.Version, Input{Active: content.Some(false)})
	f.must(err)
	if week := f.week(); len(week) != 0 {
		t.Errorf("an entry that is off is public: %+v", week)
	}
	entries, err := f.service.List(f.ctx)
	f.must(err)
	if len(entries) != 1 || entries[0].Active {
		t.Errorf("the admin sees %+v", entries)
	}
}

// US7 5, FR-030: a change made over another admin's is refused, and every change
// that is made has its event.
func TestChangesAreGuardedAndRecorded(t *testing.T) {
	f := newFixture(t)
	entry := f.create(input(2, "الدرس"))
	first, err := f.service.Update(f.ctx, f.actor, entry.ID, entry.Version, Input{Title: content.Some("درس الأحد")})
	f.must(err)
	if first.Version != entry.Version+1 || first.TimeText != entry.TimeText || first.Weekday != entry.Weekday {
		t.Errorf("one changed field gives %+v of %+v", first, entry)
	}
	if _, err := f.service.Update(f.ctx, f.actor, entry.ID, entry.Version, Input{Title: content.Some("غيره")}); !errors.Is(err, content.ErrEditConflict) {
		t.Errorf("a second save: %v, want a conflict", err)
	}
	if err := f.service.Delete(f.ctx, f.actor, entry.ID, entry.Version); !errors.Is(err, content.ErrEditConflict) {
		t.Errorf("deleting an older version: %v, want a conflict", err)
	}
	if got := titles(f.week()); !reflect.DeepEqual(got, []string{"درس الأحد"}) {
		t.Errorf("after the refused changes the week is %v", got)
	}
	f.must(f.service.Delete(f.ctx, f.actor, entry.ID, first.Version))
	for _, id := range []string{entry.ID, uuid.NewString(), "x"} {
		if _, err := f.service.Update(f.ctx, f.actor, id, 1, Input{}); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("changing %q: %v, want not found", id, err)
		}
	}
	f.audited("SCHEDULE_ENTRY_CREATED", 1)
	f.audited("SCHEDULE_ENTRY_UPDATED", 1)
	f.audited("SCHEDULE_ENTRY_DELETED", 1)
	var changes string
	f.must(f.pool.QueryRow(f.ctx, `SELECT metadata ->> 'changes' FROM audit_events WHERE action = 'SCHEDULE_ENTRY_UPDATED'`).Scan(&changes))
	if want := `{"title": ["الدرس", "درس الأحد"]}`; changes != want {
		t.Errorf("the event says %s, want %s", changes, want)
	}
}

func TestRefusedFields(t *testing.T) {
	f := newFixture(t)
	draft := f.series("مسودة", "draft")
	with := func(change func(*Input)) Input {
		in := input(1, "درس")
		change(&in)
		return in
	}
	for name, c := range map[string]struct {
		in          Input
		field, code string
	}{
		"no day":            {with(func(in *Input) { in.Weekday = content.Optional[int]{} }), "weekday", content.CodeRequired},
		"an eighth day":     {with(func(in *Input) { in.Weekday = content.Some(8) }), "weekday", content.CodeInvalid},
		"a day below one":   {with(func(in *Input) { in.Weekday = content.Some(-1) }), "weekday", content.CodeInvalid},
		"no time":           {with(func(in *Input) { in.TimeText = content.Some("  ") }), "time_text", content.CodeRequired},
		"a long time":       {with(func(in *Input) { in.TimeText = content.Some(strings.Repeat("و", 41)) }), "time_text", content.CodeTooLong},
		"no title":          {with(func(in *Input) { in.Title = content.None[string]() }), "title", content.CodeRequired},
		"a long title":      {with(func(in *Input) { in.Title = content.Some(strings.Repeat("و", 201)) }), "title", content.CodeTooLong},
		"a long note":       {with(func(in *Input) { in.Note = content.Some(strings.Repeat("و", 121)) }), "note", content.CodeTooLong},
		"a long notice":     {with(func(in *Input) { in.Notice = content.Some(strings.Repeat("و", 301)) }), "notice", content.CodeTooLong},
		"a notice for ever": {with(func(in *Input) { in.Notice = content.Some("ملغي") }), "notice_until", content.CodeRequired},
		"an end alone":      {with(func(in *Input) { in.NoticeUntil = content.Some("2026-12-24") }), "notice", content.CodeRequired},
		"no such day": {with(func(in *Input) {
			in.Notice, in.NoticeUntil = content.Some("ملغي"), content.Some("2026-02-30")
		}), "notice_until", content.CodeInvalid},
		"cancelled without a word": {with(func(in *Input) { in.Cancelled = content.Some(true) }), "notice", content.CodeRequired},
		"a series that is no id":   {with(func(in *Input) { in.SeriesID = content.Some("فقه") }), "series_id", content.CodeInvalid},
		"an unknown series":        {with(func(in *Input) { in.SeriesID = content.Some(uuid.NewString()) }), "series_id", content.CodeUnknown},
		"a series not public":      {with(func(in *Input) { in.SeriesID = content.Some(draft) }), "series_id", content.CodeUnknown},
	} {
		_, err := f.service.Create(f.ctx, f.actor, c.in)
		var refused *content.FieldError
		if !errors.As(err, &refused) || refused.Field != c.field || refused.Code != c.code {
			t.Errorf("%s: %v, want %s %s", name, err, c.field, c.code)
		}
	}
	entries, err := f.service.List(f.ctx)
	f.must(err)
	if len(entries) != 0 {
		t.Errorf("a refused entry is stored: %+v", entries)
	}
	f.audited("SCHEDULE_ENTRY_CREATED", 0)

	// A notice is taken away as a whole, and not from a lesson that stays cancelled.
	in := with(func(in *Input) {
		in.Notice, in.NoticeUntil, in.Cancelled = content.Some("ملغي"), content.Some("2999-12-31"), content.Some(true)
	})
	entry := f.create(in)
	if _, err := f.service.Update(f.ctx, f.actor, entry.ID, entry.Version, Input{Notice: content.None[string]()}); err == nil {
		t.Error("a cancelled lesson lost its notice")
	}
	cleared, err := f.service.Update(f.ctx, f.actor, entry.ID, entry.Version, Input{Notice: content.None[string](), Cancelled: content.Some(false)})
	f.must(err)
	if cleared.Notice != nil || cleared.NoticeUntil != nil || cleared.Cancelled || cleared.NoticeEnded {
		t.Errorf("a cleared notice leaves %+v", cleared)
	}
}
