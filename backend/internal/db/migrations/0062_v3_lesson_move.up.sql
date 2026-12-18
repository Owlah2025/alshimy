-- V3 P6a (D-119 item 9): same-Course Lesson move with preservation.
--
-- 0010 pinned every revision row of a Lesson to the Section its identity was
-- created in: course_lessons referenced (lesson identity, Course, Section
-- identity) as one key. A Lesson could therefore never change Section. The
-- row now references the Lesson identity within its Course only, so a
-- candidate revision may place an existing Lesson in another Section of the
-- same Course. Moving between Courses stays impossible: both keys carry the
-- Course. course_lesson_identities.section_identity_id keeps the Section the
-- Lesson was created in; nothing decides access from it.
ALTER TABLE course_lesson_identities
    ADD CONSTRAINT course_lesson_identities_id_course_unique UNIQUE (id, course_id);

ALTER TABLE course_lessons
    DROP CONSTRAINT fk_course_lessons_identity,
    ADD CONSTRAINT fk_course_lessons_identity
        FOREIGN KEY (lesson_identity_id, course_id)
        REFERENCES course_lesson_identities (id, course_id) ON DELETE CASCADE;

-- A Student who owned a moved Lesson's previous Section when the move was
-- published keeps that Lesson — and only that Lesson — through the same
-- SECTION Entitlement. One row per (Entitlement, Lesson), written inside the
-- publication transaction that made the move live. A record bought later
-- never gains one, so new buyers of the previous Section do not get the
-- Lesson. The row grants nothing by itself: the evaluator still applies the
-- Entitlement's expiry, revocation, suspension, retirement and release rules.
CREATE TABLE course_lesson_preservations (
    id                        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    course_id                 UUID NOT NULL,
    lesson_identity_id        UUID NOT NULL,
    entitlement_id            UUID NOT NULL REFERENCES entitlements (id),
    from_section_identity_id  UUID NOT NULL,
    to_section_identity_id    UUID NOT NULL,
    course_revision_id        UUID NOT NULL REFERENCES course_revisions (id),
    created_at                TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT fk_course_lesson_preservations_lesson
        FOREIGN KEY (lesson_identity_id, course_id) REFERENCES course_lesson_identities (id, course_id),
    CONSTRAINT fk_course_lesson_preservations_from_section
        FOREIGN KEY (from_section_identity_id, course_id) REFERENCES course_section_identities (id, course_id),
    CONSTRAINT fk_course_lesson_preservations_to_section
        FOREIGN KEY (to_section_identity_id, course_id) REFERENCES course_section_identities (id, course_id),
    CONSTRAINT course_lesson_preservations_entitlement_lesson_unique UNIQUE (entitlement_id, lesson_identity_id),
    CONSTRAINT course_lesson_preservations_sections_differ CHECK (from_section_identity_id <> to_section_identity_id)
);

CREATE INDEX course_lesson_preservations_lesson_idx
    ON course_lesson_preservations (lesson_identity_id, entitlement_id);

-- Preservation is access evidence: it is never edited or deleted.
CREATE TRIGGER course_lesson_preservations_append_only
    BEFORE UPDATE OR DELETE ON course_lesson_preservations
    FOR EACH ROW EXECUTE FUNCTION immutable_evidence_reject_mutation();
