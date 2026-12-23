# Feature Specification: Deployment

**Feature Branch**: `009-deployment`

**Created**: 2026-12-22

**Status**: Plan approved, part A built. Ahmed accepted the answers to Q1–Q16 on 2026-12-23 (see
[Questions and answers](#questions-and-answers)). Nothing is bought yet.

**Input**: User description: "009-deployment: VPS, domain, Cloudflare, public and private R2 with CORS, email sending,
Turnstile, first admin, CI deploy and rollback, nightly backups with a tested restore, monitoring, launch checks on real
phones, the one-year media cache against deleted files, the /ask links before 006, and no placeholder on the live site.
Split tasks into 'can be built and tested locally' and 'needs Ahmed'. Add owner-checklist.md in simple Egyptian Arabic."

## Context

Ahmed decided on 2026-12-22: **009 comes right after 003 and before 004, and Turnstile on sign-in, sign-up and password
reset moves from 007 into 009.** Task T004 writes this into `PRD.md` §8.

After 003 the whole public site and the content admin exist, but only on a developer's machine and in CI. There is no
production Compose file, no web server configuration, no deploy workflow, no backup and no human check anywhere in the
repository. This feature builds them, and puts the site online at `https://alshimy.com`.

Two kinds of work are kept apart in every document of this feature:

- **Part A, local**: everything a builder can write and prove on a laptop and in CI, without an account, a server or a
  secret.
- **Part B, needs Ahmed**: buying, opening accounts, typing secrets, clicking in dashboards, and checking on real phones.
  Nobody else does these. [owner-checklist.md](owner-checklist.md) lists them in Egyptian Arabic with prices.

What comes later: YouTube import and live (004), R2 video (005), اسأل الشيخ (006), student accounts and exams (007),
awards (008), and the public launch with the full content (010). 009 makes the site reachable and safe; Ahmed decides when
to tell people and search engines about it (Q8).

## Clarifications

### Session 2026-12-22

Ahmed was asleep while this was written. He allowed ordinary questions to take the recommendation until he could answer.
All of them are in one list, Q1–Q16, under [Questions and answers](#questions-and-answers). None of them changes a
[DECIDED] rule. What he decided himself before this session:

- Q: Where does 009 come? → A: Right after 003, before 004 (2026-12-22).
- Q: Which feature owns Turnstile on sign-in, sign-up and password reset? → A: 009, not 007 (2026-12-22).
- Q: What happens to the file of a lesson that was deleted? → A: It goes after 30 days, and 009 clears its stored copies at
  that moment. The saved link of a *hidden* lesson keeps working (003, Q11, 2026-12-22).
- Q: May a public page show a placeholder? → A: Never. A section without content is left out (constitution VI, 2026-12-22).

### Session 2026-12-23

- Q: Are the proposed answers to Q1–Q16 right? → A: Yes, all sixteen as proposed. Nothing is bought yet: the domain and the
  server stay T062 and T063.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - The site opens on a phone (Priority: P1)

A visitor in Egypt types `alshimy.com` on a phone. The home page opens over HTTPS, they choose a series, and a lesson
plays. Every link leads to a page that has something in it.

**Why this priority**: this is the point of the feature. Without it nothing else here matters to a visitor.

**Independent Test**: start the production stack on one machine with a test certificate, seed the public data set, crawl
every link from the home page, and play a lesson.

**Acceptance Scenarios**:

1. **Given** the site is deployed, **When** a visitor opens `http://alshimy.com`, `https://www.alshimy.com/series` or
   `https://alshimy.com/series`, **Then** they end on the `https://alshimy.com` address of the same page.
2. **Given** any public page, **When** all its links are followed, **Then** none leads to a "coming soon" page, a "not
   found" page or an error, and no page shows text in square brackets.
3. **Given** 006 is not built, **When** a visitor looks at the menu, the bottom bar, the desktop header, the footer and
   `/about`, **Then** there is no link to اسأل الشيخ, سؤال وجواب, الاختبارات or حسابي; **and When** they type `/ask`, **Then**
   they get the site's "not found" page.
4. **Given** a published lesson with an MP3, **When** it is played, **Then** the sound comes from
   `https://media.alshimy.com`, seeking works, and «تنزيل الصوت» saves the file with its lesson name.
5. **Given** someone sends requests straight to the server's address, or through a Cloudflare account of their own, **When**
   they connect, **Then** the connection is refused.
6. **Given** Ahmed has not opened the site to search engines yet, **When** a search engine reads any page, **Then** the
   answer tells it not to list the page.

---

### User Story 2 - Bots are kept out of the sign-in forms (Priority: P1)

A person signs in, signs up, or asks for a new password as before. A script that fills the same forms is refused before it
reaches the password check or sends an email.

**Why this priority**: there is no second factor for admins (decided 2026-12-18), so constitution V makes this check a
condition for putting the admin panel online. It is also what Ahmed moved into 009.

**Independent Test**: on the local stack, submit each form with an accepted check, a refused check, a used one, a missing
one, and with the check service down.

**Acceptance Scenarios**:

1. **Given** a visitor on `/auth/login`, **When** the check passes in the background, **Then** they see no extra step and
   sign in as before.
2. **Given** a request to one of the four protected addresses without a valid check, **When** it arrives, **Then** it is
   refused with one fixed answer, no password is compared, no account is read, no email is queued.
3. **Given** the check service does not answer, **When** someone signs in, **Then** they are told to try again shortly. The
   form never lets people through because the service is down.
4. **Given** a wrong password, **When** the person tries again, **Then** a new check is made by itself; they do not have to
   reload the page.
5. **Given** the answer to a refused check, **When** it is compared for an address that has an account and one that does
   not, **Then** the two answers are identical.
6. **Given** a password reset email was requested, **When** the visitor taps «ابعت تاني», **Then** the second request carries
   its own new check.

---

### User Story 3 - The first admin works on the real site (Priority: P1)

Ahmed creates the first admin account with one command on the server. He signs in, is made to choose a new password,
uploads an MP3 of 60 minutes from his laptop, publishes the lesson, and adds the sheikh's email as a second admin, who gets
the code by email.

**Why this priority**: without an admin the site stays empty, and the real storage and the real email service are the two
places where local tests prove the least.

**Independent Test**: the same steps on the local production stack with MinIO behind HTTPS, except the email, which is
tested against the real service by Ahmed.

**Acceptance Scenarios**:

1. **Given** an empty production database, **When** the command runs, **Then** one admin exists, the command never prints or
   stores the password in clear, and a second run refuses to make another one.
2. **Given** the first admin signs in, **When** the password is accepted, **Then** a new password must be chosen before
   anything else.
3. **Given** an admin in a browser on `https://alshimy.com`, **When** they upload an MP3, a PDF and a cover, **Then** each
   goes straight to the private bucket, is checked, copied to the public bucket, and opens from `media.alshimy.com`.
4. **Given** a page on another site, **When** it tries to upload to the private bucket from a browser, **Then** the browser
   refuses, because only `https://alshimy.com` is allowed.
5. **Given** the sheikh's email was added, **When** he signs up, **Then** the code reaches his inbox, not the spam folder,
   within two minutes, from `no-reply@alshimy.com`.

---

### User Story 4 - A new version goes live, and a bad one comes back out (Priority: P1)

Ahmed merges a pull request. When CI is green he gets a request to approve the release; he taps "Approve" on his phone and
the new version is live some minutes later. If the new version does not answer correctly, the old one is put back without
him doing anything. If he notices a problem later, one button returns to the previous version.

**Why this priority**: every later feature goes through this road, and a road without a way back makes each release a risk
to a running site.

**Independent Test**: a rehearsal in CI on one machine: release version A, release version B, release a broken version C
and see B come back by itself, then roll back from B to A.

**Acceptance Scenarios**:

1. **Given** a commit on `main` with green CI, **When** Ahmed approves, **Then** exactly the images built from that commit
   run on the server. Nothing is built on the server.
2. **Given** the new version fails its checks after the switch, **When** two minutes pass, **Then** the previous version
   answers again and Ahmed is told.
3. **Given** a release that changes the database, **When** it starts, **Then** a backup is made first, and visitors see a
   short maintenance page while the change runs, not a broken page.
4. **Given** a release that changed the database and must be undone, **When** the rollback runs, **Then** it says what would
   be lost since the release and needs one explicit confirmation before it restores the backup.
5. **Given** a commit that is not on `main`, or whose CI is not green, **When** someone tries to release it, **Then** the
   server refuses, even with the right key.
6. **Given** a release whose change of the database fails half-way, **When** it fails, **Then** the backup and the previous
   version come back without anyone doing anything, and Ahmed is told.
7. **Given** a release that was stopped half-way by a power cut, **When** Ahmed starts a release or the rollback from GitHub,
   **Then** the site is back without anyone opening the server's console.

---

### User Story 5 - Nothing is lost if the server dies (Priority: P1)

Every night a copy of the database leaves the server. Every week the newest copy is really restored and compared, so
nobody discovers a broken backup on the day they need it.

**Why this priority**: the content list, the settings and the accounts live only in this database. `PRD.md` §7 asks for
"nightly DB backups to private R2 with a tested restore".

**Independent Test**: on one machine, back up a seeded database to a test bucket, delete the database, restore from the
bucket on an empty stack, and compare the site before and after.

**Acceptance Scenarios**:

1. **Given** a night, **When** it is 03:00 in Cairo, **Then** an encrypted copy is stored outside the server, and older ones
   are removed so that 14 daily and 8 weekly copies remain.
2. **Given** a copy stored outside the server, **When** someone reads the storage without the key, **Then** they learn
   nothing from it.
3. **Given** someone breaks into the web server, **When** they try to delete the copies of the last 14 days, **Then** the
   storage refuses.
4. **Given** the weekly test, **When** the newest copy cannot be restored, or its numbers differ, **Then** Ahmed gets an
   alert.
5. **Given** a new empty server and the key kept by Ahmed, **When** the restore instructions are followed, **Then** the site
   is back in under two hours with at most one day of changes lost.

---

### User Story 6 - A deleted recording really disappears (Priority: P2)

The sheikh asks for a recording to be removed. An admin deletes the lesson. It leaves the site at once. After 30 days,
when it can no longer be restored, the file is deleted and the copies Cloudflare keeps around the world are cleared too.

**Why this priority**: public files are stored today with an order to keep them for a year. Ahmed decided in 003 that 009
clears the copies. It does not block opening the site, because the first file can only reach this point 30 days later.

**Independent Test**: with a fake Cloudflare, delete a lesson, move the clock 30 days, and see the file deleted, then the
address cleared, then the file marked as finished; with the fake failing, see it tried again.

**Acceptance Scenarios**:

1. **Given** a lesson deleted 30 days ago, **When** the hourly job runs, **Then** its file is gone from both buckets and its
   public address is cleared from Cloudflare's copies.
2. **Given** Cloudflare does not accept the request, **When** the job ends, **Then** the file is not marked as finished, the
   job tries again an hour later, and after six hours Ahmed is told.
3. **Given** a visitor who played the file before, **When** 30 days have passed since they last loaded it, **Then** their own
   browser no longer answers from its copy.
4. **Given** a *hidden* lesson, **When** someone opens a saved direct link to its file, **Then** it still opens (003, Q11).

---

### User Story 7 - Ahmed knows before the visitors do (Priority: P2)

The site stops answering at night, or the disk fills, or last night's backup did not run. Ahmed gets a message on his
phone that says which of these it is.

**Why this priority**: one person runs the site. It is P2 only because US1–US5 must exist before there is something to
watch.

**Independent Test**: on the local stack, stop each part in turn and see the check for it fail, and only that one.

**Acceptance Scenarios**:

1. **Given** the site is online, **When** the site, the API or the database does not answer for 10 minutes, **Then** Ahmed is
   alerted, and again when it is back.
2. **Given** a night without a finished backup, **When** it is 05:00 in Cairo, **Then** Ahmed is alerted.
3. **Given** the disk is more than 80% full, a part of the site is stopped, emails fail for good, or background work waits
   for more than 15 minutes, **When** the 15-minute check runs, **Then** Ahmed is alerted with the name of the problem.
4. **Given** an alert, **When** it is sent, **Then** it does not use the site's own email service (`BR-T1`), so it also
   arrives when that service is the problem.

---

### User Story 8 - An admin can sign out everywhere (Priority: P2)

An admin signed in on a computer at the mosque and forgot to sign out. From their phone they see where their account is
open, and close all of it with one tap.

**Why this priority**: constitution V and `ARCHITECTURE.md` §9 require "a list of active sessions with sign out
everywhere" in exchange for having no second factor. It exists nowhere in the code and no feature owned it. Until it is
built, a password reset is the only way to close other sessions.

**Independent Test**: sign in from two browsers, use the button in one, and see the other refused on its next request.

**Acceptance Scenarios**:

1. **Given** an admin with two open sessions, **When** they open المديرين in الإعدادات, **Then** they see both, with the time of
   signing in and of the last use, and which one is theirs now.
2. **Given** the list, **When** they choose «خروج من كل الأجهزة» and confirm, **Then** every session of that account ends, this
   one too, and the event is in the audit log.
3. **Given** another admin, **When** they open the same screen, **Then** they see only their own sessions.

### Edge Cases

- **Cloudflare is down**: the site is down with it. This is accepted; the monitor says so.
- **The API restarts during a release**: requests wait up to 20 seconds for it instead of failing at once.
- **An admin is uploading a large file while a release happens**: the bytes go to R2, not through the server; the upload
  goes on, and the resume of 002 covers the calls that fell into the restart.
- **The check script is blocked** by an ad blocker or a bad network: the form says that the check did not open and what to
  try. It does not stay silent with a dead button.
- **The check is older than five minutes** because the person left the form open: a new one is made before sending.
- **The daily email limit is used up** (100 a day, counted in UTC): codes are retried for about 45 minutes and then fail
  for good; Ahmed is alerted. The person can ask for a new code the next day.
- **A backup starts during a release**: one of them waits; both take the same lock.
- **The clock of the server is wrong**: signed storage addresses fail. The server keeps its clock with the system's time
  service, and the 15-minute check compares it with the time in Cloudflare's answer.
- **A certificate**: the one between Cloudflare and the server lives for years and nobody sends a reminder. Its end date is
  written in the runbook and watched by the 15-minute check.
- **A student signs up before 007**: the account works, there is nothing for it yet, and after signing in they land on the
  home page.
- **The old address of a hidden section** was saved in a browser (`/ask`): the "not found" page, with the menu.
- **A cover was shared on WhatsApp**: WhatsApp keeps its own picture. Deleting a lesson cannot remove that.

## Requirements *(mandatory)*

### Functional Requirements

**The server and the road to it**

- **FR-001**: The site MUST run on one server dedicated to sheikh sites, as one Compose project with the parts it needs
  today: web server, web app, API, worker, PostgreSQL and Redis. The PDF service waits for 008.
- **FR-002**: Every address MUST end on `https://alshimy.com`. `http://` and `www.` redirect permanently and keep the path.
- **FR-003**: The server MUST accept web traffic only from Cloudflare, and MUST refuse a connection that cannot prove it.
  PostgreSQL, Redis, the API and the web app MUST NOT be reachable from outside the server.
- **FR-004**: The API MUST see the visitor's own address, taken only from a header that Cloudflare sets, so that each limit
  counts one visitor and a forged header changes nothing.
- **FR-005**: Pages and `/api/` answers MUST NOT be stored by Cloudflare (003, FR-004). Files with a hash in their name and
  public media MAY be.
- **FR-006**: Every answer MUST carry the security headers of [contracts/edge.md](contracts/edge.md). YouTube's player and
  the human check MUST still work with them.
- **FR-007**: Until Ahmed opens the site to search engines, every page MUST carry an order not to list it. Opening is one
  setting and needs no new version.

**No placeholder on the live site**

- **FR-008**: A section whose feature is not built MUST have no link anywhere and no page: اسأل الشيخ, سؤال وجواب,
  الاختبارات, حسابي; and in the admin panel الرئيسية, استيراد من يوتيوب, الأسئلة, طلبات الإجازة, الاختبارات, تصحيح المقالي,
  قوالب الشهادة والإجازة, البث والإعلانات and the الأسئلة tab of الإعدادات. Its address answers "not found" with status 404.
- **FR-009**: The feature that builds a section MUST open it by adding the page and changing one line. A test MUST fail when
  a link has no page, and when a page of the list has no link.
- **FR-010**: `/admin` MUST lead to السلاسل والدروس until the dashboard is built. A student who signs in MUST land on the home
  page until 007 builds حسابي.
- **FR-011**: A check that can run against any address of the site MUST crawl it like a visitor and fail on: a link that
  does not answer 200, text in square brackets with Arabic letters, the words of the old "coming soon" page, a test
  domain, an address of the development stack, or a file that does not come from the media address.

**The human check**

- **FR-012**: Sign-in, sign-up, the request for a password reset, and the request for a new verification code by address
  MUST require a valid Turnstile check, verified by the server (`PRD.md` §7, constitution V).
- **FR-013**: The check MUST be verified after the request's origin and form protection, and before any limit that is counted
  per account, any account is read, any password is compared or any email is queued.
- **FR-014**: When the check is missing, refused, used or expired the answer MUST be one fixed problem; when the service
  cannot be reached it MUST be another. Neither depends on the account. The check MUST fail closed.
- **FR-015**: The number of checks one visitor's address can ask for MUST be limited before the outside service is called.
- **FR-016**: Cloudflare's published test keys MUST be refused in production. The check MUST NOT be possible to switch off
  outside development.
- **FR-017**: The form MUST show nothing extra while the check passes in the background. It MUST show the check only when
  the person has to do something, and a clear Arabic message when it fails or does not open.

**Storage, email and the first admin**

- **FR-018**: There MUST be three buckets: public media, private uploads, and backups. Each program gets a key for the
  buckets it needs and no others.
- **FR-019**: The private bucket MUST accept browser uploads from `https://alshimy.com` only and show the `ETag` answer to
  the page. The public bucket MUST be readable through `media.alshimy.com` only; its development address stays closed.
- **FR-020**: Email MUST be sent from `no-reply@alshimy.com` with SPF, DKIM and DMARC in place, and only for the uses in
  `BR-T1`. The key on the server can send and nothing else.
- **FR-021**: The first admin MUST be created by the existing command on the server. Its password is typed, not passed as an
  argument, not saved in the shell's history, and must be changed at the first sign-in.
- **FR-022**: Every secret MUST live on the server or in GitHub's protected environment. The repository holds names and
  examples only. Secrets the server can make by itself are made there and never shown.

**Releases**

- **FR-023**: A release MUST be one commit of `main` whose CI is green, also when a person starts it by hand. It runs the
  images built from that commit, already tested together, and needs Ahmed's approval.
- **FR-024**: The server MUST check by itself that the commit belongs to `main` of this repository. The key that GitHub
  holds can ask for a release or a rollback of such a commit and nothing else.
- **FR-025**: After the switch the release MUST check the home page, a lesson page, the API and the worker. If one of them
  fails, the previous version MUST come back by itself.
- **FR-026**: A release that changes the database MUST back it up first and show the maintenance page until its checks have
  passed. When anything fails before that, the change of the database itself included, the backup MUST come back by itself,
  because no visitor could write in between. The same holds for a release that was stopped half-way: the next release or a
  rollback restores it first. Once the site is open again, undoing such a release needs an explicit confirmation. The checks
  MUST be able to pass the maintenance page in a way that no visitor can use.
- **FR-027**: Migrations are never run backwards in production. The existing refusal stays.

**Backups**

- **FR-028**: A backup MUST run every night at 03:00 Cairo time, be encrypted before it leaves the server, and be stored in
  the backups bucket. 14 daily and 8 weekly copies are kept.
- **FR-029**: The storage itself MUST refuse to delete or change a daily copy younger than 14 days and a weekly copy younger
  than 56 days, whoever asks.
- **FR-030**: Once a week the newest copy MUST be downloaded, opened and restored into a separate empty database, and its
  numbers compared with those written when it was made.
- **FR-031**: The instructions for a full restore on a new server MUST be written and followed once for real before the site
  is opened.

**Deleted files and stored copies**

- **FR-032**: When a file is deleted for good, its public address MUST be cleared from Cloudflare's copies in the same step,
  also in the variant kept for requests that carry an origin. A file counts as finished only when both are done; until
  then the step repeats.
- **FR-033**: New public files MUST be stored with 30 days for browsers and one year for Cloudflare.
- **FR-034**: Hiding a lesson clears nothing (003, Q11).

**Watching**

- **FR-035**: Two outside services MUST watch the site: one opens the home page and the health address every five minutes,
  the other expects a sign of life from the nightly backup, the weekly restore test and a check on the server every 15
  minutes.
- **FR-036**: The check on the server MUST cover: disk space, every part running, emails that failed for good, background
  work that waits too long, deleted files that are not finished, the clock, the end date of every certificate the site
  depends on, and a release that stopped half-way.
- **FR-037**: The health address MUST be `/api/health`, as `ARCHITECTURE.md` §10 says, and MUST show only "ok" or "failed"
  for each part.
- **FR-038**: Logs MUST be limited in size and MUST NOT contain passwords, codes, keys, or the check's token.

**Sessions**

- **FR-039**: An admin MUST be able to see their own open sessions and end all of them at once. Both are checked on the
  server and ending them is written to the audit log.

**The documents**

- **FR-040**: `PRD.md` §8 MUST show the new order and that Turnstile belongs to 009; `ARCHITECTURE.md` §5.4, §9, §10 and
  §11, and `OPERATIONS_COSTS.md` §1, §2, §4 and §5 MUST match what is built and today's prices, in the same commits.
- **FR-041**: A runbook in plain language MUST exist for: release, rollback, restore, a full disk, a lost key, changing a
  secret, and adding a second site to the server.

### Design decisions for Ahmed

These change screens he accepted, or add a part the prototype does not draw. He accepts their pictures before the site
goes online.

| # | Difference | Follows |
|---|---|---|
| D1 | The bottom bar has three places instead of four: الرئيسية, السلاسل, بحث. 006 puts اسأل الشيخ back | NavBar, the same places a third wide |
| D2 | The desktop header has five links instead of six (no سؤال وجواب), and no حسابي or اسأل الشيخ buttons; the search stays. The footer has no سؤال وجواب | HomeDesktop, parts left out |
| D3 | The menu has no سؤال وجواب and no الاختبارات, and nothing under the list (حسابي and اسأل الشيخ were there) | Menu, parts left out |
| D4 | `/about` has no box «للأسئلة الشرعية استخدم اسأل الشيخ…» until 006 | About, a part left out |
| D5 | The admin sidebar has السلاسل والدروس and الإعدادات only; الإعدادات has no الأسئلة tab | AdminSidebar, AdminSettings, parts left out |
| D6 | The human check appears above the button of the form, only when the person must do something. It is Cloudflare's own box, in Arabic, light or dark with the site | the form's own spacing |
| D7 | Three messages for the check: «مقدرناش نتأكد إنك مش روبوت. جرّب تاني.», «خدمة التأكد مش شغالة دلوقتي. جرّب بعد شوية.», «خطوة التأكد مافتحتش. اقفل مانع الإعلانات أو جرّب متصفح تاني.» | the error box these forms have |
| D8 | A maintenance page: the sheikh's name, «الموقع في صيانة قصيرة وهيرجع بعد دقايق.» It is one plain file without scripts | the error page of 003 |
| D9 | In المديرين, a card «الأجهزة المفتوح عليها حسابك» with one row for each session and the button «خروج من كل الأجهزة» | the lists of AdminSettings and the confirmation window of 002 |

### Key Entities

- **Release**: one commit of `main`, its two images, when it went live, the database version before and after, and the
  release before it. Kept on the server as files, not in the database.
- **Backup copy**: one encrypted file with the date in its name, and a small list of numbers (database version, rows of the
  main tables) made at the same moment.
- **Retired file** (exists, 002): gains nothing new. `files_deleted_at` now also means that the stored copies were cleared.
- **Session** (exists, 001): read by its own account.

No new database table and no migration.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: On a mid-range Android phone and an iPhone on Egyptian mobile data, the home page shows its main content in
  under 3 seconds and a lesson starts to play within 3 seconds of tapping.
- **SC-002**: The crawl of the live site finds 0 dead links, 0 placeholders and 0 links to a section that is not built.
- **SC-003**: 100 scripted sign-in attempts without a valid check compare 0 passwords and send 0 emails.
- **SC-004**: A release without a database change interrupts no page for more than 5 seconds, and takes less than 10 minutes
  from the approval.
- **SC-005**: A broken release is replaced by the previous version within 3 minutes without anyone acting.
- **SC-006**: A restore from the newest copy on an empty server is finished in under 2 hours, and the site then shows the
  same content.
- **SC-007**: Each fault that is caused on purpose reaches Ahmed's phone within 20 minutes; the missing backup by 05:00.
- **SC-008**: A code email reaches a Gmail and an Outlook inbox, not spam, within 2 minutes, in 5 of 5 tries.
- **SC-009**: From another network, only ports 22 and 443 of the server answer, and 443 refuses a browser that does not come
  through Cloudflare.
- **SC-010**: The monthly cost stays inside scenario A of `OPERATIONS_COSTS.md` (about $7–8 with today's prices), apart
  from the domain.

## How each requirement is checked

| Requirements | How |
|---|---|
| FR-001–FR-007, US1 | the deployment rehearsal in CI (production stack on one machine); by hand on the real server |
| FR-008–FR-011, D1–D5 | unit test of the navigation list, end-to-end, the crawl, pictures |
| FR-012–FR-017, US2 | unit and integration tests in Go, end-to-end with the test keys, the rehearsal against Cloudflare's real test service |
| FR-018–FR-019, US3 | the rehearsal with MinIO behind HTTPS; by hand on R2 |
| FR-020 | the existing `email-preflight` command, a test that starts each service with its production settings, and five real emails by hand |
| FR-021–FR-022 | the rehearsal; a guard in CI for files that must not be committed |
| FR-023–FR-027, US4 | the rehearsal: A, B, broken C, back to B, back to A; with a database change: good, unhealthy after it, failed in the middle of it, and stopped; a changed setting; and two trials of the workflow (T041, T058) |
| FR-028–FR-031, US5 | the rehearsal; once for real on the server before opening |
| FR-032–FR-034, US6 | unit and integration tests with a fake Cloudflare and a fixed clock; by hand once on one real file |
| FR-035–FR-038, US7 | the rehearsal stops each part in turn; by hand, one real alert of each kind |
| FR-039, US8, D9 | integration, permission sweep, end-to-end, pictures |
| FR-040, FR-041 | docs-guard, and the reviewer |
| SC-003, SC-005 | integration test and the rehearsal, before the real server |
| SC-001, SC-002, SC-004, SC-006–SC-010 | measured on the real site, phones and mailboxes, written into `launch-record.md`; SC-002, SC-004 and SC-006 also in the rehearsal |

## Questions and answers

**[DECIDED 2026-12-23]** Ahmed accepted all sixteen answers as proposed. The ones marked ⛔ would have stopped the opening.
Nothing is bought yet: Q1 says which server, and T063 buys it.

| # | Question | Answer | Changes |
|---|---|---|---|
| Q1 ⛔ | Which server? The plans in `OPERATIONS_COSTS.md` changed: Contabo sells "Cloud VPS 4" now, and Hetzner shows all its shared plans as unavailable | **Contabo Cloud VPS 4**: 4 vCPU, 8 GB, 100 GB, €5.76 a month for the first 24 months, a region in the EU. Hostinger KVM 2 is the second choice: $215.76 paid at once for 24 months | FR-001, `OPERATIONS_COSTS.md` |
| Q2 ⛔ | 003 left this open: hide the links to اسأل الشيخ until 006, or let them lead to a "coming soon" page? | **Hide them**, and with them every other section that is not built (سؤال وجواب, الاختبارات, حسابي, and nine places in the admin panel). A page that says "coming soon" is a placeholder | FR-008–FR-010, D1–D5 |
| Q3 | How long may a visitor's browser keep a file? 002 left it open | **30 days** for browsers, the same time a deleted lesson can be restored in; a year for Cloudflare, because those copies can be cleared | FR-033 |
| Q4 | Does asking for a new verification code need the check too? It is part of sign-up and sends an email to any address typed in | **Yes**. The button «ابعت كود جديد» inside the code screen does not: it only works for a code that was already asked for with a check | FR-012 |
| Q5 | Is sign-up open before 007? | **Yes**, with the check. The other admins need it: `BR-A6` says an added admin signs up like anyone. No page links to it except sign-in | US3 |
| Q6 | Does each release wait for Ahmed? | **Yes**, one tap on GitHub. He can remove the step later | FR-023 |
| Q7 | Where do the backups go? `ARCHITECTURE.md` §10 proposes a folder in the private bucket | **A bucket of their own**, `alshimy-backups`, because a key can be limited to a bucket but not to a folder. A key stolen from the API then cannot touch the backups | FR-018, FR-028, FR-029 |
| Q8 | When may search engines list the site? | **When Ahmed says so**, after the checks on real phones and when there is enough content. Until then people with the link can open it | FR-007 |
| Q9 | How often is a restore tested? The proposal is monthly | **Weekly and by itself**; it costs nothing | FR-030 |
| Q10 | Who gets the alerts, and how? | **Ahmed's own email**, through the two monitoring services. Telegram can be added in their settings | FR-035 |
| Q11 ⛔ | New passwords are compared with a public list of stolen passwords (Have I Been Pwned). The first five characters of a hash are sent, never the password. The code refuses to run in production until this is approved | **Approve.** It is free, needs no account, and is already built | FR-021 |
| Q12 | The sessions list and "sign out everywhere" belong to no feature, and the constitution requires them because there is no second factor. In 009? | **Yes**, small, before the admin panel is online. Leaving it for later would be an exception to the constitution, which only Ahmed can give | US8 |
| Q13 | Are the media files backed up as well? | **No.** R2 keeps them safely, and no program here can delete a bucket. Ahmed keeps the original recordings on a disk of his own, as he does now | Out of scope |
| Q14 | Who owns the accounts (OQ-11)? | **A project email controlled by Ahmed**, two-step sign-in on every account, and a password manager | owner-checklist |
| Q15 | What does `/admin` show before the dashboard exists? | **السلاسل والدروس.** No feature in `PRD.md` §8 names the dashboard (الرئيسية). Proposed: 006 builds it, when there are questions to show. T004 writes that as a proposal | FR-010 |
| Q16 | Sign-in allows 600 tries a minute from one address today, a number from the old platform's campuses | **30 a minute from one address.** The limits per email (6) and per browser (10) stay | FR-015, research R6 |

## Out of scope

- A second environment (staging), automatic scaling, more than one server.
- A copy of the media files outside R2 (Q13), and moving content from YouTube (004, 010).
- The dashboard's "service health" (`PRD.md` §5.1): "last backup" and "emails today" wait for the dashboard. Until then the
  alerts of US7 are how failures become visible.
- The password reset by code (`BR-A4`) and the drawn sign-in screens: 007, as before. The reset keeps its emailed link.
- Two-step sign-in for admins: decided against on 2026-12-18.
- A strict script policy (`script-src`): Next.js needs a change to every page for it. The headers of FR-006 come first;
  010 can add it.

## Assumptions

What 009 relies on, read in the code of `003-public-site` at `d7dc083` on 2026-12-22, and compared again with `317eb14` before
the build (T001): 003 changed its page "not found", the answer for a lesson without sound and their tests since then. All of
A1–A16 still hold, and so do the list of "coming soon" pages and the list of accepted pictures.

| # | 009 relies on | In the code |
|---|---|---|
| A1 | The configuration refuses unsafe production values | ✅ `internal/config/config.go`: https origins, no fake sign-in, no development keys, `resend` for the worker, two different buckets. None of it is relaxed here |
| A2 | Redis needs a password **and TLS** outside development | ✅ `REDIS_TLS_ENABLED must be true outside development`. So Redis gets a certificate made on the server (research R5) |
| A3 | `/healthz` and `/readyz` exist; `/api/health`, which `ARCHITECTURE.md` §10 names, does not | ⚠️ The web server maps `/api/health` to `/readyz`; no change in the API |
| A4 | `bootstrap-admin` and `email-preflight` can run on the server | ❌ The first is only in the test image, together with the test data seeder; the second is in no image. T030 adds both to the normal image. The seeder stays out |
| A5 | An older version can run on a newer database | ❌ `CheckSchemaAtLeast` refuses a database newer than the build. Rolling back over a migration therefore needs the backup (research R9) |
| A6 | The production build of the web app leaves `/api` to the web server in front | ✅ `next.config.mjs`: no rewrite without `ALSHIMY_PROXY_API=1` |
| A7 | Sign-in and the other forms are separate components that all go through `postJSON` | ✅ `components/auth/*`, `lib/api/http.ts`. A request refused for its form protection is sent again once; the check is verified after that protection, so it is not used up |
| A8 | Request bodies are small and strict: 512 bytes for the reset, 2048 for sign-up | ✅ A check can be 2048 characters, so it travels in a header (research R6) |
| A9 | Deleting files for good happens in one place | ✅ `media.DeleteRetiredFiles` through `RetiredFileStore`; the worker runs it at start and every hour |
| A10 | Public files are stored with `max-age=31536000, immutable` | ✅ `internal/storage/public.go`. Changed by FR-033 |
| A11 | Links to unbuilt sections: menu, bottom bar, desktop header, `/about` | ⚠️ Also the desktop footer (`/qa`), the page a student lands on after signing in (`/me`), `/admin` itself and one settings tab |
| A12 | The API trusts forwarding headers only from the addresses in `TRUSTED_PROXIES` | ✅ `router.go`. Empty today |
| A13 | The pages ask the API from the web app's own address | ✅ Accepted in 003 (A20 there). The admin pages share one budget because of it; research R6 gives each visitor their own |
| A14 | Session data has times but no device name, and the reason "signed out everywhere" exists already | ✅ Table `sessions`, `LOGOUT_ALL`. 001's list of routes also names "list and end sessions" for `/sessions`, but only signing in was built. The list in US8 shows times only; storing browser names would be new personal data |
| A15 | Test pictures compare every accepted page with its baseline | ✅ `e2e/visual`. D1–D5 change almost all of them, so their baselines are replaced once, after Ahmed accepts them (T026) |
| A16 | The repository is public | ✅ GitHub gives free protected environments and free image storage to public repositories. It also means that every file here can be read by anyone |
