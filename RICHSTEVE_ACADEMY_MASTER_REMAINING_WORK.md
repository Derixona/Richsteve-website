# Richsteve Academy — Master Remaining Work & Production Readiness Tracker

**Last Updated:** 2026-12-03  
**Project Root:** `~/Richsteve-website`  
**Production Domain:** `https://richsteveschool.com.ng`  
**Overall Production Readiness:** **NOT READY**

---

## Phase Progress Summary

| Phase | Title | Status | Report / Deliverable | Key Blockers / Notes |
| :--- | :--- | :--- | :--- | :--- |
| **36.2.1** | Render Hosting Diagnosis | **BLOCKED** | [PHASE36_2_1_RENDER_HOSTING_DIAGNOSIS.md](file:///home/student/Richsteve-website/PHASE36_2_1_RENDER_HOSTING_DIAGNOSIS.md) | Live service is `richsteve-school.onrender.com` (`200 OK` on `/` & `/health`, `404` on `/healthz`), while `richsteve-academy.onrender.com` returns `no-server`. Requires owner Render Dashboard inspection (`DATABASE_URL` host, deploy branch, logs). |
| **36.2.2** | Environment Configuration Audit | **PASS** (Templates & Docs Complete) | [backend/.env.example](file:///home/student/Richsteve-website/backend/.env.example), [backend/.env.testing.example](file:///home/student/Richsteve-website/backend/.env.testing.example), [backend/.env.production.example](file:///home/student/Richsteve-website/backend/.env.production.example), [PHASE36_2_ENVIRONMENT_VARIABLE_CONFIGURATION_GUIDE.md](file:///home/student/Richsteve-website/PHASE36_2_ENVIRONMENT_VARIABLE_CONFIGURATION_GUIDE.md), [PHASE36_2_OWNER_CONFIGURATION_CHECKLIST.md](file:///home/student/Richsteve-website/PHASE36_2_OWNER_CONFIGURATION_CHECKLIST.md) | Complete variable inventory audited across Go backend, frontend tests, scripts, and Render config. `backend/.env` untouched. |
| **36.2.3** | Paystack Payment Readiness | **BLOCKED** | [PHASE36_2_3_PAYSTACK_READINESS.md](file:///home/student/Richsteve-website/PHASE36_2_3_PAYSTACK_READINESS.md) | 0 Test Mode subaccounts; silent non-split fallback in `charging_service.go` identified; remediation proposal prepared; awaiting owner policy decision & test credentials/authorization. |
| **36.2.4** | Cloudinary Readiness | **BLOCKED** | [PHASE36_2_4_CLOUDINARY_READINESS.md](file:///home/student/Richsteve-website/PHASE36_2_4_CLOUDINARY_READINESS.md) | PDF signed delivery returns HTTP `401` due to Cloudinary Security setting restricting PDF/ZIP delivery under `image` resource type. |
| **36.2.5** | Brevo Email & SMS Readiness | **BLOCKED** | [PHASE36_2_5_BREVO_READINESS.md](file:///home/student/Richsteve-website/PHASE36_2_5_BREVO_READINESS.md) | Brevo API returns HTTP `401` due to Authorized IPs allowlisting; sender/SPF/DKIM/DMARC unverified. SMS remains disabled (`SMS_ENABLED=false`); latent 16-char `BREVO_SMS_SENDER` issue flagged. |
| **36.2.6** | Complete Integration Regression | **BLOCKED** | [PHASE36_2_6_INTEGRATION_REGRESSION.md](file:///home/student/Richsteve-website/PHASE36_2_6_INTEGRATION_REGRESSION.md) | `gofmt -l .` flagged 17 files (`FAIL`); `go vet`/`go test`/`node` unavailable in offline sandbox (`NOT TESTED`); external integrations blocked on 36.2.1–36.2.5. |
| **36.3** | Production Database Preparation | **NOT STARTED (GATED)** | `PHASE36_3_PRODUCTION_DATABASE_READINESS.md` | Must NOT begin until Phase 36.2 is verified and owner explicitly authorizes. |
| **36.4** | Deployment Readiness | **NOT STARTED (GATED)** | `PHASE36_4_DEPLOYMENT_READINESS.md` | Must NOT begin until preceding phases pass and owner authorizes review. |
| **36.5** | Final Owner Approval | **NOT STARTED (GATED)** | `PHASE36_5_FINAL_OWNER_APPROVAL.md` | Final launch recommendation after Phases 36.2–36.4. |

---

## Files Created in This Execution

- [PHASE36_2_1_RENDER_HOSTING_DIAGNOSIS.md](file:///home/student/Richsteve-website/PHASE36_2_1_RENDER_HOSTING_DIAGNOSIS.md)
- [backend/.env.example](file:///home/student/Richsteve-website/backend/.env.example)
- [backend/.env.testing.example](file:///home/student/Richsteve-website/backend/.env.testing.example)
- [backend/.env.production.example](file:///home/student/Richsteve-website/backend/.env.production.example)
- [PHASE36_2_ENVIRONMENT_VARIABLE_CONFIGURATION_GUIDE.md](file:///home/student/Richsteve-website/PHASE36_2_ENVIRONMENT_VARIABLE_CONFIGURATION_GUIDE.md)
- [PHASE36_2_OWNER_CONFIGURATION_CHECKLIST.md](file:///home/student/Richsteve-website/PHASE36_2_OWNER_CONFIGURATION_CHECKLIST.md)
- [PHASE36_2_3_PAYSTACK_READINESS.md](file:///home/student/Richsteve-website/PHASE36_2_3_PAYSTACK_READINESS.md)
- [PHASE36_2_4_CLOUDINARY_READINESS.md](file:///home/student/Richsteve-website/PHASE36_2_4_CLOUDINARY_READINESS.md)
- [PHASE36_2_5_BREVO_READINESS.md](file:///home/student/Richsteve-website/PHASE36_2_5_BREVO_READINESS.md)
- [PHASE36_2_6_INTEGRATION_REGRESSION.md](file:///home/student/Richsteve-website/PHASE36_2_6_INTEGRATION_REGRESSION.md)
- [RICHSTEVE_ACADEMY_MASTER_REMAINING_WORK.md](file:///home/student/Richsteve-website/RICHSTEVE_ACADEMY_MASTER_REMAINING_WORK.md)

**Files Modified:** None (zero application code, migration, `backend/.env`, DNS, or infrastructure edits were made).

---

## Immediate Next Required Owner Actions (Before Phase 36.2.6 & Phase 36.3)

1. **Render Dashboard (`36.2.1`):** Inspect the service backing `richsteve-school.onrender.com`; verify `DATABASE_URL` points to Supabase (not Neon), confirm deployed branch/logs, and confirm `render.yaml` service name alignment & plan decision.
2. **Paystack (`36.2.3`):** Provision a Test Mode split subaccount (`PAYSTACK_CHARGES_SUBACCOUNT`), decide on `GlobalEnabled` / `ZeroChargeRejectOnlinePayment`, approve the fail-closed remediation for `backend/services/charging_service.go`, and authorize test-mode verification.
3. **Cloudinary (`36.2.4`):** Enable **"Allow delivery of PDF and ZIP files"** in Cloudinary Settings -> Security and authorize `integration-check cloudinary`.
4. **Brevo (`36.2.5`):** Resolve Authorized IPs (`https://app.brevo.com/security/authorised_ips`), verify `noreply@richsteveschool.com.ng` + SPF/DKIM/DMARC, confirm `SMS_ENABLED=false` (or provide a valid <=11-char sender ID + dedicated SMS key), and authorize `integration-check brevo`.
