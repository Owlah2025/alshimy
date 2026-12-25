# HTTP API: what 005 adds, changes and removes

Base path `/api/v1`. JSON; errors as problem+json. Every new route goes into the frozen list of
[001](../../001-foundation-shell/contracts/http-api.md) and the permission sweep in the same commit; every removed one
leaves both in the same commit.

## Admin: upload of a film

Under `/admin`, capability `CONTENT_MANAGEMENT`, with the kept rules of 002: origin, CSRF, audit, no storing. A student gets
403 `ROLE_LACKS_CAPABILITY`, a signed-out caller 401.

| Method and path | Change |
|---|---|
| `POST /admin/uploads` | `kind` also `VIDEO`, then with `item_id`; other kinds with `item_id` → 422. Answers as today, and the lesson's `pending_video_asset_id` is set in the same transaction. A film that was on its way to this lesson is retired and its upload ended, whoever began it |
| `POST /admin/uploads/:id/multipart/parts/:partNumber` | unchanged; writes `last_part_at` |
| `POST /admin/uploads/:id/multipart/completions` | unchanged. A second press with the same event answers the same, also when the first answer was lost |
| `GET /admin/uploads/:id` | for a film: `status`, `error`, `retryable`, `filename`, and *progress* below. `ready` only when the film is `READY` |
| `POST /admin/uploads/:id/retry` | for a film: 202 at once, on the proof of its first check and without a new one; the worker compares the SHA-256 of the stored original while it reads it (data-model.md). 409 when it cannot help. Needs `ADMIN_OPERATIONS`, as today |
| `DELETE /admin/items/:id/video-upload/:assetID` | new. Removes the film on its way in any state: ends the upload, stops the preparing, empties the lesson's field. 204, also the second time; 409 `EDIT_CONFLICT` when the lesson already waits for another one |
| `POST /admin/items/:id/video-upload/:assetID/acceptance` | new. Puts a ready film without sound into a published or hidden lesson (FR-019). 200 with the *item*, also the second time; 409 `EDIT_CONFLICT` when the lesson waits for another film; 409 `unsupported-state-transition` when this one is not ready |
| `GET /admin/video-uploads` | new. All films on their way, the oldest first: `{data: [{item_id, series_id\|null, series_title\|null, number\|null, title, upload: *upload*}]}`, as every other list. One request for the tables and an open lesson. The page asks it by itself every 10 seconds, so it goes into `auth.AskedByItself`: it does not keep the session of an abandoned page alive |
| `POST /admin/uploads/:id/retry-enhancements` | **removed**. 002 kept it "for spec 005"; with one step there are no later levels (research R3) |

```text
upload    {asset_id, filename, size_bytes, status, percent|null, before|null, reason|null, retryable, mine, resume|null, url|null}
status    uploading | stopped | checking | waiting | preparing | no_sound | failed
resume    {client_request_id, expires_at}          only for the admin who began it, while the upload is open
```

- `percent` only for `preparing`. How much of an upload arrived is known in the browser that sends it.
- `before` only for `waiting`: how many films are prepared first.
- `mine` is false for an upload of another admin: they can remove it, not continue it.
- `no_sound`: the film is ready, has no sound at all, and its lesson was published once, whatever it is now, so an admin is asked. Only
  then `url` has the address of the film, so that somebody can watch it before saying yes.
- Otherwise no address, and never a storage key or an internal state, is in *upload*. A film in its lesson has its address
  in `own_video`.

## Admin: lessons and items

| What | Change |
|---|---|
| *item* | gains `sound: "file"\|"video"\|null`; `own_video`: `null` or `{asset_id, filename, size_bytes, duration_sec, url, sound_url: url\|null, levels: ["720", "480"], original_deleted_on: date\|null, original_goes_on: date\|null}`. Both addresses are public files, as `url` of a file by hand is today; with them an admin can watch a film before it is published (Q7); `video_upload`: *upload* or `null`; `previous_youtube_url` or `null` |
| rows of `GET /admin/series/:id` and `GET /admin/items` | whole *items*, as today, with the same four fields, because the lesson panel of the series page has no other source |
| `PATCH /admin/items/:id` | `video_source: "youtube"` with a link, or `"none"`, for a lesson with our film: retires it. The request then has to name the film it takes away, `own_video_asset_id`; without it, or with another one, 409 `EDIT_CONFLICT`. So a form that was opened before the film arrived cannot delete it unseen (FR-022). `"r2"` is accepted only when the lesson has a film already; otherwise 422 `#/video_source`, `OWN_VIDEO_NOT_READY` instead of `VIDEO_SOURCE_NOT_AVAILABLE`. The page never sends it (ui-routes.md) |
| `POST /admin/items/:id/state` | unchanged: 422 `NO_PLAYABLE_MEDIA` while the only medium is on its way |
| `POST /admin/items/:id/video-review` | 422 for a lesson with our film |
| `POST /admin/youtube/playlist-previews` | `used_in` also finds a lesson that had this link before |

### Problems

| Status | `code` | When |
|---|---|---|
| 422 | `FILE_TOO_LARGE`, `FILE_TYPE_NOT_ALLOWED` | over 4 GB; not `video/mp4` or `video/quicktime` |
| 422 | `VALIDATION_FAILED`, `#/item_id` with `REQUIRED` or `UNKNOWN_REFERENCE` | no lesson, or one that is deleted |
| 409 | `EDIT_CONFLICT`, as for a lesson that somebody else changed | another film took its place |
| 409 | `unsupported-state-transition`, as today | trying again cannot help, or the original is gone |

**Reasons** in `upload.reason`: `UPLOAD_EXPIRED`, `NOT_A_VIDEO`, `BYTES_DIFFER`, `FORMAT`, `NO_PICTURE`, `SOUND`, `TOO_LONG`,
`TOO_BIG`, `TOO_SLOW`, `INTERRUPTED`, `STORAGE`, `STALLED`, `FAILED`. The words are in [ui-routes.md](ui-routes.md). Which
stored reason becomes which, and when trying again can help, is in [data-model.md](../data-model.md); the page asks only
`retryable`.

## Public

| Where | Change |
|---|---|
| *item* of `GET /series/:slug/lessons/:number`, `GET /lectures/:slug` | `video` also `{source: "own", url, levels: [{lines: 720, url}, {lines: 480, url}], duration_sec, sound_is_from_video: bool}` |
| `audio` everywhere, `GET /items/:id/playback` | the lesson's file, or the sound of our film: same shape. The second answer also says `sound_is_from_video: bool`, because the small player offers a place without the lesson page (research R12) |
| `has_video`, `has_audio`, `duration_sec` | count our film and its sound |

- `video.duration_sec` is the length of the film. The *item*'s own `duration_sec` is the length of the file by hand when
  there is one, so the video panel and the data for search engines take the first.
- `url` is the address of `master.m3u8`, a public file. `levels` has only the levels that exist, the higher first; an iPhone
  needs their addresses (research R12).
- Nothing says that a film is on its way, that a lesson had a YouTube link before, or whether an original exists.
- `Cache-Control: no-store`, no cookie read, as in 003. The visibility sweep of 003 gets: a draft, a hidden and a deleted
  lesson with our film, and a published lesson with a film on its way.

## Clean-up of routes that nobody uses

`POST /admin/uploads/:id/out-of-band-scan-evidence` and `/admin/uploads/catalogue-loads` stay as they are. They belong to a
site without ordinary upload, are switched off here by its mode, and guard what may become public. Taking them out is not
part of video (see plan, "kept for now").
