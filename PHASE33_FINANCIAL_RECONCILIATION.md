# RICHSTEVE ACADEMY SCHOOL MANAGEMENT SYSTEM
# PHASE 33 — FINANCIAL RECONCILIATION & REVENUE LEDGER INTEGRITY

**Document Version:** 1.0.0  
**Scope:** Invariant Conservation, Student Ledger, School Revenue Ledger, and Payout Balances  
**Date:** November 25, 2026  
**Status:** VERIFIED  

---

## 1. Financial Ledger Conservation Laws

The Option E charging and settlement engine guarantees four fundamental financial invariants:

### Invariant 1: Gross Balance Equation
$$\text{GrossAmountKobo} = \text{PrincipalKobo} + \sum_{i=1}^{n} \text{ChargeKobo}_i$$
Enforced at:
- Computation time: `services.CalculatePaymentCharges`
- Database time: `chk_payments_gross_equality` table constraint

### Invariant 2: Settlement Allocation Conservation
$$\text{GrossAmountKobo} = \text{MainSettlementKobo} + \text{SubaccountSettlementKobo}$$
Where:
- $\text{MainSettlementKobo} = \text{transaction\_charge} = \text{PrincipalKobo}$
- $\text{SubaccountSettlementKobo} = \sum \text{ChargeKobo}_i$

### Invariant 3: Payout Net Distribution
When Paystack executes payout into bank accounts:
- $\text{NetSchoolBankSettlement} = \text{PrincipalKobo}$ (100% of school tuition, $0\text{ deduction}$)
- $\text{NetChargesBankSettlement} = \left(\sum \text{ChargeKobo}_i\right) - \text{ActualPaystackFeeKobo}$
- $\text{ActualPaystackFeeKobo} \le \sum \text{ChargeKobo}_i$ (Guaranteed by pre-flight fee guard)

### Invariant 4: School Revenue Ledger Purity
$$\text{TotalSchoolFeeIncome} = \sum_{\substack{\text{status}=\text{'success'} \\ \text{approval}=\text{'approved'}}} \text{PrincipalKobo}$$
The school revenue figure on the Admin Dashboard and takings reports is derived strictly from `principal_kobo`. Additional platform charges and gateway processing fees **never** enter, inflate, or distort the school's income ledger.

---

## 2. Student Debt Reduction Invariant

When an approved payment of $\text{GrossAmountKobo}$ is credited to a student:
$$\text{OutstandingBalance}_{\text{new}} = \text{OutstandingBalance}_{\text{old}} - \text{PrincipalKobo}$$
- Payer payments reduce student debt by the tuition principal amount only.
- Platform levies are recorded as transaction costs and are never credited against outstanding school fees.

---

## 3. End-to-End Reconciliation Table

| Scenario | Principal (₦) | Platform Charge (₦) | Gross Billed (₦) | Paystack Fee (₦) | School Receives (₦) | Subaccount Receives (₦) | Student Debt Reduction (₦) |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Standard Tuition (₦50k)** | 50,000.00 | 2,000.00 | 52,000.00 | 880.00 | **50,000.00** | **1,120.00** | **50,000.00** |
| **Exam Levy (₦15k)** | 15,000.00 | 500.00 | 15,500.00 | 332.50 | **15,000.00** | **167.50** | **15,000.00** |
| **Part-Payment (₦20k)** | 20,000.00 | 1,000.00 | 21,000.00 | 415.00 | **20,000.00** | **585.00** | **20,000.00** |
| **High Tuition (₦250k)** | 250,000.00 | 3,500.00 | 253,500.00 | 2,000.00 (Cap) | **250,000.00** | **1,500.00** | **250,000.00** |
