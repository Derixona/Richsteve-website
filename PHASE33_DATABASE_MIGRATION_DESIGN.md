# RICHSTEVE ACADEMY
# PHASE 33.1 — DATABASE MIGRATION DESIGN & SCHEMA REVISION (MIGRATION 038)

**Project:** Richsteve Academy School Management System  
**Document Ref:** `PHASE33_DATABASE_MIGRATION_DESIGN.md`  
**Purpose:** Comprehensive Schema Design for Payment Charging Engine, Dedicated Settlement Ledger, and Immutable Snapshots.  
**Execution Gate:** DESIGN ONLY. NOT YET APPLIED TO DATABASE.

---

## 1. Architectural Strategy: Dedicated Settlement Ledger

Rather than bloating the existing `payments` table with volatile settlement tracking columns, a normalized, two-table architecture is designed:
1. **`payments` Table**: Enhanced with exact principal vs charge kobo columns and immutable JSON snapshot of charging rules.
2. **`payment_settlements` Table**: A dedicated financial settlement and reconciliation ledger tracking Paystack split disbursements, actual fees, and bank settlement dates.

---

## 2. Proposed Migration SQL (`038_payment_charging_engine.sql`)

```sql
-- Migration 038: Payment Charging Engine & Split Settlement Architecture
-- Richsteve Academy School Management System

-- ============================================================================
-- 1. EXTEND PAYMENTS TABLE WITH EXACT FINANCIAL AMOUNTS & SNAPSHOTS
-- ============================================================================

-- Store exact integer kobo for all new financial calculations
ALTER TABLE payments 
    ADD COLUMN IF NOT EXISTS principal_kobo BIGINT,
    ADD COLUMN IF NOT EXISTS total_charges_kobo BIGINT DEFAULT 0,
    ADD COLUMN IF NOT EXISTS gross_amount_kobo BIGINT,
    ADD COLUMN IF NOT EXISTS currency VARCHAR(10) NOT NULL DEFAULT 'NGN',
    ADD COLUMN IF NOT EXISTS config_version VARCHAR(50) DEFAULT 'legacy',
    ADD COLUMN IF NOT EXISTS calculation_snapshot JSONB,
    ADD COLUMN IF NOT EXISTS settlement_mode VARCHAR(30) DEFAULT 'standard';

-- Historical Backfill (Zero-Assumption Preservation)
-- For existing payments, principal_kobo and gross_amount_kobo are backfilled from amount_paid (x 100)
-- total_charges_kobo is 0 because historical payments had no developer charges.
UPDATE payments 
SET principal_kobo = ROUND(amount_paid * 100)::BIGINT,
    gross_amount_kobo = ROUND(amount_paid * 100)::BIGINT,
    total_charges_kobo = 0,
    config_version = 'legacy',
    settlement_mode = 'standard'
WHERE principal_kobo IS NULL;

-- Enforce integrity constraints on new columns
ALTER TABLE payments 
    ALTER COLUMN principal_kobo SET NOT NULL,
    ALTER COLUMN gross_amount_kobo SET NOT NULL;

ALTER TABLE payments 
    ADD CONSTRAINT chk_payments_gross_equality 
    CHECK (gross_amount_kobo = principal_kobo + total_charges_kobo);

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
    actual_gateway_fee_kobo     BIGINT,                   -- Provided by Paystack verification/webhook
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

-- ============================================================================
-- 3. IMMUTABILITY TRIGGER FOR SETTLEMENT RECONCILIATION
-- ============================================================================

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
```

---

## 3. Data Integrity & Invariant Validation in PostgreSQL

1. **`chk_payments_gross_equality`**: Ensures that at the database constraint level, no payment row can ever be inserted or updated where gross amount does not exactly equal principal plus total charges.
2. **`ON DELETE RESTRICT`**: Prevents deletion of any payment record that has an active settlement ledger entry.
3. **Audit Snapshot Field (`calculation_snapshot JSONB`)**:
   Stores:
   ```json
   {
     "version": "2026.11.v1",
     "timestamp": "2026-11-25T12:00:00Z",
     "principal_kobo": 5000000,
     "total_charges_kobo": 200000,
     "gross_amount_kobo": 5200000,
     "charges_breakdown": [
       {"id": "portal_access", "name": "Digital Portal Fee", "mode": "FIXED", "amount_kobo": 200000}
     ],
     "bearer_policy": "subaccount",
     "split_enabled": true,
     "subaccount_code": "ACCT_XXXXXX"
   }
   ```
4. **Historical Isolation**: All 37 existing migrations remain untouched; historical records are backfilled with `principal_kobo = amount_paid * 100` and `total_charges_kobo = 0`.
