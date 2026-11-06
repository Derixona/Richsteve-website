-- Migration 035: account activation links replace emailed passwords (Phase 31.34, RSA-033).
--
-- A new account is created sealed with a password nobody knows. Its owner receives a
-- single-use link and chooses their own password, so no credential is ever emailed.
-- Only the SHA-256 of a token is stored. Rows are kept as the audit trail.
-- Existing accounts and their passwords are not touched.
CREATE TABLE IF NOT EXISTS account_activation_tokens (
    id             BIGSERIAL    PRIMARY KEY,
    token_hash     VARCHAR(64)  NOT NULL UNIQUE,
    user_id        VARCHAR(128) NOT NULL,
    role           VARCHAR(30)  NOT NULL CHECK (role IN ('student', 'teacher', 'parent')),
    requested_by   VARCHAR(128) NOT NULL DEFAULT '',
    expires_at     TIMESTAMPTZ  NOT NULL,
    used_at        TIMESTAMPTZ,
    invalidated_at TIMESTAMPTZ,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_account_activation_tokens_account
    ON account_activation_tokens (role, user_id, created_at DESC);
