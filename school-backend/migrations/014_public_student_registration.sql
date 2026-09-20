-- Richsteve Academy - Public Student Self-Registration (PostgreSQL / Neon)
--
-- ============================================================================
-- REBASELINED AFTER APPLICATION -- READ THIS BEFORE EDITING THIS FILE.
-- ============================================================================
--   This migration was applied to the database on 2026-09-17 22:22 UTC from an
--   EARLIER revision of this file. That revision was never committed to git --
--   it exists in no commit, stash or editor history -- and the file was then
--   edited at 22:36 UTC, so the checksum recorded in schema_migrations no longer
--   matches the text below. The bytes that actually ran cannot be recovered to
--   compare against, so this is the one case the migration runner cannot resolve
--   by itself.
--
--   The two declaration lines at the end of this block record that
--   reconciliation explicitly, so the runner accounts for the difference instead
--   of warning about it. Both are verified on every start:
--
--     "rebaselined-applied-checksum" -- the checksum schema_migrations holds for
--         this version, i.e. the revision that actually ran. The declaration is
--         valid only while the recorded value equals it, so a different recorded
--         checksum still warns.
--
--     "rebaselined-body-checksum" -- sha256 of this file with the declaration
--         lines removed, i.e. of the text below. Editing anything else in this
--         file changes that hash and brings the warning straight back, so a
--         rebaseline cannot be used to smuggle in a later edit.
--
--   WHY THIS IS NOT MERELY SILENCING A WARNING. The live schema was inspected
--   and matches this file exactly: students.date_of_birth, students.approved_at
--   and students.approved_by all exist, and there is exactly ONE status CHECK on
--   students, permitting 'pending' with the same value list written below. No
--   table, index or constraint exists that these statements do not account for.
--   Nothing this file declares is missing from the database, so there is no
--   schema change to re-run -- re-running it would anyway be a no-op, because
--   every statement here is guarded.
--
--   If this file needs to change again, the change belongs in a NEW numbered
--   migration. Do not add a third declaration line to cover a later edit.
-- ============================================================================
-- rebaselined-applied-checksum: e77a011988c0a7f6f37d6d47156e8d45d6daa1c2a0f8e056865de7d26890d95f
-- rebaselined-body-checksum: 392679b8e4968c9eb4953c6a4d73238a9b69bcd5eb720c6217e76e6aa77b8d10
--
-- WHY THIS MIGRATION EXISTS
--   Until now a student record could only be created by an admin or admin
--   staff, one at a time (POST /student/register is role-gated). That does not
--   scale to intaking a whole school. Students may now register themselves
--   through a public form, and the account lands in a 'pending' state until
--   the school office approves it.
--
--   That needs two schema changes:
--     1. a date of birth on the student record (collected by the new form),
--     2. a 'pending' lifecycle status, which the existing CHECK does not allow.
--
-- WHAT THIS MIGRATION DELIBERATELY DOES NOT DO
--   It does not add any column for the academic session. The registration form
--   never asks for one and the backend never trusts one from the client: the
--   handler assigns the school's currently active session exactly as the
--   existing admin-created flow does (helpers.ActiveAcademicSession). Storing a
--   client-supplied session would make it possible to enrol a student into an
--   arbitrary year.
--
-- Safe to re-run: every statement is guarded.

-- ==========================================
-- DATE OF BIRTH
-- ==========================================
ALTER TABLE students ADD COLUMN IF NOT EXISTS date_of_birth DATE;

-- ==========================================
-- APPROVAL AUDIT
-- ==========================================
-- Who admitted this student, and when. Mirrors the graduated_by/graduated_at
-- pair from migration 009 so both ends of the student lifecycle are auditable.
ALTER TABLE students ADD COLUMN IF NOT EXISTS approved_at TIMESTAMPTZ;
ALTER TABLE students ADD COLUMN IF NOT EXISTS approved_by VARCHAR(100);

-- ==========================================
-- ALLOW THE 'pending' STATUS
-- ==========================================
-- Migration 009 declared the status CHECK inline on the column, so Postgres
-- auto-named it students_status_check. That name is what the DROP below
-- targets, but the DROP is NOT allowed to be the only safety net: if the
-- auto-generated name ever differed (an older restore, a manually-created
-- constraint), a hard-coded DROP would silently no-op and the ADD would then
-- create a SECOND constraint -- leaving the old one in force and 'pending'
-- still rejected at runtime. So this block finds every CHECK constraint on
-- students that covers the status column and drops those.
--
-- The match is on conkey (the constraint's actual column list), NOT on the
-- constraint's text: matching text would risk catching an unrelated CHECK
-- that merely mentions the word "status". conkey = exactly the status
-- column's attnum means "this CHECK constrains status and nothing else".
--
-- Doing it this way also keeps the file safely re-runnable: after the first
-- run only the constraint this migration adds exists, and it is dropped and
-- re-added identically.
DO $$
DECLARE
    status_col  SMALLINT;
    con_name    TEXT;
BEGIN
    SELECT attnum INTO status_col
    FROM pg_attribute
    WHERE attrelid = 'students'::regclass
      AND attname = 'status'
      AND NOT attisdropped;

    IF status_col IS NULL THEN
        RAISE EXCEPTION 'students.status column not found -- migrations are out of order';
    END IF;

    FOR con_name IN
        SELECT con.conname
        FROM pg_constraint con
        WHERE con.conrelid = 'students'::regclass
          AND con.contype = 'c'
          AND con.conkey = ARRAY[status_col]
    LOOP
        EXECUTE format('ALTER TABLE students DROP CONSTRAINT %I', con_name);
    END LOOP;
END $$;

-- Re-added WITH AN EXPLICIT NAME so future migrations can target it reliably
-- instead of depending on Postgres's auto-naming.
--
-- Note this WIDENS the allowed set -- every value the previous constraint
-- permitted is still permitted, so no existing row can violate it and the ADD
-- cannot fail against live data.
ALTER TABLE students ADD CONSTRAINT students_status_check
    CHECK (status IN ('active', 'graduated', 'inactive', 'transferred', 'pending'));

-- idx_students_status already exists (migration 009); the approval queue
-- queries by status alone, which that index covers.
