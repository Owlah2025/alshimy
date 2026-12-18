-- V3 P5b (D-119 item 6): Lesson release and lock.
--
-- A live Lesson is Available (RELEASED), Unreleased (UNRELEASED, shown to Students as upcoming: published
-- and ready but never released) or Temporarily locked (LOCKED: released
-- before, locked now). The state belongs to the stable Lesson identity, not
-- to a revision, so it survives every republication and is never restored by
-- a revision. Every existing Lesson stays exactly as reachable as it is today.
ALTER TABLE course_lesson_identities
    ADD COLUMN release_state TEXT NOT NULL DEFAULT 'RELEASED',
    ADD COLUMN release_state_changed_at TIMESTAMPTZ,
    ADD CONSTRAINT course_lesson_identities_release_state_valid
        CHECK (release_state IN ('RELEASED', 'UNRELEASED', 'LOCKED')),
    ADD CONSTRAINT course_lesson_identities_release_changed_coherent
        CHECK (release_state = 'RELEASED' OR release_state_changed_at IS NOT NULL);
