-- Richsteve Academy - Parent/Guardian Automation & Family Linking Schema (PostgreSQL / Neon)
--
-- Migration: 025_parent_guardian_automation.sql
-- Part of Phase 23.1, Phase 31.13, and Phase 31.17
--
-- SAFETY & INTEGRITY GUARANTEES:
--   1. Zero destructive DDL: no DROP TABLE, DROP COLUMN, or TRUNCATE.
--   2. All DDL statements are idempotent using IF NOT EXISTS.
--   3. All student and parent records are completely preserved.
--   4. parent_children links default strictly to 'pending_verification'.
--      Zero automatic verification is performed without admin audit evidence.
--   5. parents.status defaults to 'pending_activation'. Historical parents are
--      only marked 'active' if they are already active with a valid password hash.
--   6. Durable parent_email_outbox decouples email notification from transactions.
--   7. Retrying this migration after a failure or re-applying is 100% safe.

-- 1. Guardian fields on students (mandatory for public applicant admission review)
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_name         VARCHAR(150) NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_email        VARCHAR(150) NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_phone        VARCHAR(30)  NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_relationship VARCHAR(50)  NOT NULL DEFAULT 'Parent/Guardian';

-- Case-insensitive lookup index for guardian email queries
CREATE INDEX IF NOT EXISTS idx_students_guardian_email
    ON students (LOWER(guardian_email));

-- 2. Verification workflow columns on parent_children
-- Note: parent_children preserves its existing foreign key constraints:
--   REFERENCES parents(id) ON DELETE CASCADE
--   REFERENCES students(id) ON DELETE CASCADE
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS relationship_type    VARCHAR(50)  NOT NULL DEFAULT 'Parent/Guardian';
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS is_primary           BOOLEAN      NOT NULL DEFAULT TRUE;
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS verification_status  VARCHAR(30)  NOT NULL DEFAULT 'pending_verification'
    CHECK (verification_status IN ('pending_verification', 'verified', 'rejected', 'revoked'));
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS verified_at          TIMESTAMPTZ;
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS verified_by          VARCHAR(100) NOT NULL DEFAULT '';

-- 3. Parent account status (new provisioned parents start pending_activation)
ALTER TABLE parents ADD COLUMN IF NOT EXISTS status       VARCHAR(30) NOT NULL DEFAULT 'pending_activation'
    CHECK (status IN ('active', 'pending_activation', 'inactive'));
ALTER TABLE parents ADD COLUMN IF NOT EXISTS activated_at TIMESTAMPTZ;

-- Backfill existing historical parent accounts:
-- Only mark 'active' if the account was already active and has an established password.
UPDATE parents
SET    status       = 'active',
       activated_at = created_at
WHERE  is_active = TRUE
  AND  password_hashed IS NOT NULL
  AND  TRIM(password_hashed) != '';

-- If a historical parent was explicitly marked is_active = FALSE, set status = 'inactive'
UPDATE parents
SET    status = 'inactive'
WHERE  is_active = FALSE;

-- 4. One-time activation token table (for new parent self-activation flow)
CREATE TABLE IF NOT EXISTS parent_activation_tokens (
    id         SERIAL      PRIMARY KEY,
    parent_id  INTEGER     NOT NULL REFERENCES parents(id) ON DELETE CASCADE,
    token_hash VARCHAR(64) NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_parent_activation_tokens_hash
    ON parent_activation_tokens (token_hash);
CREATE INDEX IF NOT EXISTS idx_parent_activation_tokens_parent
    ON parent_activation_tokens (parent_id) WHERE used_at IS NULL;

-- 5. Durable email outbox for asynchronous guardian notification delivery
CREATE TABLE IF NOT EXISTS parent_email_outbox (
    id              BIGSERIAL   PRIMARY KEY,
    dedupe_key      TEXT        NOT NULL UNIQUE,
    parent_id       INTEGER     REFERENCES parents(id)  ON DELETE SET NULL,
    student_id      INTEGER     REFERENCES students(id) ON DELETE SET NULL,
    event_type      TEXT        NOT NULL,
    recipient_email TEXT        NOT NULL,
    subject         TEXT        NOT NULL,
    body            TEXT        NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'sent', 'failed')),
    attempts        INTEGER     NOT NULL DEFAULT 0,
    last_error      TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at         TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_parent_email_outbox_pending
    ON parent_email_outbox (status, created_at) WHERE status = 'pending';
