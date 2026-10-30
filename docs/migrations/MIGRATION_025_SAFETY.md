# MIGRATION 025 SAFETY & EXECUTION REPORT

**Migration File:** `backend/migrations/025_parent_guardian_automation.sql`  
**Purpose:** Parent / Guardian Account Automation, Mandatory Guardian Fields, and Outbox Queue  
**Authoritative Location:** `backend/migrations/`  
**Target Database:** `Richsteve_school` (Neon PostgreSQL 18.6)  
**Status:** FULLY VERIFIED & PENDING AUTHORIZATION (NOT EXECUTED ON PRODUCTION)  

---

## 1. Migration Overview & Objective

Migration 025 provides automated provisioning of parent/guardian accounts upon student admission, introduces required guardian contact details to student records, implements multi-child relationship verification tracking, and establishes a durable transactional outbox queue for parent activation emails.

---

## 2. Database Objects Created / Modified

| Object Type | Object Name | Change Details |
| :--- | :--- | :--- |
| **Column** | `students.guardian_name` | `VARCHAR(150) NOT NULL DEFAULT ''` |
| **Column** | `students.guardian_email` | `VARCHAR(150) NOT NULL DEFAULT ''` |
| **Column** | `students.guardian_phone` | `VARCHAR(30) NOT NULL DEFAULT ''` |
| **Column** | `students.guardian_relationship` | `VARCHAR(50) NOT NULL DEFAULT 'Parent'` |
| **Column** | `parents.status` | `VARCHAR(30) NOT NULL DEFAULT 'pending_activation'` |
| **Column** | `parents.activated_at` | `TIMESTAMPTZ DEFAULT NULL` |
| **Column** | `parent_children.relationship_type` | `VARCHAR(50) NOT NULL DEFAULT 'Parent'` |
| **Column** | `parent_children.is_primary` | `BOOLEAN NOT NULL DEFAULT TRUE` |
| **Column** | `parent_children.verification_status`| `VARCHAR(50) NOT NULL DEFAULT 'pending_verification'` |
| **Column** | `parent_children.verified_at` | `TIMESTAMPTZ DEFAULT NULL` |
| **Column** | `parent_children.verified_by` | `INTEGER REFERENCES teachers(id) ON DELETE SET NULL` |
| **Table** | `parent_activation_tokens` | Stores one-time tokens for initial parent account activation |
| **Table** | `parent_email_outbox` | Durable transactional queue for asynchronous parent onboarding mail |
| **Index** | `idx_parent_activation_tokens_token` | B-tree index on token hash |
| **Index** | `idx_parent_email_outbox_status` | Filter index for pending outbox dispatch |

---

## 3. Pre-Migration Verification & Test Evidence

All checks have been executed against isolated schemas and live test databases:

1. **Transaction Isolation:**
   - Migration executes within an atomic transaction.
   - Verified via `TestMigration025_IsolatedTransactionalSafety`: rolls back cleanly if any failure occurs; zero side effects.
2. **Idempotency & Re-run Safety:**
   - Every `ALTER TABLE` and `CREATE TABLE` uses `IF NOT EXISTS` or conditional blocks.
   - Executing Migration 025 consecutively passes with zero errors.
3. **Restoration into Recovery Environment:**
   - Verified in `TestBackupRestoration_IntoIsolatedRecoveryEnvironment`.
   - Baseline restored, existing production records restored, Migration 025 applied, zero data loss verified.
4. **Boundary Isolation:**
   - Verified in `TestTargetedMigration_025_Excludes_026_027`.
   - `RunMigrationsUpTo(db, "025_parent_guardian_automation.sql")` isolates 025 and skips 026/027.
5. **Child Access Restriction:**
   - Verified that unverified relationships (`verification_status != 'verified'`) return 0 children in student queries.

---

## 4. Execution Command (Awaiting User Authorization)

When explicitly approved, execute:
```bash
cd backend && go run . -migrate -migrate-target 025_parent_guardian_automation.sql
```
This applies Migration 025 and halts immediately before 026.

