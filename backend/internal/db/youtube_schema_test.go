//go:build integration

package db

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	testAccount  = "a0000000-0000-0000-0000-000000000001"
	testCategory = "ca000000-0000-0000-0000-000000000001"
	testSeries   = "5e000000-0000-0000-0000-000000000001"
	testLesson   = "1e000000-0000-0000-0000-000000000001"
)

func columnsOf(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) string {
	t.Helper()
	var columns string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(string_agg(column_name || ' ' || data_type, ',' ORDER BY ordinal_position), '')
		FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1`, table).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	return columns
}

// TestYouTubeMigration moves a database with content through 0004 and back.
func TestYouTubeMigration(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Migrate(PublicSiteSchemaVersion); err != nil {
		t.Fatalf("up to 0003: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	if _, err := pool.Exec(ctx, `
		INSERT INTO accounts (id, normalized_email, email, role, status, display_name)
		VALUES ('`+testAccount+`', 'yt@example.com', 'yt@example.com', 'ADMIN', 'ACTIVE', 'Test');
		INSERT INTO categories (id, name, slug) VALUES ('`+testCategory+`', 'علم', 'علم');
		INSERT INTO series (id, title, slug, category_id, state, published_at)
		VALUES ('`+testSeries+`', 'سلسلة', 'سلسلة', '`+testCategory+`', 'published', now());
		INSERT INTO items (id, series_id, number, title, recorded_at, video_source, youtube_video_id, duration_sec, state, published_at, version, updated_at)
		VALUES ('`+testLesson+`', '`+testSeries+`', 1, 'درس', '2026-12-14', 'youtube', 'abcdefghijk', NULL, 'published', now(), 7, '2026-01-02T03:04:05Z');
		INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, duration_sec, state, published_at)
		VALUES ('`+testSeries+`', 2, 'درس بصوت', '2026-12-14', 'youtube', 'abcdefghijl', 60, 'published', now());
	`); err != nil {
		t.Fatalf("content before the migration: %v", err)
	}
	viewBefore, itemsBefore, seriesBefore := columnsOf(t, ctx, pool, "public_items"), columnsOf(t, ctx, pool, "items"), columnsOf(t, ctx, pool, "series")

	if err := m.Migrate(YouTubeSchemaVersion); err != nil {
		t.Fatalf("up to 0004: %v", err)
	}
	if after := columnsOf(t, ctx, pool, "public_items"); after != viewBefore {
		t.Errorf("public_items = %s\nwant %s", after, viewBefore)
	}
	var edited bool
	var version int
	var updated time.Time
	if err := pool.QueryRow(ctx, `SELECT bool_and(locally_edited), min(version) FILTER (WHERE number = 1), min(updated_at) FROM items`).
		Scan(&edited, &version, &updated); err != nil {
		t.Fatal(err)
	}
	if !edited || version != 7 || !updated.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("existing lessons: locally_edited %t, version %d, updated_at %s", edited, version, updated)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO youtube_videos (youtube_video_id, duration_sec) VALUES ('abcdefghijk', 1800), ('abcdefghijl', 3600)`); err != nil {
		t.Fatal(err)
	}
	var first, second int
	if err := pool.QueryRow(ctx, `SELECT max(duration_sec) FILTER (WHERE number = 1), max(duration_sec) FILTER (WHERE number = 2) FROM public_items`).
		Scan(&first, &second); err != nil {
		t.Fatal(err)
	}
	if first != 1800 || second != 60 {
		t.Errorf("lengths = %d and %d, want the video's 1800 and the sound's 60", first, second)
	}

	const byHand, stopped = "5e000000-0000-0000-0000-000000000002", "5e000000-0000-0000-0000-000000000003"
	if _, err := pool.Exec(ctx, `
		UPDATE series SET youtube_playlist_id = 'PLtestmain0001', sync_enabled = true, sync_next_at = now() + interval '1 hour' WHERE id = '`+testSeries+`';
		INSERT INTO series (id, title, slug, category_id, youtube_playlist_id)
		VALUES ('`+byHand+`', 'سلسلة يدوية', 's2', '`+testCategory+`', NULL),
		       ('`+stopped+`', 'سلسلة من غير مزامنة', 's3', '`+testCategory+`', 'PLtestmain0002');
	`); err != nil {
		t.Fatalf("an imported series: %v", err)
	}

	if err := m.Migrate(PublicSiteSchemaVersion); err != nil {
		t.Fatalf("down to 0003: %v", err)
	}
	for table, want := range map[string]string{"public_items": viewBefore, "items": itemsBefore, "series": seriesBefore} {
		if after := columnsOf(t, ctx, pool, table); after != want {
			t.Errorf("%s after going back = %s\nwant %s", table, after, want)
		}
	}
	if err := pool.QueryRow(ctx, `SELECT bool_or(locally_edited) FROM items`).Scan(&edited); err != nil || edited {
		t.Errorf("locally_edited after going back = %t, %v", edited, err)
	}
	if err := m.Up(); err != nil {
		t.Fatalf("up again: %v", err)
	}
	// The sync of an imported series is due, and nobody else's was switched on.
	var due string
	if err := pool.QueryRow(ctx, `SELECT string_agg(id::text, ',') FROM series WHERE sync_enabled OR sync_next_at IS NOT NULL`).Scan(&due); err != nil {
		t.Fatal(err)
	}
	if due != testSeries {
		t.Errorf("series with a sync after going back and up = %s, want %s", due, testSeries)
	}
	var overdue bool
	if err := pool.QueryRow(ctx, `SELECT sync_enabled AND sync_next_at <= now() AND youtube_playlist_id = 'PLtestmain0001' FROM series WHERE id = '`+testSeries+`'`).
		Scan(&overdue); err != nil || !overdue {
		t.Errorf("the imported series is synced again: %t, %v", overdue, err)
	}
}

// TestYouTubeSchemaRules holds every rule of data-model.md: what fits is taken
// and what does not is refused.
func TestYouTubeSchemaRules(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	if _, err := pool.Exec(ctx, `
		INSERT INTO accounts (id, normalized_email, email, role, status, display_name)
		VALUES ('`+testAccount+`', 'yt@example.com', 'yt@example.com', 'ADMIN', 'ACTIVE', 'Test');
		INSERT INTO categories (id, name, slug) VALUES ('`+testCategory+`', 'علم', 'علم');
		INSERT INTO series (id, title, slug, category_id) VALUES ('`+testSeries+`', 'سلسلة', 'سلسلة', '`+testCategory+`');
		INSERT INTO items (id, series_id, number, title, recorded_at, video_source, youtube_video_id)
		VALUES ('`+testLesson+`', '`+testSeries+`', 1, 'درس', '2026-12-14', 'youtube', 'abcdefghijk');
	`); err != nil {
		t.Fatal(err)
	}

	// Each statement runs in a transaction of its own that is rolled back, so
	// none depends on another.
	taken := func(name, statement string) {
		t.Run("takes "+name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, statement); err != nil {
				t.Errorf("refused: %v", err)
			}
		})
	}
	refused := func(name, statement, constraint string) {
		t.Run("refuses "+name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, statement); err == nil || !strings.Contains(err.Error(), constraint) {
				t.Errorf("error = %v, want %s", err, constraint)
			}
		})
	}
	series := func(set string) string { return `UPDATE series SET ` + set + ` WHERE id = '` + testSeries + `'` }
	const list = `youtube_playlist_id = 'PLtestmain0001'`

	taken("a synced series", series(list+`, sync_enabled = true, sync_next_at = now(), sync_from_end = true`))
	taken("a series with the sync off", series(list))
	refused("a sync without a playlist", series(`sync_enabled = true`), "series_sync_needs_playlist")
	refused("a due time with the sync off", series(list+`, sync_next_at = now()`), "series_sync_next_needs_sync")
	refused("a short playlist id", series(`youtube_playlist_id = 'PLshort'`), "series_playlist_id_format")
	refused("a playlist id with a space", series(`youtube_playlist_id = 'PL test main 0001'`), "series_playlist_id_format")
	refused("a claim without an end", series(`sync_claim = gen_random_uuid()`), "series_sync_claim_has_end")
	refused("a problem without a time", series(`sync_problem = 'quota'`), "series_sync_problem_since")
	refused("an unknown problem", series(`sync_problem = 'x', sync_failed_at = now()`), "series_sync_problem_known")
	another := `; INSERT INTO series (title, slug, category_id, youtube_playlist_id, deleted_at, deleted_by) VALUES ('س', 's2', '` + testCategory + `', 'PLtestmain0001', `
	refused("one playlist in two series", series(list)+another+`NULL, NULL)`, "series_playlist_live")
	taken("the playlist of a deleted series", series(list)+another+`now(), '`+testAccount+`')`)

	item := func(set string) string { return `UPDATE items SET ` + set + ` WHERE id = '` + testLesson + `'` }
	taken("a gone video", item(`review_reason = 'video_gone', video_gone = true`))
	refused("an unknown review reason", item(`review_reason = 'x'`), "items_review_reason_known")
	refused("a gone video on a lesson without one", item(`video_gone = true, video_source = 'none', youtube_video_id = NULL`), "items_video_gone_needs_video")

	row := func(columns, values string) string {
		return `INSERT INTO series_videos (series_id, youtube_video_id, "position", ` + columns + `) VALUES ('` + testSeries + `', 'abcdefghijk', 0, ` + values + `)`
	}
	taken("a handled video", row("handled", "true"))
	taken("a left out video with a title", row("handled, left_out, title", "false, 'live', 'درس تجريبي'"))
	refused("neither handled nor left out", row("handled", "false"), "series_videos_handled_or_left_out")
	refused("handled and left out", row("handled, left_out", "true, 'live'"), "series_videos_handled_or_left_out")
	refused("an unknown reason", row("handled, left_out", "false, 'repeated'"), "series_videos_left_out_known")
	refused("a title on a handled video", row("handled, title", "true, 'x'"), "series_videos_title_only_left_out")
	refused("gone but never missing", row("handled, gone", "true, true"), "series_videos_gone_was_missing")
	refused("one video twice", row("handled", "true")+"; "+row("handled", "true"), "series_videos_pkey")

	video := func(columns, values string) string {
		return `INSERT INTO youtube_videos (youtube_video_id, ` + columns + `) VALUES ('abcdefghijk', ` + values + `)`
	}
	taken("a video that is gone", video("gone, missing_since", "true, now()"))
	refused("a length of zero", video("duration_sec", "0"), "youtube_videos_duration_positive")
	refused("a gone video with a length", video("gone, missing_since, duration_sec", "true, now(), 5"), "youtube_videos_gone_was_missing")
	refused("a bad video id", `INSERT INTO youtube_videos (youtube_video_id) VALUES ('short')`, "youtube_videos_id_format")

	live := func(set string) string { return `UPDATE youtube_live SET ` + set }
	taken("a stream", live(`video_id = 'abcdefghijk', title = 'x', started_at = now(), viewers = 3, embeddable = true`))
	refused("half a stream", live(`video_id = 'abcdefghijk'`), "youtube_live_stream_whole")
	refused("viewers without a stream", live(`viewers = 3`), "youtube_live_stream_whole")
	refused("half a channel", live(`channel_id = 'UC'`), "youtube_live_channel_whole")
	refused("eleven waiting streams", live(`waiting_video_ids = array_fill('abcdefghijk'::text, ARRAY[11])`), "youtube_live_waiting_few")
	refused("a problem without a time", live(`problem = 'quota'`), "youtube_live_problem_since")
	refused("a second row", `INSERT INTO youtube_live (id) VALUES (2)`, "youtube_live_one_row")

	manual := func(platform, url, id, showAs string) string {
		return `INSERT INTO live_overrides (platform, url, youtube_video_id, show_as, started_by, ends_at)
			VALUES ('` + platform + `', '` + url + `', ` + id + `, '` + showAs + `', '` + testAccount + `', now() + interval '6 hours')`
	}
	telegram := manual("telegram", "https://t.me/x", "NULL", "card")
	taken("a card for Telegram", telegram)
	taken("a player for Facebook", manual("facebook", "https://www.facebook.com/x", "NULL", "player"))
	refused("a player for Telegram", manual("telegram", "https://t.me/x", "NULL", "player"), "live_overrides_show_as_known")
	refused("a YouTube stream without its id", manual("youtube", "https://youtu.be/x", "NULL", "player"), "live_overrides_youtube_id")
	refused("http", manual("other", "http://example.com", "NULL", "card"), "live_overrides_url_https")
	refused("an unknown platform", manual("x", "https://example.com", "NULL", "card"), "live_overrides_platform_known")
	refused("two at once", telegram+"; "+telegram, "live_overrides_one_on")
	taken("one after another", telegram+"; UPDATE live_overrides SET stopped_at = now(); "+telegram)

	promo := func(link, from, to string) string {
		return `INSERT INTO promos (title, link, starts_on, ends_on) VALUES ('إعلان تجريبي', '` + link + `', '` + from + `', '` + to + `')`
	}
	for _, link := range []string{"/", "/series/x", "https://example.com/a?b=c"} {
		taken("the link "+link, promo(link, "2026-12-01", "2026-12-01"))
	}
	for _, link := range []string{"javascript:alert(1)", "//example.com", `/\example.com`, "http://example.com", "series/x", "https://", "/a b"} {
		refused("the link "+link, promo(link, "2026-12-01", "2026-12-01"), "promos_link_safe")
	}
	refused("an end before the start", promo("/", "2026-12-02", "2026-12-01"), "promos_days_in_order")

	if got := columnsOf(t, ctx, pool, "public_promos"); got != "id uuid,title text,subtitle text,image_asset_id uuid,link text,"+
		"button_label text,starts_on date,ends_on date,created_at timestamp with time zone" {
		t.Errorf("public_promos = %s", got)
	}
}
