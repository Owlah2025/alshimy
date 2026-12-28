---
description: "Task list for 007 Accounts and Exams"
---

# Tasks: Accounts and Exams

**Input**: Design documents from `/specs/007-accounts-exams/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: requested (constitution VII). Tests come before the code they cover.

**Do not start** before this plan is reviewed and merged, and 005 and 006 are built and merged. Part A needs no answer from
Ahmed: the assumed answers are built.

**The two parts**

| Part | Tasks | Needs |
|---|---|---|
| **A. Can be built and tested locally** | T001–T069 | a laptop with Docker, and CI. No account and no key. One exception: T067 needs Ahmed's eyes |
| **B. Needs Ahmed** | T070–T076 | his answers, the server, the email account and the bot of 009 and 006, phones |

**Rules for the builder**

- Read the constitution, `docs/product/` and this feature's documents first. [plan.md](plan.md) begins with what happens to
  each existing part; a part that is not in the table is not touched.
- **A name, an address, a chat, an answer or a question of an exam never goes** into a log, an error, an audit entry, the
  outbox, Redis, an address of a page or of the API, or a test's name. When a new place is needed, it is a change of the plan.
- **Nothing that a student may not see goes into an answer to a student**, also not under another name or as "hidden". An
  answer to a student is built field by field in `exams/student_view.go` and nowhere else.
- **No clock of a device decides anything.** The page shows time and never sends one.
- Never write a question, an answer, an explanation, a note or a comment. Tests, seeds and pictures use «سؤال تجريبي {n}»,
  «اختيار {n}», «[نقاط الإجابة النموذجية]», invented names of three words, and addresses in `example.com`.
- `activatePendingAdmin` keeps its one caller, `CompletePasswordReset`.
- A test that holds the old way is turned round in the task that changes the way; [plan.md](plan.md) has the whole list. Never
  relax another check, a limit or a guard.
- Every route goes into 001's frozen list and a sweep in the same commit; a removed one leaves both.
- The repository is public: no key, no real name or address in a file, a picture or a pull request.
- Interface words go in `lib/strings.ts` and in a list in `review-notes.md`. Tokens only, logical CSS only.
- Small commits, Conventional Commits. Do not merge.

---

# Part A. Can be built and tested locally

## Phase 1: Setup

- [x] T001 Compare the merged 005 and 006 with `ad61b42`: A1–A7 of [spec.md](spec.md), the number of the migration, the parts table of [plan.md](plan.md), the names in `internal/telegram`, the webhook, the count of the day's emails, the dashboard, and the statuses of the kept codes in [contracts/http-api.md](contracts/http-api.md). Correct the documents of this feature before any code when something moved
- [x] T002 [P] `docs/product/BUSINESS_RULES.md`: `BR-A3`–`BR-A5`, `BR-D2`, `BR-E6`, `BR-E10`, `BR-E11` as built; the open sentence of `BR-A4` closed with research R1 and R2; three tries for a new password; in `BR-A6` "link" becomes "code" and nothing else changes (Ahmed's yes to Q1, 2026-12-25); `docs/product/PRD.md` §4.3, §4.4, §4.9, §4.10, §4.15, §4.16, §5.1, §5.5, §5.7; no `[DECIDED]` rule changes a word (FR-051)
- [x] T003 [P] `docs/product/ARCHITECTURE.md` §3 (loops), §4 (tables; versions as documents), §5.2 (start tokens), §5.3 (codes and limits, and why the question who is signed in has larger numbers than 009 gave it), §9 (two boundaries); `docs/product/OPERATIONS_COSTS.md` (an email for each account, Q10); `specs/009-deployment/contracts/http-api.md` and `configuration.md` (the action `verify`, `VERIFICATION_TOKEN_TTL`) (FR-051, SC-012)

---

## Phase 2: Foundational (blocking)

**Goal**: tables and the student's boundary. Visitors notice nothing.

- [x] T004 [P] Integration tests for the migration in `backend/internal/db/`: up, up, down, up; a waiting account of before is emptied and its address is free, an active one, a stopped one and an admin do not change; every rule of data-model.md refuses what it should; 20 attempts at once by one student make one row; the columns of `public_exams` letter for letter; an encrypted address of 8 days can be deleted, a younger one cannot, none can be changed; down refuses with data. In the same commit as T005 the kept `content_schema_test.go` gets the new end of its list
- [x] T005 `backend/internal/db/migrations/0007_accounts_exams.{up,down}.sql` and `schema.go` per data-model.md; every `INSERT INTO accounts` of the programs and tests names its state, because the default is gone; `publicsite/source_guard_test.go` refuses `exams`, `exam_versions`, `exam_attempts`, `attempt_answers`, seen failing once (FR-032, FR-047)
- [x] T006 `identity/policy.go`, `principal.go`: `StatusDeleted` in the place of the waiting state, with `OWN_LEARNING` for active students and for nobody else; the table test of the policy names every role, state and capability (FR-025, FR-047)
- [x] T007 `httpapi/student_routes.go`: the boundary for `/me` and its sweep, which reads the frozen list: a new route under `/me` fails until it is in the table with its case "belongs to another student"; `GET` and `DELETE /sessions` for students. **The numbers of research R18** in `ratelimit/policy.go`, `session_foundation.go` and `cmd/api/main.go`: `session-resolution-v2`, `session-list-v2`, `admin-ping-v1`, the limits under `/me` with a limiter of their own; `policy_table_test.go` changes for these and for nothing else. Integration tests with Redis and without it: 200 sessions with five loads each in one minute, behind one address and behind 200, all pass; then `/admin/ping` passes; a flood from one network leaves room for the others, and one from two networks without Redis refuses no route of an attempt; a test reads the policies of all routes under `/me` and fails when one has a number for the site or a network (FR-009, FR-046, SC-011)
- [x] T008 `POST /session-confirmations` with tests: right, wrong, limited like signing in, a renewed session keeps it, ten minutes later it is over; no session gets longer by it (FR-012, FR-043)
- [x] T009 `cmd/e2e-seed`: students with invented names, one of before with a short name, exams with all kinds of questions and settings, attempts in each state, and an order that moves an attempt's or a code's time, beside the one that issues a session; it refuses every other database, as today (FR-049)

**Checkpoint**: everything that was there works; nothing new is seen.

---

## Phase 3: User Stories 1 and 2 - An account, and a new password (P1)

**Independent test**: [quickstart.md](quickstart.md) A2, A3.

- [x] T010 [P] [US1] Unit tests of `identity/full_name.go` and its twin `lib/identity/full-name.ts` with one table for both: words, letters, marks, tatweel, two spaces, 6 and 60, «عبد الله», Latin, digits, invisible marks. Integration tests of signing up: no account before the code; the account has name and password **of this form** when three forms for one address are open at once, in any order of proving, and the other forms hold no name, password and address afterwards; the code of one form refuses in another; two proofs of one address at once, 30 times, make one account each and no error (the deadlock of research R1); ten minutes, five tries, used twice, after a new code (FR-001–FR-003)
- [x] T011 [P] [US1] Integration tests of the secret, for sign-up and reset, with a new, an active, a stopped, a deleted address and an admin's: status, body, headers, tries, waiting times, limits and the end of each are the same in every step; no email for a decoy; the middle of 200 answers differs by less than 10 ms; the right code of another row does not open a decoy. **And in the middle of it** the owner signs up, is stopped, deletes the account: the stranger's open form goes on with the same answers, tries and limits (FR-004, SC-006)
- [x] T012 [P] [US1] Integration tests of the limits with a moved clock: 6 for an address, 4 of them from one network, 30 for a network, 20 requests at once, sign-up and reset counted apart; after Redis was emptied; the day's emails at 99, 100 and paused by Resend: the same answer for every address and no row; at 99 a form for a known address and one for a new address change the next answer in the same way; 50 forms at once at 90, from 50 addresses and 50 networks, write ten; two addresses with the same first 64 bits of IPv6 are one network. **Across the border of a day**: a form at 10:00, "send again" at 21 hours 59 minutes (its code works for its whole ten minutes, also when the hourly job runs in between), at 22 hours and 1 minute "start again", at 23 hours the row is gone and the next form still counts every code of the last 24 hours; no order of forms, repeats and runs of the job gives a seventh code in any 24 hours, a fifth from one network, or a 31st to a network, tried with 500 random orders; the same with a decoy (FR-005)
- [x] T013 [P] [US2] Integration tests of the three steps: three tries, a token of 15 minutes that works once, every session ended, nobody signed in, a stopped account stays stopped, the page of an old link is "not found" (FR-006)
- [x] T014 [P] [US2] The four kept tests of the admin rights ([plan.md](plan.md)) with a code; and new: a code asked for before the listing and used after it; a proved code without a new password gives no right; `DELETE` from the list in between (FR-007)
- [x] T015 [US1] [US2] `identity/email_codes.go`, `signup.go`, `recovery.go` and their handlers, the count of the day's emails before them with `email_until` in the bootstrap, both emails in `email/renderer.go`; the two routes, the setting and the waiting path go; the hourly cleaning in `cmd/worker/exams.go`; `scripts/expose-guard.sh` counts the places that read the pepper and the code, so the two new keyed hashes and the second email go in with their reasons, and no other number moves (FR-001–FR-007, FR-047)
- [x] T016 [US1] [US2] Pages `/auth/signup`, `/auth/login`, `/auth/reset`, `/auth/password-change` per ui-routes.md with the hint for slips of 006; the four old pages go with their files and tests; `lib/strings.ts` with «كلمة السر» (FR-002, FR-004–FR-006, FR-008, D1–D6)
- [x] T017 [US1] [US2] Playwright with Mailpit at 390 px, with the keyboard only: sign up, the code, on to the page before; the page reloaded while waiting for the code; pasted code with spaces and in Arabic digits; five wrong ones; a stranger's form for my address; a known address; the day over; the three steps of a reset; the admin of `admin-settings.spec.ts` with a code; a `returnTo` to another site; axe on each state (US1, US2, FR-001–FR-008)

---

## Phase 4: User Story 3 - My account (P1)

- [x] T018 [P] [US3] Integration tests: `GET /me` and `PATCH /me` with every kind of name, locked, an admin; the change is in the security events without the names; the list of devices and ending all of them (FR-009, FR-010)
- [x] T019 [P] [US3] The sweep of T007 with its cases: nobody, an admin, a stopped and a deleted student, a second student; nothing under `/me` is stored on the way; an unknown field in a body is refused (FR-009, FR-046)
- [x] T020 [US3] `identity/student.go` with its handlers; `GET /me/series` and `GET /me/exams` with what exists by then (FR-009, FR-010)
- [x] T021 [US3] Page `/me` with `components/account/`, `lib/identity/require-student.ts`; opened in `navigation.ts` with `accountSection`, `roleRoot`, the icon in the header and the turned-round tests (FR-009, FR-010, FR-050, D7–D10)
- [x] T022 [US3] Playwright: a full and an empty account; the name corrected, too short, locked; signed out from another device; an admin and a visitor at `/me`; a series and an exam from here; axe (US3)

---

## Phase 5: User Story 4 - Listening goes along (P2)

- [x] T023 [P] [US4] Unit tests of `listening-store.ts` and `listening-sync.ts` without a browser: which box; signing in merges, signing out restores; a mark is sent only when it changed; one request at a time; `ago` with a clock that is a day wrong and one that is changed in between; 401 empties the box; 2,000 kept; **the film of 005**: its place and the one of the sound are sent apart, both when both changed between two calls; an old box with both places sends the time only with the one that was used last; an entry from before 005; a lesson that is only marked as heard sends no place, and one that is heard sends its places without a time; what comes from the server is given out in the shape that `listening-store.ts` has, `film` only when it was used last; fetching keeps what is not sent yet, also after a reload; the series of a lesson that this device never heard (FR-013–FR-015)
- [x] T024 [P] [US4] Integration tests of the two routes: the newest wins for sound, film and mark apart; which was used last, also at the same second; a place without a time beside a stored one and beside none; a mark taken back empties both places but not a newer one; the series of a lesson, after it was moved too; the same change twice and out of order; an old place after a mark; a mark taken back; unknown and hidden lessons; 201 changes refused; 13 calls in a minute; another student sees none of it (FR-013, FR-014)
- [x] T025 [US4] `internal/listening/` with its routes and policies (FR-013, FR-014)
- [x] T026 [US4] The store with two boxes, the mark of the account, sending and fetching; signing out closes the small player first, in the other tabs too, and no tab writes after its mark is gone; the player and `useSeriesProgress` do not change; public pages ask for the session only with the mark (FR-013–FR-015)
- [x] T027 [US4] Playwright: two browsers with one account, at once and one after the other; marks of before the account; a lesson with a film and a sound file by hand, each at its own place on the second device; «9 من 24» of a series on a device that never opened it; 30:00 on the phone, «علّم كمسموع» on a laptop without an account, then signing in there: the phone still offers 30:00; signing out on a shared computer, while a lesson of the account plays in a second tab, and another student signing in after that, with a look into the browser's storage each time: nothing of it in any key, also not in `alshimy.player.v1` and not in the old box, and also after the page was closed; **a visitor without an account sends no request more than before**, counted on the home page, a series and a lesson that plays (US4, SC-007)

---

## Phase 6: User Story 5 - Build an exam (P1)

- [x] T028 [P] [US5] Unit tests of `exams/content.go`: every limit of data-model.md; what is missing before publishing, with its place; comparing two documents: each single change, alone and together, is structure or wording; the points that pass, for every pass mark and totals 1 to 200; the total is counted right (FR-016–FR-019)
- [x] T029 [P] [US5] Integration tests: draft, publishing, changing with and without attempts, correction in an old attempt with its points unmoved, a new version, back to the published one, closing, deleting; two admins with one version; publishing in the moment of a start; a series that is purged with and without attempts; each action once in the audit log and without a text (FR-016–FR-021, FR-037, FR-045)
- [x] T030 [US5] `exams/{rules,content,builder,versions}.go`; `content/trash.go` (FR-016–FR-021, FR-037)
- [x] T031 [US5] `httpapi/exam_admin_handlers.go` with the permission sweep of 002 (FR-016–FR-021, FR-045)
- [x] T032 [US5] Pages `/admin/exams` and `/admin/exams/[series]`; the link in the editor of a series in the place of «متاح مع الاختبارات», and its word before a series goes back to «مستمرة»; opened in `navigation.ts` with `e2e/admin-access.spec.ts`; the preview with the student's components of T045 (FR-016–FR-021, FR-050, D18–D22)
- [x] T033 [US5] Playwright: an exam with the three kinds from nothing to published; each missing thing named; changed both ways; an unsaved question; two admins; the preview sends nothing; at 390 px; axe (US5)

---

## Phase 7: The exam is found (P1)

- [x] T034 [P] [US6] The public sweep of 003 with exams: marked ones as a draft, closed, of a hidden, an ongoing, a deleted series; every field of every public answer compared with the contract; no text of a question in the HTML of any page, the search, the site map; the guard of T005 (FR-022–FR-024, FR-032)
- [x] T035 [US6] `publicsite/exams.go` with its routes, series, lesson and site map; the card, `/exams`, `/exams/[slug]` with path and description for search engines; opened in `navigation.ts` with its turned-round tests, `e2e/public/pages.ts`; the comments that promise the card "until 005" go (FR-022–FR-024, FR-050, D11, D12)
- [x] T036 [US6] Playwright: from the series to the rules as a visitor, a student, an admin; each state of the card; the series set back to «مستمرة»; no exam at all; axe (FR-022–FR-024)

---

## Phase 8: User Stories 6 and 7 - Take the exam, see the result (P1)

**Independent test**: [quickstart.md](quickstart.md) A5–A7.

- [x] T037 [P] [US6] Integration tests of the start: every line of its table in [contracts/attempts.md](contracts/attempts.md), and two of them together; 20 at once; pressed again after a lost answer; the number of attempts over two versions and after a deleted one; a session that ends too early; settings changed in the same moment (FR-010, FR-025, FR-026, FR-033, SC-002)
- [x] T038 [P] [US6] Integration tests of storing: every line of its table; a request that arrives late; the same number with other content; an answer emptied; 5,000 characters of Arabic; a foreign question and option; another holder; `after` with and without somebody in between; Redis away; the API killed at each step 100 times: what was confirmed is there (FR-028–FR-030, SC-003)
- [x] T039 [P] [US6] Integration tests of the end with a moved clock: 29 and 31 seconds after it; submitted by the student, the worker and a reading in the same moment; a worker that is killed at every step, 100 times; 200 attempts that end at once; the worker away for an hour; a stopped and a deleted student (FR-027, FR-029, FR-031, SC-003)
- [x] T040 [P] [US6] Unit tests of `lib/exams/countdown.ts` and `paper-store.ts`: a clock moved by hours in both directions, a phone that slept, a slow answer; what is confirmed and what is not; one request at a time; the pauses; cutting a long body; the box in the page after a reload (FR-027, FR-028, SC-004)
- [x] T041 [P] [US6] **The guard of what leaves**: the field names of the three shapes letter for letter against the contract, by reflection, so that a new field fails; a marked exam through all states, both settings, every route of a student: no mark of a right answer, an explanation or a note where the table of the contract says no (FR-032, FR-036, SC-005)
- [x] T042 [P] [US7] Table tests: points, percentage cut down, verdict at the border for every pass mark; the best of several attempts; who sees the right answers for each mixture of state, setting, passed, attempts left **and another attempt that runs**: while the last attempt runs, none of the earlier ones shows them; an attempt that is taken back; a closed exam, a purged series (FR-034–FR-037)
- [x] T043 [US6] [US7] `exams/{attempts,clock,student_view}.go` and the loop in `cmd/worker/exams.go` (FR-025–FR-037)
- [x] T044 [US6] [US7] `httpapi/exam_handlers.go`: the routes of attempts with their policies, `GET /me/exams` and `…/:slug` complete (FR-025–FR-032, FR-034–FR-037)
- [x] T045 [US6] [US7] `components/exams/` and `/me/attempts/[id]` in all states of ui-routes.md; the start on `/exams/[slug]`; exams in `/me` and on the cards (FR-025–FR-033, FR-035, FR-036, D8, D12–D17)
- [x] T046 [US6] Playwright at 390 px, the first half of the constitution's journey: start, answer the three kinds, the line cut and back, reload, a second browser and back, the device's clock moved by three hours, submit with one question empty; and once each: who is signed in is refused twice while the page of the attempt loads, and the paper opens without a press; the time ends with the page open, with the page closed, without a connection; with the keyboard only; axe; what a screen reader is told about the time (US6, FR-025–FR-033, SC-004)
- [x] T047 [US7] Playwright: passed, failed with and without attempts left, both settings, waiting, the way back from «حسابي»; "back" after signing out shows nothing; another student's address; axe (US7)

**Checkpoint**: an exam without essays works from end to end.

---

## Phase 9: User Story 8 - Grade the essays (P1)

- [x] T048 [P] [US8] Integration tests: order of the list; points outside 0 to the most, half points, for a question that is not an essay; released without all, with another total, twice at once by two admins; taken back and released again, with another attempt running, waiting and graded; empty essays; an admin who was a student and finds an own attempt; the student sees nothing in between; the audit log has admin, time and both totals and no text (FR-038–FR-040, FR-045)
- [x] T049 [US8] `exams/grading.go` (FR-038–FR-040)
- [x] T050 [US8] Its routes with the permission sweep; a running attempt shows nothing to an admin (FR-038–FR-040)
- [x] T051 [US8] Pages `/admin/grading` and `…/[id]`, the number in the sidebar and in `GET /admin/attention`; opened in `navigation.ts` (FR-038–FR-040, FR-044, FR-050, D24)
- [x] T052 [US8] Playwright, the second half of the journey and the end of M7: a student submits essays on a phone, an admin grades on a computer, closes the page in between, releases; the student sees «ناجح» with the comment; taken back and released again; two admins; an empty essay (US8, SC-008)

**Checkpoint**: M7 as the PRD words it.

---

## Phase 10: User Story 9 - The result on Telegram (P2)

- [x] T053 [P] [US9] Integration tests: the token of a student and one of a question at the same webhook, used twice, old, cut, in a group, for a second account; the message for each release; every line of the table in research R14; killed before, inside and after the call 100 times: one message at most, and the row says what is known; disconnected and taken back while it waits; no email in any case (FR-011, FR-041, SC-009)
- [x] T054 [US9] `exams/notices.go`, `identity/student.go` (link, chat), `httpapi/telegram_handlers.go`, the loop; the line in `/me` with its waiting (FR-011, FR-041, D10)
- [x] T055 [US9] Playwright with the fake Telegram: connect, a released result arrives with the button, block, `/me` says so, connect again, disconnect; without a bot no line (US9)

---

## Phase 11: User Story 10 - Look after students and attempts (P2)

- [x] T056 [P] [US10] Integration tests of the list, the file and deleting an attempt: filter and pages; the file read by a program for spreadsheets, Arabic letters, names and addresses that begin with `=`, `+`, `-`, `@` or a tab, a quote and a line break in a name, 2,000 rows without holding them all; no answer of a student in it; a running attempt is refused; a deleted one gives the attempt back (FR-042, FR-045)
- [x] T057 [P] [US10] Integration tests of the students: searched in every spelling, by address, nothing of it in a log; an admin's id is 404; the name also when locked; stopping ends every session at once, signing in answers as for a wrong password; opening; each needs the confirmed session where the contract says so; reasons from the list (FR-043, FR-045, FR-046)
- [x] T058 [US10] `exams/export.go`, `httpapi/student_admin_handlers.go`, `internal/dashboard/` with the new numbers, the new kinds of the audit log in 006's test of sentences, and a warning when an admin's address used up its codes (FR-042–FR-045)
- [x] T059 [US10] Tab «الطلاب», `/admin/students/[id]`, tab «المحاولات» of an exam, the dashboard (FR-042–FR-044, D23, D25, D26)
- [x] T060 [US10] Playwright: find, rename, stop, open; the file; delete an attempt and start again as the student; the dashboard with and without something; axe (US10)

---

## Phase 12: User Story 11 - Leave, and know what is kept (P1)

- [x] T061 [P] [US11] Integration tests of deleting: by the student and by an admin, with everything, while an attempt runs, while a message is being sent, twice; without the confirmed session; an admin's account is refused; the address makes a new account at once and gets nothing of the old one; an open code for a new password becomes a decoy; a form of 23 hours, the lines of codes after 24, addresses of 7 days, an email that still waits after a worker was away for 8 days (FR-012, FR-047, SC-010)
- [x] T062 [US11] **The search over everything**, on the whole stack with the fakes: a student with a marked name, address, chat, listening and essay, and an exam with marked right answers, explanations and notes, go through every action of this feature, also failed ones. Looked through for each mark: every table, every key in Redis, every line of all programs, also Caddy's and PostgreSQL's, the HTML of every page, every answer of every route as a visitor, another student and an admin, the emails and messages, the outbox, the audit log and the security events, before and after deleting. Allowed places are a list in the test, with a reason each; one of them is the address of a former admin on the four entries of research R5, and a student who was never listed has none (FR-032, FR-045–FR-047, SC-005, SC-010)
- [x] T063 [US11] `identity/deletion.go` with its routes and windows; «الخصوصية» with D27, its two times from the constants of the job; `e2e/public/privacy.spec.ts` (FR-012, FR-047, FR-048)
- [x] T064 [US11] Playwright: delete with a wrong and the right password; the other device is signed out; sign up again with the same address; the page «الخصوصية» on a phone (US11)

**Checkpoint**: accounts may be offered.

---

## Phase 13: Polish and the whole

- [x] T065 [P] 200 students in one exam on CI, through Caddy, once all behind one address and once each behind their own. Each does what a browser does: five page loads in the busiest minute, each with `GET /session` and the reads of that page, then the start, the paper, answers with the pauses of the page, the end at once. Nobody is answered 429 or 503; storing under 300 ms for 95 of 100, all submitted within a minute; meanwhile an admin opens ten pages of the panel, and the public pages are as in 003. Lighthouse for `/exams/[slug]` and `/auth/signup` on phones, at least 85 (SC-003, SC-011)
- [x] T066 `host-check.sh` with its cases in `faults.sh`: `attempts-not-submitted` more than two minutes after their end, `results-waiting`, `reset-codes-used-up` for an admin; `RUNBOOK.md`: running attempts before a planned pause, after a break (Q7), a restore (deleted accounts come back: the list of the security events says which, delete them again); the rehearsal of 009 releases this migration with a waiting account and an exam that runs, and its Caddy log has no address of a student (FR-029, FR-046, FR-047)
- [x] T067 Pictures of every state in contracts/ui-routes.md beside the artboards for D1–D27, at 390 and 1440 px, light and dark; the list of accepted pictures that changed (menus, header, series, lesson, sign-in, الخصوصية, dashboard, settings). **Waits for Ahmed, still in part A**, because CI refuses a changed picture that was accepted: after his yes the new ones go in as a commit of their own. **He said yes on 2026-12-28**
- [x] T068 [P] `docs/product/DESIGN_SYSTEM.md` (paper, countdown, card, result), `docs/LOCAL_DEVELOPMENT.md` (an account and an exam in five minutes), `specs/001-foundation-shell/contracts/http-api.md` (its first tables), notes for 008 in `review-notes.md`: `name_locked_at`, taking back with an award, what stays when an account is deleted, the button in the result (FR-051)
- [x] T069 [quickstart.md](quickstart.md) part A from the first line to the last on a fresh clone, without any account (FR-049)

---

# Part B. Needs Ahmed

**A** = Ahmed does it, **B** = the builder does it. Needs part B of 009 and of 006.

- [ ] T070 **A** The answers in [owner-checklist.md](owner-checklist.md): Q1, Q2 and Q10 before the release, the rest with the pictures of T067. **B** writes them into spec.md, PRD and BUSINESS_RULES, and with his yes the one word of `BR-A6`
- [ ] T071 **B** The release with the migration, per the runbook, at an hour without visitors. Accounts of before with a short name are counted
- [ ] T072 **A** An account on his own phone with a clock (SC-001), at Gmail, Outlook and iCloud: the code in the inbox, offered by the phone's keyboard; a new password; the listening on phone and laptop (FR-001, FR-006, FR-013)
- [ ] T073 **A** The bot connected on a phone, a result arrives, blocked and connected again (FR-011, FR-041)
- [ ] T074 **A** with **B** A trial exam of ten minutes with questions that are marked as a trial, on an iPhone and an Android phone: the screen locked for two minutes, a call, flight mode for a minute, the browser closed and opened; **B** compares what was stored with what was typed. Then graded and released (FR-027–FR-029, SC-004, SC-008)
- [ ] T075 **A** The first real exam: questions by the sheikh or whom he names, read once more in the preview, then published. Ten people first, then announced. **B** looks at the first evening: emails, attempts that ended by themselves, essays that wait
- [ ] T076 **B** After a month: emails on the fullest day, codes and questions of who is signed in that were refused by the limits (Q9), attempts that were deleted and why, the bill (SC-012)

---

## Dependencies

- Phase 1 → Phase 2 → everything else. T005 changes the migration, the guard and the default in one commit.
- US1 and US2 (T010–T017) → US3 (T018–T022). US4 needs US3 for signing in and out, and nothing of the exams.
- US5 needs T005 only; T032 needs the components of T045 for its preview, so the preview comes last of all in that page. The
  public side (T034–T036) needs T030.
- US6 and US7 need US3 and T030. US8 needs T043. US9 needs T049. US10 needs T043 and T049. US11 needs everything before it.
- T065–T069 need all before them. Part B needs part A.

**In parallel**: T002 and T003; T004, T006 and T008; T010–T014; T018 and T019; T023 and T024; T028 and T029; T034 with T031;
T037–T042; T048 with T045; T053, T056 and T057; T061 with T059; T065 and T068.

**Order of value**: US1–US3 and US5–US8 are M7. US11 comes before anybody is invited. US4, US9 and US10 can follow.
