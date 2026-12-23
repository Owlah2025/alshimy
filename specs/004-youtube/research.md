# Research: YouTube and Live

Decisions behind [plan.md](plan.md). Facts about YouTube, Google and Facebook were read on their official pages on
2026-12-22, unless a line says otherwise. Facts about the code were read on `003-public-site` at `d7dc083`.

## R1. What YouTube's data service gives, and what it costs

**Decision**: YouTube Data API v3 with one API key, read only, no sign-in with Google. Four calls: `channels.list`,
`playlists.list`, `playlistItems.list`, `videos.list`. Never `search.list`.

| Fact | Used for |
|---|---|
| Each of the four calls costs 1 unit; a project has 10,000 units a day; the day begins at midnight Pacific time | R10 |
| `playlistItems.list` gives up to 50 entries and `nextPageToken` | import, sync |
| A deleted or private video stays in the playlist as an entry without `contentDetails.videoPublishedAt` | R5 |
| `videos.list` takes up to 50 ids and leaves out those it may not show, without an error | R5, R7 |
| `status.privacyStatus`, `status.embeddable`, `status.uploadStatus`, `contentDetails.duration` (ISO 8601) | R4, R7 |
| `snippet.liveBroadcastContent` is `live`, `upcoming` or `none`; `liveStreamingDetails` has the real and planned times and `concurrentViewers` | R8 |
| `channels.list` takes exactly one of `id`, `forHandle`, `forUsername`; it gives the uploads playlist | R8 |

`search.list` has a small budget of its own and answers late. Push notifications (PubSubHubbub) are sent for a new upload
or a changed title; the page says nothing about streams, and they need a public address and a renewal. RSS is not part of
the documented service. Neither is used.

**Why no sign-in with Google**: everything the site needs is public. A sign-in would give the site power over the sheikh's
channel, and the consent expires.

## R2. A client of our own, without a new dependency

**Decision**: `backend/internal/youtube`: a small client over `net/http`, like `internal/email/resend.go`.

- 5 seconds for a call, at most 4 MB of answer, one second try after a network error or 5xx, never after a 4xx.
- `fields=` limits each answer to what is used.
- The key travels in the header `X-Goog-Api-Key`, which Google documents for API keys, not in the address. Go puts the
  whole address into its network errors, so a key there would reach the log. Tried on 2026-12-22 with an invented key: the
  service answers "API key not valid" for the header and for the address alike, and something else when no key is sent. So it
  reads the header.
- The client maps failures to six outcomes: `not_found` (404), `quota` (403 with `quotaExceeded`), `slow_down` (403 with
  `rateLimitExceeded`, 429), `key_refused` (400 with `API_KEY_INVALID`, 403 otherwise), `refused` (other 4xx), `unavailable`
  (network, 5xx, unreadable). The two reasons after 403 are on the official error page and the third was seen in the try
  above; what a private or unknown playlist answers is written down in T061.
- It is the only place that reads the key (`scripts/expose-guard.sh` gets one line for it).

**Not chosen**: Google's Go library `google.golang.org/api`. It brings a large tree of packages for four GET requests
(constitution III).

## R3. A fake YouTube for the tests

**Decision**: `backend/internal/youtube/youtubetest`: a fake service in memory that speaks the same four calls. Go tests
start it inside the test; the end-to-end run starts it as a program, `backend/cmd/youtube-fixture`, next to the
`storage-fixture` that exists.

- It has the shape of the documented answers: pages of 50, page tokens, entries without a publication time for hidden videos,
  ids that are left out, the error reasons, `P0D` for a running stream. When the key exists, T061 compares it with real
  answers, so that the tests rest on YouTube and not on our own guess.
- The end-to-end tests change it through a control address: add, remove, hide, unlist a video, forbid embedding, change a
  title, start and end a stream, use up the budget, stop answering.
- `YOUTUBE_API_BASE_URL` points the programs at it. In production any value but YouTube's own address stops the start
  (FR-037), as the fake email provider does today. The program is in the test image only.
- Titles in the fake are marked as test texts. None is written as the sheikh's (constitution VI).

**Limit**: a fake cannot prove how fast YouTube shows a stream. That is part B.

## R4. Import

**Decision**: preview and import are two requests of the admin's browser, answered by the API itself. Each reads the playlist
from YouTube; the import then writes everything in one transaction.

- The server never takes titles, dates or lists from the browser. It gets the playlist's id and the admin's own choices.
- **Time**: 1,000 videos are 20 pages one after the other and 20 calls for details, four at a time: about 10 seconds. The
  answer may take 30 (`HTTP_WRITE_TIMEOUT`). The handler stops at 25 seconds and says that YouTube is slow. That is why the
  limit is 1,000 (FR-009). A job in the queue with a progress bar is not needed for lists of this size.
- **Which videos** (FR-003): the entry has a publication time; `videos.list` returns it; `privacyStatus` is `public`;
  `embeddable`; `uploadStatus` is `processed`; `liveBroadcastContent` is `none`; the length is above 0. Otherwise the first
  reason that fits.
- **Numbers**: 1 to n over the videos that become lessons, so a hole on YouTube is no hole on the site (`BR-Y1`).
- **From the end** (Q2): `sync_from_end` is stored, because the sync needs it too. The preview offers it when at least three
  of four neighbours have a falling date.
- **Twice**: a unique index on the playlist of series that are not deleted (FR-007). Two admins at once: the second one gets
  the first one's series.
- **Series**: name from the form (filled with the playlist's), its description stays empty for an admin, `published`,
  `sync_enabled` as chosen. Lessons: `published`, `locally_edited = false`, `published_at` = now.
- **Audit**: one `SERIES_IMPORTED` with the numbers, and one `LESSON_CREATED` for each lesson, so that a lesson's history
  begins like every other's.

**Which links**: `youtube.com/playlist?list=…` and any `watch` link with `list=`, on the hosts that `ParseYouTubeID` knows.
Ids that begin with `RD` (automatic mix), or are `LL` (liked) or `WL` (watch later), get their own sentence without a question
to YouTube: nobody else can read them. The rest is asked; 404 and an empty answer get the same sentence, "private or not
there", because YouTube does not tell them apart.

## R5. Sync

**Decision**: a loop in the worker, in the shape of `runContentPurge`: every 30 seconds it takes one series whose time has
come, reads its playlist completely, and writes the difference in one transaction. The button «زامن دلوقتي» calls the same
code from the API.

- **One at a time**: taking a series is one `UPDATE … WHERE sync_next_at <= now() AND sync_claim_until < now()` that sets a
  random `sync_claim` for two minutes. The difference is written only if the claim is still the same. So an old reading never
  overwrites a newer one, and two workers or an admin's click cannot run together (409 for the click).
- **Memory**: `series_videos` has one row for each video the playlist has or had (data-model.md). A `handled` video never
  becomes a second lesson, whatever happened to the first (FR-012). It must be a table of its own: deleted lessons are
  removed for good after 30 days (`trash.go`), and an admin can give a lesson another video.
- **Which lesson a row is about** is never stored, because an admin can change it. It is looked up at each reading: the lessons
  of this series, not in the trash, whose video is this one *now*. So a lesson that got another video is not touched when the
  old one leaves the playlist, and is never told that the old one is back.
- **A video that is a lesson already**: before the sync makes a lesson, for a new video and for one that was left out before,
  it looks for such a lesson. If there is one, added by link (`BR-Y6`) or by a changed video, the row becomes `handled` and no
  lesson is made. A draft stays a draft. The sync's transaction locks the series' row; adding a lesson takes the same lock today
  (`createItem`), and changing a lesson's video will.
- **Order of the locks**: first the series, then its lessons in the order of their ids. `UpdateItem` locks the lesson first
  today, so with a new video it takes the series' lock before that; otherwise it and the sync could wait for each other.
  `SwapLessons` already locks by id.
- **Complete readings only**: all pages, until there is no `nextPageToken`. Any error stops before writing. An empty answer
  for a playlist that had lessons is an error too.
- **Gone** (FR-016): not in the list, or in it without a publication time. The first reading writes `missing_since` and moves
  the next sync to 30 minutes later; a second complete reading at least 10 minutes after the first one makes it `gone`. What
  then happens to its lessons, and the brake, are the same for the daily check: R7.
- **The playlist itself is gone** (404): no lesson is touched. The series shows the error; the daily check (R7) still finds
  videos that are really gone.
- **Off**: turning the sync off keeps every lesson. `missing_since` and `gone` are forgotten where no
  lesson was hidden or marked for them, because no reading would correct them, and so are the titles of the videos that were
  left out (FR-036).
- **How often**: 30 minutes, 6 hours for a completed series (Q12). After a failure 30 minutes, whatever the series.
- **No noise**: a run without a difference writes only the times, never `version` or `updated_at` (SC-004).

**Not chosen**: asynq's scheduler. The repository's own small loops do the same work, are tested, and need no second list of
schedules. `etag` with "not modified": still 1 unit for every page, so it saves nothing.

## R6. Titles that change on YouTube

`BR-Y4` proposes: copy once, never follow. Two reasons against it:

1. **YouTube's Developer Policies, III.E.4**: data read with a key may be stored for at most 30 days; then it is deleted or
   read again. They also ask that changed metadata shows "as quickly as possible".
2. A wrong title corrected on YouTube would stay wrong here, and nobody would know.

**Decision** (Q1, a `[PROPOSAL]` changes, no `[DECIDED]` rule): as long as `locally_edited` is false, the daily check of R7
writes a changed title, description or date into the lesson, with an audit event of the system. The first change that an admin
saves to one of the three, or another video, sets `locally_edited`, and from then on the text is the site's own.

- All lessons that exist today were typed by an admin: the migration sets them to `true` (A2 of the spec).
- A followed change raises `version`, so an admin with the form open gets the usual "someone changed this" message instead
  of silently overwriting it.
- A description with a WhatsApp address (`wa.me`, `whatsapp.com`, «واتس») or a run of 9 digits or more, however they are
  spaced and in either kind of digits, becomes empty (Q5). The same function is used at import and later.
- A lesson whose video is gone keeps its title. Read strictly the policy would want it deleted; Q1 says so to Ahmed.

## R7. Lengths, and videos that stop working

**Decision**: a table `youtube_videos` with one row for each video that a lesson uses, and a daily check.

- `items.duration_sec` stays the length of the sound (A3). The view `public_items` returns
  `COALESCE(items.duration_sec, youtube_videos.duration_sec)`. So no public code changes, a daily check never touches a
  lesson's `version`, and an admin with an open form gets no conflict because a number was read again.
- The loop takes up to 50 videos whose `check_next_at` has come and asks for them in one call: 1 unit. 4,000 videos are 80
  units a day. New videos of any origin are due at once, so a lesson typed by hand has its length after a minute or so.
- It covers what the sync does not: lessons made by hand, lectures, series without sync.
- A video that is not in the answer gets `missing_since` and a second look an hour later; missing again makes it `gone`. The
  first miss also makes the videos of all other lessons in the same series due at once. So at the second look the site knows
  about the whole series, although that call asks only for the missing ones.
- `embeddable = false`: the lesson stays, with a mark for the admin, because the player then shows YouTube's own sentence and
  the link under it works.
- "Unlisted" is not gone: such a video plays, and an admin may have chosen it.
- A row that no lesson uses is deleted; the length of a gone video is deleted at once. Nothing is older than a day or two
  while the site runs. If the key is missing for 30 days, the loop deletes all lengths (FR-036), and the titles of
  left-out videos whose playlist was not read for 30 days. The texts of lessons stay (Q1).

**What happens to the lessons of a video that is gone**, in the sync and in the daily check. `items.video_gone` says whether
this lesson has been dealt with already, because one video can be a lesson in two series:

| Lesson | Gone, and `video_gone` is false | Found again, and `video_gone` is true |
|---|---|---|
| published | hidden with `removed_from_youtube`, mark `video_gone` | – |
| draft | mark `video_gone` | mark `video_back` |
| hidden by the site | – | mark `video_back`; an admin publishes (`BR-Y3`) |
| hidden by an admin | nothing, `video_gone` stays false: if it is published later, the next look says so then | – |

Both columns also turn `video_gone` round. An admin's decision clears the mark and leaves `video_gone`, so nothing happens
again until the video changes (FR-017). Another video in the lesson, or none, sets it to false. "Gone" means gone in
`series_videos` or in `youtube_videos`; "found again" means in neither.

**A video that an admin picks after it left the playlist.** They chose it although the playlist no longer has it, so the
playlist has no say about it any more. When an admin gives a lesson a video, a new lesson or a changed one, and the series'
row for it says missing or gone, that is cleared and `chosen_by_admin` is set. Such a row is not counted as missing until
the playlist has the video again. The lesson stays published while the video plays; if the video is really gone, the daily
check says so.

**The brake**: one rule for both, counted for one series and never for one run. Before lessons are hidden, the transaction locks
the series' row and counts:

- all its published lessons, not in the trash
- those of them that are not dealt with and whose video is missing now, after the first look or the second, in either table

Four lessons or more, and more than half of them missing: nothing in this series is hidden, and `series.missing_held_at` is set.
It is cleared as soon as half or fewer are missing: the loop counts these series again at every turn, without a call, because an
admin may have solved it by hand. While it is set, the daily check looks at the missing videos every six hours.
It is counted this way because the second look asks mostly, often only, for missing videos: counted over the run, they would
always be "more than half". A lecture belongs to no series and has no brake, and neither has a series of three. What protects
them is the next rule.

**The limit of one day** (Ahmed, 2026-12-23, from the review of the build): the daily check hides at most **three** lessons and
lectures of the whole site by itself. From the fourth on it hides none, and an admin is asked about all of them.

- **Why three.** A whole series of three could always go without a question, because the brake begins with four; so both rules
  begin to ask at the same number. The two mistakes do not cost the same: a question too many is one press, and a lesson hidden
  by mistake has to be published again by hand, one by one. And videos disappear one at a time. Four on one day have a common
  cause, and a person should look which.
- **A run is a day**, not one call. The check asks for 50 videos at a time, and each video has an hour of its own. If YouTube
  answered 200 with nothing in it, a limit for one call would let the whole site go, three by three. So what was hidden since
  the day before the first of them went missing counts with what is missing now (`items.hidden_by_check_at`).
- **A question stays open** until an admin answers or the videos are back, and not until the next day. Meanwhile the missing
  videos are looked at every six hours, and nothing else is hidden by the check either.
- **Only after a fresh look.** When some are back and the rest are few enough, the rest are not hidden at once, because they may
  be back too. Their next look decides.
- **What does not count**: lessons of a series whose brake holds, which has its own question; what an admin confirmed; and what
  the sync hides because it left the playlist. That is another call, which does not believe an empty answer (FR-016).
- **The sync does not go round it**: a lesson that only the daily check misses is never hidden by a sync.

**An admin confirms** in the editor of the series, whatever kind of series it is, with `POST
/admin/series/:id/confirm-missing`. It asks YouTube once more: for the missing videos, and when the sync is on for the
playlist, as a normal sync does. Then it hides the lessons of those that are still missing, without the brake. When these
are more than the admin saw, nothing is hidden and the new number is shown.

The question about the whole site is answered in the same way, with `POST /admin/youtube/confirm-missing`.

**The check in the lesson panel** (FR-019): the same call for one video, asked by the admin's browser through the API, half a
second after the last key. No answer, no key, no budget: the panel says nothing, and saving works.

## R8. Is he live?

**Decision**: the worker asks every 90 seconds: `playlistItems.list` of the channel's uploads (the newest 40), then one
`videos.list` with those ids plus up to 10 streams that were announced earlier. 2 units, 1,920 a day.

- **Which channel** (FR-021): the link in the settings. `/channel/UC…`, `/@name` and `/user/name` can be asked for;
  `/c/name` and bare names cannot, and the settings say so with the way to fix it. Asked again when the link changes and once
  a day. No new field: two fields for one channel would disagree one day.
- **Live**: `liveBroadcastContent` is `live`, `actualStartTime` is set, `actualEndTime` is not, `privacyStatus` is `public`.
- **Not a premiere** (Q14): a running stream has the length `P0D`, a premiere has the length of the recording. This follows
  from what the two are; the documentation does not say it. T064 tries it.
- **Several**: the one that is shown stays while it runs, otherwise the latest `actualStartTime`.
- **Stale** (FR-027): the API answers with the stream only if `checked_at` is younger than five minutes. Each program can
  die alone, so the check is where the answer is read.
- **Speed**: stream visible at YouTube → at most 90 s until the worker sees it → at once for a new page, at most 30 s for an
  open one. So both stay within the two minutes of `BR-L2`. `ARCHITECTURE.md` says 60 seconds for an open page, which would
  make it two and a half. 003's rule "nothing public is stored between" holds here too: `ARCHITECTURE.md` suggests 30
  seconds of cache, but the answer is one read by primary key, and a cache would only add delay (T005 changes both lines).
- **Why 90 and not 60 seconds**: 60 would cost 2,880 units. 90 is drawn on the screen and inside `BR-L2`.

**The open point (T064, needs a real stream)**: `ARCHITECTURE.md` already asks whether a stream is in the uploads
list as soon as it starts. No official page says so. If it is not:

1. first way out: the worker also remembers `upcoming` streams, so a stream planned in advance is found by its id;
2. second: read the channel's RSS feed beside it, which costs no units and is not documented either;
3. in any case: the manual stream with platform يوتيوب works in seconds (US4). The plan does not depend on the answer.

## R9. The hero

**Decision**: `GET /home` gets a second field, `live`, beside `hero`; `GET /live` returns `live` alone. The page shows `live`
if there is one, else `hero` (`promo`, `series`, `none`).

- An open page asks `GET /live` every 30 seconds while visible and when it becomes visible. It already holds `hero`, so it
  can go back without another request.
- One client component, `HeroSwitch`, decides which of the two is on the page. It keeps the DOM of a running player when only
  numbers change: the frame's key is the video's id. After the visitor pressed play it does not take the player away
  (FR-026): five minutes without YouTube must not cut a lesson off.
- **What is asked when**: the panel of `youtube-frame.tsx` is ours until the press, so the page makes no request to YouTube
  (FR-025, SC-008). The player is told to start, which is a request after a press.
- **Nothing over the player**: YouTube's rules forbid covering it. The badge and the number of viewers stand above it.
- **Audio**: pressing play calls the same `pause()` as a lesson's video (A11), and playing a lesson stops the live frame by
  removing it, as `media-switch.tsx` does.
- **Announcing**: one `aria-live="polite"` line with the badge's words when a stream begins, and nothing when numbers change.
- **`VideoObject`/`BroadcastEvent` for search engines**: not now. A page that is live for an hour is not indexed in time.

## R10. The daily budget

**Decision**: a table `youtube_usage` with one number for each Pacific day. Every call adds its unit before it is sent.

| Use | Stops at |
|---|---|
| sync, daily check | 5,000 (`BR-Y8`) |
| preview, import, check in the lesson panel, «زامن دلوقتي» | 8,000 |
| live | never by itself |

A normal day (SC-006): live 1,920; ten ongoing series of 200 videos every 30 minutes, 5 units each, 2,400; ten completed
ones every 6 hours, 200; the daily check 80. Together 4,600. The tenth ongoing series is near the line: the live screen shows
the number, and the plan's risk table says what to change first.

When YouTube itself says `quota`, that day's syncs stop and the live check slows to every 15 minutes until the day changes.
More units can be asked from Google without a price, with a form about the use; not needed now.

## R11. Facebook, Telegram and other platforms

**Facebook's page about the video player** (read 2026-12-22): it plays any public video or live video of a page or a person,
at least 220 px wide, and it is described with Facebook's own script. It also says that the embed code can be copied from the
post itself; that code is an `iframe` of `https://www.facebook.com/plugins/video.php?href=…`.

**Decision** (Q8): the `iframe`, built by our server from the pasted link, loaded after a press, no Facebook script in our
pages. The `iframe`'s address is not described on that page, so T003 compared it with the code that Facebook gives for a real
public video.

**Tried by hand (T003, 2026-12-23)**, with the example video of Facebook's own documentation, on a local page with 009's security
headers and the frame of `facebook-frame.tsx`, in a desktop Chromium without a Facebook account:

| Question | Answer |
|---|---|
| The address against Facebook's own code | Facebook's pasted code makes a frame of the same `plugins/video.php` with the same `href` and `show_text=false`. It adds a version in front, its script's own fields and a width; the player works without them |
| Does it play? | Yes, with a `…/videos/…` and with a `/watch?v=` link, at 720 and at 343 px wide, and it fills our 16:9 box |
| Before the press | no request to Facebook |
| Security headers | nothing was blocked |
| Presses | two: ours puts the player on the page, Facebook's own starts it. Its `autoplay` is without sound and, as its page says, not on phones, so it is not used |
| A video that nobody may see | Facebook's box "Video unavailable", in the browser's language. The frame does not tell our page, so the admin's look before the start stays the only check. Tried with a number that no video has; Facebook's sentence names both cases, gone and not permitted |

Not tried: a video that is live at that moment, and a real phone (T065).

- We cannot know whether a post is public. The admin sees the same player before pressing «ابدأ البث على الموقع» and can
  choose the card instead.
- Allowed links: `facebook.com`, `www.`, `m.`, `web.` and `fb.watch`. A `fb.watch` short link always becomes a card: whether
  the player takes it is not documented, and our server does not open links that a person pasted.
- **Telegram and others**: no player exists. A card with the badge's words, "على تليجرام", and a button (`BR-L4`).
- **Links**: `https` only, the host has to fit the platform (`t.me` and `telegram.me`; the YouTube hosts that
  `ParseYouTubeID` knows; any for أخرى), no user name or port in it, at most 500 characters.
- 009's list of frames gets `https://www.facebook.com`, nothing else.

**One manual stream** (FR-030): a unique index over "not stopped". A start first closes one whose six hours are over, in the
same transaction. Reading the state compares the time itself, so no job has to end it.

## R12. YouTube's rules for the site

| Rule (Developer Policies) | What 004 does |
|---|---|
| III.A.1: link to YouTube's Terms of Service, say that using the site means agreeing to them | «الخصوصية» |
| III.A.2: a privacy policy that names YouTube API Services, links to Google's, says what is stored, shared and how to reach us | «الخصوصية», linked from every page's footer |
| III.E.4: refresh or delete after 30 days | R6, R7 |
| III.F.2: say where the data comes from | «يوتيوب» stays on the live panel and the link «افتح على يوتيوب» under each player (003); «المصدر: يوتيوب» in the import's preview |
| Player: at least 200 × 200, nothing in front, a `Referer` | the player of 003 keeps all three; the live hero uses it |

The site stores nothing about visitors from YouTube. The page says which things it does store: they were read in the code
(contracts/ui-routes.md).

## R13. Announcements

**Decision**: a table `promos`, a tab-less list on the live screen, `ends_on` included, both days in Cairo. Pictures use the
existing IMAGE upload and are attached and retired like covers.

- One rule for "which one": `starts_on <= today <= ends_on`, latest `starts_on`, then latest created.
- Read through a view, `public_promos`, that has no `created_by` or `version`, with the day as part of the query, so tests
  can move it.
- Deleted for good, like a schedule entry (003): an announcement has no history worth restoring. The audit event keeps its
  title.
- The link is a path of this site that begins with one `/`, or `https`. No `javascript:`, no `//host`.

**Not chosen**: an order by hand or several at once in a carousel (`BR-L7`: one at a time).

## R14. Where admins see what needs them

**Decision** (Q13): one column on the lesson, `review_reason`: `video_gone`, `video_back`, `not_embeddable`. The sync and the
daily check set it when a video *changes*; any decision of an admin about the lesson's state or video clears it. So a
decision stays until the next change (FR-017), and 006's dashboard needs one count.

Buttons (D4) for a gone video: «انشره كده» (publish all the same), «خليه صوت بس وانشره» if it has a sound file, «سيبه مخفي».
The last one turns the reason into `manual`: from then on it is the admin's.

## R15. Other choices

- **Two programs, one key**: the API needs it for previews, the worker for the loops. Both get it from `providers.env` of 009.
- **Without a key**: allowed in every environment. The screens say «يوتيوب لسه مش متوصل», the loops rest. So 004 can go
  online before Ahmed has the key, and a lost key is no outage.
- **Times in the end-to-end run**: the two intervals are settings with limits: live 60–120 s (`BR-L2`), sync 10–60 min. Only
  development accepts shorter ones.
- **Loops in the worker**: `sync` (30 s tick), `video check` (60 s tick), `live` (5 s tick). Each takes its work with one
  conditional update, so a second worker finds nothing to do.
- **Alerts**: `host-check.sh` of 009 reads two numbers from the database: age of the last good live check, and synced series
  whose last good sync is older than 24 hours. Both only when a key is configured.
- **Migration `0004_youtube`** adds, replaces one view, and sets `locally_edited`. Under 009 a release with a migration means
  a backup, a maintenance page for a minute, and going back by restore.

## R16. Prices

| | Price | Source |
|---|---|---|
| YouTube Data API v3 | free, 10,000 units a day | developers.google.com/youtube/v3/determine_quota_cost |
| Google Cloud project with an API key | free; this API needs no billing account | T060 checks it on the screen: the pages that were read do not say it in one sentence |
| Facebook's video player | free, no account | developers.facebook.com/docs/plugins/embedded-video-player |
| Server | the one of 009; nothing is added | |

## Sources

- developers.google.com/youtube/v3/docs: `channels/list`, `playlistItems/list`, `playlistItems`, `videos`, `errors`
- developers.google.com/youtube/v3/determine_quota_cost, …/guides/push_notifications
- developers.google.com/youtube/terms/developer-policies, …/youtube/player_parameters
- support.google.com/youtube/answer/2474026 (a channel has to be verified before it streams; subscribers get a notification)
- developers.facebook.com/docs/plugins/embedded-video-player
- docs.cloud.google.com/docs/authentication/api-keys
