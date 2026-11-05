-- Migration 029: who published a royalty record (audit RSA-002).
-- Depends on 028. Additive and idempotent; no existing row is changed.
ALTER TABLE school_royalty ADD COLUMN IF NOT EXISTS updated_by VARCHAR(128) NOT NULL DEFAULT '';

-- The public read is "the newest published row".
CREATE INDEX IF NOT EXISTS idx_school_royalty_latest_published
    ON school_royalty (id DESC) WHERE is_published = TRUE;
