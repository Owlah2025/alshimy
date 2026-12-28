# Implementation Plan: Accounts and Exams

**Branch**: `007-accounts-exams` | **Date**: 2026-12-25 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/007-accounts-exams/spec.md`

## The parts we have, and what happens to each

The direction is: reuse what is here. Read at `ad61b42`; the code of 005 and 006 does not exist yet, so their parts are named
as their plans have them.

**Used as they are**

| Part | For what |
|---|---|
| Passwords, sessions, renewal, form protection, `CompletePasswordReset` with `activatePendingAdmin` at its end (`identity/`, `auth/`) | Everything about being signed in, and the third step of a new password |
| `digestFor`, `MaskEmail`, `NormalizeEmailOTPInput` (`identity/email_otp.go`) | Both kinds of code. The first was written with this feature in mind |
| Outbox, email loop, `email.Sender`, `cmd/email-preview` | The two emails |
| `humancheck/`, `ratelimit/` with its limits for signing in, sign-up and codes | Sign-up, sign-in, reset; a policy that exists and is unused serves the listening |
| `identity/suspension.go` | Stopping and opening an account. It has no route today |
| `adminBoundary.group`, `withVersion`, `noStore`, audit, permission sweep (001, 002) | The panel, and the model for the student's boundary |
| `publicRead`, the views, `source_guard_test.go` (003) | The public side of an exam |
| `internal/telegram`, the webhook, the fake Telegram, the ledger as a model (006) | Connecting and results |
| The day's count of emails, `service_checks`, dashboard, attention (006) | FR-005, FR-044 |
| `listening-store.ts`, `player-provider.tsx`, `useSeriesProgress` (003, 005) | Listening, with the film's own place. One place in the store chooses the box |
| `components/admin/own-sessions.tsx`, `withReturnTo`, `require-admin.ts` | «الأجهزة المفتوحة», going back, the model for `require-student.ts` |
| `components/layout/navigation.ts` and its README (009) | Opening the sections |

**Changed**

| Part | What changes | Why |
|---|---|---|
| `identity/admission.go`, `admission_otp.go` | The account is made by the code and not by the form | research R1, R2 |
| `identity/recovery.go` | The request makes a code; the code gives the one-time token | R4 |
| `identity/policy.go`, `principal.go` | The state `DELETED` instead of the waiting one; the capability `OWN_LEARNING` for students | R5, http-api.md |
| `httpapi/router.go`, `admission_foundation.go`, `cmd/api/main.go` | Two routes less, `GET`/`DELETE /sessions` also for students, as the comment there foresees | R4 |
| `ratelimit/policy.go`, `session_foundation.go`, `cmd/api/main.go` | Asking who is signed in, and the list of devices, get numbers that an exam does not use up; `/admin/ping` a name of its own; the routes under `/me` a limiter of their own | R18 |
| `email/renderer.go`, `template.go` | The second email carries a code instead of a link; words of Q14 | FR-006 |
| `settings/admins.go`, `admin_role.go` | "link" becomes "code" in comments and in the reason of the audit entry | R4 |
| `db`: guard of the encrypted addresses | May delete after seven days | R5 |
| `content/trash.go`, `content/series.go` | What happens to the exam of a series that is purged; the word before a series is set back to «مستمرة» | data-model.md |
| `publicsite/` | The exam in series, lesson, list, page, site map; the guard learns four names | FR-022–FR-024 |
| `httpapi/telegram_handlers.go`, `questions/bot.go` | `me_…` goes to the accounts before the questions are asked | R14 |
| `frontend/src/components/auth/`, `app/(auth)/auth/` | Auth and Reset artboards | FR-001–FR-008 |
| `lib/identity/restricted-navigation.ts`, `return-to.ts`, `session-rehydrator.tsx` | Public pages ask for the session only with the mark; a student lands on `/me` | R6 |
| `lib/strings.ts` | «كلمة السر»; the parts of links go | Q14 |

**Not used, although it is there**

| Part | Why |
|---|---|
| `identity_action_secrets` for the codes | Needs an account, and can never be deleted because the security events name its rows. For the one-time token after the code it is used as today |
| The queue for ending attempts | A task that is lost with Redis would leave an exam open (R9) |
| The Redis limiter for the codes of a day | It may forget; it stays in front, as today |
| Tables for questions and options, as ARCHITECTURE sketched | R8 |

**Removed**: the pages `/auth/reset/confirm` and `/auth/verify-email/*` with `verification-consumer.tsx`,
`verification-request-form.tsx` and the token from an address in `lib/identity/validation.ts`; the routes
`/email-verification-requests` and `/email-verifications`; the setting `VERIFICATION_TOKEN_TTL`; the action `verify` of the
human check; the path of an account that waits for its proof.

**Tests that hold the old way**, turned round on purpose, each named in its commit:

- *Sections that do not exist*: `navigation.test.ts` (`/exams`, `/me`), `e2e/layout.spec.ts`, `e2e/admin-access.spec.ts`,
  `return-to.test.ts` (where a student lands), `restricted-navigation.test.ts`.
- *Links and waiting accounts*: `verification-screen.test.ts`, `password-policy-and-recovery.test.ts`,
  `auth-experience.test.ts`, `fragment-token.test.ts`, `e2e/auth-password-and-recovery.spec.ts`, `e2e/human-check.spec.ts`,
  `e2e/admin-settings.spec.ts`; `admission_integration_test.go`, `recovery_integration_test.go`,
  `admission_privacy_integration_test.go`, `policy_test.go`, `human_check_test.go`, `email/repository_integration_test.go`.
- *Sessions for admins only*: the lines of `authorization_test.go` for `/sessions`.
- *Numbers of the limiter*: `policy_table_test.go`, for the two questions of research R18 and for nothing else.
- *Lists*: 001's frozen routes, `content_schema_test.go` (the modules end with `,QUESTIONS,EXAMS,STUDENTS`),
  `e2e/public/privacy.spec.ts`.

Four tests keep what they hold and only get a code in place of the link:
`TestSignUpWithAListedEmailBecomesAdminOnlyWithANewPassword`, `TestPreRegistrationCannotTakeOverAListedAdmin`,
`TestSignInWithAListedEmailStaysAStudent`, `TestARefusedAddressIsAnsweredTheSameWhetherOrNotAnAccountExists`. No other check
changes.

## Summary

The account begins with the code: a form is kept beside the code that was sent for it, and only the right code turns it into
an account. A forgotten password uses the same table. A student's boundary beside the admins' one serves the account, the
listening and the attempts. An exam is a document with a draft and unchangeable versions. An attempt lives in the database
with its end; the server gives the time, stores what the page sends under a holder and a rising number, and ends it by
itself. Three shapes decide what a student sees in each state. An admin grades essays and releases once; the result goes to
«حسابي» and to Telegram.

## Technical Context

**Language/Version**: Go 1.26.x; TypeScript 5, Node 22 (unchanged)

**Primary Dependencies**: none added

**Storage**: PostgreSQL 16, migration `0007` ([data-model.md](data-model.md)). No files

**Testing**: `go test` unit and `-tags=integration` with a moved clock and killed workers; Mailpit; the fake Telegram of 006;
Playwright with exams whose end is moved, a cut line, two browsers and a wrong clock; pictures at 390 and 1440 px, light and
dark. Real phones, bot and emails by hand (part B)

**Target Platform**: the server of 009, not bought yet; phones first for students, a computer first for the builder of an
exam (DESIGN_SYSTEM)

**Project Type**: web application (Go API + worker, Next.js)

**Performance Goals**: an answer stored under 300 ms with 200 students (SC-011); ended attempts submitted within a minute
(SC-003)

**Constraints**: 100 emails a day; the clock of a device is not trusted; everything in the browser can be read; the
repository is public

**Scale/Scope**: some hundred students, 4 admins; 44 new routes and 2 less, 9 new pages, 3 redesigned and 4 removed, 8
tables, 27 design decisions

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Product docs**: ✅ with updates. Every `[DECIDED]` rule of A, E, G and T is built as written. `BR-A6` keeps its
  decision, and one word of it ("link") waits for Ahmed (Q1); T002 does not touch it before. `[PROPOSAL]`s built: `BR-A2`'s
  numbers, `BR-A3`, `BR-A5`, `BR-D2`, `BR-E6`, `BR-E10`, `BR-E11`. Changed proposals: three tries for a new password;
  `BR-E10`'s correction is chosen by the admin. ARCHITECTURE changes: versions as documents, `email_codes` with the form in
  it, results by a ledger of their own. T002 and T003 update the documents.
- **II. Prototype**: ✅ artboards Exam, Account, Auth, Reset, AdminExam, AdminGrading, SeriesDetail, LessonDesktop, Menu,
  AdminDashboard. D1–D27 are listed for Ahmed; T067. Two drawn choices are left out because rules forbid them (D18, D19).
- **III. Reuse, no invention**: ✅ the first part of this plan. Two new packages, `exams` and `listening`. No dependency,
  service or container.
- **IV. Arabic RTL and accessibility**: ✅ existing components; the time is announced at fixed moments, colours never alone,
  radio groups and dots with names, the code is one field; axe on every new state.
- **V. Security**: ✅ two boundaries with a sweep each, one of them with a second student; answers built field by field; no
  hint about who has an account; codes counted in the database; the password again before what cannot be undone; audit
  without names. No secret, no real address in a file.
- **VI. Religious content**: ✅ no question, answer, explanation, note or comment is written by a program or by us. Tests and
  pictures use «سؤال تجريبي {n}», also where the artboards have real ones.
- **VII. Traceability and tests**: ✅ table in the spec, each task names its FR. The journey that the constitution asks for,
  "exam timer, auto-submit, essay grading and result release": T046, T052.
- **VIII. Simple, reusable**: ✅ no name in code. The points that look heavy are below.

**Post-design re-check**: ✅.

## Project Structure

### Documentation (this feature)

```text
specs/007-accounts-exams/
├── spec.md               # requirements, D1–D27, questions Q1–Q16, assumptions
├── plan.md               # this file
├── research.md           # decisions R1–R17, what was tried
├── data-model.md         # migration 0007, states, cleaning
├── contracts/
│   ├── http-api.md       # signed out, student, public, admin
│   ├── ui-routes.md      # screens and words
│   └── attempts.md       # clock, storing, submitting, grading, the message
├── quickstart.md         # how to try it on a laptop, and by hand with the real services
├── checklists/requirements.md
├── owner-checklist.md    # for Ahmed, in Egyptian Arabic
├── tasks.md
└── analysis.md
```

### Source Code (repository root)

```text
backend/
├── internal/identity/
│   ├── email_codes.go                   # new: the table, limits, decoys, tries
│   ├── signup.go                        # new: what was admission.go and admission_otp.go
│   ├── recovery.go                      # code instead of link
│   ├── student.go, deletion.go          # new: profile, name, Telegram; deleting
│   └── full_name.go                     # new: BR-A2
├── internal/exams/                      # new
│   ├── rules.go, content.go             # numbers; shape, checks, comparing two versions
│   ├── builder.go, versions.go          # draft, publishing
│   ├── attempts.go, clock.go            # start, holder, storing, submitting
│   ├── student_view.go                  # the three shapes
│   ├── grading.go, export.go
│   └── notices.go                       # the message
├── internal/listening/                  # new: one table, two routes
├── internal/publicsite/exams.go         # new
├── internal/httpapi/                    # new: student_routes, student, exam, exam_admin, student_admin handlers
├── internal/telegram/, internal/questions/bot.go, internal/dashboard/, internal/content/trash.go
├── internal/db/migrations/0007_accounts_exams.{up,down}.sql, schema.go
├── cmd/worker/exams.go                  # its loops: ends, messages, cleaning
└── cmd/e2e-seed/                        # students, exams, moving an attempt's time

frontend/src/
├── app/(auth)/auth/{login,signup,reset}/
├── app/(public)/exams/, app/(public)/exams/[slug]/
├── app/(public)/me/, app/(public)/me/attempts/[id]/
├── app/admin/exams/, app/admin/exams/[series]/, app/admin/grading/, app/admin/grading/[id]/, app/admin/students/[id]/
├── components/auth/, components/account/
├── components/exams/                    # card, rules, paper, result, review: also used by the preview
├── components/admin/exams/, components/admin/grading/, components/admin/students/
├── lib/exams/{paper-store,countdown}.ts # without a browser, with unit tests
├── lib/player/listening-store.ts, listening-sync.ts
├── lib/identity/{account-mark,require-student,full-name}.ts
└── components/layout/navigation.ts

deploy/scripts/host-check.sh, deploy/test/faults.sh, deploy/RUNBOOK.md, deploy/env/, deploy/compose.yaml
```

**Structure Decision**: rules about exams live in `internal/exams`, which knows an account only by its id; everything about
who somebody is stays in `internal/identity`. `publicsite` reads the view only.

## Order of the work

1. Documents, migration, the student's boundary (T001–T009).
2. Accounts: sign-up, new password (US1, US2), «حسابي» (US3) (T010–T022).
3. Listening on several devices (US4) (T023–T027). It needs nothing of the exams.
4. Building an exam (US5), finding it (T028–T036).
5. Taking it and the result (US6, US7) (T037–T047).
6. Grading (US8). Here M7 is done as the PRD words it (T048–T052).
7. Telegram (US9), looking after it (US10) (T053–T060).
8. Leaving and the privacy page (US11) (T061–T064).
9. Finish: load, operating, pictures (T065–T069).
10. Part B with Ahmed.

No release goes out between 2 and 8: an account that cannot be deleted must not be offered. Until then the site stays as 009
left it.

## Risks

| Risk | What is done |
|---|---|
| A student loses answers | stored every two seconds, kept in the page until confirmed, one request at a time with a number; killed at every step 100 times (T038, T039) |
| A right answer reaches the browser too early | three shapes built field by field, compared with the contract, and a marked exam searched everywhere (T041, T062) |
| An answer tells who has an account | one piece of code for real rows and decoys, the middle of 200 answers compared (T011) |
| The change of sign-up opens a door of 002 | the four tests of the admin rights stay, with a code (T014) |
| The renamed state means something else in an old binary | the release stops the old programs first, as 009 does with every migration. The way back is the backup, or the down migration while nothing uses the new state. Over a database with an account that never proved its address, 0007 itself makes such a row, so there the backup is the only way back |
| Two hundred students begin in the same minute | the limiter has room for them, also behind one address (R18, T007); measured with whole page loads (T065); questions are asked for once, storing is one short transaction |
| An essay is graded wrongly | points are kept, the page says what will be shown, any admin can take it back, the audit log has both |
| The day's emails are used up when an exam is announced | the forms say so; $20 for that month (Q10) |
| 005 or 006 changes while it is built | T001 compares |
| An answer is lost on a phone nobody tried | T074 with real phones, before the first exam that counts |

## Complexity Tracking

| Part | Why it is needed | Simpler choice, and why not |
|---|---|---|
| A line for each code beside the row of its form | the limit is about 24 hours from each code, and the form is gone earlier | a count in the row: it is forgotten with the row, and ten codes go out in some minutes |
| Rows that can never be proved (decoys) | every limit and every try must behave the same for a known address | a made-up id, as today: five tries tell the difference |
| A holder and a number for each attempt | two pages, and a request that arrives late | the last one wins: an old tab would overwrite a finished essay |
| Versions beside the draft | results must not change when the exam does (`BR-E10`) | one set of questions: a corrected question would change old results |
| A second box for listening | nothing of an account may stay on a shared computer | one box, emptied at signing out: it would take the visitor's own marks along |
| A small ledger for results | at most one message, also when a worker is killed | sending in the request: the release would wait for Telegram and fail with it |
