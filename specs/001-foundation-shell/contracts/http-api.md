# HTTP API kept by 001

Base path `/api/v1`. Request and response bodies, error shapes (problem+json), cookies, CSRF and
rate limits stay exactly as Gradex defines them today; this feature only removes endpoints and adds
one. The builder freezes the final list in this file (with methods) as the first task of the
router rebuild, and a router test asserts that no other route is registered.

## Kept (identity and health)

| Path | Purpose |
|---|---|
| `/healthz`, `/readyz` | Liveness and readiness |
| `/student-registrations` | Asks for an account. It exists only after the code, always as a `student` ([007](../../007-accounts-exams/contracts/http-api.md)) |
| `/email-verification-codes`, `/email-verification-code-resends` | The 6-digit code of a sign-up, and another one for a sign-up or a new password. 007 removed `/email-verification-requests` and `/email-verifications` |
| `/session`, `/session/bootstrap`, `/session-renewals`, `/session-revocations`, `/sessions` | Sign in, current session, renew, sign out, list and end sessions |
| `/password-changes` | Change password (and the forced change after bootstrap) |
| `/session-confirmations`, `/me` | The password once more; a student's own account ([007](../../007-accounts-exams/contracts/http-api.md)) |
| `/password-reset-requests`, `/password-reset-codes`, `/password-resets` | A new password with a 6-digit code (007) |
| `/media/uploads…`, `/media/assets…`, `/media/catalogue-loads…` | Upload intents, completions, status and retries the pipeline needs. Kept for spec 005; admin only |

## Added

| Method and path | Who | Responses |
|---|---|---|
| `GET /admin/ping` | Admin | `204` admin · `401` signed out · `403` student or any other account |

## Removed

Every other Gradex route: academic, authoring, bundles, catalog (public and admin), courses,
devices (`/me/devices`), enrollments and access, instructors, learning, metrics, moderation,
playback and media delivery, profile, reviews, roster, staff invitations, subjects, accounts admin
(`/accounts/...`, rebuilt for the admins list in spec 002).

## Frozen route list

Frozen by the router rebuild (T014). `backend/internal/httpapi/router_routes_test.go` reads the
block below and fails when the router registers any other route or misses one.

Notes from the rebuild:

- `/registration-policy-set` is gone. In Gradex it served the terms and privacy policy versions a
  student had to accept (`policy_acceptances`); research R1 and data-model.md remove policy
  acceptance, and the Auth artboard has no terms checkbox. Sign-up no longer sends
  `policy_set_id`. Raised in review-notes.md.
- Gradex had no plain `GET /me`. The signed-in account (role, display name, whether a password
  change is required) comes from `GET /session`, which the frontend already uses.
- `GET /admin/ping` shares the per-session `session-resolution` rate budget.
- Spec 002 moved the `/media/...` endpoints under `/admin/uploads/...` (T012) and adds its own
  routes here (`specs/002-content-admin/contracts/http-api.md`).

- Spec 009 puts a check that the visitor is a person before three of these routes: `POST /sessions`,
  `/student-registrations` and `/password-reset-requests` (a fourth went with 007). They need the header
  `X-Human-Check`, and answer `403 HUMAN_CHECK_FAILED` or `503 HUMAN_CHECK_UNAVAILABLE` without a good one.
  `GET /session/bootstrap` also returns `human_check.site_key`. The order of the checks and the reasons for every
  route without this one are in `specs/009-deployment/contracts/http-api.md`; a router test compares both lists.
- Spec 006 adds «اسأل الشيخ» for people without an account (`specs/006-ask-the-sheikh/contracts/http-api.md`), with the same
  check before `POST /questions`.

<!-- routes:begin -->
```
GET /healthz
GET /readyz
GET /api/v1/session/bootstrap
POST /api/v1/sessions
GET /api/v1/session
POST /api/v1/session-renewals
DELETE /api/v1/session
GET /api/v1/sessions
DELETE /api/v1/sessions
POST /api/v1/password-changes
POST /api/v1/session-confirmations
GET /api/v1/me
GET /api/v1/me/listening
GET /api/v1/me/series
POST /api/v1/me/telegram
DELETE /api/v1/me/telegram
GET /api/v1/me/exams
GET /api/v1/me/exams/:slug
POST /api/v1/me/attempts
GET /api/v1/me/attempts/:id
POST /api/v1/me/attempts/:id/holder
PUT /api/v1/me/attempts/:id/answers
POST /api/v1/me/attempts/:id/submission
POST /api/v1/me/listening
PATCH /api/v1/me
DELETE /api/v1/me
POST /api/v1/student-registrations
POST /api/v1/email-verification-codes
POST /api/v1/email-verification-code-resends
POST /api/v1/password-reset-requests
POST /api/v1/password-reset-codes
POST /api/v1/password-resets
GET /api/v1/public-questions
GET /api/v1/public-questions/search
GET /api/v1/public-questions/:number
GET /api/v1/ask
POST /api/v1/questions
POST /api/v1/questions/similar
GET /api/v1/question-track
GET /api/v1/question-track/voice
POST /api/v1/telegram/webhook
POST /api/v1/plays
GET /api/v1/admin/ping
POST /api/v1/admin/uploads
GET /api/v1/admin/uploads/multipart/requests/:requestID
GET /api/v1/admin/uploads/:id
GET /api/v1/admin/uploads/:id/multipart
GET /api/v1/admin/uploads/:id/multipart/verification
POST /api/v1/admin/uploads/:id/multipart/parts/:partNumber
POST /api/v1/admin/uploads/:id/multipart/completions
DELETE /api/v1/admin/uploads/:id/multipart
POST /api/v1/admin/uploads/:id/retry
POST /api/v1/admin/uploads/:id/out-of-band-scan-evidence
POST /api/v1/admin/uploads/catalogue-loads
POST /api/v1/admin/uploads/catalogue-loads/:id/completions
GET /api/v1/admin/categories
POST /api/v1/admin/categories
PATCH /api/v1/admin/categories/:id
DELETE /api/v1/admin/categories/:id
POST /api/v1/admin/categories/order
GET /api/v1/admin/item-types
POST /api/v1/admin/item-types
PATCH /api/v1/admin/item-types/:id
DELETE /api/v1/admin/item-types/:id
POST /api/v1/admin/item-types/order
GET /api/v1/admin/series
POST /api/v1/admin/series
GET /api/v1/admin/series/:id
PATCH /api/v1/admin/series/:id
POST /api/v1/admin/series/:id/state
DELETE /api/v1/admin/series/:id
POST /api/v1/admin/series/:id/restore
POST /api/v1/admin/series/:id/lessons
POST /api/v1/admin/series/:id/lessons/swap
POST /api/v1/admin/series/:id/sync
POST /api/v1/admin/series/:id/confirm-missing
GET /api/v1/admin/items
POST /api/v1/admin/items
GET /api/v1/admin/items/:id
PATCH /api/v1/admin/items/:id
POST /api/v1/admin/items/:id/state
POST /api/v1/admin/items/:id/video-review
DELETE /api/v1/admin/items/:id/video-upload/:assetID
POST /api/v1/admin/items/:id/video-upload/:assetID/acceptance
DELETE /api/v1/admin/items/:id
POST /api/v1/admin/items/:id/restore
POST /api/v1/admin/items/:id/attachments
POST /api/v1/admin/items/:id/attachments/order
PATCH /api/v1/admin/attachments/:id
DELETE /api/v1/admin/attachments/:id
GET /api/v1/admin/video-uploads
GET /api/v1/admin/trash
POST /api/v1/admin/youtube/video-checks
POST /api/v1/admin/youtube/playlist-previews
POST /api/v1/admin/youtube/series-imports
GET /api/v1/admin/youtube/missing
POST /api/v1/admin/youtube/confirm-missing
GET /api/v1/site-settings
GET /api/v1/home
GET /api/v1/live
GET /api/v1/categories
GET /api/v1/categories/:slug
GET /api/v1/lectures
GET /api/v1/lectures/:slug
GET /api/v1/series
GET /api/v1/series/:slug
GET /api/v1/series/:slug/lessons
GET /api/v1/series/:slug/index
GET /api/v1/series/:slug/lessons/:number
GET /api/v1/exams
GET /api/v1/exams/:slug
GET /api/v1/schedule
GET /api/v1/about
GET /api/v1/sitemap
GET /api/v1/search
GET /api/v1/items/:id/playback
GET /api/v1/admin/site-settings
PUT /api/v1/admin/site-settings
GET /api/v1/admin/schedule
POST /api/v1/admin/schedule
PATCH /api/v1/admin/schedule/:id
DELETE /api/v1/admin/schedule/:id
POST /api/v1/admin/schedule/order
GET /api/v1/admin/live
POST /api/v1/admin/live/previews
POST /api/v1/admin/live/manual
POST /api/v1/admin/live/manual/:id/stop
GET /api/v1/admin/promos
POST /api/v1/admin/promos
PATCH /api/v1/admin/promos/:id
DELETE /api/v1/admin/promos/:id
GET /api/v1/admin/questions
POST /api/v1/admin/questions/search
POST /api/v1/admin/questions/close
GET /api/v1/admin/questions/:id
DELETE /api/v1/admin/questions/:id
GET /api/v1/admin/questions/:id/voice
PUT /api/v1/admin/questions/:id/draft
POST /api/v1/admin/questions/:id/answer
PATCH /api/v1/admin/questions/:id/answer
POST /api/v1/admin/questions/:id/deliveries
PUT /api/v1/admin/questions/:id/category
POST /api/v1/admin/questions/:id/reopen
GET /api/v1/admin/exams
GET /api/v1/admin/series/:id/exam
POST /api/v1/admin/series/:id/exam
PATCH /api/v1/admin/exams/:id
DELETE /api/v1/admin/exams/:id
PUT /api/v1/admin/exams/:id/questions/:qid
DELETE /api/v1/admin/exams/:id/questions/:qid
PUT /api/v1/admin/exams/:id/order
POST /api/v1/admin/exams/:id/publication
DELETE /api/v1/admin/exams/:id/publication
DELETE /api/v1/admin/exams/:id/draft
GET /api/v1/admin/exams/:id/attempts
GET /api/v1/admin/exams/:id/attempts/file
GET /api/v1/admin/grading
GET /api/v1/admin/attempts/:id
DELETE /api/v1/admin/attempts/:id
PUT /api/v1/admin/attempts/:id/scores
POST /api/v1/admin/attempts/:id/release
POST /api/v1/admin/attempts/:id/reopening
POST /api/v1/admin/students/search
GET /api/v1/admin/students/:id
PATCH /api/v1/admin/students/:id
DELETE /api/v1/admin/students/:id
POST /api/v1/admin/students/:id/suspension
DELETE /api/v1/admin/students/:id/suspension
PUT /api/v1/admin/questions/:id/publication
DELETE /api/v1/admin/questions/:id/publication
PUT /api/v1/admin/questions/:id/featured
PUT /api/v1/admin/question-intake
GET /api/v1/admin/attention
GET /api/v1/admin/dashboard
GET /api/v1/admin/admins
POST /api/v1/admin/admins
DELETE /api/v1/admin/admins/:email
```
<!-- routes:end -->
