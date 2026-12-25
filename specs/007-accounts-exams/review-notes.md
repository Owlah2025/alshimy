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
- `MaskEmail` still trimmed with `strings.TrimSpace` and not like `NormalizeEmail`, an open note of 002's review. Repaired with
  T015; the test failed with the broken characters before.
- **T002, T003.** One `[DECIDED]` rule changed one word, `BR-A6`, with Ahmed's yes. No other did.

## Sign-up and a new password (T010-T017)

- **`scripts/expose-guard.sh` changed, please confirm it.** Its list of files that may read a secret names the files that the work
  moved to: `admission.go` is `signup.go`, `admission_otp.go` is `email_codes.go`. The pinned read of the code is another line of
  another file. No count moved: one read of the code, three of the pepper, two of a password.
- `POST /email-verification-requests` and `POST /email-verifications` are gone with their form of the human check and
  `VERIFICATION_TOKEN_TTL`. 001's list and both tables of 009 say so. Two tables of a test were right about more than before: 009's
  now asks `/session-confirmations` with a body that fits, which it did not.
- `PASSWORD_RESET_TOKEN_TTL` is 15 minutes instead of 30: it now runs from the right code to the new password.
- `TestConcurrentPasswordResetRequests...` and `TestConcurrentVerificationResends...` sent 16 requests at once for one address from
  one network. FR-005 lets four through, so they hold that number now, on the real clock.
- `TestAdmissionResponsesExcludeRequestCanaries` never tested an accepted form: its password held the word of the address, so each
  answer was a refusal. It now says 202 first.
- `cmd/e2e-seed` could read a code out of the outbox, for nobody. That is gone; browser tests read the email, as a person does. New
  is `-age-code <form> -by <time>`, which makes a code older and changes no count.
