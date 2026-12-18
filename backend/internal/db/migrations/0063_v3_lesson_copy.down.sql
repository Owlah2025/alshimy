-- Refuses while any copy was ever requested: dropping the work list would
-- strand an in-flight copy and erase how a destination Asset Version came to be.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM media_copy_jobs) THEN
        RAISE EXCEPTION 'cannot roll back 0063: a lesson media copy exists; retain schema 63';
    END IF;
END $$;

DROP TABLE media_copy_jobs;
