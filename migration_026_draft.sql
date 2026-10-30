-- =============================================================================
-- MIGRATION 026: PASSPORT SINGLE-CHOICE & ACADEMIC RESULT EXCEPTION AUDIT
-- ADDITIVE AUDIT SCHEMA FOR APPLICATION EXCEPTION WORKFLOWS
-- =============================================================================
--
-- STATUS: PREPARED — NOT YET APPLIED (DRAFT)
--
-- DO NOT place this file in backend/migrations/ until you have received
-- explicit production-apply approval and confirmed a database backup exists.
-- Placing this file in backend/migrations/ will cause it to auto-apply on the
-- next server startup (AUTO_MIGRATE defaults to true).
--
-- HOW TO APPLY WHEN APPROVED:
--   1. Confirm DATABASE_URL points at the intended target.
--   2. Confirm a recent backup exists.
--   3. Copy this file to backend/migrations/026_passport_academic_exceptions.sql
--   4. Restart the server (or run: cd backend && go run . -migrate)
--   5. Verify the schema_migrations table records this file.
--
-- ROLLBACK NOTES:
--   SAFE (no data loss):
--     ALTER TABLE students DROP COLUMN IF EXISTS passport_confirmation_type;
--     ALTER TABLE students DROP COLUMN IF EXISTS uniform_exception_reason;
--     ALTER TABLE students DROP COLUMN IF EXISTS uniform_exception_status;
--     ALTER TABLE students DROP COLUMN IF EXISTS academic_result_path;
--     ALTER TABLE students DROP COLUMN IF EXISTS academic_result_exception_requested;
--     ALTER TABLE students DROP COLUMN IF EXISTS academic_result_exception_reason;
--     ALTER TABLE students DROP COLUMN IF EXISTS academic_result_exception_status;
--
-- BACKFILL POLICY:
--   Existing active student rows default to 'compliant' passport status and
--   'not_requested' exception status. No existing student records are modified
--   or deleted.
--
-- =============================================================================

-- 1. Passport Confirmation and Uniform Exception tracking
ALTER TABLE students ADD COLUMN IF NOT EXISTS passport_confirmation_type VARCHAR(50)  NOT NULL DEFAULT 'compliant';
ALTER TABLE students ADD COLUMN IF NOT EXISTS uniform_exception_reason   TEXT         NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS uniform_exception_status   VARCHAR(30)  NOT NULL DEFAULT 'not_requested'
    CHECK (uniform_exception_status IN ('not_requested', 'pending_review', 'approved', 'rejected'));

-- 2. Academic Result and Result Exception tracking
ALTER TABLE students ADD COLUMN IF NOT EXISTS academic_result_path                VARCHAR(255) NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS academic_result_exception_requested BOOLEAN      NOT NULL DEFAULT FALSE;
ALTER TABLE students ADD COLUMN IF NOT EXISTS academic_result_exception_reason    TEXT         NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS academic_result_exception_status    VARCHAR(30)  NOT NULL DEFAULT 'not_requested'
    CHECK (academic_result_exception_status IN ('not_requested', 'pending_review', 'approved', 'rejected'));

-- 3. Indexes for Administrative Exception Audits
CREATE INDEX IF NOT EXISTS idx_students_uniform_exception_status
    ON students (uniform_exception_status) WHERE uniform_exception_status = 'pending_review';

CREATE INDEX IF NOT EXISTS idx_students_academic_exception_status
    ON students (academic_result_exception_status) WHERE academic_result_exception_status = 'pending_review';

