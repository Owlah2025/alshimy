# YouTube: calls, failures, settings, the fake

## Calls

Base address `https://www.googleapis.com/youtube/v3`. `GET`, header `X-Goog-Api-Key`, `maxResults=50`, `hl` never sent. One
unit each.

| Call | Parameters | Used by |
|---|---|---|
| `playlists` | `part=snippet,contentDetails&id=` | preview, import: name, channel, number of entries |
| `playlistItems` | `part=snippet,contentDetails,status&playlistId=&pageToken=` | preview, import, sync; live with `maxResults=40` and `part=contentDetails` |
| `videos` | `part=snippet,contentDetails,status,liveStreamingDetails&id=` (up to 50) | details, daily check, live, check in the lesson panel |
| `channels` | `part=snippet,contentDetails` and one of `id=`, `forHandle=`, `forUsername=` | which channel |

What is read: `videoPublishedAt`, `videoId`, `position`; title, description, `publishedAt`, `channelId`, `channelTitle`,
`liveBroadcastContent`; `duration`; `privacyStatus`, `embeddable`, `uploadStatus`; `actualStartTime`, `actualEndTime`,
`scheduledStartTime`, `concurrentViewers`; `relatedPlaylists.uploads`. Everything else is left out with `fields`.

An answer is refused as `unavailable` when it is over 4 MB, not JSON, or has an id that is not an id. Text from YouTube is
untrusted: it is stored as text, limited to the lengths of the database, and shown escaped like an admin's text.

## Failures

| Outcome | From | Sync, daily check | Live | Admin's request |
|---|---|---|---|---|
| `not_found` | 404 | `playlist_gone`; nothing is hidden | channel: `channel_not_found` | «القائمة دي خاصة أو مش موجودة» |
| `quota` | 403 `quotaExceeded` | stop until the next Pacific day | every 15 minutes | 503 `YOUTUBE_LIMIT_REACHED` |
| `slow_down` | 403 `rateLimitExceeded`, 429 | next turn | next turn | 503 `YOUTUBE_UNAVAILABLE` |
| `key_refused` | 400 `API_KEY_INVALID`, other 403 | error in the log once an hour | the same | 503 `YOUTUBE_NOT_CONNECTED` |
| `refused` | other 4xx | error in the log | the same | 503 `YOUTUBE_UNAVAILABLE` |
| `unavailable` | network, time, 5xx | next turn | next turn | 503 `YOUTUBE_UNAVAILABLE` |

The log has the outcome, the call's name and the HTTP code. Never the address, the header or the answer.

## Settings

| Name | Default | Rule |
|---|---|---|
| `YOUTUBE_API_KEY` | empty | `config.Secret`, for `api` and `worker`. Empty is allowed everywhere: "not connected" |
| `YOUTUBE_API_BASE_URL` | Google's address | production refuses to start with another one |
| `LIVE_CHECK_INTERVAL` | `90s` | 60 s to 120 s; shorter only in development |
| `SYNC_INTERVAL` | `30m` | 10 min to 60 min; shorter only in development |

They go into `internal/config`, `backend/.env.example`, `docker-compose.yml`, `e2e-infrastructure.ts` and CI. In 009's files:
`YOUTUBE_API_KEY` in `providers.env.example`, and in `compose.yaml` as a value that may be missing; the two intervals in
`app.env.example`.

One line in the allowlist of `scripts/expose-guard.sh`: `internal/youtube/client.go`, "puts the key into the request header".

## The fake

`youtubetest.New()` returns a server with an empty channel. `cmd/youtube-fixture` starts the same one on a port given by
`-listen`, on `127.0.0.1` only, and refuses `APP_ENV=production`.

It answers the four calls above with the real shapes, counts units, accepts any key that is not empty, and answers
`API_KEY_INVALID` for the key `refused`.

`POST /_control` with one JSON object, answered with 204:

| `do` | Effect |
|---|---|
| `reset` | the start set below |
| `clear` | nothing but the channel |
| `create_playlist`, `set_playlist`, `delete_playlist` | a playlist with a title, a channel, and `private` or not |
| `add`, `remove`, `move` | a video in a playlist, at a place |
| `set` | fields of a video: title, description, privacy, embeddable, upload status, length, publication time |
| `delete` | the video is gone everywhere, its entry stays in the playlist without a publication time |
| `start_live`, `end_live`, `schedule_live`, `premiere` | a stream on the channel, with a number of viewers |
| `fail` | the next `calls` calls, or all until `reset` or `work`, with `as`: `quota`, `rate`, `500`, `timeout`, `half` (the second page fails), `empty` |

`GET /_control` returns the calls it got, without the key, and the units.

**Start set**: a channel; the playlist `main` of 26 videos, number 7 private and number 19 not embeddable, as the artboard's
"26 فيديو · هيتستورد 24"; a playlist of 3 with the newest first; one of another channel. Titles are «درس تجريبي 1» and so on.
