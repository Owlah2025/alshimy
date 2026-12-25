# Implementation Plan: Our Own Video

**Branch**: `005-own-video` | **Date**: 2026-12-24 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/005-own-video/spec.md`

## The parts we have, and what happens to each

Ahmed's direction: reuse the Gradex pipeline that is in this repository since 001 and take only what we need. Read at
`ea0ae06`; the lines are without tests.

**Kept as it is**

| Part | Lines | What it does for us |
|---|---|---|
| `media/multipart_initialization.go`, `multipart_cleanup.go`, `storage/multipart.go`, `storage/object_identity.go` | 191 + 262 | Upload in parts, going on with the missing ones, cleaning up, R2 without version ids |
| `media/scan.go`, `rendition_id.go`, `doc.go`, the evidence tables | 198 | The rule that nothing is used before its bytes were checked |
| Claims and their protection in `worker.go`: token, clock of the database, refusal of a late worker | in 2,046 | Two workers never write the same film |
| `media/publish.go`, `attach.go` for sound, PDF, picture | 380 | Unchanged for them |
| `components/media/hls-engine.ts` and its test | 60 | Apple's player on Apple devices, hls.js elsewhere |
| The player of 003: `machine.ts`, `audio-panel.tsx`, `seek-bar.tsx`, `speed-button.tsx`, `listening-store.ts`, `media-session.ts`, `tabs-channel.ts` | — | Controls, memory, lock screen, one sound at a time. Only the memory and the provider change, see below |
| Scan mode and "catalogue loads" (`scan_development.go`, two routes) | 70 and parts | **Kept for now**: switched off by the mode of this site, and part of the rule above. Taking them out changes what guards the public storage, which deserves its own change (O1 of [analysis.md](analysis.md)) |

**Changed**

| Part | What changes | Why |
|---|---|---|
| `media/processor_ffmpeg.go` (777) | Two levels instead of four, one run, the sound, HDR, limits against hostile files, a complete `master.m3u8`, public storage | R2, R3, R6, R9, R15, R16 |
| `media/worker.go` (2,046) | Ready in one step; for films a short claim that is renewed, a clock that starts with the work, a reason for every stop. The half for later levels goes | R3, R4. About half of the file goes |
| `media/dispatcher.go` (133), `outbox.go` (109) | Films go to their own queue with a limit of 12 hours; without the job for later levels. That a job survives a crash of the queue stays | R4: today every job of a film ends after 15 minutes |
| `media/multipart.go` (413), `trusted.go` (165), `types.go` (402), `state.go` (151) | `last_part_at`; MOV; how a film's visibility is stored, apart from who goes through the publishing step; no state "playable" | R7, R8, R16, data-model.md |
| `media/recovery.go` (429) | Only films that are being prepared, plus lost jobs of waiting ones | R4 |
| `media/cleanup.go` (117) | Works on the public folder of a try; a failure is logged | R6 |
| `media/multipart_verification.go` (101) | A second lane for films, with a claim that is renewed | R4: an MP3 must not wait three minutes, and a killed worker must not cost 16 |
| `media/service.go` (1,360) | An upload names its lesson; trying again answers at once; without thumbnails | R7, R8 |
| `media/format.go` (244), `limits.go` (59) | MOV and M4V; 4 GB and 4 hours for films | R16, R7 |
| `media/upload_status.go` (89), `progress.go` (270) | Waiting, number before it, percentage, reason | FR-006 |
| `media/attach.go`: clean-up half | Films, folders, originals | R11, R17 |
| `queue/queue.go`, `cmd/worker/main.go` | A second server with one place, only for films; starts and stops with the first; `-check-reachable` for the container's check | R4, R15 |
| `storage/public.go`, `storage.go`, `edgecache/` | Writing and deleting a public folder; clearing by prefix; refused files are errors | R6, R11 |
| `content/`: items, files, trash, YouTube | The film on its way, the way back, deleting | R8, R10 |
| `components/media/hls-player.tsx` (101) | Rebuilt as the player of the lesson page. It was the small player of Gradex's review screen and has never been used here. It does that job again too, for an admin who looks at a film before publishing | R12 |
| `components/player/player-provider.tsx`, `media-switch.tsx`, `lib/player/listening-store.ts`, `lib/player/series-progress.ts`, `components/public/lesson-dot.tsx` | One owner for sound and film; what was used last; a place for each; "begun" also after watching | R12, R13 |
| `lib/upload/*` | Films, 60 seconds without movement, own thread for SHA-256, going on after a lost answer | R7 |
| `backend/Dockerfile`, the worker's check in `deploy/compose.yaml` | Alpine 3.24 with ffmpeg 8.1; the tests run in the image; a worker whose keys ffmpeg cannot read | R15 |

**Removed, because we do not need it**

| Part | Lines | Why |
|---|---|---|
| `media/auto_recovery.go` | 810 | Prepared missing levels later. With all levels at once there are none |
| The half of `worker.go`, `service.go`, `outbox.go`, `processor_ffmpeg.go` for later levels and the early state "playable"; route `retry-enhancements`; setting `MEDIA_AUTO_ENHANCEMENT_RECOVERY_ENABLED`; its log lines | ≈ 900 | The same. 002 kept the route "for spec 005"; 005 decides against it |
| `media/enhancement_drain.go`, `cmd/enhancement-drain`, `db/enhancement_intents.go` | 482 | Proves that a Gradex database may go back from version 42 to 41. Ours has version 4 |
| `media/copy.go`, its loop in the worker, and from `storage/copy.go` the copying of a stored version (`CopyObjectVersion`, `copyObjectInParts`, `copiedObjectIdentity`) | ≈ 350 | Copied a lesson of Gradex. Nothing calls it. The rest of `storage/copy.go` (how a key is written in an address, the largest size, the error) is used by the publishing of MP3s and moves to `storage/public.go` unchanged |
| Thumbnails: `media/thumbnail*.go`, `storage/thumbnail.go`, `cmd/worker/thumbnail_cleanup.go`, the kind, its branch of the upload in one piece | ≈ 450 | Gradex's course pictures. Our covers are pictures of 002, and films get none (Q12). The upload in one piece itself stays: "catalogue loads" and the tests use it |
| `PresignGetURL`, `PresignGetURLUntil`, `PresignGetDownloadURL`, `DeliveryStore` | ≈ 100 | Signed playback (`BR-C6`) |

Their empty tables and the unused values of types stay in the database: dropping them saves nothing and makes the way back
longer.

**Needed again from what 001 deleted**, and nothing else: `quality-state.ts` with its test and the few lines that listen to
hls.js; the idea of an upload that belongs to the panel, and the 60-second timer (research R1). No signed or protected
playback comes back.

**Tests**

| Tests | What happens |
|---|---|
| Upload in parts, trusted checks, formats, publishing, attaching, status, `media_integration`, recovery (5), tries (2), trying again (6), claims (8 + 6 + 2), clean-up (11 + 3), progress (7 + 9), engine, player of 003, `admin-upload-resume` | **stay and pass**, with small edits where a name goes. Two of the claim tests store one level at a time today and store them together then |
| `progressive_persistence` (rules "all levels or none" and "small originals"), `rendition_provenance`, `processor_ffmpeg` (the four levels), `processor_output`, `worker_concurrency`, two cases of `state_scan` and `cleanup_safety` | **rewritten first**, so that the rule they hold is held by the new way |
| They hold what 005 changes, mostly that there is no video yet: `media_router_test` (`VIDEO` is 422; `retry-enhancements` exists), `trusted_profile_test` and `trusted_upload_integration` (MOV is refused, a film is private; trying a film again writes a second proof, T027), `media_integration` (a film is private; its job goes to `default` with the general limit), `content_schema_test` (a public film is refused), `content/service_integration_test` (`r2` is "later"), `publicsite/series_integration_test` (`r2` without a file), `frontend/e2e/admin-lesson-details.spec.ts` («رفع على R2» cannot be chosen) | **turned round on purpose**, each in the task that opens it, and named in its commit. No other refusal changes |
| Nine files on later levels and the drain, copies, thumbnails, signed addresses: about 3,000 lines | go with their code, in the same commit. One case of `enhancement_drain_integration` stays: an unknown event must not stop the others without a word |

## Summary

An admin uploads a film of up to 4 GB in parts, straight to the private storage; it belongs to its lesson from the first
byte. The worker checks it, prepares one film at a time in one run of ffmpeg (720p, 480p, MP3), writes the result into the
public storage, and puts it into the lesson in one step. Visitors watch it with the controls they know from the sound, on
every device, with a choice of quality. What is replaced or deleted goes everywhere after 30 days, and originals 30 days
after they were used.

## Technical Context

**Language/Version**: Go 1.26.x; TypeScript 5, Node 22 (unchanged)

**Primary Dependencies**: none added. hls.js 1.6.15 is there since 001 and gets used for the first time. ffmpeg 6.1 → 8.1
with the image's Alpine 3.22 → 3.24

**Storage**: PostgreSQL 16, migration `0005` ([data-model.md](data-model.md)); R2: both existing storages

**Testing**: `go test` unit and `-tags=integration` with PostgreSQL, Redis, MinIO and the image's own ffmpeg; Node test
runner; Playwright with Chromium and films of a few seconds made by the tests; pictures at 390 and 1440 px, light and dark.
iPhone, lock screen and Cloudflare by hand (part B)

**Target Platform**: the server of 009 (4 processors, 8 GB, 100 GB), not bought yet; phones first

**Project Type**: web application (Go API + worker, Next.js)

**Performance Goals**: one hour of film ready within 2 hours (SC-003), the site as fast as without it (SC-004), playing
within 3 seconds (SC-005)

**Constraints**: the worker keeps 2 processors and 2 GB; one film at a time; 24 GB of free disk; a release stops and
restarts a film; no second copy of media (009, Q13)

**Scale/Scope**: 100 hours at the start and 10 a month (Q1); 4 admins; 3 new routes, 1 removed; no new page; 20 design decisions

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Product docs**: ✅ with updates. No `[DECIDED]` rule changes: `BR-C3`–`BR-C6` and `BR-C8` are built as written.
  `[PROPOSAL]`s built: `BR-C7`, "video download is not offered", 480p + 720p in pieces of 6 seconds, 4 GB. Changed
  proposals: `BR-C7` in one point, the MP3 is made also when there is one by hand, which still wins (Q8); no picture from
  the film (Q12), originals for 30 days (Q2), `media/{version}/hls/` instead of `video/{asset_id}/`. `ARCHITECTURE.md` also
  says that Cloudflare needs a cache rule and the public storage a rule for our site; 005 makes both. T004 and T005 update
  the documents.
- **II. Prototype**: ✅ artboards Lesson, LessonDesktop, AdminContent. What is not drawn follows the sound panel of Lesson
  and the upload box of 002. D1–D20 are listed for Ahmed; T055.
- **III. Reuse, no invention**: ✅ the first part of this plan. More code goes than comes in the worker. No dependency,
  service or container is added.
- **IV. Arabic RTL and accessibility**: ✅ existing components; keyboard and screen reader for the new controls; axe on every
  new state; the budget of the lesson page stays because nothing loads before the press.
- **V. Security**: ✅ admin boundary and audit for each route; bytes decide; ffmpeg without secrets, also not through its
  parent, without network protocols or free choice of formats (research R15); a repaired version; no new secret, no change
  of the security headers.
- **VI. Religious content**: ✅ nothing is written for the sheikh. The sound is not altered. No program picks a picture of
  him (Q12). Tests use drawn figures and «درس تجريبي».
- **VII. Traceability and tests**: ✅ table in the spec, each task names its FR; "upload → processing → playback" is one of
  the journeys the constitution asks for: T019, T040.
- **VIII. Simple, reusable**: ✅ no text or number of this sheikh in the code.

**Post-design re-check**: ✅. Two points look like violations. Files of an unfinished film lie in the public storage under an
address nobody knows (research R6): the alternative doubles every write, and `BR-C6` makes them public minutes later. And
scan mode stays although it is not used: see "kept for now".

## Project Structure

### Documentation (this feature)

```text
specs/005-own-video/
├── spec.md               # requirements, D1–D20, questions Q1–Q13, assumptions
├── plan.md               # this file
├── research.md           # decisions R1–R19, measurements, costs
├── data-model.md         # migration 0005, states, deleting
├── contracts/
│   ├── http-api.md       # admin and public routes
│   ├── ui-routes.md      # screens and words
│   └── media-pipeline.md # steps, ffmpeg, files, rules at Cloudflare
├── quickstart.md         # how to try it on a laptop, and by hand with the real services
├── checklists/requirements.md
├── owner-checklist.md    # for Ahmed, in Egyptian Arabic
├── tasks.md
└── analysis.md
```

### Source Code (repository root)

```text
backend/
├── internal/media/                      # changed and made smaller, see above
│   ├── processor_ffmpeg.go, probe.go    # one run; what is in the file (new file, moved code)
│   ├── scratch.go                       # new: free space, leftovers
│   └── folder_cleanup.go                # new: deleting films and originals
├── internal/content/
│   ├── own_video.go                     # new: film on its way, moving it in, taking it out
│   └── items.go, trash.go, youtube_*.go
├── internal/storage/public.go, internal/edgecache/
├── internal/publicsite/{item,series,playback,types}.go
├── internal/httpapi/{media,content}_handlers.go
├── internal/db/migrations/0005_ownvideo.{up,down}.sql, schema.go
├── internal/queue/queue.go
├── cmd/worker/main.go                   # second queue, two loops more, two less
└── Dockerfile

frontend/src/
├── components/player/{video-panel,quality-menu}.tsx      # new
├── components/player/{media-switch,player-provider}.tsx
├── components/media/{hls-player.tsx,quality-state.ts}
├── components/admin/{own-video-field,upload-line}.tsx    # new
├── components/admin/{lesson-panel,item-editor,source-segmented,series-editor,series-table}.tsx
├── lib/upload/{upload,browser,upload-provider,sha256.worker}.ts(x)
├── lib/player/listening-store.ts, lib/seo/json-ld.ts, lib/strings.ts
└── app/admin/layout.tsx, app/(public)/…

deploy/
├── compose.yaml                         # cpu_shares of the worker
├── r2/cors-public.json, r2/README.md    # new rule
├── scripts/{host-check,release}.sh, test/{faults,rehearsal-server}.sh, test/world.compose.yaml
└── RUNBOOK.md
```

**Structure Decision**: the rules about lessons stay in `internal/content`, the rules about files in `internal/media`. The
film is moved into its lesson by `content`, because numbers, states, versions and audit of lessons are enforced there.

## Order of the work

1. The reviewer's note, documents, the new ffmpeg (T001–T005).
2. Taking out what is not needed, then the migration and the public folder (T006–T010). From here the code is smaller and
   everything works as before.
3. Upload (US1), preparing (US2), the film gets into its lesson (T011–T032).
4. Player (US3), sound (US4). Here M5 is done as the PRD words it (T033–T044).
5. The way back to YouTube (US5) and deleting (US6) (T045–T051).
6. Finish: rules, rehearsal, pictures (T052–T057).
7. Part B with Ahmed: rules at Cloudflare, a real lesson, measuring, phones.

Step 6 of this list needs all before it, and nothing goes online before US6: a film that cannot be deleted must not be uploaded.

## Risks

| Risk | What is done |
|---|---|
| The rented processors are much slower than the laptop | T062 measures one real hour before anything is promised. Ways out: one level first for old lessons, a larger server for some weeks, preparing at home (Q1) |
| Preparing slows the site down | 2 of 4 processors, a quarter of the weight, SC-004 measured on the server |
| The database suffers from a full disk | the film waits below its size + 24 GB; leftovers go at every start |
| Taking out 3,000 lines breaks MP3s and PDFs, which are in use | done first and alone (T006, T007), with the kept tests unchanged; both can be merged by themselves |
| Tests with films of seconds hide a limit of minutes | a test with a general limit of one second (T020), and a real hour (T062) |
| The new ffmpeg behaves differently | the media tests run with the shipped one; T003 comes before all changes |
| Films work on iPhones and not elsewhere, because a rule at Cloudflare is missing | the rehearsal gets as strict as Cloudflare (T053), and the server's hourly check asks for the header |
| Clearing by prefix leaves copies | T063 tries it; the other way is written down (research R11) |
| Releases on the same evening stop a film three times | `release.sh` says that one is being prepared; trying again needs no new upload |
| A lesson is lost, because there is no second copy | said in the spec, on the lesson and in Ahmed's list; the person who filmed keeps the original |
| 009's server does not exist when 005 is built | only part B needs it |

## Complexity Tracking

| Part | Why it is needed | Simpler choice, and why not |
|---|---|---|
| A second place on the lesson for the film on its way | A published lesson must keep its video for hours (FR-020), and nobody can keep a form open that long | Attach when ready, as for sound: the admin would have to come back and save |
| A renewed claim | A stop in the middle must not cost hours (FR-011) | A long claim, as today: it waits until the end of the time limit |
| A second queue with its own server in the worker | Sound and PDFs must not wait (FR-008) | One queue: ten waiting films stop everything. A second queue in the same server has a weight, not a limit |
| An upload that belongs to the admin area | Uploads take hours (FR-005) | The form's own upload: closing the panel stops it |
