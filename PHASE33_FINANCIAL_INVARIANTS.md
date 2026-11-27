# RICHSTEVE ACADEMY
# PHASE 33.1 — FINANCIAL INVARIANTS & INTEGRITY SPECIFICATION

**Project:** Richsteve Academy School Management System  
**Document Ref:** `PHASE33_FINANCIAL_INVARIANTS.md`  
**Purpose:** Formal mathematical invariants, ledger integrity rules, and financial calculation guarantees.

---

## 1. Fundamental Financial Invariants

The payment engine guarantees that the following mathematical equations hold true for every transaction across all stages of its lifecycle:

### Invariant 1: Gross Transaction Balance
$$\text{GrossKobo} = \text{PrincipalKobo} + \sum_{i=1}^{n} \text{ChargeKobo}_i$$
- $\text{GrossKobo} \equiv \text{payments.amount\_paid}$ (stored in integer kobo).
- $\text{PrincipalKobo} \equiv$ Authoritative school fee balance owed.
- $\sum \text{ChargeKobo}_i \equiv$ Total developer/platform additional charges.

### Invariant 2: Settlement Allocation Conservation
$$\text{GrossKobo} = \text{MainSettlementKobo} + \text{SubaccountSettlementKobo}$$
$$\text{MainSettlementKobo} = \text{transaction\_charge} = \text{PrincipalKobo}$$
$$\text{SubaccountSettlementKobo} = \text{GrossKobo} - \text{transaction\_charge} = \sum_{i=1}^{n} \text{ChargeKobo}_i$$

### Invariant 3: Payout Net Distribution
When Paystack settles funds into bank accounts:
$$\text{NetSchoolBankSettlement} = \text{PrincipalKobo} \quad (\text{Zero gateway deductions})$$
$$\text{NetChargesBankSettlement} = \left(\sum_{i=1}^{n} \text{ChargeKobo}_i\right) - \text{ActualPaystackFeeKobo}$$
$$\text{ActualPaystackFeeKobo} \le \sum_{i=1}^{n} \text{ChargeKobo}_i$$

### Invariant 4: School Revenue Ledger Purity
$$\text{TotalSchoolFeeIncome} = \sum_{\substack{\text{status}=\text{'success'} \\ \text{approval}=\text{'approved'}}} \text{PrincipalKobo}$$
- Additional charges and gateway fees **never** enter or inflate the school's income ledger.

---

## 2. Integer Kobo & Basis Point Rules

### 2.1 Integer Types
- All monetary arithmetic is executed strictly using Go `int64`.
- Under no circumstances is money converted to or from `float64` during calculation.
- Stored in PostgreSQL as `BIGINT` (or `NUMERIC(12, 2)` with exact 100x multiplication/division without IEEE-754 floating-point casting).

### 2.2 Percentage Basis Points & Rounding
- $1\% = 100\text{ basis points (bps)}$.
- $2.5\% = 250\text{ bps}$.
- Maximum basis points ceiling $= 10,000\text{ bps}$ ($100\%$).
- Percentage charge calculation uses half-up banker's rounding on integer arithmetic:
  $$\text{ChargeKobo} = \left\lfloor \frac{\text{PrincipalKobo} \times \text{BasisPoints} + 5000}{10000} \right\rfloor$$
- **Compound Charge Non-Compounding Rule**:
  For compound charges (Fixed + Percentage), the percentage applies **strictly to the principal amount alone**, never compounding on top of the fixed charge:
  $$\text{TotalCharge} = \text{FixedKobo} + \left\lfloor \frac{\text{PrincipalKobo} \times \text{BasisPoints} + 5000}{10000} \right\rfloor$$

---

## 3. Financial Reconciliation Invariant Matrix

| Transaction State | `payments.payment_status` | `payments.approval_status` | Counts Towards Student Balance? | Counts Towards School Revenue? | Payout Expected? |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Initialized** | `pending` | `pending` | **NO** | **NO** | NO |
| **Gateway Success (Pending Office Review)** | `success` | `pending` | **NO** | **NO** | YES (T+1 Paystack Payout) |
| **Fully Approved** | `success` | `approved` | **YES (Principal only)** | **YES (Principal only)** | YES |
| **Rejected by Office** | `success` | `rejected` | **NO** | **NO** | Flagged for manual refund/void |
| **Gateway Failed** | `failed` | `pending` | **NO** | **NO** | NO |
| **Abandoned** | `abandoned` | `pending` | **NO** | **NO** | NO |
| **Refunded** | `success` | `refunded` | **NO (Reversed)** | **NO (Reversed)** | Reversed via Paystack |

---

## 4. Student Debt Reduction Invariant
When an approved payment of $\text{GrossKobo}$ is credited to a student:
$$\text{OutstandingBalance}_{\text{new}} = \text{OutstandingBalance}_{\text{old}} - \text{PrincipalKobo}$$
The additional charges ($\text{GrossKobo} - \text{PrincipalKobo}$) are **never** credited against school fees.
