-- Richsteve Academy - Database Migrations
-- This file contains all schema changes required for the system

-- ==========================================
-- ACADEMIC STRUCTURE TABLES
-- ==========================================

-- Academic Sessions (e.g., 2026/2027)
CREATE TABLE IF NOT EXISTS academic_sessions (
    id INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(50) NOT NULL UNIQUE,
    status ENUM('active', 'inactive') DEFAULT 'active',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- School Terms (First Term, Second Term, Third Term)
CREATE TABLE IF NOT EXISTS terms (
    id INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(50) NOT NULL,
    session_id INT NOT NULL,
    status ENUM('draft', 'active', 'closed') DEFAULT 'draft',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (session_id) REFERENCES academic_sessions(id) ON DELETE CASCADE,
    UNIQUE KEY unique_term_per_session (name, session_id),
    INDEX idx_status (status),
    INDEX idx_session_id (session_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Official Classes (12 classes only: Primary 1-6, JSS 1-3, SS 1-3)
CREATE TABLE IF NOT EXISTS classes (
    id INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(50) NOT NULL UNIQUE,
    arm VARCHAR(10) DEFAULT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- School Subjects
CREATE TABLE IF NOT EXISTS subjects (
    id INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL UNIQUE,
    code VARCHAR(20) UNIQUE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Subjects taught in each class
CREATE TABLE IF NOT EXISTS class_subjects (
    id INT AUTO_INCREMENT PRIMARY KEY,
    class_id INT NOT NULL,
    subject_id INT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY unique_class_subject (class_id, subject_id),
    FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE CASCADE,
    FOREIGN KEY (subject_id) REFERENCES subjects(id) ON DELETE CASCADE,
    INDEX idx_class_id (class_id),
    INDEX idx_subject_id (subject_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ==========================================
-- PARENT-CHILD RELATIONSHIP
-- ==========================================

-- Parent-Child Linkage (one parent can have multiple children)
CREATE TABLE IF NOT EXISTS parent_children (
    id INT AUTO_INCREMENT PRIMARY KEY,
    parent_id INT NOT NULL,
    student_id INT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY unique_parent_child (parent_id, student_id),
    FOREIGN KEY (parent_id) REFERENCES parents(id) ON DELETE CASCADE,
    FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE,
    INDEX idx_parent_id (parent_id),
    INDEX idx_student_id (student_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ==========================================
-- RESULT MANAGEMENT TABLES
-- ==========================================

-- Result Publication Tracking (draft -> compiled -> published)
CREATE TABLE IF NOT EXISTS result_publications (
    id INT AUTO_INCREMENT PRIMARY KEY,
    class_id INT NOT NULL,
    session_id INT NOT NULL,
    term_id INT NOT NULL,
    status ENUM('draft', 'compiled', 'published') DEFAULT 'draft',
    published_at DATETIME,
    published_by VARCHAR(100),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY unique_result_publication (class_id, session_id, term_id),
    FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE CASCADE,
    FOREIGN KEY (session_id) REFERENCES academic_sessions(id) ON DELETE CASCADE,
    FOREIGN KEY (term_id) REFERENCES terms(id) ON DELETE CASCADE,
    INDEX idx_status (status),
    INDEX idx_class_session_term (class_id, session_id, term_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Result Audit Log (tracks all changes to results)
CREATE TABLE IF NOT EXISTS result_audit_logs (
    id INT AUTO_INCREMENT PRIMARY KEY,
    result_id INT NOT NULL,
    action ENUM('created', 'updated', 'published') NOT NULL,
    changed_by VARCHAR(100),
    old_values JSON,
    new_values JSON,
    changed_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (result_id) REFERENCES results(id) ON DELETE CASCADE,
    INDEX idx_result_id (result_id),
    INDEX idx_changed_at (changed_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ==========================================
-- STUDENT ENHANCEMENTS
-- ==========================================

-- Add missing columns to students table
ALTER TABLE students
ADD COLUMN avatar_path VARCHAR(255) DEFAULT NULL,
ADD COLUMN is_active BOOLEAN DEFAULT 1;

-- ==========================================
-- RESULT TABLE ENHANCEMENTS
-- ==========================================

-- Enhance results table with publication tracking
ALTER TABLE results
ADD COLUMN is_published BOOLEAN DEFAULT 0,
ADD COLUMN publication_id INT DEFAULT NULL,
ADD COLUMN updated_by VARCHAR(100),
ADD COLUMN updated_at DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
ADD COLUMN published_by VARCHAR(100),
ADD COLUMN published_at DATETIME,
ADD FOREIGN KEY (publication_id) REFERENCES result_publications(id) ON DELETE SET NULL,
ADD INDEX idx_is_published (is_published),
ADD INDEX idx_publication_id (publication_id);

-- ==========================================
-- PARENT TABLE ENHANCEMENTS
-- ==========================================

-- Add is_active to parents table
ALTER TABLE parents
ADD COLUMN is_active BOOLEAN DEFAULT 1;

-- ==========================================
-- SEED OFFICIAL CLASSES
-- ==========================================

-- Insert the 12 official classes
INSERT IGNORE INTO classes (name) VALUES
('Primary 1'),
('Primary 2'),
('Primary 3'),
('Primary 4'),
('Primary 5'),
('Primary 6'),
('JSS 1'),
('JSS 2'),
('JSS 3'),
('SS 1'),
('SS 2'),
('SS 3');

-- ==========================================
-- SEED DEFAULT ACADEMIC SESSION
-- ==========================================

-- Insert default academic session if none exists
INSERT IGNORE INTO academic_sessions (name, status) VALUES
('2026/2027', 'active');

-- ==========================================
-- SEED DEFAULT TERMS
-- ==========================================

-- Get the first academic session ID for seeding (or use 1 if it doesn't exist)
-- Insert default terms for the first session
INSERT IGNORE INTO terms (name, session_id, status)
SELECT 'First Term', id, 'active' FROM academic_sessions WHERE name = '2026/2027'
UNION ALL
SELECT 'Second Term', id, 'draft' FROM academic_sessions WHERE name = '2026/2027'
UNION ALL
SELECT 'Third Term', id, 'draft' FROM academic_sessions WHERE name = '2026/2027';

-- ==========================================
-- SEED DEFAULT SUBJECTS
-- ==========================================

-- Insert common subjects
INSERT IGNORE INTO subjects (name, code) VALUES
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
('Agricultural Science', 'AGR');

-- ==========================================
-- LINK SUBJECTS TO CLASSES
-- ==========================================

-- Link subjects to Primary classes (Primary 1-6)
INSERT IGNORE INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c
CROSS JOIN subjects s
WHERE c.name IN ('Primary 1', 'Primary 2', 'Primary 3', 'Primary 4', 'Primary 5', 'Primary 6');

-- Richsteve Academy secondary classes and their fixed subject lists.
INSERT IGNORE INTO classes (name) VALUES
('JSS 1'), ('JSS 2A'), ('JSS 2B'), ('JSS 3A'), ('JSS 3B'),
('SS 1A'), ('SS 1B'), ('SS 2A'), ('SS 2B'), ('SS 2C');

INSERT IGNORE INTO subjects (name) VALUES
('P.H.E'), ('Computer Studies'), ('Business Studies'), ('Basic Science'),
('Agricultural Science'), ('C.C.A'), ('Security Education'), ('C.R.S'),
('Social Studies'), ('Home Economics'), ('Civic Education'), ('Basic Technology'),
('History'), ('Marketing'), ('Government'), ('Economics'), ('Geography'),
('Commerce'), ('Chemistry'), ('Biology'), ('Physics'), ('Literature'), ('Computer Science');

INSERT IGNORE INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c CROSS JOIN subjects s
WHERE c.name IN ('JSS 1', 'JSS 2A', 'JSS 2B', 'JSS 3A', 'JSS 3B')
AND s.name IN ('English Language', 'Mathematics', 'P.H.E', 'Computer Studies', 'Business Studies', 'Basic Science', 'Agricultural Science', 'C.C.A', 'Social Studies', 'C.R.S', 'Home Economics', 'Security Education', 'Civic Education', 'Basic Technology', 'History');

INSERT IGNORE INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c CROSS JOIN subjects s
WHERE c.name IN ('SS 1A', 'SS 1B')
AND s.name IN ('English Language', 'Mathematics', 'Civic Education', 'Marketing', 'Government', 'Economics', 'Geography', 'Commerce', 'Chemistry', 'C.R.S', 'Biology', 'Agricultural Science', 'Computer Studies', 'Physics', 'Literature');

INSERT IGNORE INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c CROSS JOIN subjects s
WHERE (c.name = 'SS 2A' AND s.name IN ('English Language', 'Mathematics', 'Chemistry', 'Physics', 'Civic Education', 'Biology', 'Geography', 'Agricultural Science', 'Computer Studies'))
OR (c.name = 'SS 2B' AND s.name IN ('English Language', 'Mathematics', 'Civic Education', 'Government', 'Biology', 'Literature', 'Commerce', 'C.R.S', 'Geography', 'Computer Science'))
OR (c.name = 'SS 2C' AND s.name IN ('English Language', 'Mathematics', 'Civic Education', 'Biology', 'Economics', 'Marketing', 'Government', 'Geography', 'Computer Science', 'Commerce'));

-- Link subjects to JSS classes (JSS 1-3)
INSERT IGNORE INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c
CROSS JOIN subjects s
WHERE c.name IN ('JSS 1', 'JSS 2', 'JSS 3');

-- Link subjects to SS classes (SS 1-3)
INSERT IGNORE INTO class_subjects (class_id, subject_id)
SELECT c.id, s.id FROM classes c
CROSS JOIN subjects s
WHERE c.name IN ('SS 1', 'SS 2', 'SS 3');
