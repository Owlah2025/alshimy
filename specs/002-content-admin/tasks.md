---
description: "Task list for 002 Content Admin"
---

# Tasks: Content Admin

**Input**: Design documents from `/specs/002-content-admin/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md),
[data-model.md](data-model.md), [contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: requested (FR-019, FR-020, SC-003–SC-006). Tests come before the code they cover.

**Rules for the builder**: read the constitution, `docs/product/`, `design/README.md` and this
feature's documents first. UI tasks name their artboard: open its `.dc.html` for exact values. Tokens
only. No religious text anywhere except test fixtures copied from the prototype's sample data. Never
weaken a security or authorization check or its test. Commit small, Conventional Commits.

## Format: `[ID] [P?] [Story] Description`

---

## Phase 1: Setup

- [x] T001 Create branch `002-content-admin` from `main`; record baseline build/test results in `specs/002-content-admin/review-notes.md`
- [x] T002 Add the public bucket: `S3_PUBLIC_BUCKET` and `PUBLIC_MEDIA_BASE_URL` in `backend/internal/config/config.go` (required in production, defaults for development), `backend/.env.example`, and a MinIO init step in `backend/docker-compose.yml` that creates the bucket with anonymous read; document both in `docs/LOCAL_DEVELOPMENT.md`
- [x] T003 [P] Generate test fixtures with ffmpeg and commit them: silent MP3s of 3 s and 60 s, a non-MP3 file renamed `.mp3`, a 1-page PDF, a PNG cover, in `backend/internal/media/testdata/` and `frontend/e2e/fixtures/`

---

## Phase 2: Foundational (blocking)

- [x] T004 Write `backend/internal/db/migrations/0002_content.up.sql` and `.down.sql` per data-model.md: `categories`, `item_types` (seed محاضرة/lecture, موعظة/admonition, خطبة/sermon), `series`, `items` with all checks, `item_attachments`, `site_settings` (row 1 with the 001 defaults, empty `about_text`), `admin_entries`; media enum changes; `audit_module` values `CONTENT`, `SETTINGS`
- [x] T005 Extend `TestBaselineTables` (or add `TestContentSchema`) in `backend/internal/db/` to assert the new tables, the `items` checks (lesson vs standalone, YouTube id format, publish needs media, hidden reason) and the single `site_settings` row
- [x] T006 Adapt `backend/internal/media/types.go`, `service.go` (`allowedContentTypes`), `limits.go`: kinds `VIDEO, AUDIO, DOCUMENT, IMAGE, THUMBNAIL`, visibility `PRIVATE, PUBLIC`, limits AUDIO 500 MB, DOCUMENT 50 MB, IMAGE 5 MB; delete the `RESOURCE`, `LAB_MATERIAL`, `PREVIEW`, DOCX and per-lesson aggregate code and their tests
- [x] T007 [P] Add the public bucket to `backend/internal/storage/`: copy from the private bucket to `media/<uuid>/<uuid>.<ext>` in the public bucket, and `PublicURL(key)`
- [x] T008 In `backend/internal/media/`, only after the existing malware scan (when a scanner is configured, as today), sniffing and validation succeed for AUDIO, DOCUMENT and IMAGE, run the copy job to the public bucket, store `public_key`, mark the version ready; failures go to `FAILED` with a retryable reason
- [x] T009 Add an `ffprobe` duration read for AUDIO in `backend/internal/media/processor_ffmpeg.go`; store `duration_sec` on the version; an unreadable MP3 fails with reason `AUDIO_UNREADABLE`
- [x] T010 Media tests for T006–T009 in `backend/internal/media/` (MP3 accepted, renamed non-MP3 refused by content, size limits, no public copy before scan and validation pass, public copy, duration), and that the kept multipart cleanup removes abandoned uploads of the new kinds and never attaches them (FR-015); integration tag against MinIO
- [x] T011 [P] Add `backend/internal/content/slug.go` (research R5) and `youtube.go` (R6) with table tests (diacritics, tatweel, Arabic-Indic digits, clashes; every YouTube link form, bad ids, non-YouTube hosts)
- [x] T012 Move the kept upload endpoints under `/api/v1/admin/uploads/...` with a `kind` field (contracts/http-api.md) in `backend/internal/httpapi/media_handlers.go`; keep `CONTENT_MANAGEMENT` + admin role checks
- [x] T013 Make the authorization sweep in `backend/internal/httpapi/authorization_test.go` cover every route under `/api/v1/admin/` automatically: student → 403 `ROLE_LACKS_CAPABILITY`, no session → 401 (FR-020); update the frozen route list test

**Checkpoint**: migrations apply; media accepts audio, PDF and images and publishes them to the public bucket; build and tests green.

---

## Phase 3: User Story 1 — a series with audio lessons (P1) 🎯 MVP

**Independent Test**: quickstart.md §1, §2.

### Tests

- [x] T014 [P] [US1] Integration tests in `backend/internal/content/service_integration_test.go`: علم CRUD and in-use refusal; series create/edit/publish; lesson number unique per series; publish refused without media (422 `NO_PLAYABLE_MEDIA`); audio attach copies duration; 409 `EDIT_CONFLICT` on a stale version; one audit event per write naming the admin
- [x] T015 [P] [US1] `frontend/e2e/admin-series.spec.ts`: as admin create a علم, a series, three lessons, upload the 3 s MP3 to each, publish; publishing an empty lesson shows the refusal

### Implementation

- [x] T016 [US1] `backend/internal/content/` store and service for categories (create, rename, order, delete-if-unused) and series (create, edit, state changes, `published_at`)
- [x] T017 [US1] Lessons in the same service: create in a series, edit, number uniqueness, state changes with the publish rule, attach/replace/remove audio (owner `item_audio`, duration copied)
- [x] T018 [US1] `backend/internal/httpapi/content_handlers.go`: categories, series, lessons, item state routes from contracts/http-api.md with `If-Match` handling; register in `router.go`
- [x] T019 [P] [US1] `frontend/src/lib/api/content.ts` typed client and `frontend/src/lib/upload/use-upload.ts` (intent → single or multipart with 3 parallel parts, progress, resume from done parts, retry, status polling until ready), with `upload.test.ts` proving that a dropped part resumes without re-sending finished parts (SC-002)
- [x] T020 [P] [US1] `frontend/src/components/admin/upload-field.tsx`: file name, size, progress bar, ready / failed + retry states — artboard AdminContent (R2 box styles)
- [x] T021 [US1] `frontend/src/app/admin/series/page.tsx` + `components/admin/series-table.tsx`: tabs سلاسل · مواد مفردة · علوم · المحذوفات, series table with filters and إضافة سلسلة — AdminImport table pattern (design decision)
- [x] T022 [US1] `frontend/src/app/admin/series/new/page.tsx` series form (title, علم, description, status, award type) — AdminContent side-panel field styles (design decision)
- [x] T023 [US1] `frontend/src/app/admin/series/[id]/page.tsx` + `components/admin/series-editor.tsx` — artboard AdminContent: breadcrumb, title, status/award/sync badges, actions (رفع ملفات صوت بالجملة, اختبار السلسلة disabled with a "متاح مع الاختبارات" hint, إضافة درس), lessons table (#, الدرس, الفيديو, الصوت, النشر) with selection
- [x] T024 [US1] `frontend/src/components/admin/lesson-panel.tsx` — artboard AdminContent: number, title, source segmented, audio field, date, publish select, حفظ الدرس; conflict message on 409
- [x] T025 [US1] علوم list in the علوم tab: `frontend/src/components/admin/taxonomy-lists.tsx` (create, rename, drag or arrow reorder, delete with the in-use count)

**Checkpoint**: an admin creates a series with audio lessons (the milestone's done-when).

---

## Phase 4: User Story 2 — video links, documents, hide, delete (P1)

**Independent Test**: spec US2 scenarios.

### Tests

- [x] T026 [P] [US2] Integration tests in `backend/internal/content/`: YouTube source set and cleared; R2 source refused until 005; attachments add/rename/order/remove, PDF only; series cover (IMAGE) and matn (DOCUMENT); hide keeps reason; series delete cascades to lessons and restore brings them back; purge after 30 days retires assets; swap two numbers
- [x] T027 [P] [US2] `frontend/e2e/admin-lesson-details.spec.ts`: paste each YouTube link form, attach a PDF, set a cover, hide a lesson, delete and restore a series

### Implementation

- [x] T028 [US2] Service: video source (youtube/none) with `youtube.go`; attachments CRUD and order (owner `item_attachment`); series cover and matn (owners `series_cover`, `series_matn`); hide with `manual` reason
- [x] T029 [US2] Service: soft delete with cascade, restore, `GET /admin/trash`; purge as a worker loop in `cmd/worker` (review-notes.md, deviation 10)
- [x] T030 [US2] Service + route: `POST /admin/series/:id/lessons/swap`
- [x] T031 [US2] Handlers for T028–T030 in `content_handlers.go`
- [x] T032 [US2] `frontend/src/components/admin/source-segmented.tsx` — artboard AdminContent: يوتيوب (link field, "بيشتغل بمشغّل يوتيوب" note), رفع على R2 (visible, disabled, note "رفع الفيديو في مرحلة لاحقة" — design decision), بدون فيديو
- [x] T033 [US2] Attachments list in `lesson-panel.tsx` (+ إضافة PDF, rename, reorder, remove) and cover + matn fields in the series editor header area
- [x] T034 [US2] Trash tab `frontend/src/components/admin/trash-list.tsx` (item, kind, deleted by, days left, استرجاع) — design decision

---

## Phase 5: User Story 3 — bulk audio upload (P2)

**Independent Test**: quickstart.md §4.

- [x] T035 [P] [US3] `frontend/src/lib/upload/match.test.ts`: 40 fixture file names (Arabic and Latin, Arabic-Indic and Western digits, no number, duplicates, numbers with no lesson); ≥ 38 matched without correction (SC-003)
- [x] T036 [US3] `frontend/src/lib/upload/match.ts` per research R10
- [x] T037 [US3] `frontend/src/app/admin/series/[id]/bulk-audio/page.tsx` + `components/admin/bulk-audio.tsx`: drop zone, table (file, lesson, state: matched / will replace / unmatched / conflict), per-row lesson picker and skip, confirm, 3 parallel uploads, per-row progress and retry — AdminImport table pattern (design decision)
- [x] T038 [US3] `frontend/e2e/admin-bulk-audio.spec.ts`: drop 5 fixture MP3s, fix one unmatched row, confirm, all lessons get audio

---

## Phase 6: User Story 4 — standalone items (P2)

**Independent Test**: spec US4 scenarios.

- [x] T039 [P] [US4] Integration tests: standalone constraints (type, علم, slug, no number), item types CRUD/order/in-use, list filters newest first
- [x] T040 [P] [US4] `frontend/e2e/admin-items.spec.ts`: create one item per type with audio, add a type, filter by type
- [x] T041 [US4] Service: item types CRUD and order; standalone items create/edit/list with filters
- [x] T042 [US4] Handlers: `/admin/item-types*`, `/admin/items*` (standalone)
- [x] T043 [US4] `frontend/src/app/admin/items/new/page.tsx`, `items/[id]/page.tsx` (lesson panel fields + type and علم, no number) and the مواد مفردة tab list in `series-table.tsx`
- [x] T044 [US4] Item types list in `taxonomy-lists.tsx`

---

## Phase 7: User Story 5 — settings and admins (P2)

**Independent Test**: quickstart.md §6.

- [x] T045 [P] [US5] Integration tests in `backend/internal/settings/`: update with URL validation; `about_text` empty by default; admins: add up to 4 under concurrent requests, pending → active on sign-up and on sign-in, existing student promoted at once (both replaced by T062), removal demotes and the removed admin's existing session is refused on its very next admin request, self and last-active refused, every change audited
- [x] T046 [P] [US5] `frontend/e2e/admin-settings.spec.ts`: change mosque line and YouTube link and see header/footer change; add a pending admin, sign up with it, reach `/admin`; fifth admin refused; self-removal refused
- [x] T047 [US5] `backend/internal/settings/` store and service (site settings, admins list with the lock on `site_settings`)
- [x] T048 [US5] Promote a pending admin on account creation and on sign-in (replaced by T062) in `backend/internal/identity/` (shared SQL in `identity/admin_role.go`; review-notes.md, choice 11); `cmd/bootstrap-admin` writes the active entry
- [x] T049 [US5] `backend/internal/httpapi/settings_handlers.go`: `GET /site-settings` (public fields), `GET|PUT /admin/site-settings`, `GET|POST|DELETE /admin/admins`
- [x] T050 [US5] `frontend/src/config/site.ts` keeps only defaults; add `frontend/src/lib/site-settings.ts` fetching `GET /site-settings` on the server with 60 s revalidation and falling back to the defaults; header, menu, footer and metadata read from it (`BR-G7`, SC-007)
- [x] T051 [US5] `frontend/src/app/admin/settings/page.tsx` + `components/admin/settings-tabs.tsx`, `admins-list.tsx` — artboard AdminSettings: tabs عام, المديرين (count badge «n من 4», list, empty slots, add field, limit message, شيل), القنوات (links with status lines), الأسئلة (coming-soon block)

---

## Phase 8: Polish & carried items

- [x] T052 [P] Remove the Gradex leftover comments named in the 001 review (`backend/internal/problem/problem.go`, `frontend/src/components/ui/accordion.tsx`, `confirm-dialog.tsx`, `backend/cmd/storage-fixture/main.go`) (FR-024)
- [x] T053 [P] Make the Lighthouse CI job fail below 85 performance or 95 accessibility on `/` and `/admin` in `.github/workflows/ci.yml` (FR-024)
- [x] T054 [P] Stop the styleguide overflowing at 390 px (`overflow-x: auto` on its wide sections) and add its 390 px pictures to the review set (FR-025)
- [x] T055 [P] Add the new admin pages to `frontend/e2e/a11y.spec.ts` (axe, light and dark, 390 and 1440)
- [x] T056 [P] Update `docs/product/`: `ARCHITECTURE.md` §4 (content tables as built, media kinds and public bucket, `admin_entries` replacing `site_settings.admin_emails`), PRD §5.2/§5.7 notes, `BUSINESS_RULES.md` if a `[PROPOSAL]` was built differently (constitution I)
- [x] T057 Visual check: screenshots of `/admin/series`, `/admin/series/<fixture>` (lesson 4 selected, as in the prototype), `/admin/series/<fixture>/bulk-audio`, `/admin/settings` (each tab) at 390 and 1440, light and dark, next to `design/screens/AdminContent.png` and `AdminSettings.png` in review-notes.md; list every difference and every design decision (constitution II, SC-006)
- [x] T058 List in review-notes.md every test deleted or changed with its reason (media kinds removed in T006); the reviewer checks no security test was weakened
- [x] T059 Run quickstart.md and record results in review-notes.md
- [x] T060 After Ahmed accepts the screens, add their baselines to `frontend/e2e/visual/baselines.spec.ts`
- [x] T061 Open the PR "002: content admin" with the commit range, review notes, design decisions and questions; do not merge
- [x] T062 Fix the review of 2026-12-22 (review-notes.md, "The review of 2026-12-22"): a listed email becomes an admin only with a new password from the emailed link (`identity/recovery.go`, `identity/admin_role.go`, `settings/admins.go`), with the reviewer's regression test; the local S3 login is refused in production; failed uploads are purged; one storage error no longer stops the purge; a lesson without video and audio says «مفيش لسه»
- [x] T063 After Ahmed accepts the two screens that T062 changed (المديرين, and the lessons table), replace their 8 baselines
- [x] T064 Fix the second review of 2026-12-22 (review-notes.md, "The second review"): `NormalizeEmail` refuses any character outside ASCII before lowercasing (`BR-A7`), with the reviewer's two cases as regression tests; the sign-up form and المديرين say why on the email field
- [x] T065 After the merge, in a pull request of its own: the four non-blocking notes of the third review (review-notes.md, "After the merge")

---

## Dependencies & Execution Order

- Setup → Foundational → stories. US1 first (MVP). US2 builds on US1's editor. US3 needs US1
  (lessons and uploads). US4 reuses US1's panel. US5 is independent of US1–US4 after Phase 2 and can
  run in parallel. Polish last; T060 waits for Ahmed (accepted 2026-12-21).
- Parallel: T007 and T011 beside T006; T014/T015 together; T019/T020 together; T035 beside T036's
  scaffolding; T045/T046 together; T052–T056 together.

## Implementation Strategy

1. MVP: Phases 1–3 — Ahmed can build a series with audio lessons.
2. Then US2 (completes lessons), US5 (settings, admins — can go in parallel), US3, US4.
3. Polish: carried items, docs, pictures next to the prototype, quickstart, PR.
