---
description: "Task list for 003 Public Site"
---

# Tasks: Public Site

**Input**: Design documents from `/specs/003-public-site/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md),
[data-model.md](data-model.md), [contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: requested (FR-006, SC-002–SC-007). Tests come before the code they cover.

**Do not start** before Ahmed says so, after the second look at this plan. 002 is merged, and Q1–Q18 are answered
(spec.md).

**Task numbers are names, not an order.** The review of 2026-12-22 cites T001–T077, so they keep their numbers. T078–T092 are
new, and T062 and T063 moved to Phase 2. The order is the order of the lines.

**Rules for the builder**

- Read the constitution, `docs/product/`, `design/README.md` and this feature's documents first.
- UI tasks name their artboard: open its `.dc.html` for exact values. Tokens only, logical CSS only.
- Public code reads content **only** through `public_series` and `public_items`. Every new public route gets its case
  in the visibility sweep in the same commit. Never relax the sweep, the permission sweep or their fixtures.
- No text written for the sheikh, and no invented mosque name, address or link, anywhere. Missing content is
  left out; no text in square brackets on a public page (FR-040). Sample titles and the prototype's bracketed
  texts in test data only.
- Interface words that the prototype does not have go in `lib/strings.ts` and in a list in `review-notes.md`.
- Tests of public pages go in `frontend/e2e/public/` and run with `npm run test:e2e:public`: public data, production build
  (research R15). Never add to 002's `seedContent`.
- A task that replaces a "coming soon" page takes its address out of `comingSoonRoutes` in `frontend/e2e/layout.spec.ts`
  in the same commit; the other checks of that file stay.
- In the admin panel only the four settings screens may change (FR-041).
- No new dependency. Commit small, Conventional Commits. Do not merge.

## How a phase with screens ends

The last task of each such phase is an **acceptance** task (research R18):

1. Show Ahmed the pictures that CI's Screenshots job took of the phase's screens (contracts/ui-routes.md, "Pictures"), next to
   their artboards, at 390 and 1440 px, light and dark, and the full length of long pages. List every difference, design
   decision and new interface word.
2. Write his answer and its date in `review-notes.md`. If he asks for changes, make them and show the pictures again.
3. After his approval: one commit with nothing in it but the accepted pictures in `frontend/e2e/visual/baselines/` and their
   lines in `frontend/e2e/visual/pages.ts`.

Until step 3 the Screenshots check is red for the accepted screens that the task names, and for no other. While Ahmed looks,
the next phase may begin with its tests and its API; its screens wait.

## Format: `[ID] [P?] [Story] Description`

---

## Phase 1: Setup

- [ ] T001 Point `.specify/feature.json` to `specs/003-public-site`; if `main` has moved since `0a8f944`, rebase `003-public-site` on it; record baseline build and test results in `specs/003-public-site/review-notes.md`
- [ ] T002 A1–A24 were checked on `main` at `0a8f944` (spec.md). Check again what `main` changed since then, and write the result in `specs/003-public-site/review-notes.md`. If A3, A4 or A5 no longer holds, update `data-model.md` and the visibility table before any code
- [ ] T003 Write Ahmed's answers of 2026-12-22 into the product documents, before any code (constitution I): `docs/product/PRD.md` §3 (`/lectures/{slug}`), §4.1 (5 latest lessons; ask card with 006), §4.4 and §4.11 (listening marks for everyone on the device, schedule fields), §4.12 (an empty part is hidden) and §5.7 (four settings, the tab «الجدول», and that the photo and logo wait for the sheikh's decision instead of coming with 003) and §7 (public pages rendered on each request, no ISR); `docs/product/ARCHITECTURE.md` §1 and §3 (web: SSR on each request, no stored copies, research R3), §4 (`schedule_entries`, `site_settings`) and §8 (search); the MiniPlayer row of `docs/product/DESIGN_SYSTEM.md`. In a commit of its own, word for word: the three texts that Ahmed approved on 2026-12-22 (plan.md, "Approved wording for principle VI"), in `.specify/memory/constitution.md` (through `/speckit-constitution`, version 1.1.0), `CLAUDE.md` and `docs/product/DESIGN_SYSTEM.md` §9 rule 5

---

## Phase 2: Foundational (blocking)

- [ ] T004 Write `backend/internal/db/migrations/0003_public_site.up.sql` and `.down.sql` per data-model.md: `pg_trgm`, `arabic_normalize` with explicit character ranges, search columns and indexes, `public_series`, `public_items`, `schedule_entries` with its checks, four `site_settings` columns that are empty by default (FR-031). In `backend/internal/db/schema.go`: `PublicSiteSchemaVersion = 3`, the version the API and worker need and the newest version raised to it, and `schedule_entries` in the table lists
- [ ] T005 [P] Add `TestPublicSchema` in `backend/internal/db/`: exact column lists of the two views (no state, reason, version, deletion or admin columns), `arabic_normalize` cases including one run under `COLLATE "C"`, the `schedule_entries` checks, and that the four new settings and `about_text` are empty after migrating (FR-003, FR-025, FR-031). Move the two tests that hold the old version number: `TestSchemaVersionRange` in `backend/internal/db/schema_test.go` and `TestRequiredSchemaVersionIsTheContentSchema` in `backend/cmd/api/main_test.go`, which gets the new schema's name
- [ ] T062 [P] Integration tests in `backend/internal/settings/`: the four fields, each may be empty and is then `null` in public data, a `PUT` without them keeps them, `mosque` is `null` when all three are empty, https map link only, `GET /site-settings` has `mosque_name` and no biography (FR-031, FR-040)
- [ ] T063 The server part of the four fields in `backend/internal/settings/`: read, save, audit; `mosque_name` in `GET /site-settings`; one function that gives the public mosque details to the lesson, schedule and about pages (FR-031). It is here because US2 and US7 need it; the form comes in US7 (T089)
- [ ] T006 [P] Add the public data set to the e2e seed in `backend/cmd/e2e-seed/public_content_test.go`, chosen by `ALSHIMY_E2E_SEED=public` and seeded *instead of* `seedContent`, which is not touched (research R15): the prototype's five series, five standalone items, علوم and five schedule entries, plus one draft, hidden and deleted record of each kind with `SECRET-` in every text field, upload name and YouTube id, and fixed ids for the records and files; the four settings and the biography filled with the prototype's own texts, brackets included; dates per research R15 and R16. Every seeded MP3 has a real file in the test MinIO, published through `storage.CopyToPublic`, with the length its row says. An unknown value of the variable is refused
- [ ] T078 The public test run (research R15): `ALSHIMY_E2E_SEED` and the storage settings passed to the seeder in `frontend/e2e/global-setup.ts`; project `public` in `frontend/playwright.config.ts`, left out of `chromium`; a shared `frontend/e2e/public/test.ts` that stops without the public data or the production build; script `test:e2e:public`. `frontend/e2e/visual/pages.ts` with the pictures and the accepted pages of each set, read by `baselines.spec.ts` and `screenshots.spec.ts`; `/`, `/#menu` and `/series` move to the public set. In `.github/workflows/ci.yml`: the public run as a second step of End-to-end; both sets in Screenshots, with the paths and the expected number of pictures taken from `pages.ts` instead of the two lists and the fixed 72; the public set for Lighthouse; the time limit of Screenshots at 60 minutes, and the real times in `review-notes.md`
- [ ] T007 Create `backend/internal/publicsite/` (`store.go`, `types.go`): read-only store, the shapes of contracts/http-api.md, `ErrNotFound`; `source_guard_test.go` fails when the package's SQL names `items`, `series` or `item_attachments` without the views (research R1)
- [ ] T008 Create `backend/internal/httpapi/public_handlers.go`: a mount helper for anonymous `GET` routes that sets `Cache-Control: no-store`, reads no cookie and turns `ErrNotFound` into one 404 body; register in `router.go`; add its routes to the authorization matrix as anonymous and to the frozen list in `specs/001-foundation-shell/contracts/http-api.md`
- [ ] T009 [P] Add `frontend/src/lib/formatters/{count,lesson-date,relative-day}.ts` with tests per research R14: every Arabic number group for درس، سلسلة، ساعة، موعظة، نتيجة; dates without a time never shift; Cairo midnight
- [ ] T010 [P] Add `frontend/src/lib/api/public.ts`: server reads with `no-store`, React `cache()`, a 3 s limit, 404 → `notFound()`, other failures thrown; `lib/api/public-params.ts` decodes slugs and numbers and turns anything malformed into 404 (research R4), with tests
- [ ] T011 Change `frontend/src/app/(public)/layout.tsx`: `export const dynamic = "force-dynamic"`, once for the whole group (FR-004, research R3), and each page gives its own mobile header; add `components/public/{page-header,back-header,pattern-band}.tsx` — artboards Main, Series, Lesson, SeriesDetail (headers only); no `loading.tsx` in the public group. The "coming soon" pages keep the header they have

**Checkpoint**: migration applies up, down and up; all gates green; nothing visible has changed: all 68 accepted pictures pass
as they are, `/`, `/#menu` and `/series` now on the public set.

---

## Phase 3: User Story 1 — only published content is public (P1)

**Independent Test**: quickstart.md §1.

### Tests

- [ ] T012 [US1] Write the visibility sweep beside the permission sweep (research R2). `backend/internal/httpapi/public_sweep_test.go` (`TestPublicSweep…`, here and in the next file): every `GET` route of the real router outside `/api/v1/admin/` has a case, or is one of the four written exceptions (`/healthz`, `/readyz`, `/api/v1/session`, `/api/v1/session/bootstrap`); a route `GET /api/v1/forgotten` mounted on purpose must make it fail. `backend/internal/httpapi/public_sweep_integration_test.go`: the 4 × 4 matrix and the standalone items, called through the real router; fails on `SECRET-` or a secret record's id or file address in any body, and on a 404 that differs from the unknown-record 404 (FR-001, FR-002, FR-003, FR-006, SC-002)
- [ ] T013 [P] [US1] Write `frontend/e2e/public/pages.ts` (the one list of public pages, with a test that compares it with the `page.tsx` files under `app/(public)`) and `frontend/e2e/public/visibility.spec.ts`, on the production build: page source, status code, metadata, JSON-LD and `/sitemap.xml` for the seeded secret records, then hide, draft, delete and restore a lesson and its series as the admin and reload after each; no public page in the build's list of pages made ahead (`.next/prerender-manifest.json`) (FR-002, FR-004, SC-003, research R3)

### Implementation

- [ ] T014 [US1] `backend/internal/publicsite/series.go`: listed series with filters, sort and pages; series header; lessons by number or newest, by page or around one lesson; the index; one lesson with previous, next and files; all derived values from the views (data-model.md)
- [ ] T015 [US1] Routes `GET /series`, `/series/:slug`, `/series/:slug/lessons`, `/series/:slug/index`, `/series/:slug/lessons/:number` in `public_handlers.go`, with their sweep cases
- [ ] T016 [US1] `frontend/src/app/(public)/series/[slug]/page.tsx` and `[number]/page.tsx` read their content before rendering and answer a real 404 status; the full screens follow in US2
- [ ] T079 [US1] The "not found" page and the error state inside the public layout: one `components/public/not-found-content.tsx`, shown by `app/(public)/not-found.tsx` for a missing record and by `app/not-found.tsx`, which wears the public layout, for a wrong address; `app/(public)/error.tsx` with `ErrorState` and a retry (FR-002, research R4) — D4, D16
- [ ] T080 [US1] **Acceptance**: `/not-a-page`, and the error state shown with the API stopped (SC-008)

**Checkpoint**: the sweep passes on real routes, and a hidden lesson's address answers 404 on the next load.

---

## Phase 4: User Story 2 — browse a series and listen on a phone (P1) 🎯 MVP

**Independent Test**: quickstart.md §2.

### Tests

- [ ] T017 [P] [US2] Integration tests in `backend/internal/publicsite/series_integration_test.go`: filters and sort, 120 lessons in pages of 50, both orders, page out of range, lesson 0, gaps in numbers, total hours null when one duration is missing, a series without public lessons not listed but open (FR-007–FR-009)
- [ ] T018 [P] [US2] `frontend/e2e/public/listen.spec.ts` at 390 px: series → lesson → sound in three taps, media switch, ±15 s, seek and speed by keyboard, no request to a YouTube address before the press, MP3 is a download, previous and next (SC-001, FR-015–FR-018, FR-023)
- [ ] T081 [P] [US2] `frontend/e2e/public/no-js.spec.ts`, with JavaScript off: every page of `public/pages.ts` shows its title, its content (on `/search`, the field) and working links, the lesson has the browser's own audio control, a wrong address shows the "not found" page; a hidden lesson answers 404 and a page without data 500, the two known empty pages (FR-033, research R4). Pages join as they are built
- [ ] T082 [P] [US2] `frontend/e2e/public/share.spec.ts`: with a share sheet it gets the title and the canonical address; without one, copy puts that address on the clipboard, and WhatsApp and Telegram get it in their links; the menu works with the keyboard and closes with Escape (FR-035)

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
- [ ] T083 [US2] **Acceptance**: the series list, a series, and a lesson as video and as audio. Replaces the accepted `/series` (SC-008)

**Checkpoint**: the public can browse and listen on mobile (the milestone's "done when").

---

## Phase 5: User Story 3 — the audio goes on and remembers (P1)

**Independent Test**: quickstart.md §3.

### Tests

- [ ] T030 [P] [US3] `frontend/src/lib/player/listening-store.test.ts`: write, read, limit of 500, broken record, storage that throws, heard at 95%, mark and unmark, offer only between 10 s and the last 30 s (FR-021, FR-022)
- [ ] T031 [P] [US3] `frontend/e2e/public/player.spec.ts`: five page changes without a gap (the element's time keeps growing), resume after a reload within 5 s of the place, a lesson hidden meanwhile is forgotten and its title never appears, two tabs, dropped connection and retry; at the end of a lesson the sound stops, the next lesson is offered and does not start by itself, the lesson is marked as heard, and the last lesson offers nothing (SC-004, FR-005, FR-018, FR-019, FR-022, FR-024)

### Implementation

- [ ] T032 [US3] `frontend/src/lib/player/listening-store.ts` per data-model.md
- [ ] T033 [US3] `frontend/src/components/player/player-provider.tsx` in the public layout: owns the one `<audio>`, saves every 5 s, on pause and on `pagehide`; the lesson page's panel becomes a view of it (FR-019)
- [ ] T084 [US3] **Quick trial on real phones**, before anything else is built on the player: on one iPhone and one Android phone, over the local network (the media address must be one that the phone can reach), start a lesson, open two other pages, lock the screen for two minutes, unlock. Write models, versions and result in `review-notes.md`. If the sound stops, change the design of research R8 now (FR-019, FR-020)
- [ ] T034 [US3] `GET /items/:id/playback` in `backend/internal/publicsite/playback.go` and `public_handlers.go` with its sweep case; the provider asks it before offering a remembered lesson (FR-005)
- [ ] T035 [US3] `frontend/src/components/player/mini-player.tsx` in 001's `PlayerSlot`: mobile bar and desktop bar with seek and speed, hidden on its own lesson's page, page padding while visible (FR-019) — artboards MiniPlayer, HomeDesktop (bottom bar); D11
- [ ] T036 [P] [US3] `frontend/src/lib/player/media-session.ts` and `tabs-channel.ts` with tests (each handler may be unsupported) (FR-018, FR-020)
- [ ] T037 [US3] Resume line in `audio-panel.tsx` («هنكمّل من …», «من الأول») — D5
- [ ] T038 [US3] Listening marks: «علّم كمسموع» on the lesson page, row states, «سمعت n من N», the main button «أكمل من الدرس n» / «ابدأ من الدرس n», in `lesson-row.tsx`, `lesson-list.tsx`, `series/[slug]/page.tsx`; counts from `GET /series/:slug/index`, asked only when the device has a record for the series; the server renders the neutral state first (FR-022) — artboards Lesson, SeriesDetail, LessonDesktop
- [ ] T039 [US3] End of a lesson: stop, offer the next one (FR-024) — D11
- [ ] T040 [US3] The full phone test: the lock screen, background sound, a phone call and a headset on one real iPhone and one real Android phone; write models, versions and results in `review-notes.md` (FR-020)
- [ ] T085 [US3] **Acceptance**: the small player, the resume line and the listening marks (SC-008)

**Checkpoint**: M3's "done when" with "audio player with resume": US1 + US2 + US3.

---

## Phase 6: User Story 4 — home (P2)

**Independent Test**: quickstart.md §4.

- [ ] T041 [P] [US4] Integration tests in `backend/internal/publicsite/home_integration_test.go`: hero order (ongoing by newest lesson, then completed, then none), latest mixes lessons and items by lesson date, counts per علم, empty database (FR-012, FR-013, `BR-L1`)
- [ ] T042 [US4] `backend/internal/publicsite/home.go` and `GET /home`, `GET /categories` with their sweep cases (`week` stays empty until T058)
- [ ] T043 [P] [US4] `frontend/src/components/public/hero.tsx`: series hero with stats on desktop, hero without a series — artboards Main and HomeDesktop, promo state; D8
- [ ] T044 [P] [US4] `frontend/src/components/public/{latest-list,category-tiles,week-list}.tsx` — artboards Main, HomeDesktop
- [ ] T045 [US4] `frontend/src/app/(public)/page.tsx`: sections in the artboards' order, a section without content left out, no اسأل الشيخ card before 006 (Q5), one gold button in the view (FR-012); add home → latest lesson → sound in three taps to `frontend/e2e/public/listen.spec.ts` (SC-001)
- [ ] T086 [US4] **Acceptance**: `/` and `/#menu`, which replace the accepted ones; this week's lessons join them in US7 (SC-008)

---

## Phase 7: User Story 5 — lectures and علوم (P2)

**Independent Test**: quickstart.md §5.

- [ ] T046 [P] [US5] Integration tests in `backend/internal/publicsite/lectures_integration_test.go`: type and علم filters, order, types without public items not offered, a علم without public content is 404 (FR-010, FR-011)
- [ ] T047 [US5] `backend/internal/publicsite/lectures.go`, `categories.go` and routes `GET /lectures`, `/lectures/:slug`, `/categories/:slug` with their sweep cases
- [ ] T048 [US5] `frontend/src/app/(public)/lectures/page.tsx` and `components/public/lecture-row.tsx`: second tab, type chips, علم filter — artboard Series (second tab); D1
- [ ] T049 [US5] `frontend/src/app/(public)/lectures/[slug]/page.tsx` from the lesson page's parts, without series parts — artboard Lesson
- [ ] T050 [US5] `frontend/src/app/(public)/category/[slug]/page.tsx` — D2
- [ ] T051 [P] [US5] `frontend/e2e/public/lectures.spec.ts`: filter by type, open, play, back keeps the filter; open a علم
- [ ] T087 [US5] **Acceptance**: the lectures list, a lecture, a علم (SC-008)

---

## Phase 8: User Story 6 — search (P2)

**Independent Test**: quickstart.md §6.

- [ ] T052 [P] [US6] Integration tests in `backend/internal/publicsite/search_integration_test.go`: a list of at least 20 spelling pairs with equal results, all words needed, title first, `%` `_` `\` as plain characters, short and very long queries, matching lessons per series (FR-025, FR-026, SC-005)
- [ ] T053 [US6] `backend/internal/publicsite/search.go` and `GET /search` with its sweep case; search policy in `backend/internal/ratelimit/` with a test for 429 and `Retry-After` (FR-027, research R6, R7)
- [ ] T054 [US6] `frontend/src/app/(public)/search/page.tsx` and `components/public/search-results.tsx`: field with «ابحث في الدروس والسلاسل» (D15), hint, groups with counts, empty, limit and error states, `q` in the address, results announced to screen readers — artboard Search without سؤال وجواب
- [ ] T055 [P] [US6] `frontend/e2e/public/search.spec.ts`: three spellings, a secret title gives nothing, open a result, no results
- [ ] T088 [US6] **Acceptance**: search with and without results (SC-008)

---

## Phase 9: User Story 7 — schedule (P2)

**Independent Test**: quickstart.md §7.

- [ ] T056 [P] [US7] Integration tests in `backend/internal/schedule/`: order Saturday to Friday, checks, `NoticeEnds` with a fixed clock on both sides of Cairo midnight, entry of a hidden series has no link and no علم, inactive entry not public, conflict, audit event per write, series purge leaves the entry (FR-028–FR-030)
- [ ] T057 [US7] `backend/internal/schedule/` service and `backend/internal/httpapi/schedule_handlers.go`: the five admin routes with `ADMIN_OPERATIONS`; add them to the frozen route list; the permission sweep covers them (FR-030)
- [ ] T058 [US7] `GET /schedule` with its sweep case, and `week` in `GET /home`
- [ ] T059 [US7] `frontend/src/app/(public)/schedule/page.tsx` and `components/public/{notice-box,mosque-card}.tsx`; `week-list.tsx` on the home page; the mosque card and line show only what is filled; the line under the week keeps its first sentence only (FR-029, FR-040) — artboards Schedule, Main, HomeDesktop; D12, D13, D14
- [ ] T060 [US7] `frontend/src/components/admin/{schedule-list,schedule-form}.tsx` and the tab «الجدول» in `app/admin/settings/` with the kept conflict message and unsaved-changes guard (FR-028) — artboard AdminSettings pattern; D9
- [ ] T089 [US7] The four fields in the عام tab, `frontend/src/components/admin/settings-form.tsx`: a hint under each empty field and an empty biography that its part of the site is hidden until it is filled, and the new photo hint (FR-031, Q7). Here and not in US8, so that the four settings screens change once — D10
- [ ] T061 [P] [US7] `frontend/e2e/public/schedule.spec.ts`: admin adds, orders, cancels with an end date, visitor sees it on both pages; a student is refused; the page does not mention the admin panel (SC-009, FR-029)
- [ ] T090 [US7] **Acceptance**: the schedule with entries and without any, the home page with this week's lessons, the tab «الجدول», and the four settings screens, which replace the accepted ones. Check that no other admin picture changed (SC-008, FR-041)

---

## Phase 10: User Story 8 — about and mosque details (P3)

**Independent Test**: quickstart.md §8.

- [ ] T091 [US8] `GET /about` with its sweep case: biography, line under the name and mosque details, each `null` when empty (FR-032, FR-040)
- [ ] T064 [US8] `frontend/src/app/(public)/about/page.tsx`: band with the letter mark, the line under the name when it is set, biography as plain paragraphs or no section at all, `mosque-card.tsx` of T059, channels with a link, ask note (FR-032, FR-040) — artboard About; D13
- [ ] T065 [P] [US8] `frontend/e2e/public/about.spec.ts`: with cleared settings (put back at the end), no biography section, no mosque card, and no square brackets around Arabic text in the text, the metadata or the structured data (JSON-LD) of any page in `public/pages.ts`, without exceptions (research R16); with a saved text, markup shown as text; only the mosque's name filled; channel without a link hidden; no WhatsApp number in any public page (FR-032, FR-040)
- [ ] T092 [US8] **Acceptance**: `/about` with everything filled and with empty settings (SC-008)

---

## Phase 11: Polish

- [ ] T066 [P] `GET /sitemap` with its sweep case, `frontend/src/app/sitemap.ts` with its own `dynamic = "force-dynamic"` (it is outside the public group, research R3), `robots.ts`, canonical addresses and titles of every page, `noindex` on `/search`; in `visibility.spec.ts`, a lesson leaves `/sitemap.xml` on the first request after it is hidden (FR-004, FR-033, FR-034)
- [ ] T067 [P] Speed test in `backend/internal/publicsite/speed_integration_test.go`: 600 lessons and 200 items, every public route, search included, within 300 ms (SC-007)
- [ ] T068 [P] Write `frontend/e2e/public/a11y.spec.ts` over `public/pages.ts` (light and dark, 390 and 1440), check the keyboard order, reduced motion and text at 200% by hand (FR-037)
- [ ] T069 [P] Add the seeded series and lesson to `frontend/e2e/lighthouse/lighthouse.spec.ts` with the 001 thresholds, and to the summary step of the Lighthouse job in `.github/workflows/ci.yml`, which names its two reports (FR-038, SC-006)
- [ ] T070 [P] Test that no public page calls `/session` and that signed-in and signed-out visitors get the same page source, in `frontend/e2e/public/visibility.spec.ts` (FR-039)
- [ ] T071 [P] Delete what the real pages replaced: "coming soon" copy and unused strings of the built routes (constitution III)
- [ ] T072 Put the review package together in `review-notes.md`: every accepted screen with the date of Ahmed's answer, every difference from its artboard, D1–D16 and every new interface word (constitution II, FR-036, SC-008)
- [ ] T073 [P] Final pass over `docs/product/`: what 003 built (tables, search, player, schedule), and that the ask card with its Q&A on the home page, and Q&A in search, are left to 006; and, in the 009 row of `PRD.md` §8, that hiding the other links to اسأل الشيخ is decided before any publication that comes before 006 (constitution I, Q5, spec "Before going online")
- [ ] T074 List in `review-notes.md` every test that was changed or deleted, with its reason; the reviewer checks that no security test was weakened
- [ ] T075 Run quickstart.md and record the results in `review-notes.md`
- [ ] T076 Check the accepted pictures as a whole: every screen of contracts/ui-routes.md is in the accepted lists of `pages.ts`; against `main`, the only pictures of 002 that changed are `/`, `/#menu`, `/series` and the four settings screens; those of the ten other admin screens and of `/auth/login` are the same files (FR-036, FR-041)
- [ ] T077 Open the PR "003: public site" with the commit range, review notes, design decisions and questions; name the amendment of principle VI and Ahmed's approval of 2026-12-22; do not merge

---

## Dependencies & Execution Order

- Setup → Foundational → US1 → US2 → US3. US1 comes first because every later page reads through it.
- US4, US5, US6, US7 and US8 need US1 and the parts of US2 they reuse (cards, rows, lesson page). They do not need each
  other, except that the home page's week and the mosque card arrive with US7 (T058, T059), and US8 uses that card.
- T062 and T063 are in the foundation because the lesson page (US2), the schedule (US7) and about (US8) read the mosque's
  details from them.
- T078 needs T006. Every test in `frontend/e2e/public/` and every picture of a public page needs T078.
- T084 comes right after T033, and T035–T039 wait for its result.
- T025 changes 002's code and touches nothing else, so it can go early; files seeded by T006 get their download name from it.
- The acceptance tasks (T080, T083, T085–T088, T090, T092) wait for Ahmed. Polish is last.
- Parallel: T005, T006, T009, T010 and T062 after T004; T017 with T018, T081 and T082; T019, T022, T024, T025, T028 together;
  T030, T031 and T036; T043 with T044; US5, US6 and US7 by separate builders once US2 is accepted, as long as
  `public_handlers.go`, the frozen route list and `pages.ts` are merged one at a time; T066–T071.

## Implementation Strategy

1. **MVP**: Phases 1–4 are the milestone's "done when" without resume; Phase 5 adds resume, which the milestone also
   names.
2. Then US4 (the front door), US5, US7, US6, US8. Ahmed accepts each phase before the screens of the next one.
3. Polish, quickstart, PR.
