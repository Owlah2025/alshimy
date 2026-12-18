-- Reverses 0061.
--
-- Schema 60 has no release state: dropping it would make every unreleased
-- and Temporarily locked Lesson available at once. This refuses while any
-- Lesson is not RELEASED; a deliberate rollback releases them through the
-- audited Instructor action first, and the production rollback path remains
-- the database restore.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM course_lesson_identities WHERE release_state <> 'RELEASED') THEN
        RAISE EXCEPTION 'cannot roll back 0061: a Lesson is unreleased or temporarily locked; schema 60 would make it available';
    END IF;
END $$;

ALTER TABLE course_lesson_identities
    DROP CONSTRAINT IF EXISTS course_lesson_identities_release_changed_coherent,
    DROP CONSTRAINT IF EXISTS course_lesson_identities_release_state_valid,
    DROP COLUMN IF EXISTS release_state_changed_at,
    DROP COLUMN IF EXISTS release_state;
