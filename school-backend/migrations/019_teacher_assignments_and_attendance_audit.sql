-- Richsteve Academy - Teacher Subject Assignments & Attendance Audit (PostgreSQL / Neon)
--
-- WHY THIS MIGRATION EXISTS.
--
-- Until now the school had no record of WHICH teacher teaches WHICH subject to
-- WHICH class. `teachers.subject` is a single free-text column, so the schema
-- could only ever express "this teacher's subject is Mathematics" -- it could
-- not say that the same teacher also takes Physics for JSS 2B, and it could not
-- say which classes they teach at all.
--
-- That absence is the reason score entry has always been an admin/admin-staff
-- job: with no ownership record there was nothing a teacher's write could be
-- checked against, so opening `/result/save` to teachers would have let any
-- teacher write any class's marks. handlers/route_guards_test.go says so
-- explicitly, and it was right.
--
-- `teacher_assignments` supplies the missing record. It is deliberately the
-- SMALLEST structure that answers the question the authorization check actually
-- asks: "may this teacher enter marks for (class, subject)?" That is a property
-- of the STAFFING STRUCTURE, not of a term -- so the table has no session_id or
-- term_id. Keying assignments per session would mean every teacher silently
-- loses access to their own classes each September until an admin re-created
-- every row, and the failure would look like a broken results page rather than a
-- missing assignment. Session and term are already part of the result key
-- (results.student_id, subject, session, term), so the term dimension is
-- enforced where it belongs, on the result itself.
--
-- A teacher may hold MANY rows here -- one per (class, subject) pair -- which is
-- the whole point: Teacher A can take Mathematics, Physics and Computer Studies
-- across several classes. Nothing in this schema limits a teacher to one
-- subject.
--
-- NO BACKFILL IS PERFORMED, DELIBERATELY. The only existing signal is
-- teachers.subject, a bare subject name with no class scope. Turning that into
-- assignments would mean granting every such teacher access to every class in
-- the school that offers that subject -- inventing authority the school never
-- granted, on the strength of a free-text field. An admin assigns teachers
-- explicitly instead (POST /teacher/{id}/assignments). The consequence is
-- intentional and must be understood before deploying: until an assignment is
-- made, that teacher has NO score-entry access. Nothing regresses, because
-- teachers had no score-entry access before this either.
--
-- Safe for existing data: this only creates a table and adds nullable columns.
-- No existing row is read, rewritten or removed.

-- ==========================================
-- TEACHER SUBJECT ASSIGNMENTS
-- ==========================================
CREATE TABLE IF NOT EXISTS teacher_assignments (
    id         SERIAL PRIMARY KEY,
    teacher_id INTEGER NOT NULL REFERENCES teachers(id)  ON DELETE CASCADE,
    class_id   INTEGER NOT NULL REFERENCES classes(id)   ON DELETE CASCADE,
    subject_id INTEGER NOT NULL REFERENCES subjects(id)  ON DELETE CASCADE,
    -- Audit: who granted this assignment. Nullable because rows created before
    -- this column existed (there are none today) would have no author, and
    -- because a row seeded by a future script may legitimately have none.
    created_by VARCHAR(100),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- The uniqueness IS the authorization guarantee. Without it the same
    -- (teacher, class, subject) could be granted twice, and revoking it would
    -- delete one row while the other kept the access alive -- a revocation that
    -- silently does not revoke.
    CONSTRAINT unique_teacher_assignment UNIQUE (teacher_id, class_id, subject_id)
);

CREATE INDEX IF NOT EXISTS idx_teacher_assignments_teacher ON teacher_assignments (teacher_id);
CREATE INDEX IF NOT EXISTS idx_teacher_assignments_class_subject ON teacher_assignments (class_id, subject_id);

-- ==========================================
-- TEACHER ATTENDANCE: WHO MARKED IT, AND WHEN
-- ==========================================
--
-- teacher_attendance (migration 005) recorded only (teacher_id, attendance_date).
-- A row MEANS present -- absence is the absence of a row -- and that model is
-- kept, because changing it would reinterpret every historical row.
--
-- What the table could not answer is the question an attendance-history screen
-- is asked first: who recorded this, and at what time? Both columns are
-- nullable on purpose. Every row written before this migration genuinely has no
-- recorded author, and writing a placeholder -- 'admin', or NOW() -- would
-- fabricate an attribution the school never made. The history endpoint renders
-- NULL as an em dash rather than a guess.
ALTER TABLE teacher_attendance ADD COLUMN IF NOT EXISTS marked_by VARCHAR(100);
ALTER TABLE teacher_attendance ADD COLUMN IF NOT EXISTS marked_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_teacher_attendance_date ON teacher_attendance (attendance_date);

-- ==========================================
-- RESULTS: WHO ENTERED THE SCORE
-- ==========================================
--
-- `results.updated_by` (migration 004) already answers "who last wrote this",
-- but it cannot answer "who entered it originally": every edit overwrites it.
-- Now that teachers own score entry, that distinction is the audit question
-- actually asked of a disputed mark -- a teacher who re-saves a sheet is not
-- the same event as an office account having created the row.
--
-- entered_by is written once, on INSERT, and never moved by the upsert's
-- DO UPDATE. Nullable because every result entered before this migration has no
-- recorded author, and backfilling it with a guess would put a false name
-- against a real mark.
ALTER TABLE results ADD COLUMN IF NOT EXISTS entered_by VARCHAR(100);

CREATE INDEX IF NOT EXISTS idx_results_entered_by ON results (entered_by);
