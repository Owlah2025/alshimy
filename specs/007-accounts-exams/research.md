# Research: Accounts and Exams

Decisions behind [plan.md](plan.md). The code was read at `ad61b42` (the plans of 005 and 006 on top of `ea0ae06`; none of
their code exists yet). **Tried** means run on 2026-12-25 as described. **Estimate** means a conclusion that nobody has
tried. No fact here depends on a service that 006 has not looked at.

## R1. An account begins with the code

**Today** (`identity/admission.go`): the form writes a row in `accounts` with the name and the password that were typed, and
the code only turns it from `PENDING_VERIFICATION` to `ACTIVE`. An address that has such a row already gets no email. So
whoever comes first decides the name and the password of an address that is not theirs. Its owner cannot sign up any more,
«نسيت كلمة المرور» sends nothing, and if the owner finds the page for a new code, the account opens with the stranger's
password. That is the open point of `BR-A4` and the inherited one in 002's review notes.

**Decision**: the form belongs to its code, not to the address. One table, `email_codes`, holds what was typed (name, hash
of the password) beside the digest of the code. Entering the code makes the account from this row, in one transaction with
the session.

- Several people can fill in the form for one address at the same time. Each form has its own id and its own code. Only the
  owner reads the codes, and the code of one form does not fit another: the id is part of the digest, as today.
- The first proved form makes the account. All other forms of the address lose name, password and address and become decoys
  (R2). Deleting them would tell a stranger with an open form that the owner has just signed up.
- **Whoever touches the codes of an address takes the lock on the address first**, then the account, then the rows. **Tried**
  with two forms of one address that were proved at the same moment, 30 times: without the lock PostgreSQL ended one of the
  two with a deadlock each time, because each waits for what the other has (the new account, the other row). With it one
  account was made each time and the other form was "wrong code".
- Nothing is stored about somebody who never proved an address, except this row, for less than 24 hours, and the lines that
  the limits count, for up to 25 (R3). Those hold keyed hashes and a time, nothing in words.
- **What happens to the rows of today**: the migration turns every `PENDING_VERIFICATION` account into a deleted one (R5).
  Its owner signs up again. On the server there are none or few: 009 is not open yet.

**Not chosen**: replacing name and password when the same address signs up again. The stranger could do the same a minute
later, while the owner is looking for the email.

## R2. Who has an account stays a secret

**Read in today's code**: a form for a known address gets a made-up challenge id. Five wrong codes on a real one answer
"used up", on a made-up one for ever "wrong". So anybody can find out in five tries who has an account.

**Decision**: a known address gets a real row too, one that can never be proved (`decoy`). It counts tries, ends, is asked
for again and reaches the limits like every other one, because it is the same code that does it. The only difference is that
no email is written.

- The same for a new password: every address gets a row; for an unknown, stopped or deleted one it is a decoy.
- A decoy holds no address. The limits find an address by a keyed hash (`IDENTITY_OTP_PEPPER`), so an address in words is only
  in a form that can still become an account.
- A row never disappears before its time (R3), whatever happens to the account meanwhile: when the owner signs up or deletes
  the account, an open row becomes a decoy.
- The email costs a write more. The answer therefore waits until 75 milliseconds have passed, as `recovery.go` does today,
  and the test compares the middle of 200 answers (SC-006).
- The page says to everybody what to do when there is an account already, because `BR-T1` allows no email that says it.
- Signing in keeps its one sentence for a wrong password, an unknown address and a stopped account (Q12).

**What stays visible**: whoever reads the mailbox knows. That is the owner.

## R3. How many codes, and what a guesser can reach

A code has 6 digits. What protects it is how often somebody may try.

| | Sign-up | New password |
|---|---|---|
| tries for one code | 5 (`BR-A1`) | 3 |
| codes for one address in 24 hours | 6 | 6 |
| of them asked for from one network | 4 | 4 |
| from one network to all addresses | 30, both together | |

- For a new password this is 18 tries a day at most for one address: 1 in 55,000. Somebody who does it every day of a year
  from several networks reaches 0.7 in 100, and the owner gets six emails on each of these days. Before, it was a link that
  nobody can guess. The code is decided (`BR-A4`), so the number of tries is what we can choose.
- It counts for admins above all: they have no second factor (decided). When the codes of an admin's address are used up,
  the dashboard and the server's check say it (T058, T066).
- **The price**: a stranger with two networks can use up my codes for a day. I can still sign in with
  my password. Without the limit the same stranger could fill my mailbox and use up the site's emails.
- The limit for one network is why the first four are not enough for that.
- **Counting: one line for each code that was asked for**, in a table of its own (`email_code_requests`): purpose, address and
  network as keyed hashes, time. The network is the one that asked for this code. Decoys are written too. Counted are the
  lines of the last 24 hours, under three locks (`pg_advisory_xact_lock`), always in this order: the address, the network, the
  day. So requests at once are counted one after the other. The third one is there because 50 forms from 50 addresses and 50
  networks would otherwise all count 90 emails and all write. It makes every request for a code wait for the one before, for
  a few milliseconds: nothing but the database is asked under it, and the wait to 75 milliseconds comes after the end of the
  transaction, as today. A line stays 24 hours from its own time.
  A count in the row of the form would forget all its codes together with the row, and the next minute would begin at 0.
- **A network** is an IPv4 address as it is, and the first 64 bits of an IPv6 address, as in 006 and as the
  limiter's `DimensionSourceAddr` has it. The rest of an IPv6 address changes by itself.
- **A form can ask again for 22 hours and is deleted after 23**, hourly. So no code that is good for ten minutes is deleted
  with its form, and no form is there after 24 hours. Asking again later, or for a form that is gone, says "start again".
  This tells nothing: the age of a form is the same for a decoy.
- 30 for a network is a guess. Phones of one mobile company share addresses (006, Q5), and on the day an exam is announced
  this can refuse people who did nothing. T076 counts the refusals; it is one constant.
- What is left: somebody with some networks who passes the human check can use up the day's emails. That stops sign-up for
  the rest of the day and nothing else; signing in needs no email.
- The limiter in Redis and the human check stay in front, unchanged.

**The day's emails**: 006 counts accepted codes and answers from midnight UTC and stops answers at 80. When 100 are
reached, today's loop would try a code for 42 minutes and give up, and the student would wait for nothing. So the forms
count first: at the limit, or while Resend's own limit has paused the sending, they refuse everybody with the time at which
it goes on (FR-005).

They count differently from 006: accepted answers, and the lines of `email_code_requests` since midnight UTC, **decoys
included**. With 006's sum somebody could send a form at 99 and look at the next page: it is refused only
when an email went out, so the address was new. The rows also count at once, and an email only when it is accepted, so a rush
of forms does not run past the limit. The price is that a form for a known address uses up one of the 100 without an email.
006's own sum, on the dashboard and before an answer, stays as it is.

## R4. A new password with a code

1. `POST /password-reset-requests`: a row of `email_codes` with the purpose `reset`.
2. `POST /password-reset-codes`: the right code uses the row up and answers with the one-time token that exists today
   (`identity_action_secrets`, purpose `PASSWORD_RESET`), now good for 15 minutes. It is in the answer's body and in the
   page's memory, in no address and no email.
3. `POST /password-resets`: **unchanged**, with everything that hangs on it: all sessions end, nobody is signed in, and at
   its end `activatePendingAdmin`, which must keep this one caller (002).

The three steps are those of the Reset artboard: the page can say that a code is wrong before anybody thinks of a new
password.

**The admin rights** (`BR-A6`): their condition was "with the emailed link in hand, after the address was listed". A code in
the mailbox proves the same. A code that was asked for before the listing also works: what counts is that the new password is
chosen after it, by somebody who reads the mailbox. The tests of 002 that hold this door stay, with a code in the place of
the link. The words of the rule wait for Ahmed (Q1).

**Removed**: the page `/auth/reset/confirm`, the link in the email, the three pages under `/auth/verify-email`, the routes
`/email-verification-requests` and `/email-verifications`, the purposes `EMAIL_VERIFICATION` and `EMAIL_VERIFICATION_OTP` in
the program. `/email-verification-code-resends` stays and serves both kinds of code.

## R5. Deleting an account in a database that remembers everything

`audit_events`, `identity_security_events`, `outbox_events` and `outbox_protected_payloads` can only grow, and the first two
refer to accounts. So a row of `accounts` cannot be deleted.

**Decision**: the row stays, empty, with the state `DELETED`.

| What | Then |
|---|---|
| `accounts` | email becomes `deleted-{id}@account.invalid`, name «حساب محذوف», chat, verification and lock empty, state `DELETED` |
| password, sessions, listening, attempts with answers and notices | deleted |
| open codes | become decoys, without the address (R2) |
| `audit_events`, `identity_security_events` | hold ids and words of a list, no name and no address of a student (T062 looks through all of them). **One exception, which stays**: whoever was ever on the list of admins. `ADMIN_ADDED`, `ADMIN_ACTIVATED`, `ADMIN_REMOVED` and `BOOTSTRAP_ADMIN_CREATED` have the address in words, and this table only grows. These are the few people whom Ahmed listed. Who gave the rights to whom must stay readable, so it is said in «الخصوصية» and not hidden (D27) |
| `outbox_protected_payloads` | the address of each code, encrypted. The migration changes its guard: a row older than 7 days may be **deleted**, never changed. The worker does it hourly. A code is dead after ten minutes and the sending gives up after 42 |
| backups | up to 8 weeks, as 006 says |

- **Tried** on PostgreSQL 16 with `0001`–`0004`: `PENDING_VERIFICATION` is **renamed** to `DELETED`, as 006 does with a kind.
  The rows of that state are emptied in the same transaction. The existing check then says by itself that a deleted account
  is not verified. The address can be used for a new account at once. The default of the column has to go, because it would
  follow the name.
- Every place that asks for `ACTIVE` refuses a deleted account without a change; reinstating asks for `SUSPENDED`.
- **Tried**: the new guard of the encrypted addresses deletes a row of 8 days, and refuses a young one and every change.
- 006 decided not to make this ledger deletable for its answers, because they would have to go on a day that the ledger does
  not know. Here one rule fits all rows: seven days.
- An admin is not deleted this way: first off the list of admins, then an ordinary account.

## R6. Who asks the server who I am

Only the panel and the page for a new password ask for the session today, because the question spends a budget the whole
site shares (`usesSession` in `restricted-navigation.ts`). Listening and the attempts left on a card need to know it on
public pages too.

**Decision**: signing in as a student writes a mark into the browser's own storage (`alshimy.account.v1`: a random number, a
new one each time). Only a browser with the mark asks on public pages. Signing out, a 401 and deleting the account take it
away. It says nothing about who; a made-up one only leads to one question more, answered with 401.

- A visitor without an account sends exactly what is sent today: nothing (FR-013). The test counts requests.
- **The budget itself grows** (R18). Today it is meant for some admins; an exam would use it up.
- A refusal or a fault leaves the question open, as today, and only a 401 means "signed out". On `/me`, on the page of an
  attempt and, with the mark, on the page of an exam it is asked again after 1, 2, 4, 8, 8 … seconds, because nothing can be
  sent without the form token that this answer brings. Other pages ask again with the next page, as today.
- The pages the server sends stay the same for everybody, so nothing of a student can land in a stored page.

## R7. Listening on several devices

**Two boxes on the device.** `alshimy.listening.v1` stays what the device knows without an account. While a student is
signed in, `alshimy.listening.account.v1` is used instead: filled from the server, changed at once by the player, sent on.
Signing out, a 401 and deleting remove it, and the old box is there again. The store has one place that chooses the box and
gives it out in the shape of 005, so the player and the pages do not change.

**One table on the server**, one row for each student and lesson, with three values that do not touch each other:

| Value | Changes with |
|---|---|
| place in the sound and its time | the player, every 15 seconds, at a pause and when the page goes away |
| place in our film and its time | the same, while the film plays |
| heard, and its time | «علّم كمسموع», its taking back, and the end of a lesson |

For each the newest wins. So an old tab that never knew of the mark cannot take it away: it sends no change of the mark
(FR-014).

**Why two places**: since 005 the device keeps one for the sound and one for the film, because a sound file by hand can begin
elsewhere (005, research R12). With one on the server, 12:30 in the film would be offered in that file, and a device that
fetches would lose one of its two. Which of them was used last is not stored: it is the one with the newer time, and the
sound when both are the same.

- **At signing in** the old box has one time for a whole lesson, that of its last change. It goes with the place that was
  used last. The other place is sent without a time, and the account takes it only when it has none there. In a lesson that
  is heard the time can be that of the mark: then the mark goes with it, and both places without one. A place under 10
  seconds is not sent at all, because «علّم كمسموع» on a lesson that was never played writes 0. Otherwise that 0 would be
  the newest and take away 30:00 of the phone.
- **Taking a mark back** empties both places, as on the device, but none that is newer.
- **What is not sent yet** stands in the box of the account beside the lesson: sound, film and mark, each with its own
  moment. A reload does not lose it, and fetching does not overwrite it.
- **The series** of a lesson comes with the answer, as it is now. The device counts «9 من 24» and shows «أكمل» by it, and a
  device that never heard the lesson does not know it.
- **The small player** remembers its lesson under a key of its own, `alshimy.player.v1`. Signing out and deleting the account
  on this device close it before the box changes, so nothing of it is written into the old box. After a 401 the sound goes
  on, only its lesson is forgotten; from there on it is kept as for every visitor.
- **Other tabs** hear of it by the storage event and close their player without writing. The event can come after a save, so
  each tab also compares, before it writes a place or the lesson of the small player, the mark of the account with the one it
    began with. A tab that began with a mark and finds none or another one writes nothing and closes. So a forgotten tab writes
  neither into the old box nor into that of the next student. A tab that began without an account goes on.

**No clock of a device is used.** The page sends how many seconds ago a change was, not when; the server subtracts it from its
own time. A wrong clock is wrong by the same amount for both moments. Negative values count as "now".

The way of a call takes time, and the server takes the change for later by that much. Two changes of one device a few
milliseconds apart, in two calls, could so change their order, and the newer place was refused as the older one. When a call
is over, what changed here since it was put together therefore gets the moment of its end. The form token is fetched before
the seconds are counted.

- Sending: at most 200 lessons in one call, one call at a time, 12 calls a minute for an account. The policy for this exists
  since Gradex (`ProtectedLearningProgressPolicy`) and is unused.
- Fetching: with the first page of a visit; then at the next page and when the page comes back to the front, if the last answer
  is older than 30 seconds. US4 scenario 1 speaks of the next page, also on a laptop where the site stays open.
- Signing in: the old box is sent once (Q4), then everything is fetched.
- The box of the account keeps 2,000 lessons, the other one 500 as today.

**Not chosen**: one box for both. Signing out on the computer of a school would leave what I listen to.

## R8. An exam is a document, a version is a copy

**Decision**: the questions of a version are one `jsonb` value in one row, and so is the draft. ARCHITECTURE sketched tables
for questions and options.

- Nothing asks the database about a single question: an exam is always read, shown, graded and copied as a whole.
- A version that must never change is one row that is not written, instead of a hundred.
- What the lists need (number of questions, of essays, points) stands beside it in columns.
- Its shape is checked in one place, `exams/content.go`, for the draft question by question and for publishing as a whole.
- An answer names its question by a random id that stays the same from version to version.

**A change of a published exam** goes into the draft and nowhere else. Publishing compares draft and version:

| Compared | |
|---|---|
| structure | number, order and ids of the questions, kind, ids of the options, right answer, points, longest answer |
| wording | texts of questions, options and explanations, notes |

Structure changed: a new version. Only wording changed: the admin chooses, because no program can tell a correction from
another meaning. «تصليح كتابة» writes the texts into the version, and old attempts show the corrected ones; their points were
stored when they were submitted and do not move. As long as a version has no attempt, publishing replaces it.

Settings (time, attempts, pass mark, shuffling, right answers) are not part of the version. They hold from the next start on;
the attempt keeps its time and its pass mark. When the right answers appear is read when a result is shown.

## R9. Starting and ending

**Starting**, in one transaction: lock the account's row, read the exam `FOR SHARE` (publishing takes it `FOR UPDATE`), then

1. a running attempt whose time is over is submitted first;
2. a running attempt: this one is the answer (FR-025);
3. waiting for grading, passed, no attempts left, closed, name incomplete: refused, each with its word;
4. the session ends before the exam would: sign in again first;
5. order of questions and options, end = now + duration, and the row.

Locks are always taken in this order: account, exam, attempt. A deadlock like the one of R1 cannot come up between a start, a
publishing, an ending and a deleted account.

A partial unique index allows one attempt that is not graded for each student and exam. **Tried** with 20 inserts at once:
one row. The number of an attempt is not stored: it is its place in the order of starts, so a deleted attempt leaves no hole.

**Ending** is one function under the lock of the attempt's row, with three callers: the student, the worker, and every
reading of an attempt whose time is over. It does nothing when the attempt is submitted already.

- The worker looks every 5 seconds for ends that are more than 30 seconds ago, 50 at a time, `FOR UPDATE SKIP LOCKED`.
- Reading does it too, so a result is right when the worker is away.
- An answer that comes in the last moment waits for the lock or finds the attempt submitted. It is never half in.
- The moment of submitting is the end, when the server did it.
- **No queue**: a task that runs once at the end could be lost with Redis. A look at the table cannot.

**The page's clock**: each answer of the server has `remaining_ms`. The page counts down with `performance.now()`, which
nobody can set. That clock stands still on some phones while the screen is off, so the page asks again when it comes back
to the front, and when `Date.now()` and `performance.now()` moved apart by more than two seconds.

## R10. Storing answers

- The page collects changes and sends them two seconds after the last one, at each change of question, and before
  submitting. **One request at a time**; whatever was not confirmed is in the next one again.
- Each request has a number that rises. The server keeps the last one in the attempt and answers an older one without
  writing. So a request that was thought lost and arrives late cannot bring back an old text.
- Without a change a request with an empty list goes every 20 seconds. It brings the time, and tells whether this page still
  holds the attempt.
- What is not confirmed is also in `sessionStorage`, under the attempt's id, so that a reload without a connection does not
  lose it. It is laid over the stored answers only when no other page held the attempt in between (contracts/attempts.md).
  It is removed after submitting. `localStorage` would leave an essay on a shared computer.
- **One page holds the attempt**: opening the page makes a random holder. A request with an older holder is refused, and
  that page says so and stops taking answers. «كمّل هنا» takes it back and shows what the server has. Two people in one
  account can so not work at the same time without noticing.
- No warning when the page is left: nothing is lost by it but time.

## R11. What a browser gets to see, and when

| Way | What is done |
|---|---|
| answers of the API to a student | three shapes of their own, for running, waiting and graded, in one file. They are built field by field; the type of the stored question is never written into an answer. A test names every field of the three shapes, letter for letter, and one runs a marked exam through all states (T041) |
| pages the server sends | the exam's page has the rules only. Questions are asked for by the browser after the start |
| public answers | the view `public_exams` has numbers, no text. The guard of `publicsite` refuses the tables |
| ids and order | ids of questions and options are random; the order for the student is made on the server. With shuffling off, the admin's order is what students see, and the editor says so |
| logs, errors, audit | ids and words of a list |
| after a reload or "back" | `Cache-Control: no-store`, and a page that comes back from the browser's memory asks again |
| the preview | in the panel only; it uses the admin's own answer of the API |

For a running attempt the student sees the kind of each question and its points, as drawn.

## R12. Points, percentage, right answers

- Passed: `100 × points ≥ pass mark × total`, whole numbers on both sides. Nothing is rounded.
- Shown: the percentage cut down. 8.99 of 15 does not exist, but 59.9% does, with 100 points and more; rounded up it would
  read as 60% that failed (D15).
- Points needed, in the editor: the smallest whole number that passes.
- **Order**: questions with options come first, in a random order when shuffling is on; essays follow in the admin's order.
  «صح» stays before «خطأ».
- **Right answers** for a graded attempt: when the exam says "after every attempt", or the student has passed this exam, or no
  attempt is left. For a waiting one never, also with "after every attempt": the verdict is not known yet. **And for none
  while an attempt of this exam runs**: the last attempt is the one after which "none is left", and it has the same
  questions. Without this rule the student could open the first attempt in a second window and copy.
- The answer to "is an attempt left" is read when the page is opened. An admin who raises the number later closes the right
  answers again, although the student has seen them; the settings warn.

## R13. Grading by two people

- Points and comments are stored as they are entered, with the version of the attempt in `If-Match`, as everywhere in the
  panel. The second admin gets 409 and sees the newer state.
- **Releasing** sends the version and the total that the page shows. The server computes its own; when they differ, 409. So
  what was announced is what is released (FR-039).
- **Taking back** puts the attempt into waiting again, with its points. The unique index of R9 refuses it while another
  attempt runs or waits, and the answer names that. An attempt without essays has nothing to grade, so it cannot be taken
  back.
- While it is taken back, the exam counts as not passed, unless another attempt passed.
- Each release has a number. A notice names it, so a second release is a second message.
- A student can become an admin later. An attempt of one's own cannot be scored, released, taken back or deleted.

## R14. Telegram for students

**Connecting**: `POST /me/telegram` makes a random token of 32 characters, stores its SHA-256 with an end in ten minutes in
the student's row, and answers with `https://t.me/{bot}?start=me_{token}`. 006's tokens have exactly 32 characters, this
one 35 with its beginning, so the webhook knows which one it has before it looks anywhere.

- A new link ends the old one; Start uses it up; the chat stands in the student's row. One chat can serve two accounts of a
  family.
- Somebody who tricks me into pressing Start with **their** link gets their results sent to me. That tells me about them, not
  them about me.

**Sending**: a row in `exam_notices` for each release, written in the transaction of the release, only when a chat is there.
The loop of 006 is the model, but smaller: one part, no email afterwards.

| Telegram answers | Then |
|---|---|
| it took it | sent |
| no connection was opened, 429 | again after a minute, 10 minutes, an hour; then failed |
| nothing, or 5xx, after the request was sent | **unclear, and not sent again**: the result is in «حسابي», and a message that comes twice is worse than one that is missing |
| 403, or 400 about the chat | the connection ends, `/me` says so |

## R15. A CSV file that a spreadsheet opens

- UTF-8 with its mark at the beginning, or Excel shows Arabic letters as signs. Lines end with CR LF, cells are quoted.
- A cell that begins with `=`, `+`, `-`, `@`, a tab or a line break gets an apostrophe in front, or a spreadsheet would run
  it. An email address may begin with `=`, `+` or `-`, so this can really happen.
- Columns: name, email, attempt, started, submitted, points, total, percent, result, state, graded by. No answers.
- Streamed by the server under the admin boundary, `no-store`, with the file name `exam-results.csv`: a name of a series in a
  header needs care that nobody needs.

## R16. Asking for the password again

Deactivating an account exists since Gradex (`identity/suspension.go`) and asks for a recent sign-in, but no route uses it.
An admin's session lives up to 12 hours.

**Decision**: one new route, `POST /session-confirmations` with the password. It sets `reauthenticated_at`, which the session
has already. Stopping and opening an account, deleting a student, and deleting one's own account need it to be at most ten
minutes old; the window asks for the password in place. Wrong passwords are limited like signing in.

## R17. Size and load (estimate)

- 200 students in one exam: about 40 requests a second to store answers, each one short transaction with a few rows. T065
  measures it.
- An attempt with two essays of 1,500 letters is about 10 KB. 1,000 attempts are 10 MB.
- Listening: a student who listens sends 4 requests a minute.
- Emails: one for each new account, one for each new password.
- Nothing new on the server: no container, no service, no dependency.

## R18. The numbers of the limiter on the day of an exam

**Read in today's code**: `GET /session` has 120 a minute for the whole site, 60 for a network and 30 for a session, and
`GET /admin/ping` counts on the same numbers. Without Redis it is 12, 8 and 4. A page that is loaded gets its form token from
this answer. So the students of one exam would refuse each other while their time runs, and close the panel for the admins.
Found by the reviewer.

**Tried** with the limiter as it is and a real Redis: 200 sessions, five loads each, in one minute.

| | whole site | all behind one address | without Redis, one address |
|---|---|---|---|
| today | 120 of 1,000 pass | 60 of 1,000 | 8 of 1,000 |
| the numbers below | 1,000 | 1,000 | 1,000 |

**Decision**

| Question | Number a minute |
|---|---|
| `GET /session`, `GET /sessions` | 12,000 for the site, 3,000 for a network, 30 for a session, as `session-resolution-v2` and `session-list-v2`. A network is here, as today, the first 24 bits of an IPv4 address and the first 56 of an IPv6 address (`DimensionNetwork`), so it can be many phones. Without Redis the process counts with the same numbers (`LocalLimit` = `Limit`) |
| `GET /admin/ping` | a name of its own, `admin-ping-v1`, with today's numbers. Only the panel asks it |
| listening | 12 for an account |
| storing answers | 120 for an attempt: somebody who ticks one answer each second sends 60 |
| opening the paper (`…/holder`), submitting | 20 each for an attempt |
| everything else under `/me`, also the start | 120 for an account |
| signing out, renewing, a new password while signed in, ending all devices | today's: one press of one person, and it can be pressed again |
| signing in, sign-up, codes | today's: they come before an exam and no clock runs. 30 a minute from one address is the number of 009 against guessing |

- **Nothing under `/me` has a number for the whole site or for a network**, above all not storing and opening the paper: 200
  students send about 2,400 requests a minute. What one account can do is bounded by the account.
- When neither Redis nor the process can count, the routes of an attempt let through: a student must not lose an exam because
  a counter is away.
- 12,000 a minute is 200 indexed reads a second. 200 students who load five pages each are 1,000. One network with made-up
  sessions passes 3,000 times (tried), so it takes a quarter, and the others still pass.
- **Without Redis** these questions go on, while signing in refuses (`FailClosed`). Each group of routes has a limiter of
  its own (`cmd/api/main.go`), which then remembers up to 4,096 names, for all its policies together. Asking who is signed
  in and the list of devices need at most four for a student, 800 for 200. Two networks of made-up sessions fill it, and
  then new sessions get 503 until the minute is over. That takes an attacker in the minutes in which Redis is away, and
  today 12 questions a minute are enough for it. A larger bound for these two policies alone would not mend it: each policy
  compares its own bound with the whole list, so the panel's question, in the same list, would be refused first.
- **So the routes under `/me` get a limiter of their own**, as every group has. A flood of made-up sessions does not touch the
  list in which the attempts are counted. They need five names for a student.
- 009 said "none becomes looser" about its numbers. This one does, for a use that did not exist then. The table test of the
  limits (`policy_table_test.go`) gets the new numbers in the same commit, with this reason.

**Not chosen**: no number at all for `GET /session`. It answers without an account, so it stays bounded.
