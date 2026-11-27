# Phase 34 — Outstanding Issues and Deployment Blockers
**Richsteve Academy School Management System**  
**Date:** 2026-11-25  
**Review Scope:** Deployment Blockers, External Dependencies, and Operational Prerequisites  
**Current Production Readiness Status:** **CONDITIONALLY READY**

---

## 1. Executive Summary

The application codebase, database schemas, security middleware, and integration tests have achieved 100% test passage and architectural verification.

However, deployment to production cannot be deemed unconditionally "READY" until three external blockers are resolved by the project owner and external providers.

---

## 2. Deployment Blockers Matrix

| Blocker ID | Category | Description | Impact | Action Required | Responsibility |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **BLK-01** | External Configuration | **Missing Paystack Charges Subaccount** | Split payment initialization will fail if split mode is forced without an active subaccount. | Create developer charges subaccount in Paystack Dashboard; populate `PAYSTACK_CHARGES_SUBACCOUNT` in Render. | Merchant Admin / Project Owner |
| **BLK-02** | Release Authorization | **Production Migration 038 Execution** | Migration 038 verified on isolated database; pending application to Supabase production. | Review `PHASE34_MIGRATION_038_TEST_REPORT.md` and provide explicit written authorization to run `go run ./cmd/migrate`. | Project Owner |
| **BLK-03** | Operational Verification | **Live Production Manual UAT** | Manual UAT test cases pending live execution on `https://richsteveschool.com.ng`. | Execute manual test workflows documented in `RICHSTEVE_ACADEMY_MASTER_LIVE_UAT.md` after release. | Stakeholder / Client Representative |

---

## 3. Detailed Blocker Analysis

### Blocker BLK-01: Paystack Subaccount Provisioning
- **Current State:** Direct Paystack API inspection (`GET https://api.paystack.co/subaccount`) using the configured test key confirms:
  ```json
  {"status":true,"message":"Subaccounts retrieved","data":[],"meta":{"total":0}}
  ```
- **Risk:** If `PAYMENT_SPLIT_ENABLED=true` is activated in production without `PAYSTACK_CHARGES_SUBACCOUNT`, transactions fail pre-flight validation.
- **Resolution:**
  1. Log into the Paystack Merchant Dashboard.
  2. Navigate to **Settings** -> **Subaccounts** -> **Create Subaccount**.
  3. Enter developer bank account details and obtain the subaccount code (`ACCT_...`).
  4. Set `PAYSTACK_CHARGES_SUBACCOUNT=ACCT_...` in Render.

### Blocker BLK-02: Production Supabase Migration 038 Sign-Off
- **Current State:** Supabase PostgreSQL currently has 37 applied migrations. Migration `038_payment_charging_engine.sql` is pending.
- **Safety Verification:** Migration 038 has been exhaustively tested against an isolated local PostgreSQL 18.6 cluster:
  - Backfill integrity: verified.
  - Checksum integrity: verified.
  - PostgREST role revocation safety: verified.
  - Zero-data-loss rollback: verified.
- **Resolution:** Awaiting explicit instruction from the project owner to apply Migration 038 to production Supabase.

### Blocker BLK-03: Post-Release Manual Production Acceptance
- **Current State:** All automated tests (`go test -count=1 ./...`, `go test -race ./...`, `node --test frontend/tests/*.mjs`, and Playwright E2E suites) have passed.
- **Protocol:** In accordance with rigorous software engineering practice, manual tests on the live production domain cannot be pre-emptively marked as passed.
- **Resolution:** Following code release and migration execution, execute the 8 core end-to-end demonstrations outlined in `RICHSTEVE_ACADEMY_MASTER_LIVE_UAT.md`.

---

## 4. Non-Blocking Operational Observations

1. **Automated Gateway Refund API:**
   - Paystack refund API integration is not implemented.
   - *Mitigation:* Full manual reconciliation, student ledger balance restoration on rejection, and immutable settlement audit logging are fully implemented and verified.
2. **SMS Notification Infrastructure:**
   - SMS notifications are deactivated by default (`SMS_ENABLED=false`).
   - *Mitigation:* Brevo transactional email delivery is fully operational for all critical events (admissions, password resets, payment receipts).
3. **International Card Surcharge Risk:**
   - Paystack applies a 3.9% uncapped fee on international cards compared to local cards (1.5% capped at ₦2,000).
   - *Mitigation:* System enforces pre-flight fee coverage rules to safeguard the school's principal.
