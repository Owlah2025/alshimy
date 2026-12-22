# Implementation Plan: YouTube and Live

**Branch**: `004-youtube` | **Date**: 2026-12-22 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/004-youtube/spec.md`

## Summary

An admin imports a playlist and gets a series; the worker keeps it up to date, finds videos that disappeared, and reads their
lengths. The worker also asks every 90 seconds whether the channel is live, and the top of the home page follows. An admin
can put a stream from anywhere on the site, and announcements.

Technical approach: one small client for four read-only calls of the YouTube Data API; the rules for lessons stay in
`internal/content`, the rules for the hero go into a new package `internal/live`; three small loops in the worker that exists;
one migration. Public pages read only the database. A fake YouTube, as a Go package and as a program, makes all of it
testable without a key.

## Technical Context

**Language/Version**: Go 1.26.x; TypeScript 5, Node 22 (unchanged)

**Primary Dependencies**: none added (research R2). Outside services: YouTube Data API v3 (named in `ARCHITECTURE.md` §5.1),
Facebook's video player in an `iframe`

**Storage**: PostgreSQL 16, migration `0004_youtube` (data-model.md)

**Testing**: `go test` unit and `-tags=integration` with the fake inside the test; Node test runner; Playwright with the fake
as a third program; pictures at 390 and 1440 px, light and dark

**Target Platform**: the server of 009; phones first

**Project Type**: web application (Go API + worker, Next.js)

**Performance Goals**: SC-001 (26 videos in under a minute of the admin's time), SC-003 (live after about 2 minutes), a
preview of 1,000 videos under 15 s, and no slower home page: the budget of 003's Lighthouse run stays

**Constraints**: under 5,000 units a day (`BR-Y8`); no public request waits for an outside service; no request to YouTube or
Facebook before a press; the key in no log; YouTube's Developer Policies (research R12)

**Scale/Scope**: 20 imported series of up to 200 videos, 1 channel, 4 admins; 14 new API routes, 2 rebuilt admin pages, 1 new
public page, 3 worker loops, 6 tables

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Product docs**: ✅ with updates. No `[DECIDED]` rule changes: `BR-Y1`, `BR-Y2`, `BR-Y5`, `BR-L2`, `BR-L3`, `BR-L5` are
  built as written. `[PROPOSAL]`s built: `BR-Y3`, `BR-Y6`–`BR-Y8`, `BR-L1`'s order, `BR-L4`, `BR-L6`, `BR-L7`, `BR-C12`. One
  changes: `BR-Y4` (Q1), and `BR-L7` gets a button text (Q7). T004 and T005 update the documents.
- **II. Prototype**: ✅ artboards AdminImport, Admin (live tab), AdminSettings, AdminContent, Main and HomeDesktop with
  `liveNow`. Undrawn or different parts are D1–D12; Ahmed accepts the pictures once (T054).
- **III. Reuse, no invention**: ✅ reuses the content service and its audit, `AttachTx`, the worker's loop shape, the upload
  field, the confirmation window, `ParseYouTubeID`, `YouTubeFrame`, the limiter, the picture harness, the pattern of
  `storage-fixture`. No new dependency, no new service on the server.
- **IV. Arabic RTL and accessibility**: ✅ existing components; the hero's change is announced and does not steal the focus;
  axe on every new screen and state.
- **V. Security**: ✅ admin routes under the same boundary and sweep; links limited by platform and host; the server opens no
  address that a person typed, it only asks YouTube for an id; the key has one reader and an allowlist entry; the list of
  frames grows by one host.
- **VI. Religious content**: ✅ titles and descriptions come from the sheikh's own channel, copied or left empty, never cut or
  rewritten (Q5). A playlist of another channel is warned about. Announcements are typed by an admin. The fake uses marked
  test texts.
- **VII. Traceability and tests**: ✅ table in the spec; every task names its FR. "YouTube import and sync" and "live hero
  switching" are two of the end-to-end journeys that the constitution asks for: T019, T026, T032.
- **VIII. Simple, reusable**: ✅ the channel comes from the settings; nothing about this sheikh is in the code.

**Post-design re-check**: ✅. The one point that could look like a violation: importing publishes lessons nobody has read on
this site (Q3). They are already public on the sheikh's channel, `BR-Y2` decides the same for the sync, and the preview shows
them first.

## Project Structure

### Documentation (this feature)

```text
specs/004-youtube/
├── spec.md               # requirements, questions Q1–Q14, assumptions
├── plan.md               # this file
├── research.md           # decisions R1–R16
├── data-model.md         # migration 0004, states, audit events
├── contracts/
│   ├── http-api.md       # admin and public routes
│   ├── ui-routes.md      # screens, words, the privacy page's text
│   └── youtube.md        # calls, failures, settings, the fake's control address
├── quickstart.md         # how to try it on a laptop, and by hand with the real services
├── checklists/requirements.md
├── owner-checklist.md    # for Ahmed, in Egyptian Arabic
├── tasks.md
└── analysis.md
```

### Source Code (repository root)

```text
backend/
├── internal/youtube/                     # new: client, types, ISO duration, budget
│   └── youtubetest/                      # new: the fake
├── internal/content/
│   ├── youtube.go                        # + ParsePlaylistID, ParseChannel
│   ├── youtube_import.go                 # new: preview, import
│   ├── youtube_sync.go                   # new: one series against its playlist
│   ├── youtube_videos.go                 # new: daily check, review of a lesson
│   ├── items.go, series.go, service.go   # locally_edited, review_reason, system actor, new refusals
├── internal/live/                        # new: state, detection, manual streams, promos
├── internal/publicsite/home.go           # unchanged; the handler adds live and promo
├── internal/httpapi/
│   ├── youtube_handlers.go, live_handlers.go, promo_handlers.go   # new
│   └── public_handlers.go, content_handlers.go, settings_handlers.go
├── internal/config/                      # YOUTUBE_*, LIVE_CHECK_INTERVAL, SYNC_INTERVAL
├── internal/db/migrations/0004_youtube.{up,down}.sql, schema.go
├── cmd/worker/main.go                    # three loops
└── cmd/youtube-fixture/                  # new, in the test image only

frontend/src/
├── app/admin/import/page.tsx             # built
├── app/admin/live/page.tsx               # built
├── app/(public)/page.tsx                 # HeroSwitch
├── app/(public)/privacy/page.tsx         # new
├── components/admin/{playlist-import,series-youtube,missing-videos,video-review,live-status,manual-live,promo-list,promo-form}.tsx
├── components/public/{hero-switch,live-hero,promo-hero}.tsx
├── components/player/facebook-frame.tsx
└── lib/{api/youtube.ts,api/live.ts,live/poll.ts,formatters/minutes-ago.ts}

deploy/                                   # of 009: Caddy's frame list, providers.env.example, host-check.sh
frontend/e2e/{admin-import,admin-live}.spec.ts, frontend/e2e/public/{live,privacy}.spec.ts
```

**Structure Decision**: import and sync write lessons, so they live in `internal/content`, where numbers, states, versions and
audit are already enforced; a second place that inserts lessons would have to repeat these rules. `internal/live` holds what
is not content. `internal/publicsite` keeps its promise to read only the public views: the home page's handler asks both and
puts the answers together.

## Order of the work

1. Documents, the Facebook try, migration, client and fake (T001–T012).
2. Import, then sync (US1, US2). From here content can be filled.
3. Live detection, hero, manual stream (US3, US4).
4. Missing videos, lengths, announcements, privacy page (US5–US8).
5. Production files, all checks, pictures (T050–T055).
6. Part B with Ahmed: the key, real playlists, a test stream, going online.

US3 and US4 need nothing from US1 and US2, so they can be built first if a live stream matters more than the import. Part B's
T060 (the key) takes a quarter of an hour and costs nothing: the earlier it happens, the earlier T061 compares the fake with
YouTube.

## Risks

| Risk | What is done |
|---|---|
| A stream shows late, or not at all, in the uploads list | T064 tries it on a real stream before going online; three ways out in research R8; the manual stream works in seconds |
| A bug or a half answer hides half of the site | Two complete readings, no hiding after an error, the brake, counted over the series, nothing is deleted, one press brings a lesson back (R5) |
| The daily budget runs out | Counted before each call; syncs stop first. First thing to change: 60 minutes for the sync of ongoing series, one setting |
| YouTube takes the key away because of its rules | R12: privacy page, 30 days, nothing over the player, no `search.list` |
| Someone imports another person's playlist | The channel's name in the preview and a warning; the audit log says who |
| Facebook changes its player's address | The card is one choice away, without a release |
| The migration on a site that is online | Additive; rehearsed in 009's rehearsal; backup before it |
| 009 is not merged when 004 starts | A15 of the spec; only T050 and T051 need it |

## Complexity Tracking

| Part | Why it is needed | Simpler choice, and why not |
|---|---|---|
| `series_videos` beside `items` | A deleted or changed lesson must not come back (FR-012) | A look at `items.youtube_video_id`: gone after the 30-day clean-up, wrong after a video was replaced |
| `youtube_videos` beside `items` | Lengths that are read daily without conflicts for an admin who is editing | `items.duration_sec`: mixes two meanings, and every check would raise `version` |
| A fake as a program of its own | Two required end-to-end journeys | Answers faked in the browser: would test neither the sync nor the detection |
