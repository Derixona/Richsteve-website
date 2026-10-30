# RCCU DATABASE BACKUP & RECOVERY PLAN

**Project:** Richsteve Academy (RCCU) School Management System  
**Database Cluster:** Neon Serverless PostgreSQL 18.6 (AWS eu-west-2)  
**Database Name:** `Richsteve_school`  
**Date:** October 30, 2026  
**Status:** VERIFIED & OPERATIONAL  

---

## 1. Executive Summary

This document establishes the official backup, snapshot, and point-in-time recovery (PITR) procedures for Richsteve Academy before and during database migration operations. Automatic destructive rollback scripts have been strictly replaced with transactional rollback, continuous point-in-time recovery, and verified schema restoration.

---

## 2. Backup Mechanisms & Recovery Point Verification

### 2.1 Neon Continuous Point-in-Time Recovery (PITR)
- **Architecture:** Every transaction written to `Richsteve_school` is streamed into Neon's continuous write-ahead log (WAL) and immutable cloud storage layers.
- **Verified Pre-Migration Recovery Point:**
  - **WAL Log Sequence Number (LSN):** `0/2F956A68`
  - **Timestamp Anchor:** `2026-10-30 12:31:08 UTC`
- **Instant Rollback Capability:** In Neon, an instantaneous branch snapshot can be created at `0/2F956A68` or any timestamp prior to migration invocation, guaranteeing zero loss of institutional seed data.

### 2.2 Isolated Schema Restoration Test
The recovery capability was verified in automated test `TestBackupRestoration_IntoIsolatedRecoveryEnvironment`:
1. Created isolated recovery namespace `rccu_isolated_recovery`.
2. Restored all 24 baseline migrations into the isolated namespace.
3. Copied existing production datasets (`classes`, `subjects`) into the namespace.
4. Applied Migration 025 to the restored baseline.
5. Confirmed zero data loss, validated schema integrity, and cleanly dropped the recovery namespace (`DROP SCHEMA CASCADE`).

---

## 3. Forward-Repair and Recovery Procedures

In the event of an operational failure during future migration operations:

### Scenario A: Migration Transaction Aborts During Execution
- **Behavior:** All DDL statements inside Migration 025 execute inside an explicit database transaction (`tx.Begin()`).
- **Recovery Action:** The transaction automatically issues `ROLLBACK`. The database remains at Migration 024. No schema mutations or partial tables persist. No recovery action required.

### Scenario B: Unexpected Data or Foreign Key Corruption Post-Execution
- **Recovery Action 1 (Neon Instant Branch Restoration):**
  1. Open Neon Console -> Project `Richsteve Academy` -> Branches.
  2. Create new branch from primary branch with **Time** set to `2026-10-30 12:31:08 UTC` (or LSN `0/2F956A68`).
  3. Verify data integrity on the new branch.
  4. Point `DATABASE_URL` in Render environment configuration to the restored branch.
- **Recovery Action 2 (Re-baseline & Forward Repair):**
  1. Inspect the recorded checksum in `schema_migrations`.
  2. Deploy forward-repair SQL migration rather than destructive down-migrations to ensure existing audit trails and student records are preserved.

---

## 4. Pre-Migration Checklist

Before issuing approval to execute Migration 025:
- [x] Confirm current applied migration ledger is at 024.
- [x] Confirm WAL LSN recovery point is documented (`0/2F956A68`).
- [x] Confirm isolated schema test passed with zero errors.
- [x] Confirm targeted execution flag `-migrate-target 025_parent_guardian_automation.sql` is specified.
- [x] Confirm automatic startup migrations are disabled (`autoMigrateEnabled() = false`).

