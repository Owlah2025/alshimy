# Data model: YouTube and Live

Migration `0004_youtube` (number to be checked in T001). It adds tables and columns, replaces one view, and changes one
value in existing rows. It runs in one transaction. `backend/internal/db/schema.go` moves with it (`AllTables`, the three
versions).

**Down and then up.** `cmd/migrate` refuses a down in production; by hand it is possible. The down loses what the playlists had.
An imported series keeps its playlist and whether its sync is on, and the up makes that sync due at once. Its first reading only
remembers what the playlist has and makes no lessons, because nobody knows any more which ones an admin had deleted. A video that
was added in between has to be added by its link.

## `series`: new columns

| Column | Type | Meaning |
|---|---|---|
| `sync_from_end` | boolean, default false | new videos are added at the start of the playlist (Q2) |
| `sync_next_at` | timestamptz, null | when the next sync is due; null without a playlist or with sync off |
| `sync_claim`, `sync_claim_until` | uuid, timestamptz, null | who is syncing now, and until when that is believed |
| `sync_failed_at` | timestamptz, null | first failure since the last good sync |
| `missing_held_at` | timestamptz, null | since when the brake holds: more than half of the lessons would be hidden (research R7). For every series, with or without a playlist |
| `sync_problem` | text, null | `playlist_gone`, `quota`, `unavailable`, `key_refused`, `too_long` |

`last_synced_at` (exists) is the last **good** sync. Rules in the database:

- unique index on `youtube_playlist_id` where it is set and `deleted_at` is null (FR-007)
- `sync_enabled` needs `youtube_playlist_id`; `sync_problem` is one of the list
- the playlist's id has 12 to 64 letters, digits, `-` or `_`

The columns of the sync and `missing_held_at` change without `version` and `updated_at`. `youtube_playlist_id` is written
once, by the import.

## `items`: three new columns, one changed value

| Column | Type | Meaning |
|---|---|---|
| `review_reason` | text, null | `video_gone`, `video_back`, `not_embeddable` (research R14) |
| `video_gone` | boolean, default false | the lesson has been hidden or marked because its video is gone. False again when the video is found or an admin gives it another one (research R7) |
| `hidden_by_check_at` | timestamptz, null | when the daily check last hid it by itself. One day of the check may hide three (research R7). Not set by the sync or by an admin's answer |

`UPDATE items SET locally_edited = true`: all of them were typed by an admin (A2). From here on:

| Who | `locally_edited` becomes |
|---|---|
| import or sync creates a lesson | `false` |
| an admin creates a lesson or a lecture | `true` |
| an admin saves another title, description, date or video | `true` |
| an admin changes the number, the state, the sound, the attachments | unchanged |

## `series_videos`: what a playlist has or had

One row for each video of an imported series. It answers "have we seen this one?", also years later (research R5).

| Column | Type | Meaning |
|---|---|---|
| `series_id` | uuid, → `series` on delete cascade | |
| `youtube_video_id` | text, 11 characters | primary key together with `series_id` |
| `handled` | boolean | true once a lesson was made from it, or the series had one with this video already; whatever happened to it later |
| `left_out` | text, null | `private`, `deleted`, `unlisted`, `not_embeddable`, `processing`, `live` |
| `title` | text, null | only for a video that is left out and has a title, for the admin's list. Emptied when the sync is turned off, and after 30 days without a good reading |
| `position` | integer | place in the playlist at the last complete reading |
| `missing_since` | timestamptz, null | first complete reading without it |
| `gone` | boolean, default false | missing in a second one |
| `chosen_by_admin` | boolean, default false | an admin gave a lesson this video after it had left the playlist, so its absence means nothing. False again when the playlist has it (research R7) |
| `created_at`, `read_at` | timestamptz | `read_at`: last complete reading that had it |

Exactly one of `handled` and `left_out` is set. A video that is twice in a playlist has one row, for its first place; "repeated"
exists only in the preview. The row does not name its lesson: which lessons use the video is looked up each time (research R5).
A row that was left out and disappears from the playlist is deleted; a
handled one stays as long as its series.

## `youtube_videos`: facts about the videos in use

| Column | Type | Meaning |
|---|---|---|
| `youtube_video_id` | text, primary key | |
| `duration_sec` | integer, null, > 0 | null while unknown, for a stream, and when gone |
| `embeddable` | boolean, null | null while unknown |
| `missing_since` | timestamptz, null | first check that did not find it |
| `gone` | boolean, default false | not found in a second one |
| `checked_at` | timestamptz, null | last check that got an answer |
| `check_next_at` | timestamptz | due time: now for a new row, a day later, an hour after a first miss, at once when another video of the same series is missing, six hours while the brake holds |

No foreign key: a lesson may get a video before anyone has asked about it. The loop first adds rows for videos that items not
deleted use and that have none, and deletes rows that no such item uses.

## View `public_items`

Same columns and order as in `0003`, one changed: `COALESCE(i.duration_sec, v.duration_sec) AS duration_sec`, with
`LEFT JOIN youtube_videos v ON v.youtube_video_id = i.youtube_video_id`. No other new column reaches the public code.

**Trap**: `UpdateItem` reads the lesson with `itemSQL`, and writes its `duration_sec` back. If that query returned the video's
length too, the first edit of a lesson would store it as the length of a sound file. So `itemSQL` stays as it is, and the
admin's answers get a field of their own, `video_duration_sec`.

## `youtube_live`: one row

| Column | Type | Meaning |
|---|---|---|
| `id` | smallint, always 1 | |
| `channel_link` | text, null | the link of the settings that `channel_id` was found with |
| `channel_id`, `channel_title`, `uploads_playlist_id` | text, null | |
| `channel_problem` | text, null | `no_link`, `link_not_understood`, `channel_not_found` |
| `channel_checked_at` | timestamptz, null | asked again after a day, or when the link differs |
| `waiting_video_ids` | text[], default `{}` | announced streams, at most 10, the nearest start first |
| `video_id`, `title`, `started_at` | null together | the stream that is on now |
| `viewers` | integer, null | only when YouTube says it |
| `embeddable` | boolean, null | |
| `checked_at` | timestamptz, null | last good check |
| `failed_at`, `problem` | timestamptz, text, null | first failure since then, and which |
| `check_next_at` | timestamptz | taken by one worker with one update |

## `live_overrides`: manual streams

| Column | Type | Meaning |
|---|---|---|
| `id` | uuid | |
| `platform` | text | `youtube`, `facebook`, `telegram`, `other` |
| `url` | text, `https://…`, up to 500 | |
| `youtube_video_id` | text, null | only for `youtube` |
| `show_as` | text | `player`, `card`; `card` for `telegram` and `other` |
| `title` | text, null, up to 200 | |
| `started_by`, `started_at` | → `accounts`, timestamptz | |
| `ends_at` | timestamptz | `started_at` + 6 hours |
| `stopped_by`, `stopped_at` | null | also set, without a name, when a later start finds it over |

Unique index on a constant where `stopped_at` is null: at most one. **On** means: not stopped and `ends_at` in the future.

## `promos`: announcements

| Column | Type | Meaning |
|---|---|---|
| `id`, `version`, `created_by`, `updated_by`, `created_at`, `updated_at` | | as in `schedule_entries` |
| `title` | text, 1–120 | |
| `subtitle` | text, up to 300, default empty | |
| `image_asset_id` | uuid, null, → `media_asset_versions` | kind IMAGE, owner kind `promo_image` |
| `link` | text, 1–500 | a path that begins with one `/`, or `https://…` |
| `button_label` | text, up to 30, default empty | empty shows «التفاصيل» (Q7) |
| `starts_on`, `ends_on` | date | in Cairo, both included; `ends_on >= starts_on` |

View `public_promos`: `id`, `title`, `subtitle`, `image_asset_id`, `link`, `button_label`, `starts_on`, `ends_on`,
`created_at`. The query adds the day.

## `youtube_usage`

`day` date (Pacific), primary key; `units` integer. Rows older than 60 days are deleted by the daily check.

## A lesson and its video

```text
                    new in the playlist
                            │ can be imported?
              no ┌──────────┴──────────┐ yes
                 ▼                     ▼
             left out ──later──► lesson, published ◄──────────────┐
                                       │ missing twice             │ admin: «انشره تاني»
                                       ▼                           │ or «انشره كده»
                          hidden, removed_from_youtube ────────────┤
                             review: video_gone                    │ admin: «خليه صوت بس وانشره»
                                       │ found again               │ (video removed from the lesson)
                                       ▼                           │
                          hidden, review: video_back ──────────────┘
                                       │ admin: «سيبه مخفي»
                                       ▼
                               hidden, manual: the sync never touches its state again
```

A draft gets the same marks and stays a draft. A lesson hidden by hand gets none.

## What the public page shows

```text
manual stream on? ── yes ─► live (from live_overrides)
      │ no
stream in youtube_live, and checked_at younger than 5 minutes? ── yes ─► live
      │ no
announcement for today? ── yes ─► promo
      │ no
newest ongoing series with a lesson (003) ─► series, else none
```

## Audit events (module content)

| Action | Actor | On |
|---|---|---|
| `SERIES_IMPORTED`, `LESSON_CREATED` | the admin | series, lesson |
| `SERIES_SYNC_CHANGED` (on, off, from the end) | the admin | series |
| `SERIES_SYNCED` (only when something changed, with numbers) | `SYSTEM`, `youtube-sync`; or the admin who pressed | series |
| `LESSON_CREATED`, `LESSON_HIDDEN`, `LESSON_UPDATED`, `ITEM_HIDDEN`, `ITEM_UPDATED` | `SYSTEM`, `youtube-sync` | lesson, item |
| `LESSON_VIDEO_REVIEWED` with the choice | the admin | lesson, item |
| `SERIES_MISSING_CONFIRMED` with the number | the admin | series |
| `LIVE_STARTED`, `LIVE_STOPPED` | the admin | manual stream |
| `PROMO_CREATED`, `PROMO_UPDATED`, `PROMO_DELETED` | the admin | announcement |

A detected stream is not an audit event: nobody acted, and it would fill the log. The log file gets one line at its start and
one at its end.
