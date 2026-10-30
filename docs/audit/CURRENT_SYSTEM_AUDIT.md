# RCCU CURRENT SYSTEM AUDIT REPORT

**Project:** Richsteve Academy (RCCU) School Management System  
**Date:** October 30, 2026  
**Auditor:** Technical Documentation Architect, Security Auditor, Senior QA Engineer  
**Status:** CURRENT & VERIFIED  

---

## 1. Executive Summary

Richsteve Academy is a modern, unified school management platform and public web portal for Nursery, Primary, and Comprehensive College education (Utonkon, Benue State, Nigeria). The platform architecture comprises:
- **Backend:** Go 1.22+ server using Gorilla Mux, PostgreSQL 18.6 (Neon Serverless), JWT session management, and standard library crypto/security.
- **Frontend:** Single-bundle React 19 + TypeScript SPA built with Vite and served statically with server-side page hydration via `backend/handlers/react_page.go`.
- **Database:** Fully versioned, sequential, transactionally isolated migration ledger (27 migrations in `backend/migrations/`).
- **Branding & Theme:** Primary Navy (`#002045`), Secondary Gold (`#FED65B`), system-synced light/dark mode for authenticated dashboards, and a clean light presentation for the public website.

---

## 2. Architecture & Tech Stack

```mermaid
graph TD
    Client["Client Browser"] -->|HTTP / HTTPS| GoRouter["Go Gorilla Mux Router (backend/main.go)"]
    GoRouter -->|Auth Middleware| Handlers["API & Page Handlers (backend/handlers/)"]
    Handlers -->|Static + SSR Hydration| ReactApp["React 19 Frontend (frontend/react/)"]
    Handlers -->|pgx v5 Connection Pool| NeonDB["Neon PostgreSQL Database (Richsteve_school)"]
    Handlers -->|Transactional Runner| Migrations["backend/migrations/ (001-027)"]
```

| Component | Technology | Version | Location / Entry Point |
| :--- | :--- | :--- | :--- |
| **Backend Server** | Go | 1.22+ | `backend/main.go` |
| **Router** | Gorilla Mux | v1.8.1 | `backend/main.go` |
| **Database Driver** | jackc/pgx/v5 | v5.7.1 | `backend/database/` |
| **Database Cluster** | PostgreSQL on Neon | 18.6 | `Richsteve_school` |
| **Frontend Framework**| React | 19.2.0 | `frontend/react/src/main.tsx` |
| **Frontend Language** | TypeScript | 5.7.3 | `frontend/react/tsconfig.json` |
| **Bundler** | Vite | 7.2.2 | `frontend/react/vite.config.ts` |
| **Production Assets** | Static HTML/JS/CSS | Built | `frontend/static/react/` |

---

## 3. Subsystem Status & Current State

### 3.1 Public Website
- **Pages:** Home (`/`), About (`/#about`), Academics (`/#academics`), Admissions (`/#admissions`), Gallery (`/gallery`), Contact (`/#contact`), Feedback (`/feedback`), Public Registration (`/register`), Login (`/login`).
- **Theme Behavior:** Clean permanent light appearance. Light/dark toggle removed from public header in Phase 31.14.
- **Registration Form:** Real-time client & server validation for mandatory guardian details, optional passport photo upload, and academic result attachment.

### 3.2 Authentication & Sessions
- **Endpoints:** `POST /login`, `POST /token`, `POST /logout`.
- **Credential Storage:** Bcrypt salted password hashes.
- **First-Time Student Login:** Enforces forced password update and profile picture upload via modal before dashboard access is permitted.
- **Session Revocation:** JWT sessions tracked in database table `jwt_sessions`.

### 3.3 Role-Based Portals & Dashboards
1. **Administrator Portal (`/admin/*`):**
   - Access restricted to `role = 'admin'`.
   - Onboard Navigation: Sidebar links to `/admin/onboard`.
   - Legacy `/admin/registration` issues a 301 permanent redirect to `/admin/onboard`.
   - Parent Directory: Displays parent list with multi-child relation counts; obsolete "Register account" button removed.
   - Teachers Directory: Displays teachers with dedicated "Onboard" action button pointing to `/admin/onboard`.
2. **Admin Staff Portal (`/admin-staff/*`):**
   - Access restricted to `role IN ('admin', 'staff')`.
   - Staff cannot register or onboard teachers (`/teacher/register` strictly requires `admin`).
3. **Teacher Portal (`/teacher/*`):**
   - Score entry and continuous assessment strictly restricted to assigned classes and subjects.
4. **Student Portal (`/student/*`):**
   - Terminal results, payment records, timetable, and attendance history isolated to `student_id` from JWT session.
5. **Parent Portal (`/parent/*`):**
   - Multi-child dashboard with student selector.
   - Child access strictly enforced: unverified relationships (`verification_status != 'verified'`) cannot access child data.

### 3.4 Appearance & Theme Engine
- **Dashboards:** Retains one-click sun/moon icon toggle.
- **System Sync:** Listens to `window.matchMedia('(prefers-color-scheme: dark)')`.
- **Persistence:** Saved in `localStorage['rccu-theme-preference']`. Anti-flash script in `index.html` executes before DOM render.
- **Accessibility:** WCAG AA contrast compliance verified in both dark and light modes.

---

## 4. Current Database State & Migration Readiness

- **Current Applied Baseline:** Migration 024 (`024_restore_official_class_list.sql`).
- **Pending Migrations:**
  - `025_parent_guardian_automation.sql` (Parent account automation & guardian fields)
  - `026_student_onboarding_exceptions.sql` (Student onboarding result exceptions)
  - `027_academic_management.sql` (Class teacher assignments, attendance, noticeboard)
- **Startup Protection:** `autoMigrateEnabled()` hardcoded to `false`.
- **Runtime DDL Protection:** Gated via `DISABLE_RUNTIME_SCHEMA_FALLBACK=true`.
- **Point-in-Time Recovery:** Verified WAL LSN `0/2F956A68` at `2026-10-30 12:31:08 UTC`.
- **Backup Restoration:** Tested and verified with 100% data preservation in isolated recovery schema `rccu_isolated_recovery`.

---

## 5. Verification Test Evidence

- **Go Backend Test Suite:** `go test ./...` — **100% PASS** (All packages).
- **Go Vet:** `go vet ./...` — **0 errors, 0 warnings**.
- **Go Build:** `go build .` — **Binary compiled cleanly**.
- **React Tests:** `npm test` — **47 / 47 PASS** (0 failures).
- **React Production Build:** `npm run build` — **Built in 8.64s** (`dist/` / `frontend/static/react/`).

