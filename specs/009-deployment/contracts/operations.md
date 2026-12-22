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
| `rollback` | `release.sh --rollback` |
| `status` | what runs, since when, database version, last backup, a stopped release |
| anything else, extra words, other characters | exit 2 |

Checks for `release`: `git fetch` of `main` works; the commit is an ancestor of `origin/main` or equal to it; its two images
exist in the registry. Images are pushed only after CI was green for that commit, also when `deploy.yml` was started by hand
(below), so the third check is the CI check.
The gate does not run anything from the commit before the first two checks pass.

## The lock

`state/release.lock`, taken with `flock` on descriptor 9 by `release.sh`, `backup.sh`, `restore.sh` and `restore-test.sh`. The
system frees it when the process ends, however it ends.

- **A script that `release.sh` starts** does not take the lock again: it inherits descriptor 9. Called with `--for-release`
  it checks three things: `state/release.json` names its own parent process, descriptor 9 points to `release.lock`, and
  `flock --nonblock 9` succeeds. The last is so for the same opened file, while every other process is refused (tried on
  2026-12-22). It is not enough alone, because it also succeeds for anyone when nobody holds the lock. Otherwise → 2.
- Programs that are started and outlive the script (`docker compose`) get the descriptor closed (`9>&-`).
- `state/release.json` says what is going on: commit, step, process number, start, and the name of the backup that this
  release made. It is deleted at a clean end. A file without a running process is what "a stopped release" means.
- **After a stopped release** the next one takes over the name of the backup from the file when the maintenance page is still
  on, and counts as if its own step 5 had run. Otherwise a second try after a stop behind the migration would have no way back.

## Checks while the maintenance page is on

Caddy shows the page as long as `state/maintenance` exists, except on a connection whose client certificate has the name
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
4. Compare database version and newest version of the image, and the images of `postgres` and `redis` with the running ones.
   - Database newer than the image, or another main version of PostgreSQL → 2: "needs the console".
   - Everything the same → step 6.
   - Image newer, or a new image of `postgres` or `redis` → step 5.
5. Maintenance on → stop `api` and `worker` → `backup.sh --for-release`, its name into `state/release.json` →
   `alshimy-migrate up` when the image is newer → step 6.
6. Copy the commit's Caddy files to the fixed folder that `caddy` reads, after `caddy validate`. Then `docker compose up -d
   --wait` for `postgres` and `redis`, `api`, `worker`, `web`, `caddy`, in this order. Compose makes a container new exactly
   when its image, its settings or a value in its env files changed, and leaves the others alone. `caddy` gets a `reload` when
   it was left alone.
7. Checks (table below), from the folder of the version that is being checked. All pass within 2 minutes → maintenance off
   → the request as a visitor → write `live`, keep a copy of the env files as `state/env-good/` → delete images and folders
   older than the last five → 0.
8. A check fails → stop `api`, `worker` and `web`; when step 5 ran, `restore.sh --for-release`; previous folder and images,
   steps 6 and 7 with them → write `returned` → 1. The previous version fails too → maintenance on, `failed` → 3.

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
| `/ask` | 404 (until 006) |
| `X-Robots-Tag` | as `SITE_LISTED` says |

`release.sh restart` is for a change of an env file: steps 1, 2, the `-check-config` of 3, 6 and 7 with the running commit. In
step 6 Compose makes the containers new whose values changed, `caddy` too, because it reads `SITE_LISTED` and `HSTS_MAX_AGE`
only when it starts. That is a short gap, measured in the rehearsal. A reload would keep the old values. When a check fails,
the files of `state/env-good/` come back, the edited ones stay beside them as `<name>.rejected`, and steps 6 and 7 run
again → 1.

`release.sh --install <commit>` is the first release on an empty server, from its console: steps 1 to 4, an empty database,
`alshimy-migrate up`, steps 6 and 7. There is no version to return to, so a failure stops with the maintenance page on (3).

## `release.sh --rollback`

Goes to `previous` of the newest `live` line.

- Its newest database version equals the database's → steps 6 to 8 → `rolled_back`.
- Otherwise → 2, and it prints: the backup made before the release, its time, and how many audit events, accounts, lessons
  and series are newer. On the server's console, `release.sh --rollback --restore-backup <name>` asks for the date to be
  typed, turns maintenance on, stops `api` and `worker`, makes one more backup of the present state (`--for-release`), writes
  the named one into `state/release.json` as the one to restore, calls `restore.sh --for-release`, and goes on with 6 to 8. When
  its checks fail, step 8 restores the backup of the present state, made a moment before.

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
| the same with a database that holds accounts | refuses, unless `--replace` and the date is typed; it makes a backup of the present state first |
| `restore.sh --for-release` | the way without a question, for `release.sh` only (below) |

`restore.sh --for-release` takes no name and asks nothing. It goes on only when all of these are true, else → 2:

- it runs inside a release ("The lock", above)
- the maintenance page is on, and `api` and `worker` are stopped
- `state/release.json` names the backup, which this release made or, in a rollback, for which Ahmed typed the date; its
  SHA-256 is right

After a failed release nobody could have written anything since that backup except the new version itself, during its two
minutes of checks. Two of its jobs reach outside: a file deleted for good is deleted again, and an email is sent again with the
same idempotency key (`alshimy/` and the number of the event, `internal/email/dispatcher.go`), so Resend does not send it twice.

On a new server: `server-setup.sh`, `make-secrets.sh`, the two files that Ahmed types, `backup.key` from the password
manager, `release.sh --install <commit>` (starts everything but opens nothing), `restore.sh --newest`, `release.sh restart`,
then the DNS address at Cloudflare.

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
| `email-failed`, `email-waiting`, `media-waiting`, `files-not-cleared` | the queries of [data-model.md](../data-model.md) |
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

`concurrency: production`, `cancel-in-progress: false`. Actions pinned by commit. The SSH host key comes from the secret,
never from asking the server. The last job writes the server's `status` into the run's summary.

**Before the server exists.** The jobs `production` and `rollback` run only when the repository variable `DEPLOY_READY` is
`yes`, which T070 sets last. GitHub creates an environment that a workflow names and that does not exist, without protection
rules or secrets. Its page does not say whether a skipped job does this too; T058 looks. Either way nothing can be released:
the job is skipped, no secret exists, and T070 sets the protection before it adds the first secret. It is a variable of the repository and not of the environment, because a job's `if` is read
before its environment is.

**How it is tried.** GitHub starts `workflow_run` and `workflow_dispatch` only from a file on the default branch. So:

1. On the build branch (T041) the file has one more trigger, `push` to that branch, and an input that ends the run before
   `production`. It builds, pushes under the name `trial-<commit>`, and rehearses. A guard fails while this trigger is in the
   file, so it cannot be merged with it; it is removed in the last commit.
2. After the merge and before any deploy secret exists (T058) the two real triggers are tried.
