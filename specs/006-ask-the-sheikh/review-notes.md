# Notes for the reviewer: 006 Ask the Sheikh

Part A of [tasks.md](tasks.md) is built in six parts, each with a review of its own:

1. Setup and foundation (T001–T009)
2. Ask and follow (T010–T022)
3. Answer with text, lesson and voice (T023–T037)
4. Delivery by email and Telegram (T038–T048)
5. Publishing, privacy, dashboard (T049–T063)
6. Speed, rehearsal, pictures (T064–T068)

Built on 005 at `855a9cb`, before 005 is merged, as Ahmed asked on 2026-12-25. Findings on 005 are repaired there and merged
into this branch. The answers of [owner-checklist.md](owner-checklist.md) are the planner's proposals until Ahmed answers.

## Before any code

- **T001, 005 as it was built against `1b87782`.** A1 to A8 hold; the next migration is `0006`. What moved, or was not said:
  - `fromOutside()` (`media/probe.go`) has the reader `mov` and the decoders of films written into it. T033 makes them
    arguments. `filmTool()` is used as it is.
  - The function `media_asset_versions_enforce_immutability` of `0005` names `THUMBNAIL` in three places, as data-model.md says.
  - Three more kept tests of `internal/db` take the newest migration for 0005: `TestSchemaVersionRange`,
    `TestOwnVideoMigration` ("nothing to do the second time") and `TestOwnVideoGoingBack`. They now say 0005 where they mean it.
    Nothing they check is weaker.
  - Since 005 the original of a film goes some days after it is ready (`DeleteFilmOriginals`), and its version stays `READY`.
    Nothing in 006 reads originals of films.
- **T002, T003.** No `[DECIDED]` rule changed a word. `BR-Q4` says 20 instead of 5 (Q5), `BR-N7` and `BR-D1` have the sentences of
  Q9 and Q1. The contracts of 009 name the new header, the new log and the four new settings.

## Part 1: setup and foundation (T001–T009)

**Kept tests that were turned round or extended**, each named in its commit:

| Test | Why |
|---|---|
| `internal/db`: `content_schema_test.go`, `own_video_schema_test.go`, `schema_test.go` | the kinds, the audit modules and the newest migration are others now; where 0005 was meant, it is said |
| `internal/config`, `cmd/api`, `cmd/bootstrap-admin`, `internal/queue` | outside development two new keys are required, so their complete environments have them |
| `cmd/migrate`: "6 6" | the schema's number |
| `cmd/api`: `TestRequiredSchemaVersionIsTheQuestionsSchema`; `internal/content`: `TestSyncGoesOnAfterTheMigrationWasTakenBack` | both took 0005 for the newest migration |
| `internal/publicsite/source_guard_test.go` | stricter: no public query may read `questions` or `answers`, only the view |

**More than the plan says**

- The way back (`0006_questions.down.sql`) refuses while rows stand in `public_voice_copies`: they are the only place that
  knows the addresses of recordings that everybody can open.
- `EMAIL_DAILY_LIMIT` refuses 1 to 20: 20 emails of a day are kept for codes, so an answer could never leave. 0 is "no limit".
- In development the two keys have values that are written in the code, and everywhere else exactly these are refused.
- `log_error_verbosity=terse` has its own test (`deploy/test/postgres-log_test.sh`, in the job Guards). It also starts
  PostgreSQL once without the setting and expects the row in the log then, so it would notice if it looked in the wrong place.

**What to look at**

- `internal/telegram`: `Unclear` is the answer for everything that is not known for certain. `Network` needs a proof, that no
  connection was opened; therefore every call opens its own.
- The texts in `aboutTheChat` are how Telegram says it today, and they are on none of its pages (O3 of analysis.md). An unknown
  one becomes `Refused` or `VoiceRefused`, never `ChatGone`.
- The Telegram in memory runs in every end-to-end run from now on, although no spec uses it yet.

## Part 2: ask and follow (T010–T022)

**Kept tests that were turned round or extended**

| Test | Why |
|---|---|
| `internal/httpapi`: the frozen list, the matrix of routes, the public sweep, `checkedForms` and the table of actions | five new routes, one of them with the human check |
| `internal/httpapi`: `unsweptReads` | an address may also stand in the sweep of the private links |
| `internal/ratelimit`: `search_policy_test.go` | the same checks for a second policy with a burst |
| `navigation.test.ts`, `e2e/layout.spec.ts`, `e2e/public/about.spec.ts` | «اسأل الشيخ» is open: in the bottom bar, the menu, the header of the computer, and in the note on `/about` |
| `e2e/public/pages.ts`, so every spec that walks the public pages | `/ask` is a public page: no session, no other host and no stored copy before somebody uses it. The private page is there too; `pages.spec.ts` counts it to the ones that search engines do not list |

**Where the code differs from the documents**

- **The same press twice** (FR-004): the presses with one `request_id` wait for each other with an advisory lock, and the second
  finds the row of the first before it meets any rule. Research R2 lets the second one run into the unique id, which would have
  happened after the counting.
- **`GET /ask` also gives `categories`** (`id` and `name`): the form needs the ids, and no public route had them. It names only
  the علوم that visitors can already see on the site (003: a name that is only prepared is not public). So «أخرى» of the artboard
  is offered when such a علم exists and has content; who finds none leaves the field empty. Asked in the pull request.
- **An unknown field in the form** is 400 `MALFORMED_JSON`, as in every other form, not 422.
- **The index `questions_public_title`** cannot serve "the title inside the typed text" (`word_similarity(title, typed)`), so
  similar questions read the whole view, as research R11 tried it. T064 measures it with 5,000.
- **The limits of requests** count one visitor's network address and all together. Nothing that is made from an email address
  goes into Redis; the two of a day are counted in PostgreSQL.

**The private link (T018–T020)**

- `trackingReads` in `question_track_sweep_test.go` is the list. A test reads the source of the package: every function that
  names the header must be the handler of a route in the list. A helper or a middleware that reads it fails as well.
- "The same bytes" leaves out the id of the request, as the sweep of 003 does: every answer of the API has its own.
- `lesson_gone` is also true for a lesson that was deleted for good and left nothing in the row: its minute stays, and an answer
  without any part cannot have been sent.
- `telegram.url` is computed and compared with the stored hash, so after a change of the key no link is offered that the bot
  would not know (research R4).
- The recording is read whole, without `Range`: the page plays it from memory (ui-routes.md).

**The form (T016)**

- Nothing is asked of Cloudflare and no session begins before the form gets the focus: `useHumanCheck` can begin later now.
- The fields have no `name`. A form that is sent before the page is ready would otherwise write an address and a question into the
  page's own address.
- The refusal of the day's limit and of a closed intake stands above the form, because "what was typed stays in the form" (US1).
  The artboard shows the card alone.
- Leaving asks for every link of the page (`useLeaveGuard` with `links`; the hook moved to `components/common/`) and when the tab is
  closed. **The browser's "back" does not ask**, as in the forms of the panel.
- Telegram is chosen at first, as drawn. Without a connection the answer goes by email (delivery.md).
- The bot is called «بوت الشيخ الشيمي», with the short name of the settings, as on `/about`. `bot_name` is its name in links.
- `/qa` opens with T055. Until then its three links («الأجوبة», «تصفّح سؤال وجواب» twice) are not shown, by themselves.

**The private page (T021)**

- **The page loads itself again** when it was reached without a load of its own, or when Cloudflare's script is on board: the
  browser's "back" from the form leads there without a load, and research R4 wants both to be gone.
- «سؤالك وصل» stands while `#left=` is in the address and nobody answered or closed; the number only on the day of the question in
  Cairo. The ✓ is the drawn sign of the green box.
- «هيوصلك على {way}» says «الإيميل» until Start was pressed, also when Telegram was chosen, because that is what happens then.
- The green line of the bot is not shown beside "it could not be delivered", nor when the answer went by email.
- The page asks again when it is seen again, in every state, and every five seconds for two minutes after «اربط تليجرام».
- **The recording**: nothing is fetched before the first press. It is a guest of the lesson player: the lesson pauses in this tab
  and in the others, the buttons of the lock screen belong to the recording until a lesson plays again, and its name there is
  «تسجيل الرد» without a word of the question. A line that moves stands where the artboard draws a wave (ui-routes.md).
- **A linked lesson opens at its beginning**: its minute is written beside it. The pages of lessons know no place in their address,
  and no part of plan.md changes them. Asked in the pull request.
- `/ask/track/[token]` is in the list of public pages, with a link that is nobody's, so every sweep walks it.
- `-move-question` of the seeder does what an admin, the worker and the bot do, until their parts are built. Its rows go through
  the rules of the database.
- **Caddy**: tried with the image of `compose.yaml` and responses that were cut: neither the link nor the headers nor the searched
  words are in its log; the visitor's network address still is, as before. The three headers win over those of the site also when
  it is listed. The rehearsal checks the headers now; the log with a known link comes with T065.

**New words for Ahmed**, beside those of [contracts/ui-routes.md](contracts/ui-routes.md):

| Where | Words |
|---|---|
| name too long | «الاسم طويل. الحد 80 حرف.» |
| a علم that was deleted meanwhile | «العلم ده مابقاش موجود. اختار غيره أو سيبه فاضي.» |
| the bot was switched off meanwhile | «الرد على تليجرام مش متاح دلوقتي. ابعت السؤال والرد يوصلك بالإيميل.» |
| private page | «رقم السؤال», «انسخ رقم السؤال», «مقدرناش ننسخ الرقم. اكتبه عندك.», «بنجيب سؤالك…», «الصفحة دي محتاجة جافاسكريبت شغّال في المتصفح.», «رجوع لاسأل الشيخ», «تسجيل الرد» |
| leaving with a text | «سؤالك لسه ما اتبعتش», «لو خرجت دلوقتي، اللي كتبته هيضيع.», «اخرج», «كمّل كتابة» |

## Part 3: answering in writing (T023–T030)

**What an admin does with a question (T023–T026)**

- **Every change** goes through one function, `changeOne`: it locks the row, checks the state, then the version, changes, raises the
  version and writes the audit entry in the same transaction. So a draft that is saved in the moment of the sending waits for it and
  is refused.
- **The draft route on an answered, published or closed question** is tried with four contents and always the right version. The test
  compares every column of the question, its deliveries, its published row, the public view and its recordings before and after.
- **Two sendings at once**: one answer, one delivery, one audit entry, the other one gets 409.
- **Saving the same content changes nothing**: no version, no audit entry, no delivery. A page that saves twice makes no conflict.
- **The audit log** has the start and the throwing away of a draft, not each saving: a draft is saved every two seconds and the log
  can only grow. Its entries carry the number of the question, the way, the visibility, the reason or the id of the علم, never a
  word of a text. A test looks for the words of question, name, email and answer in the whole table.
- **A linked lesson** must be on the site when the answer goes out. A draft and a correction may keep one that was hidden
  meanwhile, otherwise nobody could correct the text; choosing another hidden one is refused. Its minute may not lie behind the
  length of the lesson, when that is known.
- **A correction of a published answer** takes it from the site in the same transaction (Q9), also when only the lesson changed.
- **Search in the panel** finds a code, or questions that have every word in question, title or answer, in every spelling of 003.
  A name or an address finds nothing. `SearchWords` moved from `publicsite` to `content`, unchanged, because both use it.
- `KindVoice` exists as a name, because the draft can hold a recording. No upload accepts it before T033 and T034.

**The routes (T027)**

- They are under `adminBoundary`, so the kept sweeps (signed out, student, restricted admin, form protection) walk them by themselves.
- `TestAnsweringOverHTTP` walks every route of the questions that the frozen list has and looks for the address, the chat and the
  network of the asker in every answer. A route that is added later and not walked there makes it fail.
- `GET /admin/attention` stands in `internal/dashboard/`, which T060 completes. `auth.AskedByItself` has it, with its test.
- The switch of the intake needs `CONTENT_MANAGEMENT`, as every route of the inbox; the settings still need their own capability.

**The list (T028)**

- The words of a search are in the state of the page only: not in its address, not in the storage of the browser. Coming back from a
  question therefore shows the tab, the علم and the page, without the search. `admin-questions.spec.ts` looks through every address
  that the page asks for.
- Boxes stand only beside questions that can be closed. Tabs whose questions have an answer show no «اختار».
- The three reasons in the window are the beginnings of the sentences that the asker reads. None is chosen beforehand.
- The switch acts at once and sends what stands in the field of the message, also when it was not saved yet.
- The number in the sidebar counts the questions that nobody began. It is asked for once a minute while the page is visible, and at
  once after closing. The other numbers of `GET /admin/attention` are for the dashboard (T060).
- The tabs of the panel can carry a number now, and the pages of a long list are one component (`pager.tsx`) for both lists.
- On a phone the five tabs take two rows.
- `navigation.test.ts` and `admin-access.spec.ts` said that `/admin/questions` does not exist; both are turned round here.
- **New words for Ahmed**, beside those of [contracts/ui-routes.md](contracts/ui-routes.md): the line under the title, the empty lists,
  «امسح البحث» and what a search finds, the three reasons, the messages after closing and after the switch, «احفظ الرسالة».

**One question (T029, T030)**

- **One saver** (`lib/questions/draft.ts`, `DraftSaver`) carries every change of a question in turn: draft, علم, closing, sending,
  correction. Each needs the version that the one before it left. The moment «إرسال الرد» is pressed no draft leaves the page any
  more; when sending fails, they do again.
- **No answer from the server** is not taken for "not saved": the page reads the question first. What it finds there with exactly
  its own words was its own. The same holds for «إرسال الرد», so a repeated press sends nothing twice.
- **Two admins**: the own text stays in the field, nothing is saved, and the page shows what the other has before one of the two is
  thrown away. When the other one sent or closed, only their version can be taken.
- **A page that is closed** sends what waits with `keepalive`. A browser takes 64 KB that way, and the longest text has less. When the
  page is closed before it knows its session, in the first moment after it opened, the last two seconds are lost.
- **A correction** has no saver. It leaves the page only by «عدّل», and leaving asks first. The button «رجوع» of the browser does not
  ask: Next has no way to stop it.
- **The picker** searches the site as a visitor does, so it can offer only what can be linked. Its form stands inside the form of the
  answer for React, and pressing Enter in it sent the answer at first. `admin-question.spec.ts` found it.
- **After sending** the page looks every 4 seconds for 2 minutes whether the answer is out, and then no more.
- The page has no words of the question in its title or address.
- The box «بوت تليجرام» of the settings came with T047: part 5, "The bot".
- **New words for Ahmed**: `strings.desk` in `frontend/src/lib/strings/desk.ts` (the page of a question, its picker, its states), and
  `strings.settings.questions`.

## Part 4: answering with the voice (T031–T037)

**What is made of a recording (T031–T034)**

- `voice.go` has its own two lists of arguments, for reader and decoders, beside those of the films. `fromOutside()` stays as it is:
  with arguments it would have been two functions in one.
- One run of ffmpeg makes the MP3, the OGG and the bare sound that the loudness is taken from. The bare sound goes into a program
  that only looks for its loudest place, so it is on no disk.
- **Ten minutes** take 9.7 seconds in the shipped image with one processor and without a network (T032). The three seconds that are
  forgiven are measured from the result.
- **What is written inside** is taken off at each output. The test writes five marks into four kinds of files and looks for them in
  both results. An OGG has only one place for a title, and the name of the track takes it, so four of the five are in that original.
- Both files are private: `voice/{id}/{24 random characters}/`. Each try has a folder of its own, and the jobs that delete a recording
  delete `voice/{id}/` whole.
- **A refused recording is not offered again**: `VOICE_FORMAT`, `VOICE_TOO_LONG` and `VOICE_SILENT` answer `retryable: false`.
  Everything else that goes wrong can be tried again with the same file, as for the other kinds.
- **A new entry in the audit log**: `MEDIA_VOICE_PREPARED`, with the id of the file and nothing about the question.
- **Tests that say more now**: the kinds that an admin may send without a scanner (Q17), and the frozen list with
  `GET /admin/questions/:id/voice`.

**The microphone (T035)**

- Only one value changed in the Caddyfile. The rehearsal looks for it on `/`, `/admin` and a private page. The development server
  sets no such header, so there was nothing to change there; `admin-recording.spec.ts` gives its pages the header of the Caddyfile,
  and shows that the one from before would have refused every recording.

**The recorder (T036)**

- `lib/questions/recorder.ts` knows no browser and takes no event for granted: five signs end a recording, and each of them keeps
  what was said. When a phone slept, the length is the one until the last piece and not until it woke up.
- **It belongs to the answer from «جاهز» on.** Until then the one before it stays, also after «إعادة»: a new one that turns out to be
  silent or too long takes nothing away.
- **«إرسال الرد» and «عدّل» wait** while a recording runs, goes up or is prepared, and also beside one that the server refused:
  otherwise the answer would go out without it and nobody would notice.
- **«شيله» asks as well**, not only «إعادة»: a slip of the finger would cost ten minutes. A refused one goes without a question.
- «امسح المسودة» takes a recording along that is still on its way.
- What was recorded is heard from the browser. A chosen file of a kind that this browser does not play is heard from the server,
  as soon as the draft has it.
- «اختار ملف صوت» always stands under the two buttons, not only after a refusal (FR-018 names it as a way of its own).
- Only the round button is drawn, no line that moves; while it plays the place is written beside the length.
- **Not tried by anybody**: a real iPhone. What it does when it is locked or called is T073.

**The browser tests (T037)** use the invented microphone of Chromium, which beeps. They ask four questions, because a network has
twenty a day and the other specs of the panel ask too.

**New words for Ahmed**, beside those of [contracts/ui-routes.md](contracts/ui-routes.md):

| Where | Words |
|---|---|
| no microphone, or another program has it | «مفيش مايك شغال. اتأكد إنه متوصل ومفيش برنامج تاني بيستخدمه، أو اختار ملف.» |
| «إعادة» | «تسجّل من الأول؟», «التسجيل الجديد هياخد مكان اللي موجود.», «سجّل من الأول» |
| «شيله» | «تشيل التسجيل؟», «الرد هيبقى من غير صوت.» or «التسجيل اللي قبله هيرجع.» |
| above «إرسال الرد» | «استنى لحد ما التسجيل يبقى «جاهز».», «التسجيل ده مش هيتبعت. سجّله تاني أو شيله.» |
| leaving | «تسيب التسجيل؟», «التسجيل لسه مابقاش «جاهز»، ولو سبت الصفحة هيضيع.», «سيبه», «استنى» |
| while it plays, and when it does not | «تسجيل صوتي · 0:12 من 2:14», «التسجيل مش راضي يشتغل. حاول تاني.» |
| the empty answer | «اكتب الرد أو سجّله أو اربطه بدرس الأول.» |

## Part 5: the answer arrives (T038–T048), begun

**Email (T038–T042)**

- The worker brings one answer every two seconds, on a loop of its own, and none while emails are switched off.
- `SendFailure` has the number of the provider's answer now. "401, 403" of the contract cannot be told by the names alone:
  Resend calls a domain that ended `validation_error`, as it does a refused address.
- When the day's emails are used up, the waiting answers say so in the panel at once, not only when Resend refused one.
- Codes of a provider that is not used any more do not hold up the answers.
- An answer whose only part was a lesson that is hidden now is still announced: the page says what happened.
- A recording alone is announced with «الرد صوتي (3:05). اسمعه في صفحة المتابعة.», because «فيه كمان» needs something before it.
- `email-preview` counts three emails now, and its test with it (BR-T1).
- The journey through the browser is `e2e/ask-and-answer.spec.ts`. Two older specs of the panel say now what comes after «بيتبعت…»: the
  answer is really on its way in them.
- **New words for Ahmed**: the sentence about a recording alone, «رقم السؤال: …» under the title, «درس ليه علاقة بسؤالك: …، من الدقيقة …», and
  the preview line «تقدر تشوف الرد كله في صفحة متابعة سؤالك.»

**The bot (T043–T048)**

- A start connects a finished question too. Its button leads to the private page, so only the chat that came first gets it.
- The webhook is set again after an error of the last hour, not only when the address is another one: a changed
  `TELEGRAM_WEBHOOK_SECRET` would never be told to Telegram otherwise. `delivery.md` says so now.
- A start is taken while Telegram is switched off in the settings too. The answer goes by email then.
- A cut of a long answer is only made in the second half of a message. An empty line right at its beginning would leave a message with a
  title in it and nothing else.
- An unclear part is no failed try: `repeated` alone limits it to one more. The panel says «مش متأكدين إن الرد وصل كله» while it waits.
- A message that Telegram does not understand (400 for a text) is in no line of the table of `delivery.md`. It ends as `service` and is
  followed by email.
- The last part and the end of a sending are written in one step. A lesson that is hidden between two tries makes the text shorter, and
  the recording after it would be taken for sent otherwise.
- What waits when the bot is gone changes its way in its own row. The panel shows one line, «اتبعت بالإيميل».
- **The settings** read the bot's state with the record (`telegram_bot`), and no visitor's answer has it. Without a bot the box is empty and
  what is stored stays, so the choice of before counts again when there is a bot. "There is one" is the rule of the form: it has a name.
- **New words for Ahmed**: «رد صوتي على سؤالك …. اسمعه في صفحة المتابعة.» for who forbids recordings in Telegram, and
  `strings.settings.questions.bot`.

## Part 6: published answers (T049–T056)

**The server (T049–T053)**

- **The names that are found** are those of the asker's name with the articles and prefixes of the contract. «عبد الله» finds «الله» too, because
  each part of a name counts by itself; «انشر برضه» is for that. An `@handle` counts as a link.
- **The order of publishing a recording**: the key of the copy is written down first, then the file is copied, then the question takes it.
  Whatever breaks off in between leaves a row that the worker finds by its age, so no public file is without a row that names it.
- **An answer of the database that gets lost** after a question took the copy does not delete it: a copy that a question names stays.
- **The copy stays five minutes in a browser** that heard it (`max-age=300`), and is cleared at Cloudflare when it is taken back.
- `public_answer_cleanup` runs every minute in a loop of its own, so a long film does not hold it up.
- 2,000 answers of 2.5 KB: the slowest read, the search, took 36 ms on a laptop.

**The panel (T054)**

- The part «النشر في «سؤال وجواب»» stands on the page of the question, under the answer that the admin has to read first, and not on a page of its own.
- «انقل نص السائل» puts the asker's text into the field; nothing of it is taken over by itself.
- «انشر برضه» confirms only what was shown. A finding that comes from another change is shown again.

**The public pages (T055)**

- **A title is a link and the rest of its line opens the item**, so both of what the artboard and the contract say work with one press.
- **An open item shows the longer text of the question too.** The artboard has only the answer, but an answer without all of its question can be
  understood wrongly.
- **The sentence with the limit on the front page** has the number of the settings, as the note of the form has.
- **Another title leads on with 307 and not 308**: a title can become again what it was, and a browser that kept both answers would go round.
- The words of a search stand in the address of `/qa`, as they do on `/search` since 003, so "back" finds the same list. A page number beside a علم
  stays there meanwhile.
- **Without JavaScript** a public recording has the browser's own control, and closed items lead to their pages.
- A recording that plays stops when its item is closed or another one is opened.
- `use-search.ts` is the search of 003 taken out of its page, now for both. The words «سؤال وجواب» of the results come from the same line as
  those of «أسئلة قريبة».

**Turned round on purpose**: `navigation.test.ts` and `e2e/layout.spec.ts` (the section is open), `e2e/public/home.spec.ts` (the card is there),
`e2e/public/search.spec.ts` (one of the results for «الصلاة» is a question now), `e2e/public/ask.spec.ts` (the card of a closed intake has its
link to the answers). `e2e/public/about.spec.ts` looks for placeholders in brackets on every page; the text of the seeded answers, which is in
brackets because nobody writes words for the sheikh, is taken out before it looks, and nothing else is.

**New words for Ahmed**: `strings.desk.publish`, `strings.public.answers` and the placeholder of the search.

## Part 7: what goes, and when (T057, T058)

- **180 days are one constant**, `DetailsDays` in `questions/purge.go`. «الخصوصية» has the number from the web's own constant, and a test
  compares the two.
- The job takes 500 at a time and leaves out a question that an admin holds in that moment; an hour later it goes.
- **Opened again, the days begin anew**, and a question that nobody finished keeps its asker, as «الخصوصية» says.
- **Deleting a question** takes its rows and its private link at once. All recordings that ever belonged to it go with the next hourly run,
  also one that was replaced before; a recording for everybody goes with the next run of each minute. A recording that was made for a
  correction and never saved belongs to no question, so it goes after 30 days like every file that nobody took.
- The audit log says `QUESTION_DELETED` with the code of the question and nothing else. The asker does not get another question for that day.
- **A lock that could end in an error**: when Telegram refused an answer, the worker writes one for the email. An admin who changed the answer in
  the same moment, and the worker, waited for each other until PostgreSQL ended one of them. The admin's lock lets the worker finish now, and the
  change waits for it. `TestAChangeInTheMomentOfAnotherWay` failed with the lock of before.
- «امسح السؤال نهائيًا» is in the menu of every question, so an answered one has the menu now too. After deleting, the page says so in the place of
  the question, with the way to the next one.
- The sentence «الأعداد» of D21 came with the counting itself (T060): before, it would not have been true.

**Turned round on purpose**: `e2e/public/privacy.spec.ts` (one heading more).

**New words for Ahmed**: `strings.desk.remove`, `removeAsk`, `removed`, and in `strings.public.privacy` the part `asked` and the changed sentences
of `noAccount` and `services`.

## Part 8: the search over everything (T061)

- It is a part `question` of the rehearsal, on the whole stack: two invented askers, one by the made-up Telegram and one by the made-up sender
  of emails. An admin answers with a recording, changes, publishes, takes back and publishes again in a browser.
- Looked through for address, name, chat, wording and both private links: every column of every table, what Redis was told and what it holds,
  every line of every program, the pages and answers of public and panel, and what was sent. In the database each has the one column that may
  hold it (`only_in` in `rehearsal-server.sh`); the pages that may show one are a list in `question.spec.ts`, each with its reason.
- `question-end` deletes both questions in the panel, and `question-after` looks again.
- **Cut answers (T065)**: a visitor with a window of no byte (`nghttp`) leaves in the middle of a recording, of a private page and of a search.
  Caddy's log must have its line about each, so what is not found in it was really dropped.
- **A restore (T065)**: a copy from before the 180 days were over comes back, knows both askers again, and the worker forgets them again as soon
  as the site is back.
- **The two keys (T065)**: the part `migrate` begins on a server that has none. The part `logs` looks for the keys of before as well.
- The emails of the rehearsal go to a made-up Resend that keeps them, not to Mailpit: 009 has no Mailpit in it. `e2e/ask-and-answer.spec.ts`
  is the one that reads an answer in Mailpit.
- **Repaired on the way** (`6b7481b`): the box of the findings and «تعديل الرد» after a correction got the focus from a timer that could end
  before they were drawn. They are drawn first now.
- The test waits three seconds before each page of the panel, because a session may ask 30 times a minute who it is. The limit is untouched.

## A draft that got lost on CI

`admin-question.spec.ts` ("a draft survives closing the page") failed on CI only. The page was repaired, not the test (`00b1db6`):

- A saving that began by its timer was cancelled with the page. Every saving outlives its page now (`keepalive`).
- What was written during a saving waited for its answer and two seconds more, also when the page was hidden meanwhile. A hidden page sends the
  rest right after the one that runs.
- Two unit tests hold both ways. **That one of them was the cause on CI is not proven**: the failure never happened here. The CI runs since then
  are green in it.

## Part 9: the day at a glance (T059, T060, T062, T063)

- **One question gives the whole board** (`GET /admin/dashboard`). It keeps no session open, like the numbers beside the sidebar.
- **Every kind of the audit log** either has a sentence or stands in a list of those that have none, and a test compares the two with the code
  that writes the log. Another test reads the kinds from the Go file and asks for their words on the page.
- **A play** is counted when a lesson begins, once for each lesson while the page is open. It is sent without a cookie, and stored as a number for
  each day and lesson. Nobody can tell from it who heard what; who wants to make the number bigger can do so within the limit of a network.
- A comparison with the week before is shown once plays were counted for fourteen days.
- **The sizes of the storages** are counted once a day by the worker. The price is that of the public storage and the private one, without the
  backups, and the page says so.
- **«النسخة الاحتياطية»** comes from a row that `backup.sh` writes at its end. A database without the table, or none at all, does not make a backup
  fail; the rehearsal tries it.
- **The tab «تمت الإجابة» shows failed answers first**, because the card «ردود ما وصلتش» leads there.
- «دروس محتاجة مراجعة» counts lessons and not reasons.
- The page brings its first numbers from the server; the pictures and most browser tests change them afterwards, by what an open page does itself.

**Turned round on purpose**: `navigation.test.ts` (the sidebar has «الرئيسية», and `/admin` leads nowhere else), `e2e/admin-access.spec.ts` and
`e2e/s13-mandatory-password-change.spec.ts` (who signs in arrives at `/admin`), `e2e/public/privacy.spec.ts` (one heading more). The accepted
picture `admin-menu` shows the new entry and the new page behind it, so it waits for Ahmed.

**New words for Ahmed**: `strings.board`, and «الأعداد» in «الخصوصية» as it stands in [contracts/ui-routes.md](contracts/ui-routes.md).

## Part 10: speed (T064)

- **5,000 published answers** stand beside the 600 lessons and 200 lectures in `TestEveryPublicReadIsFast`; there were 2,000 before. On a laptop:
  similar questions 98 ms, the search of «سؤال وجواب» 77 ms when every answer has the words, the search of the site 60 ms, one answer 37 ms, the
  list 28 ms, the front page 18 ms.
- **A limit is another one now**: the search of «سؤال وجواب» and the similar questions have 300 ms, as SC-011 says, and not the 100 ms of one
  read of three, because each is the only read that its page waits for. All others keep 100 ms.
- **Lighthouse** measures `/ask` with its form open, `/qa` and one answer beside the pages of before, with the same limits. On a laptop: 87, 87
  and 88 for performance, 100 for accessibility.

## The quickstart from the first line (T068)

Walked on 2026-12-28 on a new clone with a Docker stack of its own and the fake Telegram, without any account, and all of it taken
away afterwards. A small program pressed the buttons in Chromium, so what is written here was seen and not only read.

| Step | What happened |
|---|---|
| The stack, the first admin, the intake | they start as LOCAL_DEVELOPMENT.md says; the switch in the settings needs «حفظ التغييرات», which was not written down and is now |
| A1 | an MP3 by hand is ready, and the code to reset a password arrives. The suites ran in the worktree and in CI, not once more in the clone |
| A2 | the hints, «باقي لك سؤال واحد النهارده», the third question in another spelling refused, the intake closed in between: the text stays each time; no word of the question in the source of its page |
| A3 | the line is there after the tab was closed; the second admin's change is noticed; only the public lesson is found; one email with number, text and link; a second one only with the box |
| A4 | ten seconds are heard on the page of the asker and are not in the public storage; without the microphone an M4A is taken; what was said before the page was hidden is kept and not sent. Headless Chromium hides no page, so it was told that it is hidden |
| A5 | connected after 4.8 s; a text, then a voice message with the button; a blocked bot and no Start at all: by email, and the panel says why |
| A6 | **two faults of the quickstart, both repaired**: a stopped Mailpit takes the network away from the worker, so it is paused now; and the stack did not hand `EMAIL_DAILY_LIMIT` over. Then: «هنجرّب تاني الساعة …», and the email came at that time; with one place left the oldest answer went out, the others wait until tomorrow, and a code still arrived |
| A7 | the phone number is pointed out; the question is on the front page, in the list and on its own page, and plays from the public storage; taken back, it is gone at once, and its recording after 39 s. The search was not looked at here; `questions.spec.ts` does it. The asker gave no name, so none was pointed out; the integration tests do that |
| A8 | the link of a deleted question says that there is none; 181 days later no answered question knows who asked, and a link still opens |
| A9 | the cards and the services fit what was there; without the fake Telegram «بوت تليجرام» is red. The rehearsal runs in CI |

Afterwards the logs of the API and the worker had no address, no private link, no word of a question and no token.

## Pictures (T066)

CI takes every picture at 390 and 1440 px, light and dark, twice, and puts them into `screenshots/` beside this file. **Ahmed accepted all of
what follows in chat on 2026-12-28**, and CI compares every one of them from now on.

**New pages.** Every question, name and answer in them is invented, and nothing of them is stored.

| Where | Pictures |
|---|---|
| «اسأل الشيخ» (D1 to D5) | `ask`, `ask-closed`, `ask-similar`, `ask-slip`, `ask-wrong`, `ask-limit`, `ask-network`, `ask-leave` |
| The private page (D2, D6 to D8) | `track-sent`, `track-linked`, `track-answered`, `track-closed`, `track-failed`, `track-unknown` |
| «سؤال وجواب» (D9 to D11) | `qa`, `qa-empty`, `qa-none`, `question` |
| The inbox (D12) | `admin-questions` without a question, then `admin-questions-` with `new`, `drafts`, `answered`, `closed`, `to-publish`, `published`, `choose`, `close`, `found` |
| One question before its answer is sent (D13) | `admin-question-` with `empty`, `draft`, `lesson`, `conflict`, `delete`, `closed` |
| Its recording (D14) | `admin-question-` with `recording`, `refused`, `sending`, `stopped`, `silent`, `ready` |
| After it was sent (D15), and on its way to everybody (D16) | `admin-question-` with `sent`, `failed`, `correction`, `publish`, `findings`, `published` |
| «الرئيسية» of the panel (D17 to D19) | `admin-dashboard-full`, `admin-dashboard-quiet`, `admin-dashboard-faults` |
| The tab «الأسئلة» of the settings | `admin-settings-tab-questions` |
| A record that the panel does not have | `admin-not-found` |

**After that:** `admin-question-forgotten`, publishing the answer of a question whose asker is forgotten. It is one new line (review of `67cfddc`), and
Ahmed accepted it in chat on 2026-12-28 as well.

**Accepted pictures that changed.** 170 of 348 differ, counted by comparing the files, and in the light ones the places that differ were looked up
as well: nothing outside these was found.

- «الرئيسية» is a new line in the sidebar of the panel, and what is under it moved down. At 1440 px: every `admin-film-…`, `admin-import…`,
  `admin-items-one`, `admin-live…`, `admin-series…` and `admin-settings…`, and `own-sessions`. At 390 px: `admin-menu`.
- «اسأل الشيخ» and «سؤال وجواب» are in the header, and «سؤال وجواب» is in the footer. At 1440 px: `about`, `about-empty`, `category`, `home`, `home-live`,
  `home-live-card`, `home-promo`, `lecture`, `lectures`, every `lesson-…`, `mini-player`, `not-found`, `schedule`, `schedule-empty`, `search`,
  `search-none`, `series`, `series-category`, `series-detail`, `series-detail-marks`. At 390 px: `home-menu`.
- «الخصوصية» says what is kept of a question, and for how long: `privacy` at both widths.

**Not in a picture:** an answer whose asker is forgotten after 180 days (one line in the place of «ابعته تاني»), and the ten minutes as the end of
a recording (one line under it). The emails and the messages of the bot are no pages of the site, so CI has no pictures of them.

## For 007 and 008 (T067)

- **The two cards that are missing** on «الرئيسية» are those of the artboard for ijazahs that wait and essay answers to grade, and in the seven days the new accounts and
  the exams (D17, D18). A card is a number in `Waiting` (`internal/dashboard/attention.go`) and an entry in `todoCards` (`lib/admin/board.ts`) with
  its word and its link. The grid has four columns on a computer, so it needs another number of columns with six cards. The sidebar takes its
  numbers from the same `Attention`.
- **A new kind of the audit log** needs a sentence in `internal/dashboard/activity.go` and in `strings.board`, or its place in the list of those
  that have none; `kinds_test.go` is red until then.
- **The emails of a day are one number for all.** `EMAIL_DAILY_LIMIT` counts codes and answers together, from midnight UTC. Answers stop 20
  before the limit (`config.EmailsKeptForCodes`), and the codes are never stopped by it. When accounts open, more than 20 codes a day are likely;
  they still go out while the provider takes them, but then the provider's own limit is reached before midnight, and codes wait as well. Look at
  the number of a day on «حالة الخدمات» before the sign-up is announced. A new kind of email needs its place in `sentSince`
  (`internal/questions/email.go`) if it does not go through `transactional_email_deliveries`.
- **Connecting a student to the bot.** `internal/telegram` knows nothing of questions, and one bot can serve both. What follows `/start` is a word
  that `questions.Bot` looks up in `questions.start_hash`; any other word gets «unknown». A second kind of word needs a form that can be told
  from the first before the database is asked, and the same three rules: only its hash is stored, the first chat keeps it, and another chat
  learns no more than about a word that nobody has. `ValidStart` and the payload's 64 characters are the limits of Telegram.
- **A chat's number belongs to one question** and goes with it after 180 days. A student's chat would live as long as the account, so it needs a
  column of its own, a line in «الخصوصية» and a way to disconnect; it must not be copied from the questions, because nobody was asked.
- **The questions have no owner.** An account with the address of a question may not see it: the address was never proven when it was typed
  (`BR-Q2`).

## Repairs of 005 that came with this branch

- **A film whose picture ends before its sound** keeps its last picture until the sound ends, and a film with one picture of a thirtieth of a
  second is taken like the others (decided on PR #10, 2026-12-25). Tried with the shipped ffmpeg: 10 seconds, one second, half a minute and
  a thirtieth of a second of picture under 40 seconds of sound; each of the 7 pieces has its picture and its sound. A picture stream that
  says it has no length at all is still refused with `VIDEO_FORMAT`; no program here could be made to write one.
- **A film whose sound ends first** gets silence in its two levels, and the MP3 stays as it was. Ten minutes of 720p with 5 seconds of sound:
  382 MB at most before, 213 MB now.
- What is filled up is exactly the time between the two ends, so a stream that lost a part is still found too short.
- The picture `admin-film-back-1440` differed between two runs, because the line under the address changes half a second after the choice.
  `b1e1239` waits for it; the comparison of the two runs is as strict as before.
- **`host-check.sh`** says `media-storage` when the film of a published lesson answers anything but the film (reviews of `b506293` and `67cfddc`), with a
  section in the runbook. No answer at all still says nothing: that may be the server's own line.

## Lighter pages

`/admin/series` measured 84 of 100 in runs of 005, 006 and 007, and the least is 85. Neither the questions nor the recorder were in it.

- **The page of an unknown address was in every page.** `app/not-found.tsx` wore the public site, and Next.js sends the root's "not found" with
  each page, so the panel downloaded the public header, footer, theme switch and player: about 35 KB of 205 KB of script. It wears the site only
  as a page of its own now.
- **What looks different, for Ahmed:** a record of the panel that does not exist says «not found» inside the panel now, beside the menu, and not
  in the public site (`app/admin/not-found.tsx`). The words are the same. Its picture is `admin-not-found`.
- **`/en` is an unknown address like any other.** Its own page is gone.
- **The words are one file for each area** (`lib/strings/*.ts`), as on the branch of 007, so a page downloads the areas it shows. All 1,347
  words were compared with those of before: none is missing, new or different.
- The limit, the number of measurements and the device of the Lighthouse check are untouched.
