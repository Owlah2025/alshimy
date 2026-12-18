# HTTP API kept by 001

Base path `/api/v1`. Request and response bodies, error shapes (problem+json), cookies, CSRF and
rate limits stay exactly as Gradex defines them today; this feature only removes endpoints and adds
one. The builder freezes the final list in this file (with methods) as the first task of the
router rebuild, and a router test asserts that no other route is registered.

## Kept (identity and health)

| Path | Purpose |
|---|---|
| `/healthz`, `/readyz` | Liveness and readiness |
| `/registration-policy-set` | Password and registration rules for the sign-up form |
| `/student-registrations` | Sign up (always creates a `student`) |
| `/email-verification-requests`, `/email-verification-codes`, `/email-verification-code-resends`, `/email-verifications` | Email verification by 6-digit code |
| `/session`, `/session/bootstrap`, `/session-renewals`, `/session-revocations`, `/sessions` | Sign in, current session, renew, sign out, list and end sessions |
| `/password-changes` | Change password (and the forced change after bootstrap) |
| `/password-reset-requests`, `/password-resets` | Password reset |
| `/me` | The signed-in account: id, email, display name, role |
| `/media/assets/:id/completions` and the upload-intent endpoints the pipeline needs | Kept for spec 005; admin only |

## Added

| Method and path | Who | Responses |
|---|---|---|
| `GET /admin/ping` | Admin | `204` admin · `401` signed out · `403` student or any other account |

## Removed

Every other Gradex route: academic, authoring, bundles, catalog (public and admin), courses,
devices (`/me/devices`), enrollments and access, instructors, learning, metrics, moderation,
playback and media delivery, profile, reviews, roster, staff invitations, subjects, accounts admin
(`/accounts/...`, rebuilt for the admins list in spec 002).
