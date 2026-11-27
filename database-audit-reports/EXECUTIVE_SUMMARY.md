# RICHSTEVE ACADEMY — DATABASE AUDIT EXECUTIVE SUMMARY

**Project:** Richsteve Academy School Management System  
**Lead Auditor:** Senior Go Backend Engineer, PostgreSQL DBA, Cloud Infrastructure Specialist  
**Date of Audit:** November 22, 2026  
**Incident:** Neon PostgreSQL Free Tier 100 CU-Hour Quota Exhaustion (`SQLSTATE 53000`)  
**Audit Status:** Audit-Only Complete — All Evidence Documented — No Source Code Modified

---

## 1. Context & Incident Overview

In late November 2026, the Richsteve Academy production backend experienced a complete database outage due to exceeding Neon's monthly free-tier compute allowance:
```
ERROR: SQLSTATE 53000 "Your account or project has exceeded the quota."
Neon Dashboard Usage: 100 / 100 CU-hours consumed.
Reset Date: December 1, 2026, 00:00 UTC.
```

An exhaustive audit of the Go backend, PostgreSQL configurations, SQL queries, background workers, and deployment manifests was conducted to establish the true root cause and produce actionable remediation strategies.

---

## 2. Core Audit Findings

```
┌─────────────────────────────────────────────────────────────────────────────┐
│ WHAT WAS NOT THE CAUSE:                                                     │
│ - Connection pooling is implemented cleanly; only ONE pool is created.      │
│ - Handlers, middleware, and services do NOT create rogue pools.             │
│ - Connections, rows, and transactions are properly closed; no leaks found. │
│ - Startup schema DDL does NOT run in production (RuntimeFallback disabled).│
├─────────────────────────────────────────────────────────────────────────────┤
│ WHAT WAS THE TRUE CAUSE:                                                    │
│ 1. In-process Notification Worker queries Postgres EVERY 5 MINUTES.         │
│ 2. Health Check (/health) pings Postgres with db.PingContext on EVERY call. │
│ 3. Render / external uptime pingers hit /health continuously 24/7.          │
│ 4. Neon auto-suspends after 5m of inactivity; 5m queries reset this timer. │
│ 5. Running 24/7 at 0.25 CU burns 6 CU-hours/day = 100 CU-hours in 16.6 days.│
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## 3. Direct Answers to the 10 Key Audit Questions

### 1. Is connection pooling implemented correctly?
**Yes.** The backend uses Go's standard `database/sql` package backed by `github.com/jackc/pgx/v5/stdlib`. The pool configuration sets maximum open connections, idle connection limits, connection maximum lifetime, and idle timeouts.

### 2. Is the same pool reused across the application?
**Yes.** The single `*sql.DB` instance created at startup in [main.go:92](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L92) is passed via dependency injection into all 25 handler structs, all service structs, and all background routines.

### 3. Are unnecessary pools being created?
**No.** There are zero calls to `sql.Open`, `pgx.Connect`, or `pgxpool.New` within HTTP handlers, middleware, or background workers. Only CLI migration commands create separate short-lived handles that terminate immediately upon migration completion.

### 4. Are background queries keeping Neon active?
**Yes — This is the primary root cause.** The admission and guardian notification worker (`StartNotificationWorker` in [handlers/admission_notifications.go:220](file:///home/learn2earnlab/Richsteve-website/backend/handlers/admission_notifications.go#L220)) executes a background loop every **5 minutes** (`300 seconds`), executing 3 SQL statements every pass. Because Neon's default scale-to-zero auto-suspend timeout is also 5 minutes, these background sweeps continuously reset the countdown, preventing Neon compute from ever suspending.

### 5. Is session management contributing to usage?
**Only proportionally to active traffic.** Session validation (`ValidateToken`) performs a database read on every authenticated request. However, session expiration does **not** run background polling, and startup DDL checks are disabled in production. Expired sessions accumulate slowly over time but do not keep the database awake during idle hours.

### 6. Could Render services be contributing?
**Yes — Substantially.** In [render.yaml:21](file:///home/learn2earnlab/Richsteve-website/render.yaml#L21), `healthCheckPath: /health` points to an endpoint that executes `db.PingContext(ctx)`. Render's platform health checks, combined with common external uptime monitors (e.g. UptimeRobot) configured to keep the free-tier Render container from sleeping, send continuous HTTP requests that issue PostgreSQL pings around the clock.

### 7. Which optimizations should be prioritized?
1. **Decouple Health Checks:** Change `/health` into `/healthz` (HTTP 200 without database ping) and update `render.yaml`.
2. **Event-Driven Background Processing:** Convert `StartNotificationWorker` from a 5-minute ticker to an event-driven Go channel, supplemented by a low-frequency sweep once daily.
3. **Session Caching:** Add a 60-second in-memory LRU cache to `ValidateToken` to eliminate repetitive database lookups during active sessions.
4. **SQL Query Sargability:** Rewrite `date_trunc` queries on `payments` to date range queries to leverage existing B-tree indexes.

### 8. What should be changed first?
**Change `/health` and `render.yaml` first.** Decoupling platform health checks from database pings and increasing or pausing the background notification poller will instantly allow Neon compute to scale to zero whenever user traffic ceases.

### 9. Which findings require Neon dashboard verification?
1. **Compute Size (CU Allocation):** Verify whether the compute endpoint is configured at 0.25 CU, 0.5 CU, or 1.0 CU.
2. **Auto-Suspend Delay:** Verify whether the auto-suspend window is configured to the default 5 minutes or a different duration.
3. **Compute Usage Graph:** Inspect the CU-hours consumption chart in the Neon dashboard to confirm the flat, continuous 24/7 baseline profile.

### 10. Can the application operate more efficiently within Neon's free-tier limits?
**Yes, absolutely.** If the application suspends when inactive, a school portal with typical usage (8 hours of active use per weekday, minimal weekend traffic) will only require **~30 to 45 CU-hours per month** at 0.25 CU, staying well within Neon's 100 CU-hour free-tier allowance.

---

## 4. Deliverable Reports Directory

All technical reports have been generated in the `database-audit-reports/` directory:

| Report File | Topic & Scope |
|---|---|
| [1. DATABASE_CONNECTION_POOL_AUDIT.md](file:///home/learn2earnlab/Richsteve-website/database-audit-reports/DATABASE_CONNECTION_POOL_AUDIT.md) | Pool initialization, parameter review, Neon PgBouncer interaction |
| [2. DATABASE_POOL_REUSE_TRACE.md](file:///home/learn2earnlab/Richsteve-website/database-audit-reports/DATABASE_POOL_REUSE_TRACE.md) | Full architectural trace of single pool reuse across all handlers |
| [3. BACKGROUND_DATABASE_ACTIVITY.md](file:///home/learn2earnlab/Richsteve-website/database-audit-reports/BACKGROUND_DATABASE_ACTIVITY.md) | In-depth analysis of tickers, goroutines, and 5-minute polling loops |
| [4. SESSION_DATABASE_AUDIT.md](file:///home/learn2earnlab/Richsteve-website/database-audit-reports/SESSION_DATABASE_AUDIT.md) | Token validation overhead, session accumulation, and startup DDL safety |
| [5. RENDER_DATABASE_ACTIVITY_AUDIT.md](file:///home/learn2earnlab/Richsteve-website/database-audit-reports/RENDER_DATABASE_ACTIVITY_AUDIT.md) | Render free-tier sleep cycles, health probes, and uptime pinger impact |
| [6. SQL_QUERY_PERFORMANCE_AUDIT.md](file:///home/learn2earnlab/Richsteve-website/database-audit-reports/SQL_QUERY_PERFORMANCE_AUDIT.md) | Unindexed date truncations, N+1 query patterns, and dashboard fan-out |
| [7. NEON_COMPUTE_USAGE_ANALYSIS.md](file:///home/learn2earnlab/Richsteve-website/database-audit-reports/NEON_COMPUTE_USAGE_ANALYSIS.md) | Mathematical reconstruction of 100 CU-hr exhaustion and ranked findings |
| [8. DATABASE_OPTIMIZATION_ROADMAP.md](file:///home/learn2earnlab/Richsteve-website/database-audit-reports/DATABASE_OPTIMIZATION_ROADMAP.md) | Target architecture, environment profiles, Notice Board pending design |
| [9. EXECUTIVE_SUMMARY.md](file:///home/learn2earnlab/Richsteve-website/database-audit-reports/EXECUTIVE_SUMMARY.md) | High-level synthesis and direct answers to core audit questions |

---

## 5. Next Steps

In strict compliance with the audit instructions:
- **No application source code was modified.**
- **No database migrations were executed.**
- **No remote database connections were attempted against the quota-restricted Neon instance.**

The audit is complete. We await user review and approval before beginning implementation of Phase 1 optimizations.
