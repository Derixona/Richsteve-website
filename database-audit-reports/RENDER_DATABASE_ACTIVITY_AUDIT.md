# RICHSTEVE ACADEMY — RENDER DEPLOYMENT & DATABASE ACTIVITY AUDIT

**Project:** Richsteve Academy School Management System  
**Auditor:** Senior Go Backend Engineer, Cloud Infrastructure Engineer  
**Date:** November 22, 2026  
**Scope:** Render deployment configuration (`render.yaml`), health check mechanics, background workers, and external uptime interaction with Neon PostgreSQL  
**Audit Status:** Complete — Static Configuration & Code Analysis

---

## 1. Executive Summary

This report evaluates the deployment configuration defined in [render.yaml](file:///home/learn2earnlab/Richsteve-website/render.yaml) and the runtime behavior of the deployed web service on Render. We examine how Render's platform health checks, process lifecycle, and potential external monitoring services interact with Neon compute.

### Key Audit Findings
1. **Database-Coupled Health Check:** The endpoint configured as `healthCheckPath: /health` in [render.yaml:21](file:///home/learn2earnlab/Richsteve-website/render.yaml#L21) directly executes `db.PingContext(ctx)` on PostgreSQL on every probe.
2. **Single Service Declaration:** Only one service (`type: web`, `plan: free`) is defined in `render.yaml`. There are no standalone Render background worker services (`type: worker`) or Render cron jobs (`type: cron`).
3. **The Keep-Alive Dilemma:** Render free-tier services automatically spin down (sleep) after 15 minutes of HTTP inactivity. If an operator configures an external uptime monitoring service (e.g., UptimeRobot) to keep Render awake by polling `/health`, it generates a continuous stream of database ping queries that directly prevent Neon compute from suspending.
4. **Internal Background Workers:** Because the web service contains internal goroutines (`handlers.StartNotificationWorker`), keeping the web service alive keeps the 5-minute background database poller running indefinitely.

---

## 2. Classification of Database Access Mechanisms

To provide clear operational boundaries, database activity is categorized into four distinct mechanisms:

```
┌─────────────────────────────────────────────────────────────────────────────┐
│ Category A: HTTP Health Checks (No DB Access)                               │
│ - None currently exist. /health is coupled to PostgreSQL.                  │
├─────────────────────────────────────────────────────────────────────────────┤
│ Category B: HTTP Health Checks (Querying PostgreSQL)                        │
│ - /health: calls db.PingContext(ctx) with 2-second timeout                 │
│ - Invoked by Render platform deployment & periodic health checks           │
├─────────────────────────────────────────────────────────────────────────────┤
│ Category C: In-Process Background Workers (Querying PostgreSQL)            │
│ - StartNotificationWorker: executes 3 SQL passes every 5 minutes            │
│ - sms.StartWorker: executes SQL every 10 seconds (if SMS_ENABLED=true)     │
├─────────────────────────────────────────────────────────────────────────────┤
│ Category D: External Monitoring Services (Third-Party Pingers)              │
│ - UptimeRobot, Pingdom, Better Uptime hitting /health or /                 │
│ - Trigger Category B execution externally                                   │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## 3. Review of `render.yaml` Configuration

Inspection of [render.yaml](file:///home/learn2earnlab/Richsteve-website/render.yaml):

```yaml
services:
  - type: web
    name: richsteve-academy
    env: go
    plan: free
    region: frankfurt
    buildCommand: cd backend && go build -tags netgo -ldflags '-s -w' -o app
    startCommand: cd backend && ./app
    healthCheckPath: /health
    envVars:
      - key: PORT
        value: 10000
      - key: APP_ENV
        value: production
      - key: APP_DEBUG
        value: "false"
      - key: APP_BASE_URL
        value: https://richsteveschool.com.ng
      - key: STATIC_DIR
        value: "../frontend/static"
      - key: MAIL_PROVIDER
        value: brevo
      - key: DATABASE_URL
        sync: false
```

### Analysis of Settings
- **Service Plan:** `plan: free`. Free services on Render are allocated 0.1 CPU, 512 MB RAM, and sleep after 15 minutes of no incoming HTTP traffic.
- **`healthCheckPath: /health`:** Render probes this path:
  1. During service deployment (blocking rollout until it returns HTTP 200).
  2. Periodically during service runtime to verify container liveness.
- **Absence of Dedicated Workers:** No separate Render worker process is configured. All background processing is embedded in the single Go web container.

---

## 4. Health Check Implementation Audit

In [backend/handlers/health.go:27-44](file:///home/learn2earnlab/Richsteve-website/backend/handlers/health.go#L27-L44):

```go
func Health(db *sql.DB) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        status := "ok"
        code := http.StatusOK

        if db == nil {
            logHealthFailure("database handle is not configured")
            status, code = "degraded", http.StatusServiceUnavailable
        } else {
            ctx, cancel := context.WithTimeout(r.Context(), healthCheckTimeout)
            defer cancel()
            if err := db.PingContext(ctx); err != nil {
                logHealthFailure(err.Error())
                status, code = "degraded", http.StatusServiceUnavailable
            }
        }

        w.Header().Set("Content-Type", "application/json")
        w.Header().Set("Cache-Control", "no-store")
        w.WriteHeader(code)
        _ = json.NewEncoder(w).Encode(map[string]string{"status": status})
    }
}
```

### Observations
1. **Explicit Database Ping:** The handler rationale explicitly states:
   > *"IT DOES CHECK THE DATABASE, because this application cannot serve a single useful page without one."*
2. **Impact on Serverless Database:** While this logic is sound for traditional, always-on databases (e.g., standard RDS or persistent VM instances), it is fundamentally incompatible with serverless scale-to-zero databases like Neon.
3. **Every Ping is a Database Wakeup:** When `/health` is called, `db.PingContext(ctx)` transmits a ping packet over PostgreSQL wire protocol. If Neon's compute was suspended, this ping forces Neon to initiate a cold start, spin up a VM, and start billing CU-hours.

---

## 5. External Uptime Monitors & The 100 CU-Hour Cascade

### The Mechanism
On Render's free tier, developers often notice that their web application takes 30-60 seconds to respond when "waking up" from Render's 15-minute idle sleep. To solve this, a very common practice is setting up an external ping service (e.g., UptimeRobot, Cron-job.org, or Freshping) to hit `https://richsteveschool.com.ng/health` every 1, 2, or 5 minutes.

### The Synergistic Cascade
If an external monitor pings `/health` every 5 minutes:
1. **Render never sleeps:** The web container remains running 24/7.
2. **Neon compute is pinged directly:** Every health check probe executes `db.PingContext(ctx)`.
3. **In-process background workers stay active:** `StartNotificationWorker` runs its 3-query pass every 5 minutes inside the container.
4. **Combined Result:** Neon compute receives a query or ping every few minutes without interruption. The 5-minute auto-suspend window is never reached.

### Arithmetic of Full-Month Compute Consumption
- Active duration: 24 hours/day × 30 days = **720 hours/month**.
- At Neon's minimum compute allocation of **0.25 CU**:  
  `720 hours × 0.25 CU = 180 CU-hours`.
- Neon free-tier monthly allowance: **100 CU-hours**.
- Quota exhaustion occurs on:  
  `100 CU / (24 hours/day × 0.25 CU) = 16.67 days`.
- On Day 17 of any active month, the database is locked out with SQLSTATE 53000.

---

## 6. What Cannot Be Verified (Static Boundaries)

Because live Render dashboard access and server log streams are not available within this static audit, the following details cannot be confirmed without operator verification:
1. **Third-Party Uptime Monitors:** Whether an external service (UptimeRobot, etc.) is actively registered against `richsteveschool.com.ng`.
2. **Dashboard Environment Variables:** Whether any overriding environment variables (such as `SMS_ENABLED=true`) were manually added in the Render environment tab.
3. **Render Restart Frequency:** Container restart counts, OOM events, or deployment churn history.

---

## 7. Recommendations for Decoupling Health & Database

1. **Implement Dual Health Probes:**
   - **Liveness Probe (`/healthz`):** Verifies that the Go HTTP server is listening and healthy. Does **not** touch the database. Returns HTTP 200 immediately.
   - **Readiness / Diagnostic Probe (`/readyz` or `/health/db`):** Verifies database connectivity. Used only during deliberate manual diagnostics or initial deployment verification.
2. **Update `render.yaml`:**
   Change `healthCheckPath` from `/health` to `/healthz`:
   ```yaml
   healthCheckPath: /healthz
   ```
   Render's periodic container liveness checks will then verify the HTTP process without pinging PostgreSQL, allowing Neon compute to suspend when there is no genuine user traffic.
