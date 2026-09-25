-- Richsteve Academy - Admin/Admin-Staff Password Change Support (PostgreSQL / Neon)
--
-- The admin and admin-staff accounts are configured via environment
-- variables (ADMIN_PASSWORD_HASH / ADMIN_STAFF_PASSWORD_HASH) rather than a
-- database table, since there is no `admins` table. That baseline is
-- read-only at runtime, so "Change password" previously had nowhere durable
-- to write a new hash to (it only logged the request and never actually
-- changed anything a subsequent login would honour).
--
-- This table stores an optional override hash per account ID ("admin" /
-- "admin_staff"). When present, it takes precedence over the environment
-- variable at login time and when verifying the "current password" during a
-- change -- letting an admin actually change their password at runtime
-- without editing and redeploying environment configuration.

CREATE TABLE IF NOT EXISTS admin_credentials (
    account_id      VARCHAR(100) PRIMARY KEY,
    password_hashed TEXT NOT NULL,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
