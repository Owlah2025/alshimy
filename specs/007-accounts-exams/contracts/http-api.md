# HTTP API: what 007 adds and changes

Base path `/api/v1`. JSON; errors as problem+json. Every route goes into the frozen list of
[001](../../001-foundation-shell/contracts/http-api.md) and into the sweeps in the same commit, and the removed ones leave
both.

## Accounts, signed out

Order as today: body limit and strict JSON, form protection, human check where 009 puts it, limiter, then the rules.

| Method and path | |
|---|---|
| `POST /student-registrations` | `{full_name, email, password}`, human check `signup` → 202 *challenge*, for every address |
| `POST /email-verification-codes` | `{challenge_id, code}` → 201 with the session, as today. Now it makes the account |
| `POST /email-verification-code-resends` | `{challenge_id}` → 202 *challenge* without `masked_email`, for a challenge of either kind: the server does not know the address of a decoy, and the page has shown it already. 410 `CODE_REQUEST_OVER` for one that is used, older than 22 hours or unknown; today an unknown one is answered as if a code were on its way |
| `POST /password-reset-requests` | `{email}`, human check `reset` → 202 *challenge*, for every address |
| `POST /password-reset-codes` | new. `{challenge_id, code}` → 200 `{token, expires_at}` |
| `POST /password-resets` | `{token, password}`, unchanged |
| `GET /session/bootstrap` | gains `email_until`: null, or the time from which codes are sent again. The API counts at most twice a minute, as research R3 says, with decoys |
| ~~`POST /email-verification-requests`~~, ~~`POST /email-verifications`~~ | removed with the human check's action `verify` (research R4) |

```text
challenge   {challenge_id, masked_email, expires_at, resend_available_at, code_length, maximum_attempts}   as today
```

| Status | `code` | When |
|---|---|---|
| 422 | `VALIDATION_FAILED` with `#/full_name`, `#/email`, `#/password` | |
| 400 | `VERIFICATION_CODE_INVALID` | wrong, too old, used, unknown challenge, decoy |
| 429 | `VERIFICATION_CODE_EXHAUSTED` | the tries of this code are used up, for a decoy too |
| 429 | `VERIFICATION_CODE_RESEND_TOO_SOON` | under 60 seconds |
| 429 | `CODE_LIMIT_REACHED` | FR-005, for an address or a network; the answer does not say which |
| 410 | `CODE_REQUEST_OVER` | asking again too late; the page begins with the form |
| 503 | `EMAIL_DAY_FULL` with `resume_at` | asked before anything about the address is looked up |

The statuses of the kept codes are today's; T001 compares them.

## Accounts, signed in

| Method and path | Who | |
|---|---|---|
| `GET /session` | everybody | as today, with larger numbers (research R18) |
| `GET /sessions`, `DELETE /sessions` | also students | the list of open devices, and ending all of them, as today for admins; the list with larger numbers |
| `POST /password-changes` | also students, as today | |
| `POST /session-confirmations` | everybody signed in | new. `{password}` → 204; the session counts as freshly signed in. A wrong one: 401 `AUTHENTICATION_FAILED`, limited like `POST /sessions` |

## The student

Under `/me`. A boundary of its own beside that of the panel, built from the same parts: signed in, role student, the new
capability `OWN_LEARNING`, origin and form protection for every change, strict JSON up to 64 KB, `private, no-store`. An
admin gets 403, a signed-out caller 401. Its sweep: every route of the group, with nobody, an admin, a stopped student,
**and a second student who asks for what belongs to the first**: 404, as for something that does not exist.

| Method and path | |
|---|---|
| `GET /me` | `{name, name_complete, name_locked, email, telegram: {linked, dropped}|null}`; null without a bot, `dropped` when Telegram refused the last message |
| `PATCH /me` | `{name}` → *as above*; 409 `NAME_LOCKED` |
| `DELETE /me` | with a session that was confirmed in the last ten minutes, else 403 `RECENT_AUTHENTICATION_REQUIRED` → 204, and the cookie is gone |
| `POST /me/telegram` | → `{url, expires_at}`; 409 `TELEGRAM_OFF` without a bot |
| `DELETE /me/telegram` | 204 |
| `GET /me/listening` | `{data: [place]}`, the newest 2,000 |
| `POST /me/listening` | `{changes: [change]}`, 1–200, one for each lesson → 204. Unknown lessons are left out without a word |
| `GET /me/series` | series that were begun, by a mark or by 10 seconds of a lesson's sound or film: `{data: [{title, slug, image, heard, lessons, at}]}`, public ones only, the newest first, at most 50 |
| `GET /me/exams` | `{data: [*mine*]}`: every exam with an attempt, the one with the last start first |
| `GET /me/exams/:slug` | *mine*, also without an attempt; 404 without a published exam |
| `POST /me/attempts` | `{series}` (its slug) → 201 or 200 `{id}`; 409 with a code of [attempts.md](attempts.md) |
| `GET /me/attempts/:id` | *attempt*, by its state |
| `POST /me/attempts/:id/holder` | `{after: holder|null, as: holder|null}` → *paper* |
| `PUT /me/attempts/:id/answers` | `{holder, seq, answers}` → `{seq, remaining_ms}` |
| `POST /me/attempts/:id/submission` | the same body → *attempt* |

```text
place      {item, series: id|null, sound: {sec, duration}|null, film: {sec, duration}|null, last: "sound"|"film", heard, at}
change     {item, sound: *moved*|null, film: *moved*|null, heard: {value, ago}|null}
moved      {sec, duration, ago|null}          ago in seconds; null: not known, taken only when the account has none there

standing   {state: "open"|"running"|"waiting"|"passed"|"no_attempts"|"closed",
            attempts_used, attempts_left, best: {id, points, total, percent, passed}|null, running: id|null}
mine       {series: {title, slug|null}, + the fields of standing, attempts: [*line*]}
line       {id, number, state: "running"|"waiting"|"graded", remaining_ms|null, submitted_at|null, percent|null, passed|null, reopened}

paper      {holder, continues, seq, remaining_ms, duration_min, series, questions: [*asked*], answers: {id: choice|text}}
asked      {id, kind, text, points, options: [{id, text}]|absent, max_length|absent}

attempt    running   {state, id, series: {title, slug|null}, number, attempts, remaining_ms}
           waiting   {state, id, series, number, attempts, submitted_at, submitted_by, reopened,
                      auto: {points, of}, essays_of}
           graded    {state, id, series, number, attempts, submitted_at, submitted_by, standing: *standing*,
                      points, total, percent, passed, auto: {points, of}, essays: {points, of}|null,
                      essay_marks: [{points, of, comment|null}],
                      review: [*reviewed*]|null, review_after: "pass_or_last"|"running"|null}
reviewed   {kind, text, options|absent, mine: choice|text|null, right: choice|absent, explanation|null,
            points, of, comment|null}
```

- `paper` and `reviewed` are the only two shapes with the text of a question, and `reviewed` the only one with a right
  answer. Each shape is a type of its own; T041 compares every field name with this block.
- **Limits** (research R18), in a minute: `POST /me/listening` 12 for an account; `PUT …/answers` 120 for an attempt, `POST
  …/holder` and `…/submission` 20 each; everything else under `/me` 120 for an account. **None of them has a number for the
  whole site or for a network.** Above: 429 with `Retry-After`, and the page waits. Without Redis the process counts with
  the same numbers. When it cannot either, the routes of an attempt let through: a student must not lose an exam because a
  counter is away, and the account's own boundary stands before them.
- A body of answers is cut by the page: at most 30 answers and 48 KB in one request.
- `ago` below 0 counts as 0, above ten years as ten years.

## For anybody, reading

Mounted with `publicRead`: no header and no cookie reaches the reading.

| Method and path | Answer |
|---|---|
| `GET /exams` | `{data: [*public exam*]}`: open ones, the newest first |
| `GET /exams/:slug` | *public exam* with the slug of its series; 404 when the exam is not published or the series not public |
| `GET /series/:slug`, `GET /series/:slug/lessons/:number` | gain `exam`: *public exam* or null |
| `GET /sitemap` | gains the pages of open exams |

```text
public exam   {series: {title, slug, image, award}, open, questions, essays, points, duration_min, max_attempts, pass_pct}
```

`open: false`: the series goes on. The page of the exam then has the rules and the sentence, and no button.

## Admin

Under `/admin` with the kept rules of 002. **V** marks routes that need the loaded version in `If-Match`; another one is 409
`EDIT_CONFLICT`. Exams and grading: `CONTENT_MANAGEMENT`; students: `SECURITY_OPERATIONS`.

| Method and path | |
|---|---|
| `GET /admin/exams` | `{data: [{series: {id, title, status, state}, exam: *summary*|null}], waiting}`: series with an exam first, then finished ones without |
| `GET /admin/series/:id/exam` | *exam* or `{exam: null, series}` |
| `POST /admin/series/:id/exam` | 201 *exam*, an empty draft; 409 `EXAM_EXISTS`, 409 for a series in the trash |
| **V** `PATCH /admin/exams/:id` | the five settings, each optional → *exam*. They hold at once |
| **V** `PUT /admin/exams/:id/questions/:qid` | *question* → *exam*. An unknown id is a new question at the end. In the draft, may have gaps |
| **V** `DELETE /admin/exams/:id/questions/:qid` | |
| **V** `PUT /admin/exams/:id/order` | `{questions: [id]}`: all of them |
| **V** `POST /admin/exams/:id/publication` | `{as: "correction"|"version"|null}` → *exam*. 422 `EXAM_INCOMPLETE` with `missing: [{question|null, what}]`; 409 `CHOOSE_PUBLISHING` when only wording changed, there are attempts and `as` is null; `correction` with a changed structure is 422 |
| **V** `DELETE /admin/exams/:id/publication` | closes it. Running attempts go on |
| **V** `DELETE /admin/exams/:id/draft` | back to what is published; 409 without a version |
| **V** `DELETE /admin/exams/:id` | 204; 409 `EXAM_HAS_ATTEMPTS` |
| `GET /admin/exams/:id/attempts` `?state=&page=` | `{data: [*row*], total, page, page_size, counts}`, the newest first, 50 on a page |
| `GET /admin/exams/:id/attempts/file` | the CSV file of research R15, all attempts that are submitted |
| `GET /admin/grading` `?page=` | waiting attempts of all exams, the oldest first, 50 on a page; `{data: [*row*], total, …}` |
| `GET /admin/attempts/:id` | *whole*; 409 `STILL_RUNNING` with `ends_at` while it runs: nobody reads along |
| **V** `PUT /admin/attempts/:id/scores` | `{question, points|null, comment|null}` → *whole* |
| **V** `POST /admin/attempts/:id/release` | `{total}` → *whole*; 422 `NOT_ALL_SCORED`, 409 `TOTAL_CHANGED` |
| **V** `POST /admin/attempts/:id/reopening` | → *whole*; 409 `NOTHING_TO_GRADE`, `ANOTHER_ATTEMPT_OPEN` |
| **V** `DELETE /admin/attempts/:id` | 204; 409 `STILL_RUNNING` |
| `POST /admin/students/search` | `{q, state|null, page}` → `{data: [{id, version, name, email, state, created_at, attempts}], total, …}`; an empty `q` lists the newest. In a body: names and addresses do not go into an address (FR-046) |
| `GET /admin/students/:id` | *student*: that, `name_locked`, `telegram` (whether results go to a chat), `exams: [{series: {id|null, title}, attempts: [*row*]}]` |
| **V** `PATCH /admin/students/:id` | `{name}`, also a locked one → *student* |
| **V** `POST /admin/students/:id/suspension` | `{reason}` of a fixed list, `abuse`, `request`, `other` → *student*. The kept rules of `identity/suspension.go`; needs a session confirmed in the last ten minutes, else 403 `RECENT_AUTHENTICATION_REQUIRED` |
| **V** `DELETE /admin/students/:id/suspension` | no body → *student*; needs a confirmed session too |
| **V** `DELETE /admin/students/:id` | the same as `DELETE /me`; needs a confirmed session |
| `GET /admin/dashboard` | `attention` gains `grading`, `oldest_grading_at`, `guessed: [name]` (admins for whose new password the tries of a code were used up in the last 24 hours, research R2); `week` gains `accounts`, `accounts_before`, `exams_submitted`, `exams_passed`; `activity` gains the kinds of exams, without a name |
| `GET /admin/attention` | gains `grading` |

```text
summary   {id, version, published, draft, questions, essays, points, waiting, attempts}
exam      summary + {series, settings: {duration_min|null, max_attempts|null, pass_pct, shuffle, reveal},
          questions: [*question*], published_questions: number|null, running, any_revealed, changed: "structure"|"wording"|null}
question  as in data-model.md
row       {id, version, student: {id, name}, series: {id|null, title}, number, attempts, state, started_at, submitted_at|null,
          submitted_by|null, auto: {points, of}|null, points|null, total, percent|null, passed|null, graded_by|null, reopened,
          own, notice: state|null}
whole     row + {questions: [{question: *question*, mine|null, points|null, comment|null}], pass_pct, graded_at|null}
```

- The routes of students answer 404 for the id of an admin.
- A row in `GET /admin/grading` has no email. The list of students, the student and the CSV file have it (Q8).
- Scoring, releasing, taking back and deleting an attempt of one's own: 409 `OWN_ATTEMPT`. `own` says it before.
- `series.id` is null when the series is purged. `graded_by` is the name of the admin, and `notice` the state of the message
  about the last release.
- `points` beside a question are those of an essay that an admin gave; `question.points` is the most.
- `any_revealed`: somebody has seen the right answers. The settings use it for the warning about more attempts (R12).
- `GET /admin/attempts/:id` first submits an attempt whose time is over, like every reading.
