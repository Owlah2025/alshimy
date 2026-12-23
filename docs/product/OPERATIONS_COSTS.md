# OPERATIONS_COSTS — alshimy.com

> Status: Draft v0.1 · 2026-12-18 · Owner: Ahmed
> Prices were collected on **2026-12-18**, and again on **2026-12-22** for the deployment (009), from the sources in §7. Hosting prices moved a lot in 2026, so **re-check before buying**. Prices exclude VAT unless stated.

---

## 1. Services

| Service | Purpose | Plan / price | Limits to watch |
|---|---|---|---|
| **Domain** `alshimy.com` | Site + email sender + media subdomain | Cloudflare Registrar sells .com at cost: ≈ **$11.17 / year** (2026-12-22, from two price trackers; Cloudflare shows it only after signing in), same price on renewal (the .com wholesale price rose on 2026-11-01) | **Available** (confirmed by Ahmed 2026-12-18). (`alshemy.com` is taken: registered 2016 via GoDaddy, expires 2027-07-06.) |
| **VPS** (new, sheikh sites only) | caddy, web, api, worker, postgres, redis; gotenberg with 008 | See §2 | CPU for video transcoding |
| **Cloudflare R2** | Public media (HLS, MP3, PDFs, images) + private (uploads, originals, signature, awards) + backups in a bucket of their own | Storage **$0.015 / GB-month** after **10 GB free**; **$0.0185** for accounts opened from 2027-01-01, and for everyone from 2027-03-15; Class A $4.50 / M (1 M free); Class B $0.36 / M (10 M free); **egress free** | Class B grows with HLS viewing (see §3) |
| **Cloudflare** DNS, proxy, cache, Turnstile, Email Routing | DNS, CDN, anti-spam, forward `info@` to a personal inbox | Free tier | — |
| **YouTube Data API v3** | Live detection, playlist import + sync | Free; **10,000 units/day** default | Budget ≈ 4,600/day with 20 series (`ARCHITECTURE.md §5.1`) |
| **Telegram Bot API** | Answer delivery, notifications | Free | A bot can only message users who pressed Start |
| **Resend** (email) | Signup/reset codes, answer emails | **Free: 3,000 / month, max 100 / day**; Pro $20 / month for 50,000 | 100/day cap → answers queue to the next day |
| **UptimeRobot**, **Healthchecks.io** | Is the site up; did the backup, the restore test and the server's own check report | Free tier | Alerts go to Ahmed's email |
| **GitHub** | CI, images of the releases, approval of a release | Free for a public repository | The repository stays public, or images and approvals cost money |
| ffmpeg, Gotenberg, PostgreSQL | Transcoding, PDF, DB | Open source, $0 | — |

## 2. VPS options (checked 2026-12-22 on the official pages)

| Provider / plan | Specs | Price | Notes |
|---|---|---|---|
| **Contabo Cloud VPS 4** | 4 vCPU, 8 GB RAM, 100 GB SSD, 200 Mbit/s | **€5.76 / month** for the first 24 months, shown beside €6.40 | The page shows neither the price after 24 months nor a set-up fee; read both at the checkout. The plans "Cloud VPS 10" and "20" of the first draft are no longer sold |
| **Hostinger KVM 2** | 2 vCPU, 8 GB RAM, 100 GB NVMe | **$215.76** paid at once for 24 months ($8.99 / month) → **$14.99 / month** | Half the processors, all of it paid ahead |
| **Hetzner CX33, CPX22, CPX32** | see Hetzner | €8.99, €16.99–19.99, €30.49–35.99 / month before tax | All marked "currently unavailable" |

**Chosen [DECIDED 2026-12-23, 009 Q1], not bought yet:** **Contabo Cloud VPS 4** in a region in the EU, with encrypted nightly backups to R2. Move to a larger plan if transcoding queues get long (depends on `PRD.md OQ-3`).

## 3. Storage and traffic math

| Item | Assumption | Size | R2 cost / month |
|---|---|---|---|
| Audio | 1 hour at 64 kbps mono ≈ **29 MB** | 1,000 h ≈ 29 GB | ≈ **$0.30** (first 10 GB free) |
| R2 video (HLS 480p + 720p) | 1 hour ≈ **0.5–1 GB** | 100 h ≈ 50–100 GB | ≈ **$0.75–1.50** |
| R2 video | same | 1,000 h ≈ 0.5–1 TB | ≈ **$7.50–15** |
| Keeping originals | ≈ same order as the HLS output | ×2 of the video line | e.g. up to ≈ $30 for 1,000 h |
| HLS viewing (Class B reads) | 6 s segments ≈ 600 reads per viewer-hour | 10 M free ≈ **16,000 viewer-hours / month** | Beyond that ≈ $0.22 per 1,000 viewer-hours; Cloudflare cache hits reduce this further |
| YouTube-hosted video | — | — | **$0** |

## 4. Monthly scenarios

| Scenario | Server | R2 | Email | **≈ Total / month** |
|---|---|---|---|---|
| **A — Launch:** YouTube video + 1,000 h audio | Contabo Cloud VPS 4 (€5.76) | ≈ $0.30–0.35 | $0 | **≈ $7** |
| **B — Some R2 video:** A + 100 h R2 video | Contabo Cloud VPS 4 | ≈ $1–2.5 (≈ $2–4.5 with originals) | $0 | **≈ $8–11** |
| **C — Heavy R2 video:** A + 1,000 h R2 video | A larger plan (price to be read then) | ≈ $8–19 (up to ≈ $37 with originals) | $0–20 | **≈ $17–65** |

Plus the **domain ≈ $11 / year**.

## 5. Accounts checklist (who owns what — `PRD.md OQ-11`)

Recommendation [PROPOSAL]: one **project account** (e.g., a dedicated Gmail for the site) controlled by Ahmed, with the sheikh given access. 2FA on everything; credentials kept in a password manager.

- [ ] Domain `alshimy.com`: register on **Cloudflare** (available)
- [ ] Cloudflare account: DNS zone, R2 buckets (`alshimy-media` public + custom domain `media.alshimy.com`; `alshimy-private`; `alshimy-backups` with its own key), Turnstile site key, Email Routing
- [ ] VPS provider account + SSH keys + firewall (443 and SSH only; SSH with keys. Port 80 stays closed: Cloudflare redirects before it reaches the server)
- [ ] Google Cloud project → **YouTube Data API v3** key (restricted to that API and to the server IP); the link of the sheikh's channel in the site settings (`/@name` or `/channel/…`; nobody has to look up its ID); lives set to allow embedding
- [ ] Telegram: create the bot via **@BotFather** (choose a username, e.g. an available `@AlShimy…Bot`), set the webhook, keep the token secret
- [ ] Resend account + verify `alshimy.com` (SPF, DKIM, DMARC records)
- [ ] UptimeRobot and Healthchecks.io, both with alerts to Ahmed's email
- [ ] GitHub: new repo forked from Gradex; the environment `production` with Ahmed's approval
- [ ] Assets to collect: logo, sheikh's **electronic signature** (transparent PNG), certificate + ijazah template backgrounds, biography text, the Ask-page intro text from the sheikh

The steps in their order are in `specs/009-deployment/owner-checklist.md`.

## 6. One-time costs

- The domain: purchase price if available, or acquisition cost from the current owner (unknown).
- Design: Canva (existing) → $0.
- Content migration (YouTube imports + bulk audio upload): admin time only.

## 7. Price sources (checked 2026-12-18; the ones of 009 on 2026-12-22)

- Contabo VPS — https://contabo.com/en/vps/
- Cloudflare's `.com` price — https://www.cheapest.domains/registrars/cloudflare , https://costgoat.com/pricing/cloudflare-domains
- Turnstile plans — https://developers.cloudflare.com/turnstile/plans/
- UptimeRobot, Healthchecks.io — https://uptimerobot.com/pricing/ , https://healthchecks.io/pricing/
- GitHub Packages — https://docs.github.com/en/billing/concepts/product-billing/github-packages

- Cloudflare R2 pricing — https://developers.cloudflare.com/r2/pricing
- YouTube Data API quota costs — https://developers.google.com/youtube/v3/determine_quota_cost
- Hetzner 2026 prices and availability — https://www.bitdoze.com/hetzner-cloud-cost-optimized-plans/
- Hostinger VPS — https://www.hostinger.com/vps-hosting.md
- Resend free limits — https://resend.com/docs/knowledge-base/resend-sending-limits
- Resend Pro price — https://wpmailsmtp.com/resend-review/
- .com prices — https://costgoat.com/compare/domains , https://theguidex.com/domain-registrars
- `alshemy.com` registration record (RDAP — shows it's taken) — https://rdap.verisign.com/com/v1/domain/alshemy.com
