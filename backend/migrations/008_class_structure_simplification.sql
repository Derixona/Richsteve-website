-- Richsteve Academy - Class Structure Simplification (PostgreSQL / Neon)
--
-- The school uses a SIMPLE class structure with no A/B/C arms:
--   Primary 1-6, JSS 1-3, SS 1-3
--
-- Earlier seed data created arm-based classes (JSS 2A/2B, JSS 3A/3B,
-- SS 1A/1B, SS 2A/2B/2C). This migration introduces the plain classes,
-- migrates every existing reference (class_subjects, students.class,
-- results.class, result_publications) from the old arm classes onto the
-- new plain ones, and then removes the now-unused arm classes.
--
-- Safe to re-run: every step uses IF NOT EXISTS / ON CONFLICT / guarded
-- UPDATEs, and no student or result data is deleted -- only the redundant
-- arm-based class rows are removed once nothing references them.

-- ==========================================
-- 1. CREATE THE OFFICIAL PLAIN CLASSES
-- ==========================================
INSERT INTO classes (name) VALUES
    ('JSS 2'), ('JSS 3'), ('SS 1'), ('SS 2'), ('SS 3')
ON CONFLICT (name) DO NOTHING;

-- ==========================================
-- 2. MIGRATE class_subjects FROM ARM CLASSES TO PLAIN CLASSES
-- ==========================================
DO $$
DECLARE
    mapping RECORD;
    old_class_id INTEGER;
    new_class_id INTEGER;
BEGIN
    FOR mapping IN
        SELECT * FROM (VALUES
            ('JSS 2A', 'JSS 2'), ('JSS 2B', 'JSS 2'),
            ('JSS 3A', 'JSS 3'), ('JSS 3B', 'JSS 3'),
            ('SS 1A', 'SS 1'),   ('SS 1B', 'SS 1'),
            ('SS 2A', 'SS 2'),   ('SS 2B', 'SS 2'), ('SS 2C', 'SS 2')
        ) AS t(old_name, new_name)
    LOOP
        SELECT id INTO old_class_id FROM classes WHERE name = mapping.old_name;
        SELECT id INTO new_class_id FROM classes WHERE name = mapping.new_name;

        IF old_class_id IS NOT NULL AND new_class_id IS NOT NULL THEN
            INSERT INTO class_subjects (class_id, subject_id)
            SELECT new_class_id, subject_id FROM class_subjects WHERE class_id = old_class_id
            ON CONFLICT (class_id, subject_id) DO NOTHING;
        END IF;
    END LOOP;
END $$;

-- ==========================================
-- 3. MOVE STUDENTS FROM ARM CLASSES TO PLAIN CLASSES
-- ==========================================
UPDATE students SET class = 'JSS 2' WHERE class IN ('JSS 2A', 'JSS 2B', 'JSS2A', 'JSS2B');
UPDATE students SET class = 'JSS 3' WHERE class IN ('JSS 3A', 'JSS 3B', 'JSS3A', 'JSS3B');
UPDATE students SET class = 'SS 1'  WHERE class IN ('SS 1A', 'SS 1B', 'SS1A', 'SS1B');
UPDATE students SET class = 'SS 2'  WHERE class IN ('SS 2A', 'SS 2B', 'SS 2C', 'SS2A', 'SS2B', 'SS2C');

-- ==========================================
-- 4. MOVE HISTORICAL RESULTS ONTO PLAIN CLASS NAMES
-- ==========================================
UPDATE results SET class = 'JSS 2' WHERE class IN ('JSS 2A', 'JSS 2B', 'JSS2A', 'JSS2B');
UPDATE results SET class = 'JSS 3' WHERE class IN ('JSS 3A', 'JSS 3B', 'JSS3A', 'JSS3B');
UPDATE results SET class = 'SS 1'  WHERE class IN ('SS 1A', 'SS 1B', 'SS1A', 'SS1B');
UPDATE results SET class = 'SS 2'  WHERE class IN ('SS 2A', 'SS 2B', 'SS 2C', 'SS2A', 'SS2B', 'SS2C');

-- ==========================================
-- 5. RE-POINT result_publications FROM ARM CLASS IDS TO PLAIN CLASS IDS
-- ==========================================
DO $$
DECLARE
    mapping RECORD;
    old_class_id INTEGER;
    new_class_id INTEGER;
BEGIN
    FOR mapping IN
        SELECT * FROM (VALUES
            ('JSS 2A', 'JSS 2'), ('JSS 2B', 'JSS 2'),
            ('JSS 3A', 'JSS 3'), ('JSS 3B', 'JSS 3'),
            ('SS 1A', 'SS 1'),   ('SS 1B', 'SS 1'),
            ('SS 2A', 'SS 2'),   ('SS 2B', 'SS 2'), ('SS 2C', 'SS 2')
        ) AS t(old_name, new_name)
    LOOP
        SELECT id INTO old_class_id FROM classes WHERE name = mapping.old_name;
        SELECT id INTO new_class_id FROM classes WHERE name = mapping.new_name;

        IF old_class_id IS NOT NULL AND new_class_id IS NOT NULL THEN
            -- Only re-point publications that don't already have an equivalent
            -- row for the plain class/session/term (the UNIQUE constraint would
            -- otherwise reject the update); any leftover old rows are removed
            -- in step 6 along with the class itself.
            UPDATE result_publications rp
            SET class_id = new_class_id
            WHERE rp.class_id = old_class_id
              AND NOT EXISTS (
                  SELECT 1 FROM result_publications rp2
                  WHERE rp2.class_id = new_class_id
                    AND rp2.session_id = rp.session_id
                    AND rp2.term_id = rp.term_id
              );
            DELETE FROM result_publications WHERE class_id = old_class_id;
        END IF;
    END LOOP;
END $$;

-- ==========================================
-- 6. REMOVE THE NOW-UNUSED ARM-BASED CLASSES
-- ==========================================
-- NOTE: the original seed data encoded the arm directly into the class
-- NAME (e.g. "JSS 2A") rather than using the dedicated `arm` column, so we
-- must match on the known legacy names rather than `arm IS NOT NULL`.
DELETE FROM class_subjects WHERE class_id IN (
    SELECT id FROM classes WHERE name IN (
        'JSS 2A', 'JSS 2B', 'JSS 3A', 'JSS 3B',
        'SS 1A', 'SS 1B', 'SS 2A', 'SS 2B', 'SS 2C'
    )
);
DELETE FROM classes WHERE name IN (
    'JSS 2A', 'JSS 2B', 'JSS 3A', 'JSS 3B',
    'SS 1A', 'SS 1B', 'SS 2A', 'SS 2B', 'SS 2C'
);

-- ==========================================
-- 7. LINK DEFAULT SUBJECTS TO THE NEW PLAIN CLASSES (IF NOT ALREADY LINKED)
-- ==========================================
-- JSS 2 / JSS 3 use the same subject list as JSS 1.
INSERT INTO class_subjects (class_id, subject_id)
SELECT c.id, cs.subject_id
FROM classes c
JOIN classes jss1 ON jss1.name = 'JSS 1'
JOIN class_subjects cs ON cs.class_id = jss1.id
WHERE c.name IN ('JSS 2', 'JSS 3')
ON CONFLICT (class_id, subject_id) DO NOTHING;

-- SS 2 / SS 3 use the same subject list as SS 1 (electives can be refined by the admin later).
INSERT INTO class_subjects (class_id, subject_id)
SELECT c.id, cs.subject_id
FROM classes c
JOIN classes ss1 ON ss1.name = 'SS 1'
JOIN class_subjects cs ON cs.class_id = ss1.id
WHERE c.name IN ('SS 2', 'SS 3')
ON CONFLICT (class_id, subject_id) DO NOTHING;
