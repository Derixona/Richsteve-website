-- Richsteve Academy - Restore the Official Class List (PostgreSQL / Neon)
--
-- WHY THIS MIGRATION EXISTS, WHEN 017_restore_official_classes.sql ALREADY DOES THIS
--
--   Because 017 has already run, and a migration runs ONCE.
--
--   This was found on the live database, and it is worth stating precisely
--   because the symptom points somewhere else entirely:
--
--     academic_sessions.registration_open = TRUE   (the admin's action saved)
--     helpers.RegistrationWindow -> Open: true     (the gate agrees)
--     SELECT COUNT(*) FROM classes = 0             (nothing to apply for)
--
--   With the window open and the class list empty, the public page has a class
--   picker with no options and cannot offer a form that could be completed, so
--   it withholds it. The admin had opened registration, the database agrees,
--   and the public page still refuses to show the form -- the report that
--   started this.
--
--   The rows did exist: classes_id_seq is at 33, which is exactly the 16 rows
--   migration 006 inserts, plus the 5 that 008 adds, plus the 12 that 017
--   attempts (all of which conflicted with rows already there, so 017 inserted
--   none but still consumed the sequence values -- the arithmetic is a precise
--   signature of the three seed migrations having run). class_subjects_id_seq
--   is at 763 and that table is empty too, which is expected: its class_id is
--   ON DELETE CASCADE, so whichever step emptied `classes` took the subject
--   links with it.
--
--   Nothing in the application removes a class row. There is no delete path in
--   the Go source and no later migration that touches this table, so the rows
--   went out of band -- a manual tidy-up of the database alongside the demo
--   student rows, most likely, which is also empty.
--
--   That would be recoverable if the restore could be re-run. It cannot: 017 is
--   recorded in schema_migrations, so the runner skips it forever, and this
--   project's own rule is that an applied migration is immutable -- the correct
--   response to a spent migration is a NEW one, which is what this file is.
--   Giving the app a runtime way to recreate a class would be a feature, not a
--   bug fix, and is deliberately not attempted here.
--
-- WHAT IT DOES
--   Re-establishes the twelve official classes and their subject links, using
--   exactly the same statements and the same name list as 017 -- that file's
--   content is known good, and the two are kept in step by
--   TestClassListMigrationRestoresExactlyTheOfficialClasses.
--
--   On a healthy database every statement here is a no-op.
--
-- SAFE TO RUN TWICE, AND SAFE TO RUN AT ALL
--   Every statement is INSERT ... ON CONFLICT DO NOTHING, so a re-run cannot
--   duplicate a row, and nothing here removes or rewrites anything. That is not
--   merely tidy: migrations in this project are applied automatically on server
--   start, inside one transaction, against the production database, with no
--   dry-run -- so "never destroy data" and "safe to run twice" are the two
--   properties that have to hold, and they are asserted by a test rather than
--   left to review.
--
--   Deliberately NOT re-added: the arm-based classes (JSS 2A/2B, JSS 3A/3B,
--   SS 1A/1B, SS 2A/2B/2C) that migration 008 retired. Re-adding them would
--   undo that migration and put a class in the picker that the rest of the
--   system no longer expects.

-- ==========================================
-- 1. THE OFFICIAL CLASSES
-- ==========================================
-- The same twelve names as models.OfficialClasses and migration 017. Uppercase
-- and spacing are load-bearing: `students.class` stores this name as free text,
-- and helpers.IsOfficialClass matches on it exactly.
--
-- ON CONFLICT (name) relies on the unique constraint classes_name_key that
-- migration 002 creates -- the same mechanism 006, 008 and 017 already use.
INSERT INTO classes (name) VALUES
    ('Primary 1'), ('Primary 2'), ('Primary 3'),
    ('Primary 4'), ('Primary 5'), ('Primary 6'),
    ('JSS 1'), ('JSS 2'), ('JSS 3'),
    ('SS 1'), ('SS 2'), ('SS 3')
ON CONFLICT (name) DO NOTHING;

-- ==========================================
-- 2. RE-LINK THE SUBJECTS TO THOSE CLASSES
-- ==========================================
-- Restoring the classes without their subject links leaves every class with no
-- subjects, which breaks result entry for that class -- GET
-- /result/subjects-for-class reads class_subjects, not classes. Both tables are
-- empty on the affected database, so both halves are needed.
--
-- The three lists below reproduce what migrations 006 and 008 established:
-- Primary classes take every subject, and the junior and senior classes take
-- their respective lists. The SELECT is empty when `subjects` has no matching
-- rows, so this is harmless on a database where the subject list is also gone.

-- Primary 1-6: every subject on the register.
INSERT INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c
CROSS JOIN subjects s
WHERE c.name IN ('Primary 1', 'Primary 2', 'Primary 3', 'Primary 4', 'Primary 5', 'Primary 6')
ON CONFLICT (class_id, subject_id) DO NOTHING;

-- Junior secondary: JSS 1, JSS 2, JSS 3.
INSERT INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c CROSS JOIN subjects s
WHERE c.name IN ('JSS 1', 'JSS 2', 'JSS 3')
AND s.name IN ('English Language', 'Mathematics', 'P.H.E', 'Computer Studies', 'Business Studies',
    'Basic Science', 'Agricultural Science', 'C.C.A', 'Social Studies', 'C.R.S', 'Home Economics',
    'Security Education', 'Civic Education', 'Basic Technology', 'History')
ON CONFLICT (class_id, subject_id) DO NOTHING;

-- Senior secondary: SS 1, SS 2, SS 3.
INSERT INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c CROSS JOIN subjects s
WHERE c.name IN ('SS 1', 'SS 2', 'SS 3')
AND s.name IN ('English Language', 'Mathematics', 'Civic Education', 'Marketing', 'Government',
    'Economics', 'Geography', 'Commerce', 'Chemistry', 'C.R.S', 'Biology', 'Agricultural Science',
    'Computer Studies', 'Physics', 'Literature')
ON CONFLICT (class_id, subject_id) DO NOTHING;
