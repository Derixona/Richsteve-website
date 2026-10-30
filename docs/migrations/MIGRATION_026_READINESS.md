# MIGRATION 026 READINESS REPORT

**Migration File:** `backend/migrations/026_student_onboarding_exceptions.sql`  
**Purpose:** Student Onboarding Academic Result Exceptions and Audit Logging  
**Authoritative Location:** `backend/migrations/`  
**Target Database:** `Richsteve_school` (Neon PostgreSQL 18.6)  
**Status:** CONSOLIDATED & PENDING EXECUTION (AWAITS MIGRATION 025 COMPLETION)  

---

## 1. Migration Overview & Objective

Migration 026 enables administrative exceptions for student onboarding. In cases where an applicant transfers without previous formal report cards (e.g. transfer from informal nursery or non-digitized rural school), an administrator or admissions officer can grant an onboarding exception with mandatory audit remarks.

---

## 2. Database Objects Created / Modified

| Object Type | Object Name | Change Details |
| :--- | :--- | :--- |
| **Column** | `students.result_exception_granted` | `BOOLEAN NOT NULL DEFAULT FALSE` |
| **Column** | `students.result_exception_reason` | `TEXT DEFAULT ''` |
| **Column** | `students.result_exception_by` | `INTEGER REFERENCES teachers(id) ON DELETE SET NULL` |
| **Column** | `students.result_exception_at` | `TIMESTAMPTZ DEFAULT NULL` |
| **Index** | `idx_students_result_exception` | Index on `result_exception_granted` |

---

## 3. Dependencies & Safety Guardrails

- **Prerequisite:** Migration 025 must be successfully applied first.
- **Safety Check:** Verified in `TestMigration026_And_027_IsolatedTransactionalSafety` within `backend/database/migration_025_safety_test.go`.
- **Target Execution Command:**
  ```bash
  cd backend && go run . -migrate -migrate-target 026_student_onboarding_exceptions.sql
  ```
- **Current Status:** Not yet authorized. Migration 025 must be applied and validated first.

