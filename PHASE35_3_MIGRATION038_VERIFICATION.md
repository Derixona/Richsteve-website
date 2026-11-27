# Richsteve Academy — Phase 35.3 Migration 038 Verification (`DEF-038-PG`)

**Migration File:** [038_payment_charging_engine.sql](file:///home/learn2earnlab/Richsteve-website/backend/migrations/038_payment_charging_engine.sql)  
**Test Suite:** [migration_038_safety_test.go](file:///home/learn2earnlab/Richsteve-website/backend/database/migration_038_safety_test.go)  
**Evidence Log:** [phase35_3_migration038.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_migration038.log)  
**Target Test DB:** `acceptance_test_db` (`PostgreSQL 18.6`, `:5433` `/tmp` Unix socket; production Supabase untouched)

---

## 1. Root Cause Analysis

Lines 31–40 of `038_payment_charging_engine.sql` previously checked:
```sql
SELECT 1 FROM pg_constraint WHERE conname = 'chk_payments_gross_equality'
```
Because PostgreSQL's `pg_constraint` catalog spans every schema inside the database, once `public.payments` already held `chk_payments_gross_equality` (as in `acceptance_test_db`), upgrading a separate schema `test_mig_...` (with `search_path` set to that schema) matched `public.payments`'s constraint and skipped creating `chk_payments_gross_equality` on the target schema's `payments` table. As a result, `TestMigration038_FreshInitializationAndUpgrade` failed at `migration_038_safety_test.go:98` when invalid kobo totals (`5000000 + 200000 != 5100000`) succeeded without constraint violation.

---

## 2. Schema-Scoped Fix Implemented

In [038_payment_charging_engine.sql](file:///home/learn2earnlab/Richsteve-website/backend/migrations/038_payment_charging_engine.sql#L31-L43), the lookup now joins `pg_class` and `pg_namespace` scoped to `current_schema()` and `rel.relname = 'payments'`:
```sql
SELECT 1
FROM pg_constraint c
JOIN pg_class rel ON rel.oid = c.conrelid
JOIN pg_namespace n ON n.oid = rel.relnamespace
WHERE c.conname = 'chk_payments_gross_equality'
  AND rel.relname = 'payments'
  AND n.nspname = current_schema()
```
Also verified that all other objects in `038_payment_charging_engine.sql` (`ALTER TABLE payments`, `CREATE OR REPLACE FUNCTION trg_payments_sync_kobo()`, `CREATE TABLE IF NOT EXISTS payment_settlements`, indexes, triggers) use unqualified identifiers resolved to `current_schema()`.

---

## 3. Complete Migration Test Suite Results (`11/11 PASS`)

Command:
`RCCU_MIGRATION_TEST_DATABASE_URL="postgres://postgres@/acceptance_test_db?host=/tmp&port=5433&sslmode=disable" RCCU_ALLOW_DESTRUCTIVE_DB_TESTS=1 go test -v ./database -run TestMigration`

| Test Function | Scenario Covered | Duration | Status |
| :--- | :--- | :---: | :--- |
| `TestMigration025_IsolatedTransactionalSafety` | Schema safety `025` | `1.73s` | **PASS** |
| `TestMigrationRunner_AutoMigrateDisabledEvenIfEnvIsTrue` | Auto-migrate guard | `0.00s` | **PASS** |
| `TestMigrationFilesInventory_ContiguousAndOrdered` | Contiguous `001`–`038` file sequence | `0.01s` | **PASS** |
| `TestMigration026_And_027_IsolatedTransactionalSafety` | Schema safety `026`–`027` | `1.31s` | **PASS** |
| `TestMigration028_RoyaltySchema` | Royalty schema safety | `0.97s` | **PASS** |
| `TestMigration038_FreshInitializationAndUpgrade` | `001`–`037` -> `038` upgrade, backfill, `chk_payments_gross_equality` rejection, settlement FK `RESTRICT`, RLS, trigger, + repeated `038` idempotent re-execution | `2.03s` | **PASS** |
| `TestMigration038_CrossSchemaConstraintIsolation` | Two separate schemas (`schemaA` & `schemaB`) in `acceptance_test_db`: upgrading `schemaB` creates & enforces its own `chk_payments_gross_equality` while leaving `schemaA`'s constraint OID untouched | `2.00s` | **PASS** |
| `TestMigration038_FreshInitializationFromZeroTo038` | Clean initialization `001`–`038` from empty schema | `1.32s` | **PASS** |
| `TestMigration038_ChecksumIntegrity` | SHA-256 read verification of embedded `038_payment_charging_engine.sql` | `0.00s` | **PASS** |
| `TestMigration038_FailsafeFallbackWhen038Unapplied` | Failsafe behavior on `001`–`037` schema | `2.09s` | **PASS** |
| `TestMigration_AutomaticStartupNeverRunsInProduction` | Production env refuses automatic migration DDL | `0.00s` | **PASS** |

Package result: `ok school-backend/database 11.529s`.
