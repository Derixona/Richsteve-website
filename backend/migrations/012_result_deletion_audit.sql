-- Richsteve Academy - Result Deletion Audit Trail (PostgreSQL / Neon)
--
-- Deleting a result is the single most destructive action in the result
-- workflow, and it is restricted to the MAIN ADMIN only. That restriction is
-- only meaningful if there is a durable record of who used it.
--
-- WHY A NEW TABLE INSTEAD OF result_audit_logs:
-- result_audit_logs.result_id is declared
--   REFERENCES results(id) ON DELETE CASCADE
-- so any audit row written about a deletion would be cascaded away by the
-- very DELETE it is meant to record -- the trail would erase itself. This
-- table deliberately stores result_id as a plain INTEGER with no foreign
-- key, so the record outlives the row it describes.
--
-- It also snapshots the result's values, so the record stays meaningful even
-- after the student, subject, or class it referred to has changed.

CREATE TABLE IF NOT EXISTS result_deletions (
    id                 SERIAL PRIMARY KEY,
    result_id          INTEGER      NOT NULL,  -- intentionally NOT a foreign key
    student_id         INTEGER      NOT NULL,
    student_reg_number VARCHAR(50)  NOT NULL DEFAULT '',
    subject            VARCHAR(100) NOT NULL DEFAULT '',
    class              VARCHAR(50)  NOT NULL DEFAULT '',
    session            VARCHAR(50)  NOT NULL DEFAULT '',
    term               VARCHAR(50)  NOT NULL DEFAULT '',
    ca_score           NUMERIC(5, 2) NOT NULL DEFAULT 0,
    exam_score         NUMERIC(5, 2) NOT NULL DEFAULT 0,
    total_score        NUMERIC(5, 2) NOT NULL DEFAULT 0,
    was_published      BOOLEAN      NOT NULL DEFAULT FALSE,
    deleted_by         VARCHAR(100) NOT NULL DEFAULT '',
    deleted_by_role    VARCHAR(30)  NOT NULL DEFAULT '',
    deleted_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_result_deletions_student_id ON result_deletions (student_id);
CREATE INDEX IF NOT EXISTS idx_result_deletions_deleted_at ON result_deletions (deleted_at);
