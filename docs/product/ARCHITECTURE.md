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
              │  ├─ web    Next.js (SSR/ISR)    │
              │  └─ api    Go/Gin  /api/*  ─────┼──► R2 bucket  alshimy-private (PRIVATE)
              │     worker Go (jobs, ffmpeg)    │     uploads · originals · signature ·
              │     postgres                    │     award PDFs · DB backups
              │     gotenberg (HTML→PDF)        │
              └─────────────────────────────────┘
 External APIs: YouTube Data API v3 · Telegram Bot API (webhook → api) · Resend (email)
```

## 2. Gradex reuse map

| Area | Decision | Notes |
|---|---|---|
| Monorepo layout, Go/Gin API, Next.js app, Postgres + migrations | **Take** | Rename the module and brand |
| Auth & sessions | **Take + adapt** | Add the 6-digit email code at signup and reset (`BR-A1`, `BR-A4`) **[CHECK]** whether OTP exists |
| RBAC | **Take + simplify** | Two roles only: `admin` (max 4, all equal) and `student` (`BR-A6`) |
| Admin shell / layout | **Take** | RTL, mobile-first answering and approval screens |
| Signed-URL uploads to R2 | **Take** | Multipart for large videos |
| HLS transcoding pipeline + player | **Take, remove protection** | Drop signed/tokenized playback; serve from the public bucket (`BR-C6`) |
| Audit logging, soft-delete | **Take** | `BR-G5`, `BR-G6` |
| Admin analytics | **Take (minimal)** | Counters only in MVP |
| go-sqlmock test patterns, CI, Docker Compose, Caddy | **Take** | |
| Payments (MyFatoorah Webhook V2, KNET) | **Drop** | Everything is free |
| Enrollment / purchase gating, marketplace, instructors, revenue | **Drop** | |
| EN locale / bilingual UI | **Drop** | Keep RTL + Arabic strings (keep the i18n lib with one locale if it's cheap) |
| GCC compliance flows (export, consent) | **Drop** | Keep soft-delete |
| Quiz / exam module | **Build** (checked 2026-12-18: Gradex has none) | §4 tables |
| PDF generation | **Build** (checked 2026-12-18: Gradex has none) | Gotenberg (§7) |
| Background job queue | **Take** (checked 2026-12-18) | Gradex `internal/queue`: asynq on Redis, with its `worker` binary and outbox |
| **New:** YouTube import/sync/live, Q&A + Telegram bot, awards + verify, schedule, audio player, search | **Build** | |

## 3. Components

- **web (Next.js)**
  - Public site with SSR/ISR, revalidated on publish.
  - Admin UI.
  - Players: YouTube iframe (privacy-enhanced domain), Gradex HLS player, custom audio player (Media Session API, speed, resume).
  - The voice recorder in the admin uses `MediaRecorder`.
- **api (Go/Gin)**, REST JSON. Modules:
  `auth` · `content` · `media` · `youtube` · `live` · `questions` · `answers` · `telegram` · `exams` · `awards` · `schedule` · `settings` · `search` · `audit`.
- **worker (Go)** — same binary, `--mode=worker` [PROPOSAL].
  - Queue: Gradex's asynq on Redis (`internal/queue`, `internal/outbox`, `cmd/worker`) [DECIDED 2026-12-18 by the reuse rule].
  - Scheduled jobs:
    - `youtube_live_poll` every 90 s
    - `youtube_playlist_sync` every 30 min
    - `nightly_backup` at 03:00 Cairo
    - `purge_asker_pii` daily (`BR-D1`)
  - On-demand jobs:
    - `transcode_video`
    - `extract_audio`
    - `transcode_voice_answer`
    - `send_email`
    - `send_telegram`
    - `render_award_pdf`
  - Transcoding runs **one job at a time**, at a lower CPU priority (`nice`).
- **postgres** — 16+.
- **gotenberg** — Chromium-based HTML→PDF service for awards; it renders Arabic shaping and RTL correctly [PROPOSAL].
- **ffmpeg** — bundled in the worker image.

## 4. Data model (core)

Key fields only; all tables have `id`, `created_at`, `updated_at`, `deleted_at` (soft delete) unless noted.

```
site_settings      site_name, sheikh_display_name, logo_asset_id, theme_tokens(jsonb),
                   social_links(jsonb), youtube_channel_id, telegram_bot_username,
                   question_intake_open, question_closed_message, question_daily_limit(=2),
                   admin_emails(text[]), max_admins(=4),
                   timezone(='Africa/Cairo')

categories         name, slug, sort_order
item_types         name, slug, sort_order                         -- محاضرة / موعظة / خطبة (BR-C1)

series             title, slug, description, category_id, cover_asset_id, matn_pdf_asset_id,
                   status[ongoing|completed], award_type[none|certificate|ijazah],
                   youtube_playlist_id?, sync_enabled, last_synced_at,
                   state[draft|published|hidden]

items              series_id?  (null = standalone), item_type_id? (standalone only),
                   category_id? (standalone only), number? (required if series_id),
                   title, slug, description, recorded_at, duration_sec,
                   video_source[youtube|r2|none], youtube_video_id?, video_asset_id?,
                   audio_asset_id?, state[draft|published|hidden], hidden_reason?,
                   locally_edited(bool)
                   UNIQUE(series_id, number)

assets             kind[video_hls|audio|pdf|image|voice|signature|template_bg],
                   bucket[public|private], r2_key, size_bytes, duration_sec?,
                   status[uploaded|processing|ready|failed], error?
item_attachments   item_id, asset_id, title

users              full_name, email, password_hash, email_verified_at,
                   role[admin|student], name_locked_at?,
                   telegram_chat_id?, status[active|disabled]
email_codes        email, purpose[signup|reset], code_hash, expires_at, attempts
playback_progress  user_id, item_id, position_sec, completed       -- PK(user_id,item_id)

questions          short_code, tracking_token_hash, asker_email_norm, asker_name?,
                   body, category_id?, channel[email|telegram],
                   telegram_link_token?, telegram_chat_id?,
                   status[received|in_progress|answered|closed], close_reason?,
                   visibility[private|publishable]?, public_title?, public_body?,
                   published_at?, published_by?, ip_hash, cairo_day(date)
                   INDEX(asker_email_norm, cairo_day)               -- BR-Q3
answers            question_id, text?, voice_asset_id?, linked_item_id?, linked_ts_sec?,
                   answered_by, version, delivered_at?, delivery_channel,
                   delivery_status[pending|sent|failed|queued]

exams              series_id UNIQUE, version, duration_min, max_attempts, pass_pct,
                   shuffle, reveal_policy[after_pass_or_last|after_each], published
exam_questions     exam_id, version, type[mcq|true_false|essay], prompt, points,
                   explanation?, max_chars?, grader_notes?, sort_order   -- grader_notes never sent to students
exam_options       question_id, text, is_correct, sort_order
exam_attempts      exam_id, exam_version, user_id, started_at, deadline_at,
                   status[in_progress|pending_grading|graded], submitted_at?,
                   auto_points?, essay_points?, total_points?, score_pct?, passed?,
                   graded_by?, graded_at?                            -- BR-E8, BR-E11
attempt_answers    attempt_id, question_id, option_id?, essay_text?, -- autosaved
                   essay_points?, grader_comment?

award_templates    type[certificate|ijazah], version, background_asset_id,
                   signature_asset_id, html_template, active
award_requests     user_id, series_id, best_attempt_id, name_snapshot,
                   status[pending|approved|rejected], decided_by?, decided_at?, note?,
                   reopened(bool)
awards             user_id, series_id, type, request_id?, serial UNIQUE,
                   verify_code UNIQUE, name_snapshot, template_id, issued_at,
                   revoked_at?, revoke_reason?, pdf_asset_id?

live_overrides     platform[youtube|facebook|telegram|other], url, title?,
                   started_by, started_at, expires_at, stopped_at?
live_status        (single row) youtube_video_id?, title?, checked_at, is_live
promos             image_asset_id, title, subtitle?, cta_url, active_from, active_to
schedule_entries   weekday, start_time, title, series_id?, location, map_url?,
                   notice?, active

audit_log          (Gradex)          jobs  (queue, if not in Gradex)
```

## 5. Integrations

### 5.1 YouTube Data API v3 (public API key, no OAuth)

| Job | Calls | Cost per run | Frequency | Units/day |
|---|---|---|---|---|
| Live poll | `playlistItems.list` on the channel's **uploads playlist** (channel ID `UC…` → `UU…`, 10 items) + `videos.list` (`snippet`, `liveStreamingDetails`) on those IDs → pick `snippet.liveBroadcastContent == "live"` | 2 | every 90 s (960/day) | ≈ 1,920 |
| Playlist sync | `playlistItems.list` (50/page) + `videos.list` for new IDs (duration, `status.embeddable`, privacy) | ≈ 1 per 50 videos + new IDs | every 30 min × synced series | e.g. 10 series × 4 pages × 48 ≈ 1,920 |
| Import | Same as sync, once | small | on demand | small |

- **Budget:** under ~5,000 of the 10,000 daily units (`BR-Y8`). If needed, slow the sync interval for completed series.
- **Never use `search.list`** for polling: it has its own tiny daily bucket.
- **[SPIKE in M4]** Confirm that a live broadcast shows up in the uploads playlist as soon as it starts. Fallback/extra signal: the channel RSS feed (`/feeds/videos.xml?channel_id=…`), which is free.
- The API exposes `GET /api/live` → `{state, platform, video_id|url, title, since}`, cached 30 s. The web hero renders it via SSR and re-polls every 60 s.
- Embeds use the privacy-enhanced YouTube domain. The sheikh's lives must allow embedding.

### 5.2 Telegram Bot API

- Bot created via @BotFather. **Webhook** → `POST /api/telegram/webhook` with the secret-token header check.
- **Linking** (`BR-Q7`, `BR-A5`):
  1. The deep link `https://t.me/{bot}?start={token}` carries a random 32-char `[A-Za-z0-9_-]` token.
  2. On `/start {token}`, resolve the question or user and store `chat_id`.
  3. Reply "تم الربط ✅ هيوصلك الرد هنا إن شاء الله".
- **Delivery:**
  - `sendMessage` (text + inline button to the tracking page or the linked lesson).
  - `sendVoice` (OGG/Opus) for voice answers.
- **Failures:** a bot can only message users who started it. A 403 (blocked bot) → fall back to email (`BR-Q7`).

### 5.3 Email — Resend

- Verified sending domain `alshimy.com` (SPF/DKIM/DMARC in Cloudflare DNS). Sender `no-reply@alshimy.com`.
- Templates: signup code, reset code, answer notification (tracking link + text if short).
- The queue respects the free plan's **100/day** cap with priority ordering (`BR-T4`).

### 5.4 Cloudflare

- DNS + proxy for `alshimy.com`. Caddy holds origin TLS (Full/strict).
- **Turnstile:** server-side verification on `/ask`, signup and reset.
- **R2 custom domain** `media.alshimy.com` on the public bucket (requires the zone on Cloudflare).
  - Cache rules for `.m3u8`, `.ts`/`.m4s`, `.mp3`, images.
  - Bucket CORS allows `https://alshimy.com`.

## 6. Media pipeline

1. **Upload:** browser → signed PUT (multipart for large files) to `alshimy-private/uploads/…` → api registers the asset → job enqueued.
2. **R2 video** (`transcode_video`):
   - ffmpeg → HLS H.264/AAC, renditions 480p + 720p, 6 s segments [PROPOSAL], plus a poster frame and duration.
   - Output to `alshimy-media/video/{asset_id}/`.
   - Originals are kept in `alshimy-private/originals/` unless storage becomes significant [PROPOSAL, depends on OQ-3].
3. **Audio extraction** (`BR-C7`): ffmpeg → MP3, mono, 64 kbps (speech) → `alshimy-media/audio/…`.
4. **Uploaded MP3s:** kept as-is if ≤ 128 kbps; otherwise re-encoded to 64–96 kbps mono [PROPOSAL].
5. **Voice answers:**
   - `MediaRecorder` gives webm/opus (Chrome/Android) or mp4/aac (iOS Safari).
   - ffmpeg → **OGG/Opus** (Telegram `sendVoice`) + M4A/MP3 (web player).
   - Stored in `alshimy-media/voice/…`, under an unguessable path.
6. **Status:** every asset moves `uploaded → processing → ready | failed`; failures are retryable from the admin.

> Transcoding is the heaviest workload on the box. If the R2 video volume is large (OQ-3), size the VPS up, or transcode locally before upload.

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

- A normalized Arabic column per searchable row:
  - strip tashkeel and tatweel
  - أ/إ/آ → ا
  - ة → ه
  - ى → ي
- PostgreSQL full-text search + `pg_trgm` over series, items and published Q&A.
- Similar-question suggestions (`BR-Q10`) use trigram similarity on published Q&A.

## 9. Security & abuse

- Turnstile + rate limits (per IP, per normalized email).
- Strict upload MIME and size checks; video max 4 GB per file [PROPOSAL].
- Secure HTTP-only cookies; CSRF protection on forms.
- Telegram webhook secret.
- Questions store `ip_hash`, not raw IPs.
- Audit log on admin actions.
- **No 2FA for admins** [DECIDED 2026-12-18]. Since every admin has full power, keep: Turnstile and rate limits on login, a minimum password length, a list of active sessions with "sign out everywhere", and the audit log.

## 10. Backups & ops

- Nightly `pg_dump` → `alshimy-private/backups/`; keep 14 daily + 8 weekly [PROPOSAL]. Monthly restore test.
- R2 objects are the media source of truth (they don't live on the VPS disk).
- Uptime monitor on `/api/health`.

## 11. Deployment

- A **new VPS dedicated to sheikh sites** [DECIDED].
- One Compose project: `caddy`, `web`, `api`, `worker`, `postgres`, `gotenberg`.
- **Sizing:**
  - ≥ 2 vCPU / 4 GB RAM for audio + YouTube-only content.
  - 4 vCPU / 8 GB recommended if R2 video transcoding and Chromium share the box.
- **Environments:** production + local dev (staging later).
- **CI** (from Gradex): test → build images → deploy over SSH (`compose pull && up -d`).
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
- **[DEPENDS OQ-3]** Video volume → VPS size and keeping originals.
