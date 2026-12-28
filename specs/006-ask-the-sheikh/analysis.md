# Analysis: 006 Ask the Sheikh

Run on 2026-12-25 following `/speckit-analyze` over spec.md, plan.md and tasks.md (and the design documents beside them)
against constitution v1.1.0, and against the code at `1b87782` (the plan of 005 at `280f796` is merged in since). The
planner wrote and analysed these documents in one session. **This is not a review.** What the reviewer found in the first
round on PR #11 is marked **PR1**; what the planner found while answering it, **PR1 +**.

The SpecKit shell scripts could not run in this environment (its command list does not allow them), so the folder, the
templates and the prerequisites were handled by hand, in the same order: specify, clarify, plan, tasks, analyze.

**Tried, not only read**, on a laptop, with invented data and the images of this repository:

- 20 submissions at once against the counter in PostgreSQL 16: 2 stored.
- The renamed value of a type with a stored MP3: the trap is real, and only a new connection shows it.
- What PostgreSQL writes into its log when a row breaks a rule, with and without `log_error_verbosity=terse`.
- Search and similar questions over 5,000 invented answers.
- ffmpeg 6.1.2 with recordings as Chrome, an iPhone and the voice memos make them, cut, silent, and of 11 minutes.

**Not tried by anybody**: an iPhone, a real bot, the real email account, Cloudflare in front of the webhook, ffmpeg 8.1 of
005 with these recordings (T032). What is said about them comes from the pages in research R12.

## Findings

All were fixed in the documents, except O1–O6, which are open.

| ID | Category | Severity | Location | Finding | Resolution |
|----|----------|----------|----------|---------|------------|
| C1 | Conflict | CRITICAL | `0001_baseline`, outbox, `transactional_email_*`, `audit_events` | They can only grow. Answers sent on the road of the codes would leave every asker's address there for ever, against `BR-D1` | A ledger of its own that names the question only; research R1, R5 |
| C2 | Conflict | CRITICAL | PostgreSQL's own log | The default writes the whole row that breaks a rule, with address and question, into the container's log | `log_error_verbosity=terse` in both compose files, and a test; research R1, T007, T061 |
| C3 | Conflict | HIGH | `media_asset_versions_enforce_immutability` | After the renaming to `VOICE` the function would refuse every file, also an MP3 and a film | The migration writes it anew; the test uses a new connection; data-model.md, T004 |
| C4 | Conflict | HIGH | Caddy's `Permissions-Policy: microphone=()` | No admin could record on the server, while everything works on a laptop. A value for `/admin` only would fail after signing in | `microphone=(self)` for the whole site, and Playwright with the server's header; research R8, T035, T037 |
| C5 | Conflict | HIGH | `BR-T4`, the kept email loop | Resend's "the day is over" counts as a failed try there and ends after 42 minutes | Waiting is not failing; research R6, T040 |
| C6 | Conflict | HIGH | ARCHITECTURE §6, recordings in the public storage | A private answer would have a public address for ever | Private, through the API; a copy only while published; research R9 |
| C7 | Conflict | HIGH | `content/terms.go` | A علم that only questions use looks unused, and deleting it would end in an error | Counted there; in the commit of the migration, T005 |
| C8 | Conflict | MEDIUM | `trusted.go` | It says that a new kind without a virus scan is a product decision | Asked as Q17; research R8 |
| C9 | Conflict | MEDIUM | `withVersion` | The first draft of the contract sent the version in the body; the panel sends it in `If-Match` | http-api.md |
| C10 | Conflict | MEDIUM | `BR-Q4`, five a day for a network | Subscribers of a mobile network share addresses | 20, as a changed `[PROPOSAL]`; Q5, T002 |
| U1 | Underspecified | HIGH | deleting a published question | The key of the public copy stood in the question's row and went with it: the recording would have stayed public without anybody knowing its address | A table for the copies; data-model.md, T049, T052 |
| U2 | Underspecified | HIGH | FR-025, the email's key | A key made from the text would have sent a second email when a lesson got another title between two tries | One key for each delivery, and Resend's 409 counts as "sent"; delivery.md, T039 |
| U3 | Underspecified | HIGH | FR-025, Telegram | Nothing recognises a repeated message there | "Begun" and "done" are stored for each part; at most one repeat; delivery.md, T045 |
| U4 | Underspecified | HIGH | FR-009, the page after sending | A change of page inside the browser keeps the headers of the form and Cloudflare's script beside the private link | A full load; ui-routes.md, T021, T022 |
| U5 | Underspecified | HIGH | FR-020 | The length of a recording from Chrome is not in the file, a cut one is accepted by ffmpeg, and a muted microphone gives a file that looks right | Size before, length after, loudest place; research R8, T031 |
| U15 | Underspecified | HIGH | FR-020, 005's list of decoders | It knows no Opus: every recording from Chrome, Firefox and WhatsApp would have been refused | Its own lists, tried; research R8, T031, T033 |
| U6 | Underspecified | HIGH | FR-004 | A repeated press after the second question of the day, or after the intake was closed, would have been refused although the question was stored | The id is looked up before the rules; research R2, T011 |
| U7 | Underspecified | MEDIUM | FR-039, search in the panel | Words of a private question would have stood in addresses | In a body; http-api.md, T023 |
| U8 | Underspecified | MEDIUM | FR-005 | The same for the similar questions | `POST`, form protection, no log; T015 |
| U9 | Underspecified | MEDIUM | `internal/telegram` | The bot's token is part of every address, and Go's errors repeat addresses | Errors are words of a list; T009 |
| U10 | Underspecified | MEDIUM | FR-045 | The fake Telegram listens on 127.0.0.1 only, which no other container reaches | It shares Mailpit's network, as the worker does; delivery.md, T009 |
| U11 | Underspecified | MEDIUM | FR-012, "at least one part" | As a rule of the database it would forbid deleting a lesson that is the only part of an answer | A rule of the program; the view leaves such an answer out; data-model.md, T004 |
| U12 | Underspecified | MEDIUM | FR-037, backups | A restore brings back what was deleted and sends again what was on its way | The purge runs hourly; the rest is in the runbook; research R10, T062 |
| U13 | Underspecified | MEDIUM | `auth.AskedByItself` | A dashboard that is left open would keep the session alive for days | Both routes are in the list; T027, T059 |
| U14 | Underspecified | LOW | changing `QUESTION_KEY` | Every old link would have seemed lost | Old links go on working; research R4 |
| E1 | Coverage | MEDIUM | FR-046 | Tests and lists in six files say that these sections do not exist | Named in plan.md, each in the task that opens the section |
| E2 | Coverage | MEDIUM | SC-008 | A search in the API's answers only would miss logs, queue, emails and the audit log | Everything, with a list of the allowed places; T061 |
| I1 | Inconsistent | LOW | ARCHITECTURE §5.2, `/api/telegram/webhook` | Outside the list of 001 and its sweeps | `/api/v1/telegram/webhook`; T003 |
| I2 | Inconsistent | LOW | AdminDashboard | It shows «412 شخص بدأوا البوت», the text of a new question, and «R2» | D17–D19 |
| R1 **PR1** | Conflict | CRITICAL | http-api.md, the draft route | It worked on a sent answer too: half-typed text would have reached visitors two seconds later, a private answer could have become publishable (`BR-N4`), and an empty draft would have removed a published answer | Only for `received` and `in_progress`; a correction stays in the page until «عدّل»; data-model.md, FR-015, T024, T029, T030 |
| R2 **PR1** | Conflict | CRITICAL | research R4, "Caddy writes no request log" | It warns when a response is cut, with address and headers: the private link, and the secret of the webhook | Its log drops headers, private links and, **PR1 +**, the words of a search; tried; T021, T065 |
| R3 **PR1** | Underspecified | HIGH | research R8 | Title, comment and chapters of a recording would have gone out with it, to the asker and to every visitor | Taken off at each output; tried with four kinds, and **PR1 +** that once for both is not enough; T031, T033 |
| R4 **PR1** | Conflict | HIGH | `format.go` | `audio/webm` and `audio/mp4` would have been refused before anybody looked inside | A rule for each; T034 |
| R5 **PR1** | Underspecified | HIGH | who owns a recording | The job for files without an owner would have deleted the recordings of sent answers after 30 days | The draft takes it with `AttachTx`; data-model.md, T034 |
| R6 **PR1** | Inconsistent | LOW | plan.md, "No other check changes" | `content_schema_test.go` holds the lists of kinds and audit modules | Named; T004 |
| R7 **PR1** | Underspecified | MEDIUM | FR-025, Telegram's 5xx | It can come after the message was taken, so one part could have arrived four times | Unclear, one more try after 30 minutes; delivery.md, T045 |
| R8 **PR1** | Underspecified | MEDIUM | findings | They missed «لأحمد» and «0100 123 4567» | Prefixes and joined digits; http-api.md, T049 |
| R9 **PR1** | Underspecified | MEDIUM | «الخصوصية», questions that nobody answers | Their details stay, and the page did not say so | Said there, and asked in question 1 of owner-checklist.md; T058 |
| O1 | Open | HIGH | Q1, Q2, Q3 | Ahmed's answers before the intake opens | T070, T075 |
| O2 | Open | HIGH | FR-018, FR-019 | Nobody knows what a locked iPhone does to a recording; Apple does not say | T073; a file from the voice memos is the way out |
| O3 | Open | MEDIUM | FR-023, FR-024 | What Telegram answers when a bot is blocked is not on its pages | T073, written into research.md |
| O4 | Open | MEDIUM | Q5 | 20 a day for a network is a guess | T075 counts the refusals |
| O5 | Open | MEDIUM | `BR-Q2` | A mistyped address gets a private answer. It is decided; the hint for common slips is all that is done | said to Ahmed in owner-checklist.md |
| O6 | Open | MEDIUM | 005 | It is planned and not built. Its protection of ffmpeg, its folders and its player are used here | T001 |

## Constitution

| Principle | Result |
|---|---|
| I | No `[DECIDED]` rule is changed. Changed `[PROPOSAL]`s are Q5 and Q9; changed places of ARCHITECTURE are listed in plan.md and T003 |
| II | Artboards named; 22 differences for Ahmed |
| III | No dependency, service or container is added. The second ledger is explained in plan.md, Complexity Tracking |
| IV | axe and keyboard in T017, T022, T030, T037, T056, T063 |
| V | Keys: two made on the server, one typed by Ahmed. No real address, bot or question in a file |
| VI | No answer, title or introduction is written; the introduction is left out until it exists |
| VII | Every FR and SC has a task; the journey is in T017, T042 and T048 |
| VIII | Names come from the settings and from Telegram |

## Coverage

| | Count | With a task | In the table "How each criterion is verified" |
|---|---|---|---|
| Functional requirements | 47 | 47 | 47 |
| Success criteria | 12 | 12 | 12 |
| User stories | 9 | 9 | 9 |
| Design decisions | 22 | 22 (T066) | yes |
| Tasks | 75 | — | — |

No task is without a requirement, except T001 and T004 (what stands before everything), T066 (the pictures of D1–D22), and
T070 and T071 (Ahmed).

## What the reviewer could look at first

1. Is there a way left by which a detail of an asker gets out? research R1 and R4, T061.
2. Deliveries: the table of reasons in [contracts/delivery.md](contracts/delivery.md), and the promise of FR-025.
3. The migration: the renamed kind, and what a kept test sees of it.
4. Twenty a day for a network, and what an attacker with many addresses can still do (research R3).
