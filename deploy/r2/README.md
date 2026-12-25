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
| `lifecycle-backups.json` | `alshimy-backups` | **Object lifecycle rules**: one rule for each line of the table below | old copies go by themselves |
| `locks-backups.json` | `alshimy-backups` | **Bucket lock rules**: one rule for each line of the table below | nobody can delete or replace a copy before its time, not even with the server's key |

The dashboard has fields for the last two and no place to paste a file:

| Prefix | Lifecycle: delete after | Lock: keep for |
|---|---|---|
| `daily/` | 15 days | 14 days |
| `weekly/` | 57 days | 56 days |
| `releases/` | 30 days | 14 days |

**The locks come last**, after the first backup and restore have worked (T073): what is locked cannot be cleaned up.

`alshimy-media` needs no rule for sound, PDFs and pictures. Its files are public, its address is `media.alshimy.com`, and the
worker clears Cloudflare's copies when a file is deleted. **Films need two rules**, one for other sites here and one for the
cache at Cloudflare, before the first film goes online. They come with 005 (T053, T061), and until then this folder has no file
for them.
