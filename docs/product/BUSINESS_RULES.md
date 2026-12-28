# BUSINESS_RULES — alshimy.com

> Status: Draft v0.1 · 2026-12-18 · Owner: Ahmed
> Every rule has a stable ID (`BR-X#`). Code, tests and tickets reference these IDs.
> Tags: **[DECIDED]** = confirmed by Ahmed · **[PROPOSAL]** = suggested default · **[ASSUMPTION OQ-n]** = see `PRD.md §9`.

---

## G — General

- **BR-G1** [DECIDED] UI is Arabic only, RTL.
- **BR-G2** [DECIDED] All content is free and public. No login is needed to watch, listen, download audio, search, or read the public Q&A.
- **BR-G3** [DECIDED] Accounts are needed only for exams, synced progress and awards.
- **BR-G4** [PROPOSAL] Times are stored in UTC. All "day" boundaries (limits, schedule) and displayed times use **Africa/Cairo**.
- **BR-G5** [PROPOSAL] Content, questions and awards are soft-deleted (Gradex pattern). Hard delete is admin-only.
- **BR-G6** [PROPOSAL] Every admin action on content, questions, exams, awards, users and settings is written to the audit log.
- **BR-G7** [DECIDED] The site is single-tenant. Sheikh identity (names, logo, colors, links, channel IDs) comes from settings, never from code.

## C — Content

- **BR-C1** [PROPOSAL] Content kinds:
  - **Series (سلسلة)** — contains ordered **lessons (دروس)**.
  - **Standalone item (مادة مفردة)** — has a type from an admin-editable list, default `محاضرة`, `موعظة`, `خطبة` [ASSUMPTION OQ-8].
- **BR-C2** [PROPOSAL] Every series and standalone item belongs to exactly one **علم** (category).
- **BR-C3** [DECIDED] A lesson or item can be **video + audio** or **audio only**.
  - It has a video source ∈ {`youtube`, `r2`, `none`}, an optional audio file (MP3 on R2) and optional PDF attachments.
  - Publishing requires at least one playable medium (video or audio).
- **BR-C4** [DECIDED] **The video source is chosen per lesson.** A series may mix YouTube lessons and R2 lessons.
- **BR-C5** [DECIDED] Player by source:
  - `youtube` → YouTube embedded player.
  - `r2` → the Gradex HLS player.
- **BR-C6** [DECIDED] R2 media is **public** — no signed playback URLs and no download prevention.
  - Audio has a download button.
  - Video download is not offered in MVP (HLS is segmented) [PROPOSAL].
- **BR-C7** [PROPOSAL] When an R2 video finishes processing, an audio-only MP3 is made automatically. It belongs to its video, and comes, changes and goes with it.
  - An audio file that was uploaded manually is always the one that visitors hear and download. When it is removed, the video's own sound is there again.
- **BR-C8** [DECIDED] YouTube content is never copied into R2 automatically (no ripping). Audio for YouTube lessons is uploaded separately.
- **BR-C9** [PROPOSAL] Lessons have an integer `number`, unique within the series and editable. Display order follows `number`.
- **BR-C10** [PROPOSAL] Series status: **جارية** (ongoing) or **مكتملة** (completed).
  - Only an admin can set it.
  - Ongoing series show the "متجدد" badge and a last-updated date (the newest published lesson's date).
- **BR-C11** [PROPOSAL] Publish states: `draft` · `published` · `hidden`.
  - `hidden` items are not listed and return 404 to the public.
  - `hidden` keeps a `hidden_reason` (`manual`, `removed_from_youtube`).
- **BR-C12** [PROPOSAL] The lesson date is the recording/publish date. Imports use YouTube's publish date; it is editable.

## Y — YouTube import and sync

- **BR-Y1** [DECIDED] A series can be created by importing a whole **YouTube playlist**.
  - One lesson is created per public, embeddable video, numbered by playlist order.
  - Private, deleted or non-embeddable videos are skipped and listed in the import report.
- **BR-Y2** [DECIDED] **Auto-sync** is on by default for imported series.
  - New videos added to the playlist appear as **new published lessons** with the next number.
  - Admins can edit or hide them afterwards.
  - Sync interval: every 30 minutes [PROPOSAL].
- **BR-Y3** [PROPOSAL] If a video leaves the playlist or becomes private or deleted, its lesson is **hidden, never deleted** (`hidden_reason = removed_from_youtube`) and flagged on the dashboard. If the video returns, an admin can unhide the lesson.
  - Until the dashboard exists (`006`), the flags are shown in السلاسل والدروس, on the series and on the lesson [DECIDED 2026-12-23, 004 Q13].
  - The daily check hides at most **3** lessons and lectures a day by itself. When more are missing it hides none, and an admin is asked first [DECIDED 2026-12-23; Ahmed agreed to a limit and left the number to the builder].
- **BR-Y4** [DECIDED 2026-12-23] Metadata (title, description, date) follows YouTube **until an admin edits it on the site**; from then on the admin's text stays. Local edits always win. The length of a video always follows YouTube (004 Q1).
  - Reason: YouTube's developer policies ask that stored data be refreshed or deleted after 30 days. An earlier version of this proposal copied the metadata once and never pulled a later edit.
  - A lesson hidden by `BR-Y3` keeps its title.
- **BR-Y5** [DECIDED] Sync never changes series status. **"مكتملة" is set manually** by an admin. Sync never renumbers or reorders existing lessons.
- **BR-Y6** [PROPOSAL] Admins may add manual lessons (R2 upload or a single YouTube URL) to a synced series. Sync numbering continues from the current maximum number.
- **BR-Y7** [PROPOSAL] Sync can be turned off per series. Turning it off keeps all existing lessons.
- **BR-Y8** [PROPOSAL] Total YouTube API usage stays under 50% of the daily quota (budget in `ARCHITECTURE.md §5.1`).

## L — Live and hero

- **BR-L1** [DECIDED + PROPOSAL order] Hero state, first match wins:
  1. **Manual live override** active.
  2. **Auto-detected YouTube live** on the sheikh's channel.
  3. **Active promo** (newest active one).
  4. **Fallback promo:** the most recently updated ongoing series.
- **BR-L2** [DECIDED] YouTube lives are detected **automatically**.
  - The channel is checked every 60–120 s.
  - The hero shows the live within about 2 minutes of start, and returns to the promo within about 2 minutes of end.
- **BR-L3** [DECIDED] **Facebook, Telegram or other platforms** go up via the **manual override**: an admin chooses the platform, paste the URL, add an optional title → **ابدأ**; **أوقف** removes it.
  - Overrides auto-expire after 6 hours if not stopped [PROPOSAL].
- **BR-L4** [PROPOSAL] Rendering:
  - **YouTube** → embedded player.
  - **Facebook** → embedded video player if the video is public, otherwise a link card.
  - **Telegram / other** → a card ("الشيخ الشيمي مباشر الآن على تليجرام") with an open button.
- **BR-L5** [DECIDED] The live badge reads **"{sheikh_display_name} مباشر الآن"**, default "الشيخ الشيمي مباشر الآن".
- **BR-L6** [PROPOSAL] A finished live recording is not added to any series automatically, unless it lands in a synced playlist (then `BR-Y2` applies).
- **BR-L7** [PROPOSAL] Promo fields: image, title, subtitle, CTA URL, button text (empty means "التفاصيل"), active from/to. Only one is shown at a time.

## A — Accounts and identity

- **BR-A1** [DECIDED] Signup: **full name (الاسم الثلاثي)**, email, password.
  - The email is verified with a **6-digit code** before the account becomes active.
  - Code validity 10 min, max 5 tries, resend after 60 s [PROPOSAL].
  - [PROPOSAL, 007] The account is made **by the code**, with the name and the password of the form this code was sent for.
    Before that nothing is stored but the form, for less than 24 hours. Whoever fills in the form for somebody else's address
    gets nothing by it, and the owner of the address loses nothing.
  - [ACCEPTED 2026-12-25, 007 Q9] In 24 hours: 6 codes for one address, 4 of them asked for from one network, and 30 from one
    network to all addresses. Sign-up and a new password are counted apart for the address and together for the network.
- **BR-A2** [DECIDED + PROPOSAL validation] The full name is exactly what appears on certificates and ijazahs.
  - Validation: **at least three words**, Arabic letters and spaces only, 6–60 characters.
  - The form warns: "الاسم ده هو اللي هيتكتب في الشهادة أو الإجازة". [DECIDED 2026-12-28] Not before `008` opens.
- **BR-A3** [PROPOSAL] **Name lock:** students may edit their name until their first award request or issue.
  - After that, only an admin can change it (audit-logged).
  - `007` builds the lock and the refusal; `008` sets the lock, because there is no award before it.
  - An account whose name is shorter than `BR-A2` allows is asked for the full name before its first exam, not when signing in.
  - Issued awards keep the name snapshot they were issued with.
- **BR-A4** [DECIDED 2026-12-18] Password reset uses a 6-digit email code.
  - **Settled by `007`** (open since 2026-12-22): an account whose email was never proved does not exist any more, because the
    code makes the account (`BR-A1`). So nobody can register somebody else's address first. Every answer is the same whether or
    not there is an account: an address that cannot get a code is asked for one all the same, with the same tries and the same
    limits, and the page tells everybody what to do in either case.
  - [ACCEPTED 2026-12-25, 007 Q9] The code for a new password allows **3 tries**, not 5: it opens an account that exists.
  - After the code the new password must be set within 15 minutes. All devices are signed out, and nobody is signed in by it.
- **BR-A5** [PROPOSAL] Students may link Telegram from their profile (bot deep link) to receive notifications.
  - The link works once, for ten minutes, in a private chat only. The student can disconnect at any time. When Telegram refuses a
    message because the bot was blocked, the connection ends and the profile says so (007).
- **BR-A6** [DECIDED] **Two account types only: `admin` and `student`.**
  - An admin is the sheikh, a supervisor acting for him, or Ahmed. All admins have the **same full permissions**.
  - **Max 4 admins:** Ahmed alone until handover, then 3 more emails.
  - [PROPOSAL] An existing admin adds an email to the admin list. That person signs up with the normal code flow, unless they already have a student account.
  - [DECIDED 2026-12-22] **A password chosen before the mailbox was proved never becomes an admin's password.** After being listed, the new admin sets a new password from the code emailed to them ("forgot password"), and only then do the admin rights start. Entering the sign-up code, signing in, or being added with a verified account gives no rights by itself: somebody else may have registered the address first.
  - [PROPOSAL] Any admin can remove another admin, but the last admin can't be removed. Every change is audit-logged.
- **BR-A7** [DECIDED 2026-12-22] **An email address with any character outside ASCII is refused**, before it is lowercased.
  - It holds for sign-up, sign-in, the verification code, «نسيت كلمة المرور», adding an admin, and the first admin.
  - Why: some letters, such as `İ` (U+0130) and the Kelvin sign (U+212A), lowercase to an ordinary `i` or `k`. A look-alike address would then share another person's account while its mail went elsewhere, which could lock out an admin or hand over the account.
  - **An address the email sender would refuse is refused too** (added 2026-12-22), and so is one with a NUL byte. Examples: `<name@example.com>`, `name@example.com.`, two `@` signs, a comma. No mail could ever reach it, so its account could never become active.
  - **Invisible direction marks at the start and end of the address are dropped** (added 2026-12-22), like spaces. They come along when an address is copied from Arabic text. Inside the address they are refused like any other character outside ASCII.
  - Sign-up, asking for a verification code, and adding an admin say in Arabic why the address is refused. Sign-in and «نسيت كلمة المرور» answer as they do for an address nobody has.

## Q — Questions (اسأل الشيخ)

- **BR-Q1** [DECIDED] **No account needed.** Email is required.
  - Optional: name (never published), علم.
  - The question text is 15–1,500 chars [PROPOSAL].
- **BR-Q2** [DECIDED] The email is **not** verified at submission (codes are sent only at account signup). The **tracking link** (`BR-Q8`) is therefore the guaranteed way to see the answer.
- **BR-Q3** [DECIDED] **Daily limit: max 2 separate questions per email per Cairo calendar day** (00:00–23:59 Africa/Cairo).
  - A 3rd submission is blocked with: "وصلت للحد اليومي (سؤالين). تقدر تبعت سؤالك بكرة إن شاء الله."
  - Emails are normalized before counting: lowercase, trimmed, `+tag` removed; dots removed for gmail.com [PROPOSAL].
- **BR-Q4** [PROPOSAL] Anti-abuse: Cloudflare Turnstile required; max **20** questions per IP per day (5 until `006`: phones in Egypt share one address among many people, and 5 would refuse the sixth of them; 006 Q5); links in the question text are shown as plain text.
- **BR-Q5** [PROPOSAL] One question per submission (stated on the form).
- **BR-Q6** [PROPOSAL] **Intake toggle:** an admin can close intake with a custom message. Tracking pages keep working.
- **BR-Q7** [DECIDED] The asker chooses the delivery channel: **email** or **the Al-Shimi Telegram bot**.
  - Telegram requires the asker to press **Start** in the bot via the deep link (a bot can't message someone first).
  - If Telegram is still not linked when the answer is sent, the answer goes **by email** instead [PROPOSAL].
- **BR-Q8** [DECIDED] Every question gets an unguessable **tracking link** and a short code (e.g., `Q-7K3M9`), shown right after submission. The tracking page shows status and answer, never the email.
- **BR-Q9** [PROPOSAL] Statuses:
  - `received` (تم الاستلام) → `in_progress` (قيد الإجابة; an admin opened a draft) → `answered` (تمت الإجابة).
  - Or `closed` (أُغلق) with a reason: مكرر / خارج الاختصاص / غير واضح.
- **BR-Q10** [PROPOSAL] While the asker types, similar **published** Q&As are suggested. This never blocks submission.

## N — Answers and publication

- **BR-N1** [DECIDED] Questions are answered by an **admin** (the sheikh or a supervisor acting for him). The answering admin is recorded in the audit log and not shown publicly [PROPOSAL].
- **BR-N2** [DECIDED] An answer is any combination of: **text**, **voice recording**, **link to an existing lesson** (with an optional mm:ss timestamp). At least one is required.
- **BR-N3** [DECIDED] For each question, the answering admin chooses: **خاص** (private — only the asker sees it) or **قابل للنشر** (publishable).
- **BR-N4** [DECIDED] A Q&A appears in the public section **only if** it was marked publishable when answered **and** an admin published it (a separate curation step; it can be the same admin).
  - Before publishing, admins may edit the **question wording** (clarity, anonymity) and set the علم.
  - The answer itself is never edited during curation (only via `BR-N7`).
- **BR-N5** [DECIDED] The asker's name and email are never public.
- **BR-N6** [PROPOSAL] Delivery happens once, on send, to the chosen channel. Delivery status is stored.
  - Failed sends retry 3 times with backoff.
  - If the email provider's daily cap is reached, answer emails queue for the next day; signup and reset codes have priority.
- **BR-N7** [PROPOSAL] An admin may edit a sent answer. Re-delivery is optional (checkbox).
  - Until the admin confirms the change, the asker and the visitors have the answer as it was sent.
  - When the answer was published, the change takes it from the site. It waits in the queue until an admin has read the new text and publishes it again, under the same address (006 Q9).
- **BR-N8** [PROPOSAL] Voice answers:
  - Maximum 10 minutes, stored in R2.
  - Sent as a **voice message** on Telegram.
  - In email, the answer is a link to the tracking page (no attachments).

## E — Exams

- **BR-E1** [DECIDED] Exams are **optional** for students. At most one exam per series (MVP). There are no exams on standalone items.
- **BR-E2** [DECIDED + PROPOSAL] An exam is open when the series is **مكتملة** and the exam is **published**.
- **BR-E3** [DECIDED] Any student with a verified account may take it.
- **BR-E4** [DECIDED] Settings are set per exam by an admin:
  - **duration in minutes** (required, no fixed default)
  - **max attempts** (≥ 1)
  - pass mark % (default 60 [PROPOSAL])
  - shuffle questions/options (default on [PROPOSAL])
  - reveal policy (`BR-E9`)
- **BR-E5** [DECIDED 2026-12-18 + PROPOSAL] Question types:
  - **MCQ** with one correct answer (2–6 options) and **true/false**: graded automatically, 1 point each, optional explanation.
  - **Essay (مقالي)** [DECIDED]: graded by an admin. The admin sets the points per question (default 5 [DECIDED 2026-12-18]), a max answer length (default 1,500 characters [PROPOSAL]) and private **model-answer notes** that only graders see.
  - An exam may mix all three types.
- **BR-E6** [PROPOSAL] **Server-enforced timer:** `deadline = started_at + duration`.
  - Answers autosave.
  - After the deadline (+30 s grace), the attempt is auto-submitted with the saved answers.
  - No clock of a device decides anything. The 30 seconds are for answers that are on their way; the page itself stops at the
    end (007).
- **BR-E7** [PROPOSAL] An attempt counts once started. Leaving the page doesn't pause the timer.
- **BR-E8** [PROPOSAL] Score = points earned ÷ total points, in %.
  - Without essay questions, the attempt is graded on submit.
  - With essay questions, the attempt becomes **`pending_grading`** on submit. The student sees the auto-graded part only; the final score, pass/fail and award eligibility exist only after grading (`BR-E11`).
  - The **best graded attempt** decides pass status and award eligibility.
- **BR-E9** [DECIDED + ASSUMPTION OQ-6] Students **see the correct answers** (and explanations) after submitting. For essay questions they see their points and the grader's comment, never the model-answer notes. With multiple attempts the default is to reveal **after the student passes or uses the last attempt**; a per-exam setting can reveal after every attempt.
- **BR-E10** [PROPOSAL] Once an exam has attempts, only typo fixes edit it in place. Structural changes (add/remove a question, change a correct answer, change an essay's points) create a new exam version; old attempts keep their scores.
  - When only wording changed, the admin chooses «تصليح كتابة» or a new version, because no program can tell a correction from
    another meaning. A corrected text also shows in old attempts; their points do not move (007).
  - Settings (duration, attempts, pass mark, shuffle, right answers) are no part of a version. They hold from the next start on.
- **BR-E11** [PROPOSAL] **Grading essay answers:**
  - Any admin can grade. Each essay answer gets a whole-number score from 0 to its points, and an optional comment shown to the student.
  - The result is released only when every essay answer in the attempt has a score and the admin presses **"اعتماد النتيجة"**.
  - The release shows in `/me` and goes to Telegram if linked (`BR-T1`: no email; decided 2026-12-18).
  - The grader and time are stored and audit-logged. The student does not see who graded [ACCEPTED 2026-12-25, 007 Q11].
  - An essay without an answer has 0 chosen beforehand; the admin still releases [ACCEPTED 2026-12-25, 007 Q15].
  - Nobody grades, releases, takes back or deletes an attempt of their own.
  - After a release was taken back, the attempt waits for grading again (`BR-E12`), and the exam does not count as passed by it.
  - An admin can reopen a graded attempt for regrading only while no award was issued from it; otherwise revoke the award first (`BR-W10`).
- **BR-E12** [DECIDED 2026-12-18] While an attempt is `pending_grading`, the student can't start another attempt. The timer rules (`BR-E6`) apply to essay answers too; they autosave.

## W — Awards: certificate (شهادة) and ijazah (إجازة)

[DECIDED 2026-12-28] All of this comes with `008`, after the launch. Until then only the admin panel names the award of a series.

- **BR-W1** [DECIDED] An admin sets the award type per series: **none / شهادة / إجازة**.
- **BR-W2** [DECIDED] Eligibility: passing the series exam (best **graded** attempt ≥ pass mark).
- **BR-W3** [DECIDED] **Certificate:** issued **automatically** on first pass when the admin set the series award type to شهادة, and downloadable at once. For exams with essay questions, "first pass" is the moment an admin releases a passing graded attempt.
- **BR-W4** [DECIDED] **Ijazah request:**
  - After passing, the student presses **"اطلب الإجازة"** and confirms their full name.
  - The request becomes `pending` (قيد المراجعة) and enters the admins' ijazah queue, showing name, series, best score, attempts and date.
- **BR-W5** [DECIDED 2026-12-18] **An admin approves or rejects every ijazah request individually, by name.** There is no bulk approval and no auto-approval.
  - Rejection may include a note shown to the student.
  - A rejected student can't re-request unless an admin reopens the request [PROPOSAL].
- **BR-W6** [DECIDED + PROPOSAL fields] On approval the ijazah is issued with:
  - a unique **serial** (e.g., `ALS-IJ-2027-000123`)
  - issue date
  - the **sheikh's electronic signature** (from the template)
  - the template version
  - the student's name snapshot
- **BR-W7** [DECIDED] **"اطبع الإجازة" / "اطبع الشهادة"** generates a **PDF** from the template with the student's full name and **downloads it to the device**. Re-printing gives identical content (same serial and date).
- **BR-W8** [DECIDED] Templates are **uploaded by Ahmed with the server setup**. There is one active certificate template and one active ijazah template site-wide (per-series templates are P2).
  - Uploading a new template version doesn't change already-issued awards; they render with the version recorded at issue.
  - Template format [ASSUMPTION OQ-7].
- **BR-W9** [PROPOSAL] Every award PDF carries a QR code and link to `/verify/{code}`. That page shows name, award type, series, issue date and status.
- **BR-W10** [PROPOSAL] An admin can **revoke** an award (reason required). The verify page then shows it as revoked.
- **BR-W11** [ASSUMPTION OQ-10] Ijazah decisions are shown in `/me` and sent via Telegram if the student linked it. No email.
- **BR-W12** [PROPOSAL] The signature image is stored privately and used only server-side when rendering PDFs.

## R — Roles and permissions

| Capability | Admin (max 4) | Student | Guest |
|---|:-:|:-:|:-:|
| Browse, watch, listen, download audio, search, read Q&A | ✓ | ✓ | ✓ |
| Ask a question (email) | ✓ | ✓ | ✓ |
| Take exams, sync progress, request/print awards | — | ✓ | — |
| Manage categories, series, lessons, standalone items, uploads | ✓ | — | — |
| YouTube import / sync settings | ✓ | — | — |
| Live override, promos, schedule, about | ✓ | — | — |
| **Answer questions**, close questions, intake toggle | ✓ | — | — |
| Curate & publish Q&A | ✓ | — | — |
| Build exams, exam settings | ✓ | — | — |
| **Grade essay answers**, release results | ✓ | — | — |
| **Approve / reject ijazah** (by name, one at a time) | ✓ | — | — |
| Award templates, series award type, revoke awards | ✓ | — | — |
| Users, edit a locked name, admins list, site settings, audit log | ✓ | — | — |

All admins are equal (`BR-A6`). The audit log records which admin did what.

## T — Notifications and channels

- **BR-T1** [DECIDED] **Email is used only for:**
  1. the signup verification code
  2. question answers
  3. the password reset code [DECIDED 2026-12-18]

  No newsletters or marketing.
- **BR-T2** [DECIDED] The **Telegram bot** (name TBD) delivers question answers, and ijazah decisions and graded exam results if linked [ASSUMPTION OQ-10]. Broadcasts are P2.
- **BR-T3** [PROPOSAL] The sender is `no-reply@alshimy.com`. Every answer email contains the tracking link.
- **BR-T4** [PROPOSAL] Email priority under a daily cap: verification/reset codes first, then answers (queued to the next day if the cap is reached).

## D — Data retention and privacy

- **BR-D1** [ASSUMPTION OQ-13] Asker email and name are deleted 180 days after the question is answered or closed. The question text and answer remain, anonymous.
  - The chat with the bot goes with them. A question that still waits keeps its details, because the answer could not be delivered without them, and «الخصوصية» says so (006 Q1).
  - What counts the questions of a day holds a keyed hash of the address and of the network, for two days.
- **BR-D2** [PROPOSAL] Students can request account deletion. Issued awards stay in the registry (name, serial, series) so verification keeps working; other personal data is removed.
  - [ACCEPTED 2026-12-25, 007 Q2] The student deletes the account alone, at once, with the password, and without a way back: name,
    email, listening, Telegram, attempts and results. An admin can do the same for a student. The address can be used for a new
    account at once. An account that nobody uses stays until its owner deletes it.
  - What stays: encrypted backups for up to 8 weeks, the encrypted address of a code for up to 7 days, and lines without a name
    in the audit log. **One exception:** the address of somebody who was ever on the list of admins stays in the audit log,
    because who gave the rights to whom must stay readable. «الخصوصية» says all of this.
- **BR-D3** [PROPOSAL] No ad-based third-party analytics. Simple server-side play and view counters only.
