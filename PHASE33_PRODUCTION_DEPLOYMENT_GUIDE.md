# RICHSTEVE ACADEMY SCHOOL MANAGEMENT SYSTEM
# PHASE 33 — PRODUCTION DEPLOYMENT & ROLLOUT GUIDE

**Document Version:** 1.0.0  
**Target Environments:** Supabase (Database) & Render (Backend Service)  
**Date:** November 25, 2026  
**Status:** READY FOR STAGED RELEASE (AWAITING OWNER AUTHORIZATION)  

---

## 1. Prerequisites & Safety Gates

Before applying changes to production:
1. **Explicit Owner Authorization:** Do NOT proceed without explicit written directive from the project owner.
2. **Neon Backup Integrity:** Ensure complete cold backups of historical Neon data are verified and stored locally.
3. **Database Readiness:** Confirm production Supabase instance is accessible and healthy.
4. **Zero-Charge Assurance:** Default charge configuration ships completely disabled (`Enabled: false`). Enabling charges requires deliberate developer configuration in `backend/config/payment_config.go`.

---

## 2. Environment Variables Configuration

Set the following environment variables on the Render production dashboard (under Environment):

| Variable | Recommended Production Value | Description |
| :--- | :--- | :--- |
| `PAYMENT_SPLIT_ENABLED` | `"false"` (Initially) $\rightarrow$ `"true"` (When authorized) | Master switch for automatic split settlement. |
| `PAYSTACK_CHARGES_SUBACCOUNT` | `ACCT_xxxxxxxxxxxx` | Paystack subaccount code for developer/platform charges. |
| `PAYSTACK_PROCESSING_FEE_BEARER` | `subaccount` | Fee bearer configuration (protects school principal). |
| `PAYSTACK_PUBLIC_KEY` | `pk_live_xxxxxxxx` | Live Paystack public key. |
| `PAYSTACK_SECRET_KEY` | `sk_live_xxxxxxxx` | Live Paystack secret key. |

---

## 3. Database Migration Deployment (Step-by-Step)

### Step 1: Verify Current Migration Status
Run against production Supabase from a secure bastion:
```bash
cd backend
go run . -migrate-status
```
Expected output:
```
migrations: 1 pending migration(s) found:
  1. 038_payment_charging_engine.sql
```

### Step 2: Execute Migration 038
Apply migration 038 using the authorized migration runner:
```bash
go run . -migrate -confirm-production-migration -migrate-target=038
```
This will:
1. Acquire PostgreSQL transaction-scoped advisory lock (`pg_advisory_xact_lock`).
2. Add columns (`principal_kobo`, `total_charges_kobo`, `gross_amount_kobo`, etc.) to `payments`.
3. Backfill legacy payment records safely.
4. Add check constraint `chk_payments_gross_equality`.
5. Create `payment_settlements` table and indexes.
6. Enable RLS and revoke anon/authenticated PostgREST permissions.
7. Record migration in `schema_migrations`.

### Step 3: Validate Migration Health
```bash
go run . -migrate-status
```
Expected output:
```
migrations: database schema is up to date (0 pending migrations)
```

---

## 4. Backend Deployment & Verification

1. Deploy the updated backend code to Render.
2. Verify startup logs indicate:
   - Successful Supabase connection via Session Pooler.
   - `handlers.InitMigration038Check` detects migration 038 is active.
   - All frontend templates and security rules validate.
3. Perform a live smoke test using a designated ₦100 test fee.
4. Verify student payment history, admin dashboard, and settlement ledger recording.

---

## 5. Rollback Plan

If unexpected anomalies occur:
1. Set `PAYMENT_SPLIT_ENABLED=false` on Render. The system immediately reverts to standard non-split processing.
2. The database schema in migration 038 is non-destructive and backward compatible; existing `amount_paid` queries continue to operate seamlessly.
