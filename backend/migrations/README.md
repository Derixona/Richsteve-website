# Database Migrations (PostgreSQL / Neon)

These SQL files define the complete schema for the Richsteve Academy School
Management System on PostgreSQL. They replace the old MySQL schema that used
to live in `database/migrations.sql` and `database/teacher_features.sql`.

They are **never applied at server startup**: `go run . -migrate` applies them as an
explicit, separately authorized step, and a deployed server refuses to start while any
is unapplied (see `docs/migrations/PRODUCTION_MIGRATION_RUNBOOK.md`). Every statement is idempotent (`CREATE TABLE IF NOT EXISTS`,
`ADD COLUMN IF NOT EXISTS`, `ON CONFLICT DO NOTHING`, etc.) so migrations can
be safely re-run.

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
| `011_admin_credential_overrides.sql` | `admin_credentials`, the runtime override hash that makes admin "Change password" durable |
| `012_result_deletion_audit.sql` | Audit trail for result deletions (a main-admin-only action) |
| `013_profile_and_departure.sql` | Parent avatars, first-login setup columns, departure records, case-insensitive login lookups |
| `014_public_student_registration.sql` | Public student self-registration (see the rebaseline notice at the top of the file) |
| `015_departure_history_and_indexes.sql` | Fixes `promotion_history.status` for departures, adds query indexes |
| `016_registration_window.sql` | Open/close window for public registration, independent of the academic session |
| `017_restore_official_classes.sql` | Restores the official `classes` list (an empty table silently disables public registration) |
| `018_result_remarks.sql` | `result_remarks`, the admin's remark about a student's whole term |
| `019_teacher_assignments_and_attendance_audit.sql` | Which teacher teaches which subject to which class, plus the attendance audit |
| `020_public_feedback.sql` | `feedback`, the public visitor feedback form's storage (no IP, user agent or other visitor identifier is recorded) |

## How migrations are applied

Migrations are embedded into the binary (`migrations/embed.go`) and applied by
`database.RunMigrations`, which:

- records each applied file in a `schema_migrations` table, so nothing is
  applied twice;
- runs every pending migration inside a **single transaction** guarded by a
  transaction-scoped advisory lock, so a partial upgrade can't be left behind
  and two instances booting at once can't race (a transaction-scoped lock is
  used because `DATABASE_URL` points at Neon's pooler endpoint, where a
  session-scoped lock would not be reliable);
- applies files in file-name order — the numeric prefixes *are* the dependency
  order (003 needs `students` from 001, 009 needs `academic_sessions` from
  002, and so on).

`database.ConnectDB` calls it on every startup, so a freshly-created Neon
database is brought fully up to date the first time the server boots. **This
is why the schema can no longer silently drift from the migration files.**

### Applying them yourself

1. Create a project on [Neon](https://neon.tech) and copy the connection
   string it gives you (it looks like
   `postgres://user:password@ep-xxxx.neon.tech/dbname?sslmode=require`).
2. Put that value in your `.env` file as `DATABASE_URL` (see `.env.example`).
3. Start the server normally — migrations run automatically:

   ```bash
   go run .
   ```

   Or apply them as a separate release step and exit:

   ```bash
   go run . -migrate
   ```

   Set `AUTO_MIGRATE=false` to stop the server applying them at startup (for
   deployments that gate schema changes behind `-migrate`).

`psql` is still fine for inspection, but it is no longer how migrations get
applied — running the files by hand is what allowed a production database to
end up with *none* of them applied while the server still booted and served
logins.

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
