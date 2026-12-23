# Review notes: 004 YouTube

Builder notes for the reviewer. The builder does not approve this slice.

Commit range: `6ce6613..004-youtube`. The branch stands on `65d07cf`, the head of 003,
which is in `main` since `c9813ed` (2026-12-23, the same files).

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

6. **A stream is "live" before it is "processing"** in the reasons of FR-003. YouTube has not processed a running stream either,
   so the other order would tell the admin the wrong reason.
7. **An import never fails because of its address name.** Two imports with one title at the same moment take two names. The form
   has no field for the name, so an error about it could not be corrected.
8. **`YOUTUBE_LIMIT_REACHED` says in `Retry-After` when the next day of YouTube begins.** `PLAYLIST_TOO_LONG` carries `count`,
   `PLAYLIST_ALREADY_IMPORTED` carries `series_id`.
9. **Search and the YouTube routes share one limiter** (one Redis connection), with policies of their own.
10. **After an import the list and the settings go away**, and the field is empty. The artboard draws the banner over the old
    list, but its button would offer the same import again.
11. **A length of an hour or more is «1:12 س»**, a shorter one «47 د». The artboard writes «61 د».
12. **A playlist that is a series already** shows its list and the link «افتح السلسلة», and no settings (contracts/ui-routes.md).
13. **The end-to-end tests ask the fake** (`cmd/youtube-fixture`), which the global setup builds and starts on a free port of the
    run. CI needs no new step for it.
14. **«زامن دلوقتي» needs the sync to be on.** For a series with the sync off, or without a playlist, the route answers 422 on
    `sync_enabled`. Turning it on makes the series due at once.
15. **An empty playlist that had lessons** is the problem `unavailable`, not `playlist_gone`: the playlist is there, and the
    reading is not believed.
16. **A sync that was stopped** (the worker shuts down, the admin leaves the page) writes no problem. Its claim ends after two
    minutes, and until then «زامن دلوقتي» answers `SYNC_RUNNING`.
17. **A failure of YouTube is one log line** `youtube_failure`: a warning when a later try can repair it, an error when somebody
    has to act. A refused key, and a day without units left, are written once an hour for all loops together.
18. **Without a key a due series gets the problem `key_refused`**, so its editor says why nothing arrives. No call is made. The
    daily check rests without a key, and deletes what has become older than 30 days (FR-036).
19. **The block «يوتيوب» stands above the form of the series**, not under it, where it would be a page further down. It has its
    own requests, so turning the sync does not save the form, and keeps what was typed there.
20. **After «زامن دلوقتي» the page takes the lessons and the block from the server, and keeps the version it had read.** If
    another admin changed the series in the meantime, saving the form is still an `EDIT_CONFLICT`.
21. **A third data set for the pictures**, `ALSHIMY_E2E_SEED=youtube`: the base data and an imported series with fixed times.
    An imported series in the base data would have changed pictures that Ahmed has accepted.
22. **The daily check marks a video as gone in its own table now**; hiding its lessons comes with T040.

## The two open notes of 003's last review

Both are in a commit of their own.

- The comparison of the signed-in with the signed-out page split the page's data on new lines. Next.js writes a text of 1,024
  characters or more by its length, with no new line after it, so the row behind it kept its number. `frontend/src/lib/api/e2e-page-data.ts`
  reads the rows by their format. It also puts together an Arabic letter that Next.js cuts between two scripts, and refuses data
  that it does not understand, so such a page fails the test. Nothing is compared less strictly than before.
- 003's `review-notes.md` had two choices numbered 61; the second is 62.

## Product documents (T004, T005)

`BR-Y3`, `BR-Y4` and `BR-L7` stay `[PROPOSAL]`. `BR-Y4` now says what Q1 proposes, with the reason. Ahmed has not answered Q1–Q14
yet (T062).

## Interface words

For Ahmed to read. Words of the artboards and of `contracts/ui-routes.md` are not repeated.

**`/admin/import`** (T018), all in `lib/strings.ts`, section `playlist`, and `content.errors`:

| Where | Words |
|---|---|
| under the numbers' switch | «آخر فيديو في القائمة يبقى الدرس الأول» |
| nothing in the list can be imported | «مفيش فيديو ينفع يتستورد من القائمة دي.» beside it, «القائمة دي مفيهاش ولا فيديو ينفع يتستورد.» as the answer |
| in the list | «من غير عنوان», «قناة تانية», «موجود كمان في «{name}»» |
| while it imports | «بيتستورد…» |
| more than 20 questions in a minute | «طلبات كتير ورا بعض. استنى دقيقة وجرّب تاني.» |

**The block «يوتيوب» in the series editor** (T024), section `seriesYouTube`:

| Where | Words |
|---|---|
| link | «افتح القائمة على يوتيوب» |
| under the switch, for a completed series | «كل 6 ساعات عشان السلسلة مكتملة: أي فيديو جديد في الـplaylist ينزل درس جديد» |
| before the first sync | «لسه متزامنتش من ساعة الاستيراد.» |
| while it runs | «بيتزامن…» |
| someone else is at it | «السلسلة بتتزامن دلوقتي. استنى دقيقة وجرّب تاني.» |
| the playlist is gone | «القائمة بقت خاصة أو اتمسحت من يوتيوب. الدروس زي ما هي، ومفيش جديد هينزل.» |
| the day's limit | «وصلنا للحد اليومي ليوتيوب. المزامنة هتكمل لوحدها بكرة.» |
| no answer | «يوتيوب مردش آخر مرة. هنجرّب تاني لوحدنا.» |
| no working key | «يوتيوب مش متوصل بالموقع، فالمزامنة واقفة.» |
| more than 1,000 | «القائمة عدّت 1000 فيديو، فالمزامنة واقفة.» |
| badge, imported and not synced | «من يوتيوب · المزامنة مقفولة» |

## Seen on the way, not changed here

- `frontend/e2e/layout.spec.ts:47` (001) taps "outside" the open menu at 390 px, where the menu is as wide as the screen. It
  passes on the development server because the tap comes while the menu is still sliding in, and fails on a production build.
  CI runs it on the development server. The test needs a wider phone for that step; it is not part of 004.
- The reviewer's two notes on 009 about restoring an older copy and about `has_accounts` (PR 5, 2026-12-23) have to be closed
  before the release that carries migration `0004`. They belong to T050 and T051, which wait for 009 under this branch.
