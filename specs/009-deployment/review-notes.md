# Review notes: Deployment (009)

What a reviewer needs beside the plan: choices made while building, interface words, changed tests, checks. The plan was
approved on `81599a4`; the build starts on the branch of 003 with Ahmed's permission of 2026-12-22.

## Findings of the plan's review

Both were not blocking, and are built in:

1. `release.sh`, steps 7 and 8 of `contracts/operations.md`: every failure *until `opened` is written* leads to step 8, and a
   maintenance page that a stopped release left on counts as "it had been on".
2. The runbook (T057) says what to do after a release that ended with 3 behind `opened` and had migrated.

## Choices

Each is the simplest one that fits the documents. Ahmed can turn any of them round.

1. **T001.** 003 moved from `d7dc083` to `317eb14` in the page "not found" and in the answer for a lesson without sound. No
   assumption of the spec changed.
2. **T004.** The answers to Q2 (hide the links) and Q15 (006 builds the dashboard) are written into `PRD.md` as `[PROPOSAL]`,
   because Ahmed has not confirmed them. The order 003 → 009 → 004 is `[DECIDED]`: it is his.
3. **T006, T007.** Each program reads only its own new settings: the API the human check, the worker the clearing. So the worker
   does not refuse a missing human check, and neither can use the other's secret.
4. **T007, FR-022.** Errors of the configuration repeated the refused value ("got …"). A key typed into the wrong line of an env
   file would then stand in the output of `-check-config` and in a log. They name the setting and the allowed values now, and
   a test fills every setting with one word and looks for it in the errors. No rule changed.
5. **T007.** The three commands that load the API's configuration (`alshimy-migrate`, `alshimy-bootstrap-admin` and
   `enhancement-drain`) need the human check settings in production too. On the server they run in the API's container, which
   has them.
6. **T002.** The test folder "that has one of each" is made by `scripts/deploy-guard-test.sh` in a temporary place on every run.
   A made-up private key inside a public repository would set off every secret scanner, and the guard itself.
7. **T003.** The spike's file is the real `deploy/caddy/Caddyfile`, so what was proven is what is used. `SITE_LISTED` knows two
   words; Caddy does not start with a third, so a typing mistake cannot open the site to search engines or hide it unseen.

## Changed tests of earlier features

| Test | Change | Why |
|---|---|---|
| `config_test.go`, `cmd/api/compromised_source_test.go`, `cmd/bootstrap-admin/main_test.go`, `queue/connection_test.go` | their production settings have a human check | without one the production API does not start (FR-016) |
| `ci.yml`, "Refuse production down migrations" | the same three settings, with made-up values | the same |

## New interface words

None yet.

## Checks

| Check | Result |
|---|---|
| `go vet ./...`, `gofmt`, `go test ./...` after T007 | pass |

