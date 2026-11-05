-- Migration 037: who confirmed consent before a photograph went public (Phase 31.34, RSA-014).
-- This records an administrator's confirmation. It is not itself a consent form.
ALTER TABLE school_royalty ADD COLUMN IF NOT EXISTS consent_confirmed_by VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE school_royalty ADD COLUMN IF NOT EXISTS consent_confirmed_at TIMESTAMPTZ;
ALTER TABLE gallery_items  ADD COLUMN IF NOT EXISTS consent_confirmed_by VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE gallery_items  ADD COLUMN IF NOT EXISTS consent_confirmed_at TIMESTAMPTZ;
