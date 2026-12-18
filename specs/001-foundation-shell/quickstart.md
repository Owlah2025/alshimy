# Quickstart and validation: Foundation Shell (001)

Run these after the slice is built. Each step names the requirement it proves.

## Prerequisites

Docker with Compose, Go (version in `backend/go.mod`), Node 22.

## 1. Start the stack (FR-008, SC-003)

```bash
cp backend/.env.example backend/.env        # development defaults, no real secrets
docker compose -f backend/docker-compose.yml up -d --build
```

Expected: `postgres`, `redis`, `mailpit`, `minio`, `api`, `worker` and `web` are healthy;
`http://localhost:3000` serves the site; Mailpit is on `http://localhost:8025`.

## 2. Create the first admin (US2)

```bash
docker compose -f backend/docker-compose.yml exec api bootstrap-admin --email you@example.com
```

Expected: the command prints a one-time password; signing in at `/auth/login` forces a password
change, then `/admin` shows the admin layout.

## 3. Check the schema (FR-006, US3)

```bash
cd backend && go test ./internal/db/... -run TestBaselineTables
```

Expected: pass; the table list equals `data-model.md`.

## 4. Check that Gradex is gone (FR-001, FR-004, SC-002)

```bash
rg -i gradex --glob '!docs/history/**' --glob '!README.md'
rg -i -e 'entitlement' -e 'bundle' -e 'instructor' -e 'coupon' -e 'trusted_device' \
   --glob '!docs/**' --glob '!specs/**'
```

Expected: no matches.

## 5. Look at the layouts (US1, US4, SC-001)

```bash
cd frontend && npm run screenshots -- / /series /admin /styleguide
```

Expected: 16 pictures in `frontend/screenshots/<branch>/`. Put them next to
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
