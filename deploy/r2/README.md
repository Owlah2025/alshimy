# The rules of the three buckets

The three buckets are made in T066. Each file here is the rule itself, so what the site needs can be read in one place and
compared with what the dashboard shows. The formats are Cloudflare's own, read on 2026-12-23
([CORS](https://developers.cloudflare.com/r2/buckets/cors/),
[lifecycle](https://developers.cloudflare.com/r2/buckets/object-lifecycles/),
[locks](https://developers.cloudflare.com/r2/buckets/bucket-locks/)).

In the dashboard: **R2 object storage** → the bucket → **Settings**.

| File | Bucket | Where in Settings | What it is for |
|---|---|---|---|
| `cors-private.json` | `alshimy-private` | **CORS Policy** → Add → tab JSON: paste the whole file | an admin's browser sends the parts of a file straight to this bucket, and no other site's page can |
| `cors-public.json` | `alshimy-media` | the same place | the site's page can read the pieces of a film. Without it a film plays on an iPhone and nowhere else |
| `lifecycle-backups.json` | `alshimy-backups` | **Object lifecycle rules**: one rule for each line of the table below | old copies go by themselves |
| `locks-backups.json` | `alshimy-backups` | **Bucket lock rules**: one rule for each line of the table below | nobody can delete or replace a copy before its time, not even with the server's key |

The dashboard has fields for the last two and no place to paste a file:

| Prefix | Lifecycle: delete after | Lock: keep for |
|---|---|---|
| `daily/` | 15 days | 14 days |
| `weekly/` | 57 days | 56 days |
| `releases/` | 30 days | 14 days |

**The locks come last**, after the first backup and restore have worked (T073): what is locked cannot be cleaned up.

The files of `alshimy-media` are public, their address is `media.alshimy.com`, and the worker clears Cloudflare's copies when a
file is deleted. Sound, PDFs and pictures need no rule. **Films need two, in this order, before the first film goes online**
(005, T061):

1. `cors-public.json`, as in the table above.
2. The rule for the cache, below. It is not a rule of the bucket, so it has no file here.

## The cache rule for films

Cloudflare keeps an MP3 or a picture by itself, but not the lists and pieces of a film (`.m3u8`, `.ts`). Without this rule films
play, and every piece is read from the storage each time.

In the dashboard: **alshimy.com** → **Caching** → **Cache Rules** → **Create rule**.

| Field | Value |
|---|---|
| Rule name | `media` |
| When incoming requests match | Custom filter expression: `(http.host eq "media.alshimy.com" and starts_with(http.request.uri.path, "/media/"))` |
| Cache eligibility | Eligible for cache |
| Edge TTL | Use cache-control header if present, use default Cloudflare caching behavior if not |
| Browser TTL | Respect origin |

Then **Deploy**. Cloudflare keeps a copy for the site's page and another for an iPhone, which sends no `Origin`, so one never
gets the answer of the other.

A copy that Cloudflare took before the first rule was there lacks the header that lets the page read it. **Caching** →
**Configuration** → **Purge Everything**, once, repairs that.

**To see that both work**, with the address of a published film (the list, `master.m3u8`), twice in a row:

```bash
curl -sI -H "Origin: https://alshimy.com" "<address>" | grep -iE "^(access-control-allow-origin|cf-cache-status):"
```

The answer is `access-control-allow-origin: https://alshimy.com`, and the second time `cf-cache-status: HIT`. The server asks for
the first of them every 15 minutes and says `media-rules` when it is missing.
