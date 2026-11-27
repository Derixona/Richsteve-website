# RICHSTEVE ACADEMY SCHOOL MANAGEMENT SYSTEM
# PHASE 33 — DATABASE MIGRATION REPORT (MIGRATION 038)

**Document Version:** 1.0.0  
**Migration Script:** `backend/migrations/038_payment_charging_engine.sql`  
**Date:** November 25, 2026  
**Status:** VALIDATED & PENDING AUTHORIZED EXECUTION  

---

## 1. Migration Overview

Migration 038 upgrades the Richsteve Academy database schema to support the developer-controlled payment charging engine, immutable calculation snapshotting, and split settlement ledger accounting.

### 1.1 Target Schema Additions

#### A. Enhancements to `payments` Table
1. `principal_kobo BIGINT NOT NULL`: Authoritative tuition/fee portion in kobo.
2. `total_charges_kobo BIGINT DEFAULT 0`: Sum of additional platform/developer charges in kobo.
3. `gross_amount_kobo BIGINT NOT NULL`: Total amount debited from payer in kobo.
4. `currency VARCHAR(10) NOT NULL DEFAULT 'NGN'`: Payment currency identifier.
5. `config_version VARCHAR(50) DEFAULT 'legacy'`: Version identifier of the charging configuration applied.
6. `calculation_snapshot JSONB`: Full deterministic calculation output containing breakdown items, bearer rules, and fee estimations.
7. `settlement_mode VARCHAR(30) DEFAULT 'standard'`: `'split'` or `'standard'`.
8. Check Constraint `chk_payments_gross_equality`:
   $$\text{gross\_amount\_kobo} = \text{principal\_kobo} + \text{total\_charges\_kobo}$$

#### B. Dedicated Ledger `payment_settlements`
```sql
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
```

#### C. Indexes & Triggers
- Unique index on `payment_settlements.payment_id`
- Performance indexes on `settlement_status` and `payment_reference`
- `BEFORE UPDATE` trigger on `payment_settlements` maintaining `updated_at = NOW()`
- Row-Level Security enabled with public/anon/authenticated permissions revoked.

---

## 2. Backward Compatibility & Backfill Guarantees

1. **Legacy Record Backfill:**
   Existing payments in `payments` where `principal_kobo IS NULL` are automatically backfilled:
   - `principal_kobo = ROUND(amount_paid * 100)::BIGINT`
   - `gross_amount_kobo = ROUND(amount_paid * 100)::BIGINT`
   - `total_charges_kobo = 0`
   - `config_version = 'legacy'`
   - `settlement_mode = 'standard'`
2. **Constraint Safety:**
   `chk_payments_gross_equality` is evaluated only after the backfill runs, preventing constraint violations during execution.
3. **Application Decoupling:**
   The backend codebase (`backend/handlers/payment.go`) dynamically checks `isMigration038Applied(db)`. If migration 038 has not yet been applied, the application operates in legacy compatibility mode without crashing or logging schema errors.

---

## 3. Migration Safety State

- **Current Status on Development Supabase:** 37 migrations applied, 1 migration pending (`038_payment_charging_engine.sql`).
- **Production Supabase:** Gated. Migration 038 will only be applied upon explicit user authorization.
