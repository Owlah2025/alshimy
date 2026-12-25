# Analysis: 007 Accounts and Exams

Run on 2026-12-25 following `/speckit-analyze` over spec.md, plan.md and tasks.md (and the design documents beside them)
against constitution v1.1.0, and against the code at `ad61b42`. The planner wrote and analysed these documents in one
session. **This is not a review.** Afterwards the foundation of 005 as built (`8572038`) was merged in: it removes nothing
that this plan names, and touches neither accounts nor the outbox.

The SpecKit shell scripts could not run in this environment (its command list does not allow them), so the folder, the
templates and the prerequisites were handled by hand, in the same order: specify, clarify, plan, tasks, analyze.

**Tried, not only read**, on PostgreSQL 16 with the migrations `0001`–`0004` of this repository and invented data:

- The renamed state of an account and emptying the old rows in one transaction; what the kept check says afterwards; the
  address used again.
- The new guard of the encrypted addresses: an old row goes, a young one and every change are refused.
- 20 starts of one student at once: one attempt.
- Two forms for one address proved at the same moment, 30 times each: without a lock on the address a deadlock every time,
  with it one account and one "wrong code".

And with this repository's limiter, with a real Redis and without one: 200 sessions with five page loads each in a minute,
with today's numbers and with those of research R18.

**Not tried by anybody**: real phones, an exam under load (T065), the emails and the bot in the wild, the answer times of
SC-006. Tables of 005 and 006 were not there, because their code does not exist.

## Findings

All were fixed in the documents, except O1–O6, which are open.

| ID | Category | Severity | Location | Finding | Resolution |
|----|----------|----------|----------|---------|------------|
| C1 | Conflict | CRITICAL | `identity/admission.go`, `BR-A4` | Whoever registers an address first decides its name and password, and its owner is locked out | The account is made by the code, from the form of this code; research R1 |
| C2 | Conflict | HIGH | `admission_otp.go` | After five wrong codes a real challenge says "used up", a made-up one never does: it tells who has an account. It is so on `main` today | Decoys in the same table, by the same code; research R2, T011 |
| C3 | Conflict | HIGH | `accounts`, the audit log and the security events | An account cannot be deleted, because rows that can never change refer to it (`BR-D2`) | The row stays, empty, in a state of its own; research R5 |
| C4 | Conflict | HIGH | `outbox_protected_payloads` | The encrypted address of every code stays for ever | The guard lets rows older than seven days go; tried; research R5 |
| C5 | Conflict | HIGH | `BR-A6` against `BR-A4`, both `[DECIDED]` | One says "link", the other decided a code | Asked as Q1; the words are not touched before; T002 |
| C6 | Conflict | HIGH | AdminExam, `BR-E4`, `BR-E9` | The artboard offers unlimited attempts and right answers that are never shown | The rules win, and Ahmed is asked: D18, D19, Q5 |
| C7 | Conflict | MEDIUM | `content/trash.go` | Purging a series would fail on its exam, or delete results of students | The exam stays without its series, the version has the title; T029 |
| C8 | Conflict | MEDIUM | `restricted-navigation.ts` | Public pages do not ask who is there, on purpose. Listening and the card need it | A mark in the browser of a student; research R6, T027 counts the requests |
| C9 | Conflict | MEDIUM | the outbox event of the code | The email of a code names an account that does not exist yet | It names the row of the code; the rules of the outbox allow it; data-model.md |
| U1 | Underspecified | CRITICAL | FR-036, the last attempt | While the last attempt runs, no attempt is left, so an earlier one would have shown the right answers of the same questions in a second window | None is shown while an attempt runs; attempts.md, T042 |
| U2 | Underspecified | HIGH | FR-004, rows that disappear | The first draft deleted the other forms when the account was made. A stranger with an open form would have seen that the owner has just signed up | They become decoys and go on counting; data-model.md, T011 |
| U3 | Underspecified | HIGH | FR-001, two proofs at once | They end in a deadlock, each time | One order of locks, the address first; tried; research R1, T010 |
| U4 | Underspecified | HIGH | FR-027 | A countdown with the clock of the device can be stopped by its owner, and `performance.now()` stands still on a phone that sleeps | The server's remaining time, asked again after each change; research R9, T040 |
| U5 | Underspecified | HIGH | FR-028 | A request that was thought lost could arrive late and bring back an old text | A rising number and a holder; research R10, T038 |
| U6 | Underspecified | HIGH | FR-029 | A task in the queue at the end of an attempt is lost with Redis | The worker looks into the table, and every reading does too; research R9, T039 |
| U7 | Underspecified | HIGH | FR-005 | At the day's limit the loop would try for 42 minutes and give up, and the student would wait for a code | Asked before the form; research R3, T012 |
| U20 | Underspecified | MEDIUM | FR-004 with FR-005 | At 99 of 100 emails the next answer would have told whether the form before sent one | Decoys count too; research R3, T012 |
| U8 | Underspecified | HIGH | FR-006, six digits | A code can be guessed, a link could not | Three tries, six codes a day; the calculation is in research R3; Q9 |
| U9 | Underspecified | HIGH | FR-032 | Shapes that are cut out of the stored question send a new field by themselves | Built field by field, with a test over the names; T041 |
| U10 | Underspecified | MEDIUM | FR-034 | A percentage that is rounded up shows a failed 60% | Compared as whole numbers, shown cut down; D15, T042 |
| U11 | Underspecified | MEDIUM | FR-042 | An address or a name can be a formula for a spreadsheet | An apostrophe in front; research R15, T056 |
| U12 | Underspecified | MEDIUM | FR-041 | After a stop nobody knows whether Telegram took the message | Once at most; the result is in «حسابي»; research R14, T053 |
| U13 | Underspecified | MEDIUM | FR-013 | Old tabs and wrong clocks could take a mark away | Two values with their own times, and seconds "ago"; research R7, T023 |
| U14 | Underspecified | MEDIUM | FR-015 | Signing out on a shared computer would have left the listening there | A second box; research R7, T027 |
| U15 | Underspecified | MEDIUM | FR-038 | A student who becomes an admin could grade an own attempt | Refused; http-api.md, T048 |
| U16 | Underspecified | MEDIUM | FR-010 | Accounts of 009 have names that the rule does not allow | Asked before the first exam, not at signing in; T037 |
| U17 | Underspecified | MEDIUM | FR-012, FR-043 | `suspension.go` asks for a recent sign-in, and nothing offers one | `POST /session-confirmations`; research R16, T008 |
| U18 | Underspecified | MEDIUM | `accounts.status` | Its default follows the renamed value: a new row would be "deleted" | The default goes, each `INSERT` names the state; data-model.md, T005 |
| U19 | Underspecified | LOW | the hourly cleaning | An email that waits longer than seven days would lose its address while the loop reads it | Left until its delivery has ended; data-model.md, T061 |
| V1 | Found by the reviewer | HIGH | `GET /session`, SC-011 | One exam uses up the 120 questions a minute of the whole site: pages without a form token while the time runs, and a closed panel. Without Redis it is 12 | Larger numbers, a name of its own for the panel, no number for site or network under `/me`, and the page asks again by itself; tried; research R6, R18, T007, T046, T065 |
| V2 | Found by the reviewer | HIGH | FR-005, `email_codes` | The count went with the row after 24 hours, so 7 to 10 codes were possible in some minutes, and a live code could be deleted | A line for each code, kept 24 hours from its own time; "send again" for 22 hours, the form for 23; `email_code_requests`, T012 |
| V3 | Found by the reviewer | MEDIUM | SC-010, «الخصوصية» | The address of a former admin stays in the audit log | Said in research R5, SC-010 and on the page |
| V4 | Found by the reviewer | MEDIUM | FR-005, the day's emails | Two locks do not cover the day: 50 forms at once would write 50 at 90 | A third lock, the day; research R3, T012 |
| V5 | Found by the reviewer | LOW | `email_code_requests`, FR-047, «الخصوصية», R18 | What a network is, how long the lines stay, whose address stays, and how the process counts without Redis were not said exactly | Said; data-model.md, FR-047, ui-routes.md, research R18 |
| M1 | Found with the built 005 | HIGH | `listening_progress`, FR-013 | 005 gives a lesson two places, in the sound and in our film. The account had one: the other would be lost, or offered in the wrong recording | Two places with a time each; what was used last follows from them; research R7, data-model.md, http-api.md, T023–T027 |
| M2 | Found with the built 005 | MEDIUM | `GET /me/listening` | It did not name the series, and the device counts «9 من 24» by it | `series` in the answer; T023, T024, T027 |
| M3 | Found with the built 005 | MEDIUM | FR-015 | The small player keeps its lesson under a key of its own, also after signing out | Closed before the box changes; research R7, T026, T027 |
| V6 | Found by the reviewer | MEDIUM | FR-015 | A second tab that plays writes again after signing out | It hears of it, and looks at the mark of the account before each write; research R7, T026, T027 |
| V7 | Found by the reviewer | MEDIUM | FR-014 | Marking a lesson as heard without an account wrote place 0, and it would have won at signing in | No place under 10 seconds is sent, and none with the time of a mark; research R7, T023, T027 |
| E1 | Coverage | MEDIUM | FR-050, FR-006 | Tests in more than fifteen files hold the old way | Named in plan.md, each in the task that changes the way |
| E2 | Coverage | MEDIUM | SC-005, SC-010 | A look at the API's answers only would miss logs, queue and pages | The search over everything, before and after deleting; T062 |
| I1 | Inconsistent | LOW | ARCHITECTURE §4 | Tables for questions and options | Documents; research R8, T003 |
| I2 | Inconsistent | LOW | Exam, SeriesDetail | They promise the button for the ijazah | Until 008 the card says that it comes; D16, ui-routes.md |
| O1 | Open | HIGH | Q1, Q2, Q10 | Ahmed's answers before the release | T070 |
| O2 | Open | HIGH | SC-004 | What real phones do with a page during an exam | T074, before the first exam that counts |
| O3 | Open | MEDIUM | Q9 | 30 codes a day for a network is a guess | T076 counts the refusals |
| O4 | Open | MEDIUM | FR-026 | A second account gives more attempts. Nothing here prevents it | said to Ahmed in owner-checklist.md; awards are approved by name |
| O5 | Open | MEDIUM | 005, 006 | 006 is planned and not built, 005 has its foundation. The bot, the count of emails and the dashboard are used here | T001 |
| O6 | Open | LOW | `main` until 007 | C1 and C2 are in the program that 009 will put on the server. Before 007 an account is good for nothing except for admins, and their rights do not depend on it | said to Ahmed with this plan; the fix is this feature |

## Constitution

| Principle | Result |
|---|---|
| I | No `[DECIDED]` rule is changed; one word of one waits for Ahmed. Changed proposals and places of ARCHITECTURE are listed in plan.md, T002 and T003 |
| II | Artboards named; 27 differences for Ahmed |
| III | No dependency, service or container is added. What looks heavy is explained in plan.md, Complexity Tracking |
| IV | axe and keyboard in T017, T022, T033, T036, T046, T047, T052, T060; the time for screen readers in T046 |
| V | Two boundaries with sweeps, one with a second student. No real address, name or key in a file |
| VI | No question, answer, explanation or comment is written, also not from the artboards |
| VII | Every FR and SC has a task; the journey is in T046 and T052 |
| VIII | No name in code |

## Coverage

| | Count | With a task | In the table "How each criterion is verified" |
|---|---|---|---|
| Functional requirements | 51 | 51 | 51 |
| Success criteria | 12 | 12 | 12 |
| User stories | 11 | 11 | 11 |
| Design decisions | 27 | 27 (T067) | yes |
| Tasks | 76 | — | — |

No task is without a requirement, except T001 and T004 (what stands before everything), T067 (the pictures of D1–D27), and
T070 and T071 (Ahmed, the release).

## What the reviewer could look at first

1. Sign-up and reset: is there an answer left that tells who has an account? research R1–R4, data-model.md `email_codes`.
2. What leaves the server for a student, and when: the table in [contracts/attempts.md](contracts/attempts.md).
3. Storing and ending: holder, number, the 30 seconds, and what happens when a program stops in between.
4. The migration: the renamed state, the guard of the encrypted addresses, and what the kept tests see of it.
