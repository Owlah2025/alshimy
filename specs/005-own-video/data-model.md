# Data model: Our Own Video

Migration `0005_ownvideo` (number to be checked in T002). It adds columns, replaces four checks, one trigger function and
one view, and changes no existing row. It runs in one transaction. `backend/internal/db/schema.go` moves with it: a constant
whose name has letters only (`next-schema.Dockerfile` reads it), `APIRequiredSchemaVersion`, `MaxSchemaVersion`. No table is
added or dropped.

002's data model says that 005 needs no migration. That was meant for the value `r2`, and is true for it. It is not true for
a public film: the database refuses one today in four places.

**A release with a migration** means the maintenance page, a backup and the way of 009. Going back later means restoring the
backup. Films uploaded after the backup are then unknown to the database and stay in the storage; the runbook gets a
sentence about it (T029).

**Down**: refuses with a sentence when a lesson has a film of ours or one on its way, or when a `VIDEO` file has a public
address. Otherwise it drops the view and creates it again as `0004` left it (`CREATE OR REPLACE` cannot take a column away),
and only then restores the function, the checks and the columns. `cmd/migrate` refuses a down in production anyway.

## `items`: two new columns, one new check

| Column | Type | Meaning |
|---|---|---|
| `video_asset_id` | exists since `0002` | our film, ready. Used for the first time |
| `pending_video_asset_id` | uuid, null, → `media_asset_versions` | the film on its way (research R8). Set by the upload, emptied by the worker when it becomes the video, and by an admin who removes it |
| `previous_youtube_video_id` | text, null, 11 characters | the link the lesson had when our film took its place (research R10). Emptied whenever the lesson leaves `r2`, also for «بدون فيديو». When our film replaces our film it stays as it is |

- `items_own_video`: `(video_source = 'r2') = (video_asset_id IS NOT NULL)`.
- `previous_youtube_video_id` only together with `video_source = 'r2'`.
- `video_asset_id` and `pending_video_asset_id` are different files.
- `items_publish_needs_media` stays as it is: with the new check, "a source other than none" now always means a video that
  plays.

**The move of a ready film** writes `video_source`, `video_asset_id`, `previous_youtube_video_id`, and empties
`youtube_video_id` and `pending_video_asset_id`. It also does what an admin's choice of another video does today
(`followAdmin`), or the database refuses it for ever: `items_video_gone_needs_video` forbids an empty link while
`video_gone` is true.

| Column of 004 | After the move |
|---|---|
| `video_gone` | false |
| `review_reason` | empty: what was said about the YouTube video is over |
| `locally_edited` | true: the lesson does not follow YouTube any more (FR-023) |
| `state`, `hidden_reason` | unchanged. A lesson that the daily check hid stays hidden until an admin publishes it, like a draft (Q7) |

**A film without any sound track** is `READY` with an empty `sound_key`, and nothing else makes a film ready without sound.
The move leaves it in `pending_video_asset_id` unless the lesson was never published, which is `published_at IS NULL` and
not `state = 'draft'`: a lesson can go published → hidden → draft → published, and nobody would have been asked. It is read
in the same transaction, under the lock of the lesson, so publishing a draft in that moment cannot slip through. An admin's yes (`POST …/acceptance`,
http-api.md) does the same move at once, with the same lock and the same rules; no column remembers the question or the
answer. Hiding the lesson, by an admin or by the daily check, is no answer. On a hidden lesson the yes puts the film in, and
the lesson stays hidden.

Neither the move nor `pending_video_asset_id` changes `version`. The move sets `updated_at` of a published lesson, because
visitors see something new.

## `media_assets`

| Column or check | Change |
|---|---|
| `media_assets_visibility_by_kind` | `VIDEO` becomes `PUBLIC`, like sound, PDF and picture (`BR-C6`). `THUMBNAIL` stays `PRIVATE`, and nothing makes one any more. In the code the stored visibility gets a rule of its own: `AssetKind.Public()` also decides who goes through the publishing step, and a film does not |
| `original_deleted_at` | new, timestamptz, null. When the original of a ready film was deleted (FR-035). Only for `VIDEO` |

`owner_kind = 'item_video'`, `owner_id` = the lesson, from the first moment. No row of this kind can be attached with
`AttachTx`, which takes files without an owner; the worker's move checks the owner instead.

## `media_asset_versions`

| Column or check | Change |
|---|---|
| `public_key` | the check also allows `media/{uuid}/hls/{24 of 0-9a-f}/master.m3u8` |
| `sound_key` | new, text, null: `media/{uuid}/hls/{24 of 0-9a-f}/sound.mp3`, in the same folder as `public_key` |
| `sound_size_bytes` | new, bigint, null, > 0. Set exactly when `sound_key` is |
| `processing_stage` | also `CHECKING` (reading and looking at the original) and `STORING` |
| `last_failure_category` | also `VIDEO_FORMAT`, `VIDEO_TOO_LONG`, `VIDEO_TOO_BIG`, `VIDEO_NO_PICTURE`, `VIDEO_SOUND`, `VIDEO_STALLED`, `ORIGINAL_CHANGED` |

**The trigger**, everything else as in `0002`:

- trusted `VIDEO` files may be `video/mp4` or `video/quicktime`
- a `VIDEO` becomes `READY` only with `public_key`, whose folder begins with its own id, beside the evidence that is asked
  for today
- `sound_key` only for a `VIDEO`, and only in the update that makes it `READY`
- a retired file does not become `READY`
- `PROCESSING → PLAYABLE` is refused. The value stays in the type: removing a value from a type in PostgreSQL means building
  it anew for nothing

`video_renditions` stays as it is, with one row for each level: name, address of its list, real width and height, highest
measured bitrate. Its rows are written in the transaction that makes the film ready (research R3).

**When a film became ready** is `completed_at` of the row in `processing_attempts` that `successful_processing_attempt_id`
names. No new column: a `READY` row cannot be changed afterwards. The day of FR-035 and the date on the lesson are reckoned
from it.

`trusted_duration_ms` is the length of a film. `duration_sec` stays empty for it: in this table that is the length of an MP3.

## `upload_intents`

| Column | Type | Meaning |
|---|---|---|
| `last_part_at` | timestamptz, null | when an address for a part was last asked for. Older than 10 minutes means "stopped" for the other admins (FR-006) |

## View `public_items`

The same columns in the same order, one changed, one added at the end (a view can only grow at its end):

- `duration_sec`: `COALESCE(i.duration_sec, ((own.trusted_duration_ms + 500) / 1000)::integer, yt.duration_sec)`, the first
  for the sound by hand, the second for our film. Without `::integer` the column becomes `bigint` and PostgreSQL refuses the
  view
- `video_asset_id`

**Trap of 004, again**: `UpdateItem` writes back the `duration_sec` that `itemSQL` read. The length of our film must reach
the admin's answers as a field of its own, or the first edit stores it as the length of a sound file.

`db/public_schema_test.go` lists the columns. Nothing else that is new reaches the public code: not
`pending_video_asset_id`, no state, no original.

## States of a film

```text
 upload begins                                         lesson: pending_video_asset_id
      │
   UPLOADED ── parts ── put together ── checked: size, bytes, SHA-256 ──► VALIDATED ──its turn──► PROCESSING ──► READY
      │                                      │                              ▲   ▲                  │  │            │
  7 days, or                              refused                           │   └── stop of the ───┘  │            ▼
  removed                          (stays UPLOADED, with a reason)          │       worker, 3 tries     ▼      lesson: video_asset_id,
      ▼                                                                     └── «أعد المحاولة» ── PROCESS_FAILED   pending emptied
  parts deleted
```

`QUARANTINED` is on every way to `VALIDATED`, as the state machine asks, but only inside one transaction. Nobody ever sees
it. The states of scan mode (`SCANNING`, `SCAN_PASSED`) do not occur on this site. The end-to-end tests run in that mode
today and change to the site's (T013).

| State here | What the admin reads |
|---|---|
| `UPLOADED`, parts still missing, one asked for in the last 10 minutes | «بيترفع» |
| `UPLOADED`, parts still missing, none asked for | «الرفع واقف» |
| `UPLOADED`, `multipart_status` `COMPLETING` or `ASSEMBLED`, no refusal | «بنتأكد من الملف…» |
| `UPLOADED` with a refusal of the check | failed, with that reason |
| `UPLOADED`, 7 days over, or `ABORTED` by the clean-up afterwards | failed: `UPLOAD_EXPIRED`, another file. Today's code answers `UPLOAD_ABORTED` from the first clean-up on. A film that its lesson still waits for was not removed by anybody, so it can only have run out |
| `VALIDATED` | «مستني دوره», with how many are before it |
| `PROCESSING` | «بيتجهّز», with the percentage |
| `PROCESS_FAILED` | failed, with the reason, and whether trying again can help |
| `READY`, not yet in the lesson (at most 5 seconds) | as `PROCESSING` with 100 |
| `READY` without sound, and the lesson was published once | «الفيديو جاهز، بس مفيهوش صوت خالص.», until an admin answers |

`upload_status.go` decides in this order today, for all kinds; only the row with 10 minutes and the one with 7 days are new.

**The order, and "before it"**: films that are `PROCESSING`; then `VALIDATED` ones that were interrupted
(`processing_attempt_count` above zero); then the other `VALIDATED` ones, the one whose upload was checked first
(`upload_intents.completed_at`) first; all without the retired ones. The place never depends on a job: neither a job that is
given out again nor «أعد المحاولة» moves a film behind the others. The claim asks the same order: a film is claimed only
when it is the first that waits and fewer than `MEDIA_TRANSCODE_CONCURRENCY` films are `PROCESSING`, also when the claim of
one of those has run out. Otherwise its job goes back for a minute without losing a try. A film that waits for free disk
stays the first, and those behind it wait too. So a film that a release cut off is the next one, however many wait.

**A film that was removed** (`retired_at`) is not checked, claimed, given a new job, counted or moved into a lesson. Whoever
removes it while its upload is not finished also sets `multipart_status = 'ABORTING'` in the same transaction, without
asking whose upload it is: the next address for a part is refused, and the clean-up of today, every 5 minutes, deletes the
parts or the file that was put together of them.

## Which failures can be tried again

| Stored | In the answer (`reason`) | Again? |
|---|---|---|
| `WORKER_INTERRUPTED`, three times | `INTERRUPTED` | yes, with the stored original |
| `STORAGE_UNAVAILABLE`; `UNAVAILABLE`, when the check could not read it three times | `STORAGE` | yes |
| `VIDEO_STALLED` | `STALLED` | yes |
| `TRANSCODE_FAILED` | `FAILED` | yes |
| `CONTENT_TYPE_MISMATCH`: its first bytes are not those of a film. Today this is written only for bytes that belong to another known kind, and `INVALID_OBJECT` for unknown ones; for films it is written for both | `NOT_A_VIDEO` | no, only another file |
| `INVALID_OBJECT`, `ORIGINAL_CHANGED`: the file is not there, or its size or SHA-256 are not those that were announced or checked | `BYTES_DIFFER` | no |
| `VIDEO_FORMAT` (also a film that ends before its length says), `INVALID_MEDIA` | `FORMAT` | no |
| `VIDEO_NO_PICTURE`, `VIDEO_TOO_LONG`, `VIDEO_TOO_BIG` | `NO_PICTURE`, `TOO_LONG`, `TOO_BIG` | no |
| `VIDEO_SOUND`: the file has sound, but none that can be read, or the sound that was made from it is missing or has a wrong length (media-pipeline.md) | `SOUND` | no |
| `PROCESS_TIMEOUT`: 12 hours were not enough and will not be | `TOO_SLOW` | no |
| `UPLOAD_EXPIRED` | `UPLOAD_EXPIRED` | no |
| `CONFLICT` of the check, and any value that is not in this table | `FAILED` | no |

**Trying again** for a film writes no new proof; for sound, PDFs and pictures it reads the file and writes one, as today.
The counters go to zero and the film goes `PROCESS_FAILED → QUARANTINED → VALIDATED` on the proof of its first check, as the
recovery does, with a new job and the audit event. The worker compares the SHA-256 of what it fetches with that proof; a
film whose row has none is refused.

A failed film stays with its lesson until an admin tries again, chooses another file or removes it.

## When something is deleted

| What | When | What goes |
|---|---|---|
| An upload removed, or left for 7 days | the next clean-up, every 5 minutes, as today | its parts |
| A film that never became ready and was removed or replaced | the next hourly run (FR-034) | folder `media/{version}/`, Cloudflare's copies, original |
| What earlier tries of a film left | as soon as the film is ready, and again in the hourly runs of the next day (FR-034) | every folder under `media/{version}/hls/` but the one that `public_key` names |
| A ready film without sound to which an admin said no: «شيل» or another file | 30 days after `retired_at`, like every ready film | the same as for a replaced film |
| A ready film that was replaced, changed back to YouTube, or removed | 30 days after `retired_at` (FR-033) | the same |
| A film of a lesson deleted for good | 30 days after the lesson was deleted. `Purge` hands over `video_asset_id` and `pending_video_asset_id` too, and deletes the files in the same run, as today | the same |
| The original of a ready film | 30 days after it became ready (FR-035) | the private object only; `original_deleted_at` |

**The original of an upload that was never finished or was refused** has no identity in `storage_object_version`, only
`pending:…`. Its deletion is the one of the clean-up (`multipart_status = 'ABORTED'`), which asks the storage for the
identity itself; the deletion of films waits for that status and never sends `pending:…` to the storage.

A film is deleted only when no work has a living claim on it. `files_deleted_at` is written after all of it is confirmed.
`DeleteSeries` and `DeleteItem` empty `pending_video_asset_id` and retire that film: a lesson in the trash prepares nothing.
`video_asset_id` stays, so a restored lesson plays.

A film without an owner cannot exist, so `RetireUnattachedFiles` needs no change. `host-check.sh` counts `VIDEO` in
`files-not-cleared`, and films not ready but retired for more than 6 hours.

## Audit events

Existing: `ASSET_ATTACHED`, `LESSON_UPDATED`, `ITEM_UPDATED`. New, with the title and the size and never an address:

| Event | Who | When |
|---|---|---|
| `VIDEO_UPLOAD_STARTED` | admin | the upload names the lesson |
| `VIDEO_REMOVED` | admin | a film on its way is removed |
| `VIDEO_READY` | system, `own-video`, with the uploader's id in the details; for a film without sound on a lesson that was published once, the admin who said yes | the film becomes the lesson's video |
«أعد المحاولة» writes `MEDIA_PROCESSING_RETRIED`, as today.

## Settings

| Setting | Change |
|---|---|
| `MEDIA_TRANSCODE_CONCURRENCY` | default **1** instead of 2 (`ARCHITECTURE.md` §3). It becomes the number of films at a time |
| `MEDIA_FREE_DISK_BYTES` | new, default 24 GiB: what has to stay free beside a film's own size (FR-014). The development stack (`backend/docker-compose.yml`, `backend/.env.example`), CI and the rehearsal give 2 GiB, because their disks are not the server's. Below 1 GiB it is refused in production |
| `MEDIA_AUTO_ENHANCEMENT_RECOVERY_ENABLED` | removed with its code |
| `MEDIA_PROCESSING_TIMEOUT` | unchanged, 15 minutes; no longer for films |
| `MAX_UPLOAD_SIZE_BYTES` | unchanged, 5 GiB; films have their own limit of 4 GiB in the code, as the other kinds have |

The server's files get no new line. In `deploy_env_test.go` the list of defaults loses the removed name and gets the new one.
