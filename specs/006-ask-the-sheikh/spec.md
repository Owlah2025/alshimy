# Feature Specification: Ask the Sheikh

**Feature Branch**: `006-ask-the-sheikh`

**Created**: 2026-12-25

**Status**: Plan approved, part A in work. Q1–Q17 are accepted as proposed (see [Questions and answers](#questions-and-answers))

**Input**: User description: "plan 006 "ask the sheikh" (M6) … the form, 2 questions a day for each email, Turnstile,
closing the intake, the tracking link and short code; the admin inbox with answers by text, voice and link; delivery by
email and Telegram; choosing and publishing questions; public Q&A, the home card, the search; the admin dashboard; opening
the sections 009 hid; the privacy page." (PRD milestone M6)

## Context

A visitor writes a question without an account. The sheikh, or an admin for him, answers from a phone with text, with a
voice recording, with a link to a lesson, or with any of them together. The answer goes to the asker by email or through the
site's Telegram bot, and it is always at the asker's private link. An answer that was marked for it can later be published,
without anything that says who asked.

This is the first feature that keeps personal details of people who have no account: an email address, sometimes a name, a
Telegram chat, and a question that can be very private. So the first rule of this plan is where those details may be, and
for how long.

009 built the human check, the email account and the server. 005 left a storage where a whole folder can be written and
deleted. 003 built the search. 006 joins them. The parts are listed at the beginning of [plan.md](plan.md).

What comes later: exams, accounts and their cards on the dashboard (007), ijazah requests (008). Broadcasts through the bot
are Phase 2.

## Clarifications

### Session 2026-12-25

This was written without a conversation. Every question that belongs to Ahmed is in one list, Q1–Q17, under [Questions and
answers](#questions-and-answers), with the answer the plan assumes. None of them changes a `[DECIDED]` rule. Decided before
this session:

- Q: Is an account or a verified email needed? → A: no (`BR-Q1`, `BR-Q2`, `[DECIDED]`). The tracking link is the guaranteed
  way to the answer.
- Q: How many questions? → A: 2 for each email in a Cairo day, with fixed words for the third (`BR-Q3`, `[DECIDED]`).
- Q: Who answers? → A: any admin; the name is in the audit log and nowhere public (`BR-N1`, `[DECIDED]`).
- Q: What makes an answer public? → A: "publishable" when it was sent, and an admin who publishes it (`BR-N4`, `[DECIDED]`).
- Q: What may the site send by email? → A: the two codes and answers to questions, nothing else (`BR-T1`, `[DECIDED]`). So
  there is no "we received your question" by email.
- Q: Does 006 build the dashboard? → A: yes, and it opens the sections that 009 hid (`[DECIDED]` 2026-12-23).

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Ask a question (Priority: P1)

A visitor opens «اسأل الشيخ» on a phone, writes an email address and a question, chooses email or Telegram, and sends. A
page says that it arrived, with a number and a link to keep.

**Why this priority**: without questions there is nothing to answer.

**Independent Test**: the form against the local stack, with the test keys of the human check, up to the third question of
one address.

**Acceptance Scenarios**:

1. **Given** the intake is open, **When** a visitor sends a valid question, **Then** a page shows the short code, the
   tracking link with a copy button, and a sentence to keep the link. No email is sent.
2. **Given** this address asked once today, **When** the second question is sent, **Then** it is accepted. After the first
   one the page says «باقي لك سؤال واحد النهارده».
3. **Given** two questions from this address today, **When** a third is sent, also as `Name+x@gmail.com` or with dots,
   **Then** it is refused with the words of `BR-Q3`, what was typed stays in the form, and a link leads to the published
   answers.
4. **Given** the answer of the server was lost on the way, **When** the visitor presses again, **Then** the same question
   comes back with the same code. It is not stored twice and does not use up the second question of the day.
5. **Given** the visitor is typing, **When** similar questions have been published, **Then** up to five of them appear under
   the field. Nothing stops the visitor from sending.
6. **Given** an admin closed the intake, **When** anybody opens the page, **Then** the closed message stands in place of the
   form, with a way to the published answers. A form that was open before is refused with the same message.
7. **Given** Cloudflare's check does not answer or refuses, **When** the question is sent, **Then** the words of 009 appear
   and the text stays.

---

### User Story 2 - Follow the question (Priority: P1)

The asker opens the link days later, on another device, and sees where the question stands. When the answer is there, they
read it and hear it.

**Why this priority**: it is the only delivery that cannot fail (`BR-Q2`).

**Independent Test**: one question taken through all its states while its page is open.

**Acceptance Scenarios**:

1. **Given** a valid link, **When** it is opened, **Then** the page shows the code, the state, the asker's own question, and
   the answer when there is one: text, voice with its length, the lesson from its minute. Never the email address or the
   name.
2. **Given** a link that is wrong, cut off or made up, **When** it is opened, **Then** one and the same page says that there
   is no such question.
3. **Given** Telegram was chosen and is not connected, **When** the page is opened, **Then** «اربط تليجرام» is there. After
   Start in the bot, the open page says that it is connected, without a reload.
4. **Given** the question was closed without an answer, **When** the page is opened, **Then** it says so with the reason.
5. **Given** somebody sends the link in a chat program, **When** that program makes a preview, **Then** the preview has no
   word of the question.

---

### User Story 3 - Answer from the phone (Priority: P1)

An admin opens «الأسئلة» on a phone, reads the oldest question, writes a few lines, links a lesson, chooses «خاص للسائل»,
and sends.

**Why this priority**: questions without answers are a promise that is not kept.

**Independent Test**: one question answered with text, one with a lesson only, one closed, with two admins at the same time.

**Acceptance Scenarios**:

1. **Given** new questions, **When** the admin opens the page, **Then** they are listed, the oldest first, with علم, age,
   channel and whether Telegram is connected. The list can be searched and filtered by علم.
2. **Given** the admin begins to write, **When** two seconds pass, **Then** the draft is saved and the question is «قيد
   الإجابة». Another admin sees who began, and can go on with it.
3. **Given** a draft with text, a voice recording or a lesson, or any of them together, **When** «إرسال الرد» is pressed,
   **Then** the question is answered, the delivery begins, and the screen says by which way. With none of the three the
   button cannot be pressed.
4. **Given** two admins have the same question open, **When** both send, **Then** one answer is sent and the other admin is
   told, with their text still there.
5. **Given** a sent answer, **When** an admin corrects it, **Then** nothing changes for anybody while they write; after
   «عدّل» the tracking page has the new text at once, and it is sent again only when «ابعته تاني للسائل» is ticked.
6. **Given** questions that nobody will answer, **When** the admin selects them and closes them with a reason, **Then**
   their pages say so and nothing is sent.
7. **Given** too many questions, **When** the admin switches «استقبال الأسئلة» off, **Then** US1.6 applies at once.

---

### User Story 4 - Answer with the voice (Priority: P1)

The sheikh opens a question on an iPhone, presses «سجّل صوت», speaks for three minutes, listens to it, and sends.

**Why this priority**: M6 is done when a question ends in "a voice answer on Telegram". Most answers will be spoken.

**Independent Test**: recordings from Chrome, from an iPhone and a voice memo, each up to the tracking page and the bot.

**Acceptance Scenarios**:

1. **Given** the microphone was allowed, **When** the admin records and stops, **Then** the length shows, the recording can
   be heard at once, and it goes up while the admin looks at it.
2. **Given** a call comes in or the phone is locked, **When** the recording breaks off, **Then** what was said until then is
   kept and the screen says at which second it stopped. Nothing is sent by itself.
3. **Given** ten minutes, **When** they are reached, **Then** the recording stops and says so. A longer file is refused and
   never cut.
4. **Given** the browser cannot record or the microphone was refused, **When** the admin presses the button, **Then** a
   sentence says what to do, and a file with a recording can be chosen instead.
5. **Given** a recording without any sound in it, **When** it has been checked, **Then** the admin is told and it cannot be
   sent.
6. **Given** the upload fails, **When** the connection is back, **Then** it goes on, and leaving the page before that asks
   first.

---

### User Story 5 - The answer arrives by email (Priority: P1)

The asker gets one email that says that the answer is there, with the text when it is short, and the link.

**Why this priority**: email is the way that is chosen when nothing is chosen.

**Independent Test**: the local mail catcher, with a sender that refuses, that is slow, and that says that the day's limit
is reached.

**Acceptance Scenarios**:

1. **Given** an answer was sent, **When** the email account accepts it, **Then** the asker has one email, and the inbox says
   «اتبعت بالإيميل».
2. **Given** the email service does not answer, **When** a try fails, **Then** it is repeated three times with growing
   pauses and then marked as failed, visible to the admins, with «ابعته تاني».
3. **Given** the day's emails are nearly used up, **When** more answers are sent, **Then** they wait for the next day in
   their order, and the codes for signing up and for the password still go out.
4. **Given** the worker is killed after the service took the email, **When** it starts again, **Then** the asker does not
   get a second one.

---

### User Story 6 - The answer arrives on Telegram (Priority: P1)

The asker pressed Start in the bot after sending the question. The answer comes as a message, the recording as a voice message.

**Why this priority**: the end of M6, and the way that costs nothing and has no daily limit.

**Independent Test**: a Telegram in memory that can press Start, refuse, be slow and be blocked.

**Acceptance Scenarios**:

1. **Given** the deep link of the question, **When** Start is pressed, **Then** the bot answers «تم الربط ✅ هيوصلك الرد هنا
   إن شاء الله», and the question is connected to this chat only.
2. **Given** a connected question, **When** it is answered, **Then** the text comes as a message with a button to the
   tracking page, and the recording as a voice message.
3. **Given** the asker never pressed Start, or blocked the bot, **When** the answer is sent, **Then** it goes by email.
4. **Given** the worker stops between the text and the voice, **When** it starts again, **Then** only what is missing is sent.
5. **Given** the asker presses Start after the answer went out by email, **When** the bot gets it, **Then** it answers with
   the link to the answer.
6. **Given** somebody writes a question to the bot, **When** it arrives, **Then** the bot says that questions are asked on
   the site. The text is not kept.

---

### User Story 7 - Publish answers, and find them (Priority: P2)

An admin takes an answered question, writes a clear title without anything personal, and publishes it. A visitor finds it in
«سؤال وجواب», on the home page and in the search.

**Why this priority**: it saves the sheikh from answering the same thing again. It needs answered questions first.

**Independent Test**: one publishable and one private answer; every public page and the search looked through for both.

**Acceptance Scenarios**:

1. **Given** an answer marked «قابل للنشر», **When** an admin opens the publishing queue, **Then** it is there. A private
   one is not, and no request can publish it.
2. **Given** the admin wrote the title and looked through question and answer, **When** «نشر» is pressed with the box ticked
   that nothing in them says who asked, **Then** it is public. When the text holds the asker's name, an address, a phone
   number or a link, the screen shows the place first.
3. **Given** published answers, **When** a visitor opens «سؤال وجواب», **Then** they can filter by علم, search, open an
   answer in place, hear it, and open its own page with related ones.
4. **Given** three published answers, **When** the home page is opened, **Then** the card «اسأل الشيخ» shows them, those
   that an admin put first at the top.
5. **Given** a published answer is taken back or its answer is changed, **When** any page is loaded, **Then** it is gone
   from all of them, and its recording from the public storage. After a change it can be published again under the same
   address.

---

### User Story 8 - Private stays private (Priority: P1)

An asker's name, address and chat are in one place, are shown to nobody who does not need them, and disappear.

**Why this priority**: it is a promise in the form and in «الخصوصية», and a mistake here cannot be taken back.

**Independent Test**: a question with marked details goes through everything; every answer of the API, every page, log,
email, audit entry and queue is looked through for the marks.

**Acceptance Scenarios**:

1. **Given** a question was answered or closed 180 days ago, **When** the hourly job runs, **Then** its address, name and
   chat are gone, and the question and the answer stay without them.
2. **Given** somebody asks for their question to be deleted, **When** an admin deletes it with its number, **Then** the
   question, the answer, the recording and the details are gone, and the link says that there is no such question.
3. **Given** the marked details, **When** the search over everything runs, **Then** the address is found in the question's
   row and in the email to that address, and nowhere else.
4. **Given** «الخصوصية», **When** it is opened, **Then** it says what is kept, why, how long, and who carries it.

---

### User Story 9 - See the day at a glance (Priority: P2)

An admin opens the panel and sees what waits for somebody, how the last week was, and whether every service works.

**Why this priority**: questions and failed deliveries need a place where they are noticed. The rest is convenience.

**Independent Test**: a seeded database with one of everything that can wait or fail.

**Acceptance Scenarios**:

1. **Given** the admin signs in, **When** the panel opens, **Then** «الرئيسية» shows the live state, what needs somebody
   with a link to each queue, the last seven days, the last things that happened, and the state of the services.
2. **Given** a service has a fault, **When** the page is open, **Then** it is marked in red within five minutes, in words
   that say what to do.
3. **Given** new questions, **When** the admin is on any page of the panel, **Then** their number stands beside «الأسئلة».
4. **Given** a page that nobody uses, **When** it asks for new numbers by itself, **Then** the session still ends as before.

### Edge Cases

- **A mistyped address**: nobody notices, the answer goes to a stranger or comes back. The form asks «تقصد gmail.com؟» for
  common slips; the link stays the guaranteed way. A returned email is not noticed by the site.
- **The question holds private details itself** (a name, a place, an illness): it is shown to the asker and to admins only.
  Publishing writes a new title and a new text; the original is never published.
- **The recording says the asker's name**: no program notices it. The box in scenario 7.2 asks the admin to have heard it.
- **A linked lesson is hidden or deleted later**: its link disappears from the answer, on the private and on the public
  page; an answer of which nothing is left disappears from the public pages, and the admins see it in the queue.
- **A علم that questions use** cannot be deleted, as today for series.
- **The daily limit is changed during the day**: it holds from the next question on. A closed or deleted question still
  counts for its day.
- **Midnight**: the day of a question is the day in Cairo in which it arrived.
- **Many people behind one address**: Egypt's mobile networks put many subscribers behind one. The limit for a network is
  therefore higher than the rule's proposal (Q5), and has other words than the limit for an email.
- **An admin changes an answer while it is being delivered**: the running delivery stops and the new answer is sent as a whole.
- **Telegram or the email service is away for hours**: see US5.2. The answer is at the link all the time.
- **The key for the links is lost or replaced** (a new server without the old file): old links go on working; the next email
  of an old question brings a new link (research R4).
- **Two tabs, two languages of digits, text pasted with invisible marks**: Arabic digits stay as typed; control and
  direction marks are taken out; at least 15 and at most 1,500 characters are counted after that.
- **A question that is never answered or closed** keeps its details, because the answer could not be delivered without them.
  «الخصوصية» says so, and the dashboard shows how old the oldest one is (Q1).

## Requirements *(mandatory)*

### Functional Requirements

**Asking**

- **FR-001**: Anyone MUST be able to ask without an account: email, question of 15 to 1,500 characters; name and علم are
  optional; the way of the answer is email unless Telegram is chosen (`BR-Q1`, `BR-Q7`).
- **FR-002**: At most two questions for each email in a Cairo day MUST be accepted, also when several arrive in the same
  moment. Capitals, spaces, `+…`, and dots at gmail.com MUST NOT make another address. The number MUST be a setting from 1
  to 10 (`BR-Q3`, PRD §5.7).
- **FR-003**: Every question MUST pass the human check of 009, and at most 20 a day MUST be accepted from one network
  address (`BR-Q4`) `[Q5]`.
- **FR-004**: The same press, repeated, MUST NOT store a second question.
- **FR-005**: While typing, up to five similar published questions MUST be offered. The text goes there without being stored
  or logged, and never as part of an address (`BR-Q10`).
- **FR-006**: An admin MUST be able to close the intake with a message. Everything else goes on (`BR-Q6`). After the release
  the intake is closed until an admin opens it `[Q2]`.
- **FR-007**: The form MUST say that the question can be published without the name `[Q3]`, and show the sheikh's own
  introduction once there is one, and nothing in its place before that.

**The private link**

- **FR-008**: Every question MUST get a link that cannot be guessed (256 bits) and a short code. The code alone MUST NOT
  open anything (`BR-Q8`).
- **FR-009**: The database MUST hold the link only in a form from which it cannot be read. No log, search engine, preview,
  stored copy or other site MUST get the link from us.
- **FR-010**: The page MUST show state, question and answer, and MUST NOT show email or name. Unknown, malformed and deleted
  links MUST answer the same.

**Answering**

- **FR-011**: The inbox MUST have the four tabs, a search by code and words, and the filter by علم, and MUST be usable with
  one hand on a phone. It MUST NOT show the asker's email `[Q6]`.
- **FR-012**: An answer MUST hold text, voice or a lesson with an optional minute, or any of them together, at least one
  (`BR-N2`). Only a published lesson can be linked.
- **FR-013**: Drafts MUST be kept on the server, one for each question, and MUST survive a closed page. Two admins MUST NOT
  overwrite each other without a word.
- **FR-014**: Sending MUST ask for «خاص للسائل» or «قابل للنشر» (`BR-N3`), and «خاص للسائل» MUST be chosen beforehand. A
  private answer MUST NOT become publishable later; the other way round is possible.
- **FR-015**: A sent answer can be changed; it is sent again only on request (`BR-N7`). Until the admin confirms the change,
  the asker and the visitors MUST have the answer as it was sent, and no other action than this one MUST be able to change
  it.
- **FR-016**: Questions can be closed with a reason, one or many at once, and opened again.
- **FR-017**: Each of these actions MUST be in the audit log with the admin, and without any text, name or address of the
  asker (`BR-G6`, `BR-N1`).

**Voice**

- **FR-018**: An admin MUST be able to record up to ten minutes in the browser, on an iPhone, an Android phone and a
  computer, hear it before sending, record again, or choose a file (`BR-N8`).
- **FR-019**: What was recorded before an interruption MUST be kept, and MUST NOT be sent without a press.
- **FR-020**: The server MUST decide from the bytes what a recording is, and MUST make from it one file that every browser
  plays and one that Telegram plays as a voice message. A file that is too long, silent or broken MUST be refused with its
  reason, and MUST NOT be shortened.
- **FR-021**: A recording MUST NOT have a public address while its answer is not published.
- **FR-022**: Only pages of this site, and none of the frames in it, MUST be able to ask for the microphone.

**Delivery**

- **FR-023**: Every sent answer MUST be delivered once: by Telegram when it was chosen and is connected, otherwise by email
  (`BR-N6`, `BR-Q7`). The state MUST be stored and shown.
- **FR-024**: A failed delivery MUST be repeated three times with growing pauses. Telegram that finally refuses MUST be
  followed by email. What failed in the end MUST be visible, with a button to send again.
- **FR-025**: A restart, a lost answer or two workers MUST NOT lead to a second email, or on Telegram to more than one
  repeated message.
- **FR-026**: Answers MUST stop 20 emails before the day's limit and wait for the next day in their order; codes come first
  (`BR-T4`). A refusal of the email service because of its limit MUST NOT count as a failed try.
- **FR-027**: The email MUST hold the code, the tracking link, and the text when it is short; no recording, no question, no
  name (`BR-T3`, `BR-N8`).
- **FR-028**: The bot MUST connect a question only through its own one-way link, only in a private chat, and only to the
  first chat that uses it. Calls that do not carry Telegram's secret MUST be refused.
- **FR-029**: The bot MUST answer everything else with one sentence that leads to the site, and MUST NOT keep what people write.
- **FR-030**: When the server has no bot, the form MUST offer email only, and everything else MUST work.

**Publishing**

- **FR-031**: Only an answer that was marked publishable when it was sent, and that an admin published, MUST be public
  (`BR-N4`). Title, text and علم of the question can be changed for it; the answer cannot.
- **FR-032**: Publishing MUST ask the admin to confirm that nothing says who asked, and MUST point out names, addresses,
  numbers and links that it finds.
- **FR-033**: A public answer MUST NOT show or contain in any field: name, email, code, link, channel, the original wording,
  or who answered; and its recording nothing that was written inside the file it was made from.
- **FR-034**: Taking back, changing or deleting a published answer MUST take it from every page with the next load, and its
  recording from the public storage and from Cloudflare within five minutes.
- **FR-035**: «سؤال وجواب» MUST have the filter, the search, a page for each answer with a fixed address, and related
  answers (PRD §4.8).
- **FR-036**: The home page MUST show the card «اسأل الشيخ» with up to three answers (PRD §4.1), the search of the site a
  group for them, and the site map their addresses.

**Personal details**

- **FR-037**: Email, name and chat MUST be deleted 180 days after the question was answered or closed (`BR-D1`) `[Q1]`, and
  what counts questions of a day after two days.
- **FR-038**: An admin MUST be able to delete a question with everything in it at once.
- **FR-039**: An address, a name, a question or an answer MUST NOT appear in a log, an audit entry, a queue, an address of a
  page or of the API, or a message to anybody but the asker.
- **FR-040**: «الخصوصية» MUST say what 006 stores, for how long, and that Resend and Telegram carry the answers (PRD §4.16).

**The panel**

- **FR-041**: «الرئيسية» MUST show what PRD §5.1 lists, without what later features bring (Q12), and MUST NOT name a
  technical part.
- **FR-042**: Plays of lessons MUST be counted for each day and lesson, without anything about the listener (`BR-D3`).
- **FR-043**: The settings MUST have the tab «الأسئلة»: intake, message, number a day, introduction, Telegram.
- **FR-044**: The server's own check MUST warn when answers fail or wait too long, and when the bot does not work, but not
  about answers that wait for the next day.

**The whole**

- **FR-045**: Everything MUST work on a laptop without an account at Telegram, Resend or Cloudflare.
- **FR-046**: The sections that 009 hid for this feature MUST be opened: اسأل الشيخ, سؤال وجواب, the questions of the panel,
  the tab, and «الرئيسية».
- **FR-047**: The product documents MUST be updated with the code.

### Key Entities

- **Question**: code, link, email, name, text, علم, chosen way, state, and the wording for the public.
- **Answer**: one for each question; text, recording, lesson with its minute, visibility; first a draft, then sent.
- **Delivery**: one sending of one version of an answer, with its way, state and reason.
- **Daily count**: how many questions one address or network sent on one day, without saying which.
- **Service state**: when a service was last seen working.

## Design decisions for Ahmed

The prototype draws Ask, Track, QA, the questions of Admin, AdminDashboard and one tab of AdminSettings, almost all for
phones and in one state. Everything below is different from it or not in it. The pictures of all of them are taken in task
T066, and Ahmed accepts each one.

| # | Screen | Drawn | Proposed |
|---|---|---|---|
| D1 | Form, note at the top | «… اسمك وإيميلك مش بيظهروا لحد.» | the same, and one sentence more: «ممكن ننشر السؤال والرد من غير اسمك عشان غيرك يستفيد.» (Q3) |
| D2 | Form, after sending | nothing | no page of its own: the asker lands on the tracking page, with «سؤالك وصل ✓» on top, «باقي لك سؤال واحد النهارده», and «احفظ الرابط ده». A reload does not lose it |
| D3 | Form, mistakes and failures | the limit only | under each field, as in the sign-in form; a mistyped address: «تقصد gmail.com؟»; too many from one network: «وصل من الشبكة دي أسئلة كتير النهارده. جرّب بكرة أو من نت تاني.» |
| D4 | Form, closed | nothing | a card with the message of the admins, and «تصفّح سؤال وجواب» |
| D5 | Form, Telegram | a choice | left out while there is no bot or it is switched off; then the heading «استلم الرد على» goes too |
| D6 | Tracking, not connected | connected only | «اربط تليجرام», and under it «اضغط Start في البوت عشان يوصلك الرد» |
| D7 | Tracking, closed and unknown | nothing | «السؤال اتقفل من غير رد» with a sentence for each reason; «مفيش سؤال بالرابط ده. اتأكد إنك نسخته كله.» |
| D8 | Tracking, delivery failed | nothing | above the answer: «الرد هنا. ماقدرناش نوصّله على {way}.» |
| D9 | Q&A, own page | nothing | title, علم and date, text of the question, answer, «أسئلة قريبة», «اسأل الشيخ» |
| D10 | Q&A, sound | a small player in the list | it plays there; starting it stops a lesson, and the other way round. It has no speed and no memory |
| D11 | Home | button and a link | under them the three latest questions, as lines |
| D12 | Inbox | one screen with the first question open | tabs «جديد», «قيد الإجابة», «تمت الإجابة», «مغلق», «النشر», a list, and a page for each question; on a computer the same in one column |
| D13 | Question, extras | nothing | «{name} بدأ يرد من 5 دقايق»; «قفل من غير رد»; select many; «امسح السؤال نهائيًا»; way, state and reason of the delivery with «ابعته تاني» |
| D14 | Recording | three states | besides: waiting for the microphone, refused, interrupted, going up, being prepared, silent, too long, «اختار ملف صوت» |
| D15 | Sent answer | a sentence | «تعديل الرد», with «ابعته تاني للسائل»; for a published one: «السؤال ده منشور. التعديل هيشيله من «سؤال وجواب» لحد ما يتنشر تاني.» |
| D16 | Publishing queue | nothing | the original and the answer above, below them title, text, علم, the box «سمعت وقريت الرد كله، ومفيش حاجة تعرّف السائل», «نشر»; for published ones «حطّه في الأول», «شيله من الموقع» |
| D17 | Dashboard, cards | questions, ijazah, essays, lesson | «أسئلة جديدة», «ردود مستنية النشر», «ردود ما وصلتش», «دروس محتاجة مراجعة». The other two come with 007 and 008 |
| D18 | Dashboard, seven days | plays, accounts, questions, exams | plays and questions; the comparison with the week before appears when there are 14 days |
| D19 | Dashboard, services | «التخزين (R2)», «412 شخص بدأوا البوت» | «التخزين»; «شغال» without the number, which nobody counts. A service that is not set up says «مش متوصل», not red |
| D20 | Settings, tab | intake, number, message, channels | besides: «المقدمة اللي بتظهر فوق الفورم (بكلام الشيخ)», empty until he writes it |
| D21 | «الخصوصية» | not in the prototype | a paragraph «لو سألت الشيخ», and the services with Telegram ([contracts/ui-routes.md](contracts/ui-routes.md)) |
| D22 | The answer email, the words of the bot | nothing | the shell of the emails of 001; all sentences in [contracts/ui-routes.md](contracts/ui-routes.md) |

## Questions and answers

Ahmed accepted all of these as proposed on 2026-12-25. The coordinator wrote it down for him on pull request #10. The new
sentences (Q16) and the differences D1–D22 he still sees in the pictures, at the end of part A.

⛔ marks what had to be answered before the intake is opened. Opening it stays Ahmed's own step (Q2, T075).

| # | Question | Answer the plan assumes | What it changes |
|---|---|---|---|
| Q1 ⛔ | **OQ-13**: how long are email, name and chat kept? | 180 days after the answer or the closing, as the rules assume; as long as the question waits, and «الخصوصية» says it | shorter is one number. Closing by itself what nobody answered for a time is one more step of the hourly job. Then an answer cannot be sent again. Copies in the backups live up to 8 weeks longer |
| Q2 ⛔ | When does the intake open, and who answers how often? | it is closed after the release. Ahmed opens it when the sheikh is ready, first for some days | each email can send 2 a day; nobody can say how many come. The switch closes it at once |
| Q3 ⛔ | May the form promise that a question can be published without the name? | yes, with the sentence of D1. An asker who does not want it writes so, and the admin chooses «خاص للسائل» | without the sentence, people find their question on the site without having been told |
| Q4 | The bot: name and picture | «بوت الشيخ الشيمي», the letter mark as picture, a username that is free, made by Ahmed's project account (OQ-11) | without a bot the form offers email only |
| Q5 | At most 5 questions a day from one network (`BR-Q4`, `[PROPOSAL]`)? | 20. Phones in Egypt share one address among many people, and 5 would refuse the sixth of them | one number |
| Q6 | Do admins see the asker's email? | no. The question shows the name, if any, and the way. Whoever writes to us gives the number of the question | seeing it helps in rare cases, and every screen that shows it is one more place where it can leak |
| Q7 | Is the asker told when a question is closed? | only on the tracking page. `BR-T1` allows no other email | — |
| Q8 | How much of the answer is in the email? | the text up to 1,000 characters; a longer one, a recording and a lesson by the link | — |
| Q9 | A sent answer is corrected. Is the published one changed too? | it is taken from the site and waits in the queue, so that somebody reads the new text first | — |
| Q10 | The plan at Resend: 100 emails a day for nothing | it stays. 80 answers a day fit, the rest waits a day | $20 a month for 50,000 |
| Q11 | Reminders to admins about new questions | none by email (`BR-T1`). The number stands in the panel | a message by the bot to the admins is possible later |
| Q12 | The dashboard without «حسابات جديدة», «اختبارات», ijazah and essays | yes, they come with 007 and 008 | — |
| Q13 | Counting plays | a number for each lesson and day, nothing about people | without it the card stays away |
| Q14 | Who wrote the published title? | an admin. The sheikh's answer is never changed for it | — |
| Q15 | The introduction above the form | left out until the sheikh writes it | — |
| Q16 | The new sentences | as listed in [contracts/ui-routes.md](contracts/ui-routes.md) | — |
| Q17 | May recordings of the admins go up without a virus scan, like their MP3, PDF and films today? | yes. Only admins upload, the bytes decide, and what goes out is made anew by the site | with a scan the server needs a scanner first, and no recording works before |

**Said clearly**: the email is not verified (`BR-Q2`, `[DECIDED]`). Whoever types a wrong but existing address sends the
private answer to a stranger. And whoever types somebody else's address uses up that person's two questions of the day. The
site never writes to an address before there is an answer.

## Assumptions

- **A1**: 005 is merged before 006 is built. The plan stands on `1b87782`; its migration is `0005`, so the next is `0006`.
- **A2**: 009's part B is open: no server, no email account, no bot exists. Nothing here was tried against Telegram, Resend
  or an iPhone; what is said about them is from their pages (research R12).
- **A3**: one asker's question is one row; some thousand questions a year. The searches were tried with 5,000.
- **A4**: there is one worker. The rules hold for two, but the daily limit of emails can then be passed by one or two.
- **A5**: the day of the email service begins at midnight UTC: 2 or 3 o'clock at night in Cairo.
- **A6**: the sheikh or an admin answers in Safari on an iPhone, or in Chrome.
- **A7**: 007 keeps `telegram_chat_id` of students in `users`; the way of connecting is built so that it can be used for them.
- **A8**: the only other sender on the email account is this site.

## Success Criteria *(mandatory)*

- **SC-001**: A visitor who knows the question sends it in under two minutes on a phone.
- **SC-002**: Of 20 questions sent in the same moment from one address, exactly 2 are stored.
- **SC-003**: An admin answers with a recording of one minute in under three minutes on an iPhone, from the list to «اتبعت».
- **SC-004**: A recording of ten minutes is ready to send within 60 seconds after its last byte arrived.
- **SC-005**: An answer is in the asker's hands within two minutes after «إرسال الرد», when the services work and the day's
  limit is not reached.
- **SC-006**: In 200 deliveries with the worker killed at every step, no email arrives twice, no answer is missing, and no
  Telegram message comes more than twice.
- **SC-007**: With 100 answers in one day and a limit of 100, codes still go out at any time, and the last answer arrives
  the next day.
- **SC-008**: The marked email, name, chat and private wording are found in no public page, API answer, log, audit entry,
  queue or foreign message.
- **SC-009**: After 180 days, and after a deletion, none of the marks is left in the database.
- **SC-010**: A published answer that is taken back is gone from every page with the next load, and its recording answers
  404 within five minutes.
- **SC-011**: The new public pages keep the budget of 003: 85 or more in Lighthouse on phones; the search answers in under
  300 ms with 5,000 answers.
- **SC-012**: Running costs do not change: 0 dollars at Telegram, 0 at Resend up to 100 emails a day, and under 10 cents a
  month for 1,000 recordings.

## How each criterion is verified

| What | How |
|---|---|
| US1, FR-001–FR-007, SC-002 | unit tests of the rules (T010), integration tests with 20 at once (T011, T012), Playwright (T017); SC-001 by hand (T072) |
| US2, FR-008–FR-010 | integration tests and the sweeps (T018, T019), Playwright with an open page (T022), the link in no log (T061) |
| US3, FR-011–FR-017 | integration tests with two admins (T023, T024), permission sweep, Playwright (T030) |
| US4, FR-018–FR-022, SC-004 | recordings of three browsers made with ffmpeg inside the shipped image (T031, T032), Playwright with a fake microphone (T037), the headers in the rehearsal (T035); a real iPhone (T073), SC-003 there |
| US5, FR-023–FR-027, SC-006, SC-007 | a sender that refuses, hangs and is killed (T038, T039), a moved clock over midnight UTC (T040), Mailpit (T042); the real account (T074) |
| US6, FR-028–FR-030 | a Telegram in memory (T009, T043, T045), Playwright to the end (T048); the real bot (T073); SC-005 there |
| US7, FR-031–FR-036, SC-010, SC-011 | integration tests and the public sweep (T049, T050), Playwright (T056), Lighthouse and the time of the search (T064) |
| US8, FR-037–FR-040, SC-008, SC-009 | the search over everything (T061), deleting with a moved clock (T057) |
| US9, FR-041, FR-042, FR-044 | integration tests with a seeded database (T059), Playwright (T063), `faults.sh` (T062) |
| FR-043, FR-046 | T006, T029, T047, the tests of the hidden sections (T016, T028, T055, T063) |
| FR-045 | T068: the whole on a fresh clone without an account |
| FR-047, SC-012 | documents (T002, T003, T067), the bill after a month (T076) |
| D1–D22 | pictures beside the artboards (T066), Ahmed |

## Out of scope

- Verifying the email of an asker, a list of "my questions" on a device or in an account.
- Questions through the bot, a conversation about an answer, several answers to one question.
- Broadcasts and reminders (Phase 2, `BR-T2`), messages to admins.
- Written versions of recordings, and any answer or title written by a program (constitution VI).
- Noticing emails that come back.
- Votes, comments, or counting how often an answer was read.
