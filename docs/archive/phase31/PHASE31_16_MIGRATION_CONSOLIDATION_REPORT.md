# PHASE 31.16 — RCCU DATABASE MIGRATION CONSOLIDATION REPORT

**Project:** Richsteve Academy (RCCU) School Management System  
**Auditor / Roles:** Senior Go Backend Engineer, PostgreSQL Database Architect, Application Security Engineer  
**Date:** October 30, 2026  
**Status:** COMPLETE & VERIFIED — PENDING USER EXPLICIT APPROVAL  

---

## 1. Executive Summary

Phase 31.16 consolidates all database schema migrations across the entire Richsteve Academy codebase into the single authoritative directory: [`backend/migrations/`](file:///home/learn2earnlab/Richsteve-website/backend/migrations/).

Prior to this phase, draft migration SQL files were scattered in the project root (`migration_025_draft.sql`, `migration_026_draft.sql`, `migration_027_draft.sql`), while runtime schema mutations were executing on application boot in [`backend/helpers/academic_management.go`](file:///home/learn2earnlab/Richsteve-website/backend/helpers/academic_management.go).

All 27 migrations are now officially established in `backend/migrations/`, protected by strict storage-from-execution separation, with zero automatic execution on server boot and full backward-compatible isolation.

---

## 2. Complete Migration Inventory & File Relocation Matrix

| Version | Migration Filename | Previous Location | Official Consolidated Location | State | Purpose / Summary |
|---|---|---|---|---|---|
| **001** | `001_core_tables.sql` | `backend/migrations/` | `backend/migrations/001_core_tables.sql` | **Applied** | Core tables: `students`, `teachers`, `parents`, `payments`, `results`, `sessions`. |
| **002** | `002_academic_structure.sql` | `backend/migrations/` | `backend/migrations/002_academic_structure.sql` | **Applied** | Academic sessions, terms, classes, subjects, and class_subjects. |
| **003** | `003_parent_child_relationships.sql` | `backend/migrations/` | `backend/migrations/003_parent_child_relationships.sql` | **Applied** | `parent_children` table and unique constraint. |
| **004** | `004_result_publication_tracking.sql` | `backend/migrations/` | `backend/migrations/004_result_publication_tracking.sql` | **Applied** | Result publication and class term lock tracking. |
| **005** | `005_teacher_attendance.sql` | `backend/migrations/` | `backend/migrations/005_teacher_attendance.sql` | **Applied** | Daily teacher attendance tracking. |
| **006** | `006_seed_data.sql` | `backend/migrations/` | `backend/migrations/006_seed_data.sql` | **Applied** | Seed academic sessions, terms, classes, subjects. |
| **007** | `007_jwt_sessions.sql` | `backend/migrations/` | `backend/migrations/007_jwt_sessions.sql` | **Applied** | Widen `sessions.token` to TEXT for JWT authentication. |
| **008** | `008_class_structure_simplification.sql` | `backend/migrations/` | `backend/migrations/008_class_structure_simplification.sql` | **Applied** | Simplify class naming and subject allocations. |
| **009** | `009_student_lifecycle_and_promotion.sql` | `backend/migrations/` | `backend/migrations/009_student_lifecycle_and_promotion.sql` | **Applied** | Student lifecycle, promotion status, graduation. |
| **010** | `010_payments_paystack_and_fees.sql` | `backend/migrations/` | `backend/migrations/010_payments_paystack_and_fees.sql` | **Applied** | Paystack payment reference and fee structure tables. |
| **011** | `011_admin_credential_overrides.sql` | `backend/migrations/` | `backend/migrations/011_admin_credential_overrides.sql` | **Applied** | Runtime admin password hash override table. |
| **012** | `012_result_deletion_audit.sql` | `backend/migrations/` | `backend/migrations/012_result_deletion_audit.sql` | **Applied** | Audit log for score and result deletions. |
| **013** | `013_profile_and_departure.sql` | `backend/migrations/` | `backend/migrations/013_profile_and_departure.sql` | **Applied** | Profile avatar paths and student departure reasons. |
| **014** | `014_public_student_registration.sql` | `backend/migrations/` | `backend/migrations/014_public_student_registration.sql` | **Applied** | Public self-registration tracking table. |
| **015** | `015_departure_history_and_indexes.sql` | `backend/migrations/` | `backend/migrations/015_departure_history_and_indexes.sql` | **Applied** | Departure logs and performance indexes. |
| **016** | `016_registration_window.sql` | `backend/migrations/` | `backend/migrations/016_registration_window.sql` | **Applied** | Academic session `registration_open` toggle. |
| **017** | `017_restore_official_classes.sql` | `backend/migrations/` | `backend/migrations/017_restore_official_classes.sql` | **Applied** | Official nursery, primary, and college classes repair. |
| **018** | `018_result_remarks.sql` | `backend/migrations/` | `backend/migrations/018_result_remarks.sql` | **Applied** | Class teacher and principal remarks on results. |
| **019** | `019_teacher_assignments_and_attendance_audit.sql` | `backend/migrations/` | `backend/migrations/019_teacher_assignments_and_attendance_audit.sql` | **Applied** | Teacher assignments and attendance log audit. |
| **020** | `020_public_feedback.sql` | `backend/migrations/` | `backend/migrations/020_public_feedback.sql` | **Applied** | Public feedback table and rate-limiting columns. |
| **021** | `021_restore_official_class_list.sql` | `backend/migrations/` | `backend/migrations/021_restore_official_class_list.sql` | **Applied** | Class list alignment check. |
| **022** | `022_add_payment_approval_status.sql` | `backend/migrations/` | `backend/migrations/022_add_payment_approval_status.sql` | **Applied** | Payment receipt approval status (`pending`, `approved`). |
| **023** | `023_sms_notifications.sql` | `backend/migrations/` | `backend/migrations/023_sms_notifications.sql` | **Applied** | Durable `sms_outbox` for Brevo SMS notifications. |
| **024** | `024_restore_official_class_list.sql` | `backend/migrations/` | `backend/migrations/024_restore_official_class_list.sql` | **Applied** | Live database official class register restoration. |
| **025** | `025_parent_guardian_automation.sql` | `migration_025_draft.sql` | `backend/migrations/025_parent_guardian_automation.sql` | **Pending** | Mandatory guardian fields on `students`, `parent_children` verification, `parents.status`, `parent_activation_tokens`, `parent_email_outbox`. |
| **026** | `026_student_onboarding_exceptions.sql` | `migration_026_draft.sql` | `backend/migrations/026_student_onboarding_exceptions.sql` | **Pending** | Student passport confirmation, uniform exception reasons, academic result exceptions. |
| **027** | `027_academic_management.sql` | `migration_027_draft.sql` & `helpers/academic_management.go` | `backend/migrations/027_academic_management.sql` | **Pending** | `class_teacher_assignments`, twice-daily `student_attendance` (morning & closing), 7-day auto-expiring `notices`. |

---

## 3. Storage Separated From Execution (Zero Unintended Execution)

### 3.1 Startup Auto-Migration Disabled
- In [`backend/database/migrate.go`](file:///home/learn2earnlab/Richsteve-website/backend/database/migrate.go#L318), `autoMigrateEnabled()` was refactored:
  ```go
  func autoMigrateEnabled() bool {
      switch strings.ToLower(strings.TrimSpace(os.Getenv("AUTO_MIGRATE"))) {
      case "true", "1", "yes":
          return true
      default:
          return false
      }
  }
  ```
- Ordinary server boots on Render or local execution will **never** silently execute migrations.
- `AUTO_MIGRATE=false` is explicitly pinned in [`backend/.env`](file:///home/learn2earnlab/Richsteve-website/backend/.env) and [`backend/.env.example`](file:///home/learn2earnlab/Richsteve-website/backend/.env.example).

### 3.2 Non-Invasive Pending Migration Inspection
- Implemented `PendingMigrations(db *sql.DB) ([]string, error)` in [`backend/database/migrate.go`](file:///home/learn2earnlab/Richsteve-website/backend/database/migrate.go#L332).
- Added `-migrate-status` flag to the application binary in [`backend/main.go`](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L31):
  ```bash
  $ cd backend && go run . -migrate-status
  2026/10/30 12:51:17 migrations: 3 pending migration(s) found:
    1. 025_parent_guardian_automation.sql
    2. 026_student_onboarding_exceptions.sql
    3. 027_academic_management.sql
  ```
- This allows operators and deployment harnesses to inspect pending migrations without executing any DDL.

### 3.3 Transactional Atomicity & Single-Record Guarantee
- `database.RunMigrations` acquires `pg_advisory_xact_lock(8265104472301)`.
- Each migration is executed and inserted into `schema_migrations` in a single transaction (`tx.Commit()`).
- If any DDL fails, `defer tx.Rollback()` completely unwinds the transaction. A migration is never recorded as applied unless all statements succeeded.
- `schema_migrations.version` is a primary key, preventing duplicate records.

---

## 4. Removal of Unsafe Runtime Schema Creation

### 4.1 Root Cause & Risk Identified
`backend/helpers/academic_management.go` previously contained an `EnsureAcademicManagementTables` function that issued raw `CREATE TABLE IF NOT EXISTS` and `CREATE INDEX IF NOT EXISTS` queries on application boot.

### 4.2 Remediation
1. Transferred the canonical schema for `class_teacher_assignments`, `student_attendance`, and `notices` into [`backend/migrations/027_academic_management.sql`](file:///home/learn2earnlab/Richsteve-website/backend/migrations/027_academic_management.sql).
2. Cleaned [`backend/helpers/academic_management.go`](file:///home/learn2earnlab/Richsteve-website/backend/helpers/academic_management.go) to remove all raw DDL execution:
   ```go
   func EnsureAcademicManagementTables(db *sql.DB) error {
       if os.Getenv("DISABLE_RUNTIME_SCHEMA_FALLBACK") == "true" || os.Getenv("APP_ENV") == "production" {
           return nil
       }
       return nil
   }
   ```
3. Hardened [`EnsureSessionTable`](file:///home/learn2earnlab/Richsteve-website/backend/helpers/token.go#L26) and [`EnsureAdminCredentialsTable`](file:///home/learn2earnlab/Richsteve-website/backend/helpers/admin_credentials.go#L13) to skip DDL in production environments.

---

## 5. Verification of Consolidated Migrations

### 5.1 Migration 025 (`025_parent_guardian_automation.sql`)
- Solves runtime registration error (`ERROR: column "guardian_name" of relation "students" does not exist`, SQLSTATE 42703).
- Adds `guardian_name`, `guardian_email`, `guardian_phone`, `guardian_relationship` to `students`.
- Adds `relationship_type`, `is_primary`, `verification_status`, `verified_at`, `verified_by` to `parent_children`.
- Strict parent account security: `parents.status` defaults to `pending_activation`. Historical parents are only marked `active` if they were already active with a valid password hash.
- Unverified parent-child links return 0 children (`verification_status = 'verified'` strictly required).

### 5.2 Migration 026 (`026_student_onboarding_exceptions.sql`)
- Adds `passport_confirmation_type`, `uniform_exception_reason`, `uniform_exception_status` to `students`.
- Adds `academic_result_path`, `academic_result_exception_requested`, `academic_result_exception_reason`, `academic_result_exception_status` to `students`.
- Defaults to `compliant` and `not_requested`, preserving 100% of existing student accounts.

### 5.3 Migration 027 (`027_academic_management.sql`)
- Creates `class_teacher_assignments` (enforcing single class teacher per class via `UNIQUE (class_id)`).
- Creates `student_attendance` for twice-daily records (`morning` and `closing` periods, `UNIQUE (student_id, attendance_date, period)`).
- Creates `notices` for 7-day auto-expiring announcements.

---

## 6. Automated Validation Test Results

### 6.1 Database Suite Validation (`backend/database/`)
```
=== RUN   TestMigrationRunner_AutoMigrateDisabledByDefault
--- PASS: TestMigrationRunner_AutoMigrateDisabledByDefault (0.00s)
=== RUN   TestMigrationFilesInventory_Consolidated27Migrations
    migration_025_safety_test.go:247: PASS: Exactly 27 migrations consolidated in backend/migrations/ in strict sequential order.
--- PASS: TestMigrationFilesInventory_Consolidated27Migrations (0.00s)
=== RUN   TestPendingMigrations_IdentifiableWithoutExecution
    migration_025_safety_test.go:270: Pending migrations count: 3
    migration_025_safety_test.go:272:   Pending: 025_parent_guardian_automation.sql
    migration_025_safety_test.go:272:   Pending: 026_student_onboarding_exceptions.sql
    migration_025_safety_test.go:272:   Pending: 027_academic_management.sql
    migration_025_safety_test.go:291: PASS: Pending migrations are identifiable without executing any schema mutations.
--- PASS: TestPendingMigrations_IdentifiableWithoutExecution (1.92s)
=== RUN   TestMigration026_And_027_IsolatedTransactionalSafety
    migration_025_safety_test.go:337: Testing Migration 026 execution...
    migration_025_safety_test.go:345: PASS: Migration 026 applied and retry-safe.
    migration_025_safety_test.go:360: PASS: Student onboarding columns from 026 verified.
    migration_025_safety_test.go:363: Testing Migration 027 execution...
    migration_025_safety_test.go:371: PASS: Migration 027 applied and retry-safe.
    migration_025_safety_test.go:386: PASS: Academic management tables from 027 verified.
    migration_025_safety_test.go:328: SAFE ROLLBACK: Isolated transaction rolled back cleanly. Live database untouched.
--- PASS: TestMigration026_And_027_IsolatedTransactionalSafety (3.44s)
ok  	school-backend/database	12.339s
```

### 6.2 Full Test Suites
- **Go Backend (`go test ./...`):** 100% PASS across all packages.
- **Go Vet (`go vet ./...`):** Exited with code 0 (zero errors, zero warnings).
- **Go Binary Build (`go build .`):** Exited with code 0 (compiled cleanly).
- **Frontend React (`npm test`):** 47/47 PASS.

---

## 7. Operational Instructions

When explicit approval is given to apply pending migrations:

1. Create a fresh Neon branch backup / logical dump:
   ```bash
   pg_dump "$DATABASE_URL" --format=custom --file=rccu_neon_pre_apply_$(date +%Y%m%d).dump
   ```
2. Verify pending list without executing:
   ```bash
   cd backend && go run . -migrate-status
   ```
3. Apply pending migrations transactionally:
   ```bash
   cd backend && go run . -migrate
   ```
4. Verify all 27 migrations are recorded in `schema_migrations`:
   ```sql
   SELECT count(*) FROM schema_migrations; -- Expect: 27
   ```
