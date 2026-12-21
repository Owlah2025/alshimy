# Review notes: 002 Content Admin

Builder notes for the reviewer. The builder does not approve this slice.

Commit range: `78c4989..002-content-admin` (`main` at `78c4989`, the 001 merge). The spec
documents were committed on this branch before the build (`43d1198`); the build starts after them.

## Baseline before any change (T001)

Taken on 2026-12-20 on `002-content-admin` at `43d1198` (spec documents only, no code changes since
`main`), with Go 1.27.5 (the module declares `go 1.26.5`) and Node 22.24.0, against local
PostgreSQL 16 and Redis 7.

| Check | Result |
|---|---|
| `cd backend && gofmt -l .` | pass (no files) |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `go vet -tags=integration ./...` | pass |
| `go test ./...` | pass (23 packages with tests, all `ok`) |
| `go test -tags=integration` (every package but `internal/storage`, as CI runs it) | pass (23 packages `ok`) |
| `cd frontend && npm ci` | pass |
| `npm run typecheck` | pass |
| `npm run lint` | pass, no warnings |
| `npm test` | pass (144 tests, 0 failures) |

`internal/storage` needs a real S3 server (MinIO). The sandbox cannot download MinIO, so those tests
run only in CI's Storage job, as in 001.

## Two builder sessions

The build started in one session (T001-T010) and continued in a second one from `3241fcd` (T011
onwards). The second sandbox has a Chromium, and MinIO and Mailpit built from their Go sources, so
from T011 on the real-S3 tests, the e2e suites and the pictures also run locally. There is still no
Docker daemon: the compose stack and the images run in CI only.

## Choices the reviewer should know about

1. **`golang.org/x/text` is now a direct module** (T011). It was already built in through pgx; the
   slug code uses its NFC composition. No module was added.
2. **Uploads always go in parts** (T012). The contract allowed "single or multipart". One way is
   simpler and safer: every upload can resume, and the existing multipart cleanup removes every
   abandoned one (FR-015); a separate single-PUT route would have needed its own cleanup. The kept
   single-PUT begin and completion routes are therefore not mounted; their service code stays for
   the thumbnails of spec 005.
3. **The admin boundary** (T012). Every new route under `/api/v1/admin/` is mounted through
   `adminBoundary` in `backend/internal/httpapi/admin_routes.go`: Origin and session CSRF for every
   request that is not a `GET`, then session, capability and admin role, and only then the body. The
   kept `POST /media/uploads` and its completion had no CSRF check before; they do now.
4. **`original_filename`** was added to `0002_content` (T012), because the editor shows the file's
   name (US1 scenario 4, AdminContent). The migration has not left this branch.
5. **Retry** of an upload also re-queues a verification that failed because storage was down, so a
   500 MB file is not sent twice. Bytes that were refused for what they hold cannot be retried.

## Tests changed on purpose

| Test | Change | Why |
|---|---|---|
| `httpapi/authorization_test.go` | The rows of the admin and media routes are gone from the matrix; every route under `/api/v1/admin/`, and every unclassified route, is swept automatically. New: the sweep covers every mounted admin route, and every admin mutation is refused without the right Origin and session CSRF token | T013, FR-020 |
| `httpapi/media_router_test.go` | New paths; the refused requests now carry a valid Origin and CSRF token, so the 403 can only be the capability, and its code is checked; the fake store counts every storage call, not only one | T012 |
| `cmd/api/main_test.go` | New paths; three more upload routes in the Origin/CSRF table | T012 |

## Questions for Ahmed

None yet.
