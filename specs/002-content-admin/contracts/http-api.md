# HTTP API added by 002

Base path `/api/v1`. JSON; errors as problem+json with Gradex's codes. Every `/admin/...` route
requires a session and the `CONTENT_MANAGEMENT` capability (settings and admins:
`ADMIN_OPERATIONS`); a student gets 403 `ROLE_LACKS_CAPABILITY`, a signed-out caller 401 (FR-020).
Writes take `If-Match: <version>` and answer 409 `EDIT_CONFLICT` on a mismatch (FR-010). Every write
is audited (FR-019). The builder adds each route to the frozen list in
`specs/001-foundation-shell/contracts/http-api.md`'s router test.

## Taxonomy

| Method and path | Purpose |
|---|---|
| `GET /admin/categories` · `POST /admin/categories` | list (with usage counts) · create |
| `PATCH /admin/categories/:id` · `DELETE /admin/categories/:id` | rename, reorder · delete (409 `IN_USE` with count) |
| `POST /admin/categories/order` | set the whole order |
| same five for `/admin/item-types` | standalone item types |

## Series and lessons

| Method and path | Purpose |
|---|---|
| `GET /admin/series?state=&category=&q=` | list with lesson counts and last lesson date |
| `POST /admin/series` | create (state `draft`) |
| `GET /admin/series/:id` | series with its lessons (number order) and attachments |
| `PATCH /admin/series/:id` | edit fields, cover, matn, status, award type, slug |
| `POST /admin/series/:id/state` | `{state, hidden_reason?}` publish / hide / draft |
| `DELETE /admin/series/:id` · `POST /admin/series/:id/restore` | soft delete with its lessons · restore |
| `POST /admin/series/:id/lessons` | create a lesson |
| `POST /admin/series/:id/lessons/swap` | `{a, b}` swap two numbers |

## Items (lessons and standalone)

| Method and path | Purpose |
|---|---|
| `GET /admin/items?kind=standalone&type=&category=&state=` | standalone list, newest first |
| `POST /admin/items` | create a standalone item |
| `GET /admin/items/:id` · `PATCH /admin/items/:id` | read · edit (number, title, date, description, video source + YouTube link, audio asset) |
| `POST /admin/items/:id/state` | publish / hide / draft (422 `NO_PLAYABLE_MEDIA` per `BR-C3`) |
| `DELETE /admin/items/:id` · `POST /admin/items/:id/restore` | soft delete · restore |
| `POST /admin/items/:id/attachments` · `PATCH /admin/attachments/:id` · `DELETE /admin/attachments/:id` · `POST /admin/items/:id/attachments/order` | PDFs |
| `GET /admin/trash` | deleted series and items within 30 days |

## Uploads (adapted from the kept media endpoints)

An upload is always sent to storage in 8 MiB parts (a small file is one part), so every upload can be
resumed and every abandoned one is removed by the same cleanup (FR-011, FR-015). The kept single-PUT
begin and completion routes are not mounted.

| Method and path | Purpose |
|---|---|
| `POST /admin/uploads` | `{kind: AUDIO\|DOCUMENT\|IMAGE, filename, content_type, size, client_request_id?}` → `201` with the version id, part size, expiry and the parts storage already holds. Sending the same `client_request_id` again returns the same upload, for resuming. `422` with `FILE_TOO_LARGE` or `FILE_TYPE_NOT_ALLOWED` |
| `POST /admin/uploads/:id/multipart/parts/:partNumber` | the address to send one part to |
| `GET /admin/uploads/:id/multipart` | the upload and the parts storage holds |
| `POST /admin/uploads/:id/multipart/completions` · `GET …/multipart/verification` | complete (parts and the file's SHA-256) · how the check of the stored bytes went |
| `DELETE /admin/uploads/:id/multipart` | cancel |
| `GET /admin/uploads/multipart/requests/:requestID` | the version id of an earlier `client_request_id` |
| `GET /admin/uploads/:id` | `status` `uploading\|processing\|ready\|failed`, `error`, `retryable`, `filename`, `duration_sec`, `public_url` when ready |
| `POST /admin/uploads/:id/retry` | retry a failed check or processing step without sending the file again |
| `POST /admin/uploads/:id/retry-enhancements`, `…/:id/out-of-band-scan-evidence`, `/admin/uploads/catalogue-loads` (and `/:id/completions`) | kept from 001 for spec 005 and for a deployment without ordinary upload; moved here unchanged |

The last two rows also need `ADMIN_OPERATIONS`, as they did in 001.

Every admin request that is not a `GET` also needs the site's own `Origin` and the session's CSRF
token (`X-CSRF-Token`): 403 `ORIGIN_NOT_ALLOWED` or `CSRF_FAILED`.

## Settings and admins

| Method and path | Who | Purpose |
|---|---|---|
| `GET /site-settings` | anyone | public fields: names, mosque line, channel links (no `about_text` until 003 shows it) |
| `GET /admin/site-settings` · `PUT /admin/site-settings` | admin | all fields |
| `GET /admin/admins` · `POST /admin/admins` · `DELETE /admin/admins/:email` | admin | list · add (409 `ADMIN_LIMIT`) · remove (409 `CANNOT_REMOVE_SELF`, `LAST_ADMIN`) |
