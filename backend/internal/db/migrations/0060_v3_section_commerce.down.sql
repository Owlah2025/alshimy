-- Reverses 0060.
--
-- Schema 59 cannot hold a SECTION request, an upgrade quote, a credit line, a
-- recorded amount received, a SECTION entitlement or a for-sale listing. This
-- refuses while any exists; a deliberate rollback exports them first, and the
-- production rollback path remains the database restore.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM purchase_requests
                WHERE target_kind = 'SECTION' OR credit_minor_units > 0
                   OR amount_received_minor_units IS NOT NULL)
       OR EXISTS (SELECT 1 FROM purchase_request_credit_lines)
       OR EXISTS (SELECT 1 FROM purchase_credit_consumptions)
       OR EXISTS (SELECT 1 FROM course_section_identities WHERE listed_for_sale)
       OR EXISTS (SELECT 1 FROM entitlements e
                   WHERE e.scope_kind = 'SECTION'
                     AND e.grant_source IN ('PURCHASE_REQUEST', 'BUNDLE_PURCHASE'))
    THEN
        RAISE EXCEPTION 'cannot roll back 0060: Section commerce data exists; schema 59 cannot hold it';
    END IF;
END $$;

DROP TRIGGER IF EXISTS entitlements_section_scope_valid ON entitlements;
DROP FUNCTION IF EXISTS entitlements_section_scope_valid();
DROP INDEX IF EXISTS entitlements_one_active_student_section;

DROP TRIGGER IF EXISTS purchase_credit_consumptions_append_only ON purchase_credit_consumptions;
DROP TRIGGER IF EXISTS purchase_request_credit_lines_append_only ON purchase_request_credit_lines;
DROP FUNCTION IF EXISTS purchase_credit_reject_mutation();
DROP TABLE IF EXISTS purchase_credit_consumptions;
DROP TABLE IF EXISTS purchase_request_credit_lines;

DROP INDEX IF EXISTS purchase_requests_section_credit_idx;
DROP INDEX IF EXISTS purchase_requests_one_active_section_student;
DROP INDEX IF EXISTS purchase_requests_one_active_course_email;
CREATE UNIQUE INDEX purchase_requests_one_active_course_email
    ON purchase_requests (course_id, normalized_email)
    WHERE state IN ('WAITING_PAYMENT', 'INVITATION_CREATED');
DROP INDEX IF EXISTS purchase_requests_one_active_course_student;
CREATE UNIQUE INDEX purchase_requests_one_active_course_student
    ON purchase_requests (course_id, requester_account_id)
    WHERE requester_account_id IS NOT NULL
      AND state IN ('WAITING_PAYMENT', 'INVITATION_CREATED');

DROP TRIGGER IF EXISTS purchase_requests_v3_terms_immutable ON purchase_requests;
DROP FUNCTION IF EXISTS purchase_request_v3_terms_immutable();

ALTER TABLE purchase_requests
    DROP CONSTRAINT purchase_requests_transition_coherent;
ALTER TABLE purchase_requests
    ADD CONSTRAINT purchase_requests_transition_coherent
        CHECK (
            (target_kind = 'COURSE' AND (
                (state = 'WAITING_PAYMENT'
                    AND payment_confirmed_by_account_id IS NULL AND payment_confirmed_at IS NULL
                    AND invitation_id IS NULL AND invitation_created_at IS NULL
                    AND access_ends_at_snapshot IS NULL AND access_granted_at IS NULL AND cancelled_at IS NULL)
                OR (state = 'INVITATION_CREATED'
                    AND payment_confirmed_by_account_id IS NOT NULL AND payment_confirmed_at IS NOT NULL
                    AND invitation_id IS NOT NULL AND invitation_created_at IS NOT NULL
                    AND access_ends_at_snapshot IS NOT NULL AND access_granted_at IS NULL AND cancelled_at IS NULL)
                OR (state = 'ACCESS_GRANTED'
                    AND payment_confirmed_by_account_id IS NOT NULL AND payment_confirmed_at IS NOT NULL
                    AND access_ends_at_snapshot IS NOT NULL AND access_granted_at IS NOT NULL
                    AND cancelled_at IS NULL
                    AND (
                        (invitation_id IS NOT NULL AND invitation_created_at IS NOT NULL)
                        OR
                        (invitation_id IS NULL AND invitation_created_at IS NULL)
                    ))
                OR (state = 'CANCELLED' AND cancelled_at IS NOT NULL AND access_granted_at IS NULL)
            ))
            OR
            (target_kind = 'BUNDLE' AND invitation_id IS NULL AND invitation_created_at IS NULL
                AND access_ends_at_snapshot IS NULL AND (
                (state = 'WAITING_PAYMENT'
                    AND payment_confirmed_by_account_id IS NULL AND payment_confirmed_at IS NULL
                    AND access_granted_at IS NULL AND cancelled_at IS NULL)
                OR (state = 'ACCESS_GRANTED'
                    AND payment_confirmed_by_account_id IS NOT NULL AND payment_confirmed_at IS NOT NULL
                    AND access_granted_at IS NOT NULL AND cancelled_at IS NULL)
                OR (state = 'CANCELLED' AND cancelled_at IS NOT NULL AND access_granted_at IS NULL)
            ))
        );

ALTER TABLE purchase_requests
    DROP CONSTRAINT purchase_requests_amount_received_valid,
    DROP CONSTRAINT purchase_requests_quote_expiry_valid,
    DROP CONSTRAINT purchase_requests_credit_valid,
    DROP CONSTRAINT purchase_requests_offer_quote_valid,
    ADD CONSTRAINT purchase_requests_offer_quote_valid CHECK (
        regular_price_minor_units IS NULL
        OR regular_price_minor_units = price_minor_units
        OR (price_minor_units > 0 AND price_minor_units < regular_price_minor_units)
    ),
    DROP CONSTRAINT purchase_requests_regular_price_valid,
    ADD CONSTRAINT purchase_requests_regular_price_valid CHECK (
        regular_price_minor_units IS NULL OR regular_price_minor_units >= price_minor_units
    ),
    DROP CONSTRAINT purchase_requests_target_valid,
    ADD CONSTRAINT purchase_requests_target_valid CHECK (
        (target_kind = 'COURSE'
            AND course_id IS NOT NULL AND bundle_id IS NULL
            AND bundle_revision IS NULL AND bundle_title_ar IS NULL AND bundle_title_en IS NULL)
        OR
        (target_kind = 'BUNDLE'
            AND course_id IS NULL AND bundle_id IS NOT NULL
            AND bundle_revision IS NOT NULL AND bundle_revision >= 1
            AND bundle_title_ar IS NOT NULL AND length(trim(bundle_title_ar)) > 0
            AND bundle_title_en IS NOT NULL AND length(trim(bundle_title_en)) > 0)
    ),
    DROP CONSTRAINT purchase_requests_section_identity_fk,
    DROP COLUMN amount_received_note,
    DROP COLUMN amount_received_minor_units,
    DROP COLUMN quote_expires_at,
    DROP COLUMN gross_price_minor_units,
    DROP COLUMN credit_minor_units,
    DROP COLUMN section_title_en,
    DROP COLUMN section_title_ar,
    DROP COLUMN section_identity_id;

ALTER TABLE course_section_identities
    DROP COLUMN listing_updated_at,
    DROP COLUMN listed_for_sale;
