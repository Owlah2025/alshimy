# Local development

How to run alshimy.com on your own machine, create the first admin, and run the checks CI runs.

## What you need

- Docker with Compose v2
- Go (the version in `backend/go.mod`) and Node 22, only if you run the API or the web app outside
  Docker or run the tests
- ripgrep (`rg`), for `scripts/product-guard.sh`

## 1. Start the whole stack

```bash
cd backend
docker compose up -d --build
```

This starts PostgreSQL, Redis, MinIO and Mailpit, then the API (port 8080), the worker and the web
app (port 3000). The API and the worker apply the database migrations before they start. Every value
in `backend/docker-compose.yml` is a development fixture.

| Address | What it is |
|---|---|
| http://localhost:3000 | The site |
| http://localhost:3000/admin | The admin area (sign in as an admin first) |
| http://localhost:8080/readyz | API readiness |
| http://localhost:8025 | Mailpit: every email the site sends, such as verification codes |
| http://localhost:9001 | MinIO console (user and password `alshimyminio`); the image is `pgsty/minio`, a maintained MinIO build, for development and CI only |
| http://localhost:9000/alshimy-public/… | The public media bucket: published audio, PDFs and covers, readable without a signature |

MinIO holds two buckets. `alshimy-video` (`S3_BUCKET`) is private: every upload lands there first and
is checked (size, real file type, checksum, and a malware scan where a scanner is configured). Only
then does the worker copy the file to `alshimy-public` (`S3_PUBLIC_BUCKET`), under a random key, and
the admin area shows it at `PUBLIC_MEDIA_BASE_URL` + that key. In production `S3_PUBLIC_BUCKET` is an
R2 bucket with a custom domain and `PUBLIC_MEDIA_BASE_URL` is that domain over https; both are
required there.

Stop it with `docker compose down`; add `-v` to delete the database and the stored files too.

## 2. Create the first admin

The first admin is created by a command, never by sign-up. It reads the temporary password from
`BOOTSTRAP_ADMIN_PASSWORD` (there is no password flag on purpose) and refuses to create a second
admin.

```bash
cd backend
BOOTSTRAP_ADMIN_PASSWORD='choose-a-temporary-passphrase' \
docker compose exec -T -e BOOTSTRAP_ADMIN_PASSWORD api alshimy-bootstrap-admin \
  -email admin@example.com \
  -display-name "مدير الموقع" \
  -operation-id local-first-admin \
  -principal "$(whoami)@localhost"
```

It runs inside the API's container, which has all the settings it needs. The stack has the development password
screen (`PASSWORD_SCREEN_MODE=deterministic`); production uses the compromised-password check. The command prints `created Administrator …` and says the password
must be changed at first sign-in.

Then open http://localhost:3000/auth/login and sign in with that email and password. The site asks
for a new password first; after it is changed you land on `/admin`.

A student account is made through sign-up at http://localhost:3000/auth/signup. The verification
code arrives in Mailpit.

## 3. Questions to the sheikh, and the fake Telegram

A new site takes no questions. Sign in as the admin and open http://localhost:3000/admin/settings?tab=questions →
«استقبال الأسئلة», and save; then http://localhost:3000/ask shows its form. Answers by email arrive in Mailpit, whatever address was typed.

The bot is not connected unless you ask for it. This starts the stack with a Telegram that exists only in memory. The token is
made up, and nothing leaves your machine:

```bash
cd backend && TELEGRAM_BOT_TOKEN=100200300:made-up-token-for-trying-the-bot TELEGRAM_API_BASE_URL=http://127.0.0.1:8092 docker compose --profile telegram up -d --build
```

Never put the token of a real bot into this command or into a file of the repository.

You play the person at the other end with orders to the fake. This one shows what chat 7 has received:

```bash
docker compose -f backend/docker-compose.yml exec telegram-fixture wget -qO- --header 'Content-Type: application/json' --post-data '{"do":"messages","chat":7}' http://127.0.0.1:8092/do
```

`{"do":"press_start","chat":7,"payload":"…"}` presses Start, with what stands after `start=` in the address of «اربط تليجرام». All
orders are in [delivery.md](../specs/006-ask-the-sheikh/contracts/delivery.md), and a walk through everything is in
[quickstart.md](../specs/006-ask-the-sheikh/quickstart.md).

A microphone works on `localhost` without a certificate, but not on the address of your machine in the network, so a phone
cannot record an answer here.

## 4. An account and an exam in five minutes

1. As the admin: http://localhost:3000/admin/series → a series of your own with a lesson, «مكتملة» and «منشورة». Then
   http://localhost:3000/admin/exams → «اعمل اختبار», a question or two («سؤال تجريبي 1», one of them an essay), a duration and a
   number of attempts, «نشر الاختبار».
2. In a private window: http://localhost:3000/auth/signup with a name of three words and any address. The code is in Mailpit
   (http://localhost:8025). No email leaves your machine.
3. http://localhost:3000/exams → «ابدأ الاختبار», answer, «سلّم الاختبار».
4. As the admin: http://localhost:3000/admin/grading → points for the essay, «اعتماد النتيجة». In the private window the result
   stands in http://localhost:3000/me.

With the fake Telegram of section 3 «اربط تليجرام» in `/me` works too. A walk through everything is in
[quickstart.md](../specs/007-accounts-exams/quickstart.md). Never write a real question of an exam into a test, a picture or a file
of the repository.

## 5. Work on one part outside Docker

Start only the infrastructure, then run the part you are changing:

```bash
cd backend
docker compose up -d postgres redis minio minio-init mailpit
cp .env.example .env        # development values; .env is git-ignored
make migrate-up
make run-api                # API on :8080
make run-worker             # in another terminal
```

```bash
cd frontend
npm ci
npm run dev                 # http://localhost:3000, forwards /api to http://127.0.0.1:8080
```

`/styleguide` (the design tokens page) exists only in development.

## 6. Run the checks

These are the same checks CI runs (`.github/workflows/ci.yml`).

```bash
# Backend: format, build, vet, unit tests
cd backend && make ci

# Backend integration tests (needs the infrastructure from step 5)
cd backend && go test -tags=integration ./...

# Frontend: lint, types, unit tests, build
cd frontend && npm run lint && npm run typecheck && npm test && npm run build

# End-to-end and accessibility suites (needs PostgreSQL, Redis and Mailpit running, and a
# Chromium installed with `npx playwright install chromium`)
cd frontend && npx playwright test --project chromium

# The public pages (needs MinIO too): the public test data on a production build
cd frontend && npm run test:e2e:public

# Screenshots at 390×844 and 1440×900, light and dark, into frontend/screenshots/<branch>/: every
# page of the data set (frontend/e2e/visual/pages.ts), or the given paths or the given width alone
cd frontend && npm run screenshots -- /admin /styleguide
cd frontend && ALSHIMY_E2E_SEED=public npm run screenshots
cd frontend && npm run screenshots -- 390

# The layout baselines (frontend/e2e/visual/baselines/) are checked in CI only, against CI's own
# pictures of a production build; fonts render differently on other machines. To accept a new
# layout, copy the pictures of CI's Screenshots job over the baselines and set `accepted: true` in
# pages.ts, in a commit of its own, once Ahmed has accepted them.

# Repository guards
./scripts/product-guard.sh
./scripts/docs-guard.sh
./scripts/expose-guard.sh
```
