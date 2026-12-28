# Delivery of answers: email and Telegram

The worker's loop, the two ways, and what Telegram and Resend get from us. Decisions: [research.md](../research.md) R4–R7.

## The loop

Every 2 seconds, one delivery at a time:

1. Rows in `sending` whose `claimed_until` has passed go back to `waiting`. Such a row counts one failed try; for Telegram,
   a part with `part_begun_at` is unclear (below).
2. Take the oldest `waiting` row whose `next_attempt_at` has passed, `FOR UPDATE SKIP LOCKED`. Emails are left out while the
   day's limit is reached, while emails are paused, or while a code of 001 is due. Set `sending`, a random `claim`, five
   minutes.
3. Read question, answer and settings. `cancelled` when the details are gone or the revision is not the current one.
4. Send. Every write names the claim; when it is not ours any more, stop without a word.
5. `sent` with `sent_at`, or back to `waiting` with a later time, or `failed`.

The loop runs when emails are enabled or a bot is configured. Stopping the worker stops it between two parts, not inside a
call; a call has 20 seconds, a recording 60.

## Which way

| Chosen | Then | Way |
|---|---|---|
| email | — | email |
| telegram | connected, and the server has a bot and the setting is on | telegram |
| telegram | anything else | email |

Decided when the delivery is written, and again when a waiting Telegram delivery finds no bot.

## Reasons and what follows

| `reason` | From | What follows |
|---|---|---|
| `network`, `timeout`, `service` | no connection, no answer, 5xx. From Telegram only a connection that was never opened; the other two are **unclear** (below) | a failed try: 5 minutes, 30 minutes, 3 hours, then `failed` |
| `email_refused` | 4xx of Resend about the message or the address, except the two 409 below | `failed` at once |
| `email_key` | 401, 403 of Resend | a failed try; the check of the server warns |
| `daily_limit` | `daily_quota_exceeded`, `monthly_quota_exceeded` | no failed try. `paused_until` = five minutes after the next midnight UTC, for all emails |
| `slow_down` | 429 of either | no failed try; after `retry_after`, at least a second. After 24 hours it counts as failed |
| `chat_gone` | Telegram 403, or 400 about the chat | this delivery `failed`; a new one by email |
| `voice_refused` | Telegram 400 for the recording | one line with the link instead of the recording, then `sent` |
| `bot_refused` | Telegram 401, 404 | a failed try; after the last one a new delivery by email; the check of the server warns |
| `unclear` | the second unclear part | `failed`: the admin sees «مش متأكدين إن الرد وصل كله», and decides |

A Telegram delivery that fails for another reason than `unclear` is followed by email. `failed` in the inbox means: nothing
more happens by itself.

## Telegram: parts

| Part | Method | Content |
|---|---|---|
| text, one or more | `sendMessage` | first line «الرد على سؤالك {code}», then the answer, then the linked lesson as title and address. Pieces of up to 3,500 characters, cut at an empty line, else at the end of a line or sentence, else at a space |
| recording | `sendVoice` | `answer.ogg` as an upload, `duration`, caption «رد صوتي على سؤالك {code}» |

- The last part has the button «افتح صفحة المتابعة» with the tracking link. The question itself and the name are not in it.
- `link_preview_options: {is_disabled: true}`, no `parse_mode`, at least 1.1 seconds between two parts.
- Before a part: `part_begun_at = now`. After it: `parts_done + 1`, `part_begun_at` empty.
- **Unclear** means that `part_begun_at` is set and nobody knows the end: the worker was killed, no answer came after the
  request was sent, or the answer was a 5xx, which can come after the message was taken. The part is sent once more, after
  30 minutes, so that a short failure at Telegram is over by then, and `repeated` is set. When it is set already: `unclear`.
  A connection that was never opened is not unclear.
- The price: when Telegram answers 5xx for more than half an hour, the delivery ends as `unclear` and an admin decides,
  instead of trying for hours and perhaps repeating the answer each time.

## Email

- Through `email.Sender`: `fake`, `mailpit`, `resend`, with the setting of 001. No other sender is made.
- `Idempotency-Key`: `alshimy-answer/{delivery id}`, the same for every try. When the email looks different at the next try
  (a lesson got another title), Resend answers 409 `invalid_idempotent_request`. That means that it has sent this delivery
  before, so the delivery is `sent`. `concurrent_idempotent_requests` is a failed try like `network`.
- Shell of the emails of 001, with the button; without "expires" and with a preheader of its own (today it says that the
  message is about the security of an account).
- Subject «وصل الرد على سؤالك {code}». Body: «وصل الرد على سؤالك.» (who wrote it is not said, `BR-N1`); the text of the
  answer up to 1,000 characters, or «الرد طويل، هتلاقيه كله في صفحة المتابعة.»; «فيه كمان رد صوتي (3:05).»; the linked
  lesson; the button «افتح الرد»; the link as text; «الرابط ده خاص بيك، احفظه.»
- The text of the answer is escaped; addresses in it stay text.

## What the day's limit counts

```text
accepted codes since midnight UTC   transactional_email_deliveries.accepted_at
+ accepted answers                  answer_deliveries.sent_at with channel = 'email'
```

Answers begin only below `EMAIL_DAILY_LIMIT` − 20. The API shows the same sum on the dashboard.

## The bot

At the start of the worker, then every hour, and after 5 minutes when something was wrong:

1. `getMe` → username. `getWebhookInfo` → is it our address, how many wait, was there an error in the last hour.
2. Another address, none, or an error in the last hour (Telegram may show an old secret) → `setWebhook` with `url`, `secret_token`, `allowed_updates: ["message"]`, `max_connections: 5`.
3. The row `telegram` of `service_checks`. Without a token the row is deleted, and the form offers email only. A token that
   Telegram refuses has no name in the row, which has the same effect.

| The bot gets | It answers |
|---|---|
| `/start {known token}`, first chat or the same again, question open | «تم الربط ✅ هيوصلك الرد هنا إن شاء الله» |
| the same, question answered | «الرد على سؤالك وصل. تقدر تشوفه هنا:» and the button |
| the same, question closed | «السؤال ده اتقفل. التفاصيل هنا:» and the button |
| the token from another chat, an unknown or deleted one | «الرابط ده مش شغال. افتح صفحة متابعة السؤال ودوس «اربط تليجرام» تاني.» |
| `/start` alone, any text, a picture, a recording | «البوت ده بيوصّل الردود بس. اسأل من هنا:» and the address of the form |
| anything from a group or a channel, an edited message, another kind of update | nothing |

The answer goes in the reply to Telegram's call. A chat that is connected while a delivery by email waits does not change
that delivery.

## Settings of the programs

| Name | api | worker | |
|---|---|---|---|
| `QUESTION_KEY` | yes | yes | 32 random bytes as 64 hex characters, made by `make-secrets.sh` |
| `TELEGRAM_BOT_TOKEN` | — | optional | typed by Ahmed |
| `TELEGRAM_WEBHOOK_SECRET` | yes | yes | made by `make-secrets.sh`; harmless without a bot |
| `TELEGRAM_API_BASE_URL` | — | yes | `https://api.telegram.org`; another one only in development, as for YouTube |
| `EMAIL_DAILY_LIMIT` | yes | yes | 100; 0 = none |

`Expose()` of the token is allowed in `internal/telegram/client.go` only (`scripts/expose-guard.sh`).

## Telegram in memory

`cmd/telegram-fixture`, in the test stage of the image like `youtube-fixture`; refuses `APP_ENV=production`; listens on
127.0.0.1 only. In the development stack it is a service of the profile `telegram` that shares Mailpit's network, as the
worker does, so 127.0.0.1 is the same place for both. `-webhook-base http://api:8080` replaces the beginning of the
registered address, which is `localhost:3000` there. It answers `getMe`, `getWebhookInfo`, `setWebhook`, `sendMessage`,
`sendVoice` as the pages describe, checks the limits (4,096 and 1,024 characters, OGG that begins with `OggS`, the token),
and takes orders at `POST /do`:

| Order | |
|---|---|
| `press_start` {chat, payload} | calls the registered webhook with the secret and stores the reply |
| `write` {chat, text} | the same with a text |
| `block` {chat} | 403 from now on |
| `refuse_voice` {chat}, `fail` {times, status, stored}, `hang` {times}, `slow_down` {seconds} | for the next calls. `hang` stores the message and never answers; `fail` with `stored` stores it and answers with the status |
| `messages` {chat} | what the chat got, in order |
| `reset` | |
