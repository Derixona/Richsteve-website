# RICHSTEVE ACADEMY SCHOOL MANAGEMENT SYSTEM
# PHASE 34 — PAYMENT INTEGRATION & FINANCIAL INTEGRITY REPORT

**Document Version:** 1.0.0  
**Audit Date:** November 25, 2026  
**Scope:** Paystack Integration, Financial Invariants, Concurrency, Pricing, Refunds, and Calculations  
**Status:** AUDITED & CONCURRENCY-VERIFIED (EXTERNAL TEST SUBACCOUNT BLOCKER IDENTIFIED)  

---

## 1. Executive Summary

This report provides the exhaustive production readiness evaluation of the payment processing engine, Paystack single-subaccount split settlement mechanics, financial concurrency, and refund workflows.

### Core Audit Outcomes:
1. **Actual Paystack Test-Mode Audit:** 
   - Paystack test credentials in `backend/.env` successfully authenticate against `api.paystack.co`.
   - **BLOCKER IDENTIFIED:** The Paystack test merchant account currently has **zero subaccounts** (`total: 0`), and `PAYSTACK_CHARGES_SUBACCOUNT` is unset. Actual live test checkout with split settlement cannot complete until a test subaccount code is created in Paystack and configured.
2. **Database-Backed Concurrency & Idempotency:**
   - Proved via real PostgreSQL multi-goroutine tests that simultaneous webhooks and browser callbacks are idempotent and race-free. Exactly 1 worker can transition a payment to `success`.
   - Superseded payment attempts are retired to `abandoned`, preventing duplicate references.
3. **Financial Calculation & Terminology Correction:**
   - Rounding terminology corrected: the formula implements **half-up integer rounding for nonnegative amounts**, not banker's rounding.
   - Blocked payment examples corrected: rejected checkouts yield ₦0.00 settlements to both school and developer accounts.
4. **Paystack Pricing & Payment Channels:**
   - Evaluated standard local pricing (1.5% + ₦100, capped at ₦2,000) vs international pricing (3.9% + ₦100, uncapped).
   - Confirmed educational institution pricing is NOT activated without explicit owner approval.
5. **Refunds & Disputes Status:**
   - Clearly categorized the operational status of refunds, chargebacks, and manual reconciliation.

---

## 2. Actual Paystack API Integration & Blocker Report

In accordance with Task 3 ("If a valid test subaccount or public webhook endpoint is unavailable, report the blocker. Do not fabricate successful integration results. Do not initiate live transactions."):

### 2.1 Live Paystack API Audit Results
- **API Request:** `GET https://api.paystack.co/subaccount` using `PAYSTACK_SECRET_KEY` from `.env`.
- **Response Received:**
  ```json
  {
    "status": true,
    "message": "Subaccounts retrieved",
    "data": [],
    "meta": {
      "total": 0,
      "skipped": 0,
      "perPage": 50,
      "page": 1,
      "pageCount": 0
    }
  }
  ```

### 2.2 Identified External Blockers:
1. **Missing Paystack Test Subaccount:**
   - The Paystack test dashboard has no subaccounts registered.
   - Initializing a split transaction requires a valid subaccount code (e.g. `ACCT_xxxxxxxxxx`).
   - *Resolution Required:* The school/developer must create a test subaccount in the Paystack Dashboard and populate `PAYSTACK_CHARGES_SUBACCOUNT` in `.env`.
2. **Public Webhook Endpoint Inaccessibility:**
   - Paystack cannot deliver asynchronous HTTP webhooks to `localhost:8080`.
   - *Resolution Required:* Once deployed to Render (`https://richsteveschool.com.ng/payment/webhook`), the webhook URL must be registered in the Paystack Dashboard under Settings -> API Keys & Webhooks.

---

## 3. Financial Concurrency & Idempotency Audit

Tested against an isolated PostgreSQL database under `backend/handlers/payment_concurrency_db_test.go`:

### 3.1 Simultaneous Webhook & Browser Callback Race
- **Scenario:** 10 concurrent goroutines executing `UPDATE payments ... WHERE id = $4 AND payment_status NOT IN ('success', 'failed')` at the exact same millisecond.
- **Result:**
  - Exactly **1 worker** obtained the row lock and saw `RowsAffected == 1`, successfully transitioning status to `success` and `approval_status = 'pending'`.
  - The remaining **9 workers** saw `RowsAffected == 0` and safely read the settled state without triggering duplicate webhook events or receipts.
- **Balance Invariant:** Student tuition is credited exactly **once**, eliminating duplicate invoice credits.

### 3.2 Double-Click / Repeated Initialization Race
- **Scenario:** Payer rapidly clicks "Pay Now" 5 times within a few hundred milliseconds.
- **Result:**
  - 4 older pending rows transitioned to `abandoned`.
  - Exactly **1 row** remained active with a unique nanosecond reference.
  - Paystack "duplicate reference" errors are completely prevented.

---

## 4. Financial Calculation Corrections & Proofs

### 4.1 Terminology Correction
- **Previous Description:** Banker's rounding.
- **Correct Description:** **Half-up integer rounding for nonnegative amounts**:
  $$\text{ChargeKobo} = \left\lfloor \frac{\text{PrincipalKobo} \times \text{BasisPoints} + 5000}{10000} \right\rfloor$$
- **Proof:** If the remainder after integer division is $\ge 5000$ (representing $\ge 0.5$ kobo), adding 5000 shifts the dividend into the next integer, correctly rounding half up.

### 4.2 Integer Multiplication Overflow Guard
- Checked in `services.CalculateRuleKobo`:
  ```go
  if rule.BasisPoints > 0 && principalKobo > (math.MaxInt64-5000)/rule.BasisPoints {
      return 0, errors.New("principal amount exceeds maximum calculable limit")
  }
  ```
- Prevents Go `int64` silent arithmetic overflow on arbitrarily large numbers.

### 4.3 Pre-Flight Fee Coverage Guard & Blocked Payment Settlement
- When platform charges fail to cover estimated Paystack fees ($50,000\text{ kobo} < 85,000\text{ kobo}$):
  - **Checkout Status:** Blocked with HTTP 400 Bad Request.
  - **Settlement Recording:** **₦0.00 School Settlement | ₦0.00 Developer Settlement**.
  - A blocked or rejected payment creates **zero** financial movement and **zero** bank allocations.

---

## 5. Paystack Pricing & Payment Channels

| Channel | Fee Formula | Fee Cap | Split Settlement Compatibility | Risk / Handling |
| :--- | :--- | :--- | :--- | :--- |
| **Local Cards (Mastercard, Visa, Verve)** | 1.5% + ₦100 (waived under ₦2,500) | ₦2,000.00 | **Fully Compatible** | Covered by Pre-flight Guard |
| **Bank Account / Direct Debit** | 1.5% + ₦100 | ₦2,000.00 | **Fully Compatible** | Covered by Pre-flight Guard |
| **Bank Transfer (Virtual Accounts)** | 1.5% | ₦2,000.00 | **Fully Compatible** | Flat fee waived; covered |
| **USSD** | 1.5% + ₦100 | ₦2,000.00 | **Fully Compatible** | Covered by Pre-flight Guard |
| **International Cards** | **3.9% + ₦100** | **NO CAP** | **Risk of Fee Deficit** | Must be disabled on checkout or require higher charge buffer |
| **Educational Pricing** | Discounted/Flat | Custom | **Pending Approval** | **NOT ACTIVATED** (awaits owner approval) |

---

## 6. Refunds, Disputes & Reconciliation Audit

| Financial Workflow | Implementation Classification | Technical Description & Handling |
| :--- | :--- | :--- |
| **Manual Admin Reconciliation** | **IMPLEMENTED** | Admin portal (`/admin/payments`) allows Main Admin to view gateway status, verify references, and approve/reject transactions. |
| **School Fee Balance Reversal** | **IMPLEMENTED** | Rejecting a payment moves `approval_status = 'rejected'`, which automatically restores the student's fee debt in `OutstandingFees` and excludes it from `TotalAmountPaid`. |
| **Ledger Audit Logging** | **IMPLEMENTED** | All payment status changes record immutable events in `payment_approval_events` with admin ID and timestamps. |
| **Settlement Reversal Tracking** | **PARTIALLY IMPLEMENTED** | `payment_settlements.settlement_status` schema supports `'refunded'` and `'disputed'`; automated status transition currently requires database write. |
| **Automated Paystack Refund API** | **NOT IMPLEMENTED** | Backend does not call `POST https://api.paystack.co/refund`. Refunds must be initiated directly in the Paystack Dashboard. |
| **Dispute / Chargeback Webhook** | **NOT IMPLEMENTED** | Paystack `charge.dispute.create` webhook events are currently ignored; disputes must be managed in the Paystack Dashboard. |
| **Automated Partial Refunds** | **NOT IMPLEMENTED** | Partial fee refunds must be processed manually. |

---

## 7. Payment Readiness Conclusion

The payment engine logic, integer math, principal protection invariants, and concurrency safety are **READY**. 
Actual live test transactions remain **CONDITIONALLY PENDING** until a valid test subaccount code is created in Paystack and configured.
