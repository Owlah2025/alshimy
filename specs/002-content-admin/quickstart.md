# Quickstart and validation: Content Admin (002)

Prerequisite: the 001 local stack (`docs/LOCAL_DEVELOPMENT.md`) and a signed-in admin. The stack now
also creates the public bucket (`S3_PUBLIC_BUCKET`) in MinIO and serves it at
`PUBLIC_MEDIA_BASE_URL`.

## 1. A series with audio lessons (US1, SC-001)

In `/admin/series`: create the علم «عقيدة», the series «شرح كتاب التوحيد» (draft), lessons 1–3 with
dates, an MP3 each (`backend/internal/media/testdata/` gets small silent MP3 fixtures generated with ffmpeg in this feature), then publish the
lessons and the series.

Expected: each lesson shows its file and duration; publishing a lesson with no audio and no YouTube
link is refused (`BR-C3`); `/admin/series/<id>` matches `design/screens/AdminContent.png`.

## 2. Files are public only after publishing (FR-014)

```bash
curl -s localhost:8080/api/v1/admin/uploads/<versionId>   # as admin: public_url present
curl -sI "$PUBLIC_MEDIA_BASE_URL/<key>"                  # 200 audio/mpeg
```

Expected: the public URL serves the file; no public API returns it while the lesson is a draft.

## 3. Resume (SC-002)

Upload a 200 MB MP3, cut the network in the browser's dev tools at ~40%, restore it. Then close the
tab in the middle and choose the same file again. Or let the suite do both:

```bash
cd frontend && ALSHIMY_E2E_AUDIO_MB=200 npm run test:e2e -- admin-upload-resume
```

Expected: the upload continues from the last finished part, and no part is sent twice.

## 4. Bulk audio (US3, SC-003)

```bash
cd frontend && npm test -- --test-name-pattern "bulk audio matching"
```

Expected: ≥ 38 of the 40 fixture names match without correction; conflicts and unmatched names are
flagged. Then drop 5 fixture MP3s on a series in the browser and confirm.

## 5. Standalone items and taxonomy (US4)

Create one محاضرة, one موعظة, one خطبة; add a type «درس عام»; try deleting a used علم (refused with
the count).

## 6. Settings and admins (US5, SC-007)

Change the mosque line and the YouTube link in `/admin/settings`, reload `/`: header, menu and footer
show the new values. Add `second@example.com` (pending), sign up with it, open `/admin`
(refused), set a new password from `/auth/reset` and its email, sign in, open `/admin` (allowed).
Try a fifth admin (refused), removing yourself (refused), removing the last active admin (refused).

## 7. Permissions and audit (FR-019, FR-020, SC-004, SC-005)

```bash
cd backend && go test ./internal/httpapi/ -run 'TestAuthorization|IsDeniedOnEveryProtectedRoute|TestEveryAdminMutation'
cd backend && go test -tags=integration ./internal/content/... ./internal/settings/...
```

Expected: every new route refuses students (403) and signed-out callers (401); every write produced
one audit event naming the admin.

## 8. Full checks and pictures

```bash
cd backend && gofmt -l . && go vet ./... && go test -race ./...
cd frontend && npm run lint && npm run typecheck && npm test
cd frontend && npm run screenshots -- /admin/series /admin/series/<fixture> /admin/series/<fixture>/bulk-audio /admin/settings
```

Expected: all pass; pictures sit next to `AdminContent.png` and `AdminSettings.png` in the review
notes; CI green, Lighthouse ≥ 85 on `/` and `/admin`.
