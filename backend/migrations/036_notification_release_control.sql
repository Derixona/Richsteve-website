-- Migration 036: nothing already queued is sent without review (Phase 31.34, RSA-035).
--
-- Nothing ever read parent_email_outbox before this release, so its rows may be old.
-- Every row present when this runs is marked 'held'. Rows queued afterwards are
-- 'released'. The column default changes in the second statement, so existing rows and
-- new rows differ. No row is deleted, and adding a column with a constant default does
-- not rewrite the table.
ALTER TABLE parent_email_outbox ADD COLUMN IF NOT EXISTS release_state VARCHAR(20) NOT NULL DEFAULT 'held';
ALTER TABLE parent_email_outbox ALTER COLUMN release_state SET DEFAULT 'released';
ALTER TABLE parent_email_outbox ADD COLUMN IF NOT EXISTS hold_reason     TEXT         NOT NULL DEFAULT '';
ALTER TABLE parent_email_outbox ADD COLUMN IF NOT EXISTS reviewed_by     VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE parent_email_outbox ADD COLUMN IF NOT EXISTS reviewed_at     TIMESTAMPTZ;
ALTER TABLE parent_email_outbox ADD COLUMN IF NOT EXISTS next_attempt_at TIMESTAMPTZ  NOT NULL DEFAULT NOW();

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = to_regclass('parent_email_outbox')
          AND conname = 'parent_email_outbox_release_state_check'
    ) THEN
        ALTER TABLE parent_email_outbox ADD CONSTRAINT parent_email_outbox_release_state_check
            CHECK (release_state IN ('held', 'released', 'suppressed'));
    END IF;
END $$;

UPDATE parent_email_outbox
   SET hold_reason = 'queued before the delivery worker existed'
 WHERE release_state = 'held' AND hold_reason = '';

CREATE INDEX IF NOT EXISTS idx_parent_email_outbox_due
    ON parent_email_outbox (next_attempt_at) WHERE status = 'pending' AND release_state = 'released';
