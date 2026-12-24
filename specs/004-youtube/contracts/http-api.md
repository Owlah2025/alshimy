# HTTP API: what 004 adds

Base path `/api/v1`. JSON; errors as problem+json. Every new route goes into the frozen list of
[001](../../001-foundation-shell/contracts/http-api.md), the permission sweep, and, when it is public, the visibility sweep of
003, in the same commit.

## Public

| Method and path | Answer |
|---|---|
| `GET /live` | `{live: *live* \| null}` |
| `GET /home` | as in 003, plus `live: *live* \| null`; `hero` may now be `{kind: "promo", …}` |

```text
live   {id, platform: "youtube"|"facebook"|"telegram"|"other",
        show_as: "player"|"card",
        youtube_id|null, embed_url|null, url,
        title|null, started_at, viewers|null}
hero   {kind: "promo", title, subtitle, image_url|null, link, button_label}
       | {kind: "series", …} | {kind: "none"}                                     -- unchanged
```

- 003's contract expected `live` as a third kind of `hero`. It is a field beside it, because an open page has to go back to
  the other hero when the stream ends (research R9).
- `id` changes when it is another stream, and stays while only the numbers change. It is a hash, no database id.
- `embed_url` is only there for Facebook as a player. The server builds it; the browser never builds an address from `url`.
- `url` is where the button goes: the stream at its platform.
- `Cache-Control: no-store`, no cookie read, no session. Nothing says who started a stream, whether it was found or put there
  by hand, or that an announcement is planned.
- Both read only the database. When `youtube_live.checked_at` is older than five minutes, a found stream is not returned.

## Admin: YouTube

Under `/admin`, capability `CONTENT_MANAGEMENT`, with the kept rules of 002: origin, CSRF, audit, `If-Match` where a version
is named. A student gets 403 `ROLE_LACKS_CAPABILITY`, a signed-out caller 401.

| Method and path | Purpose |
|---|---|
| `POST /admin/youtube/playlist-previews` | `{url}` → 200 *preview*. Stores nothing |
| `POST /admin/youtube/series-imports` | *import* → 201 `{series, imported, left_out, without_description: [number]}` |
| `POST /admin/youtube/video-checks` | `{url}` → 200 `{youtube_id, title, duration_sec, playable, reason\|null}` |
| `POST /admin/series/:id/sync` | → 200 `{added, hidden, updated, left_out}` |
| `POST /admin/series/:id/confirm-missing` | `{expected: number}` → 200 `{hidden}`. Any series, with or without a playlist |
| `GET /admin/youtube/missing` | → 200 `{limit, lessons: [{id, series_title\|null, number\|null, title}]}`, the question of the daily check about the whole site. Without a question `lessons` is empty |
| `POST /admin/youtube/confirm-missing` | `{expected: number}` → 200 `{hidden}` |
| `POST /admin/items/:id/video-review` | `{decision: "publish"\|"audio_only"\|"keep_hidden"}`, `If-Match` → 200 *item* |

```text
preview  {playlist_id, title, channel: {id, title, ours: true|false|null}, total, importable,
          newest_first: bool, existing_series: {id, title}|null,
          videos: [{youtube_id, position, number|null, title|null, recorded_at|null, duration_sec|null,
                    left_out: reason|null, other_channel: bool, used_in: {title, number|null}|null}]}
import   {playlist_id, from_end: bool, title, category_id, status, award_type, sync_enabled}
reason   private | deleted | unlisted | not_embeddable | processing | live | repeated
```

- `number` in the preview is counted in the playlist's order; the browser turns it round for "from the end".
- `ours` is null when the channel of the settings is not known.
- `video-checks` answers 200 also for a video that is not there (`playable: false`, `reason: "deleted"`).
- `confirm-missing` is the button after the brake (FR-016). It asks YouTube again first, and hides nothing when it gets no
  answer. `expected` is the number the admin saw; when more would be hidden → 409 `MISSING_CHANGED` with the new one. When the
  videos are back: `{hidden: 0}`. It uses the same claim as a sync, so 409 `SYNC_RUNNING` is possible.
- `youtube/confirm-missing` is the same button for the whole site (FR-018), with the same `expected` and `MISSING_CHANGED`. It
  takes no claim.
- **Limits** for one admin: previews, imports, syncs and confirmations together 20 a minute, video checks 60 a minute; 429
  `RATE_LIMITED`.

### Problems

| Status | `code` | When |
|---|---|---|
| 422 | `VALIDATION_FAILED`, `#/url` with `NOT_A_PLAYLIST`, `PERSONAL_PLAYLIST`, `NOT_A_YOUTUBE_VIDEO` | the link |
| 422 | `PLAYLIST_NOT_AVAILABLE` | private, deleted or unknown |
| 422 | `PLAYLIST_EMPTY`, `PLAYLIST_TOO_LONG` | nothing to import; more than 1,000 |
| 409 | `PLAYLIST_ALREADY_IMPORTED`, with `series_id` | also when a series is restored whose playlist was imported again |
| 409 | `SYNC_RUNNING` | someone or the worker is syncing this series |
| 409 | `MISSING_CHANGED`, with `count` | more lessons than the admin confirmed |
| 409 | `EDIT_CONFLICT` | as in 002 |
| 422 | `NO_PLAYABLE_MEDIA` | as in 002; `audio_only` for a lesson without sound |
| 503 | `YOUTUBE_NOT_CONNECTED`, `YOUTUBE_LIMIT_REACHED`, `YOUTUBE_UNAVAILABLE` | contracts/youtube.md |

### Changed answers of 002

- `GET /admin/series` rows gain `needs_review` (number of lessons), `missing_held` (true while the brake holds) and
  `sync_problem`.
- `GET /admin/series/:id` gains `missing`: `null`, or `{held_since, lessons: [{id, number, title}]}` while the brake holds, for
  every series.
- `GET /admin/series/:id` gains `youtube`: `null`, or `{playlist_url, sync_enabled, from_end, last_synced_at, next_sync_at,
  problem|null, left_out: [{youtube_id, title|null, reason}]}`.
- `PATCH /admin/series/:id` accepts `sync_enabled` and `sync_from_end` for an imported series, 422 for another one.
- Items gain `review_reason`, `video_duration_sec`, `follows_youtube` (the opposite of `locally_edited`).
- `POST /admin/items/:id/state`: a change of the state clears `review_reason`, as another video does in `PATCH`. «سيبه مخفي»
  is not this route, which does nothing for a lesson that is hidden already (A5).

## Admin: live and announcements

Capability `CONTENT_MANAGEMENT`.

| Method and path | Purpose |
|---|---|
| `GET /admin/live` | `{detection, manual\|null, shown: live\|null, usage: {units, limit: 10000, resets_at}}` |
| `POST /admin/live/manual` | `{platform, url, title?, show_as?}` → 201; 409 `LIVE_ALREADY_ON` with the one that is on |
| `POST /admin/live/manual/:id/stop` | 200; a second stop answers 200 too |
| `GET /admin/promos` | all, newest first, each with `when: "now"\|"later"\|"over"` and `shown: bool` |
| `POST /admin/promos`, `PATCH`, `DELETE /admin/promos/:id` | with `If-Match` for the last two |

```text
promo      {id, title, subtitle, image: file|null, link, button_label, starts_on, ends_on, when, shown, version}
body       {title, subtitle?, image_asset_id?: id|null, link, button_label?, starts_on, ends_on}
```

- A refused link of an announcement: 422, `#/link`, `NOT_A_PAGE_OR_HTTPS`. A last day before the first: `#/ends_on`,
  `BEFORE_START`.

```text
detection  {connected: bool, channel: {title}|null, channel_problem|null,
            state: "live"|"not_live"|"unknown", title|null, checked_at|null, problem|null}
manual     {id, platform, url, embed_url|null, show_as, title|null, started_by: name, started_at, ends_at}
```

- `state` is `unknown` when the last good check is older than five minutes.
- `POST /admin/live/manual` refuses a link that does not fit the platform: 422, `#/url`, `WRONG_PLATFORM`; and `show_as:
  "player"` where none exists: 422, `#/show_as`.
- The preview of a Facebook player before the start uses `POST /admin/live/previews` with the same body: it returns
  `embed_url` and `show_as`, and stores nothing. So one function builds the address in both places.
- `GET /admin/site-settings` gains `youtube_channel: {title}|null` and `youtube_channel_problem|null` for the line under the
  field (D11). They are read, not written.
- `GET /site-settings` gains `contact_email|null`, the `EMAIL_REPLY_TO` of the environment, for «الخصوصية» (FR-038).
