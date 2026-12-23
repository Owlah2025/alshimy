# Analysis: 009 Deployment

Run on 2026-12-22 following `/speckit-analyze` over spec.md, plan.md and tasks.md (and the design documents beside them)
against constitution v1.1.0, and against the code of `003-public-site` at `d7dc083`. The planner wrote and analysed these
documents in one session, so this is not a review; the reviewer checks them again. The findings V1–V14 come from the
reviewer's first round on `da758a0`, V15–V17 from the second on `b9baf9e`.

The SpecKit shell scripts could not run in this environment (its command list does not allow them), so the folder, the
templates and the prerequisites were handled by hand, in the same order: specify, clarify, plan, tasks, analyze.

## Findings

All were fixed in the documents, except O1–O5, which are open.

| ID | Category | Severity | Location | Finding | Resolution |
|----|----------|----------|----------|---------|------------|
| K1 | Constitution V | CRITICAL | `ARCHITECTURE.md` §9 | "Session list with sign-out everywhere" is required because there is no second factor, exists nowhere and belongs to no feature. Going online without it breaks the constitution | US8, FR-039, T024–T025; Q12 |
| K2 | Constitution V | HIGH | research R5 | One server does not need TLS to its own Redis, but the configuration refuses to start without it | Redis gets TLS; the check stays |
| C1 | Conflict | HIGH | research R2 | The first plan used Cloudflare's shared client certificate. Its page says it "is not exclusive to your account": anyone with an account there could reach the server | Our own certificate at zone level: R2, contracts/edge.md, T003, T031, T065 |
| C2 | Conflict | HIGH | contracts/http-api.md | The check before the form protection would use up a token on a request that the browser then repeats | The order in the contract; T011 tests it |
| C3 | Conflict | HIGH | research R6 | The check after the limits per account would let a script lock out the sheikh's address without passing it | The check comes first, behind a limit of its own |
| C4 | Conflict | HIGH | research R9 | "Roll back to the old images" does not work after a migration: `CheckSchemaAtLeast` refuses a newer database | Two kinds of release; the undo restores the backup and is asked for by hand |
| C5 | Conflict | HIGH | research R7 | A deploy job inside `ci.yml` is cancelled by the next push (`cancel-in-progress: true`) | A workflow of its own that never cancels |
| C6 | Conflict | MEDIUM | FR-005, 003 | 003 needs that no page is stored; Cloudflare's default does that, but a later rule could change it | The rehearsal and the check after each release look at the headers |
| U1 | Underspecified | HIGH | FR-008 | The brief and `PRD.md` §8 name four places that link to اسأل الشيخ. There are more dead ends: the desktop footer (`/qa`), the page a student lands on (`/me`), `/admin` itself, one settings tab, and seven admin pages | FR-008, FR-010, A11, T019, T020 |
| U2 | Underspecified | HIGH | A4 | The command for the first admin is only in the test image, together with the data seeder; the email check is in no image | T030 |
| U3 | Underspecified | MEDIUM | quickstart B4 | The first version moved `retired_at` of a file. The hourly job starts from the lesson's `deleted_at` | Corrected after reading `trash.go` and `attach.go` |
| U4 | Underspecified | MEDIUM | research R8 | The site's address is built into the web image, so the crawl of the rehearsal would leave the test site | T022 reads those addresses as the site under test |
| U5 | Underspecified | MEDIUM | contracts/operations.md | The first release has no version to return to | `release.sh --install` |
| U6 | Underspecified | MEDIUM | T037 | A release with a migration cannot be rehearsed, because 009 has none | A patched copy of the code, made by the rehearsal |
| E1 | Coverage | HIGH | FR-012 | A route added later could forget the check | T011 compares every open `POST` with two written tables |
| E2 | Coverage | MEDIUM | SC-010, FR-008, FR-021 | No task named them | T083, T019, T030, T072 |
| E3 | Coverage | MEDIUM | `PRD.md` §5.1 | "Service health, last backup, emails today" belong to a dashboard that no feature owns | Out of scope, named; Q15 and T004 propose 006 |
| I1 | Inconsistent | MEDIUM | `ARCHITECTURE.md` §10 | Backups in `alshimy-private/backups/`; an R2 key cannot be limited to a folder | Q7, a bucket of its own; T005 |
| I2 | Inconsistent | MEDIUM | research R17 | "A reload" is not enough for a setting that Caddy reads when it starts | `release.sh restart` |
| I3 | Inconsistent | LOW | research R15 | A new reason for ending sessions was planned; `LOGOUT_ALL` exists in the database and the code | Used; no migration |
| I4 | Inconsistent | LOW | `OPERATIONS_COSTS.md` §2, §5 | Contabo's plan names and the ports 80/443 are out of date | T005 |
| V1 | Conflict | CRITICAL | contracts/operations.md | A release with a database change could not run: its checks met its own maintenance page, the backup waited for the lock of the release that had started it, and the return asked an absent person for a date | A client certificate only the server has; the lock is inherited; `restore.sh --for-release`. FR-026, T031–T033, T037–T039, T045, and the rehearsal parts `migrate` and `migrate-broken` |
| V2 | Conflict | CRITICAL | contracts/configuration.md | The API would not start in production: `EMAIL_ENABLED=true` for both programs, the key for one | "Different for each service", tried with the real loader; T031 tests each program with exactly what Compose gives it |
| V3 | Conflict | HIGH | contracts/operations.md | `restart` only reloaded Caddy, so `SITE_LISTED=yes` would have been undone by its own check (I2 above was only half solved) | Compose makes changed containers new; `state/env-good/`; rehearsal part `settings` |
| V4 | Conflict | HIGH | T041 | GitHub starts `workflow_run` and `workflow_dispatch` only from the default branch, so the workflow could not be tried on its own branch | A temporary `push` trigger before the merge, T058 after it |
| V5 | Coverage | HIGH | T069 | No task made `app.env` on the server | T069, owner-checklist |
| V6 | Inconsistent | MEDIUM | T002 | The guard refused every value in an example file, although one is needed | Secret names only |
| V7 | Underspecified | HIGH | FR-021 | No written command for the first admin and for the email check, which take a secret from a person | `first-admin.sh`, `email-check.sh`; T056 |
| V8 | Coverage | MEDIUM | FR-036 | Only one of six certificates was watched | FR-036, T031, T047, T048, T057 |
| V9 | Underspecified | HIGH | contracts/operations.md | Who runs the gate, how it becomes root, and what the deploy user can write; images built by hand were not checked for green CI | "Who runs it", the `images` job; T035, T040, T041 |
| V10 | Conflict | HIGH | T070 | The workflow would run from the merge on, and GitHub makes a missing environment without protection | `DEPLOY_READY`; the order in T070; T058 looks |
| V11 | Underspecified | MEDIUM | contracts/operations.md | A new image of `postgres`, `redis` or `caddy` was never applied | Steps 4 to 6; rehearsal part `data-image` |
| V12 | Conflict | MEDIUM | contracts/operations.md | The checks after a return came from the newer version, so "`/ask` is 404" would fail once 006 is out | `deploy/checks.tsv` of the version being checked |
| V13 | Inconsistent | MEDIUM | contracts/edge.md | The header of `media.alshimy.com` had no task; "004 adds nothing" to the content policy was wrong | T066; 004's T050 adds Facebook's frame |
| V14 | Underspecified | MEDIUM | research R6 | Fixture mode did not say which site key it returns, and two suites that open the forms were not named | Cloudflare's published test key; T017 |
| V15 | Conflict | CRITICAL | contracts/operations.md | A migration that fails had no way back: only a failed check led to the return, the schema stayed dirty, and the next release stopped at reading its version. What a release does after a stopped one could be read as "skip the migration" | Every failure from step 5 on leads to step 8; "back to the start"; a restore goes into a new database; `rollback` finishes a stopped release. FR-026, US4 scenarios 6 and 7, T037–T039, T045, rehearsal parts `migrate-fails` and `stopped` |
| V16 | Underspecified | HIGH | contracts/operations.md | Nothing said what happens when the request as a visitor fails, after the page is off | `opened`; the page on again, 3, nothing restored; rehearsal part `visitor` |
| V17 | Conflict | MEDIUM | T041 | "An input" of a `push` trigger does not exist | `github.event_name == 'push'` |
| O1 | Closed 2026-12-23 | HIGH | Q1–Q16 | All answers were assumed, and the pictures of D1–D9 waited for his eyes | Ahmed accepted both; T026, T060 |
| O2 | Open | HIGH | research R2 | Caddy's pages were read after the first round and say what the plan needs, but not for this combination of Cloudflare's header, fixed ranges and two client certificates | T003, before anything is built on it |
| O3 | Open | MEDIUM | 003 | 003 is not merged; T040 and T084 (real phones) are open there | T001, T077 |
| O4 | Open | MEDIUM | owner-checklist | Contabo's page does not show a set-up fee, tax or the price after 24 months | T053, T063 |
| O5 | Open | MEDIUM | contracts/configuration.md | Whether the app's R2 key could remove a bucket lock was not stated on the page. The backup key is limited to objects and never in a container, but the locks are only as strong as this | T073 tries it with both keys and writes down the answer |

## Coverage

| | Count | With a task |
|---|---|---|
| Functional requirements | 41 | 41 |
| Success criteria | 10 | 10 |
| User stories | 8 | 8 |
| Tasks | 82 (57 local, 25 with Ahmed) | none without a requirement except T001, T023, T050–T055, which prepare or finish |

Checked by a script: every FR and SC of the spec is named in tasks.md and in the spec's table of checks; no task number is
used twice; every task number that a document mentions exists (T059 is kept free; T040 and T084 with "of
003" are tasks of 003).

## Constitution

No violation is left. K1 would be one if Ahmed answered Q12 with "later"; only he can allow that exception.
