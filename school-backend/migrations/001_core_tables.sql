-- Richsteve Academy - Core Tables (PostgreSQL / Neon)
-- Students, teachers, parents, payments, results, and the session/token store.

-- ==========================================
-- STUDENTS
-- ==========================================
CREATE TABLE IF NOT EXISTS students (
    id              SERIAL PRIMARY KEY,
    full_name       VARCHAR(150) NOT NULL,
    phone_number    VARCHAR(30)  DEFAULT '',
    email           VARCHAR(150) NOT NULL UNIQUE,
    class           VARCHAR(50)  DEFAULT '',
    session         VARCHAR(50)  DEFAULT '',
    payment         INTEGER      NOT NULL DEFAULT 0,
    reg_number      VARCHAR(50)  NOT NULL UNIQUE,
    user_name       VARCHAR(150) NOT NULL,
    password_hashed VARCHAR(255) NOT NULL,
    is_first_login  BOOLEAN      NOT NULL DEFAULT TRUE,
    role            VARCHAR(30)  NOT NULL DEFAULT 'student',
    avatar_path     VARCHAR(255) DEFAULT NULL,
    is_active       BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_students_class ON students (class);
CREATE INDEX IF NOT EXISTS idx_students_role ON students (role);
CREATE INDEX IF NOT EXISTS idx_students_reg_number ON students (reg_number);
CREATE INDEX IF NOT EXISTS idx_students_is_active ON students (is_active);

-- ==========================================
-- TEACHERS
-- ==========================================
CREATE TABLE IF NOT EXISTS teachers (
    id              SERIAL PRIMARY KEY,
    full_name       VARCHAR(150) NOT NULL,
    phone_number    VARCHAR(30)  DEFAULT '',
    email           VARCHAR(150) NOT NULL UNIQUE,
    employee_number VARCHAR(50)  NOT NULL UNIQUE,
    subject         VARCHAR(100) DEFAULT '',
    employee_role   VARCHAR(100) NOT NULL DEFAULT 'Subject Teacher',
    user_name       VARCHAR(150) NOT NULL,
    password_hashed VARCHAR(255) NOT NULL,
    is_first_login  BOOLEAN      NOT NULL DEFAULT TRUE,
    is_present      BOOLEAN      NOT NULL DEFAULT FALSE,
    last_present_at TIMESTAMPTZ,
    avatar_path     VARCHAR(255) NOT NULL DEFAULT '',
    role            VARCHAR(30)  NOT NULL DEFAULT 'teacher',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_teachers_role ON teachers (role);
CREATE INDEX IF NOT EXISTS idx_teachers_employee_number ON teachers (employee_number);

-- ==========================================
-- PARENTS
-- ==========================================
CREATE TABLE IF NOT EXISTS parents (
    id               SERIAL PRIMARY KEY,
    full_name        VARCHAR(150) NOT NULL,
    phone_number     VARCHAR(30)  DEFAULT '',
    email            VARCHAR(150) NOT NULL UNIQUE,
    user_name        VARCHAR(150) NOT NULL UNIQUE,
    password_hashed  VARCHAR(255) NOT NULL,
    is_first_login   BOOLEAN      NOT NULL DEFAULT TRUE,
    role             VARCHAR(30)  NOT NULL DEFAULT 'parent',
    child_reg_number VARCHAR(50)  DEFAULT '',
    is_active        BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_parents_role ON parents (role);
CREATE INDEX IF NOT EXISTS idx_parents_child_reg_number ON parents (child_reg_number);

-- ==========================================
-- PAYMENTS
-- ==========================================
CREATE TABLE IF NOT EXISTS payments (
    id                 SERIAL PRIMARY KEY,
    student_id         INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    student_reg_number VARCHAR(50)  NOT NULL DEFAULT '',
    student_class      VARCHAR(50)  NOT NULL DEFAULT '',
    student_name       VARCHAR(150) NOT NULL DEFAULT '',
    paid_by            VARCHAR(150) NOT NULL DEFAULT '',
    amount_paid        NUMERIC(12, 2) NOT NULL CHECK (amount_paid > 0),
    date_paid          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    payment_succeed    BOOLEAN      NOT NULL DEFAULT FALSE,
    payment_method     VARCHAR(50)  NOT NULL DEFAULT '',
    approved_by        VARCHAR(150) DEFAULT '',
    approved_at        TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_payments_student_id ON payments (student_id);
CREATE INDEX IF NOT EXISTS idx_payments_payment_succeed ON payments (payment_succeed);
CREATE INDEX IF NOT EXISTS idx_payments_date_paid ON payments (date_paid);

-- ==========================================
-- RESULTS
-- ==========================================
CREATE TABLE IF NOT EXISTS results (
    id                 SERIAL PRIMARY KEY,
    student_id         INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    student_reg_number VARCHAR(50)  NOT NULL DEFAULT '',
    subject            VARCHAR(100) NOT NULL,
    ca_score           NUMERIC(5, 2) NOT NULL DEFAULT 0 CHECK (ca_score >= 0 AND ca_score <= 30),
    exam_score         NUMERIC(5, 2) NOT NULL DEFAULT 0 CHECK (exam_score >= 0 AND exam_score <= 70),
    total_score        NUMERIC(5, 2) NOT NULL DEFAULT 0,
    grade              VARCHAR(5)   DEFAULT '',
    remark             VARCHAR(50)  DEFAULT '',
    term               VARCHAR(50)  NOT NULL,
    session            VARCHAR(50)  NOT NULL,
    class              VARCHAR(50)  NOT NULL,
    position            INTEGER,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_student_subject_term_session UNIQUE (student_id, subject, session, term)
);

CREATE INDEX IF NOT EXISTS idx_results_student_id ON results (student_id);
CREATE INDEX IF NOT EXISTS idx_results_class_session_term ON results (class, session, term);

-- ==========================================
-- AUTH SESSION / TOKEN STORE
-- ==========================================
-- "token" is TEXT (not VARCHAR) because it stores a signed JWT, which is
-- much longer than a short random session ID.
CREATE TABLE IF NOT EXISTS sessions (
    token      TEXT         PRIMARY KEY,
    user_id    VARCHAR(128) NOT NULL,
    role       VARCHAR(30)  NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ  NOT NULL,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions (user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions (expires_at);
