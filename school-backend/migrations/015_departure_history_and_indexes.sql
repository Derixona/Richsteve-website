-- Richsteve Academy - Departure History + Query Indexes (PostgreSQL / Neon)
--
-- WHY THIS MIGRATION EXISTS
--   1. promotion_history.status rejected 'transferred' and 'inactive', which
--      are the two values the departure flow writes to it. Every recorded
--      departure therefore failed at the database, and because the caller only
--      logs that failure, the academic history trail silently lost the record.
--   2. Two queries on hot paths had no index to serve them.
--
-- Safe to re-run: every statement is guarded, and the CHECK is only WIDENED.

-- ==========================================
-- 1. LET A DEPARTURE BE RECORDED
-- ==========================================
-- Migration 009 declared:
--
--     status VARCHAR(20) NOT NULL DEFAULT 'promoted'
--         CHECK (status IN ('promoted', 'graduated'))
--
-- but handlers/promotion.go RecordStudentDeparture maps the approved reason
-- through models.DepartureStatusForReason, which returns 'transferred' for a
-- move to another school and 'inactive' for every other reason. Neither value
-- was permitted, so the INSERT was rejected with SQLSTATE 23514 on every
-- departure.
--
-- The failure was easy to miss: the change that users actually see lives on the
-- students row, whose own CHECK (widened in migration 014) does allow both
-- values, and that UPDATE succeeded. Only the promotion_history mirror failed,
-- and its error was written to the log rather than returned. The observable
-- symptom is not an error message but an absence: StudentAcademicHistory reads
-- promotion_history, so a transferred or withdrawn student simply vanishes from
-- their own academic trail.
--
-- The constraint is WIDENED, never narrowed: 'promoted' and 'graduated' remain
-- permitted, so no existing row can violate the replacement and the ADD cannot
-- fail against live data.
--
-- As in migration 014, the DROP is not allowed to depend on Postgres's
-- auto-generated name. It finds every CHECK constraint whose column list is
-- exactly the status column, so a differently-named or duplicated constraint
-- cannot survive and leave the old rule silently in force.
DO $$
DECLARE
    status_col  SMALLINT;
    con_name    TEXT;
BEGIN
    SELECT attnum INTO status_col
    FROM pg_attribute
    WHERE attrelid = 'promotion_history'::regclass
      AND attname = 'status'
      AND NOT attisdropped;

    IF status_col IS NULL THEN
        RAISE EXCEPTION 'promotion_history.status column not found -- migrations are out of order';
    END IF;

    FOR con_name IN
        SELECT con.conname
        FROM pg_constraint con
        WHERE con.conrelid = 'promotion_history'::regclass
          AND con.contype = 'c'
          AND con.conkey = ARRAY[status_col]
    LOOP
        EXECUTE format('ALTER TABLE promotion_history DROP CONSTRAINT %I', con_name);
    END LOOP;
END $$;

-- Named explicitly so a later migration can target it without guessing.
ALTER TABLE promotion_history ADD CONSTRAINT promotion_history_status_check
    CHECK (status IN ('promoted', 'graduated', 'transferred', 'inactive'));

-- ==========================================
-- 2. INDEX THE PARENT DASHBOARD'S RESULT LOOKUP
-- ==========================================
-- handlers/parents.go loads a child's most recent results with
--   WHERE student_reg_number = $1 ORDER BY id DESC LIMIT 5
-- and this runs on every parent page load. The indexes on `results` cover
-- student_id (idx_results_student_id), class/session/term
-- (idx_results_class_session_term), and the unique (student_id, subject,
-- session, term) -- none of which this query can use, so it was a sequential
-- scan of the whole results table.
--
-- The query filters on the registration number rather than the ID because a
-- parent's linked child is stored as a reg number, not an ID. Indexing the
-- column that is actually filtered on is the fix; rewriting the query to join
-- on student_id would be a larger change to a route that already works.
CREATE INDEX IF NOT EXISTS idx_results_student_reg_number
    ON results (student_reg_number);

-- ==========================================
-- 3. INDEX THE ADMIN DASHBOARD'S STUDENT QUERIES
-- ==========================================
-- Both dashboard queries filter on the role and then use created_at:
--   SELECT COUNT(*) ... WHERE role = 'student' AND created_at >= NOW() - 7 days
--   SELECT ...        WHERE role = 'student' ORDER BY created_at DESC LIMIT 5
--
-- A composite index with the equality column first serves both: the range
-- predicate and the descending sort are then satisfied by the index itself,
-- with no separate sort step. Indexing created_at alone would leave the role
-- filter to be applied row by row.
--
-- The DESC matches the ORDER BY direction. It does not restrict the range scan
-- (Postgres reads a btree backwards just as cheaply), so the count query uses
-- the same index.
CREATE INDEX IF NOT EXISTS idx_students_role_created_at
    ON students (role, created_at DESC);
