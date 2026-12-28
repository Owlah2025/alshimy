# Operations: commands and order

Every script starts with `set -euo pipefail`, passes `shellcheck`, prints one line for each step, never prints a value from
an env file, and can be started again after it was interrupted. Exit code 0 is done, 1 is failed and the site is as before,
2 is "refused, nothing was tried", 3 is "failed, and the site needs a person".

## The gate (`/usr/local/sbin/alshimy-gate`)

The only thing the deploy key can start.

**Who runs it.** The key belongs to the user `deploy`, who is in no other group: not `sudo`, not `docker`. Its line in
`authorized_keys` is `restrict,command="sudo /usr/local/sbin/alshimy-gate"`. One file in `/etc/sudoers.d/` lets `deploy` run
exactly this program as root, without arguments, and keeps the variable `SSH_ORIGINAL_COMMAND`. The gate, `/srv/alshimy` with
`repo/`, `releases/`, `state/` and `env/`, and everything in them belong to root; `deploy` can write none of it and cannot
read `env/`, `tls/` and `backup.key`. `server-setup.sh` makes this, and `gate_test.sh` tries each of these as `deploy`.

It reads `SSH_ORIGINAL_COMMAND`:

| Words | Does |
|---|---|
| `release <40 hex characters>` | checks, then `release.sh <commit>` |
| `rollback` | `release.sh --rollback`; after a stopped release it finishes that release's way back |
| `status` | what runs, since when, database version, last backup, a stopped release |
| anything else, extra words, other characters | exit 2 |

Checks for `release`: `git fetch` of `main` works; the commit is an ancestor of `origin/main` or equal to it; its two images
exist in the registry. Images are pushed only after CI was green for that commit, also when `deploy.yml` was started by hand
(below), so the third check is the CI check.
The gate does not run anything from the commit before the first two checks pass.

It starts `release.sh` in a session of its own, with the output in a log that the gate follows. So a cut SSH connection ends
the gate and not the release; `status` shows how it ended.

## The lock

`state/release.lock`, taken with `flock` on descriptor 9 by `release.sh`, `backup.sh`, `restore.sh` and `restore-test.sh`. The
system frees it when the process ends, however it ends.

- **A script that `release.sh` starts** does not take the lock again: it inherits descriptor 9. Called with `--for-release`
  it checks three things: `state/release.json` names its own parent process, descriptor 9 points to `release.lock`, and
  `flock --nonblock 9` succeeds. The last is so for the same opened file, while every other process is refused (tried on
  2026-12-22). It is not enough alone, because it also succeeds for anyone when nobody holds the lock. Otherwise → 2.
- Programs that are started and outlive the script (`docker compose`) get the descriptor closed (`9>&-`).
- `state/release.json` says what is going on ([data-model.md](../data-model.md)). Step 4 writes it, or takes
  over the one of a stopped release with its own process number. It is deleted at the end with 0 or 1, and stays after 3. A
  file without a running process means "a stopped release": step 4 and `--rollback` say what happens with it.
- While there is a stopped release, `release.sh restart` refuses (2), and the nightly `backup.sh` fails and reports it: a copy
  of a half-changed database must not become the newest one.

## Checks while the maintenance page is on

Caddy shows the page as long as `state/page/maintenance` exists, except on a connection whose client certificate has the name
`alshimy-release-check`. `make-secrets.sh` makes this certificate from our own authority, beside the one for Cloudflare
(contracts/edge.md); its key is readable by root only and never leaves the server.

- A visitor cannot have it: every visitor arrives through Cloudflare, which shows its own certificate. No header, address or
  cookie opens the page, and no second port exists.
- The scripts always use it: `curl --resolve alshimy.com:443:127.0.0.1 --cert … --key … --cacert …`. So the checks go through
  the same Caddy, the same rules and the same headers as a visitor.
- After the page is off, one more request with **Cloudflare's** certificate, as a visitor would arrive: `/` is 200 and has no
  text of the maintenance page.

## `release.sh <commit>`

1. Take the lock. Someone else has it → 2.
2. Free disk above 10 GB and the four env files present with every name of the examples → else 2.
3. Put the commit's `deploy/` folder in `releases/<commit>`, pull both images, start the new API image once with
   `alshimy-migrate max-version`, and check the settings by starting it with `-check-config` *(new flag of the API and the
   worker: load the configuration, print nothing but the names of what is wrong, exit)*.
4. First the stopped release, if there is one:
   - It had not opened the site and names a backup → **back to the start** (below). The database is as it was when that backup
     was made, clean, also when a migration had stopped half-way. The backup keeps its name and stays the one to return to.
   - The same, but the maintenance page is off → 2: "needs the console". Somebody removed the page by hand, so visitors may
     have written.
   - It had opened the site → visitors may have written since. Nothing is restored, and the new release forgets its backup.
   - It names no backup → it had not touched the database.

   Then compare the database's version with the newest version of the image, and the images of `postgres` and `redis` with the
   running ones.
   - Database newer than the image, another main version of PostgreSQL, or `alshimy-migrate version` ends with an error (a
     half-changed schema that no stopped release explains) → 2: "needs the console".
   - Everything the same → step 6.
   - Image newer, or a new image of `postgres` or `redis` → step 5.
5. Maintenance on → stop `api` and `worker` → `backup.sh --for-release` and its name into `state/release.json`, **unless step 4
   kept one** → `alshimy-migrate up` when the image is newer, also after a stopped release → step 6.
6. Copy the commit's Caddy files to the fixed folder that `caddy` reads, after `caddy validate`. Then `docker compose up -d
   --wait` for `postgres` and `redis`, `api`, `worker`, `web`, `caddy`, in this order. Compose makes a container new exactly
   when its image, its settings or a value in its env files changed, and leaves the others alone. `caddy` gets a `reload` when
   it was left alone.
7. Checks (table below), from the folder of the version that is being checked. All pass within 2 minutes → `opened` into
   `state/release.json` → maintenance off → the request as a visitor → write `live`, set `current`, keep a copy of the env
   files as `state/env-good/` → delete images and folders older than the last five → 0.

   The request as a visitor fails:
   - The page had not been on → step 8. It restores nothing, because no backup is named.
   - It had been on, also when a stopped release had left it on → maintenance on again, write `failed` → 3. **Nothing is
     restored**, because a visitor may have written in between. The other checks have passed, so the fault lies between
     Cloudflare and Caddy: repair it, then `release.sh` with the same commit.
8. The way back. **Every failure from the start of step 5 until `opened` is written leads here**: the backup, the migration,
   `caddy validate`, Compose, a check, or a signal that ends the script. After `opened` only the first line of the list in
   step 7 leads here. Back to the start, then steps 6 and 7 with the version in `current` → write
   `returned` → 1. Any failure on this way → maintenance on, `failed` → 3.

A failure in steps 1 to 3 and a refusal in step 4 → 2, and the site is as before. After a stopped release this means that the
maintenance page stays on and `state/release.json` stays. When going back to the start in step 4 fails → 3.

**Back to the start**: stop `api`, `worker` and `web`; start `postgres` and `redis` as the folder of `current` says; when
`state/release.json` names a backup, `restore.sh --for-release backup`. Before a backup is named nobody has changed the
database, so there is nothing to restore.

The list is a file of the commit, `deploy/checks.tsv`: address, status, text that must or must not be there. So a return or a
rollback to an older version is measured by what that version promised, and "`/ask` is 404" ends with the release that builds
`/ask`. Today:

| Check | Expected |
|---|---|
| `/api/health` | 200, every part "ok" |
| worker | healthy in Compose, its log says ready |
| `/` | 200, has the sheikh's name, has no text of the maintenance page |
| the first series and its first lesson from the site map; skipped when there is none | 200 |
| `/auth/login` | 200 |
| `/api/v1/session/bootstrap` | 200, has a site key |
| `/ask` | 200, has «اسأل الشيخ» (404 until 006) |
| `/no-such-page` | 404, which `/ask` stood for before |
| `X-Robots-Tag` | as `SITE_LISTED` says |

`release.sh restart` is for a change of an env file: steps 1, 2, the `-check-config` of 3, 6 and 7 with the running commit.
It never touches the database and writes no `state/release.json`. When the database has another version than the running
commit needs, which only an older copy brings about, it refuses (2) and names the command that helps: a release of that
commit. In step 6 Compose makes the containers new whose values changed, `caddy` too, because it reads `SITE_LISTED` and
`HSTS_MAX_AGE` only when it starts. That is a short gap, measured in the rehearsal. A reload would keep the old values. When
a check fails, the files of `state/env-good/` come back, the edited ones stay beside them as `<name>.rejected`, and steps 6
and 7 run again → 1.

`release.sh --install <commit>` is the first release on an empty server, from its console: steps 1 to 4, an empty database,
`alshimy-migrate up`, steps 6 and 7. There is no version to return to, so a failure stops with the maintenance page on (3).
While there is no `live` line and no account, it can be started again: it deletes the database that it made and begins anew.

## `release.sh --rollback`

After a stopped release that had not opened the site, it is step 8 of that release: the backup comes back without a question,
because no visitor could write, and the version in `current` answers again → `returned`, 0. This works from GitHub too. After
one that had opened the site it answers 2: "repair, then release the same commit again".

Otherwise it goes to `previous` of the newest `live` line.

- Its newest database version equals the database's → steps 6 to 8 → `rolled_back`.
- Otherwise → 2, and it prints: the backup made before the release, its time, and how many audit events, accounts, lessons
  and series are newer. On the server's console, `release.sh --rollback --restore-backup <name>` asks for the date to be
  typed, turns maintenance on, stops `api` and `worker`, makes one more backup of the present state (`--for-release`), and
  writes both names into `state/release.json`: the present state as `backup`, the one with the typed date as `chosen`. Then
  `restore.sh --for-release chosen`, and steps 6 to 8. When something fails, step 8 brings the present state back.

The gate never passes `--restore-backup` on.

## `backup.sh`

1. Take the lock, waiting up to 60 minutes for a release. With `--for-release`: use the inherited one ("The lock", above).
2. Count the rows, `pg_dump --format=custom` through Compose, count again.
3. `pg_restore --list` reads the file, and it is larger than half of the last one → else 1.
4. Encrypt dump and numbers with `age`.
5. Upload to `daily/`; on Sundays also to `weekly/`; `--for-release` to `releases/` instead.
6. Ask the storage for the size and compare. Write `last-backup.json`. Keep the encrypted file in `backups/`, delete the one
   before.
7. Sign of life. Any failure sends "failed" with the step's name.

## `restore.sh`

| Use | Does |
|---|---|
| `restore.sh --list` | names, times and sizes in the bucket |
| `restore.sh --newest` or `--name <n>` with an empty database | download, open, compare the SHA-256, restore, compare the row counts, `alshimy-migrate version` |
| the same with a database that does not say whether it holds accounts | refuses (2), also with `--replace`: what follows would replace it. The way out is below |
| the same with a database that holds accounts | refuses, unless `--replace` and the date is typed; it makes a backup of the present state first |
| `restore.sh --for-release backup` or `chosen` | the way without a question, for `release.sh` only (below) |

Every restore goes into a new empty database beside the present one; a leftover of an earlier try is deleted first. Only when
the row counts and the version are right do the two change names, in one transaction (tried on PostgreSQL 16 on 2026-12-22), and
then the old one is deleted. So a half-changed schema is left behind with the database that has it, and a restore that fails has
destroyed nothing.

A copy can be older than the version that runs. So a restore by hand ends with the command `release.sh <current commit>`,
which changes the database if it has to and opens the site. It can also be much smaller than what it replaces, so every restore
writes its size into `last-backup.json`: step 3 of the next backup compares with that. The rehearsal restores such a copy
(part `backup`).

**A damaged database.** When a page of `accounts` is broken, the question whether the database holds accounts fails each time,
and `restore.sh` goes on refusing. There is no option that skips the question. A person puts the database aside under the name
`alshimy_damaged` and makes an empty `alshimy`, both by hand, with the maintenance page on and `api` and `worker` stopped (a
database in use cannot be renamed). `restore.sh --newest` then sees no accounts, asks nothing, and makes no backup first, which
a damaged database would not give. Dropping the database without making an empty one does not work: the last step renames it
(both tried on PostgreSQL 16.14 with a page overwritten, 2026-12-23). The commands are in `deploy/RUNBOOK.md`, and the rehearsal
runs them (part `backup`). The damaged one is deleted by the builder, never by a script.

A restore by hand with `--replace` deletes `state/release.json`: the state it wanted to return to is gone, and a later release
must not bring it back.

`restore.sh --for-release` asks nothing and takes no name, only the word that says which of the two in `state/release.json` is
meant. It goes on only when all of these are true, else → 2:

- it runs inside a release ("The lock", above)
- the maintenance page is on, `api` and `worker` are stopped, and `state/release.json` does not say `opened`
- `state/release.json` has a name under that word, and the file's SHA-256 is right

After a failed release nobody could have written anything since that backup except the new version itself, while it was being
checked. Two of its jobs reach outside: a file deleted for good is deleted again, and an email is sent again with the same
idempotency key (`alshimy/` and the number of the event, `internal/email/dispatcher.go`). Resend honours the key for 24 hours,
so a stopped release that waits longer could send a waiting email twice; `release-stopped` reports it after 30 minutes.

On a new server: `server-setup.sh`, `make-secrets.sh`, the two files that Ahmed types, `backup.key` from the password
manager, `release.sh --install <commit>` (starts everything but opens nothing), `restore.sh --newest`,
`release.sh <commit>` once more, then the DNS address at Cloudflare.

## `first-admin.sh` and `email-check.sh`

For the two commands of the image that need a secret from a person. Both are started on the server's console.

`first-admin.sh` asks for email, name and password (twice, unseen), and runs:

```bash
read -rsp "Password: " BOOTSTRAP_ADMIN_PASSWORD; echo
export BOOTSTRAP_ADMIN_PASSWORD
docker compose run --rm --no-deps -e BOOTSTRAP_ADMIN_PASSWORD api alshimy-bootstrap-admin \
  -email "$email" -display-name "$name" -operation-id first-admin -principal server-console -confirm-production
unset BOOTSTRAP_ADMIN_PASSWORD
```

- `-e NAME` without a value takes it from the script's own surroundings: it is in no argument, no process list and no history.
  While the command runs, `docker inspect` could show it to root; the container is removed right after.
- `-confirm-production` is passed only when `APP_ENV` is `production`; the command refuses it elsewhere, so the rehearsal runs
  the same script.
- A second run answers "already completed" and changes nothing.

`email-check.sh` asks for the temporary full-access key in the same way and runs `alshimy-email-preflight` in the service
`worker`, whose key is replaced for this one run (`-e EMAIL_API_KEY`). It then says: delete that key at Resend now.

## `restore-test.sh`

Newest `daily/` copy → download → open → temporary PostgreSQL container of the same version, no network, data in memory or a
temporary folder → restore → each row count lies between "before" and "after" → schema version equal → the container and the
file are removed, also after a failure → sign of life.

## `host-check.sh`

Every 15 minutes. Sends "fine", or "failed" with one line for each problem:

| Name in the message | When |
|---|---|
| `disk` | more than 80% used, or less than 10 GB free |
| `service <name>` | not running, not healthy, or restarted more than 3 times in an hour |
| `backup` | the last finished one is older than 26 hours |
| `email-failed`, `email-waiting`, `media-waiting`, `files-not-cleared` | the queries of [data-model.md](../data-model.md); the last one also for a recorded answer that is public no more and still has its public copy after an hour (006) |
| `answers-failed` (006) | an answer whose last sending failed for good in the last hour |
| `answers-waiting` (006) | an answer that is more than 15 minutes over its time, or whose worker stopped in the middle of it. Not one that waits for the next day of the emails |
| `attempts-not-submitted` (007) | an attempt at an exam that still runs more than 2 minutes after its end |
| `results-waiting` (007) | a result for Telegram that is more than 15 minutes over its time, or whose worker stopped in the middle of it |
| `reset-codes-used-up` (007) | in the last hour somebody used up the tries of a code for the new password of an admin |
| `telegram-bot` (006) | the bot is silent for more than 15 minutes, or nobody looked after it for 2 hours; silent while `TELEGRAM_BOT_TOKEN` is empty |
| `youtube-live`, `youtube-sync` (004) | the queries of data-model.md; silent while `YOUTUBE_API_KEY` is empty |
| `clock` | more than 60 seconds from the `Date` of Cloudflare's answer |
| `release-stopped` | `state/release.json` without its process, or older than 30 minutes; or the maintenance page on for more than 30 minutes |
| `certificate <name>` | one of these ends in less than 60 days: the Origin certificate, the one Cloudflare shows us, the one of the release checks, the one of Redis, and the two authorities |

## Timers

| Timer | When (`Africa/Cairo`) | Missed while the server was off |
|---|---|---|
| `alshimy-backup` | every day 03:00 | runs after the start |
| `alshimy-restore-test` | Mondays 04:00 | runs after the start |
| `alshimy-host-check` | every 15 minutes | no |

The monitor for the backup expects a sign every 24 hours and waits 2 hours: a missing one is reported at 05:00.

## `deploy.yml`

| Job | Runs when | Permissions |
|---|---|---|
| `images` | CI finished with success for a push to `main` of this repository; or by hand with a commit, after the job itself asked GitHub and found a green run of `ci.yml` for a push of that commit to `main` | `contents: read`, `actions: read`, `packages: write` |
| `rehearsal` | after `images`: the first part of the rehearsal with the pushed images | `contents: read`, `packages: read` |
| `production` | after `rehearsal`, environment `production` with approval | `contents: read` |
| `rollback` | by hand only, environment `production` with approval | none |

`concurrency: production`, `cancel-in-progress: false`, for the runs that can release something: a green CI of a push to `main`,
and a start by hand from `main`. GitHub keeps one waiting run in a group and cancels the one that waited before it, so every other
run stays out of the group. Of two releases that wait, the newer one is left, and it holds the older one's changes. Three cases
are left to the person, and `deploy/RUNBOOK.md` names them:

- A rollback that waits can be pushed out by a newer run. GitHub shows it as cancelled, and it is started once more.
- A start by hand joins the group before its job `images` looks at the commit. So a start that is then refused (red CI, a typing
  mistake), or a rollback while `DEPLOY_READY` is not `yes`, can push a waiting release out and release nothing itself.
- A release that waits for the approval is a run that has not ended, so it holds the group, and a rollback waits behind it. The
  waiting release is rejected first; a rollback from the server's console does not wait. This is read from GitHub's description
  of groups and not tried: there is no environment before T070.

Actions pinned by commit. The SSH host key comes from the secret, never from asking the server. The last job writes the server's `status` into the run's summary.

**Before the server exists.** The jobs `production` and `rollback` run only when the repository variable `DEPLOY_READY` is
`yes`, which T070 sets last. GitHub creates an environment that a workflow names and that does not exist, without protection
rules or secrets. A skipped job makes none (T058, 2026-12-23). Nothing can be released before T070: the job is skipped, no secret
exists, and T070 sets the protection before it adds the first secret. It is a variable of the
repository and not of the environment, because a job's `if` is read before its environment is.

**How it is tried.** GitHub starts `workflow_run` and `workflow_dispatch` only from a file on the default branch. So:

1. On the build branch (T041) the file has one more trigger, `push` to that branch. Such a run is recognised by
   `github.event_name == 'push'`, because a `push` trigger has no inputs: it builds, pushes under the name `trial-<commit>` and
   rehearses, and `production` and `rollback` have the condition that the event is another one. A guard fails while this trigger
   is in the file, so it cannot be merged with it; it is removed in the last commit.
2. After the merge and before any deploy secret exists (T058) the two real triggers are tried.
