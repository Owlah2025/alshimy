# Data Model: Content Admin (002)

Migration `backend/internal/db/migrations/0002_content.up.sql` (+ `.down.sql`). All new tables have
`id uuid`, `created_at`, `updated_at`, `version int not null default 1` (FR-010) and, for content,
`deleted_at` (FR-009). Unique constraints on content are partial: `WHERE deleted_at IS NULL`.

## Content

| Table | Fields | Rules |
|---|---|---|
| `categories` (علوم) | `name text`, `slug text`, `sort_order int` | unique `slug`; delete refused while a series or standalone item uses it (FR-001) |
| `item_types` | `name text`, `slug text`, `sort_order int` | seeded محاضرة (`lecture`), موعظة (`admonition`), خطبة (`sermon`); delete refused while used (FR-002) |
| `series` | `title`, `slug`, `description`, `category_id → categories`, `cover_asset_id?`, `matn_asset_id?`, `status ongoing\|completed`, `award_type none\|certificate\|ijazah`, `state draft\|published\|hidden`, `hidden_reason?`, `youtube_playlist_id?` (null until 004), `sync_enabled bool default false`, `last_synced_at?`, `deleted_at?` | unique `slug`; `published_at` set on first publish |
| `items` | `series_id?`, `number int?`, `item_type_id?`, `category_id?`, `title`, `slug?`, `description`, `recorded_at date`, `duration_sec int?`, `video_source youtube\|r2\|none`, `youtube_video_id?`, `video_asset_id?` (005), `audio_asset_id?`, `state`, `hidden_reason manual\|removed_from_youtube`, `locally_edited bool default false` (004), `deleted_at?` | see checks below |
| `item_attachments` | `item_id → items`, `asset_id → media_assets`, `title`, `sort_order` | PDF only (asset kind `DOCUMENT`) |

**`items` checks**

- Lesson: `series_id` set ⇒ `number` set, `item_type_id` and `category_id` null; unique
  `(series_id, number)`.
- Standalone: `series_id` null ⇒ `item_type_id`, `category_id`, `slug` set, `number` null; unique
  `slug` among standalone items.
- `video_source = 'youtube'` ⇔ `youtube_video_id ~ '^[A-Za-z0-9_-]{11}$'`.
- `video_source = 'r2'` is refused by the API until spec 005 (no DB check, so the
  value itself needs no migration; the public film of 005 does, `0005`).
- `state = 'published'` ⇒ (`video_source <> 'none'` or `audio_asset_id` not null) — enforced in the
  service and by a DB check (FR-006).
- `state = 'hidden'` ⇔ `hidden_reason` not null.

**State transitions** (series and items): `draft → published`, `published ↔ hidden`,
`hidden → draft`, `any → deleted` (soft), `deleted → previous state` (restore within 30 days).

## Media changes (in the same migration)

| Change | Detail |
|---|---|
| `media_asset_kind` | becomes `VIDEO, AUDIO, DOCUMENT, IMAGE, THUMBNAIL` (old `RESOURCE`, `LAB_MATERIAL`, `PREVIEW` dropped; no rows exist) |
| `media_asset_visibility` | becomes `PRIVATE, PUBLIC`; `media_assets_preview_visibility` check dropped |
| `media_asset_versions` | add `duration_sec int?`, `public_key text?` (the public-bucket key once copied), `original_filename text?` (the name on the admin's device, shown in the editor; a label only) |
| `media_assets` | add `files_deleted_at`: a file that is replaced, removed or purged is retired (`retired_at`); its stored objects are deleted 30 days later and that is recorded here. A finished upload nobody attached is retired the same way |
| `media_assets.owner_kind` | values used: `series_cover`, `series_matn`, `item_audio`, `item_attachment` |

## Settings and admins

| Table | Fields | Rules |
|---|---|---|
| `site_settings` | `id smallint primary key check (id = 1)`, `site_name`, `sheikh_name`, `sheikh_short_name`, `mosque_line`, `about_text` (empty by default), `youtube_url?`, `facebook_url?`, `telegram_url?`, `telegram_bot_url?`, `version`, `updated_by?` | one row, created by the migration with the 001 defaults and an empty `about_text`; URLs must be `https://` |
| `admin_entries` | `email citext unique`, `status active\|pending`, `account_id? → accounts`, `added_by → accounts`, `added_at` | at most 4 rows (checked under a lock on `site_settings`); never fewer than 1 `active`; `pending` becomes `active` only when the owner sets a new password from the emailed link (FR-018) |

## Audit

`audit_module` gains `CONTENT` and `SETTINGS`. The action names follow the log's own format
(upper case): `CATEGORY_*` and `ITEM_TYPE_*` (`CREATED|UPDATED|REORDERED|DELETED`),
`SERIES_CREATED|UPDATED|PUBLISHED|HIDDEN|UNPUBLISHED|DELETED|RESTORED`, the same set for `LESSON_*`
and for `ITEM_*` (standalone), `ATTACHMENT_CREATED|UPDATED|REORDERED|DELETED`, `ASSET_ATTACHED`
(recorded on the file, beside the event of the record that took it), `CONTENT_PURGED` (by the
system), `SETTINGS_UPDATED`, `ADMIN_ADDED|ACTIVATED|REMOVED` (FR-019). Each edit records the old and
new value of every changed field; long text is only named.
