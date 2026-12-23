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
   because Ahmed had not confirmed them. The order 003 → 009 → 004 is `[DECIDED]`: it is his. On 2026-12-23 he accepted
   Q1–Q16, so these and the lines about Q1 and Q3 in `OPERATIONS_COSTS.md` and `ARCHITECTURE.md` are `[DECIDED]` now.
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
37. **T035.** The person that `server-setup.sh --admin` makes may use `sudo` without a password: he signs in with a key only, so
    he has no password to type. His key opens everything, as root's key did before.
38. **T035.** `authorized_keys` of `deploy` belongs to root, so the user behind the deploy key cannot give himself a second key or
    take the forced command away.
39. **T035, T040.** The gate is the file `deploy/scripts/gate.sh`, installed as `/usr/local/sbin/alshimy-gate`; with its ending the
    guard and `shellcheck` find it.
40. **T036.** The rehearsal does not run beside this machine's own services on other ports. The "server" is one container with
    Ubuntu 24.04, systemd, SSH, a firewall and a Docker of its own, so `server-setup.sh`, the gate, the timers and the paths are
    the real ones, and the site has its real name. The made-up outside world runs in the same container under the real names:
    Cloudflare in front of the site, R2, GitHub's registry, the purge address, the monitor and the list of leaked passwords. A
    file `compose.override.yaml` in `/srv/alshimy` gives the site a road to it; no server has that file.
41. **T036.** Cloudflare's Turnstile is the only real service of the rehearsal, with its published test keys, so `APP_ENV` is
    `staging`. The rules of `staging` for everything else are those of production.
42. **T036, found by the rehearsal.** Next.js sends `s-maxage=60, stale-while-revalidate=…` with pages that it made ahead, such as
    `/auth/login`. The contract says that no page is kept anywhere, so Caddy changes that value to `no-store`.
43. **T037.** The images that change the database are built from `deploy/test/next-schema.Dockerfile`, which raises the newest
    version in a copy, and the migrations are written by `rehearsal-server.sh`. "Killed" means every process of the release and its
    one-off containers at once, as when the power goes.
44. **T041.** The workflow signs in to the registry with `docker login` and needs no further action. A release by hand and a
    rollback start only from the workflow's file on `main`.
45. **T042.** The job Rehearsal always exists and ends at once when nothing of the server differs from `main`, so branch protection
    can ask for it.
46. **T046.** The restore test keeps its database on the disk and not in memory: the memory of this server belongs to the site.
    The container and its data are deleted at the end, also after a failure.
47. **T048.** A container that is still starting is no fault for its first five minutes, so a release at the wrong moment does not
    wake anybody. Without an answer of Cloudflare the clock is not judged.
48. **T050.** The runbook is in Egyptian Arabic like the owner's checklist, because Ahmed is its reader. `docs-guard.sh` knew only
    Latin letters in headings; it reads Arabic ones now, so the runbook's links are checked.

## Security pass (T052)

Read by hand over the difference to `003-public-site`, with the skill's list. This is the builder's own look and no approval.

| Who has it | Can | Cannot |
|---|---|---|
| A visitor who knows the server's address | nothing: port 443 ends the connection without Cloudflare's certificate, 22 takes keys only | reach the API, the web app, PostgreSQL or Redis; they have no port on the machine |
| A stolen **deploy key** | move the site between versions that were merged into `main` and have images, also to an old one with a known fault; read the status | run another program, open a tunnel, copy a file, read a secret, restore a backup (`gate_test.sh`) |
| Somebody who can merge into `main` | put any code on the server, after Ahmed approved the run | release without the approval, once T070 has set the protection |
| The **app's key** of R2 | read, replace and delete recordings and files in the two buckets of the site | touch the backups: another token, another bucket |
| The **backup's key** of R2 | read the names and the encrypted copies, add copies | open one: the private half is on the server and with Ahmed. Delete a copy of the last 14 days, once the locks are set (T073) |
| The private half of the **backup key** alone | nothing without a copy | |
| Root on the server | everything on it, and today's copies | delete locked copies in the bucket |
| A program that was taken over inside `api` or `web` | what that program can; `web` has no secret of the others | write its own files (`api`, `worker`), get more rights, or reach Docker |

- No key, address or password is in a file, a log, a picture or a workflow: `expose-guard`, `deploy-guard`, and the
  rehearsal's part `logs`, which looks for the values of that very run.
- Accepted: the person's key opens root without a further question (choice 37). It needs a passphrase of its own, which the
  owner's checklist asks for on the day of T064.
- Accepted: images that `main` built are trusted by their name, not by a signature. Whoever could replace one in the registry
  could also push to the repository.

## Answered by Ahmed on 2026-12-23

**An admin was signed out 30 minutes after signing in, even in the middle of work.** `ADMIN_SESSION_IDLE_EXPIRY` is 30 minutes
"without use", but use never moved that end. Ahmed said yes to the recommendation asked on PR 5: work moves it by 30 minutes,
never past the 12 hours of `ADMIN_SESSION_ABSOLUTE_EXPIRY`. Students have the same rule with their 7 and 30 days.

- What counts: a request behind the session, after the Origin and CSRF checks. What does not: `GET /session`, and
  `GET /admin/uploads/:id`, which a page asks every second while a file is prepared; an abandoned page must not stay signed in.
- Writing a long lesson sends nothing until it is saved. So the admin pages ask `/admin/ping` when a key or the mouse is
  pressed, at most once in five minutes, and never by themselves (`lib/identity/keep-signed-in.ts`).
- Sessions live longer than before for whoever works: that is the point, and it is what a reviewer should look at.

**The admin side column ended in the middle of a long page** on a wide screen. It is from 002, and Ahmed said yes to repairing
it here: the column is navy down to the end, and its list stays in view.

## The workflow of the releases on `main` (T058)

Tried on 2026-12-23, after pull request 5 was merged. No deploy secret existed, `DEPLOY_READY` was not set, and there was no
environment.

| Case | What happened |
|---|---|
| The CI of the merge (`27434b2`) ended green | `deploy.yml` started by itself 3 seconds later: images pushed, the rehearsal with these images passed, `production` and `rollback` skipped. 9 minutes |
| An environment `production` for the skipped job | GitHub made none. T070 makes it, with its protection, before the first secret |
| The CI of another branch ended red; the CI of pull request 7 ended green | nothing released: every job of the run was skipped. One of these runs never started: see below |
| By hand, a commit of a branch whose CI is green (`b69ea5b`) | refused in `images`: "CI is not green for a push of this commit to main" |
| By hand, a commit of `main` whose CI is red (`9c6c5ad`, of 2026-12-18) | refused with the same words |
| By hand, a commit of a branch whose CI is red (`169fdc7`) | refused with the same words |
| By hand, the commit of `main` (`27434b2`) | the same way as after the CI: images, a rehearsal that passed, `production` and `rollback` skipped |

**Found: a release that waits could be lost.** All runs were in one group, also those that release nothing, and GitHub keeps one
waiting run in a group and cancels the one before it. While the run of `main` was busy, the two runs after pull request 7's CI
came, and the second one cancelled the first, one second after it was made. Had the first been a release of `main`, nobody would
have been told that it was gone.
Now only runs that can release something are in the group; the others get a group of their own and end at once.

**The change on `main`** (2026-12-23, after pull request 8, `0823e9c`):

- GitHub reads the new file: the green CI of the merge started its run by itself, images and rehearsal passed, `production` was
  skipped. Again no environment was made.
- While a run of `main` was busy, the CI of pull request 6 and the one of its branch ended. Each started a run that skipped every
  job and was over in two seconds. Neither waited, and `main`'s run and its place were not touched. That run of `main` was started
  by hand; it is in the same group as one after a CI. The two CI runs had ended as cancelled, by a newer push; the group does not
  look at how the CI of a pull request ended.

## The reviewer's small notes on pull requests 7 and 8

Written down after both were merged, in the branch of 004:

- **A damaged database** (#7, note 1): `RUNBOOK.md` and `operations.md` have the way out. The check itself is not changed, and there
  is no option around it. The review proposed to drop the database; tried, that stops `restore.sh` at its last step, which renames
  `alshimy`. So the damaged one gets another name, nothing is deleted, and an empty one takes its place. The rehearsal runs these
  commands in the part `backup`.
- **Waiting releases** (#8, notes 1 and 2): `RUNBOOK.md` says to reject a waiting release before a rollback, and to look for a waiting
  one before any start by hand, because a refused start can push it out too.
- **Not done, for a later decision**: GitHub can keep more than one waiting run since May 2026 (`queue: max` in the group). With it no
  run would be pushed out, and old releases would then ask for approval one after the other. It is a change of `deploy.yml` that can
  only be tried on `main`.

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
| `e2e/lighthouse/lighthouse.spec.ts` | `/admin/series` is measured instead of `/admin`, and each measurement must end at the address it asked for | since `/admin` redirects, Chrome dropped the session's header on the way and the check scored **the sign-in page**, 84 to 86. 002's FR-024 names `/admin`; this is the page it leads to. The limits are unchanged, the page has 86 or 87. **Not counted any more:** the redirect itself, about 0.76 s on Lighthouse's slow phone |
| `e2e/s13-mandatory-password-change.spec.ts` | it waits for `/admin/series` and not for `/admin` | `/admin` is only a stop on the way, and the test passed when it happened to see it |
| `httpapi/authorization_test.go` | `/sessions` is swept with the admin routes, so the expected number counts protected routes outside `/admin/` too | FR-039; nothing is swept less |
| `httpapi/human_check_test.go` | the two tables are compared with `POST` routes only, as the contract says | `DELETE /sessions` has the path of a checked `POST` and answers a visitor 401 |
| `httpapi/public_sweep_test.go` | `/sessions` is an exception of the public sweep | it is no public address; the permission sweeps refuse everybody but an admin |
| `return-to.test.ts` | a student lands on `/`, not on `/me` | FR-010 |
| `ci.yml`, "Refuse production down migrations" | the same three settings, with made-up values | the same |

## The reviewer's notes on the build, changed after the merge

Both are in a pull request of their own, which has to be merged before the first real release.

| Note | Change |
|---|---|
| A restored copy that is older than the running version did not come back with `release.sh restart` | `restore.sh` now ends with the command that works, `release.sh <the current commit>`: it changes the database and opens the site. `restart` refuses (2) when the database has another version than the commit needs, before it stops anything, and names the same command. The runbook has it in «ترجع البيانات من نسخة» and in step 8 of a new server |
| `has_accounts` said "no accounts" when its query failed | It ends the script (2) and nothing is changed. "No" is only what PostgreSQL itself answers: no database of the site, no table of accounts, or no row in it. `release.sh --install` asks through the same function |

**Found beside them**: `backup.sh` refuses a copy of less than half the last one's size. After restoring an old, small copy that would
have stopped the next release and every nightly backup, so a restore now writes the size of its copy into `last-backup.json`.

The rehearsal's part `backup` does all of it: a database that takes no connections is left alone; under a version with one change
more, a much smaller copy from before that change is restored, `restart` refuses, the command that `restore.sh` printed is run as
printed, and the site shows the same series as before. Its numbers of the database's version are counted now and no longer written
as 3 and 4, so the next migration does not break it.

The third note, that nobody can sign out of one device only, was so before 009 and is not changed here.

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
| Services of the images with exactly what the server gives them (`services_test.sh`), `make-secrets_test.sh` | pass |
| The rehearsal's parts, on 2026-12-23 on this machine: `install`, `admin`, `sign-in`, `upload`, `crawl`, `edge`, `release`, `broken`, `rollback`, `gate`, `settings`, `data-image`, `migrate`, `migrate-broken`, `migrate-fails` | pass. From A to B in 41 s, and a visitor waited 2.9 s at most. After a broken version the old one answered again after 94 s |
| The prices of `owner-checklist.md` on 2026-12-23 | the same as the day before, except costgoat.com, which did not answer. Contabo's page also says that a monthly contract has a set-up fee and a longer one has none; the list says so now |
| The parts `stopped`, `visitor`, `backup`, `restore-test`, `gate` (24 refused requests), `faults` (23 looks), `logs` (22,458 lines) on 2026-12-23 | pass, the last four on a server that had already run the others. Found on the way: `deploy` was also in Ubuntu's group `users`; the setup now takes it out |
| The runbook's lines for new passwords of PostgreSQL and Redis and new certificates (`redis`, `redis-ca`, `release-check`, `edge-ca`) | tried on the rehearsal's server; the site answered after each |
| `a11y.spec.ts` and `human-check.spec.ts`, Chromium, production build | 49 passed |
| **The whole rehearsal, all 21 parts in one run from an empty server**, 2026-12-23, this machine | pass, 22 minutes. A to B in 23 s, a visitor waited 2.7 s at most; the version before a broken one was back after 94 s; 26 s of maintenance page for a change of the database; 33,206 lines of logs without a secret |
| The trial of `deploy.yml` with a temporary `push` trigger, on `6159294` | pass: both images pushed as `trial-6159294…`, the rehearsal with these images in 6 minutes, `production` and `rollback` skipped. The registry refused the very first push with "denied" and took the next one unchanged; the cause is not known. The two `trial-…` images may be deleted |
| The job Rehearsal of `ci.yml`, all 21 parts, on GitHub's machine | pass, 26 minutes |
| Lighthouse through Caddy on the rehearsal's server, mobile, performance / accessibility | `/` 94 / 100, `/series` 94 / 100, `/auth/login` 92 / 100. This site has almost no content, so only the servers in front are compared: CI has 90 for `/` |
| T026, the accepted screens | Ahmed saw seven sheets (the check's box, the maintenance page, home, menu, `/about`, the sessions, the lessons list) and accepted them on 2026-12-23. The menus are on almost every page, so 134 baselines changed. Each was compared with the one before: only the header, the footer, the bottom bar, the menu, the side column, the tabs of the settings, the box that left `/about` (D4) and the sessions card (D9) differ. After his look the side column was repaired; on three pages the edges of some letters are smoothed differently since then, and nothing moved |
| T054, quickstart A1 to A4 on the new code | pass: all Go unit tests; integration tests of `identity`, `httpapi`, `auth`, `edgecache`, `content`, `storage`, `cmd/worker`; 242 frontend tests; the browser suites `human-check`, `layout`, `sessions`, `admin-access`, `a11y` |
| T054, quickstart A5 on the new code, from an empty server | on GitHub's machine all 21 parts pass on `a068f3f`, in both runs. On this machine 19 passed, and `sign-in` and `upload` did not: the browser stayed on the sign-in page for 40 s. Both passed on the same code in the next run on a new server. The likely cause is that Cloudflare's real script did not answer this machine, whose connection drops often; the pictures of the failed run were not kept, so this is not proven |
| The pictures of the check's box, taken twice | on `921e60c` one of the two Screenshots runs found two pictures of `human-check-box` that were not the same: the shade of a letter's edge, no eye sees it. Tried here: 8 of 60 were different. The page is now painted only when the box is there (`open-page.ts`), and 200 of 200 are the same. The four baselines of this page changed by those shades only |
