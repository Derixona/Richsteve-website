-- Richsteve Academy - Restore the Official Class List (PostgreSQL / Neon)
--
-- WHY THIS FILE IS NUMBERED 024, AND WHY 021 DID NOT PREVENT IT
--
--   021_restore_official_class_list.sql carries exactly the same repair, and it
--   ran: it is recorded in schema_migrations (applied 2026-09-26 02:43), and the
--   sequence values it consumed are still there -- classes_id_seq reached 45
--   (the 33 that had already been spent, plus the 12 insert attempts that file
--   makes) and class_subjects_id_seq reached 1033 (the 763 seen then, plus the
--   270 attempts its three subject-linking inserts make).
--
--   A migration runs ONCE. The class rows 021 inserted have since been removed
--   from the database, and because 021 is recorded as applied the runner will
--   never execute it again -- so on this database nothing in the migrations
--   directory restores the class list any more. That is why the repair has to be
--   carried by a version the runner has not seen: 024, this file.
--
-- WHAT WAS OBSERVED ON THE LIVE DATABASE (2026-10-16)
--
--   academic_sessions: one row, id=2 "2026/2027", status='active',
--                      registration_open = TRUE
--   helpers.RegistrationWindow -> Open: true, HasActiveSession: true
--   SELECT COUNT(*) FROM classes        = 0
--   SELECT COUNT(*) FROM class_subjects = 0
--   SELECT COUNT(*) FROM subjects       = 30  (the subject register is intact)
--
--   So the administrator's action SAVED and the registration gate AGREES the
--   window is open, while there is not one class for an applicant to apply for.
--   The public page has a class picker with no options, cannot offer a form that
--   could be completed, and withholds it -- which is what the office reported:
--   "the admin open the admission window but the registration page says
--   registration is closed". The page's own message for this state is
--   "Registration Unavailable" (pages.go, registrationPanelData), and the reason
--   is logged there on every render.
--
--   Why the rows went: nothing in the application removes a class row. The Go
--   source has no delete path for `classes` (handlers/class_management.go only
--   reads it), and no migration after 008 touches the table destructively -- 008
--   removes the retired arm classes only, by name, and has been applied since
--   2026-09-26. The rows were therefore removed out of band, by hand, in the same
--   tidy-up that emptied the demo student rows (students, results, payments and
--   parents are all empty too). 021's header documents the first occurrence of
--   exactly this; this is the second.
--
-- WHAT IT DOES
--   Re-establishes the twelve official classes and their subject links, using
--   exactly the same statements and the same name list as 021 -- and, through it,
--   017. That content is known good, and the three files are kept in step by
--   TestClassListRepairMigrationRepeatsTheAppliedOne, which compares this file's
--   statements with 021's.
--
--   On a healthy database every statement here is a no-op.
--
-- SAFE TO RUN TWICE, AND SAFE TO RUN AT ALL
--   Every statement is INSERT ... ON CONFLICT DO NOTHING, so a re-run cannot
--   duplicate a row, and nothing here removes or rewrites anything. That is not
--   merely tidy: migrations in this project are applied automatically on server
--   start, inside one transaction, against the production database, with no
--   dry-run -- so "never destroy data" and "safe to run twice" are the two
--   properties that have to hold, and they are asserted by tests rather than left
--   to review.
--
--   Deliberately NOT re-added: the arm-based classes (JSS 2A/2B, JSS 3A/3B,
--   SS 1A/1B, SS 2A/2B/2C) that migration 008 retired. Re-adding them would undo
--   that migration and put a class in the picker that the rest of the system no
--   longer expects.

-- ==========================================
-- 1. THE OFFICIAL CLASSES
-- ==========================================
-- The same twelve names as models.OfficialClasses, migrations 017 and 021.
-- Uppercase and spacing are load-bearing: `students.class` stores this name as
-- free text, and helpers.IsOfficialClass matches on it exactly.
--
-- ON CONFLICT (name) relies on the unique constraint classes_name_key that
-- migration 002 creates -- the same mechanism 006, 008, 017 and 021 already use.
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
