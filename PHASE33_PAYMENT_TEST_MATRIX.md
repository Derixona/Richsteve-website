# RICHSTEVE ACADEMY
# PHASE 33.1 — PAYMENT TEST MATRIX & WORKED EXAMPLES

**Project:** Richsteve Academy School Management System  
**Document Ref:** `PHASE33_PAYMENT_TEST_MATRIX.md`  
**Purpose:** End-to-end test scenarios, edge cases, financial worked examples, and validation suites.

---

## 1. Concrete Worked Scenarios

### Scenario 1: Fixed Charge
- **Principal School Fee**: $\text{\₦}25,000.00$ ($2,500,000\text{ kobo}$)
- **Charge Rule**: Fixed $\text{\₦}500.00$ ($50,000\text{ kobo}$)
- **Calculation**:
  - $\text{Total Payable} = 2,500,000 + 50,000 = 2,550,000\text{ kobo}$ ($\text{\₦}25,500.00$).
  - $\text{Paystack transaction\_charge} = 2,500,000\text{ kobo}$.
  - $\text{Paystack subaccount} = \text{ACCT\_CHARGES}$.
  - $\text{Bearer} = \text{"subaccount"}$.
- **Settlement**:
  - School receives: $\text{\₦}25,000.00$ (100% net).
  - Subaccount receives: $\text{\₦}500.00 - \text{Paystack Fee}$.

### Scenario 2: Percentage Charge (Basis Points)
- **Principal School Fee**: $\text{\₦}40,000.00$ ($4,000,000\text{ kobo}$)
- **Charge Rule**: $1.5\%$ ($150\text{ bps}$), Min $\text{\₦}200.00$ ($20,000\text{ kobo}$), Max $\text{\₦}1,000.00$ ($100,000\text{ kobo}$)
- **Calculation**:
  - $\text{Raw Charge} = (4,000,000 \times 150 + 5000) / 10000 = 60,000\text{ kobo}$ ($\text{\₦}600.00$).
  - Bounds Check: $20,000 \le 60,000 \le 100,000$ (Within bounds).
  - $\text{Total Payable} = 4,000,000 + 60,000 = 4,060,000\text{ kobo}$ ($\text{\₦}40,600.00$).
  - $\text{Paystack transaction\_charge} = 4,000,000\text{ kobo}$.
  - School receives: $\text{\₦}40,000.00$.

### Scenario 3: Combined / Compound Charge
- **Principal School Fee**: $\text{\₦}30,000.00$ ($3,000,000\text{ kobo}$)
- **Rule**: Fixed $\text{\₦}200.00$ ($20,000\text{ kobo}$) + $1.0\%$ ($100\text{ bps}$).
- **Non-Compounding Rule**: Percentage applies **only** to principal.
  - $\text{Pct Portion} = (3,000,000 \times 100 + 5000) / 10000 = 30,000\text{ kobo}$ ($\text{\₦}300.00$).
  - $\text{Total Charge} = 20,000 + 30,000 = 50,000\text{ kobo}$ ($\text{\₦}500.00$).
  - $\text{Total Payable} = 3,000,000 + 50,000 = 3,050,000\text{ kobo}$ ($\text{\₦}30,500.00$).
  - $\text{Paystack transaction\_charge} = 3,000,000\text{ kobo}$.
  - School receives: $\text{\₦}30,000.00$.

### Scenario 4: Zero Additional Charges (Standard Bypass)
- **Principal School Fee**: $\text{\₦}20,000.00$ ($2,000,000\text{ kobo}$)
- **Rule**: All charges disabled / zero rate.
- **Handling**:
  - $\text{Total Charges} = 0\text{ kobo}$.
  - Split API bypassed. Paystack initialized as standard direct payment.
  - No subaccount or transaction_charge parameter sent.
  - School receives full payment via standard Paystack settlement.

### Scenario 5: Insufficient Gateway Fee Coverage (Pre-flight Interlock)
- **Principal School Fee**: $\text{\₦}10,000.00$ ($1,000,000\text{ kobo}$)
- **Charge Rule**: Fixed $\text{\₦}100.00$ ($10,000\text{ kobo}$)
- **Paystack Fee Estimate**: $1.5\% \text{ of } \text{\₦}10,100 + \text{\₦}100 = \text{\₦}251.50$ ($25,150\text{ kobo}$).
- **Condition**: $\text{Charges } (10,000) < \text{Fee } (25,150)$.
- **Interlock Result**:
  - System rejects initialization with HTTP 400.
  - Message: *"Configuration error: Additional charges are insufficient to cover gateway processing fees."*
  - **School principal is 100% protected from absorption.**

### Scenario 6: Partial Payments
- **Total Fee Due**: $\text{\₦}60,000.00$ ($6,000,000\text{ kobo}$)
- **Already Paid**: $\text{\₦}20,000.00$ ($2,000,000\text{ kobo}$)
- **Outstanding Principal**: $\text{\₦}40,000.00$ ($4,000,000\text{ kobo}$)
- **Charge Rule**: $2.0\%$ ($200\text{ bps}$)
- **Calculation**:
  - Charge computed on outstanding amount: $(4,000,000 \times 200 + 5000) / 10000 = 80,000\text{ kobo}$ ($\text{\₦}800.00$).
  - Total Payable for instalment: $4,080,000\text{ kobo}$ ($\text{\₦}40,800.00$).
  - School receives: $\text{\₦}40,000.00$.
  - Student outstanding balance updates to: $\text{\₦}0.00$.

### Scenario 7: Configuration Change During Pending Transaction (Snapshot Protection)
- Student initializes transaction under Version 1:
  - Principal: $\text{\₦}50,000.00$, Charge: $\text{\₦}500.00$, Total: $\text{\₦}50,500.00$.
- Developer deploys Version 2 (raising charge to $\text{\₦}1,000.00$).
- Webhook arrives for Version 1 transaction:
  - System evaluates transaction against its stored `calculation_snapshot` (Version 1).
  - Verifies exact $5,050,000\text{ kobo}$ received.
  - Credits school $\text{\₦}50,000.00$.
  - **No disruption or mismatch occurs.**

---

## 2. Refunds, Disputes & Chargebacks

### 2.1 Refunds
- In Paystack, a refund can be initiated via API (`POST /refund`) or dashboard.
- When Paystack processes a split transaction refund:
  - Paystack claws back the principal from the School and the charges from the Subaccount in proportion to the original split.
- **Webhook Handling (`charge.refunded`)**:
  - Updates `payments.payment_status = 'refunded'`.
  - Sets `payments.approval_status = 'refunded'`.
  - Updates `payment_settlements.settlement_status = 'refunded'`.
  - Re-opens student fee balance in `students` / `fee_structures`.

### 2.2 Chargebacks & Disputes
- When Paystack posts `charge.dispute.create`:
  - System logs dispute event: `event=dispute_opened reference=%s`.
  - Marks `payment_settlements.settlement_status = 'disputed'`.
  - Alerts school administrator via admin notifications.
  - Requires authorized manual reconciliation before adjusting student academic standing.
