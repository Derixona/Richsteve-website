-- Richsteve Academy - Per-student Admin Remarks (PostgreSQL / Neon)
--
-- WHY THIS IS A NEW TABLE AND NOT A COLUMN ON AN EXISTING ONE.
--
-- The review screen needs an admin's remark about a student's whole term. Two
-- existing tables could look like candidates, and neither can hold it:
--
--   `results` holds ONE ROW PER SUBJECT, and its existing `remark` column is
--   already the SUBJECT remark ("Excellent") derived from that subject's grade.
--   Putting an admin remark there would either duplicate the same sentence
--   across every one of the student's subject rows -- where the copies could
--   then disagree, with no way to say which is authoritative -- or overwrite the
--   grade remark that students already see. Worse, that choice is not
--   reversible: once remarks are written to `results.remark`, the two meanings
--   are mixed and cannot be separated again.
--
--   `result_publications` is keyed (class_id, session_id, term_id) -- one row
--   for a whole class -- so it has nowhere to put a per-student sentence. It
--   also has the wrong lifecycle: it is a record of a publish ACTION, not of
--   result content.
--
-- So the remark gets its own table, keyed the way the question is actually
-- asked: one remark per student, per session, per term. That key is also what
-- makes remarks from one term unable to overwrite another's.
--
-- Safe for existing data: this only creates a table. Every existing result
-- keeps working with no remark until an admin adds one -- the read path is a
-- LEFT JOIN, so a missing row simply renders as no remark.

CREATE TABLE IF NOT EXISTS result_remarks (
    id           SERIAL PRIMARY KEY,
    student_id   INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    session_id   INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE CASCADE,
    term_id      INTEGER NOT NULL REFERENCES terms(id) ON DELETE CASCADE,
    admin_remark TEXT NOT NULL DEFAULT '',
    created_by   VARCHAR(100),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by   VARCHAR(100),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- The uniqueness IS the safety property: one remark per student per term,
    -- and the upsert in handlers/result.go targets exactly this key, so an edit
    -- updates the existing remark instead of accumulating rows.
    --
    -- class is deliberately NOT part of the key. A remark describes a student's
    -- term, not their seat: if a student changes class mid-term, two rows would
    -- let the review screen pick either one and silently show a different
    -- sentence depending on which class was selected.
    CONSTRAINT unique_result_remark UNIQUE (student_id, session_id, term_id)
);

CREATE INDEX IF NOT EXISTS idx_result_remarks_session_term ON result_remarks (session_id, term_id);
CREATE INDEX IF NOT EXISTS idx_result_remarks_student ON result_remarks (student_id);

-- updated_at is set by the database, not trusted from the caller. Reuses the
-- set_updated_at() function created in 004_result_publication_tracking.sql;
-- migrations are applied in filename order, so it exists by the time this runs.
DROP TRIGGER IF EXISTS trg_result_remarks_updated_at ON result_remarks;
CREATE TRIGGER trg_result_remarks_updated_at
    BEFORE UPDATE ON result_remarks
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();
