# HTTP API: what 009 adds

Base path `/api/v1`. Errors are problem+json as before. The two new routes go into the frozen list of
[001](../../001-foundation-shell/contracts/http-api.md) and into the permission sweep in the same commit.

## The human check

These routes ask for it. The one of 006 came later, and 007 removed `POST /email-verification-requests` with its action `verify`:
a code is asked for with the form of sign-up or of a new password, and sent again without a new check.

| Route | Action |
|---|---|
| `POST /sessions` | `signin` |
| `POST /student-registrations` | `signup` |
| `POST /password-reset-requests` | `reset` |
| `POST /questions` | `ask` |

Request header: `X-Human-Check: <token>`, 1 to 2048 characters.

Routes that anyone can call without the check, and why. A test compares this list with the router: a new `POST` that needs no
session and is in neither table fails it.

| Route | Why not |
|---|---|
| `POST /email-verification-codes` | needs a challenge that a checked request created; five tries, and six codes a day |
| `POST /email-verification-code-resends` | the same, with its own waiting time |
| `POST /password-reset-codes` | of 007, the same as the first; three tries |
| `POST /password-resets` | needs the one-time token that a right code gives, with the strictest limits of all |
| `POST /questions/similar` | stores nothing and sends nothing: it looks in what everybody can read, 30 a minute for one address |
| `POST /plays` | counts that a lesson began to play and stores nothing about the visitor; only from our own pages, 30 a minute for one address |

### Order on such a route

1. JSON shape and size (`400`, `413`, `415`)
2. Origin, cookie and form protection (`403 CSRF_VALIDATION_FAILED`)
3. Limit `human-check-v1`: 30 a minute for one address, 10 for one browser (`429`)
4. The check (`403` or `503`, below)
5. The limits of the route, per account and address (`429`)
6. The handler

### New problems

| Status | `code` | When |
|---|---|---|
| 403 | `HUMAN_CHECK_FAILED` | the header is missing, too long, refused, used, expired, for another action or another hostname |
| 503 | `HUMAN_CHECK_UNAVAILABLE` | the service did not answer in time, answered with an internal error, or answered something unreadable. `Retry-After: 30` |

The body never says which of the reasons it was. The log gets one of `missing`, `refused`, `spent`, `wrong_action`,
`wrong_host`, `unavailable`, `misconfigured`, without the token. `misconfigured` (Cloudflare says that the secret is wrong) is
logged as an error and answered with 503.

### `GET /session/bootstrap`

```json
{ "csrf_token": "…", "human_check": { "site_key": "0x4AAA…" }, "email_until": null }
```

`human_check` is always there. The site key is public. In fixture mode (development, CI) it is Cloudflare's published test
key `1x00000000000000000000AA`. `email_until` (007) is null, or the time from which codes are sent again.

## Own sessions

Both need a signed-in account whose password is not waiting to be changed. 009 built them for admins; since 007 students have them
in حسابي.

### `GET /sessions`

```json
{
  "data": [
    { "id": "5f0c…", "current": true,  "signed_in_at": "2026-12-23T08:10:00Z", "last_used_at": "2026-12-23T08:22:11Z", "ends_at": "2026-12-23T08:40:00Z" },
    { "id": "91ab…", "current": false, "signed_in_at": "2026-12-23T08:05:00Z", "last_used_at": "2026-12-23T08:11:00Z", "ends_at": "2026-12-23T08:35:00Z" }
  ]
}
```

`last_used_at` is right to about a minute. `ends_at` is the earlier of the session's two end times.

Newest first, at most 50. Only the caller's own. `id` is the session's row id, not its secret. `401`, `403` as everywhere.
`Cache-Control: no-store`.

### `DELETE /sessions`

Header `X-CSRF-Token` as for signing out. Ends every session of the account, this one too: `204`, and the session cookie is
cleared. One audit event. A second call from any of them answers `401`.

Both use the limits of the session routes (`session-list-v2`, whose numbers are in research R18 of 007, and `session-end-all-v1`).
