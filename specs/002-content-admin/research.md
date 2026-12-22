# Research: Content Admin (002)

Inventory taken on 2026-12-20 from `main` at `78c4989` (001 merged). Constitution III: adapt what
001 kept, add only what M2 needs.

## R1. Where the content code lives

- **Decision**: a new backend package `internal/content` (categories, item types, series, items,
  attachments, restore and purge) and `internal/settings` (site settings, admins list), each with
  its own store, service and tests, and HTTP handlers in `internal/httpapi/content_handlers.go` and
  `settings_handlers.go`. Same layering as `identity` and `media`.
- **Rationale**: matches the module list in `ARCHITECTURE.md` §3 (`content`, `settings`); keeps the
  media pipeline generic.
- **Alternatives**: put lessons inside `media` — rejected (media is file handling, not content).

## R2. Files: reuse the media pipeline, add audio, PDF and cover kinds

Today `media_asset_kind` is `VIDEO, RESOURCE, LAB_MATERIAL, PREVIEW, THUMBNAIL`, visibility is
`PROTECTED, PUBLIC_PREVIEW`, and every upload goes to one private bucket through upload intents
(single and multipart), content sniffing, scan and validation.

- **Decision**:
  - Replace the kinds with `VIDEO` (kept for 005), `AUDIO`, `DOCUMENT` (PDF only), `IMAGE` (covers)
    and `THUMBNAIL` (kept for 005); drop `RESOURCE`, `LAB_MATERIAL`, `PREVIEW` and their limits
    (they were Gradex lesson buckets). Allowed types: AUDIO `audio/mpeg`; DOCUMENT
    `application/pdf`; IMAGE `image/jpeg`, `image/png`, `image/webp`.
  - Limits (`[PROPOSAL]` in the spec): AUDIO 500 MB, DOCUMENT 50 MB, IMAGE 5 MB; multipart above
    the existing threshold, which also gives resumable uploads (SC-002).
  - Visibility becomes `PRIVATE` and `PUBLIC`. Uploads land in the private bucket; after sniffing,
    validation and (for AUDIO) an ffprobe duration read, the existing copy job copies the object to
    a **public bucket** under a random key (`media/<uuid>/<uuid>.<ext>`) and marks the version
    ready. Public URLs are `PUBLIC_MEDIA_BASE_URL + key` (R2 custom domain in production, MinIO
    public bucket locally). The key appears only in admin responses until the owner is published
    (FR-014).
  - Assets are bound with the neutral `owner_kind`/`owner_id` from 001: `series_cover`,
    `series_matn`, `item_audio`, `item_attachment`.
- **Rationale**: no unvalidated file is ever public; published files are plain public objects that
  a CDN caches (`BR-C6`, PRD §7); no new service.
- **Alternatives**: one public bucket for everything (unvalidated files public) — rejected;
  presigned GET redirects — rejected (`BR-C6`, and defeats CDN caching).

## R3. Audio duration

- **Decision**: the existing `processor_ffmpeg.go` gets an `ffprobe` duration read for AUDIO; the
  duration is stored on the asset version and copied to the item's `duration_sec` when attached.
  An MP3 whose probe fails is `FAILED` with a reason, and can be retried.

## R4. Content tables

- **Decision**: new migration `0002_content.up.sql` / `.down.sql` creating `categories`,
  `item_types` (seeded with محاضرة، موعظة، خطبة), `series`, `items` (lessons and standalone items in
  one table, as in `ARCHITECTURE.md` §4), `item_attachments`; plus `site_settings` (one row) and
  `admin_entries`. See data-model.md.
- One `items` table keeps one editor, one publish rule and one search index later (spec 003).
- Every table has `version int` for optimistic concurrency (FR-010): updates send
  `If-Match: <version>`; a mismatch returns 409 `EDIT_CONFLICT`.

## R5. Slugs

- **Decision**: `slugify(arabic)`: NFC, strip tashkeel and tatweel, map Arabic-Indic digits to
  Western, collapse whitespace and punctuation to `-`, keep Arabic letters, trim to 80 characters;
  unique per kind (series, standalone items) and per series for lessons are addressed by number, so
  lessons do not need slugs. On a clash append `-2`, `-3`. Admins can edit.
- **Rationale**: readable Arabic URLs (`/series/شرح-كتاب-التوحيد`), as most Arabic sites do; Next.js
  and browsers percent-encode them transparently.

## R6. YouTube links

- **Decision**: parse `youtube.com/watch?v=`, `youtu.be/`, `/shorts/`, `/live/`, `/embed/`,
  `m.youtube.com`, `music.youtube.com`, with or without `www` and extra query parameters; accept
  only an 11-character id `[A-Za-z0-9_-]{11}`; store the id. No network call (FR-007); spec 004 adds
  the embeddability check.

## R7. Soft delete, restore and purge

- **Decision**: `deleted_at` on every content table; deleting a series sets the same `deleted_at`
  on its items (one statement, one audit entry with the count); restore clears both. A daily job on
  the existing asynq queue purges rows deleted more than 30 days ago and retires their assets
  (FR-009). Unique constraints are partial (`WHERE deleted_at IS NULL`).

## R8. Admins list

- **Decision**: `admin_entries(email citext unique, status active|pending, added_by, added_at)`.
  - Adding: count of entries < 4 (checked in one transaction with a row lock on `site_settings`);
    the entry is always `pending`, whether or not an account with that email exists.
  - When the owner of a pending email completes a password reset (the emailed link), the identity
    service promotes the account and marks the entry active, in the same transaction. Nothing else
    promotes. Changed on 2026-12-22 after the review: the first plan promoted at sign-up, at sign-in
    and at once for an existing account, which could make a password that somebody else chose an
    admin's (review-notes.md, "The review of 2026-12-22").
  - Removing: refuse self and the last `active` entry; demote the account to `STUDENT`, revoke its
    admin capability on the next request (role is read per request in 001's principal).
  - Bootstrap: `bootstrap-admin` also writes Ahmed's entry as `active`.
- **Rationale**: `BR-A6`; no invitation email (`BR-T1`).

## R9. Site settings

- **Decision**: `site_settings` single row (id = 1) with the identity and channel fields; `GET
  /api/v1/site-settings` is public (only public fields), `PUT /api/v1/admin/site-settings` is admin.
  The web app reads settings on the server per request with a 60-second revalidation, falling back to
  `src/config/site.ts` defaults (FR-017, SC-007).
- `about_text` starts empty (constitution VI).

## R10. Bulk audio matching

- **Decision**: matching runs in the browser: take the last run of digits (Arabic-Indic `٠-٩`,
  Persian `۰-۹`, or Western) in the file name without extension, as an integer; match to the lesson
  with that number. Show four states per file: matched, will replace, unmatched, conflict (two files
  → one lesson). Upload confirmed rows with at most 3 in parallel, each through the normal upload
  flow, then attach. (SC-003 measured on a fixture of 40 names.)

## R11. Frontend

- Admin screens under `frontend/src/app/admin/`: `series/page.tsx` (list), `series/new`,
  `series/[id]/page.tsx` (AdminContent), `series/[id]/bulk-audio`, `lectures/` (standalone list and
  editor; reached from the السلاسل والدروس sidebar item through a tab), `taxonomy/` (علوم and
  types), `trash/` (restore list), `settings/` (AdminSettings tabs).
- Data fetching: server components call the API with the session cookie (pattern of
  `lib/identity/require-admin.ts`); mutations through small client components using `lib/api/http.ts`.
- Uploads: no upload client survived 001 in the frontend, so a new `useUpload` hook over the kept
  upload-intent and multipart endpoints, using `XMLHttpRequest` for progress, 3 parallel parts, and
  resume from the parts the API reports as done.
- Sidebar: no new items; السلاسل والدروس opens the series list with tabs سلاسل · مواد مفردة · علوم ·
  المحذوفات.

## R12. Carried 001 items

- Delete the orphan comments (FR-024); add `--fail-under 85` logic to the Lighthouse step; the
  styleguide's wide sections get `overflow-x: auto` (FR-025). It gets review pictures but no baseline,
  as in 001: it is a development page.

## Deferred

- Public display, players, search: 003. YouTube import/sync and embeddability: 004. R2 video: 005.
- Students list and schedule CRUD: later slices.
