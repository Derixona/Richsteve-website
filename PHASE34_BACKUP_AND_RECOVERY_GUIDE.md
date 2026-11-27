# Phase 34 — Database Backup and Disaster Recovery Guide
**Richsteve Academy School Management System**  
**Date:** 2026-11-25  
**Database System:** Supabase PostgreSQL (Managed Cloud Database)  
**Safety Protocol:** Strict Zero-Data-Loss Invariant & Production Isolation  

---

## 1. Executive Summary

This guide outlines the disaster recovery, backup retention, and database export procedures for Richsteve Academy.

All procedures adhere to the project owner's mandate: historical Neon data has been retired, and Supabase serves as the single authoritative production database. Synthetic data must never be injected into production, and disaster recovery must always be rehearsed in isolated test environments.

---

## 2. Supabase Cloud Backup Architecture

Supabase provides automated, managed physical backups and continuous write-ahead log (WAL) archiving depending on the project tier:

| Backup Tier | Mechanism | Frequency | Retention Window | Restoration Capability |
| :--- | :--- | :--- | :--- | :--- |
| **Standard (Free Tier)** | Managed Nightly Snapshots | Daily (every 24 hours) | 7 Days | Full project snapshot restoration. |
| **Pro Tier (PITR Active)** | Continuous WAL Archival | Real-Time Continuous | Up to 30 Days | Point-In-Time-Recovery (PITR) to any second within the window. |

> [!IMPORTANT]
> For an active institution processing online tuition fees, the **Pro Tier with Point-In-Time-Recovery (PITR)** is strongly recommended to protect financial audit histories against operator error or transient data corruption.

---

## 3. Logical Database Export Procedure (`pg_dump`)

Operators can generate standalone logical database dumps on-demand before applying migrations, releasing major updates, or archiving historical academic terms.

### 3.1. Full Database Schema & Data Dump
Run the following command using the session pooler connection string:

```bash
pg_dump \
  --dbname="$DATABASE_URL" \
  --format=plain \
  --clean \
  --if-exists \
  --no-owner \
  --no-privileges \
  --file="richsteve_backup_$(date +%Y%m%d_%H%M%S).sql"
```

### 3.2. Financial & Academic Table Target Dump
To create a high-frequency archive of financial ledgers and academic marks:

```bash
pg_dump \
  --dbname="$DATABASE_URL" \
  --table=payments \
  --table=payment_settlements \
  --table=student_scores \
  --table=student_results \
  --table=sessions \
  --format=custom \
  --file="richsteve_financial_$(date +%Y%m%d_%H%M%S).dump"
```

---

## 4. Isolated Database Restoration Testing

To verify backup integrity **without touching or endangering production data**:

1. **Spin Up an Isolated Local PostgreSQL Cluster:**
   ```bash
   initdb -D /tmp/isolated-restore-pg -U postgres
   pg_ctl -D /tmp/isolated-restore-pg -o "-p 5434" start
   psql -p 5434 -U postgres -c "CREATE DATABASE richsteve_restore_test;"
   ```
2. **Execute Restoration from Dump File:**
   ```bash
   psql -p 5434 -U postgres -d richsteve_restore_test -f richsteve_backup_YYYYMMDD_HHMMSS.sql
   ```
3. **Verify Table Counts and Foreign Key Integrity:**
   ```sql
   SELECT count(*) FROM applied_migrations;
   SELECT count(*) FROM students;
   SELECT count(*) FROM payments;
   ```
4. **Shutdown and Clean Up Test Cluster:**
   ```bash
   pg_ctl -D /tmp/isolated-restore-pg stop
   rm -rf /tmp/isolated-restore-pg
   ```

---

## 5. Migration Rollback & Financial Invariant Protections

1. **Transactional Migrations:**
   - Every individual migration file (`001` through `038`) is written as an atomic transaction (`BEGIN; ... COMMIT;`). If any error occurs during execution, the database state immediately rolls back to the prior version.
2. **Backward-Compatible Schema Design:**
   - Tables added by Migration 038 (`payment_settlements`, `payment_charging_rules`, `payment_charging_audit_log`) and columns added to `payments` (`base_amount`, `developer_charge`, `processing_fee_charged`, etc.) are nullable or have safe defaults (`0`).
   - If application code must be rolled back to version 037, the database schema does not need to be rolled back; earlier application versions ignore the new settlement columns.
3. **Immutability of Financial Records:**
   - Never run `DROP TABLE payments;` or `TRUNCATE payments;`.
   - The foreign key constraint `payments_settlements_payment_id_fkey` enforces `ON DELETE RESTRICT` to guarantee settlement histories can never be orphaned.

---

## 6. Disaster Recovery Runbook

In the event of a critical database service outage or data corruption:
1. **Assess Incident Scope:**
   - Verify whether the issue is network-related (Supabase pooler outage) or logical (corrupted table).
   - Check Render logs to ensure the `/healthz` probe is responding.
2. **Trigger Supabase Cloud Restore:**
   - Navigate to the **Supabase Dashboard** -> Database -> Backups.
   - Select the target snapshot timestamp immediately preceding the incident.
   - Click **Restore to this point**.
3. **Verify System Integrity:**
   - Run `audit_supabase` to verify migration checksums and table health.
   - Test admin login and student payment history rendering.
