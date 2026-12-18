-- V3 P4 (D-119 items 3-5): Section commerce and upgrade credit.
--
-- Everything here is additive. No existing row changes meaning: every current
-- purchase request is a COURSE or BUNDLE request with no credit, no quote
-- expiry and no recorded amount, and every check below accepts exactly that
-- shape. Section ownership was already representable (entitlements.scope_kind
-- has allowed SECTION since 0012) but nothing could create it; this adds the
-- request shape that can, and the constraints that make it safe to.

-- 1. FOR-SALE LISTING
--
-- Whether a Section can be bought on its own is a commercial property of the
-- stable Section identity, like its price (course_price_changes.section_id
-- references the identity too), so it survives revisions. It defaults to not
-- listed: a price alone never puts a Section on sale.
ALTER TABLE course_section_identities
    ADD COLUMN listed_for_sale BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN listing_updated_at TIMESTAMPTZ;

-- 2. PURCHASE REQUEST SHAPES
--
-- SECTION: one stable Section identity of one Course, with title snapshots.
-- Credit on a COURSE request makes it an upgrade quote: gross is the full-course
-- price at quote time, credit is what the Student already paid for Sections of
-- this Course, and the price owed is never below zero. A credit-bearing quote
-- and a SECTION quote expire; a plain COURSE or BUNDLE request keeps the
-- no-expiry behaviour it has today.
--
-- amount_received_minor_units is what an Admin confirms was actually received.
-- It is written only at confirmation and is the sole basis for upgrade credit.
ALTER TABLE purchase_requests
    ADD COLUMN section_identity_id         UUID,
    ADD COLUMN section_title_ar            TEXT,
    ADD COLUMN section_title_en            TEXT,
    ADD COLUMN credit_minor_units          BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN gross_price_minor_units     BIGINT,
    ADD COLUMN quote_expires_at            TIMESTAMPTZ,
    ADD COLUMN amount_received_minor_units BIGINT,
    ADD COLUMN amount_received_note        TEXT,
    ADD CONSTRAINT purchase_requests_section_identity_fk
        FOREIGN KEY (section_identity_id, course_id)
        REFERENCES course_section_identities (id, course_id);

ALTER TABLE purchase_requests
    DROP CONSTRAINT purchase_requests_target_valid,
    ADD CONSTRAINT purchase_requests_target_valid CHECK (
        (target_kind = 'COURSE'
            AND course_id IS NOT NULL AND bundle_id IS NULL
            AND bundle_revision IS NULL AND bundle_title_ar IS NULL AND bundle_title_en IS NULL
            AND section_identity_id IS NULL AND section_title_ar IS NULL AND section_title_en IS NULL)
        OR
        (target_kind = 'BUNDLE'
            AND course_id IS NULL AND bundle_id IS NOT NULL
            AND bundle_revision IS NOT NULL AND bundle_revision >= 1
            AND bundle_title_ar IS NOT NULL AND length(trim(bundle_title_ar)) > 0
            AND bundle_title_en IS NOT NULL AND length(trim(bundle_title_en)) > 0
            AND section_identity_id IS NULL AND section_title_ar IS NULL AND section_title_en IS NULL)
        OR
        (target_kind = 'SECTION'
            AND course_id IS NOT NULL AND bundle_id IS NULL
            AND bundle_revision IS NULL AND bundle_title_ar IS NULL AND bundle_title_en IS NULL
            AND section_identity_id IS NOT NULL
            AND section_title_ar IS NOT NULL AND length(trim(section_title_ar)) > 0
            AND section_title_en IS NOT NULL AND length(trim(section_title_en)) > 0
            AND quote_expires_at IS NOT NULL)
    ),
    DROP CONSTRAINT purchase_requests_regular_price_valid,
    ADD CONSTRAINT purchase_requests_regular_price_valid CHECK (
        regular_price_minor_units IS NULL
        OR regular_price_minor_units >= COALESCE(gross_price_minor_units, price_minor_units)
    ),
    DROP CONSTRAINT purchase_requests_offer_quote_valid,
    ADD CONSTRAINT purchase_requests_offer_quote_valid CHECK (
        regular_price_minor_units IS NULL
        OR regular_price_minor_units = COALESCE(gross_price_minor_units, price_minor_units)
        OR (COALESCE(gross_price_minor_units, price_minor_units) > 0
            AND COALESCE(gross_price_minor_units, price_minor_units) < regular_price_minor_units)
    ),
    ADD CONSTRAINT purchase_requests_credit_valid CHECK (
        (credit_minor_units = 0 AND gross_price_minor_units IS NULL)
        OR (target_kind = 'COURSE'
            AND credit_minor_units > 0
            AND gross_price_minor_units IS NOT NULL AND gross_price_minor_units >= 0
            AND price_minor_units = GREATEST(0, gross_price_minor_units - credit_minor_units)
            AND quote_expires_at IS NOT NULL)
    ),
    ADD CONSTRAINT purchase_requests_quote_expiry_valid CHECK (
        quote_expires_at IS NULL OR quote_expires_at > requested_at
    ),
    ADD CONSTRAINT purchase_requests_amount_received_valid CHECK (
        (amount_received_minor_units IS NULL AND amount_received_note IS NULL)
        OR (amount_received_minor_units IS NOT NULL
            AND amount_received_minor_units BETWEEN 0 AND 10000000
            AND payment_confirmed_at IS NOT NULL
            AND (amount_received_note IS NULL
                 OR length(trim(amount_received_note)) BETWEEN 1 AND 500))
    );

-- The SECTION branch mirrors the direct COURSE grant: no invitation, and a
-- granted request carries its payment-confirmation and expiry evidence. COURSE
-- and BUNDLE branches are reproduced exactly as 0044 wrote them.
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
            OR
            (target_kind = 'SECTION' AND invitation_id IS NULL AND invitation_created_at IS NULL AND (
                (state = 'WAITING_PAYMENT'
                    AND payment_confirmed_by_account_id IS NULL AND payment_confirmed_at IS NULL
                    AND access_ends_at_snapshot IS NULL AND access_granted_at IS NULL AND cancelled_at IS NULL)
                OR (state = 'ACCESS_GRANTED'
                    AND payment_confirmed_by_account_id IS NOT NULL AND payment_confirmed_at IS NOT NULL
                    AND access_ends_at_snapshot IS NOT NULL AND access_granted_at IS NOT NULL
                    AND cancelled_at IS NULL)
                OR (state = 'CANCELLED' AND cancelled_at IS NOT NULL AND access_granted_at IS NULL)
            ))
        );

-- The quoted terms of a SECTION or credit-bearing request never change once
-- written, and an amount received, once confirmed, is never rewritten. COURSE
-- and BUNDLE snapshot rules that already exist are untouched.
CREATE FUNCTION purchase_request_v3_terms_immutable() RETURNS TRIGGER AS $$
BEGIN
    IF (OLD.target_kind = 'SECTION' OR OLD.credit_minor_units > 0
        OR NEW.target_kind = 'SECTION' OR NEW.credit_minor_units > 0)
       AND (
           OLD.target_kind IS DISTINCT FROM NEW.target_kind
           OR OLD.course_id IS DISTINCT FROM NEW.course_id
           OR OLD.requester_account_id IS DISTINCT FROM NEW.requester_account_id
           OR OLD.section_identity_id IS DISTINCT FROM NEW.section_identity_id
           OR OLD.section_title_ar IS DISTINCT FROM NEW.section_title_ar
           OR OLD.section_title_en IS DISTINCT FROM NEW.section_title_en
           OR OLD.price_minor_units IS DISTINCT FROM NEW.price_minor_units
           OR OLD.regular_price_minor_units IS DISTINCT FROM NEW.regular_price_minor_units
           OR OLD.credit_minor_units IS DISTINCT FROM NEW.credit_minor_units
           OR OLD.gross_price_minor_units IS DISTINCT FROM NEW.gross_price_minor_units
           OR OLD.quote_expires_at IS DISTINCT FROM NEW.quote_expires_at
           OR OLD.requested_at IS DISTINCT FROM NEW.requested_at
       )
    THEN
        RAISE EXCEPTION 'Section or upgrade purchase quote is immutable'
            USING ERRCODE = 'restrict_violation';
    END IF;
    IF OLD.amount_received_minor_units IS NOT NULL
       AND (OLD.amount_received_minor_units IS DISTINCT FROM NEW.amount_received_minor_units
            OR OLD.amount_received_note IS DISTINCT FROM NEW.amount_received_note)
    THEN
        RAISE EXCEPTION 'A confirmed amount received is immutable'
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER purchase_requests_v3_terms_immutable
    BEFORE UPDATE ON purchase_requests
    FOR EACH ROW EXECUTE FUNCTION purchase_request_v3_terms_immutable();

-- 3. ACTIVE-REQUEST UNIQUENESS
--
-- The two COURSE indexes are rebuilt scoped to COURSE so a SECTION request,
-- which also carries course_id, never collides with them. Bundle rows carry no
-- course_id and were never covered. One live COURSE request per Student and
-- Course still holds, which is what keeps an upgrade quote from coexisting
-- with a plain full-course request. One live request per Student and Section.
DROP INDEX purchase_requests_one_active_course_student;
CREATE UNIQUE INDEX purchase_requests_one_active_course_student
    ON purchase_requests (course_id, requester_account_id)
    WHERE target_kind = 'COURSE' AND requester_account_id IS NOT NULL
      AND state IN ('WAITING_PAYMENT', 'INVITATION_CREATED');

DROP INDEX purchase_requests_one_active_course_email;
CREATE UNIQUE INDEX purchase_requests_one_active_course_email
    ON purchase_requests (course_id, normalized_email)
    WHERE target_kind = 'COURSE' AND state IN ('WAITING_PAYMENT', 'INVITATION_CREATED');

CREATE UNIQUE INDEX purchase_requests_one_active_section_student
    ON purchase_requests (section_identity_id, requester_account_id)
    WHERE target_kind = 'SECTION' AND requester_account_id IS NOT NULL
      AND state = 'WAITING_PAYMENT';

CREATE INDEX purchase_requests_section_credit_idx
    ON purchase_requests (requester_account_id, course_id)
    WHERE target_kind = 'SECTION' AND state = 'ACCESS_GRANTED';

-- 4. UPGRADE CREDIT
--
-- An upgrade quote lists the confirmed Section payments it credits, as they
-- were when quoted. A confirmed upgrade consumes each of them exactly once:
-- the primary key on the source request is what makes a credit line
-- unspendable a second time, whichever request tries.
CREATE TABLE purchase_request_credit_lines (
    purchase_request_id        UUID NOT NULL REFERENCES purchase_requests (id),
    source_purchase_request_id UUID NOT NULL REFERENCES purchase_requests (id),
    amount_minor_units         BIGINT NOT NULL,

    PRIMARY KEY (purchase_request_id, source_purchase_request_id),
    CONSTRAINT purchase_credit_lines_amount_positive CHECK (amount_minor_units > 0),
    CONSTRAINT purchase_credit_lines_not_self CHECK (purchase_request_id <> source_purchase_request_id)
);

CREATE TABLE purchase_credit_consumptions (
    source_purchase_request_id     UUID PRIMARY KEY REFERENCES purchase_requests (id),
    consumed_by_purchase_request_id UUID NOT NULL REFERENCES purchase_requests (id),
    amount_minor_units             BIGINT NOT NULL,
    consumed_at                    TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT purchase_credit_consumptions_amount_positive CHECK (amount_minor_units > 0)
);

CREATE FUNCTION purchase_credit_reject_mutation() RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION '% is append-only', TG_TABLE_NAME;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER purchase_request_credit_lines_append_only
    BEFORE UPDATE OR DELETE ON purchase_request_credit_lines
    FOR EACH ROW EXECUTE FUNCTION purchase_credit_reject_mutation();

CREATE TRIGGER purchase_credit_consumptions_append_only
    BEFORE UPDATE OR DELETE ON purchase_credit_consumptions
    FOR EACH ROW EXECUTE FUNCTION purchase_credit_reject_mutation();

-- 5. SECTION ENTITLEMENTS
--
-- BR-024 gains its SECTION twin: one ACTIVE record per Student per Section. A
-- SECTION record's scope must be a Section identity of the same Course; a
-- composite FK cannot be scoped to one scope_kind, so a trigger enforces it.
CREATE UNIQUE INDEX entitlements_one_active_student_section
    ON entitlements (student_account_id, scope_id)
    WHERE state = 'ACTIVE' AND scope_kind = 'SECTION';

CREATE FUNCTION entitlements_section_scope_valid() RETURNS TRIGGER AS $$
BEGIN
    IF NEW.scope_kind = 'SECTION' AND NOT EXISTS (
        SELECT 1 FROM course_section_identities csi
         WHERE csi.id = NEW.scope_id AND csi.course_id = NEW.course_id
    ) THEN
        RAISE EXCEPTION 'SECTION entitlement scope must be a Section of its Course'
            USING ERRCODE = 'foreign_key_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER entitlements_section_scope_valid
    BEFORE INSERT OR UPDATE OF scope_kind, scope_id, course_id ON entitlements
    FOR EACH ROW EXECUTE FUNCTION entitlements_section_scope_valid();
