# DESIGN_SYSTEM — alshimy.com

> Status: v0.1 · 2026-12-18 · Owner: Ahmed
> Visual reference and clickable prototype: https://claude.ai/artifact/4Erz4rRyRUTkvQH3zH84y6 (page "الديزاين سيستم" + 14 screens)
> Base: the Gradex design system (`owlah-studio/docs/design-system/`, `frontend/tailwind.config.ts`, `frontend/src/app/globals.css`).
> Rule of thumb: **keep Gradex's structure; change only palette, display font, radius and button shape.**

---

## 1. What we keep from Gradex vs. what changes

| Area | Gradex | alshimy.com |
|---|---|---|
| Token model | shadcn semantic tokens as HSL channels in `globals.css` (`:root` + `.dark`), raw brand ramp in Tailwind (`gx.*`) | **Same model.** Brand ramp renamed `sh.*` |
| Theme switching | `next-themes`, `darkMode: "class"` | Same — **light + dark from day one** |
| Spacing | 4px grid, container 1200px | Same |
| Shadows | Navy-tinted | Same idea, tinted with `rgba(19,38,61,…)` |
| Motion | 120 / 200 / 320ms, `cubic-bezier(0.16,1,0.3,1)`, reduced-motion respected | Same |
| Icons | `lucide-react`, outline | Same, stroke **1.75** |
| Video player | hls.js, the browser's own on Apple devices | Same (for our own films, unprotected — `BR-C6`), with the controls of `AudioPlayer` under the picture (005) |
| `--primary` | blue-600 `#1E4ED8` | **navy-700 `#1F3B5C`** |
| Brand accent | orange `#FF7E4D` (one per view) | **gold `#B8935A`** (one per view) |
| `--background` | slate `#F8FAFC` | **ivory `#F6F4EF`** |
| Display font | Alexandria | **Amiri** |
| Body font | IBM Plex Sans Arabic | Same |
| Radius scale | 6 / 10 / 16 / 24 / pill | **6 / 8 / 12 / 20 / pill** |
| Button shape | pill | **8px** |
| Language | AR + EN | **Arabic only**, RTL |
| Numerals | Western 0–9 | Same |

## 2. Color tokens

### 2.1 Brand ramp (`tailwind.config.ts` → `colors.sh`)

| Token | Hex | Use |
|---|---|---|
| `sh.navy-900` | `#13263D` | Hero/footer bands, headings, mini-player |
| `sh.navy-700` | `#1F3B5C` | Primary actions, active nav, links |
| `sh.navy-50` | `#EEF2F7` | Icon tiles, category chips, selected options |
| `sh.gold-500` | `#B8935A` | The one accent CTA per view, borders, progress fill — **never body text on light** |
| `sh.gold-300` | `#D9C29A` | Gold text on navy |
| `sh.gold-50` | `#F7F0E4` | Notice/CTA tint |
| `sh.gold-700` | `#7A5E33` | Gold as text on light surfaces |
| `sh.ivory` | `#F6F4EF` | Page |
| `sh.sand-200` | `#E6E0D4` | Hairline borders |
| `sh.sand-300` | `#D5CDBD` | Input borders |
| `sh.ink-900` | `#1A2230` | Body text |
| `sh.ink-600` | `#4E5868` | Secondary text |
| `sh.ink-500` | `#5F6876` | Muted text, captions |
| `sh.success` / `sh.success-soft` | `#17603B` / `#E7F4EC` | Completed, approved |
| `sh.live` | `#B42318` | Live badge, destructive |

### 2.2 Semantic tokens (`globals.css`)

```css
@layer base {
  :root {
    --background: 43 28% 95%;          /* ivory #F6F4EF */
    --foreground: 218 30% 15%;         /* ink #1A2230 */
    --card: 0 0% 100%;
    --card-foreground: 218 30% 15%;
    --popover: 0 0% 100%;
    --popover-foreground: 218 30% 15%;
    --primary: 212 50% 24%;            /* navy-700 #1F3B5C — white text 11.4:1 */
    --primary-foreground: 0 0% 100%;
    --secondary: 41 30% 89%;           /* #ECE7DC segmented-control track */
    --secondary-foreground: 213 53% 16%;
    --muted: 41 30% 89%;
    --muted-foreground: 217 11% 42%;   /* #5F6876 — 5.1:1 on page, 5.6:1 on card */
    --accent: 213 36% 95%;             /* shadcn hover tint, navy-50 */
    --accent-foreground: 213 53% 16%;
    --destructive: 4 76% 40%;          /* #B42318 */
    --destructive-foreground: 0 0% 100%;
    --border: 40 26% 87%;              /* #E6E0D4 */
    --input: 40 22% 79%;               /* #D5CDBD */
    --ring: 212 50% 24%;
    --radius: 0.5rem;                  /* 8px */
  }

  .dark {
    --background: 218 46% 10%;         /* #0E1726 */
    --foreground: 214 26% 95%;         /* #EEF1F5 */
    --card: 218 45% 16%;               /* #16233A */
    --card-foreground: 214 26% 95%;
    --popover: 218 45% 16%;
    --popover-foreground: 214 26% 95%;
    --primary: 38 47% 60%;             /* gold #C9A66B — in dark, primary turns gold */
    --primary-foreground: 213 53% 16%; /* navy text on gold, 6.7:1 */
    --secondary: 218 41% 20%;          /* #1E2D47 */
    --secondary-foreground: 214 26% 95%;
    --muted: 218 41% 20%;
    --muted-foreground: 216 18% 73%;   /* #AEB8C7 — 7.9:1 on card */
    --accent: 218 41% 20%;
    --accent-foreground: 214 26% 95%;
    --destructive: 6 81% 69%;          /* #F07A6E */
    --destructive-foreground: 213 53% 16%;
    --border: 218 34% 23%;             /* #27364F */
    --input: 218 34% 23%;
    --ring: 38 47% 60%;
  }
}
```

Every text/background pair used in the prototype was checked against WCAG AA (4.5:1). The lowest is `#5F6876` on ivory at 5.1:1.

## 3. Typography

Loaded with `next/font/google` in `layout.tsx` (Gradex pattern):

| Role | Font | Size / line-height | Weight |
|---|---|---|---|
| Display (hero) | Amiri | 40 / 1.45 (32 on phones) | 700 |
| H1 | Amiri | 32 / 1.35 | 700 |
| H2 (section) | Amiri | 22 / 1.4 | 700 |
| Title (row/card) | IBM Plex Sans Arabic | 16 / 1.6 | 600 |
| Body | IBM Plex Sans Arabic | 16 / 1.8 | 400 |
| Small | IBM Plex Sans Arabic | 14 / 1.7 | 400–500 |
| Caption | IBM Plex Sans Arabic | 12–13 | 400 |

- Arabic needs generous line-height: never below 1.6 for body text.
- Amiri is for headings and names (ijazah, series titles) only, never for UI controls.
- Drop Alexandria. Drop IBM Plex Mono unless it is needed later.
- **Loading** [DECIDED 2026-12-19]: load only the weights in the table, Amiri 700 and IBM Plex Sans Arabic 400/500/600, Arabic subset only. Preload only what is above the fold (both families are, in the header and the first heading). No other weight is used, so `font-bold` is for Amiri headings only and controls use 600 at most.

## 4. Shape, spacing, elevation

- **Radius:** `sm 6` (badges) · `md 8` (buttons, inputs, chips inside forms) · `lg 12` (cards, list groups) · `xl 20` (hero panels, sheets) · `pill` (filter chips, live badge, toggles).
- **Spacing:** 4px grid. Phone screen padding 16; card padding 12–16; section gap 20–24.
- **Touch targets:** ≥ 44px. The bottom nav is 64px; the mini-player is 64px.
- **Shadows:** almost none. Cards use 1px `--border`. Keep Gradex `shadow-md` only for popovers/sheets.

## 5. Islamic pattern

- An 8-point star (two overlapping squares), tiled 56×56. Gold `#C9A66B` stroke, 1px, **14% opacity**, on `sh.navy-900`.
- **Only** on the home hero, the footer, the series cover/header and the About header [DECIDED: hero and footer; series covers are hero-like].
- Never behind body text on light surfaces.
- Ship it as `/public/pattern-star.svg`; use it as `background-image` + `background-size: 56px`.

## 6. Icons (lucide-react, stroke 1.75)

`House` · `BookOpen` · `MessageCircleQuestion` · `Search` · `Menu` · `Headphones` · `Radio` · `Play` / `Pause` · `RotateCcw` / `RotateCw` (±15s) · `Download` · `Share2` · `Mic` · `Send` · `Link` · `Award` · `ClipboardCheck` · `Calendar` · `MapPin` · `FileText` · `Moon` · `Lock` · `CircleCheck` · `ExternalLink`.

**Mosque:** recent Lucide versions have a `mosque` icon, but Gradex pins `lucide-react ^0.417.0`. [DECIDED 2026-12-19] Use the prototype's own mosque drawing (the one in the styleguide) everywhere, the menu included. It lives in `components/brand/mosque-icon.ts`, drawn at stroke 1.75 like the Lucide icons. Lucide stays pinned.

**RTL:** "back" chevrons point right; "next" and list-row chevrons point left. Progress bars fill from right to left.

## 7. Components

Reuse Gradex `components/ui/*` and re-skin them through tokens. New components are marked **New**.

| Component | Variants / notes |
|---|---|
| `Button` | `default` (navy), `accent` (gold bg + navy text — **one per view**), `outline`, `ghost`, `destructive`, `onDark` (on navy bands). Shape `rounded-md` (8px), not pill. Sizes as Gradex |
| `Badge` | `ongoing` (متجدد/جارية: gold-50 + gold-700), `completed` (success-soft + success), `live` (red pill + white dot, still), `award` (gold outline), `category` (navy-50 + navy-700), `pending` (قيد المراجعة: gold-50), `quiet` (not in use or closed: secondary), `failed` (the words in the tone of errors) |
| `Card`, `Input`, `Textarea`, `Select`, `Tabs`, `Sheet`, `Accordion`, `ConfirmDialog` | As Gradex, re-tokened. `Tabs` gets a **segmented** style (secondary track + white thumb) for فيديو/صوت فقط and خاص/قابل للنشر |
| **New** `BottomNav` | 4 items: الرئيسية · السلاسل · اسأل الشيخ · بحث; active = navy + 600 weight |
| **New** `MiniPlayer` | Sticky above `BottomNav` on every public page except the page of the lesson it holds [DECIDED 2026-12-22]; navy bar, gold progress line, gold play button; persists across routes (the public layout) |
| **New** `AudioPlayer` | Big play, ±15s, speed (1 → 1.25 → 1.5 → 1.75 → 2 → 0.75), seek bar, Media Session API, resume |
| **New** `VideoPanel` | Our own film: the 16:9 panel with «مشغّل الموقع» and one gold button before the press, nothing loaded until then; after it the picture, and **under it** on the navy band the controls of `AudioPlayer`, the quality and full screen, so that nothing covers the sheikh. On phones one line under them sends to «صوت فقط» for a locked screen. Built in 005 |
| **New** `QualityMenu` | A pill «الجودة: تلقائي» beside the speed, with up to three lines: automatic, 720, 480. The choice stays on the device. Built in 005 |
| **New** `LessonRow` | Status dot (done ✓ / current gold ring / number), title, date · duration · media |
| **New** `SeriesCard` | Pattern cover with Amiri title + status badge; meta row; award label |
| **New** `LiveHero` | The front page's band while there is a stream (`BR-L1`): a 16:9 panel of ours with the badge, and the player of YouTube or Facebook only after the press; or a card with a link (Telegram, others, a video that may not be embedded). Phone: badge, panel, title. Desktop: words beside the panel. Built in 004 |
| **New** `PromoHero` | The same band with an announcement: picture 16:9 or none, title, one line, one gold button. Without a stream and an announcement the band shows the newest ongoing series (003). Built in 004 |
| **New** `HeroSwitch` | Asks every 30 s and changes the band on an open page. It says the change once to screen readers, keeps the reader's place, and never takes away a player that was started. Built in 004 |
| **New** `RadioSegmented`, `SwitchLine` (admin) | The segmented control as a choice in a form, and the switch with its label and one line of help. Built in 004 |
| **New** `VideoReview`, `MissingVideos` (admin) | The box on a lesson whose video is gone, back or closed for embedding, with its two answers; and the question before many lessons of one series are hidden (`BR-Y3`). Tones of `pending`. Built in 004 |
| **New** `OwnVideoField` (admin) | «فيديو مرفوع» in the form of a lesson: the box for a file, then a line for each state (sending, stopped, checking, waiting, preparing, ready, without sound, failed) with a bar where there is a percentage, and only the buttons that help in it. Built in 005 |
| **New** `UploadLine` (admin) | One thin line at the bottom of every admin page while a film is sent: its name, the bar, stop or go on, and a link to the lesson. Built in 005 |
| **New** `VideoBadges` (admin tables) | `Badge` with a word for each state: «مرفوع · جاهز» in the tone of `completed`, on its way in the tone of `category`, one that waits for a person («الرفع واقف», «مرفوع · من غير صوت») in the tone of `pending`, «مرفوع · فشل» in the tone of errors. Always words, never the colour alone. Built in 005 |
| **New** `TrackSteps` | 3-step (تم الاستلام → قيد الإجابة → تمت الإجابة); a closed question ends with «اتقفل». Built in 006 |
| **New** `AnswerPlayer` | The recording of an answer, on the asker's page, in the public Q&A and in the panel: one round navy button, a line that can be moved, and both times. No waveform: it would have to be computed for each recording, and it says nothing that the times do not. Nothing is loaded before the press. It takes the turn from a lesson that plays, and a lesson takes it back. Built in 006 |
| **New** `AnswerCard` | An answer in the gold frame of the Track artboard: the recording, the text and the lesson, whichever there are, always in this order. Built in 006 |
| **New** `QuestionItems` | The published questions of `/qa`, one of them open. The title leads to the question's own page, and the rest of the line opens and closes it. Built in 006 |
| **New** `AnswerEditor` (admin) | Text + record voice + link lesson (+ timestamp) + visibility segmented + send. A draft is kept while it is written, and the line under the text says so. A correction of a sent answer is kept only by its own button. Built in 006 |
| **New** `AnswerRecorder` (admin) | One button of 52px that starts and stops; while it records, the button is red, with the time and how loud it is. Then the recording can be heard, spoken again or taken away, and it goes up meanwhile with a bar and one word for each state. Beside it «اختار ملف صوت». Nothing is ever sent by itself. Built in 006 |
| **New** `InboxTabs`, `QuestionLine` (admin) | The parts of the inbox with their numbers, and one question as a line: its first words, and under them علم, age, the way of the answer, who is answering it, and in red when an answer did not arrive. Built in 006 |
| **New** `PublishForm` (admin) | The words for everybody, which begin empty, and the box that says the answer was read and heard. What may say who asked is shown with its place first. Built in 006 |
| **New** `TodoCards` (admin) | «محتاج منك»: up to four cards with a big number, what it is, and one line about the oldest or the reason. Each is a link. A zero is grey, and without any work one sentence stands there. Built in 006 |
| **New** `ServiceList` (admin) | «حالة الخدمات»: a line for each service with a `Badge` and a sentence, and a bar where a limit exists. A service that nobody set up says «مش متوصل» in `quiet` and is never red. Built in 006 |
| **New** `ActivityList` (admin) | «آخر النشاط»: a dot, a sentence and how long ago, without the name of an asker or a word of a question. Built in 006 |
| **New** `CodeStep` | The code from an email: six boxes that are one field, so the phone offers the code and a screen reader reads one thing. The sixth digit sends by itself once. The page looks the same for an address with an account and for one without. Built in 007 |
| **New** `ExamCard` | The exam of a series in a gold frame: what it asks, how long and from which mark it is passed, for a student one line with where they stand, and one button. On the page of the series, on its lessons and in `/exams`. Built in 007 |
| **New** `PaperView` | An exam while it is taken: one question at a time, above it a mark for each that leads there, below it whether the answer is stored. «محفوظ» stands there only when the server has it. The bottom bar and the small player are away. The preview of the builder is the same component. Built in 007 |
| **New** `TimeLeft` | The time that is left, in a pill of the header. In the last minute red, with another sign beside the colour. Read aloud at 10, 5 and 1 minutes and not each second. Built in 007 |
| **New** `GradedResult`, `WaitingResult` | The percentage in a ring, green or red, always with the verdict in words; the points of both parts; then the right answers when they may be seen, each with a sign, a word for screen readers, the own answer and the right one. While an essay waits: what is known, and nothing that looks like a result. Built in 007 |
| **New** `QuestionList`, `QuestionForm`, `ExamSettings` (admin) | The builder: the list with numbers, one question open below it and saved by its button, and the settings beside them, each saved by itself. What is missing for publishing is a list of links. Built in 007 |
| **New** `GradingDesk`, `EssaySheet` (admin) | What waits, the oldest first, beside the attempt; on a phone one after the other. Points as a row of buttons up to 10, above that a number field. The sum, the verdict and the button stay in view. Built in 007 |
| **New** `IjazahRequestCard` (admin) | Name in Amiri, series · score · attempts · date, approve / reject |
| `EmptyState`, `ErrorState`, `LoadingState`, `ThemeToggle`, `SkipLink` | Keep from Gradex `components/common` |

## 8. Screen inventory (prototype)

| Screen | Prototype artboard | PRD |
|---|---|---|
| Home (live / promo — "liveNow" tweak) | الرئيسية | §4.1 |
| Menu | القائمة | — |
| Series + standalone (tabs, علم filter) | السلاسل والمحاضرات | §4.2, §4.5 |
| Series page + exam card | صفحة السلسلة | §4.3 |
| Lesson (video / audio only, speed, done) | صفحة الدرس | §4.4 |
| Search | البحث | §4.13 |
| Ask the sheikh (daily-limit tweak, channel) | اسأل الشيخ | §4.6 |
| Track question (answered tweak) | متابعة السؤال | §4.7 |
| Public Q&A, and the page of one question, which has no artboard of its own (006, D9) | سؤال وجواب | §4.8 |
| Exam → result → ijazah request; essay questions and the "pending grading" state (`essaysGraded` tweak shows the graded result) | الاختبار والإجازة | §4.9 |
| Account (exams, progress, devices; the awards come with 008) | حسابي | §4.10 |
| Schedule | جدول الدروس | §4.11 |
| About | عن الشيخ | §4.12 |
| Privacy (no artboard of its own) | عن الشيخ | §4.16 |
| Admin: questions · ijazah · live (mobile). The questions are an inbox with tabs and a page for each question (006, D12) | لوحة التحكم | §5.3–5.6 |
| Sign up (triple name, code step) · log in | إنشاء حساب ودخول | §4.15 |
| Verify award (valid / revoked tweak) | التحقق من الإجازة | §4.14 |
| Password reset: email → code → new password | استرجاع كلمة السر | §4.15 |
| Home, desktop (fluid, sticky bottom player) | الرئيسية · ديسكتوب | §4.1 |
| Lesson, desktop (lesson list beside player) | صفحة الدرس · ديسكتوب | §4.4 |
| Admin sidebar (component, `active` prop) | مكوّن: قائمة لوحة التحكم | §5 |
| Admin: dashboard (needs-you cards, last 7 days, activity, service health; `liveNow` tweak). Built in 006; new accounts, essays that wait and submitted exams came with 007 (D26). Ijazahs come with 008 | الرئيسية | §5.1 |
| Admin: import a YouTube playlist | استيراد سلسلة من يوتيوب | §5.2 |
| Admin: series and lesson editor (per-lesson source YouTube / «فيديو مرفوع» / none, processing and failure states). The artboard says "R2"; no screen does (005) | محرر السلسلة والدروس | §5.2 |
| Admin: exam builder (MCQ, true/false, essay with points and private model-answer notes; duration, attempts, pass mark, reveal policy, shuffle) | بناء الاختبار | §5.5 |
| Admin: essay grading queue (0–max score per answer, comment, live total, release) | تصحيح الأسئلة المقالية | §5.5 |
| Admin: certificate and ijazah templates (fields, private signature, PDF test) | قوالب الشهادة والإجازة | §5.6 |
| Admin: settings (general, admins max 4, channels, questions) | الإعدادات | §5.7 |

Pages: the mobile screens are on «الشاشات», tokens and components on «الديزاين سيستم», desktop pages on «ديسكتوب», admin desktop on «لوحة التحكم · ديسكتوب».

Shared conventions settled while drawing:
- Switch: 50×30, on `#1E7A4C`, off `#C9CFD8`, white 24px knob; in RTL the knob sits on the left when on.
  Built as `components/ui/switch.tsx` with these values (001). The Menu artboard draws its dark-mode
  switch smaller (46×28) with a navy track; the menu uses the component above, and the difference is
  listed for Ahmed in `specs/001-foundation-shell/review-notes.md`.
- Segmented control: built as `components/ui/segmented.tsx` on the `--secondary` track with a white
  thumb, as above (001).
- Score picker for essay grading: a row of 40×40 buttons 0…max (`role=radio`); selected = navy fill.
- Award serials: `ALS-IJ-YYYY-NNNNNN` (ijazah), `ALS-CE-YYYY-NNNNNN` (certificate); the QR opens `/verify/{serial}`.
- Admin desktop layout: navy sidebar `flex: 1 1 248px`, content `flex: 999 1 560px`, from 1024px up. Below that, a navy bar as in the Admin artboard, with the sections behind a menu button at the start side (Ahmed, 2026-12-21; before, the sidebar stacked above the content).

Every MVP screen in the PRD now has an artboard. Admin desktop screens not drawn on mobile (grading, exam builder, templates, settings) are desktop-only in MVP; the mobile admin covers questions, ijazah and live.

## 9. Rules

1. One gold CTA per view; everything else navy or secondary.
2. Gold as text on light surfaces is `#7A5E33` only; `#B8935A` is for fills and borders.
3. The pattern lives only on navy bands (see §5).
4. All screens are mobile-first; desktop uses the 1200px container and the same tokens.
5. Placeholder copy for religious content (answers, biography) stays as `[…]` in design and tests until the sheikh
   provides text — never invented. On the published site, an empty section is hidden.
