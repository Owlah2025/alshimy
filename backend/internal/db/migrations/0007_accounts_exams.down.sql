-- Reverts 0007_accounts_exams. It refuses while something of it is in use: 0006
-- has no place for an exam, an attempt or a place, and would show a deleted
-- account as one that waits for its owner.
--
-- The values EXAMS and STUDENTS of audit_module stay: rows of the audit log may
-- use them, and that log cannot be changed.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.exam_attempts) OR EXISTS (SELECT 1 FROM public.exams) THEN
        RAISE EXCEPTION 'reverting 0007 would lose exams and what students answered; restore a backup instead';
    END IF;
    IF EXISTS (SELECT 1 FROM public.listening_progress) THEN
        RAISE EXCEPTION 'reverting 0007 would lose what students listened to; restore a backup instead';
    END IF;
    IF EXISTS (SELECT 1 FROM public.accounts WHERE status = 'DELETED') THEN
        RAISE EXCEPTION 'reverting 0007 would bring deleted accounts back as accounts that wait for a code; restore a backup instead';
    END IF;
    IF EXISTS (SELECT 1 FROM public.identity_security_events WHERE event_type IN (
        'ACCOUNT_DELETED', 'PASSWORD_RESET_CODE_EXHAUSTED', 'STUDENT_NAME_CHANGED', 'TELEGRAM_LINKED', 'TELEGRAM_UNLINKED'))
    THEN
        RAISE EXCEPTION 'the security events hold a kind that 0006 does not know, and cannot be changed; restore a backup instead';
    END IF;
END;
$$;

DROP VIEW public.public_exams;
DROP TABLE public.exam_notices;
DROP TABLE public.attempt_answers;
DROP TABLE public.exam_attempts;
ALTER TABLE public.exams DROP CONSTRAINT exams_published_version_fkey;
DROP TABLE public.exam_versions;
DROP TABLE public.exams;
DROP TABLE public.listening_progress;
DROP TABLE public.email_code_requests;
DROP TABLE public.email_codes;

DROP TRIGGER outbox_protected_payloads_append_only ON public.outbox_protected_payloads;
DROP FUNCTION public.outbox_protected_payloads_guard();
CREATE TRIGGER outbox_protected_payloads_append_only BEFORE DELETE OR UPDATE ON public.outbox_protected_payloads
    FOR EACH ROW EXECUTE FUNCTION public.immutable_evidence_reject_mutation();

ALTER TABLE public.identity_security_events
    DROP CONSTRAINT identity_security_events_type,
    ADD CONSTRAINT identity_security_events_type CHECK (event_type = ANY (ARRAY[
        'BOOTSTRAP_ADMIN_CREATED', 'STUDENT_REGISTRATION_ACCEPTED', 'EMAIL_VERIFICATION_REISSUED',
        'EMAIL_VERIFICATION_ATTEMPTS_EXHAUSTED', 'STUDENT_EMAIL_VERIFIED', 'SESSION_CREATED', 'SESSION_RENEWED',
        'SESSION_REPLACED_PRESENTED', 'SESSION_REUSE_DETECTED', 'SESSION_LOGGED_OUT', 'PASSWORD_RESET_REQUESTED',
        'PASSWORD_RESET_COMPLETED', 'ACCOUNT_SUSPENDED', 'ACCOUNT_REINSTATED', 'ADMIN_SESSIONS_REVOKED'
    ]));

-- The two checks go with their columns, but this one names the state.
ALTER TABLE public.accounts
    DROP CONSTRAINT accounts_deleted_is_empty,
    DROP COLUMN name_locked_at,
    DROP COLUMN telegram_chat_id,
    DROP COLUMN telegram_linked_at,
    DROP COLUMN telegram_dropped_at,
    DROP COLUMN telegram_link_hash,
    DROP COLUMN telegram_link_expires_at;
ALTER TYPE public.account_status RENAME VALUE 'DELETED' TO 'PENDING_VERIFICATION';
ALTER TABLE public.accounts ALTER COLUMN status SET DEFAULT 'PENDING_VERIFICATION';
