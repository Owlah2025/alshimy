-- 0006_questions (spec 006, data-model.md): visitors ask the sheikh, an admin
-- answers, the answer is delivered, and some answers are published.
--
-- questions is the only table with details of an asker: address, name and chat.
-- They are emptied 180 days after the question was answered or closed.
--
-- Runs as one implicit transaction and changes no existing row.

-- ---------------------------------------------------------------------------
-- Files: a recorded answer. THUMBNAIL is a value of the reused code that nothing makes
-- since 0005; a new value could not be used in this transaction, a renamed one
-- can.
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.media_assets WHERE kind = 'THUMBNAIL')
        OR EXISTS (SELECT 1 FROM public.media_asset_versions WHERE kind = 'THUMBNAIL')
    THEN
        RAISE EXCEPTION '0006 gives the kind THUMBNAIL another meaning, and there is a file of that kind';
    END IF;
END;
$$;

ALTER TYPE public.media_asset_kind RENAME VALUE 'THUMBNAIL' TO 'VOICE';
DROP INDEX public.media_thumbnail_single_version;

ALTER TABLE public.media_asset_versions
    -- The two files of a recording, in the private storage: answer.mp3 for
    -- browsers and answer.ogg for Telegram.
    ADD COLUMN voice_folder text,
    ADD CONSTRAINT media_asset_versions_voice_folder_format CHECK (
        voice_folder IS NULL
        OR (kind = 'VOICE' AND voice_folder ~ '^voice/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/[0-9a-f]{24}/$')
    ),
    ADD CONSTRAINT media_asset_versions_voice_is_private CHECK (kind <> 'VOICE' OR public_key IS NULL),
    DROP CONSTRAINT media_asset_versions_failure_category_known,
    ADD CONSTRAINT media_asset_versions_failure_category_known CHECK (
        last_failure_category IS NULL OR last_failure_category = ANY (ARRAY[
            'INVALID_MEDIA', 'STORAGE_UNAVAILABLE', 'PROCESS_TIMEOUT', 'TRANSCODE_FAILED',
            'SCAN_REJECTED', 'SCAN_UNAVAILABLE', 'WORKER_INTERRUPTED',
            'AUDIO_UNREADABLE', 'PUBLISH_FAILED',
            'VIDEO_FORMAT', 'VIDEO_TOO_LONG', 'VIDEO_TOO_BIG', 'VIDEO_NO_PICTURE', 'VIDEO_SOUND', 'VIDEO_STALLED',
            'ORIGINAL_CHANGED',
            'VOICE_FORMAT', 'VOICE_TOO_LONG', 'VOICE_SILENT'
        ])
    );

-- A check follows the new name of the value by itself, the text of a function
-- does not: without this, no file at all could change its state.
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
        OR (OLD.state = 'QUARANTINED' AND NEW.state = 'SCANNING')
        OR (OLD.state = 'SCANNING' AND NEW.state IN ('SCAN_PASSED', 'SCAN_FAILED', 'SCAN_ERROR'))
        OR (OLD.state = 'SCAN_FAILED' AND NEW.state = 'QUARANTINED')
        OR (OLD.state = 'SCAN_ERROR' AND NEW.state = 'QUARANTINED')
        OR (OLD.state = 'SCAN_PASSED' AND NEW.state = 'PROCESSING')
        OR (OLD.state = 'SCAN_PASSED' AND NEW.state = 'READY' AND NEW.kind <> 'VIDEO')
        -- 0002: an audio file, PDF or image whose public copy or duration read
        -- failed after a passed scan; 0006: a recording that could not be prepared.
        OR (OLD.state = 'SCAN_PASSED' AND NEW.state = 'PROCESS_FAILED' AND NEW.kind IN ('AUDIO', 'DOCUMENT', 'IMAGE', 'VOICE'))
        OR (OLD.state = 'QUARANTINED' AND NEW.state = 'VALIDATED')
        OR (OLD.state = 'VALIDATED' AND NEW.state = 'PROCESSING')
        -- A validated VIDEO owes FFmpeg evidence, so it may not take the direct
        -- VALIDATED -> READY edge that a validated audio file, PDF or image
        -- takes once its public copy exists (0002), and a recording once its two
        -- files do (0006).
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
    IF NEW.state IN ('PROCESSING', 'PLAYABLE', 'READY')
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
    -- covers; 0005: also MOV video, which is what an iPhone makes; 0006: recorded
    -- answers of up to 30 MB, which are made anew before anybody hears them). Every
    -- content type outside it remains scanner-gated no matter what the
    -- application asks for.
    IF NEW.successful_validation_attempt_id IS NOT NULL AND NOT (
        (NEW.kind = 'VIDEO' AND lower(NEW.content_type) IN ('video/mp4', 'video/quicktime'))
        OR (NEW.kind = 'AUDIO' AND lower(NEW.content_type) = 'audio/mpeg')
        OR (NEW.kind = 'DOCUMENT' AND lower(NEW.content_type) = 'application/pdf')
        OR (NEW.kind = 'IMAGE' AND lower(NEW.content_type) IN ('image/jpeg', 'image/png', 'image/webp'))
        OR (NEW.kind = 'VOICE' AND lower(NEW.content_type) IN ('audio/mpeg', 'audio/mp4', 'audio/ogg', 'audio/webm')
            AND NEW.size_bytes <= 31457280)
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
    -- 0006: a recording is READY only with its two files, in a folder that begins
    -- with its own id, and with the length that was measured from them. The
    -- folder is in the private storage: a recording has no public address (FR-021).
    IF NEW.state = 'READY' AND NEW.kind = 'VOICE'
        AND (NEW.voice_folder IS NULL OR split_part(NEW.voice_folder, '/', 2) <> NEW.id::text OR NEW.duration_sec IS NULL)
    THEN
        RAISE EXCEPTION 'recording % is READY without its files in its own folder and their length', OLD.id
            USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.voice_folder IS NOT NULL AND NEW.state <> 'READY' THEN
        RAISE EXCEPTION 'recording % may record its files only when it becomes READY', OLD.id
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

-- ---------------------------------------------------------------------------
-- The audit log and the settings.
-- ---------------------------------------------------------------------------

-- Kept by the way back, because rows of the audit log may use it.
ALTER TYPE public.audit_module ADD VALUE IF NOT EXISTS 'QUESTIONS';

ALTER TABLE public.site_settings
    -- Closed until an admin opens it (Q2).
    ADD COLUMN question_intake_open boolean DEFAULT false NOT NULL,
    -- Empty: the page shows the sentence of the design.
    ADD COLUMN question_closed_message text DEFAULT '' NOT NULL,
    ADD COLUMN question_daily_limit integer DEFAULT 2 NOT NULL,
    -- The sheikh's own words. Empty until he writes them, and then nothing is
    -- shown in their place (constitution VI).
    ADD COLUMN question_intro text DEFAULT '' NOT NULL,
    ADD COLUMN answers_by_telegram boolean DEFAULT true NOT NULL,
    ADD CONSTRAINT site_settings_question_closed_message_length CHECK (length(question_closed_message) <= 300),
    ADD CONSTRAINT site_settings_question_daily_limit_range CHECK (question_daily_limit BETWEEN 1 AND 10),
    ADD CONSTRAINT site_settings_question_intro_length CHECK (length(question_intro) <= 2000);

-- ---------------------------------------------------------------------------
-- Counting: how many questions one address and one network sent on one day,
-- without saying which. Rows older than yesterday are deleted every hour.
-- ---------------------------------------------------------------------------

CREATE TABLE public.question_counters (
    -- The day in Cairo.
    day date NOT NULL,
    kind text NOT NULL,
    -- A keyed hash of the address or the network.
    key bytea NOT NULL,
    used integer NOT NULL,
    PRIMARY KEY (day, kind, key),
    CONSTRAINT question_counters_kind_known CHECK (kind IN ('email', 'network')),
    CONSTRAINT question_counters_key_is_a_hash CHECK (octet_length(key) = 32),
    CONSTRAINT question_counters_used_positive CHECK (used >= 1)
);

-- ---------------------------------------------------------------------------
-- Copies of recordings that are, or may be, in the public storage. A copy does
-- not name its question: deleting a question must not lose the key of a file
-- that everybody can still hear.
-- ---------------------------------------------------------------------------

CREATE TABLE public.public_voice_copies (
    key text PRIMARY KEY,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    released_at timestamp with time zone,
    CONSTRAINT public_voice_copies_key_format CHECK (key ~ '^answers/[0-9a-f]{32}/answer\.mp3$')
);

-- ---------------------------------------------------------------------------
-- Questions.
-- ---------------------------------------------------------------------------

CREATE SEQUENCE public.question_public_numbers AS bigint;

CREATE TABLE public.questions (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    -- Made by the form: the same press twice is one question.
    request_id uuid NOT NULL,
    code text NOT NULL,
    -- Of the tokens of both links only the hashes are here (FR-009).
    track_hash bytea NOT NULL,
    start_hash bytea,
    email text,
    name text,
    -- As the asker wrote it, and never public.
    body text NOT NULL,
    category_id uuid REFERENCES public.categories (id),
    channel text NOT NULL,
    telegram_chat_id bigint,
    telegram_linked_at timestamp with time zone,
    status text DEFAULT 'received' NOT NULL,
    close_reason text,
    -- When it was answered or closed. The 180 days begin here.
    finished_at timestamp with time zone,
    personal_deleted_at timestamp with time zone,
    -- The wording for the public, written by an admin.
    public_title text,
    public_body text DEFAULT '' NOT NULL,
    -- Given at the first publishing, and kept for ever.
    public_number bigint,
    published_at timestamp with time zone,
    published_by uuid REFERENCES public.accounts (id),
    featured_at timestamp with time zone,
    public_voice_key text REFERENCES public.public_voice_copies (key),
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    search_title text GENERATED ALWAYS AS (public.arabic_normalize(public_title)) STORED,
    public_search text GENERATED ALWAYS AS (public.arabic_normalize(COALESCE(public_title, '') || ' ' || public_body)) STORED NOT NULL,
    CONSTRAINT questions_request_id_unique UNIQUE (request_id),
    CONSTRAINT questions_code_unique UNIQUE (code),
    CONSTRAINT questions_track_hash_unique UNIQUE (track_hash),
    CONSTRAINT questions_start_hash_unique UNIQUE (start_hash),
    CONSTRAINT questions_public_number_unique UNIQUE (public_number),
    CONSTRAINT questions_code_format CHECK (code ~ '^Q-[2-9A-HJKMNP-TV-Z]{5}$'),
    CONSTRAINT questions_hashes_whole CHECK (octet_length(track_hash) = 32 AND (start_hash IS NULL OR octet_length(start_hash) = 32)),
    CONSTRAINT questions_email_length CHECK (email IS NULL OR length(email) BETWEEN 3 AND 254),
    CONSTRAINT questions_name_length CHECK (name IS NULL OR length(btrim(name)) BETWEEN 1 AND 80),
    CONSTRAINT questions_body_length CHECK (length(body) BETWEEN 15 AND 1500),
    CONSTRAINT questions_channel_known CHECK (channel IN ('email', 'telegram')),
    CONSTRAINT questions_telegram_only_when_chosen CHECK (
        channel = 'telegram' OR (telegram_chat_id IS NULL AND telegram_linked_at IS NULL AND start_hash IS NULL)
    ),
    CONSTRAINT questions_telegram_linked_whole CHECK ((telegram_chat_id IS NULL) = (telegram_linked_at IS NULL)),
    CONSTRAINT questions_status_known CHECK (status IN ('received', 'in_progress', 'answered', 'closed')),
    CONSTRAINT questions_closed_has_reason CHECK (
        (status = 'closed') = (close_reason IS NOT NULL)
        AND (close_reason IS NULL OR close_reason IN ('duplicate', 'out_of_scope', 'unclear'))
    ),
    CONSTRAINT questions_finished_has_time CHECK ((status IN ('answered', 'closed')) = (finished_at IS NOT NULL)),
    -- The details go together, and only from a question that is finished.
    CONSTRAINT questions_personal_deleted_whole CHECK (
        (email IS NULL) = (personal_deleted_at IS NOT NULL)
        AND (personal_deleted_at IS NULL OR (name IS NULL AND telegram_chat_id IS NULL AND start_hash IS NULL))
    ),
    CONSTRAINT questions_personal_deleted_when_finished CHECK (personal_deleted_at IS NULL OR finished_at IS NOT NULL),
    CONSTRAINT questions_public_title_length CHECK (public_title IS NULL OR length(btrim(public_title)) BETWEEN 5 AND 150),
    CONSTRAINT questions_public_body_length CHECK (length(public_body) <= 1500),
    CONSTRAINT questions_public_number_positive CHECK (public_number IS NULL OR public_number >= 1),
    CONSTRAINT questions_published_whole CHECK (
        published_at IS NULL OR (status = 'answered' AND public_title IS NOT NULL AND public_number IS NOT NULL)
    ),
    CONSTRAINT questions_published_by_whole CHECK ((published_at IS NULL) = (published_by IS NULL)),
    CONSTRAINT questions_public_voice_only_published CHECK (public_voice_key IS NULL OR published_at IS NOT NULL),
    CONSTRAINT questions_featured_only_published CHECK (featured_at IS NULL OR published_at IS NOT NULL),
    CONSTRAINT questions_version_positive CHECK (version >= 1)
);
ALTER SEQUENCE public.question_public_numbers OWNED BY public.questions.public_number;

CREATE INDEX questions_by_status ON public.questions (status, created_at);
CREATE INDEX questions_personal_due ON public.questions (finished_at) WHERE personal_deleted_at IS NULL;
CREATE INDEX questions_public_title ON public.questions USING gin (search_title public.gin_trgm_ops) WHERE published_at IS NOT NULL;

-- ---------------------------------------------------------------------------
-- Answers: at most one for a question, a draft until sent_at is set. That one
-- of text, recording and lesson has to be there is a rule of the program at
-- sending: purging a deleted lesson empties item_id, and a rule here would
-- forbid that for ever.
-- ---------------------------------------------------------------------------

CREATE TABLE public.answers (
    question_id uuid PRIMARY KEY REFERENCES public.questions (id) ON DELETE CASCADE,
    body text DEFAULT '' NOT NULL,
    voice_version_id uuid REFERENCES public.media_asset_versions (id),
    item_id uuid REFERENCES public.items (id) ON DELETE SET NULL,
    item_at_sec integer,
    visibility text DEFAULT 'private' NOT NULL,
    drafted_by uuid NOT NULL REFERENCES public.accounts (id),
    drafted_at timestamp with time zone DEFAULT now() NOT NULL,
    sent_by uuid REFERENCES public.accounts (id),
    sent_at timestamp with time zone,
    edited_at timestamp with time zone,
    -- Rises when a sent answer is changed; a delivery names the one it brings.
    revision integer DEFAULT 1 NOT NULL,
    search_text text GENERATED ALWAYS AS (public.arabic_normalize(body)) STORED NOT NULL,
    CONSTRAINT answers_body_length CHECK (length(body) <= 10000),
    CONSTRAINT answers_item_at_whole CHECK (item_at_sec IS NULL OR item_at_sec >= 0),
    CONSTRAINT answers_visibility_known CHECK (visibility IN ('private', 'publishable')),
    CONSTRAINT answers_sent_whole CHECK ((sent_by IS NULL) = (sent_at IS NULL)),
    CONSTRAINT answers_edited_after_sent CHECK (edited_at IS NULL OR sent_at IS NOT NULL),
    CONSTRAINT answers_revision_positive CHECK (revision >= 1 AND (revision = 1 OR sent_at IS NOT NULL))
);

-- ---------------------------------------------------------------------------
-- Deliveries: one sending of one revision by one way. No detail of the asker:
-- the row outlives them. The outbox and the ledger of the codes can only grow,
-- so answers do not go through them (research R1).
-- ---------------------------------------------------------------------------

CREATE TABLE public.answer_deliveries (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    question_id uuid NOT NULL REFERENCES public.questions (id) ON DELETE CASCADE,
    revision integer NOT NULL,
    channel text NOT NULL,
    status text DEFAULT 'waiting' NOT NULL,
    -- Failed tries. Waiting for the next day is none.
    attempts smallint DEFAULT 0 NOT NULL,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    claim uuid,
    claimed_until timestamp with time zone,
    -- For Telegram, which cannot recognise a repeated call: the parts that
    -- arrived, the one that was begun, and whether one was sent again already.
    parts_done smallint DEFAULT 0 NOT NULL,
    part_begun_at timestamp with time zone,
    repeated boolean DEFAULT false NOT NULL,
    reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    sent_at timestamp with time zone,
    CONSTRAINT answer_deliveries_revision_positive CHECK (revision >= 1),
    CONSTRAINT answer_deliveries_channel_known CHECK (channel IN ('email', 'telegram')),
    CONSTRAINT answer_deliveries_status_known CHECK (status IN ('waiting', 'sending', 'sent', 'failed', 'cancelled')),
    CONSTRAINT answer_deliveries_attempts_range CHECK (attempts BETWEEN 0 AND 4),
    CONSTRAINT answer_deliveries_claimed_while_sending CHECK (
        (status = 'sending') = (claim IS NOT NULL) AND (claim IS NULL) = (claimed_until IS NULL)
    ),
    CONSTRAINT answer_deliveries_parts_only_of_telegram CHECK (
        parts_done >= 0 AND (channel = 'telegram' OR (parts_done = 0 AND part_begun_at IS NULL AND NOT repeated))
    ),
    CONSTRAINT answer_deliveries_reason_known CHECK (reason IS NULL OR reason IN (
        'network', 'timeout', 'service', 'email_refused', 'email_key', 'daily_limit', 'slow_down',
        'chat_gone', 'voice_refused', 'bot_refused', 'unclear'
    )),
    CONSTRAINT answer_deliveries_failed_has_reason CHECK (status <> 'failed' OR reason IS NOT NULL),
    CONSTRAINT answer_deliveries_sent_has_time CHECK ((status = 'sent') = (sent_at IS NOT NULL))
);
CREATE UNIQUE INDEX answer_deliveries_one_running ON public.answer_deliveries (question_id) WHERE status IN ('waiting', 'sending');
CREATE INDEX answer_deliveries_due ON public.answer_deliveries (next_attempt_at) WHERE status = 'waiting';

-- ---------------------------------------------------------------------------
-- The dashboard: how often a lesson was played on a day, with nothing about
-- who played it (BR-D3), and when a service was last seen working. detail
-- never holds a text that a service sent.
-- ---------------------------------------------------------------------------

CREATE TABLE public.play_counts (
    day date NOT NULL,
    item_id uuid NOT NULL REFERENCES public.items (id) ON DELETE CASCADE,
    plays integer NOT NULL,
    PRIMARY KEY (day, item_id),
    CONSTRAINT play_counts_plays_positive CHECK (plays >= 1)
);

CREATE TABLE public.service_checks (
    name text PRIMARY KEY,
    ok boolean NOT NULL,
    detail jsonb DEFAULT '{}' NOT NULL,
    checked_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT service_checks_name_known CHECK (name IN ('telegram', 'storage', 'email', 'backup')),
    CONSTRAINT service_checks_detail_is_an_object CHECK (jsonb_typeof(detail) = 'object')
);

-- ---------------------------------------------------------------------------
-- What visitors may read about questions. The public code reads this view and
-- neither table: it has no id, code, link, asker, original wording, channel or
-- admin to leak (FR-033).
-- ---------------------------------------------------------------------------

CREATE VIEW public.public_questions AS
SELECT q.public_number AS number,
       q.public_title AS title,
       q.public_body AS body,
       q.category_id,
       a.body AS answer_text,
       q.public_voice_key AS voice_key,
       CASE WHEN q.public_voice_key IS NOT NULL THEN v.duration_sec END AS voice_sec,
       i.id AS item_id,
       CASE WHEN i.id IS NOT NULL THEN a.item_at_sec END AS item_at_sec,
       COALESCE(a.edited_at, a.sent_at) AS answered_at,
       q.published_at,
       q.featured_at,
       q.search_title,
       q.public_search || ' ' || a.search_text AS search_text
  FROM public.questions q
  JOIN public.answers a ON a.question_id = q.id
  LEFT JOIN public.media_asset_versions v ON v.id = a.voice_version_id
  LEFT JOIN public.public_items i ON i.id = a.item_id
 WHERE q.status = 'answered'
   AND q.published_at IS NOT NULL
   AND a.sent_at IS NOT NULL
   AND a.visibility = 'publishable'
   AND (a.body <> '' OR q.public_voice_key IS NOT NULL OR i.id IS NOT NULL);
