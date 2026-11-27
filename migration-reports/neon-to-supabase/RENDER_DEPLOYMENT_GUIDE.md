# Richsteve Academy — Neon to Supabase Migration
## Report 08: Render Deployment & Configuration Guide

**Scope:** Step-by-step procedures for updating Render production settings, zero-downtime rolling deploys, and health-check monitoring.

---

### 1. Render Service Overview

- **Service Name:** `richsteve-academy`
- **Service Type:** Web Service (Go Environment)
- **Region:** Frankfurt (`frankfurt`)
- **Plan:** Free
- **Build Command:** `cd backend && go build -tags netgo -ldflags '-s -w' -o app`
- **Start Command:** `cd backend && ./app`
- **Liveness Probe:** `/healthz` (Configured in `render.yaml`)

---

### 2. Pre-Deployment Readiness Check

Before updating Render:
1. Destination Supabase database must be populated with all 37 migrations and application records.
2. Sequence synchronization (`./scripts/neon-to-supabase/verify-sequences.sh`) must be confirmed.
3. Row counts and financial integrity verified.

---

### 3. Updating Render Environment Variables

1. Log in to the [Render Dashboard](https://dashboard.render.com).
2. Navigate to **Services** $\rightarrow$ **richsteve-academy** $\rightarrow$ **Environment**.
3. Locate `DATABASE_URL`.
4. Update `DATABASE_URL` with the Supabase Session Pooler connection string:
   ```text
   postgresql://postgres.[PROJECT_REF]:[PASSWORD]@aws-0-[REGION].pooler.supabase.com:5432/postgres?sslmode=require
   ```
5. *(Optional)* Add the connection pool configuration variables:
   - `DB_MAX_OPEN_CONNS`: `5`
   - `DB_MAX_IDLE_CONNS`: `2`
   - `DB_CONN_MAX_LIFETIME`: `5m`
   - `DB_CONN_MAX_IDLE_TIME`: `2m`
6. Click **Save Changes**.

---

### 4. Rolling Restart & Liveness Monitoring

Upon saving environment changes:
- Render triggers an automatic zero-downtime rolling deployment.
- The new Go process boots and connects to Supabase.
- Render polls `/healthz` on port 10000. Because `/healthz` is database-free, Render's health checker receives `HTTP 200 OK {"status":"ok"}` immediately, avoiding deployment timeouts while database sessions initialize.
- Once traffic shifts to the new instance, the old instance is cleanly terminated.

---

### 5. Post-Deployment Verification

1. Check Render deploy logs:
   - Confirm log line: `database connection verified`
   - Confirm absence of DSN or driver panic errors.
2. Verify public portal:
   - Visit `https://richsteveschool.com.ng`.
   - Verify homepage, photo carousel, and royalty showcase load smoothly.
3. Verify admin diagnostic endpoint:
   - Authenticate as school administrator.
   - Access `https://richsteveschool.com.ng/api/admin/health` to confirm real-time database connectivity and query health.
