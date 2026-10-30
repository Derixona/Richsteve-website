# PHASE 31.15 — RCCU ONBOARD ROUTING AND NAVIGATION FIXES IMPLEMENTATION REPORT

**Project:** Richsteve Academy (RCCU) School Management System  
**Stack:** Go Backend, React 19 + TypeScript + Vite, Gorilla Mux, Neon PostgreSQL  
**Date:** October 30, 2026  
**Status:** COMPLETE & VERIFIED  

---

## 1. Executive Summary

Phase 31.15 resolves three critical Administrator Portal routing and navigation inconsistencies identified during runtime testing:
1. **HTTP 404 on Onboard Sidebar Navigation:** Clicking "Onboard" in the Administrator sidebar navigated to `/admin/onboard`, which returned `404 page not found` because Gorilla Mux had only registered `/admin/registration`, while the legacy HTML template fallback in `Registration` was failing.
2. **Obsolete "Register account" Button on Parents Page:** The Parents directory page displayed an obsolete yellow "Register account" button, violating the automated parent/guardian admission workflow (where parent accounts are created exclusively through approved student admissions).
3. **Inconsistent "Register account" Button on Teachers Page:** The Teachers directory page used the outdated label "Register account" instead of "Onboard", and pointed to the deprecated `/admin/registration` URL instead of `/admin/onboard`.

All issues have been resolved across both the Go backend and React frontend, verified by automated unit and integration test suites.

---

## 2. Root Cause Analysis

### 2.1 HTTP 404 on `/admin/onboard`
- **Frontend Sidebar Route:** In Phase 31.11, the sidebar menu for `admin` was updated from `['Registration', 'registration']` to `['Onboard', 'onboard']`, generating links to `/admin/onboard`.
- **Backend Router Gap:** Gorilla Mux in `backend/main.go` only registered `adminPage("/admin/registration", pageHandler.Registration)`. It did not register `/admin/onboard` or its trailing-slash equivalent `/admin/onboard/`.
- **Template Fallback Failure:** If `/admin/registration` was visited, the legacy handler attempted to render `admin/registration.html`, which had been replaced by React, risking runtime errors.

### 2.2 Obsolete Parent Registration Button
- In `frontend/react/src/people.tsx`, line 312 rendered:
  `{kind !== 'student' && <a className="button" href={href('/admin/registration')}>Register account</a>}`
- This rendered the button for **both** `kind === 'teacher'` and `kind === 'parent'`, allowing manual parent account registration attempts despite parent creation being automated via student applications.

---

## 3. Implemented Corrections

### 3.1 Backend Canonical Routing & 301 Redirect (`backend/main.go` & `backend/handlers/pages.go`)
1. **Canonical Route Registered:**
   - Explicitly mapped `/admin/onboard` and `/admin/onboard/` to `pageHandler.Onboard`.
   - Updated `adminPage`, `staffPage`, `studentPage`, `parentPage`, and `teacherPage` helpers in `backend/main.go` to automatically register trailing slash variants (`path` and `path+"/"`).
2. **HTTP 301 Permanent Redirect:**
   - Modified `Registration(w, r)` in `backend/handlers/pages.go` to issue an HTTP 301 permanent redirect:
     ```go
     func (h *PageHandler) Registration(w http.ResponseWriter, r *http.Request) {
         http.Redirect(w, r, "/admin/onboard", http.StatusMovedPermanently)
     }
     ```
3. **Safe Page Handler:**
   - Updated `Onboard(w, r)` in `backend/handlers/pages.go` to invoke `h.render` with `nil` template files, preventing any disk fallback to nonexistent HTML templates and cleanly serving the React SPA bundle:
     ```go
     func (h *PageHandler) Onboard(w http.ResponseWriter, r *http.Request) {
         h.render(w, r, nil, "", map[string]interface{}{
             "Title":    "Onboard",
             "Role":     "admin",
             "UserName": "Admin",
         })
     }
     ```

### 3.2 Backend Authorization Hardening (`backend/main.go`)
- Hardened `POST /teacher/register`:
  - **Previous:** `middleware.RequireAnyRole("admin", "staff")`
  - **Corrected:** `middleware.RequireRole("admin")`
  - Only authenticated administrators can execute teacher onboarding. Admin staff, teachers, students, and parents are strictly rejected with HTTP 403 Forbidden.

### 3.3 Frontend SPA Routing & Active State (`frontend/react/src/portal.tsx`)
1. **View Dispatching:**
   - Updated route matching in `PortalView` to render `<AccountRegistration />` for `/admin/onboard`, `/admin/registration`, and their trailing-slash variants:
     ```typescript
     else if (page.Path === '/admin/onboard' || cleanPagePath === '/admin/onboard' || page.Path === '/admin/registration' || cleanPagePath === '/admin/registration')
         content = <AccountRegistration />;
     ```
2. **Sidebar Active Link Highlighting:**
   - Standardized path normalization (`cleanCurrentPath`) so that navigating to either `/admin/onboard` or `/admin/registration` highlights the "Onboard" menu item with `aria-current="page"`.

### 3.4 People Directory Toolbar Corrections (`frontend/react/src/people.tsx`)
- Updated the action toolbar in `Directory`:
  ```tsx
  {kind === 'teacher' && <a className="button" href={href('/admin/onboard')}>Onboard</a>}
  {kind === 'student' && <button className="button secondary" onClick={exportCSV}>Export CSV</button>}
  ```
- **Parents Directory (`/admin/parents`):** The yellow button is completely removed.
- **Teachers Directory (`/admin/teachers`):** The button label is changed from "Register account" to "Onboard" and links directly to `/admin/onboard`.
- **Students Directory (`/admin/students`):** Preserves "Export CSV".

---

## 4. Verification & Testing

### 4.1 Backend Automated Tests (`backend/handlers/onboard_routing_test.go`)
A dedicated suite was executed covering:
- `TestAdminOnboardRoute_CanonicalAndTrailingSlash`: Confirms HTTP 200 on `/admin/onboard` and `/admin/onboard/`.
- `TestAdminRegistration_301Redirect`: Confirms HTTP 301 Moved Permanently redirecting to `/admin/onboard`.
- `TestAdminOnboard_AuthorizationGuards`:
  - Unauthenticated request: HTTP 401 Unauthorized.
  - Staff, Teacher, Student, Parent roles: HTTP 403 Forbidden.
- `TestTeacherRegisterAPI_StrictAdminGuard`: Confirms `POST /teacher/register` rejects non-admin roles with HTTP 403.

**Backend Test Execution:**
```bash
$ cd backend && go test ./...
ok  	school-backend	1.616s
ok  	school-backend/database	(cached)
ok  	school-backend/email	(cached)
ok  	school-backend/handlers	1.467s
ok  	school-backend/helpers	(cached)
ok  	school-backend/middleware	(cached)
ok  	school-backend/models	(cached)
ok  	school-backend/services	0.243s
ok  	school-backend/sms	(cached)
```

**Go Vet Check:**
```bash
$ cd backend && go vet ./...
# Code 0 (clean, no warnings)
```

### 4.2 Frontend Automated Tests (`frontend/react/tests/ui-enhancements.test.mjs`)
Test assertion `Phase 31.15: RCCU Onboard Routing and Navigation Fixes`:
- Verifies `Directory` in `people.tsx` contains `kind === 'teacher'` button linking to `/admin/onboard` labeled `Onboard`.
- Verifies absence of manual parent registration button.
- Verifies `portal.tsx` dispatches `page.Path === '/admin/onboard'` to `<AccountRegistration />`.
- Verifies `pages.go` registers `Onboard` and redirects `Registration` via 301.
- Verifies `main.go` registers `/admin/onboard` under `RequireRole("admin")`.

**Frontend Test Execution:**
```bash
$ cd frontend/react && npm test
✔ 47 tests passed (0 failures, 0 skipped)
```

### 4.3 Production React Build
```bash
$ cd frontend/react && npm run build
✓ 60 modules transformed.
../static/react/index.html                   1.04 kB │ gzip:   0.61 kB
../static/react/assets/index-Dnz2Trok.css  105.84 kB │ gzip:  19.94 kB
../static/react/assets/index-DDr7wtAa.js   445.67 kB │ gzip: 127.12 kB
✓ built in 4.96s
```

---

## 5. File Inventory of Modifications

| File | Changes Made |
|---|---|
| [backend/main.go](file:///home/learn2earnlab/Richsteve-website/backend/main.go) | Registered `/admin/onboard` & `/admin/onboard/` with `admin` role guard; added trailing-slash route helper support; restricted `POST /teacher/register` to `RequireRole("admin")`. |
| [backend/handlers/pages.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/pages.go) | Updated `Registration` to issue HTTP 301 to `/admin/onboard`; updated `Onboard` to render React template cleanly without disk template fallback. |
| [backend/handlers/onboard_routing_test.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/onboard_routing_test.go) | Added unit tests verifying 200 on Onboard routes, 301 on registration, and 401/403 guards. |
| [frontend/react/src/people.tsx](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/people.tsx) | Removed "Register account" for parents; renamed button to "Onboard" linking to `/admin/onboard` for teachers. |
| [frontend/react/src/portal.tsx](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Updated route dispatch to render `<AccountRegistration />` on `/admin/onboard`; synchronized sidebar active state. |
| [frontend/react/tests/ui-enhancements.test.mjs](file:///home/learn2earnlab/Richsteve-website/frontend/react/tests/ui-enhancements.test.mjs) | Added Phase 31.15 test asserting routing, button labels, and guards. |
| [frontend/static/react/](file:///home/learn2earnlab/Richsteve-website/frontend/static/react/) | Recompiled latest static assets (`index-DDr7wtAa.js`). |

---

## 6. Verification Status

- [x] Canonical Onboard URL `/admin/onboard` functional with zero 404 errors.
- [x] Legacy `/admin/registration` responds with HTTP 301 redirecting to `/admin/onboard`.
- [x] Parents directory page has no manual registration button.
- [x] Teachers directory page displays "Onboard" button linking to `/admin/onboard`.
- [x] Authorization enforced strictly for `admin` role only.
- [x] Public site header has no light/dark theme toggle button.
- [x] All 47 React tests pass.
- [x] All Go backend tests and `go vet` pass with zero regressions.
- [x] Production build generated cleanly.

