# Feature Specification: Content Admin

**Feature Branch**: `002-content-admin`

**Created**: 2026-12-20

**Status**: Draft

**Input**: User description: "002 content-admin (M2): admins manage the content model — علوم
(categories), standalone item types, series (manual build path), lessons, standalone items — with
audio (MP3) and PDF uploads to R2, series cover image and matn PDF, per-lesson video source (YouTube
URL entered by hand; R2 video upload arrives in 005), publish states and soft delete, bulk audio
upload matched by lesson number; plus site settings (general, channels) and the admins list (max 4)
replacing 001's environment configuration. Screens follow AdminContent and AdminSettings artboards.
Done when an admin can create a series with audio lessons. Carry 001 review should-fix items."

## Context

Milestone M2 of `PRD.md` §8. After 001 the site is an empty shell with an admin area of coming-soon
pages. This feature lets an admin put the sheikh's content in: the علوم, the series and their
lessons, and the standalone lectures, sermons and admonitions, with audio and PDF files. It also
moves the sheikh's identity and channel links from environment configuration into settings an admin
can edit, and lets an admin add up to three more admins.

The public pages that show this content are spec 003. YouTube playlist import and sync are spec
004. Uploading and processing R2 video is spec 005.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - An admin builds a series with audio lessons (Priority: P1)

Ahmed signs in, creates the علم "عقيدة", creates the series "شرح كتاب التوحيد" under it, adds
lessons one by one with a number, title and date, uploads an MP3 for each, and publishes the series
and its lessons.

**Why this priority**: This is the milestone's "done when", and the site's main content is series of
recorded lessons.

**Independent Test**: As an admin, create a علم, a series and three lessons with MP3 files; publish
them; check that the series and lessons are stored as published, each lesson has its audio file and
duration, and every change is in the audit log.

**Acceptance Scenarios**:

1. **Given** a signed-in admin, **When** they create a علم with a name, **Then** it appears in the
   علوم list with a web-safe address name made from the Arabic name, and can be renamed, reordered
   and removed when nothing uses it.
2. **Given** a علم, **When** the admin creates a series with a title, علم, description, status
   (جارية or مكتملة) and award type (بدون, شهادة or إجازة), **Then** the series is saved as a draft
   and its editor opens as in `AdminContent.png`.
3. **Given** a series, **When** the admin adds a lesson with a number, title and date, **Then** it
   appears in the lessons table in number order, and a second lesson with the same number in that
   series is refused with a clear message.
4. **Given** a lesson, **When** the admin uploads an MP3 file, **Then** they see the upload progress;
   when it finishes, the lesson shows the file name and the audio duration; a file that is not MP3
   audio, or larger than the limit, is refused with the reason.
5. **Given** a lesson with neither audio nor video, **When** the admin tries to publish it, **Then**
   publishing is refused because a lesson needs at least one playable medium (`BR-C3`).
6. **Given** a published series, **When** the admin changes a lesson's number, title, date,
   description or state, **Then** the change is saved, and the audit log records who changed what.

---

### User Story 2 - An admin completes lessons and series with video links and documents (Priority: P1)

Ahmed sets a lesson's video to a YouTube link, attaches the lesson's PDF handout, gives the series a
cover image and the matn PDF, and hides a lesson that should not be public.

**Why this priority**: Most existing lessons are on YouTube, and many series have a matn or handout.
Without these the content model cannot hold what the sheikh already has.

**Independent Test**: Set a YouTube link on one lesson, attach two PDFs, set a cover and a matn PDF
on the series, hide one lesson; check the stored values and that a hidden lesson keeps its reason.

**Acceptance Scenarios**:

1. **Given** the lesson editor, **When** the admin chooses the video source يوتيوب and pastes any
   common YouTube link form (watch, short link, shorts, live, embed), **Then** the video id is
   stored and shown; a link that is not a YouTube video is refused.
2. **Given** the lesson editor, **When** the admin chooses بدون فيديو, **Then** the lesson is
   audio-only and any stored video link is cleared.
3. **Given** the video source control, **When** the admin looks at the رفع على R2 option, **Then**
   it is visible but not selectable, with a short note that video upload comes in a later phase.
4. **Given** a lesson, **When** the admin adds PDF attachments with titles, **Then** they are listed
   in order and can be renamed, reordered and removed; non-PDF files are refused.
5. **Given** a series, **When** the admin sets a cover image (JPEG, PNG or WebP) and a matn PDF,
   **Then** both are stored with the series and can be replaced or removed.
6. **Given** a lesson, **When** the admin sets its state to مخفي, **Then** it keeps the reason
   "manual" and stays in the admin list with a hidden badge.
7. **Given** a series or lesson, **When** the admin deletes it, **Then** it is soft-deleted: gone
   from admin lists, kept in the database, and restorable by an admin for 30 days.

---

### User Story 3 - An admin uploads many lesson recordings at once (Priority: P2)

Ahmed has a folder of 40 MP3 files named like "التوحيد 07.mp3" or "tawheed-07.mp3". He drops them on
the series, checks the proposed matches, and confirms.

**Why this priority**: The sheikh's back catalogue is hundreds of recordings; one-by-one upload would
take hours. The site works without it, so it follows the P1 stories.

**Independent Test**: Drop 20 MP3 files on a series with 20 lessons; check that the matching screen
pairs each file with the lesson whose number appears in the file name, lets the admin fix or skip
any pair, and uploads only after confirmation.

**Acceptance Scenarios**:

1. **Given** a series with lessons, **When** the admin drops several MP3 files, **Then** each file is
   matched to the lesson whose number is the last number in its name (Arabic or Western digits).
2. **Given** the matching screen, **When** a file has no number, a number with no lesson, or the
   same number as another file, **Then** it is marked unmatched or conflicting, and the admin can
   pick its lesson or skip it.
3. **Given** a lesson that already has audio, **When** a file matches it, **Then** the screen says
   the file will replace the current audio, and the admin can skip it.
4. **Given** confirmed matches, **When** the uploads run, **Then** each row shows its own progress
   and result; a failed upload can be retried without redoing the others.

---

### User Story 4 - An admin manages standalone lectures, sermons and admonitions (Priority: P2)

Ahmed adds a Friday sermon: type خطبة, علم فقه, title, date, an MP3, and a YouTube link.

**Why this priority**: Standalone items are the second content kind (`BR-C1`), shown on `/lectures`
in spec 003.

**Independent Test**: Create one item of each type with audio; edit the type list; publish an item.

**Acceptance Scenarios**:

1. **Given** the admin area, **When** the admin creates a standalone item with a type, علم, title,
   date and media, **Then** it is saved with the same editor fields as a lesson, without a number.
2. **Given** the type list (محاضرة, موعظة, خطبة by default), **When** the admin adds, renames,
   reorders or removes a type, **Then** the list changes; a type in use cannot be removed.
3. **Given** the standalone items list, **When** the admin filters by type, علم or state, **Then**
   only matching items show, newest first.

---

### User Story 5 - Admins edit the site's identity and manage who else is an admin (Priority: P2)

Before handing the site over, Ahmed corrects the mosque line, adds the YouTube and Telegram links,
and adds the sheikh's and the supervisor's emails as admins.

**Why this priority**: 001 reads these values from environment configuration, which only a developer
can change (`BR-G7`). The admins list is how the site is handed over (`BR-A6`).

**Independent Test**: Change the site name and a channel link in settings and see the header and
footer change without a redeploy; add an admin email, sign up with it, set a new password from the
emailed link and reach the admin area;
try to add a fifth admin and to remove the last admin.

**Acceptance Scenarios**:

1. **Given** the settings page (`AdminSettings.png`, tab عام), **When** an admin edits the site name,
   the sheikh's name and short name, the mosque line or the about text, **Then** the header, menu
   and footer use the new values on the next page load.
2. **Given** the tab القنوات, **When** an admin sets the YouTube, Facebook, Telegram channel and
   Telegram bot links, **Then** the footer shows exactly the links that are set; invalid web
   addresses are refused.
3. **Given** the tab المديرين with fewer than 4 admins, **When** an admin adds an email, **Then** it
   is listed as "مستني يعمل حساب" until a verified account with that email exists, then as "مستني
   كلمة مرور جديدة" until the owner sets a new password from the link emailed to them. At that moment
   the account becomes an admin. Entering the sign-up code, signing in, or already having a verified
   account does not make anyone an admin.
4. **Given** 4 admins (active or pending), **When** an admin tries to add another, **Then** it is
   refused with "وصلت للحد: 4 مديرين".
5. **Given** the admins list, **When** an admin removes another admin, **Then** that account becomes
   a student and loses admin access on its next request; removing yourself, or the last active
   admin, is refused.
6. **Given** the tab الأسئلة, **When** an admin opens it, **Then** it shows a coming-soon block (spec
   006 builds it).

### Edge Cases

- Two admins edit the same lesson at once: the second save is refused with "اتعدّل من حد تاني؛
  حدّث الصفحة" instead of silently overwriting.
- A lesson number changes to one already used in the series: refused; swapping two numbers is done
  by moving one to a free number first, or by a "تبديل" action [PROPOSAL].
- An upload is interrupted (network drop, tab closed): the admin can resume or restart it; a file
  never completed is not attached to the lesson and is cleaned up later.
- An MP3 with a wrong extension or a video file renamed to .mp3: refused after its content is
  checked, not only its name.
- A very long recording (4 hours, ~230 MB at 128 kbps): accepted up to the limit (FR-011).
- A علم or type that is in use cannot be deleted; the admin is told how many items use it.
- A series is deleted while it has lessons: the lessons are soft-deleted with it and restored with it.
- Arabic titles with diacritics and mixed digits: stored as typed; address names (slugs) drop
  diacritics and use Western digits.
- An admin whose role was removed keeps an open admin page: every save is refused by the server.
- A pending admin email is removed before that person signs up: their later sign-up creates a
  student.
- An email with a character outside ASCII, such as `İ` for `i`, is typed when adding an admin: refused
  on the field, because it would share another address's account (`BR-A7`). So is an address no mail
  can reach, such as `<name@example.com>`. Invisible direction marks around a pasted address are dropped.
- Settings values with Arabic and Latin mixed (a YouTube handle): shown in the right direction.

## Requirements *(mandatory)*

### Functional Requirements

**Content model**

- **FR-001**: Admins MUST be able to create, rename, reorder and delete علوم (categories). A علم in
  use MUST NOT be deletable (`BR-C2`).
- **FR-002**: Admins MUST be able to create, rename, reorder and delete standalone item types,
  starting with محاضرة, موعظة, خطبة. A type in use MUST NOT be deletable (`BR-C1`).
- **FR-003**: A series MUST have a title, an address name (slug, unique, editable), exactly one علم,
  a description, a status (جارية / مكتملة, `BR-C10`), an award type (بدون / شهادة / إجازة) and a
  state (مسودة / منشور / مخفي, `BR-C11`); and MAY have a cover image and a matn PDF.
- **FR-004**: A lesson MUST belong to one series and have a whole-number `number` unique within the
  series (`BR-C9`), a title, a date (`BR-C12`), an optional description, a video source
  (يوتيوب / بدون; R2 arrives in 005, `BR-C4`), optional audio, ordered PDF attachments with titles,
  and a state.
- **FR-005**: A standalone item MUST have a type, one علم, a title, an address name, a date, an
  optional description, a video source, optional audio, attachments and a state (`BR-C1`, `BR-C2`).
- **FR-006**: Publishing a lesson or item MUST require at least one playable medium: a YouTube video
  or an audio file (`BR-C3`). The server MUST enforce it.
- **FR-007**: A YouTube video MUST be entered as a link; the system MUST accept the common link forms
  and store only the 11-character video id. Checking that the video exists and can be embedded is
  spec 004.
- **FR-008**: Hidden lessons and items MUST keep a hidden reason (`manual` here;
  `removed_from_youtube` in 004).
- **FR-009**: Delete MUST be a soft delete with restore for 30 days, then purge by a scheduled job;
  deleting a series MUST soft-delete its lessons with it (`BR-G5`).
- **FR-010**: Saving an object changed by someone else since it was loaded MUST be refused (no silent
  overwrite).

**Files**

- **FR-011**: Audio MUST be MP3 (checked by content, not by name), up to 500 MB, uploaded directly to
  storage with progress, resumable after an interruption. Its duration MUST be read and stored.
- **FR-012**: PDF attachments and matn PDFs MUST be PDF (checked by content), up to 50 MB each.
- **FR-013**: Cover images MUST be JPEG, PNG or WebP, up to 5 MB.
- **FR-014**: Stored audio, PDFs and covers MUST be publicly readable from the storage's public
  address (`BR-C6`). Before their lesson, item or series is published, their address MUST be
  unguessable and MUST appear only in the admin area.
- **FR-015**: A file whose upload never completed MUST NOT be attached, and MUST be cleaned up.
- **FR-016**: Bulk audio upload MUST match files to lessons by the last number in the file name
  (Arabic-Indic or Western digits), show unmatched, conflicting and replacing files, let the admin
  correct or skip each, and upload only after confirmation, each file independently.

**Settings and admins**

- **FR-017**: The sheikh's identity (site name, sheikh's full and short name, mosque line, about
  text) and channel links (YouTube, Facebook, Telegram channel, Telegram bot) MUST be stored as
  settings that admins edit, and the web app MUST read them from there, falling back to the 001
  defaults when unset (`BR-G7`). The about text is the sheikh's content: it MUST start empty, never
  pre-filled with invented text (constitution VI).
- **FR-018**: The admins list MUST hold at most 4 entries counting active and pending admins; an
  added email MUST grant admin only when its owner sets a new password from the emailed link after
  being listed, so that a password chosen before the mailbox was proved never becomes an admin's
  (Ahmed, 2026-12-22); removing an admin MUST demote the account to student; removing yourself or the last active admin MUST be
  refused (`BR-A6`).
- **FR-019**: Every create, change, publish, hide, delete, restore, upload, settings change and
  admin-list change MUST be written to the audit log with who, what and when (`BR-G6`).
- **FR-020**: Every content, upload, settings and admins request MUST be refused for students and
  signed-out callers by the server, and the tests MUST cover every such request (constitution V,
  as in 001's SC-007).

**Screens** (constitution II)

- **FR-021**: The series editor MUST match `AdminContent.png`: header with breadcrumb, title and
  badges; actions رفع ملفات صوت بالجملة, اختبار السلسلة (disabled until 007), إضافة درس; the lessons
  table; the lesson edit panel with the source segmented control and its states.
- **FR-022**: The settings page MUST match `AdminSettings.png` for the tabs عام, المديرين and القنوات.
- **FR-023**: Screens the prototype does not draw — the series list, the علوم and types manager, the
  standalone items list and editor, the bulk-upload matching screen, the restore list — MUST follow
  the AdminContent and AdminImport patterns (table, side panel, badges) and be listed as design
  decisions for Ahmed.

**Carried from the 001 review** (should-fix items)

- **FR-024**: Remove the leftover Gradex comments named in the 001 review (problem.go, accordion,
  confirm-dialog, storage-fixture), and make the Lighthouse CI job fail below 85 on `/` and `/admin`.
- **FR-025**: The styleguide page MUST stop overflowing at 390 px (horizontal scroll inside its
  wide sections is enough).

### Key Entities

- **علم (category)**: name, address name, order.
- **Item type**: name, address name, order (standalone items only).
- **Series**: title, address name, علم, description, cover, matn PDF, status, award type, state,
  timestamps, soft-delete marker.
- **Lesson / item**: series (lessons) or type and علم (standalone), number (lessons), title, address
  name, date, description, video source and YouTube id, audio, duration, state, hidden reason,
  attachments, timestamps, soft-delete marker, a version for edit conflicts.
- **Attachment**: lesson or item, PDF file, title, order.
- **Stored file**: kind (audio, pdf, image), size, content type, duration (audio), status
  (uploading, ready, failed), public or not.
- **Site settings**: identity and channel values (one record).
- **Admin entry**: email, status (active / pending), added by, added at.

## Design References *(mandatory for features with UI)*

- **AdminContent** (`design/prototype/AdminContent.dc.html`): series editor — lesson selected;
  source YouTube / none; R2 option disabled (design decision); upload in progress, ready, failed.
- **AdminSettings** (`AdminSettings.dc.html`): tabs عام, المديرين (1–4 admins, pending, full,
  remove), القنوات; الأسئلة shows coming soon.
- **AdminSidebar**: السلاسل والدروس and الإعدادات active states.
- **AdminImport** (`AdminImport.dc.html`): pattern for the undrawn list and matching screens only;
  the import itself is spec 004.
- Not drawn (design decisions): series list, علوم and types manager, standalone items list and
  editor, bulk matching screen, restore list, the disabled R2 option.

## Business Rules *(mandatory)*

- **BR-C1, BR-C2**: content kinds and one علم each.
- **BR-C3**: publish needs a playable medium.
- **BR-C4**: video source per lesson (YouTube and none now; R2 in 005).
- **BR-C6**: public media.
- **BR-C8**: no copying YouTube into storage; audio is uploaded separately.
- **BR-C9, BR-C10, BR-C11, BR-C12**: numbering, status, states, dates.
- **BR-G5, BR-G6, BR-G7**: soft delete, audit, identity from settings.
- **BR-A6**: max 4 admins, equal rights, last admin kept.
- Working defaults built here: `[PROPOSAL]` 30-day restore window; `[PROPOSAL]` file limits (audio
  500 MB, PDF 50 MB, image 5 MB); `[PROPOSAL]` matching by the last number in a file name;
  `[PROPOSAL]` a "تبديل" action for swapping two lesson numbers.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An admin creates a علم, a series and three lessons with MP3 files and publishes them in
  under 10 minutes on a phone or a laptop, without help.
- **SC-002**: A 200 MB MP3 uploads with visible progress and survives one network interruption
  without starting over.
- **SC-003**: Bulk upload of 40 files named with lesson numbers matches at least 95% of them without
  manual correction.
- **SC-004**: 100% of content, upload, settings and admins requests by a student or a signed-out
  caller are refused in tests.
- **SC-005**: 100% of content and settings changes appear in the audit log with the acting admin.
- **SC-006**: Side by side with `AdminContent.png` and `AdminSettings.png` at 390 and 1440 px, light
  and dark, Ahmed accepts the screens, with every difference fixed or accepted as a design decision.
- **SC-007**: A change to the site name or a channel link shows in the header and footer on the next
  page load, with no redeploy.

## Assumptions

- The public pages for this content are spec 003; this feature only stores it.
- R2 video upload and processing, and audio extraction from video, are spec 005.
- YouTube playlist import, sync and embeddability checks are spec 004; here a YouTube link is
  entered by hand and only its form is checked.
- Exams are spec 007; the "اختبار السلسلة" action is shown disabled.
- The questions tab of settings is spec 006.
- Students list, schedule and about-page layout are later slices; the about text is stored here.
- Audio and documents are served publicly through the storage's public address once published
  (`BR-C6`); there is no download protection.
- Arabic slugs: the address name is made from the Arabic title (diacritics removed, spaces to
  hyphens), editable, and unique per kind.
