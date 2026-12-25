-- 0005_ownvideo (spec 005, data-model.md): a lesson can have a film of our own,
-- uploaded by an admin, prepared on the server and played from the public
-- bucket.
--
-- Runs as one implicit transaction. It changes no lesson and no sound, PDF or
-- picture. The only rows it touches are uploads of films, which exist only
-- where somebody tried one before or where this migration was taken back.

-- ---------------------------------------------------------------------------
-- Lessons: the film, the film on its way, and the link it took the place of.
-- ---------------------------------------------------------------------------

ALTER TABLE public.items
    -- The film on its way. Emptied when it becomes the video, or is removed.
    ADD COLUMN pending_video_asset_id uuid REFERENCES public.media_asset_versions (id),
    -- The YouTube link the lesson had when our film took its place.
    ADD COLUMN previous_youtube_video_id text,
    ADD CONSTRAINT items_own_video CHECK ((video_source = 'r2') = (video_asset_id IS NOT NULL)),
    ADD CONSTRAINT items_own_video_is_not_pending CHECK (video_asset_id <> pending_video_asset_id),
    ADD CONSTRAINT items_previous_youtube_beside_own_video CHECK (
        previous_youtube_video_id IS NULL
        OR (video_source = 'r2' AND previous_youtube_video_id ~ '^[A-Za-z0-9_-]{11}$')
    );

-- ---------------------------------------------------------------------------
-- Files: a film is public (BR-C6), and its original goes before it does.
-- ---------------------------------------------------------------------------

ALTER TABLE public.media_assets DROP CONSTRAINT media_assets_visibility_by_kind;
UPDATE public.media_assets SET visibility = 'PUBLIC' WHERE kind = 'VIDEO';
ALTER TABLE public.media_assets
    ADD CONSTRAINT media_assets_visibility_by_kind CHECK (
        (kind IN ('AUDIO', 'DOCUMENT', 'IMAGE', 'VIDEO')) = (visibility = 'PUBLIC')
    ),
    ADD COLUMN original_deleted_at timestamp with time zone,
    ADD CONSTRAINT media_assets_original_deleted_only_of_a_film CHECK (original_deleted_at IS NULL OR kind = 'VIDEO');

ALTER TABLE public.media_asset_versions
    -- The sound of a film, an MP3 beside its list of levels. A film without any
    -- sound track has none.
    ADD COLUMN sound_key text,
    ADD COLUMN sound_size_bytes bigint,
    DROP CONSTRAINT media_asset_versions_public_key_format,
    ADD CONSTRAINT media_asset_versions_public_key_format CHECK (
        public_key IS NULL
        OR (kind <> 'VIDEO' AND public_key ~ '^media/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(mp3|pdf|jpg|png|webp)$')
        OR (kind = 'VIDEO' AND public_key ~ '^media/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/hls/[0-9a-f]{24}/master\.m3u8$')
    ),
    ADD CONSTRAINT media_asset_versions_sound_beside_its_film CHECK (
        sound_key IS NULL
        OR (kind = 'VIDEO' AND public_key IS NOT NULL AND sound_key = regexp_replace(public_key, 'master\.m3u8$', 'sound.mp3'))
    ),
    ADD CONSTRAINT media_asset_versions_sound_has_a_size CHECK (
        (sound_key IS NULL) = (sound_size_bytes IS NULL) AND (sound_size_bytes IS NULL OR sound_size_bytes > 0)
    ),
    DROP CONSTRAINT media_asset_versions_processing_stage_known,
    ADD CONSTRAINT media_asset_versions_processing_stage_known CHECK (
        processing_stage IS NULL OR processing_stage IN ('CHECKING', 'TRANSCODING', 'STORING', 'PACKAGING')
    ),
    DROP CONSTRAINT media_asset_versions_failure_category_known,
    ADD CONSTRAINT media_asset_versions_failure_category_known CHECK (
        last_failure_category IS NULL OR last_failure_category = ANY (ARRAY[
            'INVALID_MEDIA', 'STORAGE_UNAVAILABLE', 'PROCESS_TIMEOUT', 'TRANSCODE_FAILED',
            'SCAN_REJECTED', 'SCAN_UNAVAILABLE', 'WORKER_INTERRUPTED',
            'AUDIO_UNREADABLE', 'PUBLISH_FAILED',
            'VIDEO_FORMAT', 'VIDEO_TOO_LONG', 'VIDEO_TOO_BIG', 'VIDEO_NO_PICTURE', 'VIDEO_SOUND', 'VIDEO_STALLED',
            'ORIGINAL_CHANGED'
        ])
    );

-- When an address for a part was last asked for: an upload that nobody asked
-- anything for in the last minutes has stopped.
ALTER TABLE public.upload_intents ADD COLUMN last_part_at timestamp with time zone;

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
        -- 0005: a film becomes READY in one step, so nothing enters PLAYABLE.
        OR (OLD.state = 'PROCESSING' AND NEW.state IN ('READY', 'PROCESS_FAILED'))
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
    -- covers; 0005: also MOV video, which is what an iPhone makes). Every
    -- content type outside it remains scanner-gated no matter what the
    -- application asks for.
    IF NEW.successful_validation_attempt_id IS NOT NULL AND NOT (
        (NEW.kind = 'VIDEO' AND lower(NEW.content_type) IN ('video/mp4', 'video/quicktime'))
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
    -- 0005: a film is READY only with the address of its list of levels, in a
    -- folder that begins with its own id: a folder is deleted by that id. Its
    -- sound is recorded in the same update; that it lies beside the film is a
    -- check of the table.
    IF NEW.state = 'READY' AND NEW.kind = 'VIDEO'
        AND (NEW.public_key IS NULL OR split_part(NEW.public_key, '/', 2) <> NEW.id::text)
    THEN
        RAISE EXCEPTION 'film % is READY without an address in its own folder', OLD.id
            USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.sound_key IS NOT NULL AND NEW.state <> 'READY' THEN
        RAISE EXCEPTION 'film % may record its sound only when it becomes READY', OLD.id
            USING ERRCODE = 'check_violation';
    END IF;
    -- 0005: a file that was taken out of use meanwhile does not come back.
    IF NEW.state = 'READY' AND EXISTS (
        SELECT 1 FROM media_assets ma WHERE ma.id = NEW.logical_asset_id AND ma.retired_at IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'media version % is retired and cannot become READY', OLD.id
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;

-- The length of the sound wins, then the one of our film, then YouTube's.
-- Nothing else that is new here reaches the public pages.
CREATE OR REPLACE VIEW public.public_items AS
SELECT i.id,
       i.series_id,
       i.number,
       i.item_type_id,
       COALESCE(i.category_id, s.category_id) AS category_id,
       i.title,
       i.slug,
       i.description,
       i.recorded_at,
       COALESCE(i.duration_sec, ((own.trusted_duration_ms + 500) / 1000)::integer, v.duration_sec) AS duration_sec,
       i.video_source,
       i.youtube_video_id,
       i.audio_asset_id,
       i.published_at,
       i.updated_at,
       i.search_title,
       i.search_text,
       i.video_asset_id
  FROM public.items i
  LEFT JOIN public.public_series s ON s.id = i.series_id
  LEFT JOIN public.youtube_videos v ON v.youtube_video_id = i.youtube_video_id
  LEFT JOIN public.media_asset_versions own ON own.id = i.video_asset_id
 WHERE i.state = 'published'
   AND i.deleted_at IS NULL
   AND (i.series_id IS NULL OR s.id IS NOT NULL);
