# Data Model: Public Site

Migration `0003_public_site` (0003 is free on `main`, A2). It adds one table, four columns to
`site_settings`, search columns, one function, one extension and two views. It changes no existing value.

With it, `internal/db/schema.go` gains `PublicSiteSchemaVersion = 3` and a table list with `schedule_entries`, and the version
that the API and the worker ask for, and the newest one they serve, both become 3. Two tests hold the old numbers and change
with it: `TestSchemaVersionRange` (`internal/db/schema_test.go`) and `TestRequiredSchemaVersionIsTheContentSchema`
(`cmd/api/main_test.go`).

## Views: what is public

The only way the public code reads content (research R1).

### `public_series`

`series` where `state = 'published' AND deleted_at IS NULL`.

Columns: `id, title, slug, description, category_id, cover_asset_id, matn_asset_id, status, award_type,
published_at, updated_at, search_title, search_text`.

### `public_items`

`items` left-joined to `public_series`, where the item is published and not deleted, **and** it is standalone or
its series is in `public_series`.

Columns: `id, series_id, number, item_type_id, category_id` (the item's own, or its series'), `title, slug,
description, recorded_at, duration_sec, video_source, youtube_video_id, audio_asset_id, published_at, updated_at,
search_title, search_text`.

Neither view has `state`, `hidden_reason`, `version`, `deleted_at`, `created_by`, `updated_by`, `locally_edited` or
the playlist columns. Files are joined from `media_asset_versions` by id, reading `public_key`, `content_type`,
`size_bytes` and `duration_sec` where `state = 'READY'`. Attachments are joined through `public_items`.

Visibility table, checked row by row in the sweep (research R2):

| Series | Lesson draft | Lesson published | Lesson hidden | Lesson deleted |
|---|---|---|---|---|
| draft | no | **no** | no | no |
| published | no | **yes** | no | no |
| hidden | no | **no** | no | no |
| deleted | no | **no** | no | no |

A standalone item is public only when published and not deleted.

## Derived values

All from the views, never from 002's admin counts.

| Value | Definition |
|---|---|
| `lesson_count` | number of `public_items` of the series |
| `total_duration_sec` | sum of durations, or null when any public lesson has none (Q13) |
| `last_lesson_on` | greatest `recorded_at` of the public lessons (`BR-C10`) |
| "listed" | a public series with `lesson_count > 0`. Lists, tiles, hero, search and site map use listed series; the series page itself opens for any public series |
| order "latest update" | `last_lesson_on` desc, then `published_at` desc, then `id` |
| order of latest lessons and lectures | `recorded_at` desc, then `published_at` desc, then `id` |
| previous / next | the public lesson with the nearest smaller / greater `number` |
| علم counts | listed series, and public standalone items, of the علم; a علم with neither is not returned |

## Search columns

On `series` and `items`, generated and stored:

- `search_title = arabic_normalize(title)`
- `search_text = arabic_normalize(title || ' ' || description)`, with a `gin_trgm_ops` index

`arabic_normalize(text) → text` is `IMMUTABLE`, `STRICT`, with explicit character ranges (research R6).
Extension: `pg_trgm`.

## `schedule_entries`

| Column | Type | Rules |
|---|---|---|
| `id` | uuid | primary key |
| `weekday` | smallint | 1 = Saturday … 7 = Friday |
| `time_text` | text | 1–40 characters, for example «بعد المغرب» |
| `title` | text | 1–200 characters, always typed by the admin |
| `series_id` | uuid, null | → `series`, `ON DELETE SET NULL` |
| `note` | text | up to 120 characters, default empty, for example «كل أسبوع» |
| `sort_order` | integer | order within a day |
| `active` | boolean | default true; false = not public |
| `notice` | text, null | 1–300 characters |
| `notice_until` | date, null | last Cairo day the notice shows |
| `cancelled` | boolean | default false; true needs a notice |
| `version` | integer | ≥ 1, conflict check as in 002 |
| `created_by`, `updated_by`, `created_at`, `updated_at` | | as in 002 |

Checks: `(notice IS NULL) = (notice_until IS NULL)`; `NOT cancelled OR notice IS NOT NULL`.

Life of a notice: set → shows while `today(Cairo) <= notice_until` → stops by itself. The row keeps the old notice
until the admin clears it or writes a new one; the public data leaves it out.

Public order: `weekday, sort_order, created_at`. Deleting removes the row and writes an audit event. Audit module:
`SETTINGS`; actions `SCHEDULE_ENTRY_CREATED`, `_UPDATED`, `_DELETED`, `SCHEDULE_REORDERED`.

## `site_settings`: new columns

| Column | Type | Default | Shown |
|---|---|---|---|
| `mosque_name` | text, 0–200 | empty | schedule, about, home week list, lesson line |
| `mosque_address` | text, 0–300 | empty | schedule, about |
| `mosque_map_url` | text, null | null | button «الخريطة» on the schedule and about. `https://` only |
| `sheikh_role_line` | text, 0–200 | empty | under the name on about |

All start empty and are filled by an admin (Q6). An empty one is not shown, and neither is its label or button; the mosque
card is not shown when all three mosque fields are empty. The migration writes no value into them. `about_text` exists since
002, stays empty until an admin writes it, and its section is hidden until then (Q14).

## On the visitor's device

Never sent to the server (FR-021).

| Key | Value |
|---|---|
| `alshimy.listening.v1` | `{[itemId]: {s: seriesId or null, p: seconds, d: duration, done: boolean, at: time}}`, at most 500, oldest removed first |
| `alshimy.player.v1` | `{id: itemId}`: what the small player held |
| `alshimy.speed.v1` | one of 0.75, 1, 1.25, 1.5, 1.75, 2 |

States of a lesson on the device: not started → started (position over 10 s) → heard (95%, the end, or marked by
hand) → not heard (mark taken back; the position is cleared). The same names map to `playback_progress` in 007.

## Down migration

Drops the views, the search columns and indexes, the function, the extension, `schedule_entries` and the four
settings columns. As in 002, it is refused in production.
