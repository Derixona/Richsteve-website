# RICHSTEVE ACADEMY — NEON COMPUTE USAGE & EXHAUSTION ANALYSIS

**Project:** Richsteve Academy School Management System  
**Auditor:** Senior Go Backend Engineer, PostgreSQL DBA, Cloud Infrastructure Engineer  
**Date:** November 22, 2026  
**Problem Statement:** Neon PostgreSQL free tier exceeded monthly allowance (100 CU-hours) with error:  
`SQLSTATE 53000: "Your account or project has exceeded the quota."`  
**Audit Status:** Complete — Root Cause Identification & Mathematical Verification

---

## 1. How Neon CU-Hours Are Consumed

Understanding how Neon meters compute is critical to diagnosing why the 100 CU-hour quota was exhausted.

### 1.1 Compute Units (CU) Defined
- **1 CU** corresponds to 1 vCPU and 4 GB of RAM.
- Neon's Free Tier provides a minimum compute allocation of **0.25 CU** (shared vCPU and 1 GB RAM).

### 1.2 The Metering Formula
Compute consumption is calculated as:
$$\text{CU-Hours} = \text{Compute Size (CU)} \times \text{Active Compute Duration (Hours)}$$

| Compute Size | Active Hours / Day | Daily CU-Hours | Days to Exhaust 100 CU-Hours |
|---|---|---|---|
| **0.25 CU** (Minimum Free Tier) | 24 hours | 6.0 CU-hours | **16.67 days** |
| **0.50 CU** | 24 hours | 12.0 CU-hours | **8.33 days** |
| **1.00 CU** | 24 hours | 24.0 CU-hours | **4.17 days** |

### 1.3 Key Architectural Distinctions
1. **Queries vs Active Duration:** Neon does **not** bill per individual query. It bills for the *duration of time the compute engine is awake*.
2. **Idle Suspension (Scale-to-Zero):** When no queries arrive for **5 minutes (300 seconds)**, Neon compute automatically suspends. While suspended, compute usage is **0 CU-hours**.
3. **The Reset Effect:** A single query (e.g. `SELECT 1;`, `db.PingContext()`, or an outbox check) resets the 5-minute inactivity countdown. If queries arrive every 5 minutes or less, **the compute engine never suspends**.
4. **Connections vs Compute:** On Neon's pooled endpoint (`-pooler`), idle connections to PgBouncer do not keep the Postgres backend awake. However, any query routed through the connection wakes the backend immediately.

---

## 2. Mathematical Reconstruction of Quota Exhaustion

- **Today's Date:** November 22, 2026.
- **Quota Reset Date:** December 1, 2026, 00:00 UTC.
- **Usage Status:** Exactly 100 CU-hours consumed.

If Neon compute was kept active 24/7 by periodic background queries at the base allocation of 0.25 CU:
$$\text{Active Hours to reach 100 CU-hours} = \frac{100 \text{ CU-hours}}{0.25 \text{ CU}} = 400 \text{ Hours}$$
$$400 \text{ Hours} \div 24 \text{ Hours/Day} \approx 16.67 \text{ Days}$$

Starting November 1, running 24/7 at 0.25 CU reaches 100 CU-hours on **November 17 at ~16:00 UTC**.  
This aligns with the current outage status on November 22.

---

## 3. Ranked Findings & Evidence

### [CRITICAL] Finding 1: In-Process 5-Minute Notification Polling
- **Evidence:** [handlers/admission_notifications.go:21, 227](file:///home/learn2earnlab/Richsteve-website/backend/handlers/admission_notifications.go#L21), [main.go:118](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L118)
- **Root Cause:** `StartNotificationWorker(db)` initializes `time.NewTicker(5 * time.Minute)` unconditionally on server boot. Every 300 seconds, `runNotificationPass` executes 3 separate SQL operations:
  1. `SELECT student_id FROM admission_notifications ...`
  2. `UPDATE parent_email_outbox SET release_state = 'held' ...`
  3. `BEGIN; SELECT ... FROM parent_email_outbox ... FOR UPDATE SKIP LOCKED; ROLLBACK;`
- **Potential Impact:** Exactly matches Neon's 5-minute auto-suspend window. Ensures compute never reaches idle suspension, burning ~6 CU-hours daily (180 CU-hours/month) even when 0 users visit the website.
- **Recommended Correction:** Replace unconditional polling with event-driven channels (dispatched only when an admission or message is queued) or reduce sweep frequency to once or twice daily.
- **Confidence Level:** **VERY HIGH (95%)**

---

### [CRITICAL] Finding 2: Database Ping in Health Check Probed by Deployment / Uptime Monitors
- **Evidence:** [handlers/health.go:35](file:///home/learn2earnlab/Richsteve-website/backend/handlers/health.go#L35), [render.yaml:21](file:///home/learn2earnlab/Richsteve-website/render.yaml#L21), [main.go:494](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L494)
- **Root Cause:** `handlers.Health(db)` executes `db.PingContext(ctx)` on every request. Render probes this endpoint on deployment and during periodic container monitoring. Furthermore, external uptime monitors configured to prevent Render free-tier sleep hit `/health` continuously.
- **Potential Impact:** Every HTTP health check probe issues a wire-level ping to PostgreSQL. If probed every 1-5 minutes, Neon compute is kept awake indefinitely.
- **Recommended Correction:** Decouple health checks into `/healthz` (liveness: HTTP 200 without DB query) and `/readyz` (readiness: DB probe). Set `render.yaml` `healthCheckPath: /healthz`.
- **Confidence Level:** **VERY HIGH (90%)**

---

### [HIGH] Finding 3: Transactional SMS Outbox 10-Second Worker
- **Evidence:** [sms/outbox.go:88, 199](file:///home/learn2earnlab/Richsteve-website/backend/sms/outbox.go#L88), [main.go:110](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L110)
- **Root Cause:** When `SMS_ENABLED=true`, `StartWorker` starts a ticker with `defaultWorkerIntervalSeconds = 10`, querying `sms_outbox` 6 times per minute (8,640 times/day).
- **Potential Impact:** If enabled on Render, this single loop guarantees 100% active compute and zero idle suspension.
- **Recommended Correction:** Maintain `SMS_ENABLED=false` until paid infrastructure is provisioned; redesign worker with event-driven notifications.
- **Confidence Level:** **HIGH (85% — depending on production env var configuration)**

---

### [MEDIUM] Finding 4: Startup Handle Retention on Failure in `SetSessionDB`
- **Evidence:** [database/db.go:128](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L128)
- **Root Cause:** `helpers.SetSessionDB(db)` is called before schema preparation completes. If table preparation fails, `db.Close()` executes, but `helpers.sessionDB` is not reset to `nil`.
- **Potential Impact:** If the application retries connection or attempts session verification, it crashes or reports `sql.ErrConnDone` due to referencing a closed pool.
- **Recommended Correction:** Only assign `helpers.SetSessionDB(db)` after all startup probes succeed, and reset to `nil` in error paths.
- **Confidence Level:** **VERY HIGH (95%)**

---

### [MEDIUM] Finding 5: Inefficient Dashboard Queries & N+1 Query Patterns
- **Evidence:** [handlers/pages.go:747-870](file:///home/learn2earnlab/Richsteve-website/backend/handlers/pages.go#L747), [handlers/continuous_assessment.go:463](file:///home/learn2earnlab/Richsteve-website/backend/handlers/continuous_assessment.go#L463), [services/result_service.go:251](file:///home/learn2earnlab/Richsteve-website/backend/services/result_service.go#L251)
- **Root Cause:** 15 queries per dashboard view, unindexed `date_trunc('month', date_paid)` on `payments`, and N+1 query loops iterating over class subjects.
- **Potential Impact:** Prolongs query execution times and increases CPU load during active school hours.
- **Recommended Correction:** Use sargable date range queries, combine dashboard counts into a single SQL statement, and replace N+1 loops with grouped joins.
- **Confidence Level:** **HIGH (90%)**

---

### [LOW] Finding 6: Accumulation of Expired Sessions
- **Evidence:** [helpers/token.go:96](file:///home/learn2earnlab/Richsteve-website/backend/helpers/token.go#L96)
- **Root Cause:** No background maintenance process deletes expired session tokens from the `sessions` table.
- **Potential Impact:** Very slow storage table growth over time; does not prevent scale-to-zero.
- **Recommended Correction:** Add weekly or on-demand session pruning.
- **Confidence Level:** **HIGH (90%)**

---

### [INFORMATIONAL] Finding 7: Connection Pool Configuration Misconceptions
- **Evidence:** [database/db.go:76-79](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L76)
- **Observation:** Reducing `MaxOpenConns` (20 → 5) or `MaxIdleConns` (5 → 0) does not reduce Neon CU-hours if background queries execute every 5 minutes.
- **Rationale:** CU-hours are determined by active compute duration, not pool capacity. An application with 0 idle connections that queries every 5 minutes consumes exactly the same CU-hours as an application with 5 idle connections querying every 5 minutes.
- **Confidence Level:** **VERY HIGH (95%)**
