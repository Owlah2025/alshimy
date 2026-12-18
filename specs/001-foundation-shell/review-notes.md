# Review notes: 001 Foundation Shell

Builder notes for the reviewer. The builder does not approve this slice.

## Baseline before any change (T002)

Taken on 2026-12-18 on `main` at `9c6c5ad` (the Gradex code, unchanged), with Go 1.27.5 (the
module declares `go 1.26.5`) and Node 22.24.0.

| Check | Result |
|---|---|
| `cd backend && go build ./...` | pass |
| `go vet ./...` | pass |
| `go vet -tags=integration ./...` | pass |
| `go test ./...` | pass (33 packages with tests, all `ok`) |
| `cd frontend && npm ci` | pass |
| `npm run typecheck` | pass |
| `npm run lint` | pass, no warnings |
| `npm test` | pass (1080 tests, 0 failures) |

## Questions for Ahmed

_None yet._
