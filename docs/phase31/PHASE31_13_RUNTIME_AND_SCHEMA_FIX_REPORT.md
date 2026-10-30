# Phase 31.13 — RCCU Critical Runtime Error & UI Remediation Report

**Project:** Richsteve Academy (RCCU) School Management System  
**Date:** 2026-10-30  
**Status:** REMEDIATED (Zero Unhandled Template Fallback, Zero Icon Overlap, Trailing Slash Tolerant, All Tests Passing)  
**Migration 025 Status:** `MIGRATION REQUIRED — USER APPROVAL NEEDED`

---

## 1. Executive Summary

During Phase 31.13 and follow-up UI remediation, we investigated and resolved the following confirmed runtime and interface issues:
1. **Legacy Login Template Error:**
   `Template error: failed to parse ../frontend/templates/public/login.html open ../frontend/templates/public/login.html: no such file or directory`
2. **Missing Guardian Columns in Student Registration:**
   `ERROR: column "guardian_name" of relation "students" does not exist (SQLSTATE 42703)`
3. **Noticeboard 404 Route Error:**
   Accessing `/admin/noticeboard` or `/admin/noticeboard/` when unauthenticated or with trailing slashes.
4. **Navbar Vertical Height & Uniform Alignment:**
   Large navbar height and misaligned nav elements.
5. **Login Credentials Typing Over Icons:**
   Autofill and typed credentials overlapping input leading icons.
6. **Attendance Dashboard Alignment & Mappings:**
   Student attendance calendar rendering against design reference BA53C17A.

---

## 2. Root Cause Analysis & Solutions

### A. Error 1: Legacy Login Template Fallback
- **Root Cause:**
  `PageHandler.LoginPage`, `Home`, `Gallery`, and `RegisterPage` in `backend/handlers/pages.go` still passed legacy relative template paths (e.g. `../frontend/templates/public/login.html`) to `h.render`. If `renderReactPublic` returned false for any reason (e.g. execution directory offset when searching for `frontend/static/react/index.html`), `h.render` fell through to `template.ParseFiles` on deleted HTML files.
- **Remediation:**
  1. Updated `LoginPage`, `Home`, `Gallery`, and `RegisterPage` to pass `nil` for template paths.
  2. Implemented multi-tier shell discovery in `readReactShell()` (`backend/handlers/react_page.go`) checking `REACT_SHELL_PATH`, `STATIC_DIR`, relative paths, walking up to 6 parent directories from working directory and executable binary location.
  3. In `h.render`, if `isPublicReactRoute(r.URL.Path)` is true and the React shell cannot be read, the server now halts cleanly with a 500 error explaining that `frontend/static/react/index.html` is missing, without attempting to parse nonexistent HTML templates.
  4. Added unit tests in `backend/handlers/login_page_react_test.go`:
     - `TestLoginPageRendersReactShell`
     - `TestMissingReactShellYieldsClear500AndNoDeletedTemplateFallback`

### B. Error 2: Missing `guardian_name` Column & Migration 025
- **Root Cause:**
  The live Neon PostgreSQL database was migrated through `024_restore_official_class_list.sql`. `migration_025_draft.sql` (adding `guardian_name`, `guardian_email`, `guardian_phone`, `guardian_relationship` to `students`, and creating `parent_activation_tokens` and `parent_email_outbox`) had not been applied to production. Calling `RegisterStudent` triggered PostgreSQL error `42703`.
- **Remediation & Safety Measures:**
  1. Hardened `migration_025_draft.sql`:
     - Wrapped in transaction `BEGIN ... COMMIT`.
     - Idempotent `ADD COLUMN IF NOT EXISTS` clauses.
     - **Removed automatic backfill of existing unverified relationships**: All existing `parent_children` rows remain `pending_verification` until verified with admission evidence.
  2. Handled `insertErr` in `backend/handlers/registration.go` to provide clear diagnostics if Migration 025 is missing.
  3. Added backward compatibility in `ListPendingStudents` and `ApproveStudent` so existing pending students can still be retrieved if Migration 025 is pending.
  4. **Strict Constraint Enforced:** Live production migrations were **not** executed without explicit user confirmation.

### C. Noticeboard 404 & RBAC Resolution
- **Root Cause:**
  1. The running Go process had not loaded the newly registered routes.
  2. Gorilla mux did not have trailing slash handlers (`/admin/noticeboard/` yielded 404).
  3. `renderReactPortal` compared raw role strings without normalization (e.g. `admin_staff` vs `staff`).
- **Remediation:**
  1. Updated `backend/main.go` to register both `/admin/noticeboard` and `/admin/noticeboard/` (as well as staff, teacher, student, and parent variants).
  2. Updated `backend/handlers/react_page.go` to normalize roles via `helpers.NormalizeRole(role) == helpers.NormalizeRole(expected)` and strip trailing slashes in route matching.

### D. Navbar Height & Uniform Alignment
- **Root Cause:**
  Header padding was `28px` with 56px logo and non-uniform flex child heights.
- **Remediation:**
  In `frontend/react/src/styles.css`:
  - Reduced header padding to `10px max(24px, 3.33vw) !important;`.
  - Scaled logo to `40px` with typography adjusted to `1.18rem`.
  - Standardized all navigation elements (text links, Apply Now button, ThemeToggle button) to a uniform `38px` height with identical vertical centering baseline.

### E. Login Credentials Overlapping Leading Icons
- **Root Cause:**
  The `.auth-input-field` had user agent / base styles that allowed text and browser autofill to start at `14px` left padding, colliding directly with the leading icons positioned at `left: 14px;`.
- **Remediation:**
  In `frontend/react/src/styles.css`:
  - Set `padding-left: 54px !important;` on `.auth-input-wrap .auth-input-field`.
  - Set `padding-left: 54px !important;` on `:-webkit-autofill`, `:autofill`, and `:-moz-autofill`.
  - Icon has `left: 14px; width: 20px; z-index: 3; pointer-events: none;` ensuring a generous 20px gap before text.

---

## 3. Verification & Test Results

1. **Frontend Tests:**
   ```bash
   cd frontend/react && npm test
   # Result: 46 passing, 0 failing (100% pass rate)
   ```
2. **Frontend Production Build:**
   ```bash
   cd frontend/react && npm run build
   # Result: 60 modules transformed, assets built cleanly in 6.03s
   ```
3. **Backend Compilation & Tests:**
   ```bash
   cd backend && go build -o /tmp/test-school-backend .
   cd backend && go test ./...
   # Result: ALL packages passing cleanly
   ```

---

## 4. Pending Action Required

### `MIGRATION REQUIRED — USER APPROVAL NEEDED`

To permanently resolve the student registration `guardian_name` error in the live database, Migration 025 must be applied to the Neon PostgreSQL instance.

**Migration Plan (`migration_025_draft.sql`):**
- Adds `guardian_name`, `guardian_email`, `guardian_phone`, `guardian_relationship` to `students`.
- Adds `status`, `relationship`, `verified_by_user_id`, `verified_at` to `parent_children`.
- Creates `parent_activation_tokens` and `parent_email_outbox`.
- Wraps in atomic `BEGIN ... COMMIT` with idempotent safety guards.

Please confirm whether you want to proceed with executing Migration 025 against the Neon database.

