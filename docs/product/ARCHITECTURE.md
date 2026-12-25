# ARCHITECTURE — alshimy.com

> Status: Draft v0.1 · 2026-12-18 · Owner: Ahmed
> Base: **Gradex** (Go/Gin · Next.js · PostgreSQL · Cloudflare R2 · Docker Compose · Caddy · CI).
> Rules referenced as `BR-…` live in `BUSINESS_RULES.md`. Items marked **[CHECK]** depend on what Gradex already has (`PRD.md OQ-2`).

---

## 1. Overview

```
                    ┌──────────────── Cloudflare ────────────────┐
 Browser / Phone ──►│ DNS · proxy · cache · Turnstile            │
                    └───────┬──────────────────────────┬─────────┘
                            │ alshimy.com              │ media.alshimy.com
                            ▼                          ▼
              ┌──────── VPS (Docker Compose) ───┐   R2 bucket  alshimy-media  (PUBLIC)
              │ caddy (TLS, reverse proxy)      │     HLS video · MP3 · PDFs · images
              │  ├─ web    Next.js (SSR)        │
              │  └─ api    Go/Gin  /api/*  ─────┼──► R2 bucket  alshimy-private (PRIVATE)
              │     worker Go (jobs, ffmpeg)    │     uploads · originals · signature ·
              │     postgres                    │     award PDFs · DB backups
              │     gotenberg (HTML→PDF)        │
              └─────────────────────────────────┘
 External APIs: YouTube Data API v3 · Telegram Bot API (webhook → api) · Resend (email)
```

## 2. Gradex reuse map

Status after feature 001 (foundation shell, 2026-12-19): **done** means 001 carried the decision
out; **later** means the spec named in the notes does it.

| Area | Decision | Notes | Status after 001 |
|---|---|---|---|
| Monorepo layout, Go/Gin API, Next.js app, Postgres + migrations | **Take** | Rename the module and brand | done: module `github.com/Owlah2025/alshimy/backend`, one baseline migration `0001_baseline` |
| Auth & sessions | **Take + adapt** | Add the 6-digit email code at signup and reset (`BR-A1`, `BR-A4`) **[CHECK]** whether OTP exists | done: Gradex had the email code; kept with sessions, recovery and the compromised-password check. Policy-set acceptance at sign-up removed |
| RBAC | **Take + simplify** | Two roles only: `admin` (max 4, all equal) and `student` (`BR-A6`) | done: roles `ADMIN` and `STUDENT` only (stored upper-case); the max-4 rule is spec 002 |
| Admin shell / layout | **Take** | RTL, mobile-first answering and approval screens | done: new sidebar per the AdminSidebar artboard, gated by `GET /api/v1/admin/ping` when a page loads; moving between pages is gated by the admin API's answer to the page's own read |
| Signed-URL uploads to R2 | **Take** | Multipart for large videos | done: kept, owner reference is now `owner_kind`/`owner_id`, admin-only uploads |
| HLS transcoding pipeline + player | **Take, remove protection** | Drop signed/tokenized playback; serve from the public bucket (`BR-C6`) | done for protection: the protected delivery layer is deleted; public delivery and the player are spec 003 |
| Audit logging, soft-delete | **Take** | `BR-G5`, `BR-G6` | done: `internal/admin/audit.go` kept |
| Admin analytics | **Take (minimal)** | Counters only in MVP | later: Gradex analytics deleted with its catalogue; counters come with the dashboard spec |
| go-sqlmock test patterns, CI, Docker Compose, Caddy | **Take** | | done: CI rewritten, compose runs the whole stack (`docs/LOCAL_DEVELOPMENT.md`) |
| Payments (MyFatoorah Webhook V2, KNET) | **Drop** | Everything is free | done |
| Enrollment / purchase gating, marketplace, instructors, revenue | **Drop** | | done |
| EN locale / bilingual UI | **Drop** | Keep RTL + Arabic strings (keep the i18n lib with one locale if it's cheap) | done: one Arabic string module, no i18n library; `/en` answers 404 |
| GCC compliance flows (export, consent) | **Drop** | Keep soft-delete | done |
| Quiz / exam module | **Build** (checked 2026-12-18: Gradex has none) | §4 tables | later |
| PDF generation | **Build** (checked 2026-12-18: Gradex has none) | Gotenberg (§7) | later |
| Background job queue | **Take** (checked 2026-12-18) | Gradex `internal/queue`: asynq on Redis, with its `worker` binary and outbox | done: kept |
| **New:** public pages, audio player, search, schedule | **Build** | §3, §8 | done in 003 |
| **New:** YouTube import/sync/live, Q&A + Telegram bot, awards + verify | **Build** | | later |

### 2.1 What 001 kept

- Backend packages: `admin` (audit), `auth`, `config`, `db`, `email`, `health`, `httpapi`,
  `identity`, `logging`, `media`, `outbox`, `problem`, `queue`, `ratelimit`, `requestid`, `storage`.
- Backend commands: `api`, `worker`, `migrate`, `migrate-to-version`, `bootstrap-admin`,
  `email-preview`, `email-preflight`, `storage-fixture`, `e2e-seed`.
- Frontend: `components/{auth,brand,common,layout,media,ui}`, `lib/{api,formatters,identity}`,
  `config/site.ts`, `lib/strings.ts`; routes per `specs/001-foundation-shell/contracts/ui-routes.md`.
- Deleted: academic, access, catalog, catalogue, contact, entitlement, instructor, learning,
  playback, payments and their routes, tables, commands, scripts and tests (the list is in
  `specs/001-foundation-shell/review-notes.md`).

## 3. Components

- **web (Next.js)**
  - Public site with SSR on each request and no stored copies: content is read with `no-store`, so a
    lesson that is hidden or deleted is gone on the next load (spec 003, research R3). Only the site
    settings are kept for up to 60 s. The CDN must not cache HTML or `/api/` (009).
  - Admin UI.
  - Players: YouTube iframe (privacy-enhanced domain), Gradex HLS player, custom audio player (Media Session API, speed, resume).
    The public site has one `<audio>`, in the public layout, so the sound goes on from page to page; one tab
    plays at a time (`BroadcastChannel`). What was heard and where it stopped stays in the browser's
    `localStorage` and is never sent (003, FR-021). While a student is signed in, a second store is used, filled from the server and sent on; signing
    out removes it, and the device's own one is there again (007).
  - The voice recorder in the admin uses `MediaRecorder`.
- **api (Go/Gin)**, REST JSON. Modules:
  `auth` · `content` · `media` · `youtube` · `live` · `questions` · `answers` · `telegram` · `exams` · `awards` · `schedule` · `settings` · `publicsite` · `audit`.
  - `publicsite` (003) gives the visitors all content, search and site map included. It reads the database views
    `public_series` and `public_items` only, which hold the published records and nothing else; a test fails when
    another public route shows a record that is not in them.
- **worker (Go)** — same binary, `--mode=worker` [PROPOSAL].
  - Queue: Gradex's asynq on Redis (`internal/queue`, `internal/outbox`, `cmd/worker`) [DECIDED 2026-12-18 by the reuse rule].
  - Scheduled jobs:
    - `youtube_live` every 90 s
    - `youtube_sync` every 30 min per series, every 6 hours for completed ones
    - `youtube_videos`: the videos in use, each once a day
    - `nightly_backup` at 03:00 Cairo
    - `purge_asker_pii` hourly (`BR-D1`, 006)
    - exams: every 5 seconds the attempts whose end is more than 30 seconds ago are submitted, and results that were released go
      to Telegram. Both look into the database and use no queue, because a task that is lost with Redis would leave an exam open
      (007)
    - codes: hourly, forms older than 23 hours, lines of the limits older than 24, encrypted addresses older than 7 days (007)
    - the bot of Telegram: its name and whether its webhook is still ours, hourly (006)
    - the size of both storages, daily (006)
  - On-demand jobs:
    - `transcode_video`: both levels and the sound file, in one run (005)
    - `transcode_voice_answer`: both files of a recording, in one run (006)
    - `send_email`: the codes, through the outbox. Answers are delivered by a loop with a ledger of its own (§5.3), by email or
      Telegram, because the outbox and its ledger can only grow and an address in them could never be deleted (006)
    - `render_award_pdf`
  - Transcoding runs **one film at a time**, in a queue of its own, so that sound and PDFs never wait for a film. The worker
    has 2 of the 4 processors and a quarter of the usual weight, and ffmpeg runs with `nice`. A worker that is stopped goes
    on with the same film at its next start (005).
- **postgres** — 16+.
- **gotenberg** — Chromium-based HTML→PDF service for awards; it renders Arabic shaping and RTL correctly [PROPOSAL].
- **ffmpeg** — 8.1 from Alpine 3.24, in the backend image (005). The tests of the media code run with it, not with another one.

## 4. Data model (core)

Key fields only; all tables have `id`, `created_at`, `updated_at`, `deleted_at` (soft delete) unless noted.

```
-- Built in 002 (one row, id = 1):
site_settings      site_name, sheikh_name, sheikh_short_name, mosque_line, about_text(=''),
                   youtube_url?, facebook_url?, telegram_url?, telegram_bot_url?,
                   mosque_name(=''), mosque_address(=''), mosque_map_url?, sheikh_role_line(=''),
                   -- added in 003; empty until an admin fills them, and hidden while empty
                   version, updated_by?
                   -- later specs add: logo and photo, theme_tokens,
                   -- (the channel of 004 is found from youtube_url),
                   -- timezone(='Africa/Cairo')
                   -- added in 006:
                   question_intake_open(=false), question_closed_message(=''), question_daily_limit(=2),
                   question_intro(=''), answers_by_telegram(=true)
admin_entries      email UNIQUE, status[active|pending], account_id?, added_by?, added_at,
                   activated_at?                                  -- at most 4 rows (BR-A6);
                   -- pending → active only at the end of a password reset by the emailed code

categories         name, slug, sort_order, version
item_types         name, slug, sort_order, version                -- محاضرة / موعظة / خطبة (BR-C1)

series             title, slug, description, category_id, cover_asset_id?, matn_asset_id?,
                   status[ongoing|completed], award_type[none|certificate|ijazah],
                   youtube_playlist_id? UNIQUE among series not deleted, sync_enabled,
                   sync_from_end, sync_next_at?, sync_claim?, last_synced_at,
                   sync_problem?, missing_held_at?,              -- 004
                   state[draft|published|hidden], hidden_reason?, version, deleted_at?

items              series_id?  (null = standalone), item_type_id? (standalone only),
                   category_id? (standalone only), number? (required if series_id),
                   title, slug, description, recorded_at, duration_sec,
                   video_source[youtube|r2|none], youtube_video_id?, video_asset_id?,
                   audio_asset_id?, state[draft|published|hidden], hidden_reason?,
                   pending_video_asset_id?,       -- 005: a film on its way; the lesson keeps its video meanwhile
                   previous_youtube_video_id?,    -- 005: the way back, only while video_source = r2
                   locally_edited(bool), review_reason[video_gone|video_back|not_embeddable]?,
                   video_gone(bool), hidden_by_check_at?,
                   version, deleted_at?                          -- the last four before version: 004
                   UNIQUE(series_id, number) among items not deleted

-- The Gradex media tables, kept (002): a file, and each upload of it.
media_assets       kind[VIDEO|DOCUMENT|AUDIO|IMAGE|VOICE], owner_kind?, owner_id?, visibility,
                   original_deleted_at?                          -- 005, only for films
media_asset_versions  asset, storage_object_key (private bucket), public_key? (public bucket, once
                   checked), original_filename, content_type, size_bytes, duration_sec?, state,
                   sound_key?, sound_size_bytes?, trusted_duration_ms?,  -- of a film (005)
                   voice_folder?                                 -- of a recorded answer, private (006)
video_renditions   version, name[720p|480p], address of its list, width, height, bitrate
item_attachments   item_id, asset_id, title, sort_order, version

accounts           display_name (a student's full name), email, normalized_email UNIQUE, email_verified_at?,
                   role[ADMIN|STUDENT], status[ACTIVE|SUSPENDED|DELETED],
                   -- added in 007:
                   name_locked_at?, telegram_chat_id?, telegram_linked_at?, telegram_dropped_at?,
                   telegram_link_hash? UNIQUE, telegram_link_expires_at?
                   -- a deleted account keeps its row, empty: the audit log and the security events name it, and only grow

-- Built in 007. A form waits beside the code that was sent for it, and the code makes the account:
email_codes        purpose[signup|reset], address_key(keyed hash), decoy(bool),
                   normalized_email?, email?, full_name?, password_hash?,   -- an open sign-up only
                   account_id?,                                             -- an open reset only
                   code_digest, tries, sends, sent_at, expires_at, used_at?   -- deleted after 23 hours
                   -- an address that cannot get a code has a row too, a decoy, so that no answer tells it apart
email_code_requests  purpose, address_key, network_key, asked_at        -- one line a code; the limits of 24 hours count it
listening_progress account_id, item_id, position_sec?, duration_sec?, position_at?,
                   film_position_sec?, film_duration_sec?, film_position_at?, heard, heard_at?   -- PK(account_id, item_id)

-- Built in 006. The only table with details of an asker is questions; they are emptied after 180 days:
questions          request_id UNIQUE, code UNIQUE, track_hash UNIQUE, start_hash? UNIQUE,
                   email?, name?, body, category_id?, channel[email|telegram],
                   telegram_chat_id?, telegram_linked_at?,
                   status[received|in_progress|answered|closed], close_reason?, finished_at?,
                   personal_deleted_at?,
                   public_title?, public_body, public_number? UNIQUE, published_at?, published_by?,
                   featured_at?, public_voice_key?, version
                   -- no address of the network and no hash of it, and no normalised email
answers            question_id PK, body, voice_version_id?, item_id?, item_at_sec?,
                   visibility[private|publishable], drafted_by, drafted_at, sent_by?, sent_at?,
                   edited_at?, revision                          -- without sent_at it is a draft
answer_deliveries  question_id, revision, channel, status[waiting|sending|sent|failed|cancelled],
                   attempts, next_attempt_at, claim?, parts_done, reason?, sent_at?
question_counters  day(Cairo), kind[email|network], key(keyed hash), used   -- BR-Q3, BR-Q4; for two days
public_voice_copies  key PK, released_at?                     -- recordings of published answers
play_counts        day, item_id, plays                           -- BR-D3
service_checks     name[telegram|storage|email|backup] PK, ok, detail, checked_at

-- Built in 007. The questions of an exam are one document, and a published version is a copy that never changes: an exam is
-- always read, shown and graded as a whole.
exams              series_id? UNIQUE, duration_min?, max_attempts?, pass_pct(=60), shuffle(=true),
                   reveal[final|each], draft(jsonb)?, published_version_id?, published_at?, published_by?, version
exam_versions      exam_id, number, series_title, content(jsonb), questions, essays, points, essay_points
                   -- content has the right answers, the explanations and the notes for graders: never sent as it is
exam_attempts      exam_id, version_id, account_id, status[in_progress|pending_grading|graded],
                   started_at, deadline_at, pass_pct, question_order(jsonb), holder, saved_seq, saved_at?,
                   submitted_at?, submitted_by[student|deadline]?, auto_points?, essay_points?, passed?,
                   graded_by?, graded_at?, release(=0), reopened_at?, version          -- BR-E8, BR-E11
                   UNIQUE(exam_id, account_id) among attempts that are not graded
attempt_answers    attempt_id, question_id, choice?, essay?, points?, comment?          -- PK(attempt_id, question_id)
exam_notices       attempt_id, release, status[waiting|sending|sent|failed|unclear|cancelled], tries, …  -- PK of the first two
public_exams       (a view) numbers of published exams, without a text; the only one that the public side reads

award_templates    type[certificate|ijazah], version, background_asset_id,
                   signature_asset_id, html_template, active
award_requests     user_id, series_id, best_attempt_id, name_snapshot,
                   status[pending|approved|rejected], decided_by?, decided_at?, note?,
                   reopened(bool)
awards             user_id, series_id, type, request_id?, serial UNIQUE,
                   verify_code UNIQUE, name_snapshot, template_id, issued_at,
                   revoked_at?, revoke_reason?, pdf_asset_id?

-- Built in 004:
series_videos      series_id, youtube_video_id, handled, left_out?, position, missing_since?,
                   gone, chosen_by_admin                  -- PK(series_id, youtube_video_id);
                   -- outlives the lesson, so a deleted lesson does not come back
youtube_videos     youtube_video_id PK, duration_sec?, embeddable?, gone, checked_at?
live_overrides     platform[youtube|facebook|telegram|other], url, show_as[player|card], title?,
                   started_by, started_at, ends_at, stopped_at?, stopped_by?
youtube_live       (single row) the channel, the stream that runs (video_id?, title?, started_at?),
                   checked_at, problem?
promos             title, subtitle, image_asset_id?, link, button_label,
                   starts_on(date, Cairo), ends_on, version
youtube_usage      day(Pacific) PK, units
-- Built in 003. The mosque is in site_settings; deleting a row is final and audited:
schedule_entries   weekday(1=Saturday … 7=Friday), time_text, title, series_id?, note,
                   sort_order, active, notice?, notice_until?(date, Cairo), cancelled, version

audit_log          (Gradex)          jobs  (queue, if not in Gradex)
```

## 5. Integrations

### 5.1 YouTube Data API v3 (public API key, no OAuth)

| Job | Calls | Cost per run | Frequency | Units/day |
|---|---|---|---|---|
| Live poll | `playlistItems.list` on the channel's **uploads playlist** (newest 40; `channels.list` finds it from the link in the settings) + `videos.list` (`snippet`, `liveStreamingDetails`, `status`) on those IDs and on up to 10 announced streams → a public stream that has started and not ended | 2 | every 90 s (960/day) | ≈ 1,920 |
| Playlist sync | `playlistItems.list` (50/page) + `videos.list` for new IDs (duration, `status.embeddable`, privacy) | ≈ 1 per 50 videos + new IDs | every 30 min × synced series; every 6 hours for completed series | e.g. 10 ongoing series × 5 units × 48 = 2,400; 10 completed × 5 × 4 = 200 |
| Daily check | `videos.list` for the videos in use (50 per call) | 1 per 50 videos | once a day | 4,000 videos ≈ 80 |
| Import | Same as sync, once | small | on demand | small |

- **Budget:** under ~5,000 of the 10,000 daily units (`BR-Y8`). Each unit is counted in `youtube_usage` before its call. Syncs stop at 5,000 and what an admin asks for at 8,000; the live check never stops by itself. The day begins at midnight in California.
- **Never use `search.list`** for polling: it has its own tiny daily bucket.
- **[OPEN, 004 T064]** Confirm with a real stream that it shows up in the uploads playlist as soon as it starts. Streams that were announced are found by their ID in any case, and an admin can always start one by hand (`BR-L3`). A further signal would be the channel RSS feed (`/feeds/videos.xml?channel_id=…`), which is free.
- The API exposes `GET /api/live` → `{live}`: what runs now, or null. It is not cached: the answer is one small read, and a cache would only add delay. The web hero renders it via SSR and an open page asks again every 30 s.
- Embeds use the privacy-enhanced YouTube domain. The sheikh's lives must allow embedding.

### 5.2 Telegram Bot API

- Bot created via @BotFather. **Webhook** → `POST /api/v1/telegram/webhook` with the secret-token header check: under the same
  beginning as every route, so that the list of routes and its sweeps hold it (006).
- The api has no token of the bot: it answers inside Telegram's own call. Only the worker has it, registers the webhook when it
  starts and looks every hour whether it is still ours. The token is part of every address at Telegram, so no error carries one.
- **Linking** (`BR-Q7`, `BR-A5`):
  0. For a student (007) the start token is `me_` and 32 random characters, good once and for ten minutes; the student's row
     holds its hash. The beginning tells the webhook whose it is before it looks anywhere.
  1. The deep link `https://t.me/{bot}?start={token}` carries a 32-char `[A-Za-z0-9_-]` token that cannot be guessed. For a
     question it is computed with a key from its id, like the tracking link, and one does not lead to the other: the database
     holds only their hashes (006).
  2. On `/start {token}`, resolve the question or user and store `chat_id`.
  3. Reply "تم الربط ✅ هيوصلك الرد هنا إن شاء الله".
- **Delivery:**
  - `sendMessage` (text + inline button to the tracking page or the linked lesson).
  - `sendVoice` (OGG/Opus) for voice answers.
- **Failures:** a bot can only message users who started it. A 403 (blocked bot) → fall back to email (`BR-Q7`). For a result
  of an exam there is no email (`BR-T1`): the connection ends, and the result is in `/me`. A result goes out once at most: when
  nobody knows whether Telegram took it, it is not sent again (007).

### 5.3 Email — Resend

- Verified sending domain `alshimy.com` (SPF/DKIM/DMARC in Cloudflare DNS). Sender `no-reply@alshimy.com`.
- Templates: signup code, reset code, answer notification (tracking link + text if short).
- **Codes** (007): 6 digits, 10 minutes, 5 tries for sign-up and 3 for a new password. In 24 hours 6 for one address and purpose,
  4 of them from one network, 30 from one network. They are counted in PostgreSQL and not in Redis, which may forget. At the
  day's cap, or while Resend has paused the sending, the forms refuse everybody, before anything about the address is looked up.
- The queue respects the free plan's **100/day** cap with priority ordering (`BR-T4`). The day begins at midnight UTC. Answers
  stop 20 emails before the cap, wait for the next day in their order, and never begin while a code is due (006).
- Answers have their own ledger, `answer_deliveries`, which names the question and no address: the ledger of the codes can only
  grow, and details of askers have to go after 180 days. The same key goes with every try of a delivery, so a repeated call sends
  no second email (006).

### 5.4 Cloudflare

- DNS + proxy for `alshimy.com`. Caddy holds origin TLS (Full/strict).
- **Turnstile:** verified by the API, once for each attempt, on sign-in, sign-up and the
  request for a password reset (009), and on `/ask` (006). When Cloudflare does not answer, these forms refuse; reading and
  listening go on.
- **R2 custom domain** `media.alshimy.com` on the public bucket (requires the zone on Cloudflare).
  - Cloudflare keeps sound, PDFs and pictures for up to a year without a cache rule, because those copies can be cleared. It
    does not keep `.m3u8` and `.ts` by itself, so films need one cache rule for `/media/` (005).
  - The bucket allows `https://alshimy.com` to read (CORS, `deploy/r2/cors-public.json`, 005). Without it films play on Apple
    devices and nowhere else. This rule comes first, then the cache rule, then the first film: copies that Cloudflare took
    before lack the header.
  - Browsers keep a file for 30 days [DECIDED 2026-12-23, 009 Q3], the time in which a deleted lesson can be restored. When a file is
    deleted for good, the worker also clears Cloudflare's copies, and does not call it finished before Cloudflare confirms.
    A film is a folder of about 1,200 files an hour, and its copies are cleared by the address of the folder (005).
- **Private bucket CORS:** the admin's browser uploads straight to it, so it must allow `PUT` from `https://alshimy.com` and expose the `ETag` header (002). Without it no upload works.

- **Buckets:** `alshimy-media` (public), `alshimy-private` (uploads, signatures) and `alshimy-backups`, which only the
  backup key can open: a key can be limited to a bucket and not to a folder.

## 6. Media pipeline

1. **Upload:** browser → signed PUTs, always in parts, to the private bucket → api completes the upload → the worker checks what the bytes really are, reads an MP3's duration, and copies the file to the public bucket under an unguessable key (`BR-C6`). An interrupted upload goes on from the parts that arrived. Limits: MP3 500 MB, PDF 50 MB, image 5 MB, film 4 GB.
2. **R2 video** (`transcode_video`, 005):
   - One run of ffmpeg → HLS H.264/AAC, renditions 480p + 720p, never larger than the original, 6 s segments, and the sound
     file [PROPOSAL, 005 Q3]. No picture is taken from the film [PROPOSAL, 005 Q12].
   - Output to `alshimy-media/media/{version_id}/hls/{try}/`: a try that was cut off never mixes with the next one.
   - The film goes into its lesson in one step when all of it is stored. Until then the lesson keeps the video it had.
   - The original is deleted 30 days after the film is ready [PROPOSAL, 005 Q2; depends on OQ-3].
3. **Audio extraction** (`BR-C7`): in the same run → MP3, mono, 64 kbps (speech), as `sound.mp3` in the folder of the film.
4. **Uploaded MP3s:** published exactly as uploaded, at any bitrate [DECIDED by Ahmed, 2026-12-21]. Re-encoding files above 128 kbps to 64–96 kbps mono is **deferred** to a later slice.
5. **Voice answers:**
   - `MediaRecorder` gives webm/opus (Chrome/Android) or mp4/aac (iOS Safari).
   - ffmpeg → **OGG/Opus** (Telegram `sendVoice`) + MP3 (web player), without anything that was written inside the recording.
   - Stored in the **private** bucket: the asker and the admin get it through the api. A copy is in `alshimy-media/answers/{random}/`
     only while the answer is published, and goes from there and from Cloudflare when it is taken back (006).
6. **Status:** every asset moves `uploaded → processing → ready | failed`; failures are retryable from the admin.

> Transcoding is the heaviest workload on the box. If the R2 video volume is large (OQ-3), size the VPS up, or transcode locally before upload. A film waits while the disk has less free than its own size + 24 GB.

## 7. Awards — PDF rendering

- **Template** (uploaded with the server setup; `BR-W8`, format per OQ-7):
  - an A4 background image (designed in Canva)
  - the sheikh's **electronic signature** PNG (transparent)
  - an HTML/CSS layout with placeholders: `{{full_name}}` `{{series_title}}` `{{award_type}}` `{{issue_date}}` `{{serial}}` `{{verify_qr}}`
  - an embedded Arabic font (chosen in `DESIGN_SYSTEM.md`)
- **Render:**
  1. The api fills the template and sends it to **Gotenberg** → PDF.
  2. The PDF is cached in `alshimy-private/awards/{serial}.pdf`.
  3. It is streamed with `Content-Disposition: attachment; filename="ijazah-{serial}.pdf"` → **"اطبع الإجازة" downloads it to the device** (`BR-W7`).
- **Integrity:**
  - The name comes from `name_snapshot`; the serial and date are fixed.
  - The QR code points to `/verify/{verify_code}`.
  - The signature asset is private and used only server-side (`BR-W12`).

## 8. Search

- Generated, normalized Arabic columns on every searchable row (`arabic_normalize`, spec 003):
  - strip tashkeel and tatweel
  - أ/إ/آ → ا
  - ة → ه
  - ى → ي
  - Arabic digits → Western, lower case, everything else that is not a letter or digit → a space
- Containment on a `pg_trgm` index over series, items and (from 006) published Q&A: every word of the
  query must be there, a leading «ال» is dropped, and matches in the title come first. PostgreSQL's
  full-text search is not used: its Arabic stemmer does not agree with the normalized text, so
  «الصلاه» and «صلاه» would not find each other (spec 003, research R6).
- Similar-question suggestions (`BR-Q10`) use trigram similarity on published Q&A.

## 9. Security & abuse

- Turnstile + rate limits (per IP, per normalized email).
- Strict upload MIME and size checks; video max 4 GB, 4 hours and 4096 × 2160 per file [PROPOSAL].
- ffmpeg reads files that people upload: no network, a short list of formats, no key in its environment or in that of a process
  it could read, limits for time and pixels (005).
- Secure HTTP-only cookies; CSRF protection on forms.
- **Two boundaries**, each with a sweep over all its routes: the panel for admins (002), and `/me` for students (007). The second
  one is also asked by another student, who gets 404 for everything that belongs to the first.
- What a student gets of an exam has three shapes, for a running, a waiting and a graded attempt, built field by field. The type
  of the stored question is never written into an answer, so a right answer cannot come along by itself (007).
- **Who is signed in** may be asked 12,000 times a minute for the site and 3,000 times for a network, instead of 120 and 60 (009).
  Every page that is loaded asks it once, and the students of one exam would otherwise lock each other out while their time runs.
  Nothing under `/me` has a number for the site or for a network; one account is bounded by itself [ACCEPTED 2026-12-25, 007 Q9].
- What cannot be undone asks for the password again: stopping, opening and deleting an account (007).
- Telegram webhook secret.
- Questions store neither the address of the network nor a hash of it. The limits of a day count with a keyed hash, for two days
  (006).
- An address, a name, a chat or a word of a question never goes into a log, an audit entry, the outbox, the queue or an address of
  a page. PostgreSQL writes no row that breaks a rule into its log, and Caddy no header and no private link (006).
- Recordings of admins go up without a scan for viruses, like their MP3, PDF and films: only admins upload, the bytes decide, and
  what goes out is made anew (002, 005; 006 Q17).
- Audit log on admin actions.
- **No 2FA for admins** [DECIDED 2026-12-18]. Since every admin has full power, keep: Turnstile and rate limits on login, a minimum password length, a list of active sessions with "sign out everywhere", and the audit log. The rate limits, the password rules and the audit log are built since 001; Turnstile and the sessions list come with 009.

## 10. Backups & ops

- Nightly `pg_dump` → encrypted with `age` → the bucket `alshimy-backups`; keep 14 daily + 8 weekly, and the copies made before
  a release for 30 days [PROPOSAL]. A restore is tested every week, by itself.
- R2 objects are the media source of truth (they don't live on the VPS disk).
- Uptime monitor on `/api/health`, which Caddy maps to the API's `/readyz`. Backups, restore tests and the server's own check
  send a sign of life; a missing one is reported by email.

## 11. Deployment

- A **new VPS dedicated to sheikh sites** [DECIDED].
- One Compose project: `caddy`, `web`, `api`, `worker`, `postgres`, `redis`; `gotenberg` joins with 008.
- On the server itself: Docker, `age` for the backups and `rclone` for the storage.
- **Sizing:**
  - ≥ 2 vCPU / 4 GB RAM for audio + YouTube-only content.
  - 4 vCPU / 8 GB recommended if R2 video transcoding and Chromium share the box.
- **Environments:** production + local dev (staging later).
- **Object storage outside production** [DECIDED 2026-12-19]: local dev and CI use `pgsty/minio` (a maintained build of MinIO that ships the `mc` client) as an S3 stand-in. Production stays on Cloudflare R2.
- **Release** (009): CI green on `main` → the images go to GitHub's registry → a rehearsal → Ahmed approves on GitHub → SSH with a
  key that can start one program → `release.sh` on the server, which goes back by itself when a check fails. Written out in
  `specs/009-deployment/contracts/operations.md`.
- **Hostnames:**
  - `alshimy.com` → web, with `/api/*` → api.
  - `media.alshimy.com` → R2 public bucket.

## 12. Generalization path (other sheikhs later)

1. **Now:** zero hardcoded sheikh data. Identity, theme tokens, links, channel IDs and bot credentials come from `site_settings` / env.
2. **Phase A — instance per sheikh** (cheapest): the same images, one Compose project + database + buckets per sheikh on the shared sheikh VPS; Caddy routes by domain. No tenant code needed.
3. **Phase B — true multi-tenant** (`tenant_id`): only when the number of sheikhs justifies it. Align with the Owlah Studio core.

## 13. Technical open items

- **Checked 2026-12-18** (OQ-2): Gradex has email OTP auth (`internal/identity/email_otp.go`), Resend + Mailpit email, an asynq/Redis job queue, the HLS pipeline and hls.js 1.6.15 player. It has no quiz/exam module and no PDF generation.
- **[SPIKE M4]** Live visibility in the uploads playlist; RSS fallback.
- **[DEPENDS OQ-3]** Video volume → VPS size and keeping originals. 005 builds for 100 hours at the start and 10 a month, and
  deletes originals after 30 days, until Ahmed answers (its Q1 and Q2). Nothing of it goes online before.
