# Notes for the reviewer: 007 Accounts and Exams

Part A of [tasks.md](tasks.md) is built in four parts, each with a review of its own:

1. Foundation, sign-up and a new password, «حسابي» (T001–T022)
2. Listening on several devices; building, finding and taking an exam (T023–T047)
3. Grading, the result on Telegram (T048–T055)
4. Students, leaving, the finish (T056–T069)

Built on the branch of 006 before that one is finished, as Ahmed asked on 2026-12-25; it is merged in again before each review.
Ahmed answered Q1 to Q16 on the same day: all as proposed.

## Before any code

- **T001, 005 and 006 as they are built, against `ad61b42`.** The next migration is `0007`. A1 does not hold: 005 and 006 are not
  merged into `main` yet, and of 006 only questions, tracking, the inbox, answers and part of the recording are there. What of A6 is
  missing, and who fills the gap:
  - The **webhook, the bot and the loop of deliveries** (006, T038–T048) do not exist. `internal/telegram` has the client and the
    fake, so T054 waits for them or brings only what is not theirs.
  - The **count of the day's emails** is not written, but `EMAIL_DAILY_LIMIT` is read (`config/questions.go`), and
    `answer_deliveries` and `service_checks` are tables of `0006`. FR-005 counts in them directly and needs nothing more.
  - The **dashboard** has only `GET /admin/attention`. T058 adds to what is there when it is built.
  - `internal/email` still sends one kind of content; 006 adds a second one there (its T041), so this feature changes only the two
    texts of its own.
- The statuses of the kept codes are as [contracts/http-api.md](contracts/http-api.md) has them, except that an unknown challenge
  that asks for its code again gets 202 today; that is the change the contract names.
- `MaskEmail` still trimmed with `strings.TrimSpace` and not like `NormalizeEmail`, an open note of 002's review. Repaired with
  T015; the test failed with the broken characters before.
- **T002, T003.** One `[DECIDED]` rule changed one word, `BR-A6`, with Ahmed's yes. No other did.

## Sign-up and a new password (T010-T017)

- **`scripts/expose-guard.sh` changed, please confirm it.** Its list of files that may read a secret names the files that the work
  moved to: `admission.go` is `signup.go`, `admission_otp.go` is `email_codes.go`. The pinned read of the code is another line of
  another file. No count moved: one read of the code, three of the pepper, two of a password.
- `POST /email-verification-requests` and `POST /email-verifications` are gone with their form of the human check and
  `VERIFICATION_TOKEN_TTL`. 001's list and both tables of 009 say so. Two tables of a test were right about more than before: 009's
  now asks `/session-confirmations` with a body that fits, which it did not.
- `PASSWORD_RESET_TOKEN_TTL` is 15 minutes instead of 30: it now runs from the right code to the new password.
- `TestConcurrentPasswordResetRequests...` and `TestConcurrentVerificationResends...` sent 16 requests at once for one address from
  one network. FR-005 lets four through, so they hold that number now, on the real clock.
- `TestAdmissionResponsesExcludeRequestCanaries` never tested an accepted form: its password held the word of the address, so each
  answer was a refusal. It now says 202 first.
- `cmd/e2e-seed` could read a code out of the outbox, for nobody. That is gone; browser tests read the email, as a person does. New
  is `-age-code <form> -by <time>`, which makes a code older and changes no count.
- **The pages.** The code is typed in the page of the form, so the four pages of the old links are gone and `/auth/reset` takes the
  place of `/auth/verify-email` among the addresses that `returnTo` refuses.
- The field of the address stays `type="text"`, as it was: with `type="email"` a browser turns «masjİd» into `xn--…` before the
  form sees it. The converted test of 001 found that I had lost it. 006's form of «اسأل الشيخ» has `type="email"`: a point for 006.
- An admin who is signed in and opens `/auth/login` by its address still sees the form: only a student's browser has the mark, and
  a page without the mark asks nothing (research R6). Signing in again works as before.
- `accounts.spec.ts` does not send the right code after five wrong ones: one form may send six codes a minute. The integration
  tests hold it (`signup_integration_test.go`).
- What the old specs of the browser held is kept, with the new way to it: the refused addresses, the direction marks, the accepted
  request that takes the form's place, the same words for every address, a failed second request, and in `admin-settings.spec.ts`
  the password that somebody else chose for a listed admin.

### Words that no artboard has, for Ahmed (Q16)

| Where | Words |
|---|---|
| Name, empty and after three words | «اسمك واسم الأب واسم الجد، بحروف عربية.» «تمام.» |
| Name, refused | «اكتب الاسم بحروف عربية بس.» «اكتب الاسم من غير تشكيل.» «اكتب الاسم كامل من غير اختصار.» «الاسم طويل. الحد 60 حرف.» |
| Password | «لسه قصيرة: 8 حروف على الأقل.» «كلمة السر طويلة. الحد 128 حرف.» «الكلمة دي سهلة ومشهورة. اختار غيرها.» «الكلمتين مش زي بعض.» |
| Code | «الكود 6 أرقام.» «الكود ده وقف. اطلب كود جديد.» «الكود خلص وقته. ابدأ من الأول.» «طلبنا كود جديد. الكود القديم وقف.» «الكود موصلش؟ بص في الرسايل غير المرغوبة.» |
| Limits | «طلبت أكواد كتير النهارده. جرّب بكرة.» «وصلنا لحد الإيميلات النهارده. جرّب بعد الساعة …» |
| After sign-up | «كمّل من مكان ما كنت» when the page before is not an exam; «كمّل للاختبار» when it is; «روح لحسابي» without one |
| New password | «بعد الحفظ هتخرج من أي جهاز تاني كنت داخل منه.» «لسه معملتش حساب؟ اعمل حساب جديد.» |
| Everywhere | «كلمة المرور» is «كلمة السر» now, also in the panel (Q14) |

## «حسابي» (T018-T022)

- **`GET /me/exams` and its section wait for the exams (phase 7).** Before them the route could only answer an empty list, and
  FR-010 wants no empty place for what is not built. The same holds for «امسح حسابي» (phase 12) and Telegram (phase 10).
- `GET /me/series` is in a new package, `internal/listening`, which gets the two routes of phase 5.
- The gate of the page is the read itself: `studentRead` asks `/me`, and the API checks the session and the role there. No route
  "am I a student" was added, and the page asks for the rest only after the first answer.
- The question who is signed in left `session-rehydrator.tsx` for `session-question.ts`, so its pauses can be tested without a
  browser. The panel and «غيّر كلمة السر» ask once, as before; `/me` asks until there is an answer (research R6).
- A page for signing in now takes the mark away when the API says 401 to a browser that has it. Without this the menu led a
  student whose session had ended to `/me` and back at every press.
- `sessions` of the panel and «حسابي» draw the same list (`components/account/session-list.tsx`). It has only times, as in
  009 (D9): no kind of device and no place are kept.
- «حسابي» is in the menu and in the header of a desktop again, so the pictures that Ahmed accepted with either of them no longer
  match. I changed none of them and set none back to waiting: **the job "Screenshots (baselines …)" stays red until he says yes to
  the new ones** (T067).

| Where | Words that no artboard has (Q16) |
|---|---|
| Name | «عدّل الاسم» «احفظ الاسم» «بيتحفظ…» «الاسم اتحفظ.» |
| Nothing heard | «شوف السلاسل» under the sentence of ui-routes.md |

## Every page is lighter (Lighthouse)

`/admin/series` got 84 of 85 on this branch and on 006's `81344d1`, and other pages stood at 85 to 87. The limit stays. Every page
downloaded all the words of the site, because they were one object. `lib/strings.ts` now only names the areas, and each area has a
file in `lib/strings/`. Nothing else changed: 1,332 texts before and after, compared one by one, and no page imports differently.

| First load | Before | After |
|---|---|---|
| `/` | 173 kB | 158 kB |
| `/series/[slug]/[number]` | 183 kB | 168 kB |
| `/admin/series` | 175 kB | 164 kB |
| `/me` | 163 kB | 157 kB |

006 has the same files since its commit `2fe505f`. Where both branches had one, this branch's words were kept: 006 changed none of them
since the merge before.

Next.js also puts `app/not-found.tsx` into every page of the site, and with it came the player, the menus and the header of the
public site. 006 found the same and its version is used here: only the page itself has the site around it.

**Second round**, asked for by the coordinator, because `/admin/series` stood at the limit. What a page needs only
after a press is now fetched in the quiet after its first load, or at the press when that comes first (`components/common/on-demand.tsx`):
the menu of the phone, the menu of the panel, and the window of «مشاركة» with its menus. `/admin/series` fetches the lists behind its
other tabs only when one of them is open, and the line of an upload no longer brings the whole uploader along. The limit is unchanged.

Joining the small script files into larger ones (`splitChunks.minSize`) was measured too, twice each, one after the other on the same
machine, and left out: the pages load 15 files instead of 21, and the score is no better.

| Lighthouse, performance | `/` | series | lesson | `/admin/series` | `/`, live |
|---|---|---|---|---|---|
| as committed | 88, 88 | 87, 88 | 83, 85 | 88, 86 | 86, 86 |
| with larger files | 86, 86 | 86, 85 | 84, 85 | 85, 87 | 83, 83 |

This machine gives a few points less than CI's, where `418a883` had 85 to 88. CI's numbers decide.

## Listening on several devices, the server (T024, T025)

- A place that was cleared is 0 of 0 with its time, not empty: an older change that arrives late must still lose against it.
- Taking a mark back is three changes of one moment (the mark and both places), and each wins or loses by itself, so the order of
  arriving does not matter.
- The film is also the last one used when the sound has no place at all; data-model.md says so now.
- A write holds the account's row (`FOR SHARE`) and asks for an active student. **Deleting an account (phase 12) has to change that
  row first and delete the rest after it**; then a late tab brings nothing back.

## Listening on several devices, the browser (T023, T026, T027)

- **When places are fetched**: at the first page of a visit, then at the next page or when the page comes back to the front, if the
  last answer is older than 30 seconds. R7 said only the last; US4 scenario 1 speaks of the next page.
- **A paused lesson moves**: the small player still holds a lesson that went on on another device. It moves to the newer place and
  offers it, «هنكمّل من …». One that plays is left alone.
- **Found by T027**: an element tells its place once more after its pause, a part of a second further. That was written down when the
  page went away, with that moment, so a phone that was paused at 10:00 and closed an hour later hid the 20:00 of the laptop. A place
  is written down now only when it moved by a second (`hasMoved` in `lib/player/machine.ts`).
- **Found by T027 too**: the way of a call takes time, and the server takes a change for later by that much. A place that moved a few
  milliseconds after the last one was put into a call could reach the server as the older of the two and was refused: it was lost
  for the other devices. When a call is over, what changed since it was put together now gets the moment of its end (research R7).
- **Two ways out**: the tab that signs out sends what waits first, for two seconds at most, and then empties the box. Every other tab
  finds the mark gone or changed, closes its player, writes nothing, and a page of «حسابي» there loads again.
- **A new password is no new sign-in**: the mark stays, so the box and the player of this device stay too.
- **The page of a lesson** opens on the film or the sound that this device knows of. It does not switch by itself when the places of
  the account come in a moment later; the place is offered on both.
- **On a shared computer** what a visitor heard there goes into the account of whoever signs in (Q4), and stays on the computer.
- The visitor without an account: `listening.spec.ts` compares every request with those of before.

## Building an exam, the server (T028-T031)

- `exams/content.go` has the whole shape of a question, `exams/versions.go` the rule of FR-019, `exams/builder.go` the rest. Nothing
  outside this package reads a table of exams, except the purge of the trash (`content/trash.go`).
- **What counts as structure**: the ids and the order of questions and options, the kind, the right answer, points and the longest
  answer. Texts, explanation and notes are wording. The page makes the ids, so a changed text stays the same question.
- **Publishing and a start**: publishing locks the exam, a start will read it `FOR SHARE`. A version that somebody began in that very
  moment is therefore never replaced (`TestPublishingInTheMomentOfAStart`).
- **Publishing twice** after a lost answer does nothing the second time and is no second line in the audit log.
- **A series in the trash** keeps its exam as it is: every change is refused until it is restored. After 30 days an exam without an
  attempt goes with it. One with attempts stays without its series, until its last attempt is gone (account deleted).
- **Errors and the audit log** hold no word of a question: PostgreSQL describes a refused row with its values, so its error is
  replaced by the name of the rule (`TestNoWordOfAnExamLeavesIt`).
- `any_revealed` is about students who may enter again: whoever passed, and whoever waits for a grade, does not count.

## Building an exam, the browser (T032, T033)

- **Moving a question** is with «لفوق» and «لتحت» only, as FR-018 asks. The focus goes along.
- **The preview** is the student's own component over the page, filled from the draft that is saved; an unsaved question is asked
  about first. Its questions are built field by field, without right answers and notes, and it has no way to a server.
- `EMAIL_OTP_TTL` refuses every value but ten minutes: the emails and the pages say the number (first review, not blocking).
- The board of the panel shows no sentence for what happens to exams until T058; `dashboard/kinds_test.go` names each kind and why.

## The exam is found (T034-T036)

- **Home**: the hero keeps its one button though the artboards draw a second for the exam. The card stands in the series and in its
  lessons, on a phone under the player of the lesson.
- **An admin** sees the page of an exam as a visitor does, with both ways to an account, and nothing is asked in their name.
- A guard reads the names of all public fields and the text of every public page (`source_guard_test.go`, `EXAM_TEXT` in the specs).

## Taking an exam, the server (T037-T044)

Made clearer in `contracts/` while building, nothing decided anew:

- `EXAM_CLOSED` also answers for a series without an exam and for one that is unknown: nobody learns which it is.
- **The page names itself** (`as` beside `after` in the request for the holder). When only the answer got lost, the page that asks again
  with the same name goes on. Without it, it looked like another page, and what was typed since was thrown away.
- `line` has `remaining_ms`, for «كمّل الاختبار» with the time left in «حسابي».
- **Found by a test**: the worker ended nothing while nobody was being deleted, because an empty list became `NULL` in `<> ALL`.
- The limits of storing count for one attempt, and the attempt has to be one's own first: nobody uses up those of somebody else.
- An id with capital letters is no question: one spelling for each, so an answer cannot stand there twice.

## Taking an exam, the browser (T040, T045-T047)

- **Stored** is said only after the server confirmed it. Two seconds after the last key, and at least every ten while somebody goes on
  writing. What is not confirmed stays in the page over a reload, for this tab only, and goes with signing out.
- **An answer the server does not take** (422) is found by sending one at a time, and set aside, so it does not hold up the others.
- **The bars**: the bottom bar goes while an attempt opens and runs (D14), and so do the small player and the footer, which the artboard does
  not have. They are back with the result.
- **The marks under the count** are 6 px high, as drawn. Up to seven questions a mark can be pressed on a height of 44 px. With more there are
  several rows of 24 px each (WCAG 2.5.8), 10 to a row on a phone above 21 questions, so that the question stays on the first screen.
- **«سلّم الاختبار»** stands behind the marks and, in gold, on the last question.
- **The answered marks in dark** have another colour than drawn in light: primary is gold there, as the mark of the open question is.
- **Without a connection at the end** the page says after 30 seconds what counts, goes on asking, and says with the result that
  something typed at the end did not arrive.
- **«ادخل بحسابك تاني»** (a session that would end within the exam) signs out first: the page to sign in sends whoever is signed in
  straight back.

### Words that no artboard and no contract has, for Ahmed

| Where | Words |
|---|---|
| Exam's page | «بنشوف محاولاتك…», «شوف النتيجة», «شوف المحاولة», «اكتب اسمك الثلاثي الأول، عشان النتيجة تطلع بيه.» |
| The question | «صح أو خطأ», «درجة واحدة», «إجابتك» |
| Submitting | «بنسلّم إجاباتك…», «مفيش نت. سيب الصفحة مفتوحة، وهنسلّم أول ما يرجع.» |
| The result | «الوقت خلص. اتسلّمت الإجابات اللي كانت محفوظة.», «نتيجتك بتتراجع» as a title, «تصحيح المقالي», «السؤال المقالي 1» |
| «حسابي» | «باقي 12:40», «2 من 3 محاولات» |
| Preview | «معاينة», «اقفل المعاينة» |

The sentence of the artboard that promises to ask for the ijazah is left out until 008 (D16).

## The rehearsal, the full day and the monitor (T062, T065, T066)

- **Everything is looked through** (T062): a student who made an account, was an admin for a while, took an exam and connected
  Telegram is searched for in every table, key, log, message, page and answer of the API, and again after the account is deleted.
  Marks from `deploy/test/learners.txt` stand for the names, addresses, passwords, the answer and the question.
- **What stays** after deletion is an address in three kinds of audit entries, and only of somebody who was on the list of the
  admins (Q8; the page «الخصوصية» says so).
- **200 students** (`deploy/test/exam-day.mjs`) run twice: behind one address, as in a hall, and each behind their own. Their
  sessions are written into the database, because 200 sign-ins from one address are refused, as they should be.
- **The first release with 0007** is rehearsed over a database of version 6 with an account that never proved its address.
- **The job of the rehearsal** may take 80 minutes; the new parts add about fifteen.

## The pictures (T067)

- Every state of [ui-routes.md](contracts/ui-routes.md) is in `e2e/visual/pages.ts`. **Ahmed accepted all of them on 2026-12-28.** The students' pages
  are in the data set `public`, not in `base`: there the exam belongs to «شرح الأربعين النووية», as drawn. The panel's are in `base`.
- An attempt runs only in the answers that the browser gets, and its clock stands still.
- **Accepted pictures that changed**, accepted again on the same day:

| What changed | Where |
|---|---|
| «حسابي» in the header of a desktop | every public page at 1440 px |
| «الاختبارات» and «حسابي» in the menu | `/#menu` at 390 px |
| «الاختبارات», «تصحيح المقالي» in the sidebar and the menu of the panel | every page of the panel at 1440 px, `/admin#menu` |
| the card of the exam, and the link to it in the editor of a series | `شرح الأربعين النووية` and its lessons; `/admin/series/<id>` |
| the tab «الطلاب» | every tab of the settings |
| D26: what waits to be graded, new accounts, submitted exams | `/admin`, in each of its states |
| the new form | `/auth/login`, also with the check's box |
| D27 | `/privacy` |
| «كلمة السر» for «كلمة المرور» (Q14), and a code for a link (Q1) | `/admin/settings?tab=admins`, also with the open devices |
| no word about certificates and ijazahs before 008 | the lists and pages of series, the card and the rules of an exam, the forms of sign-in and sign-up, a locked name in «حسابي» |

- `admin-question-forgotten` of 006 is accepted with them.


## The quickstart on a fresh clone (T069), 2026-12-28

A2 to A11 from the first line to the last, in a browser, on a new clone of `eb589b2` with its own database, with A10 and A11 after
the two repairs. No email left the machine, and no name, address or answer was in the logs of the API and the worker.

- **Found and repaired**: the made-up token of the first command was too short, so the worker did not start; and `/me` right after
  the first sign-in did not list what the device had heard until it was loaded again (`AfterListening`).
- **Not on this machine**: its network has no Alpine packages, so the API and the worker, built by our `Dockerfile`, ran on an
  Ubuntu base with ffmpeg. The images as shipped, A1 and A12 are the jobs "Images", "Backend…", "End-to-end…" and "Rehearsal" of CI,
  each on a fresh checkout.
- A place in our own film (second half of A10) was not walked by hand; `e2e/public/listening.spec.ts` does it.

## For 008 (FR-051)

- **`accounts.name_locked_at`** is there and nothing sets it. 008 sets it in the transaction of the first request or award
  (`BR-A3`). From then on `PATCH /me` is refused, `/me` and the panel say why, and an admin can still correct the name, with a
  sentence in the panel's register. A correction does not change an award that was issued.
- **Taking a result back** (`POST …/reopening`) and deleting an attempt know nothing of awards. 008 refuses both while an award
  stands on the attempt, in the same transaction and after the lock of the attempt (order of locks: address, account, exam,
  attempt, notice).
- **Deleting an account** removes attempts, results, places and the connection at once and leaves the row «حساب محذوف». The
  register of awards must keep its own copy of the name (`BR-D2`) and must not point at the attempt. `/privacy` then needs the
  sentence about it, and `e2e/rehearsal/accounts.spec.ts` the exception.
- **The button in the result**: `GradedResult` in `components/exams/attempt-result.tsx` has its place under the verdict, beside
  «حاول مرة تانية».
- **The words that come back with 008** (taken out on 2026-12-28, because it comes after the launch):
  - «عليها إجازة» and «عليها شهادة» on a series: `AWARDS_ARE_OPEN` in `lib/awards.ts`.
  - `strings.exams.award`: the sentences of [ui-routes.md](contracts/ui-routes.md) for the two awards.
  - `strings.auth.signup`: the intro «الحساب للاختبارات والإجازات ومتابعة الاستماع بس. …», and under the name «الاسم ده هو اللي
    هيتكتب في الشهادة أو الإجازة، ومش هتقدر تغيّره بعد أول طلب إجازة.» and «تمام. ده اللي هيتكتب في الشهادة أو الإجازة، ومش هيتغير
    بعد أول طلب إجازة.» (`BR-A2`).
  - `strings.account.locked`: «الاسم اتقفل بعد أول طلب إجازة. لتعديله كلّم إدارة الموقع.»
  - `lib/awards.test.ts` and "no page of a visitor speaks of certificates or ijazahs" in `e2e/public/exams.spec.ts` hold them back.
- **A passed attempt stays the one that counts**: `Standing.best` is the attempt that a request belongs to.
