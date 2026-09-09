-- Richsteve Academy - Academic Structure Tables (PostgreSQL / Neon)
-- Academic sessions, terms, classes, subjects, and class/subject links.

-- Academic Sessions (e.g., 2026/2027)
CREATE TABLE IF NOT EXISTS academic_sessions (
    id         SERIAL PRIMARY KEY,
    name       VARCHAR(50) NOT NULL UNIQUE,
    status     VARCHAR(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_academic_sessions_status ON academic_sessions (status);

-- School Terms (First Term, Second Term, Third Term)
CREATE TABLE IF NOT EXISTS terms (
    id         SERIAL PRIMARY KEY,
    name       VARCHAR(50) NOT NULL,
    session_id INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE CASCADE,
    status     VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'closed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_term_per_session UNIQUE (name, session_id)
);

CREATE INDEX IF NOT EXISTS idx_terms_status ON terms (status);
CREATE INDEX IF NOT EXISTS idx_terms_session_id ON terms (session_id);

-- Official Classes (Primary 1-6, JSS 1-3, SS 1-3, plus their arms)
CREATE TABLE IF NOT EXISTS classes (
    id         SERIAL PRIMARY KEY,
    name       VARCHAR(50) NOT NULL UNIQUE,
    arm        VARCHAR(10) DEFAULT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_classes_name ON classes (name);

-- School Subjects
CREATE TABLE IF NOT EXISTS subjects (
    id         SERIAL PRIMARY KEY,
    name       VARCHAR(100) NOT NULL UNIQUE,
    code       VARCHAR(20) UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_subjects_name ON subjects (name);

-- Subjects taught in each class
CREATE TABLE IF NOT EXISTS class_subjects (
    id         SERIAL PRIMARY KEY,
    class_id   INTEGER NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    subject_id INTEGER NOT NULL REFERENCES subjects(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_class_subject UNIQUE (class_id, subject_id)
);

CREATE INDEX IF NOT EXISTS idx_class_subjects_class_id ON class_subjects (class_id);
CREATE INDEX IF NOT EXISTS idx_class_subjects_subject_id ON class_subjects (subject_id);
