# PRD — alshimy.com (Sheikh Ahmed bin Ali Al-Shimi)

> Status: Draft v0.1 · 2026-12-18 · Owner: Ahmed
> Read with: `PROJECT_VISION.md`, `BUSINESS_RULES.md` (rule IDs like `BR-Q3`), `ARCHITECTURE.md`.
> Tags: **[PROPOSAL]** = suggested default · **[ASSUMPTION OQ-n]** = see §9 · **P2** = Phase 2 (after MVP).

---

## 1. Phases

| Phase | Scope |
|---|---|
| **MVP (Phase 1)** | Public archive (series, lessons, standalone items, audio player), live hero, Ask the sheikh + Telegram/email delivery + public Q&A, accounts, exams, certificates and ijazah PDFs, schedule, search, admin panel |
| **Phase 2** | Podcast RSS, Telegram broadcasts (live started / new lesson), transcripts, books library, short clips, favorites, "report a problem", upcoming-live countdown, Hijri dates, analytics dashboard, multi-sheikh generalization |

## 2. Roles

`guest` · `asker` (a guest who submitted a question; identified by email + tracking token) · `student` (account) · **`admin`**.

There are only **two account types: admin and student** [DECIDED]. An admin is the sheikh, a supervisor acting for him, or Ahmed. All admins have the **same full permissions**. There are at most **4 admins**: Ahmed alone until handover, then 3 more emails (`BR-A6`). The permissions matrix is in `BUSINESS_RULES.md §R`.

## 3. Sitemap (public)

Section paths are Latin; item slugs are Arabic [PROPOSAL].

```
/                               الرئيسية
/series                         السلاسل العلمية (filter: علم, status)
/series/{slug}                  صفحة السلسلة
/series/{slug}/{number}         صفحة الدرس
/lectures                       المحاضرات المتفرقة — tabs by type (محاضرة · موعظة · خطبة) [ASSUMPTION OQ-8]
/lectures/{slug}                صفحة المحاضرة [DECIDED 2026-12-22]
/category/{slug}                صفحة العلم (عقيدة، فقه، تفسير…)
/ask                            اسأل الشيخ
/ask/track/{token}              متابعة السؤال
/qa                             سؤال وجواب (published answers)
/qa/{id}-{slug}                 صفحة الفتوى
/exams/{seriesSlug}             الاختبار
/me                             حسابي (progress, attempts, awards)
/schedule                       جدول الدروس — مسجد الدفراوي
/about                          عن الشيخ
/search                         البحث
/verify/{code}                  التحقق من شهادة / إجازة [PROPOSAL]
/auth/signup · /auth/login · /auth/reset
/admin/*                        لوحة التحكم
```

## 4. Public pages — requirements (MVP)

### 4.1 Home — الرئيسية
- **Hero** with states defined in `BR-L1`:
  - **Live:** the embedded player with the badge **"الشيخ الشيمي مباشر الآن"**. YouTube or Facebook is embedded; Telegram or another platform shows a card with a button.
  - **Otherwise:** the active promo (image, title, subtitle, CTA), e.g. a new series explaining a book.
  - The hero re-checks live status every 30 s, so that `BR-L2` holds, so an open page switches to live without a reload.
- **Ongoing series** (السلاسل الجارية): cards with the "متجدد" badge and last-updated date.
- **Latest lessons** (آخر الدروس): the 5 most recent items across series and standalone, by lesson date [DECIDED 2026-12-22].
- **This week's lessons** (دروس هذا الأسبوع), from the schedule.
- **Browse by علم**: category tiles.
- **Ask the sheikh** CTA plus the 3 latest published Q&As, those that an admin put first at the top. Both arrive with `006`; until then the home page has no card for them [DECIDED 2026-12-22].
- A section with nothing to show is left out, with its heading.
- **Footer**: YouTube, Facebook, Telegram channel, Telegram bot, schedule, about. Never the sheikh's personal WhatsApp.

### 4.2 Series list — `/series`
- Grid of series cards. Filter by علم and status (جارية / مكتملة). Sort by latest update (default) or title.

### 4.3 Series page — `/series/{slug}`
- **Header:** title, علم, description, cover, status badge, lesson count, total duration, last updated, matn PDF download (if any), share.
- **Lessons list:** number, title, date, duration, media icons (فيديو / صوت), and the listening marks of §4.4 (not started / current / heard).
  - Paginated at 50 per page [PROPOSAL].
  - Ascending by number, with a toggle for newest first.
- **Exam card** (`BR-E2`): shown when the exam is open. It displays the award type (شهادة / إجازة / بدون), duration, pass mark and attempts left, with the button **"ادخل الاختبار"**.
  - After signing in the card also says what is left, runs, waits or was passed (`007`). It names no award until `008` (§8).
  - If an exam exists but the series is still ongoing, show "الاختبار متاح بعد اكتمال السلسلة" [PROPOSAL].

### 4.4 Lesson page — `/series/{slug}/{number}`
- **Media area:**
  - Video source `youtube` → YouTube embed (privacy-enhanced domain).
  - Video source `r2` → the Gradex HLS player.
  - If audio exists, a **"صوت فقط"** toggle switches to the audio player.
  - Audio-only lessons show the audio player directly.
- **Audio player:**
  - play/pause, ±15 s, speed 0.75–2×
  - resume position and listening marks: for everyone, kept on the device and never sent to the server [DECIDED 2026-12-22]; `007` also syncs them for students: two places for each lesson, one in the sound and one in our film, and the mark. The newest wins. What the device had before is added to the account at signing in, and leaves the device at signing out [ACCEPTED 2026-12-25, 007 Q4]
  - background play and lock-screen controls (Media Session API)
  - **download MP3**
- **Meta:** series link, lesson number, date, duration, description, attachments (PDF).
- **Navigation:** previous / next lesson; «علّم كمسموع» for everyone. A lesson also counts as heard when 95% of it was played [PROPOSAL]. When a lesson ends, the next one is offered, not started [DECIDED 2026-12-22].
- **Share:** Web Share API, copy link, WhatsApp and Telegram share links.
- **SEO:** OpenGraph image and title; structured data (VideoObject / AudioObject).

### 4.5 Standalone items — `/lectures`
- Tabs by type (`BR-C1`), filter by علم, newest first. The item page is the same as the lesson page, without series navigation.

### 4.6 Ask the sheikh — `/ask`
- **Intro text** written by the sheikh (etiquette, one question per submission). It is a setting that starts empty, and nothing stands in its place until he writes it (006 Q15).
- A note of the site: name and email are shown to nobody, and the question can be published without the name (006 Q3).
- **Fields:**
  - email (required; `BR-Q1`)
  - name (optional, never published)
  - question (required, 15–1,500 chars)
  - علم (optional)
  - **delivery channel:** email (default) or **Telegram**
  - Cloudflare Turnstile
- **Search before asking:** while typing, show up to 5 similar published answers (`BR-Q10`). Suggestion only, never blocking.
- **Daily limit** (`BR-Q3`): 2 questions per email per Cairo day.
  - When a submission leaves one question for the day, show: "باقي لك سؤال واحد النهارده".
  - On a 3rd attempt, show: **"وصلت للحد اليومي (سؤالين). تقدر تبعت سؤالك بكرة إن شاء الله."**
- **Intake closed** (`BR-Q6`): the form is replaced by the admin's closed message.
- **After the release** the intake is closed until an admin opens it (006 Q2).
- The same press repeated, also after a lost answer, is one question.
- A mistyped address of a well-known service is pointed out («تقصد gmail.com؟») and never stops the sending.
- **On success** the asker lands on the tracking page, loaded anew:
  - the tracking link and short code (copy buttons)
  - if Telegram was chosen, a **"اربط تليجرام"** button (bot deep link) with the hint "اضغط Start في البوت عشان يوصلك الرد"

### 4.7 Track question — `/ask/track/{token}`
- Status: تم الاستلام / قيد الإجابة / تمت الإجابة / أُغلق.
- The answer: text, voice player, linked lesson (opens at the timestamp).
- A "اربط تليجرام" button if Telegram was chosen but not linked yet.
- Never shows the email or the name.
- A wrong, cut or deleted link gets one and the same page. The link is in no log, search engine or preview, and no other site gets it from us (`006`).

### 4.8 Public Q&A — `/qa`
- Only items published per `BR-N4`. Filter by علم; search.
- Item page: the edited question, the sheikh's answer (text / voice / linked lesson), date, related Q&As. Its address `/qa/{number}-{title}` keeps its number for ever; nothing public names the code of the question.

### 4.9 Exams — `/exams/{seriesSlug}`
- **List** `/exams`: the open exams, the newest first (`007`).
- **Landing:** rules, duration, attempts left, pass mark, award type. The rules are public; starting needs an account.
- **Taking:**
  - questions paginated, visible countdown, answers autosaved
  - essay questions: a text box with a character counter (`BR-E5`)
  - "submit" with a confirmation
  - auto-submit at the deadline (`BR-E6`)
  - one page at a time: a second one takes over, and the first one says so and stops taking answers (`007`)
  - what was typed and not stored yet is said, sent again by itself, and kept through a reload
- **Result:** score and pass/fail. Correct answers and explanations follow `BR-E9`.
  - **With essay questions:** the screen says **"اتسلّم، وبانتظار التصحيح"**, shows the auto-graded points, and notes that a new attempt waits for grading (`BR-E8`, `BR-E12`). The final result appears in `/me` (and on Telegram if linked) once an admin releases it.
- **Next step:**
  - **certificate** (issued automatically on pass, `BR-W3`) → "اطبع الشهادة"
  - **ijazah** → "اطلب الإجازة" (confirm the name) → status in `/me`

### 4.10 Student account — `/me`
- **Profile:** full three-part name (locked per `BR-A3`), email, Telegram link.
- Progress per series; exam attempts and best score.
- Open devices with "sign out everywhere", changing the password, deleting the account (`BR-D2`, `007`).
- **Awards:** certificates and ijazahs with status (قيد المراجعة / مقبولة / مرفوضة + note). For issued awards: **"اطبع الإجازة" / "اطبع الشهادة"** downloads a PDF.

### 4.11 Schedule — `/schedule`
- Weekly recurring entries, Saturday to Friday: day, time as text («بعد المغرب»), title, optional series (linked), short note [DECIDED 2026-12-22].
- One mosque for all entries, taken from the settings: name, address and map link. Only what is filled is shown.
- A notice per entry (e.g., "الدرس ملغي هذا الأسبوع") with an end date, after which it disappears by itself; it can mark the entry as cancelled.

### 4.12 About — `/about`
- Biography (ترجمة الشيخ), mosque info, official channels. Sheikh photo [ASSUMPTION OQ-12].
- A part whose content is empty is hidden with its heading: no biography section, mosque card or channel until an admin fills it, and never a text in square brackets [DECIDED 2026-12-22].

### 4.13 Search — `/search`
- Across series, lessons, standalone items and, from `006`, published Q&A. Arabic-normalized (diacritics, alef forms, ta marbuta, alef maqsura). Results grouped by type.

### 4.14 Verify award — `/verify/{code}` [PROPOSAL]
- Public confirmation of an award: name, type, series, issue date, status (صالحة / ملغاة). Linked from the QR code on each PDF.

### 4.15 Auth
- **Signup:** full three-part name (`BR-A2`), email, password, Turnstile → 6-digit email code → the account is made and signed in (`BR-A1`).
- **Login.** One sentence for a wrong password, an unknown address and a stopped account.
- **Password reset** by email code [DECIDED 2026-12-18]: address → code → new password.
- When the day's emails are used up, sign-up and reset say from when codes are sent again (`007`).
- The pages and both emails say «كلمة السر» [ACCEPTED 2026-12-25, 007 Q14].
- Optional: link Telegram from the profile.

### 4.16 Privacy — `/privacy` [DECIDED 2026-12-23, 004 Q10]
- What the site stores and what stays on the visitor's device, that it uses YouTube API Services, links to YouTube's terms and Google's privacy policy, and the address to write to (`EMAIL_REPLY_TO`). YouTube requires it. Linked from the footer of every public page.
- `007` adds the account: what is kept, what deleting removes at once, and what stays for how long (`BR-D2`).
- Facts only, in the site's words and not the sheikh's. A feature that stores something new about people adds its line here.

## 5. Admin panel — لوحة التحكم (MVP)

All screens RTL and mobile-friendly. The answering and approval screens (questions, ijazah queue) are **mobile-first**.

### 5.1 Dashboard
- **"محتاج منك" cards:** new questions, pending ijazah requests, essay answers waiting for grading, lessons with failed media jobs. Each links to its queue.
- Live status pill (live now / which promo the hero shows).
- Last 7 days: lesson plays, new accounts, questions answered, exams submitted.
- Recent activity feed.
- **Service health:** YouTube sync and daily quota used, emails sent today vs. the plan cap, Telegram bot, R2 storage and estimated cost, media jobs, last backup.
- `006` builds it without new accounts and exams, which come with `007`, and without ijazah requests, which come with `008` (006 Q12). Plays are a number for each lesson and day, with nothing about the listener. The number of new questions stands beside «الأسئلة» on every page of the panel; no email tells the admins (006 Q11).
- `007` adds essays that wait for grading, new accounts, and exams that were submitted and passed. The activity has no student's name.
- **What 004 left ready for it** (`006` needs no new table for these):
  - live status pill: `live` of `GET /live`; when it is null, the promo that `hero` of `GET /home` names;
  - "محتاج منك": lessons with a `review_reason` (`needs_review` of each series in `GET /admin/series`), series with `missing_held_at`, and the question of `GET /admin/youtube/missing`. All lead to السلاسل والدروس (`BR-Y3`);
  - YouTube: `detection` and `usage` of `GET /admin/live`, and series with a `sync_problem`.

### 5.2 Content
- **Categories (علوم):** CRUD and ordering.
- **Series:** CRUD with two creation paths.
  - **Import from YouTube:** paste the playlist URL → preview (title, date, duration, embeddable?) → set علم, numbering (playlist order, or from its end), award type → import. Numbers of single lessons are edited after the import.
    - **Auto-sync on** by default (`BR-Y2`).
    - The import report lists skipped videos (private / not embeddable).
    - Lessons whose video is gone are marked here until the dashboard of `006` shows them (`BR-Y3`).
  - **Build manually:** create the series, then add lessons one by one.
- **Lesson editor:**
  - number, title, date, description
  - **video source per lesson** (`BR-C4`): YouTube URL / **upload to R2** / none
  - audio upload (MP3), attachments (PDF), publish state
  - Built in 002 with YouTube or no video. 005 adds our own upload; no screen says "R2", it is «فيديو مرفوع» there.
- **Bulk audio upload:** drop many MP3 files; they are matched to lessons by the number in the filename, then confirmed.
- **Standalone items:** CRUD with type and علم.
- **Uploads:** direct-to-R2 with progress; processing status (queued / processing / ready / failed + retry).

### 5.3 Live and hero
- **Live panel:** shows the auto-detected YouTube live if any.
- **Manual override:** platform (YouTube / Facebook / Telegram / other) + URL + optional title → **"ابدأ البث"** / **"أوقف البث"** (`BR-L3`).
- **Promos:** CRUD (image, title, subtitle, CTA with its button text, active window).

### 5.4 Questions inbox (mobile-first)
- **Tabs:** جديد / قيد الإجابة / تمت الإجابة / مغلق. Search; filter by علم.
- **Question view:** text, optional name, علم, date, chosen channel, Telegram linked? Never the email (006 Q6). A question can be deleted for good, with its answer, recording and details.
- **Answer composer** (`BR-N2`), any combination of:
  - text
  - **record voice** in the browser (record / re-record / preview)
  - **link a lesson** (inline lesson search + optional timestamp mm:ss)
- Drafts are kept on the server, one for each question. Two admins cannot overwrite each other without a word.
- **Visibility:** **خاص** (chosen beforehand) or **قابل للنشر** (`BR-N3`) → **"إرسال"**. A private answer never becomes publishable.
- **Close without answer** with a reason (مكرر / خارج الاختصاص / غير واضح) [PROPOSAL].
- **Intake toggle** (open / closed + closed message).
- **Curation queue** (admins, `BR-N4`): publishable answered questions → edit the question wording, set علم → **"نشر"** / unpublish / feature. The admin confirms that nothing says who asked, and the screen points out names, addresses, numbers and links.

### 5.5 Exams
- **Builder (per series):**
  - questions — MCQ with a single correct answer, true/false, or **essay** (`BR-E5`)
  - MCQ / true-false: options, correct answer, explanation
  - essay: points, max length, private model-answer notes
  - totals: total points and the points needed to pass
- **Settings:** duration (min), max attempts, pass mark %, shuffle, reveal policy (`BR-E4`, `BR-E9`). Publish / unpublish.
- **Attempts:** list per exam, CSV export with name and email of the student and without answers [ACCEPTED 2026-12-25, 007 Q8]. An admin can delete an attempt that is over, for example after a power cut; it then does not count [ACCEPTED 2026-12-25, 007 Q7].
- 1 to 20 attempts, and two choices for the right answers: after passing or the last attempt, or after every attempt [ACCEPTED 2026-12-25, 007 Q5, Q6]. Whoever passed cannot take the exam again [ACCEPTED 2026-12-25, 007 Q3].
- **Grading queue (تصحيح المقالي)** (`BR-E11`): attempts waiting for grading, oldest first. For each attempt: the student's name, exam, attempt number, auto-graded points; each essay answer with the model-answer notes, a 0…max score picker and an optional comment; a live total with the pass/fail it will release; **"اعتماد النتيجة"**.

### 5.6 Awards
- **Templates:** upload a certificate template and an ijazah template (background + sheikh e-signature + field layout) and preview with a sample name (`BR-W8`).
- **Series award type:** none / شهادة / إجازة.
- **Ijazah queue:**
  - shows the student's full name, series, best score, attempt count and date
  - **"موافقة"** / **"رفض"** with an optional note; one at a time, no bulk (`BR-W5`)
- **Registry:** issued awards; revoke with a reason (`BR-W10`).

### 5.7 Other
- Schedule CRUD: the tab «الجدول» of the settings (`003`).
- About page content.
- **Users:** students list (tab «الطلاب» of the settings), edit a locked name, deactivate and open again, delete. Stopping, opening and deleting ask for the admin's password again. **Admins list:** add an email, remove (max 4; you can't remove yourself; the last admin can't be removed; `BR-A6`). An added email gets admin rights once its owner has an account and sets a new password with the emailed code; signing up or logging in is not enough. No invitation email (`BR-T1`).
- **Site settings** (tabs: عام · المديرين · القنوات · الأسئلة · الجدول): site name, domain (read-only), mosque, about text, sheikh photo and logo; admins; YouTube channel, Facebook page, Telegram channel, Telegram bot; question intake toggle, daily limit per email, closed message, answer channels.
  - Built in 002: names, mosque line, about text, domain, admins, and the four links. Automatic YouTube and bot connections come with their specs, and the questions tab with 006.
  - Added in 003: mosque name, mosque address, map link, and the line under the sheikh's name on `/about`. All four start empty, are filled by an admin only, and hide their part of the site while they are empty [DECIDED 2026-12-22].
  - Added in 006, tab «الأسئلة»: intake (closed at first), closed message, questions a day (1–10), the sheikh's introduction (empty until he writes it), answers by Telegram.
  - The photo and logo wait for the sheikh's decision (OQ-12); until then the site shows the letter mark.
- Audit log: who did what, including which admin answered each question or decided each ijazah.

## 6. Phase 2 backlog (not in MVP)

- Podcast RSS feed per series (Apple Podcasts / Spotify).
- Telegram bot broadcasts to subscribers: live started, new lesson.
- Transcripts (تفريغات), books library (مؤلفات), short clips (مقاطع قصيرة).
- Favorites; "report a problem" form.
- Hero "upcoming live" countdown.
- Hijri dates.
- Q&A duplicate merge.
- Analytics dashboard.
- Per-series award templates.
- Multi-sheikh (`ARCHITECTURE.md §12`).

## 7. Non-functional requirements

- **Language/layout:** Arabic only, RTL, mobile-first.
- **SEO:** public pages are rendered on the server for each request, with no stored copies (no ISR), so a hidden lesson disappears on the next load; `sitemap.xml`; canonical URLs; OpenGraph; structured data.
- **Performance:** media served from `media.alshimy.com` (R2 behind the Cloudflare cache); images optimized; Lighthouse mobile ≥ 85 on lesson pages [PROPOSAL].
- **Accessibility:** keyboard navigation, WCAG AA contrast, adjustable text size, labeled player controls.
- **Reliability:** nightly DB backups to private R2 with a tested restore.
- **Security:** Turnstile on public forms, rate limits, Telegram webhook secret, audit log, upload limits.
- **Privacy:** asker email/name never public; retention per `BR-D1`.
- **Time:** stored in UTC; all day boundaries and displays in **Africa/Cairo**.

## 8. Delivery milestones [PROPOSAL]

Numbered and ordered as in Gradex. **`DESIGN_SYSTEM.md` must exist before M3.**

| # | Milestone | Done when |
|---|---|---|
| M1 | **Fork & strip Gradex** — new repo; remove payments, marketplace, EN locale, playback protection; rename; CI; deploy to the new VPS; domain + Cloudflare + R2 buckets | Empty shell live on HTTPS; CI green |
| M2 | **Content model + admin CRUD** — categories, series, lessons, standalone items; R2 uploads for audio and PDF | An admin can create a series with audio lessons |
| M3 | **Public site** — home (promo hero), series, lesson, lectures, about, schedule, search, audio player with resume | Public can browse and listen on mobile |
| M4 | **YouTube** — playlist import, auto-sync, live detection worker, live hero, manual override (Facebook / Telegram) | A real playlist imports; a test live shows in the hero within 2 min |
| M5 | **R2 video** — HLS pipeline + Gradex player (unprotected) + auto audio extraction | An uploaded video plays and has "صوت فقط" |
| M6 | **Ask the sheikh** — form, limits, Turnstile, tracking page, admin inbox (text / voice / link), Resend email, Telegram bot link + delivery, curation + public Q&A | End-to-end question → voice answer on Telegram |
| M7 | **Accounts + exams** — signup with code, password reset, full name rules, progress sync, exam builder (MCQ, true/false, essay), attempts engine, essay grading queue, results | A student passes an exam that has essay questions after an admin grades it |
| M8 | **Awards** — templates, certificate auto-issue, ijazah request/approval, PDF rendering, verify page | An admin approves; the student prints the ijazah PDF |
| M9 | **Launch** — design polish, SEO, performance, backups + restore test, content migration, launch checklist | Go-live |

### Milestones as SpecKit features [DECIDED 2026-12-18]

Each milestone is one numbered feature in `specs/`, built and reviewed as one slice.

**Order [DECIDED 2026-12-22]:** `003` → `009` → `004`, then as numbered. The site goes online with audio and with YouTube
videos that an admin adds by their link. Importing from YouTube comes with `004`, uploading our own video with `005`. Everything
after `009` is released to a running site.

| Spec | Milestone | Notes |
|---|---|---|
| `001` | M1 without deployment, plus the design foundation | Strip and rename Gradex; Arabic only; tokens, fonts, light/dark, pattern, base components, public and admin layouts, a living style-guide page, the screenshot harness. Done when the shell runs locally and CI is green |
| `002` | M2 | Content model and admin CRUD |
| `003` | M3 | Public site, without the اسأل الشيخ card and the Q&A on the home page and without Q&A in the search; `006` adds the three |
| `004` | M4 | YouTube import, sync, live |
| `005` | M5 | R2 video |
| `006` | M6 | Ask the sheikh, with its card and the latest Q&As on the home page, and published Q&A in the search. [DECIDED 2026-12-23] Also the admin dashboard (الرئيسية), when there are questions to show; until then `/admin` opens السلاسل والدروس |
| `007` | M7 | Accounts and exams, including essay grading |
| `008` | M8 | Awards. [DECIDED 2026-12-28] They come after the launch (`010`). Until then no page for visitors and students says anything of a certificate or an ijazah; the award type stays in the admin panel and in the data |
| `009` | Deployment | VPS, domain, Cloudflare, R2 buckets, backups; Turnstile on sign-in, sign-up, the code by email and password reset; the sessions list with "sign out everywhere". [DECIDED 2026-12-23] The links to اسأل الشيخ, and to every other section that is not built, are hidden until its feature opens it, and its address answers "not found" |
| `010` | M9 | Launch |

**Hidden sections.** Each feature opens its own, as described in `frontend/src/components/layout/README.md`: `004` the import and
the live page of the admin panel; `005` none; `006` اسأل الشيخ, سؤال وجواب, the questions of the admin panel with their settings
tab, and the dashboard; `007` الاختبارات, حسابي, and the exams and grading of the admin panel; `008` the ijazah requests and the
templates.

## 9. Open questions

| ID | Question | Current assumption |
|---|---|---|
| OQ-1 | **Resolved:** domain is **`alshimy.com`**, available (confirmed by Ahmed 2026-12-18). `alshemy.com` is taken | Register on Cloudflare before M1 |
| OQ-2 | **Resolved 2026-12-18:** Gradex has email-OTP auth, an asynq/Redis job queue and hls.js; no quiz module and no PDF generation (see `ARCHITECTURE.md`) | — |
| OQ-3 | Expected R2 video volume (backlog hours + hours/month)? | Not answered. 005 assumes up to 100 hours at the start and 10 a month on the chosen server, and that originals are deleted after 30 days (its Q1 and Q2) |
| OQ-4 | **Resolved 2026-12-18:** a certificate is issued automatically on pass when the series award is شهادة; an ijazah always needs an admin's approval by name (`BR-W5`) | — |
| OQ-5 | **Resolved 2026-12-18:** password reset by email code | — |
| OQ-6 | With multiple attempts, when are correct answers revealed? | After passing or after the last attempt; per-exam override |
| OQ-7 | Format of the award templates you'll upload? | Background image (A4, 300 dpi) + HTML field layout |
| OQ-8 | Are "محاضرات متفرقة" and "مواعظ" distinct types? Add "خطب"? | Three types: محاضرة, موعظة, خطبة (editable list) |
| OQ-9 | **Resolved:** there is no assistant role — only admin and student | — |
| OQ-10 | How is a student told about an ijazah decision (emails are restricted)? | In `/me` + Telegram if linked; no email |
| OQ-11 | Who owns the accounts (domain, Cloudflare, Google Cloud, Telegram bot, Resend)? | A project account controlled by Ahmed; sheikh gets access |
| OQ-12 | Sheikh's photo on the site? | No photo until he decides |
| OQ-13 | How long to keep askers' emails? | Delete 180 days after the question is answered or closed; keep them as long as it waits. Accepted on 2026-12-25 (006 Q1) |
| OQ-14 | **Resolved:** any admin (the sheikh, his supervisor, or Ahmed) answers questions and approves an ijazah | — |
| OQ-15 | **Resolved 2026-12-18:** graded exam results are not emailed; they go to `/me` and Telegram if linked. Essay default 5 points; no new attempt while one awaits grading | — |
| OQ-16 | **Resolved:** no 2FA for admins (Ahmed, 2026-12-18) | Mitigations in `ARCHITECTURE.md` security section; `009` builds the two that are missing: Turnstile and the sessions list |
