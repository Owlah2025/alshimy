---
description: "Task list for 001 Foundation Shell"
---

# Tasks: Foundation Shell

**Input**: Design documents from `/specs/001-foundation-shell/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md),
[data-model.md](data-model.md), [contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: Requested by the spec (FR-022, FR-023, SC-004–SC-007). Test tasks come before the
implementation they cover inside each story.

**Rules for the builder** (constitution): read `docs/product/` and `design/README.md` first; UI
tasks name their artboard — open `design/prototype/<Name>.dc.html` for exact values and
`design/screens/<Name>.png` for the picture; tokens only; no religious text; never weaken a kept
security test. Commit after each task or small group, Conventional Commits.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel (different files, no dependency on an unfinished task)
- **[Story]**: US1–US4 from spec.md

---

## Phase 1: Setup

- [x] T001 Move every Gradex document still in `docs/` (all files and folders except `docs/product/` and `docs/history/`) to `docs/history/gradex/` with `git mv`, then fix the paths the frontend legal generator and the `t072` tests read, or delete those consumers if they are removed in T019/T020 (FR-007)
- [x] T002 Create the feature branch `001-foundation-shell` from `main` and confirm `backend` builds and `frontend` type-checks before any change, recording the baseline results in `specs/001-foundation-shell/review-notes.md`

---

## Phase 2: Foundational (blocking — delivers most of US3)

**Purpose**: subtract Gradex, rename, and lay the design foundation every layout uses.

### Backend subtraction (research R1–R3)

- [x] T003 Delete the packages `backend/internal/{academic,access,catalog,catalogpublic,entitlement,instructorprofile,learning,legacymigrate,playback}/`
- [x] T004 Delete the commands `backend/cmd/{catalog-import,catalog-migrate,contact-reminder,device-cutover,e2e-material-fixture,e2e-media-diagnostic,loadtest-capture}/`
- [x] T005 Adapt `backend/internal/identity/`: delete `device*.go`, `contact_reminder*.go`, `whatsapp*.go`, `staff*.go`, `invitation*.go`, and the academic-profile and policy-acceptance parts of `admission*.go` and `account_profile.go`; reduce `Role` to `RoleAdmin` and `RoleStudent` in `principal.go`/`policy.go`; keep email OTP, credentials, sessions, password change, recovery, action secrets, security events, bootstrap, and the compromised-password check (`compromised.go`, `hibp*.go`); keep their tests green
- [x] T006 [P] Adapt `backend/internal/auth/`: delete `entitlement.go` and fake entitlements from `fake.go`
- [x] T007 [P] Adapt `backend/internal/email/`: delete `contact_reminder*.go` and every template except the verification code and password reset (`BR-T1`); set the sender name from site configuration
- [x] T008 Adapt `backend/internal/media/`: delete `delivery_lesson_preview.go`, `delivery_watermark.go`, entitlement/playback-gated delivery in `delivery.go`/`delivery_hls.go`, and every reference to courses, lessons, `catalogpublic`, `entitlement`, `playback`; give assets the neutral `owner_kind`/`owner_id` reference from data-model.md; keep the pipeline tests green
- [x] T009 [P] Adapt `backend/internal/admin/`: keep `audit.go`, `audit_context.go` and their tests; delete every other file
- [x] T010 [P] Adapt `backend/internal/config/config.go` and `secret.go`: remove settings for removed features; add the site configuration keys from data-model.md with defaults
- [x] T011 Adapt `backend/internal/db/`: delete the Gradex rollback helpers and per-migration tests (`*_rollback.go`, `migrate_00*_integration_test.go`, `schema_*_integration_test.go`, the academic/course/subject migration tests), remove the `catalogpublic` import and Gradex fixtures from `e2equery`/`e2esafety`
- [x] T012 Create `backend/internal/db/migrations/0001_baseline.up.sql` and `.down.sql` holding only the tables in data-model.md (generate by applying the Gradex migrations to a scratch database and dumping the kept tables, then remove the listed columns, set `accounts.role` CHECK to `('admin','student')`, add the media owner columns); delete the 63 Gradex migration pairs; update `schema.go`
- [x] T013 Add `TestBaselineTables` in `backend/internal/db/schema_test.go` (integration tag) asserting the exact table list of data-model.md and that `role` accepts only `admin` and `student`
- [x] T014 Rebuild `backend/internal/httpapi/router.go` from the kept handlers (identity, session, recovery, admission security, anonymous session, health, observability, middleware, rate-limit wrappers, media completion and upload intents) and delete every handler file listed as removed in research R1; freeze the final method + path list in `specs/001-foundation-shell/contracts/http-api.md`
- [x] T015 Add `backend/internal/httpapi/router_routes_test.go` asserting the registered routes equal the frozen list in contracts/http-api.md
- [x] T016 [P] Adapt `backend/cmd/e2e-seed/` to seed one admin and one student only; keep `api`, `worker`, `migrate`, `migrate-to-version`, `bootstrap-admin`, `email-preview`, `email-preflight`, `enhancement-drain`, `storage-fixture` compiling
- [x] T017 Rename the Go module to `github.com/Owlah2025/alshimy/backend` in `backend/go.mod` and every import; run `gofmt`; `go build ./... && go vet ./... && go vet -tags=integration ./... && go test -race ./...` green
- [x] T018 Rename product names outside `docs/history/`: `backend/docker-compose.yml` (project, containers, images), cookie names in `httpapi`, email sender, `backend/Dockerfile`, `frontend/Dockerfile`, `frontend/package.json` name, `GRADEX_E2E_TMP_DIR` → `ALSHIMY_E2E_TMP_DIR`, comments citing Gradex specs (`identity/password.go`, `httpapi/router.go`, `httpapi/staff_contract_test.go` if kept)

### Frontend subtraction (research R5–R6)

- [x] T019 Delete routes `frontend/src/app/{[locale],ar,en,instructor,staff}/` and `opengraph-image.tsx`; move `(auth)` pages to `frontend/src/app/(auth)/auth/{login,signup,reset,verify-email,password-change}/` keeping their forms working (contracts/ui-routes.md)
- [x] T020 Delete `frontend/src/components/{academic,access,account,admin,brand,catalog,contact,instructor,landing,learning,legal,sections,staff,v3}/`, `components/common/language-toggle.tsx`, `config/{hero-media,university-logos}.ts`, `lib/{academic,contact,legal,navigation,i18n}/`, `scripts/generate-legal-content.mjs`; replace `i18n` uses with `frontend/src/lib/strings.ts` (Arabic strings for the kept auth forms and the new layouts)
- [x] T021 [P] Strip `frontend/src/components/media/protected-hls-player.tsx` to an unprotected `hls-player.tsx` (no tokens, no watermark, no download blocking — `BR-C6`); keep `hls-engine.ts`
- [x] T022 Update `frontend/package.json`: remove `@dnd-kit/*`, `libphonenumber-js`, `@noble/hashes` (if unused), the `legal:*`, `test:s2-ui`, playback/media-authoring/S3 e2e scripts; `test` without `legal:check`; add `screenshots`; delete `playwright.{playback-recovery,media-authoring,s3-performance}.config.ts`
- [x] T023 Delete every `frontend/e2e/*` suite and helper except `global-setup.ts`, `global-teardown.ts`, `mailpit.ts`, `session/`, `auth-password-and-recovery.spec.ts`, `s13-mandatory-password-change.spec.ts`; adapt the kept ones to the `/auth/...` paths
- [x] T024 Make `frontend/src/app/layout.tsx` Arabic only: `<html lang="ar" dir="rtl">`, no locale logic, metadata from `src/config/site.ts`; add `frontend/src/app/en/[[...slug]]/page.tsx` that calls `notFound()` (FR-005)
- [x] T025 [P] Rewrite `frontend/src/config/site.ts` as the single site configuration source (data-model.md keys, `SITE_*` env with defaults); components read names and links only from it (`BR-G7`)

### Design foundation (DESIGN_SYSTEM.md §2–§6; artboard Tokens)

- [x] T026 Replace the `gx.*` ramp with the `sh.*` ramp, radii 6/8/12/20/pill, font families `display`/`body`, and motion durations in `frontend/tailwind.config.ts` (§2.1, §4)
- [x] T027 Replace the token block in `frontend/src/app/globals.css` with the `:root` and `.dark` HSL variables of `DESIGN_SYSTEM.md` §2.2, exactly; add `.bg-pattern` (navy + `/pattern-gold-soft.svg`, 56 px) and copy `design/assets/pattern-gold-soft.svg` to `frontend/public/` (§5)
- [x] T028 Load Amiri (400, 700) and IBM Plex Sans Arabic (400, 500, 600, 700) with `next/font/google` (`subsets: ['arabic','latin']`, `display: 'swap'`) in `frontend/src/app/layout.tsx`; remove Alexandria and IBM Plex Mono (§3, research R9)
- [x] T029 [P] Configure `next-themes` in `frontend/src/components/providers.tsx`: `attribute="class"`, `defaultTheme="system"`, `storageKey="alshimy-theme"`, `disableTransitionOnChange` (FR-010)
- [x] T030 [P] Restyle `frontend/src/components/ui/button.tsx` with variants primary, gold, secondary, ghost, destructive and sizes per the Tokens artboard (components section)
- [x] T031 [P] Restyle `frontend/src/components/ui/{badge,tag}.tsx` for status, live and علم badges per the Tokens artboard
- [x] T032 [P] Restyle `frontend/src/components/ui/{input,textarea,select,field,password-input}.tsx` per the Tokens artboard (field) and the Ask artboard (labels, hints)
- [x] T033 [P] Restyle `frontend/src/components/ui/tabs.tsx` and add `frontend/src/components/ui/segmented.tsx` per the Series and Lesson artboards (tabs, segmented control)
- [x] T034 [P] Add `frontend/src/components/ui/switch.tsx` (`role="switch"`, 50×30, on-colour from a success token added to globals.css for the prototype's `#1E7A4C`, RTL knob) per DESIGN_SYSTEM.md §8 conventions and the Menu artboard
- [x] T035 [P] Restyle `frontend/src/components/ui/card.tsx` and add `frontend/src/components/ui/chip.tsx` per the Series artboard (cards, علم chips)
- [x] T036 [P] Add `frontend/src/components/brand/star-mark.tsx` (the 8-point star of the header, gold stroke) per the Main and AdminSidebar artboards
- [x] T037 Adapt `frontend/src/components/ui/design-tokens.test.ts` to fail on any hex colour literal in `frontend/src/components/**` (constitution II)

**Checkpoint**: backend and frontend build and test green; nothing of Gradex's products remains.

---

## Phase 3: User Story 1 — the site opens with the sheikh's identity and the approved look (P1) 🎯 MVP

**Goal**: public layout on mobile and desktop, light and dark, matching the prototype.

**Independent Test**: quickstart.md §5 and §7 for `/` and `/series` against `Main.png`, `Menu.png`,
`NavBar.png`, `HomeDesktop.png`.

### Tests for User Story 1

- [x] T038 [P] [US1] Write `frontend/e2e/layout.spec.ts`: mobile header, bottom nav with الرئيسية active on `/` and السلاسل on `/series`, menu opens/closes by button, Escape and outside tap with focus returned, desktop header at 1440 px and no bottom nav, theme choice persists across reloads, `/en` and `/en/x` return 404, coming-soon pages render inside the layout
- [x] T039 [P] [US1] Write `frontend/e2e/a11y.spec.ts`: axe (WCAG 2.2 AA) on `/`, `/series`, `/auth/login`, and `/admin` signed in as the seeded admin, in light and dark; skip link present; 44 px targets in header, bottom nav and sidebar (SC-005)

### Implementation for User Story 1

- [x] T040 [P] [US1] Build `frontend/src/components/layout/site-header.tsx` (mobile) per the Main artboard header: menu button, star mark + `SITE_SHEIKH_SHORT_NAME`, search link
- [x] T041 [P] [US1] Build `frontend/src/components/layout/menu-drawer.tsx` per the Menu artboard: Radix dialog from the start side, sheikh name and mosque line, the 8 items with lucide icons, dark-mode `switch`, admin entry, حسابي and اسأل الشيخ buttons; focus trap; reduced motion respected
- [x] T042 [P] [US1] Build `frontend/src/components/layout/bottom-nav.tsx` per the NavBar artboard: 4 items, active state from the pathname, 44 px targets
- [x] T043 [P] [US1] Build `frontend/src/components/layout/player-slot.tsx` per the MiniPlayer artboard (container styling only, hidden while nothing plays; the player is spec 003)
- [x] T044 [P] [US1] Build `frontend/src/components/layout/desktop-header.tsx` per the HomeDesktop artboard header: mark, full name, 6 links with the active underline, search, حسابي, اسأل الشيخ
- [x] T045 [P] [US1] Build `frontend/src/components/layout/site-footer.tsx` per the Main (mobile) and HomeDesktop (desktop) footers: pattern, name, mosque line, site links, channel links hidden when empty
- [x] T046 [P] [US1] Build `frontend/src/components/layout/coming-soon.tsx` (public and admin variants; wording listed as a design decision in review-notes.md)
- [x] T047 [US1] Assemble `frontend/src/app/(public)/layout.tsx` (skip link, landmarks, mobile < 1024 px vs desktop ≥ 1024 px, 1200 px container) and pages `frontend/src/app/(public)/{page.tsx,series,lectures,ask,qa,search,schedule,about,exams,me}/page.tsx` with coming-soon content and metadata

**Checkpoint**: US1 passes T038–T039 and matches the pictures.

---

## Phase 4: User Story 2 — only admins reach the admin area (P1)

**Goal**: server-enforced admin gate and the admin layout with the approved sidebar.

**Independent Test**: quickstart.md §2 and §6.

### Tests for User Story 2

- [x] T048 [P] [US2] Add `backend/internal/httpapi/admin_ping_test.go`: 204 for an admin session, 401 signed out, 403 for a student; and an identity test that a role other than `admin`/`student` cannot be stored
- [x] T049 [P] [US2] Write `frontend/e2e/admin-access.spec.ts`: signed-out → `/auth/login?next=/admin`; student → not-allowed page; admin → sidebar with الرئيسية active; each sidebar link lands on its coming-soon page with that item active

### Implementation for User Story 2

- [x] T050 [US2] Add `GET /api/v1/admin/ping` in `backend/internal/httpapi/admin_routes.go` behind the existing session and role middleware; add it to contracts/http-api.md
- [x] T051 [P] [US2] Add `frontend/src/lib/identity/require-admin.ts` (server-only) calling `/api/v1/admin/ping` with the request cookies and mapping 401/403 to redirect / not-allowed
- [x] T052 [P] [US2] Build `frontend/src/components/layout/admin-sidebar.tsx` per the AdminSidebar artboard: star mark, short name, لوحة التحكم, the 10 items in order with lucide icons, active state, hidden badges, عرض الموقع link
- [x] T053 [US2] Assemble `frontend/src/app/admin/layout.tsx` (calls `require-admin`, sidebar `flex: 1 1 248px` + content `flex: 999 1 560px`, stacks on narrow screens) and pages `frontend/src/app/admin/{page.tsx,series,import,questions,ijazah,exams,grading,templates,live,settings}/page.tsx` with the admin coming-soon block
- [x] T054 [P] [US2] Build `frontend/src/app/(public)/not-allowed/page.tsx` (design decision; listed in review-notes.md)
- [x] T055 [US2] Verify `bootstrap-admin` creates an `admin` with a forced password change and the flow ends in `/admin`; fix paths if the move to `/auth/...` broke a redirect

**Checkpoint**: US2 passes T048–T049.

---

## Phase 5: User Story 3 — the codebase holds only what alshimy needs (P1)

**Goal**: prove the subtraction, one-command local stack, CI green.

**Independent Test**: quickstart.md §1, §3, §4, §8.

### Tests for User Story 3

- [x] T056 [P] [US3] Add `scripts/product-guard.sh`: fails if `rg -i gradex` matches outside `docs/history/` and the README note, or if the removed-capability words of quickstart.md §4 match application code

### Implementation for User Story 3

- [x] T057 [US3] Add `api`, `worker` and `web` services to `backend/docker-compose.yml` (build from the two Dockerfiles, depend on healthy postgres/redis/minio/mailpit, run migrations on start)
- [x] T058 [P] [US3] Write `backend/.env.example` with development-only values and comments; confirm `.gitignore` covers `.env`
- [x] T059 [P] [US3] Write `docs/LOCAL_DEVELOPMENT.md` (start the stack, create the first admin, run checks) and link it from `README.md` (SC-003)
- [x] T060 [P] [US3] Delete `scripts/{agy-review.sh,s5-convergence-gate.sh,student-preview.sh,review-containment-check.sh,applied-migrations.sha256}` and `tools/catalog-curation/`; point `scripts/docs-guard.sh` at `docs/product/`; keep `scripts/expose-guard.sh` working
- [x] T061 [US3] Update `.github/workflows/ci.yml`: backend job unchanged in shape; frontend job runs lint, typecheck, `npm test`, the kept e2e suites, `layout`, `admin-access`, `a11y`; add a `guards` job running `scripts/product-guard.sh` and `scripts/docs-guard.sh`

**Checkpoint**: CI green on the branch.

---

## Phase 6: User Story 4 — builders can check screens against the prototype (P2)

**Goal**: style-guide page and screenshot harness.

**Independent Test**: quickstart.md §5.

### Tests for User Story 4

- [x] T062 [P] [US4] Add a test in `frontend/e2e/layout.spec.ts` (or `styleguide.spec.ts`) that `/styleguide` renders in development and returns 404 when `APP_ENV=production`

### Implementation for User Story 4

- [x] T063 [US4] Build `frontend/src/app/styleguide/page.tsx` reproducing the Tokens artboard sections in order: hero, light colours, dark colours with the dark preview card, the Gradex → alshimy mapping table, type scale, radii and spacing, icons, components, rules; production guard with `notFound()`
- [x] T064 [US4] Add the Playwright `visual` projects to `frontend/playwright.config.ts` (390×844 and 1440×900 × light and dark, `reducedMotion: 'reduce'`, fixed clock 2026-12-18T09:00:00+02:00, `document.fonts.ready`, animations and caret off)
- [x] T065 [US4] Add `frontend/e2e/visual/screenshots.spec.ts` and the `npm run screenshots -- <paths…>` script writing `frontend/screenshots/<branch>/<page>-<width>-<theme>.png` (git-ignored)
- [x] T066 [US4] Add a CI step that runs the screenshot command twice and fails if any hash differs (SC-006)

---

## Phase 7: Polish & Cross-Cutting Concerns

- [x] T067 [P] Update `docs/product/` for every behaviour this feature changed: `ARCHITECTURE.md` reuse map rows marked done with the final package list, `DESIGN_SYSTEM.md` notes for the switch and segmented components if their final values differ (constitution I)
- [x] T068 Visual check: run `npm run screenshots -- / /series /admin /admin/settings /styleguide /auth/login`; put each picture next to `design/screens/{Main,Menu,NavBar,HomeDesktop,AdminSidebar,Tokens-1,Tokens-2,Tokens-3}.png` in `specs/001-foundation-shell/review-notes.md`; list every difference as fixed or as a design decision (coming-soon wording, tablet widths 391–1023 px, not-allowed page) (constitution II)
- [x] T069 [P] Run Lighthouse mobile on `/` and `/admin` locally and record performance and accessibility scores (target ≥ 90) in review-notes.md
- [x] T070 List in review-notes.md every deleted test file with the removed capability it covered; the reviewer checks that no test of a kept capability (sessions, password policy, compromised-password check, rate limits, audit, admin authorisation) was deleted or weakened (FR-022, constitution V)
- [x] T071 Run every step of quickstart.md on a fresh clone and record the results in review-notes.md (SC-003)
- [ ] T072 After Ahmed accepts the layouts, commit `toHaveScreenshot` baselines for the layout pages and enable the baseline check in CI (constitution II)
- [x] T073 Hand the slice to the reviewer with the exact commit range `<main>..001-foundation-shell` and review-notes.md

---

## Dependencies & Execution Order

### Phase dependencies

- **Setup (Phase 1)** → **Foundational (Phase 2)** → user stories.
- Inside Phase 2: T003–T016 (backend) and T019–T025 (frontend) can run as two parallel tracks;
  T017–T018 (rename) after the backend track; T026–T037 (design foundation) after T024.
- **US1 (Phase 3)** and **US2 (Phase 4)** depend on Phase 2 and can run in parallel; US2's T053
  reuses `coming-soon.tsx` from T046.
- **US3 (Phase 5)** depends on Phase 2; T061 (CI) runs the suites written in US1, US2.
- **US4 (Phase 6)** depends on US1 (pages to photograph) and T026–T037.
- **Polish (Phase 7)** last; T072 waits for Ahmed.

### Parallel opportunities

- Phase 2: T006, T007, T009, T010 together; T030–T036 together (one component file each).
- US1: T040–T046 together (one component each), then T047.
- US2: T051, T052, T054 together after T050.

### Parallel example — User Story 1

```text
T040 site-header.tsx   T041 menu-drawer.tsx   T042 bottom-nav.tsx   T043 player-slot.tsx
T044 desktop-header.tsx   T045 site-footer.tsx   T046 coming-soon.tsx
→ then T047 (public layout and pages)
```

## Implementation Strategy

1. **MVP**: Phases 1–3 — the stripped, renamed codebase with the public layout Ahmed can look at.
2. Add US2 (admin gate and sidebar), then US3 (stack, guards, CI), then US4 (style guide, harness).
3. Polish: screenshots next to the prototype, design decisions listed, quickstart run, review.
4. Commit small; keep CI green after each phase; stop at each checkpoint to verify independently.
