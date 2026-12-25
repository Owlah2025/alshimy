-- Reverts 0005_ownvideo. It refuses while a lesson has a film of ours or one on
-- its way, and while a film has a public address: 0004 knows neither, and would
-- leave the films in the storage without anybody who deletes them.
--
-- Uploads that never became a film stay as private files. Why the preparing of
-- one failed is kept in the words that 0004 has.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.items WHERE video_source = 'r2' OR video_asset_id IS NOT NULL OR pending_video_asset_id IS NOT NULL) THEN
        RAISE EXCEPTION 'reverting 0005 would take the films of lessons away; give those lessons another video first';
    END IF;
    IF EXISTS (SELECT 1 FROM public.media_asset_versions WHERE kind = 'VIDEO' AND public_key IS NOT NULL) THEN
        RAISE EXCEPTION 'reverting 0005 would forget the public addresses of films; delete the films first';
    END IF;
END;
$$;

UPDATE public.media_asset_versions
   SET last_failure_category = CASE last_failure_category WHEN 'VIDEO_STALLED' THEN 'TRANSCODE_FAILED' ELSE 'INVALID_MEDIA' END
 WHERE last_failure_category IN ('VIDEO_FORMAT', 'VIDEO_TOO_LONG', 'VIDEO_TOO_BIG', 'VIDEO_NO_PICTURE', 'VIDEO_SOUND',
                                 'VIDEO_STALLED', 'ORIGINAL_CHANGED');
UPDATE public.media_asset_versions SET processing_stage = 'TRANSCODING' WHERE processing_stage IN ('CHECKING', 'STORING');

-- CREATE OR REPLACE cannot take a column away.
DROP VIEW public.public_items;
CREATE VIEW public.public_items AS
SELECT i.id,
       i.series_id,
       i.number,
       i.item_type_id,
       COALESCE(i.category_id, s.category_id) AS category_id,
       i.title,
       i.slug,
       i.description,
       i.recorded_at,
       COALESCE(i.duration_sec, v.duration_sec) AS duration_sec,
       i.video_source,
       i.youtube_video_id,
       i.audio_asset_id,
       i.published_at,
       i.updated_at,
       i.search_title,
       i.search_text
  FROM public.items i
  LEFT JOIN public.public_series s ON s.id = i.series_id
  LEFT JOIN public.youtube_videos v ON v.youtube_video_id = i.youtube_video_id
 WHERE i.state = 'published'
   AND i.deleted_at IS NULL
   AND (i.series_id IS NULL OR s.id IS NOT NULL);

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
        -- 0002: an audio file, PDF or image whose public copy or duration read
        -- failed after a passed scan.
        OR (OLD.state = 'SCAN_PASSED' AND NEW.state = 'PROCESS_FAILED' AND NEW.kind IN ('AUDIO', 'DOCUMENT', 'IMAGE'))
        OR (OLD.state = 'QUARANTINED' AND NEW.state = 'VALIDATED')
        OR (OLD.state = 'VALIDATED' AND NEW.state = 'PROCESSING')
        -- A validated VIDEO owes FFmpeg evidence, so it may not take the direct
        -- VALIDATED -> READY edge that a validated audio file, PDF or image
        -- takes once its public copy exists (0002).
        OR (OLD.state = 'VALIDATED' AND NEW.state = 'READY' AND NEW.kind <> 'VIDEO')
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

    -- The trusted-validation allowlist, enforced where it cannot be edited
    -- around (0002: MP4 video, MP3 audio, PDF documents and JPEG, PNG or WebP
    -- covers). Every content type outside it remains scanner-gated no matter
    -- what the application asks for.
    IF NEW.successful_validation_attempt_id IS NOT NULL AND NOT (
        (NEW.kind = 'VIDEO' AND lower(NEW.content_type) = 'video/mp4')
        OR (NEW.kind = 'AUDIO' AND lower(NEW.content_type) = 'audio/mpeg')
        OR (NEW.kind = 'DOCUMENT' AND lower(NEW.content_type) = 'application/pdf')
        OR (NEW.kind = 'IMAGE' AND lower(NEW.content_type) IN ('image/jpeg', 'image/png', 'image/webp'))
    ) THEN
        RAISE EXCEPTION 'media version % (kind %, type %) is outside the D-088 trusted-validation profile',
            OLD.id, NEW.kind, NEW.content_type
            USING ERRCODE = 'check_violation';
    END IF;

    -- Trusted processing evidence is required for every READY video.
    IF NEW.state = 'READY'
        AND NEW.kind = 'VIDEO'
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
    -- 0002, FR-014: an audio file, PDF or image is READY only with its public
    -- copy recorded, and audio only with its measured duration. A public key is
    -- recorded only in the same update that makes the version READY, which the
    -- evidence checks above already require to hold scan or validation
    -- provenance, so nothing is copied to the public bucket before that.
    IF NEW.public_key IS NOT NULL AND NEW.state <> 'READY' THEN
        RAISE EXCEPTION 'media version % may record a public copy only when it becomes READY', OLD.id
            USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.state = 'READY' AND NEW.kind IN ('AUDIO', 'DOCUMENT', 'IMAGE') AND NEW.public_key IS NULL THEN
        RAISE EXCEPTION 'media version % (kind %) is READY without its public copy', OLD.id, NEW.kind
            USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.state = 'READY' AND NEW.kind = 'AUDIO' AND NEW.duration_sec IS NULL THEN
        RAISE EXCEPTION 'audio version % is READY without its measured duration', OLD.id
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;

ALTER TABLE public.upload_intents DROP COLUMN last_part_at;

ALTER TABLE public.media_asset_versions
    DROP CONSTRAINT media_asset_versions_failure_category_known,
    ADD CONSTRAINT media_asset_versions_failure_category_known CHECK (
        last_failure_category IS NULL OR last_failure_category = ANY (ARRAY[
            'INVALID_MEDIA', 'STORAGE_UNAVAILABLE', 'PROCESS_TIMEOUT', 'TRANSCODE_FAILED',
            'SCAN_REJECTED', 'SCAN_UNAVAILABLE', 'WORKER_INTERRUPTED',
            'AUDIO_UNREADABLE', 'PUBLISH_FAILED'
        ])
    ),
    DROP CONSTRAINT media_asset_versions_processing_stage_known,
    ADD CONSTRAINT media_asset_versions_processing_stage_known CHECK (
        ((processing_stage IS NULL) OR (processing_stage = ANY (ARRAY['TRANSCODING'::text, 'PACKAGING'::text])))
    ),
    DROP CONSTRAINT media_asset_versions_sound_has_a_size,
    DROP CONSTRAINT media_asset_versions_sound_beside_its_film,
    DROP CONSTRAINT media_asset_versions_public_key_format,
    ADD CONSTRAINT media_asset_versions_public_key_format CHECK (
        public_key IS NULL
        OR public_key ~ '^media/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(mp3|pdf|jpg|png|webp)$'
    ),
    DROP COLUMN sound_size_bytes,
    DROP COLUMN sound_key;

ALTER TABLE public.media_assets
    DROP CONSTRAINT media_assets_original_deleted_only_of_a_film,
    DROP COLUMN original_deleted_at,
    DROP CONSTRAINT media_assets_visibility_by_kind;
UPDATE public.media_assets SET visibility = 'PRIVATE' WHERE kind = 'VIDEO';
ALTER TABLE public.media_assets ADD CONSTRAINT media_assets_visibility_by_kind CHECK (
    (kind IN ('AUDIO', 'DOCUMENT', 'IMAGE')) = (visibility = 'PUBLIC')
);

ALTER TABLE public.items
    DROP CONSTRAINT items_previous_youtube_beside_own_video,
    DROP CONSTRAINT items_own_video_is_not_pending,
    DROP CONSTRAINT items_own_video,
    DROP COLUMN previous_youtube_video_id,
    DROP COLUMN pending_video_asset_id;
