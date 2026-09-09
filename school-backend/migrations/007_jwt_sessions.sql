-- Richsteve Academy - Widen sessions.token for JWT storage (PostgreSQL / Neon)
--
-- Authentication now issues signed JWTs instead of short random session
-- IDs. JWTs are significantly longer than the original VARCHAR(128) bound,
-- so the token column must be widened to TEXT. This migration is safe to
-- run on databases created before this change; the application also
-- applies this same ALTER defensively on every startup
-- (see helpers.EnsureSessionTable), so running this file manually is
-- optional but recommended for explicitness.

ALTER TABLE sessions ALTER COLUMN token TYPE TEXT;
