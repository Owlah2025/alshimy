# Research: Ask the Sheikh

Decisions behind [plan.md](plan.md). The code was read at `1b87782` (005's plan on top of `ea0ae06`; none of 005's code
exists yet). Facts about Telegram, Resend and Apple were read on their official pages on 2026-12-25 (R12). **Tried** means
run on 2026-12-25 as described. **Estimate** means a conclusion that nobody has tried.

## R1. Where personal details may be

**Decision**: email, name and chat are in one row, `questions`, and are read by two programs only: the submission that
writes them and the delivery that needs them.

| Place | What it may hold |
|---|---|
| `questions` | email, name, chat; emptied after 180 days (R10) |
| `answers`, `answer_deliveries` | no detail of the asker; the delivery names the question |
| `question_counters` | a keyed hash of the address and of the network, for two days |
| outbox, its protected part, `transactional_email_*`, `audit_events` | nothing of a question. These tables can only grow: `0001_baseline` refuses changes and deletions. An address in them, also an encrypted one, would stay for ever and break `BR-D1` |
| the queue (Redis) | the id of a recording |
| logs of our programs | the route's pattern, as today; for deliveries the id, way, state and a word for the reason |
| PostgreSQL's own log | **tried**: when a row breaks a rule, the default writes `Failing row contains (…)` with the whole row, address and question. With `log_error_verbosity=terse` that line is gone, so the server's PostgreSQL gets the setting (T007) |
| public views | what [data-model.md](data-model.md) lists, nothing else |

So 006 does not send answers through the outbox and the email ledger of 001, although "reuse what is here" is the rule. It
reuses the sender, the shell of the emails, the fake and the Mailpit adapter, and gets a small ledger of its own that can be
emptied (R5).

**Not chosen**: making the old ledger deletable. Its being append-only guards the sign-in codes, and 009 relies on it.

## R2. Two questions a day, exactly

**Decision**: a table with one number for each day, kind and hash. The submission raises both numbers in the transaction
that stores the question:

```sql
INSERT INTO question_counters AS c (day, kind, key, used) VALUES ($day, 'email', $key, 1)
ON CONFLICT (day, kind, key) DO UPDATE SET used = c.used + 1 WHERE c.used < $limit
RETURNING used
```

No row back means that the limit is reached, and the transaction ends without a trace. First the email, then the network,
always in this order, so two submissions cannot wait for each other.

- **Tried** with PostgreSQL 16 and 20 submissions at once: 2 stored, 18 refused, the number in the table is 2.
- The limiter in Redis is not enough: it is allowed to forget (its state is lost with Redis), and its windows do not begin
  at midnight in Cairo. It stays in front, for bursts.
- The key is `HMAC-SHA256(QUESTION_KEY, "count:email:" + normalised address)`. The plain address is not needed for counting.
- Normalised: trimmed, lower case, without `+…` before the `@`, without dots at `gmail.com`, `googlemail.com` counted as
  `gmail.com`. The address for sending stays as typed. An address with letters that are not ASCII is refused, as in 001
  (`BR-A7`).
- The network is IPv4 as it is and IPv6 by its first 64 bits, as `ratelimit` does it today.

**What it reveals**: whoever passes the human check with somebody's address learns from the refusal that two questions came
from it today. Every limit by email does that. The refusal comes after the check and the limit for the network.

**One press, one question** (FR-004): the page makes a random `request_id` for each filled form and keeps it until an answer
comes. The same id with the same content answers with the stored question, also when the intake was closed meanwhile or the
limit is reached: the id is looked up before the rules. Two presses at the same moment: the second one meets the unique id,
its transaction with its count is undone, and it gets the stored question. With other content it is 409, and the page makes
a new id.

## R3. Spam

In this order, as 009 decided for such routes: body limit and strict JSON, form protection (anonymous cookie and CSRF),
human check with its own action `ask`, limiter, then the rules: open, valid, counters.

- **Limit for a network**: 20 a day instead of the proposed 5 (Q5). Subscribers of a mobile network share addresses, so 5
  would refuse strangers.
- Links are plain text everywhere, also for admins; nothing from a question is ever HTML.
- No email is sent because somebody typed an address, so the form cannot be used to send emails to strangers.
- What still gets through is closed in one go (FR-016), or the intake is closed.
- **Not chosen**: a list of forbidden words (Arabic questions about sins would be refused), and an automatic closing after a
  number of questions (it would hand the switch to the spammer).

## R4. The private link

**Decision**: the link is computed, not stored.

```text
token  = base64url( HMAC-SHA256(QUESTION_KEY, "track:"    + question id) )             43 characters
start  = base64url( HMAC-SHA256(QUESTION_KEY, "telegram:" + question id) )[0:32]       32 characters
```

The row holds `SHA-256(token)` and `SHA-256(start)`, to find the question. The API and the worker have the key and can write
the link into an email; the database and its backups cannot.

- 256 and 192 bits: guessing is hopeless, whatever the limiter does. The limiter protects the database.
- `QUESTION_KEY` is new, 32 random bytes, made by `make-secrets.sh` like the others, for `api` and `worker`. Another key is
  not used for it: each has one job.
- `start` cannot be turned into `token`, so what Telegram sees does not open the page.
- **When the key changes** (lost, or given out by mistake), old links go on working, because only the hash is compared. The
  delivery compares its computed link with the stored hash; when they differ, it stores the new hash and sends the new link,
  and the old link of this one question ends. After a leak this is what is wanted. A question of before the change that is
  not connected to the bot gets no bot link any more, because the computed one would not be recognised; its answer goes by
  email.

**Where the link could get out, and what is done**

| Way | Answer |
|---|---|
| our logs | the API's hold the route's pattern. **Caddy** keeps no log of requests (009), but it warns when a response is cut, and that line holds the address and every header of the request (tried): a visitor who leaves while a recording loads would put their link there. So its log drops the headers and shortens the address (below). The rehearsal cuts a recording and a page in the middle and then looks for a known token |
| addresses of the API | the token goes in the header `X-Tracking-Token`, never in an address |
| other sites | `Referrer-Policy: no-referrer` on `/ask/track/*`, and no script of others on the page. Both hold only for a page that was really loaded: after a change of page inside the browser the old headers and Cloudflare's script would still be there. So the form leads there with a full load |
| search engines | `noindex, nofollow` as header and in the page, not in the site map, no link to it anywhere |
| previews in chat programs | the page the server sends is empty of content: title «متابعة السؤال», no word of the question. The browser asks for the rest |
| Cloudflare | sees every address of the site, as it does today. Its cache does not keep pages (009) |
| the browser's history on a shared computer | cannot be prevented by us; the page says «الرابط ده خاص بيك» |

**Caddy's log**, in `log default` of `deploy/caddy/Caddyfile`:

```text
format filter {
	wrap json
	fields {
		request>headers delete
		request>uri regexp (/ask/|\?).* $1-
	}
}
```

**Tried** with the image of `deploy/compose.yaml`, by leaving in the middle of a response: without it the token stood in the
log twice, as a header and as an address; with it not once, also for `/ask/track%2F…` and `//ask//track/…`. The part behind
`?` goes too, because the words of a search stand there. What is left, `/api/v1/question-track/voice` or
`/lessons/5`, is enough to find a fault. The same line held the secret of Telegram's webhook, which is a header.

The page asks from the browser and not on the server for a second reason: the limiter counts by the visitor's address, and
the web server has one address for all (003, research R7).

**Short code**: `Q-` and five of `23456789ABCDEFGHJKMNPQRSTVWXYZ`, 24 million, random, tried again when taken. It is for
people who write to us. Nothing public takes it.

## R5. Delivery

**Decision**: table `answer_deliveries`, written in the transaction that sends the answer; a loop in the worker claims one
after the other. The rules in detail are in [contracts/delivery.md](contracts/delivery.md).

- **Why not the outbox and the email ledger of 001**: R1, and besides: they give up after about 42 minutes,
  `daily_quota_exceeded` counts as a failed try there, nothing puts codes first, and their checks know no other kinds.
- **Claim**: `FOR UPDATE SKIP LOCKED`, a random token, a lease of 5 minutes by the database's clock. Every write afterwards
  names the token; a worker that comes back too late changes nothing.
- **Retries**: 5 minutes, 30 minutes, 3 hours: four tries in all (`BR-N6`), then `failed`. A refusal that cannot change
  (address refused, 422) fails at once.
- **Waiting is not failing**: the day's limit and Telegram's "too many requests" only move `next_attempt_at`.

**Not twice**

| | Email | Telegram |
|---|---|---|
| the service recognises a repeat | yes: `Idempotency-Key`, for 24 hours | no, nothing like it exists |
| what is done | the key is the delivery's id, the same for every try; tries end within 4 hours | each part is one call. "Begun" is stored before it and "done" after it |
| the worker dies in between | the next try is recognised, no second email | the part that was begun may have arrived: it is sent once more, and never a third time |
| the limit of the promise | a stop of more than 24 hours between two tries | one repeated message |

Resend remembers a key when it has **sent** the email, and answers 409 `invalid_idempotent_request` when the known key comes
with another body. The title of a linked lesson can change between two tries. A new key for the new text would send a second
email; so the key stays, and this 409 counts as "sent". The adapter of 001 already gives the names of Resend's errors to its
caller (`SendFailure.Code`), so it does not change.

**Parts on Telegram**: the text in pieces of at most 3,500 characters, cut at a paragraph or a sentence (a message may have
4,096), the first with the code, the last with the button; then the recording with a caption. A refusal of the recording
alone (some people forbid voice messages) is followed by one line with the link.

**Telegram refuses for good** (blocked, chat gone: 400 and 403): the delivery ends and a new one by email begins, with its
own tries.

**An answer is changed**: a delivery that is not finished is stopped, and because the asker has nothing or a part, the new
version is delivered whether the box is ticked or not.

## R6. The day's limit of emails

- Resend's free plan: 100 a day, 3,000 a month. The day begins at **midnight UTC**, not 24 hours after the first email. All
  three limits answer 429 and differ by `name`: `rate_limit_exceeded`, `daily_quota_exceeded`, `monthly_quota_exceeded`.
- `EMAIL_DAILY_LIMIT`, 100, 0 for "none" (laptops, or a paid plan). Counted: accepted codes and accepted answers since
  midnight UTC, from both ledgers.
- Answers stop at the limit less 20. The 20 are for codes; before 007 a day needs almost none, afterwards the number can be
  raised.
- An answer is not begun while a code is due.
- When the service itself says that the day is over, the time until which emails wait is stored once, so that not every
  waiting answer asks again.
- Order: the oldest first, so nobody waits for ever while new ones pass.

## R7. The bot

- **Webhook**, as decided in ARCHITECTURE §5.2, at `POST /api/v1/telegram/webhook` instead of `/api/telegram/webhook`: every
  route has the same beginning, and 001's list and the sweeps can hold it.
- The API checks the secret in `X-Telegram-Bot-Api-Secret-Token` in constant time, reads at most 64 KB, and answers 200 to
  everything it understood, also when it did nothing: another answer makes Telegram repeat it.
- **The API has no token of the bot.** Telegram takes a reply as the answer to its own call ("Making requests when getting
  updates"), so the confirmation needs no request. If it is lost, the tracking page shows the connection. Only the worker
  has the token.
- The worker registers the webhook when it starts and looks every hour whether it is still right (`getWebhookInfo`), with
  `allowed_updates: ["message"]`. Nobody types a token into a shell. `getMe` gives the username for the deep link: the link
  that an admin typed into the settings could lead to somebody else's bot.
- **The token is part of every address** at Telegram, and Go repeats the address in its errors. The client drops the
  underlying error and returns a fixed word, like `humancheck` does; a test looks for the token in all errors.
- Only private chats. `/start` with a known token connects the question to the first chat; the same chat again gets the same
  answer; another chat gets the sentence for unknown links.
- Nothing of what people write is stored or logged, and the bot reads it only to see whether it begins with `/start`.
- Formatting is off (no `parse_mode`), so nothing in an answer can break the message; previews of links are off.

**Not chosen**: `getUpdates` instead of a webhook. It needs no public address, but a second loop that must never run twice.
The fake calls the webhook, so a laptop needs neither.

## R8. Recording

**In the browser**: `MediaRecorder`, as in ARCHITECTURE §3.

- Kind: on Apple's engine `audio/mp4`, elsewhere `audio/webm;codecs=opus`, else what the browser offers. 64 kbps, one
  channel asked for, a piece every second, so that an interruption costs one second.
- **iPhone**: recording works since iOS 14.5 and needs HTTPS and a permission. Apple does not document what happens when the
  phone is locked or a call comes. So the program does not rely on an event of one kind: the track's `ended` and `mute`, the
  recorder's `stop`, the page becoming hidden for more than a second, and no new piece for 3 seconds all end the recording
  and keep it.
- The screen is kept awake where the browser can (`wakeLock`); where it cannot, a line says «سيب الشاشة مفتوحة».
- `navigator.mediaDevices` is missing on a page without HTTPS: a phone on the local network cannot record against a laptop.
  Real phones are tried in part B, or through a tunnel.
- **`Permissions-Policy: microphone=()`**, which the server sends today, refuses every recording. The policy belongs to the
  page that was loaded first, and an admin comes to `/admin` from the sign-in without a new load. So the value for the whole
  site becomes `microphone=(self)`: our pages may ask, frames (YouTube, Facebook, Cloudflare) may not, and the person still
  has to allow it. A value for `/admin` only, as 009 noted, would fail after signing in.
- Files can be chosen too: MP3, M4A (a voice memo; browsers call it `audio/x-m4a`), OGG and OPUS (a WhatsApp recording), WebM.

**On the server**: a new kind of file, `VOICE`, private, up to 30 MB, on the road that MP3 takes since 002: upload in parts,
the bytes decide, evidence, one more step, `READY`.

| Part | Value | Why |
|---|---|---|
| for browsers | MP3, one channel, 64 kbps | plays everywhere; Ogg plays in Safari only from 18.4 |
| for Telegram | OGG with Opus, one channel, 32 kbps | the format of voice messages |
| length | up to 600 seconds, 3 seconds are forgiven | measured from the result: WebM from a browser has no length in it |
| silence | loudest place below −60 dB | a muted microphone gives a file that looks right |

**Tried** with ffmpeg 6.1.2 of the image, one processor, invented tones: recordings like Chrome's (WebM without a length),
like an iPhone's (MP4 in fragments, brand `iso5`), a voice memo (brand `M4A `, which today's check of MP4 brands does not
know) and OGG, 10 minutes each. One run made both files, 4.8 and 3.0 MB, in 5.6 seconds, 600.0 seconds long. A file that was
cut off in the middle gives a shorter one without an error, and one of 11 minutes gives 605 seconds with `-t 605`. So the
size is checked before and the length after, and 11 minutes are refused instead of cut. Silence measures −91 dB.

The recording itself is not changed: no filter, no louder or quieter.

**What is written inside the file does not go out with it.** ffmpeg copies what it finds, title, comment, artist, the names
of streams and of chapters: something of it stood in both results, whether the recording was an M4A, OGG, MP3 or WebM
(tried). A voice memo can carry the place where it was recorded or a name that somebody typed, and the asker and every
visitor would get it. So **each** output gets `-map_metadata -1 -map_chapters -1`: then neither file holds any of them
(tried with the same four). Given for the first output only, it does nothing for the second (tried). The same function
prepares the films of 005, where a phone writes the place of filming; there it is in the contract ("taken off").

**The check of the first bytes** (`format.go`) knows three types by rules of its own and asks a library for the rest. The
library calls a recording from Chrome `video/webm`, one in fragments from an iPhone `video/mp4` and a voice memo
`audio/x-m4a`, so `audio/webm` and `audio/mp4` would be refused (the reviewer's trial). Both get a rule: the WebM header
that is read there already, and the MP4 box with `M4A ` and `M4B ` beside today's brands. That the file holds sound and no
film is decided after that, by the first look.

**No scan for viruses.** `trusted.go` lists the kinds that an admin may upload without one, and says that a new kind there
needs a product decision. A recording is one more: uploaded by an admin, checked by its bytes, decoded only inside 005's
protection, never given out as it came, because both files are made anew. Without the entry the site could take no recording
at all, since no scanner runs. It is Q17, and ARCHITECTURE §9 gets the kind (T003).

005 gives ffmpeg its protection (no keys, no network, limits, a named reader, a list of decoders); the voice uses the same
function with its own two lists, because those of 005 know no Opus. Readers: `mov`, `matroska`, `ogg`, `mp3`, chosen from
the first bytes. Decoders: `aac`, `alac`, `opus`, `libopus`, `mp3float`. As in 005, a first look without the list says what
is in the file, since with the list ffprobe gives up on an MP3 that has a cover picture. **Tried** with Chrome's kind, an
iPhone's, ALAC, OGG, and an MP3 with a cover: both files are made; OGG with Vorbis is refused.

## R9. Private and public recordings

**Decision**: recordings live in the private storage. ARCHITECTURE §6 says "in the public storage under an address nobody
can guess". For lessons that is right, because they become public. A private answer never does.

- The asker and the admin get it through the API: `GET /question-track/voice` with the header, `GET
  /admin/questions/:id/voice` with the session. The page fetches it whole and plays it from memory; ten minutes are 4.8 MB,
  the usual minute half a megabyte.
- **Publishing** copies the MP3 to `answers/{32 random characters}/answer.mp3` in the public storage; there it plays like
  any sound.
- **Taking back** deletes the copy and clears Cloudflare. The address of the private file was never known to anybody, so
  nothing has to be made anew.
- The key of the copy is stored before the copy is made, in a table of its own. A copy that no published question names is
  cleaned up every minute until storage and Cloudflare confirm. So a crash in between leaves nothing behind, and deleting
  the question does not lose the key of a file that everybody can still hear.

Costs: two routes that carry sound through the server. 1,000 private answers of 3 minutes are 1.4 GB.

## R10. How long

- 180 days after `finished_at` (answered or closed), hourly: email, name, chat, the hash of the bot's link. The hash of the
  tracking link stays, so the link goes on working.
- A question that is opened again begins anew; one that is never finished keeps its details, and the dashboard says how old
  it is.
- An unfinished delivery ends when the details go.
- **Deleting a question** removes the rows; the recording is retired with a date in the past, so the next hourly run deletes
  the files; the audit log keeps the code.
- **Backups**: a daily copy lives 14 days, a weekly one 8 weeks (009). A restore brings back details that were due. The
  purge runs hourly, so it deletes them again within the hour; questions deleted by hand come back, and answers that were on
  their way at the moment of the backup go out again. The runbook gets a line for both.
- **At others**: Resend keeps sent emails 30 days; the chat with the bot belongs to the asker. Both are said in «الخصوصية».

## R11. Published answers and the search

- One view, `public_questions`, like `public_items`. `publicsite` reads the view only; the guard of 003 learns the two table
  names.
- Search: every word must be there, over title, text and answer, as in 003. **Tried** with 5,000 rows of about 2.5 KB: 9 ms
  without an index. An index on the title is made for the similar questions; more when there are more.
- Similar while typing: `word_similarity` of the title inside the typed text, at least 0.3, best five. **Tried**: «هل ينفع
  أمسح على الشراب والجورب في الوضوء» finds «هل يجوز المسح على الجورب» with 0.44; 25 to 70 ms over 5,000. The page asks after
  600 ms without a key, from 10 characters on, with the first 300.
- The typed text goes in a body, `POST /questions/similar`: an address would carry an unsent, private question through other
  people's machines.
- Address: `/qa/{number}-{words of the title}`. The number is given at the first publishing and stays. It is not the code of
  the question, and nothing public names the code.
- **No `QAPage` markup**: Google asks for it on pages where visitors can answer. The page gets the path (`BreadcrumbList`)
  that 003 has.

## R12. Facts from outside, 2026-12-25

| Fact | Source |
|---|---|
| Voice messages: OGG with Opus, MP3 or M4A, up to 50 MB when uploaded; caption up to 1,024 characters; message up to 4,096 | core.telegram.org/bots/api |
| Webhook: secret of 1–256 of `A-Za-z0-9_-`, ports 443, 80, 88, 8443, IPv4; other answers than 2xx are repeated "a reasonable amount"; updates are kept up to 24 hours; a reply can be the answer to the call | the same |
| Start link: up to 64 of `A-Za-z0-9_-` | core.telegram.org/bots/features |
| About 1 message a second to one chat, 30 a second in all; 429 carries `retry_after`; free | core.telegram.org/bots/faq |
| No way to recognise a repeated call; 403 for a blocked bot is not described | nothing found on these pages: handled with care, tried in T073 |
| Resend: 100 a day, 3,000 a month, day from midnight UTC, received emails count too; three names of 429; 10 calls a second; a key is remembered for 24 hours once its email was sent, 409 with another body; contents kept 30 days on the free plan | resend.com/docs, resend.com/pricing |
| Tracking of opened emails and links at Resend is a setting of the domain; its default is not written there | resend.com/docs: Ahmed looks (T071) |
| `QAPage` is for pages where visitors can answer; "a blog post that answers a question" is named as a wrong use | developers.google.com/search/docs/appearance/structured-data/qapage |
| `MediaRecorder` on iOS from 14.5, writes MP4 with AAC; WebM from 18.4; the page needs HTTPS | webkit.org/blog, developer.apple.com, MDN |
| What a locked iPhone does to a recording | not documented: T073 |

## R13. The dashboard

- One route, one read of the database, no history of its own. `GET /admin/attention` is the small part, for the number
  beside «الأسئلة». Both ask again by themselves, so they go into `auth.AskedByItself`.
- What the API cannot see from its container (bot, storage, last backup, a pause of the emails) is written by whoever knows
  it into `service_checks`, one row each: the worker for the first three and `backup.sh` for the last.
- **Storage**: the worker adds up the sizes in both storages once a day. 1,000 hours of film are about 1.2 million files,
  1,200 calls, less than a cent. The price is a constant with its date.
- **Plays** (`BR-D3`): `POST /plays` with the lesson's id when a play begins, once for each lesson and page load. No cookie,
  no address stored, a limiter against a stuck page. It is a rough number and is called that.
- **What happened last**: the newest rows of `audit_events`, each kind with its sentence; a kind without a sentence is left
  out, and a test names every kind that has none.

## R14. What was looked at and left

- **Emails that come back** (bounces) need another webhook, and a place where addresses are marked as dead. The link covers it.
- **A copy of the recording on the admin's phone** until it is uploaded: a page that reloads loses it. Leaving asks first,
  the upload begins at once.
- **A second channel for the same answer**, "email as well": `BR-N6` says the chosen channel.
- **A consent box on the form** instead of a sentence: one more thing to press for everybody, and `BR-N3` gives the choice
  to the admin (Q3).
