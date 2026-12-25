-- 0007_accounts_exams (spec 007, data-model.md): an account that begins with the
-- emailed code, listening on several devices, exams, their attempts and results.
--
-- It empties the accounts that never proved their address, and changes no other
-- row. Runs as one implicit transaction.

-- ---------------------------------------------------------------------------
-- Accounts. Until now the form of sign-up made the account, and the code only
-- opened it, so whoever typed an address first decided its name and password.
-- From now on the code makes it, and nothing waits any more (BR-A1, BR-A4). The
-- value takes the place of the waiting state: a row cannot be deleted, because
-- the audit log and the security events name it and only grow. It stays, empty.
-- ---------------------------------------------------------------------------

-- The default would follow the new name, and a row without a state would be
-- "deleted".
ALTER TABLE public.accounts ALTER COLUMN status DROP DEFAULT;
ALTER TYPE public.account_status RENAME VALUE 'PENDING_VERIFICATION' TO 'DELETED';

ALTER TABLE public.accounts
    -- Set by 008 at the first request or award (BR-A3).
    ADD COLUMN name_locked_at timestamp with time zone,
    ADD COLUMN telegram_chat_id bigint,
    ADD COLUMN telegram_linked_at timestamp with time zone,
    -- Telegram refused the last message, so the connection ended.
    ADD COLUMN telegram_dropped_at timestamp with time zone,
    -- SHA-256 of the token that waits for Start.
    ADD COLUMN telegram_link_hash bytea,
    ADD COLUMN telegram_link_expires_at timestamp with time zone,
    ADD CONSTRAINT accounts_telegram_linked_whole CHECK ((telegram_chat_id IS NULL) = (telegram_linked_at IS NULL)),
    ADD CONSTRAINT accounts_telegram_dropped_without_chat CHECK (telegram_dropped_at IS NULL OR telegram_chat_id IS NULL),
    ADD CONSTRAINT accounts_telegram_link_whole CHECK (
        (telegram_link_hash IS NULL) = (telegram_link_expires_at IS NULL)
        AND (telegram_link_hash IS NULL OR octet_length(telegram_link_hash) = 32)
    ),
    ADD CONSTRAINT accounts_telegram_link_hash_key UNIQUE (telegram_link_hash);

DELETE FROM public.sessions s USING public.accounts a WHERE a.id = s.account_id AND a.status = 'DELETED';
DELETE FROM public.password_credentials c USING public.accounts a WHERE a.id = c.account_id AND a.status = 'DELETED';
UPDATE public.accounts
   SET normalized_email = 'deleted-' || id || '@account.invalid',
       email = 'deleted-' || id || '@account.invalid',
       display_name = 'حساب محذوف',
       revision = revision + 1,
       updated_at = now()
 WHERE status = 'DELETED';

ALTER TABLE public.accounts
    ADD CONSTRAINT accounts_deleted_is_empty CHECK (
        status <> 'DELETED' OR (
            normalized_email = 'deleted-' || id || '@account.invalid'
            AND email = normalized_email
            AND display_name = 'حساب محذوف'
            AND num_nonnulls(email_verified_at, name_locked_at, telegram_chat_id, telegram_linked_at,
                             telegram_dropped_at, telegram_link_hash, telegram_link_expires_at) = 0
        )
    );

ALTER TABLE public.identity_security_events
    DROP CONSTRAINT identity_security_events_type,
    ADD CONSTRAINT identity_security_events_type CHECK (event_type = ANY (ARRAY[
        'BOOTSTRAP_ADMIN_CREATED', 'STUDENT_REGISTRATION_ACCEPTED', 'EMAIL_VERIFICATION_REISSUED',
        'EMAIL_VERIFICATION_ATTEMPTS_EXHAUSTED', 'STUDENT_EMAIL_VERIFIED', 'SESSION_CREATED', 'SESSION_RENEWED',
        'SESSION_REPLACED_PRESENTED', 'SESSION_REUSE_DETECTED', 'SESSION_LOGGED_OUT', 'PASSWORD_RESET_REQUESTED',
        'PASSWORD_RESET_COMPLETED', 'ACCOUNT_SUSPENDED', 'ACCOUNT_REINSTATED', 'ADMIN_SESSIONS_REVOKED',
        'ACCOUNT_DELETED', 'PASSWORD_RESET_CODE_EXHAUSTED', 'STUDENT_NAME_CHANGED', 'TELEGRAM_LINKED', 'TELEGRAM_UNLINKED'
    ]));

ALTER TYPE public.audit_module ADD VALUE IF NOT EXISTS 'EXAMS';
ALTER TYPE public.audit_module ADD VALUE IF NOT EXISTS 'STUDENTS';

-- ---------------------------------------------------------------------------
-- The encrypted address of each emailed code. It could never be deleted; a code
-- is dead after ten minutes and the sending gives up after 42. So a row may go
-- after seven days, and is still never changed.
-- ---------------------------------------------------------------------------

CREATE FUNCTION public.outbox_protected_payloads_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_OP = 'DELETE' AND OLD.created_at < now() - interval '7 days' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION '% is append-only (attempted %)', TG_TABLE_NAME, TG_OP
        USING ERRCODE = 'restrict_violation';
END;
$$;

DROP TRIGGER outbox_protected_payloads_append_only ON public.outbox_protected_payloads;
CREATE TRIGGER outbox_protected_payloads_append_only BEFORE DELETE OR UPDATE ON public.outbox_protected_payloads
    FOR EACH ROW EXECUTE FUNCTION public.outbox_protected_payloads_guard();

-- ---------------------------------------------------------------------------
-- Codes. One row is one form that waits for its code. An address that cannot get
-- a code has rows too, decoys, which nothing can be proved with and nothing tells
-- apart. Deleted 23 hours after they were made.
-- ---------------------------------------------------------------------------

CREATE TABLE public.email_codes (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    purpose text NOT NULL,
    -- A keyed hash of the normalised address. A decoy has no other.
    address_key bytea NOT NULL,
    decoy boolean DEFAULT false NOT NULL,
    normalized_email text,
    email text,
    full_name text,
    password_hash text,
    account_id uuid REFERENCES public.accounts (id),
    -- Of the code that was sent last; for a decoy random.
    code_digest bytea NOT NULL,
    tries smallint DEFAULT 0 NOT NULL,
    -- The number of its last code. No limit counts it.
    sends smallint DEFAULT 1 NOT NULL,
    sent_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    used_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT email_codes_purpose_known CHECK (purpose IN ('signup', 'reset')),
    CONSTRAINT email_codes_hashes_whole CHECK (octet_length(address_key) = 32 AND octet_length(code_digest) = 32),
    CONSTRAINT email_codes_tries_range CHECK (tries BETWEEN 0 AND 5),
    CONSTRAINT email_codes_sends_range CHECK (sends BETWEEN 1 AND 6),
    CONSTRAINT email_codes_expires_after_sent CHECK (expires_at > sent_at),
    CONSTRAINT email_codes_decoy_never_used CHECK (NOT decoy OR used_at IS NULL),
    CONSTRAINT email_codes_open_sign_up_whole CHECK (
        num_nonnulls(normalized_email, email, full_name, password_hash)
        = CASE WHEN purpose = 'signup' AND NOT decoy AND used_at IS NULL THEN 4 ELSE 0 END
    ),
    CONSTRAINT email_codes_open_reset_whole CHECK (
        (account_id IS NOT NULL) = (purpose = 'reset' AND NOT decoy AND used_at IS NULL)
    )
);
CREATE INDEX email_codes_address ON public.email_codes (address_key, purpose);
CREATE INDEX email_codes_created ON public.email_codes (created_at);
CREATE INDEX email_codes_account ON public.email_codes (account_id) WHERE account_id IS NOT NULL;

-- One line for each code that was asked for, for a decoy too. The limits of 24
-- hours count these and not the forms, which go earlier. Hashes and a time,
-- nothing in words.
CREATE TABLE public.email_code_requests (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    purpose text NOT NULL,
    address_key bytea NOT NULL,
    -- An IPv4 address as it is, an IPv6 address by its first 64 bits.
    network_key bytea NOT NULL,
    asked_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT email_code_requests_purpose_known CHECK (purpose IN ('signup', 'reset')),
    CONSTRAINT email_code_requests_hashes_whole CHECK (octet_length(address_key) = 32 AND octet_length(network_key) = 32)
);
CREATE INDEX email_code_requests_address ON public.email_code_requests (address_key, purpose, asked_at);
CREATE INDEX email_code_requests_network ON public.email_code_requests (network_key, asked_at);
CREATE INDEX email_code_requests_time ON public.email_code_requests (asked_at);

-- ---------------------------------------------------------------------------
-- What a student listened to. Two places and a mark, each with its own time of
-- the server: the newest of each wins (BR-A, 007 research R7).
-- ---------------------------------------------------------------------------

CREATE TABLE public.listening_progress (
    account_id uuid NOT NULL REFERENCES public.accounts (id) ON DELETE CASCADE,
    item_id uuid NOT NULL REFERENCES public.items (id) ON DELETE CASCADE,
    position_sec integer,
    duration_sec integer,
    -- Empty with a place: older than every other, its time is not known.
    position_at timestamp with time zone,
    film_position_sec integer,
    film_duration_sec integer,
    film_position_at timestamp with time zone,
    heard boolean DEFAULT false NOT NULL,
    -- The last change of the mark; empty = never touched.
    heard_at timestamp with time zone,
    PRIMARY KEY (account_id, item_id),
    CONSTRAINT listening_progress_sound_whole CHECK (
        (position_sec IS NULL) = (duration_sec IS NULL)
        AND (position_at IS NULL OR position_sec IS NOT NULL)
        AND (position_sec IS NULL OR (position_sec >= 0 AND duration_sec >= 0))
    ),
    CONSTRAINT listening_progress_film_whole CHECK (
        (film_position_sec IS NULL) = (film_duration_sec IS NULL)
        AND (film_position_at IS NULL OR film_position_sec IS NOT NULL)
        AND (film_position_sec IS NULL OR (film_position_sec >= 0 AND film_duration_sec >= 0))
    ),
    CONSTRAINT listening_progress_heard_has_time CHECK (NOT heard OR heard_at IS NOT NULL)
);
CREATE INDEX listening_progress_item ON public.listening_progress (item_id);

-- ---------------------------------------------------------------------------
-- Exams. The questions are one document, and a version is a copy that attempts
-- refer to. draft and content hold the right answers, the explanations and the
-- notes for graders: neither is ever sent to a student as it is (FR-032).
-- ---------------------------------------------------------------------------

CREATE TABLE public.exams (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    -- Empty when the series was purged and there are attempts.
    series_id uuid REFERENCES public.series (id) ON DELETE SET NULL,
    -- No default: an admin decides both (BR-E4).
    duration_min smallint,
    max_attempts smallint,
    pass_pct smallint DEFAULT 60 NOT NULL,
    shuffle boolean DEFAULT true NOT NULL,
    reveal text DEFAULT 'final' NOT NULL,
    -- Changes that are not published; before the first publishing the whole exam.
    draft jsonb,
    published_version_id uuid,
    published_at timestamp with time zone,
    published_by uuid REFERENCES public.accounts (id),
    version integer DEFAULT 1 NOT NULL,
    created_by uuid NOT NULL REFERENCES public.accounts (id),
    updated_by uuid NOT NULL REFERENCES public.accounts (id),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT exams_series_id_key UNIQUE (series_id),
    CONSTRAINT exams_duration_range CHECK (duration_min BETWEEN 1 AND 180),
    CONSTRAINT exams_max_attempts_range CHECK (max_attempts BETWEEN 1 AND 20),
    CONSTRAINT exams_pass_pct_range CHECK (pass_pct BETWEEN 1 AND 100),
    CONSTRAINT exams_reveal_known CHECK (reveal IN ('final', 'each')),
    CONSTRAINT exams_draft_is_an_object CHECK (jsonb_typeof(draft) = 'object'),
    CONSTRAINT exams_version_positive CHECK (version >= 1),
    CONSTRAINT exams_have_questions CHECK (draft IS NOT NULL OR published_version_id IS NOT NULL),
    CONSTRAINT exams_published_whole CHECK (
        (published_at IS NULL) = (published_by IS NULL)
        AND (published_at IS NULL OR num_nonnulls(published_version_id, duration_min, max_attempts) = 3)
    )
);

CREATE TABLE public.exam_versions (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    exam_id uuid NOT NULL REFERENCES public.exams (id) ON DELETE CASCADE,
    number smallint NOT NULL,
    -- As it was at publishing, for results that outlive the series.
    series_title text NOT NULL,
    content jsonb NOT NULL,
    questions smallint NOT NULL,
    essays smallint NOT NULL,
    points smallint NOT NULL,
    essay_points smallint NOT NULL,
    created_by uuid NOT NULL REFERENCES public.accounts (id),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT exam_versions_exam_id_number_key UNIQUE (exam_id, number),
    -- For the two references that name the exam as well.
    CONSTRAINT exam_versions_id_exam_id_key UNIQUE (id, exam_id),
    CONSTRAINT exam_versions_content_is_an_object CHECK (jsonb_typeof(content) = 'object'),
    CONSTRAINT exam_versions_counts CHECK (
        number >= 1 AND questions BETWEEN 1 AND 100 AND essays BETWEEN 0 AND questions
        AND points >= 1 AND essay_points BETWEEN 0 AND points
    )
);

ALTER TABLE public.exams
    ADD CONSTRAINT exams_published_version_fkey FOREIGN KEY (published_version_id, id)
        REFERENCES public.exam_versions (id, exam_id);

CREATE TABLE public.exam_attempts (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    -- Nothing is deleted with the exam: one with attempts cannot be deleted.
    exam_id uuid NOT NULL REFERENCES public.exams (id),
    version_id uuid NOT NULL,
    account_id uuid NOT NULL REFERENCES public.accounts (id),
    status text DEFAULT 'in_progress' NOT NULL,
    started_at timestamp with time zone NOT NULL,
    deadline_at timestamp with time zone NOT NULL,
    -- As it was at the start.
    pass_pct smallint NOT NULL,
    question_order jsonb NOT NULL,
    -- The page that may write.
    holder uuid,
    saved_seq integer DEFAULT 0 NOT NULL,
    saved_at timestamp with time zone,
    submitted_at timestamp with time zone,
    submitted_by text,
    auto_points smallint,
    essay_points smallint,
    passed boolean,
    -- Both empty for an attempt without essays.
    graded_by uuid REFERENCES public.accounts (id),
    graded_at timestamp with time zone,
    release smallint DEFAULT 0 NOT NULL,
    reopened_at timestamp with time zone,
    version integer DEFAULT 1 NOT NULL,
    CONSTRAINT exam_attempts_version_fkey FOREIGN KEY (version_id, exam_id) REFERENCES public.exam_versions (id, exam_id),
    CONSTRAINT exam_attempts_ends_after_start CHECK (deadline_at > started_at),
    CONSTRAINT exam_attempts_pass_pct_range CHECK (pass_pct BETWEEN 1 AND 100),
    CONSTRAINT exam_attempts_order_is_a_list CHECK (jsonb_typeof(question_order) = 'array'),
    CONSTRAINT exam_attempts_saved_whole CHECK (saved_seq >= 0 AND (saved_seq = 0) = (saved_at IS NULL)),
    CONSTRAINT exam_attempts_submitted_by_known CHECK (submitted_by IN ('student', 'deadline')),
    CONSTRAINT exam_attempts_points_positive CHECK (auto_points >= 0 AND essay_points >= 0),
    CONSTRAINT exam_attempts_state_whole CHECK (
        CASE status
            WHEN 'in_progress' THEN num_nonnulls(submitted_at, submitted_by, auto_points, essay_points, passed) = 0
            WHEN 'pending_grading' THEN num_nonnulls(submitted_at, submitted_by, auto_points) = 3 AND num_nonnulls(essay_points, passed) = 0
            WHEN 'graded' THEN num_nonnulls(submitted_at, submitted_by, auto_points, essay_points, passed) = 5
            ELSE false
        END
    ),
    CONSTRAINT exam_attempts_graded_whole CHECK (
        (graded_by IS NULL) = (graded_at IS NULL) AND (graded_by IS NULL OR status = 'graded')
    ),
    CONSTRAINT exam_attempts_not_graded_by_owner CHECK (graded_by <> account_id),
    CONSTRAINT exam_attempts_reopened_waits CHECK (reopened_at IS NULL OR status = 'pending_grading'),
    CONSTRAINT exam_attempts_release_positive CHECK (release >= 0),
    CONSTRAINT exam_attempts_version_positive CHECK (version >= 1)
);
-- One attempt that is not graded for each student and exam (BR-E12).
CREATE UNIQUE INDEX exam_attempts_one_open ON public.exam_attempts (exam_id, account_id) WHERE status <> 'graded';
CREATE INDEX exam_attempts_ends ON public.exam_attempts (deadline_at) WHERE status = 'in_progress';
CREATE INDEX exam_attempts_submitted ON public.exam_attempts (status, submitted_at);
CREATE INDEX exam_attempts_account ON public.exam_attempts (account_id);

CREATE TABLE public.attempt_answers (
    attempt_id uuid NOT NULL REFERENCES public.exam_attempts (id) ON DELETE CASCADE,
    question_id uuid NOT NULL,
    -- The id of an option, or 'true' or 'false'.
    choice text,
    essay text,
    -- Of an essay, by an admin.
    points smallint,
    comment text,
    PRIMARY KEY (attempt_id, question_id),
    CONSTRAINT attempt_answers_one_kind CHECK (num_nonnulls(choice, essay) <= 1),
    CONSTRAINT attempt_answers_lengths CHECK (length(choice) <= 36 AND length(essay) <= 5000 AND length(comment) <= 1000),
    CONSTRAINT attempt_answers_points_range CHECK (points BETWEEN 0 AND 100)
);

-- One message about one release. No text and no chat: both are read when it goes.
CREATE TABLE public.exam_notices (
    attempt_id uuid NOT NULL REFERENCES public.exam_attempts (id) ON DELETE CASCADE,
    release smallint NOT NULL,
    status text DEFAULT 'waiting' NOT NULL,
    tries smallint DEFAULT 0 NOT NULL,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    claim uuid,
    claimed_until timestamp with time zone,
    -- Before the call to Telegram: with this and without an end nobody knows
    -- whether the message arrived, and it is not sent again.
    begun_at timestamp with time zone,
    reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    sent_at timestamp with time zone,
    PRIMARY KEY (attempt_id, release),
    CONSTRAINT exam_notices_release_positive CHECK (release >= 1),
    CONSTRAINT exam_notices_status_known CHECK (status IN ('waiting', 'sending', 'sent', 'failed', 'unclear', 'cancelled')),
    CONSTRAINT exam_notices_tries_range CHECK (tries BETWEEN 0 AND 4),
    CONSTRAINT exam_notices_claimed_while_sending CHECK (
        (status = 'sending') = (claim IS NOT NULL) AND (claim IS NULL) = (claimed_until IS NULL)
    ),
    CONSTRAINT exam_notices_reason_known CHECK (reason IS NULL OR reason IN (
        'network', 'slow_down', 'chat_gone', 'refused', 'bot_refused', 'unclear', 'no_chat', 'account_stopped', 'reopened'
    )),
    CONSTRAINT exam_notices_failed_has_reason CHECK (status NOT IN ('failed', 'unclear') OR reason IS NOT NULL),
    CONSTRAINT exam_notices_sent_has_time CHECK ((status = 'sent') = (sent_at IS NOT NULL))
);
CREATE INDEX exam_notices_due ON public.exam_notices (next_attempt_at) WHERE status = 'waiting';

-- ---------------------------------------------------------------------------
-- What visitors may read about exams: numbers. No id of an exam or a version, no
-- text of a question, no draft.
-- ---------------------------------------------------------------------------

CREATE VIEW public.public_exams AS
SELECT e.series_id,
       -- Not "questions": the public code may not name that table, in any string.
       v.questions AS question_count,
       v.essays AS essay_count,
       v.points,
       e.duration_min,
       e.max_attempts,
       e.pass_pct,
       s.status = 'completed' AS open,
       e.published_at
  FROM public.exams e
  JOIN public.exam_versions v ON v.id = e.published_version_id
  JOIN public.public_series s ON s.id = e.series_id
 WHERE e.published_at IS NOT NULL;
