<!--
Sync Impact Report
- Version change: (Gradex constitution, moved to docs/history/gradex-constitution.md) → 1.0.0
  This is the first constitution of alshimy.com. It replaces the inherited Gradex one rather than
  amending it.
- Principles (all new for this project):
  I. The Product Docs Are Authoritative
  II. The Prototype Is the Visual Contract (NON-NEGOTIABLE)
  III. Reuse Gradex, Remove What Is Not Needed, Invent Nothing
  IV. Arabic-Only, RTL, Accessible, Mobile-First
  V. Server-Enforced Rules, Security and Privacy
  VI. Religious Content Integrity (NON-NEGOTIABLE)
  VII. Business-Rule Traceability and Tests
  VIII. Simple Now, Reusable for the Next Sheikh
- Added sections: Technology and Operations Constraints; Development Workflow and Review;
  Governance.
- Removed sections: every Gradex principle (access grants, entitlements, bilingual UI, instructor
  portal, payments) — none of them apply to this product.
- Templates:
  ✅ .specify/templates/plan-template.md — Constitution Check lists the gates for I–VIII
  ✅ .specify/templates/spec-template.md — adds "Design References" and "Business Rules" sections
  ✅ .specify/templates/tasks-template.md — adds the visual check and doc-sync tasks to Polish
  ✅ CLAUDE.md, AGENTS.md, README.md — rewritten for alshimy.com
  ✅ .claude/skills/speckit-* — generic; no agent-specific names to change
- Deferred: none.
-->

# alshimy.com Constitution

alshimy.com is the website of Sheikh Ahmed bin Ali Al-Shimi, who teaches at Masjid Al-Dafrawi. It
is built from the Gradex codebase. This constitution governs how it is specified, built and
reviewed.

## Core Principles

### I. The Product Docs Are Authoritative

`docs/product/` is the single source of truth: `PROJECT_VISION.md` (direction), `PRD.md` (scope,
pages, milestones), `BUSINESS_RULES.md` (rules with `BR-` identifiers), `ARCHITECTURE.md` (system
design and the Gradex reuse map), `DESIGN_SYSTEM.md` (tokens and components) and
`OPERATIONS_COSTS.md` (services and budget).

- A spec, plan, task or commit MUST NOT contradict these documents. A conflict MUST be raised and
  the document updated (or the change dropped) before the code lands.
- Items tagged `[DECIDED]` are binding. Items tagged `[PROPOSAL]` or `[ASSUMPTION]` are the working
  default: a spec MAY build them, but MUST name them so Ahmed can see and change them.
- Gradex material (`docs/` outside `docs/product/`, `docs/history/`) is history. It explains the
  code; it never decides anything for this product.

**Rationale**: Ahmed builds with AI agents across separate sessions. The docs are the only memory
those sessions share; if code drifts from them, nobody notices until it is expensive.

### II. The Prototype Is the Visual Contract (NON-NEGOTIABLE)

The prototype in `design/` was approved by Ahmed on 2026-12-18. Built screens MUST look like it.

- Every UI task MUST name the artboard it builds (`design/prototype/<Name>.dc.html`) and MUST match
  its layout, hierarchy, Arabic copy, icons, states and spacing.
- Components MUST use the design tokens in `DESIGN_SYSTEM.md` (Tailwind `sh.*` ramp and the
  semantic HSL variables). Raw hex values in component code are not allowed.
- Text in square brackets in the prototype is a placeholder for real content (Principle VI).
- **Visual acceptance**: a slice that changes a screen MUST attach Playwright screenshots of that
  screen at 390 × 844 and 1440 × 900, in light and dark, rendered with fixtures that mirror the
  prototype's sample data, next to the matching `design/screens/*.png`. The reviewer compares them.
- A difference from the prototype is either a bug to fix or a design decision listed in the review
  for Ahmed to accept. A screen or state the prototype does not draw follows the nearest drawn
  pattern and is listed the same way.
- Once Ahmed accepts a built screen, its screenshots become committed visual baselines, and later
  slices MUST NOT change them without saying so in the review.

**Rationale**: Ahmed asked for the built site to look exactly like the prototype he approved.
Without pictures in every review, small drift in spacing, colour and type accumulates unseen.

### III. Reuse Gradex, Remove What Is Not Needed, Invent Nothing

- Before building anything, check whether Gradex already has it (`ARCHITECTURE.md` reuse map:
  auth with email codes, Resend email, R2 storage, HLS pipeline and player, job queue, audit log,
  rate limits). Adapt it rather than writing a second version.
- Gradex code this product does not use (payments, marketplace, bundles, instructors, academic
  catalogue, entitlements, device trust, playback protection, English locale) MUST be deleted, not
  hidden behind flags.
- A new dependency, service or infrastructure piece needs a written reason in the plan and an
  entry in `ARCHITECTURE.md`.
- The system stays a modular monolith: one Go API, one Next.js web app, one PostgreSQL database.

**Rationale**: Ahmed's instruction: take from Gradex everything needed, invent nothing new, and
drop what is not needed. Dead code still has to be maintained, secured and understood.

### IV. Arabic-Only, RTL, Accessible, Mobile-First

- The interface is Arabic only, `dir="rtl"`, with logical CSS properties (start/end, not
  left/right). There is no language switcher and no English route.
- Mobile (390 px) is designed first; desktop (1440 px) follows the desktop artboards. Light and dark
  themes are both required.
- Public pages meet WCAG 2.2 AA: text contrast ≥ 4.5:1, touch targets ≥ 44 px, visible focus,
  labelled controls, keyboard operation, `prefers-reduced-motion` respected.
- Arabic search normalises hamza forms, taa marbuta, alef maqsura and diacritics
  (`ARCHITECTURE.md`).
- Performance targets in `PRD.md` §7 are acceptance criteria, not wishes.

**Rationale**: The audience is Arabic speakers who mostly listen on phones. An RTL or contrast
mistake is a broken page for them, not a cosmetic issue.

### V. Server-Enforced Rules, Security and Privacy

- Access is denied by default. Every admin action is checked on the server and written to the audit
  log. A hidden button is never a permission check.
- Limits in `BUSINESS_RULES.md` are enforced on the server: 2 questions per email per Cairo day,
  the exam deadline, at most 4 admins, the last admin cannot be removed, ijazah approval by name.
- Public forms use Cloudflare Turnstile and rate limits. Askers' data follows the retention rules
  (`BR-D`). Emails are sent only for the uses in `BR-T1`.
- Never commit secrets, `.env` files, credentials, production configuration or real user data.
- Never weaken a security, authorisation or validation check, or the test that guards it, to get a
  green run.
- There is no 2FA for admins (decided 2026-12-18); the compensating controls in
  `ARCHITECTURE.md` (login rate limits, Turnstile, session list with sign-out everywhere, audit log)
  are required.

**Rationale**: Every admin holds full power over the sheikh's content and students' records, and
the site collects emails from the public. Rules that live only in the UI are bypassed by anyone with
a browser console.

### VI. Religious Content Integrity (NON-NEGOTIABLE)

- Nobody — no developer, agent, seed script, template or feature — may write, paraphrase or
  generate the sheikh's words: answers, fatwas, biography, lesson descriptions, ijazah wording,
  certificate wording or announcements. That content comes only from an admin.
- Code, seeds, emails, templates and the UI use clearly marked placeholders such as
  `[نص الإجازة كما يكتبه الشيخ]` wherever such content is not yet supplied.
- Quran and hadith text appears only as entered by an admin. The product has no AI-generated
  religious content: no automatic summaries, answers, translations or transcripts.
- Sample data that mirrors the prototype MAY appear in test fixtures. It MUST NOT be seeded into
  staging or production.

**Rationale**: Words attributed to a scholar carry religious weight. A fabricated sentence shown in
his name harms him and the people who trust him, and cannot be taken back once read.

### VII. Business-Rule Traceability and Tests

- Specs, tasks and tests cite the `BR-` rules they implement. A rule change updates
  `BUSINESS_RULES.md` first.
- Every acceptance criterion names how it is verified: unit, integration, end-to-end or visual.
- Required end-to-end journeys (each ships with the slice that builds it): ask → answer delivered
  by email and Telegram; the daily question limit; exam timer, auto-submit, essay grading and
  result release; certificate issue and ijazah approval → PDF; YouTube import and sync; live hero
  switching.
- Quality gate before merge: Go formatting, vet and tests; TypeScript type check, lint and tests;
  Playwright suites for the touched journeys; CI green. No stubs, swallowed errors or debug code.

**Rationale**: The riskiest behaviour here is rules (limits, timers, approvals) and delivery to
real people. Those break silently unless a test watches them.

### VIII. Simple Now, Reusable for the Next Sheikh

- Build one site with one database. Do not build multi-tenancy.
- Anything specific to this sheikh (names, channels, mosque, colours, templates, limits) lives in
  `site_settings`, configuration or uploaded assets, never in code, so a second sheikh can run a
  second instance of the same code (`ARCHITECTURE.md` §12).

**Rationale**: The long-term plan is a platform for many sheikhs, but the first site must ship
first. Keeping sheikh-specific values out of code is cheap now and saves a rewrite later.

## Technology and Operations Constraints

- Stack (inherited from Gradex): Go API, Next.js 15 with Tailwind and shadcn tokens, PostgreSQL,
  Redis-backed jobs, Cloudflare R2, Docker Compose, Caddy, GitHub Actions CI.
- Hosting: one VPS dedicated to sheikh sites; Cloudflare for DNS, proxy, R2, Turnstile; Resend for
  email; YouTube Data API within the daily quota budget in `ARCHITECTURE.md`. Monthly cost stays
  within the scenarios in `OPERATIONS_COSTS.md` unless Ahmed approves more.
- Schema changes ship only as versioned migrations. Destructive operations need a written policy.
- Calls to outside services (YouTube, Telegram, Resend, R2, PDF rendering) are logged, retried only
  when the call is idempotent, and their failures are visible on the admin dashboard.

## Development Workflow and Review

- **Slices**: work is split into numbered SpecKit features in `specs/` that follow the milestones in
  `PRD.md` §8. Each feature goes through specify → clarify (when needed) → plan → tasks → analyze →
  implement.
- **Seats**: each slice has a builder and a reviewer, in separate sessions. Whoever builds a slice
  never reviews it, and nobody approves their own work.
- **Review**: the reviewer checks an exact commit range (`<base>..<head>`) against the spec, this
  constitution, the cited `BR-` rules, the tests and — for UI — the screenshots from Principle II.
  The review ends with exactly one line: `VERDICT: APPROVE` or `VERDICT: REQUEST_CHANGES`.
- **Ahmed signs off** every listed design decision and every change to a `[DECIDED]` rule.
- **Docs move with the code**: a slice that changes behaviour described in `docs/product/` updates
  that document in the same commit range.
- Commits follow Conventional Commits (`feat:`, `fix:`, `chore:`, `docs:`, `test:`, `refactor:`).

## Governance

This constitution overrides any other practice in the repository. The product docs (Principle I)
decide what is built; this document decides how.

**Amendments**: an amendment is proposed by editing this file through `/speckit-constitution`, which
regenerates the Sync Impact Report and updates the templates and guidance files that depend on it.
Ahmed approves every amendment before it is merged.

**Versioning** (semantic):
- MAJOR: a principle is removed or redefined so that work that complied before no longer complies.
- MINOR: a principle or section is added, or guidance is materially expanded.
- PATCH: wording and clarifications that change no requirement.

**Compliance**: every plan passes the Constitution Check in `.specify/templates/plan-template.md`
before research and again after design. Every review checks the slice against Principles I–VIII.
An exception needs a row in the plan's Complexity Tracking table and Ahmed's approval.

**Version**: 1.0.0 | **Ratified**: 2026-12-18 | **Last Amended**: 2026-12-18
