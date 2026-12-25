# Notes for the reviewer: 006 Ask the Sheikh

Part A of [tasks.md](tasks.md) is built in six parts, each with a review of its own:

1. Setup and foundation (T001–T009)
2. Ask and follow (T010–T022)
3. Answer with text, lesson and voice (T023–T037)
4. Delivery by email and Telegram (T038–T048)
5. Publishing, privacy, dashboard (T049–T063)
6. Speed, rehearsal, pictures (T064–T068)

Built on 005 at `855a9cb`, before 005 is merged, as Ahmed asked on 2026-12-25. Findings on 005 are repaired there and merged
into this branch. The answers of [owner-checklist.md](owner-checklist.md) are the planner's proposals until Ahmed answers.

## Before any code

- **T001, 005 as it was built against `1b87782`.** A1 to A8 hold; the next migration is `0006`. What moved, or was not said:
  - `fromOutside()` (`media/probe.go`) has the reader `mov` and the decoders of films written into it. T033 makes them
    arguments. `filmTool()` is used as it is.
  - The function `media_asset_versions_enforce_immutability` of `0005` names `THUMBNAIL` in three places, as data-model.md says.
  - Three more kept tests of `internal/db` take the newest migration for 0005: `TestSchemaVersionRange`,
    `TestOwnVideoMigration` ("nothing to do the second time") and `TestOwnVideoGoingBack`. They now say 0005 where they mean it.
    Nothing they check is weaker.
  - Since 005 the original of a film goes some days after it is ready (`DeleteFilmOriginals`), and its version stays `READY`.
    Nothing in 006 reads originals of films.
- **T002, T003.** No `[DECIDED]` rule changed a word. `BR-Q4` says 20 instead of 5 (Q5), `BR-N7` and `BR-D1` have the sentences of
  Q9 and Q1. The contracts of 009 name the new header, the new log and the four new settings.

## Part 1: setup and foundation (T001–T009)

**Kept tests that were turned round or extended**, each named in its commit:

| Test | Why |
|---|---|
| `internal/db`: `content_schema_test.go`, `own_video_schema_test.go`, `schema_test.go` | the kinds, the audit modules and the newest migration are others now; where 0005 was meant, it is said |
| `internal/config`, `cmd/api`, `cmd/bootstrap-admin`, `internal/queue` | outside development two new keys are required, so their complete environments have them |
| `cmd/migrate`: "6 6" | the schema's number |
| `internal/publicsite/source_guard_test.go` | stricter: no public query may read `questions` or `answers`, only the view |

**More than the plan says**

- The way back (`0006_questions.down.sql`) refuses while rows stand in `public_voice_copies`: they are the only place that
  knows the addresses of recordings that everybody can open.
- `EMAIL_DAILY_LIMIT` refuses 1 to 20: 20 emails of a day are kept for codes, so an answer could never leave. 0 is "no limit".
- In development the two keys have values that are written in the code, and everywhere else exactly these are refused.
- `log_error_verbosity=terse` has its own test (`deploy/test/postgres-log_test.sh`, in the job Guards). It also starts
  PostgreSQL once without the setting and expects the row in the log then, so it would notice if it looked in the wrong place.

**What to look at**

- `internal/telegram`: `Unclear` is the answer for everything that is not known for certain. `Network` needs a proof, that no
  connection was opened; therefore every call opens its own.
- The texts in `aboutTheChat` are how Telegram says it today, and they are on none of its pages (O3 of analysis.md). An unknown
  one becomes `Refused` or `VoiceRefused`, never `ChatGone`.
- The Telegram in memory runs in every end-to-end run from now on, although no spec uses it yet.
