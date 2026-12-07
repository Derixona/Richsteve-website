# Phase 36.2.1 — Render Hosting Diagnosis

**Project:** Richsteve Academy School Management System  
**Phase Status:** **BLOCKED (Requires Owner Render Dashboard Verification & Deployment Authorization)**  
**Production Domain:** `https://richsteveschool.com.ng`  
**Local Repository Baseline:** `improvement` (`57a0006`) vs `main` (`44e3520`)  
**Safety Compliance:** Zero production infrastructure changes, zero restarts, zero deployments, zero DNS edits, zero database writes, and zero secret exposure.

---

## 1. Initial State & Previously Reported Symptoms

According to prior Phase 36.2 investigation notes and [phase36-2-evidence/logs/render_domain_healthz.log](file:///home/student/Richsteve-website/phase36-2-evidence/logs/render_domain_healthz.log):

1. Custom domain `richsteveschool.com.ng` resolved to an IP address (`216.24.57.1`).
2. TLS certificate appeared valid.
3. Custom domain HTTP request to `/healthz` timed out (`curl: (28) Operation timed out after 65001 milliseconds with 0 bytes received`).
4. Render hostname `richsteve-academy.onrender.com` returned `no-server`.
5. `/healthz` was unavailable.

---

## 2. Confirmed Findings & Direct Evidence

### 2.1 DNS & Domain Routing (`PASS` — DNS Is Healthy)
- `dig +short A richsteveschool.com.ng` returned **`216.24.57.1`** (Render's anycast edge IP).
- `dig +short CNAME www.richsteveschool.com.ng` returned **`richsteve-school.onrender.com.`** (pointing to the Render service hostname, **not** `richsteve-academy.onrender.com`).
- `GET http://richsteveschool.com.ng/` returned `HTTP/1.1 301 Moved Permanently` -> `Location: https://richsteveschool.com.ng/`.
- `GET https://www.richsteveschool.com.ng/` returned `HTTP/2 301` -> `Location: https://richsteveschool.com.ng/`.
- `GET https://richsteve-school.onrender.com/` returned `HTTP/2 301` -> `Location: https://richsteveschool.com.ng/` with `x-render-origin-server: Render` (proving `CanonicalHost` middleware is active in production).

### 2.2 TLS Certificate (`PASS`)
Verified via `curl -v https://richsteveschool.com.ng/healthz`:
- Protocol: `TLSv1.3` (`TLS_AES_256_GCM_SHA384`), ALPN `h2`.
- Subject / SAN: `CN=richsteveschool.com.ng` (matches hostname).
- Issuer: `C=US; O=Google Trust Services; CN=WE1`.
- Validity: `Oct 30 14:32:58 2026 GMT` to `Jan 28 15:32:56 2027 GMT` (valid on 2026-12-03).

### 2.3 Render Service Identity (`FAIL` — Service Name / Hostname Mismatch)
- `GET https://richsteve-academy.onrender.com/health` returned **`HTTP/2 404`** with Render router header **`x-render-routing: no-server`** and body `Not Found`.
- `GET https://richsteve-school.onrender.com/health` returned **`HTTP/2 200`** with `x-render-origin-server: Render` and JSON body **`{"status":"ok"}`**.
- **Root Cause of `no-server`:** The live Render service is hosted at **`richsteve-school.onrender.com`** (confirmed by both the `www` CNAME and live HTTP 200 response), whereas [render.yaml](file:///home/student/Richsteve-website/render.yaml#L17) and multiple Phase 34/35/36 documents name `richsteve-academy` / `richsteve-academy.onrender.com`. No Render service exists at `richsteve-academy.onrender.com`.

### 2.4 Live Application & Endpoint Responses (`FAIL` for `/healthz` — Older Branch Deployed + Free-Tier Sleep)
- **Initial cold probe (`GET https://richsteveschool.com.ng/healthz`):** Took ~15 seconds (`09:58:17` -> `09:58:32` local) to wake the container and returned **`HTTP/2 404`** (`content-type: text/plain; charset=utf-8`, `x-render-origin-server: Render`, `x-content-type-options: nosniff`, body `404 page not found`).
- **Subsequent warm probes (`< 1s`):**
  - `GET https://richsteveschool.com.ng/` -> **`HTTP/2 200`**, `<title>Welcome · Richsteve Academy</title>`, `Content-Security-Policy` matching the post-React Go-template build (`sha256-1G67+QLKhu1OV77rECSvb7g7h8MSOiwks/MQaA//ah4=`).
  - `GET https://richsteveschool.com.ng/health` -> **`HTTP/2 200`**, `{"status":"ok"}`.
  - `GET https://richsteve-school.onrender.com/healthz` -> **`HTTP/2 404`**, `404 page not found` (plain text).
  - `GET https://richsteveschool.com.ng/phase36-probe-nonexistent` -> **`HTTP/2 404`**, `404 page not found` (plain text, not the Phase 35.3 branded HTML 404 from `PageHandler.NotFound`).
- **Git Branch Comparison:**
  - Branch `main` (`44e3520`) contains `render.yaml` with `healthCheckPath: /health` and `backend/main.go` registering **only** `/health` (`handlers.Health(db)`), with **no** `/healthz` route and **no** branded `NotFoundHandler`.
  - Branch `improvement` (`0ad106d` / `57a0006`) introduced `/healthz`, database-free `/health`, `PageHandler.NotFound`, and `render.yaml` (`healthCheckPath: /healthz`), plus Migration `038`.

### 2.5 Configuration & Startup Inspection (`render.yaml`, `backend/main.go`, `backend/helpers/deployment_config.go`, `backend/database/db.go`)
- **Build & Start Commands ([render.yaml](file:///home/student/Richsteve-website/render.yaml#L22-L23)):**
  - `buildCommand: cd backend && go build -tags netgo -ldflags '-s -w' -o app`
  - `startCommand: cd backend && ./app`
  - `STATIC_DIR: "../frontend/static"` — matches `backend/main.go` (`../frontend/static/`) and `backend/handlers/frontend.go` `templateRoot()` (`../frontend/templates`).
- **Port Binding ([backend/main.go](file:///home/student/Richsteve-website/backend/main.go#L128), [backend/helpers/server.go](file:///home/student/Richsteve-website/backend/helpers/server.go#L22-L26)):**
  - Server binds `":" + helpers.ServerPort()`, reading `PORT` (`10000` in `render.yaml`, fallback `3000`).
- **Plan & Cold-Start Behavior ([render.yaml](file:///home/student/Richsteve-website/render.yaml#L19)):**
  - `plan: free` spins down after 15 minutes of inactivity. Cold starts introduce multi-second delays (15s observed today; >65s in `render_domain_healthz.log` if the Render free queue or database wakeup is slow), risking Paystack webhook and first-request timeouts.
- **Startup Guards on `improvement` (`57a0006`):**
  - `helpers.ValidateDeploymentConfiguration(...)` calls `log.Fatal` if any required variable (`APP_ENV`, `JWT_SECRET` >= 32 chars, `DATABASE_URL`, `CLOUDINARY_*`, `APP_BASE_URL`, `ADMIN_ID`, `ADMIN_PASSWORD_HASH[_B64]`, `BREVO_API_KEY` + `MAIL_FROM`, `PAYSTACK_SECRET_KEY` + `PAYSTACK_PUBLIC_KEY`) is missing or invalid.
  - `database.VerifySchemaCurrent(db)` calls `log.Fatal` in `APP_ENV=production` if any migration (including `038_payment_charging_engine.sql`) is unapplied.
- **Database Status on Live Service:**
  - Because `main` (`44e3520`) runs `handlers.Health(db)` on `/health` (which calls `db.PingContext(ctx)`), the live `200 {"status":"ok"}` response proves the currently deployed service's configured database is reachable. However, whether that live `DATABASE_URL` points to **Supabase** or **Neon** cannot be verified externally because `/health` intentionally redacts database hostnames.

---

## 3. Root Cause & Unresolved Possibilities

### Confirmed Root Causes
1. **Wrong Render Hostname Tested (`no-server`):** The active Render service is **`richsteve-school.onrender.com`**, not `richsteve-academy.onrender.com` (the name written into `render.yaml` and Phase 34–36 docs).
2. **Stale Production Branch Deployed (`/healthz` 404):** The live service is running `main` (`44e3520` or earlier post-React commit), where `/healthz` and `PageHandler.NotFound` do not exist yet; the remediation commits (`0ad106d`, `57a0006`) live on `improvement` and have not been merged/deployed.
3. **Free-Tier Cold Start Timeout (`render_domain_healthz.log`):** `plan: free` sleeps when idle; an un-warmed request during a slow cold start exceeded the 65s `curl` timeout previously, whereas subsequent requests after wake-up responded in `<1s` (and `15s` on today's initial wake-up).

### Unresolved Items (Blocked Without Render Dashboard / API Access)
The following cannot be verified from the local repository or public HTTP probes alone:
1. Exact Render dashboard service display name, service ID, Auto-Deploy branch (`main` vs `improvement`), and latest deploy commit SHA / build logs / runtime logs.
2. Exact environment variables set in the Render Dashboard (specifically whether `DATABASE_URL` points to **Supabase** or **Neon**, whether `APP_ENV=production`, and which `PAYSTACK_*`, `BREVO_*`, `CLOUDINARY_*`, and `SMS_*` variables are configured).
3. Whether Render's dashboard currently overrides `render.yaml`'s `healthCheckPath` (`/health` vs `/healthz`), `buildCommand`, or `startCommand`.
4. Whether any external uptime monitor (e.g., UptimeRobot) is pinging `/health`.

---

## 4. Required Owner Actions

1. **Log into the Render Dashboard** and open the live web service backing `richsteve-school.onrender.com` (and verify no duplicate `richsteve-academy` service exists).
2. **Inspect Service Settings:**
   - Record the exact **Service Name**, **Git Branch** currently configured for deploys, and **Latest Deploy** commit hash & timestamp.
   - Check **Health Check Path** (confirm whether it is `/health` or `/healthz` — do **not** switch Render's health check path to `/healthz` until code containing `/healthz` is deployed, or deploys will fail!).
3. **Inspect Build & Runtime Logs:**
   - Check for any failed deploy attempts (for example, if `improvement` was deployed and blocked by `VerifySchemaCurrent` due to pending Migration `038` or missing env vars).
4. **Inspect Environment Variables Tab (Do Not Share Secrets):**
   - Confirm `DATABASE_URL` host is **Supabase** (`*.pooler.supabase.com` / `*.supabase.co`) and **not Neon** (`*.neon.tech`).
   - Cross-check all variables against `PHASE36_2_ENVIRONMENT_VARIABLE_CONFIGURATION_GUIDE.md` (Phase 36.2.2).
5. **Decide on Service Naming & Plan:**
   - Confirm whether `render.yaml` `name: richsteve-academy` should be updated to match the live Render service name (`richsteve-school`) so Blueprint syncs do not create a second service.
   - Decide whether to upgrade from `plan: free` to a paid always-on plan before taking live Paystack payments/webhooks (recommended to eliminate 15–65s+ cold starts).

---

## 5. Recommended Remediation

1. **Do NOT deploy `improvement` yet:** Deploying `improvement` before Migration `038` is applied to production Supabase (Phase 36.3) and before Paystack/Brevo/Cloudinary blockers are cleared will cause startup failure (`VerifySchemaCurrent`) or unsafe payment configuration.
2. **Align `render.yaml`:**
   - Update `name:` in `render.yaml` to match the real Render service name once confirmed by the owner.
   - Add missing non-secret/secret keys (`PAYMENT_SPLIT_ENABLED`, `PAYSTACK_CHARGES_SUBACCOUNT`, `MAIL_FROM_NAME`, `SMS_ENABLED`) with `sync: false` for secrets after Phase 36.2.2 audit.
3. **Merge & Deploy Only After Gates Clear:** After Phases 36.2 (all external verifications) and 36.3 (authorized Supabase Migration 038) pass, merge/deploy the audited release and verify `/healthz` returns `200 {"status":"ok"}`.

---

## 6. Verification Procedure (Post-Remediation, After Owner Authorization)

1. Confirm Render deploy status shows **Live** on the expected commit SHA.
2. Run `curl -i https://richsteve-school.onrender.com/healthz` -> expect `HTTP/2 200`, `{"status":"ok"}`.
3. Run `curl -i https://richsteveschool.com.ng/healthz` -> expect `HTTP/2 200`, `{"status":"ok"}`.
4. Run `curl -sI https://richsteveschool.com.ng/` -> expect `HTTP/2 200` with security headers (`CSP`, `HSTS`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`).
5. Run `curl -sI https://richsteve-school.onrender.com/` -> expect `HTTP/2 301` -> `https://richsteveschool.com.ng/`.
6. Run `curl -i https://richsteveschool.com.ng/nonexistent-check` -> expect `HTTP/2 404` branded HTML 404 page (`Page not found`).
7. Have an authenticated administrator call `GET /readyz` and `GET /api/admin/health` to confirm Supabase connectivity without exposing public DB probes.
