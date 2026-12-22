# Analysis: 003 Public Site

Run on 2026-12-22 following `/speckit-analyze` over spec.md, plan.md and tasks.md (and the design documents beside
them) against constitution v1.0.0. The planner wrote and analysed these documents in one session, so this is not a
review; the reviewer checks them again.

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
| K3 | Constitution VI | HIGH | FR-040, Q14 | The constitution, `DESIGN_SYSTEM.md` §9 rule 5 and `CLAUDE.md` ask for marked placeholders in the UI; Ahmed wants none on the published site | Exception approved by Ahmed. The proposed text is in plan.md; T003 applies it only after he approves it |
| C3 | Conflict | HIGH | data-model.md, Q6 | The migration gave the mosque's name and the line under the sheikh's name default values from the prototype | Both start empty; T005 checks it |
| E3 | Coverage | HIGH | FR-040 | "No square brackets" had no check, and the seeded test settings would hide a failure | T065 clears the settings and opens every page of one shared list, which T013 compares with the app's files |
| I5 | Inconsistent | MEDIUM | T073, Q14 | The real biography was still a condition of 010 | Removed: the section is hidden instead |
| I6 | Inconsistent | MEDIUM | T044, plan, quickstart, contracts | The ask card was still in the component list and the empty home page | Removed |
| U3 | Underspecified | MEDIUM | FR-029 | Mosque fields can be filled in part | Each part shows alone; no card when all are empty (US8, D13) |
| E4 | Coverage | MEDIUM | FR-032, `PRD.md` §4.12 | The PRD asks for the mosque's details on `/about`; the first version followed the artboard, which has none | The schedule's mosque card is used there too, D13 |
| O4 | Open | MEDIUM | Q5, `PRD.md` §8 | 009 can move before 006, and the site would then go online with links to a "coming soon" اسأل الشيخ page | Ahmed decides before such a publication; recorded in the spec, "Before going online", and carried to the PRD by T073 |
| L1 | Wording | LOW | research R13 | The escape for `<` was lost in the text | Written as `\u003c` |

## Coverage summary

| Requirement | Tasks |
|---|---|
| FR-001–FR-003 only public content, same 404, no private fields | T004, T005, T007, T008, T012, T013 |
| FR-004 at once | T008, T010, T013 |
| FR-005 remembered lesson checked | T031, T034 |
| FR-006 sweep | T012, and the sweep case in T015, T034, T042, T047, T053, T058, T063, T066 |
| FR-007 series list | T014, T017, T019, T020 |
| FR-008 series page | T014, T017, T021 |
| FR-009 lesson page | T014, T017, T026, T027 |
| FR-010 lectures | T046–T049, T051 |
| FR-011 علم page | T046, T047, T050 |
| FR-012, FR-013 home and hero | T041–T045, T059 |
| FR-014 address holds the view | T020, T048, T051 |
| FR-015, FR-016 video and audio, YouTube | T018, T024 |
| FR-017, FR-018 player, one sound | T018, T022, T023, T031, T036 |
| FR-019 continuous audio, small player | T031, T033, T035 |
| FR-020 lock screen | T036, T040 |
| FR-021, FR-022 resume and marks | T030, T032, T037, T038 |
| FR-023 MP3 download | T018, T025, T026 |
| FR-024 end of a lesson | T039 |
| FR-025–FR-027 search | T005, T052–T055 |
| FR-028–FR-030 schedule | T056–T061 |
| FR-031 settings fields | T004, T005, T062, T063 |
| FR-032 about | T064, T065 |
| FR-033, FR-034 search engines, site map | T013, T029, T066 |
| FR-035 sharing | T028 |
| FR-036 pictures | T072, T076 |
| FR-037 access | T068 |
| FR-038 speed | T069 |
| FR-039 no session | T008, T070 |
| FR-040 no placeholder on a public page | T013, T059, T062, T064, T065 |

Tasks without a requirement: T001–T003, T071, T073–T077 (process and constitution).

## Metrics

40 functional requirements, 9 success criteria, 77 tasks, 100% coverage, 0 critical findings, 0 unresolved placeholders,
0 questions that hold up the build. Waiting for Ahmed later: the wording for principle VI (before the merge) and O4 (before a
publication that comes before 006).

Tasks per story: setup 3, foundation 8, US1 5, US2 13, US3 11, US4 5, US5 6, US6 4, US7 6, US8 4, polish 12.
