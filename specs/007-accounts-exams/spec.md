# Feature Specification: Accounts and Exams

**Feature Branch**: `007-accounts-exams`

**Created**: 2026-12-25

**Status**: Plan written, waiting for a review and for Ahmed's answers (see [Questions and answers](#questions-and-answers))

**Input**: User description: "plan 007 (accounts and exams) the same way, on top of 006" (PRD milestone M7: signup with code,
password reset, full name rules, progress sync, exam builder with multiple choice, true/false and essay, attempts engine,
essay grading queue, results)

## Context

A student who has listened to a whole series can take its exam. For that the student has an account, with the name that will
one day stand on a certificate. The exam has questions that are marked at once and questions that a person reads. An admin
builds it, grades the essays and releases the result. The account also remembers how far the student has listened, on every
device.

Two things make this feature different from the ones before it:

- **The clock decides.** An attempt that is started counts, and it ends at its time, whatever happens to the phone, the
  connection or our server.
- **The page is in the hands of the person who is tested.** Everything that reaches the browser can be read there, and
  everything that comes from it can be made up. The right answers, the notes for the grader and the time belong to the
  server.

001 left sign-up, sign-in, password reset and sessions, 002 the admin rights that begin with a reset, 003 listening on the
device, 006 the bot, the count of emails and the dashboard. The parts are listed at the beginning of [plan.md](plan.md).

What comes later: requests for an ijazah, certificates, their pages and their PDF (008). A passed exam says that it is
passed; the button for the award comes with 008.

## Clarifications

### Session 2026-12-25

This was written without a conversation. Every question that belongs to Ahmed is in one list, Q1–Q16, under [Questions and
answers](#questions-and-answers), with the answer the plan assumes. None of them changes a `[DECIDED]` rule. Decided before
this session:

- Q: Who needs an account? → A: only whoever takes exams, keeps their listening on several devices or gets awards
  (`BR-G3`, `[DECIDED]`).
- Q: Which exams? → A: at most one for each series, none for other recordings, and never a duty (`BR-E1`, `[DECIDED]`).
- Q: Which settings must an exam have? → A: a duration without a default, and a number of attempts of at least one (`BR-E4`,
  `[DECIDED]`).
- Q: Do students see the right answers? → A: yes, after submitting; when exactly is a setting (`BR-E9`, `[DECIDED]`).
- Q: Who marks essays, and what happens meanwhile? → A: an admin; no new attempt starts while one waits (`BR-E12`,
  `[DECIDED]`).
- Q: How does the student hear about a graded result? → A: in the account, and on Telegram when it is connected. No email
  (`BR-T1`, `[DECIDED]`).
- Q: How is a password reset? → A: with a 6-digit code by email (`BR-A4`, `[DECIDED]`).
- Q: What about somebody whose address another person registered first? → A: left open for this feature (`BR-A4`). It is
  settled by User Story 1: nobody can register an address any more without the code sent to it.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Make an account (Priority: P1)

A student opens «حساب جديد», writes the full name, email and password, gets a code by email, enters it, and is signed in.

**Why this priority**: without it there is no exam. It also closes an open door: today an account exists, with a password,
before anybody proved the address.

**Independent Test**: the form and the code against Mailpit, with the test keys of the human check.

**Acceptance Scenarios**:

1. **Given** a new address, **When** the form is sent with three Arabic words as a name, **Then** the page asks for the code
   from the email, and there is no account yet.
2. **Given** the right code, **When** it is entered, **Then** the account exists with the name and password of this form, the
   student is signed in, and goes on to where they came from.
3. **Given** a stranger filled in the form with my address and a password of their own, **When** I make my account with my
   form and my code, **Then** the account has my name and my password, and the stranger's form can never be finished.
4. **Given** the address has an account already, **When** the form is sent, **Then** page, answers, waiting times and the
   number of tries are the same as for a new address. No email is sent. The page tells everybody what to do in that case.
5. **Given** a name of two words, in Latin letters or with a number, **When** it is typed, **Then** the form says what is
   missing before it is sent.
6. **Given** five wrong codes, or ten minutes, **When** the right code is entered, **Then** it does not work, and a new one
   can be asked for.
7. **Given** the day's emails are used up, **When** anybody opens the form or sends it, **Then** it says so and does not
   promise a code.

---

### User Story 2 - A new password (Priority: P1)

A student forgot the password, asks for a code, enters it, writes a new password, and signs in.

**Why this priority**: it is the only way back into an account, and the way an admin gets the rights (`BR-A6`).

**Independent Test**: three steps against Mailpit, for a student, a listed admin, an unknown address and a stopped account.

**Acceptance Scenarios**:

1. **Given** any address, known or not, **When** a code is asked for, **Then** the next page is the same, with the sentence
   that we do not say whether there is an account.
2. **Given** the right code, **When** a new password is saved, **Then** the old one stops working and every device is signed
   out. The student signs in with the new one.
3. **Given** three wrong codes, **When** the right one is entered, **Then** it does not work.
4. **Given** an address that is on the list of admins and waits, **When** its owner finishes a reset, **Then** the admin
   rights begin, and not one step before.
5. **Given** an address that somebody began to register and never proved, **When** its owner uses «نسيت كلمة السر»,
   **Then** nothing arrives, because there is no account; the page says «ولو لسه معملتش حساب، اعمل واحد» to everybody.

---

### User Story 3 - My account (Priority: P1)

The student opens «حسابي» and sees the name, the email, the series they are listening to, their exams and results, and where
the account is open.

**Why this priority**: results are only here for whoever has no Telegram.

**Independent Test**: a seeded student with one of everything.

**Acceptance Scenarios**:

1. **Given** a signed-in student, **When** `/me` opens, **Then** it shows name, email, Telegram, series with «9 من 24», each
   exam with its attempts and best result, the open devices, and the ways to sign out here or everywhere.
2. **Given** no award was asked for yet, **When** the student corrects the name, **Then** the new one is checked like at
   sign-up and is shown everywhere from then on.
3. **Given** an account of before this feature, with a name that is not three Arabic words, **When** the student wants to
   start an exam, **Then** the page asks for the full name first.
4. **Given** the bot works, **When** the student presses «اربط تليجرام» and then Start, **Then** the open page says that it
   is connected. «إلغاء الربط» ends it.
5. **Given** a signed-out visitor, **When** `/me` is opened, **Then** the sign-in page comes, and leads back here. An admin
   is led to the panel.

---

### User Story 4 - Listening goes along (Priority: P2)

A student listens to half a lesson on the phone and goes on at the same place on the laptop.

**Why this priority**: useful every day, but everything works on one device without it.

**Independent Test**: two browsers with one account, and a third without one.

**Acceptance Scenarios**:

1. **Given** a student on two devices, **When** the lesson is paused on one, **Then** the other one offers the same place at
   its next page.
2. **Given** a device with marks from before the account, **When** the student signs in, **Then** the account has them too.
3. **Given** a shared computer, **When** the student signs out, **Then** nothing of the account's listening is left on it,
   and what the device remembered before is there again.
4. **Given** a lesson that is marked as heard, **When** an old tab or an offline phone sends an earlier state, **Then** the
   mark stays.
5. **Given** a phone whose clock is a day wrong, **When** it sends its places, **Then** they are neither preferred nor lost.
6. **Given** a visitor without an account, **When** they listen, **Then** nothing about it is sent anywhere, as today.
7. **Given** a lesson with our film and a sound file of its own, **When** the student watched to 12:30 on the phone and
   listened to 5:00 on the laptop, **Then** a third device offers 12:30 in the film and 5:00 in the sound.

---

### User Story 5 - Build an exam (Priority: P1)

An admin opens a finished series, writes questions of three kinds, sets the time, the attempts and the pass mark, looks at
it as a student, and publishes it.

**Why this priority**: there is nothing to take before it exists.

**Independent Test**: an exam with all three kinds, published, changed twice, with attempts in between.

**Acceptance Scenarios**:

1. **Given** a series without an exam, **When** «اختبار السلسلة» is pressed, **Then** the editor opens as a draft that no
   visitor sees.
2. **Given** a question without a right answer, or no duration, **When** «نشر الاختبار» is pressed, **Then** it says what is
   missing and where.
3. **Given** a published exam with attempts, **When** the admin changes questions, **Then** students keep getting the old
   exam until «نشر التعديلات». When the kind, the points, the right answer, or the number of questions changed, a new version
   begins, and old attempts keep their questions and points.
4. **Given** only the wording changed, **When** the change is published, **Then** the admin chooses between «تصليح كتابة»,
   which also corrects the old attempts' texts, and a new version.
5. **Given** the draft, **When** «معاينة كطالب» is pressed, **Then** it looks and works as for a student, and nothing is
   stored or counted.
6. **Given** two admins with the same exam, **When** the second one saves over the first, **Then** they are told, and
   nothing is lost without a word.

---

### User Story 6 - Take the exam (Priority: P1)

A student reads the rules, presses «ابدأ الاختبار», answers on a phone while the time runs, loses the connection for a
minute, and submits.

**Why this priority**: it is what the feature is for.

**Independent Test**: exams of one to three minutes, with the connection cut, the page closed, two devices, a wrong clock,
and the server stopped.

**Acceptance Scenarios**:

1. **Given** the exam is open, **When** the student confirms the start, **Then** the attempt counts from this moment, and
   the time shown is the server's.
2. **Given** a double press or a lost answer of the server, **When** it is pressed again, **Then** it is the same attempt.
3. **Given** an answer, **When** two seconds have passed, **Then** it is stored, and the page says so. After a reload, or on
   another device, everything is there and the time went on.
4. **Given** no connection, **When** the student goes on writing, **Then** the page says that it is not stored yet, and
   stores it when the connection is back.
5. **Given** the same attempt in two tabs or on two devices, **When** the second one opens it, **Then** the first one says
   that the exam is open elsewhere, and takes no more answers until «كمّل هنا».
6. **Given** the time is over, **When** the page is open, **Then** it submits by itself. **When** it is closed, or the phone
   is off, **Then** the server submits what was stored, half a minute after the end.
7. **Given** questions without an answer, **When** «سلّم الاختبار» is pressed, **Then** a window says how many, and asks.
8. **Given** the browser's tools, **When** a student looks at everything that arrived, **Then** no right answer, no
   explanation and no note for the grader is in it.

---

### User Story 7 - See the result (Priority: P1)

After submitting, the student sees the result at once, or that a person still has to read the essays. Later they see which
answers were wrong.

**Why this priority**: an exam without a result is a form.

**Independent Test**: exams with and without essays, passed, failed, on the last attempt, with both settings for the right
answers.

**Acceptance Scenarios**:

1. **Given** no essay question, **When** it is submitted, **Then** points, percentage and «ناجح» or «لم تنجح هذه المرة»
   appear at once.
2. **Given** essays, **When** it is submitted, **Then** «اتسلّم، وبانتظار التصحيح» with the points of the other questions
   only, and no new attempt can begin.
3. **Given** a failed attempt with attempts left, **When** the setting is «بعد النجاح أو آخر محاولة», **Then** the right
   answers are not shown, and the page says when they will be.
4. **Given** passed, or the last attempt graded, **When** «مراجعة الإجابات» is opened, **Then** each question shows the own
   answer, the right one, the explanation; for essays the points and the comment. Never the notes, never who graded.
5. **Given** the student has passed, **When** the exam's page opens, **Then** it shows the result and no new start (Q3).
6. **Given** the exam was closed or the series was taken off the site, **When** `/me` opens, **Then** the old results are
   still there.

---

### User Story 8 - Grade the essays (Priority: P1)

An admin opens «تصحيح المقالي», reads the oldest attempt beside the notes, gives points and a comment, and releases the
result.

**Why this priority**: M7 is "a student passes an exam that has essay questions after an admin grades it".

**Independent Test**: four waiting attempts, two admins at the same time, one release, one reopening.

**Acceptance Scenarios**:

1. **Given** waiting attempts, **When** the page opens, **Then** they are listed, the oldest first, with name, exam, number of
   the attempt, and the points that are already known.
2. **Given** points for some answers, **When** the page is closed, **Then** they are kept, and the student sees nothing.
3. **Given** a score for every essay, **When** «اعتماد النتيجة» is pressed, **Then** total and verdict are what the page
   said before the press, the student sees them, and the admin and the time are stored.
4. **Given** two admins, **When** both release, **Then** there is one release, and the second one is told who did it.
5. **Given** a wrong grade, **When** an admin takes the attempt back for grading, **Then** the student sees «بيتراجع» until
   it is released again. While another attempt of the student is running or waiting, it is refused with the reason.
6. **Given** an essay that was left empty, **When** the attempt is opened, **Then** it says so, and 0 is chosen beforehand.

---

### User Story 9 - The result on Telegram (Priority: P2)

A student who connected the bot gets a message when the result is released.

**Independent Test**: the fake Telegram of 006.

**Acceptance Scenarios**:

1. **Given** a connected student, **When** a result is released, **Then** one message with exam, points and verdict arrives,
   with a button to «حسابي».
2. **Given** the student blocked the bot, **When** a message is refused, **Then** the connection ends, and `/me` says so. The
   result is there.
3. **Given** no connection, **When** a result is released, **Then** nothing is sent, also no email.
4. **Given** a link that is older than ten minutes, used, or of another student, **When** Start is pressed, **Then** the bot
   says that it does not work.

---

### User Story 10 - Look after students and attempts (Priority: P2)

An admin finds a student, corrects a name, stops an account, and downloads the results of an exam.

**Independent Test**: 60 seeded students, an exam with 40 attempts, a spreadsheet program.

**Acceptance Scenarios**:

1. **Given** the tab «الطلاب», **When** a name or an address is searched, **Then** the students are listed, and the words of
   the search are in no address.
2. **Given** a locked name, **When** an admin changes it, **Then** it changes, and the audit log has who and when, without
   the names.
3. **Given** a stopped account, **When** the student tries to go on, **Then** every device is signed out. The admin can open
   the account again.
4. **Given** an exam with attempts, **When** «تنزيل CSV» is pressed, **Then** Excel opens it with Arabic letters, and no cell
   runs as a formula.
5. **Given** an attempt that was lost for a reason outside the student, **When** an admin deletes it, **Then** it does not
   count any more (Q7).
6. **Given** the dashboard, **When** it opens, **Then** it shows the essays that wait, the new accounts and the submitted
   exams of the week.

---

### User Story 11 - Leave, and know what is kept (Priority: P1)

A student deletes the account with everything in it, without asking anybody.

**Why this priority**: what cannot be deleted must not be collected.

**Independent Test**: a student with marked data goes through everything, deletes the account, and the marks are searched.

**Acceptance Scenarios**:

1. **Given** the password, **When** «امسح حسابي» is confirmed, **Then** name, email, chat, listening, attempts and answers
   are gone at once, every device is signed out, and the address can make a new account.
2. **Given** «الخصوصية», **When** it is read, **Then** it says what an account keeps, who sees it, and how to delete it.
3. **Given** a marked name, address and essay, **When** the logs, the audit log, the queue, the addresses of pages and the
   public answers are searched, **Then** they are in none of them.

### Edge Cases

- **The clock of the phone is wrong, or is changed in the middle**: the page counts from what the server says is left, with a
  clock that nobody can set.
- **The server restarts during an exam** (a release takes seconds): the page tries again and stores later. An attempt whose
  time ended meanwhile is submitted after the start with what was stored.
- **The server is away for many minutes**: the time does not stop. An admin can delete the attempt (Q7). The runbook says to
  look for running attempts before a planned pause.
- **The session would end before the exam**: the start asks to sign in again first.
- **The series goes back to «مستمرة», is hidden or deleted while somebody is in the exam**: this attempt goes on to its end;
  a new one does not start.
- **The number of attempts is lowered or raised later**: it holds for the next start. Raising it after somebody saw the right
  answers gives them an easy attempt; the settings say so.
- **All essays are empty**: the attempt still waits for an admin, as the rule says (`BR-E8`); every score is already 0, one
  press releases it.
- **An address with a mistake at sign-up**: no code arrives, and no account is made. The hint of 006 for common slips
  («تقصد gmail.com؟») stands here too.
- **Somebody signs up with my address again and again**: at most six emails a day reach me, and none of them can be used by
  them.
- **The account of an admin**: it has no exams, no listening and no «حسابي»; it is deleted only after it left the list of
  admins. Attempts of before stay, and nobody grades an attempt of their own. The address of everybody who was ever on that
  list stays in the audit log, and «الخصوصية» says so.
- **Two hundred students load their pages in the same minute, all behind the address of one mobile company**: each page learns
  who is signed in, and the panel opens (SC-011).
- **"Send again" the day after**: the page says that the time is over and begins with the form. The codes of the day before
  still count for 24 hours each.
- **The first attempt is opened in a second window during the last one**: it shows no right answers until the last one is
  submitted.
- **One person with several addresses**: nothing prevents it, and it gives more attempts. It is said to Ahmed; an ijazah is
  approved by name (008).
- **Text that is pasted with invisible marks, Arabic digits in a code**: marks are taken out, digits are understood, as in
  001 and 006.

## Requirements *(mandatory)*

### Functional Requirements

**Accounts**

- **FR-001**: Sign-up MUST ask for full name, email and password, and an account MUST begin to exist only when the 6-digit
  code that was sent to the address is entered (`BR-A1`). It MUST get the name and the password of the form this code belongs
  to, and nothing of any other form with the same address.
- **FR-002**: The full name MUST have at least three words, Arabic letters and spaces only, 6 to 60 characters. The form MUST
  say what is missing while typing, and that this name goes on certificates and ijazahs (`BR-A2`).
- **FR-003**: A code MUST live ten minutes and work once. For sign-up it allows five tries, for a new password three. A new
  one can be asked for after 60 seconds and ends the old one (`BR-A1`).
- **FR-004**: No answer, status, number of tries, waiting time or email MUST tell whether an address has an account. The pages
  MUST tell everybody what to do in either case (`BR-A4`).
- **FR-005**: At most 6 codes in any 24 hours MUST be sent to one address for each of the two purposes, at most 4 of them asked
  for from one network, and at most 30 to all addresses from one network `[Q9]`. When the day's emails are used up, the forms
  MUST say so, to everybody, and MUST NOT promise a code.
- **FR-006**: A forgotten password MUST be replaced with a code by email and a new password (`BR-A4`). Every session MUST end,
  and nobody is signed in by it. Links in emails for this and for verification MUST be gone, with their pages and routes.
- **FR-007**: Admin rights MUST begin only at the end of such a reset, by an address that was listed before (`BR-A6`).
- **FR-008**: After signing in or up, the student MUST go on where they came from, and only to pages of this site.

**My account**

- **FR-009**: «حسابي» MUST show name, email, Telegram, series with progress, exams with attempts and best result, and open
  devices, with ways to sign out here and everywhere (PRD §4.10).
- **FR-010**: A student MUST be able to change the name while it is not locked (`BR-A3`). Only 008 locks it. A name that does
  not fit `BR-A2` MUST be completed before an exam starts.
- **FR-011**: A student MUST be able to connect and disconnect Telegram (`BR-A5`), with a link that works once, for ten
  minutes, for this account only.
- **FR-012**: A student MUST be able to delete the account after entering the password (`BR-D2`) `[Q2]`.

**Listening**

- **FR-013**: For a signed-in student, places and marks MUST be kept in the account and offered on every device (PRD §4.4),
  with a place of its own for the sound of a lesson and for our film (005, FR-028). Without an account nothing MUST be sent,
  and no public page MUST ask who the visitor is.
- **FR-014**: What the device remembered MUST be added to the account at signing in `[Q4]`. The newest place wins, in the
  sound and in the film apart; a mark «مسموع» MUST go only when somebody takes it back; the clock of a device MUST NOT
  matter.
- **FR-015**: Signing out MUST take everything of the account from the device, also the lesson in the small player, and leave
  what the device had without it.

**Building**

- **FR-016**: Each series MUST be able to have one exam (`BR-E1`) with up to 100 questions of three kinds: one right answer of
  2 to 6 options, true or false, essay with points, longest answer and private notes (`BR-E5`).
- **FR-017**: Duration (1 to 180 minutes, no default), attempts (1 to 20), pass mark (default 60%), shuffling (default on) and
  the time of the right answers MUST be settings of the exam (`BR-E4`, `BR-E9`) `[Q5]`.
- **FR-018**: An exam MUST be publishable only when it is complete, and what is missing MUST be named.
- **FR-019**: Changes of a published exam MUST reach students only by a new publishing, all at once. Changed structure MUST
  make a new version; changed wording can be published as a correction (`BR-E10`).
- **FR-020**: Questions, order, points and pass mark of an attempt MUST NOT change once it has started, except the wording by
  a correction.
- **FR-021**: The preview MUST look as for students, and MUST NOT store or count anything. Two admins MUST NOT overwrite each
  other without a word.

**Finding**

- **FR-022**: The page of a series and of its lessons MUST show the card of a published exam: the award type (from 008 on), questions,
  duration, pass mark, attempts, for a signed-in student the attempts left; while the series is «مستمرة» the sentence
  «الاختبار متاح بعد اكتمال السلسلة» without a button (PRD §4.3).
- **FR-023**: «الاختبارات» MUST list the open exams, and each MUST have a page with its rules (PRD §4.9). No text of a question
  MUST be on any page before the start, in the search or in the site map.
- **FR-024**: An exam is open when its series is public and «مكتملة» and the exam is published (`BR-E2`).

**Taking**

- **FR-025**: Only a signed-in student with a complete name MUST be able to start (`BR-E3`), after a confirmation that says
  that the attempt counts from now on (`BR-E7`). The same press, repeated, MUST NOT make a second attempt.
- **FR-026**: The number of attempts MUST hold over all versions. None MUST start while one runs or waits for grading
  (`BR-E12`), or after passing `[Q3]`.
- **FR-027**: The end MUST be start plus duration by the server's clock (`BR-E6`). The page MUST show the server's remaining
  time and MUST NOT depend on the clock of the device.
- **FR-028**: Answers MUST be stored within two seconds after a change and at every change of question. The page MUST show
  whether everything is stored, MUST try again by itself, and MUST NOT lose what was typed by a reload.
- **FR-029**: After the end the server MUST accept answers for 30 seconds, then submit what it has, also when no page is open
  and after a restart (`BR-E6`).
- **FR-030**: One page at a time MUST hold an attempt; another one can take it over, and the first one is told.
- **FR-031**: Submitting MUST ask first and name the number of questions without an answer. Repeated, it MUST answer the same.
- **FR-032**: Right answers, explanations and notes MUST NOT leave the server before the student may see them; notes never.
- **FR-033**: Shuffled questions and options MUST keep their order for the whole attempt. «صح» and «خطأ» are not shuffled.

**Results**

- **FR-034**: The score MUST be points by total, compared with the pass mark without rounding (`BR-E8`). The best graded
  attempt counts.
- **FR-035**: Without essays the result MUST appear at once. With essays the student MUST see only the points of the other
  questions until the release (`BR-E8`).
- **FR-036**: The right answers MUST be shown for graded attempts after passing or after the last attempt, or after every
  attempt when the exam says so (`BR-E9`), and for none while another attempt of the student at this exam runs.
- **FR-037**: Results MUST stay in «حسابي» when the exam is closed, a new version exists, or the series is hidden or deleted.

**Grading**

- **FR-038**: Waiting attempts MUST be listed, the oldest first, with what PRD §5.5 names, and graded with whole points from
  0 to the most, an optional comment, and the notes beside the answer (`BR-E11`). Points MUST be kept while grading.
- **FR-039**: A result MUST be released once, only with a score for every essay, with the admin and the time stored
  (`BR-E11`). What the page announces MUST be what is released.
- **FR-040**: A released attempt with essays can be taken back for grading while no award came from it and no other attempt of
  the student is open (`BR-E11`).
- **FR-041**: A release MUST be sent to Telegram when it is connected, at most once, and never by email (`BR-T1`, `BR-T2`).

**Looking after it**

- **FR-042**: Each exam MUST have a list of its attempts with a CSV file that a spreadsheet program opens safely (PRD §5.5).
  An admin MUST be able to delete an attempt `[Q7]`.
- **FR-043**: The settings MUST have the tab «الطلاب»: search, change a name, stop and open an account, delete it (PRD §5.7).
- **FR-044**: The dashboard MUST gain the waiting essays, new accounts and submitted exams (PRD §5.1), the sidebar the number
  of waiting attempts.
- **FR-045**: Every action of an admin on exams, grades and students MUST be in the audit log (`BR-G6`), without a name, an
  address, a question or an answer.

**Personal details**

- **FR-046**: A name, an address, a chat or an answer MUST NOT appear in a log, the queue, an address of a page or of the API,
  or an answer to anybody but the student and the admins.
- **FR-047**: Deleting an account MUST remove name, email, password, chat, listening, attempts and answers at once, and the
  encrypted address of sent codes after 7 days at the latest. A sign-up that is not finished MUST be gone after 24 hours.
  What counts the codes MUST hold keyed hashes only, and go within 25 hours.
- **FR-048**: «الخصوصية» MUST say what an account keeps, that the admins read the essays, and how to delete it (PRD §4.16).

**The whole**

- **FR-049**: Everything MUST work on a laptop without an account at Telegram, Resend or Cloudflare.
- **FR-050**: The sections that 009 hid for this feature MUST be opened: الاختبارات, حسابي, and exams and grading of the panel.
- **FR-051**: The product documents MUST be updated with the code.

### Key Entities

- **Account**: name, email, password, role, state, chat; when the name was locked.
- **Code**: one form for sign-up or one wish for a new password, with its address, tries and end. It is gone after a day.
- **Place**: how far one student is in the sound and in our film of one lesson, and whether it is heard.
- **Exam**: belongs to a series; settings, a draft, and the version that students get.
- **Version**: the questions as they were published.
- **Attempt**: one student, one version, start, end, state, points, verdict, who graded.
- **Answer**: a chosen option or a text, for an essay with points and comment.
- **Notice**: one message about one release.

## Design decisions for Ahmed

The prototype draws Exam, Account, Auth, Reset, AdminExam, AdminGrading, and the cards on SeriesDetail and LessonDesktop.
Everything below is different from it or not in it. The pictures of all of them are taken in task T067, and Ahmed accepts each
one.

| # | Screen | Drawn | Proposed |
|---|---|---|---|
| D1 | Sign-up, address with an account | nothing | on the step with the code, for everybody: «لو الإيميل ده عليه حساب قبل كده، مش هيوصلك كود. ادخل بكلمة السر أو استرجعها.» with both links |
| D2 | Sign-up, name | a sample of two words | the hints as drawn; the common slips of an address as in 006 |
| D3 | Sign-up and reset, limits | nothing | «طلبت أكواد كتير النهارده. جرّب بكرة.» and «وصلنا لحد الإيميلات النهارده. جرّب بعد الساعة {time}.» |
| D4 | Code, six boxes | six fields | they look as drawn and are one field, so that the phone offers the code and a screen reader reads one thing |
| D5 | Reset, a third way | nothing | under the sentence of the artboard: «لسه معملتش حساب؟ اعمل حساب جديد.» |
| D6 | Auth on a computer | a phone only | the same card in the middle, as today |
| D7 | Account, awards | a list | left out until 008, with its heading and «الاسم اتقفل…» |
| D8 | Account, exams | nothing | «الاختبارات»: series, best result, attempts, «بانتظار التصحيح», a way to each result |
| D9 | Account, name | locked only | «عدّل الاسم» while it is open, with the sentence of sign-up |
| D10 | Account, the rest | connected, «تسجيل الخروج» | not connected: «اربط تليجرام»; «الأجهزة المفتوحة» with «اخرج من كل الأجهزة»; «غيّر كلمة السر»; «امسح حسابي» at the end |
| D11 | Exams list | only its place in the menu | cards of the open exams like the one on the page of a series; empty: «لسه مفيش اختبارات مفتوحة» |
| D12 | Start | «ابدأ الاختبار» starts at once | a window: «الوقت هيبدأ دلوقتي: {n} دقيقة، ومحاولة من {m}. جاهز؟» |
| D13 | Taking | one state | besides: «محفوظ», «بيتحفظ…», «مفيش نت، لسه ما اتحفظش»; the last minute in red and announced; open elsewhere; the window before submitting; «الوقت خلص» |
| D14 | Taking, the bottom bar | drawn | left out while an attempt runs: a wrong tap costs time. The header leads back, and «كمّل الاختبار» stands on the exam's page |
| D15 | Result, percentage | rounded | cut down, never up: 59.9% is shown as 59%, not as a 60% that failed |
| D16 | Result, award | «اطلب الإجازة» | left out until 008; the page says «ناجح» and leads to «حسابي» |
| D17 | Result, taken back for grading | nothing | «نتيجتك بتتراجع. هتظهر هنا تاني بعد الاعتماد.» |
| D18 | Builder, attempts | «3 محاولات · محاولة واحدة · مفتوح» | a number from 1 to 20. «مفتوح» goes, because the rule asks for a number (`BR-E4`; Q5) |
| D19 | Builder, right answers | «بعد النجاح بس · بعد كل محاولة · لا تظهر» | «بعد النجاح أو آخر محاولة · بعد كل محاولة». «لا تظهر» goes, because the rule says that students see them (`BR-E9`; Q5) |
| D20 | Builder, changes | draft or published | «فيه تعديلات لسه ما اتنشرتش», «نشر التعديلات», «ارجع للمنشور»; the window with «تصليح كتابة» or «نسخة جديدة» |
| D21 | Builder, points and length | three choices each | a number: 1 to 100 points, 100 to 5,000 characters, with the drawn ones as quick choices |
| D22 | Exams in the panel | a link in the sidebar | `/admin/exams`: series with an exam and its state; below them the finished series without one |
| D23 | Attempts | nothing | a list for each exam with filter, CSV, «افتح المحاولة», «رجّعها للتصحيح», «امسح المحاولة» |
| D24 | Grading on a phone | a computer only | the same in one column: list, then the attempt |
| D25 | Students | nothing | a tab «الطلاب» in the settings |
| D26 | Dashboard | «4 مقالي مستني تصحيح», «حسابات جديدة», «اختبارات اتسلّمت · 9 ناجحين» | as drawn. «طلبات إجازة» stays away until 008 |
| D27 | «الخصوصية», the message of the bot, the emails | nothing, a link | sentences in [contracts/ui-routes.md](contracts/ui-routes.md) |

## Questions and answers

⛔ marks what had to be answered before 007 is released.

**Answered by Ahmed on 2026-12-25: all sixteen as proposed.** With Q1, "link" becomes "code" in `BR-A6`, and nothing else in that rule
changes. For the emails (Q10 here, ٣ in [owner-checklist.md](owner-checklist.md)): nothing is bought now. The pictures (D1–D27)
still wait for him.

| # | Question | Answer the plan assumes | What it changes |
|---|---|---|---|
| Q1 ⛔ | `BR-A6` says that a new admin sets the password "from the **link** emailed to them". Since `BR-A4` it is a **code**. May the sentence be corrected? | yes: "with the code emailed to them". The decision itself stays: rights begin only with a new password, chosen after the address was listed and with the mailbox at hand | the words of a `[DECIDED]` rule. Changed after his yes, in T002 |
| Q2 ⛔ | Deleting an account (`BR-D2`): at once, by the student alone? And an account nobody uses? | at once, with the password, without a way back; attempts and results go too. Accounts that nobody uses stay until their owner deletes them | asking an admin first is slower and leaves the details longer. A period for unused accounts can be added later |
| Q3 | May somebody who passed take the exam again for a better mark? | no. The right answers are shown after passing, so a second time would prove nothing. The prototype offers a retry only after failing | one condition |
| Q4 | Are the marks of the device added to a new account? | yes, at every signing in, the newest wins | on a computer that is shared at home, somebody else's marks can come along; they can be taken back one by one |
| Q5 | The prototype offers «مفتوح» attempts and «لا تظهر» for the right answers. The rules say a number, and that they are shown | as the rules say: 1 to 20, and two choices | with another wish the rules change first |
| Q6 | Right answers after every attempt? | possible as a setting, with a warning: the next attempt has the same questions | — |
| Q7 | May an admin delete an attempt, for example after a power cut? | yes, with a window. It is gone and does not count; the audit log keeps who and when | without it a single attempt that broke off cannot be made good |
| Q8 | Do admins see the email of students? | yes, in «الطلاب» and in the CSV file. Whoever writes to us is found by it. Askers of 006 stay unseen | — |
| Q9 | Limits | codes: 6 a day for an address, 4 from one network, 30 for a network; three tries for a new password. Asking who is signed in: 12,000 a minute for the site and 3,000 for a network in the place of 120 and 60 | the second one changes a number that Ahmed accepted in 009 (its Q16), because an exam would use it up; research R18. The first one is what stands between a guesser and an account. Phones of one mobile company share addresses, so 30 can be too few on a busy day; research R3 |
| Q10 ⛔ | Emails: 100 a day for nothing. Every new account needs one | it stays, and the forms say when the day is over. **In the week an exam is announced: the plan for $20 a month** | about 100 new accounts a day, fewer when many questions are answered |
| Q11 | Does the student see who graded? | no. The admins see it | — |
| Q12 | Is the reason for a stopped account shown to the student? | no. Signing in says the same as for a wrong password, as today | a kind sentence would tell a stranger with a list of addresses who has an account |
| Q13 | How much of the result is in the Telegram message? | the series, points and «ناجح» or «لم تنجح هذه المرة» | without them the message only says that there is a result |
| Q14 | «كلمة المرور» (today) or «كلمة السر» (prototype)? | «كلمة السر» on every page and in both emails, as drawn | — |
| Q15 | An essay that was left empty | 0 is chosen beforehand; the admin still releases | — |
| Q16 | The new sentences | as listed in [contracts/ui-routes.md](contracts/ui-routes.md) | — |

**Said clearly**: this is an exam at home. Nobody can prevent a student from looking things up, asking somebody, or opening
a second account with another address. The rules here protect the numbers: time, attempts, points. Whether somebody deserves
an ijazah is decided by a person who approves it by name (`BR-W5`).

## Assumptions

- **A1**: 005 and 006 are merged before 007 is built. The plan stands on `ad61b42`; 005 has migration `0005`, 006 `0006`, so
  this one is `0007`.
- **A2**: part B of 009 is open: no server, no email account, no bot exists. If the site went live with 009 before, there are
  accounts with short names; they are kept (FR-010).
- **A3**: some hundred students, at most 200 in one exam at the same moment, exams of up to 100 questions.
- **A4**: API and worker run on one server with one clock, as 009 has it. Two workers would still be right.
- **A5**: one emailed code is one email of the day's limit, counted as in 006.
- **A6**: 006 leaves `internal/telegram`, the webhook, the fake Telegram, `service_checks` and the count of the day's emails
  as its plan says.
- **A7**: 008 locks the name, adds the awards to «حسابي», refuses to take back an attempt with an award, and keeps the award
  when an account is deleted.

## Success Criteria *(mandatory)*

- **SC-001**: A student makes an account on a phone in under two minutes, the email included.
- **SC-002**: Of 20 starts in the same moment by one student, exactly one attempt exists.
- **SC-003**: With the page, the API or the worker stopped at every step of 100 attempts, no answer that the page called
  stored is missing, and every attempt is submitted within a minute after its end or after the server is back.
- **SC-004**: With the clock of the device moved by hours, before and during an exam, the time left differs from the server's
  by less than two seconds.
- **SC-005**: Marked right answers, explanations and notes are found in no page, no answer of the API and no log before the
  student may see them; the notes never.
- **SC-006**: For an address with and without an account, bodies, statuses, number of tries and limits are the same in every
  step, and the middle time of 200 answers differs by less than 10 milliseconds.
- **SC-007**: A place that is kept on one device is offered on another one within a minute.
- **SC-008**: A student passes an exam with essays after an admin graded it (M7), on a phone, from the page of the series to
  «ناجح» in «حسابي».
- **SC-009**: A released result is on Telegram within one minute, never twice.
- **SC-010**: After deleting an account none of its marks is in the database, except an encrypted address for up to 7 days,
  and the address of somebody who was ever on the list of admins, which stays in the audit log; backups follow after 8 weeks.
- **SC-011**: With 200 students in one exam, also when all of them are behind one address, no page is refused the answer to
  who is signed in, storing an answer takes under 300 ms for 95 of 100, the panel opens for an admin, and the public pages
  keep the budget of 003.
- **SC-012**: Running costs do not change: 0 dollars, as long as the day's 100 emails are enough (Q10).

## How each criterion is verified

| What | How |
|---|---|
| US1, FR-001–FR-005, FR-008, SC-006 | integration tests of the forms and codes (T010, T011), of the limits (T012), Playwright with Mailpit (T017); SC-001 by hand (T072) |
| US2, FR-006, FR-007 | integration tests (T013), the kept tests of 002 with a code in place of the link (T014), Playwright (T017) |
| US3, FR-009–FR-011 | integration tests and the student sweep (T018, T019), Playwright (T022) |
| US4, FR-013–FR-015, SC-007 | unit tests of the store (T023), integration tests (T024), Playwright with two browsers (T027) |
| US5, FR-016–FR-021 | unit tests of the rules (T028), integration tests with two admins (T029), Playwright (T033) |
| FR-022–FR-024 | the public sweep and its guard (T034), Playwright (T036) |
| US6, FR-025–FR-033, SC-002–SC-004 | integration tests with a moved clock, 20 at once and a killed server (T037–T040), Playwright with a cut line, two pages and a wrong clock (T046) |
| FR-032, SC-005 | a guard over every answer to a student (T041), the search over everything (T062) |
| US7, FR-034–FR-037 | a table of scores and of who sees what (T042), Playwright (T047) |
| US8, FR-038–FR-040, SC-008 | integration tests with two admins (T048), Playwright of the whole journey (T052) |
| US9, FR-041, SC-009 | the fake Telegram and a killed worker (T053), Playwright (T055); the real bot (T073) |
| US10, FR-042–FR-045 | integration tests, a file opened by a reader of spreadsheets (T056, T057), Playwright (T060) |
| US11, FR-012, FR-046–FR-048, SC-010 | deleting with marks (T061), the search over everything (T062), Playwright (T064) |
| FR-049, FR-050 | T069: the whole on a fresh clone; the tests of the hidden sections in the task that opens each |
| FR-051 | documents (T002, T003, T068) |
| SC-011 | the numbers of the limiter (T007), 200 students at once with their page loads, Lighthouse (T065) |
| SC-012 | the bill and the fullest day after a month (T076) |
| D1–D27 | pictures beside the artboards (T067), Ahmed |

## Out of scope

- Ijazah requests, certificates, their PDF, the locked name's moment, `/verify` (008).
- Exams for lessons and other recordings, question banks, random choice of questions, pictures or sound in a question.
- Proctoring: camera, locked browser, noticing copied text.
- Changing the email of an account; signing in with Google or Telegram.
- Reminders by email or bot, a list of results for the public, comparing students.
- Any question, explanation, note or comment written by a program (constitution VI).
- A page for the whole audit log.
