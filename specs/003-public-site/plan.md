# Implementation Plan: Public Site

**Branch**: `003-public-site` | **Date**: 2026-12-22 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/003-public-site/spec.md`

**Gate before the build**: 002 is merged and this branch is rebased on `main` (A1). Ahmed answered Q1–Q18 on
2026-12-22.

## Summary

Build the public pages on a read-only API that can only see published content: two database views hold the
visibility rule, one Go package reads through them, and an automatic sweep proves that nothing else gets out. On top
of it: the series, lesson, lecture, علم, home, search, schedule and about pages from the prototype, rendered on each
request with no stored copies; one audio player that lives in the public layout and keeps playing between pages, with
resume on the device; Arabic-aware search on trigram indexes; and a small admin tab for the weekly schedule.
Research: [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.26.x; TypeScript 5, Node 22 (unchanged)

**Primary Dependencies**: Gin, pgx; Next.js 15.5 App Router, React 18, Tailwind 3, Radix, lucide-react. None added

**Storage**: PostgreSQL 16 (migration `0003_public_site`, extension `pg_trgm`, which ships with PostgreSQL); the
public bucket of 002; the browser's `localStorage` for listening

**Testing**: `go test` unit and `-tags=integration`; Node test runner; Playwright e2e, axe, visual harness,
Lighthouse CI

**Target Platform**: unchanged; browsers: iOS Safari 16+, Chrome on Android, current desktop browsers

**Project Type**: web application (Go API + worker, Next.js)

**Performance Goals**: every public page ready on the server within 300 ms and search within 300 ms with 600 lessons
and 200 items (SC-007); Lighthouse mobile ≥ 85 performance and ≥ 95 accessibility on `/`, a series and a lesson (SC-006)

**Constraints**: no unpublished content anywhere (FR-001–FR-006); no stored copies of content; no session lookups on
public pages; tokens only; Arabic RTL; no religious text; nothing from YouTube before a press

**Scale/Scope**: ~600 lessons, ~200 standalone items, 10 public pages, 1 admin tab, 15 public and 5 admin API routes

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Product docs**: ✅ with updates. No `[DECIDED]` rule changes. Five places in the documents differ from the
  recommendations: PRD §3 (`/lectures/{slug}`), PRD §4.1 (number of latest lessons), `ARCHITECTURE.md` §4
  (`schedule_entries`) and §8 (search without full-text search), and one line of `DESIGN_SYSTEM.md` (where the
  small player hides). They were raised as Q2, Q9, Q10, Q15 and research R6. Ahmed's answers to Q5 and Q14 add
  two: the ask card in PRD §4.1 waits for 006, and `DESIGN_SYSTEM.md` §9 rule 5 (placeholder copy stays as
  `[…]`) no longer applies to the published site. T003 updates the documents **before** the code.
- **II. Prototype**: ✅ artboards named per route; undrawn screens are D1–D13; pictures listed in contracts/ui-routes.md.
  003 replaces the accepted pictures of `/`, `/#menu` and `/series`, and says so.
- **III. Reuse, no invention**: ✅ reuses the rate limiter, admin boundary, audit, settings screen, taxonomy, public
  bucket, picture harness, `EmptyState`/`ErrorState`. No new dependency or service.
- **IV. Arabic RTL and accessibility**: ✅ native range control for seeking, labelled buttons from the prototype, 44 px,
  reduced motion, axe on every page, search normalisation as written in `ARCHITECTURE.md`.
- **V. Security**: ✅ visibility enforced in the database, not in pages; same 404 for every reason; search limited;
  schedule writes checked, audited and in the permission sweep; text from admins is always shown as plain text; JSON-LD
  escaped.
- **VI. Religious content**: ✅ with one exception, approved by Ahmed (see Complexity Tracking). No text is written for
  the sheikh and no mosque detail is invented; the new settings start empty; sample titles and the prototype's bracketed
  texts appear only in test data.
- **VII. Traceability and tests**: ✅ verification table in the spec; every task names its FR.
- **VIII. Simple, reusable**: ✅ names, mosque and links from settings; the share picture has no name in it; no tenancy.

**Post-design re-check**: ✅. The views keep the rule in one place; no violation to justify.

## Project Structure

### Documentation (this feature)

```text
specs/003-public-site/
├── spec.md, plan.md, research.md, data-model.md, quickstart.md
├── contracts/http-api.md, contracts/ui-routes.md
├── checklists/requirements.md
├── tasks.md, analysis.md
└── review-notes.md            (written by the builder)
```

### Source Code

```text
backend/
├── internal/db/migrations/0003_public_site.{up,down}.sql   (new)
├── internal/publicsite/       (new: read-only store: series, lessons, lectures, home, search,
│                               sitemap, playback; visibility sweep)
├── internal/schedule/         (new: entries, notices, order, audit)
├── internal/settings/         (adapt: four fields, about read)
├── internal/storage/public.go, internal/media/publish.go   (adapt: download name for audio)
├── internal/ratelimit/        (adapt: search policy)
├── internal/httpapi/          (new: public_handlers.go, schedule_handlers.go; router, matrix, route list)
└── cmd/e2e-seed/              (adapt: public fixtures with PUBLIC-/SECRET- markers)

frontend/src/
├── app/(public)/              (page.tsx, series/, lectures/, category/, schedule/, about/, search/, layout)
├── app/sitemap.ts, robots.ts, not-found.tsx, error boundaries
├── app/admin/settings/        (tab schedule)
├── components/public/         (page-header, back-header, pattern-band, series-card, lesson-row, lecture-row,
│                               filter-chips, sort-button, pager, hero, latest-list, week-list, category-tiles,
│                               share-menu, attachment-row, prev-next, lesson-list, notice-box,
│                               mosque-card)
├── components/player/         (player-provider, audio-panel, mini-player, seek-bar, speed-button,
│                               media-switch, youtube-frame, download-link)
├── components/admin/          (schedule-list, schedule-form)
└── lib/
    ├── api/public.ts          (typed reads for the server; search for the browser)
    ├── player/                (machine, listening-store, media-session, tabs-channel)
    ├── formatters/            (count, lesson-date, relative-day)
    └── seo/                   (metadata, json-ld)
```

**Structure Decision**: a new read-only package beside `content`, so that admin code and public code never share a
query. Public components in their own folder; the player apart from the pages, because it outlives them.

## Implementation phases

1. **Setup**: check the 002 assumptions, write Ahmed's answers into the product documents.
2. **Foundation**: migration, views, `publicsite` skeleton, the sweep, fixtures, formatters, page headers.
3. **US1** visibility: every rule of the table proven on the first routes and on the pages' 404.
4. **US2** series and lesson pages with players → the milestone's "done when".
5. **US3** continuous audio, resume, lock screen, marks.
6. **US4** home, **US5** lectures and علوم, **US6** search, **US7** schedule, **US8** about.
7. **Polish**: search engines, speed, access, pictures next to the prototype, quickstart, review package.

## Risks

| Risk | Answer |
|---|---|
| 002 changes a table or a rule after its review | only the views and their test table know them; T002 checks A1–A24 first |
| A later feature adds a public route and forgets the rule | the sweep fails on an uncovered route (FR-006) |
| iOS stops background audio or refuses to resume | tested on a real iPhone before the review (T040); the position is saved every 5 s, so nothing is lost |
| Rendering on every request is too slow on the small server | measured with 800 records in CI (T067); 009 can add memory or a copy that only the API can clear |
| YouTube changes its embedding rules | the link to YouTube is always there |

## Complexity Tracking

| Exception | Why | Approved |
|---|---|---|
| Constitution VI and `DESIGN_SYSTEM.md` §9 rule 5 ask for clearly marked placeholders where the sheikh's content is missing. 003 leaves the part out instead (FR-040) | A bracketed text on the published site looks broken. The purpose of the principle, that nobody writes in the sheikh's name, is kept | Ahmed, 2026-12-22: the exception and the wording below |

### Approved wording for principle VI

**Approved by Ahmed on 2026-12-22, all three texts as written here.** T003 puts them in place word for word, in a commit of
its own. Any other wording needs his approval again. The planner has changed nothing outside this folder.

**1. `.specify/memory/constitution.md`, principle VI.** The second point stays as it is. This point is added after it:

> - **Published site**: a public page never shows a placeholder. A section whose content is not yet supplied is left out,
>   with its heading, until an admin enters the content. Placeholders stay for design, tests and test data. Leaving a
>   section out never allows anyone to write its content instead of the sheikh.

The version becomes 1.1.0 (MINOR), last amended 2026-12-22: guidance is added, the ban on writing the sheikh's words is unchanged, and no existing
page stops complying.

**2. `CLAUDE.md`.** "Use the bracketed placeholders from the prototype." becomes:

> Use the bracketed placeholders from the prototype in design and tests only; on the published site, leave out a section
> whose content is missing.

**3. `docs/product/DESIGN_SYSTEM.md` §9, rule 5** becomes:

> 5. Placeholder copy for religious content (answers, biography) stays as `[…]` in design and tests until the sheikh
>    provides text — never invented. On the published site, an empty section is hidden.
