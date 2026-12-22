# Web routes and layouts in 001

All pages are Arabic, `lang="ar"`, `dir="rtl"`. No route has a locale segment; `/en` and `/en/*`
return 404.

## Public layout (`(public)` group) — artboards Main, HomeDesktop, Menu, NavBar, MiniPlayer

| Route | Content in 001 | Bottom-nav item active |
|---|---|---|
| `/` | Coming-soon block for the home page | الرئيسية |
| `/series` | Coming soon | السلاسل |
| `/lectures` | Coming soon | السلاسل |
| `/ask` | Coming soon | اسأل الشيخ |
| `/qa` | Coming soon | اسأل الشيخ |
| `/search` | Coming soon | بحث |
| `/schedule`, `/about`, `/exams`, `/me` | Coming soon | none |

Layout parts:

- **Mobile (< 1024 px)**: header (menu button, sheikh short name with the gold star mark, search
  button), main, footer, mini-player slot (hidden when nothing plays), bottom navigation (4
  items). Menu drawer from the start side (right in RTL) per `Menu.png`.
- **Desktop (≥ 1024 px)**: header per `HomeDesktop.png` (mark and full name, nav links
  الرئيسية · السلاسل العلمية · المحاضرات · سؤال وجواب · جدول الدروس · عن الشيخ, search,
  حسابي, اسأل الشيخ button), main in the 1200 px container, footer with three columns, bottom
  player slot (hidden when nothing plays). No bottom navigation.
- Footer: pattern background, sheikh name, mosque line, the site links, the channel links from site
  configuration (a link is hidden when its URL is empty).

## Auth pages (`(auth)` group) — kept from Gradex, new tokens only

`/auth/login`, `/auth/signup`, `/auth/reset` (and `/auth/reset/confirm`), `/auth/verify-email`,
`/auth/password-change`. Gradex paths under `(auth)` are renamed to these (`PRD.md` §3). Their
redesign to the Auth and Reset artboards is spec 007.

## Admin layout (`admin` group) — artboard AdminSidebar

| Route | Content in 001 | Sidebar item |
|---|---|---|
| `/admin` | Coming soon | الرئيسية |
| `/admin/series` | Coming soon | السلاسل والدروس |
| `/admin/import` | Coming soon | استيراد من يوتيوب |
| `/admin/questions` | Coming soon | الأسئلة |
| `/admin/ijazah` | Coming soon | طلبات الإجازة |
| `/admin/exams` | Coming soon | الاختبارات |
| `/admin/grading` | Coming soon | تصحيح المقالي |
| `/admin/templates` | Coming soon | قوالب الشهادة والإجازة |
| `/admin/live` | Coming soon | البث والإعلانات |
| `/admin/settings` | Coming soon | الإعدادات |

- Every admin route is rendered on the server only after `GET /api/v1/admin/ping` returns 204. Since
  002, a page that reads admin data is gated by the API's answer to that read (401 to sign-in, 403 to
  not-allowed), so moving between pages does not ask `ping` again.
  401 → redirect to `/auth/login?next=…`; 403 → the "not allowed" page inside the public layout.
- Sidebar: `flex: 1 1 248px` navy column; content `flex: 999 1 560px`; badges hidden in 001
  (counts arrive with their features).

## Development only

| Route | Content | Production |
|---|---|---|
| `/styleguide` | Reproduction of `Tokens.dc.html` | 404 (`APP_ENV=production`) |
