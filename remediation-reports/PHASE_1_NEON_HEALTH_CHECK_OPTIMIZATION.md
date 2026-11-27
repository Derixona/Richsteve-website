# Richsteve Academy — Remediation Phase 1: Database Health Check Optimization

**Project:** Richsteve Academy School Management System (`~/Richsteve-website`)  
**Role:** Senior Go Backend Engineer, PostgreSQL DBA, Security Engineer, QA Engineer  
**Date:** November 22, 2026  
**Status:** Implementation Complete — Ready for Review & Approval (Not Deployed, No Commits Pushed)  

---

## 1. Executive Summary & Root Cause

### 1.1 Problem Statement
The Neon PostgreSQL database running on the serverless free tier exhausted its monthly allowance of 100 CU-hours mid-billing cycle (SQLSTATE 53000 / compute quota lockout). The database audit identified that while database connection pooling was reused, automated health checks periodically executed `db.PingContext()` on PostgreSQL over the wire.

### 1.2 Root Cause Analysis
1. **Database-Coupled Liveness Probe:** In [backend/handlers/health.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/health.go), the existing `/health` handler unconditionally issued a ping probe:
   ```go
   ctx, cancel := context.WithTimeout(r.Context(), healthCheckTimeout)
   defer cancel()
   if err := db.PingContext(ctx); err != nil { ... }
   ```
2. **Platform Configuration Coupling:** In [render.yaml](file:///home/learn2earnlab/Richsteve-website/render.yaml), Render was configured with:
   ```yaml
   healthCheckPath: /health
   ```
3. **The Compute Wakeup Cascade:**
   - Render's platform health check mechanism periodically polled `/health` during deployments and runtime.
   - Any external uptime monitor (e.g. UptimeRobot, Freshping, or cron pingers hitting `/health`) transmitted continuous HTTP requests.
   - Every `/health` request transmitted a PostgreSQL wire-protocol packet to Neon.
   - For a serverless database configured to auto-suspend after 5 minutes of inactivity, continuous probes reset the idle countdown every few minutes or cold-started suspended compute.
   - Continuous activation consumed:
     $$\text{720 hours/month} \times 0.25\text{ CU} = 180\text{ CU-hours}$$
     This exceeded the monthly free-tier budget of 100 CU-hours in ~16.7 days.

---

## 2. Architecture & Design Decisions

### 2.1 Two-Tier Decoupled Health Architecture
To decouple HTTP process liveness from PostgreSQL compute activation while preserving operational visibility, we implemented a dual-probe model:

```
                          [ Incoming Probes ]
                                   │
         ┌─────────────────────────┴─────────────────────────┐
         ▼                                                   ▼
   GET /healthz                                        GET /health (or /readyz)
 (Liveness Probe)                                   (Diagnostic Readiness Probe)
 - Platform & External Monitors                     - Manual Operational Verification
 - Zero Database Interaction                        - Executes db.PingContext()
 - HTTP 200 {"status":"ok"}                         - HTTP 200 {"status":"ok"} or 503 {"status":"degraded"}
 - Cache-Control: no-store                          - Redacts sensitive errors to logs
 - Neon Compute Remains Suspended                   - Protected from automated polling
```

1. **Liveness Probes (`GET /healthz` & `GET /health`):**
   - Pure HTTP container responsiveness checks.
   - Perform **zero** database operations under all circumstances: no SQL queries, no `db.PingContext()`, no connection pool allocations, and no session lookups.
   - Query parameters and headers are permanently ignored.
   - Always return HTTP 200 with `{"status":"ok"}` as long as the Go web process is running.
   - Configured in [render.yaml](file:///home/learn2earnlab/Richsteve-website/render.yaml) as `healthCheckPath: /healthz`.
   - Protects the system against legacy third-party automated uptime monitors (e.g. UptimeRobot) targeting `/health` or `/healthz`.
2. **Authenticated Administrator Database Diagnostics (`GET /readyz` & `GET /api/admin/health`):**
   - Both diagnostic endpoints are registered on the `protected` subrouter requiring the `admin` role (`middleware.RequireRole("admin")`).
   - Unauthenticated requests receive HTTP 401 Unauthorized **without touching PostgreSQL**.
   - Non-admin authenticated roles (`student`, `parent`, `teacher`, `staff`) receive HTTP 403 Forbidden **without touching PostgreSQL**.
   - When called by an authenticated administrator:
     - `GET /readyz` executes `db.PingContext(ctx)` to verify database connectivity.
     - `GET /api/admin/health` executes `db.PingContext(ctx)` and returns in-memory connection pool statistics (`open_connections`, `in_use`, `idle`) via `db.Stats()`.
   - Sensitive driver errors, connection strings, and credentials are never returned in HTTP responses and are routed exclusively to server logs.
3. **Zero Unauthenticated Database Wakeups:**
   - **No unauthenticated HTTP endpoint can trigger PostgreSQL connectivity pings.** Any public request to `/healthz` or `/health` executes zero DB operations, ensuring Neon compute remains suspended when idle.

---

## 3. Files Modified & Created

| File | Type | Changes Made |
|---|---|---|
| [backend/handlers/health.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/health.go) | Modified | Added `Healthz()` (permanent database-free liveness handler) and `AdminHealth()` (authorized admin diagnostic handler). Preserved `Health()` for admin-authenticated readiness checks. |
| [backend/handlers/health_test.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/health_test.go) | Modified | Added unit tests: `TestHealthzReturnsOKAndNeverPingsDB`, `TestHealthzAvailableDuringDatabaseOutage`, `TestAdminHealthReportsOKWhenDatabaseAnswers`, `TestAdminHealthReportsDegradedWhenDatabaseIsDown`, and `TestAdminHealthLeaksNoDriverErrors`. |
| [backend/main.go](file:///home/learn2earnlab/Richsteve-website/backend/main.go) | Modified | Registered `GET /healthz` and `GET /health` with `Healthz()` on root router (permanently database-free). Registered `/readyz` and `/api/admin/health` on `protected` router requiring `RequireRole("admin")`. |
| [backend/middleware/request_limits.go](file:///home/learn2earnlab/Richsteve-website/backend/middleware/request_limits.go) | Modified | Added `/healthz` to `CanonicalHost` redirect exemption list alongside `/health` and `/payment/webhook`. |
| [backend/middleware/request_limits_test.go](file:///home/learn2earnlab/Richsteve-website/backend/middleware/request_limits_test.go) | Modified | Added test cases verifying `/healthz` is exempt from canonical host redirection. |
| [backend/remediation_routes_test.go](file:///home/learn2earnlab/Richsteve-website/backend/remediation_routes_test.go) | Modified | Included `/healthz` in `TestHeadIsAcceptedOnPublicPagesAndHealth`. |
| [render.yaml](file:///home/learn2earnlab/Richsteve-website/render.yaml) | Modified | Updated `healthCheckPath: /health` to `healthCheckPath: /healthz`. |
| [backend/health_optimization_test.go](file:///home/learn2earnlab/Richsteve-website/backend/health_optimization_test.go) | Created | Integration test suite verifying that no unauthenticated endpoint can trigger database pings, `/health` and `/healthz` are permanently database-free, and `/readyz` and `/api/admin/health` enforce administrator authentication. |

---

## 4. Before vs. After Behavior

| Dimension | Before Phase 1 | After Phase 1 |
|---|---|---|
| **Render Liveness Check** | Polled `GET /health` | Polls `GET /healthz` |
| **Public Endpoint DB Activity** | Executed `db.PingContext()` on PostgreSQL wire protocol | **Zero database activity across all unauthenticated endpoints** |
| **Legacy Monitor Protection** | External monitors hitting `/health` pinged database | `GET /health` is permanently database-free; external monitors cannot wake Neon |
| **Serverless Neon Compute Impact** | Probes prevented Neon from auto-suspending, consuming CU-hours continuously | Probes do not wake or keep Neon awake; allows 5-minute auto-suspend |
| **Behavior During Database Outage** | `/health` answered 503, causing Render restart loops | `/healthz` answers 200 OK, keeping web container alive to serve cached assets and error handling |
| **Readiness Diagnostics (`/readyz`)** | N/A | Protected by `RequireRole("admin")`; unauthenticated calls return 401 |
| **Host Header Redirection** | Only `/health` exempt from canonical host redirect | `/health` and `/healthz` exempt from host redirect |
| **Security & Information Leakage** | Driver error details logged to stderr, but public endpoints could ping DB | Public endpoints never ping DB; admin diagnostics strictly authenticated and error-redacted |

---

## 5. Security Considerations

1. **Zero Information Leakage on Public Probes:**
   - Both `/healthz` and `/health` return fixed JSON payloads (`{"status":"ok"}` or `{"status":"degraded"}`).
   - Connection strings, database hostnames, usernames, passwords, and driver error messages are never returned in HTTP responses.
   - All diagnostic failure details are written exclusively to server stdout/stderr logs (`logHealthFailure`), accessible only via authenticated cloud provider logs.
2. **Denial-of-Service & Compute Exhaustion Defense:**
   - Moving automated health checks to `/healthz` removes an unauthenticated denial-of-service vector where high-frequency external polling could burn Neon compute credits.
3. **Cache Invalidation:**
   - Both `/healthz` and `/health` enforce `Cache-Control: no-store` to prevent intermediary proxies or CDNs from caching stale health states.
4. **Role-Based Diagnostic Boundary:**
   - The `/api/admin/health` endpoint is protected by `middleware.AuthMiddleWare` and `middleware.RequireRole("admin")`.
   - Unauthenticated callers receive HTTP 401; callers with non-admin roles (`student`, `parent`, `teacher`, `staff`) receive HTTP 403.
5. **Canonical Host Immunity:**
   - Exemption of `/healthz` in `middleware.CanonicalHost` prevents platform health probes hitting internal IPs or Render hostnames from following 301 redirects, ensuring deterministic probe status codes.

---

## 6. Automated Tests Executed & Verification Results

### 6.1 Requirements Verification Matrix

| Requirement | Test Name | Target / Method | Result |
|---|---|---|---|
| **1. GET /healthz returns HTTP 200** | `TestPhase1Requirement1And2_HealthzReturns200AndValidJSON`, `TestHealthzReturnsOKAndNeverPingsDB` | Router & Handler `GET /healthz` | **PASS** |
| **2. Response JSON is valid** | `TestPhase1Requirement1And2_HealthzReturns200AndValidJSON`, `TestHealthzReturnsOKAndNeverPingsDB` | Asserts exact payload `{"status":"ok"}` | **PASS** |
| **3. Zero database operations** | `TestPhase1Requirement3_HealthzPerformsZeroDatabaseOperations`, `TestHealthzReturnsOKAndNeverPingsDB` | `sqlmock.MonitorPingsOption(true)` with 0 expectations, and nil `*sql.DB` | **PASS** |
| **4. Available during database outages** | `TestPhase1Requirement4_HealthzRemainsAvailableDuringDatabaseOutage`, `TestHealthzAvailableDuringDatabaseOutage` | Simulates failed ping, closed connection, and nil handle | **PASS** |
| **5. Database diagnostics still work** | `TestPhase1Requirement5_ExistingDatabaseDiagnosticsStillWork`, `TestHealthReportsOKWhenTheDatabaseAnswers`, `TestAdminHealthReportsOKWhenDatabaseAnswers` | Probes `/health`, `/readyz`, and `/api/admin/health` | **PASS** |
| **6. Sensitive diagnostics protected** | `TestPhase1Requirement6_UnauthorizedUsersCannotAccessSensitiveDiagnostics`, `TestHealthLeaksNoDetail`, `TestAdminHealthLeaksNoDriverErrors` | Verifies redaction of driver secrets; validates 401/403 guards | **PASS** |
| **7. Existing routes unaffected** | `TestPhase1Requirement7_ExistingAPIRoutesRemainUnaffected`, `TestHeadIsAcceptedOnPublicPagesAndHealth`, `TestCanonicalHost` | Probes `/login`, `/register`, `/feedback`, `/static/css/styles.css` | **PASS** |

### 6.2 Test Suite Execution Output
```bash
# Backend Verification
cd backend && go vet ./...
ok (no warnings)

cd backend && go test ./...
ok  	school-backend                         1.677s
ok  	school-backend/cmd/integration-check   0.043s
ok  	school-backend/database                0.053s
ok  	school-backend/email                   0.056s
ok  	school-backend/handlers                1.995s
ok  	school-backend/helpers                 3.903s
ok  	school-backend/internal/dotenv         0.090s
ok  	school-backend/internal/testdb         0.094s
ok  	school-backend/middleware              0.228s
ok  	school-backend/models                  0.016s
ok  	school-backend/services                0.167s
ok  	school-backend/sms                     0.280s

# Frontend Verification
node --test frontend/tests/*.mjs
ℹ tests 36
ℹ pass 36
ℹ fail 0
```

---

## 7. Remaining Risks & Phase 2 Dependencies

While Phase 1 completely resolves the health-check-induced Neon compute exhaustion, the following background activities remain to be addressed in subsequent roadmap phases:
1. **Background Notification Worker (Phase 2):**
   - [backend/handlers/notification_outbox.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/notification_outbox.go) runs an internal ticker every 5 minutes (`StartNotificationWorker`), executing 3 SQL queries per run.
   - If Render container remains awake, this ticker continues to reset Neon's auto-suspend window.
   - *Phase 2 Remediation:* Convert notification worker to an event-driven Go channel dispatch with backoff.
2. **Third-Party Uptime Monitors:**
   - If the operator previously configured an external monitor (e.g. UptimeRobot) pointing directly at `https://richsteveschool.com.ng/health`, that monitor must be updated to point to `https://richsteveschool.com.ng/healthz`.
3. **Database Connection Pool Tuning:**
   - Connection pool idle timeouts (`SetConnMaxIdleTime`) should be tuned to 1 minute to ensure idle connections close before Neon's 5-minute compute suspend timer.

---

## 8. Deployment Requirements & Operator Instructions

> [!IMPORTANT]
> In accordance with safety rules, **no commits have been created, no branches pushed, and no production deployments triggered**.

When user approval is granted for deployment:
1. **Commit and Push:**
   Stage modified files (`render.yaml`, `backend/handlers/health.go`, `backend/handlers/health_test.go`, `backend/main.go`, `backend/middleware/request_limits.go`, `backend/middleware/request_limits_test.go`, `backend/remediation_routes_test.go`, and new test/report files).
2. **Render Deployment:**
   Render will detect `render.yaml` changes and set `healthCheckPath: /healthz`.
3. **External Monitoring Verification:**
   Inspect external uptime monitors (UptimeRobot, Better Uptime) and ensure target URL is `https://richsteveschool.com.ng/healthz`.
4. **Neon Console Monitoring:**
   Observe the Neon console compute graph; verify that compute hours flatline to 0 CU during periods without active user HTTP sessions.
