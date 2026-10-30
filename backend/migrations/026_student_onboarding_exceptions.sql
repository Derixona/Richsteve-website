-- Richsteve Academy - Student Onboarding & Application Exceptions (PostgreSQL / Neon)
--
-- Migration: 026_student_onboarding_exceptions.sql
-- Part of Phase 24.5, Phase 26.1, and Phase 31.16
--
-- SAFETY & INTEGRITY GUARANTEES:
--   1. Zero destructive DDL: no DROP TABLE, DROP COLUMN, or TRUNCATE.
--   2. All DDL statements are idempotent using IF NOT EXISTS.
--   3. All existing student records are completely preserved.
--   4. Default values ensure full backward compatibility with active students:
--      - passport_confirmation_type: 'compliant'
--      - uniform_exception_status: 'not_requested'
--      - academic_result_exception_status: 'not_requested'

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
