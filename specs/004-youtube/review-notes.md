# Review notes: 004 YouTube

Builder notes for the reviewer. The builder does not approve this slice.

Commit range: `6ce6613..004-youtube`. The branch stands on `003-public-site` at `65d07cf`, approved but not merged.

## Before any code (T001)

Compared on 2026-12-23 with `d7dc083`, the commit the plan was written against.

- 003 changed eight small code files since then: tests, a label, a border. A1–A16 of the spec hold, and no document of this
  feature had to change because of them.
- **A15 does not hold yet**: 009 is built on a branch of its own (PR 5) and not merged. The work starts anyway, as Ahmed's
  brief for this feature asks: 009 first, then 004, without waiting for a merge. T050 and T051 change files of 009 and stay
  open until 009 is under this branch.
- The next migration number is `0004`. 009 has no migration.
- The accepted pictures are those of 003. The pictures of 009 come with its rebase.

## Choices made while building

Each took the simplest way that fits the documents. None changes a `[DECIDED]` rule.

1. **The fake has five commands more** than the plan listed: `clear`, `create_playlist`, `set_playlist`, `delete_playlist` and
   `work`. The tests of the sync need them. They are in [contracts/youtube.md](contracts/youtube.md).
2. **`YOUTUBE_API_BASE_URL` is refused outside development** unless it is Google's own address, in staging as well as in
   production. Shorter intervals than the documented ones are for development only.
3. **The client hides its key from `fmt`.** `%+v` of a struct prints the fields of an unexported secret without asking its
   redaction. A test found it; `Client` has its own `String` and `GoString`.
4. **When YouTube says that the day is used up**, the counter of that day is raised to 10,000. That one number stops the syncs
   and the admins' questions, and a new day starts from 0 without a second switch.
5. **A lesson that an admin makes has `locally_edited = true` from the start.** The daily check then never replaces its title,
   as `data-model.md` says for the lessons that exist.

## Product documents (T004, T005)

`BR-Y3`, `BR-Y4` and `BR-L7` stay `[PROPOSAL]`. `BR-Y4` now says what Q1 proposes, with the reason. Ahmed has not answered Q1–Q14
yet (T062).

## Interface words

None yet.
