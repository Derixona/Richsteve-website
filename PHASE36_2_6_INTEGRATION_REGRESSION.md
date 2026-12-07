# Phase 36.2.6 — Integration Regression & Verification Matrix

**Project:** Richsteve Academy School Management System  
**Phase Status:** **BLOCKED (Cannot Execute Full External Regression Until Phases 36.2.1–36.2.5 Blockers Are Resolved)**  
**Phase 36.2 Overall Readiness:** **NOT READY**

---

## 1. Gate Status & Scope

Per the execution plan, Phase 36.2.6 requires resolving external service blockers and obtaining owner authorizations before performing a complete regression. Because **four external blockers remain open** (Render dashboard/branch verification, Paystack test subaccount & policy decision, Cloudinary PDF/ZIP delivery setting, and Brevo IP allowlisting/sender verification), Phase 36.2 **cannot receive READY status**, and Phases 36.3, 36.4, and 36.5 have **not** been started.

---

## 2. Checks Executed in This Session (Direct Observation)

| Check / Command | Status | Observed Result |
| :--- | :---: | :--- |
| `cd backend && gofmt -l .` | **FAIL** | Reported 17 unformatted files (see Section 3). |
| `cd backend && go vet ./...` | **NOT TESTED** | Offline sandbox lacks Go module cache (`/home/student/go/pkg/mod` not populated and read-only in sandbox). |
| `cd backend && go test -count=1 ./...` | **NOT TESTED** | Same offline Go module cache constraint in sandbox. |
| `cd backend && go test -count=1 -race ./...` | **NOT TESTED** | Same offline Go module cache constraint in sandbox. |
| `cd frontend && node --test tests/*.test.mjs` | **NOT TESTED** | `node` binary is not installed in this execution environment (`node: command not found`). |
| Isolated DB & Migration Tests (`acceptance_test_db`) | **NOT TESTED** | Local test PostgreSQL instance not provisioned/started in this session (`go test` unavailable offline). |
| Read-Only Render / DNS / TLS Probes (`richsteveschool.com.ng`, `richsteve-school.onrender.com`, `richsteve-academy.onrender.com`) | **EXECUTED** | Confirmed `richsteveschool.com.ng` (`216.24.57.1`, valid TLSv1.3) and `richsteve-school.onrender.com` return `200` on `/health` and `/` while `/healthz` returns `404`; `richsteve-academy.onrender.com` returns `no-server`. |

> [!NOTE]
> Prior repository logs ([phase36_1_go_test.log](file:///home/student/Richsteve-website/phase35-evidence/logs/phase36_1_go_test.log), [phase36_1_go_race.log](file:///home/student/Richsteve-website/phase35-evidence/logs/phase36_1_go_race.log), [phase36_1_migration.log](file:///home/student/Richsteve-website/phase35-evidence/logs/phase36_1_migration.log), [phase36_1_e2e_run1.log](file:///home/student/Richsteve-website/phase35-evidence/logs/phase36_1_e2e_run1.log), [go_integration_unit_checks.log](file:///home/student/Richsteve-website/phase36-2-evidence/logs/go_integration_unit_checks.log)) record passing local runs from Nov 27, 2026 (`0ad106d`/`57a0006` era). They are treated strictly as **historical evidence**, not live Phase 36.2.6 passes.

---

## 3. `gofmt -l .` Findings (Observed Today in `backend/`)

The following 17 files need `gofmt` formatting cleanup before final release:

1. `cmd/audit-supabase/main.go`
2. `config/payment_config.go`
3. `handlers/guardian_validation_test.go`
4. `handlers/notices.go`
5. `handlers/onboard_routing_test.go`
6. `handlers/pages.go`
7. `handlers/payment.go`
8. `handlers/payment_export_test.go`
9. `handlers/promotion.go`
10. `handlers/registration.go`
11. `handlers/remediation_handlers_test.go`
12. `handlers/result.go`
13. `handlers/student.go`
14. `handlers/student_attendance.go`
15. `handlers/student_onboarding_test.go`
16. `handlers/teacher_assignments.go`
17. `middleware/auth.go`

---

## 4. Verification Classification Matrix

| Area / Workflow | Classification | Current Session / Verified Evidence Status |
| :--- | :--- | :--- |
| **Go Backend Formatting (`gofmt`)** | **FAIL** (Local) | 17 files listed above failed `gofmt -l .`. |
| **Go Static Analysis, Unit & Race Suites** | **Unit-tested** (Historical) / **NOT TESTED** (Current Session) | Historical logs pass; blocked in this sandbox without Go module cache. Must re-run after remediation. |
| **Frontend Unit & E2E Playwright Suites** | **Unit-tested / Integration-tested** (Historical) / **NOT TESTED** (Current Session) | Historical logs pass (`36/36`, `47/47`); `node` unavailable in this environment. |
| **Isolated PostgreSQL & Migration 038 Tests** | **Integration-tested** (Historical) / **NOT TESTED** (Current Session) | Historical logs pass; requires local isolated PostgreSQL test DB + `go test`. |
| **Render Hosting & Production `/healthz`** | **Blocked** | Live `richsteve-school.onrender.com` runs older `main` code (`/healthz` 404); `richsteve-academy.onrender.com` returns `no-server`; Render Dashboard `DATABASE_URL` & branch unverified. |
| **Paystack Split Checkout & Test-Card E2E** | **Blocked** | No Test Mode subaccount (`ACCT_...`), silent non-split fallback risk in `charging_service.go`, owner policy decision & authorization needed. |
| **Cloudinary Authenticated PNG Upload/Fetch** | **Externally verified** (Historical Probe) / **Re-verify Pending** | `cloudinary_paystack_probe.log` passed PNG upload/signed-fetch/delete; requires final regression re-check. |
| **Cloudinary Authenticated PDF Delivery** | **Blocked** | `cloudinary_paystack_probe.log` failed with HTTP `401`; requires enabling Cloudinary Security -> PDF & ZIP delivery. |
| **Brevo Transactional Email & SPF/DKIM/DMARC** | **Blocked** | `brevo_readonly_probe.json` failed with HTTP `401` due to Brevo Authorized IPs allowlisting. |
| **Brevo Transactional SMS** | **Blocked / Disabled by Policy** | `SMS_ENABLED=false` (optional unless owner requests); latent `BREVO_SMS_SENDER` length (`16` > `11`) flagged. |
| **Production Supabase Migration 038 & Cutover** | **Blocked / Not Started** | Phase 36.3 & 36.4 gated on Phase 36.2 completion and explicit owner authorization. |

---

## 5. Required Preconditions to Unblock Phase 36.2.6

1. Owner completes [PHASE36_2_OWNER_CONFIGURATION_CHECKLIST.md](file:///home/student/Richsteve-website/PHASE36_2_OWNER_CONFIGURATION_CHECKLIST.md):
   - Render Dashboard inspection (`DATABASE_URL` = Supabase, service name/branch, logs).
   - Paystack Test Mode subaccount creation + policy decision & approval of `charging_service.go` fail-closed fix.
   - Cloudinary Security setting **"Allow delivery of PDF and ZIP files"** enabled.
   - Brevo Authorized IPs updated/resolved + verified sender `noreply@richsteveschool.com.ng` + SPF/DKIM/DMARC confirmed.
   - Explicit authorization to run synthetic external probes (`cmd/integration-check`) and apply `gofmt` cleanup.
2. Execute full regression in an environment with Go module cache, Node.js/Playwright, and isolated PostgreSQL (`acceptance_test_db`), then update this report before requesting Phase 36.3 authorization.
