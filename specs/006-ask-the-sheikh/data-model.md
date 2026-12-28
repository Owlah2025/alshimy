# Data model: Ask the Sheikh

Migration `0006_questions` (number to be checked in T001). It adds seven tables, one view, columns in `site_settings` and
`media_asset_versions`, and gives an unused value of a type a new name. It changes no existing row and runs in one
transaction. `backend/internal/db/schema.go` moves with it.

**Down**: refuses with a sentence while there is a question or a file of the kind `VOICE`. Otherwise it drops what was
added, gives the value its old name and restores the function letter for letter. The value `QUESTIONS` of `audit_module`
stays: rows of the audit log may use it, and the log cannot be changed.

**A release with a migration** means the maintenance page, a backup and the way of 009. Going back later means restoring the
backup; questions that arrived after it are then lost, with their links. The runbook gets a sentence about it (T062).

## `questions`

One row for each question. The only table with details of an asker.

| Column | Type | Meaning |
|---|---|---|
| `id` | uuid | also the base of both links (research R4) |
| `request_id` | uuid, unique | from the form; the same press twice is one question |
| `code` | text, unique, `^Q-[2-9A-HJKMNP-TV-Z]{5}$` | what people tell us |
| `track_hash` | bytea, 32, unique | SHA-256 of the token of the tracking link |
| `start_hash` | bytea, 32, unique, null | SHA-256 of the bot's token; only for `telegram` |
| `email` | text, null | as typed, checked like an account's |
| `name` | text, null, 1–80 | |
| `body` | text, 15–1,500 characters | the original, never public |
| `category_id` | uuid, null, → `categories` | what the asker chose, then what an admin set |
| `channel` | `email` \| `telegram` | the wish of the asker |
| `telegram_chat_id` | bigint, null | set by Start |
| `telegram_linked_at` | timestamptz, null | |
| `status` | `received` \| `in_progress` \| `answered` \| `closed` | `BR-Q9` |
| `close_reason` | `duplicate` \| `out_of_scope` \| `unclear`, null | exactly when `closed` |
| `finished_at` | timestamptz, null | exactly when `answered` or `closed`; the 180 days begin here |
| `personal_deleted_at` | timestamptz, null | |
| `public_title` | text, null, 5–150 | written by an admin |
| `public_body` | text, `''`, up to 1,500 | the longer wording, if one is needed |
| `public_number` | bigint, null, unique | from a sequence, at the first publishing, for ever |
| `published_at`, `published_by` | null | |
| `featured_at` | timestamptz, null | first on the home page; only while published |
| `public_voice_key` | text, null, → `public_voice_copies` | the copy that is heard now; only while published |
| `version` | integer | rises with every change by an admin, also of the draft |
| `created_at`, `updated_at` | | |
| `search_title`, `public_search` | generated | `arabic_normalize` of the title; of title and text |

Rules of the database:

- `email` is null exactly when `personal_deleted_at` is set, and then `name`, `telegram_chat_id` and `start_hash` are null too.
- `telegram_chat_id` and `start_hash` only with `channel = 'telegram'`.
- `published_at` only with `status = 'answered'`, `public_title` and `public_number`; `public_voice_key` and `featured_at`
  only with `published_at`.
- Who published, drafted and sent: → `accounts`, as in the other tables.
- Trigram index on `search_title` where `published_at` is set; index on `(status, created_at)`; on `finished_at` where
  `personal_deleted_at` is null.

There is no column for the network address or its hash (ARCHITECTURE §4 planned `ip_hash`), and none for the normalised
email or the Cairo day: `question_counters` has all that is needed, for two days.

`categories` gets a new user: `content/terms.go` counts where a علم is used before it deletes one, and must count questions,
or the deletion ends in an error of the database.

## `answers`

At most one row for each question, first as a draft. Saving a draft writes it only while the question is `received` or
`in_progress` and `sent_at` is empty, both read under the lock of the question; the statement itself names `sent_at IS NULL`
too. After that nothing writes it but "changing a sent answer" (below), because visitors read this row through
`public_questions`.

| Column | Type | Meaning |
|---|---|---|
| `question_id` | uuid, primary key, → `questions`, deleted with it | |
| `body` | text, `''`, up to 10,000 | |
| `voice_version_id` | uuid, null, → `media_asset_versions` | a `READY` file of the kind `VOICE`. It belongs to the question: taken with `AttachTx` (owner `QUESTION` and the question's id) in the transaction that writes this column, let go with `RetireTx` in the one that changes it. Saving again with the same recording takes nothing |
| `item_id` | uuid, null, → `items`, set to null when the lesson is purged | |
| `item_at_sec` | integer, null, ≥ 0 | |
| `visibility` | `private` \| `publishable`, `private` | |
| `drafted_by`, `drafted_at` | | who began, for «بدأ يرد من 5 دقايق» |
| `sent_by`, `sent_at` | null | empty = draft |
| `edited_at` | timestamptz, null | |
| `revision` | integer, 1 | rises when a sent answer is changed; deliveries name it |
| `search_text` | generated | |

"At least one of text, recording and lesson" is a rule of the program at sending and changing, not of the database: purging
a deleted lesson after 30 days empties `item_id`, and a rule would forbid that for ever.

## `answer_deliveries`

One sending of one revision by one way. No detail of the asker.

| Column | Type | Meaning |
|---|---|---|
| `id` | uuid | also in the email's `Idempotency-Key` |
| `question_id` | uuid, → `questions`, deleted with it | |
| `revision` | integer | |
| `channel` | `email` \| `telegram` | the real way |
| `status` | `waiting` \| `sending` \| `sent` \| `failed` \| `cancelled` | |
| `attempts` | smallint, 0–4 | failed tries |
| `next_attempt_at` | timestamptz | |
| `claim`, `claimed_until` | uuid, timestamptz, null | exactly while `sending` |
| `parts_done` | smallint, 0 | for Telegram |
| `part_begun_at` | timestamptz, null | set before a call, emptied after it |
| `repeated` | boolean, false | one unclear part was sent again already |
| `reason` | text, null | a word of the list in [contracts/delivery.md](contracts/delivery.md) |
| `created_at`, `sent_at` | | `sent_at` with `email` is what the day's limit counts |

- At most one unfinished row (`waiting`, `sending`) for each question: a partial unique index.
- Index on `next_attempt_at` where `status = 'waiting'`.

## The small tables

| Table | Columns | |
|---|---|---|
| `question_counters` | `day`, `kind` (`email` \| `network`), `key` (bytea, 32), `used` | primary key of the first three. `day` is the day in Cairo. Rows older than yesterday are deleted hourly |
| `public_voice_copies` | `key` (primary key, `^answers/[0-9a-f]{32}/answer\.mp3$`), `created_at`, `released_at` | every copy of a recording that is, or may be, in the public storage. It does not name its question: deleting a question must not lose the key of a file that is still public |
| `play_counts` | `day`, `item_id` → `items`, `plays` | primary key of the first two; deleted with the lesson |
| `service_checks` | `name`, `ok`, `detail` (jsonb), `checked_at` | `telegram` {username, waiting, error, and since while there is one}, `storage` {public_bytes, private_bytes}, `email` {paused_until}, by the worker; `backup` {name}, by `backup.sh` |

`detail` never holds a text that a service sent: it is shown to admins, and the texts of Telegram can name addresses.

## `site_settings`

| Column | Default |
|---|---|
| `question_intake_open` | `false` (Q2) |
| `question_closed_message` | `''`: the page then shows the sentence of the artboard |
| `question_daily_limit` | `2`, 1–10 |
| `question_intro` | `''`: nothing is shown |
| `answers_by_telegram` | `true` |

They belong to the existing form, version and audit of the settings. `question_intake_open` and `question_closed_message`
can also be changed from the inbox, through a route of their own, so that the switch there does not need the whole form.

## `media_assets`, `media_asset_versions`

The type `media_asset_kind` has the value `THUMBNAIL`, which nothing makes any more since 005. The migration **renames it to
`VOICE`**, as `0002` did with three values of Gradex. A new value could not be used in the same transaction; the renamed one
can. **Tried** on PostgreSQL 16 with `0001`–`0004`.

- It refuses to run when a row of the kind `THUMBNAIL` exists. None can: no route ever accepted one here.
- **Trap**: a check follows the new name by itself, the text of a function does not. Three places in
  `media_asset_versions_enforce_immutability` compare with `'THUMBNAIL'`; after the renaming the function fails for *every*
  file, also an MP3 (tried). A connection that used the function before does not show it, so the test opens a new one. The
  migration writes it anew from the text of `0005`, without the branches for pictures of courses, and drops the index
  `media_thumbnail_single_version`.
- `VOICE` is `PRIVATE`: `media_assets_visibility_by_kind` names only the public kinds.

| Column or check | Change |
|---|---|
| `voice_folder` | new, text, null, `^voice/{uuid}/[0-9a-f]{24}/$` in the private storage, with `answer.mp3` and `answer.ogg`. Only for `VOICE`, set exactly in the change that makes it `READY` |
| `duration_sec` | as for an MP3, measured from the finished file |
| `last_failure_category` | also `VOICE_FORMAT`, `VOICE_TOO_LONG`, `VOICE_SILENT` |
| the trigger | trusted `VOICE` files may be `audio/mpeg`, `audio/mp4`, `audio/ogg`, `audio/webm`, up to 30 MB; `READY` only with evidence, `voice_folder` and a length; `public_key` never |

Places in the code that name the kinds one by one and must learn this one: `RetireUnattachedFiles`, `DeleteRetiredFiles` (it
deletes the folder too), the query `files-not-cleared` of `host-check.sh`, `trustedProfileTypes`, the limits of `format.go`,
`limits.go`, the lists of the upload page.

**A recording without an owner is deleted after 30 days** by `RetireUnattachedFiles` and `DeleteRetiredFiles`. That is right
for one that was uploaded and never saved, and it is why a draft takes its recording at once and not first at sending. A
test runs both jobs 31 days after sending: the recording of the answer is there, one that was never saved is gone.

A recording that is replaced, or whose draft is thrown away, is retired like every file and deleted after 30 days. When its
question is deleted, it is retired with a date 30 days back, and the next hourly run deletes it.

## View `public_questions`

The only thing that `internal/publicsite` may read about questions.

- **Rows**: `status = 'answered'`, `published_at` set, `sent_at` set, `visibility = 'publishable'`, a recording only with
  its public copy, and at least one of text, recording and a lesson that is in `public_items`.
- **Columns**: `number`, `title`, `body`, `category_id`, `answer_text`, `voice_key`, `voice_sec`, `item_id` and
  `item_at_sec` (null when the lesson is not public), `answered_at` (of the last change), `published_at`, `featured_at`,
  `search_title`, `search_text`.
- **Not in it**: `id`, `code`, both hashes, `email`, `name`, `body` of the asker, `channel`, everything of Telegram, who
  drafted, sent or published. A test compares the list of columns letter for letter.

`source_guard_test.go` refuses `questions` and `answers` in that package, as it does `items` and `series`.

## States of a question

| From | To | By |
|---|---|---|
| — | `received` | the form |
| `received` | `in_progress` | the first saved draft |
| `in_progress` | `received` | the draft is thrown away |
| `received`, `in_progress` | `answered` | sending |
| `received`, `in_progress` | `closed` | closing; a draft is thrown away |
| `closed` | `received` | opening again, while the details exist |
| any | gone | deleting. Its public copy is released in the same transaction |

`answered` never goes back: the asker has the answer. It can be changed (`BR-N7`).

**A correction is not a draft.** Until «عدّل» is pressed it exists only in the page of the admin who writes it: no route
takes half of one, the asker and the visitors keep the answer as it was sent, and closing the page loses the correction,
after a question. A recording made for it goes up without an owner, and the change takes it.

**Changing a sent answer**, in one transaction: new `revision`, `edited_at`; a published question is taken back
(`published_at`, `featured_at`, `public_voice_key` empty, the copy released, number and wording stay); an unfinished
delivery is `cancelled`, and a new one is written when there was an unfinished one or when the box is ticked. `publishable`
may become `private`, never the other way round (`BR-N4`).

## Publishing with a recording

1. A new random key is written into `public_voice_copies`.
2. The private MP3 is copied there.
3. Transaction: the version is still the same, then wording, `public_voice_key`, `public_number` (the first time),
   `published_at`, `published_by`. When it is not the same any more, the copy is released.

Taking back, changing and deleting set `released_at` in their own transaction. Every minute the worker takes the released
copies, and those older than ten minutes that no question names (a stop after 1 or 2), deletes the object, clears
Cloudflare, and deletes the row only after both confirmed.

## Purge, hourly

1. Details of questions whose `finished_at` is more than 180 days ago: `email`, `name`, `telegram_chat_id`,
   `telegram_linked_at`, `start_hash` empty, `personal_deleted_at` now; an unfinished delivery becomes `cancelled`. 500 rows
   at a time.
2. `question_counters` before yesterday.

The 180 days are one constant (Q1).
