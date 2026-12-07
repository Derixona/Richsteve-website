# Phase 36.2 — Owner Configuration Checklist

**Project:** Richsteve Academy School Management System  
**Purpose:** Step-by-step action checklist for the project owner to resolve external service blockers before Phase 36.2.6 integration verification and Phase 36.3/36.4 cutover.  
**Security Rule:** Configure all secret values directly in the respective dashboards (Render, Paystack, Brevo, Cloudinary, Supabase). **Never** paste secrets into chat, commits, or reports.

---

## 1. Render Hosting & Environment Inspection (Phase 36.2.1)

- [ ] **1.1 Locate the Active Service:** Log into Render Dashboard and open the service serving `richsteve-school.onrender.com` / `richsteveschool.com.ng` (note: `richsteve-academy.onrender.com` returns `no-server`).
- [ ] **1.2 Record Service Metadata:** Note the exact **Service Name**, **Git Branch** currently auto-deployed, **Latest Deploy** commit SHA, and **Health Check Path** (`/health` vs `/healthz`).
- [ ] **1.3 Verify `DATABASE_URL` Target:** Open **Environment** tab and verify `DATABASE_URL` points to **Supabase** (`*.pooler.supabase.com:5432`, `sslmode=require`) and **NOT Neon** (`*.neon.tech`).
- [ ] **1.4 Review Plan Selection:** Decide whether to upgrade from `plan: free` (which sleeps after 15 minutes and caused 15–65s+ cold starts) to an always-on paid plan before accepting live payments/webhooks.
- [ ] **1.5 Confirm `render.yaml` Alignment:** Confirm whether `render.yaml` `name: richsteve-academy` should be updated to match the live service name (`richsteve-school`).

---

## 2. Environment Variables in Render Dashboard (Phase 36.2.2)

Verify every variable below is configured in Render Dashboard -> **Environment** (refer to [backend/.env.production.example](file:///home/student/Richsteve-website/backend/.env.production.example)):

- [ ] `APP_ENV=production`
- [ ] `APP_DEBUG=false`
- [ ] `APP_BASE_URL=https://richsteveschool.com.ng`
- [ ] `PORT=10000`
- [ ] `STATIC_DIR=../frontend/static`
- [ ] `DATABASE_URL` (Supabase Session Pooler URL with `?sslmode=require`)
- [ ] `JWT_SECRET` (minimum 32 characters, e.g., `openssl rand -hex 32`)
- [ ] `ADMIN_ID` and `ADMIN_PASSWORD_HASH_B64` (Base64 of bcrypt cost >= 12 hash)
- [ ] `ADMIN_STAFF_ID` and `ADMIN_STAFF_PASSWORD_HASH_B64` (if secondary staff login is used)
- [ ] `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET`
- [ ] `MAIL_PROVIDER=brevo`, `BREVO_API_KEY`, `MAIL_FROM=noreply@richsteveschool.com.ng`, `MAIL_FROM_NAME=Richsteve Academy`
- [ ] `SMS_ENABLED=false` (unless SMS is explicitly approved and provisioned)
- [ ] `PAYSTACK_SECRET_KEY` and `PAYSTACK_PUBLIC_KEY` (matching `sk_test_`/`pk_test_` for staging verification, or matching `sk_live_`/`pk_live_` **only** at final authorized go-live)
- [ ] `PAYMENT_SPLIT_ENABLED` (`false` until subaccount & split policy are confirmed; `true` once `PAYSTACK_CHARGES_SUBACCOUNT` is provisioned)
- [ ] `PAYSTACK_CHARGES_SUBACCOUNT` (if split settlement is enabled)

---

## 3. Paystack Test-Mode & Split Policy Decisions (Phase 36.2.3)

- [ ] **3.1 Provision Test Subaccount:** In Paystack Dashboard (**Test Mode**), create the developer charges subaccount and obtain its `ACCT_...` code (`PAYSTACK_CHARGES_SUBACCOUNT`).
- [ ] **3.2 Approve Charging & Split Policy:** Confirm in writing:
  1. Whether `GlobalEnabled` in `backend/config/payment_config.go` remains `false` or should be enabled (and which charge rules apply).
  2. Whether `ZeroChargePolicy` remains `ZeroChargeRejectOnlinePayment` (meaning online checkout is blocked if `GlobalEnabled=false` / charges = 0!) or should use `ZeroChargeSchoolBearsFee` / `ZeroChargeBypassSplit`.
  3. Approve fixing the unsafe silent non-split fallback in `backend/services/charging_service.go` so `PAYMENT_SPLIT_ENABLED=true` with a missing `PAYSTACK_CHARGES_SUBACCOUNT` fails closed instead of silently initializing a non-split payment.
- [ ] **3.3 Configure Paystack Webhook (Test Mode -> Production on Go-Live):** Set webhook URL to `https://richsteveschool.com.ng/payment/webhook`.
- [ ] **3.4 Authorize Isolated Test-Mode Verification:** Provide test credentials privately in an isolated verification session (never commit or paste into reports) and explicitly authorize `integration-check paystack`.

---

## 4. Cloudinary Security Settings (Phase 36.2.4)

- [ ] **4.1 Enable PDF/ZIP Delivery:** Log into Cloudinary Console -> **Settings** -> **Security** -> check/enable **"Allow delivery of PDF and ZIP files"** (resolves the HTTP 401 on `image` resource-type PDF delivery, or confirm code update to `raw` resource type if preferred).
- [ ] **4.2 Confirm Credentials Match:** Ensure `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, and `CLOUDINARY_API_SECRET` match the active Cloudinary account.
- [ ] **4.3 Authorize Synthetic Probe:** Authorize running `INTEGRATION_CHECK_AUTHORIZED=yes go run ./cmd/integration-check cloudinary` (uploads & deletes a 1x1 synthetic PNG and 1-page synthetic PDF only).

---

## 5. Brevo Email & Optional SMS Settings (Phase 36.2.5)

- [ ] **5.1 Resolve Brevo IP Allowlist (HTTP 401 Blocker):**
  - Open `https://app.brevo.com/security/authorised_ips` in the Brevo Dashboard.
  - Because Render web services use dynamic outbound NAT IPs (and testing workstations have their own IPs), either add Render's documented outbound IPs (or disable strict IP blocking if Render's dynamic IPs cannot be statically allowlisted, while protecting the API key rotation policy).
- [ ] **5.2 Verify Sender Domain & DNS Authentication:**
  - Open Brevo -> **Senders, Domains & Dedicated IPs** -> verify `richsteveschool.com.ng` and sender `noreply@richsteveschool.com.ng`.
  - Confirm **SPF**, **DKIM**, and **DMARC** records show **Verified** in Brevo (do not alter DNS without owner review).
- [ ] **5.3 Confirm SMS Decision:**
  - Confirm whether SMS remains **disabled (`SMS_ENABLED=false`)** at launch (recommended if no active SMS credit/contract exists).
  - If SMS **is** required: provision a dedicated `BREVO_SMS_API_KEY`, register a valid sender ID <= 11 alphanumeric characters with **no spaces** (e.g., `Richsteve` — note `"Richsteve School"` is 16 chars and rejected by `sms/sms.go`), and explicitly authorize a synthetic test send.
- [ ] **5.4 Authorize Synthetic Email Probe:** Authorize `INTEGRATION_CHECK_AUTHORIZED=yes go run ./cmd/integration-check brevo <owner-test-inbox>`.

---

## 6. Post-36.2 Cutover Gates (Do Not Execute Without Explicit Sign-Off)

- [ ] **6.1 Phase 36.2.6:** Re-run full regression after all external blockers above are cleared.
- [ ] **6.2 Phase 36.3:** Review and explicitly authorize Migration `038_payment_charging_engine.sql` preparation & execution on production Supabase.
- [ ] **6.3 Phase 36.4 & 36.5:** Review deployment runbook and grant final owner launch approval.
