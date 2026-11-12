# Richsteve Academy — Remediation Report: Phase 2 (BUG-002)

**System:** Richsteve Academy School Management System  
**Production Target:** `https://richsteveschool.com.ng`  
**Date:** 2026-11-09  
**Engineer Roles:** Senior Go Backend Engineer, Frontend Engineer, Application Security Engineer, QA Engineer  
**Objective:** Remediate defect BUG-002 from `uat-reports/LIVE_UAT_DEFECT_REGISTER.md`  

---

## 1. Confirmed Root Cause

During the live UAT audit (`uat-reports/evidence/raw/browser_results.json` line 5096-5146), deep links to protected dashboard routes (`/admin/dashboard`, `/admin-staff/dashboard`, `/teacher/dashboard`, `/student/dashboard`, `/parent/dashboard`, `/student/payment`, `/admin/payments`) navigated in a clean signed-out browser yielded HTTP 401 with raw JSON `{"error":"Unauthorized"}` in the page viewport (`chromium_1280_deeplink_admin-dashboard.png`).

Inspection of `backend/middleware/auth.go` (lines 145–154) confirmed the root cause:
- `AuthMiddleWare` (and `RequireRole`) always unconditionally called `writeAuthError(w, http.StatusUnauthorized, "Unauthorized")`, which set `Content-Type: application/json`, status `401 Unauthorized`, and serialized `{"error":"Unauthorized"}`.
- The middleware did not inspect the incoming request's HTTP method or `Accept` header. Consequently, human users arriving at protected pages via bookmarks, shared links, or expired 24-hour sessions saw an unstyled, raw JSON error rather than being redirected to the `/login` portal with an opportunity to re-authenticate and return to their requested page.

---

## 2. Files Modified

| File | Status | Area | Description |
|---|---|---|---|
| [`backend/middleware/auth.go`](../backend/middleware/auth.go) | Modified | Backend Middleware | Implemented content negotiation (`isHTMLRequest`), local return path sanitization (`sanitizeReturnPath`), and `handleUnauthorized` redirecting browser GET navigations to `/login?return_to=...` with `Cache-Control: no-store` while clearing expired cookies and preserving 401 JSON for API calls. |
| [`backend/middleware/auth_test.go`](../backend/middleware/auth_test.go) | Modified | Backend Tests | Added 7 unit test suites with 40+ granular assertion cases covering `isHTMLRequest`, open redirect defenses in `sanitizeReturnPath`, signed-out portal redirects, API 401 JSON preservation, cookie clearance, and role mismatch 403 handling. |
| [`frontend/static/js/core/api.js`](../frontend/static/js/core/api.js) | Modified | Frontend Core | Exported `safeReturnPath(returnTo, portal)` defending against open redirects, cross-portal privilege confusion, CRLF/control characters, protocol-relative URLs, and loopbacks. |
| [`frontend/static/js/public/login.js`](../frontend/static/js/public/login.js) | Modified | Frontend Script | Resolved `destination` using `safeReturnPath(returnParam, portal)` upon successful authentication, allowing users to return to their requested subpage within their role's scope. |
| [`frontend/tests/core.test.mjs`](../frontend/tests/core.test.mjs) | Modified | Frontend Tests | Added unit test coverage for `safeReturnPath` verifying allowed role-scoped subpaths, rejection of cross-portal targets, rejection of external/relative schemes, and handling of control characters. |
| [`frontend/tests/e2e/bug002_remediation.cjs`](../frontend/tests/e2e/bug002_remediation.cjs) | Added | E2E Browser Tests | Comprehensive 16-scenario Playwright test suite exercising live Chromium navigation against deep links, trailing slashes, query strings, API headers, mutation methods, cookie lifecycle, and open redirect defenses. |
| [`backend/browser_bug002_test.go`](../backend/browser_bug002_test.go) | Added | Go Test Harness | Automated Go integration test spinning up `httptest.NewServer(newRouter(db))` and executing `bug002_remediation.cjs`. |

---

## 3. Changes Implemented

### 3.1 Content Negotiation & Safe Redirection in `AuthMiddleWare`
In `backend/middleware/auth.go`:
- Defined `isHTMLRequest(r *http.Request) bool`:
  - Enforces safe methods: only `GET` and `HEAD` requests can qualify for an HTML redirect. Mutation requests (`POST`, `PUT`, `DELETE`, `PATCH`) are never redirected.
  - Rejects AJAX requests (`X-Requested-With: XMLHttpRequest`).
  - Checks `Accept` header: must contain `text/html` and must not prioritize `application/json` ahead of `text/html`.
- Defined `sanitizeReturnPath(raw string) string`:
  - Strict relative URL validation: must begin with a single `/`.
  - Disallows protocol-relative URLs (`//evil.com`) and backslash normalization vectors (`/\evil.com`, `\\evil.com`).
  - Blocks control characters (`\x00`–`\x1f`, `\x7f`) to prevent CRLF injection and HTTP response splitting.
  - Verifies that `url.Parse` produces empty `Scheme` and empty `Host`.
  - Eliminates loopback risks: normalized paths `/login`, `/logout`, `/`, and `.` return `""`.
- Defined `handleUnauthorized(w http.ResponseWriter, r *http.Request)`:
  - For browser page navigations (`isHTMLRequest == true`), computes `loginURL := "/login"` appended with `?return_to=` + `url.QueryEscape(returnPath)`.
  - Sends `Cache-Control: no-store` to prevent caching of redirection targets by shared forward proxies or browser cache.
  - If a client provided an invalid or expired `auth_token` cookie, sends an expired cookie header (`MaxAge: -1`) to break infinite stale cookie loops.
  - Issues HTTP `303 See Other` to `/login`.
  - For all API and non-HTML requests, preserves HTTP `401 Unauthorized` with `Content-Type: application/json` and `{"error":"Unauthorized"}`.
- Updated `RequireRole`:
  - When `RoleFromContext` is missing (unauthenticated caller reached `RequireRole`), routes through `handleUnauthorized(w, r)`.
  - When the user is authenticated but lacks permission (`allowedMap[role] == false`), maintains HTTP `403 Forbidden` (`{"error":"Forbidden"}`).

### 3.2 Client-Side Post-Login Navigation & Open Redirect Shield
In `frontend/static/js/core/api.js` & `login.js`:
- Added `safeReturnPath(returnTo, portal)`:
  - Checks for control characters, leading slashes, and lack of protocol-relative/backslash patterns.
  - Verifies same-origin parsing against `https://richsteveschool.com.ng`.
  - Validates role authorization prefix: a student authenticated into `/student/dashboard` can only navigate to a path matching `/student/` (e.g., `/student/payment`, `/student/result`). A return path targeting `/admin/dashboard` is rejected and defaults safely to the authenticated student's portal.
- In `login.js`, upon successful sign-in, the script reads `return_to` from `window.location.search`, evaluates it through `safeReturnPath`, and safely navigates to the destination.

---

## 4. Tests Executed

1. **Go Middleware Unit Tests (`backend/middleware/auth_test.go`):**
   - `TestIsHTMLRequest`: 12 test cases verifying browser navigation headers, simple text/html, HEAD requests, API JSON accepts, img tag requests, AJAX headers, q-value priority order, POST/PUT/DELETE non-redirection, and empty accept headers.
   - `TestSanitizeReturnPath`: 20 test cases covering valid subpages, queries, external URLs, protocol-relative URLs, backslashes, CRLF injection, loopbacks, and empty inputs.
   - `TestAuthMiddleWareSignedOutHTMLRedirectsToLogin`: Subtests for `/admin/dashboard`, `/admin-staff/dashboard`, `/teacher/dashboard`, `/student/dashboard`, `/parent/dashboard`, `/student/payment`, `/admin/payments`.
   - `TestAuthMiddleWareSignedOutAPIKeepsJSON401`: Verifies GET with `Accept: application/json` and POST with `Accept: text/html` return 401 JSON.
   - `TestAuthMiddleWareInvalidCookieClearsCookieAndRedirects`: Verifies cookie expiration (`MaxAge: -1`) and 303 redirect.
   - `TestRequireRoleHTMLRedirectsWhenUnauthenticated`: Verifies 303 redirect to `/login?return_to=`.
   - `TestRequireRoleKeeps403ForAuthenticatedMismatchedRole`: Verifies 403 Forbidden is preserved for cross-role attempts.

2. **Frontend Unit Tests (`node --test frontend/tests/*.test.mjs`):**
   - `safeReturnPath resolves valid role-scoped local paths and blocks open redirects`: Verified 15 distinct assertions in `core.test.mjs`.
   - Verified all 35 tests in the existing frontend unit test suite pass.

3. **Automated Playwright Browser E2E Test Suite (`frontend/tests/e2e/bug002_remediation.cjs` & `backend/browser_bug002_test.go`):**
   - 16 headless Chromium browser automation scenarios verifying deep links to all 5 dashboards, deep links to subpages, trailing slashes, query strings, API requests returning 401 JSON, mutation requests returning 401 JSON, `Cache-Control: no-store` headers, cookie clearance on expired sessions, and client-side safe return path resolution.

4. **Full Go Backend Test Suite (`cd backend && go test ./...`):**
   - All 12 backend packages with tests passed.
   - The browser suite is opt-in (`RUN_BROWSER_TESTS=1`, optional `PLAYWRIGHT_NODE_PATH` / `CHROME_BIN`). CI's `go test ./...` skips it, because CI has neither Playwright nor Chrome. Re-run on 2026-11-12: 16/16 passed.

---

## 5. Passed Tests

- `backend/middleware` unit test suite: **PASS** (all tests passed in 0.115s)
- `frontend/tests/*.test.mjs` unit test suite: **PASS** (35/35 passed in 1.66s)
- `TestBrowserBUG002RegressionSuite` (Playwright E2E): **PASS** (16/16 scenarios passed in 87.62s):
  1. `Signed-out GET /admin/dashboard redirects to /login with return_to`: **PASS**
  2. `Signed-out GET /admin-staff/dashboard redirects to /login with return_to`: **PASS**
  3. `Signed-out GET /teacher/dashboard redirects to /login with return_to`: **PASS**
  4. `Signed-out GET /student/dashboard redirects to /login with return_to`: **PASS**
  5. `Signed-out GET /parent/dashboard redirects to /login with return_to`: **PASS**
  6. `Signed-out GET sub-page /student/payment redirects to /login with return_to`: **PASS**
  7. `Signed-out GET sub-page /admin/payments redirects to /login with return_to`: **PASS**
  8. `Signed-out GET sub-page /teacher/score-entry redirects to /login with return_to`: **PASS**
  9. `Signed-out GET sub-page /admin-staff/promotion redirects to /login with return_to`: **PASS**
  10. `Signed-out GET /student/dashboard/ redirects with trailing slash return_to`: **PASS**
  11. `Deep links with query parameters preserve query string in return_to`: **PASS**
  12. `API requests with Accept: application/json return 401 {"error":"Unauthorized"}`: **PASS**
  13. `Mutation requests (PUT/POST) never redirect to login, returning 401 JSON`: **PASS**
  14. `Initial redirect response contains Cache-Control: no-store and 303 status`: **PASS**
  15. `Invalid auth_token cookie is cleared (MaxAge=-1) upon redirect to /login`: **PASS**
  16. `Client safeReturnPath rejects external origins and falls back to portal`: **PASS**
- Full Backend Test Suite `go test ./...`: **PASS** (all packages passed)

---

## 6. Failed Tests

None. All tests passed.

---

## 7. Remaining Risks

1. **Third-Party Embedded Sub-resources:**
   - Any custom third-party iframe or embedded widget requesting a protected dashboard page directly will be redirected to the login page (which specifies `X-Frame-Options: DENY` via `security.go`). This is the intended security posture.
2. **Bookmarked Trailing Slashes vs Canonical Router URLs:**
   - Gorilla mux handles both trailing and non-trailing slash routes as configured in `backend/main.go`. Both variants redirect cleanly to `/login?return_to=...`.
3. **Session Expiry Edge Case during Long Forms:**
   - When an authenticated user's session expires while they are filling out a protected page form, an asynchronous `fetch` submit will receive a 401 JSON response. The client-side `api.js` error handling catches this and notifies the user; they can re-login in another tab or refresh without loss of server integrity.

---

## 8. Production Deployment Considerations

1. **No Database Migrations Required:**
   - The changes are strictly localized to HTTP content negotiation middleware and client-side return path resolution.
2. **Reverse Proxy & CDN Compatibility:**
   - The `Cache-Control: no-store` header on the 303 redirect ensures Cloudflare / Render edge caches will not cache redirection targets for signed-out users.
3. **Zero Impact on Production APIs:**
   - Endpoints called by mobile clients, curl, or frontend fetch handlers with `Accept: application/json` continue to receive standard `401 Unauthorized` with `{"error":"Unauthorized"}`.

---

## 9. Notice Board Implementation Status

### Verification:
As confirmed during Phase 1 audit and re-verified in Phase 2:
- The Notice Board implementation in `backend/handlers/notices.go` sets `expires_at = NOW() + INTERVAL '7 days'` when a notice is created, and every read filters on `status = 'published' AND expires_at > NOW()`. Nothing deletes notices automatically. Expired rows stay in the table but are not marked archived, and `DeleteNotice` hard-deletes on request. (Corrected 2026-11-12: an earlier version of this report wrongly described an automatic 7-day `DELETE`.)
- There is no `event_date` column and no Africa/Lagos handling. **Status: NOT YET IMPLEMENTED.**
- The Richsteve Academy requirement stipulates:
  * Announcements must automatically expire one full calendar day after the scheduled event date (e.g., event date November 9 &rarr; visible November 9 & 10 &rarr; expired November 11 at 00:00 WAT, `Africa/Lagos`).
  * Backend enforcement must preserve archived records rather than executing hard deletion.
- **Action Taken:** In accordance with instructions, Notice Board source code remains untouched to prevent regressions. This item is preserved in the remediation backlog for its scheduled implementation phase.
