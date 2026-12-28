# Quickstart: how to see that 007 works

Part A runs on one machine with Docker. Part B runs on the real server and needs Ahmed. Results go into `review-notes.md`
(A) and `launch-record.md` (B). No email leaves the laptop: whatever address is typed, the message ends in Mailpit.

## A. On a laptop, without any account

First the stack and the first admin, as in sections 1 and 2 of [LOCAL_DEVELOPMENT.md](../../docs/LOCAL_DEVELOPMENT.md), with
the fake Telegram of 006. The token is made up.

```bash
cd backend && TELEGRAM_BOT_TOKEN=100200300:made-up-token-for-trying-the-bot TELEGRAM_API_BASE_URL=http://127.0.0.1:8092 docker compose --profile telegram up -d --build
```

One finished series with some lessons is needed: `/admin/series`.

### A1. Everything that was there still works

```bash
cd backend && go test ./... && go test -tags=integration $(go list ./... | grep -v /internal/storage)
```

```bash
cd frontend && npm run test && npx playwright test --project chromium
```

```bash
cd frontend && npm run test:e2e:public
```

By hand: an admin signs in; a question is asked and answered as in 006.

### A2. An account

1. `/auth/signup` at 390 px in a private window. Name of two words: the hint. Three words, `one@example.com`, a password.
2. Mailpit has the code. In the database there is no account yet:

```bash
docker compose -f backend/docker-compose.yml exec postgres psql -U alshimy -c "SELECT purpose, decoy, tries, sends FROM email_codes" -c "SELECT count(*) FROM accounts WHERE role = 'STUDENT'"
```

3. Reload the page, enter the code: «أهلًا …», and `/me` shows the name.
4. In another private window sign up with the same address and any name: the same page, the same words, nothing in Mailpit.
   Five wrong codes: the same end as for a new address.
5. Two windows, one new address, two names and passwords. Enter the code of the second email in the second window: name and
   password are those of the second window. The first window cannot finish any more.

### A3. A new password

1. `/auth/reset` with `one@example.com`: code, a new password. The old window is signed out. Sign in with the new one.
2. With an address nobody has: the same page, nothing in Mailpit.
3. As an admin add `two@example.com` to the admins; then make an account with it: it is a student. Reset its password: now it
   opens `/admin`.

### A4. Build an exam

1. `/admin/exams` → «اعمل اختبار» for the finished series. Three questions, one of each kind, «سؤال تجريبي 1» to «3».
2. «نشر الاختبار» without a duration: it says so. Set 2 minutes, 3 attempts, publish.
3. In the preview answer something: the browser's tools show no request.
4. The page of the series has the card, `/exams` the exam. Look at the source of `/exams/{series}`: no question.

### A5. Take it

1. As the student: «ابدأ الاختبار», the window, start. In the browser's tools, look at the answer with the questions: no
   right one, no explanation, no notes.
2. Answer, wait for «محفوظ», reload: everything is there, and the time went on.
3. Switch the network off in the tools, write: «لسه ما اتحفظش». On again: «محفوظ».
4. Open the attempt in a second browser with the same account: the first one says that it is open elsewhere. «كمّل هنا».
5. Set the computer's clock three hours forward and back: the time that is left does not jump.
6. Close the browser and wait. After the end and half a minute `/me` says «بانتظار التصحيح».

### A6. When something stops

1. Start a second attempt after grading the first (A7). Stop the API for 20 seconds while writing:

```bash
docker compose -f backend/docker-compose.yml stop api && sleep 20 && docker compose -f backend/docker-compose.yml start api
```

   The page says that nothing is stored, then stores it.
2. Stop the worker, let the time end with the browser closed, then open `/me`: it is submitted all the same.

That nothing is lost when a program is killed at any step cannot be seen by hand; T038 and T039 do it 100 times.

### A7. Grade

1. `/admin/grading`: the attempt with name and the known points. Give points, close the page, open it: they are there. As the
   student look at `/me`: still waiting.
2. «اعتماد النتيجة»: the student sees points, comment and verdict. With enough points also the right answers.
3. In `/admin/exams/{series}?tab=attempts` take it back: «بتتراجع». Release it again.
4. «تنزيل CSV»: open it in a spreadsheet program.

### A8. Change a published exam

1. Change a word of a question and publish: «تصليح كتابة». The old attempt shows the new word, with the old points.
2. Change the right answer and publish: a new version. The old attempt is as it was.

### A9. Telegram

1. `/me` → «اربط تليجرام». From the address that opens copy what follows `start=`, and give the order of 006:

```bash
docker compose -f backend/docker-compose.yml exec telegram-fixture wget -qO- --header 'Content-Type: application/json' --post-data '{"do":"press_start","chat":7,"payload":"me_…"}' http://127.0.0.1:8092/do
```

2. The open page says that it is connected. Release a result: `{"do":"messages","chat":7}` shows one message.

### A10. Listening

1. Without an account listen to a lesson for a minute, mark another one. Sign in: both are in `/me` and in the series.
2. In a second browser with the same account the lesson goes on at the same place, and the series says how many are heard.
   Then a lesson with our film and a sound file by hand: each of them goes on at its own place.
3. Sign out while a lesson plays: it stops, `localStorage` has no `alshimy.listening.account.v1` and no `alshimy.player.v1`,
   and the two marks of the device are there.
4. As a visitor, with the network tab open, play a lesson: no request to `/me`.

### A11. Leave

1. `/me` → «امسح حسابي» with the password. The second browser is signed out. Then:

```bash
docker compose -f backend/docker-compose.yml exec postgres psql -U alshimy -c "SELECT status, email, display_name, telegram_chat_id FROM accounts WHERE status = 'DELETED'" -c "SELECT count(*) FROM exam_attempts"
```

2. The same address makes a new account; it is empty.

### A12. The rehearsal

```bash
deploy/test/rehearsal.sh
```

## B. On the real server, with Ahmed

| # | What | Right when |
|---|---|---|
| B1 | The release (T071) | nobody's account changed; accounts with short names are counted |
| B2 | An account on a phone (T072) | under two minutes; the code is in the inbox and the keyboard offers it |
| B3 | A result on Telegram (T073) | one message with a button |
| B4 | A trial exam on two phones (T074) | locked, called, without a line, closed: what was stored is what was typed |
| B5 | The first real exam (T075) | ten people first; the first evening is looked at |
| B6 | After a month (T076) | the fullest day of emails, refused codes, deleted attempts, the bill |
