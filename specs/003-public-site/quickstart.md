# Quickstart and validation: Public Site (003)

Prerequisite: the local stack of `docs/LOCAL_DEVELOPMENT.md` with migration 0003, a signed-in admin in one browser and
a private window as the visitor. In the examples `API=localhost:8080/api/v1`.

Tests of public pages run with `npm run test:e2e:public`. It loads the public test data (`ALSHIMY_E2E_SEED=public`) and builds
the site for production first, because the development server cannot show a page that is served from a copy (research R3).

## 1. Nothing unpublished is public (US1, SC-002, SC-003)

```bash
cd backend && go test ./internal/httpapi/ -run PublicSweep -v                      # every address has a case
cd backend && go test -tags=integration ./internal/httpapi/ -run PublicSweep -v    # nothing gets out
cd frontend && npm run test:e2e:public -- visibility --trace off
```

By hand: publish a series with lessons 1–3, open lesson 2 as the visitor, hide it as the admin, reload.

Expected: 404 (`curl -sI` shows the status); the series says two lessons; «الدرس التالي» on lesson 1 leads to 3; search
does not find it; `/sitemap.xml` does not name it. Unhide the lesson and hide the **series**: lessons 1–3 all answer 404.
`/x/y` answers 404 with the site's header and footer.

With JavaScript turned off: series, lessons and `/x/y` can be read; the hidden lesson's address answers 404 with an empty
page, which is the known limit (contracts/ui-routes.md).

```bash
cd frontend && npm run test:e2e:public -- no-js --trace off
```

## 2. Browse and listen on a phone (US2, SC-001)

At 390 px: `/` → a series → a lesson.

Expected: three taps to sound; the YouTube frame appears only after the press (Network tab: no request to a YouTube
address before it); «صوت فقط» stops the video; ±15 s, seek and speed work with the keyboard; «تحميل MP3» saves a file:

```bash
curl -sI "<audio url from the page>" | grep -i content-disposition   # attachment; filename*=UTF-8''...
```

## 3. The audio goes on and remembers (US3, SC-004)

Start a lesson, open `/`, `/schedule`, `/lectures`, `/search`, `/about`: no gap. Close the browser, open the site: the
small player offers the lesson, paused, at its place. Hide that lesson as the admin and reload: the small player is gone.

On a real iPhone and a real Android phone (first tried right after T033): lock the screen during a lesson. Expected:
title, sheikh's name, play, pause, ±15 s. Write the phone models and the result in review-notes.md.

## 4. Home (US4)

Compare `/` with `design/screens/Main.png` and `HomeDesktop.png` (promo state). Then, on an empty database: only the
name and the footer; no empty frames. No اسأل الشيخ card in either case.

## 5. Lectures and علوم (US5)

`/lectures?type=sermon`, an item, `/category/<slug>`. Expected: filters survive a reload and the back button.

## 6. Search (US6, SC-005)

```bash
cd backend && go test -tags=integration ./internal/publicsite/ -run Search -v
for q in 'الصلاه' 'صلاة' 'الصَّلاة'; do curl -sG "$API/search" --data-urlencode "q=$q" | jq '.lessons.total'; done
```

Expected: the same number three times. After 60 quick requests: 429, and the page shows its message.

## 7. Schedule (US7, SC-009)

As the admin on a phone: الإعدادات → الجدول → an entry → any notice text, "cancelled", until this Thursday.

Expected: `/schedule` shows the notice in the red box and greys the entry; `/` greys it too. The fixed-clock test covers
the day after: `go test -tags=integration ./internal/schedule/ -run NoticeEnds`. As a student, the same request answers 403.
The page says that the times follow the prayers in Cairo, and nothing about the admin.

## 8. About (US8)

On a database that was only migrated: `/about` has no «ترجمة الشيخ» section, `/schedule` has no mosque card, and no public
page shows a text in square brackets:

```bash
cd frontend && npm run test:e2e:public -- about --trace off
```

Save two paragraphs with `<b>` in them: both paragraphs show, and `<b>` is visible as text. Fill the mosque's name only: the
card shows the name, without an address line and without «الخريطة».

## 9. Speed and access (SC-006–SC-008)

```bash
cd frontend
npm run test:e2e:public -- a11y --trace off
ALSHIMY_E2E_SEED=public ALSHIMY_E2E_FRONTEND_MODE=production npx playwright test --project lighthouse --trace off
```

## 10. The whole gate

Accepted pictures: against `main`, only `/`, `/#menu`, `/series` and the four settings screens changed (FR-041).

`gofmt`, `go vet`, `go test -race ./...`, integration tests, `npm run lint`, `typecheck`, `test`, `build`, Playwright
(both runs), `scripts/docs-guard.sh`, `scripts/product-guard.sh`, `scripts/expose-guard.sh`; CI green.
