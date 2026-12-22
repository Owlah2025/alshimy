# Operations: commands and order

Every script starts with `set -euo pipefail`, passes `shellcheck`, prints one line for each step, never prints a value from
an env file, and can be started again after it was interrupted. Exit code 0 is done, 1 is failed and the site is as before,
2 is "refused, nothing was tried", 3 is "failed, and the site needs a person".

## The gate (`/usr/local/sbin/alshimy-gate`)

The only thing the deploy key can start. It reads `SSH_ORIGINAL_COMMAND`:

| Words | Does |
|---|---|
| `release <40 hex characters>` | checks, then `release.sh <commit>` |
| `rollback` | `release.sh --rollback` |
| `status` | what runs, since when, database version, last backup, a stopped release |
| anything else, extra words, other characters | exit 2 |

Checks for `release`: `git fetch` of `main` works; the commit is an ancestor of `origin/main` or equal to it; its two images
exist in the registry. Images are pushed only after CI was green for that commit, so the third check is the CI check.
The gate does not run anything from the commit before the first two checks pass.

## `release.sh <commit>`

1. Take `release.lock`. Someone else has it → 2.
2. Free disk above 10 GB and the four env files present with every name of the examples → else 2.
3. Put the commit's `deploy/` folder in `releases/<commit>`, pull both images, start the new API image once with
   `alshimy-migrate max-version`, and check the settings by starting it with `-check-config` *(new flag of the API and the
   worker: load the configuration, print nothing but the names of what is wrong, exit)*.
4. Compare database version and newest version of the image.
   - Database newer than the image → 2: "needs the console".
   - Same → step 6.
   - Image newer → step 5.
5. Maintenance on → stop `api` and `worker` → `backup.sh --for-release` → `alshimy-migrate up` → step 6.
6. Start `api`, wait until healthy; `worker`; `web`; reload `caddy` with the commit's file after `caddy validate`.
7. Checks, from the server through Caddy (table below). All pass within 2 minutes → maintenance off → write `live` → delete
   images and folders older than the last five → 0.
8. A check fails → previous folder and images, step 6 and 7 with them (when step 5 ran, restore its backup first) → write
   `returned` → 1. The previous version fails too → maintenance on, `failed` → 3.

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

`release.sh restart` repeats steps 6 to 8 with the running commit, after a change of an env file.

`release.sh --install <commit>` is the first release on an empty server, from its console: steps 1 to 4, an empty database,
`alshimy-migrate up`, steps 6 and 7. There is no version to return to, so a failure stops with the maintenance page on (3).

## `release.sh --rollback`

Goes to `previous` of the newest `live` line.

- Its newest database version equals the database's → steps 6 to 8 → `rolled_back`.
- Otherwise → 2, and it prints: the backup made before the release, its time, and how many audit events, accounts, lessons
  and series are newer. On the server's console, `release.sh --rollback --restore-backup <name>` asks for the date to be
  typed, turns maintenance on, makes one more backup of the present state, restores the named one, and goes on with 6 to 8.

The gate never passes `--restore-backup` on.

## `backup.sh`

1. Take the lock, waiting up to 60 minutes for a release.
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

On a new server: `server-setup.sh`, `make-secrets.sh`, the two files that Ahmed types, `backup.key` from the password
manager, `release.sh --install <commit>` (starts everything but opens nothing), `restore.sh --newest`, `release.sh restart`,
then the DNS address at Cloudflare.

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
| `release-stopped` | a lock older than 30 minutes, or the maintenance page on for more than 30 minutes |
| `certificate` | the Origin certificate ends in less than 60 days |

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
| `images` | CI finished with success for a push to `main` of this repository; or by hand with a commit whose CI is green | `contents: read`, `packages: write` |
| `rehearsal` | after `images`: the first part of the rehearsal with the pushed images | `contents: read`, `packages: read` |
| `production` | after `rehearsal`, environment `production` with approval | `contents: read` |
| `rollback` | by hand only, environment `production` with approval | none |

`concurrency: production`, `cancel-in-progress: false`. Actions pinned by commit. The SSH host key comes from the secret,
never from asking the server. The last job writes the server's `status` into the run's summary.
