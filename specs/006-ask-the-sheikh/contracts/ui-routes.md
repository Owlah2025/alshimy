# Web routes in 006

D-numbers are the design decisions of the spec. Interface words are the artboards' where they are drawn. The others are
proposals of the planner (Q16); they go into `lib/strings.ts` and into a list in `review-notes.md` for Ahmed. None of them
is a religious text, and none is said in the sheikh's name.

| Route | | Artboard |
|---|---|---|
| `/ask` | new; D1–D5 | **Ask** |
| `/ask/track/[token]` | new; D2, D6–D8 | **Track** |
| `/qa` | new; D10 | **QA** |
| `/qa/[address]` | new; D9 | none |
| `/` | card; D11 | **Main**, **HomeDesktop** |
| `/search` | group «سؤال وجواب» | **Search** |
| `/about` | nothing to do: its note appears by itself when `/ask` is open | **About** |
| `/privacy` | D21 | none |
| `/admin` | the dashboard instead of the way to السلاسل والدروس; D17–D19 | **AdminDashboard** |
| `/admin/questions` | new; D12, D16 | **Admin** |
| `/admin/questions/[id]` | new; D13–D16 | **Admin** |
| `/admin/settings?tab=questions` | new tab; D20 | **AdminSettings** |

**Opening the hidden sections** follows `components/layout/README.md`: a page, and `opensIn` taken out in `navigation.ts`
for `qa` (menu, computer, footer), `ask`, `askSection`, the tab `questions`, and `dashboard` and `questions` of the panel.
Lists and tests that hold "not built yet" and turn round: `navigation.test.ts` (two cases), `e2e/layout.spec.ts`
(`unbuiltRoutes`), `e2e/public/about.spec.ts`, `e2e/public/home.spec.ts`, and the comments that say so in the home page, the
search, the settings and the sidebar.

## `/ask`

The page comes from the server with what `GET /ask` says. The form needs JavaScript (human check, form protection); without
it: «الفورم محتاج جافاسكريبت شغّال في المتصفح.»

- Top: heading «اسأل الشيخ», link «الأجوبة». The sheikh's introduction, when there is one, as he wrote it. Then the note of D1.
- Fields in the drawn order. The counter counts what the server counts. A field that is wrong gets its sentence and the focus.
- Similar questions: from 10 characters, 600 ms after the last key, under the field, «أسئلة شبه سؤالك اتجاوب عليها»; each
  opens in a new tab, so that the text is not lost. A failure shows nothing.
- «استلم الرد على» (D5): two choices as drawn. With Telegram: «هتضغط Start في {bot} بعد الإرسال».
- One gold button: «إرسال السؤال», while it runs «بيتبعت…». The box of the human check stands above it, as in 009, only when
  it asks.
- Leaving the page with a text in the form asks first, as in the forms of the panel.

| Case | Words |
|---|---|
| email missing, wrong | «اكتب إيميلك.», «الإيميل ده مش مكتوب صح.» |
| slip in the address | «تقصد {name}@gmail.com؟», pressing it corrects the field. For the common slips of gmail, hotmail, yahoo, outlook and icloud, from a fixed list; it never stops the sending |
| question too short, too long | «اكتب سؤالك في 15 حرف على الأقل.», «السؤال طويل. الحد 1500 حرف.» |
| limit | the drawn card. Its number follows the setting: «سؤال واحد», «سؤالين», «3 أسئلة» … |
| network | «وصل من الشبكة دي أسئلة كتير النهارده. جرّب بكرة أو من نت تاني.» |
| closed | the message of the admins, or «استقبال الأسئلة متوقف مؤقتًا. تقدر تتصفح الأسئلة اللي اتجاوبت.», and «تصفّح سؤال وجواب» |
| connection, server | the sentences of the other forms. The text stays |

After sending, the browser loads `/ask/track/{token}#left=1` anew in the place of the form (`location.replace`): "back" does
not lead to a sent form, and the page has its own headers and no script of Cloudflare (research R4). What stands after `#`
is not sent to anybody.

## `/ask/track/[token]`

- The server sends the frame only, for every token: title «متابعة السؤال», `noindex, nofollow`, no-referrer, no preview
  text. The browser asks for the rest with the token in a header.
- With `#left=`: «سؤالك وصل ✓», and «باقي لك سؤال واحد النهارده» when one is left, «باقي لك سؤالين النهارده» for two, «باقي
  لك {n} أسئلة النهارده» for more; for none nothing. «انسخ الرابط» copies the address without it.
- Code with «انسخ», «انسخ الرابط» / «اتنسخ», «احفظ الرابط ده: هو الطريقة المضمونة تشوف بيها الرد حتى لو الإيميل موصلش.
  الرابط خاص بيك، متبعتوش لحد.»
- Steps «تم الاستلام», «قيد الإجابة», «تمت الإجابة»; for a closed one the last is «اتقفل».
- Telegram (D6): «اربط تليجرام» opens the bot; when the page is seen again, and every 5 seconds for two minutes, it asks
  whether it is connected. Then «تم الربط مع {bot}. الرد هيوصلك هناك.»
- Answer: «رد الشيخ · {date}» as drawn; recording, text, lesson «{title} · من الدقيقة 12:40», in this order. «اتعدّل يوم
  {date}» when it was changed. For a lesson that is gone: «الدرس اللي كان مربوط مش متاح دلوقتي.»
- No answer yet: «لسه مفيش رد. أول ما الرد يجهز هيوصلك على {way}، وهتلاقيه هنا كمان.»

| Case | Words |
|---|---|
| closed, `duplicate` | «السؤال اتقفل: فيه سؤال زيه اتجاوب عليه. دوّر في «سؤال وجواب».» |
| closed, `out_of_scope` | «السؤال اتقفل: خارج الأسئلة اللي بنستقبلها هنا.» |
| closed, `unclear` | «السؤال اتقفل: مش واضح كفاية. تقدر تبعته تاني بتفاصيل أكتر.» |
| delivery failed | «الرد هنا. ماقدرناش نوصّله على {way}.» |
| unknown | «مفيش سؤال بالرابط ده. اتأكد إنك نسخته كله.», and «اسأل الشيخ» |

**The player for answers** (here, in «سؤال وجواب» and in the panel): play or pause, a line that can be moved, both times. A
private recording is fetched whole and played from memory, because Safari asks for pieces of a sound, and the API gives it
as one. Starting it takes the turn from a lesson, also in another tab, through the existing owner and channel of the player
of 003 and 005; it has no memory, no speed and no small player.

## `/qa`, `/qa/[address]`

- As drawn: search, علوم that have answers, list; one item open at a time; the first is open. An item shows question, علم,
  kind of answer and date. Its title is a link to its page.
- Kind: «رد مكتوب», «رد صوتي», «رابط درس», joined with « و».
- The filter is in the address (`?category=`), the search asks from the browser.
- Page: title, علم and date, the longer text if there is one, the answer, «أسئلة قريبة», «اسأل الشيخ». Path for search
  engines: الرئيسية ← سؤال وجواب ← title. Description: the beginning of the written answer, else the title.
- Nothing published: «لسه مفيش أسئلة منشورة.» Nothing found: «مفيش نتيجة. جرّب كلمة تانية.»
- An address that was taken back or never existed: the page "not found".

## Home and search

- Card «اسأل الشيخ» in the place of the artboard, with its words. With a closed intake the button leads to the same page.
  Below it up to three published questions as lines, and «كل الأسئلة»; without any the lines are left out.
- The button keeps to one gold button on each view: it is gold when the hero has none, otherwise navy, as 003 decided for
  the hero.
- Search: placeholder «ابحث في الدروس والسلاسل والأسئلة»; third group «سؤال وجواب», lines as in the artboard.

## Panel: list

- Tabs of D12, each with its number. «النشر» has two parts: «مستنية النشر» and «منشورة».
- Search «دوّر بالرقم أو بكلمة من السؤال», علم. Tab, علم and page stay in the address of the page; the searched words do not
  (FR-039).
- A line: beginning of the question, علم, age, «إيميل» or «تليجرام · مربوط» / «تليجرام · لسه مش مربوط», «{name} بيرد». A
  failed delivery in red: «الرد ما وصلش».
- «اختار» shows boxes; then «قفل {n}» with the reason in a window.
- Below: the switch «استقبال الأسئلة» with «اقفله لو الأسئلة اتراكمت» and the message.

## Panel: a question

From top to bottom on a phone, everything reachable with a thumb:

1. «{code}», age, علم (can be changed), way. The question as plain text. «السائل: {name}» when there is one.
2. «{name} بدأ يرد من 5 دقايق.» when another admin began.
3. Text field «الرد المكتوب (اختياري)», grows with the text. «اتحفظ» after each saving.
4. «سجّل صوت», «اربط بدرس».
5. «الرد ده»: «خاص للسائل» (chosen), «قابل للنشر».
6. «إرسال الرد». Above it what will happen: «هيتبعت على تليجرام» or «هيتبعت بالإيميل».
7. In the menu: «قفل من غير رد», «امسح المسودة», «امسح السؤال نهائيًا».

- A draft is saved two seconds after the last change, and when the page is hidden. Changing nothing makes no draft, so
  looking at a question does not say «قيد الإجابة».
- A conflict: «مشرف تاني عدّل الرد ده أو بعته.» with «شوف اللي عنده»; the own text stays in the field until it is thrown away.
- After sending: «اتبعت الرد على تليجرام.» when it is out, before that «بيتبعت…», and the drawn sentence for the visibility.
  Then «السؤال اللي بعده».

| Recording | Words and buttons |
|---|---|
| asking | «المتصفح بيسألك عن المايك. دوس «سماح».» |
| running | «إيقاف · 0:12» with a level that moves; below «سيب الشاشة مفتوحة.» when it cannot be kept on. From 9:30 «باقي 30 ثانية» |
| stopped at ten minutes | «وقف عند 10 دقايق، وده الحد.» |
| interrupted | «التسجيل وقف عند 2:14. اللي اتسجل محفوظ.» |
| done | «تسجيل صوتي · 2:14», play, «إعادة», «شيله»; meanwhile «بيترفع · 40%», «بيتجهز…», then «جاهز» |
| no sound | «التسجيل مفيهوش صوت. اتأكد من المايك وسجّل تاني.» |
| too long, broken | «التسجيل أطول من 10 دقايق.», «الملف ده مش تسجيل صوت سليم.» |
| refused | «المتصفح مانع المايك. اسمح بيه من إعدادات الموقع، أو اختار ملف.» and «اختار ملف صوت» |
| cannot | «المتصفح ده مبيسجّلش. اختار ملف صوت.» |
| upload stopped | «الرفع وقف.» with «كمّل». Leaving the page asks first |

- «إعادة» with a recording that is there asks first: it takes the place of the old one.
- The level is drawn from the microphone. It is the only way to notice a muted one while speaking.
- «إرسال الرد» waits until the recording is «جاهز» and says so.

**Lesson**: the search of the site inside a panel from below; a result is chosen, then «من الدقيقة» as mm:ss or h:mm:ss,
optional, not after the end of the lesson when its length is known.

**Sent**: the answer, «اتبعت بالإيميل · {date}», or the reason; «ابعته تاني»; «تعديل الرد» with the box «ابعته تاني للسائل».

- «تعديل الرد» opens the sent answer in the same fields, with «عدّل» in the place of «إرسال الرد». **Nothing is saved while the
  admin writes**, and the page says so: «التعديل مبيتحفظش لوحده. السائل لسه شايف الرد القديم لحد ما تدوس «عدّل».» «إلغاء» and
  leaving the page ask first: «تسيب التعديل؟ اللي كتبته هيضيع.»
- «قابل للنشر» cannot be chosen when the answer was sent as «خاص للسائل», and says why: «الرد اتبعت خاص، فمينفعش يتنشر.»
- A recording goes up while the correction is open and belongs to the answer only after «عدّل».
- After «إرسال الرد» was pressed, no draft is saved any more, also not one whose two seconds were running.

| `reason` | Words |
|---|---|
| `network`, `timeout`, `service` | «الخدمة مش بترد.» and, while tries are left, «هنجرّب تاني الساعة {time}.» |
| `email_refused` | «الإيميل ده مش بيستقبل.» |
| `daily_limit` | «وصلنا لحد الإيميلات النهارده. هيتبعت بكرة لوحده.» |
| `chat_gone` | «السائل قفل البوت. اتبعت بالإيميل.» |
| `email_key`, `bot_refused` | «فيه مشكلة في إعدادات الإرسال. كلّم اللي بيبني.» |
| `unclear` | «مش متأكدين إن الرد وصل كله.» |

**Windows**

| | Words | Button |
|---|---|---|
| close | «تقفل السؤال من غير رد؟ السائل هيشوف السبب في صفحة المتابعة.» and the three reasons | «قفل» |
| delete | «تمسح السؤال ده نهائيًا؟ السؤال والرد والتسجيل وبيانات السائل هيتمسحوا، ورابط المتابعة هيقف. مفيش رجوع.» | «امسح نهائيًا» |
| change a published one | the sentence of D15 | «عدّل» |
| take back | «تشيله من الموقع؟ رقمه هيفضل محجوز له لو نشرته تاني.» | «شيله» |

**Publishing** (D16): fields «عنوان السؤال» (empty; it has to be written), «نص السؤال (اختياري)» (empty, with «انقل نص
السائل» that copies the original into it to be shortened), «العلم». The answer beside or above, with its recording. The box
of D16. When something is found: «فيه حاجة ممكن تعرّف السائل:» and the places, each with «شيلها» for title and text, or
«عدّل الرد»; «انشر برضه» only after them. When the asker is forgotten (FR-037) their name can be found no more, and a line above the
box says so: «اسم السائل اتمسح من عندنا، فالموقع مش هينبّهك لو اسمه مكتوب. دوّر عليه بنفسك في العنوان والنص والرد.»

## Panel: dashboard

As drawn, with D17–D19. Cards with zero stay quiet; when all are zero: «مفيش حاجة مستنياك.» The pill of the live state as in
004: «{name} مباشر الآن» or «مفيش بث دلوقتي · الرئيسية بتعرض «{title}»». «الأرقام بتتحدّث كل 5 دقايق» and it does, only
while the page is seen. When no answer came for ten minutes: «الأرقام دي من {time}، ومش عارفين نحدّثها دلوقتي.»

Under each number stands why: «أقدم سؤال من يومين», «محتاجة حد يراجعها», «افتح السؤال وشوف السبب», and for the lessons «فيديو فشل
تجهيزه», «فيديو اتغيّر على يوتيوب» and «سلسلة فيديوهاتها مش موجودة». The card of the lessons leads to the lesson whose film failed when that
is all, else to the list.

| Service | Good | Else |
|---|---|---|
| «مزامنة يوتيوب» | «شغالة · المستهلك النهارده 1,820 من 10,000» | the sentences of 004 |
| «الإيميلات» | «84 من 100 النهارده» | from 80 «قربت على الحد»; «وصلنا للحد. {n} ردود هتتبعت بكرة.» |
| «بوت تليجرام» | «شغال» | «مش بيرد من {time}»; «مش متوصل» |
| «التخزين» | «86 جيجا · حوالي 1.14 دولار الشهر ده · من غير النسخ الاحتياطية» | «آخر حساب من {days} أيام» |
| «تجهيز الفيديو» | «شغال · 1 بيتجهز» | «1 فيديو فشل» with the way to it |
| «النسخة الاحتياطية» | «آخر نسخة النهارده 3:00» | «آخر نسخة من {days} أيام» in red after 26 hours |

Sentences for «آخر النشاط», without names of askers and without words of a question: «سؤال جديد», «{admin} رد على سؤال»,
«{admin} نشر رد في «سؤال وجواب»», «{admin} نشر «{title}»», «درس جديد من يوتيوب: «{title}»», «فيديو «{title}» فشل تجهيزه» and
those of the other kinds. The artboard shows the text of a new question there; it is left out, because the board stays open
on screens.

## Settings, tab «الأسئلة»

As drawn, with D20. Under «بوت تليجرام»: its state from `service_checks`; without a bot the box cannot be ticked, «البوت لسه
مش متوصل.» Connected: «متوصل · بيبعت الردود للي ضغط Start», as drawn under القنوات. Silent: «البوت مش بيرد دلوقتي. الرد اللي
ميوصلش عليه بيروح بالإيميل.»

## «الخصوصية» (D21)

In the language of that page. Two sentences there are not true any more with this feature and change: «لا يحتاج الاستماع أو
المشاهدة أو البحث إلى حساب.» gains «ولا إرسال سؤال», and the services gain Telegram.

> **لو سألت الشيخ**: نحفظ سؤالك وبريدك الإلكتروني، واسمك إن كتبته، ومعرّف محادثتك مع البوت إن اخترت تليجرام، لنوصّل إليك
> الرد فقط. لا يظهر أي منها لزوار الموقع. نحذف البريد والاسم ومعرّف المحادثة بعد 180 يومًا من الرد أو إغلاق السؤال، ويبقى
> السؤال والرد بدونها. وما دام سؤالك ينتظر الرد فإننا نحتفظ بها، لأن الرد لا يصل إليك بدونها. وقد تبقى في النسخ الاحتياطية
> المشفّرة حتى شهرين بعد الحذف. قد ننشر السؤال بعد إعادة صياغته، والرد عليه، دون ما يدل عليك. ولا نحفظ ما تكتبه قبل أن تضغط
> «إرسال السؤال». ولنعرف عدد أسئلة اليوم نحتفظ ليومين ببصمة لا تُقرأ من بريدك ومن عنوان اتصالك. لطلب حذف سؤالك، راسلنا برقمه.
>
> **خدمات نستخدمها**: … وتُرسل رسائل البريد عبر Resend، وهي تحتفظ بنسخة من الرسالة 30 يومًا، والردود على تليجرام عبر
> Telegram، وتنطبق عليها شروطه.
>
> **الأعداد**: نعدّ مرات تشغيل كل درس دون أن نسجّل من شغّله.

180, "two months" and 30 come from Q1, 009 and research R12; the page takes the first from the same constant as the job.

## States for the pictures

At 390 and 1440 px, light and dark, in the data set `public` or `base`: form empty, with similar questions, with mistakes,
limit, closed; tracking sent, connected, not connected, answered with all three, closed, failed, unknown; list and page of
سؤال وجواب, empty; home with and without questions; search with the group; panel: list of each tab, choosing, question
empty, drafting, each state of the recording, sent, failed, publishing, findings; dashboard full, quiet, with faults; the
tab; الخصوصية. The email and the messages of the bot as pictures of Mailpit and of a list.
