# Phase 31 — Database Migration Reconciliation

**Project:** Richsteve Academy (RCCU) School Management System  
**Document:** Database Schema, Migration Chain, and Draft Reconciliation  
**Location:** [`backend/migrations/`](file:///home/learn2earnlab/Richsteve-website/backend/migrations/) & Root Directory Drafts  

---

## 1. Migration Chain Status

The Richsteve Academy database uses an ordered, sequential SQL migration runner managed by [`backend/database/migrate.go`](file:///home/learn2earnlab/Richsteve-website/backend/database/migrate.go) that reads scripts embedded into the binary via [`backend/migrations/embed.go`](file:///home/learn2earnlab/Richsteve-website/backend/migrations/embed.go).

### Applied Migrations (001–024):
1. `001_core_tables.sql` — Base tables: `students`, `teachers`, `admin_users`, `academic_sessions`, `terms`, `classes`, `subjects`.
2. `002_academic_structure.sql` — Academic relationships and constraints.
3. `003_parent_child_relationships.sql` — `parents` table and `parent_children` junction table.
4. `004_result_publication_tracking.sql` — `results` table and publication status flags.
5. `005_teacher_attendance.sql` — Teacher check-in tracking.
6. `006_seed_data.sql` — Initial classes, subjects, and system administrator seed.
7. `007_jwt_sessions.sql` — Revocation table for invalidated tokens.
8. `008_class_structure_simplification.sql` — Normalization of class levels.
9. `009_student_lifecycle_and_promotion.sql` — Promotion state tracking.
10. `010_payments_paystack_and_fees.sql` — `payments`, `fee_structures`, Paystack transaction references.
11. `011_admin_credential_overrides.sql` — Password hash overrides for administrative users.
12. `012_result_deletion_audit.sql` — Audit trail for score deletions.
13. `013_profile_and_departure.sql` — Avatar path columns and student exit metadata.
14. `014_public_student_registration.sql` — Applicant registration tracking.
15. `015_departure_history_and_indexes.sql` — Performance indexes for student search.
16. `016_registration_window.sql` — Session registration open/close boolean toggles.
17. `017_restore_official_classes.sql` — Class naming standardization.
18. `018_result_remarks.sql` — Teacher and principal remark columns.
19. `019_teacher_assignments_and_attendance_audit.sql` — `teacher_assignments (teacher_id, class_id, subject_id)`.
20. `020_public_feedback.sql` — Public feedback submissions.
21. `021_restore_official_class_list.sql` — Re-alignment of official nursery, primary, and secondary classes.
22. `022_add_payment_approval_status.sql` — Payment status workflow (`pending`, `approved`, `rejected`).
23. `023_sms_notifications.sql` — Outgoing Brevo SMS audit log.
24. `024_restore_official_class_list.sql` — Final class list consolidation.

---

## 2. Draft Migration Inventory (Pending User Approval)

The following 3 draft migrations exist in the workspace root. In accordance with safety rules, they **HAVE NOT** been executed against the live Neon PostgreSQL database and remain uncommitted to `backend/migrations/`:

### A. `migration_025_draft.sql` (Parent Automation & Multi-Child Linkage)
- **Scope:** Creates automated guardian profile linkage triggers and family code tracking.
- **Safety Analysis:**
  - Uses `IF NOT EXISTS` for all column additions.
  - Adds index `idx_parent_children_parent` and `idx_parent_children_student`.
  - Transaction-safe (`BEGIN ... COMMIT`).
- **Status:** **PENDING USER APPROVAL**

### B. `migration_026_draft.sql` (Student Onboarding & Passport Enforcements)
- **Scope:** Adds `first_login_completed_at TIMESTAMP`, `passport_photo_url TEXT`, and onboarding state audit columns to `students`.
- **Safety Analysis:**
  - Backward compatible: Existing active students are backfilled with `first_login_completed_at = NOW()` where `is_first_login = false`.
  - Transaction-safe.
- **Status:** **PENDING USER APPROVAL**

### C. `migration_027_draft.sql` (Academic Management, Attendance, & Digital Noticeboard)
- **Scope:** Formalizes tables for `class_teacher_assignments`, `student_attendance`, and `notices`.
- **Safety Analysis:**
  - Schema definition:
    ```sql
    CREATE TABLE IF NOT EXISTS class_teacher_assignments (
        id SERIAL PRIMARY KEY,
        teacher_id INT NOT NULL REFERENCES teachers(id) ON DELETE CASCADE,
        class_id INT NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
        assigned_by TEXT NOT NULL,
        assigned_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
        CONSTRAINT uq_class_teacher UNIQUE (class_id)
    );

    CREATE TABLE IF NOT EXISTS student_attendance (
        id SERIAL PRIMARY KEY,
        student_id INT NOT NULL REFERENCES students(id) ON DELETE CASCADE,
        class_id INT NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
        date DATE NOT NULL,
        morning_present BOOLEAN NOT NULL DEFAULT FALSE,
        closing_present BOOLEAN NOT NULL DEFAULT FALSE,
        recorded_by INT REFERENCES teachers(id) ON DELETE SET NULL,
        created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
        CONSTRAINT uq_student_date UNIQUE (student_id, date)
    );

    CREATE TABLE IF NOT EXISTS notices (
        id SERIAL PRIMARY KEY,
        subject VARCHAR(255) NOT NULL,
        content TEXT NOT NULL,
        category VARCHAR(50) NOT NULL,
        audience VARCHAR(50) NOT NULL DEFAULT 'all',
        status VARCHAR(20) NOT NULL DEFAULT 'published',
        author_id INT NOT NULL,
        author_name VARCHAR(100) NOT NULL,
        author_role VARCHAR(50) NOT NULL,
        pinned BOOLEAN NOT NULL DEFAULT FALSE,
        expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
        created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
        updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
    );
    ```
  - Defensive runtime fallback: [`backend/helpers/academic_management.go`](file:///home/learn2earnlab/Richsteve-website/backend/helpers/academic_management.go) ensures these tables exist gracefully even before formal migration commitment.
- **Status:** **PENDING USER APPROVAL**

---

## 3. Production Deployment Guidelines

> [!CAUTION]
> Under no circumstances should `AUTO_MIGRATE=true` be set in Render production without prior database backup on Neon.
> Once the administrator approves drafts 025, 026, and 027, they should be renamed to `025_parent_automation.sql`, `026_student_onboarding.sql`, and `027_academic_management.sql` inside `backend/migrations/` and deployed during a scheduled maintenance window.

