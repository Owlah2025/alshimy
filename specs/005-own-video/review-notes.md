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
