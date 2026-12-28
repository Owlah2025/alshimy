# Quickstart: how to see that 006 works

Part A runs on one machine with Docker. Part B runs on the real server and needs Ahmed. Results go into `review-notes.md`
(A) and `launch-record.md` (B). No email leaves the laptop: whatever address is typed, the message ends in Mailpit.

## A. On a laptop, without any account

First the stack and the first admin, as in sections 1 and 2 of [LOCAL_DEVELOPMENT.md](../../docs/LOCAL_DEVELOPMENT.md), with
the fake Telegram. The token is made up.

```bash
cd backend && TELEGRAM_BOT_TOKEN=100200300:made-up-token-for-trying-the-bot TELEGRAM_API_BASE_URL=http://127.0.0.1:8092 docker compose --profile telegram up -d --build
```

Orders to the fake go through its own container; `{…}` is one of the orders in [contracts/delivery.md](contracts/delivery.md):

```bash
docker compose -f backend/docker-compose.yml exec telegram-fixture wget -qO- --header 'Content-Type: application/json' --post-data '{"do":"messages","chat":7}' http://127.0.0.1:8092/do
```

Then open the intake: `/admin/settings?tab=questions` → «استقبال الأسئلة» → «حفظ التغييرات».

### A1. Everything that was there still works

```bash
cd backend && go test ./... && go test -tags=integration ./internal/media/... ./internal/content/... ./internal/publicsite/... ./internal/email/...
```

```bash
cd frontend && npm run test && npx playwright test --project chromium
```

```bash
cd frontend && npm run test:e2e:public
```

By hand: upload an MP3 to a lesson; it is ready as before. Reset a password; the code arrives in Mailpit and looks as before.

### A2. Ask

1. `/ask` at 390 px in a private window. Send with nothing in it: sentences under the fields. Write `someone@gmial.com`: the
   hint; press it.
2. Send «سؤال تجريبي رقم واحد»: the tracking page with number, link and «باقي لك سؤال واحد النهارده». Mailpit is empty.
3. The second one as `Some.One+x@gmail.com`: accepted. The third in any spelling: the card, and the text is still there.
4. Close the intake in another window and send from the open form: the message.
5. In the browser's tools, look at the source of the tracking page: no word of the question.

### A3. Answer

1. `/admin/questions` at 390 px. Open the oldest, write a line, wait two seconds, close the tab, open it again: the line is
   there, and the question is under «قيد الإجابة».
2. Open it in a second browser as another admin, write there, and save in the first: «مشرف تاني عدّل الرد ده أو بعته».
3. «اربط بدرس»: only published lessons are found. Choose one with a minute.
4. «إرسال الرد». In Mailpit: one email, with number, text and link. The open tracking page has the answer.
5. Change the answer without the box: the page has it, Mailpit has nothing new. With the box: a second email.

### A4. With the voice

1. On `localhost` the browser may use the microphone. Record ten seconds, hear it, send. The tracking page plays it.
2. Refuse the microphone in the browser's settings: the sentence, and «اختار ملف صوت». Choose an M4A.
3. Start recording and go to another tab for a while: what was said is kept, and nothing was sent.
4. While the answer is private, look for the recording in the public storage (`http://localhost:9001`, `alshimy-public`):
   there is none.

### A5. Telegram

1. Ask with «تليجرام». On the tracking page copy the address of «اربط تليجرام»; what follows `start=` is the payload.
2. Leave the page open and give the order `{"do":"press_start","chat":7,"payload":"…"}`: within five seconds the page says that
   it is connected.
3. Answer with a line and a recording, then `messages` of chat 7: that it is connected, a text, and a voice message with a button.
4. `block` chat 7 and send the answer again: it arrives in Mailpit, and the panel says why.
5. Ask with «تليجرام» and never press Start: the answer goes to Mailpit.

### A6. When something stops

1. Pause Mailpit and answer a question within a minute and a half: soon the panel says «الخدمة مش بترد. هنجرّب تاني الساعة …», and at that
   time, five minutes later, the email arrives. Stopping it would take the network away that the worker shares with it.

```bash
docker compose -f backend/docker-compose.yml pause mailpit && sleep 90 && docker compose -f backend/docker-compose.yml unpause mailpit
```

2. Look at «الإيميلات» in `/admin`: how many went out today. Start the worker with that number and 21 more as
   `EMAIL_DAILY_LIMIT` in the shell: one answer goes out, the next waits and says until when. Codes still arrive.

That nothing arrives twice when the worker is killed cannot be seen by hand; T039 and T045 do it 200 times.

### A7. Publish

1. An answer sent with «قابل للنشر» → tab «النشر». Put the asker's name and a phone number into the title: both are pointed
   out. Write a clean title, tick the box, «انشر».
2. It is on `/qa`, on its own page, under the card of the home page and in `/search`; the recording plays from the public
   storage. Look at the source of each: no name, number, address or original wording.
3. Take it back: gone from the four places, and the address of the recording answers 404.
4. A private answer is not in the queue.

### A8. Deleting

1. Delete a question in the panel: its link says that there is no such question.
2. Move the end of a question back, then start the worker again:

```bash
docker compose -f backend/docker-compose.yml exec postgres psql -U alshimy -c "UPDATE questions SET finished_at = now() - interval '181 days' WHERE status = 'answered'"
```

```bash
docker compose -f backend/docker-compose.yml restart worker
```

   `email`, `name` and `telegram_chat_id` of these rows are empty, and the links go on working.

### A9. The dashboard, and the rehearsal

`/admin`: the cards fit what waits, the services say what is and is not connected. Stop the fake Telegram and start the worker
again: «بوت تليجرام» turns red.

```bash
deploy/test/rehearsal.sh
```

## B. On the real server, with Ahmed

| # | What | Right when |
|---|---|---|
| B1 | Bot, email and Cloudflare are set (T071) | the dashboard says that the bot works; the source of an email has the site's own link and no other |
| B2 | A question from a phone (T072) | under two minutes, and the tracking page is there |
| B3 | An iPhone answers with the voice (T073) | one and ten minutes, a locked screen, a call, a file; under three minutes for one minute of voice |
| B4 | The answer on Telegram (T073) | a voice message that plays on an iPhone and an Android phone; a blocked bot is followed by an email |
| B5 | The answer by email (T074) | in the inbox at Gmail, Outlook and iCloud |
| B6 | The first three days (T075) | how many came, how old the oldest is, how many were refused for their network |
| B7 | After a month (T076) | nothing failed without being seen; the bill did not change |
