# Web routes in 003

All public routes are in the `(public)` group, rendered on each request, without a session (FR-039). D-numbers are
the design decisions of the spec.

| Route | Screen | Artboard | Navigation item |
|---|---|---|---|
| `/` | hero, السلاسل الجارية, آخر الدروس, دروس هذا الأسبوع, تصفّح حسب العلم, footer; no اسأل الشيخ card until 006 (Q5) | **Main**, **HomeDesktop** (`liveNow: false`) | الرئيسية |
| `/series?category=&status=&sort=&page=` | المكتبة, tab السلاسل العلمية | **Series**; filters D1, desktop D3 | السلاسل |
| `/series/[slug]?order=&page=` | series page | **SeriesDetail** without the exam card; desktop D3, pages D6 | السلاسل |
| `/series/[slug]/[number]` | lesson page | **Lesson**, **LessonDesktop** without the exam card | السلاسل |
| `/lectures?type=&category=&page=` | المكتبة, tab محاضرات متفرقة | **Series** (second tab); D1 | السلاسل |
| `/lectures/[slug]` | the lesson page without series parts | **Lesson** | السلاسل |
| `/category/[slug]` | علم page | D2 | السلاسل |
| `/schedule` | mosque card (only its filled parts), notices, week | **Schedule**; D13 | none |
| `/about` | about, with the mosque card of the schedule (only its filled parts); no biography section while it is empty | **About**; D13 | none |
| `/search?q=` | search | **Search** without سؤال وجواب | بحث |
| `/sitemap.xml`, `/robots.txt` | | | |

On the home page the ongoing series are 2 below 1024 px and 4 from 1024 px, as drawn; the latest lessons are 5 on both
(Q10). On the desktop lesson page the list beside the player holds the 50 lessons around the current one, with a link to
the whole series.

`/ask`, `/qa`, `/exams`, `/me` keep the "coming soon" page of 001. The links to `/ask` outside the home page stay; whether
they are hidden is decided before any publication that comes before 006 (spec, "Before going online").

## Headers

| Pages | Below 1024 px | From 1024 px |
|---|---|---|
| `/` | site header (001) | desktop header (001) |
| `/series`, `/lectures`, `/category/…`, `/schedule` | menu, page title in Amiri, search (as drawn; the schedule has no search) | desktop header |
| `/search` | title and field, no menu (as drawn) | desktop header |
| `/series/[slug]`, `/about` | pattern band with back (and share) | desktop header, then the band |
| lesson and item pages | back, series name, «الدرس 3 من 42» | desktop header and breadcrumb |

The public layout stops rendering `SiteHeader` for every page; each page gives its own mobile header. `<h1>` is the
page's title in every case. "Back" is a link to the parent page, not the browser's history, so it works for a visitor
who arrived from WhatsApp.

## Player

- `PlayerProvider` wraps the public layout and fills 001's `PlayerSlot` with the small player (**MiniPlayer**; from
  1024 px the bottom bar of **HomeDesktop** with seek bar and speed).
- Hidden on the page of the lesson it holds; shown on another lesson's page (Q15, D11).
- When it is shown the page gets 64 px more bottom padding, so it never covers the end of the page.
- Pressing its title opens the lesson. It has a close button on desktop only; on mobile it goes away when the lesson
  ends or another is marked. *(Design decision, part of D11.)*

## States of every page (D4)

| State | What shows |
|---|---|
| content | the artboard |
| a settings field is empty | its part is left out, never a text in square brackets (FR-040) |
| empty | `EmptyState` with one sentence and one link (no results, no lessons yet, no lectures of this type) |
| not found | the site's 404 page inside the public layout, status 404 |
| API does not answer | `ErrorState` with a retry, status 500, header and footer intact |
| no JavaScript | everything except the small player, resume, marks and search; audio with the browser's own control |

## Admin

| Route | Screen | Artboard |
|---|---|---|
| `/admin/settings?tab=schedule` | tab «الجدول»: entries by day, add, edit, order, notice, delete | D9, AdminSettings pattern |
| `/admin/settings` | عام gains mosque name, address, map link, the line under the sheikh's name; each empty field, and an empty biography, says that its part of the site is hidden until it is filled | D10, AdminSettings pattern |

The disabled photo field stays disabled, with the hint changed from "with 003" to "when the sheikh decides" (Q7).

## Pictures

The harness adds, at 390 and 1440 px, light and dark: `/`, `/series`, `/series?category=<fixture>`,
`/lectures`, `/series/<fixture>`, `/series/<fixture>/3` (video view and `#audio`), `/lectures/<fixture>`,
`/category/<fixture>`, `/schedule`, `/about`, `/search?q=الصلاة`, `/#player` (small player visible),
`/not-a-page`, `/admin/settings?tab=schedule`, an empty state of `/search`, and `/about` and `/schedule` with empty
settings.
