# HTTP API added by 003

Base path `/api/v1`. JSON; errors as problem+json with the kept codes. The builder adds every route to the frozen
list of `specs/001-foundation-shell/contracts/http-api.md`, and classifies the public ones as anonymous in the
authorization matrix.

## Public reads

For anyone, `GET` only, no cookies read, no session looked up. Rules for all of them:

- They read content only through `public_series` and `public_items` (FR-001).
- Each has a case in the visibility sweep. The sweep takes every `GET` route outside `/api/v1/admin/`, not only the ones
  listed here; its exceptions are `/healthz`, `/readyz`, `/session` and `/session/bootstrap` (FR-006, research R2).
- `Cache-Control: no-store` (FR-004), except `/site-settings`, unchanged from 002.
- A record that is draft, hidden, deleted or unknown answers the same 404 `NOT_FOUND` body, whatever the reason.
- No response has a field named `state`, `hidden_reason`, `version`, `deleted_at`, `created_by` or `updated_by`.
- Unknown filter values give an empty list for a slug that does not exist and the default for an unknown `sort` or
  `order`. `page` must be a whole number from 1 to the last page, else 404; page 1 of an empty list is 200.
- Lists answer `{data, total, page, page_size}`.

| Method and path | Purpose | Answer |
|---|---|---|
| `GET /home` | everything on `/` in one call | `hero`, `ongoing_series` (4), `latest` (5), `week`, `categories` |
| `GET /series?category=&status=ongoing\|completed&sort=latest\|title&page=` | listed series, 50 a page | list of *series card* |
| `GET /series/:slug` | series header | *series card* plus `description`, `matn` (*file*), `share_image_url`, `first_number` |
| `GET /series/:slug/lessons?order=number\|newest&page=` | public lessons, 50 a page; `around=<number>` instead of `page` gives the page that holds that lesson, for the list beside the player | list of *lesson row* |
| `GET /series/:slug/index` | id and number of every public lesson, for the listening marks (research R8) | `data: [{id, number}]` |
| `GET /series/:slug/lessons/:number` | one lesson | *item* plus `series` (*series card*), `previous`, `next` (*lesson row* or null) |
| `GET /lectures?type=&category=&page=` | public standalone items, 50 a page | list of *lecture row*, plus `types` and `categories` that have public items |
| `GET /lectures/:slug` | one standalone item | *item* plus `slug`, `type`, `category` |
| `GET /categories` | علوم with public content, in the admins' order | `data: [{name, slug, series_count, item_count}]` |
| `GET /categories/:slug` | one علم | `name`, `slug`, `series_count`, `item_count`, `series` (*series card*) and `lectures` (*lecture row*), the first 50 of each; 404 when it has no public content |
| `GET /schedule` | mosque and week | `mosque`, `notices: [text]`, `entries` |
| `GET /about` | about page | `about_text`, `sheikh_role_line`, `mosque`; each null when empty |
| `GET /search?q=` | grouped results | `query`, `series: {total, data}` (10), `lessons: {total, data}` (30) |
| `GET /items/:id/playback` | what the small player needs, and the check of FR-005 | `id`, `series_id` (null for a standalone item), `title`, `subtitle` (the series, or the type), `url` (the page's path, escaped), `audio` (*file*, or null while the lesson has no sound), `duration_sec`; 404 when not public |
| `GET /sitemap` | addresses for the site map | `data: [{path, updated_at}]` |

`GET /site-settings` (002) gains `mosque_name` (null when empty), for the line under a lesson. It still leaves
out the biography, which `GET /about` carries, so that no other page downloads it.

`GET /search`: `q` is trimmed and at most 100 characters; fewer than 2 letters after normalising → 200 with empty
groups. Limit per network, 429 `RATE_LIMITED` with `Retry-After` (research R7).

### Shapes

```text
file         {url, content_type, size_bytes}
category     {name, slug}
series card  {id, title, slug, category, status, award_type, lesson_count, total_duration_sec|null,
              last_lesson_on|null}
lesson row   {id, number, title, recorded_at, duration_sec|null, has_video, has_audio}
lecture row  {id, slug, title, type: {name, slug}, category, recorded_at, duration_sec|null,
              has_video, has_audio}
item         {id, title, description, recorded_at, duration_sec|null,
              video: {source: "youtube", youtube_id} | null,
              audio: file | null,
              attachments: [{title, ...file}],
              share_image_url|null, updated_at}
hero         {kind: "series", series: series card + description + first_number}
             | {kind: "none"}                      -- 004 adds "live" and "promo"
latest row   lesson row or lecture row + {kind: "lesson"|"lecture", series: {title, slug}|null}
entry        {weekday, time_text, title, note, series: {slug, category}|null,
              notice|null, cancelled}
mosque       {name|null, address|null, map_url|null}, or null when all three are empty
```

Dates are `YYYY-MM-DD`. `has_video` is true only for a source this version can play, so an R2 video counts from 005.
`award_type` is a label; it promises no exam (Q12). A series search result adds `matching_lessons`.

## Admin: schedule

Under `/admin`, capability `ADMIN_OPERATIONS`, with the kept origin, CSRF, `If-Match` and audit rules of 002. A student
gets 403 `ROLE_LACKS_CAPABILITY`, a signed-out caller 401.

| Method and path | Purpose |
|---|---|
| `GET /admin/schedule` | all entries, active or not; each says whether its series is public now |
| `POST /admin/schedule` | create |
| `PATCH /admin/schedule/:id` | edit any field, set or clear the notice (409 `EDIT_CONFLICT`) |
| `DELETE /admin/schedule/:id` | delete for good (409 `EDIT_CONFLICT`) |
| `POST /admin/schedule/order` | `{ids}`: the whole order; a missing or extra id answers 409 |

An entry answers `{id, weekday, time_text, title, series: {id, title, public}|null, note, active, notice|null,
notice_until|null, notice_ended, cancelled, version}`. A request sends the same fields with `series_id` for the series; a
field left out keeps its value. A newly chosen series must be public; the one an entry already has may stay.

A refused field is a 422 with `#/<field>` and `REQUIRED`, `INVALID_VALUE`, `TOO_LONG` or `UNKNOWN_REFERENCE`.

`GET` and `PUT /admin/site-settings` (002) gain `mosque_name`, `mosque_address`, `mosque_map_url`,
`sheikh_role_line`. All four may be empty. A `PUT` without one of them keeps its stored value, so that 002's form goes on
working until it sends them (T089).

## Changed behaviour in 002's code

The public copy of an AUDIO file is stored with `Content-Disposition: attachment` and the cleaned upload name
(research R10). PDFs and pictures are unchanged and still open in the browser.
