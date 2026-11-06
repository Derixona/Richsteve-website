-- Migration 031: admission decisions independent of email delivery (audit RSA-016),
-- and the application fields the form collected but nothing stored (audit RSA-003).
-- Depends on 001 and 026. Additive and idempotent.
ALTER TABLE students ADD COLUMN IF NOT EXISTS admission_type  VARCHAR(30)  NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS previous_school VARCHAR(255) NOT NULL DEFAULT '';

-- One row per admitted applicant: did the login details reach them?
--
-- No password is stored here, in any form. The one-time password is generated at
-- the moment of each delivery attempt, so a retry issues a fresh one and a
-- database reader can never recover a credential from this table.
CREATE TABLE IF NOT EXISTS admission_notifications (
    student_id      INTEGER      PRIMARY KEY REFERENCES students(id) ON DELETE RESTRICT,
    status          VARCHAR(20)  NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'sent', 'failed')),
    attempts        INTEGER      NOT NULL DEFAULT 0,
    last_error      TEXT         NOT NULL DEFAULT '',
    approved_by     VARCHAR(128) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    last_attempt_at TIMESTAMPTZ,
    next_attempt_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    sent_at         TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_admission_notifications_due
    ON admission_notifications (next_attempt_at) WHERE status <> 'sent';
