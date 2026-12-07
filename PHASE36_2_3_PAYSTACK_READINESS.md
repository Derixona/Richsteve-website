# Phase 36.2.3 — Paystack Payment Readiness

**Project:** Richsteve Academy School Management System  
**Phase Status:** **BLOCKED (Missing Paystack Test Subaccount, Policy Decision Required, Unsafe Silent Fallback Identified)**  
**Safety Compliance:** Zero code edits to payment business rules without owner approval, zero live transactions, zero test-mode transactions initiated without credentials and explicit authorization.

---

## 1. Initial State & Historical Evidence

- Previous Phase 35/36.1 reports flagged `BLK-PAYSTACK-SUB`: no Paystack Test Mode split subaccount provisioned (`PAYSTACK_CHARGES_SUBACCOUNT` unset).
- Existing Phase 36.2 evidence ([cloudinary_paystack_probe.log](file:///home/student/Richsteve-website/phase36-2-evidence/logs/cloudinary_paystack_probe.log), [paystack_readonly_probe.json](file:///home/student/Richsteve-website/phase36-2-evidence/logs/paystack_readonly_probe.json), [go_cloudinary_paystack_tests.log](file:///home/student/Richsteve-website/phase36-2-evidence/logs/go_cloudinary_paystack_tests.log)):
  - `GET /subaccount` returned `total: 0` subaccounts in Paystack Test Mode.
  - `PAYSTACK_CHARGES_SUBACCOUNT` and `PAYMENT_SPLIT_ENABLED` were `UNSET`.
  - Unit/mocked tests (`TestInitializePayment_SplitSettlementIntegration`, `TestInitializePayment_ZeroChargeRejectionGuard`, `TestReconcilePayment_SettlementLedgerRecording`, `TestPaystackWebhook*`, `TestCalculatePaymentCharges_*`) passed against `sqlmock` / `httptest` stubs, **not** against live Paystack Test Mode split settlement.
  - `paystack_readonly_probe.json` showed HTTP `403 error code: 1010` on that external probe, and `cloudinary_paystack_probe.log` showed non-split `InitializeTransaction` failed due to an invalid test email format (`"email" must be a valid email`).

---

## 2. Detailed Code & Architecture Inspection

### 2.1 Payment Initialization ([backend/handlers/payment.go](file:///home/student/Richsteve-website/backend/handlers/payment.go#L397-L686))
- **Origin & Auth:** Checks `helpers.PublicBaseURL()` (fails closed with `503` if unset), checks `h.PaystackService != nil`, requires authenticated active `student` with non-empty email.
- **Server-Side Amount Authority:** Ignores any client-supplied amount; reads `fee_structures.amount` for the student's class + active session + active term, subtracts `SUM(amount_paid)` where `payment_status = 'success' AND approval_status = 'approved'`.
- **Duplicate Payment Guard:** Rejects with `409 Conflict` if any payment for the same `(student, session, term, fee_type)` has `payment_status = 'success' AND approval_status = 'pending'`.
- **Per-Attempt Unique Reference:** Retires prior `'pending'` attempts to `'abandoned'` (deliberately non-terminal so late Paystack confirmations still reconcile) and generates `RCCU-<studentID>-<unixNano>-<seq>`.
- **Pending Row Before Gateway Call:** Inserts `payments` row (`payment_status='pending'`, `approval_status='pending'`) *before* calling Paystack, and when Migration 038 is active (`isMigration038Applied(h.DB)`), updates kobo columns + `calculation_snapshot` and inserts a `payment_settlements` row.
- **Secret Isolation:** Response returns `authorization_url`, `access_code`, `reference`, breakdown fields, and `PAYSTACK_PUBLIC_KEY` (`pk_*`); `PAYSTACK_SECRET_KEY` is never exposed.

### 2.2 Split-Payment & Processing Fee Calculation ([backend/services/charging_service.go](file:///home/student/Richsteve-website/backend/services/charging_service.go), [backend/services/paystack_service.go](file:///home/student/Richsteve-website/backend/services/paystack_service.go))
- **Integer Kobo Arithmetic:** Uses `helpers.NairaToKobo` and half-up integer rounding (`(principalKobo*rule.BasisPoints + 5000) / 10000`) with `math.MaxInt64` overflow protection.
- **Paystack Fee Estimator (`EstimatePaystackFee`):** `1.5%` (`150 bps`) + `₦100` (`10,000 kobo`, waived below `₦2,500`), capped at `₦2,000` (`200,000 kobo`).
- **Pre-Flight Fee Coverage Guard (`charging_service.go:206-213`):** When split is active and `DefaultBearer == BearerChargesSubaccount` (`"subaccount"`), rejects online payment if `totalChargesKobo < estFee` so the subaccount never fails to absorb the gateway fee.
- **Paystack Single-Subaccount Split Parameters (`paystack_service.go:136-140`):**
  - `amount`: `GrossPayableKobo` (`principal + total_charges`)
  - `subaccount`: `PAYSTACK_CHARGES_SUBACCOUNT` (`ACCT_...`)
  - `transaction_charge`: `principal_kobo` (allocated to Main Merchant / School)
  - `bearer`: `"subaccount"` (charges subaccount bears Paystack fee)

### 2.3 Webhook Verification & Callback Verification ([payment_webhook.go](file:///home/student/Richsteve-website/backend/handlers/payment_webhook.go), [payment.go](file:///home/student/Richsteve-website/backend/handlers/payment.go#L700-L981))
- **Signature Verification:** `PaystackWebhook` caps body at `1 MiB`, verifies `x-paystack-signature` using constant-time `hmac.Equal` with `HMAC-SHA512` over exact raw request bytes keyed by `PAYSTACK_SECRET_KEY`. Returns `401` on invalid signature, `500` if `PAYSTACK_SECRET_KEY` is empty.
- **Zero Payload Trust:** Webhook ignores payload `amount`, `status`, and `currency`; extracts only `data.reference`, looks up the local `payments` row (acknowledging unknown references with `200` without recording), and calls `reconcilePayment(payment)`.
- **Independent API Verification:** `reconcilePayment` calls `PaystackService.VerifyTransaction(reference)` (`GET /transaction/verify/{reference}`), enforces `status == "success"`, `currency == "NGN"` (case-insensitive), and `amountKobo == helpers.NairaToKobo(payment.AmountPaid)`.
- **Retry Semantics:** Returns `500` on transient DB or Paystack API errors (so Paystack retries), and `200` on handled events, unhandled events, or permanent non-matches (so Paystack stops retrying).

### 2.4 Idempotency, Failure/Rollback & Refund Handling
- **Idempotency (`PASS`):**
  - `reconcilePayment` short-circuits immediately if `payment_status` is already `'success'` or `'failed'`.
  - Conditional SQL `UPDATE payments ... WHERE id = $4 AND payment_status NOT IN ('success', 'failed')` + `RowsAffected()` ensures concurrent webhook + `/payment/verify` calls produce exactly one transition.
  - Approval (`UpdatePaymentStatus`) uses `WITH prior AS (... WHERE approval_status IS DISTINCT FROM $1::varchar ... FOR UPDATE)` so at most one transition into `'approved'` occurs and at most one receipt email is sent.
- **Failure & Rollback Behavior (`OBSERVED GAPS`):**
  1. In `InitializePayment` ([payment.go:603-629](file:///home/student/Richsteve-website/backend/handlers/payment.go#L603-L629)), errors from the Migration 038 `UPDATE payments` (`RETURNING id`) and `INSERT INTO payment_settlements` are discarded (`_ = ...`). If that insert fails silently, `reconcilePayment` later skips updating `payment_settlements` (`sql.ErrNoRows`).
  2. If `PaystackService.Initialize*` fails (`payment.go:662-667`), the newly inserted `payments` row remains `'pending'` (until a subsequent attempt marks it `'abandoned'`). This is safe from double-counting, though marking it `'failed'` (or logging clearly) could reduce orphan `'pending'` rows.
- **Refund Handling (`PARTIAL / MANUAL ONLY`):**
  - `VerifyTransaction` status `"reversed"` maps to `models.PaymentStatusFailed` **only** if the payment was not already `'success'` (once `'success'`, `reconcilePayment` short-circuits at line 780).
  - Webhook event `"refund.processed"` (and dispute events) fall into `default:` in `PaystackWebhook` (`ignored: event not handled`, returns `200`).
  - Admin rejection (`approval_status = 'rejected'`) leaves `payment_status = 'success'` and explicitly does **not** trigger a Paystack refund (`payments.js:265`).
  - Therefore, refunds must currently be handled operationally in the Paystack Dashboard alongside manual admin status management.

---

## 3. Critical Risk Analysis (The 5 Specific Configuration Focus Areas)

Inspected [backend/config/payment_config.go](file:///home/student/Richsteve-website/backend/config/payment_config.go#L82-L119) and [backend/services/charging_service.go](file:///home/student/Richsteve-website/backend/services/charging_service.go#L194-L241):

| Setting | Current Value in Repo | Observed Effect |
| :--- | :--- | :--- |
| `GlobalEnabled` | `false` (and both `GlobalCharges` rules have `Enabled: false`) | `totalChargesKobo` is always `0` unless `GlobalEnabled` AND at least one rule are enabled in code. |
| `ZeroChargePolicy` | `ZeroChargeRejectOnlinePayment` (`"REJECT_ONLINE_PAYMENT"`) | Rejects online checkout whenever `totalChargesKobo == 0` **AND** `(PAYMENT_SPLIT_ENABLED=true OR GlobalEnabled=true)`. |
| `PAYMENT_SPLIT_ENABLED` | Env var (unset in `render.yaml`, `false` in templates) | Controls whether split settlement is requested from Paystack. |
| `PAYSTACK_CHARGES_SUBACCOUNT` | Env var (`UNSET` in `render.yaml` & `paystack_readonly_probe.json`) | Required Paystack `ACCT_...` subaccount code for split settlement. |
| Silent Non-Split Fallback | `charging_service.go:198-239` | **CAN ACCIDENTALLY ACCEPT AN INCORRECTLY CONFIGURED PAYMENT** (see matrix below). |

### Configuration Interaction Matrix (Proven from `charging_service.go:195-239`)

| `PAYMENT_SPLIT_ENABLED` | `GlobalEnabled` (`totalChargesKobo`) | `PAYSTACK_CHARGES_SUBACCOUNT` | Actual Current Code Behavior | Risk Level |
| :--- | :--- | :--- | :--- | :---: |
| `false` | `false` (`0`) | `""` | `CanProceedOnline=true`, `SplitEnabled=false`, `FeeBearer="account"`. Direct payment proceeds; **school absorbs Paystack's 1.5%+₦100 fee** (principal impaired). | **MEDIUM** (Business rule check) |
| **`true`** | **`false` (`0`)** | Any | **`CanProceedOnline=false`**! Rejects **100% of online student payments** with HTTP 400 (`ZeroChargeRejectOnlinePayment`). | **HIGH** (Outage if `PAYMENT_SPLIT_ENABLED=true` deployed before enabling charges) |
| **`true`** | **`true` (`> 0`)** | **`""` (UNSET)** | **SILENT NON-SPLIT FALLBACK!** Line 198 (`splitEnvEnabled && subaccountCode != "" && totalChargesKobo > 0`) is `false`; enters `else` (`SplitEnabled=false`), skips `if totalChargesKobo == 0`, leaves **`CanProceedOnline=true`** and **`FeeBearer="subaccount"`**! Calls non-split `InitializeTransaction` for `principal + charges` into the school's main account, and `reconcilePayment:950` misrecords `actualMainSettled = mainShare` without subtracting `actualFee`! | **CRITICAL** |
| `false` | `true` (`> 0`) | `""` or set | `CanProceedOnline=true`, `SplitEnabled=false`, `FeeBearer="subaccount"` (contradictory!). Charges collected into school account with no split, and `reconcilePayment:950` skips subtracting `actualFee` because `feeBearer != "account"`. | **HIGH** |
| `true` | `true` (`> 0`) | `ACCT_...` | `SplitEnabled=true`, `TransactionChargeKobo=principalKobo`, `FeeBearer="subaccount"`, pre-flight guard checks `totalChargesKobo >= estFee`. **Intended split behavior.** | **SAFE** (Once `ACCT_...` verified in Paystack) |

### Additional Subtle Edge Case Found
- In `ActivePaymentConfig` ([payment_config.go:112-117](file:///home/student/Richsteve-website/backend/config/payment_config.go#L112-L117)), `"Graduation Levy"` exempts `"tech_portal_fee"`. If `GlobalEnabled=true` and only `"tech_portal_fee"` were enabled (with `"gateway_convenience_charge"` disabled), `"Graduation Levy"` would evaluate to `totalChargesKobo == 0` and be blocked under `ZeroChargeRejectOnlinePayment`.
- **Startup Check Gap:** `helpers.ValidateDeploymentConfiguration` validates `PAYSTACK_SECRET_KEY` and `PAYSTACK_PUBLIC_KEY` (and rejects mixed `sk_test_`/`pk_live_`), but does **not** check `PAYMENT_SPLIT_ENABLED` vs `PAYSTACK_CHARGES_SUBACCOUNT`, nor `config.ValidateConfiguration(config.ActivePaymentConfig)` at boot!

---

## 4. Remediation Proposal (For Owner Approval — Not Yet Applied)

Per strict operating rules, **no payment business logic was altered** during this inspection. Once the owner confirms intent, apply these fail-closed safeguards:

1. **Eliminate Silent Non-Split Fallback (`charging_service.go:195-240`):**
   - If `splitEnvEnabled` (`PAYMENT_SPLIT_ENABLED=true`) is true and `subaccountCode == ""`: **fail closed** (return an error or `CanProceedOnline=false` with a safe operator-facing configuration error, **never** silently fall back to non-split `InitializeTransaction`).
   - If `splitEnvEnabled` is `false` while `totalChargesKobo > 0`: either fail closed (refuse charging extra developer levies without split settlement) OR explicitly require `FeeBearer = config.BearerSchoolAccount` if intentional—never leave `FeeBearer = "subaccount"` when `SplitEnabled = false`.
   - Also validate `subaccountCode` format (`strings.HasPrefix(subaccountCode, "ACCT_")` when split is enabled).
2. **Startup Validation (`helpers/deployment_config.go` & `main.go`):**
   - Call `config.ValidateConfiguration(config.ActivePaymentConfig)` at server boot.
   - When `APP_ENV` is `production`/`staging` and `PAYMENT_SPLIT_ENABLED=true`, fail startup (`log.Fatal`) if `PAYSTACK_CHARGES_SUBACCOUNT` is empty or `config.ActivePaymentConfig.GlobalEnabled` is `false` (preventing a silent outage where every student checkout returns HTTP 400).
3. **Settlement Ledger Error Handling (`handlers/payment.go:603-629`):**
   - Do not discard errors (`_ = ...`) from `UPDATE payments` and `INSERT INTO payment_settlements` when Migration 038 is active; fail the attempt and return 500 before calling Paystack so ledger integrity is guaranteed.
4. **Optional Webhook/Reconcile Hardening:**
   - Consider explicit logging/alerting for `refund.processed` and `charge.dispute.create` events in `PaystackWebhook` (audit trail without auto-mutating approved fees without review).

---

## 5. Required Paystack Test-Mode Credentials & Owner Dashboard Actions

### Required Credentials (Provide Privately in Isolated Session — Never Commit)
- `PAYSTACK_SECRET_KEY=sk_test_...`
- `PAYSTACK_PUBLIC_KEY=pk_test_...`
- `PAYSTACK_CHARGES_SUBACCOUNT=ACCT_...` (created in **Paystack Test Mode**)
- `PAYMENT_SPLIT_ENABLED=true` (when testing split settlement)

### Required Owner Dashboard Actions
1. **Create Test-Mode Subaccount:** Log into Paystack Dashboard -> ensure toggle is on **Test Mode** -> **Subaccounts** -> **New Subaccount** -> configure the developer charges settlement bank account -> record the `ACCT_...` code.
2. **Confirm Business Policy Decisions:**
   - Should online payments at launch use **split settlement** (`GlobalEnabled=true`, specific charge rules enabled, `PAYMENT_SPLIT_ENABLED=true`) OR **legacy direct payments** (`GlobalEnabled=false`, `PAYMENT_SPLIT_ENABLED=false`, school bears Paystack fee)?
   - Approve the fail-closed remediation in Section 4 above.
3. **Configure Test Webhook URL:** In Paystack Test Mode -> Settings -> API Keys & Webhooks -> set Webhook URL to the staging/production HTTPS endpoint (`/payment/webhook`) when ready for end-to-end webhook delivery testing.
4. **Authorize Test-Mode Check:** Explicitly authorize running synthetic test-mode verification (`INTEGRATION_CHECK_AUTHORIZED=yes go run ./cmd/integration-check paystack <test-payer-email>`) and test-card checkout (`4084084084084081`) in an isolated environment.

---

## 6. Current Phase Verdict

- **Unit & Mocked Handler Logic:** **PASS** (verified in codebase & prior logs; re-verified in Phase 36.2.6).
- **Live Paystack Test-Mode Split Verification:** **BLOCKED** — awaiting Test Mode `ACCT_...` subaccount creation, owner policy decision on `GlobalEnabled` / `ZeroChargeRejectOnlinePayment` / Section 4 remediation, and explicit test authorization.
