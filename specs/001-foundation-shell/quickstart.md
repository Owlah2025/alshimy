# Quickstart and validation: Foundation Shell (001)

Run these after the slice is built. Each step names the requirement it proves.

## Prerequisites

Docker with Compose, Go (version in `backend/go.mod`), Node 22, ripgrep (`rg`). The full guide
is `docs/LOCAL_DEVELOPMENT.md`.

## 1. Start the stack (FR-008, SC-003)

```bash
docker compose -f backend/docker-compose.yml up -d --build
```

Expected: `postgres`, `redis`, `mailpit`, `minio` (the `pgsty/minio` image) and `minio-init`
start, then `api`, `worker` and `web`; `http://localhost:3000` serves the site; Mailpit is on
`http://localhost:8025`. Every value the stack needs is in `docker-compose.yml`;
`backend/.env.example` is for running the API outside Docker.

## 2. Create the first admin (US2)

The command reads the temporary password from `BOOTSTRAP_ADMIN_PASSWORD` (it has no password flag,
on purpose) and refuses to create a second admin.

```bash
cd backend
BOOTSTRAP_ADMIN_PASSWORD='choose-a-temporary-passphrase' \
DATABASE_URL='postgres://alshimy:alshimy@localhost:5432/alshimy?sslmode=disable' \
PASSWORD_SCREEN_MODE=deterministic \
go run ./cmd/bootstrap-admin \
  -email you@example.com \
  -display-name "مدير الموقع" \
  -operation-id local-first-admin \
  -principal "$(whoami)@localhost"
```

`PASSWORD_SCREEN_MODE=deterministic` is the development password screen; production uses the
compromised-password check.

Expected: `created Administrator you@example.com … the credential is CHANGE_REQUIRED`; signing in at `/auth/login` with that email and
password forces a password change, then `/admin` shows the admin layout.

## 3. Check the schema (FR-006, US3)

```bash
cd backend && go test -tags=integration ./internal/db/ -run 'TestBaselineTables|TestBaselineVersion'
```

Expected: pass; the table list equals `data-model.md`.

## 4. Check that Gradex is gone (FR-001, FR-004, SC-002)

```bash
./scripts/product-guard.sh
```

Expected: `product-guard: ok`. The guard looks for the old product name everywhere except the
documents that name it on purpose (`docs/`, `specs/`, `README.md`, `CLAUDE.md`, `.specify/`), and
for the words of removed capabilities (entitlements, bundles, instructors, coupons, trusted devices)
as whole words in `backend/`, `frontend/`, `scripts/` and `.github/`.

## 5. Look at the layouts (US1, US4, SC-001)

```bash
cd frontend && npm run screenshots -- / /series /admin /styleguide
```

This uses the Playwright e2e harness, so PostgreSQL, Redis and Mailpit must be running and Chromium
installed (`npx playwright install chromium`). Admin pages are taken signed in as the seeded admin.

Expected: 16 pictures (4 pages × 390/1440 px × light/dark) in `frontend/screenshots/<branch>/`. Put them next to
`design/screens/Main.png`, `Menu.png`, `NavBar.png`, `HomeDesktop.png`, `AdminSidebar.png`,
`Tokens-1.png`…`Tokens-3.png` for the review. Run the command again: the hashes match (SC-006).

## 6. Permissions (US2, SC-007)

```bash
cd frontend && npx playwright test e2e/admin-access.spec.ts
```

Expected: a signed-out visitor is sent to sign in, a student gets "not allowed", an admin sees the
sidebar; the API returns 401/403/204 for `GET /api/v1/admin/ping`.

## 7. Accessibility and English routes (FR-005, FR-021, SC-005)

```bash
cd frontend && npx playwright test e2e/a11y.spec.ts e2e/layout.spec.ts
```

Expected: zero axe violations on `/`, `/admin`, `/auth/login`; `/en` returns 404; the menu
dialog traps and returns focus.

## 8. Full checks (FR-023, SC-004)

```bash
cd backend && gofmt -l . && go vet ./... && go vet -tags=integration ./... && go test -race ./...
cd frontend && npm ci && npm run lint && npm run typecheck && npm test
```

Expected: all pass locally and in CI.
