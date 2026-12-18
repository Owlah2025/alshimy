# Design reference — the approved prototype

This folder is the **visual contract** for alshimy.com. Ahmed reviewed and approved this prototype
on 2026-12-18. Built screens must look like it: same layout, colours, type, spacing, corners, icons,
copy and states. `docs/product/DESIGN_SYSTEM.md` holds the tokens and component rules; this folder
holds the screens.

- **Live prototype** (clickable, with light/dark and state tweaks):
  https://claude.ai/artifact/4Erz4rRyRUTkvQH3zH84y6
- **`prototype/*.dc.html`**: the source of every artboard. Each file is HTML with inline styles, so
  exact values (sizes, colours, gaps, radii, font sizes, copy) can be read directly. The small
  `class Component` script at the bottom of each file holds the sample data and the state logic.
  `canvas.json` lists the artboards, their sizes and their pages.
- **`screens/*.png`**: a picture of each artboard in its default state. Mobile artboards are at 1×
  (390 × 844). Desktop artboards were captured smaller than 1440 px wide, so read sizes from the
  source, not by measuring the picture.
- **`assets/pattern-gold-soft.svg`**: the Islamic pattern tile. In the prototype source it appears
  as `/_blob/bcbf400af6258edead2509b97a4d002d`.

## How to use it when building a screen

1. Find the screen in the table below. Open its picture and its `.dc.html` source.
2. Build it with the design tokens (`DESIGN_SYSTEM.md` §2–§4), never with raw hex values copied from
   the prototype. Every colour in the prototype maps to a token.
3. Copy the Arabic copy exactly. Text in square brackets, such as `[نص رد الشيخ كما نُشر]`, is a
   placeholder for real content from the sheikh: render the real content, never invent it.
4. Sample data in the prototype (names, numbers, dates, lesson titles) is illustrative. Real pages
   show real data; test fixtures may reuse the sample data so pages can be compared with the pictures.
5. Check the result against the picture at 390 px (mobile) and 1440 px (desktop), in light and dark,
   and attach the screenshots to the review (see the constitution, principle II).

If something you need is not in the prototype (an empty state, an error, a screen size in between),
follow `DESIGN_SYSTEM.md` and the nearest drawn pattern, and list it in the review as a design
decision for Ahmed to see.

## Screens

| Artboard (`prototype/`) | Screen | Route | PRD | States in the prototype |
|---|---|---|---|---|
| `Main` | Home, mobile | `/` | §4.1 | `liveNow` tweak: live hero vs promo |
| `HomeDesktop` | Home, desktop | `/` | §4.1 | `liveNow` tweak |
| `Menu` | Menu (drawer) | — | — | dark-mode toggle, admin link |
| `Series` | Series and standalone items | `/series`, `/lectures` | §4.2, §4.5 | tabs, علم filter chips |
| `SeriesDetail` | Series page | `/series/{slug}` | §4.3 | completed series with ijazah, exam card, order flip |
| `Lesson` | Lesson, mobile | `/series/{slug}/{number}` | §4.4 | video / audio-only tabs, speed, mark done |
| `LessonDesktop` | Lesson, desktop | `/series/{slug}/{number}` | §4.4 | lesson list beside the player |
| `Search` | Search | `/search` | §4.13 | grouped results |
| `Ask` | Ask the sheikh | `/ask` | §4.6 | `limitReached` tweak, channel choice, similar answers |
| `Track` | Track a question | `/ask/track/{token}` | §4.7 | `answered` tweak, voice answer |
| `QA` | Public Q&A | `/qa` | §4.8 | accordion, علم chips |
| `Exam` | Exam → result → ijazah request | `/exams/{seriesSlug}` | §4.9 | intro, taking (choice and essay), pending grading, result, requested; `essaysGraded` tweak |
| `Account` | My account | `/me` | §4.10 | award statuses |
| `Schedule` | Schedule | `/schedule` | §4.11 | cancelled lesson notice |
| `About` | About the sheikh | `/about` | §4.12 | — |
| `Auth` | Sign up · log in | `/auth/signup`, `/auth/login` | §4.15 | triple-name validation, code step, done |
| `Reset` | Password reset | `/auth/reset` | §4.15 | email → code → new password → done |
| `Verify` | Verify an award | `/verify/{code}` | §4.14 | `revoked` tweak |
| `Admin` | Admin on mobile: questions, ijazah, live | `/admin` (mobile) | §5.3–5.6 | tabs, answer composer, intake switch |
| `AdminSidebar` | Admin sidebar (component) | — | §5 | `active` prop |
| `AdminDashboard` | Admin dashboard | `/admin` | §5.1 | `liveNow` tweak |
| `AdminContent` | Series and lesson editor | `/admin/series/{id}` | §5.2 | per-lesson source YouTube / R2 / none; processing, ready, failed |
| `AdminImport` | Import a YouTube playlist | `/admin/import` | §5.2 | settings, sync switch, done banner |
| `AdminExam` | Exam builder | `/admin/exams/{id}` | §5.5 | MCQ, true/false, essay editors; publish |
| `AdminGrading` | Essay grading queue | `/admin/grading` | §5.5 | score picker, release |
| `AdminTemplates` | Certificate and ijazah templates | `/admin/templates` | §5.6 | ijazah / certificate tabs, field highlight |
| `AdminSettings` | Site settings | `/admin/settings` | §5.7 | tabs; admins list (max 4) |
| `Tokens` | Design system page | — | — | colours, type, radii, icons, components |
| `NavBar` | Bottom navigation (component) | — | — | `active` prop |
| `MiniPlayer` | Sticky mini audio player (component) | — | — | playing / paused |

Admin routes under `/admin` are proposals; the spec that builds each screen fixes them.
