# Review notes: 002 Content Admin

Builder notes for the reviewer. The builder does not approve this slice.

Commit range: `78c4989..002-content-admin` (`main` at `78c4989`, the 001 merge). The spec
documents were committed on this branch before the build (`43d1198`); the build starts after them.

## Baseline before any change (T001)

Taken on 2026-12-20 on `002-content-admin` at `43d1198` (spec documents only, no code changes since
`main`), with Go 1.27.5 (the module declares `go 1.26.5`) and Node 22.24.0, against local
PostgreSQL 16 and Redis 7.

| Check | Result |
|---|---|
| `cd backend && gofmt -l .` | pass (no files) |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `go vet -tags=integration ./...` | pass |
| `go test ./...` | pass (23 packages with tests, all `ok`) |
| `go test -tags=integration` (every package but `internal/storage`, as CI runs it) | pass (23 packages `ok`) |
| `cd frontend && npm ci` | pass |
| `npm run typecheck` | pass |
| `npm run lint` | pass, no warnings |
| `npm test` | pass (144 tests, 0 failures) |

`internal/storage` needs a real S3 server (MinIO). The sandbox cannot download MinIO, so those tests
run only in CI's Storage job, as in 001.

## Two builder sessions

The build started in one session (T001-T010) and continued in a second one from `3241fcd` (T011
onwards). The second sandbox has a Chromium, and MinIO and Mailpit built from their Go sources, so
from T011 on the real-S3 tests, the e2e suites and the pictures also run locally. There is still no
Docker daemon: the compose stack and the images run in CI only.

## Choices the reviewer should know about

1. **`golang.org/x/text` is now a direct module** (T011). It was already built in through pgx; the
   slug code uses its NFC composition. No module was added.
2. **Uploads always go in parts** (T012). The contract allowed "single or multipart". One way is
   simpler and safer: every upload can resume, and the existing multipart cleanup removes every
   abandoned one (FR-015); a separate single-PUT route would have needed its own cleanup. The kept
   single-PUT begin and completion routes are therefore not mounted; their service code stays for
   the thumbnails of spec 005.
3. **The admin boundary** (T012). Every new route under `/api/v1/admin/` is mounted through
   `adminBoundary` in `backend/internal/httpapi/admin_routes.go`: Origin and session CSRF for every
   request that is not a `GET`, then session, capability and admin role, and only then the body. The
   kept `POST /media/uploads` and its completion had no CSRF check before; they do now.
4. **`original_filename`** was added to `0002_content` (T012), because the editor shows the file's
   name (US1 scenario 4, AdminContent). The migration has not left this branch.
5. **Retry** of an upload also re-queues a verification that failed because storage was down, so a
   500 MB file is not sent twice. Bytes that were refused for what they hold cannot be retried.

6. **The whole content service came in one step** (T014, T016-T018 with the backend tasks of US2 and
   US4: T026, T028-T031, T039, T041, T042). Lessons and standalone items are one table with one
   editor, so building the service three times would only have rewritten it. The screens still come
   phase by phase.
7. **`published → draft` is not allowed**, as data-model.md lists the transitions: a published lesson
   is hidden first, and a hidden one can go back to draft. The lesson panel disables what is not
   allowed.
8. **Files of replaced or removed audio, covers and PDFs** are kept 30 days like deleted content,
   then deleted from both buckets by the daily purge. So is an upload that
   nobody saved, and one whose check failed.
9. **Restore**: an address name taken meanwhile gets the next free suffix; a lesson number taken
   meanwhile refuses the restore, because a number is the admin's choice (`BR-C9`).
10. **The purge is a worker loop, not a queue task** (T029 said "on the asynq queue").
    `scripts/expose-guard.sh` allows one producer of queue work, the outbox dispatcher. The guard
    stays as it is; the purge runs at worker start and hourly, like the other cleanup loops.

11. **Promotion lives in `internal/identity`** (T048 said "through an interface"). `settings` imports
    `identity`, so the promotion and the settings service share `SetRoleInTransaction`. No interface
    was needed.
12. **A pending admin is promoted in one place only: the end of a password reset** by the emailed
    link, after the address was listed. The sign-up code, a sign-in, and adding the email of a
    verified account promote nobody (Ahmed's rule of 2026-12-22, `BR-A6`; before the review all
    three did).
13. **A change of role ends the account's sessions.** An admin session has shorter limits than a
    student's, so neither carries over.
14. **A caller who left the admins list while their request waited is refused** inside the lock, so
    two admins cannot remove each other.
15. **The public pages keep the settings for 60 seconds**, and saving drops the kept copy, so a change
    shows on the next load. While the API does not answer, the 001 defaults stand in. Right after a
    deployment the first load of a page shows the defaults it was built with.
16. **The server names one refused field at a time**, so a form with two bad fields shows the second
    after the first is right.
17. **`cn()` knows the project's font sizes** (`frontend/src/lib/utils.ts`). Before, `text-small` was
    silently dropped when it stood beside a text colour. The sidebar and the desktop header were
    accepted in 001 without it, at 16px, so the class was removed there. Their artboards draw 14px.
18. **Resuming an upload after the tab was closed** means choosing the same file again: a browser does
    not keep a file for a page. Finished parts are not sent twice.
19. **Attachments need a saved lesson**, because each belongs to one.
20. **Purge counts**: a علم or type used only by a deleted record is still in use, since a restore
    would need it.

## Visual check (T057)

Taken by the CI Screenshots job on a production build, twice, and equal byte for byte. On the pull
request the job commits them under `screenshots/`, so the links open once its first run is done.

| Screen | Pictures | Compared with |
|---|---|---|
| The admin menu, open | [390 light](screenshots/admin-menu-390-light.png), [390 dark](screenshots/admin-menu-390-dark.png) | [Admin.png](../../design/screens/Admin.png) (the bar), [AdminSidebar.png](../../design/screens/AdminSidebar.png) (the list) |
| السلسلة, lesson 4 open | [1440 light](screenshots/admin-series-one-lesson-4-1440-light.png), [1440 dark](screenshots/admin-series-one-lesson-4-1440-dark.png), [390 light](screenshots/admin-series-one-lesson-4-390-light.png), [390 dark](screenshots/admin-series-one-lesson-4-390-dark.png) | [AdminContent.png](../../design/screens/AdminContent.png) |
| الإعدادات: المديرين | [1440 light](screenshots/admin-settings-tab-admins-1440-light.png), [1440 dark](screenshots/admin-settings-tab-admins-1440-dark.png), [390 light](screenshots/admin-settings-tab-admins-390-light.png), [390 dark](screenshots/admin-settings-tab-admins-390-dark.png) | [AdminSettings.png](../../design/screens/AdminSettings.png) |
| الإعدادات: عام | [1440 light](screenshots/admin-settings-1440-light.png), [1440 dark](screenshots/admin-settings-1440-dark.png), [390 light](screenshots/admin-settings-390-light.png), [390 dark](screenshots/admin-settings-390-dark.png) | [AdminSettings.png](../../design/screens/AdminSettings.png) and the prototype's عام tab |
| الإعدادات: القنوات | [1440 light](screenshots/admin-settings-tab-channels-1440-light.png), [1440 dark](screenshots/admin-settings-tab-channels-1440-dark.png), [390 light](screenshots/admin-settings-tab-channels-390-light.png), [390 dark](screenshots/admin-settings-tab-channels-390-dark.png) | [AdminSettings.png](../../design/screens/AdminSettings.png) and the prototype's القنوات tab |
| الإعدادات: الأسئلة | [1440 light](screenshots/admin-settings-tab-questions-1440-light.png), [1440 dark](screenshots/admin-settings-tab-questions-1440-dark.png), [390 light](screenshots/admin-settings-tab-questions-390-light.png), [390 dark](screenshots/admin-settings-tab-questions-390-dark.png) | coming-soon block of 001 |
| السلاسل | [1440 light](screenshots/admin-series-1440-light.png), [1440 dark](screenshots/admin-series-1440-dark.png), [390 light](screenshots/admin-series-390-light.png), [390 dark](screenshots/admin-series-390-dark.png) | [AdminImport.png](../../design/screens/AdminImport.png) (table pattern) |
| مواد مفردة | [1440 light](screenshots/admin-series-tab-items-1440-light.png), [1440 dark](screenshots/admin-series-tab-items-1440-dark.png), [390 light](screenshots/admin-series-tab-items-390-light.png), [390 dark](screenshots/admin-series-tab-items-390-dark.png) | [AdminImport.png](../../design/screens/AdminImport.png) (table pattern) |
| علوم | [1440 light](screenshots/admin-series-tab-taxonomy-1440-light.png), [1440 dark](screenshots/admin-series-tab-taxonomy-1440-dark.png), [390 light](screenshots/admin-series-tab-taxonomy-390-light.png), [390 dark](screenshots/admin-series-tab-taxonomy-390-dark.png) | [AdminSettings.png](../../design/screens/AdminSettings.png) (list pattern) |
| المحذوفات | [1440 light](screenshots/admin-series-tab-trash-1440-light.png), [1440 dark](screenshots/admin-series-tab-trash-1440-dark.png), [390 light](screenshots/admin-series-tab-trash-390-light.png), [390 dark](screenshots/admin-series-tab-trash-390-dark.png) | [AdminImport.png](../../design/screens/AdminImport.png) (table pattern) |
| سلسلة جديدة | [1440 light](screenshots/admin-series-new-1440-light.png), [1440 dark](screenshots/admin-series-new-1440-dark.png), [390 light](screenshots/admin-series-new-390-light.png), [390 dark](screenshots/admin-series-new-390-dark.png) | [AdminContent.png](../../design/screens/AdminContent.png) (panel fields) |
| رفع الصوت بالجملة | [1440 light](screenshots/admin-series-one-bulk-audio-1440-light.png), [1440 dark](screenshots/admin-series-one-bulk-audio-1440-dark.png), [390 light](screenshots/admin-series-one-bulk-audio-390-light.png), [390 dark](screenshots/admin-series-one-bulk-audio-390-dark.png) | [AdminImport.png](../../design/screens/AdminImport.png) (table pattern) |
| مادة مفردة | [1440 light](screenshots/admin-items-one-1440-light.png), [1440 dark](screenshots/admin-items-one-1440-dark.png), [390 light](screenshots/admin-items-one-390-light.png), [390 dark](screenshots/admin-items-one-390-dark.png) | [AdminContent.png](../../design/screens/AdminContent.png) (panel fields) |

Every difference found is in the list below. The styleguide's phone width, left over from 001, is fixed.

Lighthouse, mobile, CI on `3f7ad84`: `/` performance 90, accessibility 100; `/admin` 92 and 100.

## Quickstart results (T059, 2026-12-21)

| Step | How it was run | Result |
|---|---|---|
| 1. Series with audio lessons | `e2e/admin-series.spec.ts`: a real browser, API, worker, database and MinIO; real MP3 files | pass; publishing with nothing to play is refused |
| 2. Public only after publishing | The same suite opens the file's address: 200, `audio/mpeg`. `media/publish_integration_test.go` covers the state before | pass. No public route returns content yet: the only one added is `GET /site-settings`. Spec 003 must filter drafts |
| 3. Resume | `e2e/admin-upload-resume.spec.ts` with a 200 MB MP3: the connection cut and restored, then the page left and the same file chosen again | pass; each part reached storage once. CI runs it with 60 MB |
| 4. Bulk audio | The unit tests on the 40 file names, and `e2e/admin-bulk-audio.spec.ts` with five files dropped | pass; at least 38 of 40 need no correction |
| 5. Standalone items and taxonomy | `e2e/admin-items.spec.ts`; deleting a used علم is in `admin-series.spec.ts` | pass |
| 6. Settings and admins | `e2e/admin-settings.spec.ts`; removing yourself and the last admin in `settings/settings_integration_test.go` and `httpapi/settings_integration_test.go` | pass |
| 7. Permissions and audit | The two commands as written. The first named a test that does not exist, so its pattern was corrected | pass |
| 8. Full checks and pictures | `gofmt`, `go vet`, `go test -race`, lint, typecheck, `npm test` (164) locally; the pictures and Lighthouse in CI | pass |

The steps were run through the suites, not by hand. Nobody has tried the screens on a real phone, or
uploads on a real R2 bucket: the bucket needs the CORS rule of `ARCHITECTURE.md` §5.4 first.

## The 429 in the end-to-end run

`admin-settings.spec.ts:69` failed once in CI with a 429 from `GET /admin/ping`. **A real admin could
meet it too.** The session-resolution policy allows, in a minute, 30 requests per session, 60 per
network and 120 for the whole site, and two callers spent it for nothing:

- Every click on a section or a tab asked `/admin/ping`, although the admin API checks the session,
  the capability and the role again on the page's own read. These requests leave from the web server,
  so all admins counted as one network.
- Every page load by any visitor asked `GET /session`, although no public page uses the answer. Once
  the public site opens, its visitors would have used up the budget the admin area needs.

What changed (`frontend/src/lib/identity/`), with no change to a limit or to the failing test:

- A page's own read is its gate (`adminRead`): 401 goes to sign-in, 403 to not-allowed, anything else
  fails closed. `/admin/ping` still guards every full load of the admin area and the action that
  refreshes the settings.
- The session is asked for only on pages that act on it: `/admin`, `/me` and the password change.
- A 429 or a fault on `GET /session` no longer counts as "signed out", which sent an admin with a good
  session to the sign-in page.

| Action | Before | Now |
|---|---|---|
| Opening an admin page by its address | 2 | 2 |
| Clicking a section, a series or a tab | 1 | 0 |
| Saving the settings | 2 | 2 |
| A visitor opening a public page | 1 | 0 |

The password-change form also refused a quick visitor with "your session ended" when they sent it
before the session had arrived. It now reads the session first, as the admin forms do.

`admin-access.spec.ts` counts these in the API's own log.

No limit has to change for this feature. The limits stay shared, though: the admins still count as one
network, and the student account pages (`/me`) will ask for the session on every load. The spec that
opens those pages has to weigh the 120 a minute for the whole site with Ahmed.

## Design decisions (constitution II)

Differences from the artboards:

| Screen | Decision |
|---|---|
| All admin screens | Controls are 44px high where the artboards draw 34-42px (touch targets). Dark colours of the new tokens follow `DESIGN_SYSTEM.md`; the artboards are light only |
| Tables on a phone (undrawn) | A table keeps its columns and scrolls sideways inside its own box, so on 390px the last columns (publishing, files, dates) are reached by swiping. The page itself never scrolls sideways |
| All admin screens below 1024px | A navy bar like the header of `Admin.png`, with a menu button in place of its back arrow. It opens the sidebar's list from the start side. Asked for by Ahmed on 2026-12-21; before, the open list stood above every page. The question, ijazah and live tabs of `Admin.png` come with those features |
| AdminContent | «بيانات السلسلة» was added beside the drawn actions; it opens the series' own fields (title, علم, cover, matn, address, state, delete) in the side panel |
| AdminContent | «اختبار السلسلة» is disabled with «متاح مع الاختبارات» (spec 007); «رفع على R2» is shown disabled with a note (spec 005) |
| AdminContent | The lesson panel also has the description, attachments, hide reason and delete, which the spec asks for and the artboard leaves out |
| AdminContent | The date is the browser's own date field |
| AdminSettings | The tabs are links with their own address, so a tab can be reloaded and shared |
| AdminSettings, عام | The sheikh's full and short names were added (FR-017). «صورة الشيخ والشعار» is shown disabled: nothing stores them yet |
| AdminSettings, القنوات | Every set link says «رابط بس». «متوصلة · البث والدروس الجديدة بيتسحبوا لوحدهم» and the box about live streams would not be true before spec 004 |
| AdminSettings, المديرين | «حفظ التغييرات» is not shown, since adding and removing act at once. Removing asks first |

Screens the prototype does not draw, on the AdminImport table and AdminSettings tab patterns: the
series list, the new series page, standalone items (list and page), علوم and types, المحذوفات, and
bulk audio. In them:

- Renaming a series keeps its address; the address has its own field.
- Delete stays enabled for a used علم or type, and the refusal says how many records use it.
- Standalone items come 50 to a page.
- Bulk audio: two files for one lesson block the confirm button; files with no lesson are left out
  and counted.

## Tests changed on purpose

| Test | Change | Why |
|---|---|---|
| `httpapi/authorization_test.go` | The rows of the admin and media routes are gone from the matrix; every route under `/api/v1/admin/`, and every unclassified route, is swept automatically. New: the sweep covers every mounted admin route, and every admin mutation is refused without the right Origin and session CSRF token | T013, FR-020 |
| `httpapi/media_router_test.go` | New paths; the refused requests now carry a valid Origin and CSRF token, so the 403 can only be the capability, and its code is checked; the fake store counts every storage call, not only one | T012 |
| `cmd/api/main_test.go` | New paths; three more upload routes in the Origin/CSRF table | T012 |

| `frontend/e2e/admin-access.spec.ts` | `/admin/series` and `/admin/settings` are no longer expected to be coming-soon pages; who may open them is checked as before | T021, T051 |
| `frontend/e2e/a11y.spec.ts` | Fourteen admin pages instead of one; each is loaded once and checked at both widths, paced to stay inside the session limit; new: no page scrolls sideways, the styleguide included | T054, T055 |
| `frontend/e2e/a11y.spec.ts`, `admin-access.spec.ts` | At 390px the admin bar is expected in place of the sidebar, and the open menu is checked too. New: the phone menu, and two tests that count session questions | Ahmed's request and the 429 |
| `frontend/e2e/global-setup.ts` | The API and the worker run on real MinIO buckets. The `e2e-media-server.ts` HLS stand-in had no user left and was deleted | T015 |
| `frontend/e2e/lighthouse/lighthouse.spec.ts` | Fails below 85 performance or 95 accessibility; before, scores were only recorded | T053 |
| CI, Screenshots job | 72 pictures instead of 26 | T057 |

| `media/format_test.go` | Deleted: the six DOCX and archive tests. Word files are no longer accepted at all, and the PDF test now also refuses an archive. New: MP3 and image checks on real bytes | T006, T008 |
| `media/trusted_profile_test.go` | The rows of the deleted kinds (lesson resource, lab material, preview) are gone; Word and archive files are in the refused list | T006 |
| `media/trusted_upload_integration_test.go` | Deleted: the four tests of MP4 public previews, a kind that no longer exists. The resource tests became file tests: same size limits, then a publish step before a file is ready | T006, T009 |
| `media/media_integration_test.go`, `copy_integration_test.go`, `auto_recovery_integration_test.go` | New kind names; a checked file is scheduled for publishing where it used to become ready at once | T006, T009 |
| `media/multipart_initialization_integration_test.go` | **A rule was removed**: Gradex limited the total size of one lesson's files. No product document has that rule. The limit per file is tested in its place | T006 |
| `db/schema_test.go`, `db/migrate_integration_test.go`, `cmd/migrate/main_test.go`, `cmd/api/main_test.go` | Schema version 2 and its tables | T004 |
| `identity/admin_role_integration_test.go`, `settings/settings_integration_test.go`, `httpapi/settings_integration_test.go`, `e2e/admin-settings.spec.ts` | They expected the promotion at the code, at sign-in and at once for an existing student. They now expect a student in all three, and an admin only after the new password | Ahmed's rule of 2026-12-22 |
| `e2e/admin-lesson-details.spec.ts` | A lesson without video and audio is expected to say «مفيش لسه», in its own cell, where the row said «صوت فقط» | Review finding 6 |
| `identity/admin_role_integration_test.go` | `setPasswordFromTheLink` takes the address, so that it also serves the look-alike cases. What it checks is unchanged | T064 |
| `identity/bootstrap_integration_test.go`, `httpapi/session_routes_integration_test.go` | Added: the first admin is on the admins list. The router helper also returns its session foundation | T048 |

Reviewer: apart from the lesson total above, no authorization, session, rate-limit or upload check lost
an assertion on a file or a role that the product still has. Please confirm it.

## The accepted pictures (T060)

Ahmed accepted the desktop screens and then the phone screens, both on 2026-12-21. The CI pictures of
commit `2d8a230` became the baselines in `frontend/e2e/visual/baselines/`, in a commit of their own:

- **Replaced:** `/admin/settings` in all four cells (they showed the 001 coming-soon page), and `/admin`
  at 390px, light and dark (they showed the open list above the page).
- **Added:** the open admin menu at 390px, and the eleven other screens of this feature in all four cells.
- **Unchanged:** `/`, `/#menu`, `/series`, `/auth/login`, and `/admin` at 1440px.

The styleguide still has no baseline, as in 001, because it is a development page.

The first run on the pull request also failed on the header and sidebar of `/`, `/series` and `/admin`:
the font-size fix in `cn()` (choice 17) had made their text 14px. They are back to the accepted size.

## The review of 2026-12-22

A separate session reviewed `78c4989..f8c73d5` and asked for changes (PR comment of 2026-12-22).

**Blocking: a listed admin's account could be taken over.** Anyone could register a future admin's
address with a password of their own. The owner then proved the address, with a code they asked for or
through a link to the code screen that the other person sent them, and the account became an admin's
with the first person's password. Reproduced before the fix: sign-up, the code inside the resend
cooldown, an address listed later, and sign-in all gave `ADMIN`; adding a verified account did so by
design. Fixed by choice 12. The reset replaces the first password and ends every session made with it.

| Case | Test |
|---|---|
| Entering the emailed code | `TestSignUpWithAListedEmailBecomesAdminOnlyWithANewPassword`; the reviewer's own test, in three variants: `TestPreRegistrationCannotTakeOverAListedAdmin` |
| Signing in | `TestSignInWithAListedEmailStaysAStudent` |
| Adding a verified account | `settings` `TestAdminsList`; over HTTP in `TestRemovedAdminsExistingSessionIsRefusedAtOnce` |
| The whole journey in a browser, the other person's link included | `e2e/admin-settings.spec.ts` |

Feature 007 replaces the emailed link with a 6-digit code (`BR-A4`). The promotion must stay at the end
of that reset.

**Not fixed here, inherited:** an ordinary student whose address was registered first by somebody else
and who then proves it also gets an account that opens with the other person's password. No admin right
is involved. It belongs to the sign-up redesign in 007.

**The other findings:**

1. The local storage login (`alshimyminio`) is refused in production, like `changeme…`.
2. Uploads whose check failed are purged 30 days after they were made. One still being checked is left.
3. A storage error on one file no longer stops the purge of the others; every error is returned.
4. The one-year cache of public files is a decision before the first deployment (below).
5. The untrue comment on `FOR UPDATE` went away with the code it described.
6. A lesson with neither video nor audio says «مفيش لسه» in the video column. «صوت فقط» is left for
   lessons that have audio. The prototype has no lesson without both.

Two accepted screens changed: the explanation on المديرين, and lessons 4 and 5 in the lessons table.
Ahmed accepted the new pictures on 2026-12-22, and the CI pictures of `8d528a9` replaced their 8
baselines (T063). The other 60 did not change.

**The browser tests on `8d528a9`** failed in CI, twice on the first sign-in of the bootstrap admin and
once on the lesson files. Both were the timing of the tests; the same commit's product code passed in
the next run (`b3584ad`), and both were made to fail here on purpose before they were fixed:

- The development server compiles a page when it is first opened, and slower late in a full run. On a
  slowed machine `/auth/password-change` took longer than Playwright's 5 seconds. Against the development
  server an expectation now waits up to 15 seconds (`playwright.config.ts`); against a production build
  it stays at 5. No expectation changed.
- `admin-lesson-details.spec.ts` pressed «إضافة درس» while the series was still being saved, and the
  screen rightly asked about unsaved changes. The test now waits for «اتحفظت السلسلة.» first.

## The second review of 2026-12-22

The same reviewer looked at `f8c73d5..48d8b91` and at the whole range. The fixes above hold for
ordinary addresses, and one more way into the same place was found.

**Blocking: a look-alike spelling took a listed admin's account.** `İ` (U+0130) and the Kelvin sign
(U+212A) lowercase to `i` and `k`, so `admin@masjİd.example` had the key of `admin@masjid.example` while
its mail went to the address as typed. One sign-up with it locked the listed person out; the owner of
such a mailbox could become the admin. Both were reproduced on `48d8b91`.

Fixed as Ahmed decided (`BR-A7`): `NormalizeEmail` refuses any character outside ASCII before it
lowercases. Sign-up, sign-in, the verification code, the reset, adding and removing an admin, the first
admin and the rate limits all go through it.

| Case | Test (each fails on `48d8b91`) |
|---|---|
| The reviewer's lockout and takeover, with `İ` and the Kelvin sign, before and after the @ | `TestALookAlikeSignUpCannotLockOutAListedAdmin`, `TestALookAlikeMailboxNeverBecomesAdmin` |
| Sign-in, reset and verification code for a look-alike of a real account | `TestALookAlikeReachesNoAccount` |
| Sign-in and reset answer as for an unknown address | `TestSessionHiddenLoginStatesHaveEquivalentHTTPContract`, `TestPasswordResetRequestIsHTTPEquivalentAcrossAccountStates`, one more row each |
| Sign-up and the code: 422 on the email field, the same whether or not the account exists | `TestALookAlikeAddressIsRefusedWhetherOrNotAnAccountExists` |
| Adding an admin; the first admin | `settings` `TestAdminsList`; `TestBootstrapRejectsMalformedInput` |
| The two messages on the screens | `e2e/auth-password-and-recovery.spec.ts`, `e2e/admin-settings.spec.ts` |

- **The two email fields are no longer `type="email"`.** Chromium rewrites a typed domain such as
  `masjİd.example` to `xn--masjid-tyd.example` before the page sees it, so the person would never be
  told. They are text fields with the email keyboard. The other forms keep `type="email"`: there the
  server gets the rewritten ASCII address and answers it like any other.
- **Other places that lowercase or compare an address** were searched for. None decides who an account
  belongs to: `MaskEmail` only prints, after `NormalizeEmail` accepted the address; the rate limiter lowercases what
  `NormalizeEmail` returned; the sender's domain comes from the server's configuration; the database
  compares stored keys, and its `lower()` checks only guard them; `cmd/e2e-seed` is the browser tests'
  own tool. The frontend lowercases no address.
- Nothing is deployed, so no stored account has such an address.

**Left for 007, as Ahmed decided:** «نسيت كلمة المرور» sends nothing to an account that was never
verified, and no screen says that a verification code must be asked for first (`BR-A4`).

## After the merge: the third review's four notes

The third review approved `3adb1c2`, and Ahmed merged it on 2026-12-22 (`ad64471`). Its four
non-blocking notes are fixed in a separate pull request from `main`, as Ahmed decided (T065).

| Note | Change | Tests (the backend ones fail on `ad64471`) |
|---|---|---|
| 1. Addresses that can never receive mail were accepted: `<a@b.com>` took one of the four admin places, `name@@b.com` and a NUL byte answered 500 or 503 | `NormalizeEmail` asks the email sender's own check, `email.ValidBareMailbox`, so the two cannot drift apart (`BR-A7`). Sign-up and المديرين show a message for it | `TestNormalizeEmailRefusesWhatTheSenderWould`, `TestBootstrapRejectsMalformedInput`, `settings` `TestAdminsList`, `TestARefusedAddressIsAnsweredTheSameWhetherOrNotAnAccountExists` |
| 2. `/auth/verify-email/request` did not say why an address was refused | The two messages of the sign-up form, in the place where this page shows its errors. Its field is `type="text"` too, for the same reason | `e2e/auth-password-and-recovery.spec.ts` |
| 3. An address pasted with an invisible direction mark was refused | The marks (Unicode `Bidi_Control`) are dropped at both ends, on the server and in the forms' own checks, before the address is stored or compared. Inside the address they are still refused | `TestNormalizeEmailTrimsDirectionMarksAtTheEnds`, `TestSignUpDropsDirectionMarksAroundTheEmail`, `TestBootstrapDropsDirectionMarksAroundTheEmail`, `TestSignInIgnoresDirectionMarksAroundTheEmail`, `lib/identity/validation.test.ts` |
| 4. A refused email on المديرين was not read out by a screen reader | The error there is a `role="alert"`, as in the other admin lists. It is a choice of `Field` (`announceError`); no other form changes | `e2e/admin-settings.spec.ts` |

- **Note 3 was tried first.** An address copied from Arabic text with a mark at either end, and pasted in
  Chromium, keeps the mark in both `type="email"` and `type="text"`; `ad64471` refused it, and the person sees
  nothing wrong with it. Because sign-in and the reset would refuse it as well, the marks are dropped on
  the server and not only in the forms.
- **Sign-in and «نسيت كلمة المرور»** still tell nothing: the refused addresses are new rows in
  `TestSessionHiddenLoginStatesHaveEquivalentHTTPContract` and
  `TestPasswordResetRequestIsHTTPEquivalentAcrossAccountStates`. A NUL byte used to answer 503 and 500 there.
- **Tests changed:** `TestALookAlikeAddressIsRefusedWhetherOrNotAnAccountExists` is now
  `TestARefusedAddressIsAnsweredTheSameWhetherOrNotAnAccountExists`: the same checks on more addresses.
- No screen reader was run. The browser test checks that the error has the alert role.

**Left for 007:** the review of that pull request (#3, approved and merged on 2026-12-22) found that the
code screen shows broken characters when the address given on `/auth/verify-email/request` starts with a
direction mark (`BR-A7`). `MaskEmail` (`identity/email_otp.go`) still trims with `strings.TrimSpace` and
cuts the mark in half; reproduced here. The fix is `trimEmail` in its place, and a browser test that reads
the masked address: today's test for this page checks only the URL. Sign-up is not affected, since it masks
the trimmed address.

## Decided by Ahmed during the build

- 2026-12-21: uploaded MP3s are published exactly as uploaded; re-encoding files above 128 kbps is
  deferred (`ARCHITECTURE.md` §6, item 4).
- 2026-12-21: the desktop screens are accepted with the listed differences. On a phone the admin list
  goes behind a button; the phone screens and the baselines wait for a second look.
- 2026-12-21: the phone screens are accepted, with tables that scroll sideways inside their box.
- 2026-12-21: the builder goes on from phase to phase without waiting; ordinary questions take the
  simplest answer that agrees with the documents and are listed here. Merging, a change to a
  [DECIDED] rule, and accepting the screens (T060, accepted since) wait for Ahmed.

- 2026-12-22: a password chosen before the mailbox was proved never becomes an admin's password. A new
  admin sets a new password from the emailed link before the rights start (`BR-A6`).
- 2026-12-22: the new pictures of المديرين and the lessons table are accepted (T063).
- 2026-12-22: an email with any character outside ASCII is refused everywhere (`BR-A7`).
- 2026-12-22, after the merge: an address the email sender would refuse is refused as well, and direction
  marks around an address are dropped (`BR-A7`).

## Waiting for Ahmed

1. **The merge**, after a review in a separate session.
2. **Before the first deployment**, the public R2 bucket needs its public address
   (`PUBLIC_MEDIA_BASE_URL`), and the private bucket the CORS rule in `ARCHITECTURE.md` §5.4.
3. **Before the first deployment**, how long public files stay cached. They are stored with
   `max-age=31536000, immutable`, so the CDN and browsers may serve a hidden or deleted file for up to
   a year. The choices are purging its address on Cloudflare when it is hidden or deleted, or a shorter
   time (`ARCHITECTURE.md` §5.4).

No other question is open: the simplest answers taken are the choices and design decisions above.
