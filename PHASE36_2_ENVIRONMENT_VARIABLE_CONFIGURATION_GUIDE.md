# Phase 36.2 — Environment Variable Configuration Guide

**Project:** Richsteve Academy School Management System (`~/Richsteve-website`)  
**Scope:** Complete inventory of every environment variable accessed across the Go backend, frontend test runners, database tooling, external services, and deployment configuration.  
**Related Templates:**
- [backend/.env.example](file:///home/student/Richsteve-website/backend/.env.example)
- [backend/.env.testing.example](file:///home/student/Richsteve-website/backend/.env.testing.example)
- [backend/.env.production.example](file:///home/student/Richsteve-website/backend/.env.production.example)
- [PHASE36_2_OWNER_CONFIGURATION_CHECKLIST.md](file:///home/student/Richsteve-website/PHASE36_2_OWNER_CONFIGURATION_CHECKLIST.md)

> [!IMPORTANT]
> - `backend/.env` is **never** loaded during `go test` (`backend/internal/dotenv/dotenv.go` ignores `.env` inside test binaries).
> - In `APP_ENV=production` or `APP_ENV=staging`, `helpers.ValidateDeploymentConfiguration` ([deployment_config.go](file:///home/student/Richsteve-website/backend/helpers/deployment_config.go)) runs before opening the database and refuses to start (`log.Fatal`) if any required production variable is missing, malformed, or unsafe.
> - Frontend browser code (`frontend/static/js/`) reads **zero** `process.env` variables; the Go backend injects only the non-secret `PAYSTACK_PUBLIC_KEY` and `SCHOOL_CONTACT_EMAIL` into templates/responses.

---

## 1. Core Application & Server

| Variable Name | Purpose | Required / Optional | Environment Required | Safe Example Format | Where to Obtain | Secret? | Default Value | Behaviour When Missing |
| :--- | :--- | :--- | :--- | :--- | :--- | :---: | :--- | :--- |
| `APP_ENV` | Selects runtime strictness (`production`, `staging`, `development`, `test`). | **Required** | All (`production` on Render) | `production` | Set by operator / `render.yaml` | No | `""` (empty) | Startup **refuses to boot** (`APP_ENV is not set`). Missing/unknown values fail closed (`IsLocalEnvironment() == false`). |
| `APP_DEBUG` | Controls detailed HTTP error rendering, non-Secure cookies in dev, and template hot-reloading. | **Optional** (must NOT be `"true"` in prod/staging) | Local dev (`true`); Prod/Staging (`false`) | `false` | Set by operator / `render.yaml` | No | `false` (unset != `"true"`) | Treated as `false` (safe production mode). Setting `"true"` in prod/staging **refuses to boot**. |
| `APP_BASE_URL` | Canonical public origin used for `CanonicalHost` 301 redirects, Paystack callback URLs, password reset links, and account activation links. | **Required** in prod/staging; Optional in dev/test | Production, Staging | `https://richsteveschool.com.ng` | School's canonical HTTPS domain | No | Local dev/test falls back to `http://localhost:<PORT>`; prod returns `""` | Prod/staging **refuses to boot**. Must be `https://`, no path/query, not `localhost`, and in `production` must NOT end in `.onrender.com`. |
| `PORT` | TCP port the Go HTTP server listens on. | **Optional** (Render sets `10000`) | All | `10000` | Render platform / `render.yaml` | No | `3000` | Server listens on `:3000` (`helpers.ServerPort()`). |
| `STATIC_DIR` | Path to `frontend/static` served at `/static/`. Also used to locate `../templates` when `TEMPLATE_DIR` is unset. | **Optional** | Render (`../frontend/static`) | `../frontend/static` | Repository layout (`render.yaml`) | No | Searches `../frontend/static/` and `frontend/static/` in `main.go` | Falls back to relative directory checks in `main.go` and `frontend.go`. |
| `TEMPLATE_DIR` | Explicit path to `frontend/templates`. | **Optional** | Only if binary runs outside repo tree | `/app/frontend/templates` | Repository layout | No | Derived from `STATIC_DIR/../templates`, then relative candidates | `frontend.go` probes `STATIC_DIR/../templates`, `../frontend/templates`, `../../frontend/templates`, `frontend/templates`. Fails startup (`ValidateFrontend`) if none found. |
| `UPLOAD_ROOT` | Local filesystem root for uploads when Cloudinary is unset (dev/test only). | **Optional** | Local dev / E2E tests | `/tmp/richsteve-test-uploads` | Local writable directory | No | `../frontend/static/uploads` | Uses `../frontend/static/uploads`. Ignored for writes when Cloudinary is configured. |
| `SCHOOL_CONTACT_EMAIL` | Public contact email displayed on public pages and `mailto:` links. | **Optional** | All | `info@richsteveschool.com.ng` | School administration | No | `richsteve503@gmail.com` | Falls back to `richsteve503@gmail.com` (also falls back if value fails `mail.ParseAddress`). |
| `DISABLE_RUNTIME_SCHEMA_FALLBACK` | **Removed in Checkpoint 4 C1.** Runtime startup never creates or alters schema, and no environment value can re-enable it. | Not used | — | — | — | No | — | Schema creation is performed only by the separately authorised `-migrate` command. |

---

## 2. Database Configuration (PostgreSQL)

> [!IMPORTANT]
> **Updated by Checkpoint 4 C1.** Runtime and migration credentials are separate: the web server reads only `DATABASE_URL`; the migration command reads only `MIGRATION_DATABASE_URL`. Neither falls back to the other. `DB_*` is a local-loopback development convenience only and is rejected in deployed environments. Neon is cancelled and is not a supported provider or migration destination.

| Variable Name | Purpose | Required / Optional | Environment Required | Safe Example Format | Where to Obtain | Secret? | Default Value | Behaviour When Missing |
| :--- | :--- | :--- | :--- | :--- | :--- | :---: | :--- | :--- |
| `DATABASE_URL` | Full PostgreSQL DSN for the web server's runtime identity. | **Required** in deployed environments | Production, Staging; local dev may use it too | `postgresql://<runtime-role>:<password>@<host>:5432/<database>?sslmode=require` | Database provider / DBA | **Yes** | `""` | `ValidateDeploymentConfiguration` and `database.OpenRuntimeDB()` fail at startup. No fallback to `MIGRATION_DATABASE_URL` or `DB_*` in a deployed environment. |
| `MIGRATION_DATABASE_URL` | Full PostgreSQL DSN for the migration identity; used only by `-migrate` and `-migrate-status`. | **Required** for migration commands | Migration operator/job only — never the web service | `postgresql://<migration-role>:<password>@<host>:5432/<database>?sslmode=require` | Database provider / DBA | **Yes** | `""` | Migration commands fail with an actionable error; they never use `DATABASE_URL`. |
| `DB_HOST` | Local-development fallback host when `DATABASE_URL` is unset. | **Optional** | Local loopback development only | `127.0.0.1` | Local PostgreSQL setup | No | `""` | Requires the complete `DB_*` set; the assembled DSN must resolve to loopback or startup refuses it. Rejected in deployed environments. |
| `DB_PORT` | Local-development fallback port. | **Optional** | Local loopback development only | `5432` | Local PostgreSQL setup | No | `""` | Incomplete `DB_*` configuration is rejected. |
| `DB_USER` | Local-development fallback username. | **Optional** | Local loopback development only | `postgres` | Local PostgreSQL setup | No | `""` | Incomplete `DB_*` configuration is rejected. |
| `DB_PASSWORD` | Local-development fallback password. | **Optional** | Local loopback development only | `<local-db-password>` | Local PostgreSQL setup | **Yes** | `""` | Error messages never include this value. |
| `DB_NAME` | Local-development fallback database name. | **Optional** | Local loopback development only | `richsteve_dev` | Local PostgreSQL setup | No | `""` | Incomplete `DB_*` configuration is rejected. |
| `DB_SSLMODE` | SSL mode for the local `DB_*` DSN. | **Optional** | Local loopback development only | `disable` | PostgreSQL driver option | No | `require` | Defaults to `require` when the local fallback is used. |
| `DB_MAX_OPEN_CONNS` | `sql.DB.SetMaxOpenConns` pool cap. | **Optional** | Production (recommended `10`) | `10` | Tuned to Supabase pooler limit | No | `5` | Defaults to `5` (if unset, invalid, or `< 1`). |
| `DB_MAX_IDLE_CONNS` | `sql.DB.SetMaxIdleConns` pool size (clamped to `<= DB_MAX_OPEN_CONNS`). | **Optional** | Production (recommended `5`) | `5` | Tuned to workload | No | `2` | Defaults to `2` (if unset, invalid, or `< 0`). |
| `DB_CONN_MAX_LIFETIME` | Go duration for `SetConnMaxLifetime` (e.g., `5m`, `10m`). | **Optional** | Production | `10m` | Tuned to pooler timeouts | No | `5m` | Defaults to `5m` (if unset, invalid, or `<= 0`). |
| `DB_CONN_MAX_IDLE_TIME` | Go duration for `SetConnMaxIdleTime` (e.g., `2m`, `5m`). | **Optional** | Production | `5m` | Tuned to pooler timeouts | No | `2m` | Defaults to `2m` (if unset, invalid, or `<= 0`). |

---

## 3. Authentication & Bootstrap Accounts

| Variable Name | Purpose | Required / Optional | Environment Required | Safe Example Format | Where to Obtain | Secret? | Default Value | Behaviour When Missing |
| :--- | :--- | :--- | :--- | :--- | :--- | :---: | :--- | :--- |
| `JWT_SECRET` | HMAC-SHA256 signing key for session JWTs. | **Required** | All | `<64-char-hex-string>` | `openssl rand -hex 32` | **Yes** | `""` | Startup **refuses to boot** (`< 32` chars in prod/staging; `< 16` chars in `ValidateJWTConfiguration`). |
| `ADMIN_ID` | Primary administrator login identifier (case-insensitive match). | **Required** | Production, Staging (Recommended Dev) | `admin@richsteveschool.com.ng` | Chosen by school owner | No (identifier) | `""` | Prod/staging **refuses to boot**. In dev, admin login fails with `administrator account configured: false` logged. |
| `ADMIN_PASSWORD_HASH` | Literal bcrypt hash for `ADMIN_ID` (takes precedence over `*_B64`). | **Required** (either this OR `*_B64`) | Dev (wrap in single quotes) or Prod | `'$2a$12$example...'` | `cd backend && go run ./scripts/generate_admin.go "<password>"` | **Yes** (credential verifier) | `""` | Falls back to `ADMIN_PASSWORD_HASH_B64`. If both missing/invalid bcrypt, prod/staging **refuses to boot**. |
| `ADMIN_PASSWORD_HASH_B64` | Base64-encoded bcrypt hash for `ADMIN_ID` (avoids `$` escaping in Render). | **Required** (if `ADMIN_PASSWORD_HASH` unset) | Production, Staging (`render.yaml`) | `JDJhJDEyJC4uLg==` | `printf '%s' '<bcrypt_hash>' \| base64 -w0` | **Yes** (credential verifier) | `""` | Prod/staging **refuses to boot** if both `ADMIN_PASSWORD_HASH` and `ADMIN_PASSWORD_HASH_B64` are missing/invalid. |
| `ADMIN_STAFF_ID` | Secondary `staff` role login identifier. | **Optional** | Production (if staff account used) | `staff@richsteveschool.com.ng` | Chosen by school owner | No | `""` | Admin-staff environment login is disabled; does not block startup. |
| `ADMIN_STAFF_PASSWORD_HASH` | Literal bcrypt hash for `ADMIN_STAFF_ID`. | **Optional** | Only if `ADMIN_STAFF_ID` is set | `'$2a$12$example...'` | `generate_admin.go` | **Yes** | `""` | Falls back to `ADMIN_STAFF_PASSWORD_HASH_B64`. |
| `ADMIN_STAFF_PASSWORD_HASH_B64` | Base64-encoded bcrypt hash for `ADMIN_STAFF_ID`. | **Optional** | Production (if `ADMIN_STAFF_ID` set) | `JDJhJDEyJC4uLg==` | Base64 of bcrypt hash | **Yes** | `""` | Admin-staff environment login cannot authenticate if both hashes are empty. |

---

## 4. Payment Services (Paystack)

| Variable Name | Purpose | Required / Optional | Environment Required | Safe Example Format | Where to Obtain | Secret? | Default Value | Behaviour When Missing |
| :--- | :--- | :--- | :--- | :--- | :--- | :---: | :--- | :--- |
| `PAYSTACK_SECRET_KEY` | Paystack API Bearer secret and HMAC-SHA512 webhook signing secret. | **Required** | Production, Staging | `sk_test_...` (staging/test) or `sk_live_...` (prod go-live) | Paystack Dashboard -> Settings -> API Keys & Webhooks | **Yes** | `""` | Prod/staging **refuses to boot** (`PAYSTACK_SECRET_KEY and PAYSTACK_PUBLIC_KEY must both be set`, or if one is test and the other live). Webhooks return 500/reject. |
| `PAYSTACK_PUBLIC_KEY` | Paystack inline checkout key passed to student payment page & `/payment/initialize` response. | **Required** | Production, Staging | `pk_test_...` (staging/test) or `pk_live_...` (prod go-live) | Paystack Dashboard -> Settings -> API Keys & Webhooks | No (public key) | `""` | Prod/staging **refuses to boot**. Checkout modal cannot initialize on frontend. |
| `PAYMENT_SPLIT_ENABLED` | Master env flag (`"true"`) enabling Paystack subaccount split settlement when Migration 038 is active. | **Optional** (Recommended explicit `"false"` or `"true"`) | Production (if split enabled) | `false` (until subaccount verified) | Owner architectural setting | No | `false` | Split settlement is disabled (`ActiveSplit = false`). See `PHASE36_2_3_PAYSTACK_READINESS.md` regarding silent fallback risk when `true` without subaccount. |
| `PAYSTACK_CHARGES_SUBACCOUNT` | Paystack subaccount code (`ACCT_...`) receiving developer charges & bearing Paystack fee (when `DefaultBearer=subaccount`). | **Optional** at boot; **Required** when `PAYMENT_SPLIT_ENABLED=true` | Production/Staging (when split enabled) | `ACCT_xxxxxxxxxx` | Paystack Dashboard -> Subaccounts (Test Mode first, then Live Mode) | No (account identifier, treat carefully) | `""` | **CRITICAL RISK:** Currently `charging_service.go` silently falls back to non-split mode instead of failing closed if `PAYMENT_SPLIT_ENABLED=true` and `PAYSTACK_CHARGES_SUBACCOUNT` is empty. See Phase 36.2.3 report. |

---

## 5. Email & SMS (Brevo / SMTP)

| Variable Name | Purpose | Required / Optional | Environment Required | Safe Example Format | Where to Obtain | Secret? | Default Value | Behaviour When Missing |
| :--- | :--- | :--- | :--- | :--- | :--- | :---: | :--- | :--- |
| `MAIL_PROVIDER` | Selects email transport (`brevo` or `smtp`). | **Optional** (Explicit `brevo` in `render.yaml`) | Production (`brevo`) | `brevo` | Deployment config | No | `brevo` if `BREVO_API_KEY` set, else `smtp` | Unknown values cause startup failure (`MAIL_PROVIDER must be brevo or smtp`) and send error. |
| `BREVO_API_KEY` | Brevo v3 HTTP API key (`api-key` header) for transactional emails. | **Required** when `MAIL_PROVIDER=brevo` | Production, Staging | `xkeysib-xxxxxxxxxxxxxxxx` | Brevo Dashboard -> SMTP & API -> API Keys | **Yes** | `""` | Prod/staging **refuses to boot** if `MAIL_PROVIDER=brevo`. Note: Brevo IP allowlisting may return HTTP 401 if Render egress IPs are not authorized. |
| `MAIL_FROM` | Verified sender email address used by Brevo API. | **Required** when `MAIL_PROVIDER=brevo` (falls back to `SMTP_USER`) | Production, Staging | `noreply@richsteveschool.com.ng` | Verified domain/sender in Brevo Dashboard -> Senders & Domains | No | Falls back to `SMTP_USER` | Prod/staging **refuses to boot** if both `MAIL_FROM` and `SMTP_USER` are empty. |
| `MAIL_FROM_NAME` | Display name shown in `From` header for Brevo emails. | **Optional** | Production, Staging | `Richsteve Academy` | School branding | No | `Richsteve Academy` | Uses `Richsteve Academy`. |
| `SMTP_HOST` | SMTP server hostname (used when `MAIL_PROVIDER=smtp`). | **Required** for SMTP mode | Local dev (if using SMTP) | `smtp.gmail.com` | Mail provider | No | `""` | Prod/staging refuses boot in SMTP mode; Render free tier blocks outbound ports 25/465/587. |
| `SMTP_PORT` | SMTP port (used when `MAIL_PROVIDER=smtp`). | **Required** for SMTP mode | Local dev (if using SMTP) | `587` | Mail provider | No | `""` | Same as `SMTP_HOST`. |
| `SMTP_USER` | SMTP username & fallback `MAIL_FROM`. | **Required** for SMTP mode | Local dev (if using SMTP) | `noreply@richsteveschool.com.ng` | Mail provider | No | `""` | Same as `SMTP_HOST`. |
| `SMTP_PASSWORD` | SMTP password/app password. | **Required** for SMTP mode | Local dev (if using SMTP) | `<smtp-app-password>` | Mail provider | **Yes** | `""` | Same as `SMTP_HOST`. |
| `SMS_ENABLED` | Master switch (`"true"`) enabling transactional SMS outbox worker. | **Optional** | Production (keep `false` unless approved) | `false` | Owner business decision | No | `false` | Worker does not start (`sms.StartWorker` returns no-op); `SendSMS` returns `nil` without network calls. |
| `BREVO_SMS_API_KEY` | Dedicated Brevo API key for SMS (never falls back to `BREVO_API_KEY`). | **Required** ONLY if `SMS_ENABLED=true` | Production (if SMS enabled) | `xkeysib-xxxxxxxxxxxxxxxx` | Brevo Dashboard -> SMTP & API (separate SMS key recommended) | **Yes** | `""` | If `SMS_ENABLED=true`, `SendSMS` returns error `BREVO_SMS_API_KEY is not set` (logged by outbox worker). |
| `BREVO_SMS_SENDER` | SMS sender ID shown on recipient phones (<=11 ASCII alnum chars, or <=15 digits; **no spaces**). | **Required** ONLY if `SMS_ENABLED=true` | Production (if SMS enabled) | `Richsteve` | Registered/approved sender ID in Brevo | No | `""` | If `SMS_ENABLED=true`, invalid/empty sender fails `validSenderName` (e.g., `"Richsteve School"` = 16 chars with space -> **rejected**). |
| `SMS_WORKER_INTERVAL_SECONDS` | Poll interval in seconds for `sms_outbox`. | **Optional** | Only if `SMS_ENABLED=true` | `10` | Operator tuning | No | `10` | Uses `10` seconds (logs warning and falls back if non-positive/invalid). |
| `SMS_WORKER_BATCH` | Max `sms_outbox` rows attempted per sweep. | **Optional** | Only if `SMS_ENABLED=true` | `20` | Operator tuning | No | `20` | Uses `20` rows. |
| `SMS_MAX_ATTEMPTS` | Max delivery attempts per SMS outbox row. | **Optional** | Only if `SMS_ENABLED=true` | `1` | Operator tuning | No | `1` | Uses `1` attempt (prevents duplicate billing on ambiguous timeouts). |

---

## 6. File Storage (Cloudinary)

| Variable Name | Purpose | Required / Optional | Environment Required | Safe Example Format | Where to Obtain | Secret? | Default Value | Behaviour When Missing |
| :--- | :--- | :--- | :--- | :--- | :--- | :---: | :--- | :--- |
| `CLOUDINARY_CLOUD_NAME` | Cloudinary account cloud name. | **Required** in prod/staging; Optional in dev/test | Production, Staging | `dxxxxxxxxx` | Cloudinary Dashboard -> Programmable Media -> Dashboard | No | `""` | Prod/staging **refuses to boot**. In dev/test, if all 3 are unset, falls back to local disk (`UPLOAD_ROOT`); if partially set (1 or 2 of 3), uploads fail loudly. |
| `CLOUDINARY_API_KEY` | Cloudinary API key for authenticated uploads & signed delivery URLs. | **Required** in prod/staging; Optional in dev/test | Production, Staging | `123456789012345` | Cloudinary Dashboard -> Settings -> API Keys | No (paired with secret) | `""` | Same as `CLOUDINARY_CLOUD_NAME`. |
| `CLOUDINARY_API_SECRET` | Cloudinary API secret for signing authenticated uploads and delivery URLs. | **Required** in prod/staging; Optional in dev/test | Production, Staging | `<cloudinary-api-secret>` | Cloudinary Dashboard -> Settings -> API Keys | **Yes** | `""` | Same as `CLOUDINARY_CLOUD_NAME`. |
| `CLOUDINARY_URL` *(Note)* | **Not read by Go app code** (`cloudinary_service.go` uses the 3 separate vars above), though cleared in local E2E runs to avoid any SDK fallback. | **Not used** | Local E2E isolation (set `""`) | `""` | N/A | **Yes** (if ever set) | `""` | Ignored by `NewCloudinaryServiceFromEnv()`. |

---

## 7. Tests, CI & Operational Scripts

| Variable Name | Purpose | Required / Optional | Environment Required | Safe Example Format | Where to Obtain | Secret? | Default Value | Behaviour When Missing |
| :--- | :--- | :--- | :--- | :--- | :--- | :---: | :--- | :--- |
| `INTEGRATION_CHECK_AUTHORIZED` | Safety gate (`"yes"`) required by `go run ./cmd/integration-check`. | **Required** for integration-check CLI | Manual authorized staging probe | `yes` | Explicit operator invocation | No | `""` | Tool immediately exits 1 (`refusing to run`). |
| `RCCU_ALLOW_DESTRUCTIVE_DB_TESTS` | Opt-in (`"1"`) allowing `testdb.Destructive` DDL/schema tests. | **Required** for migration/audit DB tests | CI / local test DB | `1` | Test runner | No | `""` | Destructive DB tests skip cleanly. |
| `RCCU_ALLOW_REMOTE_TEST_DB` | Opt-in (`"1"`) allowing non-localhost test DB in `testdb`. | **Optional** | Only if testing against remote throwaway DB | `0` | Test runner | No | `0` | Non-localhost test DSNs fail immediately. |
| `RCCU_PRODUCTION_DB_HOSTS` | Comma-separated hostnames always blocked from `testdb` runs. | **Required** for remote test targets | Local developer workstation / CI | `<production-host>` (comma-separated; no real host in this example) | Operator (non-secret) | No | `""` | Test helpers read only explicit process environment variables; they never read `.env`. A remote test DSN without this list fails closed. |
| `RCCU_PRODUCTION_SYSTEM_IDENTIFIER` | Production PostgreSQL cluster `system_identifier` used to reject a test target on the production cluster. | **Required** for remote test targets | Local developer workstation / CI | `<bigint-from-pg_control_system>` | Operator (non-secret) | No | `""` | Remote test DSNs fail closed without it. |
| `RCCU_TEST_CLUSTER_ADMIN_DATABASE_URL` | Optional test-only privileged connection to the disposable test cluster, used only to read `system_identifier`. | **Optional** | CI / local DB test run | `postgres://...@127.0.0.1:5433/acceptance_test_db?sslmode=disable` | Test harness operator | **Yes** | `""` | If supplied, it must reach the same cluster as the test DSN. Never used by the application runtime. |
| `RCCU_TEST_DB_SENTINEL_TOKEN` | Expected token in the pre-provisioned disposable-database sentinel row. | **Required** for remote and destructive tests | CI / local DB test run | `<random-token>` | Test harness operator | No (test-only) | `""` | Remote/destructive tests fail closed; the helper never creates the sentinel. |
| `RCCU_REQUIRE_CLUSTER_IDENTITY` | When `1`, require server-observed cluster identity even for a local target. | **Optional** | Strict CI / local DB test run | `1` | Test runner | No | `""` | Identity is still verified whenever a privileged test-cluster DSN is supplied. |
| `RCCU_MIGRATION_TEST_DATABASE_URL` | Isolated test DB DSN for `database` migration tests & payment concurrency DB tests. | **Optional** (Required in CI) | CI / DB test run | `postgres://postgres:postgres@127.0.0.1:5433/acceptance_test_db?sslmode=disable` | Local PostgreSQL test instance | No (local test) | `""` | Those DB tests skip cleanly. |
| `RCCU_AUDIT_TEST_DATABASE_URL` | Isolated test DB DSN for `remediation_db_test.go` & `audit_workflow_db_test.go`. | **Optional** (Required in CI) | CI / DB test run | Same local test DB DSN | Local PostgreSQL test instance | No | `""` | Those DB tests skip cleanly. |
| `PENDING_TEST_DATABASE_URL` | Isolated test DB DSN for `admin_pending_count_db_test.go`. | **Optional** (Required in CI) | CI / DB test run | Same local test DB DSN | Local PostgreSQL test instance | No | `""` | Test skips cleanly. |
| `FEE_TEST_DATABASE_URL` | Isolated test DB DSN for `fee_balance_db_test.go` & `payment_total_db_test.go`. | **Optional** (Required in CI) | CI / DB test run | Same local test DB DSN | Local PostgreSQL test instance | No | `""` | Tests skip cleanly (and emit audit skip log). |
| `REGNUMBER_TEST_DATABASE_URL` | Isolated test DB DSN for `regnumber_db_test.go`. | **Optional** (Required in CI) | CI / DB test run | Same local test DB DSN | Local PostgreSQL test instance | No | `""` | Test skips cleanly. |
| `ACCEPTANCE_DB_URL` | Target DSN for `scripts/reset_acceptance_e2e_db.sh` (must target `acceptance_test_db` on port `5433`). | **Optional** | Local E2E reset | `postgres://postgres@/acceptance_test_db?host=/tmp&port=5433&sslmode=disable` | Local PostgreSQL test instance | No | `postgres://postgres@/acceptance_test_db?host=/tmp&port=5433&sslmode=disable` | Uses default `acceptance_test_db` on `/tmp:5433`; refuses any URL matching `neon`, `supabase`, `render`, or external domains. |
| `FIXTURES_FILE` | Override path to `fixtures.sql` in `reset_acceptance_e2e_db.sh`. | **Optional** | Local E2E reset | `frontend/tests/e2e/fixtures.sql` | Repository | No | `<repo>/frontend/tests/e2e/fixtures.sql` | Uses default repo `fixtures.sql`. |
| `RUN_BROWSER_TESTS` | Opt-in (`"1"`) for Go `TestBrowserBUG00[123]RegressionSuite`. | **Optional** | Local Playwright verification | `1` | Test runner | No | `""` | Browser tests skip cleanly (e.g., in CI without Chrome). |
| `PLAYWRIGHT_NODE_PATH` | `NODE_PATH` passed by Go browser tests to `node`. | **Optional** | Local Playwright verification | `/usr/lib/node_modules` | Local Playwright install | No | `""` | Node uses default module resolution. |
| `PLAYWRIGHT_MODULE` | Module name/path imported by `frontend/tests/e2e/*.cjs`. | **Optional** | Local Playwright verification | `playwright-core` | Local Playwright install | No | `playwright-core` (`e2e.cjs`) / `playwright` (`bug00*_remediation.cjs`) | Uses script default. |
| `CHROME_BIN` / `CHROME_PATH` | Browser executable path (`CHROME_BIN` in `bug00*_remediation.cjs`, `CHROME_PATH` in `e2e.cjs` & `run_phase35_acceptance.mjs`). | **Optional** | Local Playwright verification | `/usr/bin/google-chrome` | Local Chrome/Chromium install | No | `/usr/bin/google-chrome` (or Playwright cache path in `run_phase35_acceptance.mjs`) | Uses script default. |
| `BASE` | Target HTTP URL for E2E Node scripts. | **Optional** | Local Playwright verification | `http://127.0.0.1:18082` | Local test server | No | `http://127.0.0.1:18082` | Uses `http://127.0.0.1:18082` (or `httptest` URL when launched by Go). |
| `E2E_PASSWORD` | Seeded test user password used by `e2e.cjs` and `run_phase35_acceptance.mjs`. | **Optional** | Local Playwright verification | `Passw0rd!Test` | Matches `fixtures.sql` | No | `Passw0rd!Test` | Uses `Passw0rd!Test`. |
| `RCCU_AUDIT_BROWSER`, `RCCU_REACT_BROWSER`, `RCCU_PLAYWRIGHT_MODULE`, `RCCU_BROWSER_FIXTURE`, `RCCU_CHROME_PATH` | Legacy browser audit harness variables (`audit_workflow_db_test.go`, `audit_browser.cjs`). | **Optional** | Legacy audit test | `false` | Test runner | No | `""` / `/opt/google/chrome/chrome` | Browser subtest inside `audit_workflow_db_test.go` does not run unless `"true"`. |
| `PGSERVICE`, `PGSERVICEFILE`, `PGHOST` | Inspected by `internal/testdb` to prevent DSN host bypasses. | **Optional** (avoid setting during tests) | Test safety guard | Unset | PostgreSQL client env | No | `""` | If `PGSERVICE`/`PGSERVICEFILE` is set when DSN omits host, `testdb` refuses the DSN. |
| `SOURCE_DATABASE_URL`, `TARGET_DATABASE_URL`, `SUPABASE_DATABASE_URL` | Used by historical `scripts/neon-to-supabase/*.sh` scripts (**DO NOT RUN** per current policy). | **Not Used** | Historical migration scripts only | N/A | N/A | **Yes** | `""` | Scripts exit 1 if required URL variable is unset. |
