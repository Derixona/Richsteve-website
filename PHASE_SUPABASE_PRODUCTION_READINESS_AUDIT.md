# Supabase Production Database Readiness Audit

**Project:** Richsteve Academy School Management System (`~/Richsteve-website`)  
**Audit Date:** 2026-12-03  
**Audit Mode:** Strictly Read-Only Metadata Inspection (Zero DDL, Zero DML, Zero Neon Connections, Zero Credential Exposure, Zero Row-Data Inspection)  
**Final Verdict:** **NOT READY — REMEDIATION REQUIRED.**

---

## 1. Executive Summary

A strictly read-only metadata audit was performed comparing the expected database schema from source code ([backend/migrations/](file:///home/student/Richsteve-website/backend/migrations), [backend/models/](file:///home/student/Richsteve-website/backend/models), [backend/helpers/](file:///home/student/Richsteve-website/backend/helpers), and [backend/handlers/](file:///home/student/Richsteve-website/backend/handlers)) and Git history (`44e3520` deployed vs. `57a0006` local) against live metadata read from Supabase (`aws-1-eu-west-2.pooler.supabase.com:5432/postgres`) inside a `BEGIN READ ONLY; ... ROLLBACK;` transaction.

### Key Findings
1. **Reported 36-Table Count Disproved (`35` Live Tables Found):** Live inspection of Supabase's `public` schema found **35** base tables (`34` application tables + `schema_migrations`), **not** `36`.
2. **Migrations `001`–`037` Are Complete & Valid (`PASS`):** Every table, column (`ALTER TABLE ... ADD COLUMN`), primary key, foreign key, unique constraint, check constraint, index (`141` total), sequence (`32` total), function (`2`), and trigger (`5`) defined across migrations `001` through `037` is present in Supabase, and all **37** rows in `schema_migrations` match their repository file SHA-256 checksums byte-for-byte.
3. **Migration `038_payment_charging_engine.sql` Is `MISSING`:** None of the Migration `038` objects exist in Supabase (`payment_settlements` table, 7 `payments` kobo/snapshot columns, `chk_payments_gross_equality`, 3 `payment_settlements` indexes, 2 functions, and 2 triggers).
4. **Deployed vs. Local Compatibility Split:**
   - The **currently deployed commit `44e3520`** (`main`) embeds only migrations `001`–`037` and is schema-compatible with the current 35-table Supabase database.
   - The **current local codebase `57a0006`** (`improvement`) embeds Migration `038` and **refuses to start (`log.Fatal` via `database.VerifySchemaCurrent`)** in `APP_ENV=production` against this Supabase database until Migration `038` is applied.
5. **Security & Connection Posture (`PASS`):** Row-Level Security (`rowsecurity = true`) is enabled on all 34 application tables, `anon`/`authenticated`/`public` have **0** grants in `public`, and the Session Pooler endpoint (`aws-1-eu-west-2.pooler.supabase.com:5432`, DB `postgres`, `sslmode=require`) connects over IPv4 (`13.43.174.140`) with `TLSv1.3` (`TLS_AES_256_GCM_SHA384`).

**Why Verdict Is `NOT READY — REMEDIATION REQUIRED.`:**  
Supabase is missing Migration `038` (35 tables instead of the expected 36), which blocks booting the current application (`57a0006`), and switching Render away from Neon to Supabase also requires an authorized operational cutover plan (applying `038` safely, verifying baseline school configuration/admin readiness, and accounting for any live data currently on Neon).

---

## 2. Source-Code Schema Inventory

Inspected all 38 embedded SQL files in [backend/migrations/](file:///home/student/Richsteve-website/backend/migrations), [backend/database/migrate.go](file:///home/student/Richsteve-website/backend/database/migrate.go), [backend/database/db.go](file:///home/student/Richsteve-website/backend/database/db.go), [backend/models/*.go](file:///home/student/Richsteve-website/backend/models), and runtime `Ensure*` helpers.

### 2.1 Migration Ordering & Tracking Mechanism
- Migrations are embedded via `//go:embed *.sql` ([embed.go](file:///home/student/Richsteve-website/backend/migrations/embed.go)) and applied in lexical filename order (`001_`..`038_`) inside a single transaction guarded by `pg_advisory_xact_lock(8265104472301)` (`SET LOCAL lock_timeout = '15s'`).
- Tracked in `public.schema_migrations(version TEXT PRIMARY KEY, checksum TEXT NOT NULL, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`.
- **Automatic Startup Migrations Disabled:** `autoMigrateEnabled()` permanently returns `false`; `VerifySchemaCurrent(db)` runs at boot and calls `log.Fatal` in non-local environments (`APP_ENV=production|staging`) if any embedded migration is missing from `schema_migrations`.

### 2.2 Expected Tables, Sequences, Functions, Triggers & Views
- **Bookkeeping Table (`1`):** `schema_migrations`
- **Application Tables from `001`–`037` (`34`):**
  - *Core & Auth/AuthZ:* `students`, `teachers`, `parents`, `sessions`, `admin_credentials`, `password_reset_tokens`, `account_activation_tokens`, `parent_activation_tokens`, `parent_children`
  - *Academic & Attendance:* `academic_sessions`, `terms`, `classes`, `subjects`, `class_subjects`, `teacher_assignments`, `class_teacher_assignments`, `teacher_attendance`, `student_attendance`, `promotion_history`
  - *Results & Audits:* `results`, `result_publications`, `result_audit_logs`, `result_deletions`, `result_remarks`
  - *Payments & Fees (`001`–`037`):* `payments`, `fee_structures`, `payment_approval_events`
  - *Notifications & Public Content:* `sms_outbox`, `parent_email_outbox`, `admission_notifications`, `feedback`, `notices`, `school_royalty`, `gallery_items`
- **Additional Table from `038` (`1`):** `payment_settlements` (bringing total expected `public` base tables to **36** for `57a0006`).
- **Expected Custom Sequences (`2`):** `student_reg_number_seq`, `teacher_employee_number_seq` (plus `30` `SERIAL`/`BIGSERIAL` id sequences across `001`–`037`, and `payment_settlements_id_seq` in `038`).
- **Expected Views / Materialized Views:** `0` (`none` defined in migrations or models).
- **Expected Functions & Triggers:**
  - `001`–`037`: `set_updated_at()` (`trg_result_publications_updated_at`, `trg_results_updated_at`, `trg_result_remarks_updated_at`), `payment_approval_events_immutable()` (`trg_payment_approval_events_immutable` on `BEFORE UPDATE` and `BEFORE DELETE`).
  - `038`: `trg_payments_sync_kobo()` (`trg_payments_kobo_sync`), `set_payment_settlements_updated_at()` (`trg_payment_settlements_updated_at`).

### 2.3 Runtime Schema Fallback Logic
- `EnsureSessionTable()` ([token.go](file:///home/student/Richsteve-website/backend/helpers/token.go#L26-L35)) and `EnsureAdminCredentialsTable()` ([admin_credentials.go](file:///home/student/Richsteve-website/backend/helpers/admin_credentials.go#L13-L22)) check `if !RuntimeSchemaFallbackEnabled() { return nil }` and perform **zero DDL** in `production`/`staging`.
- `EnsureAcademicManagementTables()` ([academic_management.go](file:///home/student/Richsteve-website/backend/helpers/academic_management.go#L13-L20)) is a no-op stub.

### 2.4 Model & Application Query Dependencies
- All `db:"..."` struct tags across [backend/models/](file:///home/student/Richsteve-website/backend/models) (`academic.go`, `feedback.go`, `parent.go`, `payments.go`, `result.go`, `students.go`, `teacher.go`) correspond to columns present in `001`–`037`.
- `handlers/payment.go` (`InitMigration038Check`) checks `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version LIKE '038%')` once at startup:
  - When `038` is absent, `InitializePayment` and `reconcilePayment` fall back to legacy `payments` columns (`amount_paid`, `payment_status`, `approval_status`, etc.).
  - When `038` is present, `InitializePayment` writes `principal_kobo`, `total_charges_kobo`, `gross_amount_kobo`, `currency`, `config_version`, `calculation_snapshot`, `settlement_mode` on `payments` and inserts/updates `payment_settlements`.

---

## 3. Supabase Schema Inventory (Live Read-Only Metadata)

Collected live on `2026-12-03` via authenticated `psql` inside `BEGIN READ ONLY; ... ROLLBACK;` against `aws-1-eu-west-2.pooler.supabase.com:5432/postgres` (non-superuser role `postgres.<ref>`):

- **PostgreSQL Version:** `PostgreSQL 17.12 on aarch64-unknown-linux-gnu`
- **Schemas (`11`):** `auth`, `extensions`, `graphql`, `graphql_public`, `information_schema`, `pg_catalog`, `pgbouncer`, `public`, `realtime`, `storage`, `vault`
- **Public Base Tables (`35`):** `academic_sessions`, `account_activation_tokens`, `admin_credentials`, `admission_notifications`, `class_subjects`, `class_teacher_assignments`, `classes`, `fee_structures`, `feedback`, `gallery_items`, `notices`, `parent_activation_tokens`, `parent_children`, `parent_email_outbox`, `parents`, `password_reset_tokens`, `payment_approval_events`, `payments`, `promotion_history`, `result_audit_logs`, `result_deletions`, `result_publications`, `result_remarks`, `results`, `schema_migrations`, `school_royalty`, `sessions`, `sms_outbox`, `student_attendance`, `students`, `subjects`, `teacher_assignments`, `teacher_attendance`, `teachers`, `terms`
- **Sequences (`32`):** `student_reg_number_seq`, `teacher_employee_number_seq`, plus 30 `*_id_seq` sequences
- **Views / Materialized Views:** `0` views, `0` materialized views
- **Public Functions (`2`):** `payment_approval_events_immutable()`, `set_updated_at()`
- **Public Triggers (`5`):**
  - `payment_approval_events`: `trg_payment_approval_events_immutable` (`BEFORE DELETE`, `BEFORE UPDATE`)
  - `result_publications`: `trg_result_publications_updated_at` (`BEFORE UPDATE`)
  - `result_remarks`: `trg_result_remarks_updated_at` (`BEFORE UPDATE`)
  - `results`: `trg_results_updated_at` (`BEFORE UPDATE`)
- **Constraints & Indexes:** `130` constraints (`PRIMARY KEY`, `FOREIGN KEY`, `UNIQUE`, `CHECK`) and `141` indexes in `public`
- **RLS & PostgREST Privileges:** `rowsecurity = true` on all `34` application tables (`false` only on `schema_migrations`); `0` privileges granted to `anon`, `authenticated`, or `public` in `information_schema.role_table_grants`.

---

## 4. Migration History Findings

| Metric | Expected (`57a0006`) | Expected (`44e3520`) | Live Supabase | Status |
| :--- | :---: | :---: | :---: | :--- |
| Embedded / Tracked Migrations | `38` (`001`–`038`) | `37` (`001`–`037`) | `37` (`001`–`037`) | **MISSING `038`** (vs. `57a0006`) |
| Checksum Integrity (`001`–`037`) | SHA-256 exact match | SHA-256 exact match | **37/37 exact match** (applied `2026-11-24T20:02:30Z`) | **PASS** |
| Extra / Unknown Migrations | `0` | `0` | `0` | **PASS** |

---

## 5. Schema Comparison

| Domain / Object Group | Classification | Verification Evidence |
| :--- | :---: | :--- |
| **Migrations `001`–`037` Tables (`34` + `schema_migrations`)** | **PASS** | `Missing 001..037 tables: []`, `Extra tables: []` |
| **All `ALTER TABLE ... ADD COLUMN` (`001`–`037`)** | **PASS** | `Missing ALTER ADD COLUMN from 001..037: []`; all `models/*.go` `db` tags present |
| **Authentication & Authorization (`sessions`, `admin_credentials`, `students`, `teachers`, `parents`)** | **PASS** | `sessions.token` is `text` PK with `idx_sessions_user_id` & `idx_sessions_expires_at`; `admin_credentials` has `account_id` PK, `password_hashed`, `avatar_path`; case-insensitive `lower(...)` unique/lookup indexes present on `students`, `teachers`, `parents` |
| **Password Reset & Account Activation (`password_reset_tokens`, `account_activation_tokens`, `parent_activation_tokens`)** | **PASS** | All `token_hash` unique constraints, `role` check constraints, `used_at`/`invalidated_at`/`expires_at` columns, and lookup indexes match `025`, `030`, `035` |
| **Student Registration & Admission Docs (`students`, `admission_notifications`, `academic_sessions`)** | **PASS** | `registration_open`, `academic_result_path`, exception columns/checks, `students_status_check`, `student_reg_number_seq`, and `admission_notifications` FK (`ON DELETE RESTRICT`) all present |
| **Fee & Legacy Payment Records (`fee_structures`, `payments`)** | **PASS** (for `001`–`037`) | `unique_fee_structure`, `idx_payments_reference_unique`, `payments_amount_paid_check`, `payments_payment_status_check`, `payments_approval_status_check`, and FKs (`student_id` `RESTRICT`, `academic_session_id`/`term_id` `SET NULL`) match `010`, `022`, `032` |
| **Audit Logs (`result_audit_logs`, `result_deletions`, `payment_approval_events`)** | **PASS** | All 3 tables present; `payment_approval_events` FK (`ON DELETE RESTRICT`) and immutability triggers (`BEFORE UPDATE`, `BEFORE DELETE`) verified active |
| **Sequences (`32`), Functions (`2`), Triggers (`5`) from `001`–`037`** | **PASS** | Zero missing sequences, functions, or triggers from `001`–`037` |
| **RLS & PostgREST Lockdown** | **PASS** | RLS enabled on 34/34 application tables; 0 grants to `anon`/`authenticated`/`public` |
| **Migration `038` Payment Charging & Split Settlement Objects** | **MISSING** | `payment_settlements` table, 7 `payments` columns, `chk_payments_gross_equality`, 3 indexes, 2 functions, and 2 triggers do not exist in Supabase |
| **Live Production Data Equivalence vs. Neon** | **UNVERIFIED** | Strictly out of scope (Neon connection/inspection prohibited by audit rules) |

---

## 6. Deployed Application Compatibility Findings

Git history inspection confirmed:
- **Deployed Commit (from prior Render audit):** `44e3520` (`Merge pull request #2 from Derixona/migration/react-to-html-css-js`, tip of `origin/main`).
- **Current Local Commit:** `57a0006` (`improvement`).
- **Schema Changes Between `44e3520` and `57a0006`:** Only [038_payment_charging_engine.sql](file:///home/student/Richsteve-website/backend/migrations/038_payment_charging_engine.sql) was added. (`notices.go` and `gallery.go` queries changed behaviorally, e.g., soft-archiving notices with `status = 'archived'`, using columns and `notices_status_check` values already added in `027`/`034`/`037`.)
- **Compatibility Matrix:**
  - `44e3520` vs. current Supabase (`001`–`037`): **Compatible** (embedded migrations `001`–`037` all match).
  - `44e3520` vs. Supabase *after* applying `038`: **Compatible** (`44e3520`'s `PendingMigrations` only checks `001`–`037`, and `038`'s `trg_payments_kobo_sync` trigger backfills `principal_kobo`/`gross_amount_kobo` on legacy `payments` inserts).
  - `57a0006` vs. current Supabase (`001`–`037`): **INCOMPATIBLE AT BOOT** — `VerifySchemaCurrent` fails startup (`log.Fatal`) when `038` is unapplied.

---

## 7. Missing or Incompatible Objects

All missing objects belong exclusively to unapplied [038_payment_charging_engine.sql](file:///home/student/Richsteve-website/backend/migrations/038_payment_charging_engine.sql):

| Object Type | Missing Object Name | Impact |
| :--- | :--- | :--- |
| **Table** | `payment_settlements` | Split-settlement ledger unavailable |
| **Columns (`payments`)** | `principal_kobo`, `total_charges_kobo`, `gross_amount_kobo`, `currency`, `config_version`, `calculation_snapshot`, `settlement_mode` | `57a0006` charging columns absent (`InitMigration038Check` falls back to legacy mode, but `VerifySchemaCurrent` blocks startup) |
| **Check Constraint** | `chk_payments_gross_equality` | Gross = principal + charges DB invariant missing |
| **Indexes** | `idx_payment_settlements_payment_id`, `idx_payment_settlements_status`, `idx_payment_settlements_ref` | Missing settlement lookup/uniqueness indexes |
| **Functions** | `trg_payments_sync_kobo()`, `set_payment_settlements_updated_at()` | Missing kobo sync & timestamp helpers |
| **Triggers** | `trg_payments_kobo_sync` (`payments`), `trg_payment_settlements_updated_at` (`payment_settlements`) | Missing automatic legacy insert sync & `updated_at` trigger |

*(No `INCOMPATIBLE` or `EXTRA` objects were found.)*

---

## 8. Connection Readiness

Inspected `DATABASE_URL` structure in `backend/.env` (credentials redacted) and verified live via `psql \conninfo`:

| Parameter | Expected | Observed Live | Status |
| :--- | :--- | :--- | :---: |
| **Connection Mode** | Session Pooler | `aws-1-eu-west-2.pooler.supabase.com` (IPv4 `13.43.174.140`) | **PASS** |
| **Port** | `5432` | `5432` | **PASS** |
| **Database** | `postgres` | `postgres` | **PASS** |
| **SSL Mode** | `sslmode=require` | `SSL Connection: true`, `TLSv1.3`, `TLS_AES_256_GCM_SHA384` (client-to-Supavisor)* | **PASS** |
| **User / Project Ref** | `postgres.<project_ref>` | `postgres.izrigzzevjhkhgsgnmxg` (`Superuser: off`) | **PASS** |
| **Backend Pool Config** | Bounded pool in [db.go](file:///home/student/Richsteve-website/backend/database/db.go#L108-L119) | Defaults: `MaxOpenConns=5`, `MaxIdleConns=2`, `ConnMaxLifetime=5m`, `ConnMaxIdleTime=2m` (overridable via `DB_*` env vars; docs recommend `10/5/10m/5m`) | **PASS** |

*\*Note: `pg_stat_ssl` inside PostgreSQL reports `ssl: false` on `pg_backend_pid()` because Supavisor terminates external `TLSv1.3` at the pooler edge and connects locally inside Supabase's infrastructure. Client-to-pooler transport is confirmed `TLSv1.3`.*

---

## 9. Risks and Outstanding Blockers

1. **Unapplied Migration `038` (`P0`):** `57a0006` cannot start in production until `038_payment_charging_engine.sql` is executed with explicit owner authorization.
2. **35 vs. 36 Table Expectation Gap:** Previous communications reported 36 tables; only 35 exist today because `038` is unapplied.
3. **Operational Cutover Gap (Neon -> Supabase):** Because Render's live `44e3520` service currently uses Neon (`*.neon.tech`), switching `DATABASE_URL` to Supabase switches the application onto the fresh Supabase database (where historical Neon data migration was cancelled). Before cutting over, the owner must confirm via authorized operational checks that Supabase's baseline data (academic session/term, classes, fee structures, any active user/payment expectations, and `admin_credentials`) aligns with school operations.
4. **Pending Phase 36.2 External Blockers:** Paystack Test Mode subaccount & `charging_service.go` silent-fallback fix, Cloudinary PDF delivery setting, and Brevo IP allowlisting remain unresolved separately from Supabase schema readiness.

---

## 10. Final Recommendation

**Verdict:** **`NOT READY — REMEDIATION REQUIRED.`**

### Evidence Supporting Verdict
While Supabase's `001`–`037` schema, checksums, RLS posture, PostgREST lockdown, and `TLSv1.3` Session Pooler connectivity (`aws-1-eu-west-2.pooler.supabase.com:5432/postgres`) all pass cleanly, **Migration `038_payment_charging_engine.sql` is missing** (35 base tables exist in `public` rather than the reported 36), causing **16 missing objects** and preventing the current codebase (`57a0006`) from booting under `VerifySchemaCurrent`.

### Required Remediation Steps (Do Not Execute Without Separate Owner Authorization)
1. Confirm Supabase backup/point-in-time recovery snapshot availability in Supabase Dashboard.
2. With explicit owner authorization, apply Migration `038` to Supabase (`cd backend && go run . -migrate -confirm-production-migration`), which is backward-compatible with `44e3520` and required by `57a0006`.
3. Re-run read-only metadata verification to confirm `36` `public` base tables (`payment_settlements` present), `38/38` `schema_migrations` rows, and `0` pending migrations.
4. Confirm operational cutover readiness (active session/term, fee structures, and Render environment variables) alongside clearing the Phase 36.2 external service blockers before switching Render's `DATABASE_URL` to Supabase.
