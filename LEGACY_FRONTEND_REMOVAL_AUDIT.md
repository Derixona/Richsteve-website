# Legacy Frontend Removal Audit — Richsteve Academy (RCCU)

**Audit Date:** 28 October 2026  
**Auditor / Role:** Senior React/TypeScript Architect & Go Integration Engineer  
**Objective:** Complete dependency audit to transition Richsteve Academy (RCCU) School Management System to React/TypeScript as its sole user-facing frontend while preserving the Go backend, Neon PostgreSQL database, existing APIs, authentication, permissions, and business logic.

---

## 1. Executive Summary

Richsteve Academy’s user-facing frontend has been completely migrated to React 19, TypeScript 5.9, and Vite 7.2. All 45 application routes (5 public and 40 role-protected across Administrator, Admin Staff, Teacher, Student, and Parent) have full native React implementations verified against the original Figma designs.

This audit documents every file in `frontend/templates`, `frontend/static`, `frontend/react`, and related Go handlers/rendering logic to safely eliminate legacy HTML templates, obsolete CSS, and unneeded JavaScript dependencies without disrupting Go APIs, session authentication, or database operations.

A complete recoverable backup of `frontend/templates` and `frontend/static` has been created prior to any removal actions (`scratch/legacy_frontend_backup.tar.gz` and Git commit reference `ce785e5dc7e462e0ab93ff2fd3a2d656764d85c0`).

---

## 2. Subsystem & Dependency Inspections

### 2.1. Go Page Handlers & Template Rendering
- **Go Handlers (`backend/handlers/pages.go`):**  
  Every page route invokes `PageHandler.render(w, r, files, name, data)`.  
  Inside `render`:
  1. `renderReactPublic(w, r, data)` is executed for public routes (`/`, `/login`, `/register`, `/gallery`, `/feedback`).
  2. Profile data is merged via `h.dashboardProfile(r)` for role dashboards.
  3. `renderReactPortal(w, r, data)` is executed for authenticated portal routes.
  4. Only if neither renderer runs does Go parse and execute files in `frontend/templates/`.
- **React Bootstrap Mechanism (`backend/handlers/react_page.go`):**  
  Go reads `../frontend/static/react/index.html`, replaces the sentinel marker `__RCCU_PAGE_DATA__` with HTML-escaped allowlisted JSON (`public` or `safe` portal payload), sets `Content-Type: text/html; charset=utf-8` and `Cache-Control: no-store`, and writes the response.  
  Go requires **no** Go HTML templates (`html/template`) for React rendering.
- **Go Route Definitions (`backend/main.go`):**  
  45 page GET routes are registered on Gorilla Mux with explicit middleware chains (`RequireRole`, `RequireAnyRole`, `AuthMiddleWare`). These exact routes and URL paths are authoritative and preserved.

### 2.2. Authentication & Session Handling
- **Server Authentication (`backend/handlers/auth.go`, `backend/middleware/auth.go`):**  
  Authentication relies strictly on HTTP-only, SameSite=Lax, Secure session cookies containing a cryptographically signed JWT (`token`).
- **React Authentication Client (`frontend/react/src/api.ts`):**  
  React uses native `fetch` with `credentials: 'same-origin'`. The browser automatically transmits the session cookie with every API call. React does **not** rely on `localStorage` or `sessionStorage` for authorization headers.
- **Legacy Transitional Storage (`frontend/react/src/forms.tsx`):**  
  During the opt-in phase, login stored `token` in `localStorage`/`sessionStorage` solely so that legacy fallback pages (`?ui=legacy`) could read it via `dashboard.js`. In full React cutover, this legacy bridge is no longer necessary.

### 2.3. React Asset Serving & Static Directory Structure
- **Vite Build Output:**  
  Vite outputs to `frontend/static/react/`:
  - `index.html` (the bootstrap shell containing `__RCCU_PAGE_DATA__`)
  - `assets/index-[hash].js` (production JavaScript bundle)
  - `assets/index-[hash].css` (production CSS bundle)
- **Static Mounting in Go (`backend/main.go`):**  
  - `/static/assets/img/` serves `../frontend/static/assets/img/` (logos, default avatars, gallery photos, timetable images).
  - `/static/` serves `../frontend/static/` (which serves `/static/react/assets/` and `/static/assets/design/`).
  - `/static/uploads/{rest:.*}` is guarded by `avatarHandler.ServeAvatar` and `helpers.NoUploadsServed` to protect uploaded avatars.
- **Shared School Images & Design Art:**  
  React directly links to:
  - School logo: `/static/assets/img/Rcculogo.png`
  - Fallback avatar: `/static/assets/img/default-avatar.svg`
  - Proprietor portrait: `/static/assets/img/proprietor.jpg`
  - Timetable sheet: `/static/assets/img/timetable.jpg`
  - Gallery photography: `student_background.jpg`, `student_in_class.jpg`, `sudent_Pratical.jpeg`, `sudent_Pratical3.jpeg`, `sudent_Pratical5.jpeg`
  - Background illustrations: `/static/assets/design/home-reference.png`, `/static/assets/design/login-reference.png`

### 2.4. Legacy JavaScript & CSS Dependencies
- **Legacy Scripts (`frontend/static/js/`, `frontend/static/assets/js/`, `frontend/static/assets/vendor/`):**  
  - `dashboard.js`: Handled legacy DOM manipulation, active sidebar link highlighting, and logout handlers.
  - `notify.js`: Custom DOM notification dialogs replacing browser `alert`/`confirm`.
  - `register.js`: Legacy vanilla JS form submitter and class dropdown loader.
  - `footer-doodles.js`: Canvas animation for legacy footer.
  - `login-scene.js` & `three.module.min.js`: Three.js 3D canvas scene for legacy login screen.  
  *None* of these scripts are imported, loaded, or required by React.
- **Legacy CSS (`frontend/static/assets/css/`):**  
  - `dashboard.css`, `global.css`, `login.css`, `media.css`, `page.css`, `print.css`.  
  *None* of these stylesheets are imported or used by React. React bundles all styling into its own modular stylesheet (`frontend/react/src/styles.css`).

---

## 3. Comprehensive File Classification

Files are classified into the five mandated categories:
1. **Required by React**
2. **Required by Go**
3. **Legacy-only** (Confirmed candidates for elimination)
4. **Shared**
5. **Uncertain** (Preserved; no uncertain files will be removed)

### Category 1: Required by React
| Path | Description |
|---|---|
| `frontend/react/package.json` | React package manifest & dependencies |
| `frontend/react/package-lock.json` | Lockfile for reproducible builds |
| `frontend/react/tsconfig.json` | TypeScript compiler configuration |
| `frontend/react/vite.config.ts` | Vite build & bundling configuration |
| `frontend/react/index.html` | Vite HTML template with `__RCCU_PAGE_DATA__` bootstrap |
| `frontend/react/README.md` | React documentation & development guides |
| `frontend/react/.gitignore` | React build/node_modules ignore rules |
| `frontend/react/src/main.tsx` | React application entry, routing & error boundary |
| `frontend/react/src/types.ts` | Page data interfaces, URL builder & asset helpers |
| `frontend/react/src/api.ts` | Same-origin API request utilities & error parsers |
| `frontend/react/src/components.tsx` | Shared UI components (Layout, Header, Nav, Drawer, Table) |
| `frontend/react/src/forms.tsx` | Login, Public Registration & Visitor Feedback forms |
| `frontend/react/src/portal.tsx` | Five-role authenticated layout, navigation & account setup |
| `frontend/react/src/modal.tsx` | Accessible modal dialog primitives |
| `frontend/react/src/dashboards.tsx` | Role dashboard views (Admin, Staff, Teacher, Student, Parent) |
| `frontend/react/src/scoring.ts` | Official grading logic, score calculations & validation |
| `frontend/react/src/scores.tsx` | Teacher score-entry spreadsheet & batch save |
| `frontend/react/src/results.tsx` | Student & Parent result viewing, term history & print view |
| `frontend/react/src/office.tsx` | Admin & Staff review, class overview & publishing workflows |
| `frontend/react/src/review.tsx` | Academic sessions, terms & class management |
| `frontend/react/src/people.tsx` | Student, Teacher, Parent directories & pending approvals |
| `frontend/react/src/lifecycle.tsx` | Promotion preview/execution, graduation & departures |
| `frontend/react/src/payments.tsx` | Fee structures, student checkout & admin payment reviews |
| `frontend/react/src/messages.tsx` | Broadcast email composer & visitor feedback inbox |
| `frontend/react/src/styles.css` | Complete native design tokens, components & responsive CSS |
| `frontend/react/tests/api.test.mjs` | Node test runner suite for API contracts |
| `frontend/react/tests/scoring.test.mjs` | Unit tests for grading and score boundaries |
| `frontend/react/tests/coverage.test.mjs` | Route and mapping coverage assertion tests |
| `frontend/react/tests/navigation.test.mjs` | URL and link generation tests |
| `frontend/react/tests/format-source.mjs` | Source code formatting verification script |
| `frontend/static/react/assets/*` | Compiled React production JavaScript and CSS bundles |

### Category 2: Required by Go
| Path | Description |
|---|---|
| `backend/main.go` | HTTP server initialization, route table, middleware & shutdown |
| `backend/go.mod` | Go module definition |
| `backend/go.sum` | Go module checksums |
| `backend/handlers/*.go` | API endpoint implementations, auth, business logic |
| `backend/handlers/react_page.go` | React bootstrap injection renderer (`renderReactPublic`/`renderReactPortal`) |
| `backend/middleware/*.go` | Auth, CSRF (SameOriginWrites), rate limiting, security headers |
| `backend/helpers/*.go` | JWT, token, password hashing, roles, static serving helpers |
| `backend/models/*.go` | Data models and entity structs |
| `backend/services/*.go` | Paystack integration, Brevo email service, result compilation |
| `backend/database/*.go` | Database connection pooling and migration runners |
| `backend/sms/*.go` | Background SMS outbox processing worker |
| `backend/email/*.go` | Email formatting and delivery logic |
| `backend/migrations/*.go` | Database schema migrations |
| `frontend/static/react/index.html` | HTML shell read by Go to inject bootstrap JSON on every route |

### Category 3: Legacy-Only (Targeted for Removal)
#### A. Legacy HTML Templates (`frontend/templates/` - 38 files)
- `frontend/templates/dashboard-layout.html`
- `frontend/templates/layout.html`
- `frontend/templates/public/home.html`
- `frontend/templates/public/login.html`
- `frontend/templates/public/register.html`
- `frontend/templates/public/gallery.html`
- `frontend/templates/public/feedback.html`
- `frontend/templates/public/partials/register-fields.html`
- `frontend/templates/admin/academic-sessions.html`
- `frontend/templates/admin/attendance-history.html`
- `frontend/templates/admin/classes.html`
- `frontend/templates/admin/dashboard.html`
- `frontend/templates/admin/emails.html`
- `frontend/templates/admin/feedback.html`
- `frontend/templates/admin/fees.html`
- `frontend/templates/admin/graduated-students.html`
- `frontend/templates/admin/parents.html`
- `frontend/templates/admin/payments.html`
- `frontend/templates/admin/pending-students.html`
- `frontend/templates/admin/promotion.html`
- `frontend/templates/admin/registration.html`
- `frontend/templates/admin/settings.html`
- `frontend/templates/admin/students.html`
- `frontend/templates/admin/teachers.html`
- `frontend/templates/admin-staff/add-parent.html`
- `frontend/templates/admin-staff/dashboard.html`
- `frontend/templates/admin-staff/result-entry.html`
- `frontend/templates/parent/dashboard.html`
- `frontend/templates/parent/news.html`
- `frontend/templates/student/dashboard.html`
- `frontend/templates/student/payment-history.html`
- `frontend/templates/student/payment.html`
- `frontend/templates/student/result.html`
- `frontend/templates/student/settings.html`
- `frontend/templates/student/timetables.html`
- `frontend/templates/teacher/dashboard.html`
- `frontend/templates/teacher/score-entry.html`
- `frontend/templates/teacher/settings.html`

#### B. Legacy CSS Stylesheets (`frontend/static/assets/css/` - 6 files)
- `frontend/static/assets/css/dashboard.css`
- `frontend/static/assets/css/global.css`
- `frontend/static/assets/css/login.css`
- `frontend/static/assets/css/media.css`
- `frontend/static/assets/css/page.css`
- `frontend/static/assets/css/print.css`

#### C. Legacy JavaScript Dependencies (`frontend/static/` - 6 files)
- `frontend/static/js/dashboard.js`
- `frontend/static/js/notify.js`
- `frontend/static/js/register.js`
- `frontend/static/js/footer-doodles.js`
- `frontend/static/assets/js/login-scene.js`
- `frontend/static/assets/vendor/three.module.min.js`

### Category 4: Shared Assets (Retained)
| Path | Reason for Retention |
|---|---|
| `frontend/static/assets/img/Rcculogo.png` | Official school crest; used in React UI, favicon, print headers |
| `frontend/static/assets/img/default-avatar.svg` | Default profile avatar fallback across both React and Go |
| `frontend/static/assets/img/proprietor.jpg` | School proprietor photo; displayed in React Home |
| `frontend/static/assets/img/timetable.jpg` | Official school academic timetable; displayed in Student portal |
| `frontend/static/assets/img/student_background.jpg` | School photo; displayed in React Gallery |
| `frontend/static/assets/img/student_in_class.jpg` | School photo; displayed in React Gallery |
| `frontend/static/assets/img/sudent_Pratical.jpeg` | School photo; displayed in React Gallery |
| `frontend/static/assets/img/sudent_Pratical3.jpeg` | School photo; displayed in React Gallery |
| `frontend/static/assets/img/sudent_Pratical5.jpeg` | School photo; displayed in React Gallery |
| `frontend/static/assets/img/favicon-256x256.png` | Site favicon |
| `frontend/static/assets/img/*.{png,jpg,jpeg,svg}` | Other institutional photo assets preserved per instructions |
| `frontend/static/assets/design/home-reference.png` | Artwork region for React home hero illustration |
| `frontend/static/assets/design/login-reference.png` | Artwork region for React login illustration |
| `frontend/static/uploads/avatars/` | Server-managed user profile uploads directory |
| `frontend/static/.gitignore` | Git repository ignore rules |

### Category 5: Uncertain Files
- **None.** Every file in `frontend/` has been traced to its consumers. All legacy assets in Category 3 have zero imports in React and zero invocations in the React-default Go rendering pipeline.

---

## 4. Cross-Cutting Verification & Safeguards

1. **Go Handler Compatibility:**  
   In Phase 2, `backend/handlers/react_page.go` will be updated so `renderReactPublic` and `renderReactPortal` render React by default across all 45 routes without checking `r.URL.Query().Get("ui") == "react"`.
2. **Go Test Suite Verification:**  
   The Go test suite contains unit tests that tested the legacy HTML template parsing (e.g. `frontend_conventions_test.go`, `template_render_test.go`, `home_page_test.go`). These tests were asserting properties of the legacy Go HTML templates that are now being retired. To ensure `go test ./...` accurately verifies the production application, Go tests will be updated to validate the React bootstrap data and API contracts rather than inspecting dead HTML templates.
3. **URL & Navigation Preservation:**  
   All 45 route URLs remain 100% identical. The requirement to pass `?ui=react` is removed. Clean URLs (`/`, `/login`, `/student/dashboard`, etc.) serve React natively.
4. **Direct Navigation & Refresh:**  
   Because Go Gorilla Mux routes every browser request directly to the appropriate handler, direct URL entry and browser refreshes work out of the box without client-side routing mismatches.
5. **Rollback & Safety:**  
   Backup archive stored at `/home/learn2earnlab/.gemini/antigravity-cli/brain/9d662417-d5a0-4d95-ad15-b2ecfbdc7887/scratch/legacy_frontend_backup.tar.gz`. Git commit reference `ce785e5dc7e462e0ab93ff2fd3a2d656764d85c0` is fully intact.

---

*Phase 1 Audit complete. Ready to proceed to Phase 2 (Make React the Default).*
