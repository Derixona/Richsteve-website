# RICHSTEVE ACADEMY — BACKGROUND DATABASE ACTIVITY AUDIT

**Project:** Richsteve Academy School Management System  
**Auditor:** Senior Go Backend Engineer & Database Administrator  
**Date:** November 22, 2026  
**Scope:** Exhaustive audit of tickers, timers, background goroutines, cron jobs, and polling loops querying PostgreSQL  
**Audit Status:** Complete — Static Inspection & Frequency Analysis

---

## 1. Executive Summary

A critical root cause of Neon's 100 CU-hour exhaustion is **continuous background polling**. While user traffic to a school portal naturally drops to zero at night and on weekends, background processes inside the Go server continue to execute PostgreSQL queries around the clock.

Neon compute operates on a scale-to-zero model with a default **auto-suspend timeout of 5 minutes (300 seconds)**. Any query arriving before 300 seconds of inactivity elapses resets the timer, keeping the compute engine awake 24 hours a day, 7 days a week.

### Primary Drivers Identified
1. **Admission & Outbox Notification Worker (`StartNotificationWorker`):** Runs every **5 minutes** (`time.NewTicker(5 * time.Minute)`), issuing multiple read, update, and transaction queries every pass.
2. **Transactional SMS Outbox Worker (`StartWorker`):** Runs every **10 seconds** (`time.NewTicker(10 * time.Second)`) whenever `SMS_ENABLED=true` is set.
3. **Database Health Check (`/health`):** Issues `db.PingContext(ctx)` on every probe received from Render or external uptime monitors.

---

## 2. Inventory of Timers, Tickers, and Goroutines

A static scan across the entire Go backend repository identified every occurrence of time primitives and background goroutines:

```
Grep Query: (time\.NewTicker|time\.Ticker|time\.Sleep|time\.AfterFunc|time\.NewTimer|time\.Tick)
```

| File & Line | Primitive | Purpose | Queries Database? | Frequency |
|---|---|---|---|---|
| [handlers/admission_notifications.go:227](file:///home/learn2earnlab/Richsteve-website/backend/handlers/admission_notifications.go#L227) | `time.NewTicker(5 * time.Minute)` | Admission retry & guardian outbox drainer | **YES** (3 distinct operations per tick) | Every 300 seconds (Continuous) |
| [sms/outbox.go:199](file:///home/learn2earnlab/Richsteve-website/backend/sms/outbox.go#L199) | `time.NewTicker(interval)` | Transactional SMS outbox drainer | **YES** (`SELECT ... FROM sms_outbox`) | Every 10 seconds (When `SMS_ENABLED=true`) |
| [main.go:132](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L132) | `go func() { <-ctx.Done() ... }` | HTTP graceful shutdown signal listener | **NO** | One-time on SIGTERM/SIGINT |
| [handlers/remediation_db_test.go:205](file:///home/learn2earnlab/Richsteve-website/backend/handlers/remediation_db_test.go#L205) | `time.Sleep(...)` | Test-only timing synchronization | N/A (Test file) | Test run only |

---

## 3. Deep-Dive: Admission & Guardian Notification Worker

### 3.1 Code Walkthrough
In [backend/handlers/admission_notifications.go:21](file:///home/learn2earnlab/Richsteve-website/backend/handlers/admission_notifications.go#L21):
```go
const notificationWorkerInterval = 5 * time.Minute
```

In [backend/handlers/admission_notifications.go:220-238](file:///home/learn2earnlab/Richsteve-website/backend/handlers/admission_notifications.go#L220-L238):
```go
func StartNotificationWorker(db *sql.DB) (stop func()) {
    ctx, cancel := context.WithCancel(context.Background())
    done := make(chan struct{})
    go func() {
        defer close(done)
        ticker := time.NewTicker(notificationWorkerInterval)
        defer ticker.Stop()
        for {
            select {
            case <-ctx.Done():
                return
            case <-ticker.C:
                runNotificationPass(ctx, db)
            }
        }
    }()
    return func() { cancel(); <-done }
}
```

### 3.2 SQL Operations Executed Every 5 Minutes
Every 5 minutes, `runNotificationPass(ctx, db)` executes three operations regardless of whether any admissions or messages are pending:

1. **`retryDueAdmissions`** ([handlers/admission_notifications.go:257](file:///home/learn2earnlab/Richsteve-website/backend/handlers/admission_notifications.go#L257)):
   ```sql
   SELECT student_id FROM admission_notifications
   WHERE status <> 'sent' AND attempts < $1 AND next_attempt_at <= NOW()
   ORDER BY next_attempt_at
   LIMIT $2
   ```
2. **`holdStaleOutboxMessages`** ([handlers/admission_notifications.go:244](file:///home/learn2earnlab/Richsteve-website/backend/handlers/admission_notifications.go#L244)):
   ```sql
   UPDATE parent_email_outbox
   SET release_state = 'held', hold_reason = 'waited too long to be sent automatically'
   WHERE status = 'pending' AND release_state = 'released' AND reviewed_at IS NULL
     AND created_at < NOW() - ($1 * INTERVAL '1 day')
   ```
3. **`drainGuardianOutbox`** ([handlers/admission_notifications.go:318-326](file:///home/learn2earnlab/Richsteve-website/backend/handlers/admission_notifications.go#L318-L326)):
   ```sql
   BEGIN;
   SELECT id, attempts, recipient_email, subject, body FROM parent_email_outbox
   WHERE status = 'pending' AND release_state = 'released' AND next_attempt_at <= NOW()
   ORDER BY created_at
   LIMIT 1
   FOR UPDATE SKIP LOCKED;
   ROLLBACK; -- if no rows found
   ```

### 3.3 Frequency and Neon Impact Analysis
- **Execution Rate:** 12 passes per hour = **288 database sweeps per day** = **8,640 sweeps per month**.
- **Timing Collision with Neon Auto-Suspend:** Neon compute auto-suspends after 5 minutes of inactivity. When a background sweep executes every 300 seconds, it arrives right as the auto-suspend timer is expiring, resetting the timer or waking the compute if it momentarily suspended.
- **Result:** Neon compute remains permanently active (720 hours/month).

---

## 4. Deep-Dive: Transactional SMS Worker

In [backend/sms/outbox.go:88-100](file:///home/learn2earnlab/Richsteve-website/backend/sms/outbox.go#L88-L100):
```go
const defaultWorkerIntervalSeconds = 10
```

In [backend/sms/outbox.go:175-215](file:///home/learn2earnlab/Richsteve-website/backend/sms/outbox.go#L175-L215):
```go
func StartWorker(db *sql.DB) func() {
    if db == nil || !Enabled() {
        return func() {}
    }
    ...
    ticker := time.NewTicker(interval) // 10 seconds
    for {
        select {
        case <-stop: return
        case <-ticker.C: drainOnce(db)
        }
    }
}
```

### 4.1 SQL Query Executed Every 10 Seconds
```sql
SELECT id, recipient, body, attempts
FROM sms_outbox
WHERE status = $1
ORDER BY id
LIMIT $2
```

### 4.2 Impact Assessment
- In the local `.env`, `SMS_ENABLED=false` is set.
- However, if an operator configured `SMS_ENABLED=true` in the Render dashboard, this worker executes:
  - 6 queries per minute
  - 360 queries per hour
  - **8,640 queries per day**
  - **259,200 queries per month**
- Under `SMS_ENABLED=true`, Neon compute is guaranteed to stay awake 100% of the time, burning the free-tier allowance in ~16 days at 0.25 CU.

---

## 5. Notice Board Background Activity Audit

A specific check was performed regarding Notice Board announcement expiration:
- **Current Implementation:** [backend/handlers/notices.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/notices.go) contains **no** background ticker, timer, or polling worker.
- **How Expiration Operates Today:** Expiration is evaluated entirely inline during HTTP read requests:
  ```sql
  SELECT ... FROM notices WHERE status = 'published' AND expires_at > NOW()
  ```
- **Finding:** The Notice Board does **not** contribute to background idle compute consumption.

---

## 6. Duplication Across Multi-Instance Deployments

- On Render Free Plan, only 1 instance runs.
- However, if the service is scaled to multiple instances or during rolling deployments:
  - Each application instance boots its own `StartNotificationWorker`.
  - While PostgreSQL row-level locks (`FOR UPDATE SKIP LOCKED` in `drainGuardianOutbox`) prevent duplicate message delivery, each instance multiplies background query frequency. Two instances running 5-minute tickers result in queries every 2.5 minutes on average, compounding Neon compute activity.

---

## 7. Actionable Recommendations

1. **Replace 5-Minute Notification Polling with Event-Driven Dispatch:**
   When an admin approves an admission or an outbox message is generated, signal the worker immediately via a Go channel or buffered queue. Polling should only occur on an exponential backoff or be scheduled once or twice daily during working hours.
2. **Increase Background Interval During Inactive Periods:**
   If polling is retained, increase `notificationWorkerInterval` to **60 minutes** or execute only between 08:00 and 18:00 Africa/Lagos (WAT).
3. **Strict SMS Worker Guarding:**
   Ensure `SMS_ENABLED=false` remains standard unless transactional SMS is funded and Neon compute is upgraded to a paid tier.
