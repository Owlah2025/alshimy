# Research: Our Own Video

Decisions behind [plan.md](plan.md). The code was read at `ea0ae06`. Facts about Cloudflare, Apple, ffmpeg and hls.js were
read on their official pages on 2026-12-24, unless a line says otherwise. **Measured** means run on 2026-12-24 as described
in R2. **Estimate** means a conclusion that nobody has tried.

## R1. What came from Gradex, and in which state

**Decision**: the pipeline that is in the repository is the base. Nothing is designed anew, and nothing is fetched from
Gradex except two pieces that 001 deleted (below).

- The fork was made from a Gradex version that already had the repairs of autumn 2026: R2 without version ids, continuing
  after a stop, Apple's own player on Apple devices.
- 002 uses the storage, parts, checks, outbox, queue and publishing for MP3, PDF and pictures. The half for video has run in
  tests only: the route for uploads refuses `VIDEO`, and no video exists in any database of this site.
- Gradex's player for students was deleted by 001 with the signed addresses it depended on. What is left, `hls-player.tsx`,
  is the small player of Gradex's review screen: no `playsinline`, quality, going on, or second try. No page uses it.

**Needed again from what 001 deleted**, read with `git show 1df8568:<path>`:

| What | Where it was | Why |
|---|---|---|
| `quality-state.ts` and its test, and the few lines that listen to hls.js's `MANIFEST_PARSED` and `LEVEL_SWITCHED` | `frontend/src/components/learning/` | quality choice, FR-026 |
| The idea of an upload that belongs to the panel and not to one form (`upload-manager.ts` and its provider), and the 60-second stall timer of `uploadFilePart` | `frontend/src/components/instructor/`, `frontend/src/lib/api/media-multipart.ts` | FR-002, FR-005. The client of 002 was written later and is kept; it gets these two abilities |

**Stays deleted** (`BR-C6`): signed playback addresses, playback sessions and leases, watermark, device limits,
`nodownload`, and the program that builds a list of levels for each viewer.

## R2. Levels and bitrates for a man who sits and speaks

**Decision** (Q3): two levels, both H.264 Main, preset `veryfast`, `-crf 23` with a ceiling, AAC with one channel at 64
kbps, at most 30 pictures a second, a key picture every 2 seconds, pieces of 6 seconds in MPEG-TS as today.

| Level | Picture | Ceiling of the picture | One hour at the ceiling | One hour, measured |
|---|---|---|---|---|
| 720p | 1280 × 720 | 1,200 kbps | 569 MB | 211 MB |
| 480p | 854 × 480 | 500 kbps | 254 MB | 122 MB |
| Sound (MP3, one channel, 64 kbps) | — | — | 29 MB | 29 MB |
| **Together** | | | **≈ 0.85 GB, 0.9 GB with the wrapping** | **≈ 0.36 GB** |

What the code has today, measured in the same way:

| Level today | Ceiling | One hour | Time for one hour |
|---|---|---|---|
| 1080p | 5,000 kbps | 1,648 MB | 42 min |
| 720p | 2,800 kbps | 398 MB | 22 min |
| 480p | 1,400 kbps | 210 MB | 16 min |
| 240p | 400 kbps | 103 MB | 12 min |
| Together, one after the other | | 2.4 GB | 92 min |

- **How it was measured**: ffmpeg 6.1.2 in the image of this repository, limited to 2 of 4 processors and 2 GB as
  `deploy/compose.yaml` limits the worker, on a laptop (Ryzen 5 5600H). The film was invented: 120 seconds, 1080p, 30
  pictures, H.264 at 10 Mbit/s, a figure that sways a little before a detailed background with noise. **It is not a lesson,
  and the laptop is not the server.** T062 repeats it with a real lesson on the real server.
- **Quality**: against the original at the same size, SSIM is 0.988 for the proposed 720p and 0.990 for Gradex's, which
  needs more than twice the bits. 480p has 0.989.
- `-crf` decides the size and the ceiling only cuts peaks. Gradex's `-b:v` beside it did nothing. A quiet picture ends far
  below the ceiling.
- `faster` and `fast` cost 15 to 35% more time and made files 10 to 40% larger, not smaller, at the same `-crf`. They stay out.
- **No 1080p**: at a ceiling of 2,500 kbps it would more than double the space and the time. A person who wants to see small
  writing is not this case.
- **Nothing below 480p**: Apple asks for a level of at most 192 kbit/s for mobile lines. The prototype says «بجودتين», and a
  line that cannot carry 0.6 Mbit/s is served by «صوت فقط» at a tenth of that.
- A film with fewer than 480 lines gets one level in its own size. A film with 480 to 719 lines gets one level, 480p. So
  "720p" always means 720 lines, except when the film lies on its side: then the level is the box it has to fit into.

**Not chosen**: H.265 or AV1 (many times the time on this server, and not every phone plays them); fMP4 pieces instead of TS
(no gain for two levels with sound inside, and it would change the kept checks).

## R3. One pass, and all or nothing

**Decision**: ffmpeg reads the film once and writes both levels and the MP3 in one run. The video becomes ready in one step,
when everything is stored.

| Way | Time for one hour, measured |
|---|---|
| 720p, then 480p | 39 min |
| Both in one run | **25 min** (24 in a second try) |
| Both in one run, 4K at 30 pictures, H.265 with 10 bits (as an iPhone films) | 75 min |
| The same with natural colours (R16) | 93 min |
| 4K at 60 pictures, with natural colours | 159 min |

- **Gradex's early playback goes.** There a film can be watched when its first level is ready (`PLAYABLE`), and the others
  follow. That makes sense for a student who waits. Here nobody waits, and it costs more than half of the code of the
  worker: four kinds of attempts, a scheduler for later levels, a tool for going back to an older schema. It also has faults
  that would hit us: a film stopped after its first level is reported "ready", can never be attached to a lesson, and does
  not go on by itself.
- With one step, a stop in the middle always means: start again from the beginning. For 25 to 60 minutes of work that is
  acceptable; it is not worth a second mechanism.
- `video_renditions` can only be added to. So its rows are written in the last transaction and not before: a row of an
  interrupted try would make every later try of the same film fail.

## R4. One film at a time, and nobody waits for it

**Decision**

- Films get a queue of their own, `video`, and **a second asynq server** in the same worker that serves only it, with
  `MEDIA_TRANSCODE_CONCURRENCY` places. Inside one server a queue has a weight and no limit. Sound, PDFs and pictures keep
  theirs with ten places. Today all share ten, and ten waiting films would stop every MP3.
- **The clock of a film starts when its work starts.** Today it starts when the job is taken from the queue: the second film
  of an evening would use up its time by waiting, and could end as "being prepared" for ever.
- **Limits**: 12 hours in all, and 10 minutes without progress (FR-013). They are constants beside the size limits, not
  settings. `MEDIA_PROCESSING_TIMEOUT` (15 minutes) stays for the other kinds. For films it has to go in four places, or
  every real lesson is cut after 15 minutes while the tests with short films stay green: the options of the job
  (`dispatcher.go:103`; left out, asynq takes 30 minutes), `worker.go:239` and `:1084`, and the processor. A test sets the
  setting to one second and prepares a film that takes longer. By the numbers of R3, 4K for longer than two to three hours
  does not fit into 12 hours here. It ends once, without «أعد المحاولة», and says to export it in 1080. 4 GB hold such a
  film only at a very low bitrate, so it will be rare.
- **Claim of 3 minutes, renewed every 30 seconds** by the running work, by the clock of the database as today. After a stop
  another start follows within 3 minutes, 30 seconds and the short wait that exists (5 or 30 seconds). Today the claim is as
  long as the time limit, so a release in the middle of a film would leave it lying for hours. `NewWorker` refuses a claim
  that is shorter than the limit; that rule stays for the work that nobody renews. The same renewal sees that the film was
  removed (`retired_at`) and stops the work.
- **Whoever stops the work says why** (`context.WithCancelCause`). Today a stopped context always means "the worker is
  shutting down", and nothing is written. A film without progress would silently start three times over and end as
  "interrupted", and a removed one would come back.
- **A film that was cut off goes first** (data-model.md, "The order"). Its old job comes while the dead worker's claim still
  lives and is dropped, and its new job would stand behind every waiting film: with 100 hours waiting, days instead of five
  minutes.
- **A removed film** is left out everywhere: in the check, the claim, the recovery, the search for lost work and the count
  of who is before.
- **A job that comes too early goes back**: when its film is not the first, or the disk has no room, the handler answers
  with an error of its own name. asynq takes it back for a minute (`RetryDelayFunc`) without counting a try (`IsFailure`).
  asynq calls the `ErrorHandler` for it all the same, and that writes a line at level ERROR: with 100 waiting films 144,000
  lines a day, which would push the real errors out of the log. So the second server writes nothing for this one error.
- **Lost work**: every 5 minutes the worker looks at the film that is the first, while nothing is being prepared and the
  disk has room for it. When its last job was given out more than 10 minutes ago, it gets a new one. Two jobs for one film
  do no harm: only one can claim it, and the place does not depend on them.
- **Three tries** stay (`MaxWorkAttempts`), also after a stop. After that the lesson says so, and «أعد المحاولة» gives three
  new ones.
- **Checking what arrived** (size, bytes, SHA-256) gets a second lane for films: reading 4 GB takes about three minutes at
  the server's 200 Mbit/s, and an MP3 must not wait for it. Its claim is short and renewed too; today a worker that is
  killed while it checks leaves the file lying for 16 minutes.
- **Trying again** goes on with the proof that the first check wrote, as the recovery does. Today it reads the whole file
  inside the request and writes a new proof; without the reading that proof would be a lie.
- **The SHA-256 of the original** is compared again when the film is fetched. Today the first preparing does not load the
  value, and an empty value lets everything through.
- **Priority**: the worker already may use only 2 of 4 processors. It also gets a quarter of the usual weight (`cpu_shares:
  256`), which counts only when everybody wants the processors at once, and ffmpeg runs with `nice 10` against the worker's
  own loops. `nice` alone does nothing between containers.

**Time on our server, estimate**: 25 minutes on the laptop become 50 to 75 minutes on rented processors, and about 10
minutes for reading the original twice and storing 1,200 files. One hour of film is ready after 1 to 1.5 hours. 100 hours
are 4 to 6 days, 1,000 hours 6 to 9 weeks, day and night.

**Releases**: a release stops the worker after 8 seconds and the film starts again, which costs one of its three tries.
`release.sh` says so before it goes on, and the runbook says how to look first. Waiting for the film is not possible: GitHub
stops a release after 30 minutes.

## R5. The disk

**Decision**: a film starts only when its own size plus 24 GB is free on the disk of the scratch folder; otherwise it waits,
and the server's check warns after a day.

- While it is prepared, one film needs its original (up to 4 GB) and the finished pieces (up to 0.9 GB an hour): at most 8
  GB for 4 hours, about 4.5 GB for an ordinary hour.
- `host-check.sh` warns below 10 GB free or above 80% used, which on this disk is below about 20 GB free; `release.sh`
  refuses below 10 GB. So 24 GB leaves room for the pieces (up to 4 GB) without a warning about an ordinary evening.
- The number is a setting (`MEDIA_FREE_DISK_BYTES`), only because CI, the rehearsal and a laptop have other disks: a film
  would wait there for ever, and nothing would say why.
- Scratch files live in `/tmp` of the worker, a volume that survives a release. A worker that was killed leaves up to 8 GB
  there, for ever. At its start the worker deletes its own leftovers, `alshimy-download-*` and `alshimy-media-hls-*`: only
  when the program really goes on as the worker, after `-check-config` and `-check-reachable` (R15) have ended, because both
  are started on the same volume while a worker is at work, the second every 10 seconds; and before either queue is served,
  because an MP3 that is being published uses the same names, and one that loses its file counts as broken for good.
- Nothing of a film stays on the server after it is ready.

## R6. Where the files of a film are

**Decision**: the worker writes the pieces straight into the public storage, under `media/{version}/hls/{24 letters}/`, and
names the address only when the film is ready.

```text
media/{version}/hls/{hash}/master.m3u8        written last
media/{version}/hls/{hash}/720p/playlist.m3u8, segment000.ts, …
media/{version}/hls/{hash}/480p/playlist.m3u8, segment000.ts, …
media/{version}/hls/{hash}/sound.mp3
```

- Today the same tree goes to the private storage, and no code serves it. A copy from there to the public storage would
  double the writes and the files.
- The folder has a random part, so nobody can guess it, and it is told to nobody before the film is ready. That is weaker
  than today's rule for MP3s ("nothing is public before it is ready"), and it is said here: files of an unfinished film can
  be read by someone who knows the address, and nobody does. A try that ends deletes its folder; a worker that is killed
  cannot. So as soon as the film is ready, every folder under `media/{version}/hls/` but its own is deleted, and what a film
  that never became ready left goes with it, because all tries lie under `media/{version}/`.
- The headers are those of the other public files: 30 days in browsers, a year at Cloudflare, never changed. So a folder is
  written once. Another film is another folder.
- `master.m3u8` gets what Apple asks for and Gradex left out: `CODECS`, `AVERAGE-BANDWIDTH`, `FRAME-RATE`, measured
  `BANDWIDTH`, the real size of the picture. 480p comes first, because Apple's player begins with the first line.
- `ARCHITECTURE.md` §6 proposed `video/{asset_id}/` and `audio/…`. The code writes and deletes only under `media/`, and one
  folder for each film is what makes deleting simple. The document changes (T004).
- `public_key` of the film is the address of `master.m3u8`. The levels follow from it.

## R7. Upload

What 002 built carries a file of 4 GB: 512 parts of 8 MB, three at once, only missing parts after a cut, a check of every
part. What has to change:

| Today | Why it does not do for a film | Decision |
|---|---|---|
| A part is given up after 5 minutes | below about 0.7 Mbit/s no part ever arrives; Gradex had this fault in use | 60 seconds without movement (R1) |
| After a lost answer to the last step, the client sends everything again | 4 GB twice | it asks for the state and goes on; the server already accepts the last step twice |
| Leaving the form stops the upload | hours | the upload belongs to the admin area: a provider in its layout, one film after the other, and the line of D18 |
| The file joins the lesson when it is ready **and** the form is saved | the form would have to stay open for hours | R8 |
| SHA-256 on the page's own thread: 54 to 59 MB a second measured, more than a minute for 4 GB | the page stutters | the same code in a Web Worker |
| The type is checked after the whole file arrived | hours for nothing | the browser reads the first bytes first; the server still decides |
| «إلغاء الرفع» stops only the browser | parts stay 7 days, and 20 unfinished ones block an admin | it tells the server, which ends the upload at once and deletes the parts within five minutes. The same when another film or the deletion of the lesson ends it |
| Asks every second; after 60 failures it says "failed" | a release looks like a broken film | every 10 seconds for films, and no verdict without an answer |
| `AbortSignal.any` | iPhones before iOS 17.4 | a few lines of our own |

- **Limits**: 4 GB (`4 × 1024³` bytes) as a constant like those of the other kinds. The way it is built carries up to about
  7.7 GB: beyond that the list of parts is larger than the 64 KB that the last request may have. Tests go to the limit of
  512 parts.
- **Seven days**: an unfinished upload can go on for 7 days. R2 deletes unfinished parts after the same time by itself.
- **The same admin** must go on, also on another computer. Another admin can remove the upload and begin their own.
- **After 12 hours** the admin's session ends whatever they do. The parts stay, and after signing in the same file goes on.
- At 5 Mbit/s of upload, 4 GB (`4 × 1024³` bytes) take about 1 hour 55 minutes. A locked phone stops an upload; the owner's
  list says so.

## R8. The film belongs to its lesson from the first byte

**Decision**: a lesson has a second place, `pending_video_asset_id`, for the film on its way. The upload names the lesson
when it begins. When the film is ready, the worker moves it into the lesson.

- The lesson keeps what it shows until then (FR-020), and the constraint that `r2` needs a ready film can be strict.
- The move runs in a small loop of the worker every 5 seconds and locks in the order of the other code: series, lesson,
  film. Doing it inside the last step of the preparing would lock in the opposite order.
- It does not raise the lesson's `version`, as 004 does for its own marks. An admin who has the form open can save; the
  fields for the video are not in their request unless they changed them. Because nothing warns such a form, a request that
  takes our film away has to name it, or it is refused as an edit by somebody else.
- It clears 004's marks as an admin's choice of another video does (data-model.md). Without that the database refuses the
  move for exactly the lessons that need our film most, those whose video disappeared from YouTube.
- It writes to the audit log as the system, with the name of the admin who uploaded.
- A lesson that was deleted in the meantime gets nothing. Deleting a lesson removes the film on its way.
- One kind of film waits for an admin instead: one without any sound, on a lesson that was published before (R9).

**Not chosen**: publishing `r2` with an unfinished film and hiding it on the public side. Every list, search, count and page
would need to know about it; one that forgets shows a dead player.

## R9. The sound of a film

**Decision**: the MP3 is made in the same run, lies in the film's own folder, and is written on the film (`sound_key`,
`sound_size_bytes`), not as a file of its own. The public pages take the lesson's own MP3 if there is one, else the film's.

- So `BR-C7` holds by itself: `audio_asset_id` is only ever a file uploaded by hand. It wins because it is asked first; when
  it is removed, the film's sound is there again without anyone doing anything.
- The sound comes, changes and goes with its film (FR-018), with one deletion and one cleared folder.
- A film that has no sound track at all has no `sound_key`. ffmpeg fails when it is asked for sound that does not exist
  (tried), so the program looks first.
- A film with sound that cannot be read is refused, and never becomes a film without sound: visitors would lose the voice of
  a lesson without anybody having decided it. The two are told apart in a first look that decodes no sound (tried with Opus,
  FLAC, µ-law, an unknown kind, two sound tracks and subtitles; contracts/media-pipeline.md).
- A new iPhone can store two sound tracks, one of them of a kind that ffmpeg does not know (from memory, not tried with a
  real file). Then the one that can be read is taken. T064 films one.
- A film without any sound does not go into a published lesson by itself (Ahmed, 2026-12-25): a lesson is the voice first. A
  hidden lesson asks too, and so does one that was published, hidden and made a draft again, or hiding and publishing again
  would be a yes that nobody said. `items.published_at` tells: it is empty until the first time and never emptied again. The
  question needs no column: "ready, without `sound_key`, still beside a lesson that was published once" is the question, and
  the move is the answer.
- One channel, 64 kbps, 48 kHz, 29 MB an hour (measured: 960,617 bytes for 120 seconds, in under a second). No normalising
  of loudness: it would change how the sheikh sounds, and nobody asked for it.
- The download name is the lesson's title at the time of preparing. A title that changes later does not change it; the
  file's headers are stored with it.

**Not chosen**: a second file in the database with a mark "made by the program". It would need a rule for each of: replaced,
removed, removed while preparing, film deleted, file by hand removed.

## R10. From YouTube to ours, and back

**Decision**: `previous_youtube_video_id` remembers the link a lesson had when our film took its place.

- The daily check, the sync and the brake of 004 look only at `youtube_video_id`. It is empty for a lesson with our film, so
  they leave the lesson alone. Keeping the id there would let the check hide a lesson whose film is healthy.
- Without the memory, two things go wrong: a lesson added by hand with a link, and moved to our film before the next sync,
  would be added a second time; and the import would no longer say that a film is on the site already. Both ask
  `previous_youtube_video_id` as well.
- The form fills in the old link when «يوتيوب» is chosen again. Changing back is an ordinary change by an admin:
  `locally_edited`, which the move set, stays true.
- Our film is retired like a replaced MP3: 30 days, then deleted. Nothing brings a retired file back today, and 005 does not
  add it.
- «انشره صوت بس» of 004 (`ReviewVideo`) writes "no video" without looking at our film. It is refused for a lesson that has
  one: there is nothing to review.
- **Never from YouTube** (`BR-C8`): there is no such program in the repository. A line in `scripts/product-guard.sh` refuses
  the names of the known tools, so that it stays so.

## R11. Deleting a thousand files, and Cloudflare's copies

**Decision**: a film is deleted as a folder: the public folder `media/{version}/`, then Cloudflare's copies of everything
under that address in one request, then the original, then `files_deleted_at`.

- Today a film would never be deleted: the clean-up of files without a lesson, the deletion after 30 days, the deletion of a
  lesson for good and the server's check all name only sound, PDF and picture.
- **Clearing by prefix** is part of the free plan: 5 requests a minute, up to 100 prefixes each ([page of
  2026-09-29](https://developers.cloudflare.com/cache/how-to/purge-cache/)). One film is one prefix. One request for each
  file, as for MP3s, would be 1,200 for an hour of film.
- **Not documented**: whether a prefix also clears the copies that Cloudflare keeps apart for requests with an `Origin`
  header, which hls.js sends and Apple's player does not. T063 tries it on the real address. If not, the addresses are sent
  in groups of 100, both forms, 24 requests for an hour; the names are regular (`segment000.ts` on), and the lists of pieces
  are deleted last so that a repeated run still knows them.
- The answer 200 means that Cloudflare took the request. As for MP3s, the hourly run repeats until it gets it.
- `DeletePrefix` ignores files that the storage refused to delete. It has to report them, or a half deleted film counts as
  deleted.
- `edgecache.Store` wraps the storage and overrides one method. A new method for folders must be overridden there too, or
  Cloudflare is skipped without a word. A test holds this.
- **Cloudflare's rule** (new, `edge.md` said there is none): `.m3u8` and `.ts` are not kept by default. One rule for
  `media.alshimy.com` with paths under `/media/`: may be kept, times as the file says. The free plan has 10 rules. Without
  it the site works, but every piece is read from the storage; that costs nothing until about 16,000 watched hours a month,
  but it is slower.
- **Rule for other sites** (CORS) of the public storage: hls.js reads the pieces as a script and needs `GET` and `HEAD` for
  `https://alshimy.com`. `deploy/r2/README.md` says today that the public storage needs none. Without it a film plays on
  iPhones and not on Android and computers, and no test here notices, because the local storage allows everybody. The
  rehearsal does not notice either: its MinIO answers `https://alshimy.com` with permission for every storage
  (`world.compose.yaml:33`). T053 lets the rehearsal's own `media.alshimy.com` take that answer away and give the one of
  `cors-public.json`.

## R12. The player

**Decision**: one component in the lesson's video panel. It uses `hls-engine.ts` as it is, `hls-player.tsx` rebuilt, and the
parts of 003 for controls, memory and the lock screen.

- **Engine**: Apple devices use their own player, everything else hls.js. `hls-engine.ts` holds this because Gradex saw
  endless waiting on iPads otherwise.
- **hls.js** is loaded after the press, never before, and only where it is used. Its light build does what is needed (108 KB
  instead of 163 KB, measured, compressed). The version stays 1.6.15.
- **Quality on Apple devices**: their player tells no page about levels. Choosing 720 or 480 loads that level's own list and
  goes back to the place; «تلقائي» loads `master.m3u8`. Elsewhere hls.js switches without a break. A change on an iPhone
  shows a short pause; Gradex had no choice there at all.
- **Automatic** does not load more lines than the panel has (`capLevelToPlayerSize`).
- **Controls** (Q6): the panel of 003 for sound, under the picture: seek bar, times, 15 seconds, play, speed. It is
  approved, works with touch and keyboard, and never covers the sheikh or what he shows. New are the quality and the full
  screen.
- **Full screen**: `requestFullscreen` with the browser's own buttons; on an iPhone `webkitEnterFullscreen`, where only
  Apple's buttons are possible.
- **Loading** shows for `waiting`, never for `stalled`: Gradex showed a spinner over a film that played.
- **Failure**: hls.js tries by itself; after a final failure the panel says so, and «حاول تاني» builds a new player at the
  same place.
- **Memory**: the store of 003 on the device keeps a place for each lesson, without saying of what. Today a stored place
  opens «صوت فقط». It gets three optional fields: what was used last, so somebody who watched comes back to the film, and a
  place and a length of their own for the film. With one place for both, 12:30 in the film would be offered in a file by
  hand that begins elsewhere (FR-028). Old entries mean sound. Four rules: writing one place keeps the other (the store
  builds each entry anew today, so this has to be said); "heard" is common to both, and taking it back clears both places; a
  lesson is begun when either place says so, also for its dot and for «أكمل»; and when the sound came from the film, both
  are one recording, and the place of what was used last is offered for both. The small player restores a lesson from `GET
  /items/:id/playback` and has to know this too, so that answer says `sound_is_from_video` as well.
- **One owner for playing**: the lock-screen buttons and "one sound over all tabs" are tied to the sound today. They move to
  the medium that plays, with one owner in `player-provider.tsx`. Two owners would overwrite each other.

**Tests**: Playwright's Chromium plays H.264 with hls.js (asked: it says that it can), so the whole way runs in CI with a
film of a few seconds made by ffmpeg. Apple's player, the lock screen and full screen on an iPhone need a phone (T064).

## R13. The locked screen

**Decision**: the site promises listening with a locked screen only for «صوت فقط». A line under the film says so (D6).

- iPhone: the source of Apple's browser engine interrupts a playing `<video>` with sound when the screen locks; `<audio>` is
  not touched. I found no page by Apple that says it in words, and it was not tried on a phone.
- Android: Chrome pauses a film when its page is hidden; the button on the lock screen may start it again.
- Changing to the sound by itself at the moment of locking is not possible in a dependable way: a page may not begin to play
  while it is hidden. So the press comes first.
- «صوت فقط» takes the place over when the sound came from this film. A file by hand may begin or end elsewhere, so it has
  its own place (FR-028).

## R14. What it costs

Prices of [Cloudflare R2](https://developers.cloudflare.com/r2/pricing/), page of 2026-12-15, read on 2026-12-24: storage
**$0.0185** for a GB and month (subscriptions from 2027-01-01, everybody from 2027-03-15; $0.015 until then for older ones),
10 GB free; $4.50 for a million writes, 1 million a month free; $0.36 for a million reads, 10 million a month free; sending
to visitors and deleting are free. Usage is rounded up to a whole unit.

Reckoned with 0.9 GB for an hour of ready film (the ceiling of R2, sound included) and 4 GB for an original (the limit):

| | Stored | A month |
|---|---|---|
| 100 hours, without originals | 90 GB | **$1.48** |
| 100 hours, with originals | 490 GB | **$8.88** |
| 1,000 hours, without originals | 900 GB | **$16.47** |
| 1,000 hours, with originals | 4,900 GB | **$90.47** |

- With real lessons it will be less: the measured hour has 0.36 GB, so 100 hours would be about $0.50.
- The 10 free GB are used once, here for the films; the MP3s, PDFs and backups share them.
- **Writes, once**: about 1,700 for an hour of film (1,200 pieces, 500 parts of the upload). 100 hours are free; 1,000 hours
  in one month cost $4.50.
- **Originals until day 30** (Q2): 100 hours uploaded in one month cost about $7.40 more, once. 10 hours a month after that
  keep about 40 GB of originals there all the time, $0.74 a month.
- **Watching**: 600 reads for a watched hour, so about 16,000 hours a month are free even without Cloudflare's copies, then
  $0.22 for 1,000 hours.
- **Server**: unchanged at 100 hours, €5.76 a month. The film never stays on it.
- **May we?** Cloudflare's [terms of 2026-12-14](https://www.cloudflare.com/service-specific-terms-application-services/)
  let customers without an enterprise contract send video through its network only from its own storage services, which R2
  is; their [post of 2023-05-16](https://blog.cloudflare.com/updated-tos/) names R2 and the free plan. From our server
  through Cloudflare it would not be allowed, and no film is sent from there.

## R15. Hostile files

**Decision**: only admins can upload, and still nothing trusts the file.

- **By its bytes**: the first box of the file must be `ftyp` with one of the known MP4 brands (as today), or `qt  ` or `M4V
  ` (new). Then ffprobe says what is in it.
- **ffmpeg and ffprobe** get: an empty environment except the path (today they inherit the keys of the storage, the database
  and the email service); `-protocol_whitelist file`; the MP4/MOV reader named instead of guessed; a list of allowed
  decoders (H.264, H.265, MPEG-4, ProRes; AAC, MP3, AC-3, ALAC, PCM), by their exact names; at most 4096 × 2160 pixels in
  either direction; at most 32 streams in the file, of which one picture and one sound are used, chosen by the program; no
  subtitles or data; a length of at most 4 hours; an end to the output that follows from the length; 2 processors' worth of
  threads. ffprobe gets 60 seconds. Its first look has no list of decoders, so that it can say what is there. It reads the
  head of the file and decodes no picture and no sound, but it **does open a decoder for each stream**, of whatever kind,
  which reads the header that the file brings for it (tried: with a list, the same look ends with "Codec (opus) not on
  whitelist"). A fault in one of these readers is therefore within reach of a hostile file. That is not more than today,
  where ffprobe runs without any list on every MP3 and film; what stands against it is that no key and no right can be
  reached from there (next point), and the limits of the container.
- **An empty environment is not enough**: a program that takes over ffmpeg runs as the same user in the same container and
  can read `/proc/1/environ`, where the worker's keys are. The container's check of its health, a shell every 10 seconds,
  has the same keys. Tried with the image and a program that watches for some seconds: both can be read. **Closed by two
  lines**: the worker's file may be run and not read by its user (mode 0711, owner root), and then Linux hides the memory
  and the environment of its process from that user; and the check is that same program, started without a shell. Tried with
  the rights of `compose.yaml`: nothing could be read in two runs. It works only together with `cap_drop: ALL`, which is
  there; without it, the container starts the program with rights that skip the rule. No dependency for it, and no code but
  the small check. The container's way to the internet stays open, because the worker needs it.
- Memory, number of processes, file system and user are limited by the container as today: 2 GB, 300, read only, no rights.
  456 MB were seen for 1080p and 665 MB for one level of 4K.
- **Version**: the image has ffmpeg 6.1.2 of April 2025, from Alpine 3.22, whose part with ffmpeg gets no repairs any more.
  [ffmpeg's security page](https://ffmpeg.org/security.html) lists 17 faults repaired in 6.1.3. Alpine 3.24 has 8.1.4. The
  image moves there (T003). This also concerns the MP3s of today.
- CI tests with Ubuntu's ffmpeg, so a jump of two versions would stay unseen (FR-039). The media tests need PostgreSQL and
  Redis, which a build of an image cannot reach. So a stage beside the shipped one holds the test program (`go test -c
  -tags=integration`), and the job `integration`, which has the services, runs it. The jobs `visual`, `lighthouse` and the
  end-to-end tests keep Ubuntu's: their films only have to play.
- **Texts inside the film**: `-map_metadata -1` and no chapters: an iPhone writes the place of filming into the file. The
  original stays private and is deleted.
- **CSP**: nothing changes. The header of 009 limits frames, base address, plug-ins and form targets, and says nothing about
  media or scripts' requests; hls.js, as it is imported here, starts no worker from a `blob:`. If somebody adds
  `default-src` later: `media-src` needs `https://media.alshimy.com` and `blob:`, `connect-src` needs the same host and the
  storage's upload address.
- **No new secret**, and no new line in the server's files.

## R16. What phones film

- **MOV**: iPhones write `.mov` (`video/quicktime`). It is accepted; the inside is the same as MP4. The database allows only
  `video/mp4` for films today, so the migration adds the type.
- **HDR**: iPhones film in HDR with 10 bits by default. Today's arguments fail with it (tried: "main profile doesn't support
  a bit depth of 10"). With only a change of the pixel format it works and looks pale. So: made small first, then converted
  with `zscale` and `tonemap`, then split into both levels. Tried with the ffmpeg of the image on a film that says which
  colours it has; it costs a quarter to two fifths more time (R3). A film that claims HDR without saying which kind makes
  `zscale` fail (tried); it is then treated as iPhone's kind.
- **Held upright**: ffmpeg turns it (tried: 406 × 720). The stored size has to be the real one and not the box.
- **60 pictures a second** become 30.
- **Size**: at 1080p and 30 pictures an iPhone writes about 60 MB a minute in "High Efficiency" and 130 MB in "Most
  Compatible", as its own settings screen says: 3.6 GB or 7.8 GB for an hour. These numbers are from memory and are looked
  up on Ahmed's phone in T060.

## R17. Originals, and no second copy

- 009 decided that sound and film have **no second copy** (Q13, `[DECIDED]`). The nightly backup has the database only. 005
  does not change it.
- **Original**: needed for trying again and for another preparing in the future (other levels). Kept 30 days after the film
  is ready, then deleted (Q2). `original_deleted_at` says so, and the lesson shows the day.
- After that, new levels for old films would need the file again from the person who filmed it. That is the price of saving
  four fifths of the storage.
- `ARCHITECTURE.md` §6 keeps them "unless storage becomes significant [PROPOSAL, depends on OQ-3]". With 4 GB an hour they
  are 80% of everything.

## R18. The reviewer's note about `answerInTime()`

The note of 2026-12-23 on PR #9 says that `POST /admin/youtube/confirm-missing` has no `answerInTime()`. **It has**:
`mountYouTubeRoutes` puts it on the whole group (`youtube_handlers.go:43`) before the route is added (line 62), in the
reviewed commit `a70482b` too. The two routes under `/series/:id` name it one by one, because their group is another one;
that is probably what the note compared.

What is missing is a test: no test would fail if somebody removed the line. T001 adds it for all three routes. The limit is
a constant of 25 seconds, so the test reads the deadline that the service is given instead of waiting for it.

## R19. Words without "R2"

**Decision** (Q5): the admin reads what the thing is, not where it lies: «فيديو مرفوع» beside «يوتيوب» and «بدون فيديو»;
«مشغّل الموقع», which the prototype itself uses. A unit test looks for "R2", "HLS", "ffmpeg" and "سيرفر التخزين" in all
interface words. The dashboard's line «التخزين (R2)» belongs to 006 and gets a note there.

## Not known

| What | When it is known |
|---|---|
| Time and heat on the real server, with a real lesson | T062 |
| Whether clearing a prefix clears both kinds of copies | T063 |
| Lock screen, quality change and full screen on real phones | T064 |
| Whether R2 counts unfinished parts as storage; its page does not say | the first bill |
| Whether the free GB of R2 are 10⁹ bytes or more; its page of limits uses 10⁹ | the first bill |
