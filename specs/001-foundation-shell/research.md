# Research: Foundation Shell (001)

Inventory taken on 2026-12-18 from commit `1df8568` (Gradex unchanged). Every decision below
follows constitution III: keep what later specs reuse, delete the rest, invent nothing.

## R1. Backend packages (`backend/internal/`)

Size is non-test Go lines; "depends on" lists internal imports that must be cut.

| Package | Lines | Decision | Notes |
|---|---:|---|---|
| `config` | 1 680 | **Adapt** | Drop settings of removed features (payments, devices, academic, WhatsApp, Tap); variables keep their unprefixed names (`APP_ENV`, `S3_ENDPOINT`, …); only Gradex-named ones are renamed |
| `db` | 958 | **Adapt** | Drop the `catalogpublic` import; new baseline migration (R3) |
| `identity` | 11 499 | **Adapt** | Keep accounts, credentials, sessions, email OTP, password change, recovery, action secrets, security events, bootstrap, HIBP, policy. Delete devices (`device*.go`), academic profile and admission academic parts, staff invitations, WhatsApp/contact phone, contact reminder, policy acceptances (registration no longer asks to accept Gradex terms), display-name rules tied to instructors. Roles: `admin`, `student` only |
| `auth` | 469 | **Adapt** | Remove `entitlement.go` and `fake_entitlements` |
| `email` | 1 984 | **Adapt** | Keep Resend, Mailpit, renderer, dispatcher, preflight. Delete contact reminder and every template not in `BR-T1` (keep verification code and password reset; answers arrive in spec 006) |
| `outbox`, `queue`, `storage`, `ratelimit`, `requestid`, `problem`, `logging`, `health` | 3 400 | **Keep** | No removed dependencies |
| `media` | 11 635 | **Adapt** | Keep the asset pipeline: uploads (multipart), scan, validation, ffmpeg processing, HLS renditions, thumbnails, outbox dispatch, recovery, worker. Delete course/lesson binding, `delivery_lesson_preview.go`, `delivery_watermark.go`, entitlement- and playback-gated delivery, `catalogpublic` use. Assets get a neutral owner reference; spec 002/005 binds them to lessons |
| `admin` | 4 356 | **Adapt** | Keep `audit.go`, `audit_context.go`. Delete activity review, user 360, metrics, inbox, export, media failures (the dashboard is rebuilt in a later spec) |
| `httpapi` | 15 355 | **Adapt** | Keep middleware, observability, problem binding, health, identity, session and recovery handlers, anonymous session, admission security and the rate-limit wrappers they use. Delete every academic, access, admin (except a new `GET /api/v1/admin/ping` for the role check), authoring, bundle, catalog, device, instructor, learning, moderation, playback, profile, review, roster, staff, subject and media-delivery handler. Rebuild `router.go` from what remains |
| `academic`, `access`, `catalog`, `catalogpublic`, `entitlement`, `instructorprofile`, `learning`, `legacymigrate`, `playback` | 28 773 | **Delete** | Products this site does not have |

## R2. Commands (`backend/cmd/`)

| Keep | Adapt | Delete |
|---|---|---|
| `api`, `worker`, `migrate`, `migrate-to-version`, `bootstrap-admin`, `email-preview`, `email-preflight`, `enhancement-drain`, `storage-fixture` | `e2e-seed` (accounts only: one admin, one student) | `catalog-import`, `catalog-migrate`, `contact-reminder`, `device-cutover`, `e2e-material-fixture`, `e2e-media-diagnostic`, `loadtest-capture` |

## R3. Database: one fresh baseline

- **Decision**: replace the 63 Gradex migrations with `0001_baseline.up.sql` / `.down.sql`
  generated from the kept code's queries, and keep the migration runner.
- **Tables kept**: `accounts`, `password_credentials`, `sessions`, `session_credentials`,
  `identity_action_secrets`, `identity_security_events`, `bootstrap_operations`, `audit_events`,
  `outbox_events`, `outbox_protected_payloads`, `transactional_email_activation`,
  `transactional_email_deliveries`, `transactional_email_attempts`, `upload_intents`,
  `media_assets`, `media_asset_versions`, `processing_attempts`, `scan_attempts`,
  `validation_attempts`, `video_renditions`, `media_thumbnail_variants`,
  `media_thumbnail_cleanup`, `media_callback_receipts`, `media_copy_jobs`,
  `media_outbox_dispatches`, `media_auto_enhancement_recovery`. Email codes and reset secrets
  live in `identity_action_secrets`. Details in `data-model.md`.
- **Rationale**: there is no Gradex data to keep; 63 migrations of tables we then drop would be
  noise for every future reader.
- **Alternatives**: keep history and add drop migrations — rejected (slower to read, nothing to
  preserve).
- **Check**: a test applies the baseline to an empty database and asserts the exact table list.

## R4. Rename

- Go module `github.com/Owlah2025/gradex/backend` → `github.com/Owlah2025/alshimy/backend`
  (mechanical rewrite of imports, then `gofmt`).
- npm package name, Docker image and container names, compose project name, cookie names, any
  Gradex-named env variable, email sender name, page titles, OpenGraph data,
  `robots.ts`, `sitemap.ts`, icons.
- **Check**: `rg -i gradex --glob '!docs/history/**' --glob '!README.md'` returns nothing.

## R5. Frontend routes and components

| Area | Keep / adapt | Delete |
|---|---|---|
| `src/app` | root `layout.tsx`, `not-found.tsx`, `robots.ts`, `sitemap.ts`, `(auth)/login`, `register`, `recover` (+ `reset`), `verify-email`, `password-change` | `[locale]/*`, `ar/*`, `en/*`, `instructor/*`, `staff/*`, `opengraph-image.tsx` (recreated with the new identity) |
| `src/components` | `ui` (restyle), `layout` (rewrite), `auth`, `common`, `media` (player only, protection removed), `providers.tsx` | `academic`, `access`, `account` (Gradex profile), `admin` (Gradex screens), `brand` (Gradex marks), `catalog`, `contact`, `instructor`, `landing`, `learning`, `legal`, `sections`, `staff`, `v3` |
| `src/lib` | `api`, `identity`, `formatters`, `utils.ts`, `types.ts` (trimmed) | `academic`, `contact`, `legal`, `navigation` (rebuilt), `i18n` (replaced by one Arabic strings module) |
| Packages | Next 15, React, Tailwind, Radix, `class-variance-authority`, `lucide-react`, `next-themes`, `hls.js`, `@playwright/test`, `@axe-core/playwright` | `@dnd-kit/*` (returns with lesson ordering in 002 only if needed), `libphonenumber-js`, `@noble/hashes` (unless kept code uses it) |

New routes in this feature: `(public)` group with the public layout (`/` and coming-soon pages for
`/series`, `/lectures`, `/ask`, `/qa`, `/schedule`, `/about`, `/search`, `/me`, `/exams`), `admin`
group with the admin layout (`/admin` and coming-soon pages per sidebar item), `/styleguide`
(non-production only). See `contracts/ui-routes.md`.

## R6. End-to-end suites, scripts, tools, CI

- `frontend/e2e`: keep `global-setup.ts`, `global-teardown.ts`, `mailpit.ts`, `session/`,
  `auth-password-and-recovery.spec.ts`, `s13-mandatory-password-change.spec.ts` (adapted). Delete
  the other 60+ suites (they test removed products) and the Playwright configs for playback
  recovery, media authoring and S3 performance. Add `layout.spec.ts`, `admin-access.spec.ts`,
  `a11y.spec.ts` and the screenshot harness (R8).
- `scripts/`: delete `agy-review.sh`, `s5-convergence-gate.sh`, `student-preview.sh`,
  `review-containment-check.sh`, `applied-migrations.sha256`; keep and adapt `docs-guard.sh`
  (pointed at `docs/product/`) and `expose-guard.sh`.
- `tools/catalog-curation`: delete.
- `.agents/skills`: keep the SpecKit and guard skills; delete `impeccable`, `gsd-mvp-phase` if
  unused (optional cleanup).
- `frontend/package.json` scripts: `test` drops `legal:check` and renames `GRADEX_E2E_TMP_DIR`;
  `legal:*`, `test:s2-ui` and the playback/media-authoring/S3 e2e scripts are removed;
  `screenshots` is added.
- `backend/docker-compose.yml` today runs only `postgres`, `redis`, `mailpit`, `minio`; this
  feature adds `api`, `worker` and `web` services for the one-command local stack (FR-008).
- `.github/workflows/ci.yml`: keep the backend and frontend jobs; add the layout screenshot and
  accessibility checks; remove steps tied to deleted suites.

## R7. Design tokens and theming

- **Decision**: implement `DESIGN_SYSTEM.md` §2 exactly: the `sh.*` ramp in
  `tailwind.config.ts`, the semantic HSL variables in `globals.css` for `:root` and `.dark`, the
  radii 6/8/12/20/pill, the 4 px grid, motion 120/200/320 ms. Gradex's `gx.*` ramp is removed.
- Theme: keep `next-themes` with `attribute="class"`, `defaultTheme="system"`, storage key
  `alshimy-theme`, and the inline script it injects (no flash on load).
- **Guard**: a unit test fails if a component file under `src/components` contains a hex colour
  literal (adapting Gradex's `design-tokens.test.ts`).

## R8. Screenshot harness

- **Decision**: a Playwright project `visual` with four configurations (390×844 light/dark,
  1440×900 light/dark), `reducedMotion: 'reduce'`, a fixed clock (`2026-12-18T09:00:00+02:00`),
  `document.fonts.ready` awaited, and caret/animations disabled. `npm run screenshots -- <paths…>`
  writes `frontend/screenshots/<branch>/<page>-<width>-<theme>.png` (git-ignored).
- **Baselines**: after Ahmed accepts the layouts, `toHaveScreenshot` baselines for the layout
  pages are committed and checked in CI (constitution II).
- **Determinism** is checked by running the command twice in CI and comparing hashes (SC-006).
- **Alternatives**: Storybook + Chromatic — rejected (new dependency and hosted service).

## R9. Fonts

- **Decision**: `next/font/google` for Amiri (400, 700) and IBM Plex Sans Arabic (400, 500, 600,
  700) with `subsets: ['arabic', 'latin']`, `display: 'swap'`. next/font downloads the files at
  build time and serves them from the site, so visitors make no request to Google. Alexandria and
  IBM Plex Mono are removed.

## R10. Icons and pattern

- `lucide-react` (already a dependency), stroke width 1.75, sizes from the prototype (18 in lists
  and sidebar, 22 in headers, 24 in the bottom navigation).
- The pattern tile is copied to `frontend/public/pattern-gold-soft.svg` and used by one utility
  class `bg-pattern` (navy background + tile, 56 px).

## R11. Site configuration

- **Decision**: `frontend/src/config/site.ts` and the API config read the sheikh's name, the mosque
  line, the site name and channel links from environment variables with defaults
  (`SITE_SHEIKH_NAME`, `SITE_MOSQUE_LINE`, `SITE_NAME`, `SITE_YOUTUBE_URL`, …). Spec 002 moves them to an admin-editable `site_settings` table.
  Components read them only through this module (`BR-G7`).

## R12. Email verification and password reset

- Verification already uses 6-digit email codes (`identity/email_otp.go`). Password reset uses a
  one-time secret sent by email (`identity/recovery.go`). Both are kept working as they are; spec
  007 changes reset to a 6-digit code (`BR-A4`) and adds the three-part name (`BR-A1`).

## R13. Admin role check without admin features

- `GET /api/v1/admin/ping` returns 204 for admins, 401 when signed out and 403 for students. The
  admin layout calls it on the server before rendering. It gives the permission model a real,
  tested endpoint until spec 002 adds admin features.

## Deferred (not this feature)

- A privacy page: not in the PRD; raise in the launch checklist (spec 010).
- Admin-editable settings, the admins list (max 4): spec 002 / settings slice.
- Deployment: spec 009.
