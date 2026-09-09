# Database Migrations (PostgreSQL / Neon)

These SQL files define the complete schema for the Richsteve Academy School
Management System on PostgreSQL. They replace the old MySQL schema that used
to live in `database/migrations.sql` and `database/teacher_features.sql`.

Run them **in order** against your Neon database. Every statement is
idempotent (`CREATE TABLE IF NOT EXISTS`, `ADD COLUMN IF NOT EXISTS`,
`ON CONFLICT DO NOTHING`, etc.) so migrations can be safely re-run.

## Files

| File | Purpose |
|------|---------|
| `001_core_tables.sql` | `students`, `teachers`, `parents`, `payments`, `results`, `sessions` (auth tokens) |
| `002_academic_structure.sql` | `academic_sessions`, `terms`, `classes`, `subjects`, `class_subjects` |
| `003_parent_child_relationships.sql` | `parent_children` (many-to-many parent/student links) |
| `004_result_publication_tracking.sql` | `result_publications`, `result_audit_logs`, extra `results` columns, `updated_at` triggers |
| `005_teacher_attendance.sql` | Teacher attendance tracking + teacher profile columns |
| `006_seed_data.sql` | Seed classes, subjects, the default academic session/terms, and class-subject links |
| `007_jwt_sessions.sql` | Widens `sessions.token` to `TEXT` to hold signed JWTs (applied defensively at startup too) |
| `008_class_structure_simplification.sql` | Removes A/B/C arm classes (e.g. `JSS 2A`); the school uses plain `Primary 1-6` / `JSS 1-3` / `SS 1-3` only, migrating every existing reference non-destructively |
| `009_student_lifecycle_and_promotion.sql` | Adds `students.status` (active/graduated/inactive/transferred), graduation tracking columns, the `promotion_history` table, and durable reg/employee-number sequences |
| `010_payments_paystack_and_fees.sql` | Adds `fee_structures` (what is due per class/session/term) and the Paystack-related payment columns (`payment_reference`, `payment_status`, `verified_at`, etc.) |

## Running migrations against Neon

1. Create a project on [Neon](https://neon.tech) and copy the connection
   string it gives you (it looks like
   `postgres://user:password@ep-xxxx.neon.tech/dbname?sslmode=require`).
2. Put that value in your `.env` file as `DATABASE_URL` (see `.env.example`).
3. Apply the migrations with `psql`, in order:

   ```bash
   psql "$DATABASE_URL" -f migrations/001_core_tables.sql
   psql "$DATABASE_URL" -f migrations/002_academic_structure.sql
   psql "$DATABASE_URL" -f migrations/003_parent_child_relationships.sql
   psql "$DATABASE_URL" -f migrations/004_result_publication_tracking.sql
   psql "$DATABASE_URL" -f migrations/005_teacher_attendance.sql
   psql "$DATABASE_URL" -f migrations/006_seed_data.sql
   psql "$DATABASE_URL" -f migrations/007_jwt_sessions.sql
   psql "$DATABASE_URL" -f migrations/008_class_structure_simplification.sql
   psql "$DATABASE_URL" -f migrations/009_student_lifecycle_and_promotion.sql
   psql "$DATABASE_URL" -f migrations/010_payments_paystack_and_fees.sql
   ```

   Or, from an environment where `$DATABASE_URL` is exported, run them all at
   once:

   ```bash
   for f in migrations/*.sql; do psql "$DATABASE_URL" -f "$f"; done
   ```

4. Create your admin credentials (there is no `admins` table — the admin and
   admin-staff accounts are configured entirely through environment
   variables). Generate a bcrypt hash with the included helper:

   ```bash
   go run ./scripts/generate_admin.go "your-strong-password"
   ```

   Copy the printed `ADMIN_ID` / `ADMIN_PASSWORD_HASH` values into `.env`
   (and `ADMIN_STAFF_ID` / `ADMIN_STAFF_PASSWORD_HASH` for the staff account,
   using the same generator).

## Adding new migrations

Add a new file with the next number in sequence (e.g. `007_*.sql`). Keep
migrations additive/non-destructive whenever possible (`ADD COLUMN IF NOT
EXISTS`, new tables, new indexes). Avoid `DROP TABLE` / `DROP COLUMN` unless
absolutely necessary, and call it out clearly in the filename and a comment
if a migration is destructive.
