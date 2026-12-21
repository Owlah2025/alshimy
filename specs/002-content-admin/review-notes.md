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
   then deleted from both buckets by the daily purge. So is a finished upload that nobody saved.
9. **Restore**: an address name taken meanwhile gets the next free suffix; a lesson number taken
   meanwhile refuses the restore, because a number is the admin's choice (`BR-C9`).
10. **The purge is a worker loop, not a queue task** (T029 said "on the asynq queue").
    `scripts/expose-guard.sh` allows one producer of queue work, the outbox dispatcher. The guard
    stays as it is; the purge runs at worker start and hourly, like the other cleanup loops.

11. **Promotion lives in `internal/identity`** (T048 said "through an interface"). `settings` imports
    `identity`, so the two promotion hooks and the settings service share `SetRoleInTransaction` and
    one update there. No interface was needed.
12. **A pending admin is promoted only by a proven address**: after the emailed code is accepted, or
    at sign-in to a verified, active account once the password is right. Registering alone, or adding
    the email of an unverified account, promotes nobody.
13. **A change of role ends the account's sessions.** An admin session has shorter limits than a
    student's, so neither carries over. A student who is added signs in once more; the message says so.
14. **A caller who left the admins list while their request waited is refused** inside the lock, so
    two admins cannot remove each other.
15. **The public pages keep the settings for 60 seconds**, and saving drops the kept copy, so a change
    shows on the next load. While the API does not answer, the 001 defaults stand in. Right after a
    deployment the first load of a page shows the defaults it was built with.
16. **The server names one refused field at a time**, so a form with two bad fields shows the second
    after the first is right.
17. **`cn()` knows the project's font sizes** (`frontend/src/lib/utils.ts`). Before, `text-small` was
    silently dropped when it stood beside a text colour.
18. **Resuming an upload after the tab was closed** means choosing the same file again: a browser does
    not keep a file for a page. Finished parts are not sent twice.
19. **Attachments need a saved lesson**, because each belongs to one.
20. **Purge counts**: a علم or type used only by a deleted record is still in use, since a restore
    would need it.

## Design decisions (constitution II)

Differences from the artboards:

| Screen | Decision |
|---|---|
| All admin screens | Controls are 44px high where the artboards draw 34-42px (touch targets). Dark colours of the new tokens follow `DESIGN_SYSTEM.md`; the artboards are light only |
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
| `frontend/e2e/global-setup.ts` | The API and the worker run on real MinIO buckets. The `e2e-media-server.ts` HLS stand-in had no user left and was deleted | T015 |
| `frontend/e2e/lighthouse/lighthouse.spec.ts` | Fails below 85 performance or 95 accessibility; before, scores were only recorded | T053 |
| CI, Screenshots job | 70 pictures instead of 26 | T057 |

| `media/format_test.go` | Deleted: the six DOCX and archive tests. Word files are no longer accepted at all, and the PDF test now also refuses an archive. New: MP3 and image checks on real bytes | T006, T008 |
| `media/trusted_profile_test.go` | The rows of the deleted kinds (lesson resource, lab material, preview) are gone; Word and archive files are in the refused list | T006 |
| `media/trusted_upload_integration_test.go` | Deleted: the four tests of MP4 public previews, a kind that no longer exists. The resource tests became file tests: same size limits, then a publish step before a file is ready | T006, T009 |
| `media/media_integration_test.go`, `copy_integration_test.go`, `auto_recovery_integration_test.go` | New kind names; a checked file is scheduled for publishing where it used to become ready at once | T006, T009 |
| `media/multipart_initialization_integration_test.go` | **A rule was removed**: Gradex limited the total size of one lesson's files. No product document has that rule. The limit per file is tested in its place | T006 |
| `db/schema_test.go`, `db/migrate_integration_test.go`, `cmd/migrate/main_test.go`, `cmd/api/main_test.go` | Schema version 2 and its tables | T004 |
| `identity/bootstrap_integration_test.go`, `httpapi/session_routes_integration_test.go` | Added: the first admin is on the admins list. The router helper also returns its session foundation | T048 |

Reviewer: apart from the lesson total above, no authorization, session, rate-limit or upload check lost
an assertion on a file or a role that the product still has. Please confirm it.

## Red until Ahmed accepts the screens

The Screenshots job compares `/admin/settings` with the accepted picture of its 001 coming-soon page.
That page is now the settings screen, so its four comparisons fail. The check stays on and the
pictures stay as they are: the new ones are committed with T060, after Ahmed accepts them.

## Decided by Ahmed during the build

- 2026-12-21: uploaded MP3s are published exactly as uploaded; re-encoding files above 128 kbps is
  deferred (`ARCHITECTURE.md` §6, item 4).
- 2026-12-21: the builder goes on from phase to phase without waiting; ordinary questions take the
  simplest answer that agrees with the documents and are listed here. Merging, a change to a
  [DECIDED] rule, and accepting the screens (T060) wait for Ahmed.

## Questions for Ahmed

None yet.
