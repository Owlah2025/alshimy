-- V3 P2b (D-119): Instructor self-publication and after-the-fact Admin review.
--
-- 1. REVIEW-ERA STATE CONVERSION
--
-- No Course waits for an Admin decision any more. A revision that was submitted
-- and is still PENDING_REVIEW becomes an editable DRAFT again, and a Course that
-- was never published and was waiting on that review returns to DRAFT with it.
-- Nothing is published, approved, or deleted here: the Instructor reviews the
-- draft and publishes it through the same transaction every publication uses.
-- CHANGES_REQUESTED revisions are already editable and publishable and stay as
-- they are, review reason included. The count is reported for the release log.
DO $$
DECLARE
    converted_revisions BIGINT;
    converted_courses   BIGINT;
BEGIN
    UPDATE course_revisions
       SET state = 'DRAFT', updated_at = now()
     WHERE state = 'PENDING_REVIEW';
    GET DIAGNOSTICS converted_revisions = ROW_COUNT;

    UPDATE courses
       SET lifecycle = 'DRAFT', updated_at = now()
     WHERE lifecycle = 'PENDING_REVIEW' AND live_revision_id IS NULL;
    GET DIAGNOSTICS converted_courses = ROW_COUNT;

    RAISE NOTICE '0059: % PENDING_REVIEW revision(s) and % never-published Course(s) returned to DRAFT',
        converted_revisions, converted_courses;
END $$;

-- 2. ADMIN REVIEW OF ACTIVITY, KEPT APART FROM THE ACTIVITY ITSELF
--
-- audit_events is append-only (0003 trigger) and stays the immutable record of
-- what happened. An Admin's review of an event — Needs attention, Reviewed,
-- Intervened — is a separate, mutable fact keyed to the event, so marking an
-- event reviewed can never edit, hide, or undo it. Absence of a row means the
-- event has not been reviewed; which events need attention by default is a
-- read-side rule, not stored state.
CREATE TABLE admin_activity_reviews (
    audit_event_id        UUID PRIMARY KEY REFERENCES audit_events (id),
    state                 TEXT NOT NULL,
    updated_by_account_id UUID NOT NULL REFERENCES accounts (id),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    revision              BIGINT NOT NULL DEFAULT 1,

    CONSTRAINT admin_activity_reviews_state_valid
        CHECK (state IN ('NEEDS_ATTENTION', 'REVIEWED', 'INTERVENED')),
    CONSTRAINT admin_activity_reviews_revision_positive CHECK (revision >= 1)
);

-- Notes are an append-only conversation about one event.
CREATE TABLE admin_activity_review_notes (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    audit_event_id    UUID NOT NULL REFERENCES audit_events (id),
    author_account_id UUID NOT NULL REFERENCES accounts (id),
    body              TEXT NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT admin_activity_review_notes_body_present
        CHECK (length(trim(body)) BETWEEN 1 AND 2000)
);

CREATE INDEX admin_activity_review_notes_event_idx
    ON admin_activity_review_notes (audit_event_id, created_at, id);

CREATE FUNCTION admin_activity_review_notes_reject_mutation() RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'admin_activity_review_notes is append-only';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER admin_activity_review_notes_append_only
    BEFORE UPDATE OR DELETE ON admin_activity_review_notes
    FOR EACH ROW EXECUTE FUNCTION admin_activity_review_notes_reject_mutation();
