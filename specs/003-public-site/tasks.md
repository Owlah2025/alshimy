---
description: "Task list for 003 Public Site"
---

# Tasks: Public Site

**Input**: Design documents from `/specs/003-public-site/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md),
[data-model.md](data-model.md), [contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: requested (FR-006, SC-002–SC-007). Tests come before the code they cover.

**Do not start** before 002 is merged into `main`. Ahmed answered Q1–Q18 on 2026-12-22; the answers are in spec.md.

**Rules for the builder**

- Read the constitution, `docs/product/`, `design/README.md` and this feature's documents first.
- UI tasks name their artboard: open its `.dc.html` for exact values. Tokens only, logical CSS only.
- Public code reads content **only** through `public_series` and `public_items`. Every new public route gets its case
  in the visibility sweep in the same commit. Never relax the sweep, the permission sweep or their fixtures.
- No text written for the sheikh, and no invented mosque name, address or link, anywhere. Missing content is
  left out; no text in square brackets on a public page (FR-040). Sample titles and the prototype's bracketed
  texts in test data only.
- Interface words that the prototype does not have go in `lib/strings.ts` and in a list in `review-notes.md`.
- No new dependency. Commit small, Conventional Commits. Do not merge.

## Format: `[ID] [P?] [Story] Description`

---

## Phase 1: Setup

- [ ] T001 Rebase `003-public-site` on `main` after 002 is merged; point `.specify/feature.json` to `specs/003-public-site`; record baseline build and test results in `specs/003-public-site/review-notes.md`
- [ ] T002 Check assumptions A1–A24 of spec.md against the merged code and write one line for each in `specs/003-public-site/review-notes.md`. If A3, A4 or A5 no longer holds, update `data-model.md` and the visibility table before any code
- [ ] T003 Write Ahmed's answers of 2026-12-22 into the product documents, before any code (constitution I): `docs/product/PRD.md` §3 (`/lectures/{slug}`), §4.1 (5 latest lessons; ask card with 006), §4.4 and §4.11 (listening marks for everyone on the device, schedule fields), §4.12 (an empty part is hidden) and §5.7 (four settings); `docs/product/ARCHITECTURE.md` §4 (`schedule_entries`, `site_settings`) and §8 (search); the MiniPlayer row of `docs/product/DESIGN_SYSTEM.md`. In a commit of its own, and **only after Ahmed has approved the final text**: the wording in plan.md, "Proposed wording for principle VI", in `.specify/memory/constitution.md` (through `/speckit-constitution`), `CLAUDE.md` and `docs/product/DESIGN_SYSTEM.md` §9 rule 5

---

## Phase 2: Foundational (blocking)

- [ ] T004 Write `backend/internal/db/migrations/0003_public_site.up.sql` and `.down.sql` per data-model.md: `pg_trgm`, `arabic_normalize` with explicit character ranges, search columns and indexes, `public_series`, `public_items`, `schedule_entries` with its checks, four `site_settings` columns that are empty by default (FR-031)
- [ ] T005 [P] Add `TestPublicSchema` in `backend/internal/db/`: exact column lists of the two views (no state, reason, version, deletion or admin columns), `arabic_normalize` cases including one run under `COLLATE "C"`, the `schedule_entries` checks, and that the four new settings and `about_text` are empty after migrating (FR-003, FR-025, FR-031)
- [ ] T006 [P] Extend the e2e seed in `backend/cmd/e2e-seed/` with the prototype's five series, five standalone items, علوم and five schedule entries, plus one draft, hidden and deleted record of each kind with `SECRET-` in every text field, upload name and YouTube id, and fixed ids for the records and files; the four settings and the biography filled with the prototype's own texts, brackets included, in the test seed only; dates per research R15 and R16
- [ ] T007 Create `backend/internal/publicsite/` (`store.go`, `types.go`): read-only store, the shapes of contracts/http-api.md, `ErrNotFound`; `source_guard_test.go` fails when the package's SQL names `items`, `series` or `item_attachments` without the views (research R1)
- [ ] T008 Create `backend/internal/httpapi/public_handlers.go`: a mount helper for anonymous `GET` routes that sets `Cache-Control: no-store`, reads no cookie and turns `ErrNotFound` into one 404 body; register in `router.go`; add its routes to the authorization matrix as anonymous and to the frozen list in `specs/001-foundation-shell/contracts/http-api.md`
- [ ] T009 [P] Add `frontend/src/lib/formatters/{count,lesson-date,relative-day}.ts` with tests per research R14: every Arabic number group for درس، سلسلة، ساعة، موعظة، نتيجة; dates without a time never shift; Cairo midnight
- [ ] T010 [P] Add `frontend/src/lib/api/public.ts`: server reads with `no-store`, React `cache()`, a 3 s limit, 404 → `notFound()`, other failures thrown; `lib/api/public-params.ts` decodes slugs and numbers and turns anything malformed into 404 (research R4), with tests
- [ ] T011 Change `frontend/src/app/(public)/layout.tsx` so that each page gives its own mobile header; add `components/public/{page-header,back-header,pattern-band}.tsx`, an error boundary with `ErrorState`, and the 404 page inside the public layout — artboards Main, Series, Lesson, SeriesDetail (headers only); no `loading.tsx` in the public group

**Checkpoint**: migration applies up, down and up; all gates green; the "coming soon" pages look as before.

---

## Phase 3: User Story 1 — only published content is public (P1)

**Independent Test**: quickstart.md §1.

### Tests

- [ ] T012 [US1] Write `backend/internal/publicsite/visibility_integration_test.go`: the 4 × 4 matrix and the standalone items, called through the real router; fails on `SECRET-` or a secret record's id or file address in any body, on a 404 that differs from the unknown-record 404, and on an anonymous `GET` route without a case, except a fixed list of health and session routes (FR-001, FR-002, FR-003, FR-006, SC-002)
- [ ] T013 [P] [US1] Write `frontend/e2e/public-pages.ts` (the one list of public pages, with a test that compares it with the `page.tsx` files under `app/(public)`) and `frontend/e2e/public-visibility.spec.ts`: page source, status code, metadata, JSON-LD and `/sitemap.xml` for the seeded secret records, then hide, draft, delete and restore a lesson and its series as the admin and reload after each (FR-002, FR-004, SC-003)

### Implementation

- [ ] T014 [US1] `backend/internal/publicsite/series.go`: listed series with filters, sort and pages; series header; lessons by number or newest, by page or around one lesson; the index; one lesson with previous, next and files; all derived values from the views (data-model.md)
- [ ] T015 [US1] Routes `GET /series`, `/series/:slug`, `/series/:slug/lessons`, `/series/:slug/index`, `/series/:slug/lessons/:number` in `public_handlers.go`, with their sweep cases
- [ ] T016 [US1] `frontend/src/app/(public)/series/[slug]/page.tsx` and `[number]/page.tsx` read their content before rendering and answer a real 404 status; the full screens follow in US2

**Checkpoint**: the sweep passes on real routes, and a hidden lesson's address answers 404 on the next load.

---

## Phase 4: User Story 2 — browse a series and listen on a phone (P1) 🎯 MVP

**Independent Test**: quickstart.md §2.

### Tests

- [ ] T017 [P] [US2] Integration tests in `backend/internal/publicsite/series_integration_test.go`: filters and sort, 120 lessons in pages of 50, both orders, page out of range, lesson 0, gaps in numbers, total hours null when one duration is missing, a series without public lessons not listed but open (FR-007–FR-009)
- [ ] T018 [P] [US2] `frontend/e2e/public-listen.spec.ts` at 390 px: series → lesson → sound in three taps, media switch, ±15 s, seek and speed by keyboard, no request to a YouTube address before the press, MP3 is a download, previous and next (SC-001, FR-015–FR-018, FR-023)

### Implementation

- [ ] T019 [P] [US2] `frontend/src/components/public/{series-card,filter-chips,sort-button,pager}.tsx` — artboard Series (card, chips); sort and status filter are D1
- [ ] T020 [US2] `frontend/src/app/(public)/series/page.tsx`: title header, tabs, chips, count line, cards, empty state; filters in the address (FR-007, FR-014) — artboard Series; desktop D3
- [ ] T021 [US2] `frontend/src/components/public/lesson-row.tsx` and the full `series/[slug]/page.tsx`: band, badges, meta, main button, matn PDF, description, lessons with the order switch and pages (FR-008) — artboard SeriesDetail without the exam card; D3, D6
- [ ] T022 [P] [US2] `frontend/src/lib/player/machine.ts` with tests: load, play, pause, seek, ±15 s at both ends, speed order, end, error and retry, one source at a time (FR-017, FR-018)
- [ ] T023 [US2] `frontend/src/components/player/{audio-panel,seek-bar,speed-button}.tsx` on one `<audio>` element, with the browser's own control before hydration — artboard Lesson (audio panel), labels copied from it
- [ ] T024 [P] [US2] `frontend/src/components/player/{media-switch,youtube-frame}.tsx` per research R9 (FR-015, FR-016) — artboard Lesson (video panel)
- [ ] T025 [P] [US2] Set the download name on audio copies in `backend/internal/storage/public.go` and `backend/internal/media/publish.go`: cleaned upload name, `lesson.mp3` when there is none; unit tests for Arabic, quotes, slashes, control characters and length; MinIO test that the header is served and the copy stays public (FR-023, research R10)
- [ ] T026 [US2] Lesson page, mobile: `series/[slug]/[number]/page.tsx` with `components/public/{attachment-row,prev-next}.tsx` and `components/player/download-link.tsx` (FR-009) — artboard Lesson
- [ ] T027 [US2] Lesson page, desktop: breadcrumb and `components/public/lesson-list.tsx` beside the player: the 50 lessons around the current one, scrolled to it, with a link to the whole series — artboard LessonDesktop without the exam card
- [ ] T028 [P] [US2] `frontend/src/components/public/share-menu.tsx`: share sheet, else copy, WhatsApp, Telegram (FR-035) — D7
- [ ] T029 [US2] `frontend/src/lib/seo/{metadata,json-ld}.ts` with tests (escaped `<`, an empty field adds nothing, cover over 600 KB falls back) and `frontend/public/og-default.png` without a name; use them on series and lesson pages (FR-033, research R13)

**Checkpoint**: the public can browse and listen on mobile (the milestone's "done when").

---

## Phase 5: User Story 3 — the audio goes on and remembers (P1)

**Independent Test**: quickstart.md §3.

### Tests

- [ ] T030 [P] [US3] `frontend/src/lib/player/listening-store.test.ts`: write, read, limit of 500, broken record, storage that throws, heard at 95%, mark and unmark, offer only between 10 s and the last 30 s (FR-021, FR-022)
- [ ] T031 [P] [US3] `frontend/e2e/public-player.spec.ts`: five page changes without a gap (the element's time keeps growing), resume after a reload within 5 s of the place, a lesson hidden meanwhile is forgotten and its title never appears, two tabs, dropped connection and retry (SC-004, FR-005, FR-018, FR-019)

### Implementation

- [ ] T032 [US3] `frontend/src/lib/player/listening-store.ts` per data-model.md
- [ ] T033 [US3] `frontend/src/components/player/player-provider.tsx` in the public layout: owns the one `<audio>`, saves every 5 s, on pause and on `pagehide`; the lesson page's panel becomes a view of it (FR-019)
- [ ] T034 [US3] `GET /items/:id/playback` in `backend/internal/publicsite/playback.go` and `public_handlers.go` with its sweep case; the provider asks it before offering a remembered lesson (FR-005)
- [ ] T035 [US3] `frontend/src/components/player/mini-player.tsx` in 001's `PlayerSlot`: mobile bar and desktop bar with seek and speed, hidden on its own lesson's page, page padding while visible (FR-019) — artboards MiniPlayer, HomeDesktop (bottom bar); D11
- [ ] T036 [P] [US3] `frontend/src/lib/player/media-session.ts` and `tabs-channel.ts` with tests (each handler may be unsupported) (FR-018, FR-020)
- [ ] T037 [US3] Resume line in `audio-panel.tsx` («هنكمّل من …», «من الأول») — D5
- [ ] T038 [US3] Listening marks: «علّم كمسموع» on the lesson page, row states, «سمعت n من N», the main button «أكمل من الدرس n» / «ابدأ من الدرس n», in `lesson-row.tsx`, `lesson-list.tsx`, `series/[slug]/page.tsx`; counts from `GET /series/:slug/index`, asked only when the device has a record for the series; the server renders the neutral state first (FR-022) — artboards Lesson, SeriesDetail, LessonDesktop
- [ ] T039 [US3] End of a lesson: stop, offer the next one (FR-024) — D11
- [ ] T040 [US3] Try the lock screen, background sound, a phone call and a headset on one real iPhone and one real Android phone; write models, versions and results in `review-notes.md` (FR-020)

**Checkpoint**: M3's "done when" with "audio player with resume": US1 + US2 + US3.

---

## Phase 6: User Story 4 — home (P2)

**Independent Test**: quickstart.md §4.

- [ ] T041 [P] [US4] Integration tests in `backend/internal/publicsite/home_integration_test.go`: hero order (ongoing by newest lesson, then completed, then none), latest mixes lessons and items by lesson date, counts per علم, empty database (FR-012, FR-013, `BR-L1`)
- [ ] T042 [US4] `backend/internal/publicsite/home.go` and `GET /home`, `GET /categories` with their sweep cases (`week` stays empty until T058)
- [ ] T043 [P] [US4] `frontend/src/components/public/hero.tsx`: series hero with stats on desktop, hero without a series — artboards Main and HomeDesktop, promo state; D8
- [ ] T044 [P] [US4] `frontend/src/components/public/{latest-list,category-tiles,week-list}.tsx` — artboards Main, HomeDesktop
- [ ] T045 [US4] `frontend/src/app/(public)/page.tsx`: sections in the artboards' order, a section without content left out, no اسأل الشيخ card before 006 (Q5), one gold button in the view (FR-012); add home → latest lesson → sound in three taps to `frontend/e2e/public-listen.spec.ts` (SC-001)

---

## Phase 7: User Story 5 — lectures and علوم (P2)

**Independent Test**: quickstart.md §5.

- [ ] T046 [P] [US5] Integration tests in `backend/internal/publicsite/lectures_integration_test.go`: type and علم filters, order, types without public items not offered, a علم without public content is 404 (FR-010, FR-011)
- [ ] T047 [US5] `backend/internal/publicsite/lectures.go`, `categories.go` and routes `GET /lectures`, `/lectures/:slug`, `/categories/:slug` with their sweep cases
- [ ] T048 [US5] `frontend/src/app/(public)/lectures/page.tsx` and `components/public/lecture-row.tsx`: second tab, type chips, علم filter — artboard Series (second tab); D1
- [ ] T049 [US5] `frontend/src/app/(public)/lectures/[slug]/page.tsx` from the lesson page's parts, without series parts — artboard Lesson
- [ ] T050 [US5] `frontend/src/app/(public)/category/[slug]/page.tsx` — D2
- [ ] T051 [P] [US5] `frontend/e2e/public-lectures.spec.ts`: filter by type, open, play, back keeps the filter; open a علم

---

## Phase 8: User Story 6 — search (P2)

**Independent Test**: quickstart.md §6.

- [ ] T052 [P] [US6] Integration tests in `backend/internal/publicsite/search_integration_test.go`: a list of at least 20 spelling pairs with equal results, all words needed, title first, `%` `_` `\` as plain characters, short and very long queries, matching lessons per series (FR-025, FR-026, SC-005)
- [ ] T053 [US6] `backend/internal/publicsite/search.go` and `GET /search` with its sweep case; search policy in `backend/internal/ratelimit/` with a test for 429 and `Retry-After` (FR-027, research R6, R7)
- [ ] T054 [US6] `frontend/src/app/(public)/search/page.tsx` and `components/public/search-results.tsx`: field, hint, groups with counts, empty, limit and error states, `q` in the address, results announced to screen readers — artboard Search without سؤال وجواب
- [ ] T055 [P] [US6] `frontend/e2e/public-search.spec.ts`: three spellings, a secret title gives nothing, open a result, no results

---

## Phase 9: User Story 7 — schedule (P2)

**Independent Test**: quickstart.md §7.

- [ ] T056 [P] [US7] Integration tests in `backend/internal/schedule/`: order Saturday to Friday, checks, `NoticeEnds` with a fixed clock on both sides of Cairo midnight, entry of a hidden series has no link and no علم, inactive entry not public, conflict, audit event per write, series purge leaves the entry (FR-028–FR-030)
- [ ] T057 [US7] `backend/internal/schedule/` service and `backend/internal/httpapi/schedule_handlers.go`: the five admin routes with `ADMIN_OPERATIONS`; add them to the frozen route list; the permission sweep covers them (FR-030)
- [ ] T058 [US7] `GET /schedule` with its sweep case, and `week` in `GET /home`
- [ ] T059 [US7] `frontend/src/app/(public)/schedule/page.tsx` and `components/public/{notice-box,mosque-card}.tsx`; `week-list.tsx` on the home page; the mosque card and line show only what is filled (FR-029, FR-040) — artboards Schedule, Main, HomeDesktop; D12, D13
- [ ] T060 [US7] `frontend/src/components/admin/{schedule-list,schedule-form}.tsx` and the tab «الجدول» in `app/admin/settings/` with the kept conflict message and unsaved-changes guard (FR-028) — artboard AdminSettings pattern; D9
- [ ] T061 [P] [US7] `frontend/e2e/public-schedule.spec.ts`: admin adds, orders, cancels with an end date, visitor sees it on both pages; a student is refused (SC-009)

---

## Phase 10: User Story 8 — about and mosque details (P3)

**Independent Test**: quickstart.md §8.

- [ ] T062 [P] [US8] Integration tests in `backend/internal/settings/`: the four fields, each may be empty and is then `null` in public data, `mosque` is `null` when all three are empty, https map link only, `GET /site-settings` has `mosque_name` and no biography (FR-031, FR-040)
- [ ] T063 [US8] Four fields in `backend/internal/settings/`, `GET /about` with its sweep case, and the fields in the عام tab `frontend/src/components/admin/settings-form.tsx`, with a hint under each empty field and an empty biography that its part of the site is hidden until it is filled, and the new photo hint (FR-031, Q7) — D10
- [ ] T064 [US8] `frontend/src/app/(public)/about/page.tsx`: band with the letter mark, the line under the name when it is set, biography as plain paragraphs or no section at all, `mosque-card.tsx` of T059, channels with a link, ask note (FR-032, FR-040) — artboard About; D13
- [ ] T065 [P] [US8] `frontend/e2e/public-about.spec.ts`: with cleared settings (put back at the end), no biography section, no mosque card, and no square brackets around Arabic text in the page or metadata of any page in `public-pages.ts`, except 002's seeded title `[عنوان الخطبة]` (research R16); with a saved text, markup shown as text; only the mosque's name filled; channel without a link hidden; no WhatsApp number in any public page (FR-032, FR-040)

---

## Phase 11: Polish

- [ ] T066 [P] `GET /sitemap` with its sweep case, `frontend/src/app/sitemap.ts`, `robots.ts`, canonical addresses and titles of every page, `noindex` on `/search` (FR-033, FR-034)
- [ ] T067 [P] Speed test in `backend/internal/publicsite/speed_integration_test.go`: 600 lessons and 200 items, every public route, search included, within 300 ms (SC-007)
- [ ] T068 [P] Add the public pages to `frontend/e2e/a11y.spec.ts` (light and dark, 390 and 1440), check the keyboard order, reduced motion and text at 200% by hand (FR-037)
- [ ] T069 [P] Add the seeded series and lesson to `frontend/e2e/lighthouse/lighthouse.spec.ts` with the 001 thresholds (FR-038, SC-006)
- [ ] T070 [P] Test that no public page calls `/session` and that signed-in and signed-out visitors get the same page source, in `frontend/e2e/public-visibility.spec.ts` (FR-039)
- [ ] T071 [P] Delete what the real pages replaced: "coming soon" copy and unused strings of the built routes (constitution III)
- [ ] T072 Pictures per contracts/ui-routes.md, next to the matching `design/screens/*.png` in `review-notes.md`; list every difference, D1–D13 and every new interface word (constitution II, FR-036, SC-008)
- [ ] T073 [P] Final pass over `docs/product/`: what 003 built (tables, search, player, schedule), and that the ask card with its Q&A on the home page, and Q&A in search, are left to 006; and, in the 009 row of `PRD.md` §8, that hiding the other links to اسأل الشيخ is decided before any publication that comes before 006 (constitution I, Q5, spec "Before going online")
- [ ] T074 List in `review-notes.md` every test that was changed or deleted, with its reason; the reviewer checks that no security test was weakened
- [ ] T075 Run quickstart.md and record the results in `review-notes.md`
- [ ] T076 After Ahmed accepts the screens, replace the accepted pictures of `/`, `/#menu` and `/series` and add the new ones in `frontend/e2e/visual/baselines.spec.ts`, in a commit of their own
- [ ] T077 Open the PR "003: public site" with the commit range, review notes, design decisions and questions; do not merge, and say in it whether Ahmed has approved the wording for principle VI, without which it cannot be merged

---

## Dependencies & Execution Order

- Setup → Foundational → US1 → US2 → US3. US1 comes first because every later page reads through it.
- US4, US5, US6, US7 and US8 need US1 and the parts of US2 they reuse (cards, rows, lesson page). They do not need each
  other, except that the home page's week and the mosque card arrive with US7 (T058, T059).
- T025 changes 002's code and touches nothing else, so it can go early.
- Polish last. T076 waits for Ahmed.
- Parallel: T005, T006, T009, T010 after T004; T017 with T018; T019, T022, T024, T025, T028 together; T030, T031 and
  T036; T043 with T044; US5, US6 and US7 by separate builders once US2 is done, as long as `public_handlers.go` and the
  frozen route list are merged one at a time; T066–T071.

## Implementation Strategy

1. **MVP**: Phases 1–4 are the milestone's "done when" without resume; Phase 5 adds resume, which the milestone also
   names. Show both to Ahmed together.
2. Then US4 (the front door), US5, US7, US6, US8, each shown to Ahmed when its pictures are ready.
3. Polish, pictures, quickstart, PR.
