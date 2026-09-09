-- Richsteve Academy - Seed Data (PostgreSQL / Neon)
-- Official classes, default academic session/terms, subjects, and class-subject links.
-- Safe to re-run: every insert uses ON CONFLICT DO NOTHING.

-- ==========================================
-- SEED OFFICIAL CLASSES
-- ==========================================
INSERT INTO classes (name) VALUES
('Primary 1'), ('Primary 2'), ('Primary 3'), ('Primary 4'), ('Primary 5'), ('Primary 6'),
('JSS 1'), ('JSS 2A'), ('JSS 2B'), ('JSS 3A'), ('JSS 3B'),
('SS 1A'), ('SS 1B'), ('SS 2A'), ('SS 2B'), ('SS 2C')
ON CONFLICT (name) DO NOTHING;

-- ==========================================
-- SEED DEFAULT ACADEMIC SESSION
-- ==========================================
INSERT INTO academic_sessions (name, status) VALUES
('2026/2027', 'active')
ON CONFLICT (name) DO NOTHING;

-- ==========================================
-- SEED DEFAULT TERMS
-- ==========================================
INSERT INTO terms (name, session_id, status)
SELECT 'First Term', id, 'active' FROM academic_sessions WHERE name = '2026/2027'
ON CONFLICT (name, session_id) DO NOTHING;

INSERT INTO terms (name, session_id, status)
SELECT 'Second Term', id, 'draft' FROM academic_sessions WHERE name = '2026/2027'
ON CONFLICT (name, session_id) DO NOTHING;

INSERT INTO terms (name, session_id, status)
SELECT 'Third Term', id, 'draft' FROM academic_sessions WHERE name = '2026/2027'
ON CONFLICT (name, session_id) DO NOTHING;

-- ==========================================
-- SEED SUBJECTS
-- ==========================================
INSERT INTO subjects (name, code) VALUES
('English Language', 'ENG'),
('Mathematics', 'MAT'),
('Science', 'SCI'),
('Social Studies', 'SOC'),
('Civic Education', 'CIV'),
('Physical Education', 'PE'),
('Visual Arts', 'ART'),
('Music', 'MUS'),
('Basic Technology', 'TECH'),
('ICT', 'ICT'),
('Home Economics', 'HOME'),
('Agricultural Science', 'AGR')
ON CONFLICT (name) DO NOTHING;

INSERT INTO subjects (name) VALUES
('P.H.E'), ('Computer Studies'), ('Business Studies'), ('Basic Science'),
('C.C.A'), ('Security Education'), ('C.R.S'),
('History'), ('Marketing'), ('Government'), ('Economics'), ('Geography'),
('Commerce'), ('Chemistry'), ('Biology'), ('Physics'), ('Literature'), ('Computer Science')
ON CONFLICT (name) DO NOTHING;

-- ==========================================
-- LINK SUBJECTS TO CLASSES
-- ==========================================

-- Primary classes get the general subject list.
INSERT INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c
CROSS JOIN subjects s
WHERE c.name IN ('Primary 1', 'Primary 2', 'Primary 3', 'Primary 4', 'Primary 5', 'Primary 6')
ON CONFLICT (class_id, subject_id) DO NOTHING;

-- JSS classes (JSS 1, JSS 2A/B, JSS 3A/B)
INSERT INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c CROSS JOIN subjects s
WHERE c.name IN ('JSS 1', 'JSS 2A', 'JSS 2B', 'JSS 3A', 'JSS 3B')
AND s.name IN ('English Language', 'Mathematics', 'P.H.E', 'Computer Studies', 'Business Studies',
    'Basic Science', 'Agricultural Science', 'C.C.A', 'Social Studies', 'C.R.S', 'Home Economics',
    'Security Education', 'Civic Education', 'Basic Technology', 'History')
ON CONFLICT (class_id, subject_id) DO NOTHING;

-- SS 1A / SS 1B
INSERT INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c CROSS JOIN subjects s
WHERE c.name IN ('SS 1A', 'SS 1B')
AND s.name IN ('English Language', 'Mathematics', 'Civic Education', 'Marketing', 'Government',
    'Economics', 'Geography', 'Commerce', 'Chemistry', 'C.R.S', 'Biology', 'Agricultural Science',
    'Computer Studies', 'Physics', 'Literature')
ON CONFLICT (class_id, subject_id) DO NOTHING;

-- SS 2A / SS 2B / SS 2C (each with its own elective mix)
INSERT INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c CROSS JOIN subjects s
WHERE (c.name = 'SS 2A' AND s.name IN ('English Language', 'Mathematics', 'Chemistry', 'Physics',
        'Civic Education', 'Biology', 'Geography', 'Agricultural Science', 'Computer Studies'))
   OR (c.name = 'SS 2B' AND s.name IN ('English Language', 'Mathematics', 'Civic Education', 'Government',
        'Biology', 'Literature', 'Commerce', 'C.R.S', 'Geography', 'Computer Science'))
   OR (c.name = 'SS 2C' AND s.name IN ('English Language', 'Mathematics', 'Civic Education', 'Biology',
        'Economics', 'Marketing', 'Government', 'Geography', 'Computer Science', 'Commerce'))
ON CONFLICT (class_id, subject_id) DO NOTHING;
