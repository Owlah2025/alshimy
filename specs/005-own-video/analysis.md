# Analysis: 005 Our Own Video

Run on 2026-12-24 following `/speckit-analyze` over spec.md, plan.md and tasks.md (and the design documents beside them)
against constitution v1.1.0, and against the code of `main` at `ea0ae06`. The planner wrote and analysed these documents in
one session, so this is not a review; the reviewer checks them again. Four independent readers then tried to refute the plan
against the code, each from another side. Their findings are marked **R**. Three more read the corrected documents, one of
them as the builder who has to do the tasks one after the other. Theirs are marked **R2**. Two read once more what had
changed (**R3**). The reviewer's rounds on PR #10 are marked **PR1** and **PR2**; what the planner tried and found while
answering them, **PR1 +** and **PR2 +**.

The SpecKit shell scripts could not run in this environment (its command list does not allow them), so the folder, the
templates and the prerequisites were handled by hand, in the same order: specify, clarify, plan, tasks, analyze.

What was tried and not only read: sizes and times of both ways of preparing, HDR and 4K, the whole line of ffmpeg, its list
of allowed decoders, whether a child process can read the worker's keys, from the worker and from the container's check of
its health, and what ffprobe says about sound that cannot be read, two sound tracks, subtitles, and films of seconds. All
with invented films and the image of this repository, on a laptop.

## Findings

All were fixed in the documents, except O1–O6, which are open.



| ID | Category | Severity | Location | Finding | Resolution |
|----|----------|----------|----------|---------|------------|
| C1 **R** | Conflict | CRITICAL | `0004_youtube.up.sql:56`, moving a film into its lesson | A lesson whose YouTube video disappeared could never get our film: the database forbids an empty link while `video_gone` is true. The move would fail every 5 seconds for ever, for the lessons that need it most | The move does what an admin's choice of another video does; data-model.md, T030 |
| C2 **R** | Conflict | HIGH | `dispatcher.go:103`, `worker.go:239` and `:1084`, the processor | Every film would be cut after 15 minutes, whatever the plan says about 12 hours, and tests with films of seconds would stay green | All four places, and a test with a limit of one second; research R4, T020, T021 |
| C3 **R** | Conflict | HIGH | `queue.go` | A queue in asynq has a weight and no limit: "a second queue with one place" does not exist inside one server | A second server in the same worker; T021 |
| C4 **R** | Conflict | HIGH | `worker.go`, `recovery.go`, `multipart_verification.go` | Nothing there reads `retired_at`. A film removed while it waits would be prepared, given new jobs or counted for ever | Left out in every query; T020, T021 |
| C5 **R** | Conflict | HIGH | `attach.go:124`, `service.go:507` | An unfinished upload has `pending:…` instead of an identity. Deleting it through the ordinary way would fail every hour for ever | It is deleted by the clean-up for uploads; data-model.md, T049, T050 |
| C6 **R** | Conflict | HIGH | `NewWorker`, stopped contexts | A claim shorter than the limit is refused, and every stopped context counts as "the worker shuts down": a film without progress would start three times and end as "interrupted" | A claim of its own for films and a cause for every stop; research R4, T021 |
| C7 **R** | Conflict | HIGH | `lesson-panel.tsx:90` | Choosing «فيديو مرفوع» to see the upload box counts as an edit. Every save during the first upload would be refused | Choosing it only opens the box; ui-routes.md, T017, T019 |
| C8 **R** | Conflict | HIGH | T009 before T026 | The new rules of the database would break every kept test with a film for two phases | Migration and the code it asks for in one commit; T009 |
| C9 **R** | Conflict | HIGH | T055 | Ahmed's yes to the pictures was in part B, but CI refuses a changed picture that was accepted, so part A could never be merged | Still in part A, named as the one exception; T055 |
| C10 **R** | Conflict | HIGH | `storage/copy.go` | "Nothing calls it" was wrong: publishing MP3s uses four of its helpers | Only the copying of versions goes; plan.md, T007 |
| C11 | Conflict | HIGH | `media_assets`, `media_asset_versions` | 002 says that 005 needs no migration. The database refuses a public film in four places | Migration `0005`; T008, T009 |
| C12 | Conflict | HIGH | `items.go`, `UpdateItem` | It writes back the `duration_sec` that it read: the trap of 004, now with the length of a film | A field of its own; data-model.md, T030 |
| C13 | Conflict | HIGH | `video_renditions` | Rows can only be added. A level written before the end makes every later try fail | Written in the last transaction; T026 |
| C14 **R** | Conflict | MEDIUM | `service.go`, trying again | It reads 4 GB inside the request and writes a new proof. Without the reading the proof would be a lie | On the proof of the first check; T027 |
| C15 **R** | Conflict | MEDIUM | `beginTranscode` | The SHA-256 of the original is not loaded for a first preparing, and an empty value lets everything through | Loaded with the claim, refused without; T021, T026 |
| C16 **R** | Conflict | MEDIUM | `release.sh`, `-check-config` | It starts a second worker on the same scratch folder. A clean-up "at the start" would delete a film that is in work | After that step; T025 |
| C17 **R** | Conflict | MEDIUM | `public_items` | The new length makes the column `bigint`, and PostgreSQL refuses the view | `::integer`; T008 |
| C18 **R** | Conflict | MEDIUM | kept tests | Eight test files hold the rule that there is no video yet | Listed in plan.md as turned round on purpose |
| U1 **R** | Underspecified | HIGH | FR-039, T003 | The media tests need PostgreSQL and Redis; a build of an image reaches neither. The check of the shipped ffmpeg would have been green without testing anything | A stage with the test program, run by the job that has the services; T003 |
| U2 **R** | Underspecified | HIGH | FR-014 | A fixed number of free bytes lets a film wait for ever on CI's disk, without a word | A setting with that default; data-model.md, T025 |
| U3 **R** | Underspecified | HIGH | FR-042 | The check after a release can only ask our own server, and a missing rule at Cloudflare would have turned a release back | In the server's hourly check; T053 |
| U4 **R** | Underspecified | HIGH | ffmpeg's list of decoders | It knows no wildcards and calls MP3 `mp3float`. Films with PCM or MP3 sound would have been refused | Tried, exact names; media-pipeline.md, T003 |
| U5 **R** | Underspecified | MEDIUM | FR-022 | The move does not raise the version, so a form that was opened before could delete the film that just arrived | The request names the film it takes away; http-api.md, T045, T046 |
| U6 **R** | Underspecified | MEDIUM | FR-038 | ffmpeg without keys in its environment can read them from its parent | Replaced by S3 |
| U7 **R** | Underspecified | MEDIUM | FR-006 | «بنتأكد من الملف…» was tied to a state that nobody ever sees, and `UPLOAD_EXPIRED` lasted five minutes | The states of `upload_status.go`; data-model.md, T011, T013 |
| U8 **R** | Underspecified | MEDIUM | FR-007 | Removing a film did not end its upload; the parts would stay for 7 days | `ABORTING` in the same transaction; T011 |
| U9 **R** | Underspecified | MEDIUM | FR-043 | A warning for films that wait longer than a day would ring for days after the first large upload | It rings when nothing moves; T029 |
| U10 **R** | Underspecified | MEDIUM | FR-027, FR-028 | One place for film and sound mixes two recordings that may differ | A place for each; research R12, T033 |
| U11 **R** | Underspecified | MEDIUM | `auth.AskedByItself` | Asking every 10 seconds would keep the session of an abandoned page alive for days | The new route goes into the list; T013 |
| U12 **R** | Underspecified | MEDIUM | FR-005 | «عرض الموقع» leaves the admin area without a page load: the upload would stop without a question | A new tab while something is sent; T016 |
| U13 | Underspecified | HIGH | hls.js | Films would play on iPhones and not on Android and computers without a rule for other sites that 009 says is not needed, and no test would notice | FR-042, T053, T061 |
| U14 | Underspecified | HIGH | ffmpeg 6.1.2 | The image has a version without repairs since April 2025; a film from an iPhone (HDR) fails with today's arguments | FR-039, T003, T022 |
| U15 | Underspecified | HIGH | `DeletePrefix`, `edgecache.Store` | Files that the storage refuses to delete are not reported, and a new way of deleting would skip Cloudflare without a word | T010 with a test for both |
| E1 **R** | Coverage | MEDIUM | SC-005 | It names two speeds, and no task set one | T040 |
| E2 **R** | Coverage | MEDIUM | SC-010 | 300 streams were to be refused, and no rule said so; a cut film would have offered «أعد المحاولة» | At most 32; a wrong length is the file's fault; media-pipeline.md |
| E3 **R** | Coverage | MEDIUM | tables | A film that is ready leaves the list, and the row would have kept its old badge | The page reads the lesson again; ui-routes.md, T018, T048 |
| I1 **R** | Inconsistent | MEDIUM | `BR-C7` | It says that no MP3 is made when there is one by hand; the plan always makes one | Said as a changed `[PROPOSAL]`; Q8, T004 |
| I2 **R** | Inconsistent | MEDIUM | SC-011, owner-checklist.md | The cost left out the 30 days of originals | Both numbers; SC-011, T066 |
| I3 **R** | Inconsistent | MEDIUM | order of tasks | States and sound were used before the task that makes them | T013, T023, T026, T032 |
| I4 **R** | Inconsistent | LOW | D9, D11, D15, D19 | Words differed from ui-routes.md; three sentences were missing | Aligned |
| I5 **R** | Inconsistent | LOW | research R5 | The server's check also warns above 80% | 24 GB instead of 16 |
| I6 | Inconsistent | LOW | the brief, point 9 | The note on PR #9 says that `confirm-missing` has no `answerInTime()`. It has, on the group | A test that holds it; research R18, T001 |
| I7 | Inconsistent | LOW | `OPERATIONS_COSTS.md` | "Keeping originals doubles it": it is more than five times as much | T005 |
| S1 **R2** | Conflict | HIGH | FR-011, research R4 | A film that a release cut off would have started again behind every waiting film: with 100 hours waiting, after days and not within five minutes | One order for the claim and for "before it"; data-model.md, T020, T021 |
| S2 **R2** | Conflict | HIGH | http-api.md, lessons inside a series | They had only yes or no for our film. The form on that page could not show it, nor name the film it takes away, and would have been refused every time | Whole items, as today; T013, T048 |
| S3 **R2** | Underspecified | MEDIUM | FR-038 | The container's check of its health is a shell with all keys, which ffmpeg could read every 10 seconds, whatever the worker does for itself | Tried, and closed for both: research R15, T024 |
| S4 **R2** | Conflict | MEDIUM | T027 | A kept test asks for a second proof when a film is tried again | Turned round on purpose, for films only; plan.md, T027 |
| S5 **R2** | Underspecified | MEDIUM | ui-routes.md, a panel that is open when its film arrives | Going back to YouTube would have changed nothing and said "saved"; another admin's change would have been overwritten | The rules for merging; T018, T048 |
| S6 **R2** | Underspecified | MEDIUM | Q7, D12, D16 | "Someone looks at the video and publishes", but no admin page could play it | «شغّل الفيديو» in the form, both addresses in the answer; T042 |
| S7 **R2** | Underspecified | MEDIUM | research R12, memory | Saving one place would have deleted the other; a lesson that was only watched would not count as begun; film and its own sound would have drifted apart | Four rules; T033 |
| S8 **R2** | Conflict | MEDIUM | `frontend/e2e/global-setup.ts` | The end-to-end tests run in scan mode, whose states the site never has | The mode of the site; T013 |
| S9 **R2** | Underspecified | MEDIUM | `MEDIA_FREE_DISK_BYTES` | On a laptop with less than 25 GB free no film would ever be prepared, without a word | 2 GiB in the development stack; T025 |
| S10 **R2** | Inconsistent | MEDIUM | quickstart.md | A command that cannot be green, a step that the database refuses, and two set-ups without saying so | A1, A6, A7 |
| S11 **R2** | Underspecified | LOW | T025 | Clearing the scratch folder could take the file of an MP3 that is being published | Before either queue is served; T025 |
| S12 **R2** | Inconsistent | LOW | T009 to T026 | Until T026 the old processor would have failed every film | Nobody serves their queue until then; T013, T026 |
| S13 **R2** | Underspecified | LOW | reasons | Stored reasons and those in the answer were two lists without a table between them | data-model.md, T027 |
| S14 **R2** | Underspecified | LOW | «شيل», `previous_youtube_video_id`, signing out | A button without a meaning, a link lost with the second film, a question on a button that is on no page | ui-routes.md, data-model.md, T016, T030 |
| S15 **R3** | Conflict | MEDIUM | data-model.md, "The order" | It depended on the last job, and the search for lost jobs gives new ones: the first film would have become the last | The time of the check decides; T020 |
| S16 **R3** | Underspecified | MEDIUM | T024 | The place named for the proof has no database, so no worker would have lived long enough to look at | The rehearsal, part `install` |
| S17 **R3** | Conflict | MEDIUM | T024 with T025 | The new check starts the worker's program every 10 seconds on the same scratch folder; a clean-up in the wrong place would delete the film in work | After both checks; research R5, T025 |
| S18 **R3** | Underspecified | MEDIUM | `GET /items/:id/playback` | The small player could not know that sound and film are one recording, and would have offered an old place | `sound_is_from_video` there too; T032, T037, T043, T044 |
| S19 **R3** | Underspecified | LOW | log, reasons, D16, open panel | A false error a minute for each waiting film; the wrong sentence for a file that is no film; a link that saves instead of playing; a typed link lost when the film arrives | T021, T012, T042, T018 and T048 |
| P1 **PR1** | Conflict | HIGH | FR-019, "left out when there is none", T041 | A film whose sound cannot be read (Opus, FLAC, µ-law) would have become ready without sound, and would have replaced the video of a published lesson | Refused with a reason that names the sound; FR-019, media-pipeline.md, data-model.md, ui-routes.md, T022, T041 |
| P2 **PR1**, Ahmed | Underspecified | HIGH | FR-019, FR-020 | A film with no sound at all would have replaced the video of a published lesson without a question | It waits for an admin's yes (Ahmed, 2026-12-25); D20, one route, T030, T031, T042, T048 |
| P3 **PR1** | Ambiguous | MEDIUM | media-pipeline.md, step 8 | "2 seconds or 1%" could be read as the larger: 2.4 minutes of a film of four hours | The smaller counts, never less than 0.2 seconds; T022, T026 |
| P4 **PR1** | Underspecified | MEDIUM | FR-010, research R6 | The folder of a try whose worker was killed would have stayed public as long as the film | Deleted when the film is ready, and again by the hourly run; FR-034, T026 |
| P5 **PR1 +** | Conflict | HIGH | FR-038, ffprobe | With the list of decoders ffprobe gives up on the whole file when one stream is of another kind, also for a line of subtitles or the marks of chapters. Good films of a cutting program would have been refused as "no film", and the reason of P1 could never have been told | Two looks, tried; media-pipeline.md, research R15, T022 |
| P6 **PR1 +** | Underspecified | MEDIUM | media-pipeline.md, step 8 and the sound | With the stricter length a good film would have been refused when its sound ends 4 seconds after its picture; and the MP3 of a film whose sound begins late is ahead of the film | Each stream is measured against itself; the sound begins at the film's second 0; both tried; T022, T026, T041 |
| P7 **PR2** | Conflict | HIGH | media-pipeline.md, the second look and step 8 | A film that was cut without encoding it anew has its first picture seconds after its sound. The first second held no picture, so its kind of pixels could not be read, and the length of the picture stream alone was shorter than the list: a good film ended as «الملف مش فيديو سليم» | One packet instead of one second, and ends instead of lengths; both tried with such a film; T022, T026 |
| P8 **PR2 +** | Underspecified | MEDIUM | media-pipeline.md, "second 0" | Start + length alone would refuse a file whose streams all begin late, because ffmpeg takes the smallest start away | Second 0 is defined, tried with seven films; T022 |
| P9 **PR2** | Ambiguous | MEDIUM | ui-routes.md, «شيل» in D20 | Built like «شيل» under a ready film it would have taken away what visitors watch and left the silent film | It acts at once on the waiting film only; T048 |
| P10 **PR2** | Conflict | MEDIUM | FR-019, hiding while a silent film waits | Hiding and publishing again would have put it before visitors without anybody's yes | Only a draft gets it without a question; said to Ahmed; T030 |
| P11 **PR2** | Inconsistent | LOW | media-pipeline.md, research R15 | "It decodes nothing": the first look does open a decoder for each stream | Said as it is, tried |
| P12 **PR2** | Underspecified | LOW | the small file of the second look | An MP4 cannot hold ProRes, so a builder who picked it would have refused every ProRes film | A MOV, tried, and a ProRes film that must succeed; T022, T026 |
| O1 | Open | LOW | scan mode, "catalogue loads" | Not used on this site, and kept. They sit in the rule that decides what may become public. Taking them out is a change of its own | For Ahmed or the reviewer to ask for, later |
| O2 | Open | MEDIUM | SC-003, SC-004 | Nothing was measured on the server, which does not exist yet, nor with a real lesson | T062 |
| O3 | Open | MEDIUM | Cloudflare | Whether clearing a folder also clears the copies kept apart for `Origin` is not documented | T063, with a second way in research R11 |
| O4 | Open | MEDIUM | iPhone, Android | Apple's player, full screen, the locked screen and the buttons on it were not tried | T064 |
| O5 | Open | HIGH | Q1, Q2 | How many hours, and whether originals stay | Ahmed, T060 |
| O6 | Open | HIGH | media | No second copy of films and sound: `[DECIDED]` in 009, and dearer here than for MP3s, because the original goes after 30 days | Said on the lesson, in the spec and to Ahmed; not changed here |

## Coverage

| What | Count | With a task |
|---|---|---|
| Functional requirements | 45 | 45 |
| Success criteria | 11 | 11 |
| Tasks | 64 | 57 in part A, 7 in part B |
| Design decisions for Ahmed | 20 | T055 |
| Questions for Ahmed | 13 | T060 |

No task is without a requirement, a question or a rule of the constitution. T001 comes from the brief.

## Constitution

No `[DECIDED]` rule is changed. `BR-C7`, a `[PROPOSAL]`, changes in one point and waits for Q8. More code leaves the
repository than enters the worker (principle III). Nothing is written in the sheikh's name (principle VI). The two points
that look like violations are named in plan.md after the re-check.
