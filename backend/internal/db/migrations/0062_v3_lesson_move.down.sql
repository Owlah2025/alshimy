-- Reverses 0062.
--
-- Schema 61 pins every Lesson row to the Section its identity was created in
-- and has no preservation. Rolling back with a moved Lesson would fail the
-- restored constraint, and dropping preservation would take a kept Lesson
-- away from the Students who own it. This refuses in either case; the
-- production rollback path remains the database restore.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM course_lesson_preservations) THEN
        RAISE EXCEPTION 'cannot roll back 0062: a moved Lesson is preserved for a Student; schema 61 would take it away';
    END IF;
    IF EXISTS (
        SELECT 1 FROM course_lessons cl
        JOIN course_lesson_identities cli ON cli.id = cl.lesson_identity_id
        WHERE cli.section_identity_id <> cl.section_identity_id
    ) THEN
        RAISE EXCEPTION 'cannot roll back 0062: a Lesson is in a Section other than the one it was created in';
    END IF;
END $$;

DROP TABLE IF EXISTS course_lesson_preservations;

ALTER TABLE course_lessons
    DROP CONSTRAINT IF EXISTS fk_course_lessons_identity,
    ADD CONSTRAINT fk_course_lessons_identity
        FOREIGN KEY (lesson_identity_id, course_id, section_identity_id)
        REFERENCES course_lesson_identities (id, course_id, section_identity_id) ON DELETE CASCADE;

ALTER TABLE course_lesson_identities
    DROP CONSTRAINT IF EXISTS course_lesson_identities_id_course_unique;
