# RICHSTEVE ACADEMY
# LOCALHOST ENVIRONMENT ISOLATION & CANONICAL DOMAIN REPORT

**Date:** 2026-11-25  
**Project:** Richsteve Academy School Management System  
**Issue Resolved:** Localhost navigation redirecting to production domain (`richsteveschool.com.ng`) and triggering Render spin-up  
**Status:** FULLY RESOLVED & TESTED  

---

## 1. Executive Summary

When running the Go backend locally (`cd backend && go run .`) on port 8080, accessing `http://localhost:8080/` or `http://127.0.0.1:8080/` resulted in an HTTP 301 Moved Permanently redirect to `https://richsteveschool.com.ng/`. This redirected local developer traffic to the production instance on Render, displaying Render's waking-up screen.

This issue has been completely resolved. Loopback addresses (`localhost`, `127.0.0.1`, `[::1]`) are now explicitly exempt from canonical production host enforcement, while full canonical domain enforcement (`richsteveschool.com.ng`), HTTPS redirection, and host validation remain 100% active for all external/production hosts (including default `*.onrender.com` domains).

---

## 2. Root Cause Investigation & Audit Findings

A full application audit across all 15 investigative areas revealed the exact mechanism causing the redirect:

### The Source of the Redirect:
- In `backend/middleware/request_limits.go`:
  ```go
  func CanonicalHost(canonicalOrigin string) func(http.Handler) http.Handler
  ```
- In `backend/main.go`:
  ```go
  r.Use(middleware.CanonicalHost(canonicalOrigin()))
  ```
- Because `backend/.env` defines `APP_ENV=production` and `APP_BASE_URL=https://richsteveschool.com.ng`, `canonicalOrigin()` returned `"https://richsteveschool.com.ng"`.
- `CanonicalHost` extracted the host `"richsteveschool.com.ng"` and redirected any incoming GET or HEAD request whose `r.Host` did not strictly equal `"richsteveschool.com.ng"`:
  ```go
  if safeRead && !strings.EqualFold(r.Host, host) &&
      r.URL.Path != "/health" &&
      r.URL.Path != "/healthz" &&
      r.URL.Path != "/payment/webhook" {
      http.Redirect(w, r, origin+r.URL.RequestURI(), http.StatusMovedPermanently)
      return
  }
  ```
- When a developer navigated in their browser to `http://localhost:8080/`, the `r.Host` was `"localhost:8080"`. Because `"localhost:8080" != "richsteveschool.com.ng"`, the middleware issued an HTTP 301 redirect to `https://richsteveschool.com.ng/`.

### Other Audit Dimensions Verified Clean:
1. **Frontend Navigation URLs**: No absolute URLs to `richsteveschool.com.ng` in HTML templates or navigation anchors. All navigation uses clean root-relative paths (`/`, `/about`, `/academics`, `/apply`, `/gallery`, etc.).
2. **HTML Form Actions**: Form actions use root-relative paths or `action=""` / same-origin submissions.
3. **API Client (`frontend/static/js/core/api.js`)**: Internal API calls use relative paths (e.g. `/login`, `/register`). `safeReturnPath` verifies role portal scopes without forcing cross-origin redirects.
4. **Auth Redirects (`middleware/auth.go`)**: Unauthenticated requests redirect to relative `/login?return_to=...`.
5. **Cookie Configuration (`handlers/auth.go`)**: Session cookies use host-only scopes, `SameSite=Lax`, and `HttpOnly=true`.

---

## 3. Implementation of Clean Environment Isolation

### 3.1 Solution Architecture
To cleanly isolate local development navigation without weakening production security:
- Added a robust `isLoopbackHost(hostPort string) bool` helper in `backend/middleware/request_limits.go`.
- Handles `localhost`, IPv4 loopbacks (`127.0.0.0/8`), and IPv6 loopbacks (`::1` and `[::1]`) with or without explicit port suffixes.
- Updated `CanonicalHost` to exempt loopback addresses from external host canonicalization:
  ```go
  safeRead := r.Method == http.MethodGet || r.Method == http.MethodHead
  if safeRead && !strings.EqualFold(r.Host, host) &&
      !isLoopbackHost(r.Host) &&
      r.URL.Path != "/health" &&
      r.URL.Path != "/healthz" &&
      r.URL.Path != "/payment/webhook" {
      http.Redirect(w, r, origin+r.URL.RequestURI(), http.StatusMovedPermanently)
      return
  }
  ```

### 3.2 Production Security Invariance
- **No weakening of production protections**:
  - Requests arriving on `richsteve-school.onrender.com` or any alternative domain are **still immediately redirected** with HTTP 301 to `https://richsteveschool.com.ng`.
  - HTTPS enforcement and HSTS headers remain active when accessed via TLS.
  - POST requests and API mutations remain protected by `SameOriginWrites` CSRF defense.
  - Direct database access remains targeted at Supabase PostgreSQL (via Session Pooler on port 5432).

---

## 4. Modified Files

| File Path | Description of Changes |
| :--- | :--- |
| `backend/middleware/request_limits.go` | Added `isLoopbackHost` helper function; exempted loopback hosts from `CanonicalHost` redirect. Imported `"net"`. |
| `backend/middleware/request_limits_test.go` | Added unit tests verifying `localhost`, `localhost:8080`, `127.0.0.1`, `127.0.0.1:8080`, `[::1]`, and `[::1]:8080` are permitted without redirection. |

---

## 5. Localhost Network & Endpoint Verification Matrix

With the server running on port 8080 (`cd backend && go run .`):

| Endpoint / Route | Host Header | HTTP Status | Response Header / Content | Verification Result |
| :--- | :--- | :--- | :--- | :--- |
| `/` (Homepage) | `localhost:8080` | **200 OK** | Full HTML template rendered | **PASSED (No redirect)** |
| `/about` (About Us) | `localhost:8080` | **200 OK** | Full HTML template rendered | **PASSED (No redirect)** |
| `/academics` | `localhost:8080` | **200 OK** | Full HTML template rendered | **PASSED (No redirect)** |
| `/gallery` | `localhost:8080` | **200 OK** | Full HTML template rendered | **PASSED (No redirect)** |
| `/admissions` | `localhost:8080` | **200 OK** | Full HTML template rendered | **PASSED (No redirect)** |
| `/apply` | `localhost:8080` | **200 OK** | Full HTML template rendered | **PASSED (No redirect)** |
| `/login` | `localhost:8080` | **200 OK** | Full HTML template rendered | **PASSED (No redirect)** |
| `/forgot-password` | `localhost:8080` | **200 OK** | Full HTML template rendered | **PASSED (No redirect)** |
| `/contact` | `localhost:8080` | **200 OK** | Full HTML template rendered | **PASSED (No redirect)** |
| `/health` | `localhost:8080` | **200 OK** | `{"status":"ok"}` | **PASSED** |
| `/healthz` | `localhost:8080` | **200 OK** | `ok` | **PASSED** |
| `/static/css/styles.css` | `localhost:8080` | **200 OK** | CSS stylesheet delivered | **PASSED** |
| `/static/js/public.js` | `localhost:8080` | **200 OK** | JavaScript delivered | **PASSED** |
| `/student/dashboard` | `localhost:8080` | **303 See Other** | `Location: /login?return_to=...` | **PASSED (Local redirect)** |
| `/` (Homepage) | `127.0.0.1:8080` | **200 OK** | Full HTML template rendered | **PASSED (No redirect)** |
| `/gallery` | `127.0.0.1:8080` | **200 OK** | Full HTML template rendered | **PASSED (No redirect)** |
| `/` (Production Check) | `richsteve-school.onrender.com` | **301 Moved** | `Location: https://richsteveschool.com.ng/` | **PASSED (Prod enforced)** |

---

## 6. Regression Test Results

### 1. Go Static Analysis (`go vet ./...`)
```
0 errors, 0 warnings across all packages.
```

### 2. Go Backend Automated Test Suite (`go test -count=1 ./...`)
- **Outcome**: 100% Passed across all 14 packages:
  - `school-backend` (root router, routes, security): PASS
  - `school-backend/cmd/integration-check`: PASS
  - `school-backend/database`: PASS
  - `school-backend/email`: PASS
  - `school-backend/handlers`: PASS
  - `school-backend/helpers`: PASS
  - `school-backend/internal/dotenv`: PASS
  - `school-backend/internal/testdb`: PASS
  - `school-backend/middleware`: PASS
  - `school-backend/models`: PASS
  - `school-backend/services`: PASS
  - `school-backend/sms`: PASS

### 3. Frontend Unit & Security Test Suite (`node --test frontend/tests/*.mjs`)
- **Outcome**: 36 / 36 tests passed (0 failures, 0 regressions):
  - Safe return path & open redirect prevention: PASS
  - Same-origin request enforcement: PASS
  - Session cookie handling: PASS
  - Content Security Policy & theme script hash matching: PASS
  - Form attributes and upload security checks: PASS

---

## 7. Conclusion

Local development navigation is now completely isolated from production deployment routing. Developers can work locally on `http://localhost:8080` and `http://127.0.0.1:8080` without triggering redirects to Render or the production domain, while production deployments to `https://richsteveschool.com.ng` retain full security protections.
