# Feature Specification: Our Own Video

**Feature Branch**: `005-own-video`

**Created**: 2026-12-24

**Status**: Plan written, waiting for a review and for Ahmed's answers (see [Questions and answers](#questions-and-answers))

**Input**: User description: "Plan spec 005: uploading our own video (M5)." with Ahmed's direction: "reuse the Gradex video
pipeline and take only what we need. … Do not design a new one." (PRD milestone M5)

## Context

Every video on the site comes from YouTube today. The form of a lesson shows a second choice, «رفع على R2», which has been
switched off since 002. 005 switches it on: an admin uploads a video file, the server prepares it for phones and computers,
takes a sound file out of it, and visitors watch it in the site's own player.

The pipeline that does this came from Gradex and is in the repository since 001 (`backend/internal/media`,
`frontend/src/components/media`). 002 already uses half of it, for sound files, PDFs and covers. 005 uses the other half,
repairs what does not fit a long lecture on a small server, and removes what this site does not need. [plan.md](plan.md)
begins with the list of the parts.

The server is chosen and not bought yet: 4 processors, 8 GB of memory, 100 GB of disk (009, Q1). The site, the database and
the preparing of videos share it.

What comes later: the dashboard with "a video failed" (006), exams (007).

## Clarifications

### Session 2026-12-24

This was written without a conversation. Every question that belongs to Ahmed is in one list, Q1–Q13, under [Questions and
answers](#questions-and-answers), with the answer the plan assumes. None of them changes a `[DECIDED]` rule. Decided before
this session:

- Q: Where does the pipeline come from? → A: from Gradex, as it is in this repository. Only what is needed; no new design
  (Ahmed, 2026-12-24).
- Q: Are playback addresses signed or protected? → A: no. The files are public (`BR-C6`, `[DECIDED]`).
- Q: May a YouTube video be copied into our storage? → A: never automatically (`BR-C8`, `[DECIDED]`). An admin uploads a
  file that they have.
- Q: Is there a second copy of sound and video? → A: no (009, Q13, `[DECIDED]` 2026-12-23).
- Q: May an admin's screen say "R2"? → A: no. Ahmed took it off the import page on 2026-12-23, and asked here for words for
  the rest.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Upload a video to a lesson (Priority: P1)

An admin opens a lesson, chooses «فيديو مرفوع», picks a file of 3 GB and goes on working in other pages of the admin panel.
The line at the bottom says how much has arrived. The connection drops for a minute and the upload goes on by itself. After
the last byte the admin can close the browser.

**Why this priority**: nothing else in this feature exists without a video that arrived whole.

**Independent Test**: upload a file of some hundred MB against the local storage with the network cut twice, once for a
minute and once by closing the tab.

**Acceptance Scenarios**:

1. **Given** a saved lesson, **When** the admin chooses a video file, **Then** the upload starts at once, belongs to this
   lesson from its first byte, and shows a percentage. The other fields of the lesson can be saved meanwhile.
2. **Given** an upload is running, **When** the admin moves to another page of the admin panel, **Then** it goes on, and a
   line at the bottom of every admin page shows it.
3. **Given** the connection drops, **When** it comes back within two minutes, **Then** the upload goes on without a press.
   After a longer cut it waits and offers «كمّل الرفع». Parts that arrived are not sent again.
4. **Given** the browser was closed at 40%, **When** the same admin opens the lesson, also on another computer, **Then** the
   lesson says that the upload stopped and which file it was. Choosing the same file goes on from the parts that arrived.
5. **Given** a file that is too large, empty, or not an MP4 or MOV by its first bytes, **When** it is chosen, **Then** a
   sentence says so before anything is sent.
6. **Given** the last byte arrived, **When** the admin closes the browser, **Then** checking and preparing go on without them.
7. **Given** an upload is running, **When** the admin presses «إلغاء الرفع» and confirms, **Then** the parts are removed
   from the storage within the hour, and the lesson is as it was before.

---

### User Story 2 - The video is prepared, and the site stays fast (Priority: P1)

The server prepares one video after the other. The admin sees each step in the table of lessons, on any computer. Visitors
notice nothing.

**Why this priority**: a video that cannot be prepared on this server cannot be shown, and a site that gets slow while it
works is worse than a site without own videos.

**Independent Test**: put three videos in the queue, stop the worker in the middle of the first, start it again, and measure
the pages at the same time.

**Acceptance Scenarios**:

1. **Given** three uploaded videos, **When** the first is being prepared, **Then** the others say that they are waiting and
   how many are before them, and a sound file or PDF uploaded now is ready as fast as on any other day.
2. **Given** a video is being prepared, **When** visitors use the site, **Then** the pages answer as fast as the limits of
   SC-004 say.
3. **Given** the server restarts or a new version is released in the middle, **When** it is up again, **Then** the video
   starts again from its beginning within five minutes, without a press, and nothing half-done is on the site.
4. **Given** the file cannot be prepared, **When** preparing ends, **Then** the lesson says why. If trying again can help
   there is «أعد المحاولة», which does not ask for the file again; if not, only «ارفع ملف تاني».
5. **Given** there is not enough space on the disk, **When** the next video's turn comes, **Then** it waits, the server's
   own check warns, and nothing fails.
6. **Given** a video from an iPhone (MOV, HDR, held upright), **When** it is prepared, **Then** it plays everywhere with
   natural colours and the right way up.

---

### User Story 3 - Watch it on any device (Priority: P1)

A visitor opens the lesson on a phone, presses play and watches. They choose a lower quality to save data, stop, and go on
the next day from the same place.

**Why this priority**: this is what the feature is for.

**Independent Test**: one lesson with a prepared video on an iPhone, an Android phone and a computer.

**Acceptance Scenarios**:

1. **Given** a published lesson with an own video, **When** the visitor presses play, **Then** it plays inside the page,
   also on an iPhone, with the controls the site already has for sound: place, 15 seconds back and forward, play, speed.
2. **Given** it plays, **When** the visitor chooses a quality, **Then** the picture changes within a few seconds and the
   place stays. The choice is remembered on this device. This works on an iPhone too.
3. **Given** the visitor left at 12:30, **When** they come back on the same device, **Then** the video offers to go on from
   12:30, with a way back to the start.
4. **Given** a sound is playing in another lesson or another tab, **When** the video starts, **Then** the sound stops, and
   the other way round.
5. **Given** the connection fails, **When** the video cannot go on, **Then** a sentence says so with «حاول تاني», which goes
   on from the same place.
6. **Given** a visitor who has not pressed play, **When** they open the lesson, **Then** no part of the video or of the
   player's program is loaded.
7. **Given** full screen, **When** the visitor chooses it, **Then** the device's own full screen opens, and closing it
   returns to the same place on the page.

---

### User Story 4 - "Sound only" from the video, also with a locked phone (Priority: P1)

The visitor is watching, presses «صوت فقط», locks the phone, and goes on listening from the same second.

**Why this priority**: M5 is done when "an uploaded video plays and has «صوت فقط»". Most visitors listen.

**Independent Test**: a lesson with a prepared video and no sound file of its own; and one with a sound file uploaded by hand.

**Acceptance Scenarios**:

1. **Given** a video without a sound file by hand, **When** it is ready, **Then** the lesson has «صوت فقط» and «تحميل MP3»
   without anybody doing anything.
2. **Given** the video is playing, **When** the visitor presses «صوت فقط», **Then** the sound goes on from the same place,
   and it keeps playing with a locked screen and on other pages, as every sound of the site does.
3. **Given** a sound file uploaded by hand, before or after the video, **When** the video is ready, **Then** the file by
   hand is the one that visitors hear and download.
4. **Given** the file by hand is removed, **When** the lesson is saved, **Then** the sound of the video is there again.
5. **Given** a video that has no sound track at all, **When** it is ready, **Then** the admin reads that it has no sound. A
   lesson that was never published gets it; a published one keeps what it shows until an admin presses «حطّه في الدرس»
   (Ahmed, 2026-12-25), and so does a hidden one, and a draft that was published before.
6. **Given** a video that has sound, but none that this site can read, **When** it is looked at, **Then** it is refused with
   a sentence that names the sound, and the lesson keeps what it shows.

---

### User Story 5 - From YouTube to our own video, and back (Priority: P2)

A lesson with a YouTube video gets our own. Until ours is ready, visitors go on watching the one on YouTube. Later the admin
changes it back.

**Why this priority**: `BR-C4` lets every lesson have its own source, and videos on YouTube do disappear.

**Independent Test**: a published, synced YouTube lesson; upload, wait, change back, let the sync run in between.

**Acceptance Scenarios**:

1. **Given** a published YouTube lesson, **When** a video is uploaded to it, **Then** visitors see the YouTube video until
   ours is ready, and then ours, without a moment in between without a video.
2. **Given** the lesson has our video, **When** the sync and the daily check of 004 run, **Then** no second lesson appears,
   and the lesson is not hidden when the video disappears from YouTube.
3. **Given** the lesson has our video, **When** the admin chooses «يوتيوب», **Then** the link it had before is filled in
   already. After a confirmation the lesson plays from YouTube, and our video goes after 30 days.
4. **Given** our video, **When** another file is uploaded, **Then** the old one plays until the new one is ready.
5. **Given** a published lesson whose only medium is our video, **When** the admin chooses «بدون فيديو», **Then** saving is
   refused with the reason of today (`BR-C3`).
6. **Given** any screen or program of this site, **When** someone looks for a way to fetch a video from YouTube, **Then**
   there is none (`BR-C8`).

---

### User Story 6 - What is deleted is gone everywhere (Priority: P2)

**Why this priority**: a video is a thousand small files. Without this they stay public and are paid for, for ever.

**Independent Test**: replace, change back and delete videos, move the clock by 30 days, and list both storages.

**Acceptance Scenarios**:

1. **Given** a video that was replaced, changed back to YouTube, or belonged to a lesson deleted for good, **When** 30 days
   have passed, **Then** all its files, its sound and its original are gone from the storage and from Cloudflare's copies,
   and it is only called finished after Cloudflare confirmed.
2. **Given** a lesson in the trash, **When** it is restored within 30 days, **Then** its video plays.
3. **Given** a video that never became ready, was cancelled or replaced before it was ready, **When** the hour is over,
   **Then** its files are gone.
4. **Given** one file cannot be deleted, **When** the hourly run ends, **Then** the video is not called finished, the next
   run tries again, and after a day the server's own check warns.

---

### Edge Cases

- **Two admins upload to the same lesson**: the later one wins, the earlier upload stops with a sentence.
- **A lesson that the daily check hid** because its video disappeared gets our film: it takes it, the marks go, and it stays
  hidden until an admin publishes it.
- **A form that was opened before the film arrived**: it cannot take the film away without a question.
- **An upload that nobody continues for 7 days**: its parts are removed; the lesson says that it must be uploaded again.
- **The admin's session ends during an upload** (12 hours at most): the upload stops, says so, and goes on after signing in.
- **The lesson is deleted while its video is on its way**: preparing stops. Restored within 30 days, the lesson asks for the
  file again.
- **The wrong file**: removing it stops the preparing within a minute, and the next video starts.
- **A lesson's video becomes ready while an admin has its form open**: nothing they typed is lost, and saving does not end
  in a conflict.
- **A video smaller than 480 lines**: it gets one level in its own size, is never enlarged, and no quality menu shows.
- **Longer than 4 hours, larger than 4K, no picture at all, a picture of a kind that ffmpeg is not allowed to read**:
  refused after the upload, each with its own sentence.
- **Several sound tracks**: the first one that can be read. When there are some and none can be read, the file is refused.
- **A sound track that holds only silence**: it counts as sound, and nobody is asked. The program knows whether a track can
  be read, not whether the microphone was on.
- **A video without sound is ready for a published lesson, and the lesson is hidden before anybody answered**, by an admin
  or by the daily check: the question stays, and the lesson keeps what it had. Otherwise hiding and publishing again would
  give visitors a video without sound that nobody said yes to.
- **The file holds the place where it was filmed**: nothing of it reaches the public files.
- **A visitor without JavaScript**: hears the sound; a video without sound has a sentence.
- **A visitor with a very old browser**: a sentence, and the sound.
- **A video on YouTube that was replaced by ours, and a playlist import that contains it**: the preview says that it is on
  the site already.

## Requirements *(mandatory)*

### Functional Requirements

**Upload**

- **FR-001**: An admin MUST be able to upload one video file to a saved lesson or standalone item, in MP4 or MOV, up to 4 GB
  (`ARCHITECTURE.md` §9, `[PROPOSAL]`) and 4 hours. Type, size and first bytes are checked before sending; the server
  decides again.
- **FR-002**: The file MUST go straight from the browser to the private storage in parts. A part is given up only when
  nothing of it moved for 60 seconds, not after a fixed time.
- **FR-003**: An upload MUST go on by itself after a cut of up to two minutes, and with one press after a longer one. Only
  missing parts are sent, also after the tab was closed, the computer was changed, or the answer to the last step was lost.
- **FR-004**: The video MUST belong to its lesson from the start of the upload. Neither saving the lesson nor an open
  browser is needed after the last byte.
- **FR-005**: An upload MUST go on while the admin moves through the admin panel, and be visible on every admin page.
  Several chosen files are sent one after the other.
- **FR-006**: Every admin MUST see the state of every video on its way, in the lesson and in the tables: uploading, stopped,
  being checked, waiting with the number before it, being prepared with a percentage, waiting for an answer (FR-019), failed
  with a reason (`PRD.md` §5.2).
- **FR-007**: An admin MUST be able to cancel or remove a video on its way at any point. The storage is cleaned by the next
  hourly run.

**Preparing**

- **FR-008**: The server MUST prepare one video at a time (`ARCHITECTURE.md` §3) and MUST never delay sound files, PDFs,
  covers, emails or the sync because of one.
- **FR-009**: A video MUST get the levels 720p and 480p, H.264 and AAC in pieces of 6 seconds `[PROPOSAL, Q3]`, never larger
  than the original, at most 30 pictures a second, the right way up, and with standard colours when the original is HDR.
- **FR-010**: A video MUST become ready only when all levels, the list of levels and the sound are stored and checked.
  Nothing of an unfinished video has an address that anybody was told.
- **FR-011**: After a stop of the worker, planned or not, a video MUST start again by itself within five minutes. After
  three interrupted tries it fails and waits for an admin.
- **FR-012**: A video that waits MUST never lose time or tries by waiting, and MUST never wait for ever: when the worker is
  idle and a video is waiting, it is started.
- **FR-013**: Preparing MUST end when it makes no progress for 10 minutes, or after 12 hours in all.
- **FR-014**: A video MUST NOT start when less than its own size plus 24 GB is free on the disk. What an interrupted try
  left on the disk is removed when the worker starts.
- **FR-015**: «أعد المحاولة» MUST answer at once and use the original that is already stored and was already checked. It is
  offered only when it can help.

**Sound from the video**

- **FR-016**: When a video is prepared, an MP3 (one channel, 64 kbps) MUST be made from it (`BR-C7`), with its length, and
  with the lesson's title as the name of the downloaded file.
- **FR-017**: A sound file uploaded by hand MUST always be the lesson's sound, whichever came first (`BR-C7`). The sound of
  the video is used when there is none by hand, also when the one by hand is removed later `[PROPOSAL, Q8]`.
- **FR-018**: The sound of a video MUST be replaced and deleted together with its video.
- **FR-019**: A video that has no sound track at all MUST become ready without a sound file, and the admin MUST read that it
  has none. It MUST NOT go into a published lesson by itself: the lesson keeps what it shows until an admin says yes (Ahmed,
  2026-12-25). The same holds for every lesson that was published once, whatever it is now: hidden, or a draft again. Only a
  lesson that was never published gets it without a question. A video that has sound tracks
  of which none can be read MUST be refused with a reason that names the sound; it MUST NOT become ready without sound.

**On the lesson**

- **FR-020**: The video of a lesson MUST change only when the new one is ready, in one step, also on a published lesson,
  there with the exception of FR-019. Until then the lesson keeps the video it had.
- **FR-021**: A lesson MUST NOT be published when its only medium is on its way or failed (`BR-C3`). A video that became
  ready does not publish a draft or a hidden lesson `[PROPOSAL, Q7]`.
- **FR-022**: Changing from our video to YouTube or to none MUST ask first and say what happens to the video and its sound.
  The YouTube link that the lesson had before is offered. A form that does not know of our video MUST NOT take it away.
- **FR-023**: The sync and the daily check of 004 MUST treat a lesson with an own video as one an admin has changed: no
  second lesson, no hiding, no overwriting. An import that contains the earlier YouTube video says so.
- **FR-024**: No part of the site MUST be able to fetch a video from YouTube, and the check that guards the repository
  refuses the known tools for it (`BR-C8`).

**Watching**

- **FR-025**: An own video MUST play inside the page on iPhone, iPad, Android and desktop browsers, with the site's
  controls, by touch, mouse and keyboard, from files that are public without signed addresses (`BR-C5`, `BR-C6`).
- **FR-026**: The visitor MUST be able to choose «تلقائي», 720 or 480 on every device, and the choice MUST be remembered on
  the device. With one level there is no choice to make.
- **FR-027**: The place in the video MUST be remembered on the device and offered again, by the rules of 003 for sound.
  Watching to the end counts as heard, like listening `[PROPOSAL, Q11]`.
- **FR-028**: «صوت فقط» MUST go on from the place of the video when the sound came from this video, and start playing when
  the video was playing. With a file by hand it starts from its own place, because the two may differ.
- **FR-029**: One thing plays at a time, over all tabs. The buttons of the lock screen and of a headset MUST act on what is
  playing.
- **FR-030**: Nothing of the video, nor the program that plays it, MUST be loaded before the visitor presses play.
- **FR-031**: Video download is not offered (`BR-C6`, `[PROPOSAL]`), and nothing pretends to prevent it.
- **FR-032**: Search engines MUST be told about an own video with its address, name, date and length.

**Deleting**

- **FR-033**: A video that lost its lesson MUST be deleted with all its files, its sound and its original after 30 days,
  from the storage first and then from Cloudflare's copies. It counts as deleted only after both confirmed.
- **FR-034**: A video that never became ready and has no lesson any more MUST be deleted by the next hourly run. When a
  video becomes ready, what its earlier tries left in the public storage MUST be deleted.
- **FR-035**: The original file MUST be deleted 30 days after its video became ready `[PROPOSAL, Q2]`. The admin is told on
  the lesson, before and after, that the original is theirs to keep.

**Security**

- **FR-036**: Every admin route MUST stand behind the same boundary, origin check, CSRF check and audit log as the routes of
  002. A student gets 403, a signed-out caller 401.
- **FR-037**: The server MUST decide by the bytes of the file, not by its name or declared type.
- **FR-038**: ffmpeg and ffprobe MUST run without any secret in their environment, open only the one local file, decode only
  the formats and kinds of video and sound that are accepted, and stop at limits for size of the picture, length, output,
  memory, processes and time.
- **FR-039**: The program in the image MUST be a version of ffmpeg that still gets security updates, and the media tests
  MUST run with that same program.
- **FR-040**: No text data of the original (place, device, names) MUST be in a public file.
- **FR-041**: The security headers of 009 MUST stay as they are. Only alshimy.com may read the video files from a script.

**Operating**

- **FR-042**: The storage's rule for other sites and Cloudflare's rule for video files MUST be files in the repository, with
  the step for Ahmed and a check that notices when they are missing.
- **FR-043**: The server's own check MUST warn when one video is being prepared for more than 24 hours, when videos wait and
  none was begun or finished for 24 hours, and about files of videos that were not deleted. A long queue that moves is no
  warning.
- **FR-044**: No screen MUST say "R2", or name another technical part `[Q5]`.
- **FR-045**: The product documents that describe video, its costs and its limits MUST be updated with the code.

### Key Entities

- **Own video**: one uploaded file of a lesson, with its state, its levels, its length and its original.
- **Video on its way**: the own video that a lesson will get when it is ready. A lesson has at most one, beside the video it
  shows now.
- **Level**: one size of a video with its own list of pieces.
- **Sound of a video**: an MP3 that belongs to an own video, not to an admin's upload.

## Design decisions for Ahmed

The prototype draws the lesson page before the press, and four states of the video box in the admin panel. Everything below
is different from it or not in it. The pictures of all of them are taken in task T055, and Ahmed accepts each one.

| # | Screen | Drawn | Proposed |
|---|---|---|---|
| D1 | Lesson, video panel before the press | one caption for both: «مشغّل يوتيوب · أو مشغّل الموقع لو الفيديو مرفوع على R2» | the same panel; the caption says «مشغّل الموقع» for our video and «مشغّل يوتيوب» for YouTube. No link «افتح على يوتيوب» under ours |
| D2 | Lesson, while our video plays | nothing | the picture in the same box, and **under it** the control panel that is drawn for «صوت فقط»: place, times, 15 seconds back and forward, play, speed. Pressing the picture plays or pauses. Nothing covers the picture |
| D3 | Quality | nothing | a button «الجودة: تلقائي» beside the speed; it opens three lines: «تلقائي», «عالية · 720», «أقل · 480 · بيوفّر نت» |
| D4 | Full screen | nothing | a button beside the quality; it opens the device's own full screen with the device's own buttons, on an iPhone Apple's |
| D5 | Waiting, error, going on, the end, next lesson | nothing for video | the same lines as in the sound panel of 003: «هنكمّل من 12:30 · من الأول», «حاول تاني», the next lesson |
| D6 | Under the video, on phones | nothing | one line: «هتقفل الشاشة؟ اختار «صوت فقط» والدرس يكمّل.» Only when there is sound |
| D7 | Lesson form, source | «رفع على R2» | «فيديو مرفوع» |
| D8 | Lesson form, empty box | «اسحب ملف الفيديو هنا (لحد 4 جيجا). الرفع بيروح على R2 مباشرة.» | «اسحب ملف الفيديو هنا أو اختاره. MP4 أو MOV، لحد 4 جيجا و4 ساعات.» On a new lesson: «احفظ الدرس الأول، وبعدها ارفع الفيديو.» |
| D9 | Lesson form, uploading, stopped, refused | nothing | the box of the sound upload of 002 with its bar: «بيترفع · 42%», «الرفع واقف عند 42%. اللي اترفع محفوظ.» with «كمّل الرفع»; after the browser was closed «الرفع واقف. اختار نفس الملف «…» عشان يكمّل من مكانه.» |
| D10 | Lesson form, preparing | «جاري تجهيزه للتشغيل بجودتين · 64% · بعدها هيتعمل منه ملف صوت تلقائي» | the same words; before it «بنتأكد من الملف…» and «مستني دوره · قبله 2» |
| D11 | Lesson form, failed | «التحويل فشل: الملف مش فيديو سليم.», one button «أعد المحاولة أو ارفع ملف تاني» | the same sentence with different reasons; «أعد المحاولة» only when it can help, «ارفع ملف تاني», and «شيل» |
| D12 | Lesson form, ready | «جاهز · بيشتغل بمشغّل الموقع · اتعمل منه ملف صوت تلقائي» | the same words, with the length, «شغّل الفيديو» (plays it there, so that somebody can look before publishing), «استبدال» and «شيل», and a line about the original: «الملف الأصلي هيتمسح من عندنا يوم 23 يناير. احتفظ بنسختك.» |
| D13 | Lesson form, another video still shows | nothing | «الزائر لسه بيشوف فيديو يوتيوب لحد ما ده يجهز.» |
| D14 | Windows before replacing, going back to YouTube, removing, cancelling | nothing | the confirmation window of 002 with the words of [contracts/ui-routes.md](contracts/ui-routes.md) |
| D15 | Table of lessons, video | «R2 · جاهز», «R2 · 64%», «R2 · فشل» | «مرفوع · جاهز», «مرفوع · 64%», «مرفوع · فشل», in the drawn colours; and «بيترفع», «الرفع واقف», «بنتأكد منه», «مستني دوره» |
| D16 | Table of lessons and lesson form, sound | «مستخرج تلقائي من الفيديو», «هيتعمل بعد المعالجة», «مفيش لسه» | the same words in the table; in the form the automatic file has «اسمعه» (plays it there) and «استبدال», and no «شيل» |
| D17 | Table of single items | no video states drawn | the same badges as D15 |
| D18 | Every admin page while something is uploading | nothing | one thin line at the bottom: the file, its bar, «وقّف» or «كمّل», and a link to the lesson |
| D19 | «الخصوصية» | not in the prototype; its text was accepted on 2026-12-23 | two words more in «ما يبقى على جهازك»: «وجودة الفيديو» |
| D20 | Lesson form and tables, a ready video without any sound on a published or hidden lesson | nothing | «الفيديو جاهز، بس مفيهوش صوت خالص.» with «شغّل الفيديو», «حطّه في الدرس», «ارفع ملف تاني» and «شيل»; in the tables the badge «مرفوع · من غير صوت» in the colour of «محتاج مراجعة» |

## Questions and answers

⛔ marks what must be answered before own video goes online. The rest can be answered at the pictures.

| # | Question | Answer the plan assumes | What it changes |
|---|---|---|---|
| Q1 ⛔ | **OQ-3**: how many hours of video will be uploaded, at the start and each month? | up to 100 hours at the start and 10 a month. The chosen server is enough | with about 1,000 hours at the start, preparing takes 6 to 9 weeks day and night on this server (estimate, research R4); then a larger server for two months, or preparing at home |
| Q2 ⛔ | **OQ-3**: do we keep the original files? | no: each is deleted 30 days after its video is ready. Whoever filmed it keeps it | keeping them costs about $9 a month for 100 hours and $90 for 1,000, instead of $1.5 and $16.5. Until they are deleted, a large upload costs once about $7.40 more for each 100 hours. A deleted original cannot come back |
| Q3 | Which levels? | 720 and 480. No 1080 | 1080 needs more than twice the space and the time, for one man who sits and speaks (research R2) |
| Q4 | Is 4 GB enough? What are the lessons filmed with? | yes. An hour from an iPhone at its usual setting (1080, 30 pictures) is about 3.6 GB | up to 7 GB is possible without changing the pipeline; more disk is used while preparing |
| Q5 | The words instead of "R2" | «فيديو مرفوع» for the source and the badges, «مشغّل الموقع» for the player | D1, D7, D8, D15 |
| Q6 | Where are the controls of the video? | under the picture, the same panel as for sound (D2) | over the picture, as on YouTube, is more to build and much more to test on phones, and it covers the picture while it shows |
| Q7 | Does a draft go online by itself when its video is ready? | no, and a hidden lesson neither, also one that was hidden because its YouTube video disappeared. Someone looks at the video in the lesson form and publishes. On a lesson that is published already the new video does replace the old by itself, except one without any sound: there an admin is asked first (Ahmed, 2026-12-25), also on a hidden lesson and on a draft that was published before | — |
| Q8 | The automatic sound file | it is always made, belongs to its video, and comes, changes and goes with it. A file by hand always wins, and when that is removed the automatic one is back | `BR-C7` says today that none is made when there is a file by hand; its words change with your yes. To keep only the sound of a video, download the MP3 and upload it by hand |
| Q9 | Back to YouTube | the earlier link is filled in; our video is deleted after 30 days | within those days the video cannot be brought back without uploading it again |
| Q10 | Can visitors download the video? | no; the sound yes (`BR-C6`, `[PROPOSAL]`) | — |
| Q11 | Does watching count as "heard"? | yes, like listening: at 95% | the marks and «أكمل من الدرس» in a series |
| Q12 | A picture from the video on the panel before the press? | no. The approved panel is plain, and a picture taken by a program can show the sheikh with his eyes closed | search engines show the site's picture |
| Q13 | The new sentences | as listed in [contracts/ui-routes.md](contracts/ui-routes.md) | — |

**Said clearly**: sound and video have **no second copy** (009, Q13, `[DECIDED]`). If a file is deleted for good by mistake,
or the storage account is lost, it is gone from us. With Q2 as proposed, the only other copy of a lesson is the original on
the disk of the person who filmed it.

## Assumptions

- **A1**: `main` is `ea0ae06`. The next migration is `0005`.
- **A2**: 009's part B is open: no server, storage or domain exists. So nothing here was measured on the real server, and no
  video row exists anywhere that the change of levels could break.
- **A3**: `items.video_asset_id` and the value `r2` exist since 002, and nothing reads or writes them. The database allows
  `r2` without a file; this feature closes that.
- **A4**: iPhones and iPads play the site's files with Apple's own player (`hls-engine.ts`), and everything else with hls.js
  1.6.15. This rule stays: Gradex learned it from a fault in use.
- **A5**: a phone does not go on playing a video when it is locked. On an iPhone this follows from the source of its browser
  engine; it was not tried. So the site promises a locked screen only for «صوت فقط».
- **A6**: the visitor's connection carries at least 0.6 Mbit/s for the lower level; below that «صوت فقط» is the way.
- **A7**: the measurements in [research.md](research.md) were made with an invented moving picture on a laptop with the
  worker's limits, not with a lesson on the server. T062 measures the real thing.
- **A8**: lessons are filmed with a phone or a camera in H.264 or H.265.
- **A9**: serving video from this storage through Cloudflare's free plan is allowed by its terms of 2026-12-14 (research R14).

## Success Criteria *(mandatory)*

- **SC-001**: An admin starts the upload of a video in under a minute from opening the lesson, and needs no further press
  until it is ready.
- **SC-002**: An upload that is cut at any point sends at most three parts (24 MB) again.
- **SC-003**: One hour of ordinary video (1080p, 30 pictures a second) is ready at most 2 hours after its last byte arrived,
  on the real server with nothing before it.
- **SC-004**: While a video is being prepared, the public pages keep their budget: the lesson page's Lighthouse score stays
  at 85 or more, and 95 of 100 answers of the site come within 500 ms.
- **SC-005**: A video starts within 3 seconds after the press on a connection of 5 Mbit/s, and «أقل» plays without stopping
  at 1 Mbit/s.
- **SC-006**: One hour takes at most 0.9 GB of storage with its sound, without the original.
- **SC-007**: On an iPhone and an Android phone, «صوت فقط» pressed while the video plays is heard within 2 seconds, from the
  same place within 2 seconds, and goes on for 10 minutes with a locked screen.
- **SC-008**: 31 days after a video was replaced, none of its files answers at its address, in the storage or from Cloudflare.
- **SC-009**: After the worker is killed in the middle, preparing runs again within 5 minutes, and the disk holds no file of
  the earlier try.
- **SC-010**: A set of 12 broken and hostile files ends in a refusal each, within the limits, with the worker still working.
- **SC-011**: The site costs at most $2 a month more for 100 hours of video once their originals are gone, and at most $9 in
  the month in which all of them were uploaded.

## How each criterion is verified

| What | How |
|---|---|
| US1, FR-001–FR-007, SC-001, SC-002 | unit tests of the upload program (T015); integration tests of the routes and the bytes (T011, T012); Playwright against the local storage with cuts (T019) |
| US2, FR-008–FR-015, SC-009 | integration tests with real ffmpeg, a moved clock and a killed worker (T014, T020, T022, T025, T026, T027); SC-003 and SC-004 on the server (T062), before that on a laptop (T040, T054); a release in the middle on the server (T065) |
| US3, FR-025–FR-032 | unit tests of the player's rules (T033); Playwright with Chromium, also on slow lines (T040, SC-005); iPhone and Android by hand (T064), SC-005 and SC-007 there |
| US4, FR-016–FR-019 | integration tests (T026, T030, T041), Playwright (T044), phones by hand (T064) |
| US5, FR-020–FR-024 | integration tests, together with the sync of 004 (T030, T045), Playwright (T048), the repository's guard (T052) |
| US6, FR-033–FR-035, SC-008 | integration tests against the local storage with a moved clock (T010, T049); Cloudflare by hand (T063); after a month (T066) |
| FR-036, FR-037, FR-040 | permission sweep and byte tests (T011, T012), reading the public files (T026) |
| FR-038, FR-039, SC-010 | the hostile set and the media tests inside the image that is shipped (T003, T024) |
| FR-041, FR-042, FR-043 | the rehearsal of 009 with a film (T053), `faults.sh` (T029, T053); the real rules by hand (T061) |
| FR-044 | a unit test over all interface words (T017) |
| FR-045, SC-006, SC-011 | documents (T004, T005, T056), sizes read from the test film (T026) and the real storage (T062, T066) |
| D1–D20 | pictures beside the artboards (T055), Ahmed |
