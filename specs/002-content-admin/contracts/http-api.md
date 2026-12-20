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

| Method and path | Purpose |
|---|---|
| `POST /admin/uploads` | `{kind: AUDIO\|DOCUMENT\|IMAGE, filename, content_type, size}` → upload intent (single or multipart) |
| multipart part URLs, completion, abort, status | the kept 001 media endpoints, renamed under `/admin/uploads/...` |
| `GET /admin/uploads/:versionId` | status `uploading\|processing\|ready\|failed`, error, duration, public URL when ready |
| `POST /admin/uploads/:versionId/retry` | retry a failed processing step |

## Settings and admins

| Method and path | Who | Purpose |
|---|---|---|
| `GET /site-settings` | anyone | public fields: names, mosque line, channel links (no `about_text` until 003 shows it) |
| `GET /admin/site-settings` · `PUT /admin/site-settings` | admin | all fields |
| `GET /admin/admins` · `POST /admin/admins` · `DELETE /admin/admins/:email` | admin | list · add (409 `ADMIN_LIMIT`) · remove (409 `CANNOT_REMOVE_SELF`, `LAST_ADMIN`) |
