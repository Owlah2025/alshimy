# Review notes: 003 Public Site

Builder notes for the reviewer. The builder does not approve this slice.

Commit range: `d27cad1..003-public-site`. `main` is at `0a8f944` (the 002 merge). The spec documents were committed on this
branch before the build; the build starts after `d27cad1`.

## Baseline before any change (T001)

Taken on 2026-12-22 at `d27cad1` (spec documents only, no code changes since `main`), with Go 1.26.5 and Node 22.24.0,
against PostgreSQL 16.14, Redis 7.4, MinIO and Mailpit in containers of their own.

| Check | Result |
|---|---|
| CI on `d27cad1` (run 51045191530) | green |
| `cd backend && gofmt -l .` | pass (no files) |
| `go build ./...` | pass |
| `go vet ./...`, `go vet -tags=integration ./...` | pass |
| `go test -race ./...` | pass (24 packages with tests, all `ok`) |
| `go test -tags=integration` (every package but `internal/storage`, as CI runs it) | pass (25 packages with tests, all `ok`) |
| `go test -tags=integration ./internal/storage/...` (against MinIO) | pass |
| `cd frontend && npm ci` | pass |
| `npm run lint` | pass, no warnings |
| `npm run typecheck` | pass |
| `npm test` | pass (166 tests, 0 failures) |
| `npm run build` | pass |

`main` had not moved since `0a8f944`, so there was nothing to rebase.

## The assumptions about 002 (T002)

`origin/main` is still `0a8f944`, the commit on which A1–A24 were checked, so nothing changed since then. They stand as
written, A3, A4 and A5 included; `data-model.md` and the visibility table needed no correction.

## Product documents (T003)

- `b5b8788` holds the wording that Ahmed approved for principle VI and nothing else, with one line that is not in the
  approved text: the gate of `.specify/templates/plan-template.md` said "placeholders only" and now says the same as the
  principle.
- The answers of 2026-12-22 are in `PRD.md`, `ARCHITECTURE.md` and the MiniPlayer row of `DESIGN_SYSTEM.md`.

## Choices the reviewer should know about

1. **T004.** `backend/cmd/migrate/main_test.go` also held the number of the last migration, beside the files the task names.
2. **T062.** The four new settings are `null` when empty, in the public answer and in the admin answer. In a save, a missing
   field or `null` keeps the stored value, and a blank text empties it.
3. **T006.** The seeder writes the silent MP3 files itself, in Go, instead of storing a `silent-60s.mp3` or calling ffmpeg:
   the lengths of the drawn lessons differ, and a repository file would have one. The lessons of one series share one file.
4. **T006.** The channel links are not in the public data set yet. They are added with the screens that show them.
5. **T005.** `arabic_normalize` also removes invisible direction marks and maps Persian digits, which come with text copied
   from messages.
6. **T007.** `source_guard_test.go` refuses the words `items` and `series` in every string of the package, error texts
   included, unless they belong to a view. That is stricter than needed and simpler to trust.
7. **T008, T012.** The 404 of a secret record and the 404 of an unknown one differ in one thing, the request id, which is
   new in every answer. The sweep compares the bodies without it.
8. **T014.** «الأحدث أولًا» is the highest number first. An unknown status in the address gives an empty list, as an unknown
   علم does.
9. **T009.** The counts zero, one and two are written as words («لا دروس», «درس واحد», «درسان»), and a series shorter than
   an hour is given in minutes.

10. **T011, T079.** `SiteHeader` is a client component now, because the error state, which Next.js runs in the browser,
    shows it too. It reads the site's name from the provider that the root layout already had.
11. **T013.** 002 does not let an admin turn a published record into a draft directly, only through "hidden". The test walks
    the states in the order that 002 allows.
12. **T025.** Only MP3 files get a download name. A PDF keeps opening in the browser, which is what a phone does best with it.
13. **T078, measured.** The Screenshots job took 19 minutes with the two data sets (run 51058278995); End-to-end took 15.
14. **T042, first half.** `GET /categories` is already there, because the filter of `/series` needs the names (D1).
15. **T023.** The speed button's name is its text («السرعة 1×»). The artboard's «سرعة التشغيل» would hide the speed from a
    screen reader, and WCAG 2.5.3 asks for the visible words in the name.
16. **T024, R9.** The link «افتح على يوتيوب» stands under every YouTube video, also where the artboard draws nothing.
17. **T020, FR-033.** Tabs, filters, order and pages are links. The media switch, «مشاركة» and the video's play button do
    nothing without JavaScript, so they are not shown then (`@media (scripting: none)`).
18. **T021.** The rows to the other pages of a long series say the real numbers of their lessons, from
    `GET /series/:slug/index`, which is asked only when a series has more than one page.
19. **T026.** A lesson whose number is over the count of public lessons (an earlier one is hidden) says «الدرس 25», not
    «الدرس 25 من 24».
20. **T029.** With a video and a sound, the structured data describes the video. The share picture is
    `share_image_url`, which the API already leaves out above 600 KB, or `og-default.png`.
21. **T081.** The error state is tested on the same build, served a second time with an API that is not there
    (`error-state.spec.ts`), because the run's own API cannot be stopped in the middle.
22. **T033.** The player takes a lesson at the first press of play. Before it, the panel of a lesson only keeps the chosen
    place, so opening a page never stops the lesson that is being heard (Q15).
23. **T034.** `GET /items/:id/playback` also gives `series_id`, for the marks of a lesson that has no record yet. The page's
    path is made in `internal/httpapi`, because `source_guard_test.go` refuses the word "series" in the store.
24. **T084, prepared.** A copy of the site at `96db6f9` (T033, without the small player) with an audible test tone runs on
    the build machine for the phones, for reading only: every request but GET and HEAD is refused. It has its own database
    and object store. Models, versions and result are still to be written here.
25. **T043, D8.** The hero's text is the series' description, or its lessons and hours when it has none. Beside it at most four
    facts are shown; the drawn «بعد الاختبار» promises an exam, so the award says «السلسلة عليها إجازة», and a series without an
    award shows the day of its last lesson.
26. **T044.** The small cover on a phone leaves out a first «شرح» or «تفسير», as the artboard shortens the titles. A علم without
    a series counts its standalone items as «موعظة», the only word the artboard has for them, also for a خطبة or a lecture.
27. **T045.** Playwright waits for `/auth/login` instead of `/` before it starts the API: `/` reads the API now, and answers
    500 without it.
28. **T047.** `GET /categories/:slug` gives the first 50 series and the first 50 standalone items; the contract said so for the
    items only. When a group is longer, its title has «عرض الكل», which opens the full list with that علم chosen.
29. **T048, D1.** The علم chips of `/lectures` are a second row under the types. Only a علم with a standalone item is offered,
    and both rows start with «الكل».
30. **T049.** Above a standalone item from 1024 px the path is «محاضرات متفرقة ‹ the علم ‹ the title», because no other place on
    the page names its علم. The player is as wide as in a lesson, and the place of the lesson list stays empty.
31. **T053, R6.** After normalising, a text has letters, digits and spaces only, so `%`, `_` and `\` separate words and never
    reach `LIKE`; there is nothing left to escape. A query of such signs alone finds nothing.
32. **T053, R7.** The limit is per address (`DimensionSourceAddr`), not per network of 256 addresses, which would join many
    homes. It uses the kept limiter key of admission. While Redis does not answer, each API process counts by itself with
    the same numbers.
33. **T053, FR-026.** Results that are equally good are ordered by the newest date, so «كتاب الصلاة (8)» stands above
    «باب صفة الصلاة» for the word «الصلاة». Both hold the word in their title.
34. **T054.** The address holds the text, so "back" from a result finds the same list. A group that is longer than what is
    shown (10 series, 30 lessons) says so under it. From 1024 px the page is one column of 768 px; the artboard exists for
    the phone only.
35. **T059.** An entry without a public series has no علم in its line and no link; the artboard gives «خطبة الجمعة» a علم of
    its own, which the record does not have. From 1024 px the mosque card stands beside the week, as the week does on `/`;
    the artboard exists for the phone only. On `/` a cancelled lesson has its words in grey and struck through, with the
    notice under it, which the artboards do not draw.
36. **T060, D9.** «الجدول» is the last tab, so the four accepted ones keep their places. The form takes the place of the
    list, and closing it gives the focus back to «إضافة درس للجدول». The arrows move an entry within its day; the day itself
    is changed in the form. Emptying the text of a notice takes the notice away, with its day.
37. **T060.** The seeded notice of the public data ends on a fixed day in 2099 instead of a week from today: the admin panel
    writes the day out, and its pictures have to stay the same from one day to the next.
38. **T089, D10.** The label «المسجد» of 002 (the line in the menu and the footer) stood beside «اسم المسجد», so Ahmed asked for
    «السطر اللي تحت اسم الشيخ في القايمة» (2026-12-22). Only the label changed: the field, its key and its text are the same.
    `admin-settings.spec.ts` finds it by the new label. The four new fields say «(اختياري)».
39. **T091, T064, `BR-G7`.** «عن الشيخ» takes the sheikh's name and the bot's name («بوت الشيخ الشيمي») from the settings. The
    biography is plain text: a blank line starts a new paragraph, and no HTML is read. It has no dashed frame, which marks a
    placeholder in the artboard. From 1024 px it stands beside the channels and the mosque card; without a biography the page
    is one column of 768 px. The artboard exists for the phone only.
40. **T064.** The public test data has four example channel links now, so «عن الشيخ» and the footer of every public picture show
    the channels as the artboards do. The base data has none, and its accepted pictures stay as they are.
41. **T066, FR-034.** The site map has the five pages with content, the علوم, every listed series, every lesson and every
    standalone item. The pages still to come and `/search` are not in it. A filter or an order is left out of a list's canonical
    address, a page number stays in it. The root layout no longer says that every page's address is `/`.
42. **T066, a mistake it found.** `GET /lectures/:slug` did not answer the item's own `slug`, so the canonical address, the
    shared link and the structured data of a standalone item said `/lectures/undefined` since T049. The answer has it now,
    the contract says so, and `pages.spec.ts` compares the canonical address of every public page with its own.
43. **T067, SC-007.** The limit in the test is 100 ms for each read of the store, because a page makes at most three. With 600
    lessons and 200 items on this machine the slowest, a search with many results, takes about 13 ms.
44. **T070, FR-039.** `/me` is the one page of the public group that asks for the session: it is the student's account, still a
    "coming soon" page of 001, and 001's `usesSession` names it. The test names it as the exception; its page source is
    compared like the others.
45. **T071.** The words that the real pages replaced went away with each page. What is left of "coming soon" is still used by
    `/ask`, `/qa`, `/exams`, `/me` and seven admin pages. Two unused words, `layout.openMenu` and `auth…attemptsLeft`, are
    older than 003 and stay.
46. **T068, FR-037, by hand.** Checked in Chromium on every public page at 390 px with each text at twice its size, and at
    200% zoom on a desktop. Seven places cut their text: the pattern of a series card, the day beside a lesson, the header of a
    lesson, the tabs of the library, the site's header, the button «المتن PDF» and the bottom bar. Their fixed heights are
    least heights now, so they grow, and at the normal size no picture changed. The small pattern beside a series on `/` still
    cuts its title: it is an ornament, hidden from screen readers, and the full title stands next to it. The keyboard goes
    through each page in reading order, each stop has a visible ring, and with "less motion" nothing on a page moves.
47. **T068.** The page kept 64 px free for the bottom bar, so on a phone with a home indicator or with large text the bar covered
    the end of the footer. The free space is now as high as the bar itself (`BottomNavSpace`). A `sticky` bar was tried first and
    dropped: it moved accepted pictures by 1 px and failed the target-size check on `/` and `/about`.
48. **T069, SC-006.** Scores of CI run 51103938153, performance and accessibility: `/` 90 and 100, the series 90 and 100, the
    lesson 89 and 100, `/admin` 89 and 100. The limits are 85 and 95.
49. **D12.** Day names and the numbers of the hero are at weight 600: the site loads IBM Plex Sans Arabic up to 600 only.
50. **Ahmed's answer of 2026-12-22** also asked for a border on the video box in dark mode (a border token), for the 15 inside
    both skip buttons, and for filters of `/lectures` that start with «كل الأنواع» and «كل العلوم» instead of «الكل» twice.
51. **T031, T035–T039 before T084.** Ahmed allowed the rest of the player before the trial on real phones (2026-12-22). T084 and
    T040 stay open: no real iPhone or Android phone has played a lesson yet, so FR-019 and FR-020 are proven in Chromium only.
    Both are needed before launch, and research R8 says what changes if a phone stops the sound.
52. **T035, D11.** On a phone the small player leaves out the artboard's square with the headphones, to make room for the two skip
    buttons that Ahmed asked for. It is there when the next lesson is offered. The player and the bottom bar stand in one fixed
    box, so the player sits on the bar at any size of text. When the sound fails, the play button tries again, and the line under
    the title says so.
53. **T036, FR-018, FR-020.** The lock screen gets the title, the series as the album and the sheikh's name from the settings as
    the artist, play, pause, 15 seconds each way and the bar. No picture is sent, because the site has none of its own. A browser
    without `BroadcastChannel` has one sound in each tab instead of one over all tabs.
54. **T037, D5.** Under 10 seconds, and in the last 30, there is nothing to go on from. FR-015 opens a lesson on the
    video, and US3 scenario 2 has it ready to go on from 12:40, but a place is remembered for the sound only (research R8). So a
    lesson that this device left in the middle of its sound opens on «صوت فقط»; every other lesson opens on the video.
55. **T038, FR-022.** «علّم كمسموع» also stands on a standalone item and on a lesson with a video alone. Taking the mark back
    clears the place too, so the lesson is new again. «سمعت 2 من 42» counts all public lessons, not the 50 on the page; a lesson
    that is hidden meanwhile is not counted. The main button goes to the first lesson not heard, and after the last one to the
    first. A device that never listened to the series asks for nothing, and sees the page that the server sent.
56. **T038, for screen readers.** The colour of a lesson's number is also said in words, «سمعته» and «بدأته».
57. **T039, FR-024.** The next lesson is asked for at the end of the lesson, not before, so a lesson that was hidden in between is
    never offered. A next lesson with a video alone is not offered, because the player could not play it. The two
    requests, like the one for the counts, carry no cookie and do not say what was heard (FR-021, `BR-D3`).
58. **T068, for the parts built after it.** The small player, the marks and the resume line were checked the same way, with each text
    at twice its size and at 200% zoom: no page is wider than the screen and nothing is cut, except the two lines of the small
    player, which end in «…» as in the artboard. The link has the whole title, and the time stays in full. The keyboard reaches
    the small player after the page, before the bottom bar.
59. **T078, D16, a mistake that the baselines found.** The page of an address that does not exist was made at build time, when
    there is no API, so for its first minute it showed the default settings, without the channel links in the footer. Its accepted
    pictures at 390 px were taken in that minute and those at 1440 px after it, so the check depended on the time. The page is
    made on each request now, like the public pages, and `visibility.spec.ts` checks it. At 390 px the footer has the channel
    links, as on every other page: Ahmed accepted `not-found` at 390 px on 2026-12-23.
60. **FR-005, found by the build review, round 1.** `GET /items/:id/playback` answered 404 for a public lesson without a sound
    too, and the device then forgot its place and its «سمعت» mark. It answers 200 with `audio: null` now. The player offers
    nothing, forgets nothing, and asks again at the next visit.
61. **FR-006, found by the build review, round 1.** The visibility sweep compares the whole site map with the public pages,
    because an address without a marked text or an id could hide a secret lesson of a public series.
62. **T070, a test that failed by chance.** Next.js sends a page's data in rows, numbered in the order in which they are ready.
    Two copies of one page could therefore differ in the order and the numbers alone, and the comparison of the signed-in and the
    signed-out page failed in one of two runs of the same commit. It compares the markup byte for byte, as before, and the rows
    with their whole content, without their numbers and in one order.
    The review of `65d07cf` found that a text of 1,024 characters or more has no new line after it, so the row behind it kept
    its number. Corrected in 004: `frontend/src/lib/api/e2e-page-data.ts` reads the rows by their length, with tests of its own.

## New interface words

Words that the prototype does not have, in `frontend/src/lib/strings.ts`:

| Where | Words |
|---|---|
| A page that could not be read (D4) | «مقدرناش نفتح الصفحة», «اتأكد من النت وحاول تاني.», «حاول تاني» |
| `/` (D8) | «السلسلة جارية», «اكتملت السلسلة», «السلسلة عليها», «إجازة», «شهادة», «آخر درس» |
| `/lectures`, `/lectures/{slug}` (D1) | «كل الأنواع», «كل العلوم», «نوع المحاضرة», «رجوع للمحاضرات», «لسه مفيش محاضرات منشورة», «مفيش محاضرات بالاختيار ده», «كل المحاضرات», «باقي المحاضرات», «المحاضرات 1 – 50» |
| `/series` (D1, D4) | «رتّب بالاسم», «رتّب بالأحدث», «لسه مفيش سلاسل منشورة», «مفيش سلاسل بالاختيار ده», «كل السلاسل» |
| A series (D4) | «ابدأ من الدرس 1», «لسه مفيش دروس منشورة في السلسلة دي» |
| A lesson | «شغّل الفيديو», «افتح على يوتيوب», «كل دروس السلسلة», «الدرس ده لسه مالوش تسجيل على الموقع.», «الصوت مش راضي يشتغل. اتأكد من النت.» |
| The player (D5, D11) | «هنكمّل من 12:40», «من الأول» |
| `/search` (D4, FR-027) | «بندوّر…», «لقينا 10 نتائج», «مفيش نتايج لكلمة «…»», «جرّب كلمة تانية أو كلمات أقل، أو اتفرّج على السلاسل.», «دي أول 30 نتيجة. زوّد كلمة عشان تقرّب من اللي بتدوّر عليه.», «بحثت كتير في وقت قصير», «استنى دقيقة وحاول تاني.», «مقدرناش نبحث دلوقتي», «البحث محتاج جافاسكريبت شغّال في المتصفح.» |
| `/schedule` | «لسه مفيش مواعيد في الجدول» |
| The tab «الجدول» (D9) | all of `strings.settings.schedule` |
| The tab عام (D10) | «السطر اللي تحت اسم الشيخ في القايمة», «اسم المسجد», «عنوان المسجد», «رابط المسجد على الخريطة», «السطر اللي تحت اسم الشيخ في صفحة «عن الشيخ»» and the line under each, «فاضي، فمش ظاهر في الموقع لحد ما تكتبه.», «فاضية، فقسم «ترجمة الشيخ» مش ظاهر في الموقع لحد ما تكتبها.», «مستنيين قرار الشيخ. الموقع بيعرض حرف «ش» مكان الصورة.» |
| Sharing (D7) | «نسخ الرابط», «اتنسخ الرابط», «مقدرناش ننسخ الرابط. انسخه من هنا:», «واتساب», «تليجرام», «إغلاق» |
| For screen readers only | «نوع المحتوى», «حالة السلسلة», «باقي السلاسل», «باقي الدروس», «مكان التشغيل», «المشغّل», «إغلاق المشغّل», «شغّل الدرس التالي», «سمعته», «بدأته» |

## Screens and their differences from the artboards (T072)

Each screen is in `frontend/e2e/visual/pages.ts` under its name, at 390 and 1440 px in light and dark. The design decisions
D1–D16 are described in [spec.md](spec.md#design-references). For all of them: the small player is on `mini-player` alone,
the content is the test data, and a date of another year has its year.

| Screen | Artboard | Differences |
|---|---|---|
| `not-found`, the error state | none | D4, D16 |
| `series`, `series-category` | Series | D1, D3; the cards show the pattern, not the uploaded cover (Q8) |
| `series-detail` | SeriesDetail | D3, D6; no exam card (007); «ابدأ من الدرس 1» until there is a place to go on from |
| `series-detail-marks` | SeriesDetail | the same, on a device that heard two lessons and stopped in the third |
| `lesson-video`, `lesson-audio` | Lesson, LessonDesktop | no exam card; a border around the video box in dark mode (Ahmed); a link to YouTube under the video, for a visitor whose network stops the frame |
| `lesson-resume` | Lesson, LessonDesktop | D5: the resume line stands in a row of its own under the times |
| `lesson-ended` | none | D11: the next lesson, offered under the player |
| `mini-player` | MiniPlayer, HomeDesktop | D11: two skip buttons with their 15, and on a phone no square with the headphones |
| `lesson-share` | none | D7 |
| `home`, `home-menu` | Main, HomeDesktop, Menu | the state without a live stream: the hero is the newest ongoing series, with one gold button and its facts from 1024 px (D8); no اسأل الشيخ card (Q5); «عرض الكل» for «كل السلاسل»; three ongoing series in the test data; a cancelled lesson of the week is grey and struck through |
| `lectures`, `lecture` | Series, Lesson | D1, D3; no number, list, previous or next |
| `category` | none | D2 |
| `search`, `search-none` | Search | D3, D4, D15; no سؤال وجواب group (006) |
| `schedule`, `schedule-empty` | Schedule | D3, D13, D14; «خطبة الجمعة» has no علم |
| `about`, `about-empty` | About | D3, D13 |
| `admin-settings-tab-schedule` with its form and its empty state | none | D9 |
| the four settings screens of 002 | AdminSettings | the old «المسجد» is «السطر اللي تحت اسم الشيخ في القايمة» (Ahmed); a fifth tab, so on a phone the tabs stand closer (D9); in عام four more fields, a line under each empty one, and another line beside the photo (D10) |

## Tests of 001 and 002 that were changed (T074)

No test was deleted, and none checks less than before. `git diff d27cad1 -- '*_test.go' '*.test.ts' frontend/e2e` shows each one.

| Test | Change | Reason |
|---|---|---|
| `cmd/api/main_test.go`, `cmd/migrate/main_test.go`, `internal/db/schema_test.go` | the schema that the program needs is 0003 instead of 0002 | migration `0003_public_site` (T004, T005) |
| `internal/httpapi/authorization_test.go` | **security:** 15 new anonymous `GET` routes in the matrix; the router is built by a function of its own, so the sweep of the public routes can give it a real database | every public route of `contracts/http-api.md`. No entry of 001 or 002 was changed or removed; the new admin routes need no entry, because the test holds every `/admin` route to the admin role |
| `internal/settings/settings_integration_test.go` | tests added, none changed | the four new fields (T062) |
| `internal/media/publish_integration_test.go`, `internal/storage/{public_integration,storage}_test.go` | the copy takes the file's name, and its download header is checked | FR-023 (T025) |
| `cmd/e2e-seed/seed_test.go` | chooses one of two data sets; without the variable it is 002's, unchanged | research R15 (T006) |
| `components/layout/navigation.test.ts`, `config/site.test.ts` | cases added | `/lectures/…`, `/category/…`; `mosque_name` |
| `e2e/layout.spec.ts` | `/schedule` and `/about` left the list of "coming soon" pages | they are real pages, tested in `e2e/public/` |
| `e2e/a11y.spec.ts` | the tab «الجدول» added | T060 |
| `e2e/admin-settings.spec.ts` | the field «المسجد» is found by its new label, twice | Ahmed's new label (choice 38) |
| `e2e/lighthouse/lighthouse.spec.ts` | two pages added, same limits (85 and 95), and the public data | SC-006 (T069) |
| `e2e/global-setup.ts` | the seeder gets the storage settings that the API already had, and the name of the data set | the public data stores real files |
| `e2e/visual/{baselines,open-page,screenshots}.spec.ts` | the pages come from one list, `pages.ts`; all 18 accepted pages are still compared pixel by pixel | two data sets (T078). A baseline changes only after Ahmed's answer, see below |

## Quickstart (T075)

The steps of [quickstart.md](quickstart.md), and what proves each one. The steps "by hand" were done by browser tests on the
production build with the public data; a person did none of them, and the phone parts are open.

| Step | Proven by | Result |
|---|---|---|
| 1 Nothing unpublished is public | `PublicSweep`, with and without a database; `visibility`, `no-js` | passes |
| 2 Browse and listen on a phone | `listen`, at 390 px in Chromium | passes |
| 3 The audio goes on and remembers | `player` | passes in Chromium; **the two real phones are open (T084, T040)** |
| 4 Home | `home`; the empty states on the base data | passes |
| 5 Lectures and علوم | `lectures` | passes |
| 6 Search | the integration tests of `publicsite`; `search` | passes |
| 7 Schedule | `NoticeEnds`; `schedule` | passes |
| 8 About | `about` | passes |
| 9 Speed and access | `a11y` on every page in both themes; Lighthouse in CI | passes, scores in choice 48 |
| 10 The whole gate | CI on the pull request | see the pull request |

The full suites ran on GitHub, not on this machine: Ahmed asked for `flock` around every full local suite, and `flock` is not
allowed in the builder's shell here. The frontend's unit tests ran twice locally without it before this was noticed.

## Acceptance

| Phase | Shown on | Ahmed's answer | Baselines commit |
|---|---|---|---|
| US1 (T080) | 2026-12-22 | accepted 2026-12-22; at 390 px `not-found` changed after that (choice 59) and was accepted 2026-12-23 | `a276268`, `bf59ae3` |
| US2 (T083) | 2026-12-22 | the series list, one علم and a series accepted 2026-12-22; `lesson-video`, `lesson-audio` and `lesson-share` changed after that (his border and his 15, the listening mark) and were accepted 2026-12-23 | `a276268`, `bf59ae3` |
| US3 (T085) | 2026-12-23 | `mini-player`, `lesson-resume`, `lesson-ended`, `series-detail-marks` accepted 2026-12-23 | `bf59ae3` |
| US4 (T086) | 2026-12-22 | accepted 2026-12-22 | `a276268` |
| US5 (T087) | 2026-12-22 | the علم accepted 2026-12-22; `lectures` (his two words) and `lecture` (as the lesson) accepted 2026-12-23 | `a276268`, `bf59ae3` |
| US6 (T088) | 2026-12-22 | accepted 2026-12-22 | `a276268` |
| US7 (T090) | 2026-12-22 | the schedule, the home page, «الجدول» and three settings tabs accepted 2026-12-22; `admin-settings` (عام, his new label) accepted 2026-12-23 | `a276268`, `bf59ae3` |
| US8 (T092) | 2026-12-22 | accepted 2026-12-22 | `a276268` |

The pictures of `a276268` are those of CI run 51111616003 on `ea15f60`, which are the ones Ahmed was shown. Of the pictures
accepted before, 22 changed: `/`, `/#menu`, `/series`, and three of the four settings screens.

The pictures of `bf59ae3` are those of CI run 51178360297 on `317eb14`, with the same pixels as the ones in the pull request.

**T076, 2026-12-23.** Every screen of `contracts/ui-routes.md` is in the accepted lists of `pages.ts`; only the development page
`/styleguide` is not. Against `main`, the pictures of 002 that changed are `/`, `/#menu`, `/series` and the four settings screens
(26 files). Those of the other admin screens and of `/auth/login` are the same files.
