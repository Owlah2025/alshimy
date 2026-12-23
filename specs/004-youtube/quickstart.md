# Quickstart: how to see that 004 works

Part A runs on one machine with Docker and without any account. Part B needs the key and Ahmed. Results go into
`review-notes.md` (A) and `launch-record.md` (B).

## A. On a laptop, with the fake YouTube

```bash
cd backend && go test ./internal/youtube/... ./internal/content/... ./internal/live/... ./internal/config/...
```

```bash
cd backend && go test -tags=integration ./internal/db/... ./internal/content/... ./internal/live/... ./internal/httpapi/... ./cmd/worker/...
```

```bash
cd frontend && npm run test && npm run test:e2e -- admin-import admin-live
```

```bash
cd frontend && npm run test:e2e:public
```

By hand: the development stack, the fake beside it, and the two programs pointed at it. In `backend/.env`:

```text
YOUTUBE_API_KEY=anything
YOUTUBE_API_BASE_URL=http://127.0.0.1:8099/youtube/v3
LIVE_CHECK_INTERVAL=5s
SYNC_INTERVAL=20s
```

```bash
cd backend && go run ./cmd/youtube-fixture -listen 127.0.0.1:8099
```

The program prints the links of its channel and its playlists. Put the channel's link into الإعدادات ← القنوات.

### A1. Import

`/admin/import`, the link of the playlist with 26 videos. Expected: 24 will be imported; number 7 «هيتجاهل: خاص», number 19
«هيتجاهل: التضمين مقفول». Choose a علم, import. The banner says 24 and 2. The public series has lessons 1 to 24, each with a
length after about a minute. The same link again: «القائمة دي مستوردة قبل كده».

### A2. A new video

```bash
curl -s -X POST http://127.0.0.1:8099/_control -d '{"do":"add","playlist":"main","title":"درس تجريبي 27"}'
```

Within the interval lesson 25 is on the public page. Change the title of lesson 3 in the admin panel, change it in the fake
too (`set`), wait: the admin's title stays.

### A3. A stream

Open `/` in two windows, one of them on another tab in front. Start a stream:

```bash
curl -s -X POST http://127.0.0.1:8099/_control -d '{"do":"start_live","video":"testlive001","title":"بث تجريبي","viewers":312}'
```

A new page shows it after the interval, the open one at most half a minute later. The network list of the browser has no request to
YouTube before the press. End it with `end_live`: both go back. Start one again, press play, end it: the player stays, the
badge goes.

### A4. By hand

At 390 px: `/admin/live`, تليجرام, `https://t.me/example/1`, «ابدأ البث على الموقع». The home page shows the card. A second admin
in another browser sees who started it. «أوقف البث».

### A5. A video disappears

`remove` a video. After one sync nothing changed; after the second, ten minutes later (in the tests the clock is moved), the
lesson is hidden, the series has «محتاج مراجعة», and the lesson's page answers "not found". Put it back with `add`: the box says
so, «انشره تاني». Then `{"do":"fail","as":"empty"}` and `half`: nothing is hidden.

### A6. Without YouTube

Stop the fake. All public pages work, `/admin/live` says «مش عارفين» after five minutes, an import says that YouTube did not
answer. Remove the key and restart: the screens say «يوتيوب لسه مش متوصل بالموقع».

### A7. Pictures

The Screenshots job on the pull request, beside the artboards: AdminImport, Admin, AdminContent, AdminSettings, Main,
HomeDesktop.

## B. With the real services

| # | What | Expected |
|---|---|---|
| B1 | T061: the four calls with the real key | the shapes of the fake; differences written down |
| B2 | T063: two real playlists on a laptop | Ahmed finds the order and the numbers right |
| B3 | T064: a real test stream, with a clock | on a new page and on an open one about 2 minutes after the start, gone as fast |
| B4 | T065: a real public Facebook video, iPhone and Android | plays after the press; the card opens the app or the page |
| B5 | T066: the release | backup made, one minute of maintenance page, the site as before, `/privacy` there |
| B6 | T067: import, new video, stream, manual stream, hours | SC-001, SC-002, SC-003, SC-005, SC-010 |
| B7 | A wrong key for ten minutes, then the right one | the alert after 30 minutes does not come; the screens say why; nothing is hidden |
