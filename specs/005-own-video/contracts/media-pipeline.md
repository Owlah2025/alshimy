# Contract: the way of a film

What the worker promises, for the tests and for whoever repairs it. Names of states are those of
[data-model.md](../data-model.md).

## Steps

| # | Step | Where | Limit |
|---|---|---|---|
| 1 | Check: size, first bytes, SHA-256 of the whole original | the second lane of the check for uploads, one film at a time; claim of 3 minutes, renewed every 30 seconds | 15 minutes a try, 3 tries, as today |
| 2 | Wait for its turn, in the order of data-model.md: a film that was cut off first | queue `video` of a second asynq server with one place | none |
| 3 | Look at the disk | before the claim | own size + 24 GB, else back to 2 |
| 4 | Claim: 3 minutes, renewed every 30 seconds; stops when the film was removed | database | — |
| 5 | Fetch the original into the scratch folder, comparing its SHA-256 with the checked one | storage | 3 tries, each going on from the byte that arrived, of the same stored object |
| 6 | ffprobe: what is in it | | 60 seconds |
| 7 | ffmpeg, one run: both levels, sound | | 10 minutes without progress |
| 8 | Look at the result: every piece that a list names is there and not empty, lists are closed; the length differs from the original by at most 2 seconds or 1% | | a missing piece is `TRANSCODE_FAILED`, a wrong length `VIDEO_FORMAT`: the file was cut or lies |
| 9 | Store the pieces, four at a time; then the lists of the levels; then the sound; `master.m3u8` last | public storage | 3 tries for a file |
| 10 | One transaction: evidence, levels, addresses, length, `READY` | database | — |
| 11 | Within 5 seconds the lesson gets its film | loop of `internal/content` | — |

Steps 4 to 10 together: 12 hours. The job itself, its context and the processor get no shorter limit from elsewhere: today
`MEDIA_PROCESSING_TIMEOUT` (15 minutes) stands in the job's options, in the worker and in the processor.

**Why a try ended** is said by the one who ended it, never guessed from a stopped context: no progress is `VIDEO_STALLED` at
once; the limit is `PROCESS_TIMEOUT` at once; a removed film ends without a reason and without a new job; a lost claim
writes nothing; only the end of the worker leaves the claim to the recovery. Whatever ends a try deletes the scratch folder
and the folder of this try in the public storage. A clean-up that fails is written to the log; the files go with the film,
because every try lies under `media/{version}/`.

**Progress**: 0–5 fetching and looking, 5–90 ffmpeg by the time in the film, 90–99 storing, 100 in the lesson. It never goes
back within a try.

## What ffprobe has to find

| Rule | Otherwise |
|---|---|
| MP4 or MOV, by the named reader | `VIDEO_FORMAT` |
| at most 32 streams | `VIDEO_FORMAT` |
| at least one real picture stream (a cover picture does not count) in H.264, H.265, MPEG-4 or ProRes | `VIDEO_NO_PICTURE` when there is only sound, else `VIDEO_FORMAT` |
| up to 4096 × 2160, either way round | `VIDEO_TOO_BIG` |
| longer than 1 second, up to 4 hours | `VIDEO_FORMAT`, `VIDEO_TOO_LONG` |

The first picture stream that is no cover, and the first sound stream that can be read. Everything else in the file is left out.

## The run of ffmpeg

Values, not the exact line; the test compares the arguments.

```text
environment      PATH only; no other process of the container that has keys can be read by it (research R15)
priority         nice 10, 2 threads for the picture
reading          before -i: -protocol_whitelist file, -f mov, -max_pixels 8847360, -codec_whitelist with the exact names
                 h264,hevc,mpeg4,prores,aac,mp3float,ac3,eac3,alac,pcm_s16le,pcm_s16be,pcm_s24le,pcm_s24be,pcm_s32le,
                 pcm_s32be,pcm_f32le,pcm_f32be; -nostdin; the scratch folder is the working directory
picture          turn upright → make smaller (never larger) to fit 1280×720 → HDR to standard colours when needed →
                 at most 30 pictures a second → yuv420p → split → make smaller to fit 854×480
720p             libx264, main, veryfast, crf 23, maxrate 1200k, bufsize 2400k
480p             libx264, main, veryfast, crf 23, maxrate 500k, bufsize 1000k
both             a key picture every 2 seconds, no extra ones at a change of scene, pieces of 6 seconds, list type "vod"
sound in both    AAC, 1 channel, 48 kHz, 64k; left out when there is none
MP3              libmp3lame, 1 channel, 48 kHz, 64k; left out when there is none
taken off        all texts of the file, chapters, subtitles, data
end              the length of the original + 1%
```

The list of decoders knows no wildcards, and MP3 is called `mp3float` in it: `pcm_*` and `mp3` let nothing through (tried
with the image's ffmpeg). The whole line was tried once with an invented film.

"Fit" means the box: an upright film of 1080 × 1920 becomes 406 × 720, and its row and its line in the list say so.

**Which levels**: 720p when the film fills that box in one direction (height ≥ 720 or width ≥ 1280), 480p when it fills the
smaller box. A film smaller than that gets one level called `480p` in its own size.

## `master.m3u8`

```text
#EXTM3U
#EXT-X-VERSION:3
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-STREAM-INF:BANDWIDTH=…,AVERAGE-BANDWIDTH=…,CODECS="avc1.…,mp4a.40.2",RESOLUTION=854x480,FRAME-RATE=30.000
480p/playlist.m3u8
#EXT-X-STREAM-INF:…RESOLUTION=1280x720,…
720p/playlist.m3u8
```

`BANDWIDTH` is the largest piece divided by its length, `AVERAGE-BANDWIDTH` all pieces divided by the length, both measured
from the files. Addresses are relative, so the folder works at any host.

## Headers of the public files

| File | `Content-Type` |
|---|---|
| `*.m3u8` | `application/vnd.apple.mpegurl` |
| `*.ts` | `video/mp2t` |
| `sound.mp3` | `audio/mpeg`, with the download name of 003 built from the lesson's title |

All: `Cache-Control: public, max-age=2592000, s-maxage=31536000, immutable`, as the other public files.

## Rules at Cloudflare

`deploy/r2/cors-public.json`, for `alshimy-media`:

```json
[
  {
    "AllowedOrigins": ["https://alshimy.com"],
    "AllowedMethods": ["GET", "HEAD"],
    "AllowedHeaders": ["range"],
    "ExposeHeaders": ["Content-Length", "Content-Range"],
    "MaxAgeSeconds": 86400
  }
]
```

One cache rule, name `media`: when the host is `media.alshimy.com` and the path begins with `/media/` → "Eligible for
cache", edge time and browser time "respect origin". The order matters: first the rule for other sites, then the cache rule,
then the first film. Copies that Cloudflare took before would lack the header; "Purge Everything" once repairs it.

## Clearing a folder

`POST …/zones/{zone}/purge_cache` with `{"prefixes": ["media.alshimy.com/media/{version}/"]}`, same key and same meaning of
success as for a file (009, edge.md). At most 5 requests a minute: the hourly run puts up to 100 films into one request.

## Lines in the log

One line for the end of each step with the id of the film, the step, how long it took, and the class of an error. Never an
address of the storage, a file name or a text of ffmpeg beyond 2,000 letters, as today.
