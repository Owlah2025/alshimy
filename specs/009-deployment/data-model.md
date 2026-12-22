# Data Model: Deployment

**No migration.** The database stays at version 3. This file describes what 009 reads in existing tables and what it keeps
outside the database.

## Read or changed in existing tables

| Table | 009 does | Rule |
|---|---|---|
| `sessions` | Reads `id, authenticated_at, last_activity_at, absolute_expires_at` where `account_id` is the caller, `state = 'ACTIVE'`, `admitted_epoch` equals the account's `session_epoch`, and neither end time has passed. Ends all of them with `revocation_reason = 'LOGOUT_ALL'` | The same conditions the sign-in check uses, so the list never shows a session that no longer works |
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
│   ├── current              → <commit>
│   └── history.jsonl        one line for each release, newest last
├── state/
│   ├── release.lock         locked by release, rollback, backup and restore; free when the process ends
│   ├── release.json         what a running release is doing; gone after a clean end
│   ├── env-good/            the env files of the last release or restart that passed its checks
│   ├── maintenance          exists while the maintenance page is on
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

`rollback` goes to `previous` of the newest line with the result `live`.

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
prepared (images pulled, folder ready)
  │ same schema                     │ new schema
  ▼                                 ▼
switched ◄── started ◄── migrated ◄── backed up ◄── maintenance on, writers stopped
  │
  ├─ checks pass ─► live
  └─ checks fail ─► previous images (and the backup, if migrated) ─► returned
                                        └─ this fails too ─► failed, maintenance page stays on, alert
```

A release that stops half-way (power, network) leaves `release.json` with its step and process number, while the lock is free
again. The 15-minute check reports it, `status` says where it stopped, and the next `release` starts from the beginning: every
step can be repeated. When it had stopped with the maintenance page on, that next release takes over the backup that the file
names, so its own return still works; by hand the same backup is reached with `release.sh --rollback --restore-backup`.
