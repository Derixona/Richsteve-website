# Phase 34 — Render Production Deployment Guide
**Richsteve Academy School Management System**  
**Date:** 2026-11-25  
**Target Infrastructure:** Render Web Service (Go Runtime)  
**Database:** Supabase PostgreSQL (Managed Pooler)  
**Production Host:** `https://richsteveschool.com.ng`  

---

## 1. Render Service Architecture

The Richsteve Academy backend is a single, compiled Go web service configured via `render.yaml`. All public pages, templates, and static assets are bundled within the repository and served directly by the Go runtime without requiring an external Node.js build step or separate CDN origin.

### Service Specifications
- **Service Name:** `richsteve-academy`
- **Service Type:** Web Service (`type: web`)
- **Environment:** Go (`env: go`)
- **Region:** Frankfurt (`frankfurt` — closest to Supabase AWS `eu-west-2` London pooler)
- **Port:** `10000` (Bound by Render dynamically via `$PORT`)
- **Build Command:**
  ```bash
  cd backend && go build -tags netgo -ldflags '-s -w' -o app
  ```
- **Start Command:**
  ```bash
  cd backend && ./app
  ```
- **Health Check Path:** `/healthz`
  - Zero-overhead HTTP probe returning `200 OK` JSON in under 5 milliseconds.
  - Does NOT query the database, preventing false-positive restarts during database maintenance.

---

## 2. Secure Environment Configuration Guide

All sensitive secrets are declared with `sync: false` in `render.yaml` so they are populated via the Render Dashboard and never committed to source control.

| Environment Variable | Recommended Production Value / Format | Purpose / Security Classification |
| :--- | :--- | :--- |
| `APP_ENV` | `production` | Enables strict production security and canonical host enforcement. |
| `APP_DEBUG` | `false` | Disables debug tracing and stack dumps on error pages. |
| `APP_BASE_URL` | `https://richsteveschool.com.ng` | Canonical public origin; redirects non-canonical domains. |
| `PORT` | `10000` | HTTP port provided by Render runtime. |
| `STATIC_DIR` | `../frontend/static` | Path to public stylesheets, scripts, and media. |
| `MAIL_PROVIDER` | `brevo` | Primary transactional email dispatch engine. |
| `DATABASE_URL` | `postgresql://postgres.[ref]:[PASSWORD]@aws-1-eu-west-2.pooler.supabase.com:5432/postgres?sslmode=require` | Supabase session pooler connection string. |
| `JWT_SECRET` | `[64-character random hex string]` | HMAC secret for session token signing and verification. |
| `ADMIN_ID` | `admin` (or chosen identifier) | Primary administrator login username. |
| `ADMIN_PASSWORD_HASH_B64` | `[Base64-encoded bcrypt hash of admin password]` | Bootstrap bcrypt credential; minimum cost 12. |
| `CLOUDINARY_CLOUD_NAME` | `[Cloudinary Cloud Name]` | Storage cloud bucket identifier. |
| `CLOUDINARY_API_KEY` | `[Cloudinary API Key]` | Authenticated asset upload key. |
| `CLOUDINARY_API_SECRET` | `[Cloudinary API Secret]` | Secret signature key (never shared with client). |
| `BREVO_API_KEY` | `[Brevo v3 API Key]` | Transactional email delivery key (`xkeysib-...`). |
| `MAIL_FROM` | `noreply@richsteveschool.com.ng` | Sender email address registered and verified in Brevo. |
| `PAYSTACK_SECRET_KEY` | `sk_test_...` (or `sk_live_...` on go-live) | Paystack API secret for verification and webhook signing. |
| `PAYSTACK_PUBLIC_KEY` | `pk_test_...` (or `pk_live_...` on go-live) | Paystack public key passed to checkout modal. |
| `PAYSTACK_CHARGES_SUBACCOUNT` | `ACCT_...` | Developer subaccount code for split fees. |
| `PAYMENT_SPLIT_ENABLED` | `true` | Enables automatic split settlement math upon migration 038. |
| `SMS_ENABLED` | `false` | Keeps SMS worker disabled unless active contract exists. |

---

## 3. Database Connection & Pooling

The server connects to Supabase using Go's `database/sql` driver with explicit pool bounds configured in `backend/database/db.go`:
- **Max Open Connections:** `10` (Guards against exhausting Supabase pooler connection limits).
- **Max Idle Connections:** `5` (Keeps hot connections ready for incoming traffic).
- **Conn Max Lifetime:** `10 minutes` (Recycles stale connections cleanly).
- **Conn Max Idle Time:** `5 minutes` (Releases unused resources).

---

## 4. Startup Migration Policy

In accordance with strict production safety standards:
1. **Zero Automatic Startup Migrations:** The backend does **NOT** automatically execute database migrations on server boot when `APP_ENV=production`.
2. **Migration Gate:** Server checks that all migrations up to the expected version have been applied. If a pending migration exists, the server reports the pending state without crashing.
3. **Execution Command:** Production migrations are applied only via an explicit, authorized release command:
   ```bash
   cd backend && go run ./cmd/migrate
   ```

---

## 5. Deployment Step-by-Step Checklist

### Pre-Deployment Verification:
- [ ] Supabase database verified healthy and reachable.
- [ ] Paystack test subaccount created and `PAYSTACK_CHARGES_SUBACCOUNT` defined in Render.
- [ ] Owner sign-off obtained to apply Migration 038 to production Supabase.
- [ ] Migration 038 applied and verified via `audit_supabase`.
- [ ] All required Render environment variables populated in Render Dashboard.

### Release Execution:
1. Navigate to the **Render Dashboard** -> `richsteve-academy`.
2. Trigger **Manual Deploy** -> "Deploy latest commit".
3. Monitor build logs: verify Go compilation succeeds with zero warnings.
4. Verify deployment status changes to **Live**.
5. Check `/healthz` endpoint: ensure `{"status":"ok"}` is returned.
6. Check `/login` and `/gallery`: ensure public pages render without error.

---

## 6. Rollback Procedure

If unexpected behavior or regression occurs following a release:
1. **Immediate Service Rollback:**
   - In the Render Dashboard, open the **Deploys** tab.
   - Locate the previous successful release.
   - Click the options menu (`...`) and select **Rollback to this deploy**.
   - Render will immediately re-point traffic to the previous healthy container.
2. **Database Rollback Considerations:**
   - Schema migrations (such as 038) are designed to be strictly backward-compatible.
   - Existing tables and columns are preserved; rolling back the application code does not require dropping newly created tables or columns.
