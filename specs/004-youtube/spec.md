# Feature Specification: YouTube and Live

**Feature Branch**: `004-youtube`

**Created**: 2026-12-22

**Status**: Plan approved, part A built. Ahmed accepted the answers to Q1–Q14 and all screens on 2026-12-23 (see
[Questions and answers](#questions-and-answers)).

**Input**: User description: "004-youtube: playlist import, sync, live detection, live hero, manual override. Tests use a
fake YouTube API." (PRD milestone M4)

## Context

The sheikh's lessons are on YouTube today. After 002 an admin can add them one by one by pasting a link; a series of 100
lessons means 100 times. 004 lets an admin paste one playlist link and get the whole series, keeps it up to date by itself,
and shows a live lesson at the top of the home page while it is running.

Ahmed's order of 2026-12-22 is 003, then 009, then 004. So this plan builds on a site that is already online: its database
has real content, it has a release procedure for a database change, and its web server has a list of addresses that a page may
embed.

What comes later: video uploaded to R2 (005), اسأل الشيخ and the dashboard (006), accounts and exams (007), awards (008).

## Clarifications

### Session 2026-12-22

Ahmed was asleep while this was written. He allowed ordinary questions to take the recommendation until he could answer.
All of them are in one list, Q1–Q14, under [Questions and answers](#questions-and-answers). None of them changes a
`[DECIDED]` rule; Q1 changes a `[PROPOSAL]` (`BR-Y4`), and says why. Decided before this session:

- Q: Where do promos for the hero belong? → A: 004, with the live screen they share (003, Q3).
- Q: What about the hours of a series whose lessons are only on YouTube? → A: hidden until every public lesson has a
  duration (003, Q13). 004 brings the durations.
- Q: May a public page show a placeholder? → A: Never (constitution VI, 2026-12-22).

### Session 2026-12-23

- Q: Q1–Q14? → A: all fourteen as proposed. Q10 with the text of «الخصوصية» as it is in
  [contracts/ui-routes.md](contracts/ui-routes.md#text-of-the-privacy-page).
- Q: The new and changed screens, D1–D12? → A: accepted, with one change: the button «أو ابني سلسلة بنفسك وارفع على R2» on the
  import page says «أو ابني سلسلة بنفسك».

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Import a whole playlist (Priority: P1)

An admin pastes the link of a YouTube playlist, sees what is in it, chooses the علم and a few settings, and presses
«استورد 24 درس». The series is on the site with its lessons in order.

**Why this priority**: it is how the site gets its content. Without it every lesson is typed by hand.

**Independent Test**: with the fake YouTube, import a playlist of 26 videos, two of them not usable, and open the series on
the public site.

**Acceptance Scenarios**:

1. **Given** a playlist link, **When** the admin presses «اعرض الفيديوهات», **Then** they see the playlist's name and
   channel, how many videos it has, and for each one its number, title, date, length and whether it will be imported or why
   not. Nothing is stored yet.
2. **Given** the preview, **When** they choose the علم and import, **Then** one published series exists with one published
   lesson for each public video that allows embedding, numbered from 1 in the order of the playlist, and a message says how
   many were imported and how many were left out.
3. **Given** a private, deleted or not embeddable video in the middle, **When** the import runs, **Then** it gets no lesson
   and no number, and stays listed in the series' editor with its reason.
4. **Given** the same playlist again, **When** an admin tries to import it, **Then** they are told that it is already there,
   with a link to the series.
5. **Given** a link to a single video, an automatic mix, an unknown or a private playlist, **When** they ask for the videos,
   **Then** a sentence in Arabic says what is wrong with this link.
6. **Given** YouTube stops answering in the middle, **When** the import runs, **Then** nothing is created and the admin can
   press again.

---

### User Story 2 - New videos arrive by themselves (Priority: P1)

The sheikh's team uploads the next lesson to the same playlist. Within about half an hour it is on the site, with the next
number, and nobody opened the admin panel.

**Why this priority**: `BR-Y2` is a decided rule, and a site that must be fed by hand is abandoned.

**Independent Test**: add a video to the fake playlist, let the clock pass, and open the series page.

**Acceptance Scenarios**:

1. **Given** a synced series with 24 lessons, **When** two videos are added to the playlist, **Then** after the next sync
   lessons 25 and 26 are published, in the order of the playlist.
2. **Given** nothing changed on YouTube, **When** the sync runs again and again, **Then** nothing changes on the site.
3. **Given** the admin edited a title, moved a number, hid a lesson, deleted one, or replaced its video, **When** the sync
   runs, **Then** all of that stays as the admin left it, and no lesson is created a second time. When the old video of a
   replaced one later leaves the playlist or comes back, the lesson is not touched.
4. **Given** the playlist gets a video that is still being processed, is scheduled, or is live now, **When** the sync runs,
   **Then** it becomes a lesson only when it can be watched from its beginning.
5. **Given** the admin turns the sync off, **When** a video is added, **Then** nothing happens, and all lessons stay.
6. **Given** an admin does not want to wait, **When** they press «زامن دلوقتي», **Then** they see at once what was added.
7. **Given** the admin added a video by its link, **When** the same video is in the playlist too, **Then** no second lesson is
   made.

---

### User Story 3 - The home page shows the live lesson (Priority: P1)

The sheikh starts a live stream on YouTube. Within about two minutes the top of the home page says «الشيخ الشيمي مباشر الآن»
with a player, also for someone whose page was already open. When he ends it, the page goes back to what it showed before.

**Why this priority**: it is the most visible promise of the site, and must work without anyone pressing anything.

**Independent Test**: start and end a live stream in the fake YouTube, with one page opened before and one after.

**Acceptance Scenarios**:

1. **Given** a live stream on the channel in the settings, **When** a visitor opens the home page, **Then** the hero shows the
   badge, the title, how long ago it began, how many are watching, and the player.
2. **Given** a home page that was open before, **When** the stream starts, **Then** the hero changes without a reload, the
   rest of the page does not jump, and a screen reader says that a live stream began.
3. **Given** a visitor is listening to a lesson, **When** they press play on the live stream, **Then** the sound of the lesson
   pauses.
4. **Given** the stream ended, **When** the site notices, **Then** both pages show the promo or the series again. Only a
   visitor who was watching keeps the player, without the badge, until they leave the page.
5. **Given** YouTube or the background program does not answer for more than five minutes, **When** someone opens the home
   page, **Then** it does not claim that he is live.
6. **Given** a recorded lesson is published as a "premiere", **When** YouTube plays it as if it were live, **Then** the site
   does not call it a live stream.

---

### User Story 4 - Put a live stream from Facebook or Telegram on the site (Priority: P1)

The sheikh is live on Facebook. An admin opens «البث والإعلانات» on a phone, chooses فيسبوك, pastes the link, presses «ابدأ
البث على الموقع», and later «أوقف البث».

**Why this priority**: `BR-L3` is decided, and it is the way out on a day when YouTube is not noticed.

**Independent Test**: on a phone-sized screen start one of each kind, and watch the home page.

**Acceptance Scenarios**:

1. **Given** a Facebook video link, **When** the admin starts it, **Then** the home page shows the badge and Facebook's player,
   which loads only after the visitor presses play.
2. **Given** a Telegram link or another https link, **When** it is started, **Then** the home page shows a card «الشيخ الشيمي
   مباشر الآن على تليجرام» with a button that opens it.
3. **Given** a manual stream is on, **When** YouTube also has a live stream, **Then** the manual one is shown (`BR-L1`).
4. **Given** nobody stops it, **When** six hours have passed, **Then** it ends by itself.
5. **Given** another admin already started one, **When** this admin opens the screen, **Then** they see it and can stop it, and
   cannot start a second.

---

### User Story 5 - A video that disappeared does not leave a broken lesson (Priority: P2)

A video is made private or removed from the playlist. Its lesson leaves the public site, and the admins see that it needs
them.

**Why this priority**: a page with a dead player looks abandoned, but nothing is lost while it waits.

**Independent Test**: remove one video from the fake playlist, and make another private; bring one back.

**Acceptance Scenarios**:

1. **Given** a video is gone in two readings of the playlist, one after the other, **When** the second is finished, **Then**
   its lesson is hidden with the reason "removed from YouTube", never deleted, and the series is marked in the admin list.
2. **Given** YouTube answers with an error, half a list or an empty list, **When** the sync runs, **Then** no lesson is hidden.
3. **Given** more than half of a series would disappear at once, **When** the sync or the daily check runs, **Then** it hides
   nothing and asks an admin to look, in the series list and in the series' editor. The admin can confirm it with one press.
   The same holds for a series that was made by hand or whose sync is off.
4. **Given** the video came back, **When** the admin opens the lesson, **Then** they are told so and can publish it with one
   press. The site never does it by itself.
5. **Given** the lesson has its own sound file, **When** its video is gone, **Then** the admin can publish it as sound only.
6. **Given** the admin decided to keep it published, or hidden, **When** the sync runs again, **Then** their decision stays.

---

### User Story 6 - Announce something at the top of the home page (Priority: P2)

An admin writes an announcement: a title, a line, a picture, a button and its link, and from when to when it shows.

**Why this priority**: until now the hero can only show the newest series. It replaces nothing that is broken.

**Independent Test**: create one for today and one for next week, and read the home page with the clock moved.

**Acceptance Scenarios**:

1. **Given** an announcement whose time has come and no live stream, **When** a visitor opens the home page, **Then** the hero
   shows it; after its last day the automatic series is back.
2. **Given** two at the same time, **When** the page opens, **Then** the one that started later is shown (`BR-L1`, state 3).
3. **Given** an announcement for the future, **When** a visitor reads any public address, **Then** nothing of it can be found.

---

### User Story 7 - Lengths, and an honest answer about embedding (Priority: P2)

Lessons that are only on YouTube show their length, so the series' total hours appear. An admin who pastes a video link is
told whether it can be played on the site before saving.

**Why this priority**: it completes what 002 and 003 left open (002, FR-007; 003, Q13).

**Acceptance Scenarios**:

1. **Given** a series whose lessons are all on YouTube, **When** its page opens after the daily check, **Then** each lesson has
   a length and the series its hours.
2. **Given** an admin pastes a link in the lesson panel, **When** the video exists and may be embedded, **Then** they read
   «التضمين متاح · بيشتغل بمشغّل يوتيوب»; otherwise a sentence says what is wrong. They can save in both cases.

---

### User Story 8 - The visitor can read what the site keeps (Priority: P2)

A page «الخصوصية» says what the site stores and that it uses YouTube's services, with links to YouTube's terms and Google's
privacy policy.

**Why this priority**: YouTube's rules require it from any site that uses its data service. Without it the key may be taken
away, and the import and the live detection with it.

**Acceptance Scenarios**:

1. **Given** any public page, **When** the visitor looks at its end, **Then** there is a link «الخصوصية» that opens the page.

---

### Edge Cases

- **The same video twice in a playlist**: one lesson, at its first place.
- **A video that is a lesson elsewhere on the site already**: it is imported; the preview says in which series it is.
- **A playlist sorted with the newest first**: the preview notices that the dates go down and offers «ابدأ العد من آخر
  القائمة» (Q2).
- **A playlist or videos of another channel**: allowed, with a clear warning; a wrong link would put someone else's words under
  the sheikh's name.
- **More than 1,000 videos**: refused with the number. No series here comes near it.
- **A number that an admin already used for a manual lesson**: the sync goes on from the highest number (`BR-Y6`).
- **A series in the trash**: is not synced. Its playlist can be imported again; then restoring the old series is refused with
  the reason.
- **A lesson deleted for good after 30 days**: the sync still knows its video and does not bring it back.
- **The playlist itself was deleted or made private**: lessons stay, the sync shows an error, and the daily check still looks
  at each video.
- **A live stream that may not be embedded**: the hero shows a card with a button to YouTube instead of a player.
- **Two live streams at once**: the one already shown stays; otherwise the one that began last.
- **A live stream scheduled weeks before**: it is remembered while it waits, so many uploads in between do not hide it.
- **The daily budget at YouTube is used up**: syncs stop until the next day, the live detection is the last to stop, and the
  admin reads it on the screen.
- **No key is configured**: everything that needs YouTube says so in the admin panel. The rest of the site, and the manual live
  stream, work.
- **A description with a WhatsApp link or a phone number**: the description is not copied, and the admin is told which (Q5).
- **Without JavaScript**: the live hero shows the title and a link to YouTube or the platform.

## Requirements *(mandatory)*

### Functional Requirements

**Import**

- **FR-001**: An admin MUST be able to paste a playlist link, as the playlist's own page or a video inside it, and get a
  preview. Links to one video, automatic mixes, and private lists are refused with their own sentences.
- **FR-002**: The preview MUST show the playlist's name, its channel, the number of videos and of those that will be imported,
  and for every video its number to be, title, date, length and state. It stores nothing.
- **FR-003**: A video is imported when it is public, may be embedded, is finished processing, and is not live or scheduled.
  Every other one is left out with one of these reasons: خاص, اتمسح, غير مُدرج, التضمين مقفول, لسه بيتجهّز, بث لسه مخلصش,
  متكرر.
- **FR-004**: The import MUST create the series and all its lessons together or nothing, published, numbered from 1 without
  gaps, in the order of the playlist or from its end if the admin says so. The server reads the playlist again at that moment;
  titles sent by the browser are not trusted.
- **FR-005**: A lesson MUST take its title, description and date from YouTube. The date is the day in Cairo on which the video
  was published. A description that holds a WhatsApp link or a phone number is left empty (Q5).
- **FR-006**: The videos that were left out MUST stay visible in the series' editor with their reasons, and be looked at again
  by the sync.
- **FR-007**: A playlist MUST belong to at most one series that is not deleted.
- **FR-008**: The preview MUST warn when the playlist, or some of its videos, belong to another channel than the one in the
  settings, and when the dates go down.
- **FR-009**: A playlist of more than 1,000 videos MUST be refused.

**Sync**

- **FR-010**: A synced series MUST be compared with its playlist every 30 minutes while it is جارية, every 6 hours when it is
  مكتملة, and at once when an admin asks.
- **FR-011**: A new video that can be imported MUST become a published lesson with the number after the highest one; several
  at once in the order of the playlist, or from its end when the series was imported that way.
- **FR-012**: The sync MUST NOT change the status of a series, a number or the order of lessons, delete or restore anything,
  or create a second lesson for a video it has already handled, whatever an admin did with the first, or for a video that a
  lesson of the series already uses.
- **FR-013**: The sync MUST come back to a video that was left out and make it a lesson once FR-003 allows it.
- **FR-014**: The title, description and date of an imported lesson MUST follow YouTube until an admin changes one of them;
  from then on the admin's text stays (Q1).
- **FR-015**: An admin MUST be able to turn the sync of a series off and on. Turning it off keeps every lesson.
- **FR-016**: A lesson whose video left the playlist, or became private or deleted, MUST be hidden with the reason
  `removed_from_youtube` after it was missing in two complete readings. An error, an incomplete or an empty reading hides
  nothing. Only a lesson that uses the video now is touched, and one whose video an admin picked after it had left the
  playlist only when the video itself is gone. When the videos of more than half of the published lessons of a series are
  missing, and it has four or more, nothing is hidden and an admin is asked. This is counted over the series, never over the
  videos of one run.
- **FR-017**: Admins MUST see which lessons need them and why, in the series list, in the series' editor and on the lesson:
  the video is gone, it is back, or it may no longer be embedded. What an admin then decides is not touched by the sync until
  the video changes again.
- **FR-018**: Every video used on the site MUST be looked at once a day for its length and whether it can still be watched and
  embedded; also those added by hand and those of series without sync. One that is gone in two such checks is treated as in
  FR-016, with the same question to an admin. One day of these checks MUST hide at most **three** lessons and lectures of the
  whole site by itself. When more are missing it hides none of them, and an admin is asked about all of them, in السلاسل
  والدروس (Ahmed agreed to a limit on 2026-12-23, after the review of the build; research R7 has the reason for the number).
- **FR-019**: The lesson panel MUST say whether a pasted video can be played on the site. It informs, and does not prevent
  saving.
- **FR-020**: A lesson without a sound file MUST show the length of its video everywhere a length is shown; one with a sound
  file keeps the length of the sound.

**Live detection and hero**

- **FR-021**: The channel MUST be the one whose link is in the settings. There is no second field for it. The settings and the
  live screen say whether the channel was found.
- **FR-022**: The channel MUST be checked every 90 seconds. Live means: public, begun, not ended, and not a recorded video that
  YouTube shows for the first time.
- **FR-023**: The hero MUST follow `BR-L1`: manual stream, detected stream, announcement, newest ongoing series (003). The
  same order applies to every reader of the state.
- **FR-024**: The live hero MUST show the badge «{الاسم المختصر للشيخ} مباشر الآن» (`BR-L5`), the title, how long ago it began,
  how many are watching when YouTube says so, and the player or the card.
- **FR-025**: Nothing MUST be requested from YouTube or Facebook before the visitor presses play. Only one thing plays at a
  time, with the player of 003.
- **FR-026**: An open home page MUST ask for the state every 30 seconds while it is visible, and at once when it becomes
  visible again, and change its hero without a reload, without moving the rest of the page more than the hero's own height,
  and without losing the keyboard's place elsewhere. A change is announced to screen readers. A stream that the visitor has
  started is never cut off: when it is no longer live, its badge goes and the player stays until they leave the page.
- **FR-027**: A detected stream MUST NOT be shown when the last successful check is older than five minutes.
- **FR-028**: A detected stream that may not be embedded MUST be shown as a card with a button to YouTube.

**Manual stream**

- **FR-029**: An admin MUST be able to start a stream with a platform (يوتيوب, فيسبوك, تليجرام, أخرى), an https link that fits
  the platform, and an optional title, and to stop it. Both work on a phone.
- **FR-030**: At most one manual stream is on. It ends when it is stopped or after 6 hours, whichever is first. A start while
  one is on is refused with the one that is on.
- **FR-031**: YouTube MUST be shown with its player, Facebook with its player or as a card as the admin chooses, Telegram and
  others as a card with the platform's name and a button.

**Announcements (promos)**

- **FR-032**: An admin MUST be able to create, edit and delete announcements: title, text, picture, button text, link, first
  and last day. A link is a page of this site or an https address. Picture and text are optional.
- **FR-033**: Between its days, the one that started last is shown. The days are days in Cairo (`BR-G4`). Before and after,
  nothing of it is readable without an admin's session.

**YouTube's limits, failures and rules**

- **FR-034**: No public page or public address MUST ever wait for YouTube or Facebook. They read only what the site stored.
- **FR-035**: Every request to YouTube MUST be counted. At 5,000 units on one day (half of the allowance, `BR-Y8`) the syncs
  stop until the next day; previews, imports and checks by an admin stop at 8,000; the live detection never stops by itself.
  The count is on the live screen.
- **FR-036**: What the site keeps from YouTube MUST be refreshed at least every 30 days, or deleted. Data about a video that no
  lesson and no playlist uses is deleted, and so are the titles of left-out videos when the sync is turned off. The texts of
  lessons stay (Q1).
- **FR-037**: The key MUST be known only to the server's two programs. It is in no log, no error, no answer and no address.
  Production refuses to start with the fake YouTube.
- **FR-038**: A public page «الخصوصية» MUST say what the site stores, that it uses YouTube API Services, and link to
  YouTube's terms and Google's privacy policy; the end of every public page links to it (Q10).

**Rules for all of it**

- **FR-039**: Everything an admin does here MUST be checked on the server, limited, and written to the audit log (`BR-G6`).
  What the sync changes in lessons is written there too, as the system.
- **FR-040**: `BUSINESS_RULES.md` (`BR-Y4`, `BR-L7`), `PRD.md` §5.2, `ARCHITECTURE.md` §4 and §5.1 and `OPERATIONS_COSTS.md`
  MUST match what is built, in the same commits.
- **FR-041**: «استيراد من يوتيوب» and «البث والإعلانات» MUST be in the admin menu again (009 took them out), and the
  production files of 009 MUST know the key, the address of Facebook's player, and two new alerts: no successful live check
  for 30 minutes, and a synced series without a successful sync for 24 hours.

### Design decisions for Ahmed

Artboards: **AdminImport**, **Admin** (the live tab), **AdminSettings** (channels), **AdminContent**, **Main** and
**HomeDesktop** with `liveNow`. What they do not draw, or what differs:

| # | Difference | Follows |
|---|---|---|
| D1 | Import: a switch «ابدأ العد من آخر القائمة», warnings above the table, and «اعرض الباقي» for the videos after the tenth | AdminImport |
| D2 | Import on a phone: settings under the table; the table keeps number, title and state, and puts date and length under the title | the tables of 002 |
| D3 | Series form: a block «يوتيوب» with the switch, the last sync, «زامن دلوقتي», and the videos left out with their reasons | AdminImport's switch, AdminContent's panel |
| D4 | A lesson with a missing video: a box above its form with the reason and its buttons («انشره تاني», «خليه صوت بس وانشره», «سيبه مخفي»). When more than half of a series is missing: one box above its lessons, with one button. In the series list, a small label «محتاج مراجعة» with the number | the notice of 002 |
| D5 | The live screen on a desktop: the detection and the manual stream in the first column, the announcements in the second. The artboard draws the phone only | Admin, AdminSettings |
| D6 | The manual stream has a fourth platform «أخرى» and an optional title (both in `PRD.md` §5.3, not drawn), and for Facebook the choice «مشغّل» or «كارت» | Admin |
| D7 | Announcements: list and form | the schedule tab of 003 |
| D8 | Hero with an announcement: the drawn promo without its pill; its picture takes the place of the facts from 1024 px, and is above the title on a phone | Main, HomeDesktop |
| D9 | Hero with a card, for Telegram and others | the drawn panel, with a button |
| D10 | Live hero: the line «بدأ منذ 14 دقيقة» without «مسجد الدفراوي» (Q9), and the title in one piece, because YouTube gives one title | Main, HomeDesktop |
| D11 | Settings, channels: the drawn line «متوصلة · البث والدروس الجديدة بيتسحبوا لوحدهم», and three more for a link that was not understood, a channel that was not found, and no key | AdminSettings |
| D12 | The page «الخصوصية», and its link in the footer of every public page | About |

D12 changes the end of every accepted public picture. Their baselines are replaced once, after Ahmed accepts.

### Key Entities

- **Playlist video**: a video that a series' playlist has or had: its place, whether it became a lesson or why not, since when
  it is missing. It outlives the lesson, so that nothing comes back by itself.
- **Video facts**: length, whether it can be watched and embedded, and when that was last read. One for each video on the site.
- **Live state**: one record: the channel, the stream that is on now if any, and the last successful check.
- **Manual stream**: platform, link, title, who started it, when it ends, when it was stopped.
- **Announcement (promo)**: title, text, picture, button, link, first and last day.
- **Daily use**: how many units of YouTube's allowance were used on a day.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: From pasting the link to the published series an admin needs under one minute for a playlist of 26 videos, and
  every usable video is there, once, in the right order.
- **SC-002**: A video added to a playlist is a public lesson within 35 minutes.
- **SC-003**: A live stream is on the home page about 2 minutes after its start (`BR-L2`), also on a page that was already
  open; the same after its end. "About" is the time that YouTube itself needs to show it, which T064 measures.
- **SC-004**: 100 syncs of an unchanged playlist change 0 records.
- **SC-005**: An admin with a phone starts a manual stream in under 30 seconds from opening the screen, and the next visitor
  sees it.
- **SC-006**: With 10 ongoing and 10 completed series of 200 videos each, a normal day uses under 5,000 units.
- **SC-007**: With YouTube switched off for a day: 0 public pages fail, 0 lessons are hidden, 0 lessons are lost.
- **SC-008**: Opening every public page makes 0 requests to YouTube or Facebook.
- **SC-009**: A search of the logs, the answers and the pages of the whole test run for the key finds it 0 times.
- **SC-010**: One day after the release, every series whose lessons are all public on YouTube shows its hours.

## How each requirement is checked

"Fake" is the stand-in for YouTube that this feature builds (research R3). The real YouTube is asked only by hand, in part B.

| Requirements | How |
|---|---|
| FR-001–FR-009, US1 | unit (links, choice of videos), integration with the fake, end-to-end, pictures; once by hand with a real playlist |
| FR-010–FR-015, US2 | integration with the fake and a moved clock; end-to-end for one new video |
| FR-016–FR-017, US5 | integration: gone, back, half a list, error, empty list, half of the series in the sync and in the daily check, a replaced video; end-to-end for the three buttons and the confirmation |
| FR-018–FR-020, US7 | unit and integration; end-to-end for the hours of a series; pictures |
| FR-021–FR-028, US3 | integration for the state machine; end-to-end with one page opened before and one after; axe; by hand with a real test stream |
| FR-029–FR-031, US4 | unit for links, integration, end-to-end at 390 px; by hand with a real public Facebook video |
| FR-032–FR-033, US6 | integration with a moved clock, the visibility sweep of 003, end-to-end, pictures |
| FR-034, SC-007, SC-008 | the fake switched off during the public end-to-end run; a browser test that fails on any request to another host |
| FR-035, FR-036, SC-006 | integration that counts the units of a made-up day; unit for the day that begins at midnight in California |
| FR-037, SC-009 | `expose-guard`, unit tests of the error texts, a search through the logs of the end-to-end run |
| FR-038, US8, D12 | end-to-end, pictures; the text by Ahmed |
| FR-039 | the permission sweep and the audit tests of 002 |
| FR-040, FR-041 | docs-guard, the navigation test and the rehearsal of 009, the reviewer |
| SC-001, SC-004 | integration and end-to-end |
| SC-002, SC-003, SC-005, SC-010 | in the end-to-end run with short times, and by hand on the real site, written into `launch-record.md` of this feature |

## Questions and answers

Ahmed accepted all of these as proposed on 2026-12-23.

| # | Question | Answer | Changes |
|---|---|---|---|
| Q1 | `BR-Y4` proposes that a title changed on YouTube later is not brought over. YouTube's rules say that stored data must be refreshed or deleted after 30 days, and should follow changes | **Follow YouTube until an admin edits the lesson on the site**, then keep the admin's text. Local edits still always win. A hidden lesson whose video is gone keeps its title (`BR-Y3`: never deleted); read strictly, YouTube's rule would have it deleted, but it is the sheikh's own title. The same when the site has no working key for 30 days: the lessons keep their titles, descriptions and dates, although nobody could refresh them | FR-014, FR-036, `BR-Y4` |
| Q2 | Some channels keep playlists with the newest video first. `BR-Y1` numbers by playlist order | **The order of the playlist, with a switch to count from its end.** Off by default; the preview suggests it when the dates go down | FR-004, D1 |
| Q3 | Are imported series public at once? | **Yes, as drawn** («24 درس منشور»). Whoever wants to check first hides the series after | FR-004 |
| Q4 | A video that is "unlisted" inside a public playlist | **Left out**, with the reason. `BR-Y1` says public videos; unlisted may mean "not for everyone" | FR-003 |
| Q5 | YouTube descriptions often end with phone numbers and WhatsApp links. The site never shows the sheikh's personal WhatsApp | **Leave such a description empty** and name the lesson in the report. The site does not cut or rewrite text (constitution VI) | FR-005 |
| Q6 | A lesson has its own sound file, and its video disappears. Hide it all the same? | **Yes, as `BR-Y3` says**, and offer «خليه صوت بس وانشره» with one press | FR-016, US5 |
| Q7 | Announcements have a link but no text for the button in `BR-L7` | **The admin types it**, up to 30 letters. Empty means «التفاصيل» | FR-032, `BR-L7` |
| Q8 | Facebook plays on the site only when the video is public, and tells us nothing. Player or card? | **The player, with a choice to show a card instead.** The admin sees the same preview before starting | FR-031, D6 |
| Q9 | The drawn live hero says «مسجد الدفراوي». The site cannot know where he is speaking from | **Leave the place out.** Nothing is claimed that nobody entered | D10 |
| Q10 | YouTube requires a privacy page and a link to its terms. The site has none | **Add «الخصوصية»**, with facts only. The text is in [contracts/ui-routes.md](contracts/ui-routes.md#text-of-the-privacy-page); Ahmed read and accepted it | FR-038, D12 |
| Q11 | Who owns the Google project that holds the key? | **The project's own email**, as for every other account (009, Q14) | owner-checklist |
| Q12 | How often are completed series compared? `ARCHITECTURE.md` suggests slowing them down when needed | **Every 6 hours.** It keeps the daily use under half of the allowance from the start | FR-010 |
| Q13 | `BR-Y3` puts the marks on the dashboard, which does not exist before 006 (009, Q15) | **In السلاسل والدروس for now.** 006 reads the same numbers for its dashboard | FR-017, D4 |
| Q14 | A recorded lesson published as a "premiere" looks live to YouTube | **It is not called live.** The badge would be untrue | FR-022 |

## Out of scope

- Comments, likes, view counts of videos, thumbnails from YouTube, channel statistics.
- Copying video or sound from YouTube (`BR-C8`), and moving old content by hand (010).
- Connecting a playlist to a series that exists already. A series made by hand stays by hand.
- Knowing by itself that Facebook or Telegram is live. Neither tells it without an app of its own and an approval.
- Adding the recording of a live stream to a series, unless it is in a synced playlist (`BR-L6`).
- A countdown to a scheduled stream, notifications when a stream starts (phase 2 of the PRD).
- The dashboard (006): the live pill, "محتاج منك" and "service health" read what this feature stores.
- Age limits and countries in which a video is blocked. YouTube's own message appears in the player, and the link to YouTube
  is under it (003).

## Assumptions

What 004 relies on, read in the code of `003-public-site` at `d7dc083` on 2026-12-22, and in the plan of 009. Neither is
merged yet; T001 checks what moved.

| # | 004 relies on | In the code |
|---|---|---|
| A1 | `series` has `youtube_playlist_id`, `sync_enabled`, `last_synced_at`; `items` has `locally_edited` and the reason `removed_from_youtube` | ✅ `0002_content`. No code reads or writes them, except `sync_enabled` for a badge |
| A2 | `locally_edited` is false for all lessons that exist | ⚠️ All of them were typed by an admin, so the migration sets it to true. Without that the first daily check would replace their titles |
| A3 | A lesson's length is the length of its sound | ✅ `UpdateItem` clears it when the sound is removed. So the length of a video is kept elsewhere, and the public view joins the two (research R7) |
| A4 | Public pages read content only through two views | ✅ `0003_public_site`, guarded by a test. The migration replaces `public_items`; no public code changes for the lengths |
| A5 | Asking to hide a lesson that is hidden does nothing | ⚠️ `SetItemState` returns early. «سيبه مخفي» has to change the reason, so this gets one more case |
| A6 | Items are deleted for good after 30 days | ✅ `Purge`. The memory of a playlist's videos must not be deleted with them (research R5) |
| A7 | The number of a lesson may collide with an admin's | ✅ The database refuses it; the sync locks the series first and tries again on its next run |
| A8 | The worker runs small loops over the database, safe with two workers | ✅ `runContentPurge` and its neighbours. The three new loops have the same shape |
| A9 | An audit event can come from the system | ✅ `CONTENT_PURGED` has the role `SYSTEM`. The content service itself always writes an admin; it learns the other case |
| A10 | The home page's hero has a `kind` | ✅ `series` and `none`. 004 adds `promo`, and a second field `live` beside the hero, so that an open page can go back to what it showed without asking again |
| A11 | The YouTube panel loads nothing before the press | ✅ `components/player/youtube-frame.tsx`. The live hero uses it |
| A12 | The channel's link is in the settings | ✅ `youtube_url`, any https address. It may be a link that names no channel; the worker says so |
| A13 | An HTTP answer may take 30 seconds | ✅ `HTTP_WRITE_TIMEOUT`. A preview of 1,000 videos is planned for under 15 |
| A14 | The end-to-end run starts the API and the worker itself, one run at a time | ✅ `e2e/global-setup.ts`. The fake is a third program there |
| A15 | 009 is merged first: `opensIn` in the navigation list, `deploy/`, `providers.env`, the security headers with a list of frames, `host-check.sh`, and releases that change the database | ❌ Not on this branch. If 004 is built before 009 after all, T050 moves into 009's tasks |
| A16 | The file of an announcement's picture can be attached and retired like a cover | ✅ `media.AttachTx` takes any owner; the daily clean-up looks at the owner, not at the table |
