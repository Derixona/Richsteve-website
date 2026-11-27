# RICHSTEVE ACADEMY — DATABASE OPTIMIZATION ROADMAP & ARCHITECTURE

**Project:** Richsteve Academy School Management System  
**Auditor:** Senior Go Backend Engineer, PostgreSQL Database Administrator  
**Date:** November 22, 2026  
**Scope:** Actionable architecture proposals, environment profiling, phased remediation roadmap, and Notice Board expiration design  
**Audit Status:** Complete — Implementation Pending User Approval

---

## 1. Target Architecture Overview

To enable the Richsteve Academy application to run reliably and stay comfortably within Neon's free-tier compute allowance (100 CU-hours/month), the database architecture must shift from **continuous polling** to an **event-driven, scale-to-zero friendly design**.

```
                           [ Incoming HTTP Traffic ]
                                      │
            ┌─────────────────────────┴─────────────────────────┐
            ▼                                                   ▼
     GET /healthz                                       GET /api/...
   (Liveness Probe)                                (Business Endpoints)
   - HTTP 200 OK                                   - Auth Token Checked
   - NO Database Hit                                 (In-Memory Cache)
   - Zero Compute Wakeup                                        │
                                                       [ Shared *sql.DB ]
                                                     - MaxOpenConns: 10
                                                     - MaxIdleConns: 2
                                                     - MaxIdleTime: 1m
                                                                │
                                                     [ Neon PgBouncer Pooler ]
                                                                │
                                                     [ Scale-to-Zero Postgres ]
                                                     (Suspends after 5m idle)
```

---

## 2. Decoupled Health Check Strategy

### 2.1 The Two-Tier Probe Design
1. **Liveness Probe (`/healthz`):**
   - **Purpose:** Verifies that the Go HTTP container is running and accepting connections.
   - **Database Impact:** **Zero.** Does not execute `db.PingContext()`.
   - **Render Configuration:** Set `healthCheckPath: /healthz` in `render.yaml`. Render's periodic checks will never wake Neon compute.
2. **Readiness / Diagnostic Probe (`/readyz` or `/health/db`):**
   - **Purpose:** Verifies database connectivity.
   - **Access:** Restricted to administrators or explicit manual diagnostics. Never used as an automated periodic heartbeat.

---

## 3. Background Processing Remediation

### 3.1 Notification Worker Transformation
- **Current State:** Polling PostgreSQL every 5 minutes (300 seconds), resetting Neon's auto-suspend timer 24/7.
- **Optimized Event-Driven Architecture:**
  - Create a Go notification channel inside the application runtime: `chan struct{}`.
  - When an admin approves an admission ([handlers/registration.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/registration.go)) or queues a guardian email, dispatch a non-blocking notification to the channel (`select { case notifyChan <- struct{}{}: default: }`).
  - The notification worker sleeps until a signal arrives on the channel.
  - Fallback check: Schedule a safety sweep only **once every 12 or 24 hours** (e.g., at 08:00 WAT), rather than every 5 minutes.
  - **Result:** During night hours and weekends, zero background database operations occur, allowing Neon compute to suspend 100% of the time.

### 3.2 Transactional SMS Outbox Protection
- Maintain `SMS_ENABLED=false` as the default in production.
- If enabled in the future, convert `sms.StartWorker` to the same channel-driven dispatch model, eliminating the 10-second ticker loop.

---

## 4. Connection Pool Environment Profiles

Connection pool parameters must be tuned specifically for each environment's operational profile:

| Parameter | Local Development | Staging | Production (Neon Free Tier) |
|---|---|---|---|
| `SetMaxOpenConns` | 5 | 5 | **10** |
| `SetMaxIdleConns` | 0 | 1 | **2** |
| `SetConnMaxLifetime` | 5 * time.Minute | 5 * time.Minute | **5 * time.Minute** |
| `SetConnMaxIdleTime` | 30 * time.Second | 1 * time.Minute | **1 * time.Minute** |
| Target Endpoint | Localhost (Direct) | Neon Branch (`-pooler`) | **Neon Main (`-pooler`)** |
| Schema DDL Fallback | Enabled (Dev tables) | Disabled (`-migrate` only) | **Disabled (`-migrate` only)** |

### Rationale for Production Values
- **MaxOpenConns (10):** Sufficient to handle concurrent web users and Paystack webhooks without exceeding Neon's free-tier connection limits.
- **MaxIdleConns (2):** Keeps two pre-warmed connections ready during active user navigation, avoiding the ~150ms TLS handshake latency on sequential page clicks.
- **ConnMaxIdleTime (1 Minute):** If no user requests arrive for 60 seconds, all idle connections are cleanly closed, allowing the connection pool to drain to zero and enabling Neon to auto-suspend after 5 minutes.

---

## 5. Startup Handle Safety Fix

In [backend/database/db.go](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go), ensure `helpers.SetSessionDB(db)` is only called after all verification functions have completed:

```go
// Safe Proposed Pattern for database.ConnectDB()
func ConnectDB() (*sql.DB, error) {
    db, err := OpenDB()
    if err != nil {
        return nil, err
    }

    if err := helpers.EnsureSessionTable(db); err != nil {
        db.Close()
        return nil, fmt.Errorf("can't prepare session store: %w", err)
    }
    if err := helpers.EnsureAdminCredentialsTable(db); err != nil {
        db.Close()
        return nil, fmt.Errorf("can't prepare admin credentials store: %w", err)
    }
    if err := helpers.EnsureAcademicManagementTables(db); err != nil {
        db.Close()
        return nil, fmt.Errorf("can't prepare academic management store: %w", err)
    }

    // Set global session handle ONLY after successful table verification
    helpers.SetSessionDB(db)
    return db, nil
}
```

---

## 6. Notice Board Mandatory Pending Feature

### 6.1 Requirement Specification
- **Requirement:** Notice Board announcements must automatically expire at **00:00 Africa/Lagos (WAT)** on the **second calendar day after their event date**.
- **Example:**
  - Event Date: **November 9**
  - Visible: **November 9 and November 10**
  - Expired: **November 11 at 00:00 WAT**
- **Constraints:** Must avoid continuous database polling (no 1-minute or hourly tickers). Must not require an admin to be logged in. Must persist across application restarts. Archived notices must be available to authorized administrators.

### 6.2 High-Efficiency Expiration Design (Zero Polling)

#### Step 1: Schema Enhancement
Add an explicit `event_date` column to the `notices` table via a versioned migration:
```sql
ALTER TABLE notices ADD COLUMN IF NOT EXISTS event_date DATE;
CREATE INDEX IF NOT EXISTS idx_notices_event_date ON notices (event_date);
```

#### Step 2: Accurate Expiration Computation at Creation
When a teacher, staff, or admin creates a notice specifying `event_date` (e.g., `2026-11-09`), the backend computes the exact `expires_at` timestamp:
```go
// Event Date: 2026-11-09
// Expiration: 2026-11-11 00:00:00 WAT (UTC+1)
loc, _ := time.LoadLocation("Africa/Lagos")
eventDay := time.Date(year, month, day, 0, 0, 0, 0, loc)
expiresAt := eventDay.AddDate(0, 0, 2) // Exactly 00:00 WAT two calendar days later
```
This timestamp is saved in the existing `expires_at TIMESTAMPTZ` column.

#### Step 3: Lazy Query-Time Enforcement (Zero Background Compute)
All active notice views continue to query using the existing index ([backend/migrations/027_academic_management.sql:71](file:///home/learn2earnlab/Richsteve-website/backend/migrations/027_academic_management.sql#L71)):
```sql
SELECT ... FROM notices
WHERE status = 'published' AND expires_at > NOW()
  AND (audience = 'all' OR audience = $1)
ORDER BY pinned DESC, created_at DESC
LIMIT $2 OFFSET $3;
```
- **Result:** The moment midnight WAT arrives on the second day, `expires_at > NOW()` evaluates to `false`. The notice instantly disappears from student, teacher, parent, and active admin views **without running a single background query**.

#### Step 4: Admin Archive View & Lazy Archival
- Add an authorized admin endpoint / query parameter: `GET /api/notices?status=archived`
  ```sql
  SELECT ... FROM notices
  WHERE status = 'archived' OR (status = 'published' AND expires_at <= NOW())
  ORDER BY created_at DESC;
  ```
- Optional status reconciliation: Update `status = 'archived'` lazily when an administrator loads the archive page or during the scheduled daily maintenance sweep.

**Status:** Recorded as **PENDING IMPLEMENTATION**. Do not apply until approved.

---

## 7. Phased Implementation Roadmap

```
┌─────────────────────────────────────────────────────────────────────────────┐
│ PHASE 1: IMMEDIATE COMPUTE RELIEF                                           │
│ 1. Decouple /health into /healthz (no DB) and /readyz (DB).                │
│ 2. Update render.yaml healthCheckPath: /healthz.                            │
│ 3. Adjust StartNotificationWorker to event-driven channel or 12h interval.  │
│ Expected Result: Neon compute scales to zero when users are inactive.       │
├─────────────────────────────────────────────────────────────────────────────┤
│ PHASE 2: CONNECTION & SESSION RESILIENCE                                    │
│ 1. Fix helpers.SetSessionDB error path to prevent closed handle leaks.     │
│ 2. Apply production connection pool settings (10 open, 2 idle, 1m idle-time)│
│ 3. Introduce short in-memory cache for ValidateToken.                       │
│ Expected Result: Eliminates 90% of auth queries; zero startup leaks.        │
├─────────────────────────────────────────────────────────────────────────────┤
│ PHASE 3: SQL QUERY OPTIMIZATION                                             │
│ 1. Refactor date_trunc queries on payments to sargable range predicates.    │
│ 2. Consolidate Admin Dashboard 6-count queries into 1 statement.            │
│ 3. Batch Continuous Assessment & Result validation N+1 query loops.         │
│ Expected Result: Faster page loads; minimal CPU burn per request.           │
├─────────────────────────────────────────────────────────────────────────────┤
│ PHASE 4: NOTICE BOARD MANDATORY PENDING FEATURE                             │
│ 1. Add event_date migration.                                                │
│ 2. Implement Africa/Lagos +2 day expiration computation on notice creation. │
│ 3. Add admin archived notices view with zero-polling query enforcement.     │
└─────────────────────────────────────────────────────────────────────────────┘
```
