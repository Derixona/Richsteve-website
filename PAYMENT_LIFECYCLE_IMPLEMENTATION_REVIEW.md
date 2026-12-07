# Richsteve Academy School Management System — Payment Lifecycle Implementation Review

**Review Date:** 2026-12-03  
**Review Type:** Read-Only Architecture, Security, Concurrency, and Financial Correctness Review  
**Scope:** Current Go backend source (`backend/handlers/`, `backend/services/`, `backend/models/`, `backend/database/`, `backend/main.go`) and SQL migrations (`backend/migrations/038_payment_charging_engine.sql`, `backend/migrations/039_payment_initialization_lifecycle.sql`, and historical payment migrations).

---

## 1. Executive Verdict

The Migration 039 implementation (`payment_lifecycle.go`, `039_payment_initialization_lifecycle.sql`, `PaystackInitError`/`PaystackVerifyError`) **meaningfully closes the basic cross-instance double-checkout race**: two separate `PaymentHandler` instances sharing PostgreSQL can no longer concurrently acquire two simultaneous active `'initializing'` slots or overwrite a newer/settled row during `persistReadyCheckout` / `handlePaystackInitError`.

However, the current implementation **is not yet ready to be declared free of correctness, concurrency, or duplicate-credit defects**:

- **Four confirmed application defects** remain in authoritative fee calculation inside the lock, verification lease fencing and timeout sizing, idempotency behavior across config/settlement changes, and case-insensitive vs. case-sensitive `fee_type` mismatches across services.
- **Two financial-safety gaps** remain around Paystack's inability to void already-issued `authorization_url` sessions (when fee/config changes force superseding an older `'ready'` checkout) and the lack of an overpayment / duplicate-approval guard or refund-tracking status in `UpdatePaymentStatus` and `payment_settlements`.
- **Several critical concurrency interleavings** (webhook racing ahead of TX2, concurrent approval during partial payment initialization, verification lease timeout/race, stale error cleanup after settlement, pre-039 `'pending'` migration survival recovery) currently lack automated unit and PostgreSQL integration test coverage.

This document does **not** claim production readiness.

---

## 2. Findings Verified Against Current Source

Every item below was verified directly in the local workspace files and classified explicitly as **Confirmed defect**, **Potential defect**, **Existing protection**, **Missing test only**, or **Operational prerequisite**.

### A. Confirmed Defects

1. **[Confirmed defect — HIGH] Authoritative balance & charge calculation happens outside the advisory lock and is not recomputed inside TX1**
   - **Location:** `backend/handlers/payment.go` (`InitializePayment`, lines 581–646) and `backend/handlers/payment_lifecycle.go` (`prepareInitOrVerifyClaim`, lines 181–209).
   - **Behavior:** `amountDue`, `alreadyPaid`, `awaitingApproval`, `outstanding`, `calcRes` (`CalculatePaymentCharges`), and `snapshotJSON` are calculated *before* TX1 begins or acquires `pg_advisory_xact_lock`. Inside TX1, lines 181–209 re-query `alreadyPaid` and `awaitingApproval`, check only `p.amountDue - alreadyPaid <= 0` and `awaitingApproval > 0`, and never verify whether `alreadyPaid` changed or recalculate `calcRes` / `p.total` / `p.amountKobo` / `p.snapshotJSON`.
   - **Impact:** If a partial payment is approved concurrently (e.g., an admin flips a previously rejected partial payment to `'approved'` between pre-TX read and TX1 lock) or matches case-insensitively inside TX1 while missed outside TX1, the student is initialized for the stale, higher pre-lock balance.

2. **[Confirmed defect — HIGH] Verification lease (`20s`) is shorter than worst-case double `VerifyTransaction` (`30s`), and `releaseVerifyClaim` is unfenced**
   - **Location:** `backend/handlers/payment.go` (`paymentVerifyClaimDuration = 20 * time.Second`, line 304), `backend/services/paystack_service.go` (`paystackHTTPClient.Timeout = 15s`, line 32), `backend/handlers/payment_lifecycle.go` (`prepareInitOrVerifyClaim` lines 303–311, `verifyAndResolveExistingAttempt` lines 417 & 437, `releaseVerifyClaim` lines 491–503, `releaseVerifyClaimAsFailed` lines 505–514).
   - **Behavior:**
     1. When `verifyAndResolveExistingAttempt` calls `VerifyTransaction` (up to `15s`) at line 417 and sees `"success"`, it calls `h.reconcilePayment` at line 437—which calls `VerifyTransaction` a *second* time (another up to `15s` = `30s` total) while only holding a `20s` lease.
     2. `releaseVerifyClaim` executes `UPDATE payments SET init_lease_expires_at = ... WHERE id = $1 AND payment_reference = $2` without checking the claiming worker's lease timestamp or ownership token.
   - **Impact:** If Worker B stalls past `20s` and Worker C legitimately takes over after lease expiry and sets a new lease (`T + 20s`), Worker B's delayed `releaseVerifyClaim` wipes Worker C's active lease, exposing the row to concurrent recovery by Worker D.

3. **[Confirmed defect — HIGH] `fee_type` normalization mismatch across `InitializePayment`, `GetOutstandingFees`, and `OutstandingForStudent` breaks paid-balance crediting**
   - **Location:**
     - `LOWER(fee_type)` / `LOWER(fs.fee_type)`: `backend/handlers/payment.go:585`, `backend/handlers/payment_lifecycle.go:183, 197, 274`, `backend/migrations/039_payment_initialization_lifecycle.sql:39, 53`.
     - Case-sensitive exact equality: `backend/handlers/payment.go:389, 409` (`GetOutstandingFees`), `backend/handlers/payment.go:593, 625` (`InitializePayment` pre-TX & lines 749, 769 legacy path), and `backend/services/fee_service.go:205` (`OutstandingForStudent`, pinned by `backend/services/fee_balance_db_test.go:632-645`).
   - **Behavior:** `InitializePayment` matches `fee_structures` case-insensitively (`LOWER(fs.fee_type) = LOWER($4)`) at line 585, yet scans only `fs.amount` and inserts the un-canonicalized user string `req.FeeType` into `payments.fee_type`.
   - **Impact:** If `fee_structures` stores `"Tuition"` and the caller sends `"tuition"`, `InitializePayment` creates and charges the payment as `"tuition"`. Once settled and approved, neither `GetOutstandingFees` nor `OutstandingForStudent` credits that payment toward `"Tuition"` (and pre-TX `alreadyPaid` inside `InitializePayment` returns `0` while TX1's `LOWER(...)` returns the real paid sum).

4. **[Confirmed defect — MEDIUM] Config or settlement-mode change on a matching `Idempotency-Key` destroys an active `'ready'` checkout and self-rejects `409`**
   - **Location:** `backend/handlers/payment_lifecycle.go` (`prepareInitOrVerifyClaim` lines 238–258, `verifyAndResolveExistingAttempt` lines 466–475, `transitionUnpaidAttempt` lines 535–548).
   - **Behavior:** Line 238 checks `(sessionID, termID, feeType, grossAmountKobo)` for an `idempotency_key` match, but does *not* check `configVersion` or `settlementMode`. If `grossAmountKobo` matches while `configVersion` or `settlementMode` changed on an existing `'ready'` row:
     - `isReplayableFor` returns `false`, so attempt 0 proceeds to `VerifyTransaction` $\to$ supersedes the `'ready'` row (`init_state = 'superseded'`, `settlement_status = 'failed'`).
     - `clearIdemKey` at line 535 only clears `idempotency_key` for `'initializing'`/`'init_uncertain'`, leaving `idempotency_key` on the `'superseded'` row.
     - Loop iteration 1 hits line 254 (`initState == 'superseded'`) and returns `409 Conflict` without creating a checkout.
   - **Impact:** A legitimate retry destroys the student's existing `'ready'` checkout while failing the request with `409`.

5. **[Confirmed defect — HIGH] No duplicate-approval / overpayment limit in `UpdatePaymentStatus` and no refund state tracking when superseded checkouts double-settle**
   - **Location:** `backend/handlers/payment.go` (`UpdatePaymentStatus`, lines 1446–1460) and `backend/migrations/038_payment_charging_engine.sql` (`payment_settlements.settlement_status`, lines 89–90).
   - **Behavior:** When fee or configuration changes force superseding an existing `'ready'` checkout (which Paystack cannot invalidate server-side), both `refA` (`'superseded'`, `'abandoned'`) and `refB` (`'ready'`, `'pending'`) remain payable at Paystack. `reconcilePayment` transitions both to `payment_status = 'success', approval_status = 'pending', settlement_status = 'settled'`. `UpdatePaymentStatus` only checks `payment_status = 'success' AND approval_status IS DISTINCT FROM $1`. It does not check whether the fee structure is already fully paid or whether another payment on the same scope is already approved; rejecting a duplicate settled payment leaves `payment_settlements.settlement_status = 'settled'` with no refund indicator.

6. **[Confirmed defect — MEDIUM] `transitionUnpaidAttempt` ignores `RowsAffected() == 0` and `UpdatePaymentStatus` does not coordinate with active initializations**
   - **Location:** `backend/handlers/payment_lifecycle.go` (lines 539–571) and `backend/handlers/payment.go` (lines 1446–1460).
   - **Behavior:** If a payment concurrently moves to `'success'` between `VerifyTransaction` and `transitionUnpaidAttempt`, the conditional `UPDATE ... WHERE ... AND payment_status IN ('pending', 'abandoned')` affects `0` rows, yet `transitionUnpaidAttempt` returns `true` (`keepGoing = true`). Separately, `UpdatePaymentStatus` (`rejected -> approved`) never acquires `pg_advisory_xact_lock(pay_init:...)` or checks/retires concurrent open `'initializing'`/`'ready'` attempts on that scope.

### B. Potential Defects

7. **[Potential defect — LOW] Same-key fast replay precedes `idem.leaseActive` check and trusts unreconciled local state**
   - **Location:** `backend/handlers/payment_lifecycle.go` (lines 247–253).
   - **Behavior:** Same-key fast replay returns `&idem` before checking `idem.leaseActive` and without verifying Paystack if the student paid `refA` moments before webhook delivery. Paystack itself prevents double charging the exact same reference, keeping financial risk low, though UX reflects `'pending'` until webhook/verify lands and ignores concurrent verification leases.

8. **[Potential defect — MEDIUM in partial multi-fee bills] Principal vs. Gross balance comparison asymmetry in pre-existing fee math**
   - **Location:** `backend/handlers/payment.go:389, 456`, `backend/services/fee_service.go:202, 225`.
   - **Behavior:** `payments.amount_paid` stores `grossAmount` (`principal + charges`), whereas `fee_structures.amount` stores `principal`. When a student owes multiple fees in the same term (`Fee A` paid with charges + `Fee B` unpaid), `StatusForTotals(totalDue, totalPaid)` in `FeeService.OutstandingForStudent` and `GetOutstandingFees` subtracts `Fee A`'s charges from the term's remaining `TotalDue`, understating `Fee B`'s term-wide balance (even though per-fee `GetOutstandingFees` computes `Fee B` individually). This is pre-existing pre-039 behavior documented in `payment.go` and `payment_totals.go`, not introduced by 039, but directly constrains how `UpdatePaymentStatus` must compute remaining unpaid cap (must use `principal_kobo`, not `amount_paid`).

### C. Existing Protections Verified

9. **[Existing protection] Cross-instance mutual exclusion for concurrent new initializations (`Initializing` lease + advisory lock + partial unique index)**
   - **Locations:** `payment_lifecycle.go:175, 295, 362`, `039_payment_initialization_lifecycle.sql:38-43`.
   - Verified in `TestInitializePayment_CrossInstanceConcurrencyAndReplay_PostgreSQL` across two isolated `PaymentHandler` instances and separate DB pools (`hA`, `hB`).
10. **[Existing protection] Stale TX2 response and stale initialization error cannot overwrite settled, superseded, or newer attempts**
    - **Locations:** `payment_lifecycle.go:582-613, 625-685`. Conditional `WHERE id = $id AND payment_reference = $ref AND init_state = 'initializing' AND payment_status = 'pending'` guards both success and failure updates cleanly.
11. **[Existing protection] Late webhooks for `'abandoned'` / `'superseded'` / `'init_uncertain'` rows remain reconcilable and idempotent**
    - **Locations:** `payment.go:1133-1163`, `payment_lifecycle.go:721-735`, `payment_webhook.go:166-202`.
    - `reconcilePayment` reconciles `'abandoned'` atomically inside a transaction (`WHERE id = $4 AND payment_status NOT IN ('success', 'failed')`), preserves `init_state = 'superseded'`, settles `payment_settlements`, clears `init_lease_expires_at`, enforces HMAC-SHA512 signature, kobo amount, and NGN currency checks, and issues receipts only once upon `UpdatePaymentStatus` approval (`033` append-only history).
12. **[Existing protection] Client idempotency keys are strictly student-scoped at the index level**
    - **Location:** `039_payment_initialization_lifecycle.sql:47-49` (`idx_payments_student_idempotency_key` on `(student_id, idempotency_key)`).
13. **[Existing protection] Fail-closed verification on ambiguous gateway states**
    - **Locations:** `services/paystack_service.go:41-81, 154-198`, `payment_lifecycle.go:417-433, 665-684`. Ambiguous init timeouts move to `'init_uncertain'` / `'abandoned'`, and transient verify errors abort with `502` without retiring the reference.

### D. Missing Test Only & Operational Prerequisites

14. **[Missing test only]** Missing automated coverage for 8 critical interleavings (detailed in **Section 7**): webhook ahead of TX2; stale `handlePaystackInitError` after webhook/supersede; concurrent expired-lease verification race + lease fencing; partial approval change mid-init + duplicate-approval test; config-change same-key retry; `VerifyTransaction == "success"` on `'ready'` retry; direct `23505` index conflict recovery; and pre-039 `init_state IS NULL` legacy pending row recovery.
15. **[Operational prerequisite]** Migration `039` requires `038` columns (`principal_kobo`, `total_charges_kobo`, `gross_amount_kobo`, `calculation_snapshot`, `settlement_mode`, `payment_settlements`) and relies on deploying `039` migration before starting `039` app instances, with no mixed `038`/`039` writer replicas during initialization.

---

## 3. Findings That Could Not Be Independently Verified

1. **Exact Paystack `authorization_url` / `access_code` idle expiration TTL and post-declined-card reuse edge behavior:** Live Paystack APIs were strictly out of bounds (`No live Paystack requests`). Public Paystack documentation confirms that:
   - Newly initialized transactions start with Paystack status `"abandoned"`, remain payable until session timeout, can enter `"ongoing"` / `"pending"` / `"processing"` during OTP/transfer/direct-debit steps, transition to `"failed"` on declined attempts, and offer **no server-side cancel/void endpoint** for an already-issued `authorization_url` (`metadata.cancel_action` only redirects the user in hosted UI).
   - Whether a specific transaction channel's `authorization_url` expires after N minutes or can still be resumed cleanly inside `PaystackPop.resumeTransaction(access_code)` after a partial UI drop-off depends on Paystack's runtime channel behavior and cannot be verified statically.
2. **Production row anomalies in live/remote databases:** Connecting to Neon, Supabase, or production data is strictly prohibited. Whether production `payments` contains untrimmed `fee_type` strings, historical mixed-case duplicates (`"Tuition"` vs `"tuition"`), orphaned `academic_session_id IS NULL` rows, or legacy rows violating Migration 038/039 assumptions cannot be inspected locally.
3. **Production table lock duration under Migration 039 DDL:** Table size and concurrent traffic lock wait behavior in production are unmeasurable locally (local `migrate.go` enforces `migrationLockTimeout = "15s"`).

---

## 4. Root Cause & Affected Functions Summary

| Defect ID | Primary Root Cause | Affected Functions / SQL Objects |
|---|---|---|
| D1 (Stale balance/charges inside TX) | Two-phase split: `alreadyPaid` & `CalculatePaymentCharges` run unlocked before `tx`; TX1 only tests `<= 0` | `PaymentHandler.InitializePayment`, `PaymentHandler.prepareInitOrVerifyClaim`, `PaymentHandler.insertInitializingPayment` |
| D2 (Unfenced verify lease & `20s < 30s` timeout) | Double HTTP `VerifyTransaction` (`line 417` + `reconcilePayment` `line 437`) exceeds `20s` claim; `releaseVerifyClaim` omits lease token/timestamp predicate | `paymentVerifyClaimDuration`, `prepareInitOrVerifyClaim`, `verifyAndResolveExistingAttempt`, `releaseVerifyClaim`, `releaseVerifyClaimAsFailed`, `reconcilePayment` |
| D3 (`fee_type` case normalization split) | `039` normalized `LOWER(fee_type)` in scope & TX1, while `InitializePayment` saves raw `req.FeeType` and `FeeService`/`GetOutstandingFees` compare exact `fee_type` | `InitializePayment`, `GetOutstandingFees`, `services.OutstandingForStudent`, `prepareInitOrVerifyClaim`, `insertInitializingPayment`, `039` `idx_payments_active_init_scope` |
| D4 (Same-key config-change `409` loop) | Idempotency check (L238) ignores `configVersion`/`settlementMode`, lets verify supersede row keeping `idempotency_key`, then loop attempt 1 rejects `'superseded'` | `prepareInitOrVerifyClaim`, `verifyAndResolveExistingAttempt`, `transitionUnpaidAttempt` |
| D5 (Dual checkout credit & missing refund tracking) | Paystack cannot void issued checkout URLs; `UpdatePaymentStatus` does not enforce fee principal cap or warn on concurrent settled/superseded rows; `payment_settlements` has no refund state write on reject | `UpdatePaymentStatus`, `038` `payment_settlements`, `PaymentHandler.reconcilePayment` |
| D6 (`RowsAffected` ignored & uncoordinated approvals) | `transitionUnpaidAttempt` returns `true` regardless of `RowsAffected()`; `UpdatePaymentStatus` does not acquire `pay_init` lock or inspect open attempts | `transitionUnpaidAttempt`, `UpdatePaymentStatus` |

---

## 5. Recommended Changes (Minimal Safe Implementation Plan, Grouped by Stage)

All changes should keep transaction boundaries strictly database-only (never holding a DB transaction or advisory lock open across Paystack HTTP calls).

### Stage 1 — Authoritative Calculation & `fee_type` Normalization (Fixes D1, D3)
1. **Canonicalize `fee_type` at lookup (`payment.go`):**
   - Query `SELECT fs.fee_type, fs.amount FROM fee_structures fs ... WHERE ... AND LOWER(fs.fee_type) = LOWER($4)` inside `InitializePayment` / locked TX1 so `canonicalFeeType` (`fs.fee_type`) is what gets written to `payments.fee_type` and metadata.
   - Keep `fee_service.go` (`OutstandingForStudent`) and `GetOutstandingFees` exact-string contract intact (`TestFeeTypeMatchingIsExact`), or update both pre-TX queries in `InitializePayment` ([payment.go:593, 625](file:///home/student/Richsteve-website/backend/handlers/payment.go#L593-L627)) and `GetOutstandingFees` ([payment.go:389, 409](file:///home/student/Richsteve-website/backend/handlers/payment.go#L389-L411)) consistently once canonical `fs.fee_type` is stored. Canonicalizing `req.FeeType = canonicalFeeType` preserves backward compatibility with existing exact-match tests in `fee_balance_db_test.go` without weakening `TestFeeTypeMatchingIsExact`.
   - Note: Keep `ExpectQuery("FROM fee_structures fs")` `sqlmock` tests compatible by only selecting `fs.fee_type, fs.amount` under Migration 039 mode (or migrating test helpers cleanly alongside Stage 1).
2. **Authoritative locked calculation (`payment_lifecycle.go`):**
   - Move `alreadyPaid`, `awaitingApproval`, `outstanding`, `CalculatePaymentCharges`, and `marshalPaymentSnapshot` **inside `prepareInitOrVerifyClaim` after `pg_advisory_xact_lock`** (keeping the fast unlocked pre-check only as an optional early reject before acquiring locks, never as the authoritative amount written to DB). That ensures `principal_kobo`, `total_charges_kobo`, `gross_amount_kobo`, `calculation_snapshot`, and settlement shares always reflect the exact locked balance at TX1 commit time.

### Stage 2 — Fenced Verification Lease Ownership & Idempotency Cleanup (Fixes D2, D4, D6, D7)
1. **Unique lease token fencing (Migration 040 or timestamp fencing):**
   - **Recommended:** Add `init_lease_token VARCHAR(64)` in a tiny additive Migration 040 (or fence by `UPDATE ... RETURNING init_lease_expires_at` if avoiding DDL; UUID `init_lease_token` is immune to sub-microsecond timestamp collisions and self-documenting):
     - On TX1 `'initializing'` insert or verification-lease claim, generate a per-attempt token (`token`) and persist `init_lease_token = $token`, `init_lease_expires_at = NOW() + interval`.
     - Every subsequent mutation by that worker (`persistReadyCheckout`, `handlePaystackInitError`, `releaseVerifyClaim`, `releaseVerifyClaimAsFailed`, `transitionUnpaidAttempt`) fences with `AND init_lease_token = $token`. If the lease expired and Worker C claimed a new token, stale Worker B touches `0` rows cleanly and returns `409 Conflict` without ever corrupting C's lease.
2. **Eliminate duplicate `VerifyTransaction` calls and right-size leases:**
   - Extract `reconcilePaymentWithVerificationResult(ctx, payment, status, amountKobo, currency, rawResponse)` from `reconcilePayment` so `verifyAndResolveExistingAttempt` reuses the already-fetched Paystack response instead of making two consecutive HTTP calls (`reconcilePayment` keeps calling `VerifyTransaction` when invoked by `VerifyPayment` / `PaystackWebhook`).
   - Set `paymentInitLeaseDuration = 30s` and `paymentVerifyClaimDuration = 30s` (both comfortably above `paystackHTTPClient.Timeout = 15s`).
3. **Fix `Idempotency-Key` config mismatch & `idem.leaseActive` ordering (`payment_lifecycle.go`):**
   - At lines 238–241, include `idem.configVersion != p.calcRes.ConfigVersion || idem.settlementMode != p.settlementMode()` in the up-front `409 Conflict` conflict guard (before verifying/superseding `idem`), so config/settlement changes reject stale idempotency keys cleanly without superseding the existing `'ready'` checkout.
   - Check `if idem.leaseActive` *before* `if idem.isReplayableFor(...)`.
   - In `transitionUnpaidAttempt`, check `res.RowsAffected()`; if `0`, abort recovery pass and re-enter clean inspection / return `409` instead of silently ignoring a concurrent state change.

### Stage 3 — Checkout Supersede Policy & Duplicate Approval / Overpayment Safety (Addresses Area 2 & 3, Fixes D5)
1. **Safest achievable Paystack checkout policy (no unsupported cancel API assumptions):**
   - **Reuse valid unpaid `'ready'` checkouts:** Continue replaying an existing unpaid (`VerifyTransaction == "abandoned"`) `'ready'` checkout when `amount`, `configVersion`, and `settlementMode` match (already implemented). Do **not** assume Paystack invalidates `abandoned` URLs quickly; do **not** assume Paystack has a server-side void API.
   - **Track checkout age cleanly & never silently rotate active checkouts without Paystack verification:** If fee/config changes make an older `'ready'` checkout non-replayable, verify via `VerifyTransaction` first; if `"success"` -> reconcile & block; if `"pending"/"ongoing"/"processing"/"queued"` -> block (`409`); only if `"failed"`, `ReferenceNotFound`, or `"abandoned"` -> supersede (`init_state = 'superseded'`, `payment_status = 'abandoned'`) and create the new attempt.
2. **Overpayment & duplicate-approval guard in `UpdatePaymentStatus` (`payment.go`):**
   - Wrap `UpdatePaymentStatus` (`approved` decision) in a transaction taking `pg_advisory_xact_lock(hashtextextended('pay_init:...', 0))` for that payment's `(student_id, academic_session_id, term_id, LOWER(fee_type))`:
     - Lock & verify remaining unpaid principal capacity:
       `fee_structures.amount * 100 - SUM(COALESCE(principal_kobo, ROUND(amount_paid * 100)::BIGINT)) WHERE approved`.
     - If approving this payment's `principal_kobo` would cause total approved principal to exceed `fee_structures.amount` (when fee structure exists) **and** another approved payment already exists for that scope, reject with `409 Conflict` (`"This fee is already covered by another approved payment; reject or refund this duplicate transaction instead of approving twice."`).
     - Similarly, when approving a payment (`rejected -> approved` or `pending -> approved`), retire any stale open `'initializing'`/`'ready'`/`'init_uncertain'` unpaid rows on the scope if remaining principal becomes `<= 0` (so an open tab cannot settle after admin just re-approved an older payment).
   - **Settlement refund-required status on rejection:** When Main Admin rejects a gateway-settled payment (`payment_status = 'success'`, `approval_status = 'rejected'`), transition its `payment_settlements.settlement_status` (e.g., to `'disputed'` or a new `'refund_required'` status via Migration 040) so finance staff have an explicit ledger query for payments requiring manual refund in Paystack Dashboard. *(Receipts continue to send strictly once on `'approved'` via `payment_approval_events`.)*

---

## 6. Database Migration Requirements

- **Historical migrations (`001`–`039`) MUST NOT be edited or rebaselined.** Production checksum integrity enforced by `backend/database/migrate.go` depends on keeping `038` and `039` immutable once committed/applied.
- **Required new migration: `backend/migrations/040_payment_lease_fencing_and_refund_states.sql`** (only if implementing fenced lease tokens and explicit refund-required settlement state):
  1. `ALTER TABLE payments ADD COLUMN IF NOT EXISTS init_lease_token VARCHAR(64);` (nullable; historical rows remain `NULL`).
  2. `ALTER TABLE payments ADD COLUMN IF NOT EXISTS fee_type_canonical`? **Not needed** if `InitializePayment` normalizes `payments.fee_type = fs.fee_type` (with `LOWER(BTRIM(fee_type))` or `LOWER(fee_type)` in `idx_payments_active_init_scope` kept compatible).
  3. Optionally expand `payment_settlements.settlement_status` check constraint cleanly (only if `'refund_required'` is desired distinct from existing `'disputed'` / `'refunded'` already present in `038:90` `'pending', 'processing', 'settled', 'failed', 'refunded', 'disputed'` — using `'disputed'` avoids even altering `038`'s `CHECK` constraint!).
  4. Re-check `VerifySchemaCurrent`: applied exclusively via explicit `go run . -migrate` before launching new binaries (`autoMigrateEnabled()` is `false`).
  5. **Rollback compatibility:** Additive nullable column `init_lease_token` allows safe binary rollback without dropping columns, provided mixed `038`/`039`/`040` writers are not run concurrently against live checkout traffic.

---

## 7. Regression Test Matrix (with Expected Results)

| Scenario / Defect | Existing Test Coverage | Missing Coverage | New Unit Tests Required | New Disposable PostgreSQL Integration Tests Required | Expected Result |
|---|---|---|---|---|---|
| D1: Partial payment approved mid-initialization | None | Full coverage missing | `InitializePayment` recalculates `calcRes` inside TX1 after lock | Two pools: approve rejected partial `₦20k` payment via `UpdatePaymentStatus` between pre-TX & TX1 lock on `₦50k` fee | Initializes for `₦30k`, **never** stale `₦50k` |
| D2: Verification lease timeout & unfenced `releaseVerifyClaim` | None | Expired-lease happy recovery tested; timeout & double-verify overwrite untested | `releaseVerifyClaim` `sqlmock` asserts `AND init_lease_token = $3` (`RowsAffected()==0` does not clobber) | Two handlers (`hB`, `hC`): `hB` stalls verification past lease expiry; `hC` takes new lease token; `hB` fails & calls `releaseVerifyClaim` $\to$ `hC`'s lease remains active; single Paystack init after recovery | Stale worker cannot clear newer worker's lease; `reconcile` uses single HTTP verify |
| D3: Mixed-case `fee_type` (`"tuition"` vs `"Tuition"`) | `TestInitializePayment_CrossInstance...` uses `"Tuition"` only as conflict trigger | Credit after approval never verified when `fee_type` differs in case | `InitializePayment` stores `fs.fee_type` (`"Tuition"`) | Init with `"tuition"` when structure is `"Tuition"`, settle + approve, then query `GetOutstandingFees` & `services.OutstandingForStudent` | Stored as `"Tuition"`; paid balance & `FeeStatusPaid` update cleanly |
| D4: Same `Idempotency-Key` after `configVersion` change | Same-key replay with same config tested | Config change with same key untested | Reject `409` upfront in `prepareInitOrVerifyClaim` when `configVersion`/`settlementMode` differ | Create `'ready'` row with `"k1"` (`v1`), switch config to `"v2"`, retry with `"k1"` | Returns `409` **without** superseding existing `'ready'` checkout |
| D5: Duplicate paid superseded + active checkouts in `UpdatePaymentStatus` | `TestPaymentWebhook_LateAndDuplicateSupersededReconciliation_PostgreSQL` reconciles superseded row | Approval overpayment guard & rejection settlement flagging untested | `UpdatePaymentStatus` overpayment `409` `sqlmock` test | Both `'superseded'` `refA` and `'ready'` `refB` settle via webhook; approve `refB` (succeeds), approve `refA` (refused `409`), reject `refA` (settlement marked `'disputed'`) | Only 1 payment credited (`₦50k`), duplicate approval blocked, settlement flagged |
| D6: Webhook settles row before TX2 or during `transitionUnpaidAttempt` | Stale *after B superseded* tested; webhook *before TX2* untested | 3 scenarios missing | `handlePaystackInitError` `RowsAffected()==0` when row already settled | (a) Webhook settles `'initializing'` row before TX2 returns $\to$ TX2 returns `409`, preserves `'success'`/`'settled'`; (b) Stale error from A blocked cleanly; (c) Payment settles right before `transitionUnpaidAttempt` $\to$ aborts recovery cleanly | No status downgrade, no duplicate checkout |
| D7: Fast replay during `leaseActive` or after Paystack payment before webhook | Tested only for quiet `'ready'` state | Unreconciled/locked replay untested | Reject `409` when `idem.leaseActive == true` even for matching key | Hold verify lease on `'ready'` row with `"k1"`, retry `"k1"` | Returns `409` while verify lease is active |
| Legacy `init_state IS NULL` pending migration recovery | Schema survival tested in `migration_039_safety_test.go` | Handler recovery of `init_state IS NULL` untested | `prepareInitOrVerifyClaim` `sqlmock` selecting `init_state IS NULL AND payment_status = 'pending'` | Seed `init_state = NULL, payment_status = 'pending'` row under 039; run `InitializePayment` | Verifies legacy ref via Paystack (`success` blocks `409`; `abandoned` supersedes safely) |
| Direct `23505` partial unique index fallback | Tested via PG query in `migration_039_safety_test.go` | Handler `isPgUniqueViolation` runtime handling untested | `insertInitializingPayment` returning mocked `&pgconn.PgError{Code:"23505"}` | Concurrent raw INSERT colliding with handler TX inside TX race hook | Handler returns clean `409` (not `500`) |

---

## 8. Dependencies & Implementation Order

1. **Migration `040_payment_lease_fencing_and_refund_states.sql`:** Add nullable `init_lease_token VARCHAR(64)` column (must land before Stage 2 Go code uses it, and requires `038` + `039`).
2. **Stage 1 (Backend calculation & `fee_type` canonicalization):** Refactor `InitializePayment` & `prepareInitOrVerifyClaim` so fee structure canonical `fs.fee_type`, `alreadyPaid`, `awaitingApproval`, and `CalculatePaymentCharges` are authoritative inside the advisory-locked transaction. *(Independent of `init_lease_token`, can precede or accompany Stage 2.)*
3. **Stage 2 (Fenced lease ownership, single verify pass, idempotency conflict order, `RowsAffected` check):** Depends on Migration `040` `init_lease_token` and Stage 1 locked TX structure.
4. **Stage 3 (`UpdatePaymentStatus` overpayment & settlement refund tracking + approval/init lock coordination):** Shares the normalized `pay_init:<student>:<session>:<term>:<lowerFee>` advisory lock with Stage 1 & Stage 2.
5. **Regression Test Suite Expansion:** Implement unit tests + disposable PostgreSQL integration tests alongside Stages 1–3, running full `go vet ./...`, `go test -count=1 ./...`, and disposable local PostgreSQL 18 suites (`database` + `handlers`).

---

## 9. Risks That Cannot Be Fully Eliminated by Application / Database Changes Alone

1. **No Paystack API to void an already-issued checkout URL:** Paystack `/transaction/initialize` creates a payable `authorization_url` / `access_code` that stays usable until Paystack's own session expiry or payment completion. Whenever legitimate fee changes (`fee_structures.amount`), configuration changes (`ConfigVersion`), or extreme `>30s` gateway/pod stalls require issuing a replacement checkout, both URLs can briefly remain payable at Paystack if a payer already holds the earlier URL.
2. **No automated Paystack refund workflow:** When two references settle legitimately at Paystack (e.g., two tabs opened across a fee change), the backend can block duplicate credit and flag the settlement as requiring refund, but reversing money to the payer's card/bank still requires human action in Paystack Dashboard (or building a dedicated, authorized Paystack `/refund` workflow).
3. **Process crash in the millisecond window between receiving Paystack `200 OK` and committing TX2:** If a container receives `SIGKILL` immediately after Paystack creates `refA` and before `persistReadyCheckout` executes, `refA` stays `'initializing'` until lease expiry (`30s`), after which recovery safely queries `VerifyTransaction(refA)`.
4. **External manual SQL inserts omitting `BTRIM` or `config_version`:** Bypassing Go handlers directly in SQL can create untrimmed `fee_type` or legacy rows outside normal handler invariants.

---

## 10. Actions That Must Remain Outside Authorized Implementation Scope

Until explicitly authorized in a separate step, the following remain strictly out of scope:

- Connecting to Neon, Supabase, Render, or any remote database.
- Applying Migrations `038`, `039`, or future `040` to any remote or production database.
- Inspecting or modifying production payment/student records or reading/modifying `.env` / secrets.
- Making live Paystack API calls, enabling live Paystack keys, or issuing live refunds.
- Modifying Render configuration, DNS, hosting settings, or environment variables.
- Sending real transactional emails or SMS messages.
- Editing committed historical migrations (`001`–`039`) or rewriting migration checksums / Git history (`git commit`, `git push`, `deploy`).
