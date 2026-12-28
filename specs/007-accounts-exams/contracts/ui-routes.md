# Web routes in 007

D-numbers are the design decisions of the spec. Interface words are the artboards' where they are drawn. The others are
proposals of the planner (Q16); they go into `lib/strings.ts` and into a list in `review-notes.md` for Ahmed. None of them
is a religious text, and none is a question of an exam.

| Route | | Artboard |
|---|---|---|
| `/auth/signup`, `/auth/login` | redesigned, with the code as a second step; D1–D4, D6 | **Auth** |
| `/auth/reset` | redesigned, three steps on one page; D3–D5 | **Reset** |
| `/auth/password-change` | the same look, «كلمة السر» (Q14) | none |
| `/auth/reset/confirm`, `/auth/verify-email`, `…/request`, `…/result` | removed: "not found" | — |
| `/me` | new; D7–D10 | **Account** |
| `/me/attempts/[id]` | new: taking, submitted, result; D13–D17 | **Exam** |
| `/exams` | new; D11 | none |
| `/exams/[slug]` | new: rules and start; D12 | **Exam** |
| `/series/[slug]`, lesson page | card of the exam | **SeriesDetail**, **LessonDesktop** |
| `/privacy` | D27 | none |
| `/admin/exams` | new; D22 | **AdminSidebar** |
| `/admin/exams/[series]` | new; D18–D21. `?tab=attempts` D23 | **AdminExam** |
| `/admin/grading`, `/admin/grading/[id]` | new; D24 | **AdminGrading** |
| `/admin/settings?tab=students`, `/admin/students/[id]` | new; D25 | none |
| `/admin` | D26 | **AdminDashboard** |

**Opening the hidden sections** follows `components/layout/README.md`: a page, and `opensIn` taken out in `navigation.ts` for
`exams`, `accountSection`, and exams and grading of the panel. The account's icon in the header leads to `/me` when the mark
of research R6 is there, otherwise to `/auth/login`. `roleRoot("STUDENT")` becomes `/me`. The link «اختبار السلسلة» in the
editor of a series replaces «متاح مع الاختبارات». Tests that hold "not built yet" and turn round are in
[plan.md](../plan.md).

## Signing up and in

Both pages: the two tabs as links, so each has its address. Below the heading the sentence of the artboard. Whoever is
signed in already goes on at once. `returnTo` as today: only own paths; without one to `/me`.

**The form**

- Name, email, password, with the hints of the artboard under the name while typing. The hint of 006 for slips in an
  address. The password can be shown. «8 حروف على الأقل».
- Double spaces and invisible marks in the name are taken out before counting. «عبد الله» counts as two words, as the rule
  has it; three words are the least, not the exact number.

**The code**, in the same page after the form, without a new address:

- «بعتنالك كود من 6 أرقام», «على {masked}. الكود صالح 10 دقائق.»
- For everybody (D1): «لو الإيميل ده عليه حساب قبل كده، مش هيوصلك كود. ادخل بكلمة السر أو استرجعها.» with both links; and
  «الكود موصلش؟ بص في الرسايل غير المرغوبة.»
- One field drawn as six boxes, `inputmode="numeric"`, `autocomplete="one-time-code"`. Digits of both kinds, spaces and
  dashes of a pasted code are understood. The sixth digit sends by itself once.
- «موصلكش؟ تقدر تطلب كود جديد بعد 0:42», then «ابعت كود جديد». «غيّر الإيميل» leads back with the fields filled, except the
  password.
- The id of the challenge is in `sessionStorage`, so the page survives looking into the mail app on a phone. Name and
  password are not kept there.
- Done: «أهلًا {first name}», «كمّل للاختبار» when the student came from one, else «روح لحسابي».

| Case | Words |
|---|---|
| name with fewer words, other letters, too long | the artboard's two; «الاسم طويل. الحد 60 حرف.» |
| password short, refused by the server | «كلمة السر لازم تكون 8 حروف على الأقل.», «الكلمة دي سهلة ومشهورة. اختار غيرها.» |
| wrong code | «الكود مش صح. باقي لك {n} محاولات.»; `n` is counted by the page |
| tries used up, too old | «الكود ده وقف. اطلب كود جديد.» |
| too many codes | D3, first sentence |
| "send again" after 22 hours, or for a request that is gone | «الكود خلص وقته. ابدأ من الأول.», and the form |
| the day's emails | D3, second sentence. In the form before anything is typed, when `GET /session/bootstrap` says so (`email_until`) |
| wrong password, unknown address, stopped account | «الإيميل أو كلمة السر مش صح.» — one sentence for all |
| human check, connection, server | the sentences of the other forms |

## A new password

Three steps with the marks of the artboard, one page. «ابعت الكود»; under it the sentence of the artboard and D5. The
second step like the code above, with three tries. The third: «كلمة السر الجديدة», «اكتبها تاني», the artboard's hints and
mistakes, «احفظ كلمة السر». Then «كلمة السر اتغيّرت» and «تسجيل الدخول». Whoever reloads during the third step starts again:
the right to change is in the page's memory only. «الكود خلص وقته. ابدأ من الأول.»

## `/me`

Signed out: to `/auth/login?returnTo=/me`. An admin: to `/admin`. From top to bottom:

1. Letter, name, email. «عدّل الاسم» opens a field with the hint of sign-up. Locked: the artboard's sentence. Not complete:
   «كمّل اسمك الثلاثي عشان تقدر تدخل الاختبارات.»
2. «تليجرام»: «مربوط · نتايج اختباراتك بتوصلك هناك» and «إلغاء الربط»; or «مش مربوط» and «اربط تليجرام». After pressing it
   opens the bot; the page asks every five seconds for two minutes: «دوس Start في {bot}». `dropped`: «البوت مبقاش يقدر يبعتلك.
   اربطه تاني.» Without a bot the whole line is not there.
3. «الاختبارات»: for each exam the series, «أفضل نتيجة 80% · ناجح», «{n} من {m} محاولات», the attempts as lines with their
   way in: «كمّل الاختبار» (red dot, time left), «بانتظار التصحيح», «بتتراجع», «80% · ناجح», «45% · لم تنجح». Empty: «لسه
   مدخلتش اختبارات.» with «شوف الاختبارات».
4. «أكمل الاستماع»: as drawn, «9 من 24». Empty: «السلاسل اللي هتسمعها هتظهر هنا.»
5. «الأجهزة المفتوحة»: the list of the panel's component, «اخرج من كل الأجهزة».
6. «غيّر كلمة السر», «تسجيل الخروج», «امسح حسابي».

**Deleting**: a window. «تمسح حسابك؟ اسمك وإيميلك ومحاولات اختباراتك ونتايجك وسماعك هيتمسحوا دلوقتي، ومفيش رجوع. الأسئلة اللي
بعتها للشيخ مش مربوطة بالحساب.» Field «كلمة السر», button «امسح حسابي نهائيًا». Then the home page with «حسابك اتمسح.» While
an attempt runs the window says so and still allows it.

## `/exams`, `/exams/[slug]`, the card

- **Card** (series and lessons), as drawn: «اختبار السلسلة متاح», «7 أسئلة (منها 2 مقالي) · 20 دقيقة · النجاح 60% · 3
  محاولات», the sentence for the award type, «ادخل الاختبار». For a student: «باقي لك محاولتين», «كمّل الاختبار», «بانتظار
  التصحيح», «ناجح · 80%», «خلّصت محاولاتك · أفضل نتيجة 45%». The series goes on: «الاختبار متاح بعد اكتمال السلسلة», no button.
- The sentence by award: ijazah as drawn; certificate «اختياري. الشهادة بتطلع بعد النجاح.»; none «اختياري. عشان تراجع اللي
  سمعته.» **Until 008** the first two are «اختياري. نتيجتك محفوظة.»
- **No page of a visitor or a student speaks of certificates or ijazahs until 008** (Ahmed, 2026-12-28): no «عليها إجازة» on a
  series, and the form of a new account says only what a name must be. The panel still sets and shows the award.
- **Page**: as the first state of the artboard; the numbers in the text come from the exam, the sentence about essays only
  when there are some. Signed out: «ادخل بحسابك عشان تبدأ», with «حساب جديد» and «تسجيل الدخول», both leading back. Incomplete
  name: the field right there. Then «ابدأ الاختبار» with the window of D12: «ابدأ دلوقتي», «مش دلوقتي».
- The page has a path and a description for search engines; no text of a question.

| Refused | Words |
|---|---|
| `EXAM_CLOSED` | «الاختبار مش متاح دلوقتي.» |
| `AWAITING_GRADING` | the artboard's sentence |
| `ALREADY_PASSED` | «إنت ناجح في الاختبار ده.» and the way to the result |
| `NO_ATTEMPTS_LEFT` | «خلّصت محاولاتك.» and the way to the best result |
| `SIGN_IN_AGAIN` | «ادخل بحسابك تاني الأول، عشان متخرجش في نص الاختبار.» |

## `/me/attempts/[id]`

The server sends a frame with `noindex` only; the browser asks for the rest. Another student's id: "not found". When the first
question, who is signed in, gets no answer: «بنفتح الاختبار…», and the page asks again by itself (research R6). It never says
"signed out" for that.

**Running**

- Header: back, title, time. The time is read aloud at 10, 5 and 1 minutes, not each second. Under a minute in red, with a
  sign beside the colour.
- As drawn: «السؤال 3 من 7», «5 متجاوب», dots (each a button «السؤال 3، متجاوب»), kind, question, options or field with its
  counter, «السابق», «التالي», on the last one «سلّم الاختبار», which also stands behind the dots.
- State of storing under the question: «محفوظ», «بيتحفظ…», «مفيش نت، لسه ما اتحفظش. سيب الصفحة مفتوحة.»
- Text is plain: no spelling service of the browser is switched off or on. Pasting is allowed.
- **Elsewhere**: «الاختبار مفتوح في مكان تاني.», «كمّل هنا». What was on the page is covered.
- **Submitting**: «تسلّم الاختبار؟ لسه {n} أسئلة من غير إجابة: 2، 5.» or «جاوبت على كل الأسئلة.», «سلّم», «ارجع للأسئلة».
- **End**: «الوقت خلص. بنسلّم إجاباتك…», then the next state. Without a connection: «الوقت خلص. كل اللي اتحفظ عندنا اتسلّم.»
- The small player and the bottom bar are not on this page (D14). A lesson that plays goes on: it is an exam at home.

**Waiting**: as drawn. Submitted by the server: «الوقت خلص واتسلّم لوحده.» Taken back: D17.

**Graded**: as drawn, without the parts of 008. «حاول مرة تانية» leads to the exam's page while attempts are left. `review`
null: «الإجابات الصحيحة بتظهر لما تنجح أو تخلّص محاولاتك.», or, while another attempt runs, «الإجابات الصحيحة بترجع تظهر لما
تسلّم المحاولة المفتوحة.»; and the essays' points with comments, which are always shown.
Review: ✓ or ✗ with a word for screen readers, own answer, «الصحيح: …», explanation, «تعليق المصحح: …», «سبت السؤال فاضي».

## Panel: exams

**List**: series with an exam: «منشور» or «مسودة», «فيه تعديلات لسه ما اتنشرتش», questions, attempts, «3 مستنية تصحيح». Below:
«سلاسل مكتملة من غير اختبار» with «اعمل اختبار».

**Builder**, a computer first (DESIGN_SYSTEM); on a phone the parts stand below each other and everything still works.

- Path, state, award as drawn. Tabs «الأسئلة والإعدادات» and «المحاولات ({n})».
- Each question is saved with «حفظ السؤال»; the draft is on the server, visitors see nothing. Leaving with an unsaved text
  asks. Moving with «لفوق» and «لتحت».
- Settings are saved each by itself, and hold at once for the next start, which the page says. More attempts after somebody
  saw the right answers: «فيه طلاب شافوا الإجابات الصحيحة. لو زوّدت المحاولات هيدخلوا وهم عارفينها.»
- Reveal after each attempt: «الطالب هيشوف الإجابات قبل ما يحاول تاني، والأسئلة هي هي.»
- Shuffling off: «الأسئلة هتظهر بنفس الترتيب ده.»
- «معاينة كطالب» opens the student's components over the page, filled from the draft, with «دي معاينة. مفيش حاجة بتتحفظ.»

| Publishing | Words |
|---|---|
| something is missing | «ناقص قبل النشر:» and a list, each a link: «السؤال 3: علّم الإجابة الصحيحة», «حدد مدة الاختبار», «حدد عدد المحاولات», «مفيش أسئلة» |
| structure changed, with attempts | «التعديلات هتبقى نسخة جديدة. اللي دخلوا قبل كده درجاتهم وأسئلتهم زي ما هي.» «انشر نسخة جديدة» |
| only wording, with attempts | «غيّرت الكلام بس. ده تصليح كتابة ولا سؤال مختلف؟» «تصليح كتابة: يظهر كمان في المحاولات القديمة», «نسخة جديدة» |
| students are inside | «فيه {n} طلاب جوه الاختبار دلوقتي. هيكمّلوا على النسخة اللي بدأوها.» |
| the series goes on | «السلسلة لسه مستمرة، فالاختبار مش هيفتح غير لما تبقى «مكتملة».» |
| closing | «تخفي الاختبار؟ محدش هيقدر يبدأ محاولة جديدة. النتايج القديمة بتفضل في حسابات الطلاب.» |

In the editor of a series: setting one back to «مستمرة» while its exam is open says «اختبار السلسلة هيقفل لحد ما ترجع
«مكتملة».»

**Attempts**: name, number, date, points, state, message sent or not. Filter «الكل · شغالة · مستنية · ناجح · لم ينجح»,
«تنزيل CSV». A line opens the attempt as in grading, to read; there «رجّعها للتصحيح» and «امسح المحاولة».

| Window | Words |
|---|---|
| take back | «ترجّع المحاولة للتصحيح؟ الطالب هيشوف إن نتيجته بتتراجع لحد ما تعتمدها تاني.» |
| delete | «تمسح المحاولة دي؟ إجابات الطالب ودرجته هيتمسحوا، والمحاولة مش هتتحسب عليه. مفيش رجوع.» |

## Panel: grading

As drawn. `/admin/grading` is the list, beside it on a computer the attempt; on a phone the attempt has the page.

- Head: name, exam, «محاولة 2 من 3», when, «الاختياري (تلقائي): 4 من 5».
- Each essay: question, answer as plain text or «[الطالب ساب السؤال فاضي]», notes with «بتظهر للمصحح بس», points as buttons
  up to 10, above that a number field, comment «تعليق للطالب (اختياري)». «اتحفظ» after each.
- «المجموع: 13 من 15 (86%)», «هيظهر للطالب: ناجح», «اعتماد النتيجة». Before every essay has points: «اختار درجة لكل سؤال
  مقالي» and the button does nothing else.
- After it: the drawn sentence, «هتوصله على تليجرام.» when he connected it, and the next one.
- Another admin was faster: «{name} اعتمد النتيجة دي من دقيقة.» or «النسخة دي قديمة. حمّلناها من جديد.»
- One's own attempt: «دي محاولتك إنت من قبل ما تبقى أدمن. أدمن تاني يصححها.»
- Empty: «مفيش محاولات مستنية.»

## Panel: students, dashboard

- «الطلاب»: search «دوّر بالاسم أو الإيميل», a line with name, email, since when, attempts, «موقوف». The words of the search
  are not in the address of the page.
- A student: name with «عدّل»; when locked «الاسم مقفول عشان اتطلبت بيه إجازة. تعديلك هنا بيتسجل، والشهادات اللي صدرت مش
  هتتغير.»; exams with their attempts; «وقّف الحساب», «شغّل الحساب», «امسح الحساب».

| Window | Words |
|---|---|
| password again | «اكتب كلمة السر بتاعتك عشان نكمّل.» |
| stop | «توقف حساب {name}؟ هيخرج من كل الأجهزة ومش هيقدر يدخل. تقدر ترجّعه في أي وقت.» and the reason: «سوء استخدام», «طلب من صاحبه», «سبب تاني» |
| delete | «تمسح حساب {name}؟ اسمه وإيميله ومحاولاته ونتايجه هيتمسحوا. مفيش رجوع.» |

- The newest accounts first, 50 a page, with «الحالة»: «الكل», «شغّال», «موقوف». For an admin whose sign-in is older than ten
  minutes the window of a change asks for the password; a wrong one: said under the field.
- The dashboard warns when somebody guesses at the passwords of an admin account, with the admin's name.
- Dashboard: card «مقالي مستني تصحيح» with «أقدم محاولة من 3 أيام», leads to grading; «حسابات جديدة» with the comparison;
  «اختبارات اتسلّمت» with «9 ناجحين». Activities, without the name of a student: «{admin} اعتمد نتيجة», «{admin} نشر اختبار
  «{series}»», «{admin} رجّع محاولة للتصحيح», «{admin} مسح محاولة», «{admin} عدّل اسم طالب», «{admin} وقّف حساب».

## Emails and the bot

Both emails in the words of the pages (Q14), formal parts of the shell unchanged:

- Sign-up: «كود التأكيد: {code}» is **not** the subject, because it shows on a locked phone; subject «كود تأكيد حسابك». Text
  «اكتب الكود ده في صفحة التسجيل. صالح 10 دقائق.», «لو مش إنت اللي بتعمل الحساب، سيب الرسالة ومتبعتش الكود لحد.»
- New password: subject «كود استرجاع كلمة السر». Text «اكتب الكود ده في صفحة الاسترجاع. صالح 10 دقائق.», «لو مش إنت اللي طلبته،
  سيب الرسالة. كلمة السر زي ما هي، ومحدش يقدر يغيّرها من غير الكود. متبعتوش لحد.»

The words of the bot are in [attempts.md](attempts.md).

## «الخصوصية» (D27)

In the language of that page. Its part about the device gains one sentence, its part about the account is written anew, and
"we send nothing of you" stays true.

> **ما يبقى على جهازك**: … وإن دخلت بحسابك فإننا نحفظ مكان توقفك والدروس التي سمعتها عندنا أيضًا، لتجدها على أجهزتك الأخرى.
> وعند تسجيل الخروج نمسحها من الجهاز.
>
> **لو أنشأت حسابًا**: نحفظ اسمك وبريدك الإلكتروني ومواعيد دخولك وأجهزتك المفتوحة، وكلمة السر مشفّرة بطريقة لا تسمح بقراءتها،
> وما سمعته من الدروس. ونستخدم ملفات تعريف الارتباط (cookies) لتسجيل الدخول والحماية فقط. نرسل إلى بريدك رمز التفعيل ورمز
> استعادة كلمة السر فقط، ولا نرسل إعلانات.
>
> **لو دخلت اختبارًا**: نحفظ إجاباتك ودرجاتك وتعليقات المصحح. يراها المشرفون على الموقع فقط، ومعها اسمك وبريدك، ليصححوا الأسئلة
> المقالية. وإن ربطت حسابك بتليجرام فإننا نحفظ معرّف محادثتك مع البوت، ونرسل إليك نتيجتك هناك، ويمكنك إلغاء الربط متى شئت.
>
> **حذف حسابك**: من صفحة «حسابي» في أي وقت. نحذف فورًا اسمك وبريدك وما سمعته ومحاولاتك ودرجاتك. ويبقى عنوان بريدك مشفّرًا في
> سجل الرسائل حتى 7 أيام، وقد تبقى بياناتك في النسخ الاحتياطية المشفّرة حتى شهرين. والتسجيل الذي لا يكتمل نحذف بياناته خلال 24
> ساعة. وإن أُضيف بريدك يومًا إلى قائمة المشرفين، يبقى في سجل لوحة التحكم ولا يُحذف. الأسئلة التي أرسلتها إلى الشيخ غير
> مرتبطة بحسابك، ولحذفها راسلنا برقم السؤال.

7 days, 24 hours and "two months" come from data-model.md and 009; the page takes the first two from the constants of the
job. 008 adds what stays in the register of awards (`BR-D2`).

## States for the pictures

At 390 and 1440 px, light and dark, in the data set `base`. Questions are «سؤال تجريبي {n}», names invented.

Sign-up empty, with each hint, code, wrong code, done, day over; sign-in with a mistake; reset in three steps and done;
account full, empty, name open, locked, incomplete, Telegram on, off, waiting, deleting; list of exams, empty; the exam's page
signed out, in, refused by each reason; the start; running: each kind, stored, not stored, last minute, elsewhere, submitting,
over; waiting, taken back; graded: passed, failed with and without attempts, with and without review; card in each state.
Panel: list, builder with each kind, missing, changed, each window, preview; attempts; grading empty, waiting, ready, overtaken;
students, one student; dashboard; الخصوصية. Both emails and the messages of the bot as pictures of Mailpit and of a list.
