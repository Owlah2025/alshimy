# Data Model: Deployment

**No migration.** The database stays at version 3. This file describes what 009 reads in existing tables and what it keeps
outside the database.

## Read or changed in existing tables

| Table | 009 does | Rule |
|---|---|---|
| `sessions` | Writes `last_activity_at` when a session is used, at most once a minute. A request of somebody at work also moves `idle_expires_at` to one idle window from now, never past `absolute_expires_at`; `GET /session` and the two that a page asks again by itself, `GET /admin/uploads/:id` and `GET /admin/live` (004), do not. Reads `id, authenticated_at, last_activity_at` and the earlier of `idle_expires_at` and `absolute_expires_at` where `account_id` is the caller, `state = 'ACTIVE'`, `admitted_epoch` equals the account's `session_epoch`, and neither end time has passed. Ends all of them with `revocation_reason = 'LOGOUT_ALL'` | The same conditions the sign-in check uses, so the list never shows a session that no longer works |
| `accounts` | `session_epoch + 1` through `RevokeAllSessionsInTransaction` | Existing function |
| `audit_events` | One row, action `SESSIONS_REVOKED_BY_OWNER`, target the account, `metadata` with the number of sessions ended | In the same transaction |
| `media_assets` | `files_deleted_at` is set after the stored copies were cleared too | Existing column; its meaning grows (research R11) |

For the 15-minute check (`host-check.sh`), read only:

| Fault | Query |
|---|---|
| Emails that failed for good | `transactional_email_deliveries` with `status IN ('EXHAUSTED', 'PERMANENT_FAILED')` and `terminal_at` in the last hour |
| Emails that wait too long | `status = 'QUEUED'` and `next_attempt_at` more than 15 minutes ago |
| Media work that waits too long | `outbox_events` of `MEDIA_AND_ASSETS` without a row in `media_outbox_dispatches`, `available_at` more than 15 minutes ago |
| Deleted files that are not finished | `media_assets` with `retired_at` more than 30 days and 6 hours ago, `files_deleted_at IS NULL`, and a kind that `DeleteRetiredFiles` handles |
| The channel cannot be looked at (004) | `youtube_live` with `checked_at` or `failed_at` more than 30 minutes ago |
| A playlist is not followed (004) | `series` with `sync_enabled`, not deleted, `last_synced_at` (or `created_at`) more than 24 hours ago |

## On the server

```text
/srv/alshimy/
├── env/                     0700 root; files 0600 (contracts/configuration.md)
├── tls/                     Origin certificate and key; our authority with two client certificates (Cloudflare, release checks);
│                            the authority and certificate of Redis
├── caddy/                   Caddyfile and maintenance.html of the running version; caddy reads them here
├── repo/                    a clone of the public repository, read by the gate
├── releases/
│   ├── <commit>/            the deploy/ folder of that commit
│   ├── current              → <commit>, the last version that opened the site; a failed release returns to it
│   └── history.jsonl        one line for each release, newest last
├── state/
│   ├── release.lock         locked by release, rollback, backup and restore; free when the process ends
│   ├── release.json         what a running or stopped release is doing (below)
│   ├── env-good/            the env files of the last release or restart that passed its checks
│   ├── page/maintenance     exists while the maintenance page is on; caddy sees this folder only
│   ├── log/                 the output of the releases that the gate started
│   └── last-backup.json     the numbers of the newest finished backup
├── data/{postgres,redis}/   the only data on the disk
└── backups/                 the last local copy, encrypted
```

### A line of `history.jsonl`

| Field | Meaning |
|---|---|
| `commit` | 40 characters |
| `started_at`, `finished_at` | UTC |
| `result` | `live`, `returned` (failed, the previous one came back), `failed` (nothing came back: an alert), `rolled_back` |
| `schema_before`, `schema_after` | database versions; equal when the release had no migration |
| `backup` | name of the backup made for it, or empty |
| `previous` | the commit that ran before |

`rollback` goes to `previous` of the newest line with the result `live`, except after a stopped release
(contracts/operations.md).

### `release.json`

| Field | Meaning |
|---|---|
| `commit`, `started_at`, `pid`, `step` | what runs, and how far it is |
| `backup` | the state to return to. Written only after `backup.sh` has ended well, and kept by the release that follows a stopped one |
| `chosen` | in a rollback with `--restore-backup` only: the backup for which Ahmed typed the date |
| `opened` | written just before the maintenance page goes off. From then on nothing is restored without a question |

It is written to a new file and renamed, so a power cut leaves the old or the new one and never half of it.

## In `alshimy-backups`

```text
daily/2026-12-23T010000Z.dump.age       kept 14 days (locked), deleted after 15
daily/2026-12-23T010000Z.json.age
weekly/2026-12-27T010000Z.dump.age      kept 56 days (locked), deleted after 57
releases/2026-12-23T101500Z-<commit>.dump.age   kept 14 days (locked), deleted after 30
```

The `.json` file holds: format version, time, schema version, the newest migration name, SHA-256 of the dump before
encryption, and the row counts of `accounts`, `series`, `items`, `media_assets`, `site_settings`, `admin_entries` and
`audit_events` before and after the dump. It is encrypted like the dump, so the names in the bucket are the only thing a
stranger could read.

## States of a release

```text
asked ─ gate refuses ─────────────────────────────► refused (nothing changed)
  │
  ▼
prepared (images pulled, folder ready; a stopped release first goes back to the start)
  │ same schema                     │ new schema
  │                                 ▼
  │                      maintenance on, writers stopped ─► backed up ─► migrated
  ▼                                                                         │
started ◄───────────────────────────────────────────────────────────────────┘
  │
  ├─ checks pass ─► opened ─► live
  │                    └─ a visitor's request fails: without a page before ─► returned
  │                                                  with one ─► failed, page on again, nothing restored
  │
  └─ anything fails before `opened`: backup, migration, start or check
        ─► back to the start (with the backup, if one was made) ─► previous version ─► returned
                                        └─ this fails too ─► failed, maintenance page stays on, alert
```

A release that stops half-way (power, a killed process) leaves `release.json`, while the lock is free again. The 15-minute check
reports it and `status` says where it stopped. The next `release` goes back to the start first and then does all its steps, the
migration too; `rollback` goes back and stays there. Neither needs the console, as long as the site had not been opened.
