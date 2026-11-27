# RICHSTEVE ACADEMY — DATABASE CONNECTION POOL AUDIT

**Project:** Richsteve Academy School Management System  
**Auditor:** Senior Go Backend Engineer & Database Administrator  
**Date:** November 22, 2026  
**Scope:** Connection pool initialization, pool configuration parameters, driver mechanics, and Neon PostgreSQL interaction  
**Audit Status:** Complete — Static Inspection Only (No live DB connections attempted)

---

## 1. Executive Summary

This audit evaluates the database connection pool implementation of the Richsteve Academy Go backend. The primary objective is to verify whether the connection pool is configured correctly, whether multiple pools are created, whether idle connections prevent Neon compute from suspending, and how the Go `database/sql` connection pool interacts with Neon's serverless architecture and PgBouncer connection pooler.

### Key Audit Findings
1. **Single Pool Architecture:** The backend correctly creates a single `*sql.DB` connection pool at application startup in [main.go:92](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L92). Handlers and background services do not create rogue or secondary connection pools.
2. **Driver Layer:** The application utilizes standard library `database/sql` backed by `github.com/jackc/pgx/v5/stdlib` imported in [database/db.go:17](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L17). Neither `pgx.Connect()` nor `pgxpool.New()` are invoked directly.
3. **Neon Pooled Endpoint in Use:** The production configuration utilizes Neon's connection pooler endpoint (`-pooler`), which routes connections through PgBouncer in transaction-pooling mode.
4. **Pool Configuration Contrast:** The original codebase configured `SetMaxOpenConns(20)` and `SetMaxIdleConns(5)`. The working tree contains an uncommitted adjustment setting `SetMaxOpenConns(5)` and `SetMaxIdleConns(0)` with `SetConnMaxIdleTime(2 * time.Minute)`.
5. **Compute Exhaustion Causation:** Connection pooling configuration is **not** the primary driver of Neon's 100 CU-hour exhaustion. Rather, persistent active queries executed by background tickers and health checks continuously reset Neon's auto-suspend window.

---

## 2. Database Initialization & Pool Creation Audit

A full static analysis was conducted across all Go source files in the repository to locate every database initialization call.

### 2.1 Initialization Call Inventory

| Function / API | Location | Calling Context | Pool Lifecycle & Ownership |
|---|---|---|---|
| `sql.Open("pgx", dsn)` | [database/db.go:74](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L74) | Called exclusively inside `database.OpenDB()` | Creates underlying `*sql.DB` handle. |
| `database.OpenDB()` | [database/db.go:61](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L61) | 1. [main.go:42](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L42) (`-migrate-status` flag)<br>2. [main.go:66](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L66) (`-migrate` flag)<br>3. [database/db.go:123](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L123) (inside `ConnectDB`) | In CLI modes (`-migrate`, `-migrate-status`), owned by `main()`, closed via `defer db.Close()` before exit. |
| `database.ConnectDB()` | [database/db.go:122](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L122) | [main.go:92](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L92) | Primary server path. Owned by `main()`, closed via `defer db.Close()` at [main.go:96](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L96). Injected across all handlers and workers. |
| `pgx.Connect()` | *None* | *None* | Not called anywhere in the codebase. |
| `pgxpool.New()` | *None* | *None* | Not called anywhere in the codebase. |

### 2.2 Pool Ownership and Propagation Trace
When the server boots in [main.go](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L92):
1. `ConnectDB()` calls `OpenDB()`, which invokes `sql.Open("pgx", dsn)`.
2. `OpenDB()` sets the connection pool limits and validates connectivity via `db.PingContext(ctx)` ([database/db.go:82](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L82)).
3. `ConnectDB()` assigns the handle to `helpers.SetSessionDB(db)` ([database/db.go:128](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L128)).
4. `main()` passes the exact same `db` pointer to:
   - `database.VerifySchemaCurrent(db)` ([main.go:99](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L99))
   - `sms.StartWorker(db)` ([main.go:110](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L110))
   - `handlers.StartNotificationWorker(db)` ([main.go:118](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L118))
   - `newRouter(db)` ([main.go:121](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L121)), which injects `db` into each individual HTTP handler struct.

**Conclusion:** Exactly **one** connection pool is created for the running web application. Handlers and background workers do not create independent or duplicate connection pools.

---

## 3. Review of Connection Pool Configurations

### 3.1 Parameter Comparison

The repository exhibits two configurations: the baseline committed configuration and an uncommitted local edit in [database/db.go:76-79](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L76-L79).

```go
// Baseline Configuration (commit 4ea971c6)
db.SetMaxOpenConns(20)
db.SetMaxIdleConns(5)
db.SetConnMaxLifetime(5 * time.Minute)
db.SetConnMaxIdleTime(2 * time.Minute)

// Development / Strict Inactive Configuration (Working Tree Modification)
db.SetMaxOpenConns(5)
db.SetMaxIdleConns(0)
db.SetConnMaxLifetime(5 * time.Minute)
db.SetConnMaxIdleTime(2 * time.Minute) // Alternatively evaluated: 30 * time.Second
```

### 3.2 Detailed Parameter Evaluation

#### 1. `SetMaxOpenConns`
- **Value 20:** Permits up to 20 concurrent database connections. Suitable for moderate concurrent web requests. On Neon's pooled endpoint (`-pooler`), 20 client connections easily multiplex through PgBouncer.
- **Value 5:** Heavily constrains maximum concurrent database operations. If more than 5 goroutines request a connection simultaneously, requests queue in Go's connection pool, increasing request latency under traffic spikes.
- **Neon Compute Impact:** Neon charges by Compute Units (CU) based on active duration, not by the count of open connections. However, fewer concurrent connections limit server CPU load spikes.

#### 2. `SetMaxIdleConns`
- **Value 5:** Maintains up to 5 warm, pre-authenticated connections in the pool. Subsequent queries reuse these connections immediately, eliminating TLS handshake latency (~100-200ms roundtrip between Render Frankfurt/Oregon and Neon AWS).
- **Value 0:** Discards connections immediately when idle. Every subsequent database operation must open a fresh TCP socket, perform TLS negotiation, and complete PostgreSQL startup authentication.
- **Tradeoff:** While `MaxIdleConns(0)` guarantees no idle TCP connections linger in Go's runtime, it introduces significant query latency penalty for user-facing requests.

#### 3. `SetConnMaxLifetime`
- **Value 5 Minutes:** Retires connections older than 5 minutes. Essential for cloud databases to ensure DNS updates, server-side failover, and pool rotation happen gracefully without stale connections.

#### 4. `SetConnMaxIdleTime`
- **Value 2 Minutes vs 30 Seconds:** Automatically closes connections that have been idle for longer than the threshold.
- **Benefit:** Allows the pool to collapse back to 0 connections during periods of inactivity, releasing file descriptors and server resources.

---

## 4. Neon Connection Pooler (PgBouncer) Mechanics

The application's configured `DATABASE_URL` ([backend/.env:38](file:///home/learn2earnlab/Richsteve-website/backend/.env#L38)) targets:
`ep-lively-bread-zap7uf6h-pooler.c-2.eu-west-2.aws.neon.tech`

### How PgBouncer Interacts with Neon Auto-Suspend
1. **Transaction Pooling:** Neon's `-pooler` endpoint runs PgBouncer in transaction pooling mode. A client connection holds a slot on PgBouncer, but PgBouncer only binds a backend connection to Postgres for the duration of a transaction or statement.
2. **Idle Connections to PgBouncer:** Holding an idle connection to PgBouncer does **not** keep the Postgres compute engine active on Neon if no queries are being executed. When backend connections between PgBouncer and Postgres become idle, PgBouncer releases them, allowing Postgres compute to enter scale-to-zero.
3. **The Waking Mechanism:** If any query (even `SELECT 1;` or `db.PingContext()`) is sent through PgBouncer, PgBouncer immediately checks if the compute endpoint is active. If suspended, PgBouncer holds the query and signals Neon to wake the compute node (cold start ~500ms to 2s).

**Critical Finding:** Merely reducing `SetMaxIdleConns` from 5 to 0 does **not** prevent Neon compute from running if background workers or health probes issue queries every 5 minutes. Neon suspends only when zero queries arrive for the duration of its auto-suspend window (default: 300 seconds).

---

## 5. Startup Failure Safety Vulnerability

In [database/db.go:122-143](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L122-L143):

```go
func ConnectDB() (*sql.DB, error) {
    db, err := OpenDB()
    if err != nil {
        return nil, err
    }

    helpers.SetSessionDB(db) // Line 128: Global reference set HERE
    if err := helpers.EnsureSessionTable(); err != nil {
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

    return db, nil
}
```

### Defect Analysis
If `EnsureSessionTable()`, `EnsureAdminCredentialsTable()`, or `EnsureAcademicManagementTables()` fails:
- `db.Close()` closes the underlying connection pool.
- However, `helpers.SetSessionDB(db)` was already executed at line 128.
- The package-level variable `helpers.sessionDB` retains a pointer to the **closed** `*sql.DB` pool.
- Any subsequent call to session verification functions will encounter `sql.ErrConnDone` or driver errors rather than recognizing that the session DB is unconfigured.

**Recommended Safe Correction:**
Call `helpers.SetSessionDB(db)` only **after** all initialization checks have succeeded, and explicitly clear `helpers.SetSessionDB(nil)` in any failure cleanup branch.

---

## 6. Recommendations & Pool Settings for Neon Free Tier

| Parameter | Recommended Setting | Rationale |
|---|---|---|
| `SetMaxOpenConns` | **10** (Prod) / **5** (Dev) | Prevents exhausting connection slots on Neon free tier while supporting standard concurrency. |
| `SetMaxIdleConns` | **2** | Preserves 2 warm connections to avoid TLS handshake penalties on active sessions without monopolizing backend slots. |
| `SetConnMaxLifetime` | **5 * time.Minute** | Maintains connection freshness and DNS resilience. |
| `SetConnMaxIdleTime` | **1 * time.Minute** | Closes idle connections after 60 seconds of traffic inactivity, allowing the pool to drain completely when quiet. |
| Pool Handle Assignment | Deferred until healthy | Assign to `helpers.SetSessionDB` only after all initialization probes pass. |
