-- Richsteve Academy - Student Lifecycle, Promotion & Graduation (PostgreSQL / Neon)
--
-- Introduces a clear student status model (active / graduated / inactive /
-- transferred), a promotion_history table that preserves every class
-- change instead of overwriting it, and durable Postgres sequences for
-- registration numbers and employee numbers (replacing the old in-memory
-- counters that reset -- and could collide -- on every server restart).

-- ==========================================
-- STUDENT STATUS
-- ==========================================
ALTER TABLE students ADD COLUMN IF NOT EXISTS status VARCHAR(20) NOT NULL DEFAULT 'active'
    CHECK (status IN ('active', 'graduated', 'inactive', 'transferred'));

-- Backfill: anything already marked inactive keeps that meaning under the new model.
UPDATE students SET status = 'inactive' WHERE is_active = FALSE AND status = 'active';

ALTER TABLE students ADD COLUMN IF NOT EXISTS gender VARCHAR(10) CHECK (gender IN ('male', 'female') OR gender IS NULL);

-- Graduation tracking (preserved permanently -- graduated students are never deleted).
ALTER TABLE students ADD COLUMN IF NOT EXISTS graduation_session_id INTEGER REFERENCES academic_sessions(id) ON DELETE SET NULL;
ALTER TABLE students ADD COLUMN IF NOT EXISTS graduated_at TIMESTAMPTZ;
ALTER TABLE students ADD COLUMN IF NOT EXISTS graduated_by VARCHAR(100);

CREATE INDEX IF NOT EXISTS idx_students_status ON students (status);

-- ==========================================
-- PROMOTION HISTORY
-- ==========================================
-- Every promotion (and graduation) is recorded here rather than simply
-- overwriting students.class, so the school retains full academic history.
CREATE TABLE IF NOT EXISTS promotion_history (
    id                  SERIAL PRIMARY KEY,
    student_id          INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    previous_class      VARCHAR(50) NOT NULL,
    new_class           VARCHAR(50),              -- NULL when status = 'graduated'
    academic_session_id INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE RESTRICT,
    promoted_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    promoted_by         VARCHAR(100),
    status              VARCHAR(20) NOT NULL DEFAULT 'promoted' CHECK (status IN ('promoted', 'graduated'))
);

CREATE INDEX IF NOT EXISTS idx_promotion_history_student_id ON promotion_history (student_id);
CREATE INDEX IF NOT EXISTS idx_promotion_history_session_id ON promotion_history (academic_session_id);

-- ==========================================
-- DURABLE ID SEQUENCES (replace in-memory counters)
-- ==========================================
-- Registration numbers and employee numbers must never repeat, even across
-- server restarts or multiple server instances. Postgres sequences give us
-- atomic, gap-tolerant, crash-safe counters for free.
-- NOTE: we deliberately do NOT try to "fast-forward" these sequences by
-- parsing digits out of old, inconsistently-formatted registration/employee
-- numbers (formats have varied over time, e.g. "RCCU/2026/00001" vs
-- "RC-0001", and naively stripping non-digits mixes the embedded year into
-- the counter). Instead, the sequences start at 1 and the application
-- generates the full reg/employee number, then retries with the next
-- sequence value if it ever collides with a pre-existing row (the students
-- and teachers tables already enforce UNIQUE reg_number/employee_number).
CREATE SEQUENCE IF NOT EXISTS student_reg_number_seq;
CREATE SEQUENCE IF NOT EXISTS teacher_employee_number_seq;
