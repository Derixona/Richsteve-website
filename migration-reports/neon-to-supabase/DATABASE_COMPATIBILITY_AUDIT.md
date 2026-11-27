# Richsteve Academy — Neon to Supabase Migration
## Report 02: Database Compatibility Audit

**Author:** Database Migration & QA Engineering  
**Scope:** Complete technical audit of driver compatibility, connection topologies, poolers, ports, and protocol behaviors.

---

### 1. Database Driver & Interface Compatibility

The Go backend interacts with PostgreSQL using:
- **Driver:** `github.com/jackc/pgx/v5/stdlib`
- **Standard Library Interface:** `database/sql`

`pgx/v5` is a native, modern PostgreSQL driver implementing PostgreSQL frontend/backend protocol 3.0. It is fully compatible with Supabase PostgreSQL (Postgres 15 and 16). No proprietary Neon dialect or custom wire protocol features were utilized in the codebase.

---

### 2. Supabase Connection Modes: Port 5432 vs Port 6543

Supabase provides multiple entry points for database connections:

```
+----------------------------------------------------------------------------------------------------+
|                                      Supabase PostgreSQL                                          |
+----------------------------------------------------------------------------------------------------+
       ^                                              ^                                     ^
       |                                              |                                     |
[Port 5432 Direct]                      [Port 5432 Session Pooler]             [Port 6543 Transaction Pooler]
- Host: db.REF.supabase.co              - Host: aws-0-REGION.pooler...         - Host: aws-0-REGION.pooler...
- IPv6 only on free tier                - Full IPv4 Support                    - Full IPv4 Support
- Render cannot connect over IPv4       - Prepared statements supported        - BREAKS prepared statements
- Advisory locks supported              - Advisory locks supported             - BREAKS advisory locks
                                        - RECOMMENDED FOR GO BACKEND           - Incompatible with migrations
```

#### Why Port 5432 (Session Pooler) is Mandatory:
1. **IPv4 Compatibility on Render:** Render free and standard web instances egress outbound traffic over IPv4. Direct connection to Supabase (`db.[REF].supabase.co:5432`) resolves solely to IPv6 on free tier projects, resulting in immediate `dial tcp: network is unreachable` errors. The Supabase Supavisor pooler (`aws-0-[region].pooler.supabase.com`) resolves over IPv4, ensuring seamless connectivity from Render.
2. **Prepared Statements Compatibility:** `pgx/v5` automatically prepares SQL statements by default for performance and SQL injection safety. In Transaction Pooler mode (Port 6543), connections are swapped between queries, which breaks prepared statement caches with `prepared statement "..." does not exist`. Port 5432 operates in Session mode, pinning the server connection for the duration of the client connection and fully supporting prepared statements.
3. **Advisory Locks:** The migration engine in `backend/database/migrate.go` uses `pg_advisory_xact_lock(8265104472301)`. Advisory locks are session-bound and are incompatible with transaction-mode poolers. Port 5432 natively supports advisory locks.

---

### 3. Advisory Locks & Concurrency Control

In `backend/database/migrate.go`:
```go
const migrationLockID int64 = 8265104472301
const migrationLockTimeout = "15s"
```
The application executes:
```sql
SELECT pg_advisory_xact_lock($1);
```
inside a transaction block before running pending DDL. Because Port 5432 Session Pooler maintains connection affinity for active transactions, advisory locking functions identically on Supabase as it did on Neon.

---

### 4. TLS & Encryption Requirements

Supabase strictly enforces SSL/TLS encryption on all external connections.
The connection string must include `sslmode=require` (or `sslmode=verify-full` when root certificates are mounted).
The application's `resolveDSN()` in `backend/database/db.go` preserves `sslmode=require` from `DATABASE_URL`.
