# Quickstart: how to see that 009 works

Part A runs on one machine with Docker. Part B runs on the real server and needs Ahmed. Results go into `review-notes.md`
(A) and `launch-record.md` (B).

## A. On a laptop, without any account

### A1. The human check

```bash
cd backend && go test ./internal/humancheck/... ./internal/httpapi/... ./internal/config/...
```

```bash
cd frontend && npm run test:e2e -- human-check
```

By hand: start the development stack, open `/auth/login`. No box shows. Sign in with a wrong password, then with the right
one, without reloading. In the browser's tools block `challenges.cloudflare.com`, reload, submit: the third message of D7.

### A2. Sections that are not built

```bash
cd frontend && npm run test && npm run test:e2e -- site-check layout
```

By hand at 390 px and 1440 px: the menus have no way to a section that is not built (since 006 that is none of «سؤال وجواب»,
«اسأل الشيخ» and الرئيسية of the panel), and its address says "not found" with the site's header.

### A3. Sessions

Sign in as the seeded admin in two browsers. Open الإعدادات ← المديرين in one: two rows. Choose «خروج من كل الأجهزة». Both
browsers are asked to sign in.

### A4. Cleared copies

```bash
cd backend && go test -tags=integration ./internal/edgecache/... ./internal/content/... ./internal/storage/... ./cmd/worker/...
```

### A5. The whole rehearsal

```bash
deploy/test/rehearsal.sh
```

It makes an "empty server" in one container, sets it up and prints a table with one line for each part. It leaves nothing
running. With `--keep` the server stays: `docker exec -it alshimy-rehearsal bash`, and a later run goes on with it;
`--part <name>` runs one part, and a server that was just made needs `install` first.

| Part | What must be seen |
|---|---|
| `install` | an empty machine folder to a running site; a second `make-secrets.sh` changes nothing |
| `admin` | through `first-admin.sh`: one admin; a second run changes nothing; no password in the process list, the list of containers, a log or the shell's history file |
| `first-students` (007) | the release that brings accounts and exams, over a database of version 6 with an account that never proved its address: a backup, that account is empty and its address nowhere, the admin is letter for letter as before |
| `sign-in` | in a browser, with Cloudflare's real check: the forced new password, and only the new one works then |
| `upload` | an MP3, a PDF and a cover through a browser; another origin is refused |
| `youtube` (004) | with a made-up YouTube: a playlist becomes a series through a browser, the channel is looked at, the frames of YouTube and Facebook may show; without a key the site stays as it is |
| `question` (006) | with a made-up Telegram and a made-up sender of emails: one person asks by each, an admin answers with a recording, changes, publishes, takes back and publishes again, all through a browser. Their address, name, chat and wording, and their private links, are looked for in every table, key, log, message, page and answer of the API: each may stand in the one place that the part names. Three answers are cut in the middle first, because Caddy writes a line about those. The same after 180 days, after an older copy of the database came back, and after both questions were deleted |
| `accounts` (007) | through a browser: a student makes an account, listens, connects Telegram, fails an exam and passes it; somebody else is an admin for a while. Their names, addresses, passwords and chat, the answer and the question of the exam are looked for in every table, key, log, message, page and answer of the API, as a visitor, another student, the student and an admin. The same after both deleted their accounts |
| `exam-day` (007) | 200 students in one exam, once behind one address and once each behind their own: nobody is refused, 95 of 100 answers are stored in under 300 ms, all are submitted within a minute after the end, while an admin opens ten pages and the public pages keep their 300 ms |
| `crawl` | 0 dead links, 0 placeholders |
| `edge` | without the client certificate no connection; a visitor who forges three headers cannot get another budget for searches; `www` redirects; the headers of `contracts/edge.md` |
| `release` | A, then B; no request fails for more than 5 seconds |
| `broken` | C, which never gets healthy: B answers again within 3 minutes, exit 1 |
| `rollback` | from B to A |
| `migrate` | a server without the two keys of 006: the release says so and changes nothing, and `make-secrets.sh` adds only them; then a release with a test migration: backup, maintenance page for a visitor while the checks get 200, live; then its undo asks for the date and restores. Somebody is in an exam that ends while the site is away: the worker hands it in, after the release and again after the undo; a sign-up that waits for its code is still there (007) |
| `migrate-broken` | the same with a version that never gets healthy after its migration: the backup is restored without a question, the old version answers, exit 1, the page is off |
| `migrate-fails` | a release whose migration fails half-way and leaves the schema dirty: the backup is restored without a question, `alshimy-migrate version` is clean at the old number, the old version answers, exit 1, the page is off |
| `stopped` | `release.sh` killed in three places: with a dirty schema, after a good migration, and just after `opened`. The first two, each once with the same good commit (restored first, no second backup, migrated, live) and once with `rollback` (old version, no question). The third: a row written after the stop is still there after the next release. With the page removed by hand: exit 2, nothing restored |
| `visitor` | the checks pass but the request with Cloudflare's certificate fails, after a migration: page on again, exit 3, nothing restored; repaired, the same commit goes live. Without a migration: the old version is back, exit 1 |
| `settings` | `SITE_LISTED` and `HSTS_MAX_AGE` changed, `release.sh restart`: both headers are new. A value the configuration refuses: exit 2, nothing changed. A wrong password in `DATABASE_URL`, which only the health check notices: the old file is back, the edited one beside it, exit 1 |
| `data-image` | another image of Redis in a release: its container is new, the queue is still there |
| `gate` | a commit outside `main`, extra words, a semicolon: exit 2, nothing changed |
| `backup` | backup, database deleted, restore, the site shows the same series; a stranger's copy of the file cannot be opened; a database without an answer is left alone; a copy from before a change of the database comes back under the version that runs |
| `restore-test` | passes; with one table emptied in the copy it fails |
| `faults` | each line of `host-check.sh` once, and only that one |
| `logs` | the logs of the whole run have no password, code, key or token of this run |

## B. On the real server, with Ahmed

In the order of `tasks.md`, part B. The checks that no rehearsal can do:

1. **From outside** (T079). From a phone on mobile data and from another computer:

   ```bash
   nmap -Pn -p- <server address>
   ```

   Only 22 and 443. Then `curl -k https://<server address>/` ends with a TLS error.

2. **Real uploads** (T075). A 60-minute MP3, a PDF, a cover. Switch the network off for a minute in the middle of the MP3. The
   lesson plays on a phone; «تنزيل الصوت» saves it with its name.

3. **Real email** (T076). Five codes, three to Gmail and two to Outlook. In Gmail, "Show original" says PASS for SPF, DKIM and
   DMARC.

4. **A cleared copy** (T074), before the site is opened and with a test file only. Publish a test lesson, open its MP3 address
   twice until `cf-cache-status` says `HIT`. Delete the lesson, then on the server:

   ```bash
   docker compose exec postgres psql -U alshimy -c "UPDATE items SET deleted_at = now() - interval '31 days' WHERE id = '<lesson id>' AND deleted_at IS NOT NULL"
   ```

   Restart the worker, which runs the hourly job when it starts. Within a minute the address answers 404, also with `-H 'Origin: https://alshimy.com'`.

5. **The locked backup** (T073). With the backup key try to delete yesterday's file: 409. Then the full restore on a second
   server that is rented for one hour, or on Ahmed's laptop, with the clock running.

6. **Real phones** (T077). One iPhone, one Android phone, on mobile data in Egypt:

   | Look at | Expected |
   |---|---|
   | first opening, stopwatch | main content in under 3 seconds |
   | a lesson | sound within 3 seconds, seeking, 15 seconds each way |
   | lock screen, a call, a headset, another app | the open phone tests of 003 (T084, T040) |
   | a YouTube video | plays inside the page |
   | the link in WhatsApp | picture, title and description |
   | dark mode, large text | nothing cut off |
   | sign-in | no box, or a box that can be used |
   | the admin panel | upload one MP3 from the phone |

7. **Real alerts** (T078). Stop the API for 11 minutes; skip one backup; fill the disk with one large file. Ahmed's phone shows
   each of them.
