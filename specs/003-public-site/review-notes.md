# Review notes: 003 Public Site

Builder notes for the reviewer. The builder does not approve this slice.

Commit range: `d27cad1..003-public-site`. `main` is at `0a8f944` (the 002 merge). The spec documents were committed on this
branch before the build; the build starts after `d27cad1`.

## Baseline before any change (T001)

Taken on 2026-12-22 at `d27cad1` (spec documents only, no code changes since `main`), with Go 1.26.5 and Node 22.24.0,
against PostgreSQL 16.14, Redis 7.4, MinIO and Mailpit in containers of their own.

| Check | Result |
|---|---|
| CI on `d27cad1` (run 51045191530) | green |
| `cd backend && gofmt -l .` | pass (no files) |
| `go build ./...` | pass |
| `go vet ./...`, `go vet -tags=integration ./...` | pass |
| `go test -race ./...` | pass (24 packages with tests, all `ok`) |
| `go test -tags=integration` (every package but `internal/storage`, as CI runs it) | pass (25 packages with tests, all `ok`) |
| `go test -tags=integration ./internal/storage/...` (against MinIO) | pass |
| `cd frontend && npm ci` | pass |
| `npm run lint` | pass, no warnings |
| `npm run typecheck` | pass |
| `npm test` | pass (166 tests, 0 failures) |
| `npm run build` | pass |

`main` had not moved since `0a8f944`, so there was nothing to rebase.

## The assumptions about 002 (T002)

`origin/main` is still `0a8f944`, the commit on which A1–A24 were checked, so nothing changed since then. They stand as
written, A3, A4 and A5 included; `data-model.md` and the visibility table needed no correction.

## Product documents (T003)

- `b5b8788` holds the wording that Ahmed approved for principle VI and nothing else, with one line that is not in the
  approved text: the gate of `.specify/templates/plan-template.md` said "placeholders only" and now says the same as the
  principle.
- The answers of 2026-12-22 are in `PRD.md`, `ARCHITECTURE.md` and the MiniPlayer row of `DESIGN_SYSTEM.md`.

## Choices the reviewer should know about

None yet.

## New interface words

None yet.

## Acceptance

| Phase | Shown on | Ahmed's answer | Baselines commit |
|---|---|---|---|
| US1 (T080) | | | |
| US2 (T083) | | | |
| US3 (T085) | | | |
| US4 (T086) | | | |
| US5 (T087) | | | |
| US6 (T088) | | | |
| US7 (T090) | | | |
| US8 (T092) | | | |
