# Richsteve Academy — Neon to Supabase Migration
## Report 04: Database Schema & Migration Architecture

**Scope:** Exhaustive catalog of database tables, constraints, migration ledger mechanics, and schema compatibility with Supabase.

---

### 1. Migration Ledger Mechanics (`schema_migrations`)

The application tracks database versions using a dedicated table:
```sql
CREATE TABLE IF NOT EXISTS schema_migrations (
    version VARCHAR(255) PRIMARY KEY,
    checksum VARCHAR(64) NOT NULL,
    applied_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
```
- Each migration file in `backend/migrations/` is hashed with SHA-256.
- The migration runner checks whether `version` exists and compares `checksum` against recorded entries.
- All migrations are executed within an advisory-locked transaction (`pg_advisory_xact_lock`).

---

### 2. Catalog of Existing Migrations (37 Files)

| Version | Migration File Name | Functional Domain | Primary Tables & DDL Affected |
| :--- | :--- | :--- | :--- |
| **001** | `001_core_tables.sql` | Core Platform | `users`, `classes`, `students`, `fee_schedules`, `payments` |
| **002** | `002_academic_structure.sql` | Academics | `academic_sessions`, `terms`, `subjects` |
| **003** | `003_parent_child_relationships.sql` | Relationships | `parent_child_relationships` |
| **004** | `004_result_publication_tracking.sql` | Results | `student_term_results`, publication timestamps |
| **005** | `005_teacher_attendance.sql` | Staff Tracking | `teacher_attendance` |
| **006** | `006_seed_data.sql` | Seed Data | Default academic sessions, terms, classes |
| **007** | `007_jwt_sessions.sql` | Auth | `sessions` table token storage |
| **008** | `008_class_structure_simplification.sql` | Class Refactor | Class naming standardization |
| **009** | `009_student_lifecycle_and_promotion.sql` | Lifecycle | Student status (`active`, `graduated`, `withdrawn`) |
| **010** | `010_payments_paystack_and_fees.sql` | Payments | `paystack_reference`, transaction tracking |
| **011** | `011_admin_credential_overrides.sql` | Admin | Admin credentials and recovery flags |
| **012** | `012_result_deletion_audit.sql` | Audit | `result_deletion_audit` |
| **013** | `013_profile_and_departure.sql` | Student Records | Student profiles, departure reasons |
| **014** | `014_public_student_registration.sql` | Admissions | Public application forms, applicant reference numbers |
| **015** | `015_departure_history_and_indexes.sql` | Indexing | Performance indexes on student status & departures |
| **016** | `016_registration_window.sql` | Admissions | Online registration open/close windows |
| **017** | `017_restore_official_classes.sql` | Curriculum | Class naming alignment (Creche to SS3) |
| **018** | `018_result_remarks.sql` | Report Cards | Principal & teacher remarks on terminal results |
| **019** | `019_teacher_assignments_and_attendance_audit.sql` | Staff | Teacher class/subject mapping, attendance audit |
| **020** | `020_public_feedback.sql` | Communication | Visitor contact and feedback submissions |
| **021** | `021_restore_official_class_list.sql` | Curriculum | Formal curriculum class catalog synchronization |
| **022** | `022_add_payment_approval_status.sql` | Finance | Manual vs automated payment approval statuses |
| **023** | `023_sms_notifications.sql` | Alerts | Outbox SMS queue, delivery status tracking |
| **024** | `024_restore_official_class_list.sql` | Curriculum | Normalized class ordering |
| **025** | `025_parent_guardian_automation.sql` | Automation | Automatic guardian user creation on student enrollment |
| **026** | `026_student_onboarding_exceptions.sql` | Admissions | Onboarding exception auditing |
| **027** | `027_academic_management.sql` | Academics | Term cutoffs and promotion requirements |
| **028** | `028_annual_school_royalty.sql` | Public Showcase | Mr. & Miss Richsteve Academy royalty winners |
| **029** | `029_royalty_publication_audit.sql` | Audit | Royalty publication audit history |
| **030** | `030_password_reset_tokens.sql` | Auth Security | Secure password reset tokens & expiry |
| **031** | `031_admission_notifications.sql` | Admissions | Direct email/SMS applicant notification dispatch |
| **032** | `032_protect_student_records.sql` | Security | Immutability triggers on historical academic results |
| **033** | `033_payment_approval_events.sql` | Finance Audit | Event logging for fee payment state transitions |
| **034** | `034_gallery_items.sql` | Media Showcase | Categorized gallery photos & captions |
| **035** | `035_account_activation.sql` | Auth | Secure user first-time activation tokens |
| **036** | `036_notification_release_control.sql` | Communication | Parent notification batch release controls |
| **037** | `037_publication_consent.sql` | Privacy/GDPR | Parental media publication consent flags |

---

### 3. PostgreSQL Feature Compatibility

- **Data Types Used:** `SERIAL`, `BIGINT`, `VARCHAR`, `TEXT`, `BOOLEAN`, `TIMESTAMP WITH TIME ZONE`, `NUMERIC`.
- **Functions & Triggers:** Standard PL/pgSQL functions for timestamp updating and audit logging.
- **Foreign Keys:** Strict relational constraints with `ON DELETE CASCADE` or `ON DELETE RESTRICT`.
- **Verdict:** All 37 migrations execute natively on Supabase PostgreSQL without modification.
