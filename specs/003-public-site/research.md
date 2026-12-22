# Research: Public Site

Decisions behind [plan.md](plan.md). "002" means what is merged in `main` at `0a8f944`. SQL marked
"tried" was run on 2026-12-22 on a throwaway PostgreSQL 16 with migrations 0001 and 0002 applied. Page behaviour marked
"tried" was seen the same day on a throwaway production build of the site as it is on `main`, against a small fake API,
with and without JavaScript in Chromium.

## R1. One place that decides what is public

**Decision**: Two database views in migration 0003, `public_series` and `public_items`, hold the
visibility rule. The new Go package `internal/publicsite` reads content **only** through them. The views
do not have the columns `state`, `hidden_reason`, `version`, `deleted_at`, `created_by`, `updated_by`.

```sql
-- public_items: a lesson needs a public series as well as its own state
WHERE i.state = 'published' AND i.deleted_at IS NULL
  AND (i.series_id IS NULL OR s.id IS NOT NULL)   -- s = public_series
```

**Rationale**: 002's `SetSeriesState` changes the series only. Its lessons keep `state = 'published'`, so
a query that checks just the item leaks them. Tried with 4 series × 4 lessons in every combination of
draft, published, hidden and deleted: the view returns 1 lesson; the item-only check returns 4, three of
them leaks. With one rule in one place a new query cannot forget it, and a column that is not in the view
cannot be sent by mistake.

A unit test reads the package's Go source and fails if it names `items`, `series` or `item_attachments`
without the view (attachments are joined through `public_items`).

**Alternatives**: the same `WHERE` in every query (one is forgotten sooner or later); reusing 002's
`content.Service` (its counts and last dates include drafts by design, for the admin); a separate table of
published copies (needs syncing, and a missed sync is a leak); row-level security (the API uses one
database role, so nothing would separate admin reads from public ones).

## R2. The visibility sweep

**Decision**: The sweep lives in `internal/httpapi`, beside 002's permission sweep, because that is where the full route list
is. It has two parts.

1. **Is every address covered?** `public_sweep_test.go` builds the real router, takes every `GET` route that is not under
   `/api/v1/admin/`, and fails for each one that has neither a sweep case nor a place on the list of exceptions. The
   exceptions are four, written by hand: `/healthz`, `/readyz`, `/api/v1/session` and `/api/v1/session/bootstrap`. The test
   does not ask how a route is classified, so a route that is forgotten, or marked as something else than anonymous, fails
   too. It is proven the way 002 proves its own sweep: a route `GET /api/v1/forgotten` is mounted on purpose, and the check
   must name it. It needs no database, so it runs with the ordinary unit tests.
2. **Does an address leak?** `public_sweep_integration_test.go` seeds a matrix: series state (draft, published, hidden,
   deleted) × lesson state (same four), plus standalone items in the four states. Every title, slug, description, upload
   name and YouTube id (`SECRET-0001` is a valid one) contains a marker, `PUBLIC-` or `SECRET-`; record ids and file
   addresses must be UUIDs, so the test looks for the known ones of secret records. It calls every case through the real
   router and fails when a body contains `SECRET-` or a secret id, or when the address of a secret record does not answer
   the same 404 as an unknown address. `GET /site-settings` is a case like the others.

The web side has the same idea in `frontend/e2e/public/visibility.spec.ts`: page sources of every public
route, `/sitemap.xml`, page metadata and structured data, before and after an admin hides, drafts and
deletes. It runs on the production build (R3).

**Rationale**: The marker approach finds leaks nobody thought of, such as a hidden title in a "next lesson"
field. A sweep inside `internal/publicsite` would see only the routes of that package; a public route added in another
one, as 004 and 006 will do, would pass unseen.

## R3. Rendering: on request, no stored copies

**Decision**: Public pages are rendered on the server for each request. Two lines do it, and they are written once each:
`export const dynamic = "force-dynamic"` in `app/(public)/layout.tsx`, which covers every page of the group, and the same
line in `app/sitemap.ts`, which is outside the group. Content is read with `cache: "no-store"`; within one request React's
`cache()` joins repeated reads (metadata and page). The API answers public content with `Cache-Control: no-store`.
`getSite()` keeps its 60 s from 002: it holds names and links, not content.

**Why the line is needed**: the root layout has `revalidate = 60` since 002, for the settings. Every page below it that
does nothing special is therefore built ahead and served from a copy. Tried on a production build, with a lesson that is
published, opened once, and then hidden:

| | Without the line | With it |
|---|---|---|
| a page that reads without `no-store` | **still shows the hidden lesson, status 200** (`s-maxage=60`) | 404, `no-store` |
| a page that reads with `no-store` | 404 | 404 |
| `/sitemap.xml` | **still names the lesson**, until the next build | does not name it |
| API calls for the settings in 5 page loads | none, the 60 s copy is used | the same |

So one forgotten `no-store` would be enough to break the rule, and the line in the layout takes that chance away.

**How it is tested**: on the production build only. The development server renders on every load whatever the page says, so a
test there passes with the mistake in place. `visibility.spec.ts` also reads the build's own list of pages made ahead
(`.next/prerender-manifest.json`) and fails when it names a public page. What stays on that list is the sign-in pages,
`robots.txt`, the icon and the page for wrong addresses, which holds the site's names and no content.

**Rationale**: Ahmed's rule is "never". A stored copy is wrong between the admin's change and its clearing.
Clearing from the admin's browser would work today, but the browser writes to the Go API directly, a purge
runs in the worker, and from 004 the YouTube sync hides lessons in the worker, where nothing can clear a
Next.js cache. `PRD.md` §7 and `ARCHITECTURE.md` §1 and §3 ask for "SSR/ISR with revalidation on publish"; rendering on
request is the SSR half and is always up to date, and T003 says so there. The load is small: a page needs one to three
indexed queries, tried at 3–8 ms each with 5,000 lessons.

**Alternatives**: ISR with tags (a missed or failed clearing leaves hidden content public); a short CDN cache
(same problem for its length; 009 may add one for static files only); the line in every page (one is forgotten).

Next.js also keeps visited pages in the browser's memory for the back button, as every browser does. Its default for
pages like these (no reuse on a forward visit) must stay; `experimental.staleTimes` is not raised.

**Follow-up for 009**: the CDN must not cache HTML or `/api/`.

## R4. A real 404

**Decision**: Detail pages read their content before anything is sent and call `notFound()`. No
`loading.tsx` is added in the public group.

**Rationale**: With a `loading.tsx` Next.js starts streaming with status 200 before the page knows the
record is missing, so a hidden lesson would answer 200 with a "not found" text, and search engines would
keep it. The e2e test checks the status code, not the text.

Other traps: `params.slug` arrives percent-encoded for Arabic and a broken escape throws, so it is decoded in
one helper that turns every failure into 404; `number` must match `^(0|[1-9][0-9]{0,5})$`, so `/03` is not a
second address of lesson 3; the slug is compared in NFC, as 002 stores it.

**What the visitor sees** (tried on the production build):

| | Status | With JavaScript | Without JavaScript |
|---|---|---|---|
| the record is missing or not public (`notFound()` in a page) | 404 | the "not found" page with header and footer | **an empty page** |
| the data does not arrive (an error in a page) | 500 | the error state with header and footer | **an empty page** |
| no page has this address (`/x/y`), page as it is today | 404 | the "not found" text without header and footer | the same |
| the same, when `app/not-found.tsx` wears the public layout | 404 | the "not found" page with header and footer | the same |

- **Wrong addresses**: `app/not-found.tsx` renders the public layout around the same "not found" content that
  `app/(public)/not-found.tsx` shows. A catch-all page in the public group that calls `notFound()` was tried too, and is
  worse: it turns the last row into the first one. The file is one for the whole site, so a wrong address under `/admin`
  shows this page as well (D16).
- **The two empty pages stay, and are written down as a limit** (spec, edge cases; contracts/ui-routes.md). Next.js 15 sends
  the right status with a page that the browser completes. Avoiding it means asking the API from the middleware before every
  page: a second place that knows the rule, and one more call per page. Search engines and link previews read the status;
  only a person without JavaScript who follows an old link sees an empty page.

## R5. Public API shape

**Decision**: Read-only JSON routes for anonymous callers under `/api/v1` (see
[contracts/http-api.md](contracts/http-api.md)). Each page makes one main call. A 404 always has the same body.
An unknown علم or type gives an empty list, the same answer as one without public content; an unknown `sort` or
`order` falls back to the default; a page number out of range is 404. Lists use 002's `{data, total, page,
page_size}`.

**Rationale**: The web server and the later apps use the same data, and the sweep (R2) can cover it in one
place. One call per page keeps rendering fast.

**Alternatives**: the web server reading the database (breaks the one-API rule); one generic content endpoint
(harder to cover and to read).

## R6. Search

**Decision**: An immutable SQL function `arabic_normalize(text)` and two generated columns on `series` and
`items`: `search_title` and `search_text` (title and description), with a `pg_trgm` GIN index on
`search_text`. A query is normalised by the same function and split into words; a leading «ال» is dropped when
at least three letters remain; every word must be contained in `search_text` (`LIKE`, with `%`, `_` and `\`
escaped). Order: all words in the title first, then `word_similarity`, then the newest date.

The function: NFKC, remove diacritics, Quranic marks and tatweel, lower case, `أإآٱ→ا`, `ة→ه`, `ى→ي`,
Arabic digits to Western, everything else that is not a letter or digit to one space.

**Rationale**: Tried. «  الصَّلاةُ: إلى آخِـرهِ، الدرس ٠٤ — ABC » becomes «الصلاه الي اخره الدرس 04 abc», and a
search over 5,000 lessons takes 5–8 ms.

- **Change to `ARCHITECTURE.md` §8**: it names PostgreSQL full-text search together with `pg_trgm`. The
  built-in `arabic` text search configuration does not work on the normalised text: after ة→ه, «الصلاه» is
  stemmed to «صلاه» and «صلاه» to «صلا», so one does not find the other. Without normalising first, the
  hamza and ة/ه rules are lost. Containment on trigrams gives the behaviour the PRD asks for with one
  mechanism. The document is updated by task T003.
- **Trap**: the character class must be written with explicit ranges, as `[^0-9a-z\u0621-\u064A\u0671-\u06D3]`.
  `[[:alnum:]]` depends on the database's locale; under `C` it removed every Arabic letter. Tried: with `\0621` in place of
  `\u0621`, as this document had it first, PostgreSQL refuses the expression ("invalid character range"); that spelling
  works only inside a `U&'…'` string. The `\u` spelling gives «الصلاه الي 04 abc x», also under `COLLATE "C"`.
- `pg_trgm` is a trusted extension, so the application's database owner can create it.

**Alternatives**: a search service (new infrastructure, constitution III); normalising in Go into plain columns
(every write path, including 004's sync, would have to remember it; a generated column cannot be forgotten).

## R7. Search limit and the visitor's network

**Decision**: `/search` is rendered with its field on the server, and the browser asks
`GET /api/v1/search` directly, 300 ms after typing stops and on submit. The route has a rate-limit policy per
network from the kept `internal/ratelimit` (60 a minute, bursts of 20). Over the limit: 429 and a clear message.
The other public reads have no limit in the API.

**Rationale**: When the web server renders, every visitor has the web server's address, so one busy visitor
would block all. From the browser the API sees the visitor's own address (`TRUSTED_PROXIES`). Mobile networks put
many people behind one address, so the limit is generous. `/search` is not indexed, so nothing is lost by
filling it in the browser.

## R8. The audio player

**Decision**: One `<audio preload="metadata">` element and one React context (`PlayerProvider`) in
`(public)/layout.tsx`. The lesson page's large player and the small player are two views of it. State is a
reducer without React (`lib/player/machine.ts`), so it is unit-tested. Before it is hydrated, the lesson page
contains a normal `<audio controls>`, which the provider replaces; that is also the version without JavaScript.

- **Where**: `DESIGN_SYSTEM.md` says "persists across routes (root layout)". The public layout already persists
  across every public page and holds 001's `PlayerSlot`; the root layout would add the player to the admin and
  sign-in pages. Leaving the public pages stops the sound and keeps the position.
- **Position**: `localStorage`, key `alshimy.listening.v1`, `{[itemId]: {s, p, d, done, at}}`; written every 5 s
  while playing, on pause, and on `pagehide`; at most 500 lessons. Offered when it is between 10 s and the last
  30 s. A record that cannot be read is dropped; every access is wrapped, because private windows can throw.
- **Marks in a long series**: the page has 50 lessons, but «سمعت 2 من 120» and "continue from the first not heard" need
  all of them. Each record keeps its series id; when the device has a record for the open series, the browser asks
  `GET /api/v1/series/:slug/index` (id and number of every public lesson) and counts there. Lesson ids are used, not
  numbers, because an admin can swap numbers. A hidden lesson is not in the index, so it is not counted.
- **What was playing**: key `alshimy.player.v1` holds only the lesson id. After a reload the provider asks
  `GET /api/v1/items/:id/playback`; a 404 clears both keys for that lesson (FR-005). A public lesson that has no sound
  for now offers nothing and clears nothing. Otherwise the small player appears paused. Titles are never shown from storage, so a hidden lesson's title does not come back from it.
- **Lock screen**: `navigator.mediaSession` with metadata, `play`, `pause`, `seekbackward`/`seekforward` (15 s),
  `seekto` and `setPositionState`. Each handler is set in its own `try`, since browsers support different sets.
- **One sound at a time**: a `BroadcastChannel` message pauses other tabs. The YouTube frame is removed when audio
  starts, so no YouTube script is needed to pause it.
- **Direction**: the bar fills from right to left as drawn. A native `input type="range"` with `dir="rtl"` does it,
  and gives keyboard and screen-reader support; `aria-valuetext` says «12:40 من 42:15».
- **After an error**: keep the position, reload the source and seek on retry.
- **Try it early**: whether a phone keeps the sound going behind a locked screen depends on this design (one element that
  outlives the pages). It is tried on a real iPhone and a real Android phone as soon as the provider exists (T084), before
  the small player, the marks and the resume line are built on it. The full test stays at the end of the phase (T040).
- **iOS**: the volume cannot be set from a page, so no volume control is offered. The sound starts only inside a
  press.

**Alternatives**: a player library (new dependency, and the drawn player is simple); putting the player on each
page (sound stops on every navigation).

## R9. YouTube

**Decision**: The page shows the drawn navy panel with the gold button. Pressing it inserts
`https://www.youtube-nocookie.com/embed/{id}?autoplay=1&playsinline=1&rel=0&hl=ar` in an `iframe` with
`allow="autoplay; encrypted-media; picture-in-picture; fullscreen"`, a title, and
`referrerPolicy="strict-origin-when-cross-origin"`. A link «افتح على يوتيوب» is always under it. The id is checked
again against `^[A-Za-z0-9_-]{11}$` before it is put in the address.

**Rationale**: `BR-C5` and the privacy-enhanced player are decided. Nothing loads from YouTube before the press,
which also keeps the page fast (R12). YouTube refuses to play without a referrer, so the site must not set
`no-referrer`. On iOS a second press inside the frame can be needed. The drawn panel has no thumbnail, so none is
loaded. No resume for video in 003; the PRD asks for it in the audio player.

## R10. Saving the MP3

**Decision**: When 002's worker copies an AUDIO file to the public bucket, it also sets
`Content-Disposition: attachment; filename="lesson.mp3"; filename*=UTF-8''<cleaned upload name>`. The page uses a
plain link with `download`. One change in `storage/public.go` and its caller.

**Rationale**: The files are on another domain, where browsers ignore the `download` attribute and open the MP3.
`<audio>` ignores this header, so listening is not affected. No signed address is involved (`BR-C6`). The name is
the one the admin gave the file, with control characters, quotes and slashes removed. Production has no files before
009, so there is nothing to convert; local files uploaded before this change keep opening in the browser.

**Alternatives**: a signed address with a response header (signed addresses are what `BR-C6` rejects, and they
bypass the CDN); passing the file through the API (every download would load the small server); renaming when the
lesson is published (one more copy for a nicer name).

**To confirm in the build**: that R2 keeps the header on `CopyObject` (the kept R2 provider test can assert it when
credentials exist; otherwise it is a step of 009).

## R11. Schedule

**Decision**: Table `schedule_entries` with `weekday` 1 = Saturday … 7 = Friday, `time_text`, `title`, optional
`series_id`, `note`, `sort_order`, `active`, `notice`, `notice_until` (date), `cancelled`. New package
`internal/schedule`. Public reads join `public_series`, so the link and the علم appear only for a public series.
"Today" is computed in Go in `Africa/Cairo` and passed to the query.

- **Change to `ARCHITECTURE.md` §4**: `time_text` instead of `start_time` (Q2); no `location` and `map_url` per entry,
  because the mosque is in settings (Q6); `notice_until` and `cancelled` added so that a notice ends by itself.
- The title is always typed on the entry. It is never copied from the series at reading time, so a draft series cannot
  show its title through the schedule.
- Deleting is final and audited: an entry is one line of text.
- A deleted series that is purged after 30 days: `ON DELETE SET NULL`, so 002's purge keeps working.

**Alternatives**: clock times (prayer times move every day; the prototype shows prayer names); a calendar of single
dates (much more work for the admin).

## R12. Speed

**Decision**: Server components by default; client code only for the player, the listening marks, the share menu, the
order button and search. The audio code is loaded with the public layout; the kept `hls.js` player is not imported until
005. The pattern is the small SVG already in `public/`. Lighthouse CI runs on the public data set (R15) and
gains the seeded series and the seeded lesson beside `/` and `/admin`, in the mobile profile with 001's thresholds.

**Rationale**: 85 on a lesson page is an acceptance criterion (constitution IV). The heavy parts of such pages are the
YouTube frame, which waits for a press (R9), and the video library, which is not needed yet.

## R13. Sharing, search engines, structured data

**Decision**:

- `generateMetadata` for title, description (the first 160 characters of the description, or the series name and mosque
  line), canonical address, OpenGraph and Twitter card. Canonical ignores `order`; `page` keeps its own.
- Share picture: the uploaded cover when it is at most 600 KB, else `public/og-default.png` (1200 × 630, the pattern and
  the star mark, without a name, because names live in settings, `BR-G7`). WhatsApp drops large pictures.
- JSON-LD: `VideoObject` or `AudioObject`, `BreadcrumbList`, `CreativeWorkSeries`. `<` is written as `\u003c`, because
  titles are typed by people. An empty field adds nothing to the metadata.
- `sitemap.ts` reads `GET /api/v1/sitemap` on each request. `robots.ts` disallows `/admin`, `/auth`, `/me`, `/api`.
  `/search` has `noindex`. "Coming soon" pages (`/ask`, `/qa`, `/exams`, `/me`) stay out of the site map.

**Alternatives**: drawing share pictures with `next/og` (its text layout does not shape Arabic correctly).

## R14. Arabic counts, dates and durations

**Decision**: Pure functions in `lib/formatters/`: `countOf(n, noun)` for درس، سلسلة، ساعة، موعظة، نتيجة with the
Arabic number groups through `Intl.PluralRules("ar")` («درس واحد», «درسان», «3 دروس», «24 درسًا», «100 درس»);
`formatLessonDate`, `relativeDay`. Lesson dates are calendar dates without a time: they are parsed as such, not as UTC
midnight, and compared with today's date in Cairo. The words are computed on the server and sent as text.

**Rationale**: The prototype writes «سلسلة واحدة», «سلسلتان», «5 سلاسل». Computing "منذ يومين" again in the browser would
give another result across midnight and a hydration error. 002's `formatDate` follows the machine's time zone; it stays
for the admin tables.

Relative words are used for 0–10 days («اليوم», «أمس», «منذ يومين», «منذ 5 أيام», «منذ أسبوع»); older dates are written
as «2 ديسمبر», with the year when it is not this year.

## R15. Test data and pictures

**Decision**: Two data sets, never in one database. A run has one or the other.

| | base (as in 002) | public (new) |
|---|---|---|
| chosen by | nothing, it is the default | `ALSHIMY_E2E_SEED=public`, read by the seeder and `global-setup.ts`; an unknown value stops the run |
| content | `seedContent`, **not touched by 003** | the same accounts, then public content *instead of* `seedContent` |
| serves | 002's tests and pictures, the sign-in and layout tests, the four settings screens, and the public pages in their empty state | every test in `frontend/e2e/public/`, the pictures of the public pages and of the tab «الجدول», Lighthouse |
| frontend | development server for the tests, production build for pictures (as today) | always the production build (R3) |

**Why two**: 002 has one seed for all its tests and pictures. 18 screens are accepted pictures, 14 of them in the admin panel,
where every series, lesson and علم of the seed is counted or listed; `admin-items.spec.ts` also expects one certain title in
the last row. Any record added there changes screens that Ahmed has accepted and that 003 must not change (FR-041). With a
data set of its own, the pictures of the ten other admin screens stay the proof that nothing moved.

**The public set** has the prototype's five series, enough lessons for each state, the five standalone items, the علوم, the
five schedule entries, the four settings and the biography (R16), and one hidden, one draft and one deleted record of each
kind with `SECRET-` in their titles. Dates that are shown in relative words are seeded relative to today; the others are
fixed dates of an earlier year.

**Real sound**: 002's `seedAudio` writes the row of a finished MP3 with nothing behind it, so a seeded lesson cannot be
played. In the public set every MP3 row has a file: the seeder puts it in the private bucket of the test MinIO and publishes
it with the same `storage.CopyToPublic` that the worker uses, so its type, cache time and download name are the real ones.
The file is `silent-60s.mp3`, and for the lesson in the pictures a silent file of the drawn length, 42:15, that ffmpeg makes
when seeding (tried: 1.4 s, 5 MB; the test stack already needs ffmpeg). Row and file have the same length, and the ids are
fixed, so a second run writes over the same objects instead of adding new ones.

**How it is kept apart**: Playwright gets a project `public` for `e2e/public/`, which `chromium` leaves out. Its tests
stop with a clear message without the public data or the production build. `npm run test:e2e:public` sets both. In CI the
End-to-end job runs it as a second step; the Screenshots job takes and compares the pictures of both sets before it publishes
them in one commit; Lighthouse uses the public set. The Screenshots job took 14 min 42 s of its 40 on `main` and starts the
whole stack three times, so with a second set it may need twice that: T078 raises the limit to 60 and writes down the
real time.

**The list of pictures** is one file, `frontend/e2e/visual/pages.ts`: for each set the pages to photograph, and which of them
are accepted. The job reads its paths and the number of pictures it expects from there. Today both are written by hand in
`ci.yml` (a list used twice, and the number 72), so each new screen would have to be added in three places.

**Rationale**: Relative words are computed on the server, where the picture harness cannot fix the clock, so a fixed
seed date would change the picture every day. Sample titles are allowed in test data only (constitution VI).

**Alternatives**: adding to 002's seed and accepting its 14 admin screens again (breaks FR-041, and hides a real change among
expected ones); seeding both sets into one database and filtering in the tests (the admin lists show everything).

## R16. Missing content is left out

**Decision**: The API answers `null` for an empty biography, line, mosque name, address or map link, and
`mosque: null` when all three mosque fields are empty. A component that gets `null` renders nothing, heading
included. Migration 0003 gives the four new settings an empty default. The admin form says under each empty
field that its part is hidden until it is filled.

One end-to-end test clears these settings, opens every public page, and fails on visible text, metadata or
structured data (JSON-LD) that has square brackets around Arabic letters. There are no exceptions: the one seeded title with
brackets, `[عنوان الخطبة]`, is in the base set, and this test runs on the public one (R15). The list of public pages is one
file, `frontend/e2e/public/pages.ts`, shared with `visibility.spec.ts` and `no-js.spec.ts`; a test compares it with the
`page.tsx` files of the public group, so a new page cannot be forgotten.

**Rationale**: Ahmed's answers Q6 and Q14. Text such as `[عنوان المسجد]` on the published site looks like a
fault, and an invented value would be worse. `null` rather than an empty string makes "nothing to show"
impossible to miss in the types.

**Alternatives**: showing placeholders outside production only (two behaviours, and the published one is the one nobody
looks at while building); seeding the prototype's «مسجد الدفراوي» as a default (it is a value, and values come from the
admin).

The pictures next to the artboards need something in these places, so the test seed stores the prototype's own bracketed
texts as if an admin had typed them, and an `example.com` address as the map link. That seed never runs outside tests.

## R17. What stays as it is

No new dependency or service, and no new environment variable for the site; the tests gain `ALSHIMY_E2E_SEED` (R15).
`hls-player.tsx` stays unused until 005. `ComingSoon` stays for `/ask`, `/qa`, `/exams` and `/me`.

## R18. Accepting pictures phase by phase

**Decision**: Ahmed's decision of 2026-12-22. Every phase with screens ends with a task in this order: the pictures that CI's
Screenshots job took of the phase's screens, next to their artboards, plus the full length of the long ones
(`ALSHIMY_SCREENSHOT_FULL=1`); his answer, with its date, in `review-notes.md`; then one commit with nothing in it but the
accepted pictures and their lines in `pages.ts`.

- The pictures come from the job's artifact, which every push has. No pull request is needed for them.
- A new page is photographed from its first commit, and compared only once it is accepted.
- A page that has an accepted picture and changes (`/`, `/#menu`, `/series`, the four settings screens) turns the comparison
  red from the commit that changes it until the commit that accepts it. That is expected for the screens the task names, and
  for no other. The code is not merged while it is red.
- `/` is accepted twice: in US4, and again in US7, when this week's lessons appear on it.
