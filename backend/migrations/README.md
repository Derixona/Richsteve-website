# Database Migrations (PostgreSQL)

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
| `007_jwt_sessions.sql` | Widens `sessions.token` to `TEXT` to hold signed JWTs (schema is created only by this migration; runtime startup performs no DDL) |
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
| `038_payment_charging_engine.sql` | Adds exact kobo breakdown columns (`principal_kobo`, `total_charges_kobo`, `gross_amount_kobo`, `calculation_snapshot`, `settlement_mode`) on `payments` and `payment_settlements` ledger |
| `039_payment_initialization_lifecycle.sql` | Adds persistent checkout initialization lease/replay columns (`init_state`, `init_lease_expires_at`, `idempotency_key`, `authorization_url`, `access_code`) and partial uniqueness indexes |
| `040_payment_lease_fencing_and_refund_states.sql` | Adds `init_lease_token`, `allocated_principal_kobo`, `excess_amount_kobo`, `principal_allocation_status`, `fee_structures.is_active`, Category A/B/C backfill, `payment_settlements` `'partially_refunded'` support, `payment_refund_cases`, append-only `payment_refund_events`, hardened `SECURITY DEFINER` APIs, and default-deny RLS. Go startup compatibility checks are wired; applying the migration remains a separate authorised step. |

## How migrations are applied

Migrations are embedded into the binary (`migrations/embed.go`) and applied only
by the explicit `database.RunMigrations` command. That command:

- records each applied file in a `schema_migrations` table, so nothing is
  applied twice;
- runs every pending migration inside a **single transaction** guarded by a
  transaction-scoped advisory lock, so a partial upgrade can't be left behind
  and two migration processes can't race;
- applies files in file-name order — the numeric prefixes *are* the dependency
  order (003 needs `students` from 001, 009 needs `academic_sessions` from
  002, and so on).

Normal server startup performs **no** schema creation or alteration and does
not call `RunMigrations`. A deployed server reads the migration ledger and
refuses to start while migrations are pending; a local server uses the same
fail-closed check. Startup also verifies the exact 038, 039 and 040 ledger
entries and their required columns, constraints, indexes, function
signatures/security attributes, triggers, and settlement/refund RLS state;
missing or incompatible objects stop startup before workers or routes start.
For 040, startup additionally requires the exact registered index key
columns/expressions, `btree` access method, valid/ready/live state and partial
predicates, validated primary/foreign keys with `ON DELETE RESTRICT`, trigger
timing/event bits, `UPDATE OF` columns and `WHEN` clauses, exact function
`search_path = pg_catalog`, function kind/return type, exact
column defaults and nullability, and RLS enabled without `FORCE ROW LEVEL
SECURITY`. Migration 040 compatibility failure is fatal in every environment.
Schema changes therefore come only from the separately authorized migration
step.

### Applying them yourself

The migration command uses its own credential, never the web server's:

- Web server: `DATABASE_URL` (runtime identity).
- Migration command: `MIGRATION_DATABASE_URL` (migration identity).

There is no fallback between them. Put `MIGRATION_DATABASE_URL` in the
migration operator's environment or job, not in the web service.

1. Provision a PostgreSQL database and a migration identity for the authorised
   environment. The migration identity is supplied separately from the runtime
   identity.
2. Set `MIGRATION_DATABASE_URL` to the migration identity's connection string.
   Do not use the runtime `DATABASE_URL` for this step.
3. Apply pending migrations and exit:

   ```bash
   cd backend
   go run . -migrate
   ```

   Outside an explicitly local database target, the command also requires
   `-confirm-production-migration` after a verified backup and explicit
   authorization. `APP_ENV=development` alone is not treated as proof that the
   migration target is local.

   To inspect pending migrations without writing, use the migrator credential:

   ```bash
   go run . -migrate-status
   ```

   `-migrate-status` runs inside a READ ONLY transaction and always rolls it
   back.

4. Create admin credentials. There is no `admins` table — the admin and
   admin-staff accounts are configured through environment variables. Generate
   a bcrypt hash with the included helper:

   ```bash
   go run ./scripts/generate_admin.go "your-strong-password"
   ```

   Copy the printed `ADMIN_ID` / `ADMIN_PASSWORD_HASH` values into the
   operator's environment (and `ADMIN_STAFF_ID` / `ADMIN_STAFF_PASSWORD_HASH`
   for the staff account, using the same generator). Never commit them.

`psql` is fine for read-only inspection, but it is not how migrations get
applied — running files by hand is what allowed a database to end up with none
of them recorded in the migration ledger.

## Adding new migrations

Add a new file with the next number in sequence (e.g. `007_*.sql`). Keep
migrations additive/non-destructive whenever possible (`ADD COLUMN IF NOT
EXISTS`, new tables, new indexes). Avoid `DROP TABLE` / `DROP COLUMN` unless
absolutely necessary, and call it out clearly in the filename and a comment
if a migration is destructive.
