-- Migration 038: Payment Charging Engine & Split Settlement Architecture
-- Richsteve Academy School Management System

-- ============================================================================
-- 1. EXTEND PAYMENTS TABLE WITH EXACT FINANCIAL AMOUNTS & SNAPSHOTS
-- ============================================================================

ALTER TABLE payments 
    ADD COLUMN IF NOT EXISTS principal_kobo BIGINT,
    ADD COLUMN IF NOT EXISTS total_charges_kobo BIGINT DEFAULT 0,
    ADD COLUMN IF NOT EXISTS gross_amount_kobo BIGINT,
    ADD COLUMN IF NOT EXISTS currency VARCHAR(10) NOT NULL DEFAULT 'NGN',
    ADD COLUMN IF NOT EXISTS config_version VARCHAR(50) DEFAULT 'legacy',
    ADD COLUMN IF NOT EXISTS calculation_snapshot JSONB,
    ADD COLUMN IF NOT EXISTS settlement_mode VARCHAR(30) DEFAULT 'standard';

-- Backfill existing payments so principal_kobo matches amount_paid * 100
UPDATE payments 
SET principal_kobo = ROUND(amount_paid * 100)::BIGINT,
    gross_amount_kobo = ROUND(amount_paid * 100)::BIGINT,
    total_charges_kobo = 0,
    config_version = 'legacy',
    settlement_mode = 'standard'
WHERE principal_kobo IS NULL;

-- Enforce constraints
ALTER TABLE payments 
    ALTER COLUMN principal_kobo SET NOT NULL,
    ALTER COLUMN gross_amount_kobo SET NOT NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint c
        JOIN pg_class rel ON rel.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = rel.relnamespace
        WHERE c.conname = 'chk_payments_gross_equality'
          AND rel.relname = 'payments'
          AND n.nspname = current_schema()
    ) THEN
        ALTER TABLE payments 
            ADD CONSTRAINT chk_payments_gross_equality 
            CHECK (gross_amount_kobo = principal_kobo + total_charges_kobo);
    END IF;
END $$;

-- Automatic synchronization trigger for legacy or manual payment inserts
CREATE OR REPLACE FUNCTION trg_payments_sync_kobo()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.principal_kobo IS NULL OR NEW.principal_kobo = 0 THEN
        NEW.principal_kobo := ROUND(NEW.amount_paid * 100)::BIGINT;
    END IF;
    IF NEW.total_charges_kobo IS NULL THEN
        NEW.total_charges_kobo := 0;
    END IF;
    IF NEW.gross_amount_kobo IS NULL OR NEW.gross_amount_kobo = 0 THEN
        NEW.gross_amount_kobo := NEW.principal_kobo + NEW.total_charges_kobo;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_payments_kobo_sync ON payments;
CREATE TRIGGER trg_payments_kobo_sync
    BEFORE INSERT OR UPDATE ON payments
    FOR EACH ROW
    EXECUTE FUNCTION trg_payments_sync_kobo();

-- ============================================================================
-- 2. DEDICATED PAYMENT SETTLEMENTS LEDGER
-- ============================================================================

CREATE TABLE IF NOT EXISTS payment_settlements (
    id                          BIGSERIAL PRIMARY KEY,
    payment_id                  BIGINT NOT NULL REFERENCES payments(id) ON DELETE RESTRICT,
    payment_reference           VARCHAR(100) NOT NULL,
    provider                    VARCHAR(30) NOT NULL DEFAULT 'paystack',
    split_enabled               BOOLEAN NOT NULL DEFAULT FALSE,
    main_account_share_kobo     BIGINT NOT NULL,          -- School expected settlement
    subaccount_share_kobo       BIGINT NOT NULL DEFAULT 0,-- Charges expected settlement
    subaccount_code             VARCHAR(100),             -- Paystack subaccount code
    fee_bearer                  VARCHAR(30) NOT NULL,     -- 'subaccount' or 'account'
    estimated_gateway_fee_kobo  BIGINT NOT NULL DEFAULT 0,
    actual_gateway_fee_kobo     BIGINT,                   -- Reported by Paystack
    actual_main_settled_kobo    BIGINT,                   -- Net settled into School bank account
    actual_sub_settled_kobo     BIGINT,                   -- Net settled into Charges bank account
    settlement_status           VARCHAR(30) NOT NULL DEFAULT 'pending'
        CHECK (settlement_status IN ('pending', 'processing', 'settled', 'failed', 'refunded', 'disputed')),
    provider_settlement_ref     VARCHAR(100),
    settled_at                  TIMESTAMPTZ,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_settlements_payment_id 
    ON payment_settlements (payment_id);

CREATE INDEX IF NOT EXISTS idx_payment_settlements_status 
    ON payment_settlements (settlement_status);

CREATE INDEX IF NOT EXISTS idx_payment_settlements_ref 
    ON payment_settlements (payment_reference);

-- Enable RLS on payment_settlements
ALTER TABLE payment_settlements ENABLE ROW LEVEL SECURITY;

-- Revoke all direct permissions from PUBLIC and PostgREST roles if they exist
REVOKE ALL ON payment_settlements FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'anon') THEN
        EXECUTE 'REVOKE ALL ON payment_settlements FROM anon';
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'authenticated') THEN
        EXECUTE 'REVOKE ALL ON payment_settlements FROM authenticated';
    END IF;
END $$;

-- Set up updated_at trigger
CREATE OR REPLACE FUNCTION set_payment_settlements_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_payment_settlements_updated_at ON payment_settlements;
CREATE TRIGGER trg_payment_settlements_updated_at
    BEFORE UPDATE ON payment_settlements
    FOR EACH ROW EXECUTE FUNCTION set_payment_settlements_updated_at();
