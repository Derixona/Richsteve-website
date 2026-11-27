# RICHSTEVE ACADEMY
# DEVELOPER PAYMENT CONFIGURATION GUIDE (PHASE 33.1 REVISED)

**Project:** Richsteve Academy School Management System  
**Engine:** Option E — Fully Configurable Developer-Controlled Charging Engine  
**Audience:** Software Engineers, Backend Developers, and DevOps  
**Architecture Principle:** Exclusively Developer-Controlled via Code and Secure Environment Variables. **Zero Administrator Configuration Controls.**

---

## 1. Architectural Philosophy & Security Directives

Under the Project Owner Directive for Phase 33 & 33.1:
- **No Administrator Controls**: School administrators, staff, parents, and students have **zero** ability to create, update, delete, enable, disable, or alter payment charges, platform fees, split settlement rules, or subaccounts.
- **No Admin UI or API Endpoints**: No configuration pages, modals, or API endpoints exist for managing charging policies.
- **Centralized Go Codebase**: All charging logic, rule structures, and fee definitions reside in a single, strongly-typed Go configuration package (`backend/config/payment_config.go`).
- **Integer Arithmetic in Kobo**: All monetary values are defined and computed in integer kobo (1 Naira = 100 Kobo).
- **Basis Points for Percentages**: All percentages are computed using integer basis points ($1\% = 100\text{ bps}$, $2.5\% = 250\text{ bps}$, $100\% = 10,000\text{ bps}$). Floating-point arithmetic is strictly prohibited in financial calculations.
- **Immutable Historical Snapshots**: Every transaction retains an immutable audit snapshot of the configuration active at initialization time. Changing code and redeploying will **never** alter historical payments, ledgers, or receipts.
- **Disabled by Default**: All additional charges are shipped initially disabled (`Enabled: false`) until explicitly authorized and activated by code deployment.

---

## 2. Paystack Split Settlement Formula (Task 1 Correction)

When Paystack executes a split transaction with a single subaccount:
$$\text{amount} = \text{principal\_kobo} + \text{additional\_charges\_kobo}$$
$$\text{transaction\_charge} = \text{principal\_kobo}$$
$$\text{subaccount} = \text{PAYSTACK\_CHARGES\_SUBACCOUNT}$$
$$\text{bearer} = \text{"subaccount"}$$

- **`transaction_charge` allocates to the MAIN merchant account (the School).**
- **The School receives 100% of the principal fee without deductions.**
- **The charges subaccount receives $(\text{amount} - \text{transaction\_charge}) - \text{Paystack Fee}$.**

---

## 3. Configuration File Architecture

### 3.1 File Location
```
backend/config/payment_config.go
```

### 3.2 Core Types and Structures
```go
package config

// ChargeCalculationMode defines how an additional charge is computed.
type ChargeCalculationMode string

const (
    ChargeModeFixed      ChargeCalculationMode = "FIXED"
    ChargeModePercentage ChargeCalculationMode = "PERCENTAGE"
    ChargeModeCompound   ChargeCalculationMode = "COMPOUND" // Fixed + Percentage
)

// FeeBearerPolicy defines who absorbs the Paystack processing fee.
type FeeBearerPolicy string

const (
    BearerChargesSubaccount FeeBearerPolicy = "subaccount" // Charges subaccount absorbs fee
    BearerSchoolAccount     FeeBearerPolicy = "account"    // School absorbs fee (only if authorized)
)

// AdditionalChargeRule defines a single additional fee/charge item.
type AdditionalChargeRule struct {
    ID          string                `json:"id"`          // Unique slug e.g. "tech_levy", "portal_charge"
    Name        string                `json:"name"`        // Human-readable label for parent/student
    Enabled     bool                  `json:"enabled"`     // Must be explicitly true to apply
    Mode        ChargeCalculationMode `json:"mode"`        // FIXED, PERCENTAGE, COMPOUND
    FixedKobo   int64                 `json:"fixed_kobo"`  // Fixed amount in integer kobo
    BasisPoints int64                 `json:"basis_points"`// 100 bps = 1.00%
    MinKobo     int64                 `json:"min_kobo"`    // 0 = no minimum
    MaxKobo     int64                 `json:"max_kobo"`    // 0 = no cap
    Description string                `json:"description"` // Itemized note
}

// CategoryPolicy defines fee-category specific rules (e.g. "School Fees", "Uniform").
type CategoryPolicy struct {
    FeeType         string                 `json:"fee_type"`
    Enabled         bool                   `json:"enabled"`
    ExemptCharges   []string               `json:"exempt_charges"` // IDs of charges exempt for this fee type
    SpecificCharges []AdditionalChargeRule `json:"specific_charges"`
}

// PaymentConfiguration represents the complete, immutable developer charging engine configuration.
type PaymentConfiguration struct {
    Version          string                 `json:"version"`          // e.g. "2026.11.v1"
    DefaultBearer    FeeBearerPolicy        `json:"default_bearer"`   // subaccount
    GlobalCharges    []AdditionalChargeRule `json:"global_charges"`   // Rules evaluated across all payments
    CategoryPolicies []CategoryPolicy       `json:"category_policies"`// Overrides/exemptions per fee type
}
```

---

## 4. How to Configure Charges

### 4.1 Enabling / Disabling a Charge
To enable or disable a charge, update the `Enabled` boolean flag in `backend/config/payment_config.go`:
```go
AdditionalChargeRule{
    ID:          "tech_access",
    Name:        "Digital Portal Maintenance",
    Enabled:     true, // Set to false to disable immediately
    Mode:        ChargeModeFixed,
    FixedKobo:   50000, // ₦500.00
    BasisPoints: 0,
    MinKobo:     0,
    MaxKobo:     0,
}
```

### 4.2 Setting Fixed Charges
Define `Mode: ChargeModeFixed` and specify `FixedKobo`:
```go
AdditionalChargeRule{
    ID:          "administrative_levy",
    Name:        "Administrative Processing Levy",
    Enabled:     true,
    Mode:        ChargeModeFixed,
    FixedKobo:   100000, // ₦1,000.00
}
```

### 4.3 Setting Percentage Charges
Define `Mode: ChargeModePercentage` and specify `BasisPoints` ($1\% = 100$, $1.5\% = 150$, $2.5\% = 250$):
```go
AdditionalChargeRule{
    ID:          "service_percentage",
    Name:        "Online Processing Fee",
    Enabled:     true,
    Mode:        ChargeModePercentage,
    BasisPoints: 150, // 1.5%
    MinKobo:     20000,  // Minimum floor: ₦200.00
    MaxKobo:     200000, // Maximum cap: ₦2,000.00
}
```

### 4.4 Non-Compounding Compound Charges
For combined charges, the percentage applies **strictly to principal alone**:
```go
AdditionalChargeRule{
    ID:          "hybrid_charge",
    Name:        "Convenience & Handling Fee",
    Enabled:     true,
    Mode:        ChargeModeCompound,
    FixedKobo:   20000, // ₦200.00 fixed
    BasisPoints: 100,   // + 1.00% of principal
    MaxKobo:     150000,// Capped at ₦1,500.00
}
```

---

## 5. Paystack Split Settlement & Environment Variables

### 5.1 Environment Variables
| Variable Name | Required | Default | Purpose |
| :--- | :--- | :--- | :--- |
| `PAYMENT_SPLIT_ENABLED` | Yes | `false` | Master switch for Paystack Split Settlement API |
| `PAYSTACK_CHARGES_SUBACCOUNT` | If split enabled | `""` | Subaccount code (e.g. `ACCT_xxxxxx`) receiving developer/additional charges |
| `PAYSTACK_PROCESSING_FEE_BEARER` | No | `charges_account` | Mapped to `bearer = "subaccount"` |
| `PAYSTACK_SECRET_KEY` | Yes | `sk_test_...` | Paystack secret API key |
| `PAYSTACK_PUBLIC_KEY` | Yes | `pk_test_...` | Paystack public key for frontend checkout |

---

## 6. Pre-flight Validation & Safety Guards

1. **Pre-flight Fee Coverage Guard**:
   If additional charges total less than the estimated Paystack transaction fee, initialization is halted with HTTP 400. The school principal is never depleted to pay gateway charges.
2. **Zero-Charge Bypass**:
   If additional charges equal 0, Split API is bypassed, and transactions initialize directly to the school account.
3. **Configuration Validation on Boot**:
   Rejects negative values, basis points $> 10000$, and duplicate IDs during server startup.
