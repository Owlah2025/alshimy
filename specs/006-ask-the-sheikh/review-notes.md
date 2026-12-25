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
  - Since 005 a cut film's original can be missing while its version is `READY`; nothing here reads originals of films.
- **T002, T003.** No `[DECIDED]` rule changed a word. `BR-Q4` says 20 instead of 5 (Q5), `BR-N7` and `BR-D1` have the sentences of
  Q9 and Q1. The contracts of 009 name the new header, the new log and the four new settings.
