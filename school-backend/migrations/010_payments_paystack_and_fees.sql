-- Richsteve Academy - Paystack Payment Fields & Fee Structures (PostgreSQL / Neon)
--
-- Adds everything the Paystack-backed payment flow needs: a unique
-- transaction reference, an authoritative server-verified status, and the
-- academic context (session/term/fee type) a payment belongs to. Also
-- introduces fee_structures so the school can define what is actually due
-- per class/session/term instead of the student typing in an arbitrary
-- amount.

-- ==========================================
-- FEE STRUCTURES
-- ==========================================
CREATE TABLE IF NOT EXISTS fee_structures (
    id           SERIAL PRIMARY KEY,
    class_id     INTEGER NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    session_id   INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE CASCADE,
    term_id      INTEGER NOT NULL REFERENCES terms(id) ON DELETE CASCADE,
    fee_type     VARCHAR(100) NOT NULL DEFAULT 'School Fees',
    amount       NUMERIC(12, 2) NOT NULL CHECK (amount > 0),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_fee_structure UNIQUE (class_id, session_id, term_id, fee_type)
);

CREATE INDEX IF NOT EXISTS idx_fee_structures_class ON fee_structures (class_id);
CREATE INDEX IF NOT EXISTS idx_fee_structures_session_term ON fee_structures (session_id, term_id);

-- ==========================================
-- PAYMENTS: PAYSTACK / ACADEMIC CONTEXT FIELDS
-- ==========================================
ALTER TABLE payments ADD COLUMN IF NOT EXISTS payment_reference VARCHAR(100);
ALTER TABLE payments ADD COLUMN IF NOT EXISTS fee_type VARCHAR(100) NOT NULL DEFAULT 'School Fees';
ALTER TABLE payments ADD COLUMN IF NOT EXISTS academic_session_id INTEGER REFERENCES academic_sessions(id) ON DELETE SET NULL;
ALTER TABLE payments ADD COLUMN IF NOT EXISTS term_id INTEGER REFERENCES terms(id) ON DELETE SET NULL;
ALTER TABLE payments ADD COLUMN IF NOT EXISTS gateway VARCHAR(30) NOT NULL DEFAULT 'paystack';
ALTER TABLE payments ADD COLUMN IF NOT EXISTS gateway_response TEXT;
ALTER TABLE payments ADD COLUMN IF NOT EXISTS verified_at TIMESTAMPTZ;

-- payment_status is the authoritative, server-set state of the transaction.
-- payment_succeed (legacy boolean) is kept in sync for backward compatibility
-- with existing queries/templates, but payment_status is the source of truth
-- for anything Paystack-related.
ALTER TABLE payments ADD COLUMN IF NOT EXISTS payment_status VARCHAR(20) NOT NULL DEFAULT 'pending'
    CHECK (payment_status IN ('pending', 'success', 'failed', 'abandoned'));

UPDATE payments SET payment_status = 'success' WHERE payment_succeed = TRUE AND payment_status = 'pending';

-- A payment reference must be unique once set, but many legacy/manual rows
-- have none -- a plain UNIQUE constraint would only reject duplicate *values*
-- (NULLs are never considered duplicates in Postgres), which is exactly the
-- behaviour we want.
CREATE UNIQUE INDEX IF NOT EXISTS idx_payments_reference_unique ON payments (payment_reference) WHERE payment_reference IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_payments_status ON payments (payment_status);
CREATE INDEX IF NOT EXISTS idx_payments_session_term ON payments (academic_session_id, term_id);
