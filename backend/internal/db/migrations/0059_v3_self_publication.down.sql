-- Reverses the schema half of 0059.
--
-- The review-era state conversion is not reversed: a DRAFT revision is a valid
-- schema-58 shape, and re-submitting it to a review queue that no longer gates
-- anything would invent an Admin decision nobody asked for.
--
-- Dropping the review tables destroys Admin review state and notes, which schema
-- 58 cannot hold. This refuses while any exist; a deliberate rollback exports
-- them first.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM admin_activity_reviews)
       OR EXISTS (SELECT 1 FROM admin_activity_review_notes) THEN
        RAISE EXCEPTION 'cannot roll back 0059: Admin activity reviews or notes exist; schema 58 cannot hold them';
    END IF;
END $$;

DROP TRIGGER IF EXISTS admin_activity_review_notes_append_only ON admin_activity_review_notes;
DROP FUNCTION IF EXISTS admin_activity_review_notes_reject_mutation();
DROP TABLE IF EXISTS admin_activity_review_notes;
DROP TABLE IF EXISTS admin_activity_reviews;
