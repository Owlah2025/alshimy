# Web routes in 004

D-numbers are the design decisions of the spec. Interface words are the artboards' where they are drawn. The others are
proposals of the planner; they go into `lib/strings.ts` and into a list in `review-notes.md` for Ahmed.

| Route | Screen | Artboard |
|---|---|---|
| `/admin/import` | استيراد من يوتيوب | **AdminImport**; D1, D2 |
| `/admin/live` | البث والإعلانات | **Admin** (live tab); D5–D7 |
| `/admin/series`, `/admin/series/[id]` | label, block «يوتيوب», the box over a lesson, the question of the daily check (FR-018) | **AdminContent**; D3, D4 |
| `/admin/items/[id]` | the same box for a lecture | D4 |
| `/admin/settings?tab=channels` | line under «قناة يوتيوب» | **AdminSettings**; D11 |
| `/` | live hero, announcement | **Main**, **HomeDesktop** with `liveNow`; D8–D10 |
| `/privacy` | الخصوصية | **About** pattern; D12 |

009 took «استيراد من يوتيوب» and «البث والإعلانات» out of the menu. This feature removes `opensIn` from `import` and `live` in
`components/layout/navigation.ts`, and its test checks that both pages exist.

## `/admin/import`

1. Title, line, link to the manual way, field, «اعرض الفيديوهات».
2. While YouTube is asked: the button is busy, «بنقرأ القائمة من يوتيوب…», and the field keeps its text.
3. Table (first 10 rows, «اعرض الباقي» shows all) and, beside it, the settings. Nothing is chosen for العلم: the admin has to.
   Name filled with the playlist's; جارية; بدون; sync on.
4. The button names the number: «استورد 24 درس». Off while العلم is empty, with the reason beside it.
5. Done: the drawn banner, with a third sentence when descriptions were left empty: «3 دروس نزلت من غير وصف لأن فيه رقم
   تليفون أو رابط واتساب: 4، 9، 12».

| Warning over the table | Words |
|---|---|
| another channel | «القائمة دي من قناة «{name}»، مش القناة اللي في الإعدادات. اتأكد إنها دروس الشيخ قبل ما تستورد.» |
| videos of another channel | «{n} فيديو من قناة تانية، ومعلّم عليهم في الجدول.» |
| newest first | «أحدث فيديو في أول القائمة. لو الدرس الأول في الآخر، شغّل «ابدأ العد من آخر القائمة».» |
| already here | «القائمة دي مستوردة قبل كده.» with «افتح السلسلة»; no import button |

Reasons in the table: «هيتجاهل: خاص», «هيتجاهل: التضمين مقفول» (drawn); «هيتجاهل: ممسوح», «هيتجاهل: غير مُدرج», «هيتجاهل: لسه
بيتجهّز على يوتيوب», «هيتجاهل: بث لسه مخلصش», «هيتجاهل: متكرر».

| Failure | Words |
|---|---|
| not a playlist | «ده مش رابط قائمة تشغيل. افتح القائمة نفسها على يوتيوب وانسخ رابطها.» |
| mix, liked, watch later | «القائمة دي بتاعة حسابك الشخصي على يوتيوب، ومحدش غيرك يقدر يشوفها.» |
| private, unknown | «القائمة دي خاصة أو مش موجودة. خليها عامة على يوتيوب وجرّب تاني.» |
| over 1,000 | «القائمة فيها {n} فيديو، والحد 1000.» |
| no key | «يوتيوب لسه مش متوصل بالموقع.» |
| limit | «وصلنا للحد اليومي ليوتيوب. جرّب بعد {time}.» |
| no answer | «يوتيوب مردش. مفيش حاجة اتغيرت، جرّب تاني.» |

## Series editor and lesson panel

- **Block «يوتيوب»**: link to the playlist; the switch of AdminImport; «آخر مزامنة: من 12 دقيقة»; «زامن دلوقتي»; the problem in
  one sentence; and, closed at first, «فيديوهات من غير دروس (2)» with title and reason.
- After «زامن دلوقتي»: «نزل درسين جداد» or «مفيش جديد». Busy while it runs.
- Turning the sync off asks nothing: it can be turned on again.
- **Brake**, a box above the lessons in the editor of any series, also one without a playlist: «أكتر من نص دروس السلسلة
  فيديوهاتها مش موجودة. ماخفيناش حاجة. بص عليها على يوتيوب الأول.»; closed at first, the lessons with their numbers; button
  «أيوه، اخفي {n} درس», with the confirmation window of 002. When the number has grown: «العدد زاد وبقى {n}. راجعهم تاني.» When
  they are back: «الفيديوهات رجعت. مفيش حاجة اتخفت.» The series list shows «محتاج مراجعة» all this time,
  without a number.
- **Box over a lesson**

| Reason | Words | Buttons |
|---|---|---|
| `video_gone` | «الفيديو مش موجود على يوتيوب، فالدرس اتخفى.» (draft: «…، راجعه قبل ما تنشر.») | «انشره كده», «خليه صوت بس وانشره» (with sound), «سيبه مخفي» |
| `video_back` | «الفيديو رجع على يوتيوب.» | «انشره تاني», «سيبه مخفي» |
| `not_embeddable` | «صاحب الفيديو قفل تشغيله برّه يوتيوب. الزائر هيلاقي رابط بس.» | «تمام، سيبه» |

- Under the title of an imported lesson that nobody edited: «العنوان والوصف بيتحدّثوا من يوتيوب لحد ما تعدّلهم هنا.»
- Under the video link, after a check: «التضمين متاح · بيشتغل بمشغّل يوتيوب» (002's drawn words), or the reason. While there is
  no answer: 002's line «بيشتغل بمشغّل يوتيوب».

## `/admin/live`

- **Phone**: as drawn, then «الإعلانات». **Desktop** (D5): two columns, 1fr and 420 px, as the settings.
- **Detection card**: «يوتيوب: مفيش بث دلوقتي» / «يوتيوب: فيه بث دلوقتي» with its title / «يوتيوب: مش عارفين» when the last good
  check is old; line «بيتفحص أوتوماتيك كل دقيقة ونص · آخر فحص من 40 ثانية»; «المستهلك النهارده 1,820 من 10,000 وحدة». Asked
  again every 15 seconds while the page is visible.
- **Manual**: four platform buttons, «رابط البث», «عنوان (اختياري)», for Facebook «مشغّل» or «كارت» and the preview, then
  the red button. While one is on: the drawn status with its end time, «أوقف البث». Stopping asks for no confirmation: a
  wrong stop costs one press.
- **Announcements**: list with title, days, state (ظاهر دلوقتي / جاي / خلص), and a form: عنوان, سطر تحته, صورة, كلام الزرار,
  الرابط, من يوم, لحد يوم. Deleting uses the confirmation window.

## The hero

| State | Above | Panel | Below or beside |
|---|---|---|---|
| YouTube, may be embedded | badge | `YouTubeFrame`: drawn panel with «بث مباشر على يوتيوب» and «312 يشاهد الآن», after the press the player | title; «بدأ منذ 14 دقيقة»; desktop: «شاهد على الموقع», «جدول الدروس» |
| YouTube, may not | badge | card with «شاهد على يوتيوب» | the same |
| Facebook as player | badge | `FacebookFrame`: the same panel with «بث مباشر على فيسبوك» | title if there is one |
| card | badge | «{short name} مباشر الآن على تليجرام» («على فيسبوك»; for أخرى without the platform) and a button | |
| announcement | | its picture, 16:9, `object-cover` | title, line, button |

- After the press the number of viewers moves from the panel to the line under the title; nothing covers the player.
- The badge is text with a white dot, not a colour alone. With `prefers-reduced-motion` the dot does not pulse; it is drawn
  still, so it never does.
- A stream without a title shows the badge's words as `<h1>`.
- The announcement's picture has an empty `alt`: its title says what it is. Without a picture, one column.
- **Without JavaScript**: badge, title and a link to the platform; no panel that cannot be pressed.
- **Height**: the panel has its ratio before and after, so the rest of the page moves once, when the state changes. The page
  keeps its place when the visitor has scrolled below the hero (the browser's scroll anchoring; tested in Chromium, and by
  hand in Safari).
- **Focus**: if it was inside a hero that is replaced, it goes to the new `<h1>`. A started player is not replaced.
- «بدأ منذ …» is counted from `started_at` by the browser, and rendered on the server with the server's clock; the first
  render on both sides uses the same time, sent with the page.

## Text of the privacy page

Facts, in the site's formal Arabic. **Ahmed read and accepted it on 2026-12-23 (Q10).** It speaks for the
site, not for the sheikh. Each line was compared with the code on 2026-12-22 and again on 2026-12-23 (T049), and each later
feature that stores something about people (006: questions, 007: students' progress, 008: awards) adds its lines.

> **الخصوصية**
>
> هذه الصفحة توضح ما يحفظه الموقع وما لا يحفظه.
>
> **المشاهدة والاستماع بدون حساب.** لا يحتاج الاستماع أو المشاهدة أو البحث إلى حساب.
>
> **ما يبقى على جهازك.** مكان توقفك في كل درس، والدروس التي سمعتها، وآخر درس في المشغّل، وسرعة التشغيل، واختيارك للوضع
> الفاتح أو الداكن. تُحفظ في متصفحك فقط ولا نحفظها عندنا، ويمكنك مسحها من إعدادات المتصفح.
>
> **لو أنشأت حسابًا.** نحفظ اسمك وبريدك الإلكتروني ومواعيد دخولك، وكلمة المرور مشفّرة بطريقة لا تسمح بقراءتها، ونستخدم ملفات
> تعريف الارتباط (cookies) لتسجيل الدخول والحماية فقط. نرسل إلى بريدك رمز التفعيل ورسالة استعادة كلمة المرور، ولا نرسل إعلانات.
>
> **سجلات الخادم.** نسجّل طلبات الموقع لحمايته ومعرفة الأعطال.
>
> **يوتيوب وفيسبوك.** يستخدم الموقع خدمات YouTube API Services لعرض الدروس والبث المباشر. لا يتصل متصفحك بيوتيوب أو فيسبوك إلا
> بعد الضغط على زر التشغيل، وبعدها تنطبق شروطهما. باستخدامك لمشغّل يوتيوب فأنت توافق على
> [شروط خدمة يوتيوب](https://www.youtube.com/t/terms)، وتوضح
> [سياسة خصوصية جوجل](https://policies.google.com/privacy) ما تجمعه جوجل. ونحن لا نرسل إليهما أي بيانات عنك.
>
> **خدمات نستخدمها.** تمر زيارة الموقع عبر Cloudflare للحماية والسرعة، وتُرسل رسائل البريد عبر Resend.
>
> **للتواصل.** للسؤال عن بياناتك أو طلب حذفها، راسلنا على {contact address}.

`{contact address}` is what `EMAIL_REPLY_TO` says (009: the project's own address, never a person's). `GET /site-settings`
gains `contact_email|null` for it. While it is empty the last line is left out. YouTube's rules want it, so T066 checks that
it is there.

## Pictures

At 390 and 1440 px, light and dark. New states on the data sets of 003, with the fake's titles.

| Phase | Pictures |
|---|---|
| US1 | `/admin/import` empty, preview, done |
| US2, US5 | `/admin/series/[id]` with the block, with a lesson that needs a look; `/admin/series` with the label |
| US3, US4 | `/` live from YouTube, live as a card; `/admin/live` quiet, on |
| US6 | `/` with an announcement; `/admin/live` with the form |
| US7 | the lesson panel with a checked link; a series page with hours |
| US8 | `/privacy`; and all public pages again, because their footer changed |
