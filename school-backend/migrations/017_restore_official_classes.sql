-- Richsteve Academy - Restore the Official Class List (PostgreSQL / Neon)
--
-- WHY THIS MIGRATION EXISTS
--   The `classes` table was found EMPTY on a live database while the
--   registration window was open. That combination silently disables public
--   student registration:
--
--     handlers/pages.go requires  len(classes) > 0  before it will offer the
--     application form, because the form's class picker is built from this
--     table and a picker with no options cannot be completed. With the table
--     empty the page therefore hides the form -- and, until this change, said
--     "Registration Closed", which is not what had happened at all.
--
--   The class list is seeded by migrations 006 and 008 and is READ-ONLY in the
--   application: handlers/class_management.go exposes only ListClasses and
--   GetClassStudents, and no code path anywhere deletes from this table (the
--   only DELETE is migration 008's removal of the retired arm-based classes).
--   So an empty table is not a state the school can reach or recover from
--   through the UI: nothing can recreate a class, and registration stays dead
--   with the admin unable to see why.
--
--   This migration restores the list the seed migrations intended.
--
-- WHAT IT DOES NOT DO
--   It never deletes and never updates. Every statement is an INSERT ... ON
--   CONFLICT DO NOTHING, so on a database that already has its classes this
--   migration is a no-op, and it can never resurrect a retired arm class or
--   overwrite a row. It also deliberately does NOT re-add the arm-based
--   classes (JSS 2A/B, SS 2C, ...) that migration 008 removed: those are the
--   old structure, and re-adding them would undo that migration.
--
-- Safe to re-run.

-- ==========================================
-- 1. THE OFFICIAL CLASSES
-- ==========================================
-- The same twelve names produced by migrations 006 (Primary 1-6, JSS 1) and
-- 008 (JSS 2, JSS 3, SS 1, SS 2, SS 3) on a healthy database.
--
-- ON CONFLICT (name) requires a unique index on classes.name, which migration
-- 001 creates -- the same mechanism migrations 006 and 008 already rely on.
INSERT INTO classes (name) VALUES
    ('Primary 1'), ('Primary 2'), ('Primary 3'),
    ('Primary 4'), ('Primary 5'), ('Primary 6'),
    ('JSS 1'), ('JSS 2'), ('JSS 3'),
    ('SS 1'), ('SS 2'), ('SS 3')
ON CONFLICT (name) DO NOTHING;

-- ==========================================
-- 2. RE-LINK SUBJECTS TO THOSE CLASSES
-- ==========================================
-- class_subjects cascades on class_id, so when the class rows were lost their
-- subject links went with them. Restoring the classes without restoring the
-- links would leave every class with no subjects, which breaks result entry
-- for that class (GET /result/subjects-for-class reads this table).
--
-- The lists below reproduce what 006 and 008 established: Primary classes take
-- every subject, and the junior/senior classes take their respective lists.
-- 008's rule that "SS 2 / SS 3 use the same subject list as SS 1" is applied
-- by giving all three the senior list.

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
