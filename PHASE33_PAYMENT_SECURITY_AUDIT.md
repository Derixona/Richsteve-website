# RICHSTEVE ACADEMY SCHOOL MANAGEMENT SYSTEM
# PHASE 33 — PAYMENT & SETTLEMENT SECURITY AUDIT

**Document Version:** 1.0.0  
**Audit Scope:** Option E Charging Engine, Paystack Split Settlement, API Endpoints, and Database Access Controls  
**Date:** November 25, 2026  
**Status:** PASSED (HIGH ASSURANCE)  

---

## 1. Threat Modeling & Scope

The payment charging and split settlement architecture was audited against key financial and platform threat vectors:

1. **Unauthorized Charge Modification (Privilege Escalation):** Can an administrative user, staff member, or attacker alter payment charges, rules, or settlement accounts?
2. **Client-Side Amount Tampering:** Can a payer or malicious script manipulate the tuition fee, platform charge, gross amount, or currency?
3. **Double-Spend & Concurrency Race Conditions:** Can repeated rapid checkout submissions create duplicate or conflicting payment references?
4. **Principal Impairment (Negative Platform Arbitrage):** Can an unexpected gateway fee deduct from or impair the school's tuition settlement?
5. **Ledger Discrepancy & Revenue Inflation:** Do additional platform charges pollute or overstate the school's fee revenue?
6. **Direct Database Exfiltration / Mutation via PostgREST:** Can external anonymous or authenticated PostgREST roles read or modify the `payment_settlements` table?

---

## 2. Audit Findings & Countermeasure Verification

### 2.1 Developer Control vs Administrative Scope (Complete UI/API Isolation)
- **Directive Requirement:** No administrator configuration pages, forms, modals, settlement UI, or mutation APIs permitted.
- **Audit Verification:**
  - Full codebase inspection confirmed zero HTTP routes, handlers, or form fields allowing modification of `payment_config`.
  - All charging configurations (`ActivePaymentConfig`) reside in Go memory as compiled constants and structs.
  - No database tables exist that store administrative charge overrides.
  - PostgREST direct access is blocked (Row-Level Security enabled, permissions revoked).

### 2.2 Client-Side Immunity Against Amount Manipulation
- **Mechanism:** In `InitializePayment`, the incoming request body `req` accepts strictly `{"fee_type": "string"}`. No amount, currency, or charge is accepted or parsed from the client.
- **Verification:**
  - Tuition is queried server-side from `fee_structures` based on student class and active session/term.
  - Net outstanding balance is computed server-side.
  - Platform charges are evaluated server-side by `services.CalculatePaymentCharges`.
  - Invariant: Payer client has zero control over monetary amounts.

### 2.3 Idempotency & Unique Reference Generation
- **Mechanism:** Every checkout attempt receives an atomically incremented, nanosecond-stamped unique reference (`RCCU-<student_id>-<nano>-<seq>`).
- **Superseded Attempt Protection:** Any prior pending attempt for the same student/session/term/fee_type is transitioned to `abandoned`.
- **Verification:** Verified by `TestEveryPayNowAttemptGetsItsOwnUniqueReference`. Paystack duplicate reference rejections are completely prevented.

### 2.4 Mathematical Invariant & Principal Protection
- **Mechanism:** 
  $$\text{transaction\_charge} = \text{principal\_kobo}$$
  $$\text{bearer} = \text{"subaccount"}$$
- **Verification:** 
  - Paystack's single-subaccount split mechanics allocate the entire `transaction_charge` to the main merchant (the school).
  - The developer charges subaccount absorbs Paystack's processing fees.
  - Pre-flight Fee Coverage Guard (`res.TotalChargesKobo < estFee`) immediately aborts checkout before contacting Paystack if charges cannot absorb gateway deductions.

### 2.5 Database & PostgREST Security (Migration 038)
- **Mechanism:**
  - `ALTER TABLE payment_settlements ENABLE ROW LEVEL SECURITY;`
  - `REVOKE ALL ON payment_settlements FROM PUBLIC, anon, authenticated;`
- **Verification:** Direct API queries via PostgREST cannot read or write settlement ledgers. Only the backend service connection (via session pooler) can access settlement tables.

### 2.6 Zero Floating-Point Vulnerabilities
- **Mechanism:** Strict integer math using `int64` kobo and basis points.
- **Banker's Half-Up Rounding:**
  $$\text{ChargeKobo} = \left\lfloor \frac{\text{PrincipalKobo} \times \text{BasisPoints} + 5000}{10000} \right\rfloor$$
- **Verification:** Eliminates IEEE-754 precision drift across 100% of calculation paths.
