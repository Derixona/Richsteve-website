-- Richsteve Academy - Avatars, first-login setup, departure records, and
-- case-insensitive login lookups (PostgreSQL / Neon).
--
-- WHY THIS MIGRATION EXISTS
--   1. Parents had no way to store a profile picture (teachers and students
--      already had an avatar_path column) -- both the first-login setup flow
--      and the dashboard profile cards need one.
--   2. The admin / admin-staff avatar was previously only logged, never
--      stored. admin_credentials is the only table that belongs to those
--      two accounts, so the avatar lives there too.
--   3. Students who transfer or leave the school were only flagged inactive,
--      with no record of *why* or *when*. These columns capture that history
--      so records can be archived instead of deleted.
--   4. Login lookups compared identifiers case-sensitively, so a teacher who
--      typed their employee number or email with different capitalisation got
--      a confusing "invalid credentials" error. These functional indexes make
--      the case-insensitive lookups in handlers/auth.go fast.
--
-- Every statement is idempotent and safe to re-run.

-- ==========================================
-- PROFILE PICTURES
-- ==========================================
ALTER TABLE parents ADD COLUMN IF NOT EXISTS avatar_path VARCHAR(255) NOT NULL DEFAULT '';
ALTER TABLE admin_credentials ADD COLUMN IF NOT EXISTS avatar_path VARCHAR(255) NOT NULL DEFAULT '';

-- ==========================================
-- STUDENT DEPARTURE / ARCHIVE RECORD
-- ==========================================
-- Used for students who transferred or otherwise left without graduating.
-- Graduating uses the existing status/graduated_at/graduation_session_id
-- columns from migration 009.
ALTER TABLE students ADD COLUMN IF NOT EXISTS departure_reason VARCHAR(100);
ALTER TABLE students ADD COLUMN IF NOT EXISTS departure_notes TEXT;
ALTER TABLE students ADD COLUMN IF NOT EXISTS departed_at TIMESTAMPTZ;

-- ==========================================
-- CASE-INSENSITIVE LOGIN LOOKUPS
-- ==========================================
-- These are plain (non-unique) indexes: they only make
-- "WHERE LOWER(email) = LOWER($1)" fast. Uniqueness is still enforced by the
-- existing case-sensitive UNIQUE constraints, and duplicate detection during
-- registration now also compares case-insensitively (see handlers).
CREATE INDEX IF NOT EXISTS idx_students_lower_email ON students (LOWER(email));
CREATE INDEX IF NOT EXISTS idx_students_lower_reg_number ON students (LOWER(reg_number));
CREATE INDEX IF NOT EXISTS idx_teachers_lower_email ON teachers (LOWER(email));
CREATE INDEX IF NOT EXISTS idx_teachers_lower_employee_number ON teachers (LOWER(employee_number));
CREATE INDEX IF NOT EXISTS idx_parents_lower_email ON parents (LOWER(email));
CREATE INDEX IF NOT EXISTS idx_parents_lower_user_name ON parents (LOWER(user_name));
