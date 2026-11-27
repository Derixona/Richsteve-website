# Richsteve Academy — Neon to Supabase Migration
## Report 05: Data Migration Guide & Strategy Comparison

**Scope:** Comparative analysis of migration strategies, execution runbooks, sequence synchronization, and quota blocker procedures.

---

### 1. In-Depth Strategy Comparison

```
+----------------------------------------------------------------------------------------------------+
|                                    MIGRATION STRATEGY COMPARISON                                   |
+----------------------------------------------------------------------------------------------------+
| Feature / Characteristic      | Strategy A: Full Backup & Restore  | Strategy B: Data-Only (RECOMMENDED)   |
+-------------------------------+------------------------------------+---------------------------------------+
| DDL / Schema Generation       | Replayed from pg_dump SQL script   | Executed via Go backend migrations    |
| Supabase Catalog Conflicts    | High Risk (owner/extension clashes)| Zero Risk (native DDL in public)      |
| Migration Ledger Verification | Copied as raw rows                 | Validated with native SHA-256 checks  |
| Trigger & Constraint Handling | May conflict during restore order  | Disabled during import; clean reload  |
| Primary Key Sequences         | Restored with sequence state       | Re-synchronized via SELECT setval()   |
| Rollback Complexity           | Clean snapshot restore             | Clean snapshot restore                |
+-------------------------------+------------------------------------+---------------------------------------+
```

#### Why Strategy B is Recommended:
Supabase managed databases include pre-installed system schemas (`auth`, `storage`, `graphql`, `vault`, `extensions`) and system roles (`postgres`, `supabase_admin`, `anon`, `authenticated`, `service_role`).
- **Strategy A Hazards:** A full pg_dump restore (even with `--schema=public`) can encounter permission errors when attempting to grant privileges or reference extensions owned by `supabase_admin`. Furthermore, it bypasses the application's native advisory-lock migration runner.
- **Strategy B Advantages:** Executing migrations `001` through `037` directly with the application migration runner guarantees that the target Supabase database has identical table structures, check constraints, default expressions, and checksum records. Data is then cleanly piped in with `session_replication_role = 'replica'`, followed by an automated sequence alignment.

---

### 2. Strategy B Execution Runbook (Step-by-Step)

```mermaid
flowchart TD
    A["Step 1: Inspect Destination Database<br>(inspect-destination.sh)"] --> B["Step 2: Initialize Schema with Go Migrations<br>(backend -migrate)"]
    B --> C["Step 3: Export Data from Source<br>(backup-source.sh)"]
    C --> D["Step 4: Verify Backup Structure<br>(verify-backup.sh)"]
    D --> E["Step 5: Import Data into Target<br>(restore-data-only.sh)"]
    E --> F["Step 6: Synchronize Sequences<br>(verify-sequences.sh)"]
    F --> G["Step 7: Compare Row Counts<br>(compare-row-counts.sh)"]
    G --> H["Step 8: Audit Financials & Integrity<br>(verify-financial-records.sh)"]
```

#### Step 1: Destination Health Check
```bash
export TARGET_DATABASE_URL="postgresql://postgres.[REF]:[PASS]@aws-0-[REGION].pooler.supabase.com:5432/postgres?sslmode=require"
./scripts/neon-to-supabase/inspect-destination.sh
```

#### Step 2: Initialize Schema with Application Migrations
Run the compiled Go application migration command against the target Supabase instance:
```bash
cd backend
DATABASE_URL="$TARGET_DATABASE_URL" ./app -migrate
```
*Result: Creates all tables and seeds initial catalog rows in `schema_migrations`.*

#### Step 3: Export Source Data
Once Neon compute is unblocked (or using an available snapshot):
```bash
export SOURCE_DATABASE_URL="postgresql://[USER]:[PASS]@[NEON_HOST]/[DB]?sslmode=require"
./scripts/neon-to-supabase/backup-source.sh
```

#### Step 4: Import Application Data
```bash
./scripts/neon-to-supabase/restore-data-only.sh backups/neon_data_YYYYMMDD_HHMMSS.sql --confirm
```

#### Step 5: Sequence Synchronization
```bash
./scripts/neon-to-supabase/verify-sequences.sh
```
*Ensures next `INSERT` operations on `students`, `payments`, `users`, etc. do not collide with existing primary key IDs.*

---

### 3. Procedure for Handling the Neon Quota Blocker

Because Neon compute is currently suspended (100 CU-hrs exhausted):
1. **Option 1 (Temporary Compute Boost):** Log in to the Neon Console, increase compute quota or enable temporary billing, and immediately run `./scripts/neon-to-supabase/backup-source.sh`.
2. **Option 2 (Offline Backup Snapshot):** If a previous SQL dump exists, place it in `backups/` and verify it with `./scripts/neon-to-supabase/verify-backup.sh`.
3. **No Phantom Migrations:** The migration scripts deliberately refuse to execute data import if source data cannot be retrieved, preventing empty or partial deployments.
