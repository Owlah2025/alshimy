//go:build integration

package db

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// TestContentSchema holds 0002_content to specs/002-content-admin/data-model.md:
// the content tables exist, the items checks refuse what the rules forbid, and
// site_settings is one row with an empty about text (constitution VI).
func TestContentSchema(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}
	if got := publicTables(t, pool); strings.Join(got, ",") != strings.Join(AllTables(), ",") {
		t.Fatalf("tables = %v\nwant %v", got, AllTables())
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()

	t.Run("site settings is one row with an empty about text", func(t *testing.T) {
		var count int
		var about, siteName string
		if err := pool.QueryRow(ctx, `SELECT count(*), min(about_text), min(site_name) FROM site_settings`).Scan(&count, &about, &siteName); err != nil {
			t.Fatal(err)
		}
		if count != 1 || about != "" || siteName == "" {
			t.Fatalf("site_settings rows=%d about=%q name=%q", count, about, siteName)
		}
		assertStatementFails(t, pool, ctx, `INSERT INTO site_settings (id, site_name, sheikh_name, sheikh_short_name, mosque_line) VALUES (2, 'a', 'b', 'c', 'd')`)
		assertStatementFails(t, pool, ctx, `UPDATE site_settings SET youtube_url = 'http://youtube.com/x' WHERE id = 1`)
	})

	t.Run("the three default item types are seeded", func(t *testing.T) {
		var slugs string
		if err := pool.QueryRow(ctx, `SELECT string_agg(slug, ',' ORDER BY sort_order) FROM item_types`).Scan(&slugs); err != nil {
			t.Fatal(err)
		}
		if slugs != "lecture,admonition,sermon" {
			t.Fatalf("item types = %q", slugs)
		}
	})

	var categoryID, seriesID, typeID string
	if err := pool.QueryRow(ctx, `INSERT INTO categories (name, slug) VALUES ('فقه', 'فقه') RETURNING id::text`).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO series (title, slug, category_id) VALUES ('سلسلة', 'سلسلة', $1) RETURNING id::text`, categoryID).Scan(&seriesID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM item_types WHERE slug = 'lecture'`).Scan(&typeID); err != nil {
		t.Fatal(err)
	}
	lesson := func(number int) string {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO items (series_id, number, title, recorded_at) VALUES ($1, $2, 'درس', '2026-12-14') RETURNING id::text`, seriesID, number).Scan(&id); err != nil {
			t.Fatalf("lesson %d: %v", number, err)
		}
		return id
	}

	t.Run("lesson versus standalone", func(t *testing.T) {
		lesson(1)
		// A lesson needs a number and may not carry a type or علم.
		assertStatementFails(t, pool, ctx, `INSERT INTO items (series_id, title, recorded_at) VALUES ($1, 'x', '2026-12-14')`, seriesID)
		assertStatementFails(t, pool, ctx, `INSERT INTO items (series_id, number, item_type_id, title, recorded_at) VALUES ($1, 9, $2, 'x', '2026-12-14')`, seriesID, typeID)
		// A standalone item needs a type, a علم and a slug, and no number.
		assertStatementFails(t, pool, ctx, `INSERT INTO items (item_type_id, title, recorded_at, slug) VALUES ($1, 'x', '2026-12-14', 'x')`, typeID)
		assertStatementFails(t, pool, ctx, `INSERT INTO items (item_type_id, category_id, title, recorded_at) VALUES ($1, $2, 'x', '2026-12-14')`, typeID, categoryID)
		assertStatementFails(t, pool, ctx, `INSERT INTO items (item_type_id, category_id, number, slug, title, recorded_at) VALUES ($1, $2, 3, 's', 'x', '2026-12-14')`, typeID, categoryID)
		if _, err := pool.Exec(ctx, `INSERT INTO items (item_type_id, category_id, slug, title, recorded_at) VALUES ($1, $2, 'محاضرة-1', 'x', '2026-12-14')`, typeID, categoryID); err != nil {
			t.Fatalf("a valid standalone item was refused: %v", err)
		}
		assertStatementFails(t, pool, ctx, `INSERT INTO items (item_type_id, category_id, slug, title, recorded_at) VALUES ($1, $2, 'محاضرة-1', 'y', '2026-12-14')`, typeID, categoryID)
	})

	t.Run("lesson numbers are unique per series and swappable", func(t *testing.T) {
		a, b := lesson(2), lesson(3)
		assertStatementFails(t, pool, ctx, `INSERT INTO items (series_id, number, title, recorded_at) VALUES ($1, 2, 'x', '2026-12-14')`, seriesID)
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		for _, statement := range []string{
			`SET CONSTRAINTS items_lesson_number_unique DEFERRED`,
			`UPDATE items SET number = 3 WHERE id = '` + a + `'`,
			`UPDATE items SET number = 2 WHERE id = '` + b + `'`,
		} {
			if _, err := tx.Exec(ctx, statement); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("swap: %v", err)
		}
		// A delete always records who deleted it.
		if _, err := pool.Exec(ctx, `UPDATE items SET deleted_at = now(), deleted_by = NULL WHERE id = $1`, a); err == nil {
			t.Fatal("deleted_at without deleted_by was accepted")
		}
	})

	t.Run("YouTube video id format", func(t *testing.T) {
		id := lesson(10)
		assertStatementFails(t, pool, ctx, `UPDATE items SET video_source = 'youtube' WHERE id = $1`, id)
		assertStatementFails(t, pool, ctx, `UPDATE items SET video_source = 'youtube', youtube_video_id = 'too-short' WHERE id = $1`, id)
		assertStatementFails(t, pool, ctx, `UPDATE items SET youtube_video_id = 'dQw4w9WgXcQ' WHERE id = $1`, id)
		if _, err := pool.Exec(ctx, `UPDATE items SET video_source = 'youtube', youtube_video_id = 'dQw4w9WgXcQ' WHERE id = $1`, id); err != nil {
			t.Fatalf("a valid YouTube id was refused: %v", err)
		}
	})

	t.Run("publishing needs a playable medium (BR-C3)", func(t *testing.T) {
		id := lesson(11)
		assertStatementFails(t, pool, ctx, `UPDATE items SET state = 'published', published_at = now() WHERE id = $1`, id)
		if _, err := pool.Exec(ctx, `UPDATE items SET video_source = 'youtube', youtube_video_id = 'dQw4w9WgXcQ', state = 'published', published_at = now() WHERE id = $1`, id); err != nil {
			t.Fatalf("publishing with a video was refused: %v", err)
		}
	})

	t.Run("a hidden item keeps its reason", func(t *testing.T) {
		id := lesson(12)
		assertStatementFails(t, pool, ctx, `UPDATE items SET state = 'hidden', published_at = now() WHERE id = $1`, id)
		assertStatementFails(t, pool, ctx, `UPDATE items SET hidden_reason = 'manual' WHERE id = $1`, id)
		assertStatementFails(t, pool, ctx, `UPDATE items SET state = 'hidden', hidden_reason = 'other', published_at = now() WHERE id = $1`, id)
		if _, err := pool.Exec(ctx, `UPDATE items SET state = 'hidden', hidden_reason = 'manual', published_at = now() WHERE id = $1`, id); err != nil {
			t.Fatalf("a hidden item with its reason was refused: %v", err)
		}
	})

	t.Run("the admins list holds at most four entries", func(t *testing.T) {
		for i, email := range []string{"a@example.com", "b@example.com", "c@example.com", "d@example.com"} {
			if _, err := pool.Exec(ctx, `INSERT INTO admin_entries (email, status) VALUES ($1, 'pending')`, email); err != nil {
				t.Fatalf("entry %d: %v", i+1, err)
			}
		}
		assertStatementFails(t, pool, ctx, `INSERT INTO admin_entries (email, status) VALUES ('e@example.com', 'pending')`)
		assertStatementFails(t, pool, ctx, `UPDATE admin_entries SET email = 'A@example.com' WHERE email = 'a@example.com'`)
		assertStatementFails(t, pool, ctx, `UPDATE admin_entries SET status = 'active' WHERE email = 'a@example.com'`)
	})

	t.Run("a role changes only through the admins list", func(t *testing.T) {
		var accountID string
		if err := pool.QueryRow(ctx, `INSERT INTO accounts (normalized_email, email, role, status, display_name)
			VALUES ('role@example.com', 'role@example.com', 'STUDENT', 'ACTIVE', 'Role') RETURNING id::text`).Scan(&accountID); err != nil {
			t.Fatal(err)
		}
		assertStatementFails(t, pool, ctx, `UPDATE accounts SET role = 'ADMIN' WHERE id = $1`, accountID)
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT set_config('alshimy.admin_list_change', 'on', true)`); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE accounts SET role = 'ADMIN' WHERE id = $1`, accountID)
			return err
		})
		if err != nil {
			t.Fatalf("the admins-list path could not change a role: %v", err)
		}
		// The flag is transaction-local: the next statement is refused again.
		assertStatementFails(t, pool, ctx, `UPDATE accounts SET role = 'STUDENT' WHERE id = $1`, accountID)
	})

	t.Run("media kinds and visibility", func(t *testing.T) {
		var kinds, visibilities string
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT string_agg(enumlabel, ',' ORDER BY enumlabel) FROM pg_enum WHERE enumtypid = 'media_asset_kind'::regtype),
			(SELECT string_agg(enumlabel, ',' ORDER BY enumlabel) FROM pg_enum WHERE enumtypid = 'media_asset_visibility'::regtype)`).Scan(&kinds, &visibilities); err != nil {
			t.Fatal(err)
		}
		if kinds != "AUDIO,DOCUMENT,IMAGE,VIDEO,VOICE" || visibilities != "PRIVATE,PUBLIC" {
			t.Fatalf("kinds=%q visibilities=%q", kinds, visibilities)
		}
		var ownerID string
		if err := pool.QueryRow(ctx, `SELECT id::text FROM accounts LIMIT 1`).Scan(&ownerID); err != nil {
			t.Fatal(err)
		}
		assertStatementFails(t, pool, ctx, `INSERT INTO media_assets (kind, owner_account_id, visibility) VALUES ('AUDIO', $1, 'PRIVATE')`, ownerID)
		assertStatementFails(t, pool, ctx, `INSERT INTO media_assets (kind, owner_account_id, visibility) VALUES ('VIDEO', $1, 'PRIVATE')`, ownerID)
		assertStatementFails(t, pool, ctx, `INSERT INTO media_assets (kind, owner_account_id, visibility) VALUES ('VOICE', $1, 'PUBLIC')`, ownerID)
		for _, kind := range []string{"AUDIO", "DOCUMENT", "IMAGE", "VIDEO"} {
			if _, err := pool.Exec(ctx, `INSERT INTO media_assets (kind, owner_account_id, visibility) VALUES ($1::media_asset_kind, $2, 'PUBLIC')`, kind, ownerID); err != nil {
				t.Fatalf("a public %s asset was refused: %v", kind, err)
			}
		}
		var modules string
		if err := pool.QueryRow(ctx, `SELECT string_agg(enumlabel, ',' ORDER BY enumsortorder) FROM pg_enum WHERE enumtypid = 'audit_module'::regtype`).Scan(&modules); err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(modules, ",CONTENT,SETTINGS,QUESTIONS,EXAMS,STUDENTS") {
			t.Fatalf("audit modules = %q", modules)
		}
	})
}
