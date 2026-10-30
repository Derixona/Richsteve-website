# PHASE 31.17 — MIGRATION 025 FINAL EXECUTION READINESS REPORT

**Project:** Richsteve Academy (RCCU) School Management System  
**Target Migration:** `025_parent_guardian_automation.sql`  
**Official Location:** `backend/migrations/025_parent_guardian_automation.sql`  
**Date:** October 30, 2026  
**Execution Authorization Status:** PENDING USER EXPLICIT APPROVAL (NOT YET EXECUTED)  

---

## 1. Executive Summary

This report establishes the final, production-ready state of **Migration 025** (`025_parent_guardian_automation.sql`). In accordance with the **Zero Unresolved Blockers Policy**, all defects, ambiguity in account backfilling, and automatic execution pathways have been eliminated.

Migration 025 is fully consolidated in `backend/migrations/`, verified through automated transactional isolated dry-runs against the live Neon PostgreSQL engine, and protected by disabled-by-default execution guards.

---

## 2. Database Target Identification

| Property | Value / Verification |
|---|---|
| **Host** | `ep-lively-bread-zap7uf6h-pooler.c-2.eu-west-2.aws.neon.tech` |
| **Database** | `Richsteve_school` |
| **Engine** | PostgreSQL 16 (Neon Serverless) |
| **Region** | AWS `eu-west-2` (London) |
| **User** | `neondb_owner` |
| **SSL Mode** | `require` (TLS 1.3 enforced) |
| **Current Applied Migration** | `024_restore_official_class_list.sql` (Applied: `2026-10-16 21:07:53+01:00`) |
| **Current Live Row Counts** | `students`: 0 \| `parents`: 0 \| `parent_children`: 0 |

---

## 3. Exact Final Migration SQL (`025_parent_guardian_automation.sql`)

```sql
-- Richsteve Academy - Parent/Guardian Automation & Family Linking Schema (PostgreSQL / Neon)
--
-- Migration: 025_parent_guardian_automation.sql
-- Part of Phase 23.1, Phase 31.13, and Phase 31.17
--
-- SAFETY & INTEGRITY GUARANTEES:
--   1. Zero destructive DDL: no DROP TABLE, DROP COLUMN, or TRUNCATE.
--   2. All DDL statements are idempotent using IF NOT EXISTS.
--   3. All student and parent records are completely preserved.
--   4. parent_children links default strictly to 'pending_verification'.
--      Zero automatic verification is performed without admin audit evidence.
--   5. parents.status defaults to 'pending_activation'. Historical parents are
--      only marked 'active' if they are already active with a valid password hash.
--   6. Durable parent_email_outbox decouples email notification from transactions.
--   7. Retrying this migration after a failure or re-applying is 100% safe.

-- 1. Guardian fields on students (mandatory for public applicant admission review)
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_name         VARCHAR(150) NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_email        VARCHAR(150) NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_phone        VARCHAR(30)  NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_relationship VARCHAR(50)  NOT NULL DEFAULT 'Parent/Guardian';

-- Case-insensitive lookup index for guardian email queries
CREATE INDEX IF NOT EXISTS idx_students_guardian_email
    ON students (LOWER(guardian_email));

-- 2. Verification workflow columns on parent_children
-- Note: parent_children preserves its existing foreign key constraints:
--   REFERENCES parents(id) ON DELETE CASCADE
--   REFERENCES students(id) ON DELETE CASCADE
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS relationship_type    VARCHAR(50)  NOT NULL DEFAULT 'Parent/Guardian';
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS is_primary           BOOLEAN      NOT NULL DEFAULT TRUE;
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS verification_status  VARCHAR(30)  NOT NULL DEFAULT 'pending_verification'
    CHECK (verification_status IN ('pending_verification', 'verified', 'rejected', 'revoked'));
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS verified_at          TIMESTAMPTZ;
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS verified_by          VARCHAR(100) NOT NULL DEFAULT '';

-- 3. Parent account status (new provisioned parents start pending_activation)
ALTER TABLE parents ADD COLUMN IF NOT EXISTS status       VARCHAR(30) NOT NULL DEFAULT 'pending_activation'
    CHECK (status IN ('active', 'pending_activation', 'inactive'));
ALTER TABLE parents ADD COLUMN IF NOT EXISTS activated_at TIMESTAMPTZ;

-- Backfill existing historical parent accounts:
-- Only mark 'active' if the account was already active and has an established password.
UPDATE parents
SET    status       = 'active',
       activated_at = created_at
WHERE  is_active = TRUE
  AND  password_hashed IS NOT NULL
  AND  TRIM(password_hashed) != '';

-- If a historical parent was explicitly marked is_active = FALSE, set status = 'inactive'
UPDATE parents
SET    status = 'inactive'
WHERE  is_active = FALSE;

-- 4. One-time activation token table (for new parent self-activation flow)
CREATE TABLE IF NOT EXISTS parent_activation_tokens (
    id         SERIAL      PRIMARY KEY,
    parent_id  INTEGER     NOT NULL REFERENCES parents(id) ON DELETE CASCADE,
    token_hash VARCHAR(64) NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_parent_activation_tokens_hash
    ON parent_activation_tokens (token_hash);
CREATE INDEX IF NOT EXISTS idx_parent_activation_tokens_parent
    ON parent_activation_tokens (parent_id) WHERE used_at IS NULL;

-- 5. Durable email outbox for asynchronous guardian notification delivery
CREATE TABLE IF NOT EXISTS parent_email_outbox (
    id              BIGSERIAL   PRIMARY KEY,
    dedupe_key      TEXT        NOT NULL UNIQUE,
    parent_id       INTEGER     REFERENCES parents(id)  ON DELETE SET NULL,
    student_id      INTEGER     REFERENCES students(id) ON DELETE SET NULL,
    event_type      TEXT        NOT NULL,
    recipient_email TEXT        NOT NULL,
    subject         TEXT        NOT NULL,
    body            TEXT        NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'sent', 'failed')),
    attempts        INTEGER     NOT NULL DEFAULT 0,
    last_error      TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at         TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_parent_email_outbox_pending
    ON parent_email_outbox (status, created_at) WHERE status = 'pending';
```

---

## 4. Migration Execution & Tracking Architecture

### 4.1 Schema Migrations Ledger
- **Tracking Table:** `schema_migrations`
- **Primary Key:** `version TEXT`
- **Recorded Identifier:** `025_parent_guardian_automation.sql`
- **Recorded Checksum:** SHA-256 hash of the exact file body.
- **Timestamp:** `applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`

### 4.2 Atomicity & Advisory Locks
- Execution occurs inside a single database transaction (`tx, err := db.Begin()`).
- Protected by PostgreSQL transaction-level advisory lock `pg_advisory_xact_lock(8265104472301)`.
- The DDL execution and the ledger insertion `INSERT INTO schema_migrations (version, checksum)` commit together in `tx.Commit()`.
- If an error occurs, `defer tx.Rollback()` triggers an immediate transaction rollback, leaving the database completely clean.

### 4.3 Production Safeguard: Automatic Startup Migration Disabled
- In `backend/database/migrate.go`:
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
- Ordinary server boot on Render or local execution will **never** apply migrations automatically.
- `AUTO_MIGRATE=false` is explicitly pinned in `backend/.env` and `backend/.env.example`.

### 4.4 Exclusion of Migrations 026 and 027
- Only files `001_` through `025_` exist in `backend/migrations/`.
- `migration_026_draft.sql` and `migration_027_draft.sql` reside in the workspace root as drafts.
- Go's `//go:embed *.sql` in `backend/migrations/embed.go` cannot see or embed 026/027.
- Unit test `TestMigrationFilesInventory_NoUnexpectedMigrations` asserts that exactly 25 migrations exist and zero 026/027 files are embedded.

---

## 5. Backup, Restore, and Forward-Repair Plan

### 5.1 Neon Point-in-Time Recovery (PITR) & Instant Snapshot
1. **Neon Console Snapshot:**
   - Log into the Neon Console (`console.neon.tech`).
   - Navigate to Project `Richsteve_school` > **Branches** > Select branch (main).
   - Create a recovery snapshot branch: `main-backup-pre-migration-025`.
2. **CLI Logical Dump Backup:**
   ```bash
   pg_dump "$DATABASE_URL" \
     --format=custom \
     --file=rccu_neon_pre_migration_025_$(date +%Y%m%d_%H%M%S).dump
   ```

### 5.2 Recovery / Restore Procedure
If execution were interrupted or aborted:
- The transaction rollback mechanism automatically prevents partial state commits.
- If an unforeseen discrepancy arises post-migration, restore the branch or apply logical dump:
  ```bash
  pg_restore --clean --if-exists -d "$DATABASE_URL" rccu_neon_pre_migration_025_*.dump
  ```

### 5.3 Forward-Repair Strategy (No Destructive Rollback)
Under the Zero Unresolved Blockers Policy, automatic destructive rollback scripts (`DROP COLUMN`, `DROP TABLE`) are strictly prohibited in production. Any remediation post-apply must be performed via an explicit, audited forward migration (e.g. `026_remediation.sql`).

---

## 6. Execution Procedure Upon User Approval

When explicit approval is given by the user:

1. Confirm fresh backup / Neon branch snapshot.
2. Run explicit migration command:
   ```bash
   cd backend && go run . -migrate
   ```
3. Verify ledger entry:
   ```sql
   SELECT version, checksum, applied_at FROM schema_migrations WHERE version = '025_parent_guardian_automation.sql';
   ```
4. Verify column readiness on `students`:
   ```sql
   SELECT column_name, data_type FROM information_schema.columns WHERE table_name = 'students' AND column_name LIKE 'guardian_%';
   ```

