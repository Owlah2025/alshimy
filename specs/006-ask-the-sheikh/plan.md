# Implementation Plan: Ask the Sheikh

**Branch**: `006-ask-the-sheikh` | **Date**: 2026-12-25 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/006-ask-the-sheikh/spec.md`

## The parts we have, and what happens to each

The direction is: reuse what is here. Read at `1b87782`; 005's code does not exist yet, so its parts are named as its plan
has them.

**Used as they are**

| Part | For what |
|---|---|
| `email.Sender` with `fake`, `mailpit`, `resend`; `Message`; `SendFailure` | Sending answers. The adapters do not change |
| `humancheck/`, `httpapi/human_check.go`, `lib/identity/human-check.ts`, `components/auth/human-check.tsx` | The form. One more action, `ask` |
| Form protection and strict JSON (`admission_security.go`), `ratelimit/` | The form. New policies for asking, tracking, similar questions, plays |
| Upload in parts, checks, evidence, `RetireTx`, `DeleteRetiredFiles` (`media/`), `lib/upload/*` | Recordings. A new kind goes the road of the MP3 |
| ffmpeg's protection, the public folder and clearing by prefix (005) | Preparing a recording; the public copy |
| `arabic_normalize`, `searchWords`, `allWords`, `publicRead`, the view rule and its guard (003) | Public answers and the search |
| The player's owner and channel (003, 005) | One sound at a time |
| `settings/`, its version and audit | Five more fields |
| `admin/` audit, `withVersion`, permission sweep (001, 002) | The inbox |
| `live/` status, `needs_review`, `missing_held_at` (004), films that failed (005) | The dashboard. No new table for these, as PRD §5.1 says |
| `components/layout/navigation.ts` and its README (009) | Opening the sections |
| `make-secrets.sh`, `host-check.sh`, the rehearsal, `faults.sh`, `youtube-fixture` as the model of a fake service | Operating and trying |

**Changed**

| Part | What changes | Why |
|---|---|---|
| `email/renderer.go`, `template.go` | The shell takes a second kind of content: an answer, without "expires" and with its own preheader. The two code emails stay byte for byte | FR-027 |
| `media/types.go`, `trusted.go`, `format.go`, `limits.go`, `publish.go`, `attach.go` | Kind `VOICE`, private, with its step in between; a rule each for `audio/webm` and `audio/mp4` in the check of the first bytes, with the brand `M4A `; OGG | research R8 |
| `content/terms.go` | Counts questions before a علم is deleted | data-model.md |
| `publicsite/` | `questions.go`; home, search, site map; the guard learns two names | FR-033–FR-036 |
| `settings/settings.go`, `settings-tabs`, tab «الأسئلة» | Five fields | FR-043 |
| `cmd/worker/main.go` | Loops: delivery, bot, purge, storage once a day | research R5, R7, R10, R13 |
| `auth.AskedByItself` | Two routes more | FR-041 |
| `deploy/caddy/Caddyfile`, the rehearsal's copy of its headers, 009's `edge.md` | `microphone=(self)`; no-referrer and noindex on `/ask/track/*`; the log without headers, private links and search words (research R4) | FR-022, FR-009, FR-039 |
| `deploy/compose.yaml` (`postgres`) | `log_error_verbosity=terse` | Its log would show a whole question with its address (research R1) |
| `deploy/compose.yaml`, `*.env.example`, `make-secrets.sh`, `deploy-guard.sh`, `host-check.sh`, `backup.sh` | Two keys made by themselves, one typed; new warnings; one row after a backup | FR-030, FR-044 |
| `app/admin/page.tsx`, `admin-sidebar` | The dashboard; numbers beside the entries | FR-041 |

**Not used, although it is there**

| Part | Why |
|---|---|
| The outbox and `transactional_email_*` for answers | They can only grow, so an address in them could never be deleted (`BR-D1`); they give up after 42 minutes and know no day's limit (research R1, R5). For preparing a recording the outbox is used as today: it carries an id |
| The Redis limiter for "two a day" | It may forget (research R2) |
| `media-switch.tsx` and the memory of the player | An answer is not a lesson |

**Removed**: the value `THUMBNAIL` and its branches in the database function. It becomes `VOICE`. The empty tables of
thumbnails stay, as 005 left them.

**Tests that hold "there are no questions yet"** and are turned round on purpose, each named in its commit: two cases of
`navigation.test.ts`, `e2e/layout.spec.ts` (`/ask`, `/qa`), `e2e/public/about.spec.ts`, `e2e/public/home.spec.ts`,
`e2e/admin-access.spec.ts` (`/admin` leads to السلاسل والدروس), the header check of `rehearsal-server.sh`. And the test of
the database's lists, `internal/db/content_schema_test.go`: the kinds become `AUDIO,DOCUMENT,IMAGE,VIDEO,VOICE`, and the
audit modules end with `,CONTENT,SETTINGS,QUESTIONS`; it stays as strict as it is. No other check changes.

## Summary

A visitor sends a question through the form protection, the human check and an exact daily count in PostgreSQL. The private
link is computed from the question's id with a key, and only its hash is stored. An admin answers on a phone; a recording
goes up as every file and is prepared for browsers and for Telegram. Sending writes the answer and a delivery in one
transaction; a loop in the worker brings it to the asker by email or bot, counts tries, waits when the day's emails are used
up, and never sends an email twice. Publishing is a step of its own with its own wording, read through a view that has no
detail of the asker. Email, name and chat go after 180 days.

## Technical Context

**Language/Version**: Go 1.26.x; TypeScript 5, Node 22 (unchanged)

**Primary Dependencies**: none added. Telegram is spoken to with `net/http`: five methods

**Storage**: PostgreSQL 16, migration `0006` ([data-model.md](data-model.md)); both existing storages

**Testing**: `go test` unit and `-tags=integration`; recordings made by ffmpeg in the test; a Telegram in memory; Mailpit;
Playwright with Chromium's fake microphone; pictures at 390 and 1440 px, light and dark. iPhone, real bot and real email by
hand (part B)

**Target Platform**: the server of 009, not bought yet; phones first, also for the admins

**Project Type**: web application (Go API + worker, Next.js)

**Performance Goals**: an answer is out within 2 minutes (SC-005), a recording of ten minutes ready within 60 seconds
(SC-004), search under 300 ms (SC-011)

**Constraints**: 100 emails a day; Telegram knows no repeated call; the repository is public; no detail of an asker in a log
or an address

**Scale/Scope**: some thousand questions a year, 4 admins; 28 new routes, 7 new pages, 7 tables, 22 design decisions

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Product docs**: ✅ with updates. Every `[DECIDED]` rule of Q, N and T is built as written. `[PROPOSAL]`s built:
  `BR-Q4`–`BR-Q6`, `BR-Q9`, `BR-Q10`, `BR-N6`–`BR-N8`, `BR-T3`, `BR-T4`, and the assumption `BR-D1`. Changed proposals: 20
  instead of 5 a day for a network (Q5); a changed published answer waits for a new publishing (Q9). ARCHITECTURE changes:
  recordings private until published, no `ip_hash` and no normalised email in `questions`, `/api/v1/telegram/webhook`,
  hourly instead of daily purge. T002 and T003 update the documents.
- **II. Prototype**: ✅ artboards Ask, Track, QA, Main, HomeDesktop, Search, Admin, AdminDashboard, AdminSettings. D1–D22 are
  listed for Ahmed; T066.
- **III. Reuse, no invention**: ✅ the first part of this plan. Two new packages, `questions` and `telegram`. No dependency,
  service or container is added.
- **IV. Arabic RTL and accessibility**: ✅ existing components; names for the recorder's states, live regions for "sent" and
  "connected", the level is never the only sign; axe on every new state.
- **V. Security**: ✅ admin boundary and audit for each route; 256 bits; only hashes stored; the bot's token in one file;
  secret compared in constant time; webhook without a cookie but with a secret; headers changed in two places and named; the
  tests of the sweeps grow. No secret, no real address in a file.
- **VI. Religious content**: ✅ no answer, title or introduction is written by a program or by us. Tests and pictures use
  «سؤال تجريبي» and «[نص رد الشيخ]». The recording is not altered. The introduction is left out until it exists.
- **VII. Traceability and tests**: ✅ table in the spec, each task names its FR. The journey that the constitution asks for,
  "ask → answer delivered by email and Telegram", with the daily limit: T017, T042, T048.
- **VIII. Simple, reusable**: ✅ names of the sheikh and the bot come from the settings and from Telegram.

**Post-design re-check**: ✅. One point looks like a violation of III: a second ledger for emails beside that of 001. The
first can never forget an address, and this feature has to.

## Project Structure

### Documentation (this feature)

```text
specs/006-ask-the-sheikh/
├── spec.md               # requirements, D1–D22, questions Q1–Q17, assumptions
├── plan.md               # this file
├── research.md           # decisions R1–R14, what was tried, facts from outside
├── data-model.md         # migration 0006, states, publishing, purge
├── contracts/
│   ├── http-api.md       # public, asking, bot, admin
│   ├── ui-routes.md      # screens and words
│   └── delivery.md       # the loop, email, Telegram, settings, the fake
├── quickstart.md         # how to try it on a laptop, and by hand with the real services
├── checklists/requirements.md
├── owner-checklist.md    # for Ahmed, in Egyptian Arabic
├── tasks.md
└── analysis.md
```

### Source Code (repository root)

```text
backend/
├── internal/questions/                  # new
│   ├── links.go                         # both links, code, counters' keys
│   ├── ask.go, similar.go               # rules, limits, storing
│   ├── track.go
│   ├── inbox.go, answer.go, close.go    # admins
│   ├── publish.go, findings.go          # queue, wording, what looks personal
│   ├── delivery.go, email.go, bot.go    # the loop and its two ways
│   └── purge.go
├── internal/telegram/                   # new: client.go, webhook.go, telegramtest/
├── internal/dashboard/                  # new: one read, service_checks, plays
├── internal/media/voice.go              # new: preparing a recording
├── internal/publicsite/questions.go     # new
├── internal/email/{renderer,template}.go, internal/settings/, internal/content/terms.go
├── internal/httpapi/{question,question_admin,telegram,dashboard}_handlers.go   # new
├── internal/config/questions.go         # new
├── internal/db/migrations/0006_questions.{up,down}.sql, schema.go
├── cmd/worker/questions.go              # its loops
└── cmd/telegram-fixture/

frontend/src/
├── app/(public)/ask/, app/(public)/ask/track/[token]/, app/(public)/qa/, app/(public)/qa/[address]/
├── app/admin/page.tsx, app/admin/questions/, app/admin/questions/[id]/
├── components/questions/                # form, tracking, list, answer player, home card
├── components/admin/questions/          # inbox, composer, recorder, lesson picker, publishing
├── components/admin/dashboard/
├── lib/questions/{recorder,draft,email-slip}.ts
├── lib/api/questions.ts, lib/upload/upload.ts, lib/strings.ts
└── components/layout/navigation.ts

deploy/
├── caddy/Caddyfile, compose.yaml, env/*.example
├── scripts/{make-secrets,host-check,backup}.sh, test/{faults,rehearsal-server,services_test,fill-env}.sh
└── RUNBOOK.md
```

**Structure Decision**: rules about questions live in `internal/questions`; `internal/telegram` knows the service and
nothing about questions, so that 007 can use it; `publicsite` reads the view only.

## Order of the work

1. Documents, migration, keys, settings, the fake Telegram (T001–T009).
2. Ask and follow (US1, US2): useful by itself with a closed intake (T010–T022).
3. Answer with text and lesson (US3), with the voice (US4) (T023–T037).
4. Delivery by email (US5) and Telegram (US6). Here M6 is done as the PRD words it (T038–T048).
5. Publishing (US7) (T049–T056).
6. Purge, privacy (US8), dashboard (US9) (T057–T063).
7. Finish: speed, rehearsal, pictures (T064–T068).
8. Part B with Ahmed: words, bot, email account, a real iPhone, opening the intake.

Nothing is opened before US8: details that cannot be deleted must not be collected. The switch of the intake is the lock.

## Risks

| Risk | What is done |
|---|---|
| A detail of an asker gets out by a way nobody thought of | a marked question goes through everything and the marks are searched everywhere (T061); one table, one view |
| A published answer says who asked | wording written anew, findings, a box, and a person who heard the recording. The rest is judgement |
| Recording fails on the sheikh's iPhone | no trust in one event; a file from «المذكرات الصوتية» works too; T073 is the first task of part B after the bot, before anything is announced |
| `microphone=(self)` is forgotten or undone | the rehearsal compares the headers; the recorder's test runs with them |
| More questions than anybody can answer | closed at the release, opened by hand (Q2), one press to close, many closed at once |
| The day's emails are used up | answers wait in order, codes keep 20; Telegram has no limit; the dashboard shows it |
| Telegram repeats or loses something | one repeated message at most; the link has the answer |
| Cloudflare's protection against programs stops the webhook | the owner's list says to leave "Bot Fight Mode" off; the hourly look at the webhook warns |
| A mistyped address gets a private answer | the hint for common slips; said to Ahmed. The rule is decided (`BR-Q2`) |
| A recording holds something that attacks the decoder | only admins upload; ffmpeg runs inside 005's protection; what goes out is made anew. No virus scan, as for every file today (Q17) |
| The renamed kind breaks MP3s | the trap is known and tried (data-model.md); every kept media test runs on a new connection after the migration |
| 005 changes while it is built | T001 compares; the parts of 005 that 006 needs are named in the table |

## Complexity Tracking

| Part | Why it is needed | Simpler choice, and why not |
|---|---|---|
| A ledger for deliveries of its own | addresses must be deletable; waiting for the next day; no second message on Telegram | the ledger of 001: research R1, R5 |
| Counters in PostgreSQL | exactly two, also at the same moment and after a restart | Redis: may forget. Counting rows: two submissions at once both see one |
| Recordings through the API | a private answer without a public address (FR-021) | a public address that nobody can guess: cannot be taken back once it is known |
| A table for the public copies | a copy must never be left behind, also after a crash or after its question was deleted | a column in `questions`: gone with the question, while the file is still public |
| `service_checks` | the API sees neither the storage's size nor the backup nor the bot | asking the services on every load of the dashboard |
