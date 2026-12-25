# The edge: addresses, headers, copies

## Addresses

| Address | Answer |
|---|---|
| `http://alshimy.com/*`, `http://www.alshimy.com/*` | 301 to the same address with `https`, by Cloudflare; `www` then goes on as in the next line |
| `https://www.alshimy.com/*` | 301 to `https://alshimy.com/*`, by Caddy; path and query kept |
| `https://alshimy.com/api/v1/*` | the API |
| `https://alshimy.com/api/health` | the API's `/readyz`: 200 or 503, and "ok" or "failed" for each part |
| `https://alshimy.com/api/*` (other) | the API, which answers 404 |
| `https://alshimy.com/healthz`, `/readyz` | 404 from the web app; not passed to the API |
| `https://alshimy.com/*` | the web app |
| `https://media.alshimy.com/*` | the public bucket, by Cloudflare. `GET` and `HEAD` only |
| the server's own address, or another host name | the connection is refused: no client certificate, or an unknown name |

Before 007 and 008: `/exams`, `/me`, `/admin/ijazah`, `/admin/exams`, `/admin/grading` and `/admin/templates` answer 404. 004
opened `/admin/import` and `/admin/live`; 006 opened `/ask`, `/qa` and `/admin/questions`, and `/admin` is the dashboard now instead
of 307 to `/admin/series`.

## Who may connect

- Cloudflare → Caddy: TLS 1.2 or newer; the server shows the Origin CA certificate for `alshimy.com` and `*.alshimy.com`;
  Cloudflare shows the client certificate of this zone (Authenticated Origin Pulls, zone level, our own certificate).
  Without it, or with Cloudflare's shared one, the handshake fails.
- One more client certificate of the same authority, named `alshimy-release-check`, is used by the scripts on the server and by
  nobody else. It is the only thing that passes the maintenance page (contracts/operations.md).
- Port 443 and 22 only. Port 80 stays closed: Cloudflare redirects before it reaches the server.
- SSH: keys only, no root, no passwords.

## The visitor's address

| Header arriving at Caddy | Used |
|---|---|
| `CF-Connecting-IP`, connection from a published Cloudflare range | yes: it becomes the address of the visitor |
| `CF-Connecting-IP`, any other connection | no (and the handshake already failed) |
| `X-Forwarded-For`, `X-Real-IP`, `Forwarded`, `X-Forwarded-Proto`, `X-Forwarded-Host` | never; replaced or removed |

Caddy sends `X-Forwarded-For: <visitor>` with exactly one value. The API believes it from two addresses: Caddy, and the web
app, which repeats the value it received from Caddy when it asks the API for an admin (research R6).

## Headers on every answer of `alshimy.com`

| Header | Value |
|---|---|
| `Strict-Transport-Security` | `max-age=<HSTS_MAX_AGE>`: 86400 in the first week, then 31536000. `includeSubDomains` is decided at 010 |
| `X-Content-Type-Options` | `nosniff` |
| `Referrer-Policy` | `strict-origin-when-cross-origin` |
| `Permissions-Policy` | `camera=(), microphone=(self), geolocation=(), payment=()` |
| `Content-Security-Policy` | `frame-ancestors 'none'; base-uri 'self'; object-src 'none'; form-action 'self'; frame-src https://www.youtube-nocookie.com https://www.facebook.com https://challenges.cloudflare.com` |
| `X-Robots-Tag` | `noindex, nofollow` while `SITE_LISTED` is not `yes` |
| `Server`, `X-Powered-By` | removed |

006 changed `microphone=()` to `microphone=(self)` for the whole site: admins record answers. The policy belongs to the page that was
loaded first, and an admin comes to `/admin` from the sign-in without a new load, so a value for `/admin` only would fail. Frames of
other sites still cannot ask.

The private pages `/ask/track/*` differ in two headers: `Referrer-Policy: no-referrer`, and always `X-Robots-Tag: noindex, nofollow`
(006).

**Caddy's log** has no line for a request, only warnings, and one of those is written when a response is cut. That line loses all
headers, everything behind `/ask/` and everything behind `?`: a private link, the secret of Telegram's webhook and the words of a
search stood there (006, research R4).

`https://www.facebook.com` in
`frame-src` came with 004: the live hero in `PRD.md` §4.1 and `BR-L4` plays Facebook's videos too.

`media.alshimy.com` gets `X-Content-Type-Options: nosniff` through a Cloudflare response header rule, made in T066.

## Copies at Cloudflare and in browsers

| What | `Cache-Control` | Cloudflare | Browser |
|---|---|---|---|
| Pages, `/api/*` | `no-store` or `private` | never | never |
| `/_next/static/*` | `public, max-age=31536000, immutable` (Next.js) | yes, by file type | a year |
| Public media, new files | `public, max-age=2592000, s-maxage=31536000, immutable` | up to a year, cleared on delete | 30 days |
| The maintenance page | `no-store`, status 503, `Retry-After: 120` | never | never |

009 makes no cache rule at Cloudflare; 005 makes one, for films (at the end of this page). "Always Online", "Rocket Loader", email obfuscation and automatic script injection are
switched off: they change the pages.

## Clearing the copies of a deleted file

`POST https://api.cloudflare.com/client/v4/zones/{zone}/purge_cache`, `Authorization: Bearer <token>`:

```json
{ "files": [
  "https://media.alshimy.com/media/…/file.mp3",
  { "url": "https://media.alshimy.com/media/…/file.mp3", "headers": { "Origin": "https://alshimy.com" } }
] }
```

Success is status 200 and `"success": true`. Everything else, and no answer within 10 seconds, is a failure and is tried
again by the next hourly run. The address is built from `PUBLIC_MEDIA_BASE_URL` and the public key, with the same function
that builds it for the pages.

## Limits at the edge

Request bodies over 1 MB are refused by Caddy (413): uploads never pass here. Caddy waits up to 20 seconds for a restarting
part, reads headers for at most 10 seconds, and answers in `zstd` or `gzip`.

Cloudflare does not store `.m3u8` and `.ts` by default, so films need a cache rule, and browsers other than Apple's read them only
with a rule for other sites on the public storage. Both come with 005 and are written in
[its contract](../../005-own-video/contracts/media-pipeline.md), "Rules at Cloudflare".
