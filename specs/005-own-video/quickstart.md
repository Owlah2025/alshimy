# Quickstart: how to see that 005 works

Part A runs on one machine with Docker. Part B runs on the real server and needs Ahmed. Results go into `review-notes.md`
(A) and `launch-record.md` (B).

## A. On a laptop, without any account

First the stack and the first admin, as in sections 1 and 2 of [LOCAL_DEVELOPMENT.md](../../docs/LOCAL_DEVELOPMENT.md).

A film for trying, with drawn figures and a tone. The worker's own ffmpeg makes it; nothing is fetched. Keep it outside the
repository.

```bash
mkdir -p ~/alshimy-trial && docker build -t alshimy-backend:trial backend
```

```bash
docker run --rm --user "$(id -u)" -v "$HOME/alshimy-trial:/out" --entrypoint ffmpeg alshimy-backend:trial -f lavfi -i testsrc2=size=1920x1080:rate=30 -f lavfi -i sine=frequency=440 -t 600 -c:v libx264 -b:v 8M -c:a aac -shortest /out/trial.mp4
```

### A1. Everything that was there still works

```bash
cd backend && go test ./... && go test -tags=integration ./internal/media/... ./internal/content/... ./internal/publicsite/...
```

```bash
cd frontend && npm run test && npx playwright test --project chromium
```

```bash
cd frontend && npm run test:e2e:public
```

By hand: upload an MP3 and a PDF to a lesson. Both are ready as before.

### A2. Upload

1. `/admin/series` → a series → a lesson → «فيديو مرفوع» → `trial.mp4`. The bar moves. Open another page: the line at the
   bottom goes on.
2. Switch the network off in the browser's tools for a minute, then on: it goes on without a press.
3. Close the tab in the middle, open the lesson again: «الرفع واقف. اختار نفس الملف…». Choose it: only the missing parts are
   sent.
4. Rename a picture to `.mp4` and choose it: a sentence, and no request.
5. Press «إلغاء الرفع»: the lesson is as before.

### A3. Preparing

1. Upload three films and look at the table: one «مرفوع · …%», two «مستني دوره».
2. Upload an MP3 meanwhile: ready at once.
3. Kill the worker in the middle and start it again. The first film begins anew within five minutes, before the other two,
   and the third still comes after the second.

```bash
docker compose -f backend/docker-compose.yml kill worker
```

```bash
docker compose -f backend/docker-compose.yml up -d worker
```

### A4. Watching

In the lesson form of the draft: «شغّل الفيديو» plays the film there. Publish the lesson and open it in a private window at
390 and 1440 px. In the network list: nothing of the film before the press. Press play; choose 480, then «تلقائي»; full
screen; close the page at a minute and open it again: «هنكمّل من 1:00 · من الأول». With the keyboard only: the same.

### A5. "Sound only"

Press «صوت فقط» while it plays: the sound goes on at the same second. Open the home page: the small player goes on. Upload
an MP3 by hand and reload: that one is heard. Remove it: the film's sound is back.

Make two films, one without any sound (`-an`) and one with sound that is not accepted (`-c:a libopus`), and upload each to a
published lesson. The first: the page keeps the old video, and the form asks; press «حطّه في الدرس», and the page has it.
The second: refused, with the sentence about the sound.

### A6. YouTube and back

This needs the fake YouTube of 004, which works only with programs outside Docker: stop `api` and `worker` of the stack,
then start both and the fake as in part A of [004's quickstart](../004-youtube/quickstart.md).

A published lesson from the fake of 004, with a film uploaded to it. Until it is ready a private window shows YouTube,
afterwards ours. Run the sync: no second lesson. Choose «يوتيوب»: the old link is there; the window asks; save.

### A7. Deleting

Replace a film, move its `retired_at` back by 31 days, wait for the hourly run or start the worker again. The folder
`media/{version}/` is gone in the public storage and its original in the private one. That the original of a ready film goes
after 30 days cannot be tried by hand, because the day it became ready cannot be changed in the database; the test of T051
moves the clock instead.

### A8. The rehearsal of 009, with a film

```bash
deploy/test/rehearsal.sh
```

A film has to play in Chromium there, where the storage answers other sites as strictly as Cloudflare.

## B. On the real server, with Ahmed

| # | What | Right when |
|---|---|---|
| B1 | Both rules at Cloudflare (T061) | a public file answers with the header for alshimy.com, and the second request says that Cloudflare had it |
| B2 | A real lesson of an hour (T062) | ready within 2 hours; the site keeps its budget meanwhile; at most 0.9 GB |
| B3 | A film that was deleted (T063) | 404 everywhere |
| B4 | iPhone and Android (T064) | the list in tasks.md; ten minutes with a locked screen |
| B5 | A release in the middle (T065) | goes on by itself |
| B6 | After a month (T066) | the bill and the storage fit research R14 |
