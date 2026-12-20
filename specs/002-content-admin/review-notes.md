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

## What could not run in the builder's sandbox

- **Browsers.** There is no Chromium in the sandbox, so Playwright (the e2e, a11y and layout suites),
  the screenshots and Lighthouse run only in CI on the pull request, as in 001.
- **MinIO and Docker.** No Docker daemon and no MinIO download, so the real-S3 tests and the compose
  stack run in CI only.

## Questions for Ahmed

None yet.
