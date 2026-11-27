# RICHSTEVE ACADEMY — SESSION MANAGEMENT DATABASE AUDIT

**Project:** Richsteve Academy School Management System  
**Auditor:** Senior Go Backend Engineer & Database Administrator  
**Date:** November 22, 2026  
**Scope:** Session lifecycle, token storage, authentication middleware database overhead, startup DDL checks, and error safety  
**Audit Status:** Complete — Static Inspection & Query Flow Tracing

---

## 1. Executive Summary

This report audits the session management architecture of Richsteve Academy, focusing on its interaction with PostgreSQL. Sessions in this application use a hybrid model: authentication tokens are cryptographically signed JSON Web Tokens (JWTs), but are also tracked in a `sessions` table in PostgreSQL to enable server-side revocation on logout and account deactivation checks.

### Key Audit Findings
1. **Per-Request Database Hit:** Every authenticated HTTP request executes a PostgreSQL query against the `sessions` table (joined with a subquery on `students`).
2. **Absence of Periodic Session Polling:** Session expiration does **not** trigger any periodic background poller or cron job. Token expiry is evaluated lazily at the moment a request is processed.
3. **Accumulation of Expired Sessions:** Because there is no background cleanup worker, session rows for abandoned or expired tokens accumulate in the `sessions` table over time unless explicitly revoked via logout.
4. **Zero Runtime DDL in Production:** Startup schema checks (`EnsureSessionTable`, `EnsureAdminCredentialsTable`, `EnsureAcademicManagementTables`) are strictly gated by `RuntimeSchemaFallbackEnabled()` and do not execute DDL when `APP_ENV=production`.
5. **Handle Retention on Startup Failure:** In [database/db.go:128](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L128), `helpers.SetSessionDB(db)` sets the global session handle prior to completing table preparation; if an error occurs, `db.Close()` executes but the global variable continues to reference the closed handle.

---

## 2. Session Lifecycle & Query Trace

### 2.1 Token Issuance (`GenerateToken`)
When a user logs in ([handlers/auth.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/auth.go)), `helpers.GenerateToken(userID, role)` is invoked ([helpers/token.go:68](file:///home/learn2earnlab/Richsteve-website/backend/helpers/token.go#L68)):
- Generates an HS256-signed JWT with claims `UserID`, `Role`, `ExpiresAt` (typically 24 hours).
- Executes an `INSERT ... ON CONFLICT DO UPDATE` into the `sessions` table:
  ```sql
  INSERT INTO sessions (token, user_id, role, expires_at, created_at)
  VALUES ($1, $2, $3, $4, $5)
  ON CONFLICT (token) DO UPDATE SET
    user_id = EXCLUDED.user_id,
    role = EXCLUDED.role,
    expires_at = EXCLUDED.expires_at,
    created_at = EXCLUDED.created_at
  ```
- Uses the primary key index on `sessions(token)`.

### 2.2 Token Validation (`ValidateToken`)
On every incoming authenticated request, `middleware.AuthMiddleWare` ([middleware/auth.go:108](file:///home/learn2earnlab/Richsteve-website/backend/middleware/auth.go#L108)) extracts the token from the `Authorization: Bearer <token>` header or `auth_token` cookie and calls `helpers.ValidateToken(token)` ([helpers/token.go:96](file:///home/learn2earnlab/Richsteve-website/backend/helpers/token.go#L96)).

The validation flow executes:
1. **Local Cryptographic Parse:** Parses and verifies the JWT signature and expiration timestamp in Go memory (`ParseJWT`). If invalid or expired, fails immediately with zero database round trips.
2. **Database Verification Query:**
   ```sql
   SELECT expires_at FROM sessions WHERE token = $1
   AND (role <> 'student' OR EXISTS (
       SELECT 1 FROM students s WHERE s.id::text = sessions.user_id
       AND s.status NOT IN ('inactive', 'pending')
   ))
   ```
3. **Lazy Cleanup on Expiration:**
   If `time.Now().After(expiresAt)`, it calls `DeleteToken(token)`:
   ```sql
   DELETE FROM sessions WHERE token = $1
   ```

### 2.3 Onboarding Check for Students
If the authenticated caller has the `student` role, `middleware.RequireStudentOnboardingComplete` ([middleware/auth.go:142](file:///home/learn2earnlab/Richsteve-website/backend/middleware/auth.go#L142)) runs a second database query on protected routes:
```sql
SELECT COALESCE(avatar_path, ''), is_first_login FROM students WHERE id = $1
```
Thus, a student browsing protected pages generates **2 database queries per HTTP request** simply for authentication and route gating.

---

## 3. Session Cleanup and Expiration Analysis

### 3.1 Background Polling Check
A comprehensive search for session deletion routines (`DELETE FROM sessions`) confirmed that:
- **No background ticker or cron job deletes expired sessions.**
- Deletions occur strictly as side effects of explicit events:
  - User logout: [handlers/auth.go:671](file:///home/learn2earnlab/Richsteve-website/backend/handlers/auth.go#L671)
  - Password change or reset: [helpers/password_policy.go:11](file:///home/learn2earnlab/Richsteve-website/backend/helpers/password_policy.go#L11), [handlers/password_reset.go:301](file:///home/learn2earnlab/Richsteve-website/backend/handlers/password_reset.go#L301)
  - Account deletion: [handlers/teachers.go:401](file:///home/learn2earnlab/Richsteve-website/backend/handlers/teachers.go#L401), [handlers/parents.go:538](file:///home/learn2earnlab/Richsteve-website/backend/handlers/parents.go#L538)
  - Lazy deletion on access with an expired token: [helpers/token.go:127](file:///home/learn2earnlab/Richsteve-website/backend/helpers/token.go#L127)

### 3.2 Finding
Session management does **not** cause background wakeups or prevent Neon from suspending during idle hours. Its compute impact is strictly proportional to active user traffic.

---

## 4. Startup Table Preparation Functions

The application contains three defensive schema initialization functions invoked in [backend/database/db.go:129-140](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L129-L140):

### 4.1 `helpers.EnsureSessionTable()`
- Located at [helpers/token.go:26](file:///home/learn2earnlab/Richsteve-website/backend/helpers/token.go#L26).
- Guarded by:
  ```go
  if !RuntimeSchemaFallbackEnabled() { return nil }
  ```
- In [helpers/deployment_config.go:42](file:///home/learn2earnlab/Richsteve-website/backend/helpers/deployment_config.go#L42):
  ```go
  func RuntimeSchemaFallbackEnabled() bool {
      if os.Getenv("DISABLE_RUNTIME_SCHEMA_FALLBACK") == "true" { return false }
      return IsLocalEnvironment()
  }
  ```
  `IsLocalEnvironment()` returns `true` only when `APP_ENV` is `development` or `test`.
- **In Production (`APP_ENV=production`):** Returns `nil` immediately. **Zero DDL statements are executed.**

### 4.2 `helpers.EnsureAdminCredentialsTable(db)`
- Located at [helpers/admin_credentials.go:13](file:///home/learn2earnlab/Richsteve-website/backend/helpers/admin_credentials.go#L13).
- Guarded by `!RuntimeSchemaFallbackEnabled()`.
- **In Production:** Returns `nil` immediately. **Zero DDL statements are executed.**

### 4.3 `helpers.EnsureAcademicManagementTables(db)`
- Located at [helpers/academic_management.go:14](file:///home/learn2earnlab/Richsteve-website/backend/helpers/academic_management.go#L14).
- Fully deprecated stub adhering to the Zero Runtime DDL Policy (Phase 31.16).
- Returns `nil` directly without executing SQL under any environment.

**Verification:** No startup DDL or lock contention occurs in production from these helpers.

---

## 5. Identified Bug: Dangling Handle in `SetSessionDB`

### 5.1 Defect Code in `database/db.go`
```go
func ConnectDB() (*sql.DB, error) {
    db, err := OpenDB()
    if err != nil { return nil, err }

    helpers.SetSessionDB(db) // Line 128: sets package-level sessionDB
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

### 5.2 Failure Scenario
If `EnsureSessionTable` or `EnsureAdminCredentialsTable` returns an error:
1. `db.Close()` closes the underlying connection pool.
2. The function returns an error and `db` is destroyed.
3. However, `helpers.sessionDB` remains pointed to the closed `*sql.DB` instance.
4. If the application handles the failure or retries, any call to `helpers.ValidateToken` or `helpers.DeleteToken` will operate on a closed pool handle, triggering driver panic or connection closed errors.

### 5.3 Correction Proposal
```go
func ConnectDB() (*sql.DB, error) {
    db, err := OpenDB()
    if err != nil { return nil, err }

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

    helpers.SetSessionDB(db) // Set ONLY after full verification succeeds
    return db, nil
}
```

---

## 6. Recommendations for Session Optimization

1. **Short-Lived In-Memory Token Cache (LRU):**
   Cache successfully validated JWT tokens in memory with a short TTL (e.g., 60 seconds). If a user makes 10 rapid API requests in one page view, only the first request queries PostgreSQL, reducing session-related database operations by up to 90%.
2. **Scheduled Low-Impact Session Cleanup:**
   Instead of indefinite accumulation, implement a low-frequency cleanup (e.g., once weekly or during off-peak hours) to prune expired rows:
   ```sql
   DELETE FROM sessions WHERE expires_at < NOW() - INTERVAL '7 days';
   ```
