# Notes for the reviewer: 005 Our Own Video

Part A of [tasks.md](tasks.md) is built in four parts, each with a review of its own:

1. Setup and foundation (T001–T010)
2. Upload, preparing, the video gets into its lesson (T011–T032)
3. Player, sound only, back to YouTube, deleting (T033–T051)
4. Rules, rehearsal, pictures (T052–T057)

## Before any code

- **T001, the reviewer's note on PR #9.** The limit was there already, on the whole group (`youtube_handlers.go`). Now
  `TestYouTubeRoutesEndBeforeTheProxyDoes` reads the time that the service's own queries are given, on all three routes. Each
  case was seen failing once with its `answerInTime()` taken out, and only that case.
- **T002, `main` against `ea0ae06`.** `main` is `ea0ae06`, so A1 to A9, the parts table and its line counts hold as written. The
  next migration is `0005`. `items.video_asset_id` and the value `r2` are there and unused. Nothing had to be corrected.
- **The two open notes of the plan's third review** are in the documents: the question about a film without sound hangs on
  `published_at` and no longer on `state`, and a stream without a start counts as starting at 0.

## The new ffmpeg (T003)

The image moved from Alpine 3.22 with ffmpeg 6.1.2 to Alpine 3.24.4 with **ffmpeg 8.1.4**. `scripts/media-test.sh` runs the tests
of `internal/media` in the shipped image, in the job "Backend Integration". It refuses an ffmpeg older than 8.1 and a skipped
test. Both refusals were tried by their parts: a test that skips ends the program with 0 and its line is found; "6.1" sorts
before "8.1", and so does an empty version.

- **002 is unchanged**: all 216 tests of the package pass in the image, none skipped, among them the length of MP3s and the
  publishing of sound, PDFs and pictures.
- **The line of [media-pipeline.md](contracts/media-pipeline.md) works with 8.1.4 as with 6.1.2**, tried with invented films of 8
  seconds in the image, with the worker's 2 processors and 2 GB:

| Film | Result |
|---|---|
| 1080p | 1280×720 and 854×480, H.264 Main, `yuv420p`, 8 s; MP3 with one channel, 8 s |
| HDR (HLG, 10 bits, H.265) | `bt709`, 8 bits |
| 10 bits that do not say which colours | works without the conversion |
| stored lying, shown upright | 406×720 and 270×480 |
| 60 pictures a second | 30 |
| two sound tracks, the first one Opus | the second is taken; ffmpeg only says that Opus is not on the list |
| PCM in a MOV, MP3 in an MP4 | both work |
| a cover picture beside the film | left out; ffmpeg only says that PNG is not on the list |
| no sound | both levels, no MP3 |
| **4K, HDR, 20 s** | works; **917 MB** was the most memory, less than half of what the worker has |

  The memory is more than the 665 MB of research R15, which was measured for one level without HDR.

## What went (T006, T007)

Lines of Go, code and tests apart:

| Package | at `ea0ae06` | after T006 | after T007 |
|---|---|---|---|
| `internal/media`, code | 9,380 | 7,032 | 6,406 |
| `internal/media`, tests | 12,768 | 9,250 | 8,858 |
| `internal/storage`, code | 1,089 | 1,089 | 759 |
| `internal/storage`, tests | 1,291 | 1,291 | 1,030 |

- **Levels are stored in one place now**, `insertRenditions`, inside the transaction that makes the film `READY`. It refuses
  when any row of that film is there already. Before, each level had its own transaction and `PLAYABLE` stood between.
- **Tests turned round on purpose** are named in the message of the commit of T006. The rules they held are kept where they
  still have a meaning: all levels or none, fewer levels for small originals, every row names its try, a worker whose claim
  ran out writes nothing.
- **Tables stay.** `media_auto_enhancement_recovery`, `media_copy_jobs` and the two of thumbnails are in `0001` and in its list
  of tables. Nothing reads or writes them any more. Taking them out would be a migration that no task asks for.
- **Addresses are the same as before** (T007): `PublicURL` was given Arabic names, spaces and the signs `%?#;,+=&:@$` first,
  on the old code, and then `escapeKey` moved.
- `golang.org/x/image` and `disintegration/imaging` left `go.mod`. `go mod tidy` wanted to change two more lines that have
  nothing to do with 005; they are as they were.
- **`scripts/product-guard.sh`** refuses the words of protected playback. Two files may hold them, because they are tests that
  forbid the same words: `hls-engine.test.ts` and `test_support_test.go`. Its search was seen finding them before two
  comments were reworded.

## The schema (T008, T009)

- **Every rule was seen failing once**: 19 changes were made to a copy of `0005`, one at a time, and 18 were caught by
  `own_video_schema_test.go`. The one that was not: YouTube's length before the one of our film. Both can never be there
  together, because a lesson with a film of ours has no YouTube number (`items_youtube_id`).
- **"Changes no existing row"** holds for lessons, sounds, PDFs and pictures, compared as whole rows before and after, both
  ways. One statement touches uploads of films and makes them `PUBLIC`: without it a database that went back to `0004` and
  still holds an upload that failed could not come up again. On the site there is no such row.
- **Going back** gives such uploads their old visibility and puts the seven new reasons and two new steps into words that
  `0004` has, because its checks know no others. That is the only thing lost, and only of uploads that never became films.
- **The address and the kind belong together** in the check itself: a film cannot have the address of one file, nor a sound
  the address of a folder. data-model.md only asks for the form.
- **Until T026 the real processor names no address**, and the last step refuses a result without one with a sentence of its
  own. No page offers a film yet, so none arrives.

## Folders (T010)

- `DeletePublicFolders` takes many folders and answers which are gone **whole**, in the storage and at Cloudflare. One that is
  not does not hold up the others. So the hourly run can clear up to 100 films with one request (FR-033).
- It takes only `media/{id}/` and `media/{id}/hls/{24 letters}/`. A shorter name would delete the sound of every lesson.
- `DeletePrefix` ignored the files that the storage refused to delete, because S3 answers 200 for them too. It names them now,
  after it tried all the others.
- **5 requests a minute** are kept by a gap of 12 seconds between two of them, inside the one client of the worker.
- `edgecache.Store` without its own `DeletePublicFolders` lets the call through to the storage and skips Cloudflare without a
  word: taken out once, and `TestFoldersGoFirstAndTheirCopiesAfter` failed.
- Tried on a real storage (MinIO): a folder with more than 1,000 files, the headers of each kind of file, and the film beside
  it that stays.

## The upload (T011 to T014)

- **One transaction for the film and its lesson.** The request for an upload carries a function that runs in the transaction
  that opens it. `media` knows nothing of lessons, and `content` nothing of parts; still, neither the film nor the
  waiting lesson can be stored alone.
- **The old route that ends an upload** (`DELETE /admin/uploads/:id/multipart`) answers 409 for a film that a lesson waits
  for. Ended there, the lesson would wait for nothing. A film is taken away with `DELETE /admin/items/:id/video-upload/:assetID`.
- **`GET /admin/video-uploads` answers `{data: […]}`**, as every other list does; the contract said a bare list.
- **The last step no longer needs the browser.** Found while reading for T015: the request's own context ended when the page
  was closed, so an admin who closed it at 100%, while the storage put 4 GB together, left a film «بنتأكد من الملف…» until
  its week was over. The step now goes to its end by itself, and an upload that was cut off right there can go on: the server
  looks whether the storage has the whole file, and otherwise gives the parts again. It is so for sound and PDF too.
- **Two lanes for the check**: `VerifyPendingMultipartUpload` for sound, PDFs and pictures, with the claim of today, and
  `VerifyPendingFilm` with 3 minutes, renewed every 30 seconds. Tests that check a film call the second one now; that is the
  only change in them.
- **Assertions turned round on purpose** (T012): two in `format_test.go`, which said that a MOV is no accepted film, and the
  case «video is spec 005» of `media_router_test.go`, which is now a film without its lesson.
- **The end-to-end tests run in the mode of the site** (`TRUSTED_UPLOAD`) instead of the scan mode with its empty scanner.

## The panel (T015 to T019)

- **Words that contracts/ui-routes.md does not have**, added because a state had none: «ده مش نفس الملف. اختار الملف اللي بدأت
  بيه.» (another file is chosen to go on), «الرفع ده اتلغى. ارفع الملف من الأول.» (the server ended the upload meanwhile), and the
  names a screen reader hears for the two bars, «رفع {الملف}» and «تجهيز {الملف}». All other words are the contract's.
- **A name between Arabic words keeps its order**: «درس تجريبي 4.mp4» turned into «mp4.4 درس تجريبي» inside «اختار نفس الملف».
  `AroundFileName` puts the component of 002 into the sentence.
- **Assertions turned round on purpose**: two in `admin-lesson-details.spec.ts`. «رفع على R2» could not be chosen and stood beside
  «رفع الفيديو في مرحلة لاحقة.»; «فيديو مرفوع» can be chosen.
- **The pictures of the states** come from given answers (`frontend/e2e/films.ts`). The page of a series is built on the server,
  so `openWithFilms` opens the list first and changes the answer of the page's own data on the way to the browser.
- **Five accepted pictures changed**, compared one by one with those of `8572038`: `admin-series-one-lesson-4`, `admin-items-one`,
  `admin-series-link-check`, `admin-series-video-gone` and `admin-series-missing`. In each of them only the word «فيديو مرفوع»
  is new and the line «رفع الفيديو في مرحلة لاحقة.» is gone. They wait for Ahmed again.

## Preparing (T020 to T023, T028)

- **What is stored is looked at once more**: after every file the worker asks the public storage for its size. A test that
  drops one byte on the way ends the try.
- **20,000 × 20,000 pixels end as `VIDEO_FORMAT`**, not as `VIDEO_TOO_BIG`: ffprobe itself refuses the head of such a file. A
  film of 5120 × 2880 has an honest head and ends as `VIDEO_TOO_BIG`.
- **0.905 GB an hour is the ceiling**, reached by a film in which every pixel changes in every picture. A film like a lesson,
  a still background with a moving figure, came to 0.21 GB (SC-006 asks for at most 0.9 GB for the test film).
- **The percentage** goes through all steps of a try. The first step is `CHECKING` and the last one `STORING`; the tests of
  Gradex that expected the levels one after the other are named in the commit.
- **An interrupted release costs a film one of its three tries**, as research R4 decided. The runbook and `release.sh --status`
  say it before Ahmed approves one.

## The keys (T024)

- `deploy/test/look-for-keys.sh` looks into every `/proc/*/environ` of the worker's container for more than three checks. It
  ends with 1 when it reads a key, and with 2 when it saw no worker or too few checks.
- **Tried by hand with the image**: 0 as it is built, 1 with the program readable (mode 755), 1 with the check in a shell put
  back, 2 without a worker. The Docker of my computer refuses every program under `no-new-privileges`, so that line was left
  out there. The whole runs in the rehearsal, part `install`.

## Finishing (T025 to T027)

- **Folders of earlier tries are found by `processing_attempts`** instead of a list from the storage: every try that ended has
  its row there, also one that was killed. The hourly run looks at the films of the last 24 hours only.
- **The worker ends in this order**: the queue of films takes no new one, the film at work is stopped and clears what it
  stored (up to 30 seconds), then the other queue.
- **Trying again** (T027) asks no storage and writes no proof: the worker compares the original with the first proof while it
  fetches it. For every other kind of file it is as before. 409 for a film that was removed, and for a reason that lies in
  the file. An unknown reason counts as one that cannot be helped.
- **Each new test was seen failing** with a change of the code that it guards.

## The server (T029)

- `host-check.sh` has two new names, `film-stuck` and `films-waiting`. `faults.sh` causes each of them twice, and shows eight times
  that something is no fault: a row that moves, a retry of a moment ago, films that wait for an admin's yes, films that
  failed.
- **The 24 hours of a film that is prepared** are counted from the end of its first try when there was one. A single try
  ends after 12 hours, so a film that is tried again and again is named after 36 hours at the latest.
- `files-not-cleared` counts every kind now. A film that never became ready has 6 hours instead of 30 days.

## Into the lesson (T030 to T032)

- **`MoveReadyFilms` in the worker, every 5 seconds**, one transaction for each lesson. One that fails does not hold up the
  others. The question about a film without sound is asked under the lock of the lesson, so publishing a draft in the same
  moment does not slip through.
- **The yes** (`POST …/video-upload/:assetID/acceptance`) is the same move with the admin's name. 409 `unsupported-state-transition`
  for a film that is not ready, 409 `edit-conflict` when the lesson waits for another film or for none, 200 the second time.
- **A form that does not know our film cannot take it away**: until T046 every other source or link answers 409, as the
  contract says for a request without `own_video_asset_id`. `ReviewVideo` answers 422 for such a lesson.
- **The audit event is `VIDEO_READY`**, with who sent the film, what it replaces and whether it has sound, and no address.
- **`updated_at` moves only for a published lesson**, because it is the date of the site map.
- **Test turned round on purpose**: `publicsite/series_integration_test.go` said that a film of ours is not offered.
  `own_video_integration_test.go` beside it says what is offered.

## The player (T033 to T040, T043, T044)

- **One set of rules for sound and film.** `use-audio.ts` became `use-media.ts`: the machine of 003 for any media element.
  `useFilm` gives it the picture's source. The provider holds both, and the one that played last has the lock screen and the
  other tabs. No test of 003 changed.
- **What the device remembers** (`alshimy.listening.v1`) has three new fields that may be missing: place and length of the
  film, and that it was used last. An entry from before is read as it was. Taking «سمعته» back clears both places.
- **Handing over inside one visit goes by the place itself** and not by the memory, because the memory offers no place in the
  last half minute of a lesson. After a reload the rule of 003 holds: such a lesson begins at 0.
- **Two faults that only the browser showed**, each with a unit test now: the second film of a visit stayed paused with
  «بيحمّل…», because hls.js was at hand and its source came in the same moment as the press; and «صوت فقط» near the end
  began the lesson again.
- **hls.js tries for about half a minute** before it calls a storage that does not answer an error. Until then the ring turns.
- **Full screen** is the browser's own, with its own buttons, and only there. On an iPhone it is Apple's.
- **`VideoObject`** of our film names the file (`contentUrl`, the list of all levels) and the film's own length. Google's page
  asks for the file where there is one and allows an M3U8. With YouTube it is the player's address, as before.
- **A word that contracts/ui-routes.md does not have**: «افتح الدرس التالي», the name a screen reader hears for the button at the
  end of a film. In the sound panel the button is «شغّل الدرس التالي», but here it only opens the page.
- **Not tried**: a real iPhone, a Mac and Safari. Apple's own player is covered by unit tests of the address, the place and the
  change of quality; T064 tries it on the devices.

## The sound of a lesson, and a note for 006 (T041, T042)

- The rules were there with T025 and T032. T041 found nothing to repair; its tests stay.
- **For 006: a lesson's sound can be one of two.** `sound` in the admin's answers is `file` (uploaded by hand, `audio`), `video`
  (made from our film, `own_video.sound_url`) or null. Whoever counts lessons without a sound asks `sound` and never
  `audio_asset_id` alone.

## From YouTube to our film and back (T045 to T048)

- **A film leaves a lesson only when the request names it** (`own_video_asset_id`). A form that was opened before the film came
  gets 409 `edit-conflict`, and the film is still there.
- **`previous_youtube_video_id` lives as long as the film does.** Sync and import count that video as used, so no second
  lesson comes. Another source empties it.
- **The window of D14 comes after the refusal of `BR-C3`**: nobody is asked about a film that would stay anyway. The form sees
  that by itself; the server refuses it too, as before.
- **Test turned round on purpose**: `TestVideoSource` in `service_integration_test.go` expects `OWN_VIDEO_NOT_READY` where it
  expected `VIDEO_SOURCE_NOT_AVAILABLE`.
- **A film that another admin sends** while a panel is open shows after the next load, not by itself: the page asks only
  while it knows of a film on its way (contract, "Tables").

## Deleting (T049 to T051)

- `DeleteRetiredFilms` in the hourly run: a film that was ready 30 days after it left its lesson, one that never was at the
  next run. Folder and Cloudflare first, then the original, then `files_deleted_at`. Anything that fails leaves the film for the
  next run and holds up no other.
- **A film that somebody works on waits** for the end of the claim, of the check as of the preparing. A test puts files into the
  folder of a film that was removed meanwhile.
- **An upload that never ended** belongs to the clean-up of uploads. `pending:…` never goes to the storage as a version.
- **Originals go 30 days after the film was ready**, by the end of the successful try. One constant, `FilmOriginalRetention`.
- **Seventeen changes of the code were tried**, each of a rule in "back to YouTube" and "deleting". Sixteen made a test fail at
  once. One did not, the waiting film of a lesson in the trash, which `DeleteItem` lets go of before. The line stays,
  because data-model.md asks for it, and has a test now.

## The rules at Cloudflare, and the rehearsal (T052, T053)

- **`product-guard.sh`, check 4**: names of programs and libraries that fetch from YouTube, and the address of its files, in the
  code and in the lists of packages. Tried with four planted names (a Go module, three npm packages, a line of a
  Dockerfile): each was found, and words that only look alike were not.
- **The names of Cloudflare's fields** in `deploy/r2/README.md` were read from its pages on 2026-12-25. "Respect origin" of the
  contract is called "Use cache-control header if present, use default Cloudflare caching behavior if not" there. The same
  pages say that Cloudflare keeps a copy of its own for each `Origin`, so an iPhone's copy never reaches hls.js.
- **`media-rules`** in `host-check.sh` asks for one published film. Without one, or without any answer, it says nothing. The same with an
  answer that is not the film (404, 5xx, a refusal): the way out is to clear all copies, and during a fault of the storage they are what still plays.
  Such an answer is called **`media-storage`** since the review of `b506293`. `faults.sh` causes each of the two twice (no header, another
  site's header; 302, 403, 404, 503) and shows twice that something is no fault.
- **The rehearsal has a part `film`**, also for each release: a film drawn by the site's own image is uploaded in the browser,
  prepared on the server, published and watched. `media.alshimy.com` answers other sites there by `cors-public.json`.
- **Seen failing with that file emptied**, with the same Caddyfile and MinIO as in the rehearsal and hls.js in Chromium: with the file
  the film plays, without it the browser refuses the first list. The whole rehearsal was not run twice for it. It runs in CI
  only; it cannot run on the machine where this was built.
- **A fault of 009 that one rehearsal showed**: `host-check.sh` by hand and the one of the timer wrote the same half-finished file,
  and the second one stopped with an error. Each run has its own file now. `faults.sh` ends another run in the middle on
  purpose; a small copy of the old check failed in the same way as the rehearsal, and the new one does not.
- **The part `film` broke the part `faults`**, which both rehearsals of `855a9cb` showed: they ran together there for the first time.
  "Films wait for a day in which none was at work" cannot happen on a day on which the rehearsal itself prepared one, so `host-check.sh`
  rightly said "fine". `faults.sh` now makes that film two days old for these rows and today's again after them. The check did not
  change. Its queries and all rows about emails, files and films were run here against a database with such a film: the old test stops
  where CI did, the new one goes through its 21 looks.

## The whole on a laptop (T054)

**The site while a film is prepared (SC-004).** A film of 900 seconds, 1080p, 1.68 GB, was prepared by the run's own worker. Meanwhile
Lighthouse looked at a lesson with our film and at one from YouTube, on a phone's settings, and 200 answers of four public pages were
asked for, four at a time. The program that prepares had two processors, as in `deploy/compose.yaml`.

| | Our film | YouTube | Half of the answers | 95 of 100 | Slowest | Wrong |
|---|---|---|---|---|---|---|
| Before | 87 | not asked | 58 ms | 90 ms | 177 ms | 0 |
| At 2 to 19 % | 87 | 85 | 69 ms | 108 ms | 215 ms | 0 |
| At 19 to 27 % | 87 | 87 | 62 ms | 102 ms | 145 ms | 0 |
| At 27 to 35 % | 86 | 86 | 61 ms | 101 ms | 135 ms | 0 |

Accessibility was 100 each time. The film was ready after 328 seconds. The budget is 85 and 500 ms, so the score has little room: it is the
same without a film being prepared, and comes from the page itself (its largest part is there after about 4 seconds on the slow line
that Lighthouse plays).

An earlier measurement, without the limit of two processors, gave **46** once, in its first round, and 85 to 88 in the six others. In that
round the measuring browser itself had next to no processor (Lighthouse's own mark for the machine was 336 instead of about 2,000),
and the page's own answers stayed fast (95 of 100 in 152 ms). On a visitor's phone nothing competes with the page. The number that
counts is the server's, in T062.

**Kept tests.** CI runs all of them on every push. Which tests were turned round, and why, stands in plan.md and in their commits.

**What is shipped.** Everything that was added since `ea0ae06` was searched. No key, password or address of a storage. The only real
addresses are alshimy.com and media.alshimy.com, which are public, YouTube's, and pages of documentation. "R2" is in no word that a
screen shows (`strings.test.ts` checks it).

**Size of the code**, `ea0ae06` to the end of this part, without pictures:

| | Added | Taken out |
|---|---|---|
| `backend`, without tests | 4,443 | 4,613 |
| Its tests | 7,669 | 6,042 |
| `frontend/src`, without tests | 3,067 | 591 |
| Its tests, in the browser too | 2,718 | 53 |
| `deploy`, `scripts`, `.github` | 453 | 44 |

So the server's code is smaller than before, although it can do more.

## The quickstart from the first line (T057)

Walked on 2026-12-25 on a new clone with a Docker stack of its own, and all of it taken away afterwards. A small program pressed
the buttons in Chromium, so what is written here was seen and not only read.

| Step | What happened |
|---|---|
| First stack and first admin | **two faults, both older than 005 and both repaired**: the example key for waiting emails had the wrong length, so `api` and `worker` never started (`local_stack_test.go` checks it now); and the command for the first admin did not name everything the program asks for, so it runs inside the stack now |
| A1 | an MP3 and a PDF by hand: ready. The suites ran in the worktree and in CI, not once more in the clone |
| A2 | the line at the bottom goes on on another page; 20 seconds without network: goes on by itself; a closed tab with 42 of about 73 parts sent: goes on after the same file is chosen; a picture called `.mp4`: a sentence and no request; giving up: the lesson is as before |
| A3 | three films, one is prepared and two wait; an MP3 meanwhile is ready after 5 seconds; the worker was killed, and the first film began anew after 195 seconds, before the others; ready in the order 1, 2, 3 |
| A4 | the film plays in the form of the draft; at 390 and 1440 px nothing of it is asked for before the press; keyboard only, 480, full screen, «هنكمّل من 1:00» |
| A5 | «صوت فقط» goes on at the same second (63.9 and 64.1) and on the front page; an MP3 by hand is heard, and after «شيل» the film's own sound is back; a film without sound asks, and one with Opus is refused with its sentence |
| A6 | **not by hand**. `admin-own-video-back.spec.ts` does the same with the fake YouTube, and the sync with a film in the lesson has an integration test |
| A7 | folder and original are gone |
| A8 | **not here**: the rehearsal runs in CI, with the new part `film` |

## For 006, the dashboard and the emails (T056)

- **"A video failed"** is an event that 006 can take from the database: a film of a lesson in `PROCESS_FAILED` whose lesson
  still waits for it. Its reason is one of the reasons in contracts/http-api.md; the words for each are in `lib/strings.ts`
  under the own video of a lesson. An error of ffmpeg is never a reason and must not go into an email.
- **A film without sound that waits for a yes** is the second thing an admin may want to hear about. It is no failure.
- **«التخزين (R2)»** on the dashboard artboard names a technical part (FR-044). Recommended: «مساحة الملفات». A test over all
  interface words refuses "R2" as soon as somebody writes it.
- **For a number on the storage**: the sizes are in the database (`size_bytes` of originals); the prepared films are not
  counted there. Only the storage itself knows them.

## Pictures (T055)

Each picture exists at 390 and 1440 px, light and dark, in `screenshots/`.

**Ahmed accepted all of them on 2026-12-25**, in two steps, and they are baselines now:

- From CI's pictures of `6b2266f`: `admin-series-films`; `admin-film-empty`, `-sending`, `-away`, `-waiting`, `-preparing`,
  `-ready`, `-silent` and `-failed`; the five pictures with the changed form of a lesson (`admin-series-one-lesson-4`,
  `admin-items-one`, `admin-series-video-gone`, `admin-series-link-check`, `admin-series-missing`); and `privacy`. In «تلغي
  الفيديو ده؟» he wanted «رجوع» on the other button.
- From those of `74cf408`: everything in this table, and the styleguide, which had no baseline before.

| Pictures | What they show |
|---|---|
| `lesson-own-closed`, `-playing`, `-quality`, `-audio` | a lesson with our film: before the press, playing, the list of the quality, sound only (D1 to D5) |
| `lesson-own-resume`, `-ended` | going on from the last place, and the end with the next lesson (D6) |
| `lesson-own-broken`, `-unplayable`, `-silent` | the storage does not answer, a browser that plays no film, a film without sound |
| `admin-film-new`, `-stopped`, `-queued`, `-theirs`, `-checking`, `-soundless` | more states of «فيديو مرفوع» (D7 to D13, D18, D20) |
| `admin-film-cancel`, `-replace`, `-back`, `-remove` | the four windows before something is lost (D14), the first one with «رجوع» |
| `admin-film-sound` | a sound file by hand was taken away, and the film's own is back (D16) |

- **The film in the pictures is a test picture of ffmpeg** that stands still, on a lesson of the test data. The states are written
  into the server's answer, so that a picture does not depend on how fast something is prepared.
- **Not in a picture**: an upload that another admin overtook, each single reason of a failure (one stands for all), and the table
  of single items (D17), which has the same badges as `admin-series-films`.
- **Two faults that the pictures showed**, both repaired: on a desktop the list of the quality opened beside the buttons
  (it has a line of its own now, and `own-video.spec.ts` checks that it stands under them); and in «هيترفع بعد …» the number and
  the end of a file's name were swapped («mp4.4»).

**Why two runs differed.** Both variants of both pictures were made here on purpose, with the same bytes as in CI.

- `admin-film-cancel-1440-light`: the pictures were meant to be taken with reduced motion, but `playwright.config.ts` named it
  where Playwright ignores it. So the page still scrolled smoothly when the window opened, and stopped at 42 or at 0 pixels,
  depending on the speed of the machine. `3c74f4b` waited for the window and not for the page behind it. The setting stands in
  `contextOptions` now, and each picture checks that the page sees it.
- `home-promo-390-dark`: one point at the edge of one letter. The page was painted, then the day of the last lesson was written
  over, the browser painted only that part anew, and the edges of what was there before got another shade. The same happened to
  `lesson-own-playing`, with two variants in five tries. The pictures are painted in whole tiles now
  (`--disable-partial-raster`), and that one was the same five times of five. The front page also stays unpainted until the words are there.
- `lesson-own-…`: the number in the two turning arrows was drawn before its font was there.

**Two pictures of `admin-series-missing` are not the bytes that Ahmed accepted**, and the check is green all the same. At 1440 px 9
points (light) and 7 points (dark) at one corner of the lesson's form have another shade, by 1 of 255. The accepted ones were painted
in parts and CI's new ones in whole tiles: the same page without `--disable-partial-raster` gives the accepted bytes, and with it
CI's. The other accepted pictures are the same to the byte. The check does not see it, because Playwright's comparison leaves out a
difference in colour that is too small to notice (`threshold`, 0.2 by default). So "any changed pixel" in `baselines.spec.ts` means any
pixel that looks different. The two baselines stay as he accepted them.

**Time in CI.** The browser tests reached the 40 minutes of their job with every test passed, and the pictures would reach their
60. Each is two jobs now, with the limit as it was and no test left out.

## Findings on part 2, repaired with part 3

- **Giving up a film that goes on and waits for its turn** takes what arrived of it from the server too. The browser knows the
  upload from the moment the file is chosen, not only once it is its turn.
- **Back out of the panel asks while a film is sent.** The menu of the site and signing in lead into the panel by a page load
  now (`enter.ts`). Links inside the panel stay as they were. One way is left: from the panel to the site by «عرض الموقع»,
  Back, a new upload, and then Forward goes on without a question. The parts that arrived are kept there too.
- **A full disk while a film is looked at** is recorded as the storage and tried again. The words were read from the image's own
  ffmpeg on a disk of 16 KB.
- **Found on the way, older than 005**: `returnTo` after signing in could still name another host once the browser had taken the
  dots out of the path. It is refused now, with a test that failed before.

## The part that the test of a cut upload missed

`admin-upload-resume.spec.ts` failed once in CI: part 8 of 8 "did not arrive". **The upload loses nothing; the test counted too
little.** It counted the answers that a page heard. The old tab still sent the last part while it was being closed, storage took it,
and the answer was lost with the tab. The second tab asked storage, saw the part, and rightly did not send it again. Made here on
purpose: the same red line, storage holding part 8 at its full size, and a file that became ready.

- **A file without its last part cannot become ready.** Before the parts are put together the server compares their number and
  their sizes with what storage lists, and the worker compares the SHA-256 of the whole before it publishes. With a browser
  that was made to forget the last part the upload ended as failed.
- **The test now loses an answer in every run**, closes the tab while the line is cut, and takes what arrived from what
  the server tells the second tab. It expects more than before: nothing that was answered for is gone, and each part that storage
  lacked is sent once. Twelve runs of twelve passed, and more with two processors only.
- `admin-own-video.spec.ts` counted the same way and would have failed one day. Both share `e2e/parts.ts`.

## The place that a pause could lose

Comparing the accepted pictures here showed `lesson-own-resume` twice with the bar at 0:00 under «هنكمّل من 1:15». It was no fault of
the picture. Chrome says that a film stands at 0 when it is paused in the moment in which it goes to its first place, and plays on
from the right place afterwards. Our player believed it: the bar went to 0:00, and the device forgot where the visitor was. The
moment is a few thousandths of a second on a desktop, and longer on a slow phone.

`use-media.ts` now knows where the element was sent, and does not take a 0 from a paused element that was sent elsewhere. The test
in `own-video.spec.ts` pauses in exactly that moment; it failed before. The sound of 003 was tried in the same moment: Chrome names its
place rightly.

## Films of few pictures a second

On `c1c8589` five pictures of one run waited until their time was over: the film was sent to 1:15 and never arrived. The run of the
same commit beside it was green. **The pause fix `5a48ab1` is not the cause**; it only reads what the element says.

- **The cause is in the test film.** It showed one picture a second. ffmpeg holds back a number of pictures before it writes them,
  and with one a second that is many seconds, so it wrote the sound into pieces it does not belong to. Where exactly depends on the
  machine and changes with every film: in 12 of 40 copies made here the sound of 1:15 lay in another piece than its picture. A paused
  film then waits for that sound for ever. With such a copy the red pictures of CI were made here, with one of the good ones
  180 tries passed. Each job draws its own film, which is why one run was red and the other green.
- **The worker had the same fault, and that one matters.** A film with one drawing under a voice, a usual form of older lessons, was
  refused as a file that cannot be used, because the sound filled the first piece and no picture was found in it. The worker now writes
  at least 10 pictures a second (at most 30, as before), and shows each picture as often as that needs. Repeated pictures take next to no
  room. `TestEachPieceHoldsTheSoundOfItsPicture` failed before. Films with 5, 25 and 30 pictures were right before too.
- **A long stretch without a new picture** (the reviewer's finding on `4f37981`) needs more than that: a page of text or a slide that stays
  under the voice. ffmpeg writes the repeats only when it has found the next picture, and after 10 seconds it no longer waited and wrote the
  sound of the whole stretch into one piece. Two changes in `filmArguments`:
  - `-max_interleave_delta 0` for each level: sound waits for its picture, however long.
  - The film is opened twice, once for the picture and once for the sound. With one reader all sound of the stretch lies in memory until
    the next picture is found. The reader of the sound now stops while the picture is behind.

  Measured with the shipped ffmpeg 8.1.4 in a container with the limits of the worker (2 processors, 2 GB), 720p with 30 pictures a second,
  the most that `ffmpeg` held:

  | Stretch without a new picture | One reader | Two readers |
  |---|---|---|
  | 10 minutes | 269 MB | 216 MB |
  | an hour | 572 MB | 238 MB |
  | 4 hours less 100 seconds, about the longest film there may be | 1.4 GB, and 1.9 of the 2 GB with the copies of files that Linux keeps | 253 MB |

  An hour took 11:49 minutes with one reader and 12:20 with two. In the films of ten minutes and of an hour each piece holds the sound of its
  picture, 208 and 1,208 pieces. The runs of four hours were stopped after 44 and 18 minutes of the film, when the memory no longer grew, so
  their pieces were not looked at. `TestEachPieceHoldsTheSoundOfItsPicture` has three more films: a minute
  without a new picture, a new one every 8 seconds, one for the whole of it. All three failed before.
- **A film whose picture ends long before its sound** (left open here, repaired with 006: `specs/006-ask-the-sheikh/review-notes.md`). Some programs give the last picture no length of its own, so the file says
  that the picture ends there. With 10 seconds of picture and 90 of sound the list ends after 10 seconds and its last piece holds the rest of
  the sound; «صوت فقط» is whole. With a single picture of a thirtieth of a second the film is refused. It was so before, and it needs a rule
  of its own (step 8 measures each stream against itself), so it is not in this repair. Proposal: the last picture stays until the sound ends.
- The test film has 10 pictures a second now as well: 32 copies, made with one to twelve processors, are all right. The pictures are the
  accepted ones, and no waiting time was changed.
- A wait for the film that fails now says where the film stands, what is loaded and which pieces were given last. With a faulty copy it
  shows the hole in the sound at once.
