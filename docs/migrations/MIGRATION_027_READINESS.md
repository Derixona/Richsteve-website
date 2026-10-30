# MIGRATION 027 READINESS REPORT

**Migration File:** `backend/migrations/027_academic_management.sql`  
**Purpose:** Academic Management Tables, Class Teacher Assignments, Attendance & Digital Noticeboard  
**Authoritative Location:** `backend/migrations/`  
**Target Database:** `Richsteve_school` (Neon PostgreSQL 18.6)  
**Status:** CONSOLIDATED & PENDING EXECUTION (AWAITS MIGRATION 026 COMPLETION)  

---

## 1. Migration Overview & Objective

Migration 027 creates dedicated database tables for Phase 29 academic management capabilities:
1. `class_teacher_assignments`: Assigns specific teachers as primary or assistant class managers for a term.
2. `student_attendance`: Daily student attendance records (present, absent, late, excused).
3. `notices`: Official digital noticeboard announcements pinned or broadcast to portals.

---

## 2. Database Objects Created

| Table / Object | Primary Columns | Constraints / Indexes |
| :--- | :--- | :--- |
| `class_teacher_assignments` | `id`, `class_name`, `teacher_id`, `session`, `term`, `is_primary`, `created_at` | Unique on `(class_name, session, term, teacher_id)`; foreign key to `teachers(id)`. |
| `student_attendance` | `id`, `student_id`, `class_name`, `date`, `status`, `remarks`, `marked_by`, `created_at` | Unique on `(student_id, date)`; foreign key to `students(id)` and `teachers(id)`. |
| `notices` | `id`, `title`, `content`, `target_role`, `category`, `is_pinned`, `expires_at`, `created_by`, `created_at` | Foreign key to `teachers(id)`; filter indexes on `target_role` and `is_pinned`. |

---

## 3. Dependencies & Safety Guardrails

- **Prerequisites:** Migrations 025 and 026 must be applied first.
- **Runtime DDL Elimination:** Verified that `backend/helpers/academic_management.go` does not execute dynamic raw DDL when `DISABLE_RUNTIME_SCHEMA_FALLBACK=true`.
- **Target Execution Command:**
  ```bash
  cd backend && go run . -migrate -migrate-target 027_academic_management.sql
  ```
- **Current Status:** Not yet authorized.

