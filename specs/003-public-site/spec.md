# Feature Specification: Public Site

**Feature Branch**: `003-public-site`

**Created**: 2026-12-22

**Status**: Accepted by Ahmed on 2026-12-22 (see [Questions and answers](#questions-and-answers)). The build
starts after 002 is merged.

**Input**: User description: "Feature 003, the public site (PRD milestone M3): home (promo hero),
series, lesson, lectures, about, schedule, search, audio player with resume. Done when the public can
browse and listen on mobile. 002 is still being fixed, so list every assumption that depends on it.
Public pages must never show drafts, hidden or deleted content. Never write the sheikh's words; use
the prototype's placeholders. Do not change [DECIDED] rules."

## Context

Milestone M3 of `PRD.md` §8. After 001 and 002 an admin can put the sheikh's content in, but every
public page still says "coming soon". This feature builds the pages visitors use: they find a series,
open a lesson, watch or listen, and keep listening while they move around the site.

What comes later: YouTube import and the live hero (004), video uploaded to R2 (005), Ask the sheikh
and the public Q&A (006), student accounts, exams and synced progress (007), awards (008), and
deployment (009). Nothing in 003 is reachable by the public before 009 puts the site online.

## Clarifications

### Session 2026-12-22

Ahmed asked for all questions in one list instead of one at a time. The list, Q1–Q18, is under
[Questions and answers](#questions-and-answers). On 2026-12-22 he accepted every recommendation except three:

- Q: Keep the اسأل الشيخ card on the home page before 006? → A: No. The card is hidden until 006 (Q5).
- Q: Which values do the mosque fields start with? → A: None. Mosque name, address and map link are settings
  fields that an admin fills. No value is invented (Q6).
- Q: What shows while the biography is empty? → A: Nothing. The section is hidden. No text in square brackets ever
  appears on the published site (Q14).

Later the same day he answered what those three left open:

- Q: Does the line «دروس ومحاضرات مسجد الدفراوي» (`mosque_line`, from 001 and 002) start empty too? → A: No. It
  stays as it is. Only the four new fields start empty.
- Q: Are the other links to اسأل الشيخ hidden before 006? → A: They stay for now. Whether to hide them must be decided
  before any publication that comes before 006 (see [Before going online](#before-going-online)).
- Q: May the published site depart from principle VI of the constitution? → A: Yes. An empty section is hidden on the
  published site; placeholders stay for design and testing. He approves the final wording before it is merged; the
  proposal is in [plan.md](plan.md#proposed-wording-for-principle-vi).

This specification follows those answers. None of them changes a [DECIDED] rule.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Only published content is public (Priority: P1)

The sheikh's supervisor hides a lesson that has a mistake in it, and deletes another. From that moment
no visitor sees either of them: not in the series, on the home page, in search, in the counts, in the
"next lesson" button, in the site map, or by opening the old link.

**Why this priority**: It is the one rule that applies to every page of this feature, and the sheikh's
trust depends on it. It comes first so that every later page is built on a source that cannot return
unpublished content.

**Independent Test**: With a set of records covering every combination of series state and lesson
state, ask every public address for content; only published lessons of published series and published
standalone items ever come back, and everything else looks exactly like a page that never existed.

**Acceptance Scenarios**:

1. **Given** a published series with one draft, one hidden, one deleted and three published lessons,
   **When** a visitor opens the series, **Then** three lessons are listed, the count says three, and
   the total duration and the last lesson date come from those three only.
2. **Given** a published lesson inside a series that is a draft, hidden or deleted, **When** anyone
   opens the lesson's address, searches for its title, or reads the latest lessons, **Then** it does
   not appear and its address answers "not found".
3. **Given** a lesson open in a visitor's browser, **When** an admin hides it, **Then** the next time
   any page is loaded the lesson is gone from it, with no waiting time.
4. **Given** a visitor who was in the middle of a lesson that has since been hidden, **When** they
   come back to the site, **Then** the small player does not offer to continue it.
5. **Given** lessons 1, 2 (hidden) and 3 of a series, **When** a visitor is on lesson 1, **Then**
   "next lesson" leads to lesson 3.

---

### User Story 2 - A visitor browses a series and listens on a phone (Priority: P1) 🎯 MVP

A visitor opens the site on a phone, goes to السلاسل, filters by علم, opens a series, reads what it is
about, and opens a lesson. They watch it, or switch to «صوت فقط» and listen. They download the MP3,
open the PDF, share the lesson on WhatsApp, and go on to the next lesson.

**Why this priority**: This is the milestone's "done when": the public can browse and listen on mobile.

**Independent Test**: On a 390 px screen, from `/series` reach a lesson in two taps, play its audio,
change the speed, skip 15 seconds, download the MP3, open the attachment, and move to the next lesson.

**Acceptance Scenarios**:

1. **Given** five published series in three علوم, **When** the visitor picks one علم, **Then** only its
   series are shown, the count line says how many in correct Arabic, and the address can be shared.
2. **Given** a series with 120 published lessons, **When** the visitor opens it, **Then** the first 50
   are listed in number order, the others are one step away, and «الأحدث أولًا» reverses the order.
3. **Given** a lesson with a YouTube video and an MP3, **When** it opens, **Then** the video view is
   shown first with a switch to «صوت فقط», nothing is loaded from YouTube until the visitor presses
   play, and starting one of the two stops the other.
4. **Given** an audio-only lesson, **When** it opens, **Then** the audio player is shown directly, with
   no switch.
5. **Given** a playing lesson, **When** the visitor presses ±15 s, drags the progress bar, or changes
   the speed, **Then** the sound follows and the controls are readable by a screen reader and usable
   with a keyboard.
6. **Given** a lesson with an MP3, **When** the visitor presses «تحميل MP3», **Then** the file is
   saved on the device instead of opening in the browser.
7. **Given** the first or the last public lesson, **When** the page opens, **Then** only the direction
   that exists is offered.
8. **Given** a lesson link pasted into WhatsApp, **When** the preview appears, **Then** it shows the
   lesson's title, the series and a picture.

---

### User Story 3 - The audio keeps going and remembers its place (Priority: P1)

A visitor starts a lesson, goes back to browse, and the sound continues with a small player at the
bottom. They lock the phone and control it from the lock screen. The next day they open the lesson and
it continues from where they stopped.

**Why this priority**: Lessons are 30–60 minutes long. Without resume and background play, listening
on a phone does not work in practice, and "audio player with resume" is named in the milestone.

**Independent Test**: Start a lesson, open four other pages without a gap in the sound, reload the
browser, and continue from the saved place.

**Acceptance Scenarios**:

1. **Given** a playing lesson, **When** the visitor opens any other public page, **Then** the sound
   does not stop and the small player shows the title, the series, the time and a pause button.
2. **Given** a lesson stopped at 12:40, **When** the visitor returns to it on the same device, **Then**
   it is ready to continue from 12:40, and it can also be started from the beginning.
3. **Given** a locked phone, **When** a lesson is playing, **Then** the lock screen shows its title and
   the sheikh's name and offers play, pause and ±15 s.
4. **Given** a visitor who listened to lessons 1 and 2, **When** they open the series, **Then** the two
   are marked as heard, the page says «سمعت 2 من 42», and the main button continues from lesson 3.
5. **Given** a browser that refuses to store anything, **When** the visitor listens, **Then** everything
   works except remembering.
6. **Given** a dropped connection during a lesson, **When** it returns, **Then** the visitor can
   continue from the same place with one press.

---

### User Story 4 - The home page shows what is new (Priority: P2)

A visitor opens the site and sees at once what the sheikh is teaching now: the main series, the ongoing
series with their last lesson date, the latest lessons, this week's lessons at the mosque, and the علوم.

**Why this priority**: It is the front door, but every page behind it works without it.

**Independent Test**: With sample content, compare `/` with the Main and HomeDesktop artboards in the
"no live" state, then remove content section by section and check that no empty box is left.

**Acceptance Scenarios**:

1. **Given** two ongoing series, **When** the home page opens, **Then** the hero presents the one whose
   newest published lesson is the most recent (`BR-L1`, state 4).
2. **Given** lessons and standalone items with different dates, **When** the home page opens, **Then**
   "latest lessons" mixes both, newest lesson date first.
3. **Given** a new site with nothing published, **When** the home page opens, **Then** it shows the
   site's name in the hero and the sections that have something to show, with no empty frames.
4. **Given** a علم with no public content, **When** the home page opens, **Then** it has no tile.
5. **Given** any content, **When** the home page opens before 006 is built, **Then** there is no اسأل الشيخ card.

---

### User Story 5 - Standalone lectures and browsing by علم (Priority: P2)

A visitor looks for a sermon: they open محاضرات متفرقة, choose خطبة, and play one. Another visitor
wants everything in فقه: they open the علم and see its series and its standalone items together.

**Why this priority**: Part of the milestone, and it reuses the lesson page of User Story 2.

**Independent Test**: Filter `/lectures` by type and by علم, open an item, play it, and open a علم page.

**Acceptance Scenarios**:

1. **Given** items of three types, **When** the visitor picks one type, **Then** only that type is
   listed, newest first.
2. **Given** a standalone item, **When** it opens, **Then** it is the lesson page without lesson
   number, lesson list, previous or next.
3. **Given** a علم with two series and three standalone items, **When** its page opens, **Then** all
   five are there in two groups.

---

### User Story 6 - Search that understands Arabic spelling (Priority: P2)

A visitor types «الصلاه» without hamza or diacritics and finds the lessons written «الصَّلاة».

**Why this priority**: With hundreds of lessons, search is the quickest way to one topic, but browsing
works without it.

**Independent Test**: A fixed list of spellings of the same words all return the same results.

**Acceptance Scenarios**:

1. **Given** a lesson titled «باب صفة الصلاة», **When** the visitor searches for «الصلاه», «صلاة»,
   «الصَّلاة» or «صفه الصلاة», **Then** the lesson is found each time.
2. **Given** results in series and lessons, **When** they are shown, **Then** they are grouped, each
   group says how many, and a series says how many of its lessons match.
3. **Given** a word that matches nothing, **When** the search ends, **Then** the visitor reads that
   nothing was found and is offered the series list.
4. **Given** a draft whose title contains the word, **When** the visitor searches, **Then** nothing
   hints that it exists.

---

### User Story 7 - The weekly schedule, kept by an admin (Priority: P2)

A visitor opens the schedule to know when the next lesson at the mosque is, sees that Thursday's lesson
is cancelled this week, and opens the map. The admin wrote that notice in a minute from a phone, and it
disappears by itself next week.

**Why this priority**: It serves people who attend in person. It needs a small admin screen that no
other feature builds.

**Independent Test**: An admin adds three weekly lessons and cancels one until a date; the public page
and the home page show them; after that date the notice is gone without anyone touching it.

**Acceptance Scenarios**:

1. **Given** five weekly entries, **When** the schedule opens, **Then** they are ordered from Saturday
   to Friday, each with its day, its time as the mosque announces it («بعد المغرب»), its title and a
   link to its series.
2. **Given** an entry cancelled until Thursday, **When** the page opens on or before that Thursday in
   Cairo, **Then** the notice is shown above the list and the entry is greyed out; **When** it opens on
   Friday, **Then** neither is shown.
3. **Given** an entry whose series is hidden, **When** the schedule opens, **Then** the entry stays but
   without a link and without the series' علم.
4. **Given** a student or a signed-out visitor, **When** they try to change the schedule, **Then** they
   are refused.
5. **Given** two admins editing the same entry, **When** the second saves, **Then** they are told it
   changed, and nothing is overwritten.

---

### User Story 8 - Who the sheikh is and where he teaches (Priority: P3)

A visitor opens عن الشيخ to read his biography, find his official channels, and know the mosque's
address.

**Why this priority**: Its main content is the sheikh's own text, which is not written yet.

**Independent Test**: With nothing filled in settings, the page has no biography section and no empty frame; after
an admin saves a text, that text is shown exactly as written.

**Acceptance Scenarios**:

1. **Given** no biography has been saved, **When** the page opens, **Then** the biography section and its heading
   are not there, and nothing is written on the sheikh's behalf.
2. **Given** a biography with several paragraphs, **When** it is shown, **Then** the paragraphs are kept and any
   markup in it is shown as plain characters.
3. **Given** a channel without a link in settings, **When** the page opens, **Then** that channel is not listed,
   and the sheikh's personal WhatsApp appears nowhere.
4. **Given** the mosque's name, address and map link in settings, **When** the schedule or عن الشيخ opens, **Then**
   all three are shown there; **Given** only some are filled, **Then** only those are shown; **Given** none,
   **Then** there is no mosque card.
5. **Given** a new site whose settings were never filled, **When** any public page opens, **Then** no text in square
   brackets is visible on it.

### Edge Cases

- **A published series with no public lesson**: its own link opens and says that no lesson is published
  yet. It is not listed on the home page, in `/series`, under its علم, or in search until its first
  lesson is public. *(Design decision.)*
- **A settings field that is still empty** (biography, mosque name, address, map link, the line under the sheikh's
  name): its part of the page is left out with its heading, label or button. The admin sees in settings that the
  part is hidden until the field is filled.
- **Gaps in lesson numbers** (a hidden lesson 2): the numbers of the others do not change. «الدرس 3 من
  42» uses the lesson's own number and the number of public lessons. When the numbers and the count
  disagree (lesson 45 of 42 public lessons), only «الدرس 45» is written.
- **Lesson number 0** (an introduction) is a normal lesson.
- **A lesson with no known duration** (YouTube before 004): the duration is left out, never shown as
  zero. The series' total hours are shown only when every public lesson has a duration (Q13).
- **A lesson dated in the future** is shown with its date, not with a relative time.
- **Dates**: "today", "yesterday" and "منذ يومين" are counted in Cairo days, whatever the visitor's
  time zone.
- **A YouTube video that cannot be embedded or was removed**: YouTube's own message appears in the
  frame, and a link to open the video on YouTube is always under it.
- **An MP3 that fails to load**: the player says so, offers to retry, and keeps the saved place.
- **Two tabs playing at once**: starting audio in one tab pauses the other.
- **A malformed address** (`/series/x/abc`, a broken percent sign, a page number of 0 or 9999): "not
  found", never an error page.
- **Very long titles, a very long description, 600 lessons in one series**: nothing overflows at 390 px.
- **The API does not answer**: the page shows the site's error state with a retry, and the header and
  footer still work.
- **JavaScript is off**: everything can be read and browsed, the audio plays with the browser's own
  control, and links work. The small player, resume and search need JavaScript.

## Requirements *(mandatory)*

### Functional Requirements

**Visibility**

- **FR-001**: Public pages, public data, search, counts, totals, dates, previous/next links, share
  previews, structured data and the site map MUST use only *public content*: a standalone item that is
  published and not deleted; a series that is published and not deleted; a lesson that is published and
  not deleted **and** whose series is published and not deleted (`BR-C11`).
- **FR-002**: The address of a draft, hidden, deleted or never-existing record MUST answer with the same
  "not found" page and the same 404 status, so nobody can learn that it exists.
- **FR-003**: Public data MUST NOT contain a record's publish state, hidden reason, version, deletion
  date, or which admin changed it.
- **FR-004**: A change of visibility MUST take effect on the next page load. No public page, public data
  or site map may be served from a stored copy made before the change.
- **FR-005**: Before the site offers to continue a remembered lesson, it MUST check that the lesson is
  still public, and forget it if it is not.
- **FR-006**: An automatic check MUST ask every public address and data source for every combination of
  series state and lesson state (draft, published, hidden, deleted), and MUST fail when a new public
  address is added without being covered.

**Browsing**

- **FR-007**: `/series` MUST list the public series with at least one public lesson, as cards with title,
  علم, status badge (جارية / مكتملة), lesson count, total hours when known, and the award label when the
  series has one; filter by علم and by status; and sort by latest update (default) or by title
  (`PRD.md` §4.2).
- **FR-008**: `/series/{slug}` MUST show title, علم, description, status, award label, public lesson
  count, total hours when known, last lesson date, the matn PDF when there is one, sharing, and the
  lessons with number, title, date, duration and kind (فيديو / صوت), 50 to a page, in number order with a
  newest-first choice (`BR-C9`, `BR-C10`, `PRD.md` §4.3).
- **FR-009**: `/series/{slug}/{number}` MUST show the lesson: media, title, date, duration, the mosque's
  name when it is set, description, attachments with type and size, MP3 download, sharing, and the
  previous and next public lessons. On desktop the series' lesson list is beside it (`PRD.md` §4.4).
- **FR-010**: `/lectures` MUST list public standalone items, newest lesson date first, with a choice of
  type (from the admins' list) and of علم; `/lectures/{slug}` MUST be the lesson page without series
  parts (`PRD.md` §4.5).
- **FR-011**: `/category/{slug}` MUST list the public series and the public standalone items of one علم.
- **FR-012**: `/` MUST show, in the order of the artboards: the hero, the ongoing series, the latest
  lessons, this week's lessons, the علوم with their counts, and the footer. A section with nothing to show is left
  out (`PRD.md` §4.1). The اسأل الشيخ card of the artboards MUST NOT be shown before 006 (Q5).
- **FR-013**: The hero MUST present the most recently updated ongoing series (`BR-L1`, state 4); with no
  ongoing series, the most recently updated completed one; with no series, the site's name and mosque
  line. The live states and admin-made promos (states 1–3) are 004.
- **FR-014**: Filters, sort, order and page number MUST be part of the address, so that a view can be
  shared and the browser's back button works.

**Playing**

- **FR-015**: A lesson with video and audio MUST open on the video with a فيديو / صوت فقط switch; with
  only one of them, that one is shown without a switch (`BR-C3`, `BR-C5`).
- **FR-016**: YouTube video MUST use YouTube's privacy-enhanced player, and nothing may be requested from
  YouTube before the visitor presses play.
- **FR-017**: The audio player MUST offer play/pause, −15 s, +15 s, a seek bar, elapsed and total time,
  and the speeds 1, 1.25, 1.5, 1.75, 2, 0.75, keeping the chosen speed on the device (`PRD.md` §4.4).
- **FR-018**: At most one thing plays at a time: starting audio stops video, starting video pauses audio,
  and starting audio in one tab pauses it in the others.
- **FR-019**: Audio MUST continue while the visitor moves between public pages, with the small player on
  every public page except the page of the lesson it holds (Q15).
- **FR-020**: The device's lock-screen and headset controls MUST show the lesson, its series and the
  sheikh's name and offer play, pause, ±15 s and seeking.
- **FR-021**: The position MUST be remembered on the device, for every visitor, and offered on return.
  Listening history MUST NOT be sent to the server or to anyone else (`BR-D3`). The only thing asked is
  whether the one lesson about to be offered is still public (FR-005).
- **FR-022**: A lesson MUST count as heard when 95% of it was played, or when the visitor marks it
  («علّم كمسموع»), and the mark can be taken back. The series page and the lesson list show heard,
  current and not started, and the series' main button continues from the first lesson not heard (Q4).
- **FR-023**: «تحميل MP3» MUST save the file with a readable name instead of opening it (`BR-C6`).
- **FR-024**: When a lesson ends, playback stops; the next lesson is offered, not started (Q16).

**Search**

- **FR-025**: `/search` MUST search titles and descriptions of public series, lessons and standalone items,
  ignoring diacritics, tatweel, the forms of alef, ة/ه, ى/ي, Arabic and Western digits, letter case and a
  leading «ال»; all the words must match (`PRD.md` §4.13).
- **FR-026**: Results MUST be grouped as in the artboard (السلاسل, الدروس) with counts, title matches
  first. The سؤال وجواب group arrives with 006.
- **FR-027**: Search MUST be limited per network address so that it cannot be used to overload the site, and a
  visitor over the limit reads a clear message.

**Schedule and mosque**

- **FR-028**: Admins MUST be able to add, edit, order, switch off and delete weekly entries: day, time
  text, title, optional public series, short note, and an optional notice with an end date that can also
  mark the entry as cancelled (`PRD.md` §4.11, §5.7).
- **FR-029**: `/schedule` MUST show what is filled of the mosque's name, address and map link, the notices in
  force, and the active entries from Saturday to Friday; the home page shows the same entries in short. A notice
  stops showing after its end date in Cairo (`BR-G4`).
- **FR-030**: Every schedule change MUST be admin-only, recorded in the audit log, and protected against
  overwriting another admin's change (`BR-G6`).

**About and settings**

- **FR-031**: Settings MUST gain four fields: mosque name, mosque address, map link, and the line under the
  sheikh's name on `/about`. All four start **empty** and are filled by an admin only. Their values MUST NOT be
  written in code, in a migration or in any seed other than test data (`BR-G7`, Q6).
- **FR-032**: `/about` MUST show the letter mark, the sheikh's name and his line when it is set, the
  biography saved in settings as plain paragraphs, the mosque card of `/schedule` (`PRD.md` §4.12), the
  channels that have a link, and the ask note. With an empty biography the section «ترجمة الشيخ» is not
  shown (Q14).
- **FR-040**: No public page may show a placeholder in square brackets, in the page, its metadata or its structured
  data. A part whose content is missing is left out. An automatic check MUST prove it on every public page with
  empty settings (Q14, constitution VI).

**Finding and sharing**

- **FR-033**: Every public page MUST be readable without JavaScript, have its own title, description and
  canonical address, and a share picture; lessons and items also carry structured data for video or audio
  (`PRD.md` §4.4, §7).
- **FR-034**: The site map MUST list every public page and nothing else. `/search`, admin, account and
  sign-in pages are kept out of search engines.
- **FR-035**: Sharing MUST offer the device's share sheet where there is one, and copy link, WhatsApp and
  Telegram otherwise.

**Design, access and speed**

- **FR-036**: The screens MUST match the artboards named under Design References at 390 px and 1440 px, in
  light and dark. Every screen or state that is not drawn is a listed design decision (constitution II).
- **FR-037**: Pages MUST meet WCAG 2.2 AA: keyboard, visible focus, labelled controls, contrast, targets
  of at least 44 px, no movement for visitors who ask for less motion, and nothing lost or cut when the text is
  enlarged to 200%.
- **FR-038**: Lesson pages MUST score at least 85 for performance and 95 for accessibility in the mobile
  Lighthouse check, with the seeded content (`PRD.md` §7).
- **FR-039**: Public pages MUST NOT ask who the visitor is. Signed-in and signed-out visitors get the same
  page.

### Key Entities

- **Public content**: the published part of what 002 stores, as defined in FR-001. It is a view of the same
  records, not a copy.
- **Listening record** (on the visitor's device only): lesson, position, whether it was heard, when it was
  last played.
- **Schedule entry**: day of the week, time text, title, optional series, note, order, active or not, and an
  optional notice with an end date and a "cancelled" mark.
- **Mosque details** (part of the settings): name, address, map link; each may be empty.

## Design References

Pictures in `design/screens/`, exact values in `design/prototype/`:

- **Main**, **HomeDesktop**: home, in the "no live" state (`liveNow: false`), without the اسأل الشيخ card.
- **Series**: `/series` and `/lectures`. **SeriesDetail**: series page without the exam card.
- **Lesson**, **LessonDesktop**: lesson page, both media views, without the exam card.
- **MiniPlayer**, and the bottom player bar of **HomeDesktop**: the small player.
- **Search**: without the سؤال وجواب group. **Schedule**, **About**: as drawn.
- **Menu**, **NavBar**: built in 001; only their links' targets come alive.

Undrawn, therefore design decisions for the review. Each follows the pattern named:

| Decision | Pattern followed |
|---|---|
| D1 Status filter and sort on `/series`; علم filter on `/lectures` | the drawn chip row, plus one small sort button |
| D2 `/category/{slug}` | title header of Series, its cards, then its lecture rows |
| D3 Desktop versions of `/series`, `/series/{slug}`, `/lectures`, `/search`, `/schedule`, `/about` | HomeDesktop's header, 1200 px container and cards |
| D4 Loading, empty, error and "not found" states of every page | the kept `EmptyState` and `ErrorState` components |
| D5 Resume line in the player («هنكمّل من 12:40» and «من الأول») | the time row of the audio panel |
| D6 Pages beyond the first 50 lessons | the drawn «الدروس 9 – 42» row |
| D7 Share menu when the device has no share sheet | the sheet of the Menu artboard |
| D8 Hero with one button (no exam yet) and hero with no series | the promo state of Main |
| D9 Settings tab «الجدول» and its form | AdminSettings tabs and fields |
| D10 New fields in the عام tab of settings | AdminSettings fields |
| D11 The small player on the page of another lesson | MiniPlayer (Q15) |
| D12 Day names at weight 600 where the prototype has 700 | `DESIGN_SYSTEM.md` type rules |
| D13 `/about` and `/schedule` with some or all settings empty; the biography as plain paragraphs, without the dashed frame that the prototype draws around its placeholder; the mosque card on `/about`, which the PRD asks for and the artboard does not draw | the same screens with the part left out; the mosque card of Schedule |

## Business Rules

Traces to: `PRD.md` §3, §4.1–§4.5, §4.11–§4.13, §5.7 (schedule, about), §7, §8 (M3); `BR-G1`–`G4`, `G6`,
`G7`; `BR-C1`–`C6`, `C9`–`C12`; `BR-L1` (state 4); `BR-W1` (label only); `BR-D3`.

`[PROPOSAL]` choices made here (Ahmed may object):

- A lesson counts as heard at 95% of its length, or when marked by hand.
- The hero's last fallback in `BR-L1` is an ongoing series. When there is none, the newest completed series is
  shown, then the site's name (FR-013). The order of states 1–4 is unchanged.
- "Adjustable text size" in `PRD.md` §7 is read as: the browser's own text size and zoom work up to 200%. The
  prototype draws no control for it.
- "Last updated" of a series is its newest public lesson's date; ties go to the newest publication.
- A series is found in search by its own words, or when at least three of its public lessons match.
- Search needs at least two letters, and shows up to 10 series and 30 lessons.
- Schedule entries are deleted for good (with an audit record), not kept in the trash.
- Up to 500 lessons are remembered on a device; the oldest are forgotten first.

Words in the interface that the prototype does not have are written in its tone and listed in the review
notes. No religious text is written: titles, descriptions, notices, the biography and the mosque's details come from
the admins.

## Assumptions that depend on 002

002 is on branch `002-content-admin`, read at commit `b3584ad`. Its first review asked for changes; the
fixes are pushed (`f8c73d5..8d528a9`) and wait for a second review, so any of these can still move. Those
fixes changed no table and nothing that 003 reads. The builder checks each line against the merged code
before starting (task T002).

| # | 003 assumes | If 002 changes it |
|---|---|---|
| A1 | 002 is merged into `main` before 003 is built, and 003 is then rebased on it | the build does not start |
| A2 | 002 ends with migration `0002`; 003 adds `0003` | take the next free number |
| A3 | Tables `categories`, `item_types`, `series`, `items`, `item_attachments`, `site_settings` and their columns as in `0002_content` | adjust the public views, which are the only place that reads them |
| A4 | States are `draft`, `published`, `hidden`; deletion is `deleted_at`; publishing needs a playable medium | adjust the one visibility rule and its test table |
| A5 | Hiding, drafting or deleting a series does **not** change the state of its lessons (a delete does set their `deleted_at`). This is why FR-001 checks both | the rule stays correct if 002 starts to cascade |
| A6 | Restoring brings a record back in its earlier state, so a restored published lesson is public again at once | tell the admin in the trash screen |
| A7 | Lessons have no address name; they are found by series and number. Standalone items have a unique address name. Changing an address name or number breaks old links | redirects would become a new requirement |
| A8 | A file is on the public bucket under a random address as soon as it is checked, **before** its lesson is published, and stays there while the lesson is hidden (Q11) | FR-001 is about pages and data; the files follow 002 |
| A9 | Public files are cached for one year. 002 now records "clear the address on delete and hide, or a shorter time" as a decision before the first deployment | no change in 003; 009 builds what Ahmed decides (Q11) |
| A10 | A replaced or removed file is kept for 30 days, so a page that is already open keeps playing | shorten the claim about open pages |
| A11 | Deleting for good after 30 days works, also after a storage error (fixed in `b511aeb`, waiting for the second review) | fixed in 002, not here |
| A12 | The copy to the public bucket can also set a download file name (FR-023). 003 adds this to 002's code | the download needs another way |
| A13 | Audio has a measured duration; a YouTube-only lesson has none until 004 | totals become available earlier |
| A14 | R2 video cannot be chosen until 005, and whether a YouTube video can be embedded is not checked until 004 | the lesson page gains the R2 player in 005 |
| A15 | MP3 files are published exactly as uploaded, at any bitrate up to 500 MB | a re-encoding step would help phones |
| A16 | `GET /site-settings` is public, is kept for up to 60 s, and leaves out the biography "until 003". Settings changes refresh the pages at once; content changes refresh nothing | FR-004 does not rely on it |
| A17 | The settings screen, its tabs, tables, forms, conflict message and unsaved-changes guard can be reused for the schedule | the schedule screen takes longer |
| A18 | Schedule changes can be written to the audit log under the existing `SETTINGS` module, and guarded by the existing admin check | add a module value |
| A19 | The frozen list of API routes and the permission sweep exist; every new route must be added to them | none |
| A20 | The session check has a small shared budget, and all page rendering counts as one client. Public pages therefore never ask for the session (FR-039) | none |
| A21 | The test stack (MinIO, seeded admin, silent MP3 fixtures, picture harness) works as in 002. The pictures of 002's admin screens are accepted (T063 of 002) | rebuild what is missing |
| A22 | 002's accepted pictures include `/`, `/#menu` and `/series`. 003 replaces them on purpose, after Ahmed accepts the new screens | none |
| A23 | An email on the admins list becomes an admin only after its owner sets a new password from the emailed link (`1246fa7`, `BR-A6`). Tests of 003 that need an admin use the seeded one, not a new sign-up | re-check A18 and the seed |
| A24 | 002 left the sheikh's photo and the logo "for 003" and shows the photo disabled in settings | see Q7 |

## Questions and answers

Answered by Ahmed on 2026-12-22. Q5, Q6 and Q14 differ from what was recommended; the others are the
recommendations as accepted.

| # | Question | Answer | Changes |
|---|---|---|---|
| Q1 | The schedule needs an admin screen and no feature owns it. Build it in 003? | **Yes**, a small tab «الجدول» in الإعدادات, so the accepted sidebar stays as it is | US7, FR-028 |
| Q2 | Time as text («بعد المغرب») or as a clock time? The prototype has text, `ARCHITECTURE.md` has `start_time` | **Text**, because the times follow the prayers. One mosque for all entries, taken from settings. A notice has an end date and disappears by itself | FR-028, `ARCHITECTURE.md` §4 |
| Q3 | Admin-made promos for the hero (picture, title, button, dates): in 003 or in 004? | **004**, with the live screen they share. 003 shows the automatic hero, the most recently updated ongoing series | FR-013 |
| Q4 | «علّم كمسموع», «سمعت 2 من 42» and «أكمل من الدرس 3»: the PRD gives them to students. Give them to everyone now, on the device? | **Yes**, on the device without an account. 007 syncs them for students | FR-021, FR-022 |
| Q5 | The اسأل الشيخ card on the home page leads to a "coming soon" page until 006 | **Hidden** on the home page until 006 builds the form. The other ways to `/ask` (menu, bottom bar, desktop header, the note on `/about`) stay for now; see [Before going online](#before-going-online) | FR-012 |
| Q6 | Mosque name, address, map link and the line «مدرّس بمسجد الدفراوي» are not in settings. Add them? | **Yes**, as fields in the عام tab. The admin fills them. They start empty, no value is invented, and an empty one is not shown. The existing `mosque_line` keeps its value | FR-029, FR-031 |
| Q7 | The sheikh's photo and logo: 002 left the upload for 003, and OQ-12 says no photo until he decides | **No photo**; the letter «ش» as drawn. Build the upload when he decides | A24 |
| Q8 | An admin can upload a series cover, but the prototype draws every card with the pattern and the title | **Pattern everywhere on the site**; the uploaded cover is the picture shown when the link is shared | FR-007, FR-033 |
| Q9 | `/lectures/{id}-{slug}` would carry a long technical id | **`/lectures/{slug}`**, already unique in 002 | FR-010, `PRD.md` §3 |
| Q10 | Latest lessons: the PRD says 10, the prototype draws 3 on mobile and 5 on desktop | **5 on both**, ordered by lesson date. The rest are one tap away | FR-012, `PRD.md` §4.1 |
| Q11 | The MP3 of a hidden or deleted lesson still opens for someone who saved the direct file link (the address cannot be guessed, and the media is public by `BR-C6`). 002 asks the same question about the one-year stored copies. Clearing those copies does not close the link of a hidden lesson, because the file itself is still there | **Accept** for hidden lessons: the lesson disappears from the site, the saved link still opens. For deleted lessons, the file goes after 30 days and 009 clears its stored copies at that moment | A8, A9 |
| Q12 | Show «عليها إجازة» and «عليها شهادة» before exams exist? | **Yes**, the label only, as drawn. The exam card waits for 007 | FR-007, FR-008 |
| Q13 | Lessons that are only on YouTube have no duration until 004. What about the series' total hours? | **Hide the hours** until every public lesson has a duration, so the number is never wrong | FR-007, FR-008 |
| Q14 | The biography is empty until the sheikh writes it | **Hide the section** while it is empty. No placeholder in square brackets on the published site | FR-032, FR-040 |
| Q15 | The small player on another lesson's page: the design system hides it on the lesson page, but then the playing lesson could not be paused there | **Hide it only on the page of the lesson it holds** | FR-019, `DESIGN_SYSTEM.md` |
| Q16 | When a lesson ends, start the next one by itself? | **No**, offer it with one tap, to save the visitor's data. A "keep playing" choice can come later | FR-024 |
| Q17 | `/category/{slug}` is in the site map of the PRD but not drawn | **A simple page**: the علم's series, then its standalone items | FR-011, D2 |
| Q18 | Filter by status, sorting, and علم on lectures are in the PRD but not drawn | **A second chip row and one small sort button** in the same style | FR-007, FR-010, D1 |

## Before going online

003 publishes nothing: 009 puts the site online, and `PRD.md` §8 lets 009 move earlier, even before 006. In that case this
has to be settled first:

| Decision | Who | When |
|---|---|---|
| Hide the links to اسأل الشيخ (menu, bottom bar, desktop header, the note on `/about`) until 006, or leave them on the "coming soon" page? Until it is taken, they stay | Ahmed | **Before any publication that comes before 006.** Such a publication must not go ahead without it |

If 006 is built before the site goes online, the question falls away. T073 writes it into the 009 row of `PRD.md` §8, so
that the planner of 009 meets it there.

## Out of scope

Live hero, promos admin, YouTube data (004); R2 video (005); Ask form, the ask card on the home page, Q&A
pages and their search group (006); accounts, synced progress, exam card and exam pages (007); awards and
the verify page (008); domain, CDN rules and file clearing (009). Also: redirects for changed addresses,
play and view counters (`BR-D3` allows them, and no feature owns them yet), podcast feeds, favourites,
transcripts, Hijri dates.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: On a phone, a new visitor gets from the home page to a playing lesson in at most three taps.
- **SC-002**: In the full table of series states and lesson states, across every public address, search,
  the counts and the site map, zero unpublished records appear.
- **SC-003**: After an admin hides or deletes a lesson, the next load of any public page no longer shows it,
  in 100% of the tested pages.
- **SC-004**: Audio continues without a gap across at least five page changes, and resumes within 5 seconds
  of the saved place after the browser is closed and reopened.
- **SC-005**: All spellings in the test list (at least 20 pairs) return the same results.
- **SC-006**: Lesson, series and home pages score at least 85 for performance and 95 for accessibility in the
  mobile Lighthouse check.
- **SC-007**: With 600 lessons and 200 standalone items, every public page is ready on the server within
  300 ms, and search answers within 300 ms.
- **SC-008**: Every built screen is approved by Ahmed next to its artboard at 390 px and 1440 px, light and
  dark, and the automatic accessibility check finds no violation.
- **SC-009**: An admin publishes a cancellation notice in under one minute from a phone.

### Verification

How each acceptance criterion is checked (constitution VII). "Sweep" is the visibility check of FR-006.

| Criteria | Kind |
|---|---|
| US1 1–5, FR-001–FR-006, SC-002, SC-003 | integration (sweep) and end-to-end |
| US2 1–8, FR-007–FR-009, FR-014–FR-018, FR-023, SC-001 | integration for the data, end-to-end for the journey, visual for the screens |
| US3 1–6, FR-019–FR-022, FR-024, SC-004 | unit for the stored record, end-to-end for sound and resume, by hand on one iPhone and one Android phone for the lock screen |
| US4 1–5, FR-012, FR-013 | integration, visual |
| US5 1–3, FR-010, FR-011 | integration, end-to-end, visual |
| US6 1–4, FR-025–FR-027, SC-005 | integration with the spelling list, end-to-end |
| US7 1–5, FR-028–FR-030, SC-009 | integration with a fixed clock, the permission sweep, end-to-end |
| US8 1–5, FR-031, FR-032, FR-040 | integration, end-to-end with empty and with filled settings, visual |
| FR-033–FR-035 | end-to-end on the page source; by hand for the WhatsApp preview once a public address exists (009) |
| FR-036, FR-037, SC-008 | visual, axe, by hand with the keyboard |
| FR-038, SC-006, SC-007 | Lighthouse in CI, integration with 800 records |
| FR-039 | end-to-end |

## Assumptions

- About 600 lessons and 200 standalone items at launch, and up to 600 lessons in one series.
- Visitors use current mobile browsers (Safari on iOS 16 or later, Chrome on Android) and current desktop
  browsers.
- A visitor's device is personal enough for a listening history to be kept on it; clearing the browser's data
  clears it.
- The channel links and the names come from settings, as built in 002.
- Test pictures use the prototype's sample titles, and its bracketed texts as the biography and the address, in test data
  only (constitution VI).
