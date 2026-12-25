---
description: "Task list for 006 Ask the Sheikh"
---

# Tasks: Ask the Sheikh

**Input**: Design documents from `/specs/006-ask-the-sheikh/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: requested (constitution VII; "a fake Telegram for the tests"). Tests come before the code they cover.

**Do not start** before this plan is reviewed and merged, and 005 is built and merged. Part A needs no answer from Ahmed: the
assumed answers are built. Q1, Q5 and the 20 emails kept for codes are one constant each. The intake stays closed until T075.

**The two parts**

| Part | Tasks | Needs |
|---|---|---|
| **A. Can be built and tested locally** | T001–T068 | a laptop with Docker, and CI. No account and no key. One exception: T066 needs Ahmed's eyes |
| **B. Needs Ahmed** | T070–T076 | his answers, the bot, the email account and the server of 009, an iPhone |

**Rules for the builder**

- Read the constitution, `docs/product/` and this feature's documents first. [plan.md](plan.md) begins with what happens to
  each existing part; a part that is not in the table is not touched.
- **An address, a name, a chat or a word of a question never goes** into a log, an error, an audit entry, the outbox, Redis,
  an address of a page or of the API, or a test's name. When a new place is needed, it is a change of the plan.
- The token of the bot is part of Telegram's addresses, and Go repeats addresses in its errors: no error of
  `internal/telegram` wraps another one.
- Never write an answer, a title or an introduction. Tests use «سؤال تجريبي …» and «[نص رد الشيخ]», recordings are tones, and
  addresses end in `example.com` or `.test`.
- A test that says "there are no questions yet" is turned round in the task that opens the section; [plan.md](plan.md) has the
  whole list. Never relax another check, a limit or a guard.
- Every route goes into 001's frozen list and a sweep in the same commit.
- The repository is public: no key, no username of the real bot, no real address in a file, a picture or a pull request.
- Interface words go in `lib/strings.ts` and in a list in `review-notes.md`. Tokens only, logical CSS only.
- Small commits, Conventional Commits. Do not merge.

---

# Part A. Can be built and tested locally

## Phase 1: Setup

- [ ] T001 Compare the merged 005 with `1b87782`: A1–A8 of [spec.md](spec.md), the number of the migration, the parts table of [plan.md](plan.md), the text of `media_asset_versions_enforce_immutability` in `0005`, the names of 005's protection of ffmpeg, of its folder functions and of the player's owner. Correct the documents of this feature before any code when something moved
- [ ] T002 [P] `docs/product/BUSINESS_RULES.md`: `BR-Q4` with Q5, `BR-D1` with Q1 once answered, the sentence about a changed published answer beside `BR-N7` (Q9); `docs/product/PRD.md` §4.6–§4.8, §5.1, §5.4, §5.7 (introduction), OQ-13; no `[DECIDED]` rule changes a word (FR-047)
- [ ] T003 [P] `docs/product/ARCHITECTURE.md` §3 (jobs), §4 (tables; no `ip_hash`, no normalised email in `questions`), §9 (recordings of admins without a scan, Q17), §5.2 (address of the webhook, reply in the call, one-way link), §5.3 (own ledger, day from midnight UTC, 20 kept), §6 (recordings private until published); `docs/product/OPERATIONS_COSTS.md` (emails, recordings); `specs/009-deployment/` `edge.md` (headers, opened addresses), `configuration.md` (new names) (FR-047, SC-012)

---

## Phase 2: Foundational (blocking)

**Goal**: tables, keys and a fake Telegram. Visitors notice nothing.

- [ ] T004 [P] Integration tests for the migration in `backend/internal/db/`: up, up, down, up; no existing row changes; every rule of data-model.md refuses what it should; the columns of `public_questions` letter for letter; a stored MP3 changes its state on a **new connection** after the migration (the trap of the renamed kind); purging a lesson that an answer links; down refuses while there is a question. In the same commit as T005 the kept `content_schema_test.go` gets the two new lists of plan.md
- [ ] T005 `backend/internal/db/migrations/0006_questions.{up,down}.sql` and `schema.go` per data-model.md; in the same commit `content/terms.go` counts questions, and `publicsite/source_guard_test.go` refuses `questions` and `answers`, seen failing once (FR-033)
- [ ] T006 `backend/internal/settings/settings.go` with tests: the five fields, limits 1–10 and lengths, version and audit as today; `GET /site-settings` does not show them (FR-002, FR-006, FR-043)
- [ ] T007 `backend/internal/config/questions.go` with tests: the names of [contracts/delivery.md](contracts/delivery.md), refused forms, another address for Telegram only in development; `-check-config` names what is wrong and shows no value. `deploy/compose.yaml`, `*.env.example`, `make-secrets.sh` (it adds the two keys to an existing file and changes nothing else), `scripts/deploy-guard.sh`, `scripts/expose-guard.sh` with its reason, `deploy/test/{services_test,fill-env}.sh`, `backend/docker-compose.yml`, `backend/.env.example`. PostgreSQL in both compose files gets `log_error_verbosity=terse`, with a test that breaks a rule with a marked row and looks into the log (FR-030, FR-039, FR-045)
- [ ] T008 `backend/internal/questions/links.go` with tests: token, start, code, keys of the counters and the normalised email per research R2, R4; a table of addresses that are the same and that are not; `start` and `track` of one question have nothing in common; fixed values, so that a changed derivation is noticed (FR-002, FR-008, FR-009)
- [ ] T009 `backend/internal/telegram/client.go` (five methods, `net/http`) and `telegramtest/`, `cmd/telegram-fixture`, in the test stage of `backend/Dockerfile` and in `ci.yml` like `youtube-fixture`; in `docker-compose.yml` as a service of the profile `telegram` that shares Mailpit's network, with token and address from the shell and for the worker only, like `YOUTUBE_API_KEY`; and in the harness of Playwright. Tests: every answer of [contracts/delivery.md](contracts/delivery.md) becomes its word; the token is in no error, also when the connection is refused, the name is unknown or the answer is broken (FR-028, FR-045)

**Checkpoint**: everything that was there works; nothing new is seen.

---

## Phase 3: User Story 1 - Ask a question (P1)

**Independent test**: [quickstart.md](quickstart.md) A2.

- [ ] T010 [P] [US1] Unit tests: what counts as a character, invisible marks taken out, 15 and 1,500, name, unknown علم, `telegram` without a bot; the day in Cairo at both changes of the clock (FR-001, FR-002)
- [ ] T011 [P] [US1] Integration tests of `POST /questions`: order of the refusals (form protection before the human check, check before the limit), closed intake in the moment of sending, the same `request_id` with the same and with other content, twice in the same moment, and after the intake was closed, a token of another form, 8 KB, no row and no count after any refusal (FR-003, FR-004, FR-006)
- [ ] T012 [P] [US1] Integration tests of the counts: 20 at once from one address and 40 at once from one network, spellings of one address, midnight in Cairo, a limit that changes during the day, a closed question that still counts (FR-002, FR-003, SC-002)
- [ ] T013 [US1] `backend/internal/questions/ask.go`: one transaction with counters, question and code (tried again when taken) (FR-001, FR-002, FR-004, FR-008)
- [ ] T014 [US1] `httpapi/question_handlers.go`: `GET /ask`, `POST /questions`; action `ask` in `humancheck/` and `lib/identity/human-check.ts`; policies in `ratelimit/policy.go` with their table test (FR-003, FR-006, FR-007, FR-030)
- [ ] T015 [US1] `questions/similar.go`, `POST /questions/similar` with tests: published ones only, words of a private question find nothing, at least 0.3, five at most, the text in no log (FR-005, FR-039)
- [ ] T016 [US1] Page `/ask` with `components/questions/ask-form.tsx`, `lib/questions/email-slip.ts` with unit tests, all cases of ui-routes.md; `/ask` opened in `navigation.ts` (menu, bottom, `askSection`) with its turned-round tests, `e2e/public/pages.ts`, the site map (FR-001, FR-005–FR-007, FR-046, D1–D5)
- [ ] T017 [US1] Playwright: a question on a phone with the keyboard only; the third of the day keeps the text; similar questions; closed before and during; the answer of the server lost once and pressed again; the human check refuses; axe on each state (US1, SC-001)

**Checkpoint**: questions can be asked on a laptop. On the site the intake is closed.

---

## Phase 4: User Story 2 - Follow the question (P1)

- [ ] T018 [P] [US2] Integration tests of `GET /question-track` and its recording: each state; never email or name; a lesson that was hidden; `telegram.url` only while it can be used; wrong, cut, empty, deleted token: the same bytes (FR-008, FR-010)
- [ ] T019 [P] [US2] A sweep of its own for the routes that take the token, in `httpapi/`: a new route with this header fails until it is in the list; the token as a query or in the address is not read; the log of each request has the pattern only (FR-009, FR-039)
- [ ] T020 [US2] `questions/track.go` and its routes with headers and policy (FR-008–FR-010)
- [ ] T021 [US2] Page `/ask/track/[token]` with `#left=`, code, link, steps, answer and the answer player (`components/questions/answer-player.tsx`, taking the turn through the existing owner); frame without content; headers in Next and in `deploy/caddy/Caddyfile`: no-referrer, noindex, no storing; in the same file the log of research R4 without headers, private links and search words, and 009's `edge.md` says so (FR-009, FR-010, FR-039, D2, D6–D8)
- [ ] T022 [US2] Playwright: through all states with the page open; copy; an unknown link; the HTML of the server has no word of the question; after sending, the page was really loaded, has its headers and nothing of Cloudflare's script; a click on a link leaves without a referrer; a lesson that plays stops when the answer starts; axe (US2, FR-009, FR-010)

---

## Phase 5: User Story 3 - Answer from the phone (P1)

- [ ] T023 [P] [US3] Integration tests of list and draft: tabs and numbers, order, search by code and words in every spelling, never by email, and the words in no address; the first saved draft makes `in_progress`, an empty one takes it back; two admins with one version (FR-011, FR-013)
- [ ] T024 [P] [US3] Integration tests of sending, changing, closing, opening again, category: none of the three parts is refused; a draft lesson and a hidden one are refused; `private` never becomes `publishable`; **the draft route on an answered, a published and a closed question**, each with another text, with nothing in it, with another recording and with `publishable`, always with the right version: 409, the row of the answer, the public page, the delivery and the public copy are the same bytes as before; a draft that is saved in the same moment as the sending; two sendings at once make one answer and one delivery; 50 closed or none; each action once in the audit log and without a text (FR-012–FR-017)
- [ ] T025 [US3] `questions/inbox.go` (FR-011, FR-013)
- [ ] T026 [US3] `questions/answer.go`, `close.go`: answer and delivery in one transaction; changing per data-model.md (FR-012, FR-014–FR-017, FR-023)
- [ ] T027 [US3] `httpapi/question_admin_handlers.go` with the permission sweep, `PUT /admin/question-intake`, `GET /admin/attention` in `auth.AskedByItself`; a test that no answer of these routes has the email (FR-011, FR-016, FR-017, FR-039)
- [ ] T028 [US3] Page `/admin/questions`: tabs, search, filter, choosing and closing, the switch; numbers beside the entries of `admin-sidebar`; opened in `navigation.ts` with its tests and `e2e/admin-access.spec.ts` (FR-006, FR-011, FR-016, FR-046, D12, D13)
- [ ] T029 [US3] Page `/admin/questions/[id]`: question, saved draft (`lib/questions/draft.ts` with unit tests: saving, conflict, page hidden, nothing after «إرسال الرد»), a correction that is sent only by «عدّل» and asks before it is lost, lesson from the search of the site with its minute, visibility, sending, changing, closing; tab «الأسئلة» of the settings (FR-012–FR-016, FR-043, D13, D15, D20)
- [ ] T030 [US3] Playwright at 390 px: answered with text, with a lesson only, with both; two admins; a page closed in the middle of a draft; many closed; sent answer corrected: while it is written, for more than the two seconds, no request leaves the page and the asker's page has the old text, after «عدّل» the new one; axe (US3, FR-011–FR-016)

**Checkpoint**: a question can be asked, answered and read at its link, without any service.

---

## Phase 6: User Story 4 - Answer with the voice (P1)

- [ ] T031 [P] [US4] Tests with recordings that the test makes: WebM without a length, MP4 in fragments, `M4A `, OGG, MP3, two channels, 44.1 kHz; 599, 602 and 660 seconds; silence; a cut file; an MP3 with a picture; a text, a film, OGG with Vorbis, and a list of addresses with the ending `.m4a`. **Title, comment, artist, name of the stream and chapters in M4A, OGG, MP3 and WebM: none of them is in either result**, looked for in the bytes. Both results are right, 11 minutes are refused and not cut, nothing is in the public storage, a refused one gives its word (FR-020, FR-021)
- [ ] T032 [P] [US4] The same tests in the stage `media-test` of 005, with the shipped ffmpeg, and the time for ten minutes on one processor (FR-020, SC-004)
- [ ] T033 [US4] Kind `VOICE` and `media/voice.go`: one run for both files with 005's protection and the lists of research R8, `-map_metadata -1 -map_chapters -1` at each output, the length from the result, the loudest place, writing to the private folder, then `READY`; in every place that names the kinds (data-model.md); retired and deleted with its folder (FR-020, FR-021)
- [ ] T034 [US4] `POST /admin/uploads` with `VOICE`; the rules for `audio/webm` and `audio/mp4` in `format.go`, tested through this route with the recordings of T031 and with a film, a PDF and an MP3 under each of the two names; the draft takes the recording as its owner and lets it go, replacing, throwing away; both cleaning jobs 31 days after sending leave the recording of an answer and delete one that was never saved; `GET /admin/questions/:id/voice` and the one of the tracking page, with length and type; `lib/upload/upload.ts` with kinds and endings, `audio/x-m4a` and types with `;codecs=` (FR-018, FR-020)
- [ ] T035 [US4] `microphone=(self)` in `deploy/caddy/Caddyfile`, in the expected headers of `deploy/test/rehearsal-server.sh`, and in the headers of the development server if it sets any; every other header byte for byte the same; the rehearsal looks into `/admin` and `/ask/track/x` (FR-009, FR-022)
- [ ] T036 [US4] `lib/questions/recorder.ts` as a machine without a browser, with unit tests: kind for each browser, a piece a second, ten minutes, `mute`, `ended`, hidden page, no piece for 3 seconds, refused, missing, screen kept awake or not; `components/admin/questions/recorder.tsx` with level, hearing, again, file, upload, leaving (FR-018, FR-019, D14)
- [ ] T037 [US4] Playwright with Chromium's fake microphone and `Permissions-Policy` as on the server: record, hear, send, hear at the asker's link; permission refused; the page hidden while recording; the upload cut; a chosen M4A; axe (US4, FR-018, FR-019)

---

## Phase 7: User Story 5 - The answer arrives by email (P1)

- [ ] T038 [P] [US5] Integration tests of the ledger: one delivery for each sending; the pauses with a moved clock; `email_refused` at once; a changed answer stops the running one and is delivered; a late worker changes nothing; a reason is always from the list (FR-023, FR-024)
- [ ] T039 [P] [US5] Integration tests with a worker that is killed before the call, during it, after it and before storing: 100 times each, one email each, against a sender that remembers keys as Resend does; a lesson that gets another title between two tries: still one, `sent`; the same after 23 hours (FR-025, SC-006)
- [ ] T040 [P] [US5] Integration tests of the day: 79, 80 and 81 answers with a limit of 100, codes in between, `daily_quota_exceeded` in the middle, one call and not one for each waiting row, midnight UTC, order kept, no failed try counted (FR-026, SC-007)
- [ ] T041 [US5] `questions/delivery.go`, `email.go`, the second kind of content in `email/renderer.go` and `template.go`, the loop in `cmd/worker/questions.go`; `cmd/email-preview` shows the new email; the two code emails are byte for byte the same (FR-023–FR-027, D22)
- [ ] T042 [US5] Playwright with Mailpit, the first half of the constitution's journey: ask, answer with text, a recording and a lesson, one email with the link and without question, name and recording, open it, hear it. In the panel «اتبعت بالإيميل»; a failed one with «ابعته تاني» (US5, FR-024, FR-027)

---

## Phase 8: User Story 6 - The answer arrives on Telegram (P1)

- [ ] T043 [P] [US6] Integration tests of `POST /telegram/webhook`: no secret, a wrong one, 65 KB; every line of the table "the bot gets"; a second chat; a group; the same update twice; the database away: 503; the text of a message in no log and no table (FR-028, FR-029)
- [ ] T044 [US6] `telegram/webhook.go`, `httpapi/telegram_handlers.go`, `questions/bot.go`; in the worker the start of the bot and the hourly look with `service_checks` (FR-028–FR-030)
- [ ] T045 [P] [US6] Integration tests of sending: text of 100, 3,500 and 10,000 characters cut at good places; recording; blocked; recording refused; 429 with a pause; killed between the parts and inside one, 100 times: what is missing is sent, an unclear part once more and never twice more, also when Telegram takes the message and answers 502; the bot switched off meanwhile; followed by email where the contract says so (FR-023–FR-025, SC-006)
- [ ] T046 [US6] Telegram's half of `questions/delivery.go` (FR-023–FR-025)
- [ ] T047 [US6] «اربط تليجرام» on the tracking page with its waiting; the choice on the form and in the settings, only with a bot; way and state in the panel (FR-030, FR-043, D5, D6, D13)
- [ ] T048 [US6] Playwright with the fake Telegram, the second half of the journey and the end of M6: ask with Telegram, press Start, the open page notices it, answer with a recording, the chat has a text and a voice message; not connected and blocked: by email (US6, SC-005)

**Checkpoint**: M6 as the PRD words it.

---

## Phase 9: User Story 7 - Publish answers, and find them (P2)

- [ ] T049 [P] [US7] Integration tests: a private answer cannot be published by any request; without a title or the box; findings with the asker's name in another spelling and with و ف ب ل ك in front, numbers in both kinds of digits and with spaces, dashes and brackets between them, addresses, links, also in the answer; `despite` with another finding; number and address stay after taking back; a change takes it back; a crash before and after the copy; a published question that is deleted while the storage does not answer: the copy goes later (FR-031, FR-032, FR-034)
- [ ] T050 [P] [US7] The public sweep of 003 with questions: marked ones in every state besides published; every field of every public answer compared with the list of the contract; home, search, similar, site map and related (FR-033, FR-036)
- [ ] T051 [US7] `questions/publish.go`, `findings.go` and their routes (FR-031, FR-032)
- [ ] T052 [US7] The public copy: `questions/publish.go` with `storage/public.go` and `edgecache/`; the look every minute in the worker; a row of `public_voice_copies` goes only after both confirmed (FR-021, FR-034)
- [ ] T053 [US7] `publicsite/questions.go` and its routes, home, search, site map (FR-033–FR-036)
- [ ] T054 [US7] Panel: tab «النشر» with the publishing screen, findings, first on the home page, taking back (FR-031, FR-032, D16)
- [ ] T055 [US7] Pages `/qa` and `/qa/[address]`, card on the home page, group in the search with its placeholder; `/qa` opened in `navigation.ts` (menu, computer, footer) with its turned-round tests, `e2e/public/pages.ts`, path for search engines (FR-035, FR-036, FR-046, D9–D11)
- [ ] T056 [US7] Playwright: published, found on the four places, heard, taken back, gone from the four places and from the public storage; an old address with another title; with nothing published; axe (US7, SC-010)

---

## Phase 10: User Story 8 - Private stays private (P1)

- [ ] T057 [P] [US8] Integration tests with a moved clock: 179 and 181 days, answered, closed, opened again, never answered; what is empty and what stays; the link works, sending again does not; deleting a question in every state, also a published one and one that is being delivered: rows, files after the next run, counters, link (FR-037, FR-038, SC-009)
- [ ] T058 [US8] `questions/purge.go`, its loop, deleting in the panel with its window; «الخصوصية» with D21, the number of days from the same constant and the sentence about questions that still wait, `e2e/public/` for its sentences (FR-037, FR-038, FR-040)
- [ ] T061 [US8] **The search over everything**, on the whole stack with the fakes: a question with a marked email, name, chat and wording is asked, connected, answered with a recording, changed, published, taken back, published again and purged. Looked through for each mark: every table, every key in Redis, every line of all programs, also PostgreSQL's after a row that breaks a rule, the HTML of every page, every answer of the public and the admin routes, the emails and messages to others, the outbox and the audit log. Allowed places are a list in the test, with a reason each (FR-009, FR-033, FR-039, SC-008)

---

## Phase 11: User Story 9 - See the day at a glance (P2)

- [ ] T059 [P] [US9] Integration tests with one of everything that waits or fails: numbers, seven days in Cairo, no comparison before 14 days, service states at their borders, activities without a word of a question; a test that names every kind of the audit log that has no sentence; the routes do not keep a session alive (FR-041, FR-042, FR-044)
- [ ] T060 [US9] `internal/dashboard/`, `httpapi/dashboard_handlers.go`, `POST /plays` with its call when a lesson begins (sound, film, YouTube), the sizes of the storages once a day, the row after `backup.sh` that never makes a backup fail (FR-041, FR-042)
- [ ] T062 [US9] `host-check.sh` with its cases in `faults.sh`: `answers-failed` in the last hour, `answers-waiting` more than 15 minutes over their time and not because of the day's limit, `telegram-bot` when a token is there; recordings in `files-not-cleared`; sentences for each in `RUNBOOK.md`, with a new part for the bot, for changing its token and `QUESTION_KEY`, and for a restore (questions that were deleted by hand come back, answers that were on their way go out again) (FR-044)
- [ ] T063 [US9] `/admin` with the dashboard, asking every five minutes while it is seen; `dashboard` opened in `navigation.ts`, the way to السلاسل والدروس turned round with its tests; Playwright: full, quiet, with each fault; axe (US9, FR-041, FR-046, D17–D19)

---

## Phase 12: Polish and the whole

- [ ] T064 [P] Speed with 5,000 published answers: search, similar, list and home under 300 ms on CI; Lighthouse for `/ask`, `/qa` and one answer on phones, at least 85, in the job of 003 (SC-011)
- [ ] T065 The rehearsal of 009 with a question: the keys are made on a server that has the old file, the release runs the migration behind the maintenance page, the fake Telegram calls through Caddy, an answer reaches Mailpit, a recording and the page of a private link are cut in the middle of their response, a search too, and Caddy's log has the lines about it; a known token, the secret of the webhook and the searched word are in no log of any container, the headers are the expected ones; a restore afterwards purges again (FR-009, FR-022, FR-037)
- [ ] T066 Pictures of every state in contracts/ui-routes.md beside the artboards for D1–D22, at 390 and 1440 px, light and dark; the list of accepted pictures that changed (home, menus, search, الخصوصية, settings). **Waits for Ahmed, still in part A**, because CI refuses a changed picture that was accepted: after his yes the new ones go in as a commit of their own
- [ ] T067 [P] `docs/product/DESIGN_SYSTEM.md` (answer player, recorder, dashboard), `docs/LOCAL_DEVELOPMENT.md` (the fake Telegram, opening the intake), notes for 007 in `review-notes.md`: the two cards, the codes' share of the day's emails, connecting students to the bot (FR-047)
- [ ] T068 [quickstart.md](quickstart.md) part A from the first line to the last on a fresh clone, without any account (FR-045)

---

# Part B. Needs Ahmed

**A** = Ahmed does it, **B** = the builder does it. Needs part B of 009: the server, the domain and the email account.

- [ ] T070 **A** The answers in [owner-checklist.md](owner-checklist.md): Q1–Q3 before the intake opens, the rest with the pictures of T066. **B** writes them into spec.md, PRD and BUSINESS_RULES
- [ ] T071 **A** The bot at @BotFather with name and picture, groups not allowed; its token into `providers.env` by his own hand. "Open tracking" and "click tracking" off for the domain at Resend. "Bot Fight Mode" off at Cloudflare. **B** checks each from outside: `getWebhookInfo` through the dashboard, the source of an email, the webhook
- [ ] T072 **B** The release with the migration, per the runbook; the intake is closed. **A** opens it for some minutes and asks a question on his phone, with a clock (SC-001); closes it again
- [ ] T073 **A** with **B** on an iPhone: a recording of one minute and one of ten; the phone locked in the middle; a call in the middle; without permission; a voice memo as a file; the time from the list to «اتبعت» (SC-003). The answer on Telegram on an iPhone and an Android phone: a voice message that plays, the button. Then the bot is blocked, and what Telegram really answers is written into research.md (FR-018, FR-019, FR-024, SC-005)
- [ ] T074 **A** with **B** The answer by email at Gmail, Outlook and iCloud: in the inbox and not in spam, readable, the link works, no tracked link in it (FR-027)
- [ ] T075 **A** Opens the intake, once the sheikh knows and somebody looks every day. **B** looks after the first three days: how many came, how many were spam, how old the oldest is, refusals because of the network's limit (Q5) (FR-003, FR-006)
- [ ] T076 **B** After a month: emails on the fullest day, waiting answers, failed deliveries with their reasons, size of the recordings, the bill; a purge can be seen only after 180 days, so its date goes into the calendar (SC-007, SC-009, SC-012)

---

## Dependencies

- Phase 1 → Phase 2 → everything else. T005 changes the migration, the guard and `terms.go` in one commit.
- US1 (T010–T017) → US2 (T018–T022). US3 needs US1; T026 writes deliveries that nobody sends until T041.
- US4 needs T029 for its place in the page and T021 for the asker's player. T031–T033 can begin after T005.
- US5 needs T026. US6 needs T009, T041. US7 needs US3; T052 needs T033. US8 needs US1 and US3; T061 needs everything before it
  and US7.
- US9 needs T041 and T044 for the states of its services. T064–T068 need all before them. Part B needs part A and part B of 009.

**In parallel**: T002 and T003; T004, T006, T008 and T009; T010–T012; T018 and T019; T023 and T024; T031 with T025; T038–T040;
T043 with T038; T049 and T050; T057 with T059; T064 and T067.

**Order of value**: US1–US3 are a working "ask and read the answer". US4–US6 are M6. US8 comes before the intake is opened;
US7 and US9 can follow.
