-- Migration 030: self-service password recovery (audit RSA-011).
--
-- Only the SHA-256 of a reset token is stored, so read access to this table does
-- not let anyone use a live token. Rows are kept after use as the audit trail of
-- who asked for a reset, from where, and whether it was used.
CREATE TABLE IF NOT EXISTS password_reset_tokens (
    id             BIGSERIAL    PRIMARY KEY,
    token_hash     VARCHAR(64)  NOT NULL UNIQUE,
    user_id        VARCHAR(128) NOT NULL,
    role           VARCHAR(30)  NOT NULL CHECK (role IN ('student', 'teacher', 'parent')),
    requested_ip   VARCHAR(64)  NOT NULL DEFAULT '',
    expires_at     TIMESTAMPTZ  NOT NULL,
    used_at        TIMESTAMPTZ,
    invalidated_at TIMESTAMPTZ,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_password_reset_tokens_account
    ON password_reset_tokens (role, user_id, created_at DESC);
