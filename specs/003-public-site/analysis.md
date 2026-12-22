# Analysis: 003 Public Site

Run on 2026-12-22 following `/speckit-analyze` over spec.md, plan.md and tasks.md (and the design documents beside
them) against constitution v1.0.0, three times; the task numbers of a run are the ones of that day. The planner wrote and
analysed these documents in one session, so this is not a review; the reviewer checks them again.

## Findings

All were fixed in the documents, except O2 and O3, which wait for the build. O1 was closed by Ahmed's answers.

| ID | Category | Severity | Location | Finding | Resolution |
|----|----------|----------|----------|---------|------------|
| C1 | Conflict | HIGH | FR-021, FR-005 | "Listening history is never sent to the server" contradicted the check that a remembered lesson is still public | FR-021 names the one question that is asked |
| C2 | Conflict | HIGH | FR-003, FR-023 | Public data could not contain a file's original name, while the download needs a readable name | The clause is dropped; research R10 says which name is used |
| U1 | Underspecified | HIGH | FR-022, T038 | «سمعت 2 من 120» and "continue from the first not heard" need every lesson of the series, but the page has 50 | `GET /series/:slug/index`, series id in the stored record, research R8 |
| E1 | Coverage | HIGH | SC-001 | "Home to sound in three taps" was only tested from the series page | Added to T045 |
| E2 | Coverage | HIGH | SC-002, FR-039 | No task cited SC-002; FR-039 had no kind of check | T012; verification table |
| K1 | Constitution I | HIGH | plan, Q2, Q9, Q10, Q15, R6 | Five recommendations differ from the product documents (none from a [DECIDED] rule) | Named in the plan's check; T003 updates the documents before the code |
| K2 | Constitution I | MEDIUM | FR-037 | `PRD.md` §7 asks for adjustable text size; the spec did not mention it | FR-037 and a `[PROPOSAL]` line; T068 |
| I1 | Inconsistent | MEDIUM | research R5, contracts | Unknown filter values: "default" in one, "empty" in the other | Empty in both. It is also the safer answer: it equals a علم without public content |
| I2 | Inconsistent | MEDIUM | FR-022, proposals | "Played to the end" against 95% | 95% in both |
| I3 | Inconsistent | MEDIUM | FR-013, `BR-L1` | The hero's fallback for "no ongoing series" was not named as an addition to the rule | Listed under `[PROPOSAL]` |
| U2 | Underspecified | MEDIUM | LessonDesktop | A series of 600 lessons has no drawn list beside the player | The 50 around the current lesson, T027 |
| X1 | Duplicate | LOW | T052, T067 | Search speed tested twice | Kept in T067 |
| I4 | Inconsistent | LOW | plan | Wrong task number and route count | Corrected |
| O1 | Open | HIGH | spec Q1–Q18 | The spec was written on recommendations that Ahmed had not answered | **Closed 2026-12-22**: answered; see the second run |
| O2 | Open | HIGH | spec A1–A24 | 002 can still change | T002, before any code |
| O3 | Open | MEDIUM | R10 | That R2 keeps the download header on a copy was not tested here | T025 on MinIO; the R2 test when credentials exist |

## Second run, after Ahmed's answers (2026-12-22)

| ID | Category | Severity | Location | Finding | Resolution |
|----|----------|----------|----------|---------|------------|
| K3 | Constitution VI | HIGH | FR-040, Q14 | The constitution, `DESIGN_SYSTEM.md` §9 rule 5 and `CLAUDE.md` ask for marked placeholders in the UI; Ahmed wants none on the published site | Exception and wording approved by Ahmed on 2026-12-22. The text is in plan.md; T003 applies it word for word |
| C3 | Conflict | HIGH | data-model.md, Q6 | The migration gave the mosque's name and the line under the sheikh's name default values from the prototype | Both start empty; T005 checks it |
| E3 | Coverage | HIGH | FR-040 | "No square brackets" had no check, and the seeded test settings would hide a failure | T065 clears the settings and opens every page of one shared list, which T013 compares with the app's files |
| I5 | Inconsistent | MEDIUM | T073, Q14 | The real biography was still a condition of 010 | Removed: the section is hidden instead |
| I6 | Inconsistent | MEDIUM | T044, plan, quickstart, contracts | The ask card was still in the component list and the empty home page | Removed |
| U3 | Underspecified | MEDIUM | FR-029 | Mosque fields can be filled in part | Each part shows alone; no card when all are empty (US8, D13) |
| E4 | Coverage | MEDIUM | FR-032, `PRD.md` §4.12 | The PRD asks for the mosque's details on `/about`; the first version followed the artboard, which has none | The schedule's mosque card is used there too, D13 |
| O4 | Open | MEDIUM | Q5, `PRD.md` §8 | 009 can move before 006, and the site would then go online with links to a "coming soon" اسأل الشيخ page | Ahmed decides before such a publication; recorded in the spec, "Before going online", and carried to the PRD by T073 |
| L1 | Wording | LOW | research R13 | The escape for `<` was lost in the text | Written as `\u003c` |

## Third run, after the independent review of `2970954` (2026-12-22)

The review answered `REQUEST_CHANGES`: 3 blocking findings and 9 notes. All twelve were checked against the code of `main`,
or tried, before anything was changed. All twelve hold; none was turned down.

| ID | Severity | Finding of the review | Checked how | Where it is fixed |
|----|----------|-----------------------|-------------|-------------------|
| B1 | Blocking | The new test data goes into 002's shared seed and changes accepted admin pictures. A22 named three screens; there are 18, 14 of them admin | Read `seedContent`, `baselines.spec.ts`, `admin-items.spec.ts` | A data set and a test run of their own: research R15, T006, T078; A22; FR-041, T076, T090 |
| B2 | Blocking | The sweep in `internal/publicsite` cannot see a public route of another package | Read `httpapi/authorization_test.go`: the full route list is there | The sweep moves beside it and starts from every `GET` outside the admin area, with four written exceptions and a forgotten route as proof: research R2, FR-006, T012, contracts/http-api.md |
| B3 | Blocking | FR-004 was tested on the development server, where a page served from a copy cannot be seen; the root layout has `revalidate = 60` | Tried on a production build: a hidden lesson stayed on its page and in the site map; one line in the public layout and one in `sitemap.ts` stop it | Research R3, T011, T066; tests on the production build only: FR-004, T013, T078, quickstart.md |
| N1 | Note | Seeded MP3 rows have no file, so the player tests cannot play | Read `seedAudio` | A21, research R15, T006 |
| N2 | Note | The server part of the settings fields came in US8, but US2 and US7 need it | Read the task order | T062 and T063 move to Phase 2; the form goes to US7 (T089), `GET /about` stays in US8 (T091) |
| N3 | Note | Without JavaScript the "not found" and error pages are empty, and wrong addresses have no site header | Tried in Chromium with JavaScript on and off | Wrong addresses: fixed (D16, T079). The two empty pages: a limit of Next.js, now written down in FR-033's edge cases, research R4 and contracts/ui-routes.md, and tested (T081) |
| N4 | Note | No test for the end of a lesson, sharing, reading without JavaScript; brackets not looked for in JSON-LD | Read the test tasks | T031, T082, T081, T065; research R16 |
| N5 | Note | The character class of research R6 is refused by PostgreSQL | Tried on PostgreSQL 16: "invalid character range"; the `\u` spelling works, also under `COLLATE "C"` | Research R6 |
| N6 | Note | T004 and T005 do not name `schema.go` and `main_test.go`; the number 72 in `ci.yml` | Read the three files, and found a third test, `TestSchemaVersionRange` | T004, T005, data-model.md; T078 takes the paths and the number from one list |
| N7 | Note | T003 leaves stale lines in the PRD and `ARCHITECTURE.md` | Read them | T003: PRD §5.7 and §7, `ARCHITECTURE.md` §1 and §3; plan.md, principle I |
| N8 | Note | The phone risk is met only at the end of US3 | Agreed | T084, right after T033; T040 stays the full test |
| N9 | Note | A11 speaks of fixes that wait for a review | They are in `main` | A11, and the whole A1–A24 table, read again on `main` |

Ahmed's four decisions of the same day: the four settings screens (FR-041, T089, T090), acceptance phase by phase (SC-008,
research R18, eight acceptance tasks), the sentence about the admin (D14, FR-029, T059, T061), the search field (D15, T054).

Found while analysing the changed documents:

| ID | Category | Severity | Location | Finding | Resolution |
|----|----------|----------|----------|---------|------------|
| I7 | Inconsistent | MEDIUM | T072, T076 | Both still took and accepted pictures at the end, against the new decision | T072 collects the answers, T076 checks that nothing else changed |
| I8 | Inconsistent | MEDIUM | US4, US7 | The home page is accepted in US4 and changes again in US7 | Written down: it is accepted twice (research R18, T086, T090) |
| E5 | Coverage | MEDIUM | T013, T066 | The site map is built last, so the first visibility test cannot see a lesson leave it | T066 adds that case |
| U4 | Underspecified | LOW | contracts/http-api.md | 002's settings form saves without the new fields until T089 | A missing field keeps its value; T062 tests it |
| O5 | Open | LOW | T078 | How long the Screenshots job takes with two sets is an estimate | T078 measures it |
| O6 | Open | MEDIUM | T084, R10 | Real phones, and R2's handling of the download name, cannot be tried by a planner | T084, T040; R10, "to confirm in the build" |

## Coverage summary

| Requirement | Tasks |
|---|---|
| FR-001–FR-003 only public content, same 404, no private fields | T004, T005, T007, T008, T012, T013, T079 |
| FR-004 at once, no stored copies | T008, T010, T011, T013, T066 |
| FR-005 remembered lesson checked | T031, T034 |
| FR-006 sweep | T012, and the sweep case in T015, T034, T042, T047, T053, T058, T066, T091 |
| FR-007 series list | T014, T017, T019, T020 |
| FR-008 series page | T014, T017, T021 |
| FR-009 lesson page | T014, T017, T026, T027 |
| FR-010 lectures | T046–T049, T051 |
| FR-011 علم page | T046, T047, T050 |
| FR-012, FR-013 home and hero | T041–T045, T059 |
| FR-014 address holds the view | T020, T048, T051 |
| FR-015, FR-016 video and audio, YouTube | T018, T024 |
| FR-017, FR-018 player, one sound | T018, T022, T023, T031, T036 |
| FR-019 continuous audio, small player | T031, T033, T035, T084 |
| FR-020 lock screen | T036, T040, T084 |
| FR-021, FR-022 resume and marks | T030, T031, T032, T037, T038 |
| FR-023 MP3 download | T018, T025, T026 |
| FR-024 end of a lesson | T031, T039 |
| FR-025–FR-027 search | T005, T052–T055 |
| FR-028–FR-030 schedule | T056–T061 |
| FR-031 settings fields | T004, T005, T062, T063, T089 |
| FR-032 about | T064, T065, T091 |
| FR-033, FR-034 without JavaScript, search engines, site map | T013, T029, T066, T081 |
| FR-035 sharing | T028, T082 |
| FR-036 pictures | T072, T076, and the acceptance tasks |
| FR-037 access | T068 |
| FR-038 speed | T069 |
| FR-039 no session | T008, T070 |
| FR-040 no placeholder on a public page | T013, T059, T062, T064, T065, T091 |
| FR-041 the rest of the admin panel does not change | T006, T078, T076, T090 |
| SC-008 acceptance phase by phase | T080, T083, T085, T086, T087, T088, T090, T092 |

Tasks without a requirement: T001–T003, T071, T073–T075, T077 (process and constitution).

## Metrics

41 functional requirements, 9 success criteria, 92 tasks, 100% coverage, 0 critical findings, 0 unresolved placeholders,
0 questions that hold up the build. Waiting for Ahmed: the second look at this plan, then his word to start; later O4
(before a publication that comes before 006).

Tasks per phase: setup 3, foundation 11, US1 7, US2 16, US3 13, US4 6, US5 7, US6 5, US7 8, US8 4, polish 12.
