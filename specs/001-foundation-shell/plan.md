# Implementation Plan: Foundation Shell

**Branch**: `001-foundation-shell` | **Date**: 2026-12-18 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/001-foundation-shell/spec.md`

## Summary

Cut the Gradex codebase down to what alshimy.com reuses (identity with email codes, sessions,
audit, email, queue/outbox/worker, storage, the media pipeline without protection, rate limits),
rename it, make the web app Arabic-only, replace 63 migrations with one baseline, and build the
design foundation from `DESIGN_SYSTEM.md` and the prototype: tokens, fonts, pattern, restyled
components, the public layout (header, menu drawer, bottom navigation, footer, player slot), the
admin layout (sidebar), a style-guide page and a screenshot harness. Every non-built page is a
coming-soon page inside the right layout. Research is in [research.md](research.md).

## Technical Context

**Language/Version**: Go (version pinned in `backend/go.mod`, 1.26.x); TypeScript 5 with Node 22

**Primary Dependencies**: Gin, pgx, asynq/go-redis, Resend client (backend); Next.js 15, React,
Tailwind 3, Radix UI, class-variance-authority, lucide-react, next-themes, hls.js (frontend) — all
already in Gradex; none added

**Storage**: PostgreSQL 16; Redis 7 (queue); S3-compatible object storage (MinIO locally, R2 later)

**Testing**: `go test` (unit, `-tags=integration` against Postgres); frontend unit tests with
the Node test runner as Gradex runs them (`npm test`: compile with `tsconfig.test.json`, then
`node --test`; the `legal:check` step and `GRADEX_E2E_TMP_DIR` go with the rename and legal
removal); Playwright end-to-end, `@axe-core/playwright`, Playwright screenshots

**Target Platform**: Linux containers (Docker Compose locally and in CI); modern mobile and
desktop browsers

**Project Type**: Web application — Go API + worker, Next.js web app

**Performance Goals**: Layout pages score ≥ 90 on Lighthouse mobile performance and accessibility
locally (the home page has no media yet); no layout shift from fonts or theme

**Constraints**: Arabic only, RTL; tokens only; no third-party requests from the browser (fonts
self-served); no new dependencies; no secrets in the repository

**Scale/Scope**: Delete roughly 29k lines of backend packages, most of `httpapi`, 60+ e2e suites and
~20 frontend route trees; add ~20 small route files, 6 layout components, the style guide and 4
e2e specs

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Product docs**: ✅ every FR traces to `PRD.md` §8 (M1), `ARCHITECTURE.md` reuse map,
  `DESIGN_SYSTEM.md`, `BUSINESS_RULES.md`. Working defaults named in the spec (desktop from
  1024 px, self-served fonts, coming-soon wording, tablet widths).
- **II. Prototype**: ✅ artboards named (NavBar, Menu, MiniPlayer, Main and HomeDesktop chrome,
  AdminSidebar, Tokens); tokens only, guarded by a test (R7); screenshots at 390/1440 light/dark by
  the harness (R8).
- **III. Gradex reuse**: ✅ the keep/adapt/delete inventory is in R1, R2, R5, R6; no new
  dependency or service.
- **IV. Arabic RTL and accessibility**: ✅ `lang="ar" dir="rtl"`, locale routes removed, logical
  properties, axe checks in CI, light and dark.
- **V. Server-enforced rules and security**: ✅ roles reduced to admin/student at the schema level;
  admin pages gated on the server by `GET /admin/ping`; kept security tests stay (FR-022).
- **VI. Religious content integrity**: ✅ no religious text is created; coming-soon blocks and
  site configuration hold names only; prototype sample data is used only in test fixtures.
- **VII. Traceability and tests**: ✅ BR-G1, G2, G6, G7, A4, A6, C6, T1 cited; each SC has a
  verification in [quickstart.md](quickstart.md). No required journey falls in this slice except
  admin access.
- **VIII. Simple, reusable**: ✅ sheikh identity in site configuration (R11); no tenancy.

**Post-design re-check**: ✅ no change. The media pipeline keeps its tables with a neutral owner
reference instead of lesson keys (data-model.md) — the simplest way to keep it compiling and
tested without building lessons early.

## Project Structure

### Documentation (this feature)

```text
specs/001-foundation-shell/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── http-api.md
│   └── ui-routes.md
├── checklists/requirements.md
└── tasks.md            # /speckit-tasks
```

### Source Code (repository root)

```text
backend/
├── cmd/{api,worker,migrate,migrate-to-version,bootstrap-admin,email-preview,
│        email-preflight,enhancement-drain,storage-fixture,e2e-seed}/
├── internal/
│   ├── identity/  auth/  admin/ (audit only)  email/  outbox/  queue/  storage/
│   ├── media/  ratelimit/  requestid/  problem/  logging/  health/  config/  db/
│   ├── httpapi/   (router rebuilt; identity, session, recovery, health, admin ping)
│   └── db/migrations/0001_baseline.{up,down}.sql
├── docker-compose.yml   (adds api, worker, web services)
└── .env.example

frontend/
├── public/pattern-gold-soft.svg, icons
├── src/
│   ├── app/
│   │   ├── layout.tsx              (lang=ar, dir=rtl, fonts, ThemeProvider)
│   │   ├── (public)/layout.tsx     + page.tsx and coming-soon routes
│   │   ├── (auth)/auth/...         (kept Gradex flows)
│   │   ├── admin/layout.tsx        + coming-soon routes
│   │   └── styleguide/page.tsx     (404 in production)
│   ├── components/
│   │   ├── ui/        (restyled base components)
│   │   ├── layout/    site-header, menu-drawer, bottom-nav, site-footer,
│   │   │              player-slot, desktop-header, admin-sidebar, coming-soon
│   │   └── brand/     star-mark
│   ├── config/site.ts               (R11)
│   └── lib/strings.ts               (Arabic UI strings; replaces lib/i18n)
├── e2e/ layout.spec.ts, admin-access.spec.ts, a11y.spec.ts, visual/ (harness)
└── tailwind.config.ts, src/app/globals.css (tokens)

docs/history/gradex/   (Gradex docs moved here)
```

**Structure Decision**: keep Gradex's two-app layout (`backend/`, `frontend/`); the change is
subtraction plus a new layout layer in `frontend/src/components/layout`.

## Implementation phases (sequenced for small, reviewable commits)

1. **Backend subtraction**: delete the packages in R1 "Delete" and commands in R2; adapt
   `identity`, `auth`, `email`, `media`, `admin`, `config`, `db`; rebuild `httpapi/router.go`;
   baseline migration; add `/admin/ping`. Exit: `go build`, `go vet`, `go test -race` green.
2. **Rename**: module path and every product name (R4). Exit: the `rg` check passes.
3. **Frontend subtraction**: delete routes, components, libs, packages and e2e suites (R5, R6);
   Arabic-only root layout; auth routes under `/auth/...`. Exit: typecheck, lint, tests green.
4. **Design foundation**: tokens, fonts, theme, pattern, icons, restyled `ui/*` (R7, R9, R10).
5. **Layouts**: public layout (mobile + desktop), menu drawer, bottom nav, footer, player slot;
   admin layout and sidebar; coming-soon pages; "not allowed" page; site configuration (R11).
6. **Style guide and harness**: `/styleguide`, screenshot command, determinism check (R8).
7. **Local stack and CI**: compose services, `.env.example`, guide; CI jobs for screenshots and
   axe; docs moved to `docs/history/gradex/`.
8. **Review package**: screenshots next to `design/screens/*`, design decisions listed, docs
   updated (`ARCHITECTURE.md` reuse map marked done).

## Complexity Tracking

No constitution violations.
