# Richsteve Academy — Neon to Supabase Migration
## Report 11: End-to-End Migration Checklist

**Scope:** Step-by-step interactive verification checklist spanning pre-migration, execution, cutover, and post-cutover validation.

---

### Phase 1: Pre-Migration & Environment Setup
- [x] Complete repository audit and driver compatibility inspection.
- [x] Verify `pgx/v5/stdlib` and `database/sql` support standard PostgreSQL wire protocol.
- [x] Verify database-free `/healthz` and `/health` liveness probes are intact.
- [x] Verify protected database diagnostics at `/api/admin/health` require admin role.
- [x] Implement configurable connection pool parameters in `backend/database/db.go`.
- [x] Execute unit tests for pool configuration parsing (`backend/database/db_pool_test.go`).
- [x] Prepare dedicated migration scripts directory (`scripts/neon-to-supabase/`).
- [x] Create template `.env.supabase.example` without overwriting existing `.env`.
- [ ] Receive user approval to proceed with target database provisioning.

---

### Phase 2: Target Database (Supabase) Preparation
- [ ] Create Supabase project in desired region (e.g. `eu-central-1`).
- [ ] Obtain Session Pooler connection string on **Port 5432** (IPv4 compatible).
- [ ] Confirm direct PostgREST Data API is locked down:
  - [ ] Revoke public grants from `anon` and `authenticated` roles.
  - [ ] Enable Row Level Security (RLS) on core application tables.
- [ ] Inspect destination database connectivity via `./scripts/neon-to-supabase/inspect-destination.sh`.
- [ ] Initialize schema using application migrations: `DATABASE_URL="$TARGET_DATABASE_URL" ./app -migrate`.
- [ ] Verify `schema_migrations` contains all 37 entries via `./scripts/neon-to-supabase/verify-migration-ledger.sh`.

---

### Phase 3: Source Data Extraction & Integrity Verification
- [ ] Unblock Neon compute quota or locate verified offline SQL snapshot.
- [ ] Inspect source database via `./scripts/neon-to-supabase/inspect-source.sh`.
- [ ] Export application data via `./scripts/neon-to-supabase/backup-source.sh`.
- [ ] Verify backup structure and critical tables via `./scripts/neon-to-supabase/verify-backup.sh`.

---

### Phase 4: Data Restoration (Strategy B)
- [ ] Execute `./scripts/neon-to-supabase/restore-data-only.sh <data_dump.sql> --confirm`.
- [ ] Run sequence synchronization via `./scripts/neon-to-supabase/verify-sequences.sh`.
- [ ] Compare row counts between source and target via `./scripts/neon-to-supabase/compare-row-counts.sh`.
- [ ] Verify financial records and payment statuses via `./scripts/neon-to-supabase/verify-financial-records.sh`.
- [ ] Verify relational integrity and absence of orphaned rows via `./scripts/neon-to-supabase/verify-integrity.sh`.

---

### Phase 5: Render Cutover & Production Verification
- [ ] Snapshot target database via `./scripts/neon-to-supabase/prepare-rollback.sh`.
- [ ] Update Render `DATABASE_URL` with Supabase Session Pooler string.
- [ ] Update `DB_MAX_OPEN_CONNS=5` and `DB_MAX_IDLE_CONNS=2` on Render.
- [ ] Monitor Render rolling deploy and verify `/healthz` probe passes.
- [ ] Test public website: `https://richsteveschool.com.ng`.
- [ ] Log in as administrator and check `/api/admin/health`.
- [ ] Perform smoke test on student admissions, fee verification, and student directory.
