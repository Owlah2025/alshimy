# Review notes: Deployment (009)

What a reviewer needs beside the plan: choices made while building, interface words, changed tests, checks. The plan was
approved on `81599a4`; the build starts on the branch of 003 with Ahmed's permission of 2026-12-22.

## Findings of the plan's review

Both were not blocking, and are built in:

1. `release.sh`, steps 7 and 8 of `contracts/operations.md`: every failure *until `opened` is written* leads to step 8, and a
   maintenance page that a stopped release left on counts as "it had been on".
2. The runbook (T057) says what to do after a release that ended with 3 behind `opened` and had migrated.

## Choices

Each is the simplest one that fits the documents. Ahmed can turn any of them round.

1. **T001.** 003 moved from `d7dc083` to `317eb14` in the page "not found" and in the answer for a lesson without sound. No
   assumption of the spec changed.
2. **T004.** The answers to Q2 (hide the links) and Q15 (006 builds the dashboard) are written into `PRD.md` as `[PROPOSAL]`,
   because Ahmed has not confirmed them. The order 003 → 009 → 004 is `[DECIDED]`: it is his.
3. **T006, T007.** Each program reads only its own new settings: the API the human check, the worker the clearing. So the worker
   does not refuse a missing human check, and neither can use the other's secret.
4. **T007, FR-022.** Errors of the configuration repeated the refused value ("got …"). A key typed into the wrong line of an env
   file would then stand in the output of `-check-config` and in a log. They name the setting and the allowed values now, and
   a test fills every setting with one word and looks for it in the errors. No rule changed.
5. **T007.** The three commands that load the API's configuration (`alshimy-migrate`, `alshimy-bootstrap-admin` and
   `enhancement-drain`) need the human check settings in production too. On the server they run in the API's container, which
   has them.
6. **T002.** The test folder "that has one of each" is made by `scripts/deploy-guard-test.sh` in a temporary place on every run.
   A made-up private key inside a public repository would set off every secret scanner, and the guard itself.
7. **T003.** The spike's file is the real `deploy/caddy/Caddyfile`, so what was proven is what is used. `SITE_LISTED` knows two
   words; Caddy does not start with a third, so a typing mistake cannot open the site to search engines or hide it unseen.
8. **T009.** The second try is made after every result that says nothing about the token: no answer, an answer that cannot be
   read, and Cloudflare's own `internal-error`, whose documented remedy is to repeat the request. The research names only the
   first. The key is the same both times, so a token is never spent twice.
9. **T009.** An answer that passes and names an error at the same time is treated as unreadable, not as a pass.
10. **T012.** The check is a required part of all three foundations of the router. An API without it does not start, and there
    is no switch to leave it out.
11. **T012.** The log's `admission_failure_stage` has one new word, `HUMAN_CHECK`, beside the field `human_check`.
12. **T010.** `ProductionAnonymousBootstrapPolicy` keeps 600 a minute for one address: every form asks for it, and it costs
    no password comparison. The research does not change it.
13. **T014.** Every check is a widget of its own, which is taken away once it has answered. A check is started when the form
    opens and again after a refusal, so the next try does not wait. A submit takes the check that is ready or running, and
    nothing else can use it afterwards.
14. **T014.** Cloudflare's error codes become D7's three messages like this: the site key is wrong or switched off, «خدمة التأكد
    مش شغالة»; its frame does not open, the browser is too old, or nothing happens for 30 seconds, «خطوة التأكد مافتحتش»;
    everything else, «مقدرناش نتأكد». While the visitor is being asked something there is no time limit of ours.
15. **T015.** When only the check failed, the password stays in its field. After a wrong password it is cleared, as before.
16. **T016.** An address is passed on only when it is made of the characters of an IP address, so neither a list nor a line
    break gets through.
17. **T017.** One fixture replaces `browser.newContext` for every suite, so a context that a spec opens by itself also gets the
    stand-in. `e2e/test.ts` is the only file that imports Playwright's own `test`.
18. **T019, T020.** The parts of the menu, the header and `/about` that wait for a feature stay in the code behind `opensIn`, so
    that opening a section is one line, as FR-009 asks. `/robots.txt` still names `/me`: nothing is there, and 007 needs it.
19. **T020.** `/admin` asks who the visitor is before it leads to السلاسل والدروس, so a signed-out visitor still carries `/admin`
    to the sign-in page.
20. **T022.** The site check does not ask other sites (YouTube, Facebook), which refuse such readers. A link of a filtered list
    that adds one more filter is not followed, else it would open every combination. The menu is drawn by a script, so its links
    are taken from `navigation.ts`. The address of the site is `ALSHIMY_E2E_EXTERNAL_ORIGIN`, which existed.
21. **T022.** Without an address, the site check is a test of the public suite. Its data holds two placeholders on purpose, and the
    check must find exactly those two. The base data has files that do not exist, so it is not crawled.
22. **T025.** The list promises the last use of a session, and nothing wrote it: `last_activity_at` moved only with
    `POST /session-renewals`, which no page calls. Now a session that is used notes the time, at most once a minute. No end time
    moves, so a session lives exactly as long as before. The new code is in `identity/own_sessions.go`, beside the 1,200 lines of
    `session_repository.go`.
23. **T025.** `ends_at` is the earlier of the two end times. The plan named the later one, at which the session has long ended.
    The card does not show it.
24. **T025.** When ending all sessions fails, the window says so and stays. The ordinary sign-out hides a failure; here the
    other devices would still be open.
25. **T025.** The pictures of المديرين keep two rows of the list with fixed times, because the real ones differ in every run.
26. **T027.** The test that a file is finished only after both steps is in `internal/content`, where the purge and its fixtures
    are; `internal/edgecache` holds the tests of the request, of each bad answer and of the order.
27. **T028.** An error of the client is one fixed sentence without Cloudflare's reason, because its answer is a stranger's text.
    The log then says that the purge failed; `host-check.sh` (T048) names a file that stays unfinished.
28. **T030.** The Images job names all programs of the image, not only the two that must be missing: a new one has
    to be put on that list on purpose.
29. **T031.** The four env files are `app`, `generated`, `providers` and `backup`, so there are four examples; the plan's tree
    shows three. `generated.env.example` holds names only, and `release.sh` compares the server's files with all four.
30. **T031.** `OUTBOX_PROTECTED_PAYLOAD_KEY` is used by the code as it stands and has to be exactly 32 characters long. So it is
    24 random bytes written in 32 characters (192 bits), and not 32 bytes like the other keys.
31. **T031.** `make-secrets.sh` also makes `env/backup.key` (research R10 makes it on the server, and T069 lets Ahmed copy it
    from there).
32. **T031.** `alshimy-migrate` and `alshimy-bootstrap-admin` cannot stop after reading their settings. The test starts the real
    programs without a network and demands that they get as far as looking for the database. That says more than the Go test
    of the contract, which would load the configuration without the program.
33. **T032.** Caddy and the API share both networks, so Caddy asks for `api-inside`, a name that only the inner network knows.
    With `api` Docker may choose the other network, and then Caddy would not come from the address in `TRUSTED_PROXIES`.
34. **T032.** The maintenance file is `state/page/maintenance` and not `state/maintenance`: Caddy gets this one folder and cannot
    see `state/env-good/`, which holds secrets.
35. **T032.** Every container has a read-only file system and no extra right, except: Caddy may open port 443, and the web app
    may write, because Next.js stores a page beside the others when it makes it again. Nothing runs as root but Caddy.
36. **T032.** Port 443 is published on IPv4 only. Docker replaces the caller's address on IPv6, and then Cloudflare's own
    addresses would not be recognised. Cloudflare is given the IPv4 address.

## Open question

**An admin is signed out 30 minutes after signing in, even in the middle of work.** `ADMIN_SESSION_IDLE_EXPIRY` is 30 minutes
"without use", but use never moves that end: only `POST /session-renewals` does, and no page has called it since 001. Found
while building T025 and not changed, because it makes sessions live longer. Recommendation: let use move the idle end, never
past the 12 hours of `ADMIN_SESSION_ABSOLUTE_EXPIRY`, in the same statement that now notes the use. Asked on PR 5.

## Changed tests of earlier features

| Test | Change | Why |
|---|---|---|
| `config_test.go`, `cmd/api/compromised_source_test.go`, `cmd/bootstrap-admin/main_test.go`, `queue/connection_test.go` | their production settings have a human check | without one the production API does not start (FR-016) |
| `ratelimit/limiter_test.go`: `TestProductionSessionPoliciesAdmitApprovedSameNATEnvelope`, `TestProductionLoginAdmissionAllowsFiveHundredDistinctBrowsersFromOneIPv4` | replaced by `…CountAddressesAndNotNetworks` and `TestProductionLoginBoundsOneAddress` | **stricter**: they demanded 500 sign-ins a minute from one address, for the campuses of Gradex. Q16 lowers it to 30 |
| `httpapi/*_test.go` | the foundations get a check that lets everybody through; three policies have their production names | the check is required now, and has its own tests in `human_check_test.go` |
| `auth-experience.test.ts`, `password-policy-and-recovery.test.ts` | the text they look for in the forms' source has the check around it | what they demand is unchanged: which fields sign-up sends, and that the server accepts before the screen does |
| `frontend/e2e/**/*.spec.ts` | they import `test` from `e2e/test.ts` | no suite may ask Cloudflare |
| `e2e/layout.spec.ts` | the four "coming soon" pages are 404 now and no page links to them; six links in the menu and five in the header; the header's underline is tried on `/about` instead of `/qa`; the tap beside the menu is tried at 600 px | FR-008, D1–D3. On a phone of 390 px the menu covers the screen: that tap had hit a link of the menu, which closed it too |
| `e2e/admin-access.spec.ts` | the seven unbuilt sections left the lists of sections; every page below the two that are left came in; new: an unbuilt address gives the same answer as an unknown one, signed out and as an admin | FR-008, FR-010. More addresses are tried than before for those that exist |
| `e2e/public/about.spec.ts` | the note about questions is not there, instead of leading to `/ask` | D4 |
| `e2e/public/{pages.ts,visibility.spec.ts}` | without the four deleted pages; `/me` is no exception any more to "a public page asks for no session" | FR-008 |
| `e2e/public/visibility.spec.ts` | the rows of a page's data are compared without their order and numbers | the same change is on 003, choice 61 there |
| `e2e/a11y.spec.ts` | without `/admin` and the tab الأسئلة | they are no pages any more |
| `httpapi/authorization_test.go` | `/sessions` is swept with the admin routes, so the expected number counts protected routes outside `/admin/` too | FR-039; nothing is swept less |
| `httpapi/human_check_test.go` | the two tables are compared with `POST` routes only, as the contract says | `DELETE /sessions` has the path of a checked `POST` and answers a visitor 401 |
| `httpapi/public_sweep_test.go` | `/sessions` is an exception of the public sweep | it is no public address; the permission sweeps refuse everybody but an admin |
| `return-to.test.ts` | a student lands on `/`, not on `/me` | FR-010 |
| `ci.yml`, "Refuse production down migrations" | the same three settings, with made-up values | the same |

## New interface words

Written by the plan (D7) and not yet seen by Ahmed on a screen.

| Where | Words |
|---|---|
| The four forms, when the check fails | «مقدرناش نتأكد إنك مش روبوت. جرّب تاني.» |
| The same, when it works for nobody | «خدمة التأكد مش شغالة دلوقتي. جرّب بعد شوية.» |
| The same, when the browser did not open it | «خطوة التأكد مافتحتش. اقفل مانع الإعلانات أو جرّب متصفح تاني.» |
| المديرين, the card (D9) | «الأجهزة المفتوح عليها حسابك»، «كل مرة دخلت فيها ولسه ماخرجتش. لو فيه مرة مش فاكرها، اخرج من كل الأجهزة وغيّر كلمة المرور.»، «الجهاز ده»، «دخلت …»، «آخر استخدام …»، «خروج من كل الأجهزة» |
| The maintenance page (D8) | «الشيخ أحمد بن علي الشيمي»، «الموقع في صيانة قصيرة وهيرجع بعد دقايق.»؛ its title «صيانة قصيرة · الشيخ أحمد بن علي الشيمي» |
| Its window | «تخرج من كل الأجهزة؟»، «حسابك هيتقفل على كل الأجهزة، والجهاز ده كمان، وهتسجل دخول من جديد.» |

## Checks

| Check | Result |
|---|---|
| `go vet ./...`, `gofmt`, `go test ./...` after T012 | pass |
| `internal/humancheck` with `-race`, three times | pass |
| `human_check_integration_test.go`: 400 forms without the check, on a real database | 0 passwords compared, 0 emails queued, one answer for a known and an unknown address |
| One of the four checks removed on purpose | the tests of the order and of the route tables fail |
| Frontend: `tsc`, `next lint`, unit tests | pass, 240 |
| `human-check.spec.ts` and `auth-password-and-recovery.spec.ts` on the production build | 21 passed |
| The same page once with Cloudflare's **real script** and its published test keys, by hand | passes unseen (box 0 px high) and signs in; asks in Arabic in a box of 65 px; fails with the first message |
| `layout`, `admin-access`, `site-check/crawl` on the production build | pass, 9, 21 and 2 |
| `public/about`, `public/pages`, `public/visibility` on the public data | pass |
| The site check on the public data | 246 addresses in 49 seconds: no dead link, and the two placeholders of the data |
| `internal/identity` and `internal/httpapi` with a real database, after T025 | pass |
| `sessions.spec.ts` with two browsers, `admin-settings.spec.ts` on the production build | pass, 1 and 3 |
| `internal/edgecache` with `-race`; the purge with a stand-in for Cloudflare on a real database; the header of a file in MinIO | pass |
