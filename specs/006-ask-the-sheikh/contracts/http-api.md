# HTTP API: what 006 adds and changes

Base path `/api/v1`. JSON; errors as problem+json. Every new route goes into the frozen list of
[001](../../001-foundation-shell/contracts/http-api.md) and into the sweeps in the same commit. No answer of any route holds
an email address of an asker.

## For anybody, reading

Mounted with `publicRead`: no header and no cookie reaches the reading, nothing is stored on the way.

| Method and path | Answer |
|---|---|
| `GET /public-questions` `?category=slug&page=n` | `{data: [*public question*], total, page, page_size, categories: [{name, slug, count}]}`, 20 on a page, the newest first. `categories` counts published answers only |
| `GET /public-questions/search` `?q=&category=` | `{total, data: [*public question*]}`, at most 30; limited like `/search`, asked by the browser |
| `GET /public-questions/:number` | *public question* with `related`: up to four others as *line*, same علم first, then the most similar title |
| `GET /ask` | `{open, message, intro, daily_limit, telegram, bot_name, categories: [{id, name}]}`; `message` only when closed. `categories` for the form: the علوم that `GET /categories` lists, so one that has only drafts is not named |
| `GET /home` | gains `questions`: up to three as *line*, those put first by an admin at the top |
| `GET /search` | gains `questions: {total, data}`, up to 10 as *line* |
| `GET /sitemap` | gains the addresses of published answers |

```text
line             {number, slug, title, category: {name, slug}|null, parts: ["text", "voice", "lesson"]}
public question  line + {body, answered_at,
                  answer: {text|null, voice: {url, duration_sec}|null, lesson: *lesson*|null}}
lesson           {title, series: {title, slug}|null, number|null, slug|null, at_sec|null}
```

Lists have `answer` too, because the page opens an answer in place. `parts` says which of the three an answer has, so a
line can say «رد بالصوت» without it. `slug` is made from the title when it is read; a page with another one leads to the
right address. The sweep of the public answers compares every field with this list.

## For anybody, asking

| Method and path | |
|---|---|
| `POST /questions` | order: body limit 8 KB and strict JSON, form protection, human check `ask`, limiter, `request_id`, rules. 201 `{code, track, left_today}`; 200 with the same for a repeated `request_id` |
| `POST /questions/similar` | `{text}`, 10–300 characters → `{questions: [{number, slug, title, category}]}`, up to 5. Form protection, 30 a minute for each address, no human check: nothing is stored |
| `GET /question-track` | header `X-Tracking-Token`. *tracked question* or 404 |
| `GET /question-track/voice` | the same header; the MP3, `audio/mpeg`, with its length; 404 without one |
| `POST /plays` | `{item_id}` → 204, also for an unknown lesson. Only from our own pages (`Origin`), without a cookie; 30 a minute for each address |

```text
body of a question  {request_id, email, name|null, category_id|null, body, channel: "email"|"telegram"}

tracked question    {code, status, received_at, question, category|null, channel,
                     telegram: {linked, url|null}|null, close_reason|null,
                     answer: {answered_at, edited_at|null, text|null, voice: {duration_sec}|null,
                              lesson: *lesson*|null, lesson_gone: bool}|null,
                     delivery: {channel, state: "waiting"|"sent"|"failed"}|null}
```

- The two routes of the tracking page are outside `publicRead`, because they need a header. They have a sweep of their
  own: a wrong, a cut, an empty and a deleted token get the same 404, byte for byte. `Cache-Control: private, no-store`,
  `X-Robots-Tag: noindex, nofollow`. 60 a minute for each address, 20 at once.
- `telegram` is null when email was chosen or no bot is there. `url` is `https://t.me/{bot}?start={start}`, only while it is
  not connected and the question has its details.
- `lesson_gone`: a lesson was linked and is not public now.
- `delivery.channel` can be `email` although Telegram was chosen. It is the last sending that was not cancelled.
- `category` is null for a علم that visitors cannot see yet, as everywhere.

| Status | `code` | When |
|---|---|---|
| 422 | `VALIDATION_FAILED` with `#/email`, `#/name`, `#/body`, `#/category_id`, `#/channel` | as in the other forms; `#/channel` when there is no bot |
| 409 | `INTAKE_CLOSED`, with `message` | closed |
| 409 | `QUESTION_LIMIT_EMAIL`, with `limit` | the third of the day |
| 409 | `QUESTION_LIMIT_NETWORK` | too many from one network |
| 409 | `REQUEST_ID_REUSED` | the same id with other content |
| 403, 429, 503 | as 009 | form protection, human check, limiter |

## Telegram

`POST /telegram/webhook`. Header `X-Telegram-Bot-Api-Secret-Token`, compared in constant time; otherwise 401. Without a
configured secret the route answers 404. At most 64 KB. No cookie, no form protection, no limiter: the secret stands before
everything.

200 for everything else, also for an update that means nothing to us. The body is empty or one `sendMessage`
([delivery.md](delivery.md)). When the database does not answer: 503, and Telegram sends it again.

## Admin

Under `/admin`, capability `CONTENT_MANAGEMENT`, with the kept rules of 002: origin, CSRF, strict JSON up to 64 KB, audit,
no storing. A student gets 403, a signed-out caller 401. **V** marks routes that need the loaded version in `If-Match`,
through the kept `withVersion`; another one is 409 `EDIT_CONFLICT`.

| Method and path | |
|---|---|
| `GET /admin/questions` `?tab=&category=&page=` | `tab`: `new`, `drafts`, `answered`, `closed`, `to_publish`, `published`. `{data: [*row*], total, page, page_size, counts: {…each tab}}`, 30 on a page. New and drafts: the oldest first; the others: the newest first, and in `answered` before them what did not arrive and can be sent again |
| `POST /admin/questions/search` | `{q, category|null, page}` → the same, over all tabs. `q` finds the code or words of question, title and answer; never the email. In a body, because words of a private question do not go into an address (FR-039) |
| `GET /admin/questions/:id` | *question* |
| **V** `PUT /admin/questions/:id/draft` | `{text, voice_id|null, item_id|null, item_at_sec|null, visibility}` → *question*. Everything empty: the draft is thrown away. **Only for `received` and `in_progress`**: for an answered, published or closed question 409 `UNSUPPORTED_STATE_TRANSITION`, also with the right version, and nothing changes |
| **V** `POST /admin/questions/:id/answer` | the same body → sends. 422 `ANSWER_EMPTY`; 409 `UNSUPPORTED_STATE_TRANSITION` when it was answered or closed meanwhile |
| **V** `PATCH /admin/questions/:id/answer` | the same body and `resend` → changes a sent one, and is the only way to do so. 422 `ANSWER_EMPTY`, `PRIVATE_STAYS_PRIVATE`; 409 `UNSUPPORTED_STATE_TRANSITION` when the question is not `answered` |
| **V** `POST /admin/questions/:id/deliveries` | sends the current answer again, by the way that is right now. 409 while one is running or when the details are gone |
| **V** `PUT /admin/questions/:id/category` | `{category_id|null}` |
| `POST /admin/questions/close` | `{questions: [{id, version}], reason}`, 1–50 → 204, all or none |
| **V** `POST /admin/questions/:id/reopen` | |
| **V** `DELETE /admin/questions/:id` | 204 |
| **V** `PUT /admin/questions/:id/publication` | `{title, body, category_id|null, reviewed: true, despite: [*finding*]}` → publishes, or changes the wording of a published one. 422 `ANSWER_IS_PRIVATE`, `NOT_REVIEWED`; 422 `PERSONAL_DETAILS_FOUND` with `findings` that are not in `despite` |
| **V** `DELETE /admin/questions/:id/publication` | takes it back |
| **V** `PUT /admin/questions/:id/featured` | `{featured}` |
| `GET /admin/questions/:id/voice` | the MP3 of the draft or the answer |
| `PUT /admin/question-intake` | `{open, message}` → the same: the switch of the inbox. Same audit action as the settings, and one version more of them. It asks for no version itself, because closing must not wait for a page |
| `GET /admin/dashboard` | below. In `auth.AskedByItself` |
| `GET /admin/attention` | `{questions, to_publish, failed_deliveries, lessons}`. In `auth.AskedByItself`. `questions` are those that nobody began, `failed_deliveries` answers whose last sending failed, while the address is there to send them again |
| `GET`, `PUT /admin/site-settings` | gain the five fields of [data-model.md](../data-model.md), and `telegram_bot: {works}|null`, which is only read: null while there is no bot |
| `POST /admin/uploads` | `kind` also `VOICE`: up to 30 MB, `audio/mpeg`, `audio/mp4`, `audio/ogg`, `audio/webm`. `item_id` with it is 422 |
| `GET /admin/uploads/:id` | for `VOICE`: `ready` with `duration_sec`, or `failed` with `VOICE_FORMAT`, `VOICE_TOO_LONG`, `VOICE_SILENT` |

```text
row        {id, version, code, excerpt, category|null, received_at, status, channel, telegram_linked,
            drafting: {name, since, self}|null, voice, visibility|null, published, delivery|null, close_reason|null}
question   row + {version, question, name|null, personal_deleted,
            answer: {text, voice: {id, duration_sec}|null, lesson: *lesson* + {item_id, public}|null, visibility,
                     sent_at|null, sent_by|null, edited_at|null}|null,
            publication: {number|null, title, body, published_at|null, published_by|null, featured}|null,
            deliveries: [{channel, status, reason|null, created_at, sent_at|null, next_attempt_at|null}]}
finding    {where: "title"|"body"|"answer", kind: "name"|"email"|"phone"|"link", text}
```

- `drafting.self`: the one who asks began it. The panel then writes no «{name} بدأ يرد» about them.
- `counts` follow `category`, so each number is what its tab shows. The state of a question is checked before its version: who
  answers a question that somebody closed meanwhile learns that, and not only that it changed.
- **The email is in no answer**, also not masked (Q6). `name` is the only detail an admin gets, and only in *question*, not
  in the list.
- Lessons for linking are found with the public `GET /search`: it knows published lessons only, which is the rule (FR-012).
  The routes check the rule again.
- `findings` looks for the asker's name, addresses, numbers and links, in title, text and written answer. **Name**: its
  words of three letters and more, normalised, also with one or two of و ف ب ل ك in front («لأحمد», «ولأحمد»). **Number**:
  eight digits and more, in both kinds of digits, also with spaces, dashes, dots or brackets between them («0100 123 4567»).
  It finds too much rather than too little: for an asker called «علي» also every «على», because many people write the name
  like that. Each word is named once. `despite` repeats what the admin saw, so a finding that is new cannot slip through.

```text
dashboard  {admin, live: as GET /live, hero: {title}|null,
            attention: {questions, oldest_question_at|null, to_publish, failed_deliveries, lessons,
                        lessons_why: {marked, lectures, missing, films}},
            week: {plays, plays_before|null, questions_answered, questions_received},
            activity: [{at, kind, by|null, text|null, link|null}],                 at most 10
            services: {youtube, email, telegram, storage, video, backup}}
service    {state: "ok"|"warn"|"bad"|"off", …its numbers}
```

- `admin` is the name of who asks, for the greeting.
- `lessons` counts lessons with a `review_reason`, series with `missing_held_at`, and films of ours that failed (005);
  `lessons_why` says how many of each, and `lectures` are the marked ones without a series, which stand in another list.
  `oldest_question_at` is of all questions without an answer, also of those that somebody began (Q1).
- `hero` is what the front page opens with while nothing is live: the announcement of today, or else the series.
- `plays_before` is null until plays were counted for fourteen days.
- `text` in `activity` is a title of a lesson or a series, never of a question. `by` is null for what the site did itself.
  The kinds stand in `internal/dashboard/activity.go`; a test names every kind of the audit log that has no sentence.
- Numbers: YouTube `{used, limit, checked_at, problem}`, email `{sent, limit, waiting, full}`, storage `{bytes, dollars,
  checked_at}`, video `{failed, link, preparing, waiting}`, backup `{at}`, Telegram `{waiting, since, checked_at}`. `problem` is a
  word of 004. `full` says that answers wait for the next day, `since` when the bot fell silent, and `link` the page of the lesson
  whose film failed first.
- `off`: not set up. `bad`: a fault; `warn`: 80% of a limit, or a sign that is older than twice its pause.
