# Review notes: 001 Foundation Shell

Builder notes for the reviewer. The builder does not approve this slice.

Commit range: `9c6c5ad..001-foundation-shell` (`main` at `9c6c5ad`). Tasks T001–T071 and T073 are
done; T072 waits for Ahmed's approval of the layouts.

## Baseline before any change (T002)

Taken on 2026-12-18 on `main` at `9c6c5ad` (the Gradex code, unchanged), with Go 1.27.5 (the
module declares `go 1.26.5`) and Node 22.24.0.

| Check | Result |
|---|---|
| `cd backend && go build ./...` | pass |
| `go vet ./...` | pass |
| `go vet -tags=integration ./...` | pass |
| `go test ./...` | pass (33 packages with tests, all `ok`) |
| `cd frontend && npm ci` | pass |
| `npm run typecheck` | pass |
| `npm run lint` | pass, no warnings |
| `npm test` | pass (1080 tests, 0 failures) |

Integration suites on `main` at `9c6c5ad`, against local PostgreSQL 16 and Redis 7: all `ok`.

## What could not run in the builder's sandbox

- **Browsers.** Browser downloads are switched off in the sandbox, so Playwright (the e2e, a11y and
  layout suites), the screenshots and Lighthouse ran only in CI on the pull request. Their results are
  below and in the CI run.
- **MinIO.** The three real-S3 tests in `internal/storage` need MinIO, whose images are no longer on
  Docker Hub (see question 1). Every other integration package ran locally and passes.
- **Docker image builds** run in CI (Images job).

## Screenshots (T068)

SCREENSHOTS_PLACEHOLDER

## Differences from the prototype

Fixed while building: none left open that the build could settle alone. Each item below is either
how the build differs from a picture on purpose, or a choice the prototype does not show.

### Design decisions for Ahmed

1. **Coming-soon wording.** Every page whose feature comes later shows one card: an hourglass icon,
   the badge «قريبًا», the page's own title, «نجهّز هذه الصفحة الآن، وستكون متاحة قريبًا.» and
   «العودة إلى الرئيسية». The admin variant says «هذا القسم من لوحة التحكم قيد البناء، وسيُتاح في
   مرحلة قادمة.» and links back to the dashboard. The prototype draws no such page. So `/` shows this
   card, not the Main artboard's home content (spec 003); only the header, footer and navigation of
   `/` are comparable with `Main.png` and `HomeDesktop.png`.
2. **Tablet widths 391–1023 px.** The phone layout (header, menu, bottom navigation) is used up to
   1023 px, and the desktop layout from 1024 px, as the routes contract says. Between 391 and 1023 the
   phone layout stretches; the content keeps the 1200 px container with 20–24 px side padding, and the
   menu opens as a 390 px panel from the right over a dimmed page.
3. **The not-allowed page.** A signed-in student who opens `/admin` lands on `/not-allowed` inside
   the public layout: a shield icon, «هذه الصفحة للأدمن فقط», «حسابك لا يملك صلاحية الدخول إلى لوحة
   التحكم. لو كنت أدمن، سجّل الدخول بحساب الأدمن.», and two buttons, «العودة إلى الرئيسية» and
   «تسجيل الدخول بحساب آخر».
4. **The menu's dark-mode switch** is the site's switch component (50×30, green when on, as
   DESIGN_SYSTEM.md §8 says). The Menu artboard draws it 46×28 with a navy track.
5. **The menu's admin entry** «لوحة التحكم (للأدمن)» shows to every visitor, as drawn; the admin
   gate decides who gets in.
6. **«عن الشيخ» icon in the menu.** lucide-react 0.417 has no mosque icon, so the menu uses
   `Landmark`. The styleguide draws the prototype's own mosque path.
7. **Footer.** Below 1024 px it is the Main artboard's footer: the sheikh's name and the channel
   links. With no channel URL configured (the default) it shows only the name. The desktop footer
   leaves out «التحقق من إجازة» because `/verify` is not a route yet, and hides the channels column
   when no channel URL is set.
8. **Header and bottom navigation positions.** The phone header sticks to the top and the bottom
   navigation is fixed to the bottom; the page keeps 64 px free at the bottom so the footer is never
   under the navigation. The artboard is a fixed 844 px frame, so it does not show scrolling.
9. **Dark theme of parts the prototype draws only in light.** Headings use the foreground colour,
   secondary nav text the muted foreground, and navy bands (footer, menu header, admin sidebar) stay
   navy. New tokens: `--heading`, `--nav-muted`, `--chevron`, `--on-navy-muted`, `--on-navy-border`.
10. **Sign-in redirect parameter.** A signed-out visitor on `/admin/settings` goes to
    `/auth/login?returnTo=%2Fadmin%2Fsettings`. The contract says `?next=`; the kept sign-in code
    already uses `returnTo` everywhere, so the build keeps one name.

## Questions for Ahmed

1. **Which S3 image for local development and CI?** MinIO no longer publishes images on Docker Hub
   (`minio/minio` is gone) and quay.io refuses anonymous pulls. The compose file and the CI Storage
   job point at `quay.io/minio/minio` and fail until this is decided. Options: the community fork
   `pgsty/minio`, the frozen `bitnamilegacy/minio`, or a Cloudflare R2 test bucket (production uses
   R2). I did not try a fork without your word.
2. **Scope of the product guard.** Quickstart §4 as written matches `docs/product/`, `specs/`,
   `CLAUDE.md` and `.specify/`, which name Gradex on purpose (the reuse map, the history), and
   `bundler` in `tsconfig.json`. `scripts/product-guard.sh` therefore skips those documents and
   matches the removed-capability words as whole words. Is that the scope you want?
3. **Five Gradex rate-limit policies that only tests use** (`StudentPurchaseRequestsPolicy`,
   `ProtectedLearningProgressPolicy`, `ProtectedLearningProgressSourcePolicy`,
   `ProtectedLearningReportPolicy`, `PublicPreviewPolicy`). Their tests also prove how the limiter
   behaves (local fallback, concurrency, retry-after). I kept them rather than delete rate-limit tests.
   Delete them and rewrite those tests against a policy this site uses, or keep them until the
   feature that adds the site's own limits?
4. **Three seeded e2e accounts, not two.** The seeder makes the admin, the student, and a bootstrap
   admin with a forced password change, which the kept forced-password-change suite needs. T016 says
   one admin and one student.
5. **Role names.** Roles are stored as `ADMIN` and `STUDENT` (the kept code and enum); data-model.md
   writes `admin`/`student`. The database refuses any other role, and a trigger refuses changing a
   role after creation. Keep both?
6. **Sign-up no longer asks to accept terms.** Gradex served a "registration policy set" (terms and
   privacy) at sign-up; the contract called it the password and registration rules. I removed it with
   its production approval flag. Should sign-up show terms later?
7. **The whole protected media delivery layer is deleted.** T008 said to delete the gated parts; all
   of Gradex's delivery was course- and entitlement-gated, so nothing public was left. Public delivery
   is spec 003. `internal/admin/audit_context.go` (course and lesson names for audit rows) went too,
   though T009 listed it as kept, because everything it resolved is gone.
8. **The "password reset done" email is removed** (BR-T1: email only for the code, answers and
   reset).
9. **`GET /api/v1/admin/ping` shares the session-resolution rate budget**, and there is no `GET /me`
   (the existing `GET /api/v1/session` returns the account). Both are noted in
   contracts/http-api.md.
10. **Quickstart steps that do not run as written.** Step 2 says `docker compose exec api
    bootstrap-admin --email … prints a one-time password`; the command lives in the proof image and
    reads the password from `BOOTSTRAP_ADMIN_PASSWORD` (no password flag, on purpose).
    docs/LOCAL_DEVELOPMENT.md shows the working command. Step 3 runs no test without
    `-tags=integration`. Should I correct quickstart.md?
11. **Lighthouse runs through `npx lighthouse@12`** in CI only, so it is not a project dependency.
    Acceptable under "no new dependencies"?

## Changes a reviewer should look at closely

- `requireCapability` in `internal/httpapi/middleware.go`: while device code was being removed, the
  `identity.Authorize` decision was lost for a moment; the authorization sweep tests caught it and it
  is restored. Every protected route is in the sweep (`authorization_test.go`).
- Production now refuses every `changeme…` secret (session, anonymous cookie, CSRF, limiter, outbox,
  OTP pepper, S3). Gradex checked only the playback secret, which is gone.
- `scripts/expose-guard.sh` lost the boundaries of deleted files (devices, load-test capture,
  contact reminder, staff invitation, e2e media diagnostic) and kept every check on code that remains.
- The baseline migration seeds the one row Gradex's migration 0017 stamped
  (`transactional_email_activation`); a schema-only dump had dropped it.
- Built binaries (`backend/api`, `backend/worker`) were committed once by mistake; history was
  rewritten before the pull request, and `.gitignore` now covers them.
- `docker-compose.yml`: the worker shares Mailpit's network so the loopback-only Mailpit rule holds;
  the web image forwards `/api` only when built with `ALSHIMY_PROXY_API=1`.

## Lighthouse, mobile (T069)

LIGHTHOUSE_PLACEHOLDER

## Quickstart results (T071)

Run in the builder's sandbox on 2026-12-19 unless marked CI.

QUICKSTART_PLACEHOLDER

## Deleted tests (T070)

416 test files were deleted, every one with the capability it covered. No test of a kept capability
(sessions, password policy, compromised-password check, rate limits, audit, admin authorisation) was
deleted or weakened; the checks for those still run:

- Sessions: `internal/httpapi/session_*_test.go`, `internal/identity/session*_test.go`.
- Password policy and the compromised-password check: `internal/identity/password*_test.go`,
  `hibp*_test.go`, `credential_test.go`, `cmd/api/compromised_source_test.go`.
- Rate limits: `internal/ratelimit/*_test.go` (all kept, see question 3).
- Audit: `internal/admin/audit_test.go` (new).
- Admin authorisation: `internal/httpapi/authorization_test.go`, `admin_ping_test.go`,
  `internal/identity/policy_test.go`, `internal/db/schema_test.go` (roles).

Changed, not weakened: tests that named the removed instructor role now use another non-existent
role (`TEACHER`); the database still refuses every role but `ADMIN` and `STUDENT`, and the test that
the role type holds exactly those two is unchanged. `identity/admission_test.go` tested only the
removed policy-set resolver. `httpapi/transactional_email_integration_test.go` held only helpers for
deleted suites.

Grouped by the removed capability each file's name points to:

<details><summary>Gradex schema chain, rollbacks and migration probes (replaced by one baseline) — 15 files</summary>

- `backend/cmd/api/redis_tls_fixture_integration_test.go`
- `backend/cmd/api/schema42_recovery_probe_integration_test.go`
- `backend/cmd/migrate/active_processing_kind_rollback_integration_test.go`
- `backend/cmd/migrate/enhancement_recovery_rollback_integration_test.go`
- `backend/cmd/migrate/supervised_schema_41_rollback_integration_test.go`
- `backend/cmd/migrate/supervised_schema_42_rollback_integration_test.go`
- `backend/internal/db/migrate_0059_self_publication_integration_test.go`
- `backend/internal/db/schema_34_to_38_chain_integration_test.go`
- `backend/internal/db/schema_41_enhancement_recovery_foundation_integration_test.go`
- `backend/internal/db/schema_42_active_processing_kind_integration_test.go`
- `backend/internal/db/schema_45_auto_enhancement_recovery_integration_test.go`
- `backend/internal/db/trusted_validation_migration_integration_test.go`
- `backend/internal/legacymigrate/mapping_load_test.go`
- `backend/internal/legacymigrate/migrate_integration_test.go`
- `backend/internal/legacymigrate/no_revision_integration_test.go`

</details>

<details><summary>Instructors, staff, invitations, roster, instructor and academic profiles — 35 files</summary>

- `backend/internal/httpapi/profile_integration_test.go`
- `backend/cmd/api/t108_staff_lifecycle_integration_test.go`
- `backend/internal/httpapi/instructor_handlers_test.go`
- `backend/internal/httpapi/instructor_roster_integration_test.go`
- `backend/internal/httpapi/staff_contract_test.go`
- `backend/internal/httpapi/t059_shared_instructor_integration_test.go`
- `backend/internal/httpapi/t6_instructor_experience_integration_test.go`
- `backend/internal/identity/invitation_integration_test.go`
- `backend/internal/identity/staff_invitation_email_integration_test.go`
- `backend/internal/instructorprofile/repository_test.go`
- `backend/internal/learning/t058_t059_integration_test.go`
- `backend/internal/legacymigrate/t5_t6_bridge_integration_test.go`
- `frontend/e2e/t8b-staff-invitation-lifecycle.spec.ts`
- `frontend/e2e/v2-instructor-experience.spec.ts`
- `frontend/src/components/instructor/announcement-validation.test.ts`
- `frontend/src/components/instructor/builder-steps.test.ts`
- `frontend/src/components/instructor/change-request-state.test.ts`
- `frontend/src/components/instructor/instructor-surface-contracts.test.ts`
- `frontend/src/components/instructor/instructor-workflow-guards.test.ts`
- `frontend/src/components/instructor/lesson-archive-model.test.ts`
- `frontend/src/components/instructor/lesson-copy-model.test.ts`
- `frontend/src/components/instructor/lesson-move-model.test.ts`
- `frontend/src/components/instructor/lesson-public-preview.test.ts`
- `frontend/src/components/instructor/lesson-release-model.test.ts`
- `frontend/src/components/instructor/lesson-resource-upload.test.ts`
- `frontend/src/components/instructor/lesson-video-upload.test.ts`
- `frontend/src/components/instructor/public-preview-upload.test.ts`
- `frontend/src/components/instructor/publication-mode.test.ts`
- `frontend/src/components/instructor/resumable-upload-copy.test.ts`
- `frontend/src/components/instructor/resumable-upload-session.test.ts`
- `frontend/src/components/instructor/revision-workflow.test.ts`
- `frontend/src/components/instructor/smart-matching.test.ts`
- `frontend/src/components/instructor/submission-readiness.test.ts`
- `frontend/src/components/instructor/upload-manager.test.ts`
- `frontend/src/components/instructor/version-history-model.test.ts`

</details>

<details><summary>Purchases, pricing, bundles, entitlements, access grants — 31 files</summary>

- `backend/cmd/e2e-seed/access_ends_test.go`
- `backend/cmd/migrate/direct_purchase_grant_migration_integration_test.go`
- `backend/cmd/migrate/manual_purchase_rollback_integration_test.go`
- `backend/internal/access/grant_test.go`
- `backend/internal/access/invitation_test.go`
- `backend/internal/entitlement/evaluate_integration_test.go`
- `backend/internal/entitlement/evaluate_test.go`
- `backend/internal/entitlement/production_exclusion_test.go`
- `backend/internal/httpapi/access_invariants_test.go`
- `backend/internal/httpapi/access_routes_integration_test.go`
- `backend/internal/httpapi/admin_pricing_integration_test.go`
- `backend/internal/httpapi/admin_pricing_routes_test.go`
- `backend/internal/httpapi/bundle_purchase_integration_test.go`
- `backend/internal/httpapi/d102_student_order_integration_test.go`
- `backend/internal/httpapi/entitlement_operations_integration_test.go`
- `backend/internal/httpapi/grant_concurrency_integration_test.go`
- `backend/internal/httpapi/learning_access_side_effects_integration_test.go`
- `backend/internal/httpapi/purchase_confirmation_expiry_integration_test.go`
- `backend/internal/httpapi/purchase_flow_integration_test.go`
- `frontend/e2e/bundle-stack-and-admin.spec.ts`
- `frontend/e2e/bundles-offers-v1.spec.ts`
- `frontend/e2e/manual-purchase-flow.spec.ts`
- `frontend/e2e/s5-access-ends.spec.ts`
- `frontend/e2e/s5-expired-entitlement.spec.ts`
- `frontend/e2e/t8a-entitlement-lifecycle.spec.ts`
- `frontend/e2e/uxi-access-accessibility.spec.ts`
- `frontend/src/components/access/access-state.test.ts`
- `frontend/src/components/learning/pending-access-summary.test.ts`
- `frontend/src/lib/api/access-problems.test.ts`
- `frontend/src/lib/api/access.test.ts`
- `frontend/src/lib/api/entitlement-operations.test.ts`

</details>

<details><summary>Seeder fixtures for removed features — 8 files</summary>

- `backend/cmd/e2e-seed/beta_loadtest_fixtures_test.go`
- `backend/cmd/e2e-seed/beta_loadtest_sessions_test.go`
- `backend/cmd/e2e-seed/loadtest_fixtures_test.go`
- `backend/cmd/e2e-seed/loadtest_sessions_test.go`
- `backend/cmd/e2e-seed/rotating_students_test.go`
- `backend/cmd/e2e-seed/t8c_lifecycle_fixtures_test.go`
- `backend/cmd/e2e-seed/v2_fixtures_test.go`
- `backend/cmd/e2e-seed/v3_fixtures_test.go`

</details>

<details><summary>Trusted devices — 14 files</summary>

- `backend/cmd/e2e-seed/device_security_students_test.go`
- `backend/internal/db/schema_38_device_cutover_integration_test.go`
- `backend/internal/db/schema_43_auto_device_replacement_integration_test.go`
- `backend/internal/httpapi/device_routes_test.go`
- `backend/internal/identity/device_cutover_integration_test.go`
- `backend/internal/identity/device_integration_test.go`
- `backend/internal/identity/device_release_failure_integration_test.go`
- `backend/internal/identity/device_release_path_integration_test.go`
- `backend/internal/identity/device_remediation_integration_test.go`
- `backend/internal/identity/device_rollback_compat_integration_test.go`
- `backend/internal/identity/device_session_test.go`
- `backend/internal/identity/device_test.go`
- `frontend/e2e/device-security.spec.ts`
- `frontend/src/lib/api/e2e-device-students.test.ts`

</details>

<details><summary>Catalog, courses, sections, lessons, academic taxonomy, subjects — 157 files</summary>

- `backend/cmd/e2e-seed/preview_institutions_test.go`
- `backend/internal/academic/importer/importer_integration_test.go`
- `backend/internal/academic/manifest/manifest_test.go`
- `backend/internal/academic/profile_entitlement_isolation_integration_test.go`
- `backend/internal/academic/profile_integration_test.go`
- `backend/internal/academic/subject_code_identity_integration_test.go`
- `backend/internal/academic/subject_code_permanence_integration_test.go`
- `backend/internal/academic/subject_requests_integration_test.go`
- `backend/internal/catalog/academic_identity_test.go`
- `backend/internal/catalog/announcements_test.go`
- `backend/internal/catalog/approval_pricing_integration_test.go`
- `backend/internal/catalog/asset_validation_integration_test.go`
- `backend/internal/catalog/bundle_delete_integration_test.go`
- `backend/internal/catalog/bundle_integration_test.go`
- `backend/internal/catalog/catalog_integration_test.go`
- `backend/internal/catalog/catalog_test.go`
- `backend/internal/catalog/d5_revision_integrity_integration_test.go`
- `backend/internal/catalog/instructor_pricing_integration_test.go`
- `backend/internal/catalog/instructor_publication_integration_test.go`
- `backend/internal/catalog/lesson_archive_integration_test.go`
- `backend/internal/catalog/lesson_copy_integration_test.go`
- `backend/internal/catalog/lesson_move_integration_test.go`
- `backend/internal/catalog/lesson_public_preview_integration_test.go`
- `backend/internal/catalog/lesson_release_integration_test.go`
- `backend/internal/catalog/lesson_video_upload_integration_test.go`
- `backend/internal/catalog/lifecycle_directory_integration_test.go`
- `backend/internal/catalog/lifecycle_integration_test.go`
- `backend/internal/catalog/media_binding_hardening_integration_test.go`
- `backend/internal/catalog/owned_list_live_title_integration_test.go`
- `backend/internal/catalog/pricing_integration_test.go`
- `backend/internal/catalog/pricing_test.go`
- `backend/internal/catalog/public_preview_upload_integration_test.go`
- `backend/internal/catalog/reordering_integration_test.go`
- `backend/internal/catalog/revision_restore_integration_test.go`
- `backend/internal/catalog/revision_restore_test.go`
- `backend/internal/catalog/section_listing_integration_test.go`
- `backend/internal/catalog/stream_ready_delivery_harness_integration_test.go`
- `backend/internal/catalog/stream_ready_publication_integration_test.go`
- `backend/internal/catalog/t4a_academic_identity_integration_test.go`
- `backend/internal/catalog/t4a_future_schema_integration_test.go`
- `backend/internal/catalog/t4c_audience_integration_test.go`
- `backend/internal/catalog/t4e_review_projection_integration_test.go`
- `backend/internal/catalog/taxonomy_integration_test.go`
- `backend/internal/catalog/taxonomy_test.go`
- `backend/internal/catalog/thumbnail_integration_test.go`
- `backend/internal/catalogpublic/academic_discovery_integration_test.go`
- `backend/internal/catalogpublic/bundle_integration_test.go`
- `backend/internal/catalogpublic/catalogpublic_test.go`
- `backend/internal/catalogpublic/lesson_preview_projection_integration_test.go`
- `backend/internal/catalogpublic/preview_projection_integration_test.go`
- `backend/internal/catalogpublic/repository_integration_test.go`
- `backend/internal/catalogpublic/search_analytics_test.go`
- `backend/internal/catalogpublic/t4a_academic_course_compatibility_integration_test.go`
- `backend/internal/db/academic_catalog_migration_integration_test.go`
- `backend/internal/db/course_academic_identity_migration_integration_test.go`
- `backend/internal/db/schema_46_lesson_public_preview_integration_test.go`
- `backend/internal/db/student_academic_profile_migration_integration_test.go`
- `backend/internal/db/subject_code_identity_migration_integration_test.go`
- `backend/internal/httpapi/academic_catalog_integration_test.go`
- `backend/internal/httpapi/academic_import_integration_test.go`
- `backend/internal/httpapi/academic_profile_integration_test.go`
- `backend/internal/httpapi/admin_taxonomy_integration_test.go`
- `backend/internal/httpapi/admin_taxonomy_routes_test.go`
- `backend/internal/httpapi/authoring_integration_test.go`
- `backend/internal/httpapi/catalog_public_academic_integration_test.go`
- `backend/internal/httpapi/catalog_public_convergence_integration_test.go`
- `backend/internal/httpapi/catalog_public_integration_test.go`
- `backend/internal/httpapi/catalog_public_test.go`
- `backend/internal/httpapi/lesson_preview_manifest_integration_test.go`
- `backend/internal/httpapi/lesson_video_upload_completion_test.go`
- `backend/internal/httpapi/subject_code_identity_integration_test.go`
- `backend/internal/httpapi/subject_demand_integration_test.go`
- `backend/internal/httpapi/t4b_academic_course_creation_integration_test.go`
- `backend/internal/httpapi/t4b_instructor_academic_integration_test.go`
- `backend/internal/httpapi/t4c_audience_integration_test.go`
- `backend/internal/httpapi/t4d_subject_requests_integration_test.go`
- `backend/internal/httpapi/v3_p2b_api_integration_test.go`
- `backend/internal/httpapi/v3_p3_academic_integration_test.go`
- `backend/internal/httpapi/v3_p4_section_commerce_integration_test.go`
- `backend/internal/httpapi/v3_p5_lesson_release_integration_test.go`
- `backend/internal/httpapi/v3_p5_section_scope_integration_test.go`
- `backend/internal/httpapi/v3_p6_lesson_archive_integration_test.go`
- `backend/internal/httpapi/v3_p6_lesson_move_integration_test.go`
- `backend/internal/learning/coursehome_integration_test.go`
- `backend/internal/learning/coursehome_test.go`
- `backend/internal/media/delivery_lesson_preview_integration_test.go`
- `backend/internal/media/delivery_lesson_preview_ttl_test.go`
- `backend/internal/media/lesson_fixture_integration_test.go`
- `frontend/e2e/d102-curriculum-reordering.spec.ts`
- `frontend/e2e/instructor-authoring-workflow.spec.ts`
- `frontend/e2e/instructor-course-roster.spec.ts`
- `frontend/e2e/landing-study-plan-production.spec.ts`
- `frontend/e2e/landing-study-plan-subjects.spec.ts`
- `frontend/e2e/media-authoring/course-thumbnail-failure.spec.ts`
- `frontend/e2e/media-authoring/course-thumbnail-rendering.spec.ts`
- `frontend/e2e/media-authoring/lesson-public-preview.spec.ts`
- `frontend/e2e/media-authoring/processing-progress-visual.spec.ts`
- `frontend/e2e/media-authoring/resumable-upload.spec.ts`
- `frontend/e2e/media-authoring/s12-instructor-video-upload.spec.ts`
- `frontend/e2e/media-authoring/s15-protected-materials.spec.ts`
- `frontend/e2e/media-authoring/smart-matching.spec.ts`
- `frontend/e2e/media-authoring/v3-upload-holds.spec.ts`
- `frontend/e2e/s12-instructor-authoring.spec.ts`
- `frontend/e2e/s14-admin-catalog-review.spec.ts`
- `frontend/e2e/s2-taxonomy-viewport.spec.ts`
- `frontend/e2e/s3-public-catalogue-performance.spec.ts`
- `frontend/e2e/s3-public-catalogue.spec.ts`
- `frontend/e2e/s5-course-home.spec.ts`
- `frontend/e2e/s6-course-access-grant-launch.spec.ts`
- `frontend/e2e/subject-catalogue-demand.spec.ts`
- `frontend/e2e/t1-admin-academic-catalog.spec.ts`
- `frontend/e2e/t2-launch-catalog-data.spec.ts`
- `frontend/e2e/t3-student-academic-profile.spec.ts`
- `frontend/e2e/t4b-instructor-subject-first-authoring.spec.ts`
- `frontend/e2e/t4cde-instructor-academic-context.spec.ts`
- `frontend/e2e/t6-academic-discovery.spec.ts`
- `frontend/e2e/t8c-course-lifecycle.spec.ts`
- `frontend/e2e/ux-a-admin-course-discovery.spec.ts`
- `frontend/e2e/uxc-academic-personalization.spec.ts`
- `frontend/e2e/uxd-course-detail.spec.ts`
- `frontend/e2e/uxe-instructor-course-studio.spec.ts`
- `frontend/e2e/v3-p8-course-ownership.spec.ts`
- `frontend/src/components/academic/academic-contracts.test.ts`
- `frontend/src/components/academic/catalogue-context.test.ts`
- `frontend/src/components/admin/academic-catalog.test.ts`
- `frontend/src/components/admin/admin-catalog-surface.test.ts`
- `frontend/src/components/admin/course-access-journey.test.ts`
- `frontend/src/components/admin/course-status.test.ts`
- `frontend/src/components/admin/pricing-sections.test.ts`
- `frontend/src/components/admin/subject-request-queue.test.ts`
- `frontend/src/components/catalog/academic-filters.test.ts`
- `frontend/src/components/catalog/bundle-card.test.ts`
- `frontend/src/components/catalog/course-access-relationship.test.ts`
- `frontend/src/components/catalog/course-detail-presentation.test.ts`
- `frontend/src/components/catalog/lesson-preview-guards.test.ts`
- `frontend/src/components/catalog/price-display.test.ts`
- `frontend/src/components/catalog/purchase-action.test.ts`
- `frontend/src/components/instructor/authoring-plan.test.ts`
- `frontend/src/components/instructor/course-builder-guidance.test.ts`
- `frontend/src/components/instructor/course-roster.test.ts`
- `frontend/src/components/instructor/course-standing.test.ts`
- `frontend/src/components/instructor/curriculum-focus.test.ts`
- `frontend/src/components/instructor/curriculum-order.test.ts`
- `frontend/src/components/instructor/dashboard-course-actions.test.ts`
- `frontend/src/components/instructor/preview-authoring-transition.test.ts`
- `frontend/src/components/instructor/subject-first-authoring.test.ts`
- `frontend/src/components/learning/academic-profile.test.ts`
- `frontend/src/components/learning/course-ownership.test.ts`
- `frontend/src/components/learning/curriculum-model.test.ts`
- `frontend/src/components/learning/learning-course-filter-model.test.ts`
- `frontend/src/components/sections/public-truthfulness.test.ts`
- `frontend/src/lib/academic/anonymous-context.test.ts`
- `frontend/src/lib/api/authoring-reordering.test.ts`
- `frontend/src/lib/api/catalog.test.ts`
- `frontend/src/lib/api/course-thumbnail.test.ts`
- `frontend/src/lib/api/public-catalog.test.ts`
- `frontend/src/lib/api/subject-catalogue.test.ts`

</details>

<details><summary>Learning, playback, progress, reports, protected delivery, watermark — 91 files</summary>

- `backend/cmd/e2e-seed/ready_media_test.go`
- `backend/internal/db/e2equery/progress_integration_test.go`
- `backend/internal/db/migrate_0054_ready_media_integration_test.go`
- `backend/internal/db/schema_39_playable_enum_integration_test.go`
- `backend/internal/db/schema_40_playable_foundation_integration_test.go`
- `backend/internal/httpapi/admin_report_moderation_integration_test.go`
- `backend/internal/httpapi/d064_material_entry_integration_test.go`
- `backend/internal/httpapi/journey_integration_test.go`
- `backend/internal/httpapi/learning_foundation_test.go`
- `backend/internal/httpapi/learning_handlers_test.go`
- `backend/internal/httpapi/learning_history_integration_test.go`
- `backend/internal/httpapi/learning_playback_rate_limit_test.go`
- `backend/internal/httpapi/learning_progress_integration_test.go`
- `backend/internal/httpapi/learning_read_models_integration_test.go`
- `backend/internal/httpapi/learning_report_acknowledgement_integration_test.go`
- `backend/internal/httpapi/learning_report_acknowledgement_test.go`
- `backend/internal/httpapi/learning_report_handlers_test.go`
- `backend/internal/httpapi/learning_report_integration_test.go`
- `backend/internal/httpapi/learning_report_throttle_integration_test.go`
- `backend/internal/httpapi/learning_report_throttle_test.go`
- `backend/internal/httpapi/learning_resume_selection_integration_test.go`
- `backend/internal/httpapi/learning_runtime_revalidation_integration_test.go`
- `backend/internal/httpapi/learning_source_address_test.go`
- `backend/internal/httpapi/playback_test_support_test.go`
- `backend/internal/httpapi/public_preview_upload_completion_test.go`
- `backend/internal/httpapi/t062_report_context_integration_test.go`
- `backend/internal/httpapi/t068_report_inertness_integration_test.go`
- `backend/internal/httpapi/t069_report_moderation_absence_integration_test.go`
- `backend/internal/httpapi/t069_report_moderation_absence_test.go`
- `backend/internal/httpapi/t072_no_office_hours_test.go`
- `backend/internal/httpapi/t073_operational_evidence_test.go`
- `backend/internal/learning/production_exclusion_test.go`
- `backend/internal/learning/progress_test.go`
- `backend/internal/learning/repo_integration_test.go`
- `backend/internal/learning/repo_test.go`
- `backend/internal/learning/report_integration_test.go`
- `backend/internal/learning/report_test.go`
- `backend/internal/learning/reportcontext_test.go`
- `backend/internal/learning/t067_report_acceptance_integration_test.go`
- `backend/internal/learning/t071_no_community_surface_test.go`
- `backend/internal/media/delivery_hls_test.go`
- `backend/internal/media/delivery_integration_test.go`
- `backend/internal/media/delivery_target_state_test.go`
- `backend/internal/media/delivery_watermark_integration_test.go`
- `backend/internal/media/delivery_watermark_test.go`
- `backend/internal/media/playable_delivery_integration_test.go`
- `backend/internal/media/playback_test_support_test.go`
- `backend/internal/media/trusted_delivery_integration_test.go`
- `backend/internal/playback/lease_integration_test.go`
- `frontend/e2e/ad14-admin-reported-content.spec.ts`
- `frontend/e2e/s15-dashboard-resume.spec.ts`
- `frontend/e2e/s5-playback-performance.spec.ts`
- `frontend/e2e/s5-playback-recovery.spec.ts`
- `frontend/e2e/student-acquisition-journey.spec.ts`
- `frontend/e2e/uxf-student-learning.spec.ts`
- `frontend/e2e/v2-student-journey.spec.ts`
- `frontend/src/components/admin/review-preview-identity.test.ts`
- `frontend/src/components/learning/controls-visibility.test.ts`
- `frontend/src/components/learning/learning-experience.test.ts`
- `frontend/src/components/learning/learning-payload-contract.test.ts`
- `frontend/src/components/learning/lesson-state.test.ts`
- `frontend/src/components/learning/material-links.test.ts`
- `frontend/src/components/learning/playback-conflict.test.ts`
- `frontend/src/components/learning/playback-recovery.test.ts`
- `frontend/src/components/learning/playback-request.test.ts`
- `frontend/src/components/learning/player-availability.test.ts`
- `frontend/src/components/learning/player-controls-behavior.test.ts`
- `frontend/src/components/learning/player-controls-model.test.ts`
- `frontend/src/components/learning/player-lifecycle.test.ts`
- `frontend/src/components/learning/player-shortcuts.test.ts`
- `frontend/src/components/learning/progress-confirmation.test.ts`
- `frontend/src/components/learning/progress-reporter-lifecycle.test.ts`
- `frontend/src/components/learning/progress-reporter.test.ts`
- `frontend/src/components/learning/quality-state.test.ts`
- `frontend/src/components/learning/report-dialog-state.test.ts`
- `frontend/src/components/learning/report-targets.test.ts`
- `frontend/src/components/learning/student-surface.test.ts`
- `frontend/src/components/learning/t071-no-community-surface.test.ts`
- `frontend/src/components/learning/t072-no-office-hours.test.ts`
- `frontend/src/components/learning/tap-seek.test.ts`
- `frontend/src/components/learning/video-watermark.test.ts`
- `frontend/src/lib/api/admin-reports.test.ts`
- `frontend/src/lib/api/e2e-progress.test.ts`
- `frontend/src/lib/api/learning-report-context.test.ts`
- `frontend/src/lib/api/learning-report-submission.test.ts`
- `frontend/src/lib/api/learning-server.test.ts`
- `frontend/src/lib/api/learning.test.ts`
- `frontend/src/lib/api/media-multipart-progress.test.ts`
- `frontend/src/lib/api/upload-progress.test.ts`
- `frontend/src/lib/formatters/learning.test.ts`
- `frontend/src/lib/i18n/learning-localization.test.ts`

</details>

<details><summary>Admin operations, metrics, user 360, moderation, review — 20 files</summary>

- `backend/internal/admin/activity_review_integration_test.go`
- `backend/internal/admin/email_visibility_test.go`
- `backend/internal/admin/repository_test.go`
- `backend/internal/admin/user360_diagnostic_test.go`
- `backend/internal/httpapi/admin_metrics_integration_test.go`
- `backend/internal/httpapi/admin_operations_integration_test.go`
- `backend/internal/httpapi/admin_routes_test.go`
- `backend/internal/httpapi/admin_t7_handlers_test.go`
- `backend/internal/httpapi/admin_user360_integration_test.go`
- `backend/internal/httpapi/admin_user360_pool_integration_test.go`
- `backend/internal/httpapi/privileged_audit_integration_test.go`
- `backend/internal/httpapi/review_integration_test.go`
- `backend/internal/httpapi/t7_operations_integration_test.go`
- `backend/internal/httpapi/thumbnail_audit_integration_test.go`
- `frontend/e2e/uxg-admin-operations.spec.ts`
- `frontend/e2e/v2-admin-operations.spec.ts`
- `frontend/e2e/v3-activity-center.spec.ts`
- `frontend/src/lib/api/admin-metrics.test.ts`
- `frontend/src/lib/api/admin-operations.test.ts`
- `frontend/src/lib/api/review.test.ts`

</details>

<details><summary>WhatsApp contact and contact reminder — 8 files</summary>

- `backend/internal/db/migrate_0058_contact_phone_integration_test.go`
- `backend/internal/email/contact_reminder_integration_test.go`
- `backend/internal/httpapi/whatsapp_contact_integration_test.go`
- `backend/internal/identity/contact_reminder_integration_test.go`
- `backend/internal/identity/whatsapp_test.go`
- `frontend/e2e/whatsapp-contact-reliability.spec.ts`
- `frontend/src/components/contact/contact-state.test.ts`
- `frontend/src/lib/contact/phone.test.ts`

</details>


<details><summary>Unused test helpers — 2 files</summary>

- `backend/internal/httpapi/transactional_email_integration_test.go`
- `backend/internal/media/e2ediagnostic/collector_test.go`

</details>

<details><summary>Policy-set acceptance at sign-up — 1 files</summary>

- `backend/internal/identity/admission_test.go`

</details>

<details><summary>English locale, i18n, legal policies, navigation guard — 10 files</summary>

- `frontend/e2e/legal-policy-pages.spec.ts`
- `frontend/src/components/layout/navigation-coverage.test.ts`
- `frontend/src/components/layout/public-navigation.test.ts`
- `frontend/src/components/layout/role-workspace-navigation.test.ts`
- `frontend/src/lib/i18n/dictionaries/parity.test.ts`
- `frontend/src/lib/i18n/locale-path.test.ts`
- `frontend/src/lib/i18n/locale-persistence.test.ts`
- `frontend/src/lib/i18n/plural.test.ts`
- `frontend/src/lib/legal/policy.test.ts`
- `frontend/src/lib/navigation/leave-guard.test.ts`

</details>

<details><summary>Gradex end-to-end suites — 10 files</summary>

- `frontend/e2e/s11-release-acceptance.spec.ts`
- `frontend/e2e/s5-infrastructure-smoke.spec.ts`
- `frontend/e2e/s5-lesson-player.spec.ts`
- `frontend/e2e/s5-viewport-evidence.spec.ts`
- `frontend/e2e/uxh-public-auth-account.spec.ts`
- `frontend/e2e/uxi-global-sweep.spec.ts`
- `frontend/e2e/uxi-lifecycle-confirmation.spec.ts`
- `frontend/e2e/uxi-lifecycle-workspace-layout.spec.ts`
- `frontend/e2e/uxj-release-acceptance.spec.ts`
- `frontend/e2e/v3-p8-unified-sidebar.spec.ts`

</details>

<details><summary>Gradex UI components and pages — 14 files</summary>

- `frontend/src/components/admin/audit-changes.test.ts`
- `frontend/src/components/admin/audit-server-reasons.test.ts`
- `frontend/src/components/layout/sidebar-model.test.ts`
- `frontend/src/lib/api/api-error.test.ts`
- `frontend/src/lib/api/e2e-actions.test.ts`
- `frontend/src/lib/api/e2e-students.test.ts`
- `frontend/src/lib/api/identity.test.ts`
- `frontend/src/lib/api/media-multipart-durable.test.ts`
- `frontend/src/lib/api/media-multipart-stall.test.ts`
- `frontend/src/lib/api/media-multipart.test.ts`
- `frontend/src/lib/api/media-upload.test.ts`
- `frontend/src/lib/formatters/currency-parse.test.ts`
- `frontend/src/lib/formatters/currency.test.ts`
- `frontend/src/lib/formatters/datetime.test.ts`

</details>
