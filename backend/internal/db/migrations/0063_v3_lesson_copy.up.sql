-- D-119 item 10: cross-course lesson copy.
--
-- A full copy never shares protected media across Courses: each source file is
-- duplicated into a new Asset Version owned by the destination Course. The
-- duplication runs asynchronously; this table is its durable work list. The
-- target version is created UPLOADED with no object, so until the copy and the
-- ordinary validation or scan and processing finish it is not READY and the
-- destination Lesson is not publishable.
CREATE TABLE media_copy_jobs (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_asset_version_id  UUID NOT NULL REFERENCES media_asset_versions (id),
    target_asset_version_id  UUID NOT NULL UNIQUE REFERENCES media_asset_versions (id),
    target_course_id         UUID NOT NULL REFERENCES courses (id),
    requested_by_account_id  UUID NOT NULL REFERENCES accounts (id),
    state                    TEXT NOT NULL DEFAULT 'PENDING',
    attempts                 INTEGER NOT NULL DEFAULT 0,
    last_error               TEXT,
    lease_expires_at         TIMESTAMPTZ,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at             TIMESTAMPTZ,

    CONSTRAINT media_copy_jobs_state_check CHECK (state IN ('PENDING', 'COPIED', 'FAILED')),
    CONSTRAINT media_copy_jobs_distinct CHECK (source_asset_version_id <> target_asset_version_id),
    CONSTRAINT media_copy_jobs_attempts_check CHECK (attempts >= 0),
    CONSTRAINT media_copy_jobs_completion_coherent CHECK ((state = 'PENDING') = (completed_at IS NULL))
);

CREATE INDEX media_copy_jobs_pending_idx ON media_copy_jobs (created_at, id) WHERE state = 'PENDING';
