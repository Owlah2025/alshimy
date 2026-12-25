//go:build integration

package db

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	testFilm      = "f1000000-0000-0000-0000-000000000001"
	testFilmTwo   = "f1000000-0000-0000-0000-000000000002"
	testSound     = "50000000-0000-0000-0000-000000000001"
	testSoundKey  = "media/" + testSound + "/" + testSound + ".mp3"
	testFolder    = "media/" + testFilm + "/hls/0123456789abcdef01234567"
	testFilmBytes = "sha256_hex = repeat('a', 64)"
)

// filmRow stores an upload of a film whose bytes were checked, in the state
// PROCESSING, with everything that READY asks for except its address.
func filmRow(id, visibility string) string {
	return `
		INSERT INTO media_assets (id, kind, owner_account_id, visibility)
		VALUES ('` + id + `', 'VIDEO', '` + testAccount + `', '` + visibility + `');
		INSERT INTO media_asset_versions (id, logical_asset_id, kind, storage_object_key, storage_object_version, content_type, size_bytes)
		VALUES ('` + id + `', '` + id + `', 'VIDEO', 'source/` + id + `', 'v1', 'video/mp4', 1000);
		INSERT INTO upload_intents (asset_version_id, expected_object_key, expected_content_type, expected_size_bytes, max_size_bytes, expires_at)
		VALUES ('` + id + `', 'source/` + id + `', 'video/mp4', 1000, 5000, now() + interval '1 day');
		INSERT INTO validation_attempts (id, asset_version_id, attempt_number, work_id, storage_object_version, outcome, validator_identity,
			profile, declared_content_type, verified_size_bytes, max_size_bytes, sha256_hex)
		VALUES ('` + id + `', '` + id + `', 1, 'work-` + id + `', 'v1', 'PASSED', 'test', 'TRUSTED-ADMIN-UPLOAD-V1', 'video/mp4', 1000, 5000, repeat('a', 64));
		INSERT INTO processing_attempts (id, asset_version_id, operation_id, state, output_prefix, rendition_count, trusted_duration_ms)
		VALUES ('` + id + `', '` + id + `', 'try-` + id + `', 'SUCCEEDED', 'p', 1, 90499);
		UPDATE media_asset_versions SET state = 'QUARANTINED', ` + testFilmBytes + ` WHERE id = '` + id + `';
		UPDATE media_asset_versions SET state = 'VALIDATED', successful_validation_attempt_id = '` + id + `' WHERE id = '` + id + `';
		UPDATE media_asset_versions SET state = 'PROCESSING' WHERE id = '` + id + `';
	`
}

// filmReady makes the film READY with these columns beside its evidence.
func filmReady(id, columns string) string {
	return `UPDATE media_asset_versions SET state = 'READY', trusted_duration_ms = 90499, successful_processing_attempt_id = '` + id + `'` +
		columns + ` WHERE id = '` + id + `'; `
}

const (
	filmAddress = `, public_key = '` + testFolder + `/master.m3u8'`
	filmSound   = `, sound_key = '` + testFolder + `/sound.mp3', sound_size_bytes = 500`
)

func viewText(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var text string
	if err := pool.QueryRow(ctx, `SELECT pg_get_viewdef('public.public_items'::regclass)`).Scan(&text); err != nil {
		t.Fatal(err)
	}
	return text
}

// constraintsAndFunction is every rule of the tables that 0005 changes.
func constraintsAndFunction(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var text string
	if err := pool.QueryRow(ctx, `
		SELECT string_agg(conrelid::regclass || ' ' || conname || ' ' || pg_get_constraintdef(oid), E'\n' ORDER BY conrelid::regclass::text, conname)
		       || E'\n' || pg_get_functiondef('public.media_asset_versions_enforce_immutability'::regproc)
		  FROM pg_constraint
		 WHERE conrelid IN ('public.items'::regclass, 'public.media_assets'::regclass, 'public.media_asset_versions'::regclass, 'public.upload_intents'::regclass)
	`).Scan(&text); err != nil {
		t.Fatal(err)
	}
	return text
}

// rowsOf reads every row of the tables without the columns that 0005 adds.
func rowsOf(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var text string
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT string_agg((to_jsonb(i) - ARRAY['pending_video_asset_id', 'previous_youtube_video_id'])::text, E'\n' ORDER BY id) FROM items i)
		    || (SELECT string_agg((to_jsonb(a) - 'original_deleted_at')::text, E'\n' ORDER BY id) FROM media_assets a)
		    || (SELECT string_agg((to_jsonb(v) - ARRAY['sound_key', 'sound_size_bytes'])::text, E'\n' ORDER BY id) FROM media_asset_versions v)
	`).Scan(&text); err != nil {
		t.Fatal(err)
	}
	return text
}

func ownVideoContent(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, `
		INSERT INTO accounts (id, normalized_email, email, role, status, display_name)
		VALUES ('`+testAccount+`', 'film@example.com', 'film@example.com', 'ADMIN', 'ACTIVE', 'Test');
		INSERT INTO categories (id, name, slug) VALUES ('`+testCategory+`', 'علم', 'علم');
		INSERT INTO series (id, title, slug, category_id, state, published_at)
		VALUES ('`+testSeries+`', 'سلسلة', 'سلسلة', '`+testCategory+`', 'published', now());
		INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ('`+testSound+`', 'AUDIO', '`+testAccount+`', 'PUBLIC');
		INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version, content_type, size_bytes, duration_sec, public_key)
		VALUES ('`+testSound+`', '`+testSound+`', 'AUDIO', 'READY', 'source/sound', 'v1', 'audio/mpeg', 1000, 60, '`+testSoundKey+`');
		INSERT INTO items (id, series_id, number, title, recorded_at, video_source, youtube_video_id, state, published_at, version, updated_at)
		VALUES ('`+testLesson+`', '`+testSeries+`', 1, 'درس', '2026-12-14', 'youtube', 'abcdefghijk', 'published', now(), 7, '2026-01-02T03:04:05Z');
		INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, duration_sec, audio_asset_id, state, published_at)
		VALUES ('`+testSeries+`', 2, 'درس بصوت', '2026-12-14', 'youtube', 'abcdefghijk', 60, '`+testSound+`', 'published', now());
		INSERT INTO youtube_videos (youtube_video_id, duration_sec) VALUES ('abcdefghijk', 1800);
	`); err != nil {
		t.Fatalf("content: %v", err)
	}
}

// TestOwnVideoMigration moves a database with content through 0005, back, and
// up again.
func TestOwnVideoMigration(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Migrate(YouTubeSchemaVersion); err != nil {
		t.Fatalf("up to 0004: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	ownVideoContent(t, ctx, pool)

	view, columns := viewText(t, ctx, pool), columnsOf(t, ctx, pool, "public_items")
	rules, rows := constraintsAndFunction(t, ctx, pool), rowsOf(t, ctx, pool)
	tables := map[string]string{}
	for _, table := range []string{"items", "media_assets", "media_asset_versions", "upload_intents"} {
		tables[table] = columnsOf(t, ctx, pool, table)
	}

	up := func(when string) {
		t.Helper()
		if err := m.Migrate(OwnVideoSchemaVersion); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if got := columnsOf(t, ctx, pool, "public_items"); got != columns+",video_asset_id uuid" {
			t.Errorf("%s: public_items = %s\nwant %s and the film", when, got, columns)
		}
		if got := rowsOf(t, ctx, pool); got != rows {
			t.Errorf("%s changed a row:\n%s\nwant\n%s", when, got, rows)
		}
	}
	up("up")
	// The length of the sound wins, then the one of our film, then YouTube's.
	var lengths string
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, filmRow(testFilm, "PUBLIC")+filmReady(testFilm, filmAddress)+`
		UPDATE items SET video_source = 'r2', youtube_video_id = NULL, video_asset_id = '`+testFilm+`' WHERE number = 2;
		INSERT INTO items (series_id, number, title, recorded_at, video_source, video_asset_id, state, published_at)
		VALUES ('`+testSeries+`', 3, 'درس بفيديو من عندنا', '2026-12-14', 'r2', '`+testFilm+`', 'published', now())`); err != nil {
		t.Fatalf("lessons with a film: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT string_agg(number || '=' || duration_sec, ' ' ORDER BY number) FROM public_items`).Scan(&lengths); err != nil {
		t.Fatal(err)
	}
	if want := "1=1800 2=60 3=90"; lengths != want {
		t.Errorf("lengths = %s, want %s", lengths, want)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	// Nothing to do the second time.
	if err := m.Migrate(OwnVideoSchemaVersion); err == nil || err.Error() != "no change" {
		t.Errorf("up twice = %v, want no change", err)
	}

	if err := m.Migrate(YouTubeSchemaVersion); err != nil {
		t.Fatalf("down to 0004: %v", err)
	}
	if got := viewText(t, ctx, pool); got != view {
		t.Errorf("the view after going back:\n%s\nwant\n%s", got, view)
	}
	if got := constraintsAndFunction(t, ctx, pool); got != rules {
		t.Errorf("the rules after going back:\n%s\nwant\n%s", got, rules)
	}
	for table, want := range tables {
		if got := columnsOf(t, ctx, pool, table); got != want {
			t.Errorf("%s after going back = %s\nwant %s", table, got, want)
		}
	}
	if got := rowsOf(t, ctx, pool); got != rows {
		t.Errorf("going back changed a row:\n%s\nwant\n%s", got, rows)
	}
	up("up again")
}

// TestOwnVideoGoingBack: 0004 has no word for a film, so going back is refused
// while there is one. An upload that failed does not stand in the way, neither
// of going back nor of coming again.
func TestOwnVideoGoingBack(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Migrate(OwnVideoSchemaVersion); err != nil {
		t.Fatalf("up: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	ownVideoContent(t, ctx, pool)
	down, err := os.ReadFile("migrations/0005_ownvideo.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	set := `UPDATE items SET `
	lesson := ` WHERE id = '` + testLesson + `'; `
	for name, test := range map[string]struct{ state, want string }{
		"a lesson with a film": {
			filmRow(testFilm, "PUBLIC") + filmReady(testFilm, filmAddress) + set + `video_source = 'r2', youtube_video_id = NULL, video_asset_id = '` + testFilm + `'` + lesson,
			"would take the films of lessons away"},
		"a lesson whose film is on its way": {
			filmRow(testFilm, "PUBLIC") + set + `pending_video_asset_id = '` + testFilm + `'` + lesson, "would take the films of lessons away"},
		"a film that no lesson has any more": {
			filmRow(testFilm, "PUBLIC") + filmReady(testFilm, filmAddress), "would forget the public addresses of films"},
	} {
		t.Run(name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, test.state); err != nil {
				t.Fatalf("the state before: %v", err)
			}
			if _, err := tx.Exec(ctx, string(down)); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("going back = %v, want %q", err, test.want)
			}
		})
	}

	if _, err := pool.Exec(ctx, filmRow(testFilm, "PUBLIC")+
		`UPDATE media_asset_versions SET state = 'PROCESS_FAILED', last_failure_category = 'VIDEO_SOUND' WHERE id = '`+testFilm+`'; `+
		filmRow(testFilmTwo, "PUBLIC")+
		`UPDATE media_asset_versions SET processing_stage = 'STORING', processing_progress_percent = 50, processing_updated_at = now(), processing_attempt_token = 'x'
		  WHERE id = '`+testFilmTwo+`'`); err != nil {
		t.Fatalf("uploads that did not become films: %v", err)
	}
	if err := m.Migrate(YouTubeSchemaVersion); err != nil {
		t.Fatalf("down to 0004: %v", err)
	}
	read := func(query, want string) {
		t.Helper()
		var got string
		if err := pool.QueryRow(ctx, query).Scan(&got); err != nil || got != want {
			t.Errorf("%s = %q, %v, want %q", query, got, err, want)
		}
	}
	const visibility = `SELECT string_agg(DISTINCT visibility::text, ',') FROM media_assets WHERE kind = 'VIDEO'`
	read(visibility, "PRIVATE")
	read(`SELECT string_agg(COALESCE(last_failure_category, processing_stage), ',' ORDER BY id) FROM media_asset_versions WHERE kind = 'VIDEO'`,
		"INVALID_MEDIA,TRANSCODING")
	if err := m.Migrate(OwnVideoSchemaVersion); err != nil {
		t.Fatalf("up again: %v", err)
	}
	read(visibility, "PUBLIC")
}

// TestOwnVideoSchemaRules holds every rule of data-model.md: what fits is taken
// and what does not is refused.
func TestOwnVideoSchemaRules(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	ownVideoContent(t, ctx, pool)
	if _, err := pool.Exec(ctx, filmRow(testFilm, "PUBLIC")+filmRow(testFilmTwo, "PUBLIC")); err != nil {
		t.Fatalf("two films: %v", err)
	}

	// Each statement runs in a transaction of its own that is rolled back, so
	// none depends on another.
	run := func(statement string) error {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = tx.Exec(ctx, statement)
		return err
	}
	taken := func(name, statement string) {
		t.Run("takes "+name, func(t *testing.T) {
			if err := run(statement); err != nil {
				t.Errorf("refused: %v", err)
			}
		})
	}
	refused := func(name, statement, why string) {
		t.Run("refuses "+name, func(t *testing.T) {
			if err := run(statement); err == nil || !strings.Contains(err.Error(), why) {
				t.Errorf("error = %v, want %s", err, why)
			}
		})
	}
	ready := filmReady(testFilm, filmAddress+filmSound)
	lesson := func(set string) string { return `UPDATE items SET ` + set + ` WHERE id = '` + testLesson + `'; ` }
	const own = `video_source = 'r2', youtube_video_id = NULL, video_asset_id = '` + testFilm + `'`

	taken("a lesson with a film", ready+lesson(own))
	taken("a lesson with a film and the link it had", ready+lesson(own+`, previous_youtube_video_id = 'abcdefghijk'`))
	taken("a lesson with a film and the next one", ready+lesson(own+`, pending_video_asset_id = '`+testFilmTwo+`'`))
	taken("a YouTube lesson whose film is on its way", lesson(`pending_video_asset_id = '`+testFilm+`'`))
	refused("our source without a film", lesson(`video_source = 'r2', youtube_video_id = NULL`), "items_own_video")
	refused("a film with YouTube as the source", ready+lesson(`video_asset_id = '`+testFilm+`'`), "items_own_video")
	refused("a film with no source", ready+lesson(`video_source = 'none', youtube_video_id = NULL, state = 'draft', video_asset_id = '`+testFilm+`'`), "items_own_video")
	refused("the same film twice", ready+lesson(own+`, pending_video_asset_id = '`+testFilm+`'`), "items_own_video_is_not_pending")
	refused("an old link without a film", lesson(`previous_youtube_video_id = 'abcdefghijk'`), "items_previous_youtube_beside_own_video")
	refused("an old link of another length", ready+lesson(own+`, previous_youtube_video_id = 'short'`), "items_previous_youtube_beside_own_video")
	refused("a film that does not exist", lesson(`pending_video_asset_id = gen_random_uuid()`), "items_pending_video_asset_id_fkey")

	asset := func(set, id string) string { return `UPDATE media_assets SET ` + set + ` WHERE id = '` + id + `'; ` }
	taken("a film whose original is gone", asset(`original_deleted_at = now()`, testFilm))
	refused("a sound whose original is gone", asset(`original_deleted_at = now()`, testSound), "media_assets_original_deleted_only_of_a_film")
	refused("a private film", asset(`visibility = 'PRIVATE'`, testFilm), "media_assets_visibility_by_kind")

	version := func(set string) string {
		return `UPDATE media_asset_versions SET ` + set + ` WHERE id = '` + testFilm + `'; `
	}
	taken("a film with its sound", ready)
	taken("a film without a sound", filmReady(testFilm, filmAddress))
	refused("a film without an address", filmReady(testFilm, ""), "without an address in its own folder")
	refused("an address in the folder of another film",
		filmReady(testFilm, `, public_key = 'media/`+testFilmTwo+`/hls/0123456789abcdef01234567/master.m3u8'`), "without an address in its own folder")
	for name, key := range map[string]string{
		"one file":           "media/" + testFilm + "/" + testFilm + ".mp3",
		"a level":            testFolder + "/720p/playlist.m3u8",
		"a short folder":     "media/" + testFilm + "/hls/0123/master.m3u8",
		"capital letters":    "media/" + testFilm + "/hls/0123456789ABCDEF01234567/master.m3u8",
		"a step out of it":   "media/" + testFilm + "/hls/../master.m3u8",
		"a private position": "hls/" + testFilm + "/hls/0123456789abcdef01234567/master.m3u8",
	} {
		refused("as the address of a film "+name, filmReady(testFilm, `, public_key = '`+key+`'`), "media_asset_versions_public_key_format")
	}
	refused("the address of a film for a sound", `INSERT INTO media_asset_versions (logical_asset_id, kind, storage_object_key, storage_object_version, content_type, size_bytes, public_key)
		VALUES ('`+testSound+`', 'AUDIO', 'source/x', 'v1', 'audio/mpeg', 1, 'media/`+testSound+`/hls/0123456789abcdef01234567/master.m3u8')`, "media_asset_versions_public_key_format")
	refused("an address before READY", version(`public_key = '`+testFolder+`/master.m3u8'`), "only when it becomes READY")

	refused("a sound of another folder", filmReady(testFilm, filmAddress+`, sound_key = 'media/`+testFilm+`/hls/abcdefabcdefabcdefabcdef/sound.mp3', sound_size_bytes = 5`), "media_asset_versions_sound_beside_its_film")
	refused("a sound with another name", filmReady(testFilm, filmAddress+`, sound_key = '`+testFolder+`/master.m3u8', sound_size_bytes = 5`), "media_asset_versions_sound_beside_its_film")
	refused("a sound without a size", filmReady(testFilm, filmAddress+`, sound_key = '`+testFolder+`/sound.mp3'`), "media_asset_versions_sound_has_a_size")
	refused("an empty sound", filmReady(testFilm, filmAddress+`, sound_key = '`+testFolder+`/sound.mp3', sound_size_bytes = 0`), "media_asset_versions_sound_has_a_size")
	refused("a size without a sound", filmReady(testFilm, filmAddress+`, sound_size_bytes = 5`), "media_asset_versions_sound_has_a_size")
	refused("a sound before READY", version(`sound_key = '`+testFolder+`/sound.mp3', sound_size_bytes = 5`), "only when it becomes READY")
	refused("the sound of a PDF", `
		INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ('d0000000-0000-0000-0000-000000000001', 'DOCUMENT', '`+testAccount+`', 'PUBLIC');
		INSERT INTO media_asset_versions (logical_asset_id, kind, storage_object_key, storage_object_version, content_type, size_bytes, public_key, sound_key, sound_size_bytes)
		VALUES ('d0000000-0000-0000-0000-000000000001', 'DOCUMENT', 'source/pdf', 'v1', 'application/pdf', 1, 'media/`+testSound+`/`+testFilm+`.pdf', 'media/`+testSound+`/`+testFilm+`.pdf', 5)`,
		"media_asset_versions_sound_beside_its_film")

	refused("a film that plays before it is whole", version(`state = 'PLAYABLE'`), "invalid media asset version state transition")
	refused("a film that was taken away meanwhile", asset(`retired_at = now()`, testFilm)+ready, "is retired and cannot become READY")
	refused("a film whose length nobody measured", `UPDATE media_asset_versions SET state = 'READY', successful_processing_attempt_id = '`+testFilm+`'`+filmAddress+` WHERE id = '`+testFilm+`'`, "lacks successful trusted processing evidence")

	for _, stage := range []string{"CHECKING", "TRANSCODING", "STORING", "PACKAGING"} {
		taken("the stage "+stage, version(`processing_stage = '`+stage+`', processing_progress_percent = 1, processing_updated_at = now(), processing_attempt_token = 'x'`))
	}
	refused("an unknown stage", version(`processing_stage = 'COPYING', processing_progress_percent = 1, processing_updated_at = now(), processing_attempt_token = 'x'`), "media_asset_versions_processing_stage_known")
	for _, reason := range []string{"INVALID_MEDIA", "PUBLISH_FAILED", "VIDEO_FORMAT", "VIDEO_TOO_LONG", "VIDEO_TOO_BIG", "VIDEO_NO_PICTURE", "VIDEO_SOUND", "VIDEO_STALLED", "ORIGINAL_CHANGED"} {
		taken("the reason "+reason, version(`state = 'PROCESS_FAILED', last_failure_category = '`+reason+`'`))
	}
	refused("an unknown reason", version(`state = 'PROCESS_FAILED', last_failure_category = 'VIDEO_UGLY'`), "media_asset_versions_failure_category_known")
	taken("the time of the last part", `UPDATE upload_intents SET last_part_at = now()`)

	// A MOV is checked like an MP4; no other type of film is.
	of := func(contentType string) string {
		const id = "f1000000-0000-0000-0000-000000000003"
		return strings.ReplaceAll(filmRow(id, "PUBLIC"), "video/mp4", contentType)
	}
	taken("a MOV", of("video/quicktime"))
	refused("a WebM", of("video/webm"), "outside the D-088 trusted-validation profile")
}
