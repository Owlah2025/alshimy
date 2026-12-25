//go:build integration

package db

import (
	"context"
	"strings"
	"testing"
)

// The exact columns of the two public views. A column that is not here cannot
// reach a visitor, so adding one is a decision to publish it (FR-003).
var (
	publicSeriesColumns = []string{
		"id", "title", "slug", "description", "category_id", "cover_asset_id", "matn_asset_id",
		"status", "award_type", "published_at", "updated_at", "search_title", "search_text",
	}
	publicItemsColumns = []string{
		"id", "series_id", "number", "item_type_id", "category_id", "title", "slug", "description",
		"recorded_at", "duration_sec", "video_source", "youtube_video_id", "audio_asset_id",
		"published_at", "updated_at", "search_title", "search_text", "video_asset_id",
	}
)

// TestPublicSchema holds 0003_public_site to data-model.md: what the views
// show, how Arabic is normalized, what a schedule entry may hold, and that no
// mosque detail is written by a migration.
func TestPublicSchema(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()

	t.Run("the views show exactly these columns", func(t *testing.T) {
		for view, want := range map[string][]string{
			"public_series": publicSeriesColumns,
			"public_items":  publicItemsColumns,
		} {
			var got string
			if err := pool.QueryRow(ctx, `SELECT string_agg(column_name, ',' ORDER BY ordinal_position)
				FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1`, view).Scan(&got); err != nil {
				t.Fatalf("%s: %v", view, err)
			}
			if got != strings.Join(want, ",") {
				t.Errorf("%s columns = %s\nwant %s", view, got, strings.Join(want, ","))
			}
		}
	})

	t.Run("arabic_normalize gives one spelling", func(t *testing.T) {
		cases := []struct{ name, in, want string }{
			{"diacritics and taa marbuta", "الصَّلاةُ", "الصلاه"},
			{"hamza forms", "أحمد إلى آخر ٱلله", "احمد الي اخر الله"},
			{"alef maqsura", "مصطفى", "مصطفي"},
			{"tatweel", "آخِـرهِ", "اخره"},
			{"Arabic digits", "الدرس ٠٤ و۱۲", "الدرس 04 و12"},
			{"punctuation and spaces", "  شرح: (العدة)،  الدرس — الأول؟ ", "شرح العده الدرس الاول"},
			{"Latin letters", "ABC Def", "abc def"},
			{"invisible direction marks", "الد‏رس", "الدرس"},
			{"Quranic marks", "ٱلصَّلَوٰةَ ۖ", "الصلوه"},
			{"the whole line of research R6", "  الصَّلاةُ: إلى آخِـرهِ، الدرس ٠٤ — ABC ", "الصلاه الي اخره الدرس 04 abc"},
			{"nothing to keep", " ؟! ", ""},
		}
		for _, test := range cases {
			t.Run(test.name, func(t *testing.T) {
				var got, underC string
				if err := pool.QueryRow(ctx, `SELECT arabic_normalize($1), arabic_normalize($1::text COLLATE "C")`, test.in).Scan(&got, &underC); err != nil {
					t.Fatal(err)
				}
				if got != test.want {
					t.Errorf("arabic_normalize(%q) = %q, want %q", test.in, got, test.want)
				}
				if underC != test.want {
					t.Errorf(`under COLLATE "C" = %q, want %q`, underC, test.want)
				}
			})
		}
		var isNull bool
		if err := pool.QueryRow(ctx, `SELECT arabic_normalize(NULL) IS NULL`).Scan(&isNull); err != nil || !isNull {
			t.Errorf("arabic_normalize(NULL) is null = %t, %v", isNull, err)
		}
	})

	t.Run("a schedule entry", func(t *testing.T) {
		var id, note string
		var active, cancelled bool
		var version int
		if err := pool.QueryRow(ctx, `INSERT INTO schedule_entries (weekday, time_text, title)
			VALUES (1, 'بعد المغرب', 'درس') RETURNING id::text, note, active, cancelled, version`).Scan(&id, &note, &active, &cancelled, &version); err != nil {
			t.Fatalf("a plain entry was refused: %v", err)
		}
		if note != "" || !active || cancelled || version != 1 {
			t.Errorf("defaults = note %q, active %t, cancelled %t, version %d", note, active, cancelled, version)
		}
		if _, err := pool.Exec(ctx, `UPDATE schedule_entries SET notice = 'الدرس ملغي', notice_until = '2026-12-24', cancelled = true WHERE id = $1`, id); err != nil {
			t.Errorf("a notice with its end day was refused: %v", err)
		}
		for name, statement := range map[string]string{
			"weekday 0":               `INSERT INTO schedule_entries (weekday, time_text, title) VALUES (0, 'x', 'x')`,
			"weekday 8":               `INSERT INTO schedule_entries (weekday, time_text, title) VALUES (8, 'x', 'x')`,
			"blank time":              `INSERT INTO schedule_entries (weekday, time_text, title) VALUES (1, '  ', 'x')`,
			"long time":               `INSERT INTO schedule_entries (weekday, time_text, title) VALUES (1, repeat('x', 41), 'x')`,
			"blank title":             `INSERT INTO schedule_entries (weekday, time_text, title) VALUES (1, 'x', ' ')`,
			"long title":              `INSERT INTO schedule_entries (weekday, time_text, title) VALUES (1, 'x', repeat('x', 201))`,
			"long note":               `INSERT INTO schedule_entries (weekday, time_text, title, note) VALUES (1, 'x', 'x', repeat('x', 121))`,
			"long notice":             `INSERT INTO schedule_entries (weekday, time_text, title, notice, notice_until) VALUES (1, 'x', 'x', repeat('x', 301), '2026-12-24')`,
			"notice without an end":   `INSERT INTO schedule_entries (weekday, time_text, title, notice) VALUES (1, 'x', 'x', 'x')`,
			"end without a notice":    `INSERT INTO schedule_entries (weekday, time_text, title, notice_until) VALUES (1, 'x', 'x', '2026-12-24')`,
			"cancelled with no words": `INSERT INTO schedule_entries (weekday, time_text, title, cancelled) VALUES (1, 'x', 'x', true)`,
			"version 0":               `INSERT INTO schedule_entries (weekday, time_text, title, version) VALUES (1, 'x', 'x', 0)`,
			"an unknown series":       `INSERT INTO schedule_entries (weekday, time_text, title, series_id) VALUES (1, 'x', 'x', gen_random_uuid())`,
		} {
			t.Run(name, func(t *testing.T) { assertStatementFails(t, pool, ctx, statement) })
		}
	})

	t.Run("the site's own words start empty", func(t *testing.T) {
		var name, address, role, about string
		var mapURL *string
		if err := pool.QueryRow(ctx, `SELECT mosque_name, mosque_address, mosque_map_url, sheikh_role_line, about_text
			FROM site_settings WHERE id = 1`).Scan(&name, &address, &mapURL, &role, &about); err != nil {
			t.Fatal(err)
		}
		if name != "" || address != "" || mapURL != nil || role != "" || about != "" {
			t.Errorf("settings after migrating = %q, %q, %v, %q, %q; want all empty", name, address, mapURL, role, about)
		}
		for name, statement := range map[string]string{
			"http map link": `UPDATE site_settings SET mosque_map_url = 'http://maps.example.com/x' WHERE id = 1`,
			"long name":     `UPDATE site_settings SET mosque_name = repeat('x', 201) WHERE id = 1`,
			"long address":  `UPDATE site_settings SET mosque_address = repeat('x', 301) WHERE id = 1`,
			"long role":     `UPDATE site_settings SET sheikh_role_line = repeat('x', 201) WHERE id = 1`,
		} {
			t.Run(name, func(t *testing.T) { assertStatementFails(t, pool, ctx, statement) })
		}
	})
}

// TestPublicViewsVisibility is the table of data-model.md at the level of the
// views: a lesson needs a published, live series and its own published, live
// state.
func TestPublicViewsVisibility(t *testing.T) {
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
		VALUES ('a0000000-0000-0000-0000-000000000001', 'views@example.com', 'views@example.com', 'ADMIN', 'ACTIVE', 'Views');
		INSERT INTO categories (id, name, slug) VALUES ('ca000000-0000-0000-0000-000000000001', 'فقه', 'فقه');
		INSERT INTO series (title, slug, category_id, state, hidden_reason, published_at, deleted_at, deleted_by)
		SELECT 's-' || st, 's-' || st, 'ca000000-0000-0000-0000-000000000001',
		       CASE st WHEN 'deleted' THEN 'published' ELSE st END,
		       CASE st WHEN 'hidden' THEN 'manual' END,
		       now(),
		       CASE st WHEN 'deleted' THEN now() END,
		       CASE st WHEN 'deleted' THEN 'a0000000-0000-0000-0000-000000000001'::uuid END
		  FROM unnest(ARRAY['draft', 'published', 'hidden', 'deleted']) AS st;
		INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, state, hidden_reason, published_at, deleted_at, deleted_by)
		SELECT s.id, row_number() OVER (PARTITION BY s.id), s.title || '/' || st, '2026-12-14', 'youtube', 'abcdefghijk',
		       CASE st WHEN 'deleted' THEN 'published' ELSE st END,
		       CASE st WHEN 'hidden' THEN 'manual' END,
		       now(),
		       CASE st WHEN 'deleted' THEN now() END,
		       CASE st WHEN 'deleted' THEN 'a0000000-0000-0000-0000-000000000001'::uuid END
		  FROM series s, unnest(ARRAY['draft', 'published', 'hidden', 'deleted']) AS st;
		INSERT INTO items (item_type_id, category_id, slug, title, recorded_at, video_source, youtube_video_id, state, hidden_reason, published_at, deleted_at, deleted_by)
		SELECT (SELECT id FROM item_types WHERE slug = 'lecture'), 'ca000000-0000-0000-0000-000000000001', 'i-' || st, 'item/' || st,
		       '2026-12-14', 'youtube', 'abcdefghijk',
		       CASE st WHEN 'deleted' THEN 'published' ELSE st END,
		       CASE st WHEN 'hidden' THEN 'manual' END,
		       now(),
		       CASE st WHEN 'deleted' THEN now() END,
		       CASE st WHEN 'deleted' THEN 'a0000000-0000-0000-0000-000000000001'::uuid END
		  FROM unnest(ARRAY['draft', 'published', 'hidden', 'deleted']) AS st;
	`); err != nil {
		t.Fatalf("seeding every state: %v", err)
	}

	for view, want := range map[string]string{
		"public_series": "s-published",
		"public_items":  "item/published,s-published/published",
	} {
		var got string
		if err := pool.QueryRow(ctx, `SELECT string_agg(title, ',' ORDER BY title) FROM `+view).Scan(&got); err != nil {
			t.Fatalf("%s: %v", view, err)
		}
		if got != want {
			t.Errorf("%s shows %q, want %q", view, got, want)
		}
	}

	// A lesson has no علم of its own, so the view gives it its series' one.
	var withoutCategory int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public_items WHERE category_id IS NULL`).Scan(&withoutCategory); err != nil || withoutCategory != 0 {
		t.Errorf("public items without a علم = %d, %v", withoutCategory, err)
	}
}
