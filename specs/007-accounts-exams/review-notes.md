# Notes for the reviewer: 007 Accounts and Exams

Part A of [tasks.md](tasks.md) is built in four parts, each with a review of its own:

1. Foundation, sign-up and a new password, «حسابي» (T001–T022)
2. Listening on several devices; building, finding and taking an exam (T023–T047)
3. Grading, the result on Telegram (T048–T055)
4. Students, leaving, the finish (T056–T069)

Built on the branch of 006 before that one is finished, as Ahmed asked on 2026-12-25; it is merged in again before each review.
Ahmed answered Q1 to Q16 on the same day: all as proposed.

## Before any code

- **T001, 005 and 006 as they are built, against `ad61b42`.** The next migration is `0007`. A1 does not hold: 005 and 006 are not
  merged into `main` yet, and of 006 only questions, tracking, the inbox, answers and part of the recording are there. What of A6 is
  missing, and who fills the gap:
  - The **webhook, the bot and the loop of deliveries** (006, T038–T048) do not exist. `internal/telegram` has the client and the
    fake, so T054 waits for them or brings only what is not theirs.
  - The **count of the day's emails** is not written, but `EMAIL_DAILY_LIMIT` is read (`config/questions.go`), and
    `answer_deliveries` and `service_checks` are tables of `0006`. FR-005 counts in them directly and needs nothing more.
  - The **dashboard** has only `GET /admin/attention`. T058 adds to what is there when it is built.
  - `internal/email` still sends one kind of content; 006 adds a second one there (its T041), so this feature changes only the two
    texts of its own.
- The statuses of the kept codes are as [contracts/http-api.md](contracts/http-api.md) has them, except that an unknown challenge
  that asks for its code again gets 202 today; that is the change the contract names.
- `MaskEmail` still trims with `strings.TrimSpace` and not like `NormalizeEmail`, an open note of 002's review. Repaired with T015.
- **T002, T003.** One `[DECIDED]` rule changed one word, `BR-A6`, with Ahmed's yes. No other did.
