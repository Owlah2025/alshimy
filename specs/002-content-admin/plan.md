# Implementation Plan: Content Admin

**Branch**: `002-content-admin` | **Date**: 2026-12-20 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/002-content-admin/spec.md`

## Summary

Add the content model (علوم, item types, series, lessons and standalone items in one `items` table,
PDF attachments) with soft delete, restore and optimistic concurrency; adapt the kept media pipeline
to AUDIO, DOCUMENT and IMAGE uploads that are validated privately and then copied to a public bucket;
add site settings and the admins list (max 4) and make the web app read identity from settings; build
the admin screens from the AdminContent and AdminSettings artboards. Research: [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.26.x; TypeScript 5, Node 22 (unchanged from 001)

**Primary Dependencies**: Gin, pgx, asynq, AWS S3 SDK (R2/MinIO), ffmpeg/ffprobe (already in the
worker image); Next.js 15, Tailwind, Radix, lucide-react — none added

**Storage**: PostgreSQL 16 (migration `0002_content`); private bucket (existing) + public bucket
(new config `S3_PUBLIC_BUCKET`, `PUBLIC_MEDIA_BASE_URL`)

**Testing**: `go test` unit and `-tags=integration`; Node test runner; Playwright e2e, axe, visual
baselines (001 harness)

**Target Platform**: unchanged

**Project Type**: web application (Go API + worker, Next.js)

**Performance Goals**: admin lists render < 1 s for 1 000 items; uploads saturate the admin's uplink
(multipart, 3 parallel parts); Lighthouse ≥ 85 on `/` and `/admin` enforced in CI (FR-024)

**Constraints**: tokens only; Arabic RTL; no new dependency or service; no generated religious text
(about text empty; fixtures only in tests)

**Scale/Scope**: ~600 lessons and ~200 standalone items at launch; 4 admins

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Product docs**: ✅ traces to PRD §5.2, §5.7, M2; BR-C1–C12, G5–G7, A6. `[PROPOSAL]` items
  named in the spec. `ARCHITECTURE.md` §4 is updated to the media-asset and `admin_entries` design
  (doc task).
- **II. Prototype**: ✅ AdminContent and AdminSettings named; undrawn screens listed as design
  decisions with the pattern they follow; harness pages listed in contracts/ui-routes.md.
- **III. Gradex reuse**: ✅ media upload intents, multipart, sniffing, scan, validation, copy job,
  ffmpeg processor, audit, capability middleware, asynq reused; Gradex-only kinds and limits deleted.
- **IV. Arabic RTL and accessibility**: ✅ Arabic slugs, Arabic-Indic digits in matching, axe on new
  pages, light/dark.
- **V. Security**: ✅ every route capability-checked and swept in tests (student 403, signed-out 401);
  files validated before public copy; admins limit and last-admin rule enforced in one transaction;
  demotion takes effect per request.
- **VI. Religious content integrity**: ✅ `about_text` empty; no seeded content in migrations except
  the three item-type names; prototype sample series only in test fixtures.
- **VII. Traceability and tests**: ✅ each FR mapped in tasks; required journeys: series with audio,
  bulk audio, admins list.
- **VIII. Simple, reusable**: ✅ identity in `site_settings`; no tenancy.

**Post-design re-check**: ✅. One schema change to existing media enums (kinds, visibility) is safe
because no asset rows exist before 002.

## Project Structure

### Documentation (this feature)

```text
specs/002-content-admin/
├── plan.md, research.md, data-model.md, quickstart.md
├── contracts/http-api.md, contracts/ui-routes.md
├── checklists/requirements.md
└── tasks.md
```

### Source Code

```text
backend/
├── internal/content/      (new: store, service, slug, youtube, purge job, tests)
├── internal/settings/     (new: site settings, admins list, tests)
├── internal/media/        (adapt: kinds, limits, visibility, public copy, ffprobe duration)
├── internal/identity/     (adapt: promote a pending admin at the end of a password reset)
├── internal/storage/      (adapt: public bucket client, public URL)
├── internal/httpapi/      (new: content_handlers.go, settings_handlers.go; router + route test)
├── internal/db/migrations/0002_content.{up,down}.sql
└── cmd/bootstrap-admin    (adapt: write the admin entry)

frontend/src/
├── app/admin/series/…, app/admin/items/…, app/admin/settings/…
├── components/admin/      (series-table, series-editor, lesson-panel, source-segmented,
│                           upload-field, bulk-audio, taxonomy-lists, trash-list,
│                           settings-tabs, admins-list)
├── lib/api/content.ts, lib/api/settings.ts, lib/upload/ (useUpload, bulk matching)
└── config/site.ts         (defaults only; values come from GET /site-settings)
```

**Structure Decision**: new packages beside `identity` and `media`; admin UI in
`components/admin`.

## Implementation phases

1. **Schema and media**: migration 0002; media kinds, limits, visibility, public bucket copy, ffprobe
   duration; compose and env for the public bucket.
2. **Content service + API**: categories, types, series, items, attachments, state rules, swap,
   conflicts, soft delete/restore/purge, audit; route sweep tests.
3. **Settings + admins**: service, API, identity hook, bootstrap; web app reads settings.
4. **Admin UI**: series list and editor (AdminContent), uploads, standalone items, taxonomy, trash,
   settings (AdminSettings).
5. **Bulk audio**: matcher (pure function + tests), matching screen, parallel uploads.
6. **Carried items**: Gradex comments, Lighthouse threshold, styleguide overflow.
7. **Review package**: screenshots, design decisions, docs (`ARCHITECTURE.md` §4, PRD notes),
   quickstart run.

## Complexity Tracking

No constitution violations.
