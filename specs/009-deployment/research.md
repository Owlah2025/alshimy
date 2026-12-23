# Research: Deployment

Decisions behind [plan.md](plan.md). Facts about outside services were read on their official pages on 2026-12-22, unless a
line says otherwise. Facts about the code were read on `003-public-site` at `d7dc083`.

## R1. The server

**Decision**: one Contabo Cloud VPS 4 (4 vCPU, 8 GB RAM, 100 GB SSD, 200 Mbit/s) in an EU region, with Ubuntu 24.04 LTS,
Docker Engine and the Compose plugin.

**Why**: `ARCHITECTURE.md` §11 recommends 4 vCPU and 8 GB when transcoding and PDF rendering share the server, which 005 and
008 will need. The media does not pass through it: visitors get files from R2.

| Option (official page, 2026-12-22) | Price | Verdict |
|---|---|---|
| Contabo Cloud VPS 4 | €5.76 a month for the first 24 months, shown beside €6.40 | Chosen (Q1). The page does not show the price after 24 months or a set-up fee for this plan; Ahmed reads both at the checkout |
| Hostinger KVM 2 (2 vCPU, 8 GB, 100 GB) | $215.76 paid at once for 24 months ($8.99 a month), then $14.99 a month | Second choice: half the processors and all of it paid ahead |
| Hetzner CX33, CPX22, CPX32 | €8.99, €16.99–19.99, €30.49–35.99 a month before tax | All marked "currently unavailable" |

`OPERATIONS_COSTS.md` §2 names Contabo "Cloud VPS 10" and "20". Those plans are no longer on the official page (T005).

**Not chosen**: Kubernetes, a managed platform, two servers. One person runs one small site.

## R2. The road from the visitor to the site

**Decision**: visitor → Cloudflare → Caddy → web app or API. Caddy listens on 443 only.

- **Encryption to the server**: Cloudflare mode "Full (strict)" with a Cloudflare Origin CA certificate in Caddy. It is free
  on every plan and needs no renewal job. The server makes the key and a request for a certificate; Ahmed pastes the request
  at Cloudflare and gets the certificate, so the key never leaves the server. Cloudflare sends no reminder before it ends:
  the date goes into the runbook and the 15-minute check.
- **Only our Cloudflare zone may connect** (FR-003): Authenticated Origin Pulls at the level of the zone, with a client
  certificate of our own, on every plan. `make-secrets.sh` makes a small authority and one client certificate; Ahmed uploads
  the client certificate in the dashboard; Caddy trusts that authority alone and refuses every other connection
  (`client_auth` with `require_and_verify`). Cloudflare also offers one shared certificate, which is only a switch, but its
  page says that it "is not exclusive to your account": anyone with a Cloudflare account could reach the server through it.
  A list of Cloudflare's addresses in a firewall was the other choice, with the same weakness; Docker also publishes ports
  past the usual firewall tool, and the list changes.
- **The visitor's address** (FR-004): Caddy reads `CF-Connecting-IP`, but only when the connection comes from Cloudflare's
  published ranges (`trusted_proxies static …`, `client_ip_headers CF-Connecting-IP`), and sends it on as the only value of
  `X-Forwarded-For`, replacing whatever arrived. The API trusts that header only from Caddy's fixed address
  (`TRUSTED_PROXIES`). Cloudflare's own page says that entries of `X-Forwarded-For` sent by the client cannot be trusted.
- **Redirects**: `www` and `http` end on `https://alshimy.com`. The sign-in cookies start with `__Host-` and the API compares
  the origin exactly, so two working addresses would mean broken sign-in on one of them.
- **During a restart**: Caddy keeps a request and tries again for up to 20 seconds (`lb_try_duration`).
- **Nothing stored at Cloudflare**: it does not store HTML or JSON by default. The rehearsal checks that both carry
  `no-store` or `private`, so a later rule cannot start it by mistake.

- **The checks of a release** pass the maintenance page with a second client certificate of our own authority, named
  `alshimy-release-check`. Caddy knows the name of the certificate (`{tls_client_subject}`), so the rule is one line, there is
  no second port, and a visitor cannot meet it: his connection ends at Cloudflare. Not chosen: a secret header (a visitor can
  send headers) and a second port on the server's own address (a second way in, with rules that can drift from the first).

**Proven (T003, 2026-12-23)**, with Caddy 2.10.2 in a container, a made-up Cloudflare at an address inside the trusted range,
a second caller outside it, and a program behind Caddy that repeats what it received:

| | Tried | Result |
|---|---|---|
| a | `X-Forwarded-For` with two addresses, `X-Real-IP`, `Forwarded`, `True-Client-IP`, `X-Forwarded-Proto: http` and `X-Forwarded-Host` of another site, from inside and outside the range | none arrives. The program gets one address: the one in `CF-Connecting-IP` from inside the range (IPv4 and IPv6; of two values the first), and the address of the connection from outside, or when that header is missing or nonsense |
| b | no client certificate; one with the right name from another authority; the server's bare address; another `Host`; port 80 | the handshake fails; the same; the same; 421; nobody listens |
| c | the program is away for 6 seconds | a `GET` and a `POST` are answered 200 as soon as it is back. When it never comes back: 502 after 20 seconds, with our headers |
| d | the maintenance file exists; both send `X-Release-Check` and `CF-Connecting-IP: 127.0.0.1` | Cloudflare's certificate gets the page and 503; the certificate `alshimy-release-check` gets the site |

Two things that Caddy's pages do not say, found here:

- A `POST` that found nobody was not tried again: its body was gone after the first try, and the visitor got 502. With
  `request_buffers 1MB`, the size of the largest body we allow, it works.
- Docker gives a container without a fixed address the first free one, which can be the one that Caddy needs. The network
  gets a range of its own for those (`ip_range`), away from the fixed addresses.

## R3. One Compose project

**Decision**: `deploy/compose.yaml` with `caddy`, `web`, `api`, `worker`, `postgres`, `redis`. Images by commit, outside
images by digest.

- Only `caddy` publishes a port. `postgres` and `redis` sit on a network without a way out; `api` and `worker` are on it and
  on one that has a way out, for R2, Resend and Cloudflare.
- Caddy and the web app have fixed addresses on the inner network, so `TRUSTED_PROXIES` can name exactly these two.
- Every service has a memory limit, `restart: unless-stopped`, a health check and log files of at most 5 × 10 MB. The worker
  may use two of the four processors, so a transcode never slows the pages down.
- Redis keeps its queue on disk (`appendonly yes`, `noeviction`): a restart must not lose a job that PostgreSQL already
  counts as handed over.
- `ARCHITECTURE.md` §11 lists `gotenberg` and not Redis. Gotenberg comes with 008; Redis is needed now (T005).

The development file `backend/docker-compose.yml` stays as it is. Sharing one file between the two would mix fixtures with
real settings.

## R4. Secrets and settings

**Decision**: four files in `/srv/alshimy/env/` on the server, readable by root only, and names only in the repository.

| File | Holds | Who writes it |
|---|---|---|
| `app.env` | settings that are not secret (origin, bucket names, sender) | the builder, on the server, from `deploy/env/app.env.example`; Ahmed reads out the three values that belong to his accounts (T069) |
| `generated.env` | database and Redis passwords and the six signing keys | `deploy/scripts/make-secrets.sh`; it never overwrites a value and never prints one |
| `providers.env` | keys of R2, Resend, Cloudflare and Turnstile | Ahmed, in an editor on the server |
| `backup.env` | the backup bucket's key and the monitoring addresses | Ahmed |

The web app gets only `ALSHIMY_API_ORIGIN`. The backup key is not given to any container.

GitHub's environment `production` holds the SSH key, the server's address and its host key, nothing else. On a public
repository with a free account, environment secrets, required reviewers and branch rules are all available.

If the server is lost, new keys can be made: open sessions, codes and unsent emails are lost, accounts and passwords are
not. The one key that must exist outside the server is the backup key (R10).

**Not chosen**: a secrets service (another account to run), encrypted files in the public repository (one lost key opens
the whole history).

## R5. Redis with TLS inside the server

**Decision**: `make-secrets.sh` also makes a small private certificate authority and a certificate for the name `redis`, for
ten years, like the authority and the two client certificates of R2. An expired one would stop the site as surely as an
expired Origin certificate, so the 15-minute check watches all six dates. Redis listens with TLS only; the API and the
worker get the authority's certificate (`REDIS_TLS_CA_CERT_FILE`).

**Why**: `config.go` demands TLS outside development and the constitution forbids weakening a check to make something run.
The code for it exists (`internal/queue/connection.go`). The cost is one script.

## R6. The human check

**Decision**: Cloudflare Turnstile, free: up to 20 widgets, 10 hostnames each. One widget for the site, in the mode where
Cloudflare decides, shown only when the person must do something (`appearance: "interaction-only"`), so the accepted picture
of the sign-in page stays the same (FR-017).

**On the server**, a new package `internal/humancheck` with one function, and one middleware on four routes:

```text
strict body → origin, cookie and form protection → limit of checks → Turnstile → limits per account → handler
```

- *After the form protection*: `postJSON` sends a request again when only its form token was old. A Turnstile token works
  once, so checking it earlier would use it up on a request that is refused anyway.
- *Before the limits per account*: otherwise a script could use up the six tries of the sheikh's email address each minute
  and lock him out without ever passing the check.
- *A limit first* (FR-015): 30 checks a minute for one address and 10 for one browser, so nobody can use the server to flood
  Cloudflare.
- The token travels in the header `X-Human-Check`. Bodies are strict and at most 512 bytes on two of the routes; a token can
  be 2048 characters.
- The API sends secret, token, the visitor's address and a random `idempotency_key`, waits at most 3 seconds, tries once more
  with the same key when the network failed, and then refuses (`HUMAN_CHECK_UNAVAILABLE`).
- It accepts only `success`, the expected hostname, and the action of that form (`signin`, `signup`, `verify`, `reset`), so a
  check made on one form cannot be used on another.

**The site key** is public but belongs to the secret key. The browser gets it from `GET /session/bootstrap`, which every form
already asks first. The web image then holds only the site's public names and address, whose defaults are the
production values, and the image that was tested is the image that runs.

**Development and tests**: `HUMAN_CHECK_MODE=fixture`, refused outside development like the deterministic password screen. It
accepts Cloudflare's published dummy token (`XXXX.DUMMY.TOKEN.XXXX`) and nothing else, so the forms are tested with the check
on. In this mode `bootstrap` returns Cloudflare's published test key `1x00000000000000000000AA` ("always passes") as the site
key: with it the real script produces the dummy token, so a developer's browser works too. The browser tests answer the
script's address with a small stand-in, so CI needs no network for them. That holds for every suite that opens one of the four
forms: end-to-end, Screenshots and Lighthouse. The rehearsal (R8) uses Cloudflare's
published test keys against the real service. Those keys are refused in production; their answers have the hostname
`example.com` and no action, so both comparisons are skipped for them and only for them.

**Limits for this site** (Q16). The code says of several limits that their "production values remain an explicit deployment
approval". Proposed:

| Route | Today | For this site |
|---|---|---|
| Sign-in, from one address | 600 a minute | **30** |
| Sign-in, all together | 600 | 600, so that nobody can close sign-in for everyone |
| Sign-in, one email / one browser | 6 / 10 | the same |
| Sign-up, codes, reset | the development numbers: 60 all together, 30 for one network, 6 for one email | the same numbers, under a production name |
| Session reads | 60 a minute for one network | the same number, but for the real visitor: the web app passes on the address it got from Caddy. Today all admins share one budget, because the API sees only the web app |

None becomes looser.

**Not chosen**: hCaptcha or reCAPTCHA (`ARCHITECTURE.md` names Turnstile), a check for the whole site at Cloudflare (it would
stop search engines and WhatsApp previews), verifying in the web app (rules live in the API).

## R7. Releases

**Decision**: a second workflow, `.github/workflows/deploy.yml`:

1. It starts when the CI workflow has finished on `main`, and goes on only if CI succeeded and the run came from a push to
   this repository. A pull request from a fork with a branch called `main` therefore starts nothing. It can also be started
   by hand with a commit, or with "rollback"; for a commit it first asks GitHub whether CI was green for its push to `main`.
2. It builds the two images from that commit and pushes them to GitHub's container registry, named by the commit. For public
   packages this is free.
3. It runs the rehearsal's short part on those pushed images: what is tested is what runs.
4. It waits for Ahmed's approval (environment `production`).
5. It connects over SSH and asks the server for the release.

It is not a job inside `ci.yml`, because that workflow cancels a running one when a new commit arrives. A release must never
be cancelled half-way; `deploy.yml` lets one finish and queues the next.

**On the server** the key can run one program only (`command="…/gate",restrict` in `authorized_keys`), with three words:
`release <commit>`, `rollback`, `status`. The gate fetches `main` of the public repository, refuses a commit that is not part
of it, takes the `deploy/` folder of that commit, and starts its `release.sh`. It runs as root through one `sudo` rule that
allows this program only; the user behind the key can write nothing it reads (contracts/operations.md). A stolen key can
therefore only move the site between versions that were merged. The gate itself is installed by hand and is not updated by
releases.

**`release.sh`**: take the lock → free disk space above 10 GB? → pull images → database change needed? (R9) → let Compose make
new what changed → check → write the release down → remove images older than the last five. If a check fails:
put the previous images back, check again, end with an error so that GitHub's email tells Ahmed.

**Not chosen**: building on the server (slow, needs the source there), a program that watches the registry and updates by
itself (no approval, no check), two copies of the site side by side (memory and complexity for five seconds).

## R8. The rehearsal

**Decision**: `deploy/test/rehearsal.sh` starts the production Compose file on one machine with a small override: ports 8443,
MinIO behind a second Caddy with HTTPS in place of R2, a stand-in for Cloudflare's purge address, and certificates made on
the spot. It runs as a CI job on every pull request that touches `deploy/`, a Dockerfile, the configuration or the workflow,
and on `main`.

It runs with `APP_ENV=staging`, a value the configuration already knows: the same rules for TLS, HTTPS media and keys as
production, but it may use Cloudflare's test keys and must not send real email. What is different in production is covered by
unit tests of the configuration.

Outside development the check for stolen passwords is the real one, so the rehearsal asks Have I Been Pwned about its own
test passwords. Q11 is about real people's passwords and stays open until Ahmed answers.

It proves, in this order: first release on an empty server; first admin; sign-in; upload through a browser; the crawl;
forged headers; a second release; a broken release and the automatic return; rollback; a release with a database change and
its undo; backup, loss, restore; each fault of US7.

A builder can run the same script on a laptop. This is what "can be tested locally" means in [tasks.md](tasks.md).

## R9. Database changes and rolling back

**Fact**: an image refuses a database newer than itself (`CheckSchemaAtLeast`), and migrations never run backwards in
production. So after a release with a migration the previous images do not start on the changed database.

**Decision**: two kinds of release. `release.sh` compares the database's version with the newest version the new image
knows (`alshimy-migrate version` and `max-version`).

- **Same version**: switch the images; the way back is to switch them again. Seconds.
- **New version**: maintenance page on → stop API and worker → backup → migrate → start → check → maintenance page off. If
  anything fails before the page goes off, the backup is restored without a question and the old images start: nothing is
  lost, because nobody could write in between. The most likely failure is the migration itself. It leaves the schema "dirty",
  and then `alshimy-migrate` refuses everything, on purpose (`requireClean` and `report` in `cmd/migrate/main.go`). So the
  way out is never a repair of that database but the backup, in a new database.
- **Stopped in the middle** (power, a killed process): the next release or rollback restores the same backup first, always,
  whether the schema is dirty or not. One rule and one path to rehearse, for a few seconds more.
- **After the page is off** nothing is restored without a question, also when the last request, made as a visitor, fails.
  The restore without a question exists only inside a running release (`restore.sh --for-release`); by hand a restore over
  accounts always asks for the date.
- **Undo later** (`rollback` when versions differ): it prints when the backup was made and how many audit events, accounts and
  lessons are newer, and stops. It runs only from the server's own console with `--restore-backup` and the date typed again.
  From GitHub the answer is always "needs the console".

**Not chosen**: letting old images accept newer databases. It needs every future migration to keep the old code working and
a rule to say which one does. For a site with four admins, a repair forward or a restore is simpler and honest.

## R10. Backups

**Decision**: a timer on the server at 03:00 `Africa/Cairo`: `pg_dump` in custom format → check that it can be listed →
write the numbers (schema version, rows of seven tables, taken before and after the dump) → encrypt with `age` → upload with
`rclone` to `alshimy-backups/daily/`, on Sundays also to `weekly/` → read the size back → sign of life to the monitor.

- **Its own bucket** (Q7): R2 keys can be limited to a bucket, not to a folder. The containers never see this key.
- **The storage does the housekeeping**: R2 lifecycle rules delete `daily/` after 15 days and `weekly/` after 57. R2 bucket
  locks refuse to delete or overwrite them before 14 and 56 days (FR-029), and locks win over lifecycle rules. The script
  therefore deletes nothing and needs no cleverness, and a thief with the server's key cannot destroy the copies.
- **Encrypted before it leaves**: the copies hold email addresses and password hashes. The key pair is made on the server;
  the private half is also kept by Ahmed in his password manager. Without that second place a dead server would take the
  key with it.
- **The weekly test** (FR-030): Mondays at 04:00 the newest copy is downloaded, opened and restored into a temporary
  PostgreSQL with no network; the row counts must lie between the two that were written with it.
- **Before a release with a database change**: the same script, folder `releases/`, plus a local file for a fast return.

`age` and `rclone` are both in Ubuntu's own package list, so they get security updates with the system. Two new tools need a
line in `ARCHITECTURE.md` (constitution III).

**Not chosen**: restic (used by the old platform): its own repository format, a cleaning step that must delete, and so no
locks. A copy of the whole disk by the hosting company: same company, same account, and it cannot be tested by itself.
Continuous archiving: a day of admin work is the accepted loss (SC-006).

## R11. Deleted files and stored copies

**Decision**: three parts.

1. **Shorter for browsers**: `public, max-age=2592000, s-maxage=31536000, immutable`. Browsers keep a file 30 days,
   Cloudflare up to a year. The file at an address never changes, so nobody loads anything twice because of this. Nothing
   is stored in production yet, so nothing has to be converted.
2. **Clear on delete**: a small wrapper around the store that `DeleteRetiredFiles` uses. Its `DeletePublicObject` deletes the
   file and then asks Cloudflare to clear the address. `DeleteRetiredFiles` marks a file as finished only after both; a
   failure is tried again in the next hourly run. No change in `media/attach.go`.
3. **Order**: delete first, then clear. The other way round, a request in between would store it again for a year.

The request is `POST /zones/{zone}/purge_cache` with a list of addresses. The free plan allows 800 addresses a second and 100
in one request; the token has the permission "Cache Purge" for this zone only. Cloudflare keeps a separate copy for requests
with an `Origin` header, so each address is sent twice: plain, and with `Origin: https://alshimy.com`. A 200 answer means
"received"; the check by hand (T074) looks at the file afterwards.

**What stays possible, and Ahmed should know**: someone who downloaded the file still has it, and WhatsApp keeps its own
preview pictures. The site cannot reach either.

**Limits**: Cloudflare stores files up to 512 MB on the free plan; the largest MP3 allowed is 500 MB. `.mp3`, `.pdf`, `.jpg`,
`.png` and `.webp` are stored by default. `.m3u8`, `.ts` and `.m4s` are not: 005 needs a cache rule for them.

## R12. Sections that are not built

**Decision**: the lists in `components/layout/navigation.ts` stay complete, in the prototype's order, and each entry whose
feature is missing gets `opensIn: "006"`. The menus, the bottom bar, the desktop header, the footer and the sidebar read them
through one function that leaves those entries out. The "coming soon" pages and their component are deleted, so the addresses
answer 404 through the page 003 built.

A unit test reads the folders of `src/app`: an entry without `opensIn` must have a page, one with `opensIn` must have none
(FR-009). The feature that builds a section adds the page, removes `opensIn`, and the test tells it if it forgot one.

**Why not a setting that hides them only in production**: then CI would test and photograph another site than the one people
see.

**Consequence**: almost every accepted picture shows a navigation bar, so almost all of them change. They are replaced once,
in a commit of their own, after Ahmed has accepted the new ones (constitution II).

**Also found**: the desktop footer links to `/qa`; a student lands on `/me` after signing in; `/admin` is itself a "coming
soon" page; the الأسئلة tab of الإعدادات too. FR-010 covers them.

## R13. Watching

**Decision**: two free services that send email to Ahmed by themselves.

| Service | Watches | Free plan |
|---|---|---|
| UptimeRobot | the home page (must contain the sheikh's name) and `/api/health`, every 5 minutes | 50 monitors, 5 minutes; its page says "personal and commercial projects" |
| Healthchecks.io | signs of life: nightly backup, weekly restore test, the 15-minute check | 20 checks |

`deploy/scripts/host-check.sh` runs every 15 minutes and sends "fine", or "failed" with the names of the problems. It asks
Docker for the state of each part, the system for disk and clock, and the database for: emails with status `EXHAUSTED` or
`PERMANENT_FAILED` in the last hour, outbox work older than 15 minutes, and files deleted more than 30 days and 6 hours ago
that are not finished. If the whole server is dead, no sign of life arrives and that is the alert.

`BR-T1` says what the site's email is for. These messages do not come from the site.

**Not chosen**: Prometheus and Grafana (more to run than the site itself), Better Stack (its price page could not be read).

## R14. Email

**Decision**: Resend's free plan: 3,000 emails a month, 100 a day counted in UTC, 3 domains.

- DNS at Cloudflare: Resend's own records for SPF and DKIM, and DMARC starting with `p=none` for one week, then `p=quarantine`.
- The server's key has "sending access" for this domain only. `email-preflight` lists the domains of the account, which such
  a key may not do, so Ahmed makes a second key with full access for five minutes, runs the check, and deletes it.
- `info@alshimy.com` forwards to Ahmed through Cloudflare Email Routing, free, and is the reply address.
- When the daily limit is reached Resend answers 429. The existing code tries five times in about 43 minutes and then gives
  up; R13 reports it. `BR-T4`'s "answers wait until the next day" is work for 006, when there are answers.

## R15. Sessions list

**Decision**: `GET /api/v1/sessions` and `DELETE /api/v1/sessions` for the signed-in account's own sessions. The second calls
the existing `RevokeAllSessionsInTransaction` with the reason `LOGOUT_ALL`, which the database and the code already know but
nothing uses, writes the audit event, and clears the cookie. No migration is needed. The card
lives in المديرين, the tab about accounts, instead of a new screen.

The table has no browser or device name, and none is added: it would be new personal data about four people who can tell
their sessions apart by time.

## R16. Security headers

**Decision**: set in Caddy, once, for every answer; the list is in [contracts/edge.md](contracts/edge.md).

- `Referrer-Policy: strict-origin-when-cross-origin`, not stricter: YouTube's rules require the embedded player to receive
  the address of the site.
- A content policy that names only frames, base address, forms and plugins. Turnstile needs a frame and a script from
  `challenges.cloudflare.com`; the player a frame from `www.youtube-nocookie.com`.
- `script-src` is left out, because Next.js writes small scripts into each page and would need a number on each of them. A
  policy with `unsafe-inline` would look strict and protect nothing.

## R17. The first days

**Decision**: the site is online but unlisted. Caddy adds `X-Robots-Tag: noindex, nofollow` while `SITE_LISTED=no` in
`app.env`. Changing it needs `release.sh restart`, not a new version; Caddy reads the value when it starts, so its container is
made new. `robots.txt` stays as it is: a search engine
that may not read a page never sees the order not to list it.

**Not chosen**: a password in front of the site (WhatsApp previews and the monitors would fail, and those are part of what
has to be checked).

## R18. Prices

| What | Price on 2026-12-22 | Source |
|---|---|---|
| Server | €5.76 a month, first 24 months | https://contabo.com/en/vps/ |
| Domain `.com` | about $11.17 a year. Cloudflare shows its price only after signing in; the number comes from two price trackers that agree | https://www.cheapest.domains/registrars/cloudflare , https://costgoat.com/pricing/cloudflare-domains |
| R2 storage | 10 GB free, then $0.015 per GB a month; **$0.0185 for accounts opened from 2027-01-01, and for everyone from 2027-03-15** | https://developers.cloudflare.com/r2/pricing/ |
| R2 requests | 1 million writes and 10 million reads a month free; traffic free | the same |
| Turnstile | free | https://developers.cloudflare.com/turnstile/plans/ |
| Resend | free; Pro $20 a month | https://resend.com/pricing |
| UptimeRobot, Healthchecks.io | free | https://uptimerobot.com/pricing/ , https://healthchecks.io/pricing/ |
| GitHub images and environments | free for a public repository | https://docs.github.com/en/billing/concepts/product-billing/github-packages |

For 29 GB of sound the new R2 price is $0.35 a month instead of $0.29: no reason to hurry.
