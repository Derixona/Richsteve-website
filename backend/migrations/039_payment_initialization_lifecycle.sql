-- Migration 039: Persistent Payment Initialization Lifecycle & Cross-Instance Concurrency Safety
-- Richsteve Academy School Management System

-- Adds persistent initialization-state columns to payments so concurrent
-- requests across multiple backend instances share an atomic lease and
-- checkout-replay state via PostgreSQL, while keeping historical pre-039 rows
-- untouched (init_state IS NULL).

ALTER TABLE payments
    ADD COLUMN IF NOT EXISTS init_state VARCHAR(20),
    ADD COLUMN IF NOT EXISTS init_lease_expires_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS idempotency_key VARCHAR(128),
    ADD COLUMN IF NOT EXISTS authorization_url TEXT,
    ADD COLUMN IF NOT EXISTS access_code VARCHAR(100);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint c
        JOIN pg_class rel ON rel.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = rel.relnamespace
        WHERE c.conname = 'chk_payments_init_state'
          AND rel.relname = 'payments'
          AND n.nspname = current_schema()
    ) THEN
        ALTER TABLE payments
            ADD CONSTRAINT chk_payments_init_state
            CHECK (init_state IS NULL OR init_state IN ('initializing', 'ready', 'init_failed', 'init_uncertain', 'superseded'));
    END IF;
END $$;

-- Enforce at the database index level that at most one initialization or active
-- checkout lifecycle can exist for a given student, session, term, and
-- normalized fee type while payment_status is unresolved ('pending'/'abandoned').
-- Historical rows (init_state IS NULL) and resolved ('success'/'failed') rows
-- do not conflict with new attempts.
CREATE UNIQUE INDEX IF NOT EXISTS idx_payments_active_init_scope
    ON payments (student_id, academic_session_id, term_id, LOWER(fee_type))
    WHERE init_state IN ('initializing', 'ready', 'init_uncertain')
      AND payment_status IN ('pending', 'abandoned')
      AND academic_session_id IS NOT NULL
      AND term_id IS NOT NULL;

-- Scope client idempotency keys strictly per student so different students can
-- never collide or replay one another's checkouts.
CREATE UNIQUE INDEX IF NOT EXISTS idx_payments_student_idempotency_key
    ON payments (student_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL AND idempotency_key <> '';

-- Accelerate per-scope initialization inspection and recovery lookups.
CREATE INDEX IF NOT EXISTS idx_payments_scope_init_state
    ON payments (student_id, academic_session_id, term_id, LOWER(fee_type), id DESC);
