---
description: "Task list for 004 YouTube and Live"
---

# Tasks: YouTube and Live

**Input**: Design documents from `/specs/004-youtube/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: requested ("Tests use a fake YouTube API"). Tests come before the code they cover.

**Do not start** before 003 and 009 are merged and this plan is reviewed. Q1–Q14 have assumed answers; only Ahmed can turn
them into decisions. Part A may be built on them. Nothing goes online before his answer to Q10.

**The two parts**

| Part | Tasks | Needs |
|---|---|---|
| **A. Can be built and tested locally** | T001–T055 | a laptop with Docker, and CI. No account and no key. One exception: T054 waits for Ahmed's eyes |
| **B. Needs Ahmed** | T060–T068 | his Google project, his yes, one test stream. The builder never types or sees a key |

**Rules for the builder**

- Read the constitution, `docs/product/` and this feature's documents first.
- No test and no CI job talks to the real YouTube or Facebook. The one try with Facebook is T003, by hand.
- Test titles are «درس تجريبي …». Never a text that could be taken for the sheikh's (constitution VI).
- Every route goes into 001's frozen list and the sweeps in the same commit. Never relax a check, a limit or a guard.
- The repository is public: no key, no real playlist or channel id in a file, a log, a picture or a pull request.
- Interface words go in `lib/strings.ts` and in a list in `review-notes.md`. Tokens only, logical CSS only.
- Small commits, Conventional Commits. Do not merge.

---

# Part A. Can be built and tested locally

## Phase 1: Setup

- [x] T001 Compare `main` with `d7dc083` and with the plan of 009: the assumptions A1–A16 of [spec.md](spec.md), the next migration number, the accepted pictures. Correct the documents of this feature before any code when something moved
- [x] T002 [P] `YOUTUBE_API_KEY`, `YOUTUBE_API_BASE_URL`, `LIVE_CHECK_INTERVAL`, `SYNC_INTERVAL` in `backend/internal/config/` with tests first for every line of "Settings" in contracts/youtube.md in all environments; `backend/.env.example`, `backend/docker-compose.yml`, `frontend/src/lib/api/e2e-infrastructure.ts`, CI (FR-037)
- [ ] T003 **Try**, half a day at most, results in research R11: a local page with 009's security headers and an `iframe` of `https://www.facebook.com/plugins/video.php` with a real public video, compared with the code that Facebook gives for that video. Does it play after a press, on a phone's width, with a `facebook.com/…/videos/…` and a `/watch?v=` link, without a Facebook account? What shows for a post that is not public? If the `iframe` does not work, Facebook becomes a card and T036 gets smaller (FR-031, Q8)
- [x] T004 [P] `docs/product/BUSINESS_RULES.md`: `BR-Y4` as in Q1, still `[PROPOSAL]`, with the reason; `BR-L7` with the button text; where the marks of `BR-Y3` show until 006 (Q13). `docs/product/PRD.md` §5.2 and §5.3 the same, and without the thumbnail and the numbers that are edited before the import: the artboard has neither. `PRD.md` §4.1: an open page asks every 30 seconds, not 60, so that `BR-L2` holds (research R8) (FR-040)
- [x] T005 [P] `docs/product/ARCHITECTURE.md` §4 (new tables, `site_settings` without `youtube_channel_id`), §5.1 (units, no cache, 30 seconds for an open page, six hours for completed series, the result of T064 later), `docs/product/OPERATIONS_COSTS.md` §1 and the checklist line about the channel ID, which nobody has to look up any more (FR-040)

---

## Phase 2: Foundational (blocking)

- [x] T006 [P] Integration tests for the migration in `backend/internal/db/`: up and down; existing lessons have `locally_edited = true` and keep `version` and `updated_at`; every rule of data-model.md refuses what it should; `public_items` has the same columns in the same order and returns the sound's length before the video's
- [x] T007 `backend/internal/db/migrations/0004_youtube.{up,down}.sql` and `schema.go` per data-model.md
- [x] T008 [P] `backend/internal/youtube/youtubetest/` and `backend/cmd/youtube-fixture/` per contracts/youtube.md, with tests of its own for pages, hidden entries, omitted ids and each failure; in the proof stage of `backend/Dockerfile` only; refuses production (research R3)
- [x] T009 [P] Unit tests for `backend/internal/youtube/`: the four calls and their `fields`; each line of "Failures"; one second try after a network error or 5xx and none after 4xx; an answer over 4 MB; ISO lengths (`PT1H2M3S`, `P0D`, `P1DT2S`, nonsense); **no error, `%v` or log line contains the key or the address** (FR-037, SC-009)
- [x] T010 `backend/internal/youtube/{client,types,duration}.go`; one line in `scripts/expose-guard.sh` with its reason
- [x] T011 `backend/internal/youtube/budget.go` with integration tests: a unit is counted before the call; the three limits of research R10; the day changes at midnight in California, also on the two days when its clock changes; two programs count together; `quota` from YouTube stops the syncs of that day (FR-035)
- [x] T012 In `backend/internal/content/` with tests: writes by the system (`SYSTEM`, `youtube-sync`, no account); `locally_edited` as in data-model.md's table; every change of state or video by an admin clears `review_reason`, another video or none also `video_gone`, and no other edit writes that column; the constraint names of the new unique index in `refusal`. A test for the trap in data-model.md: a lesson without sound keeps `duration_sec` null after an edit (FR-014, FR-039)

**Checkpoint**: everything runs as before, with no key.

---

## Phase 3: User Story 1 - Import a whole playlist (P1)

**Goal**: one link makes a series. **Independent test**: quickstart A1.

- [x] T013 [P] [US1] Unit tests in `backend/internal/content/youtube_test.go`: playlist links on every host, `watch` links with `list=`, mixes and personal lists, foreign hosts; channel links (`/channel/`, `/@name` also with Arabic letters, `/user/`, `/c/`, the bare domain); which video becomes a lesson and the first reason that fits; numbers from both ends; the same video twice; falling dates; the day in Cairo of a video published at 23:30 UTC; a description with a WhatsApp link, a number with spaces, a number in Arabic digits, and an innocent one with a year and a page number (FR-001, FR-003, FR-005, FR-008)
- [x] T014 [US1] `ParsePlaylistID` and `ParseChannel` in `backend/internal/content/youtube.go`; the choice and the text rules in `youtube_import.go`
- [x] T015 [P] [US1] Integration tests with the fake in `backend/internal/content/youtube_import_integration_test.go`: 26 videos give 24 lessons, all public through `public_items`; a preview writes nothing; the second page fails and nothing exists; a video turns private between preview and import; titles sent by the browser are ignored; the same playlist twice, also by two admins at once; 1,000 videos under 15 s with 150 ms for each answer; 1,001 refused; audit events (FR-002, FR-004, FR-006, FR-007, FR-009, SC-001)
- [x] T016 [US1] `backend/internal/content/youtube_import.go` per research R4
- [x] T017 [US1] `backend/internal/httpapi/youtube_handlers.go`: previews and imports per contracts/http-api.md, the problems, their limits, the sweep; `RestoreSeries` answers `PLAYLIST_ALREADY_IMPORTED` when its playlist is used again
- [x] T018 [US1] `frontend/src/app/admin/import/page.tsx`, `components/admin/playlist-import.tsx`, `lib/api/youtube.ts`, words per contracts/ui-routes.md; the result is announced and gets the focus. Artboard AdminImport, D1, D2
- [x] T019 [US1] `frontend/e2e/admin-import.spec.ts` with the fake as a program, started by `global-setup.ts` and stopped with the others: the whole way to the public series page; each warning; each failure; axe; pictures (US1 scenarios 1–6)

**Checkpoint**: content can be filled. This part can be merged by itself.

---

## Phase 4: User Story 2 - New videos arrive by themselves (P1)

**Goal**: the playlist is the only thing the team has to touch. **Independent test**: quickstart A2.

- [ ] T020 [P] [US2] Integration tests in `backend/internal/content/youtube_sync_integration_test.go` with a moved clock: two new videos, from both ends; 100 runs without a change leave `version`, `updated_at` and the audit log as they were (SC-004); an edited title, a moved number, a hidden, a deleted, a purged lesson and one with another video make no second lesson; a video that a lesson of the series uses already makes none either: added by its link before it was in the playlist, as a draft that stays one, left out before and usable now, put into another lesson by an admin; the same video in a lesson in the trash, or in another series, does become a lesson; a lesson added by hand at the same moment as the sync; a manual lesson with the next number; left-out videos that become usable; a stream in the playlist that ends; sync off; series in the trash; series hidden or a draft; an old reading that arrives after a newer one is thrown away; every failure of contracts/youtube.md writes only the problem (FR-010–FR-013, FR-015)
- [ ] T021 [US2] `backend/internal/content/youtube_sync.go` per research R5, without hiding (that is T040); when the video of a lesson changes, `UpdateItem` locks the series' row **before** the lesson (`lockItem`), and the sync locks series, then lessons by id; a test runs both against each other, and the sync against `SwapLessons`, 100 times without a deadlock
- [ ] T022 [US2] The loop `youtube_sync` in `backend/cmd/worker/main.go`; a test with two workers that sync ten series once each; a worker that is stopped in the middle leaves a claim that ends
- [ ] T023 [US2] `POST /admin/series/:id/sync`, the field `youtube` and the two new fields of `PATCH /admin/series/:id`; `sync_problem` in the list (FR-010, FR-015)
- [ ] T024 [US2] `frontend/src/components/admin/series-youtube.tsx` in the series editor, D3; the badge «متزامنة مع يوتيوب» follows the switch
- [ ] T025 [US2] `backend/internal/content/youtube_videos.go` with tests first, and its loop `youtube_videos`: rows for videos in use, 50 at a time, lengths, embedding, removal of unused rows; titles, descriptions and dates that follow YouTube until an admin edits; an admin with an open form gets `EDIT_CONFLICT` and loses nothing; all lengths go after 30 days without an answer (FR-014, FR-018, FR-036)
- [ ] T026 [US2] In `frontend/e2e/admin-import.spec.ts`: a video is added in the fake, and the lesson is on the public page without a press; «زامن دلوقتي»; the switch (US2 scenarios 1–6)

**Checkpoint**: the constitution's journey "YouTube import and sync" is tested.

---

## Phase 5: User Story 3 - The home page shows the live lesson (P1)

**Goal**: live within two minutes, without a press. **Independent test**: quickstart A3.

- [ ] T027 [P] [US3] Unit tests in `backend/internal/live/`: live, ended, announced, premiere, not public, two at once, one that waits while 40 videos are uploaded; which channel for each kind of link, a changed link, a channel that does not exist; each failure; two workers ask once (FR-021, FR-022)
- [ ] T028 [US3] `backend/internal/live/detect.go` per research R8, and its loop `youtube_live`; one log line at the start and the end of a stream
- [ ] T029 [P] [US3] Integration tests for `live.Current` and for `GET /live` and `GET /home`: the order of `BR-L1` with every pair of states; five minutes and one second; not embeddable; the sweep: no answer tells who, how, or what is planned (FR-023, FR-027, FR-028)
- [ ] T030 [US3] `backend/internal/live/current.go`; `GET /live`, `live` in `GET /home`, `GET /admin/live` in `backend/internal/httpapi/live_handlers.go` and `public_handlers.go`
- [ ] T031 [US3] `frontend/src/components/public/{hero-switch,live-hero}.tsx`, `lib/live/poll.ts`, `lib/formatters/minutes-ago.ts`, `lib/api/{live,public-types}.ts` with unit tests for the poll (30 seconds, hidden page, failed answer keeps what is shown) and for the Arabic of minutes and hours. The badge, the panel and the lines per contracts/ui-routes.md; the player of 003 pauses. Artboards Main, HomeDesktop, D10 (FR-024–FR-026)
- [ ] T032 [US3] `frontend/e2e/public/live.spec.ts`: a page opened before and one after the start; the end; the end while playing; focus and scroll place; a lesson is paused; 0 requests to another host before the press; the text for screen readers; without JavaScript; axe; pictures (US3 scenarios 1–6)
- [ ] T033 [US3] The line under «قناة يوتيوب» in `frontend/src/components/admin/settings-form.tsx` and its two fields in `GET /admin/site-settings`, D11 (FR-021)

**Checkpoint**: the constitution's journey "live hero switching" is tested.

---

## Phase 6: User Story 4 - A stream from Facebook or Telegram (P1)

**Goal**: any stream is on the site in half a minute. **Independent test**: quickstart A4.

- [ ] T034 [P] [US4] Tests in `backend/internal/live/`: links for each platform, look-alike hosts (`facebook.com.example.org`), user names and ports in links, `fb.watch`; one at a time with two admins at once; six hours with a moved clock; a start after one that is over; stop twice; manual before detected (FR-029–FR-031)
- [ ] T035 [US4] `backend/internal/live/manual.go` and its three routes per contracts/http-api.md, with audit and limits
- [ ] T036 [US4] `frontend/src/components/player/facebook-frame.tsx` and the card in `live-hero.tsx`, D9 (FR-025, FR-031)
- [ ] T037 [US4] `frontend/src/app/admin/live/page.tsx`, `components/admin/{live-status,manual-live}.tsx`: detection, daily use, manual stream with the preview. Artboard Admin (live tab), D5, D6 (FR-035)
- [ ] T038 [US4] `frontend/e2e/admin-live.spec.ts` at 390 px: start, see it on the home page, stop, for Facebook (its address answered by the test) and Telegram; the second admin; axe; pictures (US4 scenarios 1–5)

---

## Phase 7: User Story 5 - A video that disappeared (P2)

**Goal**: no dead player, no lost lesson. **Independent test**: quickstart A5.

- [ ] T039 [P] [US5] Integration tests, for the sync and for the daily check: missing once, twice, twice within ten minutes; private, deleted, removed from the playlist; back; error, half a list, empty list, playlist gone: 0 lessons hidden (SC-007); 3 of 4, 11 of 20 and 10 of 20 at once, for the sync, and for the daily check with a series made by hand and one with sync off, **where the second run holds only the missing videos**; 120 lessons in three calls; the brake ends when videos come back; confirm: hides, finds them back, finds more than `expected`, no answer; sync turned off while the brake holds; one video in two series of which one is held; an imported lesson that got another video or sound only: the old video leaves the playlist and comes back, and the lesson keeps its state and has no mark; a lesson added by hand, and one changed by hand, with a video that left the playlist before: not hidden by ten readings nor after the sync is turned off, hidden when the video is really gone, and counted again once the playlist has had it; a draft, a lesson hidden by hand, one with sound; each decision stays after ten more runs; not embeddable; a manual lesson; a lecture, hidden without a brake (FR-012, FR-016–FR-018)
- [ ] T040 [US5] Hiding, returning and the brake in `youtube_sync.go` and `youtube_videos.go`; one function for both; `POST /admin/items/:id/video-review`, `POST /admin/series/:id/confirm-missing`, `needs_review`, `missing_held`, `missing`, `review_reason`
- [ ] T041 [US5] `frontend/src/components/admin/video-review.tsx` in the lesson panel and on the page of a lecture, the label in `series-table.tsx`, `missing-videos.tsx` with the brake above the lessons of any series, D4
- [ ] T042 [US5] End-to-end in `admin-import.spec.ts`: gone, sound only, back; the brake and its button in a series made by hand; the public page answers 404 while hidden; axe; pictures (US5 scenarios 1–6)

---

## Phase 8: User Story 7 - Lengths and the check of a link (P2)

- [ ] T043 [US7] Tests, then `POST /admin/youtube/video-checks` and `video_duration_sec`; without a key, over the limit or without an answer the panel shows nothing and saving works (FR-019)
- [ ] T044 [US7] The line under the link in `frontend/src/components/admin/lesson-panel.tsx`, asked half a second after the last key; lengths in the admin's tables; end-to-end: the hours of a series that is only on YouTube, the length in `VideoObject`; pictures (FR-020, US7 scenarios 1–2)

---

## Phase 9: User Story 6 - Announcements (P2)

- [ ] T045 [P] [US6] Tests: the first and last day at midnight in Cairo, two at once, future and past ones in no public answer, links that are refused (`javascript:`, `//host`, `http`), the picture attached, replaced, retired (FR-032, FR-033)
- [ ] T046 [US6] `backend/internal/live/promos.go`, `backend/internal/httpapi/promo_handlers.go`, `hero.kind = "promo"`
- [ ] T047 [US6] `frontend/src/components/admin/{promo-list,promo-form}.tsx` and `components/public/promo-hero.tsx`, D7, D8; end-to-end in `admin-live.spec.ts`; axe; pictures (US6 scenarios 1–3)

---

## Phase 10: User Story 8 - Privacy page (P2)

- [ ] T048 [US8] `contact_email` in `GET /site-settings` from `EMAIL_REPLY_TO`, with a test that it is null when unset
- [ ] T049 [US8] `frontend/src/app/(public)/privacy/page.tsx` with the text of contracts/ui-routes.md, compared line by line with the code first; the link in both forms of `site-footer.tsx`; the page in the site map; `frontend/e2e/public/privacy.spec.ts`; the text marked in `review-notes.md` as waiting for Ahmed (FR-038, D12, US8)

---

## Phase 11: Finish

- [ ] T050 009's files: `https://www.facebook.com` in the frame list of `deploy/caddy/Caddyfile`; `YOUTUBE_API_KEY` in `deploy/env/providers.env.example` and in `deploy/compose.yaml` for `api` and `worker`, as `${YOUTUBE_API_KEY:-}` and not `:?`, because a site without a key must start; 009's test "Different for each service" with and without it; the two alerts in `deploy/scripts/host-check.sh`, silent without a key; the migration in the rehearsal with the fake; a page of the runbook: "YouTube stopped", "change the key" (FR-041)
- [ ] T051 Remove `opensIn` from `import` and `live` in `frontend/src/components/layout/navigation.ts`; the crawl of 009 and the access tests know both pages and `/privacy` (FR-041)
- [ ] T052 The whole: a made-up day with 20 series of 200 videos stays under 5,000 units (SC-006); the public end-to-end run with the fake switched off passes (FR-034, SC-007); no public page asks another host (SC-008); the key is searched for in all logs, answers and built files (SC-009); Lighthouse of `/` with a live hero is inside 003's budget
- [ ] T053 `docs/product/DESIGN_SYSTEM.md`: `LiveHero`, `Badge live` and the other new components as built; the notes for 006 (dashboard: what to read for the live pill, "محتاج منك", YouTube's use) in `docs/product/PRD.md` §5.1
- [ ] T054 **Waits for Ahmed**: all pictures of contracts/ui-routes.md beside the artboards, D1–D12 in one list; after his yes the baselines in a commit of their own, the footer's change apart from the rest
- [ ] T055 quickstart part A from the beginning, results in `review-notes.md`; every FR and SC against the table in the spec

---

# Part B. Needs Ahmed

**A** is what Ahmed does, **B** what the builder does. Results in `specs/004-youtube/launch-record.md`, without a key, a
channel id or a personal address. [owner-checklist.md](owner-checklist.md) is the same list in Ahmed's words.

## Phase 12: The key and the answers

- [ ] T060 **A** makes the Google project with the project's own email, switches on "YouTube Data API v3" and makes a key limited to this API. After T063 he limits it to the server's address as well: T061 and T063 run on a laptop, which that limit would refuse. No card: if Google asks for one, stop and say so (Q11)
- [ ] T061 **B** compares the fake with YouTube: **A** types the key into a local file outside the repository; a small script asks the four calls for a playlist with a hidden video, an unknown and a private playlist, a deleted video. Differences are corrected in the fake and in contracts/youtube.md, with invented titles
- [ ] T062 **A** answers Q1–Q14, above all Q10: he reads the text of «الخصوصية». **B** writes the answers into spec.md
- [ ] T063 **A** chooses two real playlists; **B** imports them on a laptop; **A** looks at order, numbers, titles and what was left out. The laptop's database is deleted afterwards

## Phase 13: A real stream

- [ ] T064 **A** (or whoever runs the channel) starts a public (not unlisted) test stream of ten minutes, best on a second channel of the project, and allows embedding. **B** measures: when it is in the uploads list, when on the page, when gone; the length and state it reports; the same for one planned in advance and, if possible, a premiere. Result in research R8 and `ARCHITECTURE.md` §5.1. If a stream is not in the list within a minute, the ways out of R8 come first (SC-003, FR-022)
- [ ] T065 **A** gives the link of a public Facebook video or stream of the sheikh's page; **B** shows it as player and as card on an iPhone and an Android phone

## Phase 14: Online

- [ ] T066 The key in `providers.env`, typed by **A**. The line `YOUTUBE_API_KEY=` has to be there before the release, even empty, because `release.sh` asks for every name of the example files; the release with the migration (backup first, 009); «الخصوصية» is online with its contact line; `deploy/scripts/host-check.sh` sees both numbers
- [ ] T067 On the real site, with times: an import (SC-001), a new video (SC-002), a stream (SC-003), a manual one from **A**'s phone (SC-005), the hours after a day (SC-010)
- [ ] T068 One week later: units a day, alerts, lessons that need a look, and whether the sync's interval should change

---

## Dependencies

- T001 first. T002, T007 and T010 before phases 3 to 9. T006 before T007; T009, T010, T011 in this order.
- Phase 4 needs phase 3. Phase 7 needs T021 and T025. Phase 8 needs T025.
- Phases 5 and 6 need only phase 2; phase 6 needs T030. Phase 9 needs T030. Phase 10 needs nothing.
- T050 and T051 need 009. T054 comes after all screens.
- Part B: T060 can happen today. T062 (Q10) before T066. T064 before T066.

**Parallel**: T002, T004, T005; T006, T008, T009; phases 3 and 5 by two people; T013 with T015; T027 with T029.

## Order of value

1. Phases 1 to 4: the content comes in and stays up to date.
2. Phases 5 and 6: the live hero.
3. Phase 7 before the site has been online with synced series for long: until then a lesson with a dead video stays visible.
4. Phases 8 and 9 can follow in a second pull request. Phase 10 may not: it goes online together with the first use of the
   key.
