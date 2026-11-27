# RICHSTEVE ACADEMY
# PHASE 33.1 — CORRECTED PAYSTACK SETTLEMENT ARCHITECTURE

**Project:** Richsteve Academy School Management System  
**Engine:** Option E — Developer-Controlled Payment Charging & Split Settlement Engine  
**Document Ref:** `PHASE33_CORRECTED_SETTLEMENT_ARCHITECTURE.md`  
**Status:** ARCHITECTURE DESIGN & CORRECTION SPECIFICATION  

---

## 1. Paystack Split Settlement Allocation Model

### 1.1 The Paystack Single-Subaccount Split Mechanics
According to the official Paystack documentation ([Paystack Split Payments](https://paystack.com/docs/payments/split-payments/) & [Paystack Transaction API](https://paystack.com/docs/api/transaction/)):

When initializing a transaction with a single subaccount:
- `amount`: The total gross charge debited from the customer (in kobo).
- `subaccount`: The subaccount code (e.g., `ACCT_xxxxxxxxx`).
- `transaction_charge`: The flat fee or flat portion allocated to the **Main Merchant Account**. It does **not** specify what goes to the subaccount.
- `bearer`: Specifies who bears Paystack's transaction processing fee (`account` for main merchant, `subaccount` for the subaccount).

### 1.2 The Account Roles in Richsteve Academy
1. **Main Merchant Account (The School)**:
   - Must receive **100% of the principal school fee**.
   - Must be strictly protected from bearing Paystack processing fees.
2. **Designated Charges Subaccount (Developer / Platform Account)**:
   - Must receive the approved **additional charges**.
   - Configured as the **fee bearer** (`bearer = "subaccount"`).
   - Paystack processing fees are deducted from this subaccount's share.

### 1.3 Corrected Mathematical Formula
$$\text{amount} = \text{principal\_kobo} + \text{additional\_charges\_kobo}$$
$$\text{transaction\_charge} = \text{principal\_kobo}$$
$$\text{bearer} = \text{"subaccount"}$$

### 1.4 Concrete Settlement Worked Example
- **Principal School Fee**: $\text{\₦}50,000.00$ ($5,000,000\text{ kobo}$)
- **Additional Charges**: $\text{\₦}2,000.00$ ($200,000\text{ kobo}$)
- **Gross Total Payable**: $\text{\₦}52,000.00$ ($5,200,000\text{ kobo}$)
- **Paystack Estimated Fee (1.5% + ₦100, capped at ₦2000)**: $\text{\₦}880.00$ ($88,000\text{ kobo}$)

#### Paystack API Payload:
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

#### Settlement Allocation Breakdown:
| Destination | Allocation Rule | Formula | Gross Amount | Paystack Deduction | Net Settled into Bank |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **School Bank Account (Main Account)** | Receives `transaction_charge` | $\text{principal\_kobo}$ | $5,000,000\text{ kobo}$ ($\text{\₦}50,000.00$) | $0\text{ kobo}$ | **$\text{\₦}50,000.00$ (100% Protected)** |
| **Developer Charges Account (Subaccount)** | Receives $(\text{amount} - \text{transaction\_charge})$ | $\text{additional\_charges\_kobo} - \text{Paystack Fee}$ | $200,000\text{ kobo}$ ($\text{\₦}2,000.00$) | $88,000\text{ kobo}$ ($\text{\₦}880.00$) | **$\text{\₦}1,120.00$** |
| **Paystack Gateway** | Deducted from bearer (`subaccount`) | Gateway rate | $88,000\text{ kobo}$ ($\text{\₦}880.00$) | N/A | **$\text{\₦}880.00$** |

---

## 2. Evaluation: Single-Subaccount Split vs. Multi-Split (Dynamic Split Groups)

| Architectural Criterion | Single-Subaccount Split (`subaccount` + `transaction_charge`) | Multi-Split / Split Group API (`split_code`) | Selected Strategy |
| :--- | :--- | :--- | :--- |
| **Parameters Required** | Direct parameters on `/transaction/initialize`: `subaccount`, `transaction_charge`, `bearer`. | Requires pre-creating or creating on the fly a Split Group (`POST /split`) to obtain a `split_code`. | **Single-Subaccount Split** |
| **HTTP Round-Trips** | **1 single API call** directly at initialization. | 2 API calls (create/lookup split code + initialize transaction). | **Single-Subaccount Split** |
| **Dynamic Flexibility** | Exact kobo `transaction_charge` passed dynamically per transaction. | Split groups require fixed flat/percentage definitions or complex multi-party matrices. | **Single-Subaccount Split** |
| **Failure Surface** | Minimal; single atomic transaction initialization. | Higher latency and network failure risk on pre-creating split objects. | **Single-Subaccount Split** |
| **Verdict** | **SELECTED**: Directly maps to a two-party distribution (School = Main, Charges = Subaccount) with zero pre-creation overhead. | Reserved for future scenarios if 3+ settlement destinations are ever required. | **Single-Subaccount Split** |

---

## 3. Project Owner-Approved Fee Bearer Translation

The Project Owner Directive specifies:
- `PAYSTACK_PROCESSING_FEE_BEARER=charges_account`
- In the Go service layer:
  ```go
  func resolvePaystackBearer(configBearer string) string {
      switch strings.ToLower(strings.TrimSpace(configBearer)) {
      case "charges_account", "subaccount":
          return "subaccount"
      case "school", "account":
          return "account"
      default:
          // Strict fail-safe: default to subaccount to protect school principal
          return "subaccount"
      }
  }
  ```
- **Removal of "student" bearer**: Paystack's single-subaccount API accepts only `"account"` or `"subaccount"`. The value `"student"` is completely removed from Paystack bearer parameters. (Any future customer-surcharged processing fee model would be calculated explicitly as an itemized charge on the gross amount, not passed as a bearer enum).

---

## 4. Zero-Charge Payment Policy & Handling

When a transaction has zero additional charges (e.g., all charge rules disabled, category exemption, or zero rate):
- Total Additional Charges = $0\text{ kobo}$.
- If a split transaction were initiated with:
  ```json
  {
    "amount": 5000000,
    "subaccount": "ACCT_DEVELOPER_CHARGES",
    "transaction_charge": 5000000,
    "bearer": "subaccount"
  }
  ```
  Paystack would attempt to deduct its processing fee ($\approx \text{\₦}850$) from a subaccount allocated $0\text{ kobo}$, resulting in an immediate API rejection: `Invalid split: Subaccount cannot bear fees with 0 allocation`.

### Policy Options & Owner-Approved Decision
1. **Option A (Bypass Split Settlement on Zero-Charge Payments)**:
   - When `total_charges == 0` OR `PAYMENT_SPLIT_ENABLED=false`:
   - Initialize standard non-split Paystack transaction (no `subaccount` or `transaction_charge` fields sent).
   - The school receives the full tuition directly via Paystack's standard payout.
   - *Status*: **RECOMMENDED & ADOPTED**. Clean, standard, zero gateway friction.
2. **Option B (School Absorbs Fees on Zero-Charge Payments)**:
   - If split is forced even with 0 charges, bearer must switch to `account` (school).
   - *Status*: Rejected unless authorized, as school principal must remain protected.

---

## 5. Insufficient Charges & Fee Deficiency Protection

### 5.1 The Fee Deficiency Hazard
If additional charges are enabled but total less than Paystack's gateway fee (e.g., additional charge is $\text{\₦}200.00$, but Paystack fee is $\text{\₦}880.00$), Paystack will reject the split transaction with an error indicating insufficient funds allocated to the fee bearer.

### 5.2 Strict Security Protections (No Silent Redirection)
Under Task 3:
1. **Never deduct from school principal**.
2. **Never silently flip bearer to `account`**.
3. **Never redirect payments to an arbitrary account**.
4. **Never silently inflate charges to the student without disclosure**.

### 5.3 Technical Mitigation & Pre-Flight Validation
1. **Pre-flight Estimation Guard**:
   Before dispatching `InitializeTransaction`, calculate estimated Paystack processing fee:
   $$\text{Fee}_{\text{NGN}} = \min(200000, \text{Round}(0.015 \times \text{GrossKobo}) + 10000) \quad (\text{for transactions} \ge \text{\₦}2,500)$$
2. **Deficiency Error Guard**:
   If `PAYMENT_SPLIT_ENABLED=true` and `bearer == "subaccount"` and `total_charges_kobo < estimated_paystack_fee_kobo`:
   - Halt initialization.
   - Log structured error: `event=insufficient_charge_coverage principal=%d charges=%d estimated_fee=%d`.
   - Return clean HTTP 400/500 error: `"Payment configuration error: Additional charges are insufficient to cover gateway processing fees. Please contact school administration."`
   - Prevent transaction row creation with an un-executable split.
3. **Gateway Error Mapping**:
   If Paystack returns an error (e.g., `400 Bad Request: Subaccount share cannot cover fee`), log the raw provider response, mark the pending payment as `failed`, and return a graceful failure to the user without exposing internal account codes.
