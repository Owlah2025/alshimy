-- 0002_content (spec 002, data-model.md): the content model, site settings and
-- the admins list, and the media changes the content admin needs.
--
-- Runs as one implicit transaction. Nothing here is seeded except the single
-- site_settings row with the 001 defaults and an empty about_text, the three
-- standalone item types, and an active admins-list entry for every account that
-- is already an admin (constitution VI: no religious text).

-- ---------------------------------------------------------------------------
-- Media: kinds, visibility, public copy and duration.
-- ---------------------------------------------------------------------------

-- The inherited lesson buckets are replaced by the kinds this site stores. No
-- asset of an old kind may exist: renaming would silently relabel it.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.media_assets WHERE kind::text IN ('RESOURCE', 'LAB_MATERIAL', 'PREVIEW'))
        OR EXISTS (SELECT 1 FROM public.media_asset_versions WHERE kind::text IN ('RESOURCE', 'LAB_MATERIAL', 'PREVIEW'))
    THEN
        RAISE EXCEPTION '0002 replaces the RESOURCE, LAB_MATERIAL and PREVIEW media kinds, and assets of those kinds exist';
    END IF;
END;
$$;

ALTER TABLE public.media_assets DROP CONSTRAINT media_assets_preview_visibility;

ALTER TYPE public.media_asset_kind RENAME VALUE 'RESOURCE' TO 'DOCUMENT';
ALTER TYPE public.media_asset_kind RENAME VALUE 'LAB_MATERIAL' TO 'AUDIO';
ALTER TYPE public.media_asset_kind RENAME VALUE 'PREVIEW' TO 'IMAGE';
ALTER TYPE public.media_asset_visibility RENAME VALUE 'PROTECTED' TO 'PRIVATE';
ALTER TYPE public.media_asset_visibility RENAME VALUE 'PUBLIC_PREVIEW' TO 'PUBLIC';
ALTER TABLE public.media_assets ALTER COLUMN visibility SET DEFAULT 'PRIVATE'::public.media_asset_visibility;

-- Audio, PDFs and covers are served from the public bucket once validated
-- (BR-C6); video and thumbnails stay private.
ALTER TABLE public.media_assets ADD CONSTRAINT media_assets_visibility_by_kind CHECK (
    (kind IN ('AUDIO', 'DOCUMENT', 'IMAGE')) = (visibility = 'PUBLIC')
);

-- A file that was replaced, removed or purged with its content is retired; its
-- stored objects are deleted 30 days later and that is recorded here (FR-009).
ALTER TABLE public.media_assets
    ADD COLUMN files_deleted_at timestamp with time zone,
    ADD CONSTRAINT media_assets_files_deleted_after_retired CHECK (files_deleted_at IS NULL OR retired_at IS NOT NULL);
CREATE INDEX media_assets_retired_files ON public.media_assets (retired_at) WHERE retired_at IS NOT NULL AND files_deleted_at IS NULL;

ALTER TABLE public.media_asset_versions
    ADD COLUMN duration_sec integer,
    ADD COLUMN public_key text,
    -- The name of the file on the admin's device, shown beside it in the editor.
    -- A label only: it never decides the type, the key or the address.
    ADD COLUMN original_filename text,
    ADD CONSTRAINT media_asset_versions_original_filename_length CHECK (
        original_filename IS NULL OR length(original_filename) BETWEEN 1 AND 255
    ),
    ADD CONSTRAINT media_asset_versions_duration_sec_non_negative CHECK (duration_sec IS NULL OR duration_sec >= 0),
    ADD CONSTRAINT media_asset_versions_public_key_format CHECK (
        public_key IS NULL
        OR public_key ~ '^media/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(mp3|pdf|jpg|png|webp)$'
    );
CREATE UNIQUE INDEX media_asset_versions_public_key_unique ON public.media_asset_versions (public_key) WHERE public_key IS NOT NULL;

ALTER TABLE public.media_asset_versions DROP CONSTRAINT media_asset_versions_failure_category_known;
ALTER TABLE public.media_asset_versions ADD CONSTRAINT media_asset_versions_failure_category_known CHECK (
    last_failure_category IS NULL OR last_failure_category = ANY (ARRAY[
        'INVALID_MEDIA', 'STORAGE_UNAVAILABLE', 'PROCESS_TIMEOUT', 'TRANSCODE_FAILED',
        'SCAN_REJECTED', 'SCAN_UNAVAILABLE', 'WORKER_INTERRUPTED',
        'AUDIO_UNREADABLE', 'PUBLISH_FAILED'
    ])
);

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


-- ---------------------------------------------------------------------------
-- Audit modules.
-- ---------------------------------------------------------------------------

ALTER TYPE public.audit_module ADD VALUE 'CONTENT';
ALTER TYPE public.audit_module ADD VALUE 'SETTINGS';

-- ---------------------------------------------------------------------------
-- Roles change only through the admins list (BR-A6).
-- ---------------------------------------------------------------------------

-- 001 refused every role change. The admins list now promotes and demotes
-- accounts, so a role may change, but only inside a transaction that set the
-- local flag the settings service sets while it writes the list.
CREATE OR REPLACE FUNCTION public.accounts_reject_role_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NEW.role IS DISTINCT FROM OLD.role
        AND current_setting('alshimy.admin_list_change', true) IS DISTINCT FROM 'on'
    THEN
        RAISE EXCEPTION 'accounts.role changes only through the admins list (account %)', OLD.id
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;

-- ---------------------------------------------------------------------------
-- Content.
-- ---------------------------------------------------------------------------

CREATE TABLE public.categories (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    name text NOT NULL,
    slug text NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT categories_name_present CHECK (length(btrim(name)) BETWEEN 1 AND 120),
    CONSTRAINT categories_slug_format CHECK (slug ~ '^[^\s/?#%]{1,80}$'),
    CONSTRAINT categories_version_positive CHECK (version >= 1),
    CONSTRAINT categories_slug_unique UNIQUE (slug)
);

CREATE TABLE public.item_types (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    name text NOT NULL,
    slug text NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT item_types_name_present CHECK (length(btrim(name)) BETWEEN 1 AND 120),
    CONSTRAINT item_types_slug_format CHECK (slug ~ '^[^\s/?#%]{1,80}$'),
    CONSTRAINT item_types_version_positive CHECK (version >= 1),
    CONSTRAINT item_types_slug_unique UNIQUE (slug)
);

-- The three default types of BR-C1. Their names are the product's labels, not
-- the sheikh's words.
INSERT INTO public.item_types (name, slug, sort_order) VALUES
    ('محاضرة', 'lecture', 1),
    ('موعظة', 'admonition', 2),
    ('خطبة', 'sermon', 3);

CREATE TABLE public.series (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    title text NOT NULL,
    slug text NOT NULL,
    description text DEFAULT '' NOT NULL,
    category_id uuid NOT NULL REFERENCES public.categories (id),
    -- The exact READY asset versions of the cover image and the matn PDF.
    cover_asset_id uuid REFERENCES public.media_asset_versions (id),
    matn_asset_id uuid REFERENCES public.media_asset_versions (id),
    status text DEFAULT 'ongoing' NOT NULL,
    award_type text DEFAULT 'none' NOT NULL,
    state text DEFAULT 'draft' NOT NULL,
    hidden_reason text,
    youtube_playlist_id text,
    sync_enabled boolean DEFAULT false NOT NULL,
    last_synced_at timestamp with time zone,
    published_at timestamp with time zone,
    created_by uuid REFERENCES public.accounts (id),
    updated_by uuid REFERENCES public.accounts (id),
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    deleted_by uuid REFERENCES public.accounts (id),
    CONSTRAINT series_title_present CHECK (length(btrim(title)) BETWEEN 1 AND 200),
    CONSTRAINT series_slug_format CHECK (slug ~ '^[^\s/?#%]{1,80}$'),
    CONSTRAINT series_status_known CHECK (status IN ('ongoing', 'completed')),
    CONSTRAINT series_award_type_known CHECK (award_type IN ('none', 'certificate', 'ijazah')),
    CONSTRAINT series_state_known CHECK (state IN ('draft', 'published', 'hidden')),
    CONSTRAINT series_hidden_reason_known CHECK (hidden_reason IS NULL OR hidden_reason IN ('manual', 'removed_from_youtube')),
    CONSTRAINT series_hidden_has_reason CHECK ((state = 'hidden') = (hidden_reason IS NOT NULL)),
    CONSTRAINT series_published_at_on_publish CHECK (state = 'draft' OR published_at IS NOT NULL),
    CONSTRAINT series_version_positive CHECK (version >= 1),
    CONSTRAINT series_deleted_by_with_deleted_at CHECK ((deleted_at IS NULL) = (deleted_by IS NULL))
);
CREATE UNIQUE INDEX series_slug_live ON public.series (slug) WHERE deleted_at IS NULL;
CREATE INDEX series_category ON public.series (category_id);

CREATE TABLE public.items (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    series_id uuid REFERENCES public.series (id),
    number integer,
    item_type_id uuid REFERENCES public.item_types (id),
    category_id uuid REFERENCES public.categories (id),
    title text NOT NULL,
    slug text,
    description text DEFAULT '' NOT NULL,
    recorded_at date NOT NULL,
    duration_sec integer,
    video_source text DEFAULT 'none' NOT NULL,
    youtube_video_id text,
    video_asset_id uuid REFERENCES public.media_asset_versions (id),
    audio_asset_id uuid REFERENCES public.media_asset_versions (id),
    state text DEFAULT 'draft' NOT NULL,
    hidden_reason text,
    locally_edited boolean DEFAULT false NOT NULL,
    published_at timestamp with time zone,
    created_by uuid REFERENCES public.accounts (id),
    updated_by uuid REFERENCES public.accounts (id),
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    deleted_by uuid REFERENCES public.accounts (id),
    CONSTRAINT items_title_present CHECK (length(btrim(title)) BETWEEN 1 AND 200),
    CONSTRAINT items_slug_format CHECK (slug IS NULL OR slug ~ '^[^\s/?#%]{1,80}$'),
    CONSTRAINT items_number_whole CHECK (number IS NULL OR number >= 0),
    -- A lesson belongs to a series and is addressed by its number; a standalone
    -- item has a type, one علم and an address name (BR-C1, BR-C2, BR-C9).
    CONSTRAINT items_lesson_or_standalone CHECK (
        (series_id IS NOT NULL AND number IS NOT NULL AND item_type_id IS NULL AND category_id IS NULL)
        OR (series_id IS NULL AND number IS NULL AND item_type_id IS NOT NULL AND category_id IS NOT NULL AND slug IS NOT NULL)
    ),
    CONSTRAINT items_duration_non_negative CHECK (duration_sec IS NULL OR duration_sec >= 0),
    CONSTRAINT items_video_source_known CHECK (video_source IN ('youtube', 'r2', 'none')),
    CONSTRAINT items_youtube_id CHECK (
        (video_source = 'youtube') = (youtube_video_id IS NOT NULL)
        AND (youtube_video_id IS NULL OR youtube_video_id ~ '^[A-Za-z0-9_-]{11}$')
    ),
    CONSTRAINT items_state_known CHECK (state IN ('draft', 'published', 'hidden')),
    CONSTRAINT items_hidden_reason_known CHECK (hidden_reason IS NULL OR hidden_reason IN ('manual', 'removed_from_youtube')),
    CONSTRAINT items_hidden_has_reason CHECK ((state = 'hidden') = (hidden_reason IS NOT NULL)),
    -- BR-C3: a published lesson or item has something to play.
    CONSTRAINT items_publish_needs_media CHECK (state <> 'published' OR video_source <> 'none' OR audio_asset_id IS NOT NULL),
    CONSTRAINT items_published_at_on_publish CHECK (state = 'draft' OR published_at IS NOT NULL),
    CONSTRAINT items_version_positive CHECK (version >= 1),
    CONSTRAINT items_deleted_by_with_deleted_at CHECK ((deleted_at IS NULL) = (deleted_by IS NULL)),
    -- One live lesson per number in a series (BR-C9). Deferrable, so two
    -- numbers can be swapped inside one transaction.
    CONSTRAINT items_lesson_number_unique EXCLUDE USING btree (series_id WITH =, number WITH =)
        WHERE (deleted_at IS NULL AND series_id IS NOT NULL) DEFERRABLE INITIALLY IMMEDIATE
);
CREATE UNIQUE INDEX items_standalone_slug_live ON public.items (slug) WHERE deleted_at IS NULL AND series_id IS NULL;
CREATE INDEX items_series ON public.items (series_id, number) WHERE series_id IS NOT NULL;
CREATE INDEX items_standalone_recent ON public.items (recorded_at DESC, created_at DESC) WHERE series_id IS NULL;
CREATE INDEX items_category ON public.items (category_id) WHERE category_id IS NOT NULL;
CREATE INDEX items_item_type ON public.items (item_type_id) WHERE item_type_id IS NOT NULL;

CREATE TABLE public.item_attachments (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    item_id uuid NOT NULL REFERENCES public.items (id) ON DELETE CASCADE,
    asset_id uuid NOT NULL REFERENCES public.media_asset_versions (id),
    title text NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT item_attachments_title_present CHECK (length(btrim(title)) BETWEEN 1 AND 200),
    CONSTRAINT item_attachments_version_positive CHECK (version >= 1),
    CONSTRAINT item_attachments_asset_once UNIQUE (asset_id)
);
CREATE INDEX item_attachments_item ON public.item_attachments (item_id, sort_order);

-- ---------------------------------------------------------------------------
-- Site settings and the admins list.
-- ---------------------------------------------------------------------------

CREATE TABLE public.site_settings (
    id smallint PRIMARY KEY,
    site_name text NOT NULL,
    sheikh_name text NOT NULL,
    sheikh_short_name text NOT NULL,
    mosque_line text NOT NULL,
    -- The sheikh's own words (constitution VI): empty until an admin writes it.
    about_text text DEFAULT '' NOT NULL,
    youtube_url text,
    facebook_url text,
    telegram_url text,
    telegram_bot_url text,
    version integer DEFAULT 1 NOT NULL,
    updated_by uuid REFERENCES public.accounts (id),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT site_settings_single_row CHECK (id = 1),
    CONSTRAINT site_settings_names_present CHECK (
        length(btrim(site_name)) BETWEEN 1 AND 200
        AND length(btrim(sheikh_name)) BETWEEN 1 AND 200
        AND length(btrim(sheikh_short_name)) BETWEEN 1 AND 120
        AND length(btrim(mosque_line)) BETWEEN 1 AND 200
    ),
    CONSTRAINT site_settings_about_length CHECK (length(about_text) <= 20000),
    CONSTRAINT site_settings_links_https CHECK (
        (youtube_url IS NULL OR youtube_url ~ '^https://[^\s]+$')
        AND (facebook_url IS NULL OR facebook_url ~ '^https://[^\s]+$')
        AND (telegram_url IS NULL OR telegram_url ~ '^https://[^\s]+$')
        AND (telegram_bot_url IS NULL OR telegram_bot_url ~ '^https://[^\s]+$')
    ),
    CONSTRAINT site_settings_version_positive CHECK (version >= 1)
);

INSERT INTO public.site_settings (id, site_name, sheikh_name, sheikh_short_name, mosque_line, about_text)
VALUES (1, 'موقع الشيخ أحمد بن علي الشيمي', 'الشيخ أحمد بن علي الشيمي', 'الشيخ الشيمي',
        'دروس ومحاضرات مسجد الدفراوي', '');

CREATE TABLE public.admin_entries (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    email text NOT NULL,
    status text NOT NULL,
    account_id uuid REFERENCES public.accounts (id),
    added_by uuid REFERENCES public.accounts (id),
    added_at timestamp with time zone DEFAULT now() NOT NULL,
    activated_at timestamp with time zone,
    CONSTRAINT admin_entries_email_normalized CHECK (email = lower(btrim(email)) AND email ~ '^[^\s@]+@[^\s@]+$'),
    CONSTRAINT admin_entries_status_known CHECK (status IN ('active', 'pending')),
    CONSTRAINT admin_entries_active_has_account CHECK ((status = 'active') = (account_id IS NOT NULL)),
    CONSTRAINT admin_entries_activated_at CHECK ((status = 'active') = (activated_at IS NOT NULL)),
    CONSTRAINT admin_entries_email_unique UNIQUE (email),
    CONSTRAINT admin_entries_account_unique UNIQUE (account_id)
);

-- BR-A6: at most four entries, active and pending together. The service
-- checks it under the same lock; this trigger refuses a fifth row however it
-- is written.
CREATE FUNCTION public.admin_entries_enforce_limit() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM 1 FROM public.site_settings WHERE id = 1 FOR UPDATE;
    IF (SELECT count(*) FROM public.admin_entries) >= 4 THEN
        RAISE EXCEPTION 'the admins list holds at most 4 entries'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER admin_entries_limit BEFORE INSERT ON public.admin_entries
    FOR EACH ROW EXECUTE FUNCTION public.admin_entries_enforce_limit();

-- Every account that is already an admin keeps its access as an active entry.
-- More than four would break BR-A6, so the migration stops instead of choosing.
DO $$
BEGIN
    IF (SELECT count(*) FROM public.accounts WHERE role = 'ADMIN') > 4 THEN
        RAISE EXCEPTION '0002 found more than 4 admin accounts; BR-A6 allows 4. Demote the extra accounts first';
    END IF;
END;
$$;
INSERT INTO public.admin_entries (email, status, account_id, added_by, activated_at)
SELECT normalized_email, 'active', id, id, now()
  FROM public.accounts
 WHERE role = 'ADMIN'
 ORDER BY created_at;
