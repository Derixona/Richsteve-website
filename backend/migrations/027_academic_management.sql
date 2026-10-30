-- Richsteve Academy - Academic Management, Twice-Daily Attendance, & Digital Noticeboard (PostgreSQL / Neon)
--
-- Migration: 027_academic_management.sql
-- Part of Phase 29, Phase 29.1, and Phase 31.16
--
-- SAFETY & INTEGRITY GUARANTEES:
--   1. Zero destructive DDL: no DROP TABLE, DROP COLUMN, or TRUNCATE.
--   2. All DDL statements are idempotent using IF NOT EXISTS.
--   3. Replaces runtime schema fallback DDL with controlled versioned migration.
--   4. Fully supports:
--      - Single Class Teacher assignments per class.
--      - Twice-daily student attendance (morning & closing periods).
--      - 7-day auto-expiring digital notices across portal audiences.

-- 1. Class Teacher Assignments
-- Each class has one assigned Class Teacher at a time.
CREATE TABLE IF NOT EXISTS class_teacher_assignments (
    id         SERIAL PRIMARY KEY,
    teacher_id INTEGER NOT NULL REFERENCES teachers(id) ON DELETE CASCADE,
    class_id   INTEGER NOT NULL REFERENCES classes(id)  ON DELETE CASCADE,
    created_by VARCHAR(100),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_class_teacher UNIQUE (class_id)
);

CREATE INDEX IF NOT EXISTS idx_class_teacher_assignments_teacher
    ON class_teacher_assignments (teacher_id);

CREATE INDEX IF NOT EXISTS idx_class_teacher_assignments_class
    ON class_teacher_assignments (class_id);

-- 2. Student Daily Attendance (Morning and Closing)
-- Recorded twice daily: morning and closing periods.
CREATE TABLE IF NOT EXISTS student_attendance (
    id              SERIAL PRIMARY KEY,
    student_id      INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    class_id        INTEGER NOT NULL REFERENCES classes(id)  ON DELETE CASCADE,
    attendance_date DATE NOT NULL,
    period          VARCHAR(10) NOT NULL CHECK (period IN ('morning', 'closing')),
    status          VARCHAR(10) NOT NULL CHECK (status IN ('present', 'absent')),
    session_id      INTEGER REFERENCES academic_sessions(id) ON DELETE SET NULL,
    term_id         INTEGER REFERENCES terms(id) ON DELETE SET NULL,
    marked_by       VARCHAR(100),
    marked_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_student_attendance_entry UNIQUE (student_id, attendance_date, period)
);

CREATE INDEX IF NOT EXISTS idx_student_attendance_student_date
    ON student_attendance (student_id, attendance_date);

CREATE INDEX IF NOT EXISTS idx_student_attendance_class_date
    ON student_attendance (class_id, attendance_date);

-- 3. Digital Noticeboard with 7-Day Automatic Expiration
CREATE TABLE IF NOT EXISTS notices (
    id          SERIAL PRIMARY KEY,
    subject     VARCHAR(200) NOT NULL,
    content     TEXT NOT NULL,
    category    VARCHAR(50) NOT NULL DEFAULT 'General',
    audience    VARCHAR(20) NOT NULL DEFAULT 'all' CHECK (audience IN ('all', 'students', 'parents', 'teachers', 'staff')),
    status      VARCHAR(20) NOT NULL DEFAULT 'published' CHECK (status IN ('published', 'draft', 'archived')),
    author_id   INTEGER,
    author_name VARCHAR(150) NOT NULL DEFAULT '',
    author_role VARCHAR(50)  NOT NULL DEFAULT '',
    pinned      BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at  TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_notices_active_expires
    ON notices (status, expires_at) WHERE status = 'published';
