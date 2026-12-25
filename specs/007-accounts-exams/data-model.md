# Data model: Accounts and Exams

Migration `0007_accounts_exams` (number to be checked in T001). It adds eight tables, one view and six columns, renames one
value of a type, and changes one guard. It empties the accounts that never proved their address. It runs in one transaction,
and `backend/internal/db/schema.go` moves with it.

**Down**: refuses with a sentence while there is an exam, an attempt, a place, or a deleted account. Otherwise it drops what
was added, gives the value its old name and the column its default, and restores the guard letter for letter. The values
`EXAMS` and `STUDENTS` of the audit log's modules stay, as in 006.

**A release with a migration** means the maintenance page, a backup and the way of 009. No attempt should run meanwhile; the
runbook says how to see it (T066).

## `accounts`

| Column | Change | Meaning |
|---|---|---|
| `status` | value `PENDING_VERIFICATION` is renamed to `DELETED`; no default any more | `ACTIVE`, `SUSPENDED`, `DELETED` |
| `name_locked_at` | new, timestamptz, null | set by 008 at the first request or award (`BR-A3`) |
| `telegram_chat_id` | new, bigint, null | |
| `telegram_linked_at` | new, timestamptz, null | exactly when there is a chat |
| `telegram_dropped_at` | new, timestamptz, null | Telegram refused the last message, so the connection ended. Emptied by a new one |
| `telegram_link_hash` | new, bytea, 32, unique, null | SHA-256 of the token that waits for Start |
| `telegram_link_expires_at` | new, timestamptz, null | exactly when there is a hash |

- **Deleted** means: `normalized_email` and `email` are `deleted-{id}@account.invalid`, `display_name` is «حساب محذوف», and
  verification, chat, link and lock are empty. A check of the table holds this. The kept check
  `accounts_verified_status` follows the new name by itself.
- The migration does this with every account in the renamed state, and deletes their passwords and sessions. **Tried** on
  PostgreSQL 16, in one transaction.
- `display_name` holds the full name of a student. `BR-A2` is a rule of the program and not of the table, because admins and
  accounts of before may have other names.

## `email_codes`

One row for one form that waits for its code.

| Column | Type | Meaning |
|---|---|---|
| `id` | uuid | the challenge the page knows |
| `purpose` | `signup` \| `reset` | |
| `address_key` | bytea, 32 | keyed hash of the normalised address; finds the other rows of an address |
| `decoy` | boolean | nothing can be proved with it (any more) |
| `normalized_email`, `email`, `full_name`, `password_hash` | text, null | exactly for a `signup` that is open |
| `account_id` | uuid, null, → `accounts` | exactly for a `reset` that is open |
| `code_digest` | bytea, 32 | of the code that was sent last; for a decoy random |
| `tries` | smallint | of this code |
| `sends` | smallint, 1–6 | the number of its last code: the revision of the email's event. No limit counts it |
| `sent_at`, `expires_at` | timestamptz | of the last code |
| `used_at` | timestamptz, null | the right code was entered |
| `created_at` | timestamptz | |

- **Open** means: no decoy and not used. Also when its tries are used up, because a new code can be asked for.
- Asking again writes a new digest, `tries` 0, `sends` + 1. The old code is dead with it. It is refused for a row that is older
  than 22 hours: no live code is deleted with its row.
- **A row becomes a decoy**, with the four texts and the account emptied and a random digest: all other `signup` rows of an
  address when its account is made; every row of an account that is deleted. `tries`, `sends` and times go on, so nobody who
  has the id notices (research R2). For a stopped account nothing changes: the right code is answered like a wrong one.
- Asking and asking again take the locks of the address, the network and the day, in this order (research R3). Proving and
  deleting take the lock on the address first, then the account, then the rows.
  **Tried**: without this order two proofs at once end in a deadlock (research R1).
- Indexes on `(address_key, purpose)` and `created_at`.
- Deleted 23 hours after `created_at`, hourly, and by nothing else.
- The digest is made as today (`digestFor`), with a domain of its own for each purpose and the id in it.
- The email goes out as today, through the outbox. Its event names the row (`EMAIL_CODE`, with `sends` as the revision)
  instead of an account; the rules of that table allow it without a change.

## `email_code_requests`

One line for each code that was asked for, the first and every further one, decoys too. It is what the limits count (research
R3), and it outlives the row in `email_codes`.

| Column | Type | Meaning |
|---|---|---|
| `id` | bigint, by itself | |
| `purpose` | `signup` \| `reset` | |
| `address_key` | bytea, 32 | as in `email_codes` |
| `network_key` | bytea, 32 | keyed hash of the network **this** request came from: an IPv4 address as it is, an IPv6 address by its first 64 bits |
| `asked_at` | timestamptz | |

- Written in the transaction that writes the row or its new digest, under the same locks. A refused request writes none.
- Counted with `asked_at` in the last 24 hours: for address and purpose (6), for address, purpose and network (4), for the
  network (30). The day's emails: all lines since midnight UTC.
- Indexes on `(address_key, purpose, asked_at)`, `(network_key, asked_at)` and `asked_at`.
- Deleted when `asked_at` is more than 24 hours ago, hourly. It names no row and no account, and holds no address in words.

## `listening_progress`

| Column | Type | Meaning |
|---|---|---|
| `account_id` | uuid, → `accounts`, deleted with it | primary key with the next |
| `item_id` | uuid, → `items`, deleted with it | |
| `position_sec`, `duration_sec` | integer, ≥ 0, null | place in the sound; both or none |
| `position_at` | timestamptz, null | time of the server; empty with a place = older than every other, its time is not known |
| `film_position_sec`, `film_duration_sec`, `film_position_at` | the same | place in our film (005) |
| `heard` | boolean | |
| `heard_at` | timestamptz, null | the last change of the mark; empty = never touched |

Writing one lesson: each of the two places is taken when its time is newer than the stored one, or when none is stored; a
place without a time only when none is stored. The mark is taken when its time is newer than `heard_at`. Taking a mark back
also sets both places to 0 with the time of the taking back, except one that is newer. So an old place that arrives later
does not bring the lesson back.

Used last is the film when the sound has no place, or when `film_position_at` is newer than `position_at` or alone. Otherwise
it is the sound.

## `exams`

| Column | Type | Meaning |
|---|---|---|
| `id` | uuid | |
| `series_id` | uuid, unique, null, → `series`, set to null when the series is purged | |
| `duration_min` | smallint, null, 1–180 | null until an admin sets it (`BR-E4`: no default) |
| `max_attempts` | smallint, null, 1–20 | the same |
| `pass_pct` | smallint, 60, 1–100 | |
| `shuffle` | boolean, true | |
| `reveal` | `final` \| `each`, `final` | when the right answers are shown |
| `draft` | jsonb, null | changes that are not published; before the first publishing the whole exam |
| `published_version_id` | uuid, null, → `exam_versions` of this exam | what a start gets |
| `published_at`, `published_by` | null | set = published. Closing empties them and keeps the version |
| `version` | integer | rises with every change by an admin |
| `created_by`, `updated_by`, `created_at`, `updated_at` | | |

`published_at` only with a version, a duration and a number of attempts.

## `exam_versions`

| Column | Type | Meaning |
|---|---|---|
| `id` | uuid | |
| `exam_id`, `number` | uuid, smallint | unique together; deleted with the exam |
| `series_title` | text | at publishing, for results that outlive the series |
| `content` | jsonb | the questions, below |
| `questions`, `essays` | smallint | how many in all, how many essays |
| `points`, `essay_points` | smallint | the total, and the essays' part of it |
| `created_at`, `created_by` | | |

```text
content   {questions: [question]}                                                       1 to 100
question  {id, kind: "choice",     text, options: [{id, text}], right: option id, explanation|null}
          {id, kind: "true_false", text, right: "true"|"false",                   explanation|null}
          {id, kind: "essay",      text, points, max_length, notes|null}
```

| Limit | |
|---|---|
| text of a question | 3–1,000 characters |
| options | 2–6, each 1–300, no two the same |
| explanation | up to 1,000 |
| points of an essay | 1–100, first 5 |
| longest answer | 100–5,000, first 1,500 |
| notes | up to 3,000 |

Points of `choice` and `true_false` are 1 and are not stored. The draft has the same shape, and may have gaps until it is
published.

## `exam_attempts`

| Column | Type | Meaning |
|---|---|---|
| `id` | uuid | |
| `exam_id`, `version_id` | → `exams`, → `exam_versions` of the same exam | an exam with attempts cannot be deleted |
| `account_id` | uuid, → `accounts` | deleted with the details of the account |
| `status` | `in_progress` \| `pending_grading` \| `graded` | |
| `started_at`, `deadline_at` | timestamptz | |
| `pass_pct` | smallint | as it was at the start |
| `question_order` | jsonb | ids of the questions, with the ids of their options |
| `holder` | uuid | the page that may write |
| `saved_seq`, `saved_at` | integer, timestamptz | the last request that was stored |
| `submitted_at`, `submitted_by` | null | `student` or `deadline` |
| `auto_points` | smallint, null | set at submitting |
| `essay_points` | smallint, null | set at the release; 0 without essays |
| `passed` | boolean, null | set at the release, or at submitting without essays |
| `graded_by`, `graded_at` | null, → `accounts` | empty for an attempt without essays; never the student |
| `release` | smallint, 0 | rises with each release |
| `reopened_at` | timestamptz, null | taken back for grading, until the next release |
| `version` | integer | for two admins |

Rules of the database:

- `in_progress`: nothing of submitting, points or verdict. `pending_grading`: submitted, `auto_points`, no verdict. `graded`:
  all of them.
- At most one row that is not `graded` for each exam and account: a partial unique index. **Tried** with 20 inserts at once.
- Indexes on `deadline_at` where `in_progress`, on `(status, submitted_at)`, and on `account_id`.

## `attempt_answers`

| Column | Type | Meaning |
|---|---|---|
| `attempt_id` | uuid, → `exam_attempts`, deleted with it | primary key with the next |
| `question_id` | uuid | of the version |
| `choice` | text, null | id of an option, or `true`, `false` |
| `essay` | text, null, up to 5,000 | at most one of the two |
| `points` | smallint, null | an essay's, given by an admin; a rule of the program: at most the question's |
| `comment` | text, null, up to 1,000 | |

At submitting, each essay without an answer gets a row with 0 points, so that every essay has one to grade.

## `exam_notices`

One message about one release (contracts/attempts.md): `attempt_id` (deleted with it) and `release` as primary key,
`status` (`waiting`, `sending`, `sent`, `failed`, `unclear`, `cancelled`), `tries`, `next_attempt_at`, `claim`,
`claimed_until`, `begun_at`, `reason`, `created_at`, `sent_at`. No text, no chat.

## View `public_exams`

The only thing that `internal/publicsite` may read about exams.

- **Rows**: exams with `published_at`, of a series in `public_series`.
- **Columns**: `series_id`, `question_count`, `essay_count` (not `questions`: the guard of 006 refuses that word), `points`, `duration_min`, `max_attempts`, `pass_pct`, `open` (the series is
  `completed`), `published_at`. A test compares the list letter for letter.
- **Not in it**: ids of exam and version, content, draft, admins.

`source_guard_test.go` refuses the names of the tables of this file in that package.

## What else changes

| Part | Change |
|---|---|
| guard of `outbox_protected_payloads` | a row older than 7 days may be deleted; a change is refused as before. **Tried** |
| `identity_security_events`, types | also `ACCOUNT_DELETED`, `PASSWORD_RESET_CODE_EXHAUSTED`, `STUDENT_NAME_CHANGED`, `TELEGRAM_LINKED`, `TELEGRAM_UNLINKED` |
| `audit_events`, modules | also `EXAMS`, `STUDENTS`; `content_schema_test.go` stays as strict as it is |
| `content/trash.go`, `Purge` | before a series goes: an exam of it without an attempt is deleted. One with attempts stays, without its series |
| `identity_action_secrets` | no change; the two purposes of verification get no new rows. Old rows stay, because the security events name them |

## States of an attempt

| From | To | By |
|---|---|---|
| — | `in_progress` | the start |
| `in_progress` | `graded` | submitting, without essays |
| `in_progress` | `pending_grading` | submitting, with essays |
| `pending_grading` | `graded` | «اعتماد النتيجة» |
| `graded`, with essays | `pending_grading` | taken back by an admin |
| any but `in_progress` | gone | deleted by an admin |
| any | gone | the account is deleted |

A running attempt cannot be deleted by an admin: the page of the student would lose its ground. It ends by itself.

## Cleaning, hourly

1. `email_codes` older than 23 hours, `email_code_requests` older than 24.
2. `outbox_protected_payloads` older than 7 days, unless its email is still waiting: the loop reads the address there. The
   loop itself gives up after 42 minutes, so such a row exists only after a worker was away for days.
3. `telegram_link_hash` after its end.
