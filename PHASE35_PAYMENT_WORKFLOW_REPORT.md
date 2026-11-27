# Richsteve Academy — Phase 35 Payment Workflow Report

**Environment:** Isolated local server (`:18082`), `acceptance_test_db` (`001`–`038` applied), `PAYSTACK_SECRET_KEY=sk_test_local_smoke_disabled`, `PAYSTACK_CHARGES_SUBACCOUNT=""`, `PAYMENT_SPLIT_ENABLED=false`  
**Strict Guardrails:** Zero live Paystack API calls, zero real funds, zero `backend/.env` edits, zero production Migration 038 execution.

---

## 1. Payment Test Coverage & Blocking Status

| ID / Check | Area | Execution Context | Result | Evidence |
| :--- | :--- | :--- | :--- | :--- |
| **Fee Balance & Charges Breakdown** | `GET /payment/outstanding` (`child1`, `student2`) | Live local API + `acceptance_test_db` | **PASS** | `PAY-LOCAL-LEDGER`: accurate `amount_due` (`50000`), `amount_paid`, `outstanding`, `pending_approval` |
| **Paystack Failure Resilience** | `POST /payment/initialize` with disabled local key | Live local API + `acceptance_test_db` | **PASS** | Returns `502`/`503`/`400` safely without creating phantom approved credits (`outstanding` stays `50000`) |
| **Webhook HMAC-SHA512 Validation** | Invalid signature vs valid HMAC-SHA512 signature (`POST /payment/webhook`) | Live local API + Go unit suite | **PASS** | Invalid signature -> `401 Unauthorized`; valid HMAC on already-settled ref -> idempotent `200`; [go_targeted_payment_email.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/go_targeted_payment_email.log) |
| **Admin Approval / Rejection + Audit Log** | `PUT /payment/{id}/update` (`admin` vs `staff`) + balance recompute | Live local API + `acceptance_test_db` | **PASS** | `staff` rejected (`403`); `admin` reject (`outstanding: 35000 -> 50000`, event in `payment_approval_events`) -> re-approve (`50000 -> 35000`) |
| **Admin Payment Page & CSV Export** | `/admin/payments` UI + `GET /admin/payments/export` | Playwright Chromium + local API | **PASS** | Contains `RCCU-TEST-REF-1`; [admin_payments.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_payments.png) |
| **Student Fee Lifecycle & Totals** | `TestFeeBalanceLifecycle` (8 subtests), `TestTotalAmountPaid*` (18 tests) | Isolated `acceptance_test_db` (`FEE_TEST_DATABASE_URL`) | **PASS** | `26/26` pass ([db_fee_totals.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/db_fee_totals.log)) |
| **Simultaneous Webhook / Reconcile Race** | `TestPaymentConcurrency_SimultaneousReconcileAndIdempotency` | Isolated `acceptance_test_db` (`RCCU_MIGRATION_TEST_DATABASE_URL`) | **PASS** | Single winner, zero duplicate credits ([db_concurrency.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/db_concurrency.log)) |
| **Pending Approval Dashboard Count** | `TestPendingApprovalCount*` (4 DB tests) | Isolated `acceptance_test_db` (`PENDING_TEST_DATABASE_URL`) | **PASS** | [db_pending_count.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/db_pending_count.log) |
| **Charge Split Math & Config Invariants** | `TestCalculateRuleKobo`, `TestEstimatePaystackFee`, `TestCalculatePaymentCharges_*` | Unit suite | **PASS** | `PaystackSingleSubaccountSplitMath` & `PreFlightFeeCoverageGuard` pass ([go_targeted_payment_email.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/go_targeted_payment_email.log)) |
| **PAY-02** Paystack Checkout Initialization | End-to-end live Paystack test checkout URL generation | Requires Paystack test API + subaccount | **BLOCKED** | Owner must supply `PAYSTACK_CHARGES_SUBACCOUNT` (TEST MODE) |
| **PAY-03** Developer Split Settlement Allocation | Actual Paystack test subaccount split settlement payload & allocation | Requires Paystack TEST MODE subaccount | **BLOCKED** | Same blocker (`PAYSTACK_CHARGES_SUBACCOUNT`) |
| **PAY-05** Test Card Payment Reconcile | Test card `4084084084084081` live sandbox callback + verify | Requires Paystack TEST MODE subaccount | **BLOCKED** | Same blocker (`PAYSTACK_CHARGES_SUBACCOUNT`) |
| **E2E-03** Billing to Split Settlement & Receipt | End-to-end live Paystack split settlement from checkout to receipt | Requires Paystack TEST MODE subaccount | **BLOCKED** | Same blocker (`PAYSTACK_CHARGES_SUBACCOUNT`) |
| **Migration 038 Upgrade Check** | `TestMigration038_FreshInitializationAndUpgrade` | Isolated multi-schema test in `acceptance_test_db` | **FAIL** | Schema-unscoped `pg_constraint` check in [038_payment_charging_engine.sql](file:///home/learn2earnlab/Richsteve-website/backend/migrations/038_payment_charging_engine.sql#L34) |

---

## 2. Payment Isolation Confirmation

- Live Paystack secret keys were **never** loaded during local runs (`PAYSTACK_SECRET_KEY=sk_test_local_smoke_disabled`).
- Zero Paystack subaccounts were created or modified by the assistant.
- Split-payment live/test-mode checkout verification (`PAY-02`, `PAY-03`, `PAY-05`, `E2E-03`) remains **`BLOCKED`** until the project owner provisions a Paystack TEST MODE subaccount and configures `PAYSTACK_CHARGES_SUBACCOUNT` privately.
