# Implementation Plan: Deployment

**Branch**: `009-deployment` | **Date**: 2026-12-22 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/009-deployment/spec.md`

## Summary

Put the site of 001–003 online on one server, behind Cloudflare, with a release and a way back, a tested backup and an
alert. Before that, close the two gaps that keep the admin panel off the internet: no human check on the sign-in forms, and
no way to end open sessions. Take every section that is not built out of the live site.

Technical approach: a new `deploy/` folder (Compose, Caddy, shell scripts, systemd timers) and one GitHub workflow; two
small Go packages (`internal/humancheck`, `internal/edgecache`), two routes, a few settings; in the web app one new
component on four forms, one card, and one list that decides what is linked. The whole of it is rehearsed on one machine in
CI before it touches the real server. No database migration.

## Technical Context

**Language/Version**: Go 1.26.x; TypeScript 5, Node 22 (unchanged); Bash for the server scripts, checked with `shellcheck`

**Primary Dependencies**: none added to Go or to the web app. The browser loads Cloudflare's Turnstile script on the four
forms. On the server: Docker Engine with Compose, Caddy 2, `age`, `rclone`

**Storage**: PostgreSQL 16, no migration; three R2 buckets: `alshimy-media` (public), `alshimy-private`, `alshimy-backups`

**Testing**: `go test` unit and `-tags=integration`; Node test runner; Playwright; the rehearsal
(`deploy/test/rehearsal.sh`), the production stack on one machine with MinIO in place of R2 (research R8)

**Target Platform**: one Linux server (Ubuntu 24.04 LTS, 4 vCPU, 8 GB); visitors behind Cloudflare

**Project Type**: web application (Go API + worker, Next.js), and its operation

**Performance Goals**: SC-001 (3 s on a phone in Egypt), SC-004 (no page interrupted for more than 5 s by a release)

**Constraints**: no secret in the repository, which is public; no existing check of the configuration relaxed; one person
runs all of it; the monthly cost of scenario A

**Scale/Scope**: about 1,000 visitors a day, 4 admins, 1 server; 6 services, 3 timers, 1 workflow, 2 new API routes

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Product docs**: ✅ with updates. No `[DECIDED]` rule changes. Ahmed's decision of 2026-12-22 (009 after 003,
  Turnstile here) goes into `PRD.md` §8 (T004). Built or changed `[PROPOSAL]`s: 14 daily and 8 weekly backups, in a bucket
  of their own instead of `alshimy-private/backups/` (Q7); the restore test weekly instead of monthly (Q9); the server plan
  (Q1). `ARCHITECTURE.md` §5.4 asks to decide the cache time "before the first deployment" (Q3). `[ASSUMPTION]`: OQ-11 (Q14).
  T005 updates the documents.
- **II. Prototype**: ✅ no new screen from the prototype. D1–D5 leave parts out of accepted screens, D6–D9 add small undrawn
  parts. Artboards: NavBar, HomeDesktop, Menu, About, AdminSidebar, AdminSettings, Auth. Pictures at 390 and 1440 px, light
  and dark, through the harness of 001; Ahmed accepts them once (T026) and the baselines change in a commit of their own.
- **III. Reuse, no invention**: ✅ reuses the rate limiter, the form protection, `RevokeAllSessionsInTransaction`,
  `DeleteRetiredFiles`, `bootstrap-admin`, `email-preflight`, `migrate max-version`, the confirmation window, the picture
  harness. New services, each with its reason: Caddy (named in `ARCHITECTURE.md` §11), UptimeRobot and Healthchecks.io
  (research R13), GitHub's container registry (R7). New tools on the server: `age`, `rclone` (R10).
- **IV. Arabic RTL and accessibility**: ✅ Turnstile in Arabic with the page's theme; its messages reach a screen reader;
  the card uses existing components; axe on the four forms and the card.
- **V. Security**: ✅ this feature closes two open duties of this principle: Turnstile on sign-in, and the session list with
  sign out everywhere. The check fails closed. Limits get stricter, never looser (research R6). No secret in the repository
  or in an image; keys limited to one bucket or one zone; a gate on the server that trusts only `main` (R7).
- **VI. Religious content**: ✅ no text for the sheikh. FR-008 and FR-011 enforce the rule about placeholders on the live
  site. Sample data exists only in the rehearsal.
- **VII. Traceability and tests**: ✅ table in the spec; every task names its FR. End-to-end journeys: sign in with the
  check, and the whole rehearsal.
- **VIII. Simple, reusable**: ✅ the domain, buckets and names come from `app.env`; `/srv/alshimy` is one folder of a server
  that may hold a second one later (`ARCHITECTURE.md` §12). No tenancy.

**Post-design re-check**: ✅. Two things looked like violations and are not: Redis with TLS inside one server is more than
the network needs, but the alternative is to relax a check of the configuration (R5); and US8 is work outside the words
"deployment", but principle V demands it before an admin panel without a second factor is online (Q12).

## Project Structure

### Documentation (this feature)

```text
specs/009-deployment/
├── spec.md               # requirements, questions Q1–Q16, assumptions
├── plan.md               # this file
├── research.md           # decisions R1–R18, prices
├── data-model.md         # what is kept on the server and in the backups bucket
├── contracts/
│   ├── http-api.md       # human check, sessions
│   ├── edge.md           # addresses, headers, storage at Cloudflare
│   ├── configuration.md  # every setting and secret, by file
│   └── operations.md     # commands, exit codes, order of a release and a restore
├── quickstart.md         # how to try all of it on a laptop, and by hand on the server
├── checklists/requirements.md
├── owner-checklist.md    # for Ahmed, in Egyptian Arabic
├── tasks.md
└── analysis.md
```

### Source Code (repository root)

```text
deploy/                              # new
├── compose.yaml                     # the production project
├── compose.rehearsal.yaml           # override for one machine
├── caddy/{Caddyfile,maintenance.html}
├── checks.tsv                       # what this version promises after a release
├── env/{app,providers,backup}.env.example
├── r2/{cors-private,lifecycle-backups,locks-backups}.json
├── scripts/                         # gate, release.sh, backup.sh, restore.sh, restore-test.sh,
│                                    #   host-check.sh, make-secrets.sh, server-setup.sh, first-admin.sh,
│                                    #   email-check.sh, lib.sh
├── systemd/                         # backup, restore-test, host-check: a service and a timer each
├── test/{rehearsal.sh,gate_test.sh,faults.sh}
└── RUNBOOK.md

.github/workflows/deploy.yml         # new; ci.yml gains the job Rehearsal and one guard
scripts/deploy-guard.sh              # new

backend/
├── internal/humancheck/             # new: Turnstile client, fixture for development
├── internal/edgecache/              # new: clears addresses at Cloudflare, wraps RetiredFileStore
├── internal/httpapi/human_check.go  # new: the middleware; changes in router.go, session_handlers.go
├── internal/config/                 # HUMAN_CHECK_*, EDGE_PURGE_*
├── internal/ratelimit/policy.go     # human-check-v1, sign-in per address, production names
├── internal/problem/                # HUMAN_CHECK_FAILED, HUMAN_CHECK_UNAVAILABLE
├── internal/storage/public.go       # 30 days for browsers
├── cmd/{api,worker}/main.go         # wiring
└── Dockerfile                       # bootstrap-admin and email-preflight in the normal image

frontend/
├── src/components/auth/human-check.tsx        # new, used by four forms
├── src/components/admin/own-sessions.tsx      # new
├── src/components/layout/navigation.ts        # opensIn; the five menus read it
├── src/lib/identity/require-admin.ts          # passes the visitor's address on
├── src/app/(public)/{ask,qa,exams,me}/        # deleted, with components/layout/coming-soon.tsx
├── src/app/admin/{import,questions,ijazah,exams,grading,templates,live}/   # deleted
└── e2e/{human-check,sessions}.spec.ts, e2e/site-check/                     # new
```

**Structure Decision**: everything about the server lives in `deploy/`, so that a release takes the application and the way
it is run from the same commit (research R7). The application code changes only where a rule has to be enforced.

## Order of the work

1. Documents, the two tries (T001–T005).
2. Settings, then the application: human check, sections, sessions, cleared copies. Each is useful without a server.
3. The stack, the rehearsal, releases, backups, watching. All on one machine.
4. Part B, mostly with Ahmed: the workflow's first run after the merge (T058), accounts, server, first release, the checks by hand, opening.

Parts 1 to 3 need nothing from Ahmed except the acceptance of the pictures (T026). Buying can start at any time; the only
order that matters in Part B is domain → Cloudflare → everything else.

## Risks

| Risk | What is done |
|---|---|
| The rehearsal is not R2, not Cloudflare, not the real network | Part B repeats those parts by hand: uploads with CORS, the cleared copy, the refused direct connection, the locked backup (T066, T074, T075, T079) |
| R2 behaves unlike MinIO. The code for resumable uploads comes from a platform that runs on R2 | T075 uploads a real 60-minute file before anything else is believed |
| A release breaks the script that releases | The gate is installed by hand and never replaced by a release; the previous commit's folder stays on the server |
| Turnstile stops a real visitor | The visible box when it is unsure, a clear message, and the limits per address stay the real protection. The public pages need no check at all |
| The free email plan ends at 100 a day | US7 reports the emails that failed, so it is noticed the same day. The Pro plan ($20 a month) has no daily limit |
| Ahmed is the only one who can restore | The runbook is written for a tired person at night, the private key is in his password manager, and T073 makes him do it once |

## Complexity Tracking

No violation to justify.
