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
| 6 | ffprobe: what is in it, in two looks | | 60 seconds together |
| 7 | ffmpeg, one run: both levels, sound | | 10 minutes without progress |
| 8 | Look at the result: every piece that a list names is there and not empty, lists are closed; the length of each list differs from the **later end of the two streams** of the original by at most 2 seconds or 1%, **the smaller of the two counts** (never less than 0.2 seconds, see below). When the file has sound, `sound.mp3` is there, and its length is measured the same way against the **end of the sound stream** it was made from. Ends are counted from the film's second 0 (below) | | a missing piece is `TRANSCODE_FAILED`, a wrong length `VIDEO_FORMAT`: the file was cut or lies; missing sound or sound of a wrong length `VIDEO_SOUND` |
| 9 | Store the pieces, four at a time; then the lists of the levels; then the sound; `master.m3u8` last | public storage | 3 tries for a file |
| 10 | One transaction: evidence, levels, addresses, length, `READY` | database | — |
| 11 | Delete what earlier tries of this film left: every folder under `media/{version}/hls/` but the one that `public_key` names | public storage, Cloudflare | a failure is logged and changes nothing about the film; the hourly run does it again for every film that became ready in the last 24 hours |
| 12 | Within 5 seconds the lesson gets its film. A film without any sound track waits for an admin while the lesson is published (FR-019) | loop of `internal/content` | — |

Steps 4 to 10 together: 12 hours. The job itself, its context and the processor get no shorter limit from elsewhere: today
`MEDIA_PROCESSING_TIMEOUT` (15 minutes) stands in the job's options, in the worker and in the processor.

**The smallest difference that counts** is 0.2 seconds, because sound comes in whole blocks: MP3s made from films of 1.5 and
3 seconds were 0.036 and 0.048 seconds longer than their film (tried), which is more than 1% of them. This matters only
below 20 seconds, so for films of the tests. From 200 seconds on it is always 2 seconds: a film of four hours may lose 2
seconds and not 2.4 minutes. Each has its own end, because with the length of the whole file a good film
would be refused whose sound goes on for 4 seconds after the picture (tried). A level is made as long as the later end, so
it is measured against that one; the MP3 against the end of the sound.

**Second 0** of the film is where ffmpeg begins to count: the smallest start of all picture and sound streams in the file,
also of those that are left out; subtitles and timecodes do not count (tried). The end of a stream is its start + its length
− second 0; the first look gives all of these numbers. A stream without a start counts as starting at 0: a fragmented MP4
answers `N/A` for all of them, and the length that it gives is already the end (tried by the reviewer). A recording that was cut without encoding it anew shows why the
length alone is not enough: its sound begins at 0 and lasts 51 seconds, its picture begins at the next key picture, at 7
seconds, and lasts 44; the list is 51 seconds long (tried). And a file whose streams all begin at 5 seconds gives a list
without these 5 seconds (tried). A film without sound has nothing before its first picture: there the length of the picture
stream itself counts (tried).

**Why a try ended** is said by the one who ended it, never guessed from a stopped context: no progress is `VIDEO_STALLED` at
once; the limit is `PROCESS_TIMEOUT` at once; a removed film ends without a reason and without a new job; a lost claim
writes nothing; only the end of the worker leaves the claim to the recovery. Whatever ends a try deletes the scratch folder
and the folder of this try in the public storage. A clean-up that fails is written to the log. A worker that was killed
cleans up nothing. What is left goes in step 11, or with the film when it never becomes ready, because every try lies under
`media/{version}/`.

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
| no sound stream at all, or at least one that can be read | `VIDEO_SOUND` |

The first picture stream that is no cover, and the first sound stream that can be read: its kind is in the list of decoders
below, and its channels, its rate and its length are more than 0. Everything else in the file is left out.

**Sound is never lost without a word.** A film whose only sound is Opus, FLAC, µ-law or a kind that ffmpeg does not know is
refused, and does not count as a film without sound. Only a file with no sound stream at all goes on without sound.

**Two looks**, because one cannot tell them apart. With the list of decoders ffprobe gives up on the whole file as soon as
**one** stream is of another kind, also for a line of subtitles or the marks of chapters that a cutting program writes
(tried with the image's ffmpeg 6.1.2; the run itself only warns and goes on).

1. All streams with their kind, size, start, length, channels and rate, from the head of the file: `-nofind_stream_info`, no
   list of decoders. It decodes no picture and no sound, but it does open a decoder for each stream, which reads the
   stream's own header (tried; research R15). This look decides every rule of the table.
2. ffmpeg copies **one packet** of the chosen picture stream into a small **MOV** (`-c copy -frames:v 1`), with the list and
   without decoding, and ffprobe reads the kind of pixels and the colours there, with the list. One packet and not one
   second, because in a film whose picture begins late the first second has no picture. A MOV, because an MP4 cannot hold
   ProRes. Both tried.

## The run of ffmpeg

Values, not the exact line; the test compares the arguments.

```text
environment      PATH only; no other process of the container that has keys can be read by it (research R15)
priority         nice 10, 2 threads for the picture
reading          before -i: -protocol_whitelist file, -f mov, -max_pixels 8847360, -codec_whitelist with the exact names
                 h264,hevc,mpeg4,prores,aac,mp3float,ac3,eac3,alac,pcm_s16le,pcm_s16be,pcm_s24le,pcm_s24be,pcm_s32le,
                 pcm_s32be,pcm_f32le,pcm_f32be; -nostdin; the scratch folder is the working directory
                 a film with sound is opened twice, each time with all of this: for the picture and for the sound
picture          turn upright → make smaller (never larger) to fit 1280×720 → HDR to standard colours when needed →
                 10 to 30 pictures a second → yuv420p → split → make smaller to fit 854×480
720p             libx264, main, veryfast, crf 23, maxrate 1200k, bufsize 2400k
480p             libx264, main, veryfast, crf 23, maxrate 500k, bufsize 1000k
both             a key picture every 2 seconds, no extra ones at a change of scene, pieces of 6 seconds, list type "vod"
sound            before both: aresample=async=1:first_pts=0, so that second 0 of the sound is second 0 of the picture
sound in both    AAC, 1 channel, 48 kHz, 64k; left out only when the file has no sound stream at all
sound in pieces  it waits for its picture, however long (-max_interleave_delta 0)
two ends         the picture ends first: its last one stays until the sound ends (tpad), however short it was
                 the sound ends first: silence in the two levels until the picture ends (apad), nothing in the MP3
MP3              libmp3lame, 1 channel, 48 kHz, 64k; the same
taken off        all texts of the file, chapters, subtitles, data
end              the later end of the two chosen streams + 1%
```

The list of decoders knows no wildcards, and MP3 is called `mp3float` in it: `pcm_*` and `mp3` let nothing through (tried
with the image's ffmpeg). The whole line was tried once with an invented film. The line `sound` was tried apart: without it
the MP3 of a film whose sound begins after 3 seconds is 3 seconds ahead of its film, and «صوت فقط» would go on at the wrong
place.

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
