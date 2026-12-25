//go:build integration

package publicsite

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	adminDSN = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	dbName   = "alshimy_publicsite_test"
	testDSN  = "postgres://alshimy:alshimy@localhost:5432/" + dbName + "?sslmode=disable"
	mediaURL = "https://media.example.test/"
)

// site is a fresh database with one admin, and short ways to store records.
type site struct {
	*testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	store   *Store
	account string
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
	s.scan(&s.account, `INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ('a@example.test', 'a@example.test', 'ADMIN', 'ACTIVE', 'a', now()) RETURNING id::text`)
	return s
}

func (s *site) exec(sql string, args ...any) {
	s.Helper()
	if _, err := s.pool.Exec(s.ctx, sql, args...); err != nil {
		s.Fatalf("%v\n%s", err, sql)
	}
}

func (s *site) scan(into any, sql string, args ...any) {
	s.Helper()
	if err := s.pool.QueryRow(s.ctx, sql, args...).Scan(into); err != nil {
		s.Fatalf("%v\n%s", err, sql)
	}
}

func (s *site) must(err error) {
	s.Helper()
	if err != nil {
		s.Fatal(err)
	}
}

// category stores a علم whose address name is its name.
func (s *site) category(name string, order int) {
	s.Helper()
	s.exec(`INSERT INTO categories (name, slug, sort_order) VALUES ($1, $1, $2)`, name, order)
}

// file stores a published file and returns its version id and address.
func (s *site) file(kind, contentType, suffix string, size int64) (version, url string) {
	s.Helper()
	asset, version := uuid.NewString(), uuid.NewString()
	key := "media/" + asset + "/" + version + "." + suffix
	s.exec(`INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ($1::uuid, $2::media_asset_kind, $3::uuid, 'PUBLIC')`, asset, kind, s.account)
	s.exec(`INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version, content_type, size_bytes, public_key)
		VALUES ($1::uuid, $2::uuid, $3::media_asset_kind, 'READY', 'source/' || $1, $1, $4, $5, $6)`, version, asset, kind, contentType, size, key)
	return version, mediaURL + key
}

// film stores a READY film of a minute with its address, as the end of a
// preparation does: with these levels, and with its sound or without.
func (s *site) film(sound bool, levels ...string) string {
	s.Helper()
	asset, version := uuid.NewString(), uuid.NewString()
	s.exec(`INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ($1::uuid, 'VIDEO', $2::uuid, 'PUBLIC')`, asset, s.account)
	folder := filmFolder(version)
	s.exec(`INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version, content_type, size_bytes,
			trusted_duration_ms, public_key, sound_key, sound_size_bytes, original_filename)
		VALUES ($1::uuid, $2::uuid, 'VIDEO', 'READY', 'source/' || $1, $1, 'video/mp4', 1000, 60400, $3 || 'master.m3u8',
			CASE WHEN $4 THEN $3 || 'sound.mp3' END, CASE WHEN $4 THEN 480000 END, 'original.mp4')`, version, asset, folder, sound)
	for _, level := range levels {
		s.exec(`INSERT INTO video_renditions (asset_version_id, name, storage_object_key) VALUES ($1::uuid, $2, $3)`, version, level, folder+level+"/playlist.m3u8")
	}
	return version
}

func filmFolder(version string) string { return "media/" + version + "/hls/0123456789abcdef01234567/" }

// series stores a published series whose address name is its title with hyphens.
func (s *site) series(title, category, status, publishedAt string) string {
	s.Helper()
	var id string
	s.scan(&id, `INSERT INTO series (title, slug, category_id, status, state, published_at)
		VALUES ($1, replace($1, ' ', '-'), (SELECT id FROM categories WHERE slug = $2), $3, 'published', $4) RETURNING id::text`, title, category, status, publishedAt)
	return id
}

// lessons stores published YouTube lessons of one minute, one day apart.
func (s *site) lessons(seriesID string, from, to int, firstDay string) {
	s.Helper()
	s.exec(`INSERT INTO items (series_id, number, title, recorded_at, duration_sec, video_source, youtube_video_id, state, published_at)
		SELECT $1::uuid, n, 'درس ' || n, $4::date + (n - $2), 60, 'youtube', 'abcdefghijk', 'published', now()
		  FROM generate_series($2::int, $3::int) n`, seriesID, from, to, firstDay)
}

// lecture stores a published YouTube item that stands alone; its address name is
// its title with hyphens.
func (s *site) lecture(title, typeSlug, category, day string) {
	s.Helper()
	s.exec(`INSERT INTO items (item_type_id, category_id, title, slug, recorded_at, duration_sec, video_source, youtube_video_id, state, published_at)
		SELECT t.id, c.id, $1, replace($1, ' ', '-'), $4::date, 60, 'youtube', 'abcdefghijk', 'published', now()
		  FROM item_types t, categories c WHERE t.slug = $2 AND c.slug = $3`, title, typeSlug, category, day)
}

func titles(cards []SeriesCard) []string {
	names := []string{}
	for _, card := range cards {
		names = append(names, card.Title)
	}
	return names
}

func numbers(rows []LessonRow) []int {
	list := []int{}
	for _, row := range rows {
		list = append(list, row.Number)
	}
	return list
}
