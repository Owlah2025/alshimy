# Web routes in 003

All public routes are in the `(public)` group, rendered on each request (one `dynamic` line in the group's layout, research
R3), without a session (FR-039). D-numbers are the design decisions of the spec.

| Route | Screen | Artboard | Navigation item |
|---|---|---|---|
| `/` | hero, السلاسل الجارية, آخر الدروس, دروس هذا الأسبوع, تصفّح حسب العلم, footer; no اسأل الشيخ card until 006 (Q5) | **Main**, **HomeDesktop** (`liveNow: false`) | الرئيسية |
| `/series?category=&status=&sort=&page=` | المكتبة, tab السلاسل العلمية | **Series**; filters D1, desktop D3 | السلاسل |
| `/series/[slug]?order=&page=` | series page | **SeriesDetail** without the exam card; desktop D3, pages D6 | السلاسل |
| `/series/[slug]/[number]` | lesson page | **Lesson**, **LessonDesktop** without the exam card | السلاسل |
| `/lectures?type=&category=&page=` | المكتبة, tab محاضرات متفرقة | **Series** (second tab); D1 | السلاسل |
| `/lectures/[slug]` | the lesson page without series parts | **Lesson** | السلاسل |
| `/category/[slug]` | علم page | D2 | السلاسل |
| `/schedule` | mosque card (only its filled parts), notices, week, and the line «مواعيد الدروس مرتبطة بأوقات الصلاة في القاهرة.» without the prototype's second sentence about the admin | **Schedule**; D13, D14 | none |
| `/about` | about, with the mosque card of the schedule (only its filled parts); no biography section while it is empty | **About**; D13 | none |
| `/search?q=` | search; the field says «ابحث في الدروس والسلاسل» until 006 | **Search** without سؤال وجواب; D15 | بحث |
| any other address | "not found", from `app/not-found.tsx` | D16 | none |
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
- When it is shown the page gets as much more space at its end as the player is high (64 px at the normal text size), so it
  never covers the end of the page.
- Pressing its title opens the lesson. Both skip buttons show their 15 seconds, also on a phone. It has a close button on
  desktop only; on mobile it goes away when the lesson ends without a next one, or is marked as heard while it is paused.
  *(Design decision, part of D11.)*
- At the end of a lesson nothing starts by itself: the large player on the lesson's page, and the small player on every other
  page, offer the next public lesson with one play button. There the small player can be closed on a phone too.

## States of every page (D4)

| State | Status | What shows | Without JavaScript |
|---|---|---|---|
| content | 200 | the artboard | everything except the small player, resume, marks, the share button and search; audio with the browser's own control; filters, order and pages are links |
| a settings field is empty | 200 | its part is left out, never a text in square brackets (FR-040) | the same |
| empty | 200 | `EmptyState` with one sentence and one link (no results, no lessons yet, no lectures of this type) | the same |
| a record that is missing or not public | 404 | the "not found" page inside the public layout | **an empty page**, with the right status |
| an address that no page has | 404 | the same page, header and footer included (D16) | the same |
| the API does not answer | 500 | `ErrorState` with a retry, header and footer intact | **an empty page**, with the right status |

The two empty pages are a limit of Next.js 15 that 003 accepts and does not hide (research R4). They are the only
exceptions to FR-033, and `no-js.spec.ts` checks their status.

## Admin

| Route | Screen | Artboard |
|---|---|---|
| `/admin/settings?tab=schedule` | tab «الجدول»: entries by day, add, edit, order, notice, delete | D9, AdminSettings pattern |
| `/admin/settings` | عام gains mosque name, address, map link, the line under the sheikh's name; each empty field, and an empty biography, says that its part of the site is hidden until it is filled | D10, AdminSettings pattern |
| `/admin/settings?tab=admins`, `?tab=channels`, `?tab=questions` | nothing but the new tab in the row of tabs | D9 |

These four accepted screens change, all in US7, and Ahmed accepts them once (FR-041). The other ten accepted admin screens do
not change.

The disabled photo field stays disabled, with the hint changed from "with the about page" to "when the sheikh decides" (Q7).

## Pictures

At 390 and 1440 px, light and dark, on the data set named (research R15). Each row is accepted by Ahmed at the end of its
phase (research R18). «menu» and «player» are states of a page, as `/#menu` is today, and exist below 1024 px or on both
widths as drawn.

| Phase | Public set | Base set |
|---|---|---|
| US1 | `/not-a-page` | |
| US2 | `/series` (replaces the accepted one), `/series?category=<fixture>`, `/series/<fixture>`, `/series/<fixture>/3` as video and as audio, the share menu | |
| US3 | the small player on `/series`, the lesson with the resume line, the series with listening marks | |
| US4 | `/` and `/#menu` (replace the accepted ones) | |
| US5 | `/lectures`, `/lectures/<fixture>`, `/category/<fixture>` | |
| US6 | `/search?q=الصلاة`, `/search?q=<no result>` | |
| US7 | `/schedule`, `/` and `/#menu` again with this week's lessons, `/admin/settings?tab=schedule` | `/admin/settings` and its tabs admins, channels, questions (replace the accepted ones); `/schedule` with empty settings and no entries, under a name of its own |
| US8 | `/about` | `/about` with empty settings, under a name of its own |

Until US2 and US4 build them, `/series`, `/` and `/#menu` look as they do now in both sets, so moving them to the public
set in the foundation phase changes no accepted picture.
