//go:build integration

package listening

import (
	"context"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	adminDSN = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	dbName   = "alshimy_listening_test"
	testDSN  = "postgres://alshimy:alshimy@localhost:5432/" + dbName + "?sslmode=disable"
	mediaURL = "https://media.example.test/"
)

// site is a fresh database with one علم, and short ways to store records.
type site struct {
	*testing.T
	ctx   context.Context
	pool  *pgxpool.Pool
	store *Store
}

func newSite(t *testing.T) *site {
	t.Helper()
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	for _, statement := range []string{
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '" + dbName + "'",
		"DROP DATABASE IF EXISTS " + dbName, "CREATE DATABASE " + dbName,
	} {
		if _, err := admin.Exec(ctx, statement); err != nil {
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
	pool, err := pgxpool.New(ctx, testDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store, err := NewStore(pool, func(key string) string { return mediaURL + key })
	if err != nil {
		t.Fatal(err)
	}
	s := &site{T: t, ctx: ctx, pool: pool, store: store}
	s.exec(`INSERT INTO categories (name, slug, sort_order) VALUES ('فقه', 'فقه', 1)`)
	return s
}

func (s *site) exec(sql string, args ...any) {
	s.Helper()
	if _, err := s.pool.Exec(s.ctx, sql, args...); err != nil {
		s.Fatalf("%v\n%s", err, sql)
	}
}

func (s *site) id(sql string, args ...any) string {
	s.Helper()
	var id string
	if err := s.pool.QueryRow(s.ctx, sql+` RETURNING id::text`, args...).Scan(&id); err != nil {
		s.Fatalf("%v\n%s", err, sql)
	}
	return id
}

func (s *site) student(email string) string {
	s.Helper()
	return s.id(`INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ($1, $1, 'STUDENT', 'ACTIVE', 'طالب للاختبار هنا', now())`, email)
}

// series stores a published series with that many published lessons, and returns
// its id with theirs.
func (s *site) series(title string, lessons int) (string, []string) {
	s.Helper()
	series := s.id(`INSERT INTO series (title, slug, category_id, status, state, published_at)
		VALUES ($1, replace($1, ' ', '-'), (SELECT id FROM categories), 'ongoing', 'published', now())`, title)
	var ids []string
	for number := 1; number <= lessons; number++ {
		ids = append(ids, s.id(`INSERT INTO items (series_id, number, title, recorded_at, duration_sec, video_source, youtube_video_id, state, published_at)
			VALUES ($1::uuid, $2::int, 'درس ' || $2::int, '2026-01-01', 3000, 'youtube', 'abcdefghijk', 'published', now())`, series, number))
	}
	return series, ids
}

// heard writes the mark «مسموع» at that time.
func (s *site) heard(account, item string, at time.Time) {
	s.Helper()
	s.exec(`INSERT INTO listening_progress (account_id, item_id, heard, heard_at) VALUES ($1::uuid, $2::uuid, true, $3)`, account, item, at)
}

func (s *site) mine(account string) []SeriesProgress {
	s.Helper()
	list, err := s.store.Series(s.ctx, account)
	if err != nil {
		s.Fatal(err)
	}
	return list
}

var noon = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

// FR-009: the series that a student began, by a mark or by ten seconds of a
// lesson's sound or film, with how much of each was heard.
func TestSeriesThatWereBegun(t *testing.T) {
	s := newSite(t)
	mine, theirs := s.student("mine@example.com"), s.student("theirs@example.com")
	if list := s.mine(mine); list == nil || len(list) != 0 {
		t.Fatalf("a new account has %v, want an empty list", list)
	}

	_, marked := s.series("سلسلة فيها علامات", 4)
	s.heard(mine, marked[0], noon.Add(-3*time.Hour))
	s.heard(mine, marked[2], noon.Add(-2*time.Hour))
	_, sound := s.series("سلسلة صوت", 3)
	s.exec(`INSERT INTO listening_progress (account_id, item_id, position_sec, duration_sec, position_at) VALUES ($1::uuid, $2::uuid, 10, 3000, $3)`,
		mine, sound[1], noon.Add(-time.Hour))
	_, film := s.series("سلسلة فيديو", 2)
	s.exec(`INSERT INTO listening_progress (account_id, item_id, film_position_sec, film_duration_sec, film_position_at, heard, heard_at)
		VALUES ($1::uuid, $2::uuid, 700, 3000, $3, true, $4)`, mine, film[0], noon, noon.Add(-9*time.Hour))
	// From before the time was kept: begun, and older than every other.
	_, undated := s.series("سلسلة قديمة", 1)
	s.exec(`INSERT INTO listening_progress (account_id, item_id, position_sec, duration_sec) VALUES ($1::uuid, $2::uuid, 90, 3000)`, mine, undated[0])

	// Not begun: nine seconds, a mark that was taken back, and what somebody else heard.
	_, touched := s.series("سلسلة اتفتحت بس", 2)
	s.exec(`INSERT INTO listening_progress (account_id, item_id, position_sec, duration_sec, position_at, film_position_sec, film_duration_sec, film_position_at)
		VALUES ($1::uuid, $2::uuid, 9, 3000, $3, 9, 3000, $3)`, mine, touched[0], noon)
	s.exec(`INSERT INTO listening_progress (account_id, item_id, position_sec, duration_sec, position_at, heard, heard_at)
		VALUES ($1::uuid, $2::uuid, 0, 3000, $3, false, $3)`, mine, touched[1], noon)
	_, foreign := s.series("سلسلة طالب تاني", 1)
	s.heard(theirs, foreign[0], noon)
	s.heard(theirs, marked[1], noon)

	at := func(when time.Time) *time.Time { return &when }
	want := []SeriesProgress{
		{Title: "سلسلة فيديو", Slug: "سلسلة-فيديو", Heard: 1, Lessons: 2, At: at(noon)},
		{Title: "سلسلة صوت", Slug: "سلسلة-صوت", Heard: 0, Lessons: 3, At: at(noon.Add(-time.Hour))},
		{Title: "سلسلة فيها علامات", Slug: "سلسلة-فيها-علامات", Heard: 2, Lessons: 4, At: at(noon.Add(-2 * time.Hour))},
		{Title: "سلسلة قديمة", Slug: "سلسلة-قديمة", Heard: 0, Lessons: 1},
	}
	same := func(a, b SeriesProgress) bool {
		return a.Title == b.Title && a.Slug == b.Slug && a.Image == nil && a.Heard == b.Heard && a.Lessons == b.Lessons &&
			(a.At == nil) == (b.At == nil) && (a.At == nil || a.At.Equal(*b.At))
	}
	if list := s.mine(mine); !slices.EqualFunc(list, want, same) {
		t.Fatalf("the begun series are\n%+v, want\n%+v", list, want)
	}
}

// What is hidden from visitors is hidden here too, and does not count.
func TestSeriesShowOnlyWhatIsPublic(t *testing.T) {
	s := newSite(t)
	mine := s.student("mine@example.com")
	series, lessons := s.series("سلسلة", 3)
	hiddenSeries, hidden := s.series("سلسلة مخفية", 1)
	for _, lesson := range append(slices.Clone(lessons), hidden...) {
		s.heard(mine, lesson, noon)
	}
	s.exec(`UPDATE series SET state = 'hidden', hidden_reason = 'manual' WHERE id = $1::uuid`, hiddenSeries)
	s.exec(`UPDATE items SET state = 'hidden', hidden_reason = 'manual' WHERE id = $1::uuid`, lessons[1])
	list := s.mine(mine)
	if len(list) != 1 || list[0].Heard != 2 || list[0].Lessons != 2 {
		t.Fatalf("with a hidden lesson and a hidden series: %+v, want 2 of 2 of the open one", list)
	}
	s.exec(`UPDATE items SET state = 'hidden', hidden_reason = 'manual' WHERE series_id = $1::uuid`, series)
	if list := s.mine(mine); len(list) != 0 {
		t.Fatalf("a series without a public lesson is shown: %+v", list)
	}
}

func TestSeriesHaveTheirCoverAndStopAtFifty(t *testing.T) {
	s := newSite(t)
	mine := s.student("mine@example.com")
	for number := range 51 {
		_, lessons := s.series("سلسلة "+string(rune('أ'+number%20))+" "+time.Duration(number).String(), 1)
		s.heard(mine, lessons[0], noon.Add(time.Duration(number)*time.Minute))
	}
	owner := s.id(`INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ('a@example.test', 'a@example.test', 'ADMIN', 'ACTIVE', 'a', now())`)
	asset, version := uuid.NewString(), uuid.NewString()
	key := "media/" + asset + "/" + version + ".webp"
	s.exec(`INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ($1::uuid, 'IMAGE', $2::uuid, 'PUBLIC')`, asset, owner)
	s.exec(`INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version, content_type, size_bytes, public_key)
		VALUES ($1::uuid, $2::uuid, 'IMAGE', 'READY', 'source/' || $1, $1, 'image/webp', 1000, $3)`, version, asset, key)
	s.exec(`UPDATE series SET cover_asset_id = $1::uuid WHERE title LIKE '%50ns'`, version)
	list := s.mine(mine)
	if len(list) != 50 {
		t.Fatalf("%d series, want 50", len(list))
	}
	if list[0].Image == nil || *list[0].Image != mediaURL+key || list[1].Image != nil {
		t.Errorf("covers = %v and %v", list[0].Image, list[1].Image)
	}
	if !list[0].At.Equal(noon.Add(50*time.Minute)) || !list[49].At.Equal(noon.Add(time.Minute)) {
		t.Errorf("the list goes from %s to %s, want the newest fifty", list[0].At, list[49].At)
	}
}
