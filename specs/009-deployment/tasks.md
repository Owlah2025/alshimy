---
description: "Task list for 009 Deployment"
---

# Tasks: Deployment

**Input**: Design documents from `/specs/009-deployment/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: requested (SC-002–SC-007). Tests come before the code they cover.

**Do not start** before 003 is merged and this plan is reviewed. (Ahmed, 2026-12-22: the build may start on the branch of 003
while its review runs; this plan was approved on `81599a4`.) Ahmed accepted the answers to
Q1–Q16 on 2026-12-23, so none of them stops part B.

**The two parts**

| Part | Tasks | Needs |
|---|---|---|
| **A. Can be built and tested locally** | T001–T057 | a laptop with Docker, and CI. No account, no server, no secret. One exception: T026 waits for Ahmed's eyes |
| **B. Needs Ahmed** | T058, T060–T083 | his accounts, his money, his phone. The builder prepares and stands beside him; the builder never types a password, a key or a card number, and never sees one |

**Rules for the builder**

- Read the constitution, `docs/product/` and this feature's documents first.
- Never relax a check in `internal/config`, a limit, or a guard to make the stack start (`CLAUDE.md`). If one is wrong, stop
  and ask.
- The repository is public. No real key, address of the server, account id, email address of a person or password in a file,
  a commit, a log, a screenshot or a pull request. Examples hold names only.
- Every new route goes into 001's frozen list and the permission sweep in the same commit.
- Interface words go in `lib/strings.ts` and in a list in `review-notes.md`. Tokens only, logical CSS only.
- Scripts pass `shellcheck` and keep to `contracts/operations.md`; what is not written there is not built.
- Small commits, Conventional Commits. Do not merge.

---

# Part A. Can be built and tested locally

## Phase 1: Setup

- [x] T001 Compare `main` with `d7dc083`: the assumptions A1–A16 of [spec.md](spec.md), the list of "coming soon" pages and of accepted pictures. Correct the documents of this feature before any code when something moved
- [x] T002 [P] Create `deploy/` with the folders of plan.md and `scripts/deploy-guard.sh`, called by the Guards job in `.github/workflows/ci.yml`: fails on a committed `*.env`, on a private key, on a value beside a secret name in a `*.env.example` (the names of `generated.env`, `providers.env` and `backup.env`; `app.env.example` may have values such as `COMPROMISED_PASSWORD_ADAPTER_APPROVED=false`), on a `push` trigger in `.github/workflows/deploy.yml`, on an image in `deploy/compose.yaml` without a digest (the two own images excepted), and on a script that `shellcheck` refuses. With a test folder that has one of each (FR-022)
- [x] T003 **Spike**, one day at most, results in research R2: Caddy in a container with a made-up "Cloudflare" in front of it. Prove that (a) a forged `CF-Connecting-IP`, `X-Forwarded-For`, `X-Real-IP` and `Forwarded` never reach the program behind it, from inside and outside the trusted range; (b) a connection without the client certificate, or with one of another authority, fails; (c) a request sent while the program restarts is answered within 20 seconds; (d) while the maintenance file exists, a connection with the certificate `alshimy-release-check` gets the site, and one with Cloudflare's certificate gets the page whatever its headers say. If (a), (b) or (d) fails, stop: the plan has to change (FR-003, FR-004, FR-026)
- [x] T004 [P] **Ahmed's decision of 2026-12-22**: in `docs/product/PRD.md` §8 write the order 003 → 009 → 004, move "Turnstile on sign-in, sign-up and password reset" from row `007` to row `009`, and replace the sentence about the links to اسأل الشيخ by the answer to Q2; in §9 let OQ-16 name 009. As a `[PROPOSAL]`: 006 builds the dashboard (Q15). Update row `007` of the notes about Turnstile in `specs/001-foundation-shell/spec.md` only where it names the owner (FR-040)
- [x] T005 [P] Update `docs/product/ARCHITECTURE.md` §5.4 (Turnstile's four forms, cache times and clearing, buckets), §9 (what is built), §10 (backups bucket, weekly test, `/api/health`), §11 (Redis; gotenberg with 008; GitHub's registry; `age`, `rclone`; the release), and `docs/product/OPERATIONS_COSTS.md` §1, §2, §4, §5, §7 with the prices of research R18 and their date (FR-040)

---

## Phase 2: Foundational (blocking)

- [x] T006 [P] Tests in `backend/internal/config/config_test.go` for every line of "Rules in the code" in contracts/configuration.md, in all three environments, and that no existing rule changed (FR-016)
- [x] T007 `HUMAN_CHECK_MODE`, `HUMAN_CHECK_SITE_KEY`, `HUMAN_CHECK_SECRET_KEY`, `EDGE_PURGE_MODE`, `EDGE_PURGE_ENDPOINT`, `CLOUDFLARE_ZONE_ID`, `CLOUDFLARE_PURGE_TOKEN` in `backend/internal/config/`, `backend/.env.example`, `backend/docker-compose.yml`, `frontend/src/lib/api/e2e-infrastructure.ts` and CI; the flag `-check-config` of `cmd/api` and `cmd/worker`, which names what is wrong and never a value (FR-016, FR-022)

**Checkpoint**: everything runs as before, with the fixture mode in development.

---

## Phase 3: User Story 2 - Bots are kept out of the sign-in forms (P1)

**Goal**: four routes and four forms ask for the check. **Independent test**: quickstart A1.

- [x] T008 [P] [US2] Unit tests in `backend/internal/humancheck/`: success; each error code of Turnstile; wrong host; wrong action; both skipped for the published test keys only; time-out, one second try with the same `idempotency_key`, then "unavailable"; an answer that is too large or unreadable; the token and the secret appear in no error and no log; the fixture accepts Cloudflare's dummy token and nothing else (FR-012–FR-016)
- [x] T009 [US2] `backend/internal/humancheck/` per research R6: at most 3 seconds a try, 32 checks at once, 16 KB of answer; an entry in `scripts/expose-guard.sh` for the one place that reads the secret, with its reason
- [x] T010 [P] [US2] In `backend/internal/ratelimit/policy.go` with tests: `human-check-v1`; the sign-in policy with 30 a minute for one address as `sessions-v3`; production names for the numbers that are called "Development" today, unchanged; `session-list-v1` and `session-end-all-v1`. The table of research R6 as one test, so that a number cannot get looser unseen (FR-015, Q16)
- [x] T011 [P] [US2] Integration tests in `backend/internal/httpapi/`: the order of contracts/http-api.md, by counting calls of the check, the password comparison, the account query and the outbox; 100 sign-ins without a check compare 0 passwords and queue 0 emails (SC-003); the same bytes in the answer for a known and an unknown address; an old form token does not use up the check; every `POST` without a session is in one of the two tables, and a forgotten route fails the test
- [x] T012 [US2] `backend/internal/httpapi/human_check.go`, `HUMAN_CHECK_FAILED` and `HUMAN_CHECK_UNAVAILABLE` in `internal/problem/`, mounted on the four routes in every composition of `router.go`; `human_check.site_key` in the bootstrap answer; the outcome words in the request log; `specs/001-foundation-shell/contracts/http-api.md`
- [x] T013 [P] [US2] Tests for `frontend/src/lib/identity/human-check.ts`: a check is made once for each submit, thrown away after an answer, made again when older than 4 minutes; a script that does not load within 10 seconds is "did not open"
- [x] T014 [US2] `frontend/src/lib/identity/human-check.ts` and `frontend/src/components/auth/human-check.tsx`: loads Cloudflare's script on these pages only, `appearance: "interaction-only"`, Arabic, theme of the page, the action of the form, room for the box only while it shows, the three messages of D7 in the form's own error box (`aria-live`); `postJSON` in `lib/api/http.ts` takes the token as a header and keeps it for its own one repeat (FR-017, D6)
- [x] T015 [US2] Use it in `login-form.tsx`, `registration-form.tsx`, `verification-request-form.tsx` and `recovery-request-form.tsx`, whose «ابعت تاني» asks for a new check each time
- [x] T016 [US2] `frontend/src/lib/identity/require-admin.ts` passes on the one `X-Forwarded-For` value that Caddy set, and nothing when there is none or more than one; test. Each admin then has their own budget for reading sessions (research R6)
- [x] T017 [US2] `frontend/e2e/human-check.spec.ts` with the script answered by the test: passes unseen; refused; used; expired; blocked script; wrong password then right one without reload; the visible box at 390 px; axe. Every other suite that opens one of the four forms gets the same stand-in from one shared file: end-to-end, Screenshots (`e2e/visual/`) and Lighthouse (US2 scenarios 1–6)

**Checkpoint**: sign-in works in development and CI with the check on. This part can be merged by itself.

---

## Phase 4: User Story 1, the application's part - no placeholder (P1)

**Goal**: only what is built can be reached. **Independent test**: quickstart A2.

- [x] T018 [P] [US1] Test in `frontend/src/components/layout/navigation.test.ts`: an entry without `opensIn` has a page in `src/app`, one with `opensIn` has none; the five menus show the same set; `/admin` leads to السلاسل والدروس (FR-009, FR-010)
- [x] T019 [US1] (FR-008) `opensIn` in `frontend/src/components/layout/navigation.ts`, read by `menu-drawer.tsx`, `bottom-nav.tsx` (three places, D1), `desktop-header.tsx` (D2), `site-footer.tsx`, `admin-sidebar.tsx` (D5) and the tabs of الإعدادات. Artboards NavBar, HomeDesktop, Menu, AdminSidebar, AdminSettings
- [x] T020 [US1] Delete `app/(public)/{ask,qa,exams,me}`, `app/admin/{import,questions,ijazah,exams,grading,templates,live}`, the الأسئلة tab and `components/layout/coming-soon.tsx`; `/admin` redirects; a student lands on `/` in `lib/identity/return-to.ts` until 007; the note about questions on `/about` goes (D4). Each place says in one line which feature brings it back
- [x] T021 [US1] Bring the tests that named those pages up to date, with a line for each in `review-notes.md`: `e2e/layout.spec.ts` (`comingSoonRoutes` ends), `e2e/public/about.spec.ts`, `e2e/admin-access.spec.ts`, `return-to.test.ts`. The access tests keep every remaining admin address, and `/admin/questions` stays as an address that a signed-out visitor cannot tell from any other
- [x] T022 [US1] `frontend/e2e/site-check/`: the crawl of FR-011, against any address given in an environment variable, read only, at most 5 requests a second, reading the canonical addresses and the site map as addresses of the site under test; with a small broken site beside it on which every rule fails once. Script `npm run site-check`
- [x] T023 [P] [US1] Note for later features in `frontend/src/components/layout/README.md`: what 004, 005, 006, 007 and 008 change to open their sections; the same lines in `docs/product/PRD.md` §8 (FR-009)

---

## Phase 5: User Story 8 - Sign out everywhere (P2, needed before the admin panel is online)

- [x] T024 [P] [US8] Integration tests: only own sessions; ended, expired and old-epoch ones are not listed; ending closes all, clears the cookie, writes one audit event; both routes in the permission sweep and refused to a student (FR-039)
- [x] T025 [US8] `GET` and `DELETE /sessions` in `backend/internal/identity/session_repository.go` and `backend/internal/httpapi/session_handlers.go` per contracts/http-api.md, with `LOGOUT_ALL`; `frontend/src/components/admin/own-sessions.tsx` in المديرين with the confirmation window (D9, artboard AdminSettings); `frontend/e2e/sessions.spec.ts` with two browsers
- [x] T026 **Acceptance, waits for Ahmed**: pictures of D1–D6, D8 and D9 at 390 and 1440 px, light and dark, beside the artboards. After his yes, the baselines change in a commit of their own; those of `admin` and `admin-settings-tab-questions` are deleted. `frontend/e2e/visual/pages.ts` gets `human-check-box`, `maintenance` and `own-sessions`

---

## Phase 6: User Story 6 - A deleted recording really disappears (P2)

- [x] T027 [P] [US6] Tests with a stand-in for Cloudflare and a fixed clock: file deleted first, then two addresses cleared, then finished; a failure at either step leaves the file unfinished and the next run repeats it; hiding clears nothing; a refused answer with status 200 counts as a failure; the token appears nowhere (FR-032, FR-034)
- [x] T028 [US6] `backend/internal/edgecache/`: the client of contracts/edge.md and a store that wraps `media.RetiredFileStore`; entry in `scripts/expose-guard.sh`; wired in `backend/cmd/worker/main.go` for `runContentPurge`. `internal/media/attach.go` does not change
- [x] T029 [US6] 30 days for browsers in `backend/internal/storage/public.go` with its test and the comment that explained one year; the same in the notes of `specs/002-content-admin/review-notes.md`, "Waiting for Ahmed" (FR-033, Q3)

---

## Phase 7: User Stories 1 and 3 - the stack on one machine (P1)

- [x] T030 [US3] `backend/Dockerfile`: `alshimy-bootstrap-admin` and `alshimy-email-preflight` move into the image `runtime`; correct the comment that said otherwise, with the reason (A4, FR-021). The Images job checks that the test data seeder and the storage fixture are not in it
- [x] T031 [P] [US1] `deploy/scripts/make-secrets.sh` (keys; the two small authorities with their certificates for Cloudflare, the release checks and Redis, each for ten years; the request for the Origin certificate), `lib.sh` and `deploy/env/*.example` per contracts/configuration.md, with a test: a second run changes nothing, output has names only, files are `0600`, every name of the examples is known to the configuration and the other way round. **And** the test "Different for each service" of that contract: each of the five programs starts with exactly the variables that Compose gives it and `APP_ENV=production`, the API without the email key (FR-016, FR-020, FR-022)
- [x] T032 [US1] `deploy/compose.yaml` per research R3: six services, two networks, fixed addresses, limits, health checks, logs, digests; for each service only its own secrets, `EMAIL_ENABLED` and `SERVICE_ROLE`; Caddy's files from a fixed folder; read-only file systems and no extra rights where the image allows it (FR-001, FR-003, FR-038)
- [x] T033 [US1] `deploy/caddy/Caddyfile` and `maintenance.html` per contracts/edge.md, using what T003 proved, with the one exception to the maintenance page for the release checks. The page needs no other file and has the site's colours as plain values, the one place where that is allowed, because no stylesheet is reachable then (D8, FR-002–FR-007)
- [x] T034 [P] [US3] `deploy/r2/cors-private.json`, `lifecycle-backups.json`, `locks-backups.json` and the text that says where each is pasted (FR-019, FR-029)
- [x] T035 [US1] `deploy/scripts/server-setup.sh` for an empty Ubuntu 24.04: users, SSH with keys only, Docker, firewall for 22 and 443, automatic security updates, clock, 2 GB swap, folders, timers, the user `deploy` with its one `sudo` rule and no other group. Tried in a virtual machine or a system container; running it twice changes nothing
- [x] T036 [US1] [US3] `deploy/test/rehearsal.sh` with `deploy/compose.rehearsal.yaml`, parts `install`, `admin`, `upload`, `crawl`, `edge`, `logs` (quickstart A5); `admin` runs `first-admin.sh` (T056). The browser uses Cloudflare's published test keys against the real service

**Checkpoint**: the whole site runs on one machine as it will on the server.

---

## Phase 8: User Story 4 - Releases (P1)

- [x] T037 [US4] The rehearsal's parts `release`, `broken`, `rollback`, `migrate`, `migrate-broken`, `migrate-fails`, `stopped`, `visitor`, `settings`, `data-image`, `gate`, written before the scripts. For `migrate` a third image from a temporary copy of the code with a patch that adds one migration and raises the newest version; for `migrate-fails` and `stopped` one whose migration fails in its second statement, or waits, so that the schema is dirty. The patches live in `deploy/test/`, never in the product code
- [x] T038 [US4] `deploy/scripts/release.sh` per contracts/operations.md: the lock and its inheritance, same schema, checks from the commit's own `deploy/checks.tsv` through the release certificate, automatic return, `restart` with `env-good`, history, cleaning (FR-023, FR-025)
- [x] T039 [US4] The way with a database change or another image of `postgres` or `redis`: maintenance page, `backup.sh --for-release`, the return with `restore.sh --for-release` after **any** failure from step 5 on, the stopped release that comes first, `opened`, the undo by hand (FR-026, FR-027)
- [x] T040 [US4] `deploy/scripts/gate` with `deploy/test/gate_test.sh`: a list of 20 bad inputs, all exit 2; as the user `deploy`: no write in `/srv/alshimy`, no read of `env/`, no Docker, no other `sudo`; the connection cut during a release: it ends by itself (FR-024)
- [x] T041 [US4] `.github/workflows/deploy.yml` per contracts/operations.md. GitHub starts its real triggers only from the default branch, so here it is tried with a temporary `push` trigger for the build branch; a run with `github.event_name == 'push'` ends before `production`: images as `trial-<commit>`, the rehearsal with them. The trigger goes in the last commit of the pull request; until then the guard of T002 is red on purpose, and the `[BUILDER]` comment says so. The real triggers are T058
- [x] T042 [US4] The job Rehearsal in `ci.yml`: on changes of `deploy/`, a Dockerfile, `internal/config`, `deploy.yml`, and on `main`; its time in `review-notes.md`

---

## Phase 9: User Story 5 - Backups (P1)

- [x] T043 [US5] The rehearsal's parts `backup` and `restore-test`, before the scripts
- [x] T044 [US5] `deploy/scripts/backup.sh` (FR-028)
- [x] T045 [US5] `deploy/scripts/restore.sh`: into a new database that changes names with the old one only when its numbers are right; also for an empty server; and `--for-release`, which refuses in each of these cases: no release is running, the page is off, the API runs, the site was `opened`, no name under the word. `--replace` by hand deletes `release.json` (FR-026, FR-031)
- [x] T046 [US5] `deploy/scripts/restore-test.sh`; the timers of backup and test (FR-030)

---

## Phase 10: User Story 7 - Watching (P2)

- [x] T047 [US7] `deploy/test/faults.sh`: each line of "host-check.sh" caused once, and only that name reported; for `certificate` each of the six, made with 30 days left
- [x] T048 [US7] `deploy/scripts/host-check.sh` and its timer (FR-035, FR-036)
- [x] T049 [P] [US7] `/api/health` in the rehearsal: with PostgreSQL stopped 503 and "failed" for that part, and no text of an error (FR-037)

---

## Phase 11: Finish of part A

- [x] T050 `deploy/RUNBOOK.md`: one page for each case of FR-041, for someone tired at night, every command complete, "what you should see" after each
- [x] T051 [P] axe and keyboard on the four forms, the card and the maintenance page; Lighthouse through Caddy is not lower than CI's numbers
- [x] T052 [P] Security pass over the difference to `main`: the skill's list, and by hand: who can start a release, what a stolen deploy key, app key or backup key can do. Results in `review-notes.md`
- [x] T053 Read `owner-checklist.md` against today's official pages; new prices with the new date
- [x] T054 quickstart A1–A5 from the start on a clean machine; results and times in `review-notes.md`
- [x] T055 All guards, all suites, CI green; `[BUILDER]` comment with what part B needs

## Added by the first review

- [x] T056 [US3] `deploy/scripts/first-admin.sh` and `email-check.sh` per contracts/operations.md, before T036. A test looks for the typed value in the process list, the shell's history, `docker logs` and the container list, and finds it nowhere (FR-020, FR-021)
- [x] T057 [US4] In `deploy/RUNBOOK.md`: "change a setting" with the lines for `SITE_LISTED` and `HSTS_MAX_AGE`, "a release stopped half-way" (press release or rollback at GitHub), "the page came back on after a release" (exit 3 after `opened`: repair, then the same commit), "a certificate ends", with a new certificate for each of the six (FR-036, FR-041)

T059 is free.

---

# Part B. Needs Ahmed

In this order. **A** is what Ahmed does, **B** what the builder does. Results in `specs/009-deployment/launch-record.md`,
without any address, key or personal email. [owner-checklist.md](owner-checklist.md) is the same list in Ahmed's words.

## Phase 12: Decisions and accounts

- [x] T060 **A** answers Q1–Q16, above all Q1 (server), Q2 (hidden sections) and Q11 (stolen passwords list). **B** writes the answers into spec.md
- [ ] T061 **A** makes the project email, turns on two-step sign-in everywhere and opens the password manager (Q14)
- [ ] T062 **A** opens Cloudflare and buys `alshimy.com` there, with automatic renewal
- [ ] T063 **A** buys the server after reading the total at the checkout: monthly price, set-up fee, tax, price after the first term

## Phase 13: The server and the services

- [x] T058 **B**, after the merge into `main` and before T070, while no deploy secret exists and `DEPLOY_READY` is not set: the CI run of the merge starts `deploy.yml`; images and rehearsal run, `production` is skipped. Look whether GitHub made an environment `production` for the skipped job, and write it down; it would have no protection and no secret, and T070 sets both in that order. By hand: a commit of `main` goes the same way, a commit of another branch and one with a red CI are refused. A pull request starts nothing after its CI is done; that is the case of a fork too, whose runs here always come from `pull_request`. Not before this is green: T070 (FR-023, FR-024)
- [ ] T064 **A** makes an SSH key and starts `server-setup.sh`; **B** beside him. Root and password sign-in are off afterwards
- [ ] T065 **A** at Cloudflare: DNS (server address with the proxy on, `www`), "Full (strict)", "Always Use HTTPS", TLS 1.2 or newer, the Origin certificate from the server's own request, Authenticated Origin Pulls at zone level with the certificate from `make-secrets.sh`, the page-changing features off, Email Routing for `info@`. The end dates of both into the runbook (FR-002, FR-003)
- [ ] T066 **A** at R2: three buckets; `media.alshimy.com` on `alshimy-media`, development address off, and the response header rule `X-Content-Type-Options: nosniff` for it (contracts/edge.md); the CORS of T034 on `alshimy-private`; lifecycle and locks on `alshimy-backups`; two tokens as in contracts/configuration.md. The rule for other sites on `alshimy-media` and the cache rule are not made here but in T061 of 005, in this order and before the first film. The locks come after T073's first try (FR-018, FR-019, FR-029)
- [ ] T067 **A** makes the Turnstile widget for `alshimy.com`, "Managed"
- [ ] T068 **A** at Resend: domain, DNS records (one SPF record for one name, beside the one of Email Routing), sending key; DMARC `p=none`, and `p=quarantine` after a week. The full-access key is typed into `email-check.sh` and deleted at Resend right after (FR-020)
- [ ] T069 **B** makes `app.env` on the server from the example; **A** reads out the zone, the storage address and Turnstile's site key, which are not secret, and after his yes to Q11 it says `COMPROMISED_PASSWORD_ADAPTER_APPROVED=true`; `SITE_LISTED=no`. **A** types `providers.env` and `backup.env`; **B** runs `make-secrets.sh`, puts the private half of the backup key where **A** copies it into his password manager, and starts both programs with `-check-config` (FR-022)
- [ ] T070 **A** at GitHub, in this order: environment `production` with himself as reviewer (he may approve his own merges) and `main` only; then its secrets; last the repository variable `DEPLOY_READY=yes`. Branch protection for `main` with the CI jobs. **B** names the values
- [ ] T071 **A** opens UptimeRobot and Healthchecks.io with alerts to his phone; three signs of life and two addresses. When the free plan has no search for a word on the page, the plain check is enough (FR-035)

## Phase 14: First release and proof

- [ ] T072 The first release, `SITE_LISTED=no`. The two image packages must be readable without an account; if not, **A** makes them public. **A** makes the first admin with `first-admin.sh`, types the password himself, and changes it (FR-021); then he adds the sheikh's email (US3)
- [ ] T073 First backup; **A** does the full restore with the runbook alone, on a second machine, with a clock (SC-006). Then the locks, and a refused delete
- [ ] T074 The cleared copy, quickstart B4, with a test file and before the opening (US6)
- [ ] T075 Real uploads, quickstart B2. Also closes O3 of 003's analysis: R2 keeps the download name on a copy
- [ ] T076 Real emails, quickstart B3 (SC-008)
- [ ] T077 Real phones, quickstart B6 (SC-001), together with T084 and T040 of 003 when they are still open
- [ ] T078 Real alerts, quickstart B7 (SC-007)
- [ ] T079 From outside, quickstart B1 (SC-009)
- [ ] T080 `npm run site-check` against `https://alshimy.com` (SC-002); a second release and a rollback on the real server (SC-004, SC-005)

## Phase 15: Opening

- [ ] T081 The content that has to be there is there; test lessons are gone; the settings have no bracket and no invented value. **A** and the sheikh look at the site
- [ ] T082 **A** decides to open: `SITE_LISTED=yes` and `release.sh restart`, then a look at the header from outside; `HSTS_MAX_AGE` the same way after a week; Google Search Console with the site map (Q8)
- [ ] T083 One week later: alerts, backups, costs (SC-010) and speed in `launch-record.md`; what 010 still has to do

---

## Dependencies

- T001 first. T003 before T033. T056 before T036. T058 after the merge and before T070. T006 before T007, and T007 before phases 3 and 6.
- Phases 3, 4, 5 and 6 do not depend on each other. T026 comes after 3, 4, 5 and T033.
- Phase 7 needs phases 3 to 6; phases 8, 9 and 10 need phase 7. T039 needs T044: build `backup.sh` before the way with a
  database change, or do phase 9 before T039.
- Part B: T062 before T065–T068. T060 (Q1, Q2, Q11) before T063 and T072. T073, T074, T075 and T079 before T082.
- Buying (T061–T063) can happen while part A is built. A server that waits costs about €6 a month.

**Parallel**: T002, T004, T005; T008, T010, T011, T013; T018 with T024 and T027; T031 with T034.

## Order of value

1. Phases 1 to 4: the admin panel's sign-in is ready for the internet and the site has no dead ends.
2. Phases 5, 7, 8 and 9: it can go online safely. Nothing goes online before these.
3. Phases 6 and 10 before the opening (T082), not before the first release (T072).
