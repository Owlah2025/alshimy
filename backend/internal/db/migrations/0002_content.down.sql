-- Reverts 0002_content. It refuses to run while content-era media or audit
-- rows exist, because the old enum labels cannot hold them.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.media_assets WHERE kind::text IN ('AUDIO', 'DOCUMENT', 'IMAGE'))
        OR EXISTS (SELECT 1 FROM public.media_asset_versions WHERE kind::text IN ('AUDIO', 'DOCUMENT', 'IMAGE'))
    THEN
        RAISE EXCEPTION 'reverting 0002 would relabel audio, document and image assets; remove them first';
    END IF;
    IF EXISTS (SELECT 1 FROM public.audit_events WHERE module::text IN ('CONTENT', 'SETTINGS')) THEN
        RAISE EXCEPTION 'reverting 0002 cannot keep CONTENT or SETTINGS audit events, and the audit log is append-only';
    END IF;
END;
$$;

DROP TABLE IF EXISTS public.admin_entries, public.site_settings, public.item_attachments,
    public.items, public.series, public.item_types, public.categories;
DROP FUNCTION IF EXISTS public.admin_entries_enforce_limit();

CREATE OR REPLACE FUNCTION public.accounts_reject_role_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NEW.role IS DISTINCT FROM OLD.role THEN
        RAISE EXCEPTION 'accounts.role is immutable during MVP (account %)', OLD.id
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;



ALTER TYPE public.audit_module RENAME TO audit_module_0002;
CREATE TYPE public.audit_module AS ENUM (
    'IDENTITY_AND_ACCESS',
    'MEDIA_AND_ASSETS',
    'NOTIFICATIONS',
    'AUDIT'
);
ALTER TABLE public.audit_events ALTER COLUMN module TYPE public.audit_module USING module::text::public.audit_module;
DROP TYPE public.audit_module_0002;

CREATE OR REPLACE FUNCTION public.media_asset_versions_enforce_immutability() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id
        OR NEW.logical_asset_id IS DISTINCT FROM OLD.logical_asset_id
        OR NEW.kind IS DISTINCT FROM OLD.kind
        OR NEW.storage_object_key IS DISTINCT FROM OLD.storage_object_key
        OR NEW.content_type IS DISTINCT FROM OLD.content_type
        OR NEW.size_bytes IS DISTINCT FROM OLD.size_bytes
        OR NEW.created_at IS DISTINCT FROM OLD.created_at
    THEN
        RAISE EXCEPTION 'media asset version identity is immutable (version %)', OLD.id
            USING ERRCODE = 'restrict_violation';
    END IF;

    IF OLD.state = 'READY' THEN
        RAISE EXCEPTION 'a READY media asset version is immutable (version %)', OLD.id
            USING ERRCODE = 'restrict_violation';
    END IF;

    IF OLD.state IS DISTINCT FROM NEW.state AND NOT (
        (OLD.state = 'UPLOADED' AND NEW.state = 'QUARANTINED')
        OR (OLD.state = 'QUARANTINED' AND NEW.state = 'READY' AND NEW.kind = 'THUMBNAIL')
        OR (OLD.state = 'QUARANTINED' AND NEW.state = 'SCANNING')
        OR (OLD.state = 'SCANNING' AND NEW.state IN ('SCAN_PASSED', 'SCAN_FAILED', 'SCAN_ERROR'))
        OR (OLD.state = 'SCAN_FAILED' AND NEW.state = 'QUARANTINED')
        OR (OLD.state = 'SCAN_ERROR' AND NEW.state = 'QUARANTINED')
        OR (OLD.state = 'SCAN_PASSED' AND NEW.state = 'PROCESSING')
        OR (OLD.state = 'SCAN_PASSED' AND NEW.state = 'READY' AND NEW.kind <> 'VIDEO')
        OR (OLD.state = 'QUARANTINED' AND NEW.state = 'VALIDATED')
        OR (OLD.state = 'VALIDATED' AND NEW.state = 'PROCESSING')
        -- A validated PREVIEW owes the same FFmpeg evidence a Lesson video
        -- owes, so it may not take the direct VALIDATED -> READY edge that a
        -- validated PDF or DOCX Lesson Resource takes.
        OR (OLD.state = 'VALIDATED' AND NEW.state = 'READY' AND NEW.kind NOT IN ('VIDEO', 'PREVIEW'))
        OR (OLD.state = 'VALIDATED' AND NEW.state = 'PROCESS_FAILED')
        OR (OLD.state = 'PROCESSING' AND NEW.state IN ('PLAYABLE', 'READY', 'PROCESS_FAILED'))
        OR (OLD.state = 'PLAYABLE' AND NEW.state = 'READY')
        OR (OLD.state = 'PROCESS_FAILED' AND NEW.state = 'QUARANTINED')
    ) THEN
        RAISE EXCEPTION 'invalid media asset version state transition % -> %', OLD.state, NEW.state
            USING ERRCODE = 'check_violation';
    END IF;

    -- SCAN_PASSED remains scan-only. Validation evidence never satisfies it,
    -- so no query or operator reading that state can be misled about what was
    -- actually performed.
    IF NEW.state = 'SCAN_PASSED' AND NEW.successful_scan_attempt_id IS NULL THEN
        RAISE EXCEPTION 'media version % lacks successful exact-version scan evidence', OLD.id
            USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.state = 'VALIDATED' AND NEW.successful_validation_attempt_id IS NULL THEN
        RAISE EXCEPTION 'media version % lacks successful exact-version validation evidence', OLD.id
            USING ERRCODE = 'check_violation';
    END IF;
    -- Deliverability requires one legitimate provenance or the other. Neither
    -- an Admin action, a mode switch, nor a direct UPDATE can reach these
    -- states without evidence bound to these exact bytes.
    IF NEW.kind <> 'THUMBNAIL' AND NEW.state IN ('PROCESSING', 'PLAYABLE', 'READY')
        AND NEW.successful_scan_attempt_id IS NULL
        AND NEW.successful_validation_attempt_id IS NULL
    THEN
        RAISE EXCEPTION 'media version % lacks successful exact-version scan or validation evidence', OLD.id
            USING ERRCODE = 'check_violation';
    END IF;

    IF NEW.successful_scan_attempt_id IS NOT NULL AND NOT EXISTS (
        SELECT 1
        FROM scan_attempts sa
        WHERE sa.id = NEW.successful_scan_attempt_id
          AND sa.asset_version_id = NEW.id
          AND sa.storage_object_version = NEW.storage_object_version
          AND sa.outcome = 'PASSED'
    ) THEN
        RAISE EXCEPTION 'media version % lacks a matching successful exact-version scan attempt', OLD.id
            USING ERRCODE = 'check_violation';
    END IF;
    -- A PASSED attempt is not automatically evidence about *these* bytes. The
    -- attempt records its own account of what it inspected — checksum, actual
    -- size, declared type, the profile it was performed under, and the
    -- configured bound it was checked against — so provenance requires every
    -- one of those to agree with the Asset Version it is attached to, and the
    -- bound to agree with the upload intent this upload was admitted under.
    -- Without that, a forged or stale row whose columns all read as a
    -- legitimate pass could make an object deliverable that nothing verified.
    --
    -- `NEW.sha256_hex` is NULL until upload completion records it, so an Asset
    -- Version with no recorded checksum can never carry validation provenance:
    -- the comparison is NULL, the row does not match, and the state is refused.
    IF NEW.successful_validation_attempt_id IS NOT NULL AND NOT EXISTS (
        SELECT 1
        FROM validation_attempts va
        JOIN upload_intents ui ON ui.asset_version_id = va.asset_version_id
        WHERE va.id = NEW.successful_validation_attempt_id
          AND va.asset_version_id = NEW.id
          AND va.storage_object_version = NEW.storage_object_version
          AND va.outcome = 'PASSED'
          -- The one canonical D-088 profile identifier, written by
          -- media.TrustedValidationProfile. Compared exactly: a near-miss is a
          -- different profile, not this one.
          AND va.profile = 'TRUSTED-ADMIN-UPLOAD-V1'
          AND va.sha256_hex = NEW.sha256_hex
          AND va.verified_size_bytes = NEW.size_bytes
          AND lower(va.declared_content_type) = lower(NEW.content_type)
          AND va.max_size_bytes = ui.max_size_bytes
    ) THEN
        RAISE EXCEPTION 'media version % lacks a matching successful exact-version validation attempt: the asset, object version, PASSED outcome, D-088 profile, checksum, verified size, declared type, and configured bound must all agree', OLD.id
            USING ERRCODE = 'check_violation';
    END IF;

    -- The D-088 allowlist as amended by D-096, enforced where it cannot be
    -- edited around. An MP4 public preview now carries validation provenance
    -- on the same terms as MP4 Lesson video. A Lab Material, a non-MP4
    -- preview, and every content type outside the approved set still cannot,
    -- so they remain scanner-gated no matter what the application asks for.
    IF NEW.successful_validation_attempt_id IS NOT NULL AND NOT (
        (NEW.kind = 'VIDEO' AND lower(NEW.content_type) = 'video/mp4')
        OR (NEW.kind = 'PREVIEW' AND lower(NEW.content_type) = 'video/mp4')
        OR (NEW.kind = 'RESOURCE' AND lower(NEW.content_type) IN (
            'application/pdf',
            'application/vnd.openxmlformats-officedocument.wordprocessingml.document'
        ))
    ) THEN
        RAISE EXCEPTION 'media version % (kind %, type %) is outside the D-088 trusted-validation profile',
            OLD.id, NEW.kind, NEW.content_type
            USING ERRCODE = 'check_violation';
    END IF;

    -- Trusted processing evidence is required for every READY Lesson video and
    -- for a READY PREVIEW that reached deliverability on validation provenance.
    -- A scanner-mode PREVIEW is unchanged: it holds scan provenance, owes no
    -- FFmpeg evidence, and still becomes READY straight from SCAN_PASSED.
    IF NEW.state = 'READY'
        AND (
            NEW.kind = 'VIDEO'
            OR (NEW.kind = 'PREVIEW' AND NEW.successful_validation_attempt_id IS NOT NULL)
        )
        AND (NEW.successful_processing_attempt_id IS NULL OR NEW.trusted_duration_ms IS NULL)
    THEN
        RAISE EXCEPTION 'media version % (kind %) lacks successful trusted processing evidence', OLD.id, NEW.kind
            USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.successful_processing_attempt_id IS NOT NULL AND NOT EXISTS (
        SELECT 1
        FROM processing_attempts pa
        WHERE pa.id = NEW.successful_processing_attempt_id
          AND pa.asset_version_id = NEW.id
          AND pa.state = 'SUCCEEDED'
    ) THEN
        RAISE EXCEPTION 'media version % lacks a matching successful processing attempt', OLD.id
            USING ERRCODE = 'check_violation';
    END IF;

    IF OLD.state <> 'UPLOADED'
        AND NEW.storage_object_version IS DISTINCT FROM OLD.storage_object_version
    THEN
        RAISE EXCEPTION 'media object version is immutable after upload completion (version %)', OLD.id
            USING ERRCODE = 'restrict_violation';
    END IF;
    IF OLD.state <> 'UPLOADED'
        AND OLD.sha256_hex IS DISTINCT FROM NEW.sha256_hex
    THEN
        RAISE EXCEPTION 'media checksum is immutable after upload completion (version %)', OLD.id
            USING ERRCODE = 'restrict_violation';
    END IF;

    IF NEW.kind = 'THUMBNAIL' AND NEW.state = 'READY' AND NOT EXISTS (
        SELECT 1 FROM media_thumbnail_variants t
        WHERE t.asset_version_id = NEW.id
          AND t.source_object_version = NEW.storage_object_version
          AND t.source_sha256 = NEW.sha256_hex
          AND NEW.size_bytes BETWEEN 1 AND 5242880
          AND NEW.content_type IN ('image/jpeg', 'image/png', 'image/webp')
    ) THEN
        RAISE EXCEPTION 'thumbnail requires exact-source raster processing evidence'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;


ALTER TABLE public.media_asset_versions DROP CONSTRAINT media_asset_versions_failure_category_known;
ALTER TABLE public.media_asset_versions ADD CONSTRAINT media_asset_versions_failure_category_known CHECK (
    (last_failure_category IS NULL) OR (last_failure_category = ANY (ARRAY['INVALID_MEDIA'::text, 'STORAGE_UNAVAILABLE'::text, 'PROCESS_TIMEOUT'::text, 'TRANSCODE_FAILED'::text, 'SCAN_REJECTED'::text, 'SCAN_UNAVAILABLE'::text, 'WORKER_INTERRUPTED'::text]))
);

DROP INDEX IF EXISTS public.media_asset_versions_public_key_unique;
ALTER TABLE public.media_asset_versions
    DROP CONSTRAINT media_asset_versions_public_key_format,
    DROP CONSTRAINT media_asset_versions_duration_sec_non_negative,
    DROP CONSTRAINT media_asset_versions_original_filename_length,
    DROP COLUMN original_filename,
    DROP COLUMN public_key,
    DROP COLUMN duration_sec;

DROP INDEX IF EXISTS public.media_assets_retired_files;
ALTER TABLE public.media_assets
    DROP CONSTRAINT media_assets_files_deleted_after_retired,
    DROP COLUMN files_deleted_at;
ALTER TABLE public.media_assets DROP CONSTRAINT media_assets_visibility_by_kind;
ALTER TYPE public.media_asset_visibility RENAME VALUE 'PUBLIC' TO 'PUBLIC_PREVIEW';
ALTER TYPE public.media_asset_visibility RENAME VALUE 'PRIVATE' TO 'PROTECTED';
ALTER TYPE public.media_asset_kind RENAME VALUE 'IMAGE' TO 'PREVIEW';
ALTER TYPE public.media_asset_kind RENAME VALUE 'AUDIO' TO 'LAB_MATERIAL';
ALTER TYPE public.media_asset_kind RENAME VALUE 'DOCUMENT' TO 'RESOURCE';
ALTER TABLE public.media_assets ALTER COLUMN visibility SET DEFAULT 'PROTECTED'::public.media_asset_visibility;
ALTER TABLE public.media_assets ADD CONSTRAINT media_assets_preview_visibility CHECK ((((kind = 'PREVIEW'::public.media_asset_kind) AND (visibility = 'PUBLIC_PREVIEW'::public.media_asset_visibility)) OR ((kind <> 'PREVIEW'::public.media_asset_kind) AND (visibility = 'PROTECTED'::public.media_asset_visibility))));
