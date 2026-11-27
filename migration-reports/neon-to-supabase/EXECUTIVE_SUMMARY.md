# Richsteve Academy — Neon to Supabase Migration
## Report 01: Executive Summary

**Project:** Richsteve Academy School Management System (RCCU)  
**Production URL:** `https://richsteveschool.com.ng`  
**Hosting Environment:** Render Web Service (`richsteve-academy`)  
**Technology Stack:** Go (`pgx/v5/stdlib`, `database/sql`), HTML/CSS/JS frontend  
**Current Database:** Neon Serverless PostgreSQL  
**Target Database:** Supabase Managed PostgreSQL  
**Migration Phase:** Preparation & Verification (Pre-Cutover Approval Gate)  

---

### 1. Executive Context

The Richsteve Academy School Management System has exhausted its free monthly compute allowance on Neon PostgreSQL (reaching the 100 Compute Unit hours ceiling). Because Neon shuts down compute upon quota exhaustion, the production database is currently inaccessible for live application traffic.

To ensure uninterrupted school operations, reliable payment handling through Paystack, continuous academic report generation, and student lifecycle management, the database provider is being transitioned to **Supabase PostgreSQL**.

---

### 2. Core Architectural Principles & Scope

1. **Provider Migration, Not Application Rewrite:** The backend Go application, data models, business logic, authentication system, and frontend remain intact. No Supabase proprietary SDKs (e.g., Supabase-js, Supabase Auth, GoTrue) or Supabase Storage are introduced.
2. **Preservation of Go Backend as Sole Interface:** The Go backend remains the exclusive application gateway to the PostgreSQL database. Supabase's auto-generated PostgREST Data APIs are secured to prevent unauthorized access.
3. **Preservation of Active Remediation:** All prior remediation work—specifically the database-free `/healthz` and `/health` probes, protected `/api/admin/health` diagnostics, Render `healthCheckPath: /healthz` configuration, and student UI enhancements—is strictly preserved.
4. **Zero Hardcoded Secrets & Approval Gates:** All credentials remain isolated in environment variables. Live production migration and data transfer will execute only upon explicit user authorization.

---

### 3. Migration Strategies Evaluated

- **Strategy A (Full Backup & Schema Restoration):** Dumps public schema DDL and records together from Neon and restores them into Supabase. While straightforward, it carries risks of colliding with Supabase system extensions, catalog ownership, and predefined roles.
- **Strategy B (Data-Only Restoration — RECOMMENDED):** The Go application executes its embedded 37 migrations (`001_core_tables.sql` through `037_publication_consent.sql`) against the pristine Supabase database. This guarantees native constraint creation, advisory locking, and exact checksum alignment in `schema_migrations`. Subsequently, application records are imported and sequence values are synchronized via `SELECT setval()`.

---

### 4. Current Status & Next Actions

- **Repository Audit:** Completed.
- **Pool Tuning:** Configurable connection pool parameters implemented with safe defaults (`DB_MAX_OPEN_CONNS=5`, `DB_MAX_IDLE_CONNS=2`, `DB_CONN_MAX_LIFETIME=5m`, `DB_CONN_MAX_IDLE_TIME=2m`).
- **Migration Scripts:** 12 automated scripts created in `scripts/neon-to-supabase/`.
- **Unit & Static Tests:** Passing (`go vet`, `go test`, frontend tests).
- **Current Blocker:** Neon compute quota is exhausted; production data extraction requires temporary compute activation or a supplied SQL snapshot.
