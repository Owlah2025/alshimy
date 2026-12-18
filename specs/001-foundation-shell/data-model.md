# Data Model: Foundation Shell (001)

The baseline schema (`backend/internal/db/migrations/0001_baseline.up.sql`) holds only the tables
the kept capabilities use (research R3). Column lists come from the current Gradex definitions of
these tables, minus the columns listed under "Removed" below. A test asserts the exact table list.

## Identity

| Table | Purpose | Changes from Gradex |
|---|---|---|
| `accounts` | One row per person who can sign in: email (normalised, unique), display name, role, status, credential state, timestamps | `role` CHECK becomes `('admin','student')`. Removed: instructor fields, academic-profile references, contact phone, WhatsApp opt-in, device-replacement state |
| `password_credentials` | Password hash per account | — |
| `sessions` | A signed-in device; revocable one by one or all at once | Removed: trusted-device references |
| `session_credentials` | Rotating session secrets | — |
| `identity_action_secrets` | Email verification codes and password-reset secrets (hashed, peppered, single-use, expiring) | Removed: kinds used only by staff invitations and device replacement |
| `identity_security_events` | Sign-ins, failures, resets, revocations | Removed: device event kinds |
| `bootstrap_operations` | Record of the one-time first-admin setup | — |

**Rules**

- Role is `admin` or `student`, never anything else (`BR-A6`, FR-003). New accounts from public
  registration are always `student`; `admin` is granted only by `bootstrap-admin` (this feature)
  and by the admins list (spec 002).
- Status values and credential states stay as in Gradex (active, suspended; password change
  required after bootstrap).

## Audit and messaging

| Table | Purpose | Changes |
|---|---|---|
| `audit_events` | Who did what, to what, when (`BR-G6`) | Removed: event kinds of deleted features (kept as free text, so no constraint change) |
| `outbox_events`, `outbox_protected_payloads` | Transactional outbox for emails and jobs | — |
| `transactional_email_activation`, `transactional_email_deliveries`, `transactional_email_attempts` | Email sending state per message and provider attempt | Template set limited to verification code and password reset (`BR-T1`) |

## Media pipeline (kept for spec 005)

| Table | Purpose | Changes |
|---|---|---|
| `upload_intents` | A planned direct-to-storage upload (multipart) | Removed: course/lesson foreign keys |
| `media_assets`, `media_asset_versions` | An uploaded file and its versions | Removed: lesson binding columns; add neutral `owner_kind` (text, nullable) and `owner_id` (uuid, nullable) so 002/005 can bind assets to lessons without another schema rewrite |
| `processing_attempts`, `scan_attempts`, `validation_attempts` | Pipeline steps and retries | — |
| `video_renditions` | HLS renditions per version | Removed: protection/watermark columns |
| `media_thumbnail_variants`, `media_thumbnail_cleanup` | Thumbnails | — |
| `media_callback_receipts`, `media_copy_jobs`, `media_outbox_dispatches`, `media_auto_enhancement_recovery` | Processing callbacks, copies, dispatch and recovery | — |

## Removed tables (Gradex only)

Academic catalogue (`academic_units`, `institutions`, `programs`, `subjects`, `curricula`,
`curriculum_subjects`, `taxonomy_terms`, `student_academic_profiles`, `subject_requests`,
`subject_demand_signals`), courses and authoring (`courses`, `course_*`, `sections`, `lessons`,
`lesson_files`, `videos`, `legacy_media_mappings`), commerce (`bundles`, `bundle_*`,
`purchase_*`, `course_price_changes`), access (`enrollments`, `entitlements`,
`entitlement_adjustments`, `fake_entitlements`, `course_access_invitations`), learning
(`progress`, `course_completions`, `course_announcements`), moderation and admin review
(`content_reports`, `admin_activity_reviews`, `admin_activity_review_notes`, `admin_notes`),
staff and devices (`staff_invitations`, `identity_trusted_devices`,
`identity_device_replacement_state`), `policy_acceptances`, `catalog_search_events`,
`instructor_profiles`, `instructor_profile_expertise`.

## Site configuration (not a table yet)

| Key | Default | Used by |
|---|---|---|
| `SITE_NAME` | `موقع الشيخ أحمد بن علي الشيمي` | page titles, metadata |
| `SITE_SHEIKH_NAME` | `الشيخ أحمد بن علي الشيمي` | header, footer, menu |
| `SITE_SHEIKH_SHORT_NAME` | `الشيخ الشيمي` | mobile header, admin sidebar |
| `SITE_MOSQUE_LINE` | `دروس ومحاضرات مسجد الدفراوي` | menu, footer |
| `SITE_YOUTUBE_URL`, `SITE_FACEBOOK_URL`, `SITE_TELEGRAM_URL`, `SITE_TELEGRAM_BOT_URL` | empty (link hidden when empty) | footer, about (003) |

Spec 002 moves these into an admin-editable `site_settings` table (`BR-G7`).
