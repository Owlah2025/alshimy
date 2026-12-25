# Web routes in 005

D-numbers are the design decisions of the spec. No page is new and none leaves its place in the menu. Interface words are
the artboards' where they are drawn, without "R2". The others are proposals of the planner (Q5, Q13); they go into
`lib/strings.ts` and into a list in `review-notes.md` for Ahmed.

| Route | What changes | Artboard |
|---|---|---|
| `/series/[slug]/[number]`, `/lectures/[slug]` | the video panel for our film; D1–D6 | **Lesson**, **LessonDesktop** |
| `/admin/series/[id]` | table and lesson panel; D7–D16 | **AdminContent** |
| `/admin/series?tab=items`, `/admin/items/new`, `/admin/items/[id]` | the same panel and badges; D17 | **AdminContent** |
| `/admin/*` | the line at the bottom; D18 | none |
| `/privacy` | one sentence; D19 | none |

## Lesson, before the press (D1)

The panel as it is: navy, gold button, length. The caption is «مشغّل الموقع». No link to YouTube under it. Nothing is loaded
(FR-030). The button's name for screen readers stays «شغّل الفيديو».

## Lesson, playing (D2–D6)

From top to bottom, on phones and on computers:

1. The picture, 16:9, in the same box with the same corners. An upright film stands in the middle of it. Pressing it plays
   or pauses.
2. The control panel of «صوت فقط», joined to it: seek bar, both times, «رجوع 15 ثانية», play, «تقديم 15 ثانية». Under them,
   in one row: speed, quality, full screen.
3. Between bar and buttons, when it applies: «هنكمّل من 12:30 · من الأول».
4. At the end: «الدرس التالي», as in the sound panel. It does not start by itself.
5. The line of D6, small, only with sound: «هتقفل الشاشة؟ اختار «صوت فقط» والدرس يكمّل.»

| Part | Words |
|---|---|
| Quality, closed | «الجودة: تلقائي», «الجودة: 720», «الجودة: 480» |
| Its three lines | «تلقائي», «عالية · 720», «أقل · 480 · بيوفّر نت» |
| Full screen | «ملء الشاشة» |
| Waiting | the ring of the sound panel around the button; a screen reader hears «بيحمّل…» |
| Failure | «الفيديو مش راضي يشتغل. اتأكد من النت.» with «حاول تاني» |
| A browser that cannot play it | «المتصفح ده مش بيشغّل الفيديو. تقدر تسمع الدرس من «صوت فقط».»; without sound only the first sentence |
| No JavaScript | the sound, as today; without sound «الفيديو محتاج جافاسكريبت شغّال في المتصفح.» |

- **Quality** is a list of choices with one chosen: arrows move, Escape closes, the focus goes back to the button. With one
  level the button is not there.
- **Keys** on the panel: space plays, arrows move 15 seconds, F is full screen. They work only while the focus is in the
  panel, so that they take nothing from a page reader.
- The order of the buttons follows the sound panel; back and forward do not turn round in Arabic, as decided there.
- «صوت فقط» while the film plays: the tab changes, the sound begins at the same place, the focus stays on the tab (FR-028).
  Back to «فيديو»: the panel before the press, with «هنكمّل من …» after it.
- The list of a series and its dots know no difference between watching and listening (Q11).

## Lesson panel in the admin area (D7–D14, D16)

**Source**: «يوتيوب», «فيديو مرفوع», «بدون فيديو».

- The panel opens on «فيديو مرفوع» when the lesson has our film or one on its way, otherwise on the saved source.
- **Choosing «فيديو مرفوع» only opens the box.** It is no edit: nothing about the video goes out with «حفظ الدرس», and
  leaving the page asks nothing because of it. Today's form would send the new source with every save and be refused.
- Choosing another source while a film is on its way changes what visitors see now, as today, and leaves the film alone. A
  line says so: «فيه فيديو مرفوع في الطريق، وهياخد المكان ده لما يجهز.» Whoever does not want that presses «شيل» in the box.
- «يوتيوب» or «بدون فيديو» instead of our film goes out with the film that the page showed (http-api.md).

**Under «فيديو مرفوع»**, one box with the file's name and size at the top:

| State | Words | Buttons |
|---|---|---|
| new lesson | «احفظ الدرس الأول، وبعدها ارفع الفيديو.» | — |
| empty | «اسحب ملف الفيديو هنا أو اختاره. MP4 أو MOV، لحد 4 جيجا و4 ساعات.» | «اختار ملف» |
| waiting to be sent, another one first | «هيترفع بعد «{name}».» | «إلغاء الرفع» |
| sending | bar, «بيترفع · 42%», «تقدر تكمّل شغلك في لوحة التحكم. متقفلش المتصفح لحد ما الرفع يخلص.» | «وقّف», «إلغاء الرفع» |
| stopped, same browser | «الرفع واقف عند 42%. اللي اترفع محفوظ.» | «كمّل الرفع», «إلغاء الرفع» |
| stopped, file not at hand | «الرفع واقف. اختار نفس الملف «{name}» عشان يكمّل من مكانه. محفوظ لحد يوم {date}.» | «اختار الملف», «إلغاء الرفع» |
| another admin's | «{name} بيترفع من مشرف تاني.» | «شيل» |
| another admin began a newer one meanwhile | «مشرف تاني رفع فيديو للدرس ده بعدك، فالرفع بتاعك وقف.», then the state of the newer one | — |
| being checked | «اترفع. بنتأكد من الملف…» and «تقدر تقفل المتصفح.» | «شيل» |
| waiting | «مستني دوره · قبله 2», or «مستني دوره · هو اللي عليه الدور» | «شيل» |
| being prepared | bar, «جاري تجهيزه للتشغيل بجودتين · 64% · بعدها هيتعمل منه ملف صوت تلقائي» | «شيل» |
| ready | «جاهز · 48:12 · بيشتغل بمشغّل الموقع · اتعمل منه ملف صوت تلقائي» | «شغّل الفيديو», «استبدال», «شيل» |
| ready, no sound in it | «جاهز · 48:12 · الفيديو من غير صوت، فمفيش ملف صوت.» | the same |
| ready, no sound in it, and the lesson is published or was published before (D20) | «الفيديو جاهز، بس مفيهوش صوت خالص. الزائر لسه بيشوف الفيديو القديم.» and «لو ده مش مقصود، راجع الملف وارفعه تاني بالصوت.» | «شغّل الفيديو», «حطّه في الدرس», «ارفع ملف تاني», «شيل» |
| failed | «التحويل فشل: {reason}» | «أعد المحاولة» when it can help, «ارفع ملف تاني», «شيل» |

- Under a film on its way, while the lesson shows something else (D13): «الزائر لسه بيشوف فيديو يوتيوب لحد ما ده يجهز.» or
  «الزائر لسه بيشوف الفيديو القديم لحد ما ده يجهز.»; when it shows nothing: «الدرس مش هينفع يتنشر قبل ما الفيديو يجهز.»
- Under a ready film: «الملف الأصلي هيتمسح من عندنا يوم 23 يناير. احتفظ بنسختك.», later «الملف الأصلي اتمسح يوم 23 يناير.»
  With Q2 answered "keep", the line is not there.
- **«شغّل الفيديو»** under a ready film plays it in the box, whatever the state of the lesson, so that somebody can look at
  it before it is published (Q7). It is the small player of Gradex's review screen, with the browser's own buttons; it
  remembers nothing.
- **A film without any sound on a published or hidden lesson** waits for an answer. «حطّه في الدرس» is that answer: it acts
  at once and asks nothing more, and the box then says «جاهز» with the words for a film without sound. When the lesson shows
  YouTube, the second sentence is «الزائر لسه بيشوف فيديو يوتيوب.»; when it has only sound, «الدرس لسه صوت بس.»; on a hidden
  lesson, «الدرس لسه زي ما هو.» On a lesson that was never published nobody is asked, because an admin looks at it before it is published for the
  first time: the box says «الفيديو من غير صوت».
- **«شيل»** under a ready film chooses «بدون فيديو». It goes out with «حفظ الدرس» and asks first (below), as «شيل» of the
  sound file does. Under a film on its way it acts at once, after its own window. **Under a film without sound that waits
  for an answer (D20) it does the same**: that film is not the lesson's video yet, so only the waiting film goes, the choice
  of the source does not change, and the lesson keeps what it shows.
- A film with less than 480 lines, or one level: «بجودة واحدة» instead of «بجودتين».
- «حفظ الدرس» works in every state. «استنى لحد ما الملف يخلص» stays for sound and PDFs only.
- A state that changes while the form is open is announced once, politely, and changes no field. The percentage is not
  announced.

**Reasons**

| Reason | Words | Again |
|---|---|---|
| `NOT_A_VIDEO`, `FORMAT` | «الملف مش فيديو سليم.» | no |
| `BYTES_DIFFER` | «الملف اللي وصل مش زي اللي اخترته.» | no |
| `NO_PICTURE` | «الملف ده صوت بس. ارفعه في «ملف الصوت».» | no |
| `SOUND` | «الفيديو فيه صوت، بس الموقع مقدرش يقراه. صدّره تاني والصوت بصيغة AAC وارفعه.» | no |
| `TOO_LONG` | «الفيديو أطول من 4 ساعات. قسّمه على درسين.» | no |
| `TOO_BIG` | «مقاس الصورة أكبر من 4K.» | no |
| `TOO_SLOW` | «الفيديو أتقل من اللي السيرفر يقدر يجهّزه. صدّره بجودة 1080 وارفعه تاني.» | no |
| `UPLOAD_EXPIRED` | «الرفع فضل واقف أسبوع فاتمسح. ارفعه من الأول.» | no |
| `INTERRUPTED` | «التجهيز اتقطع 3 مرات.» | yes |
| `STORAGE` | «مقدرناش نقرا الملف من التخزين.» | yes |
| `STALLED` | «التجهيز وقف في النص.» | yes |
| `FAILED` | «حصل عطل في التجهيز.» | when the answer says `retryable` |

Before anything is sent: «نوع الملف ده مش مقبول هنا.», «الفيديو أكبر من 4 جيجا.», «الملف فاضي.», «الملف مش فيديو سليم.» For
`OWN_VIDEO_NOT_READY`, which the page never causes: «ارفع ملف الفيديو الأول.»

**Sound** (D16): without a file by hand the field shows «مستخرج تلقائي من الفيديو» with a button «اسمعه», which plays it
there with the browser's own buttons and loads nothing before the press, and «استبدال». Not a link: the file carries a
download name, and a browser would save it. While the film is on its way «هيتعمل بعد المعالجة», after a failure «مفيش لسه»,
as drawn. With a file by hand: as today, and after «شيل» the automatic one is back, with «رجع الصوت المستخرج من الفيديو.»

**Windows before something is lost** (D14), in the window of 002:

| Press | Title | Text | Button |
|---|---|---|---|
| «استبدال» | «تستبدل الفيديو؟» | «الفيديو الحالي هيفضل شغّال لحد ما الجديد يجهز، وبعدها هيتمسح هو وصوته خلال 30 يوم.» | «اختار ملف» |
| save with «يوتيوب» instead of our film | «ترجّع الدرس ليوتيوب؟» | «الفيديو المرفوع هيتشال من الدرس، ومعاه الصوت المستخرج منه، وهيتمسح بعد 30 يوم. لو احتجته تاني هترفعه من جديد.» With a file by hand, the words about sound are left out | «رجّعه ليوتيوب» |
| save with «بدون فيديو» | «تشيل الفيديو؟» | the same text | «شيل الفيديو» |
| «إلغاء الرفع», «شيل» on its way or while it waits for an answer (D20) | «تلغي الفيديو ده؟» | «اللي اترفع هيتمسح.» | «إلغاء الفيديو» |
| «خروج من كل الأجهزة» in الإعدادات, while something is being sent | as today | one sentence more: «وفيه فيديو لسه بيترفع هيقف. اللي اترفع منه محفوظ أسبوع، وتكمّله لما تدخل تاني.» | as today |

The other button says «إلغاء», and «رجوع» in «تلغي الفيديو ده؟», where «إلغاء» would read like the first one (Ahmed, 2026-12-25).

A published lesson that would be left without video and sound: the refusal of today (`BR-C3`), before the window.

## Tables (D15–D17)

| State | Badge | Colour, as drawn |
|---|---|---|
| ready | «مرفوع · جاهز» | green |
| being prepared | «مرفوع · 64%» | blue |
| sending, checked, waiting | «بيترفع», «بنتأكد منه», «مستني دوره» | blue |
| stopped | «الرفع واقف» | amber, the badge «محتاج مراجعة» of 004 |
| ready without sound, waits for an answer | «مرفوع · من غير صوت» | amber, the same |
| failed | «مرفوع · فشل» | red |

- A lesson that still shows YouTube while a film is on its way has both badges: «يوتيوب» and the one of the film.
- Column «الصوت»: «مستخرج تلقائي من الفيديو», «هيتعمل بعد المعالجة», or the file's name with «(مرفوع)» as today.
- The tables ask `GET /admin/video-uploads` every 10 seconds while a film of the page is on its way and the page is in
  front, and otherwise not at all. A film that failed or waits for an answer changes only by a press and is no reason to
  ask. When a film leaves the answer, the page reads that lesson again and puts it into its row.
- **A panel that is open meanwhile** takes over the film, its state and the sound. The saved source it compares with becomes
  our film. Source and link count as one: when the admin has touched neither, both follow; whoever changed one of them keeps
  «يوتيوب» with their link as an edit, and gets the window of D14. Every other field stays as typed. The panel keeps the
  version it has, so a change by another admin in between is still a conflict, as in the form of the series; the version
  moves on only with what this panel does itself: save, change of state, swapping two numbers, and 004's decision about a
  video.

## The line at the bottom of the admin area (D18)

One line over the page's end, on phones above the browser's own bar: name, thin bar, «بيترفع · 42%» or «الرفع واقف»; «وقّف»
or «كمّل»; «افتح الدرس». With several files: «1 من 3». It is there only while this browser is sending something, and for
five seconds after the last byte: «اترفع. تجهيزه هيكمّل لوحده.» It covers no button: the page gets its height as space.

Closing or reloading the browser while bytes are on their way asks first, as today; never while a film is only being
prepared. Two ways leave the admin area without closing anything: «عرض الموقع» opens in a new tab while something is being
sent, and the window of «خروج من كل الأجهزة», the only way out of the account in the admin area, says that the upload stops.

## Text for «الخصوصية» (D19)

In «ما يبقى على جهازك»: after «وسرعة التشغيل» come the words «وجودة الفيديو». Nothing else is stored about a visitor, and
nothing about watching is sent to the server.

## States for the pictures

At 390 and 1440 px, light and dark, beside the artboards. Each with data from the seed or with an answer that the test
gives, as 004 does; the film is stopped at a fixed second, so that two runs are the same byte for byte.

- Lesson: before the press; playing with sound; resume line; quality open; failure; end with the next lesson; film without
  sound; upright film.
- Lesson panel: each row of the first table; both lines under a film; the windows.
- Tables: one lesson for each badge.
- The line at the bottom: sending, stopped, 1 of 3, finished.
- «الخصوصية».

**Accepted pictures that change** because «رفع على R2» and its note «رفع الفيديو في مرحلة لاحقة.» go:
`admin-series-one-lesson-4`, and probably `admin-items-one`, `admin-series-link-check`, `admin-series-video-gone`,
`admin-series-missing`. T055 lists what really changed.
