# Configuration in production

Four files in `/srv/alshimy/env/`, `0600`, owned by root. The repository has `deploy/env/*.example` with the same names and
no secret values. A test starts the configuration with the examples filled in by the rehearsal and fails on an unknown or missing
name, so this list and the code cannot drift apart.

## `app.env`: not secret

| Name | Production value | Note |
|---|---|---|
| `APP_ENV` | `production` | |
| `PUBLIC_ORIGIN`, `CORS_ALLOWED_ORIGINS` | `https://alshimy.com` | exact, no slash at the end |
| `TRUSTED_PROXIES` | the fixed addresses of `caddy` and `web` in the inner network | two single addresses, no range |
| `LOG_LEVEL` | `info` | |
| `SITE_NAME`, `SITE_SHEIKH_NAME`, `SITE_SHEIKH_SHORT_NAME`, `SITE_MOSQUE_LINE` | as in `backend/.env.example` | used in emails |
| `REDIS_ADDR` | `redis:6379` | |
| `REDIS_TLS_ENABLED`, `REDIS_TLS_SERVER_NAME`, `REDIS_TLS_CA_CERT_FILE` | `true`, `redis`, the mounted authority | research R5 |
| `S3_ENDPOINT`, `S3_PRESIGN_ENDPOINT` | `https://<account>.r2.cloudflarestorage.com` | the account id is not a secret, and is not in the repository either |
| `S3_REGION`, `S3_USE_PATH_STYLE` | `auto`, `true` | |
| `S3_BUCKET`, `S3_PUBLIC_BUCKET` | `alshimy-private`, `alshimy-media` | names from `OPERATIONS_COSTS.md` §5 |
| `PUBLIC_MEDIA_BASE_URL` | `https://media.alshimy.com` | |
| `MEDIA_OPERATING_MODE`, `MEDIA_SCANNER_MODE` | `TRUSTED_UPLOAD`, `UNAVAILABLE` | only admins upload (002) |
| `EMAIL_PROVIDER` | `resend` | `EMAIL_ENABLED` is not here: see "Different for each service" |
| `EMAIL_FROM_ADDRESS`, `EMAIL_REPLY_TO` | `no-reply@alshimy.com`, `info@alshimy.com` | |
| `STUDENT_REGISTRATION_ENABLED` | `true` | Q5 |
| `PASSWORD_SCREEN_MODE` | `adapter` | |
| `COMPROMISED_PASSWORD_ADAPTER_APPROVED` | `true`: Ahmed said yes to Q11 on 2026-12-23 | the example file says `false`; T069 sets it on the server |
| `AUTH_FAKE_MODE` | `false` | |
| `HUMAN_CHECK_MODE` | `turnstile` | new |
| `HUMAN_CHECK_SITE_KEY` | Turnstile's site key | new, public |
| `EDGE_PURGE_MODE` | `cloudflare` | new |
| `CLOUDFLARE_ZONE_ID` | the zone | new |
| `SITE_LISTED` | `no`, until Ahmed opens the site (Q8) | new, read by Caddy |
| `HSTS_MAX_AGE` | `86400`, after a week `31536000` | new, read by Caddy |
| `EMAIL_DAILY_LIMIT` (006) | `100` | emails a day at Resend; answers stop 20 before it; `0` = no limit |

The times and sizes of `backend/.env.example` (sessions, codes, uploads) are the same in production.

## Different for each service

Written in `deploy/compose.yaml` under `environment`, which wins over the env files.

| Service | `SERVICE_ROLE` | `EMAIL_ENABLED` | Reads of `providers.env` |
|---|---|---|---|
| `api`, and `alshimy-migrate` and `alshimy-bootstrap-admin`, which run in it | `api` | `false` | the R2 keys, `YOUTUBE_API_KEY`, `HUMAN_CHECK_SECRET_KEY` |
| `worker`, and `alshimy-email-preflight` | `worker` | `true` | the R2 keys, `YOUTUBE_API_KEY`, `EMAIL_API_KEY`, `CLOUDFLARE_PURGE_TOKEN`, `TELEGRAM_BOT_TOKEN` (006) |

The API never sends an email: it puts it in the outbox, and the worker sends it. The configuration refuses enabled email
without the key, in every role, and allows disabled email for the production API (`emailSettings` in
`internal/config/config.go`). So the API is told that it does not send, and does not get the key. The check stays as it is.

**Each service gets only its own names.** `providers.env` holds all of them, so Compose does not hand the file over; it passes
each service the names of the last column, written as `NAME: ${NAME:?}` and filled from the file by `--env-file`; a missing one
stops Compose with its name. Values are typed in single quotes, or Compose reads a `$` in them as the start of a name.

**The test** (T031): for each of the five programs, `docker compose config` says which variables it would get; the program is
started with exactly these and with `APP_ENV=production`, made-up values in the right form, and `-check-config`. The two
programs without that flag get their own dry way: `alshimy-email-preflight -offline`, and for `alshimy-bootstrap-admin` the
configuration loader in a Go test. The rehearsal cannot show this, because it runs as staging and sends no real email.

Tried on 2026-12-22 with the code of `003-public-site`, the values of this page and made-up secrets: the API with
`EMAIL_ENABLED=true` and no key is refused ("EMAIL_API_KEY is required for Resend delivery"); with `false` it loads and still
knows the reply address; the worker with the key loads. The new settings of T007 were not part of the try.

## `generated.env`: made on the server by `make-secrets.sh`

`POSTGRES_PASSWORD`, `DATABASE_URL`, `REDIS_PASSWORD`, `SESSION_CSRF_KEY`, `ANONYMOUS_COOKIE_SIGNING_KEY`,
`ANONYMOUS_CSRF_KEY`, `IDENTITY_OTP_PEPPER`, `ADMISSION_LIMITER_HMAC_KEY`, `OUTBOX_PROTECTED_PAYLOAD_KEY`,
`OUTBOX_PROTECTED_PAYLOAD_KEY_VERSION` (`v1`), and from 006 `QUESTION_KEY` (the private links and the counts of a day) and
`TELEGRAM_WEBHOOK_SECRET` (what Telegram shows with every call; harmless without a bot).

32 random bytes each. The script adds what is missing, changes nothing that is there, and prints names only.

## `providers.env`: typed by Ahmed on the server

| Name | From | May do | Given to |
|---|---|---|---|
| `S3_ACCESS_KEY`, `S3_SECRET_KEY` | R2 token "alshimy-app" | read and write objects in `alshimy-media` and `alshimy-private` | api, worker |
| `EMAIL_API_KEY` | Resend | send, for `alshimy.com` | worker |
| `HUMAN_CHECK_SECRET_KEY` | Turnstile | check tokens of this widget | api |
| `CLOUDFLARE_PURGE_TOKEN` | Cloudflare token | Cache Purge in the zone `alshimy.com` | worker |
| `YOUTUBE_API_KEY` (004) | Google | read public data with YouTube Data API v3, from the server's address only | api, worker |
| `TELEGRAM_BOT_TOKEN` (006) | @BotFather | speak as the bot | worker |

`YOUTUBE_API_KEY` and `TELEGRAM_BOT_TOKEN` are the only ones that may be empty or missing: the site runs without YouTube, and without
a bot every answer goes by email. `deploy/compose.yaml` says so with `${YOUTUBE_API_KEY:-}` and `${TELEGRAM_BOT_TOKEN:-}`, and
`release.sh` asks for a value of every other name.

## `backup.env`: typed by Ahmed, given to no container

`BACKUP_S3_ENDPOINT`, `BACKUP_BUCKET` (`alshimy-backups`), `BACKUP_ACCESS_KEY`, `BACKUP_SECRET_KEY` (R2 token
"alshimy-backup", that bucket only), `BACKUP_AGE_RECIPIENT` (public half), `PING_BACKUP_URL`, `PING_RESTORE_URL`,
`PING_HOST_URL`. The private half of the backup key is the file `backup.key` beside it.

## GitHub, environment `production`

| Kind | Name |
|---|---|
| Secret | `DEPLOY_SSH_KEY`, `DEPLOY_KNOWN_HOSTS` |
| Variable | `DEPLOY_HOST`, `DEPLOY_USER` |
| Protection | required reviewer: Ahmed; branches: `main` only; set before the first secret |

Of the repository itself: the variable `DEPLOY_READY`, `yes` once all of the above is in place. Until then the workflow stops
before the server (contracts/operations.md).

Nothing else about production is at GitHub. Pushing images uses the workflow's own short-lived token.

## Rules in the code (new)

| Rule | Development | Staging (rehearsal) | Production |
|---|---|---|---|
| `HUMAN_CHECK_MODE=fixture` | allowed, the default | refused | refused |
| Cloudflare's published test keys | allowed | allowed | refused |
| Missing `HUMAN_CHECK_SITE_KEY` or `HUMAN_CHECK_SECRET_KEY` with `turnstile` | refused | refused | refused |
| `EDGE_PURGE_MODE=none` | allowed, the default | refused | refused |
| `EDGE_PURGE_ENDPOINT` set (another address than Cloudflare's) | allowed | allowed | refused |
| Missing zone or token with `cloudflare` | refused | refused | refused |

The API needs the human check settings, the worker the clearing settings; each refuses to start without its own. All
existing rules stay as they are.

## Changing a secret

| Secret | Do | Effect |
|---|---|---|
| A provider key | new key at the provider → edit the file → `release.sh restart` → delete the old key | none |
| `POSTGRES_PASSWORD`, `REDIS_PASSWORD` | the runbook's four lines | seconds |
| `SESSION_CSRF_KEY`, the anonymous keys | edit, restart | everyone signs in again |
| `IDENTITY_OTP_PEPPER` | edit, restart | codes already sent stop working |
| `OUTBOX_PROTECTED_PAYLOAD_KEY` | wait until no email is waiting, edit it **and** its version, restart | emails that were waiting are lost |
| `QUESTION_KEY` (006) | edit, restart | links that people have go on working; the next answer to an old question brings a new link; the counts of the day begin anew |
| `TELEGRAM_WEBHOOK_SECRET` (006) | edit, restart | the worker registers the new one when it starts |
| `TELEGRAM_BOT_TOKEN` (006) | `/revoke` at @BotFather, edit, restart | the old one stops at once; answers go by email until the new one is there |
| Backup key | new pair; keep the old private half for 56 days | old copies stay readable |
