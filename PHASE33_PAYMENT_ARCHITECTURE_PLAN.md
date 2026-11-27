# RICHSTEVE ACADEMY
# PHASE 33 — PAYMENT SYSTEM AUDIT & DEVELOPER-CONTROLLED ARCHITECTURE PLAN (REVISED V2)

**Date:** 2026-11-25  
**Project:** Richsteve Academy School Management System  
**Directive:** Project Owner Directive — Option E (Fully Configurable Developer-Controlled Charging Engine)  
**Revision:** Phase 33.1 — Corrected Paystack Settlement Logic & Robust Invariants  
**Safety Gate:** ARCHITECTURE AUDIT ONLY. **Zero financial mutations, no migrations executed, no live payments.**  

---

## 1. Executive Summary & Critical Corrections

In accordance with Phase 33.1 review instructions:
1. **Paystack Settlement Formula Corrected**:
   $$\text{amount} = \text{principal\_kobo} + \text{additional\_charges\_kobo}$$
   $$\text{transaction\_charge} = \text{principal\_kobo} \quad (\text{Allocated to Main Merchant Account / School})$$
   $$\text{subaccount} = \text{PAYSTACK\_CHARGES\_SUBACCOUNT} \quad (\text{Allocated to Developer / Platform})$$
   $$\text{bearer} = \text{"subaccount"} \quad (\text{Charges subaccount absorbs Paystack fee})$$
   - **The School receives 100% of the principal tuition fee without deductions.**
   - Additional charges absorb the Paystack fee.
2. **Bearer Policy Standardized**:
   - `PAYSTACK_PROCESSING_FEE_BEARER=charges_account` maps strictly to `bearer = "subaccount"`.
   - `student` removed as a direct Paystack bearer value.
3. **Zero Administrator Scope Enforced**:
   - No administrator configuration interfaces, forms, or APIs.
   - All charging policies defined in `backend/config/payment_config.go`.
4. **Zero-Charge Bypass Policy**:
   - When additional charges equal zero, Paystack Split API is bypassed; transactions initialize as standard single-destination payments directly to the school.
5. **Pre-flight Fee Coverage Interlock**:
   - Transactions where charges are insufficient to cover estimated gateway fees are rejected pre-flight (HTTP 400); school principal is **never** silently deducted.
6. **Dedicated Settlement Ledger (Migration 038)**:
   - Separate `payment_settlements` table tracks Paystack disbursement status, fee breakdowns, and bank settlement dates.

---

## 2. Technical Invariants & Paystack Parameters

### 2.1 The Paystack Single-Subaccount Split Protocol
- `POST https://api.paystack.co/transaction/initialize`
- Example Payload ($\text{\₦}50,000$ tuition $+ \text{\₦}2,000$ platform charge):
```json
{
  "email": "parent@richsteveschool.com.ng",
  "amount": 5200000,
  "currency": "NGN",
  "reference": "RCCU-102-1764069812-1",
  "callback_url": "http://localhost:8080/student/payment",
  "subaccount": "ACCT_DEVELOPER_CHARGES",
  "transaction_charge": 5000000,
  "bearer": "subaccount"
}
```
- **Settlement Result**:
  - School Main Account receives `transaction_charge`: $5,000,000\text{ kobo}$ ($\text{\₦}50,000.00$).
  - Subaccount receives $(5,200,000 - 5,000,000) - \text{Paystack Fee} = 200,000 - 88,000 = 112,000\text{ kobo}$ ($\text{\₦}1,120.00$).

---

## 3. Reporting & Revenue Ledger Corrections

- **School Takings**: `services.TotalAmountPaid` will query `SUM(principal_kobo)` (or `principal_amount`), ensuring additional charges are **never** reported as school fee revenue.
- **Office Review Queue**: Confirmed payments awaiting administrator approval continue to show in review queue without adjusting student debt until approved.
- **Approved Debt Reduction**: Only `principal_kobo` reduces the student's tuition balance.

---

## 4. Documentation References

- Detailed Settlement Math: [PHASE33_CORRECTED_SETTLEMENT_ARCHITECTURE.md](file:///home/learn2earnlab/Richsteve-website/PHASE33_CORRECTED_SETTLEMENT_ARCHITECTURE.md)
- Financial Invariants: [PHASE33_FINANCIAL_INVARIANTS.md](file:///home/learn2earnlab/Richsteve-website/PHASE33_FINANCIAL_INVARIANTS.md)
- Database Schema & Migration 038: [PHASE33_DATABASE_MIGRATION_DESIGN.md](file:///home/learn2earnlab/Richsteve-website/PHASE33_DATABASE_MIGRATION_DESIGN.md)
- Test Matrix & Worked Examples: [PHASE33_PAYMENT_TEST_MATRIX.md](file:///home/learn2earnlab/Richsteve-website/PHASE33_PAYMENT_TEST_MATRIX.md)
- Developer Config Guide: [PHASE33_DEVELOPER_PAYMENT_CONFIGURATION_GUIDE.md](file:///home/learn2earnlab/Richsteve-website/PHASE33_DEVELOPER_PAYMENT_CONFIGURATION_GUIDE.md)

---

## 5. Execution Safety Gate

**Status:** Standing by for explicit project owner approval. **No changes to production database, no migrations applied, no live payments initiated.**
