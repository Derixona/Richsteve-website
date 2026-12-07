# Richsteve Academy School Management System — Payment Lifecycle Corrected Implementation Specification

**Specification Version:** v1.8 — Migration 040 Authored (SQL Only); DB-Enforced 8-Status Refund State Machine, Action Event Separation & Settlement Protection  
**Date:** 2026-12-03  
**Mode:** Migration 040 SQL Authored; Go Implementation & Database Execution Not Started  
**Baseline Files Verified:**
- `PAYMENT_LIFECYCLE_IMPLEMENTATION_REVIEW.md`
- `backend/handlers/payment.go`
- `backend/handlers/payment_lifecycle.go`
- `backend/handlers/payment_webhook.go`
- `backend/handlers/fee_structure.go`
- `backend/handlers/promotion.go`
- `backend/handlers/payment_safety_db_test.go`
- `backend/handlers/payment_lifecycle_test.go`
- `backend/handlers/payment_lifecycle_db_test.go`
- `backend/services/paystack_service.go`
- `backend/services/charging_service.go`
- `backend/services/fee_service.go`
- `backend/services/fee_balance_db_test.go`
- `backend/services/payment_totals.go`
- `backend/config/payment_config.go`
- `backend/models/payments.go`
- `backend/database/db.go`
- `backend/database/migrate.go`
- `backend/migrations/001_core_tables.sql`
- `backend/migrations/010_payments_paystack_and_fees.sql`
- `backend/migrations/022_add_payment_approval_status.sql`
- `backend/migrations/033_payment_approval_events.sql`
- `backend/migrations/038_payment_charging_engine.sql` *(actual file on disk for 038; no file named `038_payment_settlement_safety.sql` exists)*
- `backend/migrations/039_payment_initialization_lifecycle.sql`
- `backend/migrations/040_payment_lease_fencing_and_refund_states.sql` *(authored on disk; not yet executed or tested)*

> **Readiness Notice:** Migration `040_payment_lease_fencing_and_refund_states.sql` has now been authored on disk to reflect the finalized design in Section 12. However, **Go application implementation (Checkpoints 2 & 3 Go/API changes), Migration `040` execution, and database/privilege tests have NOT been started**, and this specification does **not** claim production readiness for the current codebase.

---

## Final Review Corrections (Cumulative)

### v1.7 DB-Enforced Transitions, Safe Sequences, Multi-Retry, Effective Privileges & SECURITY DEFINER Hardening
1. **Database-Enforced Refund State Machine via Controlled `SECURITY DEFINER` APIs + Trigger Guard:** Revoked direct `INSERT` and direct `UPDATE` (including `UPDATE(status)`) on `payment_refund_cases` from the runtime role completely—granting `SELECT` only on `payment_refund_cases` plus `EXECUTE` exclusively on controlled owner-owned functions `fn_create_refund_case(...)` and `fn_transition_refund_case(...)`. Paired with `trg_payment_refund_cases_protect` (`BEFORE INSERT OR UPDATE`), the DB now enforces validated initial statuses matching `case_type`, the complete Section 7 state-transition matrix, atomic paired `payment_refund_events` audit insertion, terminal immutability (`refund_confirmed`, `resolved_no_refund`), and mandatory confirmed external-payout proof (`EXISTS tranche_confirmed` with non-empty `provider_refund_ref` and `cumulative_refunded_kobo = refund_amount_kobo > 0`) before `'refund_confirmed'` is ever reachable.
2. **Serialized Refund-Case Sequence Allocation:** Removed `DEFAULT 1` on `payment_refund_cases.case_sequence` (`INTEGER NOT NULL CHECK (case_sequence > 0)`). Inside `fn_create_refund_case`, acquires `Tier 4 (payments WHERE id = $payment_id FOR UPDATE)` first, then locks existing `payment_refund_cases` (`ORDER BY id ASC FOR UPDATE`), computes `NUMERIC` payment-wide exposure and active-case idempotency cleanly, and allocates `COALESCE(MAX(case_sequence), 0) + 1` deterministically without concurrent `(payment_id, case_sequence)` collisions.
3. **Unlimited Legitimate `tranche_retried` Events per Operation:** Replaced v1.6's overly broad `(refund_case_id, operation_idempotency_key, event_type)` index with **`idx_refund_events_op_submitted_unique`** restricted strictly to `WHERE event_type = 'tranche_submitted'` plus optional `retry_attempt` (`UNIQUE (refund_case_id, operation_idempotency_key, retry_attempt) WHERE event_type = 'tranche_retried'`). Multiple `'tranche_retried'` attempts for one `operation_idempotency_key` succeed cleanly, identical retry replays are deduplicated by `idx_refund_events_event_idem` (`(refund_case_id, event_idempotency_key)`), while `idx_refund_events_op_terminal_outcome` (`tranche_failed` vs `tranche_confirmed`), `idx_refund_events_confirmed_provider_ref`, and `idx_refund_events_confirmed_tranche_key` prevent contradictory outcomes or duplicate payouts.
4. **Effective Privilege & Inherited Membership Verification:** Expanded role verification beyond direct `information_schema` grants to inspect recursive `pg_auth_members` role trees and PostgreSQL effective privilege functions (`has_table_privilege`, `has_column_privilege`, `has_sequence_privilege`, `has_function_privilege`, `has_schema_privilege`), rejecting any runtime role that inherits superuser, `BYPASSRLS`, table ownership, or schema `CREATE` rights.
5. **Hardened `SECURITY DEFINER` Functions (`search_path = pg_catalog`, Schema-Qualified Objects & Least `EXECUTE`):** Hardened `trg_payment_refund_events_reconcile_case`, `fn_create_refund_case`, and `fn_transition_refund_case` with `SET search_path = pg_catalog`, explicit schema-qualification for every referenced table/sequence/function, `REVOKE CREATE ON SCHEMA <target_schema> FROM PUBLIC`, explicit schema-owner ownership (`proowner = table_owner`), `REVOKE ALL ON FUNCTION ... FROM PUBLIC`, and `EXECUTE` granted strictly to verified runtime roles on public API functions only (zero direct `EXECUTE` on internal trigger functions).

### v1.6 Operation Idempotency, Overflow Audit, Locked Triggers & Column-Level Security (Preserved)
1. **Separated Provider-Operation Identity from Individual Audit-Event Identity:** Resolved the v1.5 collision where `(refund_case_id, operation_idempotency_key)` uniqueness prevented multiple lifecycle events (`tranche_submitted`, `tranche_failed`, `tranche_confirmed`) from sharing one provider operation identity. Kept `operation_idempotency_key` strictly on tranche operations (`tranche_submitted`, `tranche_retried`, `tranche_failed`, `tranche_confirmed`) and replaced single-column uniqueness with `(refund_case_id, operation_idempotency_key, event_type)` + `(refund_case_id, operation_idempotency_key) WHERE event_type IN ('tranche_confirmed', 'tranche_failed')` + optional `event_idempotency_key` + global `'tranche_confirmed'` `(provider_refund_ref)` uniqueness.
2. **Complete SQL & Go Financial Overflow Audit (`NUMERIC` + `SafeAddInt64`):** Replaced remaining `BIGINT` addition in `chk_payment_refund_cases_split_math` (`::NUMERIC`), runtime approval parity checks (`UpdatePaymentStatus`), `UpdateFeeStructure` student sums, payment-wide exposure summation, and `cumulative_refunded_kobo` reconciliation with `NUMERIC` arithmetic and Go `helpers.SafeAddInt64` overflow checks.
3. **Row-Locked Closed-Case Tranche Trigger (`FOR UPDATE`):** Required `trg_payment_refund_events_block_closed_tranches` (`BEFORE INSERT`) to acquire `SELECT status INTO ... FROM payment_refund_cases WHERE id = NEW.refund_case_id FOR UPDATE` before validating non-terminal status, eliminating TOCTOU races with concurrent case closure under `READ COMMITTED` while preserving the global lock order (`Tier 4 -> Tier 5 cases -> events`).
4. **Column-Level Privilege Minimization on `payment_refund_cases` & Triggered Reconciliation:** Replaced table-wide `GRANT UPDATE` on `payment_refund_cases` with column-restricted `GRANT UPDATE (status, provider_refund_ref, reason, updated_by, updated_at)`—excluding `payment_id`, `case_sequence`, `payment_reference`, `case_type`, `refund_amount_kobo`, `principal_refund_kobo`, `charges_refund_kobo`, `cumulative_refunded_kobo`, `created_by`, and `created_at` from direct runtime modification. Moved `cumulative_refunded_kobo` reconciliation to an owner-owned `SECURITY DEFINER SET search_path = pg_catalog, public` `AFTER INSERT` trigger on `payment_refund_events`, paired with a `BEFORE UPDATE` immutability trigger on `payment_refund_cases` locking terminal cases.
5. **Executable Runtime Role Provisioning & Deployment Gate (`migrate.go` Reality Check):** Documented from [migrate.go](file:///home/student/Richsteve-website/backend/database/migrate.go#L258-L347) and [main.go](file:///home/student/Richsteve-website/backend/main.go#L27-L73) that `-migrate` executes `tx.Exec(file.body)` without passing `app.runtime_db_role`. Made the external DBA grant/policy script execution the **mandatory post-migration path** (with Migration `040` enforcing default-deny RLS unconditionally), blocking runtime DSN switchover until post-migration verification proves role flags, column privileges, RLS policies, and non-owner isolation.

### v1.5 Overflow Safety, Refund Tranches, Exposure Cap, Idempotent Approval & Role Provisioning (Preserved)
1. **Overflow-Safe Snapshot & Principal+Charges Arithmetic:** Replaced `BIGINT` sums in Category A & B classification SQL with arbitrary-precision `NUMERIC` arithmetic (`principal_kobo::NUMERIC + total_charges_kobo::NUMERIC = gross_amount_kobo::NUMERIC` and `snap_principal_kobo::NUMERIC + snap_charges_kobo::NUMERIC = snap_gross_kobo::NUMERIC`). Individually valid 64-bit integers whose sum overflows `BIGINT` evaluate cleanly in `NUMERIC` without SQLSTATE `22003` errors and classify deterministically into **Category C**.
2. **Append-Only Refund Tranche & Provider-Operation Audit Schema:** Extended append-only `payment_refund_events` with explicit `tranche_key`, `tranche_amount_kobo`, `provider_refund_ref`, `operation_idempotency_key`, and structured tranche lifecycle `event_type` values (`tranche_submitted`, `tranche_retried`, `tranche_confirmed`, `tranche_failed`). Added global partial uniqueness on confirmed provider refund references (`WHERE event_type = 'tranche_confirmed'`) and per-case `(refund_case_id, operation_idempotency_key)` uniqueness, reconciling `cumulative_refunded_kobo` deterministically from `'tranche_confirmed'` rows while blocking tranche writes on closed terminal cases.
3. **Accurate Payment-Wide Refund Exposure Cap:** Fixed payment-wide cap math to exclude unrefunded amounts on `'resolved_no_refund'` closures:
   $$\text{exposure\_kobo} = \sum_{\text{terminal cases}} \text{cumulative\_refunded\_kobo} + \sum_{\text{active cases}} \text{refund\_amount\_kobo} \le \text{ROUND}(\text{amount\_paid} \times 100)$$
   ensuring prior no-refund closures never block legitimate later provider disputes while preserving strict gross-payment protection against duplicate refunds.
4. **Target-Exclusive & Idempotent Approval Capacity (`UpdatePaymentStatus`):** Explicitly defined idempotent replay (`target.approval_status == decision` returns `200 OK` without re-counting target against remaining capacity or emitting a duplicate receipt) and computed `otherApprovedKobo` strictly over `p.id <> target.id` so a valid approved payment never falsely blocks itself as over-capacity.
5. **Exact Runtime Role Provisioning & Deployment Sequence (Zero Hardcoded Production Role Names):** Replaced placeholder role wording with an exact separation between Migration Identity and restricted Runtime Identity (`NOSUPERUSER`, `NOBYPASSRLS`, non-owner), dynamic `current_setting('app.runtime_db_role', TRUE)` policy/grant binding inside Migration `040` without assuming a role exists, pre/post verification queries, and separate authorized production connection switchover.

### v1.4 Security, Classification & Migration Corrections (Preserved)
1. **Safe Replacement Strategy for Migration `039` Indexes:** Replaced naive `CREATE INDEX IF NOT EXISTS` wording for `idx_payments_active_init_scope` and `idx_payments_scope_init_state` ([039_payment_initialization_lifecycle.sql](file:///home/student/Richsteve-website/backend/migrations/039_payment_initialization_lifecycle.sql#L38-L53)) with explicit `DROP INDEX IF EXISTS` + transactional rebuild inside Migration `040` using `LOWER(BTRIM(fee_type))` and `'manual_review_required'`, guaranteeing atomic uniqueness preservation and full rollback on failure while leaving Migrations `038` and `039` untouched.
2. **Complete Classification of ALL Successful Payments (`payment_status = 'success'`):** Extended Migration `040` backfill beyond `'approved'` rows to classify every `'success'` row (`approved`, `pending`, `rejected`, `NULL`, or inconsistent `approval_status`) using distinct post-allocation vs. awaiting-approval statuses so zero successful payments remain `'unallocated'` and unapproved/rejected rows never receive `allocated_principal_kobo > 0`.
3. **Split-Settlement Principal Semantics Verified & Constrained:** Verified from [038_payment_charging_engine.sql](file:///home/student/Richsteve-website/backend/migrations/038_payment_charging_engine.sql#L81-L82), [charging_service.go](file:///home/student/Richsteve-website/backend/services/charging_service.go#L214-L234), [payment.go](file:///home/student/Richsteve-website/backend/handlers/payment.go#L810-L818), and [payment_lifecycle.go](file:///home/student/Richsteve-website/backend/handlers/payment_lifecycle.go#L379-L388) that `main_account_share_kobo` is the school's expected settlement destination share (populated from `TransactionChargeKobo == principalKobo` only when written alongside `calculation_snapshot`), with no DB constraint guaranteeing principal equality independently. Accordingly, `payment_settlements` alone without a valid `calculation_snapshot` is insufficient for Category B reconstruction and routes to **Category C**; Category B requires an authoritative snapshot and corroborating settlement equality when `payment_settlements` exists.
4. **Strengthened Category A/B Invariants & Overflow-Safe JSON Parsing:** Enforced full equality (`gross_amount_kobo = principal_kobo + total_charges_kobo = ROUND(amount_paid * 100)::BIGINT`, `principal_kobo > 0`, `total_charges_kobo >= 0`, exact snapshot & settlement parity), eliminated `NULLIF(..., 0)` substitution on snapshot `gross_payable_kobo`, and added an exception-guarded `try_extract_nonneg_bigint(JSONB, TEXT)` SQL helper so non-numeric, fractional, negative, or out-of-`BIGINT`-range JSON values safely classify into **Category C** without aborting SQL queries.
5. **Allow-Listed Approval Eligibility in `UpdatePaymentStatus`:** Replaced negative `!= 'manual_reconciliation_required'` checks with strict positive allow-listing requiring `'verified_awaiting_approval'` / `'reconstructed_awaiting_approval'` (or `'allocated_verified'` / `'reconstructed_verified'` for idempotent/consistent rows), positive validated principal, non-NULL session/term, Category A/B invariants, and post-lock scope parity with the `Tier 1` advisory lock.
6. **Exact RLS Policies, Operational Role Prerequisite & Non-Privileged Verification Test:** Specified exact per-command RLS policies on `payment_refund_cases` and `payment_refund_events`, documented least-privilege role provisioning as an external operational prerequisite (no assumed `app_runtime` role auto-created), and added an integration test connecting as an actual `NOSUPERUSER`/`NOBYPASSRLS` non-owner role.
7. **Complete Refund-Case Lifetime, Multi-Operation & Dispute Representation:** Refined one-active-case-per-payment via partial unique index (`WHERE status NOT IN ('refund_confirmed', 'resolved_no_refund')`), cumulative tranche tracking via `cumulative_refunded_kobo` + payout events before closure, sequential `provider_dispute` case creation after terminal closure without reopening terminal states, cumulative payment-level cap (`<= ROUND(amount_paid * 100)::BIGINT`), and explicit Category A/B vs. Category C amount invariants.

### v1.3 Financial Integrity & Migration Corrections (Preserved)
1. **Historical Principal Accounting Corrected (Zero Blind Gross Fallback):** Investigation of `001_core_tables.sql`, `payment.go` (`PaymentChargePercent`), and `038_payment_charging_engine.sql` confirms that `amount_paid` has always stored gross customer outlay (base fee + any school surcharge) and that Migration `038` copied `amount_paid * 100` into `principal_kobo` for pre-038 rows (`config_version = 'legacy'`, `calculation_snapshot IS NULL`) without recording historic surcharge rates. Replaced v1.2's unconditional `COALESCE(NULLIF(principal_kobo, 0), ROUND(amount_paid * 100)::BIGINT)` with a strict three-category model (**Category A**: verified post-038 non-legacy principal; **Category B**: deterministically reconstructable from `calculation_snapshot` or split `payment_settlements`; **Category C**: unknown/unreconstructable legacy principal routed to `manual_reconciliation_required` with `allocated_principal_kobo = 0`, never auto-allocating gross as principal).
2. **Complete `payment_refund_events` Schema & Database Security Specification:** Fully specified all columns, `CHECK`/`NOT NULL`/FK constraints, allowed `event_type` values, table ownership, least-privilege runtime role grants vs. `PUBLIC`/`anon`/`authenticated` revocations, RLS enablement, immutable `BEFORE UPDATE OR DELETE` trigger, privileged-operator auditability, unauthorized tamper detection, and the explicit acknowledgment that superusers/table owners can bypass triggers and RLS.
3. **Precise Fee-Type Normalization Contract (Option A — Restricted ASCII Identifiers):** Selected **Option A** over collation-dependent Unicode lowercasing. Restricts `fee_type` identifiers to ASCII `[A-Za-z0-9]` plus single internal spaces/hyphens/dots/underscores (`^[A-Za-z0-9](?:[A-Za-z0-9._-]| [A-Za-z0-9._-])*$` / max 100 chars) after trim, guaranteeing exact mathematical equivalence between Go `strings.ToLower` and PostgreSQL `LOWER(BTRIM(...))` independent of database locale or ICU collation while preserving the admin's trimmed display label (`"School Fees"`, `"Tuition"`).
4. **Separated Payment Row Locking from SQL Aggregation:** Removed invalid SQL pairing of `SUM(...)` with `FOR UPDATE`. Specified deterministic two-step locking inside open transactions: (a) select & lock qualifying `payments` rows with `ORDER BY id ASC FOR UPDATE` (under `Tier 1 -> Tier 2 -> Tier 3`), then (b) aggregate principal and pending totals in Go from the locked slice (or in a separate TX-scoped calculation) while keeping the TX open through calculation and row write.
5. **Complete Refund Idempotency & Auditable State Machine:** Replaced single-`UNIQUE(payment_id)` reliance with explicit transactional `INSERT ... ON CONFLICT (payment_id) DO NOTHING` + `SELECT ... FOR UPDATE` case retrieval, per-case `pg_advisory_xact_lock` / row-locked state transitions, explicit state-transition matrix distinguishing `excess_identified`, `manual_review_required`, `refund_requested`, `refund_processing`, `refund_confirmed`, `disputed` (explicitly non-terminal intermediate state), and `resolved_no_refund`, and clean synchronization with `payment_settlements.settlement_status`. Actual refund execution remains external.
6. **Migration 040 Execution & Idempotency Model Specified:** Grounded directly in `backend/database/migrate.go` (`schema_migrations`, SHA-256 checksums, `15s lock_timeout`, `pg_advisory_xact_lock(migrationLockID)` transactional DDL): execute-once migration governance paired with individually idempotent DDL and independently idempotent Category A/B/C backfill rules.

---

## 1. All Identified Defects

### 1.1 Confirmed Defects

| ID | Category | Severity | Summary & Current Source Location |
|---|---|---|---|
| **DEF-01** | Authoritative Calculation | **HIGH** | **Unprotected pre-lock balance & charge calculation:** `InitializePayment` (`payment.go:581-646`) calculates balances and charges before TX1 advisory locking; `prepareInitOrVerifyClaim` (`payment_lifecycle.go:181-209`) never recomputes `calcRes` when `alreadyPaid` changes inside lock. |
| **DEF-02** | Lease Ownership & HTTP Timeouts | **HIGH** | **Unfenced lease release & undersized verify lease:** Double HTTP `VerifyTransaction` (`payment_lifecycle.go:417, 437`, up to `30s`) exceeds `20s` claim (`payment.go:304`), and `releaseVerifyClaim` (`payment_lifecycle.go:491-503`) is unfenced. |
| **DEF-03** | Historical Principal & Approval Allocation | **HIGH** | **Blind gross-to-principal conflation & unverified historical fallback:** `038_payment_charging_engine.sql:18-24, 52-60` copied `ROUND(amount_paid * 100)` into `principal_kobo` with `config_version = 'legacy'` and `total_charges_kobo = 0` even though `amount_paid` historically represented gross (`payment.go:116-160`). Treating `amount_paid` as principal risks crediting processing/surcharge amounts as school fees when breakdown evidence is absent. |
| **DEF-04** | Fee-Type Normalization | **HIGH** | **Go vs. PostgreSQL `fee_type` & canonical storage divergence:** `InitializePayment` (`payment.go:585`) matches `LOWER(fs.fee_type)` yet writes un-canonicalized user input; `FeeService` (`fee_service.go:205`) & `GetOutstandingFees` (`payment.go:389, 409`) match case-sensitively; `039` uses raw `LOWER(fee_type)` without `BTRIM` or Unicode/collation restriction. |
| **DEF-05** | Checkout Replacement Safety | **HIGH** | **Unsafe replacement on `abandoned` and `ReferenceNotFound`:** `verifyAndResolveExistingAttempt` (`payment_lifecycle.go:419-424, 466-475`) allows replacing checkouts that Paystack cannot void server-side. |
| **DEF-06** | Overpayment, Legacy Approval & Refunds | **HIGH** | **No approval-time principal capacity limit, legacy `NULL` guard, scope revalidation, or idempotent refund lifecycle:** `UpdatePaymentStatus` (`payment.go:1446-1460`) checks only `payment_status = 'success' AND approval_status IS DISTINCT FROM $1`, lacks `pay_init` lock, lacks refund/dispute case management. |
| **DEF-07** | Fee Structure Mutation Safety | **HIGH** | **Uncoordinated `fee_structures` mutations:** `CreateFeeStructure` (`fee_structure.go:159`) permits case duplicates; `DeleteFeeStructure` (`line 192`) deletes referenced structures across payment states; `UpdateFeeStructure` does not exist. |
| **DEF-08** | Idempotency & Recovery Atomicity | **MEDIUM** | **Config/mode mismatch self-conflict & unchecked `RowsAffected()`:** `prepareInitOrVerifyClaim` (`payment_lifecycle.go:238-258`) destroys `'ready'` before failing `409`; `transitionUnpaidAttempt` (`line 539-571`) ignores `RowsAffected() == 0`. |

### 1.2 Potential Defects, Existing Protections & Operational Prerequisites
- **POT-01 [Potential defect — LOW]:** Same-key fast replay precedes `idem.leaseActive` check (`payment_lifecycle.go:247-253`).
- **EXP-01..03 [Existing protections preserved]:** TX1 `pg_advisory_xact_lock`, `'initializing'` lease + partial unique index `039`, conditional `persistReadyCheckout`/`handlePaystackInitError`, HMAC-SHA512 webhook check, kobo/NGN verification, `033` append-only approval history.
- **OPS-01 [Operational prerequisite]:** Sequential `-migrate` before booting new binaries (`database/migrate.go:356-375`), external DB-admin provisioning of a separate `NOSUPERUSER`, `NOBYPASSRLS`, non-table-owner runtime database role and explicit DSN switchover (production credentials/role creation are separate authorized operations), and Category C historical reconciliation review.

---

## 2. Historical Principal Accounting Investigation & Policy

### 2.1 Evidence Established from Code & Historical Schema
1. **`amount_paid` has always represented gross customer payment:** `001_core_tables.sql:84` defined only `amount_paid NUMERIC(12,2) NOT NULL CHECK (amount_paid > 0)`. `payment.go:116-160` (`PaymentChargePercent`, currently `0.0`) explicitly specifies: *"Once this is non-zero the charge is computed on the SERVER, added exactly once, stored on the payment row as the amount the family is paying [`amount_paid`], and included in the single amount sent to Paystack."*
2. **Migration `038` introduced reliable breakdown columns for post-038 rows, but conflated legacy rows:**
   - Post-038 rows written when `migration038Active == true` (`payment.go:800`, `payment_lifecycle.go:349`, `charging_service.go:24-44`) record exact `principal_kobo`, `total_charges_kobo`, `gross_amount_kobo`, non-`'legacy'` `config_version`, immutable `calculation_snapshot` (JSONB), and paired `payment_settlements` (`main_account_share_kobo`, `subaccount_share_kobo`, `split_enabled`).
   - Conversely, Migration `038:18-24` unconditionally set `principal_kobo = ROUND(amount_paid * 100)::BIGINT, total_charges_kobo = 0, config_version = 'legacy'` for all pre-038 rows (`calculation_snapshot IS NULL`), and `trg_payments_sync_kobo` (`038:49-69`) copies `amount_paid * 100` into `principal_kobo` whenever `principal_kobo IS NULL OR principal_kobo = 0` or on pre-038 fallback inserts (`payment.go:825`).
- **Conclusion:**
  1. Historical `config_version = 'legacy'` rows lacking valid `calculation_snapshot` **do not record whether a historical surcharge (`PaymentChargePercent > 0`) was included in `amount_paid`**. `amount_paid` must **never** be used blindly as a principal fallback.
  2. **Split-Settlement Semantics Verified ([038_payment_charging_engine.sql](file:///home/student/Richsteve-website/backend/migrations/038_payment_charging_engine.sql#L81-L82), [charging_service.go](file:///home/student/Richsteve-website/backend/services/charging_service.go#L214-L234), [payment.go](file:///home/student/Richsteve-website/backend/handlers/payment.go#L810-L818,L1192-L1219), [payment_lifecycle.go](file:///home/student/Richsteve-website/backend/handlers/payment_lifecycle.go#L379-L388)):**
     - `payment_settlements.main_account_share_kobo` is defined in schema comments as the *school expected settlement* destination share, and `actual_main_settled_kobo` is the net cash settled after any school-borne gateway fee (`mainShare - actualFee`).
     - In current runtime Go code, `charging_service.go:219` assigns `TransactionChargeKobo = principalKobo` (which `payment.go:816` and `payment_lifecycle.go:385` copy into `main_account_share_kobo`), and every such insert writes `payments.calculation_snapshot` in the **same transaction**.
     - However, **no database constraint binds `main_account_share_kobo` to `fee_structures.amount` or principal independently**. If `calculation_snapshot` is absent or corrupted, `payment_settlements` alone cannot prove whether `main_account_share_kobo` represents pure fee principal vs. a custom/fee-adjusted settlement destination share.
     - **Rule:** Settlement records **without** a valid `calculation_snapshot` NEVER reconstruct Category B principal automatically and route strictly to **Category C**. Category B uses an authoritative `calculation_snapshot` as primary proof AND enforces exact parity with `payment_settlements` whenever a settlement row exists.

### 2.2 Strict Three-Category & Complete Status Classification Policy

**Scope of Classification:** Every row in `payments` with `payment_status = 'success'` (whether `'approved'`, `'pending'`, `'rejected'`, `NULL`, or inconsistent `approval_status`) MUST receive an explicit non-`'unallocated'` `principal_allocation_status` in Migration `040`. Unapproved (`'pending'`, `NULL`, inconsistent) and `'rejected'` rows NEVER receive `allocated_principal_kobo > 0`.

| Category / Approval State | Strict Identifying Criteria in Database | Migration `040` / Runtime Assignment | Audit & Capacity Rule |
|---|---|---|---|
| **Category A — Verified (`approved` or `pending`)** | `config_version IS NOT NULL AND config_version <> 'legacy'` AND `principal_kobo > 0` AND `total_charges_kobo IS NOT NULL AND total_charges_kobo >= 0` AND `principal_kobo::NUMERIC + total_charges_kobo::NUMERIC = gross_amount_kobo::NUMERIC` AND `gross_amount_kobo::NUMERIC = ROUND(amount_paid * 100)` AND *(if `calculation_snapshot IS NOT NULL`, safe snapshot fields match `principal_kobo`, `total_charges_kobo`, `gross_amount_kobo` exactly)* AND *(if `payment_settlements` row exists, `ps.main_account_share_kobo = principal_kobo AND ps.subaccount_share_kobo = total_charges_kobo`)* | **If `approval_status = 'approved'`:** `allocated_principal_kobo = principal_kobo`, `principal_allocation_status = 'allocated_verified'`. **If `approval_status = 'pending'`:** `allocated_principal_kobo = 0`, `principal_allocation_status = 'verified_awaiting_approval'`. | Approved rows count toward verified principal capacity; awaiting-approval rows are **eligible** for `UpdatePaymentStatus` approval. |
| **Category B — Reconstructable from Snapshot (`approved` or `pending`)** | Not Category A, **AND** `calculation_snapshot IS NOT NULL` (`jsonb_typeof(calculation_snapshot) = 'object'`), **AND** overflow-safe extraction yields exact JSON numbers (zero strings/floats): `snap_principal_kobo > 0`, `snap_total_charges_kobo >= 0`, `snap_gross_payable_kobo > 0`, **overflow-safe `NUMERIC` parity:** `snap_principal_kobo::NUMERIC + snap_total_charges_kobo::NUMERIC = snap_gross_payable_kobo::NUMERIC = ROUND(amount_paid * 100)`, **AND** *(if `payment_settlements` row exists, `ps.main_account_share_kobo = snap_principal_kobo AND ps.subaccount_share_kobo = snap_total_charges_kobo`)*. *(Settlement-only without snapshot is NEVER Category B.)* | Atomically repair `principal_kobo = snap_principal_kobo`, `total_charges_kobo = snap_total_charges_kobo`, `gross_amount_kobo = snap_gross_payable_kobo` (without altering `amount_paid`). **If `approval_status = 'approved'`:** `allocated_principal_kobo = snap_principal_kobo`, `principal_allocation_status = 'reconstructed_verified'`. **If `approval_status = 'pending'`:** `allocated_principal_kobo = 0`, `principal_allocation_status = 'reconstructed_awaiting_approval'`. | Approved rows count toward verified principal capacity; awaiting-approval rows become `'reconstructed_verified'` upon `UpdatePaymentStatus` approval. |
| **Rejected Success (`approval_status = 'rejected'`)** | `payment_status = 'success' AND approval_status = 'rejected'` (any `config_version`) | `allocated_principal_kobo = 0`, `principal_allocation_status = 'rejected_no_allocation'`. | Never allocates principal capacity; blocked from approval unless overturned cleanly via Category A/B-verified audit. |
| **Category C — Unreconstructable, Malformed, or `NULL`/Inconsistent Approval** | Any remaining `payment_status = 'success'` row failing Category A & B invariants (legacy without snapshot, settlement-only without snapshot, malformed/out-of-range JSON snapshot, snapshot/settlement mismatch), **OR** `approval_status IS NULL OR approval_status NOT IN ('approved', 'pending', 'rejected')` | `allocated_principal_kobo = 0`, `principal_allocation_status = 'manual_reconciliation_required'`, `manual_review_reason` populated (`'legacy_gross_without_principal_breakdown'` or `'inconsistent_approval_metadata'`). **NEVER allocate `ROUND(amount_paid * 100)`.** | **Excluded from automated verified capacity & blocked from automated `UpdatePaymentStatus` approval (`409 Conflict`)** until externally reconciled into Category B/A. On confirmed rejection/duplicate refund, refund basis is `ROUND(amount_paid * 100)::BIGINT` with `principal_refund_kobo = 0, charges_refund_kobo = 0`. |

> **Impact Note on `InitializePayment` & `UpdateFeeStructure` when Category C Approved Rows Exist:** If a student/scope still holds any Category C approved payment (`approval_status = 'approved' AND principal_allocation_status = 'manual_reconciliation_required'`), `InitializePayment`, `UpdatePaymentStatus`, and `UpdateFeeStructure` (fee reduction) must **refuse automated allocation/reduction (`409 Conflict`: unresolved historical principal reconciliation on scope)** rather than guessing either `0` (which would re-bill an already-paid student!) or `amount_paid` (which would allocate unverified gross!).

---

## 3. Precise Fee-Type Normalization Contract (Option A Selected)

### 3.1 Selection Rationale: Why Option A (Restricted ASCII Identifiers) Is Chosen Over Option B
- **Option B risk:** Database-authoritative collation normalization depends on cluster/database `LC_CTYPE` / ICU version and does not guarantee exact parity with Go `strings.ToLower` for Unicode edge cases (e.g., Turkish dotted `İ`, `ß`, NFC/NFD combining accents, or Unicode non-breaking spaces vs. PostgreSQL `BTRIM`'s ASCII-space-only `0x20`). Moreover, because `InitializePayment` and `UpdatePaymentStatus` compute the `Tier 1` `pg_advisory_xact_lock` key in Go *before* querying `Tier 3 fee_structures` (to guarantee deadlock freedom), any Go/DB normalization divergence would split advisory lock keys across instances.
- **Why Option A is safer:** Existing school fee types (`"School Fees"`, `"Tuition"`, `"PTA Levy"`, `"Graduation Levy"`, etc.) are clean English ASCII names. Restricting `fee_type` identifiers to a constrained ASCII subset eliminates **every** Unicode and locale/collation discrepancy cleanly at the boundary while preserving the exact admin display label.

### 3.2 Exact Canonical Normalization Contract
1. **Allowed Character & Whitespace Contract (`helpers.NormalizeFeeType` + DB `CHECK`):**
   - Collapse/trim rule: Input is rejected if it contains control characters, tabs, newlines, non-ASCII characters (`byte > 0x7F`), or consecutive spaces (`"  "`). Leading and trailing ASCII spaces (`0x20`) are trimmed (`strings.TrimSpace` on verified ASCII-only input == PostgreSQL `BTRIM`).
   - Regex contract (identical in Go & PostgreSQL `~`):
     `^[A-Za-z0-9](?:[A-Za-z0-9._-]| [A-Za-z0-9._-])*$` with byte length `1..100` (cannot start/end with space, no consecutive spaces, restricted strictly to ASCII `A-Za-z0-9 . _ -`).
2. **Comparison Key (`helpers.FeeTypeScopeKey`):**
   - In Go: `strings.ToLower(normalized)` (operates strictly on ASCII `A-Z -> a-z`).
   - In PostgreSQL: `LOWER(BTRIM(fee_type))` (mathematically identical to Go across all PostgreSQL locales/collations for the restricted ASCII alphabet).
3. **Propagation Across All Components:**
   - **Display storage:** `fee_structures.fee_type` stores the validated trimmed display label (`"School Fees"`). Every `payments` row created by `InitializePayment` copies `fs.fee_type` verbatim.
   - **Advisory lock key:** `pay_init:<studentID>:<sessionID>:<termID>:<helpers.FeeTypeScopeKey(feeType)>`.
   - **Fee structure lookup & uniqueness:** `idx_fee_structures_unique_normalized` on `(class_id, session_id, term_id, LOWER(BTRIM(fee_type)))`, plus `CHECK` constraint `chk_fee_structures_fee_type_ascii` on `fee_structures.fee_type` (`ADD CONSTRAINT ... NOT VALID` validated after pre-check cleanup). Historical `payments` rows are **not** constrained by an inline `CHECK` so legacy records cannot block Migration `040`; instead, every runtime handler (`InitializePayment`, `CreateFeeStructure`, `UpdateFeeStructure`, `UpdatePaymentStatus`, `GetOutstandingFees`, `FeeService`) rejects non-Option-A input at the API boundary.
   - **Idempotency comparison:** Compares `helpers.FeeTypeScopeKey(idem.feeType) == helpers.FeeTypeScopeKey(p.feeType)`.
   - **Balance, capacity & `OutstandingForStudent`:** `InitializePayment`, `GetOutstandingFees`, `UpdatePaymentStatus`, `FeeStructureHandler`, and `services.OutstandingForStudent` ALL match `LOWER(BTRIM(...))` (`backend/services/fee_balance_db_test.go` `TestFeeTypeMatchingIsExact` must be updated intentionally alongside Stage 2 to enforce this single contract).
   - **Migration 040 indexes:** `idx_payments_active_init_scope` and `idx_payments_scope_init_state` index `LOWER(BTRIM(fee_type))`.

---

## 4. Complete Database Schema, Refund Audit Security & Backfill (`Migration 040`)

Migrations `038` and `039` remain **unmodified**. All additions live in **`backend/migrations/040_payment_lease_fencing_and_refund_states.sql`**:

### 4.1 Complete `payments`, Index Replacement & `payment_refund_*` Schemas

1. **`payments` additions & backfill constraints:**
   - `init_lease_token VARCHAR(64)` (nullable)
   - `allocated_principal_kobo BIGINT NOT NULL DEFAULT 0`
   - `excess_amount_kobo BIGINT NOT NULL DEFAULT 0`
   - `principal_allocation_status VARCHAR(40) NOT NULL DEFAULT 'unallocated'` (`CHECK IN ('unallocated', 'verified_awaiting_approval', 'reconstructed_awaiting_approval', 'allocated_verified', 'reconstructed_verified', 'manual_reconciliation_required', 'rejected_no_allocation')`)
   - `manual_review_reason TEXT`
   - `chk_payments_init_state`: drop existing constraint (`ALTER TABLE payments DROP CONSTRAINT IF EXISTS chk_payments_init_state`) and recreate `CHECK (init_state IS NULL OR init_state IN ('initializing', 'ready', 'init_failed', 'init_uncertain', 'superseded', 'manual_review_required'))`.
   - `chk_payments_alloc_non_negative`: `CHECK (allocated_principal_kobo >= 0 AND excess_amount_kobo >= 0)`.
   - **Safe Replacement of Migration `039` Indexes (Must NOT rely on `CREATE INDEX IF NOT EXISTS`):**
     Migration `039` ([039_payment_initialization_lifecycle.sql](file:///home/student/Richsteve-website/backend/migrations/039_payment_initialization_lifecycle.sql#L38-L53)) created `idx_payments_active_init_scope` and `idx_payments_scope_init_state` with `LOWER(fee_type)` and without `'manual_review_required'`. Because PostgreSQL `CREATE [UNIQUE] INDEX IF NOT EXISTS` silently keeps an existing definition unchanged, Migration `040` MUST execute inside its single PostgreSQL migration transaction (`pg_advisory_xact_lock(8265104472301)`, `SET LOCAL lock_timeout = '15s'`):
     1. `DROP INDEX IF EXISTS idx_payments_active_init_scope;`
     2. `DROP INDEX IF EXISTS idx_payments_scope_init_state;`
     3. Immediately execute:
        ```sql
        CREATE UNIQUE INDEX idx_payments_active_init_scope
            ON payments (student_id, academic_session_id, term_id, LOWER(BTRIM(fee_type)))
            WHERE init_state IN ('initializing', 'ready', 'init_uncertain', 'manual_review_required')
              AND payment_status IN ('pending', 'abandoned')
              AND academic_session_id IS NOT NULL
              AND term_id IS NOT NULL;

        CREATE INDEX idx_payments_scope_init_state
            ON payments (student_id, academic_session_id, term_id, LOWER(BTRIM(fee_type)), id DESC);
        ```
        *(Note: `idx_payments_student_idempotency_key` from `039` is unchanged; `idx_fee_structures_unique_normalized` is created on `(class_id, session_id, term_id, LOWER(BTRIM(fee_type)))` + `chk_fee_structures_fee_type_ascii` `NOT VALID`.)*
     4. **Uniqueness Preservation & Atomic Rollback:** Running both `DROP INDEX` and `CREATE UNIQUE INDEX` (non-`CONCURRENTLY`, valid inside PostgreSQL TX) acquires `ACCESS EXCLUSIVE` on `payments` inside the single migration TX—zero concurrent inserts can slip between drop and create, and any duplicate-key or lock-timeout failure rolls back the entire transaction cleanly, restoring the exact `039` indexes and leaving `schema_migrations` unmodified. Migrations `038` and `039` remain untouched.

2. **`payment_refund_cases` schema:**
   - `id BIGSERIAL PRIMARY KEY`
   - `payment_id BIGINT NOT NULL REFERENCES payments(id) ON DELETE RESTRICT`
   - `case_sequence INTEGER NOT NULL CHECK (case_sequence > 0)` *(no `DEFAULT 1`; computed deterministically under `payments FOR UPDATE` lock)*
   - `payment_reference VARCHAR(100) NOT NULL`
   - `case_type VARCHAR(30) NOT NULL CHECK (case_type IN ('duplicate_payment', 'excess_overpayment', 'rejected_settled_payment', 'provider_dispute'))`
   - `status VARCHAR(30) NOT NULL CHECK (status IN ('excess_identified', 'manual_review_required', 'refund_requested', 'refund_processing', 'refund_confirmed', 'disputed', 'resolved_no_refund'))`
   - `refund_amount_kobo BIGINT NOT NULL CHECK (refund_amount_kobo > 0)`
   - `cumulative_refunded_kobo BIGINT NOT NULL DEFAULT 0 CHECK (cumulative_refunded_kobo >= 0 AND cumulative_refunded_kobo <= refund_amount_kobo)`
   - `principal_refund_kobo BIGINT NOT NULL DEFAULT 0 CHECK (principal_refund_kobo >= 0)`
   - `charges_refund_kobo BIGINT NOT NULL DEFAULT 0 CHECK (charges_refund_kobo >= 0)`
   - `chk_payment_refund_cases_split_math`: `CHECK ((principal_refund_kobo::NUMERIC + charges_refund_kobo::NUMERIC = refund_amount_kobo::NUMERIC) OR (principal_refund_kobo = 0 AND charges_refund_kobo = 0))` *(overflow-safe `NUMERIC` CHECK; Verified Category A/B enforces exact split sum in Go/SQL; Category C allows `0 + 0` with `0 < refund_amount_kobo <= ROUND(amount_paid * 100)::BIGINT`)*
   - `provider_refund_ref VARCHAR(120)`
   - `reason TEXT NOT NULL DEFAULT ''`
   - `created_by VARCHAR(128) NOT NULL`, `updated_by VARCHAR(128) NOT NULL DEFAULT ''`
   - `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
   - **Concurrency Uniqueness (One Active Case Per Payment):**
     - `CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_refund_cases_active_payment ON payment_refund_cases (payment_id) WHERE status NOT IN ('refund_confirmed', 'resolved_no_refund');`
     - `CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_refund_cases_payment_seq ON payment_refund_cases (payment_id, case_sequence);`
   - **DB-Enforced Initial Status, Transition Matrix & Protected-Field Trigger (`trg_payment_refund_cases_protect`):** `BEFORE INSERT OR UPDATE ON payment_refund_cases FOR EACH ROW`:
     - **`ON INSERT`:** Rejects any `NEW.cumulative_refunded_kobo <> 0`; enforces valid initial status by `case_type`:
       - `'duplicate_payment'` / `'excess_overpayment'` $\to$ `NEW.status IN ('excess_identified', 'manual_review_required')`
       - `'rejected_settled_payment'` $\to$ `NEW.status = 'manual_review_required'`
       - `'provider_dispute'` $\to$ `NEW.status IN ('disputed', 'manual_review_required')`
       *(blocks direct creation in `'refund_requested'`, `'refund_processing'`, `'refund_confirmed'`, or `'resolved_no_refund'`.)*
     - **`ON UPDATE`:**
       1. Rejects ANY change to `id`, `payment_id`, `case_sequence`, `payment_reference`, `case_type`, `refund_amount_kobo`, `principal_refund_kobo`, `charges_refund_kobo`, `created_by`, or `created_at`.
       2. Rejects ANY mutation when `OLD.status IN ('refund_confirmed', 'resolved_no_refund')`.
       3. When `NEW.status IS DISTINCT FROM OLD.status`: enforces the exact Section 7 permitted edge table (`excess_identified -> {refund_requested, manual_review_required, disputed, resolved_no_refund}`, `manual_review_required -> {refund_requested, disputed, resolved_no_refund}`, `refund_requested -> {refund_processing, refund_confirmed, disputed}`, `refund_processing -> {refund_confirmed, disputed}`, `disputed -> {refund_requested, refund_processing, refund_confirmed, resolved_no_refund}`).
       4. When `NEW.status = 'refund_confirmed'`: requires `NEW.cumulative_refunded_kobo > 0`, `NEW.cumulative_refunded_kobo = OLD.refund_amount_kobo`, AND `EXISTS (SELECT 1 FROM <target_schema>.payment_refund_events e WHERE e.refund_case_id = NEW.id AND e.event_type = 'tranche_confirmed' AND pg_catalog.btrim(pg_catalog.coalesce(e.provider_refund_ref, '')) <> '')` AND confirmed sum `= NEW.cumulative_refunded_kobo`.
       5. When `NEW.cumulative_refunded_kobo IS DISTINCT FROM OLD.cumulative_refunded_kobo`: enforces `NEW.cumulative_refunded_kobo = (SELECT COALESCE(SUM(e.tranche_amount_kobo::NUMERIC), 0)::BIGINT FROM <target_schema>.payment_refund_events e WHERE e.refund_case_id = NEW.id AND e.event_type = 'tranche_confirmed')`.
   - **Controlled Runtime Mutation Entrypoints (`SECURITY DEFINER`, `SET search_path = pg_catalog`, owner-owned, schema-qualified):**
     - `fn_create_refund_case(p_payment_id, p_payment_reference, p_case_type, p_initial_status, p_refund_amount_kobo, p_principal_refund_kobo, p_charges_refund_kobo, p_reason, p_actor, p_actor_role, p_metadata)`: Locks `Tier 4 (<target_schema>.payments FOR UPDATE)`, locks existing `<target_schema>.payment_refund_cases FOR UPDATE`, computes idempotent active-case match or payment-wide `NUMERIC` exposure check, allocates `v_next_seq := COALESCE(MAX(case_sequence), 0) + 1`, inserts case + inserts `'case_created'` audit event atomically.
     - `fn_transition_refund_case(p_case_id, p_expected_from_status, p_to_status, p_provider_refund_ref, p_actor, p_actor_role, p_note, p_metadata)`: Locks `<target_schema>.payment_refund_cases WHERE id = p_case_id FOR UPDATE`, validates `status = p_expected_from_status` and exact Section 7 transition edge + payout proof for `'refund_confirmed'`, updates case `status`/`updated_by`/`updated_at` (trigger validates again), syncs `<target_schema>.payment_settlements` if present, and atomically inserts the matching audit event (`'refund_requested'`, `'refund_processing_started'`, `'dispute_opened'`, `'refund_confirmed'`, `'resolved_no_refund'`) into `<target_schema>.payment_refund_events`!

3. **Complete append-only `payment_refund_events` schema (separated operation identity, multi-retry support & audit-event identity):**
   ```sql
   CREATE TABLE IF NOT EXISTS payment_refund_events (
       id                        BIGSERIAL    PRIMARY KEY,
       refund_case_id            BIGINT       NOT NULL REFERENCES payment_refund_cases(id) ON DELETE RESTRICT,
       event_type                VARCHAR(40)  NOT NULL CHECK (event_type IN (
                                     'case_created',
                                     'duplicate_replayed',
                                     'manual_review_flagged',
                                     'refund_requested',
                                     'refund_processing_started',
                                     'tranche_submitted',
                                     'tranche_retried',
                                     'tranche_confirmed',
                                     'tranche_failed',
                                     'refund_confirmed',
                                     'dispute_opened',
                                     'dispute_updated',
                                     'resolved_no_refund',
                                     'rejected_transition'
                                 )),
       previous_status           VARCHAR(30)  CHECK (previous_status IS NULL OR previous_status IN (
                                     'excess_identified', 'manual_review_required', 'refund_requested',
                                     'refund_processing', 'refund_confirmed', 'disputed', 'resolved_no_refund'
                                 )),
       new_status                VARCHAR(30)  NOT NULL CHECK (new_status IN (
                                     'excess_identified', 'manual_review_required', 'refund_requested',
                                     'refund_processing', 'refund_confirmed', 'disputed', 'resolved_no_refund'
                                 )),
       tranche_key               VARCHAR(80),
       tranche_amount_kobo       BIGINT       CHECK (tranche_amount_kobo IS NULL OR tranche_amount_kobo > 0),
       retry_attempt             INTEGER      CHECK (retry_attempt IS NULL OR retry_attempt > 0),
       provider_refund_ref       VARCHAR(120),
       operation_idempotency_key VARCHAR(128), -- Provider operation identity (shared by 1 submitted + N retried + 1 confirmed/failed)
       event_idempotency_key     VARCHAR(128), -- Required on all tranche/retry events for per-request deduplication
       actor                     VARCHAR(128) NOT NULL CHECK (BTRIM(actor) <> ''),
       actor_role                VARCHAR(30)  NOT NULL DEFAULT 'system',
       note                      TEXT         NOT NULL DEFAULT '',
       metadata                  JSONB        NOT NULL DEFAULT '{}'::jsonb,
       created_at                TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
       CONSTRAINT chk_refund_events_tranche_fields CHECK (
           (event_type IN ('tranche_submitted', 'tranche_retried', 'tranche_confirmed', 'tranche_failed')
               AND tranche_key IS NOT NULL AND BTRIM(tranche_key) <> ''
               AND tranche_amount_kobo IS NOT NULL AND tranche_amount_kobo > 0
               AND operation_idempotency_key IS NOT NULL AND BTRIM(operation_idempotency_key) <> ''
               AND event_idempotency_key IS NOT NULL AND BTRIM(event_idempotency_key) <> ''
               AND ((event_type = 'tranche_retried' AND retry_attempt IS NOT NULL)
                    OR (event_type <> 'tranche_retried' AND retry_attempt IS NULL)))
           OR (event_type NOT IN ('tranche_submitted', 'tranche_retried', 'tranche_confirmed', 'tranche_failed')
               AND tranche_key IS NULL
               AND tranche_amount_kobo IS NULL
               AND retry_attempt IS NULL
               AND operation_idempotency_key IS NULL)
       ),
       CONSTRAINT chk_refund_events_confirmed_ref CHECK (
           event_type <> 'tranche_confirmed' OR (provider_refund_ref IS NOT NULL AND BTRIM(provider_refund_ref) <> '')
       )
   );
   CREATE INDEX IF NOT EXISTS idx_payment_refund_events_case ON payment_refund_events (refund_case_id, id ASC);

   -- Allows strictly one initial submission per operation (multiple tranche_retried rows remain permitted!):
   CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_events_op_submitted_unique
       ON payment_refund_events (refund_case_id, operation_idempotency_key)
       WHERE event_type = 'tranche_submitted' AND operation_idempotency_key IS NOT NULL;

   -- Orders & distinguishes multiple legitimate retries for the same provider operation:
   CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_events_op_retry_attempt
       ON payment_refund_events (refund_case_id, operation_idempotency_key, retry_attempt)
       WHERE event_type = 'tranche_retried' AND operation_idempotency_key IS NOT NULL;

   -- Prevents contradictory or duplicate terminal outcome for one provider operation (never both failed and confirmed):
   CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_events_op_terminal_outcome
       ON payment_refund_events (refund_case_id, operation_idempotency_key)
       WHERE event_type IN ('tranche_confirmed', 'tranche_failed') AND operation_idempotency_key IS NOT NULL;

   -- Deduplicates individual audit events (including repeated delivery of the same retry request):
   CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_events_event_idem
       ON payment_refund_events (refund_case_id, event_idempotency_key)
       WHERE event_idempotency_key IS NOT NULL AND BTRIM(event_idempotency_key) <> '';

   -- Prevents the same Paystack refund reference from being confirmed twice globally:
   CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_events_confirmed_provider_ref
       ON payment_refund_events (provider_refund_ref)
       WHERE event_type = 'tranche_confirmed' AND provider_refund_ref IS NOT NULL;

   -- Prevents confirming the same logical tranche twice within a refund case:
   CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_events_confirmed_tranche_key
       ON payment_refund_events (refund_case_id, tranche_key)
       WHERE event_type = 'tranche_confirmed' AND tranche_key IS NOT NULL;
   ```
   - Trigger `trg_payment_refund_events_immutable`: `BEFORE UPDATE OR DELETE ON payment_refund_events FOR EACH ROW EXECUTE FUNCTION <target_schema>.payment_refund_events_immutable()` (`SET search_path = pg_catalog`, raises exception `'payment_refund_events is append-only'`, mirroring `033_payment_approval_events.sql`).
   - Trigger `trg_payment_refund_events_block_closed_tranches`: `BEFORE INSERT ON payment_refund_events FOR EACH ROW` (`SET search_path = pg_catalog`, schema-qualified references to `<target_schema>.payment_refund_cases` / `payment_refund_events`) when `NEW.event_type IN ('tranche_submitted', 'tranche_retried', 'tranche_confirmed', 'tranche_failed')` executes **`SELECT status, cumulative_refunded_kobo, refund_amount_kobo INTO v_case_status, v_cum_refunded_kobo, v_refund_amount_kobo FROM <target_schema>.payment_refund_cases WHERE id = NEW.refund_case_id FOR UPDATE;`**, verifying `v_case_status NOT IN ('refund_confirmed', 'resolved_no_refund')` (serializing strictly against concurrent case closure), verifying `'tranche_retried'` has an existing `'tranche_submitted'` row and no terminal `'tranche_failed'`/`'tranche_confirmed'` on `operation_idempotency_key`, and for `'tranche_confirmed'` verifying `v_cum_refunded_kobo::NUMERIC + NEW.tranche_amount_kobo::NUMERIC <= v_refund_amount_kobo::NUMERIC`.
   - Trigger `trg_payment_refund_events_reconcile_case`: `AFTER INSERT ON payment_refund_events FOR EACH ROW WHEN (NEW.event_type = 'tranche_confirmed')` executed as owner-owned **`SECURITY DEFINER SET search_path = pg_catalog`** referencing strictly schema-qualified `<target_schema>.payment_refund_cases` and `<target_schema>.payment_refund_events`, recomputing `cumulative_refunded_kobo = (SELECT pg_catalog.coalesce(pg_catalog.sum(e.tranche_amount_kobo::NUMERIC), 0)::BIGINT FROM <target_schema>.payment_refund_events e WHERE e.refund_case_id = NEW.refund_case_id AND e.event_type = 'tranche_confirmed')`. *(Runtime role cannot execute trigger functions directly in SQL and has zero direct `UPDATE` privilege on `payment_refund_cases`.)*

### 4.2 Security Architecture, Effective Privileges & Hardened `SECURITY DEFINER` Procedure

1. **Identity Separation (No Invented Role Names or Credentials):**
   - **Migration / Schema Owner Identity:** Used exclusively during `-migrate` and schema DDL operations. Owns `payment_refund_cases`, `payment_refund_events`, all triggers, `fn_create_refund_case`, and `fn_transition_refund_case`.
   - **Runtime Application Identity:** The PostgreSQL login role configured in runtime `DATABASE_URL` / `DB_USER` ([db.go](file:///home/student/Richsteve-website/backend/database/db.go#L47-L56)). Must satisfy **`rolsuper = FALSE`**, **`rolbypassrls = FALSE`**, **`rolcreatedb = FALSE`**, **`rolcreaterole = FALSE`**, hold **no** direct or indirect membership (`pg_auth_members`) in elevated roles (superuser, `BYPASSRLS`, table/schema owner, `pg_write_all_data`, `pg_read_all_data`, `pg_execute_server_program`), have **zero `CREATE`** privilege on `public` or any migration schema, and **not** own (`pg_class.relowner`) refund tables or functions.
2. **Minimum Privileges & Controlled Mutation Entrypoints for the Runtime Role:**
   - `payment_refund_cases`: **`SELECT` ONLY** (+ zero `INSERT`, zero `UPDATE`, zero `DELETE`, zero `TRUNCATE`, zero `ALTER`; zero usage/update privilege needed on `payment_refund_cases_id_seq`). Case creation & state transitions occur **only** via `EXECUTE` on `fn_create_refund_case` and `fn_transition_refund_case`.
   - `payment_refund_events` + `payment_refund_events_id_seq`: **`SELECT, INSERT`** (+ `USAGE, SELECT` on sequence); **ZERO** `UPDATE`, `DELETE`, `TRUNCATE`, `ALTER`.
   - **Functions (`REVOKE ALL FROM PUBLIC` on ALL functions):**
     - `EXECUTE` **GRANTED** ONLY to the verified runtime role on: `<target_schema>.fn_create_refund_case(...)` and `<target_schema>.fn_transition_refund_case(...)`.
     - `EXECUTE` **REVOKED** from both `PUBLIC` and the runtime role on all trigger/internal functions (`trg_payment_refund_events_reconcile_case`, `trg_payment_refund_cases_protect`, `trg_payment_refund_events_block_closed_tranches`, `payment_refund_events_immutable`, `try_extract_nonneg_bigint`). *(Trigger execution fires through table-owner privilege automatically when runtime inserts `'tranche_confirmed'` into `payment_refund_events`.)*
3. **Migration `040` Unconditional Default-Deny RLS, Schema Hardening & `SECURITY DEFINER` Guard:**
   - **Verified code reality ([migrate.go](file:///home/student/Richsteve-website/backend/database/migrate.go#L258-L347), [main.go](file:///home/student/Richsteve-website/backend/main.go#L27-L73)):** `-migrate` runs `tx.Exec(file.body)` with no `app.runtime_db_role` GUC. Migration `040` therefore unconditionally locks down tables, schemas, and functions:
     ```sql
     REVOKE ALL ON payment_refund_cases, payment_refund_events FROM PUBLIC;
     REVOKE CREATE ON SCHEMA public FROM PUBLIC;
     DO $$
     BEGIN
         IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'anon') THEN
             EXECUTE 'REVOKE ALL ON payment_refund_cases, payment_refund_events FROM anon';
         END IF;
         IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'authenticated') THEN
             EXECUTE 'REVOKE ALL ON payment_refund_cases, payment_refund_events FROM authenticated';
         END IF;
     END $$;

     ALTER TABLE payment_refund_cases ENABLE ROW LEVEL SECURITY;
     ALTER TABLE payment_refund_events ENABLE ROW LEVEL SECURITY;

     REVOKE ALL ON FUNCTION fn_create_refund_case(...) FROM PUBLIC;
     REVOKE ALL ON FUNCTION fn_transition_refund_case(...) FROM PUBLIC;
     REVOKE ALL ON FUNCTION trg_payment_refund_events_reconcile_case() FROM PUBLIC;
     REVOKE ALL ON FUNCTION trg_payment_refund_cases_protect() FROM PUBLIC;
     REVOKE ALL ON FUNCTION trg_payment_refund_events_block_closed_tranches() FROM PUBLIC;
     REVOKE ALL ON FUNCTION payment_refund_events_immutable() FROM PUBLIC;
     ```
     *(Default-deny active immediately upon Migration `040` commit; migration completion alone does **not** grant runtime access.)*
   - **Mandatory External DBA Grant & Policy Binding Procedure (or Parameterized Session Script Executed by DBA / `testdb` Helper):**
     Run by Schema Owner / authorized DBA immediately after Migration `040`:
     ```sql
     DO $$
     DECLARE
         v_role TEXT := NULLIF(BTRIM(current_setting('app.runtime_db_role', TRUE)), '');
         v_super BOOLEAN;
         v_bypass BOOLEAN;
         v_bad_member_count INTEGER;
     BEGIN
         IF v_role IS NULL THEN
             RAISE EXCEPTION 'Target app.runtime_db_role must be explicitly set when applying runtime grants/policies';
         END IF;
         SELECT rolsuper, rolbypassrls INTO v_super, v_bypass FROM pg_roles WHERE rolname = v_role;
         IF NOT FOUND THEN
             RAISE EXCEPTION 'Target runtime role % does not exist', v_role;
         END IF;
         IF v_super OR v_bypass OR v_role = current_user THEN
             RAISE EXCEPTION 'Runtime role % must be NOSUPERUSER, NOBYPASSRLS, and distinct from owner %', v_role, current_user;
         END IF;

         WITH RECURSIVE role_tree AS (
             SELECT m.roleid, m.member FROM pg_auth_members m JOIN pg_roles r ON r.oid = m.member WHERE r.rolname = v_role
             UNION
             SELECT m.roleid, m.member FROM pg_auth_members m JOIN role_tree rt ON m.member = rt.roleid
         )
         SELECT COUNT(*) INTO v_bad_member_count FROM role_tree rt
         JOIN pg_roles pr ON pr.oid = rt.roleid
         WHERE pr.rolsuper OR pr.rolbypassrls OR pr.rolname = current_user
            OR pr.rolname IN ('pg_write_all_data', 'pg_read_all_data', 'pg_execute_server_program');
         IF v_bad_member_count > 0 THEN
             RAISE EXCEPTION 'Runtime role % inherits prohibited elevated role membership', v_role;
         END IF;

         EXECUTE format('REVOKE CREATE ON SCHEMA public FROM %I', v_role);
         EXECUTE format('REVOKE ALL ON payment_refund_cases, payment_refund_events FROM %I', v_role);
         EXECUTE format('REVOKE ALL ON SEQUENCE payment_refund_cases_id_seq, payment_refund_events_id_seq FROM %I', v_role);
         EXECUTE format('GRANT SELECT ON payment_refund_cases TO %I', v_role);
         EXECUTE format('GRANT SELECT, INSERT ON payment_refund_events TO %I', v_role);
         EXECUTE format('GRANT USAGE, SELECT ON SEQUENCE payment_refund_events_id_seq TO %I', v_role);
         EXECUTE format('GRANT EXECUTE ON FUNCTION fn_create_refund_case(...) TO %I', v_role);
         EXECUTE format('GRANT EXECUTE ON FUNCTION fn_transition_refund_case(...) TO %I', v_role);

         EXECUTE 'DROP POLICY IF EXISTS p_refund_cases_backend_select ON payment_refund_cases';
         EXECUTE format('CREATE POLICY p_refund_cases_backend_select ON payment_refund_cases FOR SELECT TO %I USING (TRUE)', v_role);
         EXECUTE 'DROP POLICY IF EXISTS p_refund_events_backend_select ON payment_refund_events';
         EXECUTE format('CREATE POLICY p_refund_events_backend_select ON payment_refund_events FOR SELECT TO %I USING (TRUE)', v_role);
         EXECUTE 'DROP POLICY IF EXISTS p_refund_events_backend_insert ON payment_refund_events';
         EXECUTE format('CREATE POLICY p_refund_events_backend_insert ON payment_refund_events FOR INSERT TO %I WITH CHECK (BTRIM(actor) <> '''')', v_role);
     END $$;
     ```
4. **Authorized Production Provisioning, Effective-Privilege Verification & Switchover Gate:**
   1. **Pre-Migration Check:** Confirm migration identity (`SELECT current_user, rolsuper`). Externally create/verify the restricted runtime role (`NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS`) with **zero** elevated group memberships (`pg_auth_members`).
   2. **Execute Migration `040`:** Run authorized `./school-backend -migrate -confirm-production-migration` as Migration/Owner identity.
   3. **Mandatory External DBA Grant & Policy Bind:** Run the parameterized bind script above (`app.runtime_db_role` set to the provisioned runtime role).
   4. **Mandatory Pre-Switch Effective Privilege & Function Verification Gate (`$1` = runtime role name):**
      ```sql
      -- (1) Direct role flags & recursive inherited memberships:
      SELECT rolname, rolsuper, rolbypassrls, rolcreatedb, rolcreaterole, rolinherit
      FROM pg_roles WHERE rolname = $1; -- rolsuper=f, rolbypassrls=f, rolcreatedb=f, rolcreaterole=f

      WITH RECURSIVE role_tree AS (
          SELECT m.roleid FROM pg_auth_members m JOIN pg_roles r ON r.oid = m.member WHERE r.rolname = $1
          UNION SELECT m.roleid FROM pg_auth_members m JOIN role_tree rt ON m.member = rt.roleid
      )
      SELECT pr.rolname, pr.rolsuper, pr.rolbypassrls
      FROM role_tree rt JOIN pg_roles pr ON pr.oid = rt.roleid; -- Must be empty or contain zero elevated/owner roles

      -- (2) Non-owner isolation, RLS enablement & untrusted-schema CREATE prevention:
      SELECT c.relname, pg_get_userbyid(c.relowner) AS owner, c.relrowsecurity
      FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
      WHERE n.nspname = current_schema() AND c.relname IN ('payment_refund_cases', 'payment_refund_events');
      SELECT has_schema_privilege($1, current_schema(), 'CREATE'); -- Must be FALSE!

      -- (3) Effective table, column & sequence privileges (combines direct + inherited + PUBLIC):
      SELECT
          has_table_privilege($1, 'payment_refund_cases', 'SELECT') AS cases_sel, -- TRUE
          has_table_privilege($1, 'payment_refund_cases', 'INSERT') AS cases_ins, -- FALSE
          has_table_privilege($1, 'payment_refund_cases', 'UPDATE') AS cases_upd, -- FALSE
          has_table_privilege($1, 'payment_refund_cases', 'DELETE') AS cases_del, -- FALSE
          has_table_privilege($1, 'payment_refund_events', 'SELECT') AS ev_sel,   -- TRUE
          has_table_privilege($1, 'payment_refund_events', 'INSERT') AS ev_ins,   -- TRUE
          has_table_privilege($1, 'payment_refund_events', 'UPDATE') AS ev_upd,   -- FALSE
          has_table_privilege($1, 'payment_refund_events', 'DELETE') AS ev_del,   -- FALSE
          has_sequence_privilege($1, 'payment_refund_cases_id_seq', 'USAGE') AS cseq_u, -- FALSE
          has_sequence_privilege($1, 'payment_refund_events_id_seq', 'USAGE') AS eseq_u; -- TRUE

      SELECT attname, has_column_privilege($1, 'payment_refund_cases', attname, 'UPDATE') AS can_upd
      FROM pg_attribute WHERE attrelid = 'payment_refund_cases'::regclass AND attnum > 0 AND NOT attisdropped;
      -- EVERY row must return can_upd = FALSE (including status, payment_id, case_sequence, cumulative_refunded_kobo, created_by)!

      -- (4) SECURITY DEFINER hardening & effective execution privileges:
      SELECT p.proname, pg_get_userbyid(p.proowner) AS fn_owner, p.prosecdef, p.proconfig,
             has_function_privilege('public', p.oid, 'EXECUTE') AS pub_exec,
             has_function_privilege($1, p.oid, 'EXECUTE') AS runtime_exec
      FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
      WHERE n.nspname = current_schema()
        AND p.proname IN ('fn_create_refund_case', 'fn_transition_refund_case',
                          'trg_payment_refund_events_reconcile_case', 'trg_payment_refund_cases_protect',
                          'trg_payment_refund_events_block_closed_tranches', 'payment_refund_events_immutable');
      -- Every fn_owner = table owner (!= $1); proconfig includes 'search_path=pg_catalog';
      -- pub_exec = FALSE for all 6; runtime_exec = TRUE ONLY for fn_create_refund_case & fn_transition_refund_case!
      ```
   5. **Runtime Connection Switch:** Update runtime deployment credentials (`DATABASE_URL` or `DB_USER`/`DB_PASSWORD`) via authorized change control only after all 4 verification checks pass cleanly.
5. **Privilege Bypass Limitation & Transactionality:** Superusers/table owners can bypass triggers/RLS (mitigated by strict role separation + DDL/role-escalation logging). All state transitions and audit event writes commit atomically inside one TX.

### 4.3 Pre/Post Migration Validation, Overflow-Safe Parsing & Complete Backfill

#### Pre-Migration Validation Queries (Run Before Migration 040)
1. **Fee-type ASCII compliance & duplicate check:**
   ```sql
   SELECT id, class_id, session_id, term_id, fee_type
   FROM fee_structures
   WHERE fee_type !~ '^[A-Za-z0-9](?:[A-Za-z0-9._-]| [A-Za-z0-9._-])*$' OR LENGTH(fee_type) > 100;

   SELECT class_id, session_id, term_id, LOWER(BTRIM(fee_type)) AS norm_fee, COUNT(*)
   FROM fee_structures GROUP BY 1, 2, 3, 4 HAVING COUNT(*) > 1;
   ```
2. **Overflow-safe helper & exhaustive pre-check over ALL `payment_status = 'success'` rows:**
   - **Avoid unsafe SQL casts & addition overflow:** Both `try_extract_nonneg_bigint(obj JSONB, key TEXT) RETURNS BIGINT` AND subsequent sums use overflow-safe `NUMERIC`: individual values validate cleanly (`jsonb_typeof = 'number'`, non-negative integer inside `0 .. 9223372036854775807`, `NULL` on overflow/invalid via `EXCEPTION WHEN OTHERS`), and **all** additions (`principal_kobo::NUMERIC + total_charges_kobo::NUMERIC` and `snap_principal_kobo::NUMERIC + snap_charges_kobo::NUMERIC`) execute strictly in arbitrary-precision `NUMERIC` before comparison with `ROUND(p.amount_paid * 100)`. Thus individually valid `BIGINT` values whose sum exceeds `9223372036854775807` fail equality cleanly (`FALSE`, zero SQLSTATE `22003`) and classify into **Category C**.
   ```sql
   WITH candidate AS (
       SELECT
           p.id,
           p.approval_status,
           p.config_version,
           p.principal_kobo,
           p.total_charges_kobo,
           p.gross_amount_kobo,
           ROUND(p.amount_paid * 100)::NUMERIC AS paid_kobo_num,
           p.calculation_snapshot,
           try_extract_nonneg_bigint(p.calculation_snapshot, 'principal_kobo') AS snap_principal_kobo,
           try_extract_nonneg_bigint(p.calculation_snapshot, 'total_charges_kobo') AS snap_charges_kobo,
           try_extract_nonneg_bigint(p.calculation_snapshot, 'gross_payable_kobo') AS snap_gross_kobo,
           ps.id AS settlement_id,
           ps.main_account_share_kobo AS ps_main_kobo,
           ps.subaccount_share_kobo AS ps_sub_kobo
       FROM payments p
       LEFT JOIN payment_settlements ps ON ps.payment_id = p.id
       WHERE p.payment_status = 'success'
   ),
   classified AS (
       SELECT
           id,
           approval_status,
           CASE
               WHEN approval_status = 'rejected' THEN 'REJECTED'
               WHEN approval_status IS NULL OR approval_status NOT IN ('approved', 'pending') THEN 'C'
               WHEN config_version IS NOT NULL AND config_version <> 'legacy'
                AND principal_kobo > 0
                AND total_charges_kobo IS NOT NULL AND total_charges_kobo >= 0
                AND principal_kobo::NUMERIC + total_charges_kobo::NUMERIC = gross_amount_kobo::NUMERIC
                AND gross_amount_kobo::NUMERIC = paid_kobo_num
                AND (
                    calculation_snapshot IS NULL OR (
                        snap_principal_kobo = principal_kobo
                        AND snap_charges_kobo = total_charges_kobo
                        AND snap_gross_kobo = gross_amount_kobo
                    )
                )
                AND (
                    settlement_id IS NULL OR (
                        ps_main_kobo = principal_kobo AND ps_sub_kobo = total_charges_kobo
                    )
                )
               THEN 'A'
               WHEN calculation_snapshot IS NOT NULL
                AND jsonb_typeof(calculation_snapshot) = 'object'
                AND snap_principal_kobo IS NOT NULL AND snap_principal_kobo > 0
                AND snap_charges_kobo IS NOT NULL AND snap_charges_kobo >= 0
                AND snap_gross_kobo IS NOT NULL AND snap_gross_kobo > 0
                AND snap_principal_kobo::NUMERIC + snap_charges_kobo::NUMERIC = snap_gross_kobo::NUMERIC
                AND snap_gross_kobo::NUMERIC = paid_kobo_num
                AND (
                    settlement_id IS NULL OR (
                        ps_main_kobo = snap_principal_kobo AND ps_sub_kobo = snap_charges_kobo
                    )
                )
               THEN 'B'
               ELSE 'C'
           END AS category
       FROM candidate
   )
   SELECT
       COUNT(*) FILTER (WHERE category = 'A' AND approval_status = 'approved') AS cat_a_approved,
       COUNT(*) FILTER (WHERE category = 'A' AND approval_status = 'pending') AS cat_a_pending,
       COUNT(*) FILTER (WHERE category = 'B' AND approval_status = 'approved') AS cat_b_approved,
       COUNT(*) FILTER (WHERE category = 'B' AND approval_status = 'pending') AS cat_b_pending,
       COUNT(*) FILTER (WHERE category = 'REJECTED') AS rejected_success,
       COUNT(*) FILTER (WHERE category = 'C') AS cat_c_manual_review,
       COUNT(*) AS total_success_rows
   FROM classified;
   ```
   *(Disjoint and exhaustive over 100% of `payment_status = 'success'` rows; settlement-only rows lacking a valid `calculation_snapshot` and malformed/overflowing JSON snapshots deterministically land in `'C'` without throwing errors.)*

#### Migration 040 Complete Backfill Rules (Executed Strictly `WHERE principal_allocation_status = 'unallocated'`)
1. **`REJECTED` (`approval_status = 'rejected'`):** Set `allocated_principal_kobo = 0`, `principal_allocation_status = 'rejected_no_allocation'`.
2. **`Category A` (`approved` / `pending`):** Set `allocated_principal_kobo = CASE WHEN approval_status = 'approved' THEN principal_kobo ELSE 0 END` and `principal_allocation_status = CASE WHEN approval_status = 'approved' THEN 'allocated_verified' ELSE 'verified_awaiting_approval' END`.
3. **`Category B` (`approved` / `pending`):** Atomically repair `principal_kobo = snap_principal_kobo`, `total_charges_kobo = snap_charges_kobo`, `gross_amount_kobo = snap_gross_kobo`, `allocated_principal_kobo = CASE WHEN approval_status = 'approved' THEN snap_principal_kobo ELSE 0 END`, and `principal_allocation_status = CASE WHEN approval_status = 'approved' THEN 'reconstructed_verified' ELSE 'reconstructed_awaiting_approval' END` in one `UPDATE` (satisfying `038`'s `trg_payments_kobo_sync` and `chk_payments_gross_equality` while keeping `amount_paid` untouched).
4. **`Category C` (all remaining `'success'` rows: unknown legacy, settlement-only without snapshot, failed invariants, `approval_status IS NULL` / invalid):** Set `allocated_principal_kobo = 0`, `principal_allocation_status = 'manual_reconciliation_required'`, `manual_review_reason = CASE WHEN approval_status IS NULL OR approval_status NOT IN ('approved','pending') THEN 'inconsistent_approval_metadata' ELSE 'legacy_gross_without_principal_breakdown' END`.
5. **Non-success rows:** Remain `allocated_principal_kobo = 0`, `principal_allocation_status = 'unallocated'`.

#### Post-Backfill Validation Queries
```sql
-- 1. Zero successful rows left 'unallocated':
SELECT COUNT(*) FROM payments WHERE payment_status = 'success' AND principal_allocation_status = 'unallocated'; -- must be 0

-- 2. Zero approved verified/reconstructed rows with non-positive allocation:
SELECT COUNT(*) FROM payments
WHERE principal_allocation_status IN ('allocated_verified', 'reconstructed_verified') AND allocated_principal_kobo <= 0; -- must be 0

-- 3. Zero unapproved, rejected, or Category C rows with nonzero allocation:
SELECT COUNT(*) FROM payments WHERE approval_status IS DISTINCT FROM 'approved' AND allocated_principal_kobo <> 0; -- must be 0
SELECT COUNT(*) FROM payments
WHERE principal_allocation_status IN ('manual_reconciliation_required', 'rejected_no_allocation', 'verified_awaiting_approval', 'reconstructed_awaiting_approval')
  AND allocated_principal_kobo <> 0; -- must be 0

-- 4. Parity summary across all successful rows:
SELECT principal_allocation_status, approval_status, COUNT(*), COALESCE(SUM(allocated_principal_kobo), 0)
FROM payments WHERE payment_status = 'success'
GROUP BY 1, 2;
```

---

## 5. Transaction Boundaries, Separated Locking & Acyclic Lock Ordering

### 5.1 Canonical Global Lock Hierarchy
$$\text{Tier 1 (pg\_advisory\_xact\_lock)} \prec \text{Tier 2 (students)} \prec \text{Tier 3 (fee\_structures)} \prec \text{Tier 4 (payments ORDER BY id)} \prec \text{Tier 5 (child ledgers)}$$

### 5.2 Separated Payment Row Locking vs. Balance Aggregation (Fixes SQL Aggregate/`FOR UPDATE` Incompatibility)
PostgreSQL forbids `FOR UPDATE` directly inside aggregate queries (`SELECT SUM(...) ... FOR UPDATE` $\to$ SQLSTATE `0A000`). Inside `InitializePayment` TX1 and `UpdatePaymentStatus` TX (while holding `Tier 1 -> Tier 2 -> Tier 3`), payment rows MUST be locked and summed in two explicit steps within the **same open transaction**:

1. **Step 4a — Lock matching payment rows in deterministic ascending ID order:**
   ```sql
   SELECT id, payment_reference, payment_status, approval_status,
          principal_kobo, allocated_principal_kobo, gross_amount_kobo, amount_paid,
          principal_allocation_status, config_version, settlement_mode,
          COALESCE(init_state, ''), init_lease_expires_at, COALESCE(init_lease_token, ''),
          COALESCE(authorization_url, ''), COALESCE(access_code, ''), COALESCE(idempotency_key, '')
   FROM payments
   WHERE student_id = $1
     AND academic_session_id = $2
     AND term_id = $3
     AND LOWER(BTRIM(fee_type)) = $4
   ORDER BY id ASC
   FOR UPDATE;
   ```
2. **Step 4b — Compute sums & inspect scope state using overflow-safe arithmetic:**
   - Abort with `409 Conflict` if any approved row in scope is Category C (`principal_allocation_status = 'manual_reconciliation_required'`).
   - Sum `alreadyPaidKobo` from approved rows (`allocated_principal_kobo`) and `awaitingApprovalKobo` from `'success'` + `'pending'` rows using **`helpers.SafeAddInt64`** (and/or SQL `::NUMERIC` sums checked to fit cleanly within `BIGINT`), rejecting any integer overflow rather than wrapping silently in Go `int64`.
   - Compute `CalculatePaymentCharges`, split shares, and `calculation_snapshot` directly inside the open TX using the authoritative `fee_structures.amount` (`Tier 3`) and locked `alreadyPaidKobo`, then insert `'initializing'` row + `payment_settlements` before `tx.Commit()`.
3. **Why Concurrent Modifications Cannot Invalidate TX Balance:**
   - Concurrent `InitializePayment` / `UpdatePaymentStatus` on the same scope are blocked at **Tier 1** (`pg_advisory_xact_lock`).
   - Concurrent `reconcilePayment` / webhooks touching any existing row in that scope block at **Tier 4** (`FOR UPDATE` held on every row in the scope until TX commits!).
   - Concurrent `DeleteFeeStructure` / `UpdateFeeStructure` block at **Tier 3** (`FOR SHARE OF fs` held until TX commits!).
   - Because TX remains open through Step 4a, balance calculation, and TX1 `'initializing'` INSERT (or approval UPDATE), zero unlocked mutation can slip between reading balances and committing.

### 5.3 Fee-Structure Mutations (`Tier 3 -> Tier 4`, No `Tier 1`/`Tier 2` Locks)
- `CreateFeeStructure`: Validates ASCII rule, checks normalized uniqueness (`409` on duplicate).
- `UpdateFeeStructure`: Locks `Tier 3 (fee_structures FOR UPDATE)`, locks candidate `payments p` (`FOR UPDATE OF p ORDER BY p.id ASC`, avoiding outer-join lock errors), sums per-student aggregate `allocated_principal_kobo` using `helpers.SafeAddInt64` / `::NUMERIC` (Category A/B verified allocations), and rejects `409` if any Category C row is unresolved, `'initializing'` leases exist, overflow occurs, or `newAmountKobo < MAX_students(student_allocated_kobo)`.
- `DeleteFeeStructure`: Locks `Tier 3 (fee_structures FOR UPDATE)`, locks matching `payments p` (`FOR UPDATE OF p ORDER BY p.id ASC`) across `(s.class = className OR p.student_class = className)` and `(session_id, term_id, LOWER(BTRIM(fee_type)))`, rejecting deletion (`409`) whenever **any** payment exists in `success`, `pending`, `failed`, `abandoned`, `historical`, `'initializing'`, or `'manual_review_required'` states. Archival requires a separate soft-disable (`is_active = FALSE`).

---

## 6. Lease-Token Ownership & Checkout Replacement Rules

- **Fenced `init_lease_token` (`35s` TTL > `15s` single `VerifyTransaction` timeout):** Generated via `crypto/rand` inside TX1 / verification claim. Reuses single `VerifyTransaction` payload via `reconcilePaymentWithVerificationResult`. All 5 worker mutators (`persistReadyCheckout`, `handlePaystackInitError`, `releaseVerifyClaim`, `releaseVerifyClaimAsFailed`, `transitionVerifiedAttempt`) require `AND init_lease_token = $token` and check `RowsAffected()`.
- **Checkout replacement & Manual Review Clearance:** Paystack has no server-side URL void API and gives no reliable expiry SLA via Verify API alone:
  - `"abandoned"` with matching saved `'ready'` URL $\to$ replay existing URL (`0` new init calls).
  - `"abandoned"` with missing URL / changed fee/config / legacy `NULL`, OR `ReferenceNotFound` (`404`) during crash/uncertain recovery $\to$ transition to `init_state = 'manual_review_required'`, **keep `payment_status = 'abandoned'`** (`settlement_status = 'pending'`), and **keep scope blocked (`409`)**.
  - **No Dashboard or time-based override:** Scopes release automatically **only** on reliable Paystack terminal `"failed"`/`"reversed"` or `"success"` reconciliation (or a separately documented provider invalidation API).

---

## 7. Overpayment, Legacy Approval, Refund Idempotency & State Machine

### 7.1 Scope-Revalidated, Allow-Listed & Idempotent Approval (`UpdatePaymentStatus`)
1. Lock-free discovery reads candidate `(student_id, academic_session_id, term_id, fee_type)`.
2. Acquires `Tier 1 (pay_init)` $\to$ `Tier 2 (students FOR SHARE)` $\to$ `Tier 3 (fee_structures FOR SHARE)` $\to$ `Tier 4 (lock target FOR UPDATE; lock all scope payments ORDER BY id ASC FOR UPDATE)`.
3. **Strict Post-Lock Revalidation & Idempotency Handling:**
   - Require `payment_status = 'success'`, `academic_session_id IS NOT NULL`, `term_id IS NOT NULL`, and verified locked scope equal to the `Tier 1` lock key (abort `409` if changed since discovery).
   - Verify no approved peer (`p.id <> target.id AND p.approval_status = 'approved'`) in scope holds `'manual_reconciliation_required'` (`409` unresolved historical scope).
   - **Idempotent Replay Branch (`target.approval_status == decision`):**
     - **If `decision == 'approved'`:** verify `target` is already consistent (`principal_allocation_status IN ('allocated_verified', 'reconstructed_verified')` AND `target.allocated_principal_kobo = target.principal_kobo > 0` AND overflow-safe Category A/B `NUMERIC` / `SafeAddInt64` parity holds: `principal_kobo::NUMERIC + total_charges_kobo::NUMERIC = gross_amount_kobo::NUMERIC = ROUND(amount_paid * 100)`). Exclude `target.id` when checking remaining scope consistency (`SafeAddInt64(otherApprovedKobo, target.allocated_principal_kobo) <= feeStructureAmountKobo`); do **NOT** subtract `target.allocated_principal_kobo` from `remainingCapacityKobo` and reject itself! Return **`200 OK`** (`"Payment already approved; nothing changed"`) with zero row writes, zero `payment_approval_events` duplicate, and zero second email receipt.
     - **If `decision == 'rejected'`:** return **`200 OK`** (`"Payment already rejected; nothing changed"`) without creating a duplicate refund case.
   - **State-Transition Branch (`target.approval_status != decision`):**
     - **When `decision == 'approved'`:** Target row MUST satisfy the positive allow-list (`principal_allocation_status IN ('verified_awaiting_approval', 'reconstructed_awaiting_approval', 'allocated_verified', 'reconstructed_verified')` — explicitly blocking `'unallocated'`, `'manual_reconciliation_required'`, `'rejected_no_allocation'`, or any unknown value) AND pass overflow-safe Category A/B invariants (`principal_kobo > 0`, `total_charges_kobo >= 0`, `principal_kobo::NUMERIC + total_charges_kobo::NUMERIC = gross_amount_kobo::NUMERIC = ROUND(amount_paid * 100)` checked in SQL/`SafeAddInt64`). Also require `target.approval_status = 'pending' OR reason <> ''` (preserving audit RSA-032).
     - Compute `otherApprovedKobo = SUM(p.allocated_principal_kobo::NUMERIC)` via `SafeAddInt64` strictly across **excluding target**: `p.id <> target.id AND p.approval_status = 'approved'` (target-exclusive calculation ensures repeated approvals or rejected-to-approved overturns never double-count `target`). Let `remainingCapacityKobo = feeStructureAmountKobo - otherApprovedKobo`.
     - If `target.principal_kobo <= remainingCapacityKobo`: update `approval_status = 'approved'`, `allocated_principal_kobo = target.principal_kobo`, and transition `'verified_awaiting_approval'` $\to$ `'allocated_verified'` (or `'reconstructed_awaiting_approval'` $\to$ `'reconstructed_verified'`) + insert `'payment_approval_events'`, **without retiring other open checkouts**; otherwise refuse excess (`409` + idempotent refund case).
     - **When `decision == 'rejected'`:** Set `approval_status = 'rejected'`, `allocated_principal_kobo = 0`, `principal_allocation_status = 'rejected_no_allocation'` + `'payment_approval_events'`, and idempotently open `'rejected_settled_payment'` refund case cleanly.
*(Runtime `reconcilePayment` / webhook handler must likewise assign `'verified_awaiting_approval'` or `'manual_reconciliation_required'` rather than leaving newly settled payments `'unallocated'`.)*

### 7.2 Refund Lifetime, Tranche Audit, Exposure Cap & State Machine

#### Lifetime Model (One Active Case Per Payment + True Payment-Wide Exposure Cap)
- **Active uniqueness:** Partial unique index `idx_payment_refund_cases_active_payment` (`WHERE status NOT IN ('refund_confirmed', 'resolved_no_refund')`) enforces **at most one open refund case** per `payment_id` without locking out legitimate subsequent provider disputes after closure.
- **Append-Only Tranche & Operation Lifecycle (Inside `payment_refund_events`, Separated Operation, Multi-Retry & Event Identity):**
  Every provider payout operation is recorded as immutable rows in `payment_refund_events` while holding `Tier 5 (payment_refund_cases WHERE id = $1 FOR UPDATE)` (`status NOT IN ('refund_confirmed', 'resolved_no_refund')`):
  1. **Submitted (`tranche_submitted`):** Opens attempt 1 for `(tranche_key, tranche_amount_kobo > 0)` with `operation_idempotency_key` and `event_idempotency_key` (optional `provider_refund_ref`). Re-sending the exact same submit collides cleanly on `idx_refund_events_op_submitted_unique` / `idx_refund_events_event_idem` (`ON CONFLICT DO NOTHING`).
  2. **Retried (`tranche_retried`):** Multiple legitimate retries for the **exact same `operation_idempotency_key`** (e.g., transient gateway/network retries prior to confirmation or failure) are distinguished by sequential `retry_attempt` (`1, 2, 3, ...`) and unique `event_idempotency_key`. Duplicate deliveries of the same retry request hit `idx_refund_events_event_idem` / `idx_refund_events_op_retry_attempt` (`ON CONFLICT DO NOTHING`), while distinct retry #2, #3 insert cleanly! Once an operation reaches `'tranche_failed'`, a replacement attempt uses a fresh `operation_idempotency_key` linked by `tranche_key`.
  3. **Failed (`tranche_failed`):** Appends outcome sharing the active `operation_idempotency_key` + unique `event_idempotency_key` (`cumulative_refunded_kobo` unchanged); `idx_refund_events_op_terminal_outcome` blocks any later `'tranche_confirmed'` on that `operation_idempotency_key`.
  4. **Confirmed (`tranche_confirmed`):** Shares the active attempt's `operation_idempotency_key`, has unique `event_idempotency_key`, requires non-empty `provider_refund_ref`, and fails `SQLSTATE 23505` if `operation_idempotency_key` already ended in `'tranche_failed'` (`idx_refund_events_op_terminal_outcome`), or if `provider_refund_ref` (`idx_refund_events_confirmed_provider_ref`) or `(refund_case_id, tranche_key)` (`idx_refund_events_confirmed_tranche_key`) was already confirmed! Application TX validation also rejects attaching a `provider_refund_ref` belonging to a different `refund_case_id`. Inside the same TX, owner-owned hardened `trg_payment_refund_events_reconcile_case` (`AFTER INSERT`, `SET search_path = pg_catalog`, schema-qualified) recomputes `cumulative_refunded_kobo`. When `cumulative_refunded_kobo = refund_amount_kobo`, the runtime calls `fn_transition_refund_case(..., 'refund_confirmed', ...)` (never direct `UPDATE(status)`!) which verifies payout evidence + transition matrix and commits `'refund_confirmed'` + audit event atomically.
- **True Payment-Wide Exposure Cap & Sequence Allocation (`fn_create_refund_case`):**
  1. Acquires `Tier 4 (payments WHERE id = $payment_id FOR UPDATE)` first, then locks `payment_refund_cases WHERE payment_id = $payment_id ORDER BY id ASC FOR UPDATE` (`Tier 5`).
  2. Allocates **`case_sequence = COALESCE(MAX(case_sequence), 0) + 1`** explicitly (never `DEFAULT 1`).
  3. Sums exposure using **PostgreSQL `NUMERIC`** (and checked `helpers.SafeAddInt64` in Go):
  $$\text{existing\_exposure\_kobo\_num} = \sum_{\substack{\text{status } \in \\ \{\text{'refund\_confirmed'},\ \text{'resolved\_no\_refund'}\}}} \text{cumulative\_refunded\_kobo::NUMERIC} + \sum_{\substack{\text{status } \notin \\ \{\text{'refund\_confirmed'},\ \text{'resolved\_no\_refund'}\}}} \text{refund\_amount\_kobo::NUMERIC}$$
  - **(a) Confirmed actual refunds (`refund_confirmed`):** exact `cumulative_refunded_kobo::NUMERIC`.
  - **(b) Active outstanding commitments (`excess_identified`, `manual_review_required`, `refund_requested`, `refund_processing`, `disputed`):** full committed `refund_amount_kobo::NUMERIC`.
  - **(c) Closed with no refund (`resolved_no_refund`):** exact `cumulative_refunded_kobo::NUMERIC` (`0` when no payout occurred).
  - **(d) Subsequent provider disputes (`provider_dispute`):** new case `new_refund_amount_kobo > 0` requires **`existing_exposure_kobo_num + new_refund_amount_kobo::NUMERIC <= ROUND(p.amount_paid * 100)`**. *(Post-full-refund chargebacks escalate to dispute representment rather than authorizing duplicate cash refunds.)*
- **Exact Case Amount Invariants:**
  - **Verified payments (Category A / B):** `principal_refund_kobo >= 0`, `charges_refund_kobo >= 0`, `principal_refund_kobo::NUMERIC + charges_refund_kobo::NUMERIC = refund_amount_kobo::NUMERIC > 0`, and `<= ROUND(amount_paid * 100)`.
  - **Category C payments (principal & charges unknown):** `principal_refund_kobo = 0`, `charges_refund_kobo = 0`, `0 < refund_amount_kobo::NUMERIC <= ROUND(amount_paid * 100)`. *(Gateway fee / developer split clawback policy remains an unresolved finance sign-off item in Section 11.2.)*

#### Complete Refund States & Permitted Transitions
- **`excess_identified`** (intermediate): Automated refusal/overpayment detection identified excess (`refund_amount_kobo = gross_amount_kobo` on full duplicate).
- **`manual_review_required`** (intermediate): Settled payment rejected by Main Admin (`rejected_settled_payment`) or Category C legacy conflict awaiting finance decision.
- **`refund_requested`** (intermediate): Finance/Admin initiated refund request (`provider_refund_ref` optional pending submission).
- **`refund_processing`** (intermediate): Submitted externally in Paystack Dashboard / bank rail (`provider_refund_ref` recorded).
- **`disputed`** (intermediate — **explicitly NOT terminal**): Gateway chargeback/dispute opened or settlement flagged requiring resolution. Transitions strictly to `'refund_confirmed'` (if lost/refunded) or `'resolved_no_refund'` (if won/reversed back to settled). Synced directly with `payment_settlements.settlement_status = 'disputed'`.
- **`refund_confirmed`** (**terminal**): External Paystack refund verified/settled. **Must NEVER transition back to any unresolved/manual-review state.** Syncs `payment_settlements.settlement_status = 'refunded'`.
- **`resolved_no_refund`** (**terminal**): Audited closure proving no refund payout is owed (e.g., dispute won). If a paired `payment_settlements` row exists, restores `settlement_status` to `'settled'` when `settled_at IS NOT NULL OR actual_main_settled_kobo IS NOT NULL` (otherwise `'pending'`); no-op if pre-038 payment has no `payment_settlements` row.

| Current State | Allowed Next States | Invalid Transitions (Rejected `409` + `'rejected_transition'` audit event) | `payment_settlements.settlement_status` *(if row exists)* |
|---|---|---|---|
| `excess_identified` | `refund_requested`, `manual_review_required`, `disputed`, `resolved_no_refund` | `refund_confirmed` (must pass `refund_requested`/`processing`), `excess_identified` | `'disputed'` |
| `manual_review_required` | `refund_requested`, `disputed`, `resolved_no_refund` | `refund_confirmed` | `'disputed'` |
| `refund_requested` | `refund_processing`, `refund_confirmed`, `disputed` | `excess_identified`, `manual_review_required` | `'disputed'` |
| `refund_processing` | `refund_confirmed`, `disputed` | `excess_identified`, `manual_review_required`, `refund_requested` | `'disputed'` |
| `disputed` | `refund_requested`, `refund_processing`, `refund_confirmed`, `resolved_no_refund` | `excess_identified`, `manual_review_required` | `'disputed'` |
| `refund_confirmed` *(terminal)* | **None** | **All** (blocked cleanly `409`) | `'refunded'` |
| `resolved_no_refund` *(terminal)* | **None** | **All** (blocked cleanly `409`) | `'settled'` *(if settled)* / `'pending'` |

#### Atomic Transition Control & Simultaneous Administrator Controls
1. **Idempotent Case Creation (on duplicate approval refusal, settled rejection, duplicate webhook, or subsequent dispute):**
   - Runtime invokes `SELECT * FROM <target_schema>.fn_create_refund_case(...)` (`SECURITY DEFINER`, locking `Tier 4: payments FOR UPDATE -> Tier 5: cases FOR UPDATE`):
     - If an active non-terminal case already exists (`status NOT IN ('refund_confirmed', 'resolved_no_refund')`): returns that active case cleanly (`200` / `409` refusal context) and logs `'duplicate_replayed'` cleanly without altering progressed states or creating `case_sequence = 2`.
     - If no active case exists (first case or post-closure `'provider_dispute'`): validates exposure cap, allocates `case_sequence = COALESCE(MAX(case_sequence), 0) + 1`, inserts `payment_refund_cases` (verified by `trg_payment_refund_cases_protect` initial-status rules) and atomically inserts `'case_created'` into `payment_refund_events`.
2. **Simultaneous Administrator & Controlled Transitions:**
   - Every valid case transition invokes `fn_transition_refund_case(...)` (AND checks the Go transition matrix upfront for structured `409` JSON errors). `fn_transition_refund_case` locks `payment_refund_cases WHERE id = $1 FOR UPDATE`, rejects disallowed edges, terminal reopening, or `'refund_confirmed'` without confirmed `'tranche_confirmed'` payout proof, atomically updates `payment_refund_cases`, syncs `payment_settlements`, and inserts the matching audit event into `payment_refund_events`!
   - If Admin A moves `'refund_requested' -> 'refund_processing'` first, Admin B's concurrent call sees `expected_from_status` mismatch (`409 Conflict` + forensic `'rejected_transition'` event in a standalone non-rolled-back audit write), preventing duplicate external refund requests! Direct `UPDATE payment_refund_cases` / `INSERT INTO payment_refund_cases` from runtime fails cleanly with `SQLSTATE 42501`.

---

## 8. Migration 040 Execution and Idempotency Governance

### 8.1 Model Choice for Existing Framework (`backend/database/migrate.go`)
- **Model:** **"Execute-once ledgered migration (`schema_migrations`), engineered with idempotent DDL and backfill statements as defense in depth."**
- **Verification from `backend/database/migrate.go`:**
  1. **Registration:** Migration file `040_payment_lease_fencing_and_refund_states.sql` lives under `backend/migrations/`, embedded automatically by `//go:embed *.sql` (`migrations/embed.go`), executed strictly in filename order (`migrate.go:86-123`).
  2. **Checksum Verification:** `loadMigrations()` computes SHA-256 hex digest (`migrate.go:101-113`), records `(version, checksum)` inside `schema_migrations` (`line 329`), and checks `classifyAppliedMigration` (`lines 202-215`) on every future run, emitting `driftModified` warnings if an applied migration file is altered. (Migrations `001`–`039` remain untouched.)
  3. **Transactional DDL & Partial Failure Recovery:** `RunMigrationsUpTo` (`migrate.go:258-340`) acquires `SET LOCAL lock_timeout = '15s'` and `pg_advisory_xact_lock(8265104472301)`, then executes pending migrations and inserts into `schema_migrations` inside a **single PostgreSQL transaction**. PostgreSQL supports transactional DDL, so any SQL failure or `15s` lock timeout rolls back TX completely—leaving `schema_migrations` unchanged and zero half-applied DDL. Fixing any pre-migration blocker (e.g. duplicate fee structure) and re-running `go run . -migrate` retries safely from clean state.
  4. **Statement-Level Repeatability & Backfill Idempotency (Distinct from `RunMigrations`):** `database.RunMigrations` executes `040` **once** and skips it on subsequent runs once `schema_migrations` records its checksum. Statement-level idempotency (executing raw SQL body twice via `testDB.Exec` directly as in `migration_038_safety_test.go`) is preserved as defense-in-depth: every DDL uses `IF NOT EXISTS` / schema-qualified `DO $$ ... current_schema()` / `DROP ... IF EXISTS`, and Category A/B/C backfill updates strictly `WHERE principal_allocation_status = 'unallocated'`, never double-allocating or overwriting prior manual reconciliations.
  5. **Normal Rerun Behavior:** Once committed to `schema_migrations`, calling `RunMigrations` again detects zero pending migrations (`PendingMigrations == 0`), verifies checksum parity without re-executing `040`, and subsequent boots run read-only `VerifySchemaCurrent` (`autoMigrateEnabled()` is `false`, `migrate.go:356-375`).

---

## 9. Detailed Regression Test Matrix

All integration tests MUST use disposable local PostgreSQL (`testdb.Destructive`, never `DATABASE_URL`) and mocked Paystack responses.

| # | Requirement / Scenario | Unit Tests (`sqlmock` / `httptest`) | Disposable PostgreSQL Integration Tests | Expected Outcome |
|---|---|---|---|---|
| 1 | Category A/B/C Classification, Complete `'success'` Coverage & `NUMERIC` Overflow Safety | Unit checks on positive allow-list, `try_extract_nonneg_bigint`, and `helpers.SafeAddInt64` overflow boundaries (`MaxInt64 + 1`) | Seed approved + pending + rejected + `NULL`-approval `'success'` rows, Category B snapshot + settlement, settlement-only without snapshot (Category C), malformed JSON, and **individually valid `BIGINT` values (`9000000000000000000 + 5000000000000000000` in snapshot AND in Category A columns)**; run `RunMigrations` once then execute raw `040` SQL twice (`testDB.Exec`) | Zero `'success'` rows remain `'unallocated'`; Category A/B verified once; settlement-only & overflowing-sum snapshots/columns fail `NUMERIC` equality cleanly (zero SQLSTATE `22003`) into Category C (`allocated_principal_kobo=0`); rejected rows become `'rejected_no_allocation'` |
| 2 | Separated Locking vs. Aggregation & Partial Init Race | TX1 runs `ORDER BY id FOR UPDATE` then sums via `SafeAddInt64`; rejects overflow boundary | Pool A starts `₦50k` init while Pool B approves `₦20k` Category A partial row / settles webhook | Pool A locks rows `ORDER BY id`, calculates `₦30k` inside TX1; zero SQLSTATE `0A000` errors |
| 3 | Restricted ASCII `fee_type` Contract & Migration `039` Index Replacement | `helpers.NormalizeFeeType` rejects tabs/Unicode/double-space; verifies `DROP INDEX` + rebuilt index expressions | Seed rows exercising `"School Fees"` vs `" school fees "` and `'manual_review_required'`; inspect `pg_indexes` after `040` | Rebuilt `idx_payments_active_init_scope` & `idx_payments_scope_init_state` use `LOWER(BTRIM(fee_type))` and block `'manual_review_required'` across case/whitespace variants |
| 4 | Non-retirement of Open Potentially Payable Checkouts | `UpdatePaymentStatus` never sets open rows to `'superseded'` | Approve `refA` while `refB` is `'ready'`; then deliver webhook for `refB` | `refB` settles `'success'`, blocked from double approval `409`, creates single `duplicate_payment` refund case |
| 5 | In-TX Scope Revalidation, Allow-List & Idempotent Approval Capacity | Unit tests reject `'unallocated'`, `'rejected_no_allocation'`, `'manual_reconciliation_required'`, and mismatched scope; target-excluded capacity helper | Concurrent scope change before lock; **repeated & concurrent approval retries on an already-approved full-fee payment (`₦50k` / `₦50k`)**; attempts to approve `'unallocated'`/`'rejected_no_allocation'`/`'manual_reconciliation_required'`/`NULL`-session rows | Repeated approval returns `200 OK` without self-blocking on `otherApprovedKobo`, sending duplicate email, or mutating rows; concurrent callers never double-allocate; invalid states fail `409` |
| 6 | Lease-Token Fencing & Single Verify Reuse | `AND init_lease_token = $tok` on all 5 mutators; `verifyCalls == 1` | `hB` claims verify token `T1`, stalls past `35s`; `hC` claims `T2`; `hB` wakes & releases `T1` | `0` rows touched by `hB`; `T2` intact; single HTTP verify on `"success"` |
| 7 | Manual Review Clearance Strictness (No Expiry Guess) | Unit tests reject Dashboard/age overrides on `"abandoned"` & `404` | Aged (`>48h`) `'manual_review_required'` row re-verified as `"abandoned"` or `404` | Scope remains blocked (`409`); `payment_status` stays `'abandoned'`; unlocks **only** on Paystack `"failed"`/`"reversed"` |
| 8 | Idempotency Key Replay & Config Change | Upfront `409` on config/mode change; `leaseActive` before replay | Same-key retry under `v1` replays; retry under `v2` returns `409` without mutating `'ready'` row | Valid checkout preserved intact |
| 9 | DB-Enforced State Machine, Safe Sequence Allocation, Multi-Retry Audit, Trigger Locking, Effective Privilege & `SECURITY DEFINER` Hardening | Go state-transition & exposure math unit tests (`SafeAddInt64`); initial-status validation | (a) **DB state machine & payout proof:** Under runtime role, test `fn_transition_refund_case` for valid edges vs invalid edge (`excess_identified -> refund_confirmed` blocked), closing `'refund_confirmed'` with `0` `tranche_confirmed` blocked, direct `INSERT`/`UPDATE(status)`/`UPDATE(cumulative_refunded_kobo)` blocked (`42501`), and `trg_payment_refund_cases_protect` blocking owner bypass of terminal/invalid state; (b) **Simultaneous sequence race:** Two goroutines concurrently call `fn_create_refund_case` post-closure on same `payment_id` (verifying `payments FOR UPDATE` serializes `case_sequence = 2` cleanly, zero `23505`, active uniqueness preserved); (c) **Multi-retry & contradictory outcomes:** `op-1` submits `'tranche_submitted'`, executes `tranche_retried` attempt `1` & `2` (both succeed!), replays retry `2` with same `event_idempotency_key` (idempotent!), confirms `op-1` once (`cumulative_refunded_kobo` reconciles via trigger!), and fails attempting `'tranche_failed'` after `'tranche_confirmed'` (and vice-versa) on same `op-1`; (d) **Concurrent closed-case trigger race:** TX A closes case while TX B inserts tranche (`FOR UPDATE` trigger blocks TX B cleanly); (e) **Effective privileges, inherited-role negative test & `SECURITY DEFINER` hardening:** Verify `pg_auth_members` recursive tree, `has_table_privilege`/`has_column_privilege`/`has_schema_privilege('CREATE')`/`has_function_privilege`, negative test where granting elevated parent membership fails DBA bind/verification, verify runtime role triggers `trg_payment_refund_events_reconcile_case` legitimately on `INSERT` yet gets permission denied calling internal trigger functions directly or `SET ROLE` | Controlled functions enforce exact state machine & atomic events; concurrent case creation allocates `case_sequence` cleanly; multiple retries work while duplicate payouts/contradictions fail; inherited roles & direct `SECURITY DEFINER` abuse blocked |
| 10 | Fee Structure Per-Student Aggregate Reduction & All-State Deletion Block | `UpdateFeeStructure` sums per-student principal; `DeleteFeeStructure` covers all statuses | Student has `₦20k + ₦15k = ₦35k` approved: reduce to `₦30k` fails `409`; delete fails `409` for `success`/`pending`/`failed`/`abandoned`/`legacy`; concurrent `UpdateFeeStructure` vs `InitializePayment` | Rejects reduction `< ₦35k`; blocks deletion across all payment states; **zero deadlocks** |
| 11 | Legacy `NULL` session/term & Pre-039 `init_state IS NULL` | `UpdatePaymentStatus` blocks `NULL` session/term `409` | Pre-039 pending row recovers; `NULL`-session row blocked at approval until mapped | Zero capacity bypass |
| 12 | Migration `040` Run-Once, Index-Swap Rollback, Checksum & Statement Idempotency | `RunMigrations` SHA-256 ledger test; transaction rollback on `lock_timeout`/error | (a) Seed conflicting normalized active rows or duplicate `fee_type` so `040` fails at `CREATE UNIQUE INDEX`, verify rollback restores original `039` indexes and clean `schema_migrations`, fix & rerun `RunMigrations`; (b) re-call `RunMigrations` (`0` pending / `040` skipped); (c) execute raw `040` DDL/backfill SQL via `testDB.Exec` | Atomic rollback restores `039` indexes intact then passes cleanly on retry; second `RunMigrations` skips `040`; direct SQL re-execution is non-destructive |

---

## 10. Implementation Order & Acceptance Criteria

1. **Stage 1 — Migration `040_payment_lease_fencing_and_refund_states.sql`:** Transactional `DROP INDEX IF EXISTS` + rebuild of `idx_payments_active_init_scope` and `idx_payments_scope_init_state` (preserving `038`/`039` untouched), `try_extract_nonneg_bigint` + `NUMERIC` overflow-safe classification across **all** `payment_status = 'success'` rows, `payment_refund_cases` (no `DEFAULT 1` on `case_sequence`, partial active unique index + `NUMERIC` split check + `trg_payment_refund_cases_protect` enforcing initial status, transition matrix, payout proof & immutability), controlled `SECURITY DEFINER` API functions (`fn_create_refund_case`, `fn_transition_refund_case`, `SET search_path = pg_catalog`, schema-qualified), `payment_refund_events` (multi-retry `retry_attempt` + `(op) WHERE tranche_submitted` + `(op, retry_attempt)` + `(op) WHERE terminal` + `(event_idem)` + `(confirmed ref)` + `(confirmed tranche)` indexes, RLS + `REVOKE CREATE ON SCHEMA public FROM PUBLIC` + `FOR UPDATE` closed-case trigger + hardened `trg_payment_refund_events_reconcile_case`), ASCII `fee_type` index/check, `init_lease_token`, `manual_review_required`. *Gate:* Pre/post queries + external DBA grant/policy script + effective/inherited privilege & `SECURITY DEFINER` verification gate pass on `testdb.Destructive`.
2. **Stage 2 — Option A `fee_type` Helpers, Canonical Lock Order, `SafeAddInt64` & TX1 Separated Locking:** `helpers.NormalizeFeeType`, `FeeTypeScopeKey`, `helpers.SafeAddInt64`, canonical storage, `Tier 1..4` TX1 calculation & row locking (`ORDER BY id FOR UPDATE`), `UpdateFeeStructure`/`DeleteFeeStructure` protections.
3. **Stage 3 — Fenced Leases, Strict Replacement & Single Verify:** `init_lease_token` (`35s`), `reconcilePaymentWithVerificationResult` (assigning `'verified_awaiting_approval'` or `'manual_reconciliation_required'` on `'success'`), upfront config mismatch `409`, `RowsAffected()`, strict `'manual_review_required'` (no expiry/Dashboard bypass).
4. **Stage 4 — Allow-Listed & Idempotent Approval, Controlled Refund Functions & Multi-Retry Audit:** `UpdatePaymentStatus` target-exclusive `SafeAddInt64`/`NUMERIC` capacity math, idempotent replay (`200 OK`), positive allow-list + post-lock scope revalidation, non-retirement of potentially payable checkouts, Go handlers wired strictly through `fn_create_refund_case` and `fn_transition_refund_case`, multi-retry tranche audit lifecycle, true `NUMERIC` payment-wide exposure cap, and all restricted-role/effective-privilege/concurrency tests.
5. **Stage 5 — Full Unit + Disposable Local PostgreSQL Verification:** All Section 9 tests (`testdb.Destructive` only, never `DATABASE_URL` fallback), `gofmt`, `go vet ./...`, `go test -count=1 ./...`, `git diff --check`. Separate authorized DBA role provisioning + grant/policy execution + effective privilege verification gate must precede any production runtime DSN switchover.

---

## 11. Remaining Risks & Decisions Requiring Finance / Administrator Policy

### 11.1 Technical / External Risks Beyond Code Alone
1. **No Paystack URL invalidation API:** Issued checkout URLs stay payable until Paystack ends them; preventing double checkouts requires blocking `'manual_review_required'` scopes automatically.
2. **External refund & chargeback execution:** `payment_refund_cases` tracks requests and confirmations, while real money movement occurs externally in Paystack Dashboard.
3. **Database superuser/owner privilege bypass:** PostgreSQL superusers/table owners can bypass triggers and RLS on `payment_refund_events`; production relies on role separation and DDL/role-escalation audit monitoring.
4. **Pre-TX2 `SIGKILL` crash:** Process termination between Paystack `200 OK` and TX2 holds the scope until `35s` lease expiration triggers verification (`'manual_review_required'`).

### 11.2 Decisions Requiring Finance / Administrator Sign-Off
1. **Category C Historical Legacy Reconciliation:** Finance must audit `config_version = 'legacy'` rows flagged by pre-migration queries (verifying historically from accounting records whether surcharges existed before marking `reconstructed_verified` with exact `principal_kobo`).
2. **Gateway Fee & Developer Split Clawback on Refunds:** Allocate responsibility between School Main Account and Developer Subaccount for `actual_gateway_fee_kobo` and split reversals when paying `100%` (`gross_amount_kobo`) family refunds.
3. **Partial-Excess Policy (`paymentPrincipalKobo > remainingCapacityKobo > 0`):** Choose **Strict Refusal (`409`)** vs. **Capped Partial Allocation**.
4. **Fee Structure Reduction & Deprecation Policy:** Confirm strict rejection (`409`) on reductions below allocated per-student principal and approve soft-archival (`is_active = FALSE`) instead of `DELETE`.
5. **Legacy `NULL` Session/Term & Unresolved `'manual_review_required'` Policy:** Define off-platform payment/reconciliation procedures for unlinked historical rows and blocked manual-review scopes.
6. **Partial Refund Tranches & Post-Closure Dispute Finance Rules:** Confirm business approval policy for partial vs. full-only refunds (including how partial tranches apportion `principal_refund_kobo` vs. `charges_refund_kobo`), SLA/authorization for post-closure `'provider_dispute'` adjustments, and production provisioning of the dedicated non-owner `NOBYPASSRLS` runtime database role.

---

## 12. Migration 040 Implementation Record & Finalized Design Alignment (v1.8)

**Status:** [040_payment_lease_fencing_and_refund_states.sql](file:///home/student/Richsteve-website/backend/migrations/040_payment_lease_fencing_and_refund_states.sql) has been written on disk. **No SQL has been executed against any database, and Go application implementation is NOT started.**

### 12.1 Preflight Checks (Fail-Closed, Zero Automatic Deletions)
Before any DDL executes, Migration `040` verifies in `pg_catalog.current_schema()` and aborts cleanly via `RAISE EXCEPTION` if any conflict is found (never deleting or mutating financial rows):
1. `fee_structures.fee_type` is `NULL`, blank (`btrim(fee_type) = ''`), non-Option-A ASCII (`!~ '^[A-Za-z0-9](?:[A-Za-z0-9._-]| [A-Za-z0-9._-])*$'`), or `> 100` chars.
2. Duplicate `(class_id, session_id, term_id, LOWER(BTRIM(fee_type)))` rows in `fee_structures`.
3. Duplicate active unresolved payment scopes `(student_id, academic_session_id, term_id, LOWER(BTRIM(fee_type)))` where `init_state IN ('initializing', 'ready', 'init_uncertain', 'manual_review_required')` and `payment_status IN ('pending', 'abandoned')`.
4. Unrecognized non-`NULL` `payments.init_state` values (`init_state IS NULL` legacy rows remain valid).

### 12.2 Tables, Columns, Constraints & Indexes Added/Updated
- **`fee_structures`:**
  - Column: `is_active BOOLEAN NOT NULL DEFAULT TRUE` (soft archival; Go `DELETE` must fail `409` if any payment references the structure).
  - Index & Constraint: `idx_fee_structures_unique_normalized` on `(class_id, session_id, term_id, LOWER(BTRIM(fee_type)))`; `chk_fee_structures_fee_type_ascii` enforcing `IS NOT NULL`, `btrim(fee_type) <> ''`, ASCII regex, and length `<= 100`.
- **`payments`:**
  - Columns: `init_lease_token VARCHAR(64)`, `allocated_principal_kobo BIGINT NOT NULL DEFAULT 0`, `excess_amount_kobo BIGINT NOT NULL DEFAULT 0`, `principal_allocation_status VARCHAR(40) NOT NULL DEFAULT 'unallocated'`, `manual_review_reason TEXT`.
  - Constraints: `chk_payments_init_state` (adds `'manual_review_required'`), `chk_payments_alloc_non_negative`, `chk_payments_alloc_status`.
  - Indexes: Atomically drops and recreates `idx_payments_active_init_scope` and `idx_payments_scope_init_state` using `LOWER(BTRIM(fee_type))` and `'manual_review_required'`.
  - Backfill: Overflow-safe `try_extract_nonneg_bigint` + `NUMERIC` classification across all `payment_status = 'success'` rows (`WHERE principal_allocation_status = 'unallocated'`), leaving `excess_amount_kobo = 0` and `amount_paid` untouched, routing uncertain legacy/malformed/overflow rows to `'manual_reconciliation_required'` (`0` allocated).
- **`payment_settlements`:**
  - Preserves [038_payment_charging_engine.sql](file:///home/student/Richsteve-website/backend/migrations/038_payment_charging_engine.sql) byte-for-byte. Dynamically locates the single inline `CHECK` constraint on `settlement_status` (aborting if `count <> 1`), replaces it with `chk_payment_settlements_status` adding `'partially_refunded'`, and verifies the resulting `pg_constraint` definition.
- **`payment_refund_cases`:**
  - Columns: `id`, `payment_id`, `case_sequence (> 0, no DEFAULT 1)`, `payment_reference`, `case_type`, `status` (`8` canonical statuses), `split_classification` (`'verified_split'` vs. `'unclassified_legacy'`), `refund_amount_kobo`, `cumulative_refunded_kobo`, nullable `principal_refund_kobo`/`charges_refund_kobo`/`unclassified_refund_kobo`, `provider_refund_ref`, `provider_dispute_ref`, `dispute_verification_source`, `dispute_verified_at`, `dispute_payload_hash`, `reason`, `created_by`, `updated_by`, timestamps.
  - Constraints & Indexes: `chk_payment_refund_cases_split_math` (`NUMERIC` check forbidding `(0, 0)` on verified splits and separating `unclassified_legacy`), `chk_payment_refund_cases_dispute_evidence` (production allowlist `'paystack_dispute_webhook'`, `'paystack_dispute_fetch'` — **no test stub in SQL**), `idx_payment_refund_cases_active_payment` (excludes all 3 terminal states), `idx_payment_refund_cases_payment_seq`, `idx_payment_refund_cases_status`.
- **`payment_refund_events`:**
  - Strictly append-only (`payment_refund_events_immutable` `BEFORE UPDATE OR DELETE`).
  - Separates case statuses (`previous_status`, `new_status` over the `8` canonical statuses) from action-oriented `event_type` (`'case_created'`, `'case_status_changed'`, `'duplicate_replayed'`, `'dispute_updated'`, `'rejected_transition'`, `'tranche_submitted'`, `'tranche_retried'`, `'tranche_confirmed'`, `'tranche_failed'`).
  - `chk_refund_events_status_pairing`, `chk_refund_events_tranche_fields`, `chk_refund_events_confirmed_evidence` (production allowlist `'paystack_refund_fetch'`, `'paystack_refund_list'` — **no test stub in SQL**, requires `provider_status = 'processed'`, `verified_amount_kobo = tranche_amount_kobo`, `NGN`, `provider_refund_id > 0`, 64-hex `provider_payload_hash`).
  - `7` indexes (`idx_payment_refund_events_case`, `idx_refund_events_op_submitted_unique`, `idx_refund_events_op_retry_attempt`, `idx_refund_events_op_terminal_outcome`, `idx_refund_events_event_idem`, `idx_refund_events_confirmed_provider_ref`, `idx_refund_events_confirmed_tranche_key`).

### 12.3 Refund Statuses, Transitions, Unresolved-Operation Rule & Settlement Precedence
- **8 Canonical Statuses:** Active (`excess_identified`, `manual_review_required`, `refund_requested`, `refund_processing`, `disputed`); Terminal (`refund_confirmed`, `refund_partially_confirmed`, `resolved_no_refund`).
- **Partial-Refund Transition Policy:** Once `cumulative_refunded_kobo > 0`, returning to `refund_requested` from `refund_processing` or `disputed` is blocked. Closing as `refund_partially_confirmed` requires `0 < cumulative_refunded_kobo < refund_amount_kobo`, verified payout proof, zero unresolved `'tranche_submitted'` operations, and non-empty `reason`.
- **Unresolved-Operation Rule:** Any `'tranche_submitted'` lacking a matching `'tranche_confirmed'` or `'tranche_failed'` on `(refund_case_id, operation_idempotency_key)` blocks all terminal closures (`refund_confirmed`, `refund_partially_confirmed`, `resolved_no_refund`). In-flight submitted tranches are bounded by `cumulative_refunded_kobo::NUMERIC + in_flight_num + new_tranche::NUMERIC <= refund_amount_kobo::NUMERIC`, while retries after `'tranche_failed'` must use a fresh `operation_idempotency_key`.
- **Payment-Wide Exposure:** `total_exposure = SUM(cumulative_refunded_kobo across all cases) + SUM(refund_amount_kobo - cumulative_refunded_kobo for active cases) <= ROUND(amount_paid * 100)::NUMERIC`, enforced under `Tier 4 (payments FOR UPDATE) -> Tier 5 (cases ORDER BY id ASC FOR UPDATE)` in both `fn_create_refund_case` and `fn_record_refund_tranche_event`.
- **Settlement Precedence:** Protected terminal settlement states `'failed'` and `'refunded'` are **never** overwritten. Internal statuses (`excess_identified`, `manual_review_required`, `refund_requested`, `refund_processing`) leave `payment_settlements` untouched. Only authenticated `'provider_dispute'` / `'disputed'` sets `'disputed'`; `'refund_confirmed'` / `'refund_partially_confirmed'` set `'refunded'` vs. `'partially_refunded'` based on `payment_confirmed_kobo` vs. `refundable_gross` and verified settlement state; `'resolved_no_refund'` restores `'disputed'` settlements using `settled_at` / `actual_main_settled_kobo` / `provider_settlement_ref` / prior confirmed refunds.

### 12.4 Locking Hierarchy, Runtime Privileges & Trust Boundary
- **Acyclic Lock Hierarchy:** `Tier 1 (pg_advisory_xact_lock)` $\prec$ `Tier 2 (students)` $\prec$ `Tier 3 (fee_structures)` $\prec$ `Tier 4 (payments ORDER BY id ASC)` $\prec$ `Tier 5 (payment_refund_cases ORDER BY id ASC -> payment_refund_events)`.
- **Privilege Expectations:** `PUBLIC`, `anon`, and `authenticated` (conditionally if roles exist) have all privileges revoked on refund tables and all 8 `040` functions/triggers; `REVOKE CREATE ON SCHEMA public FROM PUBLIC`; RLS enabled default-deny on both refund tables; external DBA / Checkpoint 4 bind step grants the verified `NOSUPERUSER`/`NOBYPASSRLS` runtime role **`SELECT` ONLY** on `payment_refund_cases` and `payment_refund_events` (zero direct `INSERT`/`UPDATE`/`DELETE`) + `EXECUTE` exclusively on `fn_create_refund_case`, `fn_transition_refund_case`, and `fn_record_refund_tranche_event`.
- **Trust Boundary:** SQL enforces evidence completeness, invariant parity, and state-transition rules; SQL **does not** authenticate Paystack. Go authenticates all Paystack refund (`FetchRefundByID` / `FindRefundByReference`) and dispute (`FetchDisputeByID` / signed webhook) responses via `PAYSTACK_SECRET_KEY`.

### 12.5 Known Limitations & Remaining Go Implementation Work (Not Yet Started)
- **Go implementation pending (Checkpoints 2 & 3 Go/API tasks):**
  1. `helpers.SafeAddInt64`, `helpers.NormalizeFeeType`, `helpers.FeeTypeScopeKey`.
  2. `PaystackService`: duplicate-reference init uncertainty handling (`45s` init lease, `15s` HTTP cap), read-only `FetchRefundByID`, `FindRefundByReference`, and `FetchDisputeByID` (**must handle nullable Paystack dispute response fields such as nullable `refund_transaction`, `due_at`, `resolved_at`, `bin`, `last4`, or `messages` safely without JSON unmarshal failures**; unit/integration tests must exercise real Go verification logic against `httptest.Server` rather than any production SQL test stub).
  3. `payment.go`, `payment_lifecycle.go`, `fee_service.go`, `fee_structure.go`, `payment_refund.go`, `main.go`: `InitMigration040Check`, `init_lease_token`, `'manual_review_required'`, in-TX1 charge calculation, `UpdatePaymentStatus` strict `409` excess refusal + atomic `fn_create_refund_case`, `UpdateFeeStructure` per-student `SUM(allocated_principal_kobo)` cap, `ArchiveFeeStructure`, `DeleteFeeStructure` block, and admin refund routes.
  4. Migration `040` execution and full Go + PostgreSQL + privilege testing remain **unexecuted** pending explicit authorization.
