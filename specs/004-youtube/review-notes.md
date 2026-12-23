# Review notes: 004 YouTube

Builder notes for the reviewer. The builder does not approve this slice.

Commit range: `6ce6613..004-youtube`. The branch stands on `65d07cf`, the head of 003,
which is in `main` since `c9813ed` (2026-12-23, the same files).

## Before any code (T001)

Compared on 2026-12-23 with `d7dc083`, the commit the plan was written against.

- 003 changed eight small code files since then: tests, a label, a border. A1–A16 of the spec hold, and no document of this
  feature had to change because of them.
- **A15 did not hold at first**: 009 was built on a branch of its own (PR 5) and not merged. The work started anyway, as Ahmed's
  brief for this feature asks: 009 first, then 004, without waiting for a merge. T050 and T051, which change files of 009, came
  last, after 009 was under this branch.
- The next migration number is `0004`. 009 has no migration.
- The accepted pictures are those of 003. The pictures of 009 come with its rebase.

## Choices made while building

Each took the simplest way that fits the documents. None changes a `[DECIDED]` rule.

1. **The fake has five commands more** than the plan listed: `clear`, `create_playlist`, `set_playlist`, `delete_playlist` and
   `work`. The tests of the sync need them. They are in [contracts/youtube.md](contracts/youtube.md).
2. **`YOUTUBE_API_BASE_URL` is refused outside development** unless it is Google's own address, in staging as well as in
   production. Shorter intervals than the documented ones are for development only.
3. **The client hides its key from `fmt`.** `%+v` of a struct prints the fields of an unexported secret without asking its
   redaction. A test found it; `Client` has its own `String` and `GoString`.
4. **When YouTube says that the day is used up**, the counter of that day is raised to 10,000. That one number stops the syncs
   and the admins' questions, and a new day starts from 0 without a second switch.
5. **A lesson that an admin makes has `locally_edited = true` from the start.** The daily check then never replaces its title,
   as `data-model.md` says for the lessons that exist.

6. **A stream is "live" before it is "processing"** in the reasons of FR-003. YouTube has not processed a running stream either,
   so the other order would tell the admin the wrong reason.
7. **An import never fails because of its address name.** Two imports with one title at the same moment take two names. The form
   has no field for the name, so an error about it could not be corrected.
8. **`YOUTUBE_LIMIT_REACHED` says in `Retry-After` when the next day of YouTube begins.** `PLAYLIST_TOO_LONG` carries `count`,
   `PLAYLIST_ALREADY_IMPORTED` carries `series_id`.
9. **Search and the YouTube routes share one limiter** (one Redis connection), with policies of their own.
10. **After an import the list and the settings go away**, and the field is empty. The artboard draws the banner over the old
    list, but its button would offer the same import again.
11. **A length of an hour or more is «1:12 س»**, a shorter one «47 د». The artboard writes «61 د».
12. **A playlist that is a series already** shows its list and the link «افتح السلسلة», and no settings (contracts/ui-routes.md).
13. **The end-to-end tests ask the fake** (`cmd/youtube-fixture`), which the global setup builds and starts on a free port of the
    run. CI needs no new step for it.
14. **«زامن دلوقتي» needs the sync to be on.** For a series with the sync off, or without a playlist, the route answers 422 on
    `sync_enabled`. Turning it on makes the series due at once.
15. **An empty playlist that had lessons** is the problem `unavailable`, not `playlist_gone`: the playlist is there, and the
    reading is not believed.
16. **A sync that was stopped** (the worker shuts down, the admin leaves the page) writes no problem. Its claim ends after two
    minutes, and until then «زامن دلوقتي» answers `SYNC_RUNNING`.
17. **A failure of YouTube is one log line** `youtube_failure`: a warning when a later try can repair it, an error when somebody
    has to act. A refused key, and a day without units left, are written once an hour for all loops together.
18. **Without a key a due series gets the problem `key_refused`**, so its editor says why nothing arrives. No call is made. The
    daily check rests without a key, and deletes what has become older than 30 days (FR-036).
19. **The block «يوتيوب» stands above the form of the series**, not under it, where it would be a page further down. It has its
    own requests, so turning the sync does not save the form, and keeps what was typed there.
20. **After «زامن دلوقتي» the page takes the lessons and the block from the server, and keeps the version it had read.** If
    another admin changed the series in the meantime, saving the form is still an `EDIT_CONFLICT`.
21. **A third data set for the pictures**, `ALSHIMY_E2E_SEED=youtube`: the base data and an imported series with fixed times.
    An imported series in the base data would have changed pictures that Ahmed has accepted.
22. **The daily check marks a video as gone in its own table now**; hiding its lessons comes with T040.
23. **A channel that YouTube does not know is asked for again once an hour**, a known one once a day.
24. **The same YouTube stream started by hand and found by itself is one stream**: its id is made of the platform and the address.
    A visitor who watches it keeps the player when the one takes over from the other. YouTube's own title, start and viewers
    are used where they are known.
25. **`WRONG_PLATFORM` is the one answer for every link that does not fit**, also for a YouTube link that is no video.
26. **The "limits" of T035** are the lengths of the fields, one stream at a time and six hours. There is no limit per minute, as
    for the other changes of an admin.
27. **Stopping answers with the whole screen**, so the page shows at once what the site shows now.
28. **`fb.watch` has no player.** The server opens no link that a person pasted, so it cannot learn the real address. With
    «مشغّل» the form says so; with «كارت» it is taken. T003 compared the frame with Facebook's own code (research R11).
29. **A detected stream leaves the site at once when the link of the settings changes**: it belongs to another channel.
30. **An open front page asks `/live` without a cookie**, and `/live` answers everyone the same.
31. **«رجوع» to the front page asks at once when its answer is older than 30 seconds.** Next.js shows such a page as it was.
32. **While a stream is on, the live screen shows it in place of the form**, with its link and who started it. The artboard keeps
    the form beside «أوقف البث», where a new link would do nothing.
33. **Without a stream's title, a card says the sentence of `BR-L4` as its title** and «بث مباشر على …» on the panel. With a title
    the sentence is on the panel. It is never there twice.
34. **The link «افتح على يوتيوب» stays under the panel**, as in a lesson (003), for a player that does not work somewhere.
35. **The pictures of a stream are answered by the test** and not by the API, so none waits for the worker, and no stream of one
    picture shows in the next.

36. **The brake counts from the first look** (research R7), so the question can be there before a second look. Nothing is hidden
    either way; when the videos are back at the next look, it goes by itself.
37. **"Back" needs a look.** A lesson out of the trash has no row in `youtube_videos` until the check has asked. Until then its
    mark stays, instead of saying that the video came back. "Back" also means that no look misses the video, not only that it
    is not gone: with one of the two still missing it, nothing is said.
38. **A confirmation hides what is missing in this series only.** The same video in another series, or in a lecture, is looked at
    by the check right after, with that series' own brake.
39. **A mark does not change the `version`** of a lesson, hiding does. An admin with the form open gets a conflict only when
    something changed that the form shows.
40. **Between two looks**: ten minutes for the sync and an hour for the daily check, as decided. Only when `SYNC_INTERVAL` is
    shorter than ten minutes, which `internal/config` accepts in development alone, they shrink with it. So the browser tests
    see a video disappear without waiting an hour.
41. **An empty answer of the daily check** looks like videos that are gone, because YouTube leaves out what it does not show.
    Series of four and more have the brake. A lecture and a shorter series were protected by the two looks an hour apart alone;
    since the review of the build there is also a limit for one day (the section "The two notes of the build's review").
42. **`video-review` for a draft**: «سيبه مسودة» instead of «سيبه مخفي», and «انشره» instead of «انشره تاني». «تمام، سيبه» sends
    `publish` for a published lesson and `keep_hidden` for a draft, so its state stays. Publishing without video and sound is
    refused, as everywhere.
43. **The label is also in the table of a series and in «مواد مفردة»** (FR-017): without it nobody would find the lesson, or a
    lecture that the site has hidden.
44. **`NO_PLAYABLE_MEDIA` is 422**, as 002 made it. The table in contracts/http-api.md said 409.
45. **«زامن دلوقتي» also says how many lessons it hid.** «مفيش جديد» alone would be wrong then.
46. **The data set `youtube`** has a lesson for each of the three marks and a series with the question over its lessons, for the
    pictures. Its times are fixed, and the worker of the run finds nothing to do in it.
47. **The check of a link calls an unlisted video playable.** An import leaves such a video out, but here an admin chose it and it
    plays. A private video and one that is not there look the same to us, so one sentence covers both.
48. **A link that was saved before is not asked about when the panel opens.** It costs a unit each time, and the daily check knows
    the answer already.
49. **The seed marks its made-up videos as looked at.** The fake YouTube does not know them, so the daily check of the test run
    would call them missing and hide their lessons in the middle of other tests.
50. **The page has the server's clock only while there is a stream.** Every front page had it in milliseconds, so no two answers
    were the same, and 003's test that a public page is the same for everyone failed. The test is as it was. A stream that begins
    on an open page takes the clock from the answer's own `Date`.
51. **Announcements stand in the order of their first day**, newest first, with the one of a later date on top. That is also the
    order in which one is chosen, so the list explains itself.
52. **An address of this site is stored as its path.** Admins copy it from the browser; as a full address it would open a new tab
    and show the arrow of another site.
53. **A link with a space, a tab, a line break or `\` in it is refused**, because browsers read some of these as another site.
54. **An announcement that another one covers says so** in the list, instead of «ظاهر دلوقتي», which would be untrue.
55. **The announcements of the data set `youtube`** run until 2099: the API compares their days with the real clock.

56. **The text of «الخصوصية» was compared with the code (T049), and four things in it were changed.** Ahmed accepted
    it on 2026-12-23 as it is now (Q10):
    - «رمز استعادة كلمة المرور» is «رسالة استعادة كلمة المرور»: PRD §4.15 decides on a code, and the mail of today still has a
      link. This is true of both.
    - «ومواعيد دخولك» is new: the times of signing in are stored (`sessions`, `identity_security_events`).
    - «وآخر درس في المشغّل» is new: the small player remembers it on the device.
    - «ولا تُرسل إلينا» is «ولا نحفظها عندنا»: a returning browser asks the site for the lesson that the small player held.

    The rest is as proposed and true: search and players work without an account; the only cookies are of signing in; the API's
    log has the kind of page, the answer and the time, and no address of a visitor; no page asks YouTube or Facebook before the
    press; mail goes through Resend. The line about Cloudflare is true once 009 is online.
57. **The address on that page is not in `SiteConfig`**, which every page sends to the browser: only «الخصوصية» has it. The API now
    also refuses to start with an `EMAIL_REPLY_TO` that is no address, although it sends no mail itself.

58. **A day with 20 series of 200 videos uses 2,690 units for syncs and checks and 1,920 for the live check, 4,610 together**
    (SC-006, `TestADayOfSyncs`, `TestADayOfLiveChecks`); the plan said 4,600. The place is tight: a playlist's 201st video needs
    one more unit in each sync, so ten ongoing series of 201 videos would use 5,090, and that day's last syncs would wait for
    the next day. Nothing is lost then, and plan.md names the first thing to change, 60 minutes for ongoing series.
59. **Without YouTube** (`frontend/e2e/public/without-youtube.spec.ts`): every public page is as before, and none asks another
    host before the press. The same file looks for the key in the logs, in the answers, also the failed ones, and in every built
    file. The whole public suite, without the two files that need the fake, also ran once with no YouTube to reach at all.
60. **`search.spec.ts` (003) read the answers from the browser**, which now and then never handed one over, once in about fifteen
    searches here. The test now reads them on their way to the page. What it expects is unchanged.
61. **Lighthouse also measures `/` with a live stream**, with 003's limits. Chrome does not start for Lighthouse in the container
    used here, so CI's numbers count.

## The two open notes of 003's last review

Both are in a commit of their own.

- The comparison of the signed-in with the signed-out page split the page's data on new lines. Next.js writes a text of 1,024
  characters or more by its length, with no new line after it, so the row behind it kept its number. `frontend/src/lib/api/e2e-page-data.ts`
  reads the rows by their format. It also puts together an Arabic letter that Next.js cuts between two scripts, and refuses data
  that it does not understand, so such a page fails the test. Nothing is compared less strictly than before.
- 003's `review-notes.md` had two choices numbered 61; the second is 62.

## The two notes of the build's review

The reviewer approved the build on `a739c47` with two notes. Ahmed asked for both on 2026-12-23, in a pull request of their own.

**1. A limit for one day of the daily check: three** (FR-018; research R7 has the rule and the reason for the number).

- The new test `TestWrongAnswerCannotEmptyTheSitePartByPart` lets the fake answer 200 with nothing in it for 36 hours, while twelve
  lectures have their looks two hours apart. Counting only what is missing at one moment hid them one after another. Counting what
  the day has hidden stops at three.
- The same test showed a second mistake: when YouTube was right again, the last three that waited for their next look were hidden
  because of the old one. So the check hides only what it has just looked at. For the brake of a series this is new too: when an
  admin solves it by hand, what only the daily check misses is hidden after its next look (six hours at most) and not at once.
  `TestBrakeEndsWhenTheAdminSolvesIt` says so now.
- Two tests hid more than three lessons by the daily check, and now have the question instead: 10 of 20 in `TestBrake`, and four
  kinds together in `TestDailyCheckHidesLessonsOfVideosThatAreGone`, which now has three. The four together are in the new tests.
- The limit is the daily check's, as Ahmed was asked. When an admin takes videos out of a playlist, the sync hides their lessons
  as before, up to half of the series.
- A lesson with an old missing video that an admin publishes again can bring the question although it is the only one. That is the
  safe side.
- The question is a new part of a screen, over the tabs «سلاسل» and «مواد مفردة». Ahmed accepted it with its words on 2026-12-23, from
  CI's pictures of `4a07c2c`, which are now the baselines `admin-series-unfound`.

**2. `0004` down and then up** (data-model.md, "Down and then up"). The up makes the sync of an imported series due again. That alone
would have made something worse: the memory of the playlist is gone, so the next sync would have published the lessons again that an
admin had deleted or given another video. So the first reading without a memory only remembers.
`TestSyncGoesOnAfterTheMigrationWasTakenBack` runs both files on a site with imported series. `0004` itself is changed, because no
server has run it. **A database on a laptop that has run it already** has to be made again, or taken down with the old files first.

## Product documents (T004, T005)

Ahmed answered Q1–Q14 on 2026-12-23 (T062). `BR-Y4` (Q1), the line of `BR-Y3` about where the flags are shown (Q13) and PRD §4.16
(Q10) say exactly what he was asked, so they are `[DECIDED]` now. The rest of `BR-Y3` and `BR-L7` stay `[PROPOSAL]`: his answers
to Q6 and Q7 are in spec.md, and he was not asked about their other parts.

## Interface words

For Ahmed to read. Words of the artboards and of `contracts/ui-routes.md` are not repeated.

**`/admin/import`** (T018), all in `lib/strings.ts`, section `playlist`, and `content.errors`:

| Where | Words |
|---|---|
| under the numbers' switch | «آخر فيديو في القائمة يبقى الدرس الأول» |
| nothing in the list can be imported | «مفيش فيديو ينفع يتستورد من القائمة دي.» beside it, «القائمة دي مفيهاش ولا فيديو ينفع يتستورد.» as the answer |
| in the list | «من غير عنوان», «قناة تانية», «موجود كمان في «{name}»» |
| while it imports | «بيتستورد…» |
| more than 20 questions in a minute | «طلبات كتير ورا بعض. استنى دقيقة وجرّب تاني.» |

**The block «يوتيوب» in the series editor** (T024), section `seriesYouTube`:

| Where | Words |
|---|---|
| link | «افتح القائمة على يوتيوب» |
| under the switch, for a completed series | «كل 6 ساعات عشان السلسلة مكتملة: أي فيديو جديد في الـplaylist ينزل درس جديد» |
| before the first sync | «لسه متزامنتش من ساعة الاستيراد.» |
| while it runs | «بيتزامن…» |
| someone else is at it | «السلسلة بتتزامن دلوقتي. استنى دقيقة وجرّب تاني.» |
| the playlist is gone | «القائمة بقت خاصة أو اتمسحت من يوتيوب. الدروس زي ما هي، ومفيش جديد هينزل.» |
| the day's limit | «وصلنا للحد اليومي ليوتيوب. المزامنة هتكمل لوحدها بكرة.» |
| no answer | «يوتيوب مردش آخر مرة. هنجرّب تاني لوحدنا.» |
| no working key | «يوتيوب مش متوصل بالموقع، فالمزامنة واقفة.» |
| more than 1,000 | «القائمة عدّت 1000 فيديو، فالمزامنة واقفة.» |
| badge, imported and not synced | «من يوتيوب · المزامنة مقفولة» |

**The question of the daily check** over السلاسل والدروس (FR-018), section `missingVideos`. The rest is as in the editor of a series:

| Where | Words |
|---|---|
| the question | «الموقع بيخفي لوحده 3 دروس في اليوم بالكتير، والفيديوهات اللي مش موجودة على يوتيوب أكتر من كده. الدروس دي ماخفيناهاش. بص عليها على يوتيوب الأول.» |
| under a lecture in the list | «مادة مفردة»; under a lesson, its series |

**The front page while he is live** (T031), section `public.live`, in the site's formal Arabic:

| Where | Words |
|---|---|
| under the title | «بدأ الآن», «بدأ منذ دقيقة», «بدأ منذ 14 دقيقة», «بدأ منذ ساعتين» |
| on the panel | «بث مباشر على فيسبوك», «بث مباشر على تليجرام», «بث مباشر» |
| button of a card | «شاهد على يوتيوب», «شاهد على فيسبوك», «شاهد على تليجرام», «شاهد البث» |
| link under a player | «افتح على يوتيوب», «افتح على فيسبوك» |
| for a screen reader | «شاهد البث المباشر», «الشيخ الشيمي مباشر الآن», «انتهى البث المباشر» |

**`/admin/live`** (T037), section `liveScreen`:

| Where | Words |
|---|---|
| under the title | «بث يوتيوب بيظهر على الموقع لوحده. غيره بتشغّله من هنا.» |
| the day's limit | «وصلنا للحد اليومي ليوتيوب، فالفحص بقى كل ربع ساعة لحد بكرة.» |
| the key is refused | «يوتيوب رفض مفتاح الموقع، فالفحص واقف.» |
| no answer | «يوتيوب مردش آخر مرة. هنجرّب تاني لوحدنا.» |
| under the title's field | «من غيره بيظهر سطر «مباشر الآن» بس.» |
| Facebook, «مشغّل» | «لازم الفيديو يكون عام على فيسبوك، وإلا مش هيشتغل عند الزوار. شوف المعاينة قبل ما تبدأ.» |
| Facebook, «كارت» | «بيظهر زرار بيفتح البث على فيسبوك.» |
| `fb.watch` with «مشغّل» | «الرابط المختصر ده مالوش مشغّل. اختار «كارت»، أو انسخ رابط الفيديو نفسه.» |
| a link of another platform | «ده مش رابط فيسبوك.», «ده مش رابط تليجرام.», «ده مش رابط فيديو يوتيوب.» |
| one is on | «الرئيسية بتعرض دلوقتي: الشيخ الشيمي مباشر الآن على فيسبوك · بيقف لوحده الساعة 10:15 م», «شغّله {name} · من 12 دقيقة», «افتح البث» |
| a second start | «فيه بث شغال على الموقع بالفعل. أوقفه الأول لو عايز تبدأ غيره.» |
| after the stop | «البث اليدوي وقف.» |

**Under «قناة يوتيوب»** in the settings and on the live screen (T033, D11), section `settings.youTubeLine`:

| When | Words |
|---|---|
| no link (live screen) | «مفيش رابط لقناة يوتيوب في الإعدادات، فالبث مش هيظهر لوحده.» |
| the link is no channel | «الرابط ده مش رابط قناة، فالبث مش هيظهر لوحده. افتح القناة على يوتيوب وانسخ رابطها.» |
| YouTube does not know it | «مفيش قناة على يوتيوب بالرابط ده، فالبث مش هيظهر لوحده. اتأكد من الرابط.» |
| a new link, not looked at yet | «لسه بندوّر على القناة. بص تاني بعد دقيقتين.» |
| no key | «الموقع لسه مش متوصل بيوتيوب، فالبث والدروس الجديدة مش بيتسحبوا لوحدهم.» |

**Videos that are gone** (T041, D4), sections `videoReview` and `missingVideos`; the sentences and buttons that
contracts/ui-routes.md lists are not repeated here:

| Where | Words |
|---|---|
| label in the lists | «محتاج مراجعة», «محتاج مراجعة (3)» |
| a lecture | «الفيديو مش موجود على يوتيوب، فالمادة اتخفت.» |
| a draft | «الفيديو مش موجود على يوتيوب، راجعه قبل ما تنشر.», «سيبه مسودة», «انشره» |
| after a decision | «اتنشر على الموقع.», «هيفضل مخفي لحد ما تنشره بنفسك.», «هيفضل زي ما هو.» |
| list of the missing ones | «اعرض الدروس (3 دروس)» |
| the confirmation | «تخفي 3 دروس؟», «هنسأل يوتيوب تاني الأول. اللي فيديوهاتهم لسه مش موجودة هيختفوا من الموقع، وتقدر تنشرهم بعد كده.» |
| after it | «اتخفى 3 دروس.» |
| after «زامن دلوقتي» | «اتخفى 3 دروس عشان الفيديو مش موجود على يوتيوب.» |

**Under a video link** (T044), section `content.lesson`, after a check:

| When | Words |
|---|---|
| it plays | «التضمين متاح · بيشتغل بمشغّل يوتيوب» |
| private or not there | «الفيديو ده خاص أو مش موجود على يوتيوب.» |
| embedding is off | «صاحب الفيديو قفل تشغيله برّه يوتيوب. الزائر هيلاقي رابط بس.» |
| still processing | «الفيديو لسه بيتجهّز على يوتيوب.» |
| a stream that is not over | «ده بث لسه مخلصش.» |

**«الإعلانات»** (T047, D7), section `promos`; the fields are those of contracts/ui-routes.md:

| Where | Words |
|---|---|
| under the title | «الإعلان بيظهر أول الصفحة الرئيسية طول أيامه، وبعدها بيختفي لوحده. وقت البث المباشر البث بيظهر مكانه.» |
| none | «لسه مفيش إعلانات. الرئيسية بتبدأ بأحدث سلسلة.» |
| buttons | «إضافة إعلان», «تعديل إعلان» |
| days | «من 1 ديسمبر 2026 لحد 31 ديسمبر 2026» |
| covered by another | «مش ظاهر: فيه إعلان أحدث منه في نفس الأيام.» |
| under the picture | «بتتقص بالعرض (16:9). من غيرها بيظهر الكلام بس.» |
| under the link | «صفحة من الموقع زي /series، أو رابط لموقع تاني.» |
| a refused link | «اكتب صفحة من الموقع زي /series، أو رابط كامل بيبدأ بـ https://» |
| a last day that is too early | «لازم يكون نفس أول يوم أو بعده.» |
| before deleting | «هيتشال نهائي من الموقع ومن القايمة دي.» |
| after it | «الإعلان اتضاف.», «اتحفظ التعديل.», «الإعلان اتحذف.» |
| the button on the site without words | «التفاصيل» |

**«الخصوصية»** (T049, D12): the text is in contracts/ui-routes.md; the link at the end of every public page says «الخصوصية».

## Main with 009 under this branch: the conflicts

`main` at `27434b2` was merged into this branch on 2026-12-23, as a merge commit: nothing was pushed over. Twelve files had a
conflict. In each the rule was: main's text stays, and 004's lines are added to it.

| File | Conflict | Solved |
|---|---|---|
| `backend/internal/config/config.go` | both added a name to the list of secrets that are read | all three stay: `HUMAN_CHECK_SECRET_KEY`, `CLOUDFLARE_PURGE_TOKEN`, `YOUTUBE_API_KEY`. Every check of 009 in `validate` is there; YouTube's own check comes after them |
| `scripts/expose-guard.sh` | both added a file that may read a secret | all three stay with their reasons: `humancheck.go`, `edgecache.go`, `youtube/client.go`. The guard's checks are main's |
| `frontend/e2e/admin-access.spec.ts` | 004 had a list of built sections, 009 replaced it with better tests | 009's tests, 004's list is gone. «استيراد من يوتيوب» and «البث والإعلانات» moved from "not built, answers like an unknown address" to the sections that refuse a signed-out visitor and a student |
| `backend/Dockerfile` | 009 moved `alshimy-bootstrap-admin` into the image that ships, 004 added the fake YouTube to the image for tests | both: the bootstrap is where 009 put it, the fake is only in the image for tests |
| `backend/cmd/worker/main.go` | 009 gave the purge of files its clearing of Cloudflare's copies, 004 added three loops beside it | 009's purge as it is, then the three loops |
| `frontend/e2e/lighthouse/lighthouse.spec.ts` | 009 measures `/admin/series` instead of `/admin`, 004 added the front page with a stream | 009's page and its check of the address, with 004's measurement added. The limits are unchanged |
| `frontend/e2e/visual/pages.ts` | both added pictures and explained them | all pictures and both explanations, without the tab «الأسئلة», which 009 took away |
| `frontend/src/app/admin/import/page.tsx`, `frontend/src/app/admin/live/page.tsx` | 009 deleted the "coming soon" page, 004 had built the real one | the real page |
| `frontend/src/app/admin/settings/page.tsx` | 009 added the admin's sessions and the open tabs, 004 the state of the channel | both |
| `frontend/src/components/layout/site-footer.tsx` | 009 moved the footer's links into `navigation.ts`, 004 added «الخصوصية» to the old list | 009's way; the link is an entry of `footerItems` |
| `docs/product/OPERATIONS_COSTS.md` | three lines of the checklist | 009's lines for Cloudflare and the server, 004's for the YouTube key |

Three things had to change although Git saw no conflict:

- `navigation.ts` and its test: `import` and `live` lose `opensIn`, or the menu would hide them and the test would demand it.
- `GET /admin/live`, which an open screen asks every 15 seconds, must not keep an admin's session open. It is in a commit of its
  own right after the merge.
- 009's list of allowed frames had YouTube and not Facebook; T050 adds it.

**Nothing of 009 is lost.** Every line that `main` got since 003 was looked for in the merged tree, in all 515 files that `main`
had changed. Seven lines are not there, and each was replaced on purpose: one line of the Dockerfile that goes on now, the list of
unbuilt sections without the two, one line of a comment, and the four lines about the two menu entries and the footer. The code is
the same, byte for byte, as in a trial of this merge; the checks had run on that trial with T050's commits on top.

## 009's files (T050, T051)

- **An open live screen does not keep a session open.** It asks `GET /admin/live` every 15 seconds. The route stands beside the
  upload's in `auth.AskedByItself`, with its line in `TestOnlyWorkIsActivity`; the test of the frozen list says when a name in
  it is no route any more. Starting or stopping a stream still counts as work.
- **`release.sh` asked for a value of every name in the example files**, so an empty `YOUTUBE_API_KEY` would have stopped a
  release. It now leaves out the names that `deploy/compose.yaml` writes with `:-`, which is this one alone. The test "Different
  for each service" starts API and worker with a key, with an empty one and without the line.
- **The frame list** has `https://www.facebook.com` and nothing else that is new. The rehearsal plays both players in a browser
  under the real headers; the players' addresses are answered there, so no test asks the real ones.
- **The alerts** `youtube-live` and `youtube-sync` read when the last good answer came. Without a key both are silent, and the
  first also without a channel in the settings. `deploy/test/faults.sh` causes each once, and once more without a key.
- **The rehearsal has a made-up YouTube** under Google's address, because outside development no other address is allowed. It
  runs beside the made-up Cloudflare and listens on 127.0.0.1 there, as the fake demands. New part: `youtube`.
- `opensIn` left the menu entries `import` and `live`; the access tests, the crawl and the accepted pictures know both and
  `/privacy`.
- **The reviewer's two notes on 009 about restoring** are in pull request 7, which goes into `main` on its own. Its branch is
  merged into this one, because this is the first release with a migration after 009, and the rehearsal would fail here without
  its counted versions of the database.

## Accepted screens that change (T054)

Screenshots is red for these and for nothing else. CI's pictures of `95f4cf7` were compared with the 160 accepted ones, point by
point: 100 are the same, and in the other 60 every changed point lies in one of the two places below.

| What changed | Where | Pages |
|---|---|---|
| «الخصوصية» at the end of the page | every public page whose picture reaches the footer | about, category, lecture, lectures, lesson (audio, desktop), not-found, schedule, search, series of a category |
| «استيراد من يوتيوب» and «البث والإعلانات» in the menu | the side column on a desktop, the open menu on a phone | all admin pages at 1440 and the account's sessions page; the open menu at 390 |

**Ahmed accepted all of them and the new screens on 2026-12-23**, from the pictures of `95f4cf7`, with one change: the button on the
import page says «أو ابني سلسلة بنفسك», without «وارفع على R2». The artboard AdminImport still has the longer words. The accepted
pictures come in three commits: the footer, the menu, the new screens. They are CI's pictures of `95f4cf7`, except the twelve of
`/admin/import`, which show the new button. Those were taken on the builder's machine, where the twelve old ones came out
byte-identical with CI's; nothing but the button differs, and CI's Screenshots compares them again.

One accepted picture would have changed by itself the next day: `home-promo` counts the days since lessons with fixed dates, by the
server's clock. `open-page.ts` now writes the two lines as they were accepted, as it does for the list of sessions. The pictures of
that data set were compared with the site's day set to 2027-01-02, and all 32 were the same.

## Quickstart, part A (T055)

Walked through on 2026-12-23 in a browser, on a production build with the fake YouTube, a sync every 10 seconds and a live check
every 5. The times are a machine's; a person's hands come on top of SC-001 and SC-005.

| Part | Seen |
|---|---|
| A1 | 24 lessons and «2 فيديو اتجاهلوا»; 0.4 s from the link to the public series (SC-001: 60); its line reads «24 درسًا · 17 ساعة» |
| A2 | a new video is a public lesson after 28.9 s; the title that an admin gave lesson 3 stays |
| A3 | a page opened after the start shows the stream after 2.4 s, one that was open after 29.9 s; no request to another host before the press; the open page goes back after 30.0 s |
| A4 | started at 390 px in 0.3 s (SC-005: 30); the next visitor has the card after 0.4 s; the second admin reads what is on and when it stops |
| A5 | the lesson of a deleted video answers 404 after 47 s, because with such a short sync the time between two looks is short too (choice 40); the series has «محتاج مراجعة (1)». Bringing it back is in `admin-import.spec.ts` |
| A6 | with YouTube switched off all eight public pages answer 200; `/admin/live` says «مش عارفين» after 300 s and why; the import says «يوتيوب مردش. مفيش حاجة اتغيرت، جرّب تاني.» Without a key the settings, `/admin/live` and the import say that YouTube is not connected |

Every FR and SC was compared with the table in the spec. Each has the tests that the table names, except what only the real site
can show: SC-010, and the parts of SC-001, SC-002, SC-003 and SC-005 that need the real YouTube and a person's hands (T063 to T067).

## Seen on the way, not changed here

- `TestAdmissionHiddenOutcomesAreHTTPEquivalent` (001) compares how long two answers take. On CI it failed once on `2bd3f6e` with
  263 ms against 53 ms, and passed in the other run of the same commit. It guards against finding out who has an account, so it
  stays as strict as it is; a busy runner can fail it.
- `frontend/e2e/layout.spec.ts:47` (001) taps "outside" the open menu at 390 px, where the menu is as wide as the screen. It
  passes on the development server because the tap comes while the menu is still sliding in, and fails on a production build.
  CI runs it on the development server. The test needs a wider phone for that step; it is not part of 004.
