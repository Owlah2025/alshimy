---
description: "Task list for 005 Our Own Video"
---

# Tasks: Our Own Video

**Input**: Design documents from `/specs/005-own-video/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: requested ("Keep the existing tests of the parts we keep", constitution VII). Tests come before the code they cover.

**Do not start** before this plan is reviewed and merged. Part A needs no answer from Ahmed: the assumed answers are built,
and Q2 (originals) and Q3 (levels) are one constant each. Nothing goes online before Q1 and Q2 are answered (T060).

**The two parts**

| Part | Tasks | Needs |
|---|---|---|
| **A. Can be built and tested locally** | T001–T057 | a laptop with Docker, and CI. No account and no key. One exception: T055 needs Ahmed's eyes |
| **B. Needs Ahmed** | T060–T066 | his answers, the server and the storage of 009, two rules at Cloudflare, one real lesson, phones |

**Rules for the builder**

- Read the constitution, `docs/product/` and this feature's documents first. [plan.md](plan.md) begins with what happens to
  each existing part; a part that is not in the table is not touched.
- The pipeline is Gradex's. Change what the table says and design nothing beside it. No signed or protected playback (`BR-C6`).
- A test of a part we keep changes only where a name goes. The tests that say "there is no video yet" are turned round on
  purpose; [plan.md](plan.md) has the whole list, and each is named in its commit. Never relax another check, a limit or a
  guard.
- Films for tests are made by ffmpeg inside the test: drawn figures and tones, title «درس تجريبي …». No real lesson, no film
  from the internet, and never one from YouTube (`BR-C8`).
- Every route goes into 001's frozen list and the sweeps in the same commit, and a removed route leaves both.
- The repository is public: no key, no real address of the storage, no real file name in a file, a log, a picture or a pull
  request.
- Interface words go in `lib/strings.ts` and in a list in `review-notes.md`. Tokens only, logical CSS only. No screen says "R2".
- Small commits, Conventional Commits. Do not merge.

---

# Part A. Can be built and tested locally

## Phase 1: Setup

- [x] T001 The reviewer's note of 2026-12-23 on PR #9: a test in `backend/internal/httpapi/` that the service gets a deadline of at most 25 seconds on `POST /admin/youtube/confirm-missing`, `POST /admin/series/:id/sync` and `POST /admin/series/:id/confirm-missing`. The limit itself is there already, on the whole group (research R18). Each case is seen failing once with its `answerInTime()` taken out, and the answer to the reviewer says both
- [x] T002 Compare `main` with `ea0ae06`: A1–A9 of [spec.md](spec.md), the next migration number, the parts table and line counts of [plan.md](plan.md), the accepted pictures that show «رفع على R2». Correct the documents of this feature before any code when something moved
- [x] T003 `backend/Dockerfile` to Alpine 3.24 with ffmpeg 8.1. A stage `media-test` on `runtime-base`, never shipped and never the last one, holds the test program of `internal/media` (`go test -c -tags=integration`); the CI job `integration`, which has PostgreSQL and Redis, builds it and runs it with `docker run --network host`, and it fails when ffmpeg is older than 8.1 or a test was skipped. The other jobs keep Ubuntu's ffmpeg. Try there, results in `review-notes.md`: MP3 length and publishing of 002 unchanged; HDR to standard colours, upright, 60 pictures, several sound tracks, PCM and MP3 sound in a film, cover picture as first stream; the most memory seen for 4K (FR-039, research R15, R16)
- [x] T004 [P] `docs/product/ARCHITECTURE.md` §3 (one film at a time, weight of the worker), §4 (new columns, `media_assets`), §5.4 (worker), §6 (folder, levels, sound in one run, originals, rule for other sites, cache rule), §9 (limits), §13; `docs/product/PRD.md` §5.2 and OQ-3 with Ahmed's answers when they are there; `docs/product/BUSINESS_RULES.md`: `BR-C6` stays, `BR-C7` as in Q8 (always made, a file by hand is the one that visitors get), still `[PROPOSAL]`; the sentence in `specs/002-content-admin/data-model.md` that 005 needs no migration (FR-045)
- [x] T005 [P] `docs/product/OPERATIONS_COSTS.md` §1, §3, §4 from research R14: the price of storage with its date, 100 and 1,000 hours with and without originals (they are more than five times as much, not twice), no second copy; `specs/009-deployment/` edge.md, `deploy/r2/README.md` and its T066, which say that the public storage needs no rule for other sites and Cloudflare none for the cache (FR-045, SC-011)

---

## Phase 2: Foundational (blocking)

**Goal**: less code, and everything works as before. T006 and T007 can be merged by themselves; T009 needs a release with
the maintenance page.

- [ ] T006 Take out the preparing of later levels: first the tests that stay are rewritten as [plan.md](plan.md) says ("all levels or none", "small originals", the case of `enhancement_drain_integration`), then `media/auto_recovery.go`, `enhancement_drain.go`, `cmd/enhancement-drain`, `db/enhancement_intents.go`, the halves of `worker.go`, `service.go`, `outbox.go`, `recovery.go` and `processor_ffmpeg.go`, route `retry-enhancements` (with 001's frozen list and 002's contract), `MEDIA_AUTO_ENHANCEMENT_RECOVERY_ENABLED` in the code and in `deploy_env_test.go`, the program in `backend/Dockerfile`, `ci.yml` and `scripts/expose-guard.sh`. Every other media test passes unchanged
- [ ] T007 Take out thumbnails, copies between lessons and signed reading: `media/thumbnail*.go`, `media/copy.go`, `storage/thumbnail.go`, `cmd/worker/thumbnail_cleanup.go`, their loops, the thumbnail's branch of the upload in one piece with `PresignPutSizedURL`, `PresignGetURL*`, `PresignGetDownloadURL`, `DeliveryStore`, with their tests. From `storage/copy.go` only `CopyObjectVersion`, `copyObjectInParts` and `copiedObjectIdentity` go; `escapeKey`, `splitKey`, `copySourceError`, `ErrCopySourceGone` and `SingleCopyMaxBytes` move to `storage/public.go` unchanged, with a test that `PublicURL` gives the same addresses as before. `BeginUpload`, `CompleteUpload` and `PresignPutURL` stay for catalogue loads and the tests. A line in `scripts/product-guard.sh` keeps the words of signed playback out (FR-025, `BR-C6`)
- [ ] T008 [P] Integration tests for the migration in `backend/internal/db/`: up, up, down, up; no existing row changes; every rule of data-model.md refuses what it should (`r2` without a film, a film with another type, ready without an address, an address in another film's folder, sound on a PDF, `PLAYABLE`); `public_items` has its columns in the old order and with their old types, and one more, and the three lengths in their order; down refuses while a lesson has a film, and leaves the view of `0004` letter for letter
- [ ] T009 `backend/internal/db/migrations/0005_ownvideo.{up,down}.sql`, `schema.go` and the tests that name the version, per data-model.md. In the same commit what the new rules ask of the code, or every kept test with a film fails: a film is stored as `PUBLIC` by a rule of its own, apart from `AssetKind.Public()`, which chooses the publishing step; the last transaction writes the address that the processor names, and the processors of the tests name one. A lesson with `r2` and no file in `publicsite/series_integration_test.go` becomes one with a film. The real processor names an address only from T026 on; until then no film reaches it (T013)
- [ ] T010 With tests first: `storage/public.go` writes a file of a folder with its headers and deletes a folder; `DeletePrefix` says which files were refused; `edgecache/` clears a folder with one request, up to 100 folders in one, at most 5 requests a minute. A test that fails when `edgecache.Store` does not override the new method (FR-033, research R11)

**Checkpoint**: sound, PDFs and pictures work as before; no film can be uploaded yet.

---

## Phase 3: User Story 1 - Upload a video to a lesson (P1)

**Goal**: a film arrives whole and belongs to its lesson. **Independent test**: quickstart A2.

- [ ] T011 [P] [US1] Tests of routes and service, integration, in `backend/internal/httpapi/` and `internal/content/`: a film needs a lesson that exists and is not deleted; other kinds refuse one; the lesson waits for it from the first answer; a second film to the same lesson retires the first; the same `client_request_id` goes on; another admin sees it, removes it and cannot continue it; the last step twice; an upload over 7 days, before and after the clean-up; 4 GB exactly and one byte more; 512 parts; removing in every state, twice; after a removal, a second film or the deletion of the lesson the next address for a part is refused and the parts are gone after one clean-up, whoever began the upload; an upload that was removed while it is being checked never becomes ready; each state of data-model.md with the words of the contract; `version` of the lesson never rises; audit events; student 403, signed out 401 (FR-001, FR-003, FR-004, FR-006, FR-007, FR-036)
- [ ] T012 [P] [US1] `backend/internal/media/format.go`, `trusted.go`, `limits.go` with tests first: MOV and M4V by their first bytes; an MP4 that is called MOV and the other way round; HEIC, AVI, MKV, a picture and an HTML page with the name of a film, each stored as `CONTENT_TYPE_MISMATCH` and answered as `NOT_A_VIDEO`, while the other kinds keep their reasons; the limit of 4 GB (FR-001, FR-037)
- [ ] T013 [US1] `POST /admin/uploads` with `item_id`, `last_part_at`, `DELETE /admin/items/:id/video-upload/:assetID`, `GET /admin/video-uploads` (also in `auth.AskedByItself`, with its line in `TestOnlyWorkIsActivity`), the new fields of a lesson and of the lists, and `media/upload_status.go` with every state, `before`, `reason` and `retryable`; in `backend/internal/media/service.go`, `internal/content/own_video.go`, `internal/httpapi/`. Deleting a lesson or series retires a film on its way. No address and no internal state in *upload*, except the address of a film that waits for an admin's yes (`no_sound`). A lesson inside the answer for its series has the same fields as the lesson alone, with a test. `dispatcher.go`: the jobs of films go to the queue `video`, which nobody serves before T026, so until then every film stays «مستني دوره». `frontend/e2e/global-setup.ts` changes from scan mode to `TRUSTED_UPLOAD`, the mode of the site, and the existing specs stay green (FR-004, FR-006, FR-007, contracts/http-api.md)
- [ ] T014 [US1] A second lane for checking films in `backend/internal/media/multipart_verification.go`, with a claim of 3 minutes that is renewed. Tests: while a large film is read, an MP3 is checked and ready; a worker that is killed during the check, and the check runs again within 5 minutes (FR-008, FR-011)
- [ ] T015 [US1] `frontend/src/lib/upload/` with tests first: kind `VIDEO`; first bytes before sending; a part is given up after 60 seconds without movement and not before, with a clock that the test moves; two minutes of waiting, then «كمّل»; a lost answer to the last step sends nothing again; «إلغاء» tells the server; asking every 10 seconds, and no verdict without an answer; without `AbortSignal.any`; SHA-256 in `sha256.worker.ts` gives the same value as today's code. The Web Worker is started in the provider and handed in like the other helpers: the build of the unit tests refuses `import.meta` in `lib/**/*.ts` (FR-001, FR-002, FR-003, SC-002, research R7)
- [ ] T016 [US1] `frontend/src/lib/upload/upload-provider.tsx` in `app/admin/layout.tsx`: one film after the other, going on over pages, stopping with the session, the question before closing, «عرض الموقع» in a new tab and one sentence more in the window of «خروج من كل الأجهزة» (`own-sessions.tsx`) while something is sent; `components/admin/upload-line.tsx` for D18 (FR-005)
- [ ] T017 [US1] `frontend/src/components/admin/own-video-field.tsx` in the forms for lessons and single items: every state and reason of contracts/ui-routes.md, D7–D11, D13 and D20 (its buttons «شغّل الفيديو» and «حطّه في الدرس» with T042). The panel opens on «فيديو مرفوع» when there is a film or one on its way; choosing it is no edit and sends nothing. The unit test that no interface word says "R2" (FR-006, FR-015, FR-044)
- [ ] T018 [US1] Badges and the column for sound in the lessons table of `series-editor.tsx` and the list of single items, asking every 10 seconds only while something is on its way; a film that leaves the answer makes the page read that lesson again, for its row and for an open panel, which merges it by the rules of ui-routes.md ("A panel that is open meanwhile") and keeps its version: D15–D17 (FR-006, FR-022)
- [ ] T019 [US1] `frontend/e2e/admin-own-video.spec.ts` with the local storage: a film of some 40 MB with the line cut for a minute, and cut by closing the tab; at most 24 MB sent again; another page and «عرض الموقع» meanwhile; the title saved while the box is open on a lesson that never had a film; the lesson opened again while its film is on its way; each refusal before sending; cancel, and the parts are gone after the clean-up; axe; pictures. A film that is waiting stays waiting here, because nothing prepares it yet; from T026 on the pictures of the states after the upload come from given answers (US1 scenarios 1–7, SC-001, SC-002)

**Checkpoint**: a film arrives and says «مستني دوره».

---

## Phase 4: User Story 2 - The video is prepared, and the site stays fast (P1)

**Goal**: one film after the other becomes ready, whatever happens to the worker. **Independent test**: quickstart A3.

- [ ] T020 [P] [US2] Tests for the order of work in `backend/internal/media/` and `internal/queue/`, integration, with a clock that is moved: three films, one at a time; ten waiting films do not stop an MP3; a film that waited for 20 hours still has its 12; the claim is renewed and a late worker is refused; a killed worker with two more films waiting, and the same film starts again within 5 minutes, before them; a film that waits for free disk keeps its place for an hour; the search for lost jobs between two films and during that hour changes neither the order nor `before`; ten waiting films write no failure into the log; three interrupted tries, then failed; a lost job is given out again; ten minutes without progress, recorded at once as that and not as "interrupted"; the film is removed while it waits, and in the middle: it is never prepared, gets no new job, is not counted, and the next starts within a minute; the queue and the limit that a film's job gets; `MEDIA_PROCESSING_TIMEOUT` of one second and a film that takes longer still ends ready (FR-008, FR-011, FR-012, FR-013, SC-009)
- [ ] T021 [US2] `backend/internal/queue/queue.go` with a second asynq server for the queue `video`, `MEDIA_TRANSCODE_CONCURRENCY` default 1, tested by itself, with `IsFailure`, `RetryDelayFunc` and an `ErrorHandler` that is silent for the one error "not yet"; `cmd/worker/main.go` starts and stops it beside the first only with T026; `dispatcher.go`: the limit of a film's job; `worker.go`: a claim of its own for films, 3 minutes, renewed every 30 seconds, clock from the start of the work, the limit of 15 minutes gone from all four places for films, a cause for every stop, the SHA-256 of the original loaded with the claim and a film without one refused; `recovery.go`: lost jobs; the order of data-model.md in the claim and in `before`; `retired_at` in every one of these queries (research R4)
- [ ] T022 [P] [US2] Unit tests for the arguments of ffmpeg and ffprobe and for the choice of levels, against every line of contracts/media-pipeline.md: 1080p, 720p, 600 and 360 lines, upright, 60 pictures, HDR with and without its kind, no sound, two sound tracks, cover picture, 4K upright, 33 streams; **what ffprobe finds** (two looks): sound only as Opus, FLAC, µ-law, an unknown kind or with nothing in it is `VIDEO_SOUND`; an unreadable one before a readable one takes the second; subtitles and chapters disturb nothing; the length at step 8 by the smaller of 2 seconds and 1%, with the smallest that counts, for picture and sound; **ends, not lengths**: a film whose picture begins 7 seconds after its sound, one whose streams all begin at 5 seconds, one with a left-out sound that begins before the chosen streams, one without sound whose picture begins late, a fragmented MP4 that gives no start for any stream: each passes, and the kind of pixels is read; a ProRes film passes both looks; the lists with `CODECS` and measured `BANDWIDTH` (FR-009)
- [ ] T023 [US2] `backend/internal/media/processor_ffmpeg.go` and `probe.go`: one run, both levels and the MP3, environment, limits, nice, progress by the time in the film; the original is fetched in up to three tries that go on from the byte that arrived, tested with a storage that cuts the answer once; the result is looked at before it is stored (FR-009, FR-016, FR-019, FR-038, FR-040)
- [ ] T024 [P] [US2] The hostile set, made by the test, in the image that is shipped: cut in the middle, no end, a length that lies, 20,000 × 20,000 pixels, 300 streams, a list of addresses named `.mp4`, a film that points to a second file, a picture named MOV, sound only, a kind of video that is not allowed, five hours, zero bytes of picture. Each ends in its reason within the limits, nothing leaves the container, and the next film is prepared. ffmpeg's environment has only the path. **The keys** (research R15): `alshimy-worker` in `backend/Dockerfile` with mode 0711, and in `deploy/compose.yaml` its check `["CMD", "alshimy-worker", "-check-reachable"]` (new: PostgreSQL and Redis can be reached, nothing else) instead of `nc` in a shell. The proof is in the part `install` of `deploy/test/rehearsal-server.sh`, where the real `compose.yaml` runs with a database (`services_test.sh` has none, and the worker ends there before its first check): a process with an emptied environment in the worker's container looks over at least three checks for the made-up keys in every `/proc/*/environ`; it fails also when it saw no worker or fewer checks, and is seen failing once with the mode and once with the shell put back. `services_test.sh` asks only for the mode (FR-037, FR-038, SC-010)
- [ ] T025 [US2] `backend/internal/media/scratch.go` with tests first: below size + `MEDIA_FREE_DISK_BYTES` the film goes back to waiting without losing a try; the default of 24 GiB is tested, and `backend/docker-compose.yml`, `backend/.env.example`, the end-to-end tests and the rehearsal give 2 GiB; the worker's own leftovers go before it serves either queue, nothing else in the folder does, and a start with `-check-config` or `-check-reachable` beside a working worker deletes nothing (FR-014, SC-009)
- [ ] T026 [US2] Storing and finishing, and `cmd/worker/main.go` begins to serve the queue `video`: pieces, lists, sound, `master.m3u8` last; one transaction for evidence, levels, both addresses (`public_key`, `sound_key`), length and `READY`; a try that ends deletes its folder, and a film that becomes ready the folders of all its earlier tries, with the same again in the hourly run; an original whose bytes changed ends as `ORIGINAL_CHANGED`, a film that ends too early as `VIDEO_FORMAT`, both without a second try; the reasons of contracts/ui-routes.md. Integration tests: a stop at each step leaves nothing that was told to anybody, no row of a level, and the next try succeeds; **a worker killed while it stores leaves a folder, and after the next try has made the film ready, only the folder of the film is there**, also when the first deletion fails; a film of 20 minutes that loses 5 seconds is refused, one that loses its sound in the middle too, and one whose sound ends 4 seconds after its picture is not; **a recording with a key picture every 8 seconds, cut with `-ss 9 -c copy` to a MOV, becomes ready with its whole length**, and so does a ProRes film with PCM sound; no place, device or name of the original in any public file; one hour of the test film is reckoned to at most 0.9 GB (FR-010, FR-040, SC-006)
- [ ] T027 [US2] «أعد المحاولة» for films: 202 at once, three new tries, on the proof of the first check as the recovery does it, no new row of proof; 409 when trying again cannot help; tests for each row of the table in data-model.md, `CONFLICT` and an unknown value among them. `TestTrustedRetryRevalidatesAndNeverSchedulesAScan` asks for two proofs of a film: for films it asks for one from now on, and for a changed original that is refused when it is fetched; the same test with an MP3 still asks for two (FR-015)
- [ ] T028 [US2] `backend/internal/media/progress.go`: the percentage through all steps of one try, which never goes back within it and starts again with the next (FR-006)
- [ ] T029 [US2] `deploy/`: `cpu_shares: 256` for the worker with the test of 009's compose files; `release.sh` says that a film is being prepared; `host-check.sh` for one film that is prepared for more than 24 hours, for films that wait while none was begun or finished for 24 hours, and for files that were not deleted; `faults.sh` causes each, and shows that a long queue that moves and a film that waits for an admin's yes are no fault; `RUNBOOK.md`: before a release, a film that hangs, a full disk, going back to a backup with films (FR-043)

**Checkpoint**: a film becomes ready; no lesson shows it.

---

## Phase 5: The lesson gets its video (P1, for US1–US5)

- [ ] T030 [P] Integration tests in `backend/internal/content/`: a ready film becomes the lesson's video within 5 seconds, in one step, on drafts and on published lessons; the lesson of a draft stays a draft; the film before it is retired; the YouTube link moves to `previous_youtube_video_id`, and is still there after a second film of ours has replaced the first; an admin who has the form open saves without a conflict and loses nothing; a deleted lesson gets nothing; two workers; publishing with only a film on its way is refused; an edit after it does not store the film's length as the sound's; **the marks of 004**: a hidden lesson and a draft whose YouTube video disappeared, also while the film was prepared, and a published one that may not be embedded: each gets the film, loses the mark, counts as edited by an admin and keeps its state; **a film without any sound** (FR-019): a published lesson with a YouTube video, with a film of ours and with sound only keeps what visitors see, however often the loop runs, and an admin reads `no_sound`; after the yes the film is there in one step, with the name of the admin in the audit log; a second yes changes nothing; a yes for a film that is not ready, for one that was replaced meanwhile, by a student or without signing in is refused; «شيل» and another file retire it; only a lesson that was never published gets it without a question; a hidden lesson is asked too, and the yes puts the film in and leaves the lesson hidden; **hidden while it waits, by an admin or by the daily check, and published again, also by way of a draft (published → hidden → draft → published): visitors still see what they saw before**; a draft that is published for the first time in the same moment, the question comes first; a film **with** sound still needs no yes (FR-019, FR-020, FR-021, FR-023, `BR-C3`, `BR-C4`)
- [ ] T031 `backend/internal/content/own_video.go` and its loop in `cmd/worker/main.go` per research R8; audit as the system. `POST /admin/items/:id/video-upload/:assetID/acceptance` calls the same move at once, with its line in 001's frozen list, in the permission sweep and in the test for origin and CSRF (FR-019, FR-036)
- [ ] T032 Public side in `backend/internal/publicsite/`: `video` with `source: "own"` and its levels, `has_video`, `has_audio`, the lesson's file first and else the film's sound, lengths, `GET /items/:id/playback` with `sound_is_from_video`, with the visibility sweep of 003 for a draft, a hidden and a deleted lesson and one with a film on its way; `frontend/src/lib/api/public-types.ts` (FR-010, FR-017, FR-020, FR-025, contracts/http-api.md)

**Checkpoint**: the public answers name a film that plays.

---

## Phase 6: User Story 3 - Watch it on any device (P1)

**Goal**: play, choose, go on. **Independent test**: quickstart A4.

- [ ] T033 [P] [US3] Unit tests: `quality-state` (brought back, research R1) with what is shown before and after the levels are known, one level, a stored choice that does not exist; the choice of an address for Apple's player; `listening-store` with the film's own place and length, what was used last, and old entries: sound to 5:00, film to 12:30, and a file by hand is offered from 5:00; the other way round, and the film still offers 12:30; with the film's own sound both offer what was used last, also after a reload; the dot of the lesson and «أكمل» of the series after watching only; taking «سمعته» back clears both (FR-026, FR-027, FR-028)
- [ ] T034 [US3] `frontend/src/components/media/hls-player.tsx` rebuilt on `hls-engine.ts`: hls.js's light build loaded after the press, `playsinline`, levels no larger than the panel, one second try by the visitor at the same place, `waiting` and not `stalled`; a test of its own. `components/media/hls-engine.test.ts` stays as it is: it reads `hls-player.tsx` as text, so the choice of the engine stays in that file (FR-025, FR-030, FR-031)
- [ ] T035 [US3] `frontend/src/components/player/video-panel.tsx`: D1, D2, D4, D5, D6 with the parts of 003 (`seek-bar`, `speed-button`, icons), the film's own length and not the lesson's, keyboard, full screen of the device, words for a browser that cannot play it (FR-025)
- [ ] T036 [US3] `frontend/src/components/player/quality-menu.tsx`: D3, by touch, mouse and keyboard; on Apple devices the level's own list and back to the place; remembered on the device; hidden with one level (FR-026)
- [ ] T037 [US3] `player-provider.tsx`, `lib/api/playback.ts`: one owner for sound and film, the lock-screen buttons and `tabs-channel` for what is playing; the place that is offered, also by the small player and for the next lesson, follows the rules of T033; every test of 003 for the sound passes unchanged (FR-029)
- [ ] T038 [US3] The place in the film, going on, 95% counts as heard, the next lesson is offered and does not start; the panel opens on what was used last (FR-027)
- [ ] T039 [US3] `lib/seo/json-ld.ts` with `VideoObject` for our film and the film's own length, tested with a longer file by hand, after reading Google's page for the fields it asks for; the sentence without JavaScript; the words of D19 on «الخصوصية» (FR-032)
- [ ] T040 [US3] `frontend/e2e/public/own-video.spec.ts` with a film of a few seconds: before the press no request for a film or for hls.js; play, quality, full screen, keyboard; leave and come back; sound in another tab; storage that stops answering and «حاول تاني»; upright; without JavaScript; axe in each state; the budget of the lesson page. With the line held at 5 Mbit/s the film starts within 3 seconds, and at 1 Mbit/s «أقل» plays a film of a minute without waiting (US3 scenarios 1–7, FR-030, SC-004, SC-005)

**Checkpoint**: a visitor watches our film.

---

## Phase 7: User Story 4 - "Sound only" from the video (P1)

**Goal**: M5 is done. **Independent test**: quickstart A5.

- [ ] T041 [P] [US4] Integration tests: MP3 with one channel, 64 kbps, right length and the lesson's title as download name; a film whose sound begins after 3 seconds has an MP3 with the same clock; a file by hand before, during and after the preparing; removing it brings the film's sound back; replacing a film changes its sound; no sound track at all: ready, and no list offers sound; **a sound track that cannot be read (Opus, FLAC, µ-law): refused with `SOUND`, never ready, and a published lesson keeps its video and its sound**; every public list, the playback answer and the admin's lists say the same (FR-016, FR-017, FR-018, FR-019)
- [ ] T042 [US4] The sound in the admin's answers and in the form for D16 with «اسمعه», with what T041 finds; «شغّل الفيديو» in the ready box (D12) with `hls-player.tsx`, the browser's own buttons and nothing remembered, tried on a draft; the same in the box of a film without sound (D20) with «حطّه في الدرس»; `review-notes.md` tells 006 that a lesson's sound can be either (FR-017, FR-018)
- [ ] T043 [US4] Unit tests and rules for handing the place over: from the film to its own sound and back, never to or from a file by hand; also to a lesson that the player already holds, where `machine.ts` ignores a second `load` together with its place, so it has to seek (FR-028)
- [ ] T044 [US4] «صوت فقط» in `media-switch.tsx` with T043: playing when the film played. Playwright: both ways, the small player on the next page, download name; sound to 5:00, then the film to 30:00: «صوت فقط» goes on at 30:00, and after a reload the small player offers 30:00 (US4 scenarios 1–5, FR-028, SC-007)

**Checkpoint**: "an uploaded video plays and has «صوت فقط»" (PRD, M5).

---

## Phase 8: User Story 5 - From YouTube to our own video, and back (P2)

**Goal**: every lesson can change its source. **Independent test**: quickstart A6.

- [ ] T045 [P] [US5] Integration tests with the fake of 004: a synced lesson gets our film, then sync, daily check and a video that disappeared: no second lesson, nothing hidden, no text overwritten; a lesson added by hand with a link, the same; an import that contains the earlier video says so; back to YouTube; «بدون فيديو» with and without a sound; a published lesson that would be left with nothing; «انشره صوت بس» refused; a form that was opened before the film arrived and saves another link or «بدون فيديو»: 409, and the film is still there (FR-022, FR-023, `BR-C3`, `BR-C4`)
- [ ] T046 [US5] `internal/content/items.go`: from `r2` to `youtube` or `none` retires the film that the request names in `own_video_asset_id`; `r2` without a ready film is 422 `OWN_VIDEO_NOT_READY`, instead of the code that `service_integration_test.go` asks for today (FR-022)
- [ ] T047 [US5] `youtube_import.go`, `youtube_sync.go`, `ReviewVideo`: they ask `previous_youtube_video_id` as well (FR-023)
- [ ] T048 [US5] The windows of D14, the filled-in link, D12; Playwright for the whole way there and back, what a visitor sees in between, and «مرفوع · جاهز» in the table and in an open panel without a reload. All of it from the page of the series and from the page of a single item. In a panel that was open while the film arrived: «يوتيوب» asks and changes the lesson; another link that was typed before asks too and is stored; two numbers are swapped and a title is saved without a conflict; a title that another admin changed meanwhile ends in one. **A film without sound on a published lesson**: the visitor still sees the old video, the table says «مرفوع · من غير صوت», the admin plays it, presses «حطّه في الدرس», and the visitor sees it, with no «صوت فقط» unless there is a file by hand. The same with «شيل» in that box instead: after its window only the waiting film is gone, «حفظ الدرس» saves without a question, and the visitor still sees the old video (US4 scenario 5, US5 scenarios 1–5, FR-006, FR-019, FR-022)

---

## Phase 9: User Story 6 - What is deleted is gone everywhere (P2)

**Goal**: no file stays without a lesson. **Independent test**: quickstart A7. **Nothing goes online before this phase.**

- [ ] T049 [P] [US6] Integration tests with a moved clock, looking into both storages (the tests' own, which list what they hold; deleting a folder in a real one is T010): replaced, changed back, removed, lesson deleted for good, series deleted for good, cancelled while uploading, refused by the check and then removed, removed while waiting, while being checked and while preparing, failed; nothing is written to the folder after it counts as deleted; a lesson restored on day 29 plays; one file that cannot be deleted, a Cloudflare that does not answer: not called finished, tried again; a second film of the same lesson is not touched (FR-018, FR-033, FR-034, SC-008)
- [ ] T050 [US6] `backend/internal/media/folder_cleanup.go`, `attach.go`, `content/trash.go`: folder, Cloudflare, original, then `files_deleted_at`; not while a claim lives; an upload that was never finished is deleted by its clean-up and `pending:…` is never sent to the storage (FR-033, FR-034, data-model.md)
- [ ] T051 [US6] Originals 30 days after ready, reckoned from `completed_at` of the successful try, `original_deleted_at`, the line of D12. One constant decides, so that Ahmed's "keep them" (Q2) changes one line and the sentence (FR-035)

---

## Phase 10: Polish and the whole

- [ ] T052 [P] `scripts/product-guard.sh` refuses the names of the programs that fetch from YouTube, seen failing once (FR-024, `BR-C8`)
- [ ] T053 `deploy/r2/cors-public.json`, its step and the cache rule in `deploy/r2/README.md` and `RUNBOOK.md`. `host-check.sh` asks the list of one published film for the header, skips it while there is none, and names the problem `media-rules`; `faults.sh` causes it. Not `checks.tsv`: a rule at Cloudflare must never turn a release back. In the rehearsal `media.alshimy.com` in `world.Caddyfile` takes MinIO's answer to other sites away and gives the one of `cors-public.json`, also inside the server (`world.sh`); a new part `film`, in `rehearsal.sh` and in `deploy.yml`, uploads, prepares and plays one, and is seen failing once with that file emptied. The headers of 009 are byte for byte the same (FR-041, FR-042)
- [ ] T054 The whole on a laptop, results in `review-notes.md`: Lighthouse and the answers of the site while a film is prepared; every kept test; a search for secrets, addresses and "R2" in what is shipped; the size of the code before and after (SC-004, FR-044)
- [ ] T055 Pictures of every state in contracts/ui-routes.md beside the artboards for D1–D20, at 390 and 1440 px, light and dark; the list of accepted pictures that changed. **Waits for Ahmed, still in part A**, because CI refuses a changed picture that was accepted: after his yes to D1–D20 the new ones go in as a commit of their own
- [ ] T056 [P] `docs/product/DESIGN_SYSTEM.md` (video panel, quality, line at the bottom, badges); notes for 006 in `review-notes.md`: "a video failed", and «التخزين (R2)» of the dashboard artboard without R2 (FR-044, FR-045)
- [ ] T057 [quickstart.md](quickstart.md) part A from the first line to the last on a fresh clone

---

# Part B. Needs Ahmed

**A** = Ahmed does it, **B** = the builder does it. Needs part B of 009: the server, the storage and the domain.

- [ ] T060 **A** The answers in [owner-checklist.md](owner-checklist.md): Q1 and Q2 before anything goes online, the rest with the pictures of T055; the settings screen of the iPhone for Q4. **B** writes them into spec.md, PRD OQ-3 and the documents of T004 and T005
- [ ] T061 **A** The rule for other sites on the public storage, then the cache rule at Cloudflare, with the text of T053. **B** asks a public file for both headers from outside (FR-042)
- [ ] T062 **B** The release with the migration, per the runbook. **A** uploads one real lesson of about an hour. **B** measures: arrival, checking, preparing, size of each level, memory, disk, Lighthouse and answers of the site meanwhile. Slower than SC-003: the numbers go to Ahmed with the three ways out of the plan (SC-001, SC-003, SC-004, SC-006)
- [ ] T063 **B** A film for trying is deleted with a moved date: its addresses with and without `Origin` answer 404 from two networks. If copies stay, the second way of research R11 (FR-033, SC-008)
- [ ] T064 **A** with **B** on an iPhone and an Android phone, over Wi-Fi and mobile data: play, 720 and 480, full screen, upright film, going on the next day, «صوت فقط» in the middle, ten minutes locked, buttons of the lock screen, a call in between. One film made by the newest iPhone at hand with its usual settings goes the whole way, and its sound is heard: it can hold two sound tracks. The seconds of SC-005 and SC-007 are written down (FR-025, FR-026, FR-028, FR-029, SC-005, SC-007)
- [ ] T065 **B** A release in the middle of a film on the real server: it goes on by itself within 5 minutes and the disk is clean (FR-011, SC-009)
- [ ] T066 **B** After a month: hours uploaded, storage, the bill against both numbers of SC-011, originals that went on day 30, one replaced film that is gone after day 31, warnings of the server's check (FR-035, SC-008, SC-011)

---

## Dependencies

- Phase 1 → Phase 2 → everything else. T003 before T006, so that a change of ffmpeg and a change of the code are never
  looked for at the same time.
- T006 and T007 before T009. T009 changes migration and code in one commit.
- US1 (T011–T019) and US2 (T020–T029) touch `service.go` and `worker.go`; US2 begins after T014.
- T030–T032 need US1 and US2. US3 (T033–T040) needs T032; T033–T036 can begin before with a film from a test.
- US4 needs T026, T032 and T037. US5 needs T031. US6 needs T010 and T031.
- T053–T057 need all before them. Part B needs part A and part B of 009.

**In parallel**: T004 and T005; T008 with T010; T011 and T012; T020, T022 and T024; T033 with T030; T041, T045 and T049;
T052 and T056.

**Order of value**: Phase 2 is a smaller and safer pipeline by itself. US1 + US2 + Phase 5 + US3 + US4 are M5. US5 and US6
come before anything goes online.
