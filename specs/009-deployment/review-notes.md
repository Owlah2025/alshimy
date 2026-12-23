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
8. **T009.** The second try is made after every result that says nothing about the token: no answer, an answer that cannot be
   read, and Cloudflare's own `internal-error`, whose documented remedy is to repeat the request. The research names only the
   first. The key is the same both times, so a token is never spent twice.
9. **T009.** An answer that passes and names an error at the same time is treated as unreadable, not as a pass.
10. **T012.** The check is a required part of all three foundations of the router. An API without it does not start, and there
    is no switch to leave it out.
11. **T012.** The log's `admission_failure_stage` has one new word, `HUMAN_CHECK`, beside the field `human_check`.
12. **T010.** `ProductionAnonymousBootstrapPolicy` keeps 600 a minute for one address: every form asks for it, and it costs
    no password comparison. The research does not change it.
13. **T014.** Every check is a widget of its own, which is taken away once it has answered. A check is started when the form
    opens and again after a refusal, so the next try does not wait. A submit takes the check that is ready or running, and
    nothing else can use it afterwards.
14. **T014.** Cloudflare's error codes become D7's three messages like this: the site key is wrong or switched off, «خدمة التأكد
    مش شغالة»; its frame does not open, the browser is too old, or nothing happens for 30 seconds, «خطوة التأكد مافتحتش»;
    everything else, «مقدرناش نتأكد». While the visitor is being asked something there is no time limit of ours.
15. **T015.** When only the check failed, the password stays in its field. After a wrong password it is cleared, as before.
16. **T016.** An address is passed on only when it is made of the characters of an IP address, so neither a list nor a line
    break gets through.
17. **T017.** One fixture replaces `browser.newContext` for every suite, so a context that a spec opens by itself also gets the
    stand-in. `e2e/test.ts` is the only file that imports Playwright's own `test`.

## Changed tests of earlier features

| Test | Change | Why |
|---|---|---|
| `config_test.go`, `cmd/api/compromised_source_test.go`, `cmd/bootstrap-admin/main_test.go`, `queue/connection_test.go` | their production settings have a human check | without one the production API does not start (FR-016) |
| `ratelimit/limiter_test.go`: `TestProductionSessionPoliciesAdmitApprovedSameNATEnvelope`, `TestProductionLoginAdmissionAllowsFiveHundredDistinctBrowsersFromOneIPv4` | replaced by `…CountAddressesAndNotNetworks` and `TestProductionLoginBoundsOneAddress` | **stricter**: they demanded 500 sign-ins a minute from one address, for the campuses of Gradex. Q16 lowers it to 30 |
| `httpapi/*_test.go` | the foundations get a check that lets everybody through; three policies have their production names | the check is required now, and has its own tests in `human_check_test.go` |
| `auth-experience.test.ts`, `password-policy-and-recovery.test.ts` | the text they look for in the forms' source has the check around it | what they demand is unchanged: which fields sign-up sends, and that the server accepts before the screen does |
| `frontend/e2e/**/*.spec.ts` | they import `test` from `e2e/test.ts` | no suite may ask Cloudflare |
| `ci.yml`, "Refuse production down migrations" | the same three settings, with made-up values | the same |

## New interface words

Written by the plan (D7) and not yet seen by Ahmed on a screen.

| Where | Words |
|---|---|
| The four forms, when the check fails | «مقدرناش نتأكد إنك مش روبوت. جرّب تاني.» |
| The same, when it works for nobody | «خدمة التأكد مش شغالة دلوقتي. جرّب بعد شوية.» |
| The same, when the browser did not open it | «خطوة التأكد مافتحتش. اقفل مانع الإعلانات أو جرّب متصفح تاني.» |

## Checks

| Check | Result |
|---|---|
| `go vet ./...`, `gofmt`, `go test ./...` after T012 | pass |
| `internal/humancheck` with `-race`, three times | pass |
| `human_check_integration_test.go`: 400 forms without the check, on a real database | 0 passwords compared, 0 emails queued, one answer for a known and an unknown address |
| One of the four checks removed on purpose | the tests of the order and of the route tables fail |
| Frontend: `tsc`, `next lint`, unit tests | pass, 236 |
| `human-check.spec.ts` and `auth-password-and-recovery.spec.ts` on the production build | 21 passed |
| The same page once with Cloudflare's **real script** and its published test keys, by hand | passes unseen (box 0 px high) and signs in; asks in Arabic in a box of 65 px; fails with the first message |

