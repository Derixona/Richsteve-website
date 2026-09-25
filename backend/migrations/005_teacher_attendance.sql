-- Richsteve Academy - Teacher Attendance (PostgreSQL / Neon)
-- Teacher-facing columns and daily attendance tracking.

ALTER TABLE teachers ADD COLUMN IF NOT EXISTS last_present_at TIMESTAMPTZ;
ALTER TABLE teachers ADD COLUMN IF NOT EXISTS avatar_path VARCHAR(255) NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS teacher_attendance (
    teacher_id      INTEGER NOT NULL REFERENCES teachers(id) ON DELETE CASCADE,
    attendance_date DATE    NOT NULL,
    PRIMARY KEY (teacher_id, attendance_date)
);

CREATE INDEX IF NOT EXISTS idx_teacher_attendance_teacher_id ON teacher_attendance (teacher_id);
