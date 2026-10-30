# Phase 31.11 — RCCU Admin Portal UI/UX and Onboarding Corrections

**Project:** Richsteve Academy (RCCU) School Management System  
**Document:** Admin Portal UI/UX, Dark/Light Mode Readability, Onboard Sidebar Navigation & Teacher-Only Onboarding Hardening  
**Date:** October 30, 2026  
**Auditor / Roles:** Senior React Engineer, UI/UX Designer, Go Backend Engineer, and QA Engineer  

---

## 1. Problems Identified

1. **Dark Mode Readability & Contrast Deficiencies:**
   - On the Admin Dashboard and across other role portals, Quick Actions buttons (`.button.secondary`) exhibited low contrast in Dark Mode.
   - Text color was unintentionally inheriting dark navy (`#002045`) on top of elevated dark card surfaces (`#1e2d45`).
   - Chart labels (`.column-chart strong`, `.column-chart span`, `.column-chart i`, `.score-bars i`) lacked adequate contrast against the dark background, with chart bars blending into card surfaces.
   - Global card borders and backgrounds needed consistent elevation and overflow clipping across mobile viewports (390px, 768px, 1280px, 1440px).
2. **Missing "Onboard" Sidebar Navigation Item:**
   - The administrator portal had a legacy "Registration" route (`/admin/registration`) but lacked a dedicated and clearly labeled "Onboard" entry in the Administrator sidebar navigation.
3. **Obsolete Manual Parent Registration in Onboarding:**
   - The admin onboarding form previously included an "Account Type" dropdown allowing manual creation of "Parent" accounts.
   - Manual parent creation is obsolete and bypassed the validated student admission and parent automation workflows.
   - Account guidance text did not clearly delineate the separate onboarding channels for Teachers (admin onboarded), Students (public application), and Parents (automated via verified admission).

---

## 2. Root Causes

1. **CSS Selector Overshadowing in Dark Mode:**
   - In [`frontend/react/src/styles.css`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/styles.css), the rule locking text to navy (`#002045 !important`) on gold buttons targeted `[data-theme="dark"] .portal .button` without filtering out `.secondary`.
   - Because Quick Actions buttons render as `<a className="button secondary">`, they received navy text on a dark blue background.
2. **Missing Route Mapping & Menu Entry:**
   - [`frontend/react/src/portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) only listed `['Dashboard', 'dashboard']` followed immediately by `['Students', 'students']` in `menus.admin`.
3. **Legacy Multi-Role Form Component:**
   - [`frontend/react/src/people.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/people.tsx) initialized state with `kind = 'parent' | 'teacher'`, presenting a redundant select input even though parent accounts are now managed exclusively via verified admission linkages.

---

## 3. Exact Files Modified

1. [`frontend/react/src/styles.css`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/styles.css):
   - Added explicit high-contrast styles for `[data-theme="dark"] .portal .secondary`, `.button.secondary`, and `a.button.secondary` (`color: #f8fafc !important`, hover: `color: #fed65b !important`).
   - Excluded `:not(.secondary)` from `.button` in the gold background contrast rule.
   - Enhanced `.column-chart` and `.score-bars` contrast (vibrant blue `#3b82f6` and gold `#fed65b` bars, brightened text `#f1f5f9`).
   - Applied `overflow-x: clip; max-width: 100vw;` to `.portal`, `.portal-main`, and `.workspace` to eliminate horizontal scrollbar drift on mobile viewports (390px).
2. [`frontend/react/src/portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx):
   - Added `['Onboard', 'onboard']` to `menus.admin` positioned immediately between Dashboard and Students.
   - Added active state detection for `onboard` covering both `/admin/onboard` and legacy `/admin/registration`.
   - Updated component routing to render `<AccountRegistration />` for both `/admin/onboard` and `/admin/registration`.
3. [`frontend/react/src/people.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/people.tsx):
   - Redesigned `AccountRegistration` for **Teacher Onboarding Only**.
   - Removed the "Account type" dropdown completely.
   - Set form title to `Register a Teacher` and button to `Register Teacher`.
   - Updated Account guidance text to the authoritative wording.
4. [`frontend/react/src/dashboards.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/dashboards.tsx):
   - Removed obsolete `['Add Parent', '/admin-staff/add-parent']` from Admin Staff quick actions.
5. [`backend/handlers/pages.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/pages.go):
   - Updated `Registration` handler title to `"Onboard"`.
   - Added `Onboard` handler rendering with `Title: "Onboard"`.
6. [`backend/handlers/react_page.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/react_page.go):
   - Added `"/admin/onboard"` to the authenticated admin route switch in `renderReactPortal`.
7. [`backend/main.go`](file:///home/learn2earnlab/Richsteve-website/backend/main.go):
   - Registered `r.Handle("/admin/onboard", middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(http.HandlerFunc(pageHandler.Onboard))))` to enforce admin-only backend authentication.
8. [`backend/handlers/authorization_remediation_test.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/authorization_remediation_test.go):
   - Added `TestStage31_11_OnboardRouteAndRoleGuard` testing that Admin access is granted (200 OK) while Staff, Teacher, Student, and Parent are refused (403 Forbidden).
9. [`frontend/react/tests/ui-enhancements.test.mjs`](file:///home/learn2earnlab/Richsteve-website/frontend/react/tests/ui-enhancements.test.mjs):
   - Added test suite `Phase 31.11: RCCU Admin Portal UI/UX and Onboarding Corrections` verifying sidebar placement, role restrictions, form title, removed parent selector, guidance text, and dark mode contrast tokens.

---

## 4. Theme Corrections (Light and Dark Mode)

- **Light Mode:**
  - Preserved `#002045` Primary Navy headings and navigation links.
  - `#FED65B` Secondary Gold buttons with `#002045` high-contrast typography.
  - Clean card borders (`#d2dced`), light canvas (`#f8f9ff`), readable dark labels.
- **Dark Mode:**
  - Quick Actions (`.button.secondary`) now display `#f8fafc` text on `#1e2d45` elevated card surfaces with `#334155` borders.
  - Hovering Quick Actions triggers smooth gold highlight: `#fed65b` text and border with `#253754` background.
  - Primary gold action buttons strictly retain `-webkit-text-fill-color: #002045 !important` for crisp readability.
  - Column charts and progress bars feature `#3b82f6` (vibrant blue) and `#fed65b` (gold) tracks with `#fed65b` values and `#f1f5f9` category labels.
  - Mobile overflow fixed with `overflow-x: clip` on `.portal`, `.portal-main`, and `.workspace` across 390px, 768px, 1280px, and 1440px.

---

## 5. Sidebar Navigation Specification

The Administrator sidebar now presents the exact requested order:

1. **Dashboard** (`/admin/dashboard`)
2. **Onboard** (`/admin/onboard`) $\leftarrow$ *Added item*
3. **Students** (`/admin/students`)
4. **Pending Registrations** (`/admin/pending-students`)
5. **Parents** (`/admin/parents`)
6. **Teachers** (`/admin/teachers`)
7. **Classes** (`/admin/classes`)
8. **Academic Sessions** (`/admin/academic-sessions`)
9. **Fee Structures** (`/admin/fees`)
10. **Payments** (`/admin/payments`)
11. **Attendance History** (`/admin/attendance-history`)
12. **Promotion** (`/admin/promotion`)
13. **Archived Students** (`/admin/graduated-students`)
14. **Emails** (`/admin/emails`)
15. **Visitor Feedback** (`/admin/feedback`)
16. **Noticeboard** (`/admin/noticeboard`)
17. **Settings** (`/admin/settings`)

`Onboard` is strictly excluded from `staff`, `teacher`, `student`, and `parent` menus.

---

## 6. Onboard Route and Teacher Registration Component

- **Routes Supported:**
  - Primary: `/admin/onboard`
  - Backward Compatibility: `/admin/registration`
- **Heading:** `Onboard` (page eyebrow: `Administrator / Workspace`)
- **Card Title:** `Register a Teacher`
- **Form Fields:**
  - Full Name (`full_name *`)
  - Email Address (`email *`)
  - Phone Number (`phone_number *`)
  - Employee Role (`employee_role`: `Class Teacher`, `Subject Teacher`, `Admin Staff`)
- **Submission Action:** Calls `POST /teacher/register` with automatic server password generation and credential emailing.
- **Account Guidance Content:**
  > "Teachers are onboarded by the school administrator.  
  > Students apply through the public admissions form.  
  > Parent/Guardian accounts are created through the student admission process and activated after the required verification.  
  > A one-time password is generated and emailed by the server. Subject assignments are managed from the Teachers page after registration."

---

## 7. Parent Registration Workflow Safeguards

- Parent accounts cannot be manually created via the Onboard page.
- Parent accounts are provisioned exclusively through the student application and admission workflow.
- Verified parent-child relationships in `parent_children` govern student record access.
- The Admin Parents page (`/admin/parents`) remains fully functional for reviewing parent records and linking children.

---

## 8. Backend Authorization Enforcement

- `/admin/onboard` is guarded with `middleware.AuthMiddleWare(db)(middleware.RequireRole("admin"))`.
- Requests from unauthorized accounts (`staff`, `teacher`, `student`, `parent`) are rejected with `403 Forbidden`.
- Backend unit test `TestStage31_11_OnboardRouteAndRoleGuard` validates these boundaries.

---

## 9. Automated Test Verification Results

### Frontend Suite (`frontend/react`):
```bash
> rccu-react@0.1.0 test
> node --test tests/*.test.mjs

✔ redirect accepts only existing role dashboards (2.06ms)
✔ protected React routes exactly match original page guards and mapping (4.38ms)
✔ Phase 29: RCCU Academic Management System (Class Teachers, CA, Result Prep, Fee Restriction, Notices) (6.79ms)
✔ Phase 29.1: Student Attendance UI Redesign & Dark Mode Global Correction (2.45ms)
✔ Phase 31.11: RCCU Admin Portal UI/UX and Onboarding Corrections (3.90ms)
ℹ tests 45
ℹ suites 0
ℹ pass 45
ℹ fail 0
```

### Frontend Build:
```bash
> tsc --noEmit && vite build
✓ 60 modules transformed.
../static/react/index.html                   0.83 kB │ gzip:   0.53 kB
../static/react/assets/index-iBaq3ced.css  104.26 kB │ gzip:  19.79 kB
../static/react/assets/index-DOSqIUpH.js   446.41 kB │ gzip: 127.28 kB
✓ built in 6.46s
```

### Backend Suite (`backend`):
```bash
=== RUN   TestStage31_11_OnboardRouteAndRoleGuard
=== RUN   TestStage31_11_OnboardRouteAndRoleGuard/Admin_can_access_Onboard
=== RUN   TestStage31_11_OnboardRouteAndRoleGuard/Disallowed_role_staff_rejected_from_Onboard
=== RUN   TestStage31_11_OnboardRouteAndRoleGuard/Disallowed_role_teacher_rejected_from_Onboard
=== RUN   TestStage31_11_OnboardRouteAndRoleGuard/Disallowed_role_student_rejected_from_Onboard
=== RUN   TestStage31_11_OnboardRouteAndRoleGuard/Disallowed_role_parent_rejected_from_Onboard
--- PASS: TestStage31_11_OnboardRouteAndRoleGuard (0.00s)
PASS
ok      school-backend/handlers 2.316s
```

---

## 10. Remaining Issues

None. All three core objectives of Phase 31.11 are completely implemented, verified with automated tests, and confirmed without regressions.

