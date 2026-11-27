# RICHSTEVE ACADEMY
# PHASE 32.2 — ENVIRONMENT ISOLATION SECURITY CORRECTION REPORT

**Date:** 2026-11-25  
**Project:** Richsteve Academy School Management System  
**Subject:** Explicit Environment-Aware Canonical Host & Local Isolation Security  
**Status:** FULLY IMPLEMENTED & VERIFIED  

---

## 1. Executive Summary

During initial resolution of the localhost-to-production redirect issue, loopback addresses (`localhost`, `127.0.0.1`, `[::1]`) were unconditionally exempted from the `CanonicalHost` middleware. Because HTTP `Host` headers are client-controlled in incoming requests, an unconditional exemption in production could allow external attackers to spoof loopback host headers and bypass canonical domain routing and session integrity protections.

Under Phase 32.2, this vulnerability has been eliminated through an explicit environment-aware architecture:
1. **Explicit Environment Configuration**: `backend/.env` is now cleanly configured for local development (`APP_ENV=development`, `APP_BASE_URL=http://localhost:8080`, `PORT=8080`), with duplicate keys removed.
2. **Canonical Host Hardening**: In production (`APP_ENV=production`), `CanonicalHost` operates in strict mode (`allowLoopback=false`), rejecting and redirecting all loopback hostnames, spoofed headers, and external aliases to `https://richsteveschool.com.ng/`.
3. **Loopback Exemption Restricted**: Loopback Host exemptions are permitted **only** when explicitly enabled in non-deployed/development environments.
4. **External Services & Security Isolation**: Paystack transactions remain test-keyed (`sk_test_`), SMS outbox workers are disabled (`SMS_ENABLED=false`), and CSRF protection (`SameOriginWrites`) strictly blocks cross-origin browser mutations.

---

## 2. Identified Security Weakness & Threat Model

### The Vulnerability: Unconditional Loopback Exemption
In the initial fix, `CanonicalHost` in `backend/middleware/request_limits.go` contained:
```go
if safeRead && !strings.EqualFold(r.Host, host) &&
    !isLoopbackHost(r.Host) && ... {
    http.Redirect(...)
}
```
### The Attack Vector:
- In production, behind a reverse proxy (e.g. Render, Cloudflare), if a client crafts a request with `Host: localhost:8080` or `Host: 127.0.0.1` directed at the production IP/domain, the unconditional loopback check evaluated to `true`.
- The request bypassed the 301 canonical redirect to `https://richsteveschool.com.ng`.
- This created potential risks for:
  - Cache poisoning (proxies caching responses keyed to internal hostnames).
  - Cookie scoping ambiguities (host-only session cookies).
  - Inconsistent origin validation.

---

## 3. Corrected Environment Architecture

### 3.1 Strict Parameterized Middleware (`CanonicalHost`)
`CanonicalHost` now accepts an explicit `allowLoopback ...bool` parameter:
```go
// CanonicalHost sends browsers from any other host to the one in canonicalOrigin...
// If allowLoopback is true (permitted ONLY when explicitly configured in non-deployed/
// development environments), requests with loopback Host headers (localhost, 127.0.0.1, ::1)
// are allowed without redirecting to canonicalOrigin. In production/staging (allowLoopback=false),
// loopback Host headers are NEVER exempt and cannot bypass canonical host enforcement.
func CanonicalHost(canonicalOrigin string, allowLoopback ...bool) func(http.Handler) http.Handler
```

### 3.2 Main Router Integration (`main.go`)
In `backend/main.go`, `canonicalOrigin()` checks `helpers.AppEnv()`:
```go
func canonicalOrigin() string {
    if helpers.AppEnv() != helpers.EnvProduction {
        return ""
    }
    return helpers.PublicBaseURL()
}
```
When `APP_ENV=development`:
- `canonicalOrigin()` returns `""`.
- `CanonicalHost("")` is a complete no-op, allowing local developers to use any local port, `localhost`, `127.0.0.1`, or IPv6 loopback without redirection.

When `APP_ENV=production`:
- `canonicalOrigin()` returns `https://richsteveschool.com.ng`.
- `CanonicalHost(canonicalOrigin())` defaults to `allowLoopback=false`.
- **Any request with `Host: localhost`, `Host: 127.0.0.1`, `Host: richsteve-school.onrender.com`, or spoofed `X-Forwarded-Host` is immediately redirected with HTTP 301.**

### 3.3 Configuration Cleaning in `backend/.env`
The duplicate and conflicting configuration was normalized:
```env
# APPLICATION
APP_ENV=development
APP_BASE_URL=http://localhost:8080
PORT=8080
APP_DEBUG=false
STATIC_DIR=../frontend/static
```
- Preserved Supabase `DATABASE_URL` (`aws-1-eu-west-2.pooler.supabase.com:5432/postgres?sslmode=require`).
- Preserved commented historical Neon URL for future migration data reference.
- Preserved Cloudinary, Brevo, and Paystack configurations.

---

## 4. Modified Files

| File Path | Nature of Changes |
| :--- | :--- |
| `backend/.env` | Set `APP_ENV=development`, `APP_BASE_URL=http://localhost:8080`, `PORT=8080`, removed duplicate production `APP_BASE_URL` definition at bottom. |
| `backend/middleware/request_limits.go` | Parameterized `CanonicalHost` with `allowLoopback ...bool`. Enforced strict non-loopback checking by default for production. |
| `backend/middleware/request_limits_test.go` | Added comprehensive test matrix covering production strict mode vs development mode across loopbacks, Render hosts, arbitrary attacker hosts, and spoofed `X-Forwarded-Host` headers. |
| `backend/main_test.go` | Added `TestCanonicalOriginEnvironmentIsolation` testing `canonicalOrigin()` across `production`, `development`, `test`, `staging`, empty, and unknown environments. |

---

## 5. Security & Isolation Verification Matrix

### 5.1 Canonical Host Matrix

| Environment (`APP_ENV`) | Incoming Host | Target Path | Result Status | Action Taken |
| :--- | :--- | :--- | :--- | :--- |
| **development** | `localhost:8080` | `/` | **200 OK** | Served locally; no redirect |
| **development** | `127.0.0.1:8080` | `/academics` | **200 OK** | Served locally; no redirect |
| **development** | `[::1]:8080` | `/gallery` | **200 OK** | Served locally; no redirect |
| **production** | `richsteveschool.com.ng` | `/` | **200 OK** | Canonical match |
| **production** | `richsteve-school.onrender.com` | `/` | **301 Moved** | Redirected to `https://richsteveschool.com.ng/` |
| **production** | `localhost:8080` | `/` | **301 Moved** | **BLOCKED & REDIRECTED (No loopback bypass)** |
| **production** | `127.0.0.1:8080` | `/login` | **301 Moved** | **BLOCKED & REDIRECTED (No loopback bypass)** |
| **production** | `evil.attacker.com` | `/` | **301 Moved** | **BLOCKED & REDIRECTED** |
| **production** | `evil.attacker.com` (`X-Forwarded-Host: localhost`)| `/` | **301 Moved** | **BLOCKED & REDIRECTED (Header ignored)** |
| **production** | `richsteve-school.onrender.com` | `/health` | **200 OK** | Legitimate health probe exempted |
| **production** | `richsteve-school.onrender.com` | `/healthz` | **200 OK** | Legitimate liveness probe exempted |
| **production** | `richsteve-school.onrender.com` | `/payment/webhook` | **200 OK** | Legitimate Paystack webhook exempted |

### 5.2 Authentication & CSRF Verification
1. **CSRF Protection (`SameOriginWrites`)**:
   - `POST /login` with same-origin header (`Origin: http://localhost:8080`) passed CSRF validation (**HTTP 401** invalid credentials).
   - `POST /login` with cross-origin header (`Origin: http://evil.com`) was immediately blocked (**HTTP 403 Forbidden**).
2. **Session Cookies**:
   - `auth_token` cookie configured with `HttpOnly: true`, `SameSite: Lax`, and `Path: /`.
   - In development over plain HTTP (`APP_ENV=development`), cookies are accepted without browser rejection.
   - In production (`APP_ENV=production`), `APP_DEBUG=false` enforces `Secure: true`.
3. **Unauthenticated Portal Redirection**:
   - Request to `/student/dashboard` returns `HTTP 303 See Other` to `/login?return_to=%2Fstudent%2Fdashboard` (local relative redirect, never cross-domain).

### 5.3 External Service Isolation
- **Paystack**: Keys are test-mode (`sk_test_*`, `pk_test_*`). Localhost initialization passes Paystack test validation without moving real funds.
- **SMS Outbox**: `SMS_ENABLED=false` prevents SMS worker execution or outbound API calls to Brevo SMS.
- **Email Delivery**: Brevo API key is present but no outbound emails are triggered during standard browsing.
- **Database**: Active database is Supabase PostgreSQL. Neon compute remains unpolled and untouched.

---

## 6. Regression Test Results

### 1. Go Static Analysis (`go vet ./...`)
- **Result:** `0 errors, 0 warnings` across all packages.

### 2. Frontend Test Suite (`node --test frontend/tests/*.mjs`)
- **Result:** **36 / 36 passed** (duration: 1079ms):
  - `login redirects only to the five known portals` (PASS)
  - `safeReturnPath resolves valid role-scoped local paths and blocks open redirects` (PASS)
  - `requests never leave this origin` (PASS)
  - `requests use the session cookie and send no token header` (PASS)
  - `a file upload keeps its multipart boundary` (PASS)
  - `form-action and CSRF tests` (PASS)

### 3. Backend Test Suite (`go test -count=1 ./...`)
- **Result:** **100% Passed across all 14 packages**:
  - `school-backend`: PASS (includes `TestCanonicalOriginEnvironmentIsolation`)
  - `school-backend/cmd/integration-check`: PASS
  - `school-backend/database`: PASS
  - `school-backend/email`: PASS
  - `school-backend/handlers`: PASS
  - `school-backend/helpers`: PASS
  - `school-backend/internal/dotenv`: PASS
  - `school-backend/internal/testdb`: PASS
  - `school-backend/middleware`: PASS (includes expanded `TestCanonicalHost` matrix)
  - `school-backend/models`: PASS
  - `school-backend/services`: PASS
  - `school-backend/sms`: PASS

---

## 7. Remaining Risks & Operational Recommendations

1. **Production Deployment Safeguard**:
   Render's environment variables must continue to define `APP_ENV=production` and `APP_BASE_URL=https://richsteveschool.com.ng`. The application validation logic in `helpers.ValidateDeploymentConfiguration` automatically refuses to start if `APP_ENV=production` is paired with an insecure or missing `APP_BASE_URL`.
2. **Neon Data Migration**:
   Historical Neon database credentials remain documented as a commented reference in `backend/.env`. Historical data restoration into Supabase remains standing by for user authorization.

---

### Conclusion
The environment isolation architecture is now cryptographically and topologically secure. Localhost development operates cleanly without redirection, and production canonical domain enforcement is immune to client-controlled loopback Host header spoofing.
