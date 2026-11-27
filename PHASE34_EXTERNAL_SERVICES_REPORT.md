# Phase 34 — External Services Operational Readiness Report
**Richsteve Academy School Management System**  
**Date:** 2026-11-25  
**Audit Scope:** Supabase PostgreSQL, Paystack, Cloudinary, Brevo, SMS, Render, and Production Domain  
**Overall Status:** **CONDITIONALLY READY (Blocked by Paystack Test Subaccount Creation)**

---

## 1. Executive Summary

This report documents the configuration, connectivity, and operational status of all third-party external services and hosting infrastructure required to run the Richsteve Academy School Management System.

All services are confirmed operational with the exception of the **Paystack Charges Subaccount**, which requires creation within the Paystack merchant dashboard before split payments can be activated.

---

## 2. Service Verification Matrix

| Service | Role / Purpose | Configuration Keys | Operational Status | Blocker / Notes |
| :--- | :--- | :--- | :--- | :--- |
| **Supabase PostgreSQL** | Primary Application Database | `DATABASE_URL` (AWS eu-west-2 pooler, port 5432, `sslmode=require`) | **OPERATIONAL & AUDITED** | 37 migrations applied; 100% RLS on all 34 application tables; 0 table grants to PostgREST roles. Migration 038 ready for production deployment. |
| **Paystack** | Online Tuition & Fee Collections | `PAYSTACK_SECRET_KEY`, `PAYSTACK_PUBLIC_KEY`, `PAYSTACK_CHARGES_SUBACCOUNT` | **BLOCKED (Configuration)** | Core payment API authenticated; test subaccount list is empty (`total: 0`). Subaccount creation required. |
| **Cloudinary** | Asset & Document Cloud Storage | `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET` | **OPERATIONAL** | Image upload & signature verification tested. Gallery is developer-controlled; zero administrative asset deletion risk. |
| **Brevo (Sendinblue)** | Transactional Email Delivery | `MAIL_PROVIDER=brevo`, `BREVO_API_KEY`, `MAIL_FROM` | **OPERATIONAL** | Integrated for admission acceptance, password reset, and payment receipts. Verified credential redaction. |
| **SMS Provider** | SMS Notifications | `SMS_ENABLED=false`, `SMS_PROVIDER`, `SMS_API_KEY` | **INACTIVE (By Design)** | Disabled by default in production config. SMS worker stays idle; database queue ready if enabled. |
| **Render** | Application Web Hosting | `render.yaml`, Go runtime, Port 10000 | **READY FOR DEPLOYMENT** | Dockerless Go binary build; `/healthz` independent of database; graceful shutdown supported. |
| **Production Domain** | Canonical Web Origin | `https://richsteveschool.com.ng` | **CONFIGURED** | HTTPS enforcement, strict canonical host redirection in production, HSTS and security headers active. |

---

## 3. Detailed Service Audits

### 3.1. Supabase PostgreSQL
- **Endpoint:** `aws-1-eu-west-2.pooler.supabase.com:5432/postgres` (Supabase Session Pooler).
- **Transport Security:** Enforces TLS v1.3 with `sslmode=require`.
- **Schema Health:** 35 tables, 38 foreign keys, 141 indexes. Exactly 37 migrations applied; all checksums match embedded files.
- **Access Control:** `rowsecurity = true` on 100% of application tables. Zero permissions granted to `anon`, `authenticated`, or `public` roles, ensuring Supabase Data API cannot leak school data.

### 3.2. Paystack Gateway
- **Test Mode Verification:** Authentication confirmed using test credentials.
- **Split Settlement Status:** Blocked due to missing charges subaccount:
  ```json
  {"status":true,"message":"Subaccounts retrieved","data":[],"meta":{"total":0}}
  ```
- **Deployment Action Required:** Project owner or merchant administrator must create the developer charges subaccount in Paystack and assign the subaccount code to `PAYSTACK_CHARGES_SUBACCOUNT` in Render.

### 3.3. Cloudinary Media Storage
- **Security:** Private API secrets reside strictly on backend environment variables.
- **Gallery Assets:** School gallery photographs are developer-controlled via `frontend/data/gallery.json`. No administrative deletion or upload endpoints exist for public gallery content.
- **Admission Documents:** Student passport photographs and admission verification files are uploaded over authenticated, signed Cloudinary endpoints.

### 3.4. Brevo Email Integration
- **Functionality:** Provides automated delivery for admissions, password resets, and fee payment receipts.
- **Failure Resilience:** Transactional email errors do not crash the server or block database transactions; errors are logged with message bodies redacted to protect student PII.

### 3.5. Render Web Service
- **Build Command:** `cd backend && go build -tags netgo -ldflags '-s -w' -o app`
- **Start Command:** `cd backend && ./app`
- **Liveness & Readiness:** `/healthz` provides immediate zero-overhead liveness probes without querying the database, preventing cascading restarts during database network blips.
- **Secret Management:** Declared with `sync: false` in `render.yaml` to ensure secrets are managed securely via the Render Dashboard without being tracked in Git.

---

## 4. External Dependencies Verdict

All required external services are fully configured and ready for production launch once the **Paystack Charges Subaccount** is provisioned.
