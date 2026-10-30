-- =============================================================================
-- MIGRATION 025: PARENT/GUARDIAN ACCOUNT AUTOMATION
-- FAMILY ACCOUNT LINKING + SECURE VERIFICATION WORKFLOW
-- =============================================================================
--
-- STATUS: PREPARED — NOT YET APPLIED
--
-- DO NOT place this file in backend/migrations/ until you have received
-- explicit production-apply approval and confirmed a database backup exists.
-- Placing this file in backend/migrations/ will cause it to auto-apply on the
-- next server startup (AUTO_MIGRATE defaults to true).
--
-- HOW TO APPLY WHEN APPROVED:
--   1. Confirm DATABASE_URL points at the intended target.
--   2. Confirm a recent backup exists.
--   3. Copy this file to backend/migrations/025_parent_guardian_automation.sql
--   4. Restart the server (or run: cd backend && go run . -migrate)
--   5. Verify the schema_migrations table records this file.
--
-- ROLLBACK NOTES:
--   SAFE (no data loss):
--     DROP INDEX IF EXISTS idx_students_guardian_email;
--     ALTER TABLE students DROP COLUMN IF EXISTS guardian_name;
--     ALTER TABLE students DROP COLUMN IF EXISTS guardian_email;
--     ALTER TABLE students DROP COLUMN IF EXISTS guardian_phone;
--     ALTER TABLE students DROP COLUMN IF EXISTS guardian_relationship;
--     DROP TABLE IF EXISTS parent_activation_tokens;
--     DROP TABLE IF EXISTS parent_email_outbox;
--
--   DESTRUCTIVE (data loss — requires explicit approval):
--     ALTER TABLE parent_children DROP COLUMN IF EXISTS relationship_type;
--     ALTER TABLE parent_children DROP COLUMN IF EXISTS is_primary;
--     ALTER TABLE parent_children DROP COLUMN IF EXISTS verification_status;
--     ALTER TABLE parent_children DROP COLUMN IF EXISTS verified_at;
--     ALTER TABLE parent_children DROP COLUMN IF EXISTS verified_by;
--     ALTER TABLE parents DROP COLUMN IF EXISTS status;
--     ALTER TABLE parents DROP COLUMN IF EXISTS activated_at;
--
-- BACKFILL POLICY:
--   Existing parent_children rows are backfilled to verification_status =
--   'verified'. This is safe because all existing rows were created through
--   the admin-only RegisterParent handler (POST /parent/register), which
--   requires an authenticated admin or admin-staff session. No public
--   self-registration path created any of them.
--
-- =============================================================================

-- 1. Guardian fields on students (new pending registrations carry these; 
--    existing active students default to empty strings)
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_name         VARCHAR(150) NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_email        VARCHAR(150) NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_phone        VARCHAR(30)  NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_relationship VARCHAR(50)  NOT NULL DEFAULT 'Parent/Guardian';

-- Case-insensitive lookup: find all children submitted with a given guardian email
CREATE INDEX IF NOT EXISTS idx_students_guardian_email
    ON students (LOWER(guardian_email));

-- 2. Verification workflow columns on parent_children
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS relationship_type    VARCHAR(50)  NOT NULL DEFAULT 'Parent/Guardian';
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS is_primary           BOOLEAN      NOT NULL DEFAULT TRUE;
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS verification_status  VARCHAR(30)  NOT NULL DEFAULT 'pending_verification'
    CHECK (verification_status IN ('pending_verification', 'verified', 'rejected', 'revoked'));
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS verified_at          TIMESTAMPTZ;
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS verified_by          VARCHAR(100) NOT NULL DEFAULT '';

-- Backfill: all existing rows were created via admin-only handler → verified
UPDATE parent_children
SET    verification_status = 'verified',
       verified_at         = created_at,
       verified_by         = 'system_migration_025'
WHERE  verification_status = 'pending_verification';

-- 3. Parent account status (new provisioned parents start pending_activation)
ALTER TABLE parents ADD COLUMN IF NOT EXISTS status       VARCHAR(30) NOT NULL DEFAULT 'active'
    CHECK (status IN ('active', 'pending_activation', 'inactive'));
ALTER TABLE parents ADD COLUMN IF NOT EXISTS activated_at TIMESTAMPTZ;

-- Backfill: all existing parents are already active (they have working passwords)
UPDATE parents
SET    status       = 'active',
       activated_at = created_at
WHERE  status = 'active'
  AND  activated_at IS NULL;

-- 4. One-time activation token table (for new parent accounts)
CREATE TABLE IF NOT EXISTS parent_activation_tokens (
    id         SERIAL      PRIMARY KEY,
    parent_id  INTEGER     NOT NULL REFERENCES parents(id) ON DELETE CASCADE,
    token_hash VARCHAR(64) NOT NULL UNIQUE,   -- SHA-256 hex of the raw token
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_parent_activation_tokens_hash
    ON parent_activation_tokens (token_hash);
CREATE INDEX IF NOT EXISTS idx_parent_activation_tokens_parent
    ON parent_activation_tokens (parent_id) WHERE used_at IS NULL;

-- 5. Durable email outbox (mirrors sms_outbox pattern from migration 023)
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
    ON parent_email_outbox (id) WHERE status = 'pending';

