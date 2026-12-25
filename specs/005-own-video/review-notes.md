# Notes for the reviewer: 005 Our Own Video

Part A of [tasks.md](tasks.md) is built in four parts, each with a review of its own:

1. Setup and foundation (T001–T010)
2. Upload, preparing, the video gets into its lesson (T011–T032)
3. Player, sound only, back to YouTube, deleting (T033–T051)
4. Rules, rehearsal, pictures (T052–T057)

## Before any code

- **T001, the reviewer's note on PR #9.** The limit was there already, on the whole group (`youtube_handlers.go`). Now
  `TestYouTubeRoutesEndBeforeTheProxyDoes` reads the time that the service's own queries are given, on all three routes. Each
  case was seen failing once with its `answerInTime()` taken out, and only that case.
- **T002, `main` against `ea0ae06`.** `main` is `ea0ae06`, so A1 to A9, the parts table and its line counts hold as written. The
  next migration is `0005`. `items.video_asset_id` and the value `r2` are there and unused. Nothing had to be corrected.
- **The two open notes of the plan's third review** are in the documents: the question about a film without sound hangs on
  `published_at` and no longer on `state`, and a stream without a start counts as starting at 0.

## The new ffmpeg (T003)

The image moved from Alpine 3.22 with ffmpeg 6.1.2 to Alpine 3.24.4 with **ffmpeg 8.1.4**. `scripts/media-test.sh` runs the tests
of `internal/media` in the shipped image, in the job "Backend Integration". It refuses an ffmpeg older than 8.1 and a skipped
test. Both refusals were tried by their parts: a test that skips ends the program with 0 and its line is found; "6.1" sorts
before "8.1", and so does an empty version.

- **002 is unchanged**: all 216 tests of the package pass in the image, none skipped, among them the length of MP3s and the
  publishing of sound, PDFs and pictures.
- **The line of [media-pipeline.md](contracts/media-pipeline.md) works with 8.1.4 as with 6.1.2**, tried with invented films of 8
  seconds in the image, with the worker's 2 processors and 2 GB:

| Film | Result |
|---|---|
| 1080p | 1280×720 and 854×480, H.264 Main, `yuv420p`, 8 s; MP3 with one channel, 8 s |
| HDR (HLG, 10 bits, H.265) | `bt709`, 8 bits |
| 10 bits that do not say which colours | works without the conversion |
| stored lying, shown upright | 406×720 and 270×480 |
| 60 pictures a second | 30 |
| two sound tracks, the first one Opus | the second is taken; ffmpeg only says that Opus is not on the list |
| PCM in a MOV, MP3 in an MP4 | both work |
| a cover picture beside the film | left out; ffmpeg only says that PNG is not on the list |
| no sound | both levels, no MP3 |
| **4K, HDR, 20 s** | works; **917 MB** was the most memory, less than half of what the worker has |

  The memory is more than the 665 MB of research R15, which was measured for one level without HDR.
