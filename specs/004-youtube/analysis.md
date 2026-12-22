# Analysis: 004 YouTube and Live

Run on 2026-12-22 following `/speckit-analyze` over spec.md, plan.md and tasks.md (and the design documents beside them)
against constitution v1.1.0, and against the code of `003-public-site` at `d7dc083`. The planner wrote and analysed these
documents in one session, so this is not a review; the reviewer checks them again.

The SpecKit shell scripts could not run in this environment (its command list does not allow them), so the folder, the
templates and the prerequisites were handled by hand, in the same order: specify, clarify, plan, tasks, analyze.

## Findings

All were fixed in the documents, except O1–O6, which are open.

| ID | Category | Severity | Location | Finding | Resolution |
|----|----------|----------|----------|---------|------------|
| K1 | Constitution VI | HIGH | FR-004, `BR-Y2` | A wrong link would publish another person's lessons under the sheikh's name at once | The preview names the channel and warns (FR-008); the audit log says who |
| K2 | Constitution VI | HIGH | FR-005 | Cutting a phone number out of a description would change the sheikh's text | Copied or left empty, never edited; Q5 |
| C1 | Conflict | HIGH | `BR-Y4` | "Later edits are not pulled" against YouTube's rule III.E.4: refresh or delete after 30 days | A `[PROPOSAL]` changes: Q1, FR-014, T004 |
| C2 | Conflict | HIGH | A2, `items.locally_edited` | The column is `false` for every lesson that an admin typed by hand. The first daily check would overwrite their titles with YouTube's | The migration sets it to `true`; T006 |
| C3 | Conflict | HIGH | `items.go`, `UpdateItem` | It writes back the `duration_sec` that it read. A joined length in `itemSQL` would be saved as the length of a sound file at the first edit | "Trap" in data-model.md; a field of its own; T012 tests it |
| C4 | Conflict | HIGH | `trash.go`, `Purge` | Deleted lessons are removed after 30 days. A sync that looks for the video among lessons would bring them back on day 31 | `series_videos` (research R5); T020 |
| C5 | Conflict | HIGH | `BR-L2`, `ARCHITECTURE.md` §5.1 | 90 seconds of checking and 60 seconds of an open page make two and a half minutes; the `[DECIDED]` rule says about two | An open page asks every 30 seconds; FR-026, T005 |
| C6 | Conflict | MEDIUM | `ARCHITECTURE.md` §5.1, 003 | "Cached 30 s" against 003's rule that nothing public is stored between | No cache; T005 |
| C7 | Conflict | MEDIUM | 003, contracts/http-api.md | It expects `live` as a kind of `hero`. An open page could then not go back to the other hero without asking again | A field beside it; research R9 |
| U1 | Underspecified | HIGH | `BR-Y3` | "Hidden when the video is gone" does not say how sure one has to be. One bad answer could hide a whole series | Two complete readings, ten minutes apart, and a brake: FR-016, T039 |
| U2 | Underspecified | HIGH | FR-027 | Taking the live hero away after five minutes without YouTube would cut off everyone who is watching | A started player stays; FR-026, T032 |
| U3 | Underspecified | HIGH | brief | YouTube's rules need a privacy page and links to its terms. The site has neither and the brief does not name it | US8, FR-038, Q10 |
| U4 | Underspecified | MEDIUM | A5 | «سيبه مخفي» on a hidden lesson would do nothing in `SetItemState`, so the mark would stay for ever | A route of its own for the decision; T040 |
| U5 | Underspecified | MEDIUM | FR-030 | A manual stream that is over but was never stopped would block the next start through the unique index | A start closes it first; T034 |
| U6 | Underspecified | MEDIUM | FR-037 | Go puts the whole address of a failed request into the error, so a key in the address reaches the log | The key goes into a header. Tried with an invented key: the service reads it there (research R2); T009 |
| U7 | Underspecified | MEDIUM | FR-022 | Many uploads could push a stream that was announced long ago out of the newest 40 | Announced streams are remembered by id; T027 |
| U8 | Underspecified | MEDIUM | US1 | A series restored from the trash after its playlist was imported again | 409 with the reason; T017 |
| E1 | Coverage | MEDIUM | `BR-Y3`, 009 Q15 | The marks belong to a dashboard that does not exist before 006 | In the series list and the editor; Q13, T053 |
| E2 | Coverage | MEDIUM | FR-041 | 009 has no alert for a sync or a detection that stopped | T050 |
| I1 | Inconsistent | MEDIUM | `PRD.md` §5.2 | It asks for a thumbnail and for numbers that can be edited in the preview. The artboard has no picture and says that numbers are edited after the import | The artboard rules (constitution II); T004 |
| I2 | Inconsistent | LOW | `ARCHITECTURE.md` §4, `OPERATIONS_COSTS.md` | Both plan a setting for the channel's id | Found from the link that is there; T005 |
| I3 | Inconsistent | LOW | artboard, `BR-L4` | The artboard has three platforms and no title; the rules have four and an optional title | The rules, as D6 |
| O1 | Open | HIGH | Q1–Q14 | All answers are assumed. Q10 stops going online; the pictures of D1–D12 wait for his eyes | Ahmed; T054, T062 |
| O2 | Open | HIGH | research R8 | No official page says how soon a stream is in the uploads list | T064 with a real stream before going online; three ways out |
| O3 | Open | MEDIUM | research R11 | Facebook's page does not describe the address of its `iframe` | T003 before anything is built on it; the card is the other way |
| O4 | Open | MEDIUM | research R8 | That a premiere is told from a stream by its length is our conclusion, not YouTube's text | T064. If wrong, a premiere shows the badge while it runs |
| O5 | Open | MEDIUM | contracts/youtube.md | What YouTube answers for a private and an unknown playlist was not found in the documentation | T061 compares; both get the same sentence in any case |
| O6 | Open | MEDIUM | 003, 009 | Neither is merged; 004 changes files that 009 creates | T001; only T050 and T051 need 009 |

## Coverage

| | Count | With a task |
|---|---|---|
| Functional requirements | 41 | 41 |
| Success criteria | 10 | 10 |
| User stories | 8 | 8 |
| Tasks | 64 (55 local, 9 with Ahmed) | none without a requirement except T001, T053, T055 and T063, which prepare or finish |

Checked by a script: every FR and SC of the spec is named in tasks.md and in the spec's table of checks; no task number is
used twice; every task number that a document mentions exists (T056–T059 are kept free on purpose).

## Constitution

No violation is left. "YouTube import and sync" and "live hero switching", two of the journeys that principle VII demands,
are T019, T026 and T032. No code was written and no test was run for this plan.
