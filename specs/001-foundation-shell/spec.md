# Feature Specification: Foundation Shell

**Feature Branch**: `001-foundation-shell`

**Created**: 2026-12-18

**Status**: Draft

**Input**: User description: "001 foundation shell: turn the Gradex codebase into the alshimy.com
shell with the approved look. Strip everything this product does not use and rename the project;
keep what later milestones reuse; build the design foundation (tokens, fonts, pattern, components,
public and admin layouts, a living style guide, a screenshot harness). Done when the shell runs
locally, Arabic-only RTL, CI green. Deployment is spec 009."

## Context

The repository starts as an unchanged copy of Gradex, a paid course marketplace. alshimy.com is a
free, public, Arabic-only site for one sheikh. This feature is milestone M1 of `PRD.md` §8 without
deployment, plus the design foundation that every later screen is built on. It ships no content
features: series, lessons, questions, exams and awards come in specs 002–008.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - The site opens with the sheikh's identity and the approved look (Priority: P1)

Ahmed starts the site on his machine and opens it on a phone-sized and a desktop-sized window. He
sees an Arabic, right-to-left site carrying the sheikh's name, with the header, menu, bottom
navigation and footer exactly as in the approved prototype, in light and dark.

**Why this priority**: It is the first thing Ahmed can see and judge, and every later page sits
inside this frame. If the frame drifts from the prototype, every page drifts with it.

**Independent Test**: Start the site locally, open the home address at 390 × 844 and at
1440 × 900, in light and dark, and compare with `design/screens/Main.png`, `Menu.png`, `NavBar.png`
and `HomeDesktop.png` (header and footer areas).

**Acceptance Scenarios**:

1. **Given** the site is running, **When** a visitor opens the home address on a 390 px wide
   screen, **Then** they see the mobile header (menu button, sheikh name with the gold star mark,
   search button), the bottom navigation with four items (الرئيسية, السلاسل, اسأل الشيخ, بحث) with
   الرئيسية active, and the footer with the pattern background, all matching the prototype.
2. **Given** the mobile layout, **When** the visitor taps the menu button, **Then** the menu drawer
   opens as in `Menu.png`: sheikh name and mosque line, the eight navigation items with their
   icons, the dark-mode switch, the admin entry, and the حسابي and اسأل الشيخ buttons; it closes
   with the close button, the Escape key or a tap outside.
3. **Given** a screen 1024 px wide or more, **When** the visitor opens any public page, **Then** the
   desktop header from `HomeDesktop.png` replaces the mobile header and bottom navigation, and the
   desktop footer is shown.
4. **Given** the visitor switches to dark mode in the menu, **When** they reload or open another
   page, **Then** dark mode stays on; **Given** they never chose, **Then** the site follows the
   device setting.
5. **Given** a navigation item whose page is built in a later spec, **When** the visitor follows
   it, **Then** they land on a page inside the same layout that says the section is coming soon,
   never on an error page or an English page.
6. **Given** any page, **When** its address is requested with an English locale prefix (for
   example `/en/...`), **Then** the site answers "not found".

---

### User Story 2 - Only admins reach the admin area, which has the approved sidebar (Priority: P1)

Ahmed signs in with the admin account created during setup and opens the admin area. He sees the
admin sidebar from the prototype. A student account cannot open it.

**Why this priority**: Spec 002 (content management) is built inside this admin frame and on this
permission model. Getting roles right now removes a whole class of later security bugs.

**Independent Test**: Create the first admin with the setup command, sign in, open the admin area
at 1440 × 900 and compare with `design/screens/AdminSidebar.png` and the sidebar in
`AdminDashboard.png`; then sign in as a student and try the same address.

**Acceptance Scenarios**:

1. **Given** an empty database, **When** the operator runs the setup command with Ahmed's email,
   **Then** exactly one admin account exists and can sign in (password set on first sign-in, as in
   Gradex).
2. **Given** a signed-in admin, **When** they open the admin area, **Then** they see the sidebar
   with its ten items in the prototype's order (الرئيسية, السلاسل والدروس, استيراد من يوتيوب,
   الأسئلة, طلبات الإجازة, الاختبارات, تصحيح المقالي, قوالب الشهادة والإجازة, البث والإعلانات,
   الإعدادات) and the عرض الموقع link; the current item is highlighted; items whose screens come
   later open a coming-soon page inside the admin layout.
3. **Given** a signed-in student or a visitor who is not signed in, **When** they request any admin
   page or admin data, **Then** the server refuses (the visitor is sent to sign in; the student gets
   "not allowed"), whatever the page shows.
4. **Given** the account model, **When** any account is created or changed, **Then** its role is
   either admin or student; no other role can be stored or granted.

---

### User Story 3 - The codebase holds only what alshimy.com needs (Priority: P1)

A builder opening the repository for spec 002 finds a product named alshimy with no marketplace,
payment, instructor, academic-catalogue, entitlement, device-trust or playback-protection code,
and every check passes.

**Why this priority**: Every later spec builds on this code. Leftover Gradex features would have to
be understood, secured and maintained for nothing (constitution III).

**Independent Test**: Search the code outside `docs/history/` for the removed capabilities and for
the old product name; run the full local checks and CI.

**Acceptance Scenarios**:

1. **Given** the repository after this feature, **When** a reviewer searches application code,
   configuration, database schema and tests for the removed capabilities listed in FR-001, **Then**
   nothing remains except the history under `docs/history/`.
2. **Given** the repository, **When** a reviewer searches for "gradex" (any case) outside
   `docs/history/` and the README's starting-point note, **Then** there are no matches.
3. **Given** a fresh clone and an empty database, **When** the local stack starts and the database
   schema is applied, **Then** the schema contains only the tables the kept capabilities need, and
   the API, worker and web app start without errors.
4. **Given** a push to the repository, **When** CI runs, **Then** every job passes.

---

### User Story 4 - Builders can check their screens against the prototype (Priority: P2)

A builder working on a later spec opens a style-guide page that shows the design tokens and
components exactly like the prototype's design-system page, and runs one command that saves
screenshots of any page at the two sizes and two themes for the review.

**Why this priority**: It is the tool that enforces constitution principle II on every later slice.
The site works without it, so it follows the P1 stories.

**Independent Test**: Open the style-guide page and compare it with `design/screens/Tokens-1.png`,
`Tokens-2.png` and `Tokens-3.png`; run the screenshot command for the home page and check that four
pictures are produced.

**Acceptance Scenarios**:

1. **Given** a development or test environment, **When** a builder opens the style-guide page,
   **Then** it shows the light and dark colour sets, the type scale, radii and spacing, the icon
   set and the components (buttons, badges, input, lesson row, hero strip, mini player) as in the
   Tokens artboard.
2. **Given** a production build, **When** anyone requests the style-guide page, **Then** the site
   answers "not found".
3. **Given** a list of pages, **When** the builder runs the screenshot command, **Then** it saves,
   for each page, pictures at 390 × 844 and 1440 × 900 in light and dark, with web fonts loaded and
   animations off, named so they can be matched to `design/screens/`.
4. **Given** the same code and data, **When** the command runs twice, **Then** the pictures are the
   same.

### Edge Cases

- A screen between 391 px and 1023 px wide (a tablet): the mobile layout widens to fill it with the
  content column capped at the prototype's container width; this in-between size is not drawn, so
  it is listed as a design decision in the review.
- A visitor with reduced motion: the menu drawer and theme change appear without animation.
- Web fonts fail to load: text falls back to a system Arabic font with the same sizes; nothing
  overlaps.
- A long sheikh or mosque name in settings: the header and sidebar truncate it on one line with an
  ellipsis; the full name stays available to screen readers.
- A signed-in admin opens the public site: the public layout shows no admin chrome except the
  admin entry in the menu.
- An admin account's role is changed to student while signed in: the next admin request is refused.
- Gradex data: there is none; the database starts empty and no Gradex data is migrated.
- A kept Gradex test asserts a security property (sessions, rate limits, password policy,
  audit): it stays and passes; it is removed only if it exercises a removed capability.

## Requirements *(mandatory)*

### Functional Requirements

**Strip and rename**

- **FR-001**: The system MUST NOT contain these Gradex capabilities in code, schema, configuration,
  scripts, tests or user interface: payments, purchases, refunds, pricing, coupons, bundles,
  marketplace catalogue, instructors and the instructor portal, staff invitations for instructors,
  the academic catalogue (institutions, programs, subjects, curricula, subject demand), enrollments,
  entitlements and course-access grants, device trust and device sessions, protected or signed
  playback and download protection, office hours, reported-content moderation, contact-phone and
  WhatsApp collection, GCC compliance export and consent flows, the English locale and language
  switching, and Gradex-only operational scripts, tools and test suites.
- **FR-002**: The system MUST keep, working and tested, the capabilities later specs reuse: email
  and password accounts with email codes for verification and password reset; sessions and sign
  out (including signing out everywhere); password policy; the admin bootstrap command; the audit
  log; transactional email through the production provider and a local mail catcher; the
  background job queue, outbox and worker; object storage (R2 in production, a local equivalent in
  development); the media processing pipeline and the HLS video player without protection
  (`BR-C6`); rate limiting; health checks; configuration and secret handling; structured logging.
- **FR-003**: Accounts MUST have exactly one of two roles, admin or student (`BR-A6`). Every admin
  capability MUST be checked on the server (constitution V).
- **FR-004**: The product name MUST be alshimy everywhere outside `docs/history/`: code module
  paths, package names, application and container names, environment variable prefixes, page
  titles, email sender names and metadata.
- **FR-005**: The web app MUST be Arabic only: every page is `lang="ar"` and `dir="rtl"`, addresses
  carry no locale segment, and English-prefixed addresses return "not found" (`BR-G1`).
- **FR-006**: The database schema MUST start from one fresh baseline that creates only what the
  kept capabilities need and applies cleanly to an empty database; Gradex's migration history is
  not carried forward.
- **FR-007**: Gradex documents still under `docs/` MUST move to `docs/history/gradex/`, and code
  comments that cite Gradex specs MUST be updated or removed.
- **FR-008**: One command MUST start the full local stack (database, cache, mail catcher, object
  storage, API, worker, web app), and a short guide MUST explain how to create the first admin.

**Design foundation** (constitution II; `DESIGN_SYSTEM.md`)

- **FR-009**: The web app MUST implement the colour tokens of `DESIGN_SYSTEM.md` §2 for light and
  dark, the type scale of §3 (Amiri for display and headings, IBM Plex Sans Arabic for everything
  else, served from the site itself), and the radii, spacing and motion of §4. Components MUST use
  the tokens only.
- **FR-010**: Theme MUST follow the device setting until the visitor chooses light or dark in the
  menu; the choice MUST persist across visits on that device and MUST NOT flash the wrong theme on
  load.
- **FR-011**: The Islamic pattern (`design/assets/pattern-gold-soft.svg`) MUST appear only on hero,
  page-header and footer surfaces, as in the prototype (§5).
- **FR-012**: Icons MUST be the thin outline set of §6 at the prototype's sizes.
- **FR-013**: The base components MUST be restyled to match the Tokens artboard: buttons (primary,
  gold, secondary, ghost, destructive), badges (status, live, علم), text input, textarea, select,
  tabs and segmented control, switch, card, chip, and the focus ring.
- **FR-014**: The public layout MUST match the prototype: mobile header, menu drawer, bottom
  navigation with an active state, footer, and a mini-player slot above the bottom navigation that
  stays hidden while nothing plays; on screens 1024 px and wider, the desktop header, desktop
  footer and a bottom player slot.
- **FR-015**: The admin layout MUST match the AdminSidebar artboard, with the active item
  highlighted, count badges that stay hidden when there is nothing to count, and the sidebar
  stacking above the content on narrow screens as in the prototype.
- **FR-016**: Pages not built yet MUST show a coming-soon page inside the right layout. The home
  page shows the public layout with a short coming-soon block until spec 003 builds it. The wording
  of these blocks is not in the prototype and MUST be listed as a design decision for Ahmed.
- **FR-017**: The sheikh's name, the mosque line, channel links and the site name MUST come from one
  site configuration source with defaults, never from component code (`BR-G7`, constitution VIII).
  Spec 002 moves them into admin-editable settings.
- **FR-018**: A style-guide page MUST reproduce the Tokens artboard in development and test
  environments and MUST return "not found" in production.
- **FR-019**: A screenshot command MUST save pictures of any list of pages at 390 × 844 and
  1440 × 900 in light and dark, deterministically (fixed clock, animations off, fonts loaded), into
  a folder named for the review.
- **FR-020**: The existing sign-in, sign-up, email-verification and password-reset pages MUST keep
  working and take the new tokens. Their full redesign to the Auth and Reset artboards, including
  the three-part name (`BR-A1`), is spec 007.
- **FR-021**: Public and admin layouts MUST meet WCAG 2.2 AA: contrast, 44 px touch targets,
  visible focus, a skip-to-content link, landmarks, a labelled menu dialog that traps focus and
  returns it on close.

**Quality**

- **FR-022**: Kept security tests (sessions, password policy, rate limits, audit, admin
  authorisation) MUST stay and pass; only tests of removed capabilities are deleted.
- **FR-023**: CI MUST run backend formatting, vet and tests, frontend type check, lint and tests,
  and the layout screenshot checks, and MUST pass.

### Key Entities

- **Account**: a person who can sign in. Email, password credential, display name, role (admin or
  student), status, timestamps.
- **Session**: a signed-in device for an account; can be ended one by one or all at once.
- **Audit entry**: who did what, to what, when.
- **Site configuration**: the sheikh's name, mosque line, site name and channel links, with
  defaults; becomes admin-editable in spec 002.

## Design References *(mandatory for features with UI)*

- **NavBar** (`design/prototype/NavBar.dc.html`): bottom navigation — active state for each item.
- **Menu** (`Menu.dc.html`): menu drawer — open state, dark-mode switch.
- **MiniPlayer** (`MiniPlayer.dc.html`): slot styling only; the player itself is spec 003.
- **Main** (`Main.dc.html`): mobile header and footer only (the home content is spec 003).
- **HomeDesktop** (`HomeDesktop.dc.html`): desktop header, footer and bottom player slot only.
- **AdminSidebar** (`AdminSidebar.dc.html`) and the sidebar inside **AdminDashboard**: admin layout,
  `active` state per item.
- **Tokens** (`Tokens.dc.html`, pictures `Tokens-1/2/3.png`): the style-guide page.
- Not drawn, listed as design decisions: the coming-soon block (public and admin), tablet widths
  391–1023 px, the "not allowed" page for students.

## Business Rules *(mandatory)*

- **BR-G1**: Arabic only, RTL.
- **BR-G2**: public content needs no account — the public layout works signed out.
- **BR-G6**: admin actions are audited (the audit log is kept).
- **BR-G7**: sheikh identity comes from configuration, never from code.
- **BR-A4**: password reset by a 6-digit email code (kept from Gradex; redesigned in 007).
- **BR-A6**: two account types only, admin and student.
- **BR-C6**: R2 media is public — playback protection is removed.
- **BR-T1**: email only for codes and answers — Gradex's other transactional emails are removed.
- Working defaults built here: `[PROPOSAL]` desktop layout from 1024 px; `[PROPOSAL]` fonts served
  from the site itself.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Side by side with the prototype pictures, Ahmed accepts the header, menu, bottom
  navigation, footer, admin sidebar and style-guide page at 390 and 1440 px in light and dark, with
  every difference either fixed or accepted as a listed design decision.
- **SC-002**: A searcher finds zero occurrences of the removed capabilities and of the old product
  name outside the history folder.
- **SC-003**: A new builder goes from a fresh clone to a running local site with a signed-in admin
  in under 15 minutes by following the guide.
- **SC-004**: 100% of CI jobs pass on the final commit of the slice.
- **SC-005**: Automated accessibility checks of the public and admin layouts report zero WCAG 2.2
  AA violations.
- **SC-006**: Running the screenshot command twice on the same commit produces identical pictures
  for every page and size.
- **SC-007**: Every admin page and admin data request made by a student or a signed-out visitor is
  refused in tests.

## Assumptions

- Deployment, domain and production services are spec 009; this feature runs locally and in CI.
- Gradex has no Cloudflare Turnstile. Because admins have no 2FA, constitution V requires Turnstile on
  sign-in and sign-up; spec 009 adds it (Ahmed, 2026-12-22; it was spec 007) and MUST NOT deploy without it. This feature keeps
  Gradex's sign-in rate limits, session list and sign-out everywhere.
- No Gradex data is migrated; the database starts empty.
- Gradex's email verification and password reset already use emailed codes; if either uses a link
  instead, the plan keeps it working and spec 007 switches it to a code.
- The mobile admin layout (`Admin.dc.html`, tabs for questions, ijazah and live) is built with the
  questions inbox in spec 006; this feature builds the desktop admin layout, which stacks on narrow
  screens.
- The home content, players, series and every other screen belong to specs 002–008.
- Tablet widths and the coming-soon wording are design decisions Ahmed reviews in this slice.
