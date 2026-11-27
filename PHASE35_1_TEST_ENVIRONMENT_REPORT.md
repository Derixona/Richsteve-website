# Richsteve Academy — Phase 35.1 Isolated Acceptance Environment Preparation Report

**Document Type:** Phase 35.1 Test Environment Verification & Preparation Report  
**Date:** 2026-11-27  
**Repository Branch / HEAD:** `migration/react-to-html-css-js` @ `0ad106d`  
**Overall Preparation Status:** **PASS** *(Isolated environment verified and ready for non-split acceptance testing; split-payment testing remains **BLOCKED** pending Paystack test subaccount)*

---

## 1. Database Verification (`PASS`)

Verified against the isolated local PostgreSQL cluster using read-only SQL queries over the `/tmp` Unix socket (`backend/.env` remains unmodified and untouched at mtime `2026-11-25 12:27:19 +01`):

- **PostgreSQL Running:** Yes — PostgreSQL `18.6` (`Ubuntu 18.6-0ubuntu0.26.04.1`) on port `5433`, accepting connections at `/tmp/.s.PGSQL.5433`. *(System cluster `18/main` on port `5432` is `down`; TCP `127.0.0.1:5433` / `localhost:5433` refuses connections in this environment.)*
- **SQL Identity Verification:**
  - `current_database()`: `acceptance_test_db`
  - `current_user`: `postgres`
  - `current_setting('port')`: `5433`
  - `current_setting('data_directory')`: `/home/learn2earnlab/isolated-acceptance-pg`
- **Migrations (`001`–`038`):** **PASS** — `38` applied rows in `schema_migrations`, from `001_core_tables.sql` through `038_payment_charging_engine.sql` (applied `2026-11-25 16:43:13.477886+01`).
- **Tables & Constraints:** **PASS** — `36` tables exist in `public`. Confirmed `chk_payments_gross_equality` on `payments` and `payment_settlements` constraints (`payment_settlements_pkey`, `payment_settlements_payment_id_fkey`, `payment_settlements_settlement_status_check`, and `NOT NULL` constraints).
- **Existing Test Fixtures (`frontend/tests/e2e/fixtures.sql`):** Understood and verified in `acceptance_test_db` (inserted `2026-11-25 16:55:53–16:56:49`):
  - `students`: `8` rows (`Fixture Student One`, `Fixture Student Two`, `Pending Applicant`, `Graduated Student`, `First Login Student`, XSS-probe student, `Rejected Applicant`, `Fixture Student Three`)
  - `teachers`: `1` (`Fixture Teacher`), `parents`: `1` (`Fixture Parent`), `parent_children`: `1`, `admin_credentials`: `1` (`admin@rccu.ng`)
  - `academic_sessions`: `1` (`2026/2027`, active, `registration_open = true`), `terms`: `3`, `classes`: `12`, `subjects`: `30`, `class_subjects`: `271`, `teacher_assignments`: `4`, `class_teacher_assignments`: `1`
  - `fee_structures`: `1` (`50000.00` Tuition), `results`: `2`, `result_remarks`: `1`, `payments`: `2` (`RCCU-TEST-REF-1` approved `standard`, `RCCU-TEST-REF-2` pending `standard`), `notices`: `2`, `feedback`: `2`, `student_attendance`: `1`
  - Operational/workflow tables at `0` rows: `account_activation_tokens`, `admission_notifications`, `parent_activation_tokens`, `parent_email_outbox`, `password_reset_tokens`, `payment_approval_events`, `payment_settlements`, `promotion_history`, `result_audit_logs`, `result_deletions`, `result_publications`, `school_royalty`, `sms_outbox`, `teacher_attendance`.
- **Production Isolation:** Zero connections to Neon or Supabase were made during backend startup or verification (`pg_stat_activity` on `acceptance_test_db` confirmed active Go pool connections exclusively on `acceptance_test_db`).

---

## 2. Exact Local Database Connection Method (Excluding Passwords) (`PASS`)

`backend/internal/dotenv/dotenv.go` calls `godotenv.Load()` from the working directory (`backend/`), which **does not overwrite environment variables already set in the calling process**. Therefore, `backend/.env` is left untouched and local runs override `DATABASE_URL` via process environment variables:

```text
DATABASE_URL=postgres://postgres@/acceptance_test_db?host=/tmp&port=5433&sslmode=disable
```

- **Transport:** Local Unix domain socket (`/tmp/.s.PGSQL.5433`), avoiding TCP `127.0.0.1:5433` refusal without altering PostgreSQL server configuration.
- **Driver Compatibility:** Verified with `github.com/jackc/pgx/v5/stdlib` (`database/sql` in `backend/database/db.go`).
- **Process Env Overrides Required for Local Runs (to prevent `.env` fallback to Supabase/Brevo/production origin):**
  - `APP_ENV=development`
  - `APP_BASE_URL=http://127.0.0.1:18082` (or `http://localhost:8080` matching chosen `PORT`)
  - `PORT=18082`
  - `APP_DEBUG=false`
  - `STATIC_DIR=../frontend/static`
  - `DATABASE_URL=postgres://postgres@/acceptance_test_db?host=/tmp&port=5433&sslmode=disable`
  - `JWT_SECRET=<local-dev-only-secret>`
  - `ADMIN_ID=<local-test-admin-id>` and `ADMIN_PASSWORD_HASH=<local-bcrypt-hash>` (set `ADMIN_PASSWORD_HASH_B64=""`)
  - `MAIL_PROVIDER=smtp`, `SMTP_HOST=127.0.0.1`, `SMTP_PORT=1025`, `SMTP_USER=disabled`, `SMTP_PASSWORD=disabled`, `BREVO_API_KEY=""`
  - `SMS_ENABLED=false`, `BREVO_SMS_API_KEY=""`, `BREVO_SMS_SENDER=""`
  - `CLOUDINARY_CLOUD_NAME=local-disabled`, `CLOUDINARY_API_KEY=local-disabled`, `CLOUDINARY_API_SECRET=local-disabled`
  - `PAYSTACK_SECRET_KEY=sk_test_<local-isolated-or-test-key>`, `PAYSTACK_PUBLIC_KEY=pk_test_<local-isolated-or-test-key>`, `PAYSTACK_CHARGES_SUBACCOUNT=""`, `PAYMENT_SPLIT_ENABLED=false`

*(Note: `ValidateDeploymentConfiguration` returns `nil` when `APP_ENV=development` (`backend/helpers/deployment_config.go:68-69`), and `CanonicalHost` becomes a no-op when `APP_ENV != production` (`backend/main.go:179-182`). Production security enforcement for `APP_ENV=production` remains unmodified.)*

---

## 3. Backend Startup Results (`PASS`)

Compiled ephemeral binary (`/tmp/richsteve-phase35-smoke`, removed after smoke test) from `backend/` and launched against `acceptance_test_db` on port `18082` with full process-level isolation overrides:

| Check | Outcome | Observed Result |
|---|---|---|
| Backend startup & DB connect | **PASS** | Started cleanly (`Server listening on :18082`), zero schema mismatch warnings (`038` active). |
| DB pool identity check | **PASS** | `pg_stat_activity` confirmed connections exclusively on `acceptance_test_db` (`postgres`). |
| Liveness endpoint (`GET /healthz`) | **PASS** | `HTTP 200`, `{"status":"ok"}` |
| DB health endpoint (`GET /health`) | **PASS** | `HTTP 200`, `{"status":"ok"}` |
| Readiness (`GET /readyz`, anonymous) | **PASS** | `HTTP 401`, `{"error":"Unauthorized"}` (no unauthenticated DB probe exposure) |
| Admin auth + `GET /readyz` | **PASS** | `POST /login` `HTTP 200` (local smoke admin), `GET /readyz` `HTTP 200` (`{"status":"ok"}`) |
| Admin diagnostic (`GET /api/admin/health`) | **PASS** | `HTTP 200`, `{"database":"connected","pool":{"idle":1,"in_use":0,"open_connections":1},"status":"ok"}` |
| Admin logout (`POST /logout`) | **PASS** | `HTTP 200`, `{"message":"Logged out successfully"}`; `0` active smoke sessions left in DB |
| Local routes (no prod redirect) | **PASS** | `/`, `/about`, `/gallery`, `/apply`, `/login` all returned `HTTP 200` with empty `redirect_url` |
| Static assets | **PASS** | `/static/css/styles.css`, `/static/js/public.js`, `/static/assets/img/Rcculogo.png` returned `HTTP 200` |
| Clean shutdown | **PASS** | Process terminated on cleanup; port `18082` confirmed free; temporary binary deleted |

---

## 4. Browser Automation Setup (`PASS`)

### Architecture Inspection Findings
- **Existing Frontend Testing Framework:** Node.js built-in test runner (`node --test frontend/tests/*.test.mjs`, 36 unit/security/source-rule tests, zero npm dependencies). Kept intact and unchanged.
- **Playwright Configuration Prior to Phase 35.1:** Not project-locally configured (`frontend/package.json` and `frontend/node_modules/` did not exist). `frontend/tests/e2e/e2e.cjs` requires `playwright-core` (or `PLAYWRIGHT_MODULE`), and `bug00{1,2,3}_remediation.cjs` require `playwright` (or `PLAYWRIGHT_MODULE`).
- **System Browser Check:**
  - `/usr/bin/firefox` is an uninstalled Ubuntu snap stub (`Command '/usr/bin/firefox' requires the firefox snap to be installed`) — **cannot be used**.
  - `/usr/bin/google-chrome` is a broken symlink (`/opt/google/chrome/` does not exist).
  - Pre-cached Playwright browsers already exist in `/home/learn2earnlab/.cache/ms-playwright/`:
    - `chromium-1254` / `chromium_headless_shell-1254` (`158.0.8127.18`) — **launches cleanly** headless with `['--no-sandbox', '--disable-dev-shm-usage']`.
    - `firefox-1572` (`159.0`) — fails inside this sandbox (`Sandbox: CanCreateUserNamespace() clone() failure: ENOSYS`).
- **Dependency Installation:**
  - `playwright-core` is required by `e2e.cjs` and supports the already-cached Chromium `158.0.8127.18` without downloading new browser binaries (`PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1`).
  - Installed project-locally in `frontend/` pinned to exact version `1.65.0` (matching the cached `158.0.8127.18` browser build; no unnecessary upgrades).
  - Verified headless Chromium `158.0.8127.18` launch and page navigation against `http://127.0.0.1:18082/` (`errs: []`).
  - *(Note for `bug00{1,2,3}_remediation.cjs`: invoke with `PLAYWRIGHT_MODULE=playwright-core` and `CHROME_BIN=/home/learn2earnlab/.cache/ms-playwright/chromium-1254/chrome-linux64/chrome` or default Playwright Chromium since `playwright-core` is installed and `e2e.cjs` defaults to `playwright-core`; if running `e2e.cjs` directly, unset/override `CHROME_PATH` or rely on Playwright's managed Chromium by passing `CHROME_PATH=/home/learn2earnlab/.cache/ms-playwright/chromium-1254/chrome-linux64/chrome`.)*

### `package.json` / Lockfile / `.gitignore` Changes Documented
- Created [frontend/package.json](file:///home/learn2earnlab/Richsteve-website/frontend/package.json):
  - `"name": "richsteve-academy-frontend"`, `"private": true`
  - `"scripts": { "test": "node --test tests/*.test.mjs" }`
  - `"devDependencies": { "playwright-core": "1.65.0" }`
- Created [frontend/package-lock.json](file:///home/learn2earnlab/Richsteve-website/frontend/package-lock.json) (`lockfileVersion: 3`, `playwright-core` `1.65.0`).
- Updated [.gitignore](file:///home/learn2earnlab/Richsteve-website/.gitignore): added `frontend/node_modules/`.

---

## 5. Installed Dependencies and Versions

| Component | Version / Path | Status |
|---|---|---|
| Go toolchain | `go1.26.8 linux/amd64` (`/usr/bin/go`) | **PASS** |
| Node.js / npm | `v22.23.3` (`/home/learn2earnlab/.nvm/versions/node/v22.23.3/bin/node`) | **PASS** |
| PostgreSQL (isolated) | `18.6` (`acceptance_test_db`, socket `/tmp/.s.PGSQL.5433`) | **PASS** |
| `playwright-core` (project-local) | `1.65.0` (`frontend/node_modules/playwright-core`) | **PASS** |
| Playwright Chromium (`chromium-1254` / `chromium_headless_shell-1254`) | `158.0.8127.18` (`/home/learn2earnlab/.cache/ms-playwright/`) | **PASS** |
| Playwright Firefox (`firefox-1572`) | `159.0` (blocked in sandbox by `ENOSYS` user-namespace restriction) | **BLOCKED** |
| System `/usr/bin/firefox` & `/usr/bin/google-chrome` | Uninstalled snap stub / missing `/opt/google/chrome/` | **FAIL** |

---

## 6. Payment Isolation Verification (`PASS` for Isolation / `BLOCKED` for Split Testing)

- **Key Mode Inspection:** Verified in `backend/.env` that `PAYSTACK_SECRET_KEY` carries prefix `sk_test_` and `PAYSTACK_PUBLIC_KEY` carries prefix `pk_test_`. Zero `sk_live_` or `pk_live_` keys exist in `backend/.env`.
- **No Real Fund Transfers:** Verified `frontend/tests/source-rules.test.mjs` and `TestNoFrontendFileCarriesThePaystackSecret` (`backend/handlers/frontend_conventions_test.go`) pass — zero secret keys exist in frontend assets or browser storage, and `APP_ENV=development` smoke runs use isolated test placeholders (`sk_test_local_smoke_disabled` / `pk_test_local_smoke_disabled`).
- **Production Config Unmodified:** `backend/.env` and `render.yaml` were not modified.
- **Split-Payment Blocker Status:** **BLOCKED** — `PAYSTACK_CHARGES_SUBACCOUNT` is unset in `backend/.env` and `render.yaml`, `PAYMENT_SPLIT_ENABLED` is not active with a subaccount, and `PHASE34_PAYMENT_INTEGRATION_REPORT.md` confirmed `GET https://api.paystack.co/subaccount` returned `total: 0`. **Split-payment testing remains BLOCKED until the project owner provisions a Paystack TEST MODE subaccount and supplies its subaccount code through the appropriate private configuration.**

---

## 7. Defect Investigation Results

All nine defects were inspected directly against current repository source files and/or the running local smoke server on `http://127.0.0.1:18082`:

| Defect ID | Severity | Verification Status | Observed Evidence |
|---|---|---|---|
| **NEW-001** | **HIGH** | **REPRODUCED (FAIL)** | `backend/handlers/notices.go:136,195-204` and `backend/migrations/027_academic_management.sql:66` still enforce `NOW() + INTERVAL '7 days'` with no `event_date` column/logic; `DeleteNotice` (`notices.go:251`) performs hard `DELETE FROM notices WHERE id = $1` instead of soft-delete archiving. |
| **BUG-004** | **LOW** | **REPRODUCED (FAIL)** | `frontend/templates/pages/public/admissions.html:7,31` still advertises online Nursery applications, while `apply.html:13` excludes Nursery from online classes and states Nursery admission is handled by the school office. |
| **BUG-005** | **LOW** | **REPRODUCED (FAIL)** | `backend/main.go` sets no `NotFoundHandler`. `GET http://127.0.0.1:18082/uat-does-not-exist` returned unbranded plain-text `HTTP 404`. |
| **BUG-006** | **LOW** | **REPRODUCED (Code/Assets)** | `frontend/static/assets/img/` still holds unresized large images (`student_background.jpg` 395 KB, `sudent_Pratical3.jpeg` 365 KB, `student_in_class.jpg` 343 KB, `sudent_Pratical.jpeg` 336 KB, `curriculum.jpg` 240 KB) and `styles.css` is 181 KB. Throttled slow-3G timing was not re-measured in Phase 35.1. |
| **BUG-007** | **LOW** | **REPRODUCED (Visual Overlap)** | On `/login` at `360×740`, `.auth-brand-name` bounding box (`x=88..303.17, y=134.58..155.73`) overlaps `.auth-corner-tr` (`x=100..360, y=96.16..276.16`). Although `.auth-brand-bar` has `z-index: 2` above `.auth-corner-tr` (`z-index: 1`), dark navy `.auth-brand-name` text (`color: var(--navy)`) sits directly over the `#002045` dark navy SVG corner fill. |
| **BUG-008** | **LOW** | **REPRODUCED (FAIL)** | On `/` at `360×740`, `.rccu-slideshow-dot` measures `22×8` px active (`8×8` px inactive in `styles.css:3035-3058`), below `24×24` px touch targets. Playwright confirmed `<h1>` count is `2` on `/apply` (`apply.html:6,41`) and `2` on `/gallery` (`gallery.html:3,21`). |
| **BUG-009** | **LOW** | **REPRODUCED (FAIL)** | `backend/handlers/password_reset.go:245` (`CompleteReset`) and `backend/handlers/account_activation.go:139` (`CompleteActivation`) still run `helpers.HashPassword(newPassword)` before checking/consuming the token in PostgreSQL (`:260` and `:156`). |
| **NEW-002** | **LOW** | **REPRODUCED (FAIL)** | `backend/handlers/notices.go:122` still executes `SELECT COUNT(*) FROM notices WHERE status = 'published' AND expires_at > NOW()` without filtering by caller `audience`. |
| **NEW-003** | **LOW** | **REPRODUCED (Test Code)** | `frontend/tests/pages.test.mjs:46` still uses `new Date().toISOString().slice(0, 10)` (UTC date). Passed at `10:04 WAT` (`36/36`), but remains exposed to failing between `00:00` and `01:00 WAT`. |

---

## 8. Environment Preparation Test Results

| Suite / Check | Result | Scope & Notes |
|---|---|---|
| `cd frontend && npm test` (`node --test tests/*.test.mjs`) | **PASS** | `36/36` tests passed (run at `10:04 WAT`). |
| `cd backend && go test ./handlers -run TestNoFrontendFileCarriesThePaystackSecret` | **PASS** | Verified newly added `frontend/package.json`, `package-lock.json`, and `node_modules/` introduce zero Paystack secret markers. |
| Project-local Playwright Chromium smoke launch & page check | **PASS** | Chromium `158.0.8127.18` launched via `frontend/node_modules/playwright-core`; loaded `/`, `/login`, `/apply`, `/gallery` on `:18082` with `0` page/network errors. |
| Isolated Backend Smoke Test (`127.0.0.1:18082` -> `acceptance_test_db`) | **PASS** | Verified startup, `/healthz`, `/health`, `/readyz` (401 anon / 200 admin), `/api/admin/health`, login/logout, static assets, zero prod redirects, and clean teardown. |
| Full Phase 35 Acceptance Suite (`e2e.cjs` / portal E2E / Paystack test mode) | **NOT STARTED** | Intentionally stopped after environment verification per Phase 35.1 instructions. |

---

## 9. Remaining Blockers

1. **BLK-01 (Split-Payment Testing — BLOCKED):** `PAYSTACK_CHARGES_SUBACCOUNT` is not provisioned. Owner must create a Paystack **TEST MODE** subaccount and supply its `ACCT_...` code via private configuration before split-settlement Paystack acceptance (`PAY-02`, `PAY-03`, `PAY-05`, `E2E-03`) can run.
2. **E2E Script Binary Path Defaults (Local Config Note):** `frontend/tests/e2e/e2e.cjs` defaults `CHROME_PATH` to `/usr/bin/google-chrome` (missing) and `bug00{1,2,3}_remediation.cjs` default `PLAYWRIGHT_MODULE` to `'playwright'` and `CHROME_BIN` to `/usr/bin/google-chrome`. When invoking those scripts in Phase 35, pass `CHROME_PATH=/home/learn2earnlab/.cache/ms-playwright/chromium-1254/chrome-linux64/chrome` (or `CHROME_BIN=...` and `PLAYWRIGHT_MODULE=playwright-core`), or run Playwright without overriding `executablePath` to use its managed `chromium-1254`.
3. **Firefox Sandbox Restriction:** `firefox-1572` cannot launch inside this sandbox (`CanCreateUserNamespace() clone() failure: ENOSYS`); Phase 35 browser acceptance here must target Chromium (`158.0.8127.18`).
4. **Outbound Email / SMS & Public Webhooks:** Local Phase 35 runs use disabled SMTP/SMS (`SMS_ENABLED=false`, `BREVO_API_KEY=""`) to prevent real external notifications, so live Brevo email delivery and Paystack asynchronous webhook delivery remain deferred to staging/production UAT.
5. **Unresolved Code Defects (`NEW-001` HIGH; `BUG-004`–`BUG-009`, `NEW-002`, `NEW-003` LOW):** Confirmed reproducible and awaiting remediation decisions before production sign-off.

---

## 10. Readiness Verdict: Can Phase 35 Full Acceptance Testing Safely Begin?

**YES — Conditionally (`PASS` for Isolated Local Acceptance / `BLOCKED` for Paystack Split-Payment Acceptance).**

Phase 35 full application acceptance testing against the isolated local PostgreSQL database (`acceptance_test_db` on `/tmp:5433`) using headless Chromium (`158.0.8127.18`) and local `playwright-core` (`1.65.0`) **can safely begin**, provided:
1. The backend is started strictly with the isolated process environment overrides documented in Section 2 (never using `backend/.env`'s Supabase `DATABASE_URL`, live/Brevo mail, or Neon).
2. Paystack split-settlement test cases (`PAY-02`, `PAY-03`, `PAY-05`, `E2E-03`) remain marked **BLOCKED** until the project owner supplies a Paystack **TEST MODE** subaccount code (`PAYSTACK_CHARGES_SUBACCOUNT`), and real email/SMS delivery checks are kept disabled locally.

**Phase 35.1 preparation is complete. Execution has been stopped prior to starting Phase 35 full acceptance testing.**
