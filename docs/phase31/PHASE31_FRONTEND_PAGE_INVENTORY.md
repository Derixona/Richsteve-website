# Phase 31 — Frontend Page & Component Inventory

**Project:** Richsteve Academy (RCCU) School Management System  
**Framework:** React 19 (`19.2.0`), TypeScript (`~5.8.2`), Vite (`7.2.2`)  
**Design Tokens:** Navy `#002045`, Gold `#FED65B`, CSS Custom Properties  
**Test Suite:** 44 Passing Unit & Contract Tests (`tests/*.test.mjs`)  

---

## 1. Complete Route & Component Mapping

| No | Route / URL | Component Name | TSX Filename | Authorized Role | Primary Backend API Dependencies | Functional Status |
| :---: | :--- | :--- | :--- | :--- | :--- | :---: |
| 1 | `/` | `LandingPage` | [`LandingPage.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/LandingPage.tsx) | Public | `/api/notices`, `/api/health` | Fully Functional |
| 2 | `/about` | `AboutPage` | [`AboutPage.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/AboutPage.tsx) | Public | None (Static Content) | Fully Functional |
| 3 | `/academics` | `AcademicsPage` | [`AcademicsPage.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/AcademicsPage.tsx) | Public | `/api/classes` | Fully Functional |
| 4 | `/admissions` | `AdmissionsPage` | [`AdmissionsPage.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/AdmissionsPage.tsx) | Public | `/api/registration-window` | Fully Functional |
| 5 | `/gallery` | `CurvedGallery` | [`CurvedGallery.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/CurvedGallery.tsx) | Public | Static image assets | Fully Functional |
| 6 | `/contact` | `ContactPage` | [`ContactPage.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/ContactPage.tsx) | Public | `/api/feedback` | Fully Functional |
| 7 | `/login` | `LoginPage` | [`LoginPage.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/LoginPage.tsx) | Public | `POST /api/login` | Fully Functional |
| 8 | `/register` | `RegistrationForm` | [`RegistrationForm.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/RegistrationForm.tsx) | Public | `POST /api/register`, `/api/classes` | Fully Functional |
| 9 | `/admin/dashboard` | `AdminDashboard` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Admin | `/api/admin/metrics`, `/api/payments/summary` | Fully Functional |
| 10 | `/admin/students` | `AdminStudents` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Admin, Staff | `/api/students`, `/api/classes` | Fully Functional |
| 11 | `/admin/teachers` | `AdminTeachers` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Admin | `/api/teachers`, `/api/subjects` | Fully Functional |
| 12 | `/admin/parents` | `AdminParents` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Admin, Staff | `/api/parents`, `POST /api/parent/link-child` | Fully Functional |
| 13 | `/admin/payments` | `PaymentAuditModule` | [`PaymentAuditModule.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/PaymentAuditModule.tsx) | Admin | `/api/payments`, `/api/payments/export` | Fully Functional |
| 14 | `/admin/classes` | `AdminClasses` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Admin | `/api/classes`, `/api/subjects` | Fully Functional |
| 15 | `/admin/sessions` | `AdminSessions` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Admin | `/api/academic-sessions` | Fully Functional |
| 16 | `/admin/fees` | `FeeManagement` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Admin | `/api/fee-structures` | Fully Functional |
| 17 | `/admin/class-teacher-assignments` | `ClassTeacherAssignments` | [`AcademicManagement.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/AcademicManagement.tsx) | Admin | `POST /admin/class-teacher-assignment` | Fully Functional |
| 18 | `/admin/noticeboard` | `DigitalNoticeboard` | [`Noticeboard.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/Noticeboard.tsx) | Admin, Staff | `/api/notices` (CRUD) | Fully Functional |
| 19 | `/staff/dashboard` | `StaffDashboard` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Staff | `/api/admin/metrics`, `/api/students` | Fully Functional |
| 20 | `/staff/students` | `StaffStudents` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Staff | `/api/students` | Fully Functional |
| 21 | `/staff/attendance` | `StaffAttendance` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Staff | `/api/attendance/overview` | Fully Functional |
| 22 | `/staff/noticeboard` | `DigitalNoticeboard` | [`Noticeboard.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/Noticeboard.tsx) | Staff | `/api/notices` | Fully Functional |
| 23 | `/teacher/dashboard` | `TeacherDashboard` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Teacher | `/teacher/my-class`, `/teacher/ca/classes` | Fully Functional |
| 24 | `/teacher/my-class` | `ClassTeacherView` | [`AcademicManagement.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/AcademicManagement.tsx) | Teacher (Class Tchr) | `/teacher/my-class` | Fully Functional |
| 25 | `/teacher/continuous-assessment` | `CAManagement` | [`AcademicManagement.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/AcademicManagement.tsx) | Teacher (Subject Tchr) | `/teacher/ca/classes`, `POST /teacher/ca/save` | Fully Functional |
| 26 | `/teacher/scores` | `ScoreEntry` | [`scores.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/scores.tsx) | Teacher | `POST /result/save-batch` | Fully Functional |
| 27 | `/teacher/results/compile` | `ResultCompilation` | [`AcademicManagement.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/AcademicManagement.tsx) | Teacher (Class Tchr) | `POST /result/compile`, `POST /result/publish` | Fully Functional |
| 28 | `/teacher/attendance` | `TeacherAttendance` | [`StudentAttendancePage.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/StudentAttendancePage.tsx) | Teacher (Class Tchr) | `/teacher/attendance/save` | Fully Functional |
| 29 | `/teacher/noticeboard` | `DigitalNoticeboard` | [`Noticeboard.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/Noticeboard.tsx) | Teacher | `/api/notices` | Fully Functional |
| 30 | `/student/dashboard` | `StudentDashboard` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Student | `/student/my-attendance`, `/result/my-results` | Fully Functional |
| 31 | `/student/results` | `StudentResults` | [`results.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/results.tsx) | Student | `/result/my-results` | Fully Functional |
| 32 | `/student/attendance` | `StudentAttendance` | [`StudentAttendancePage.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/StudentAttendancePage.tsx) | Student | `/student/my-attendance` | Fully Functional |
| 33 | `/student/payments` | `StudentPayments` | [`portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx) | Student | `/payment/outstanding`, `/payment/initialize` | Fully Functional |
| 34 | `/student/noticeboard` | `DigitalNoticeboard` | [`Noticeboard.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/Noticeboard.tsx) | Student | `/api/notices` | Fully Functional |
| 35 | `/parent/dashboard` | `ParentDashboard` | [`ParentDashboard.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/ParentDashboard.tsx) | Parent | `/parent/dashboard`, `/parent/children` | Fully Functional |
| 36 | `/parent/child-results` | `ParentChildResults` | [`results.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/results.tsx) | Parent | `/parent/child-results?student_id=X` | Fully Functional |
| 37 | `/parent/child-attendance` | `ChildAttendance` | [`StudentAttendancePage.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/StudentAttendancePage.tsx) | Parent | `/student/my-attendance?child_id=X` | Fully Functional |
| 38 | `/parent/payments` | `ParentPayments` | [`ParentDashboard.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/ParentDashboard.tsx) | Parent | `/payment/initialize` | Fully Functional |
| 39 | `/parent/noticeboard` | `DigitalNoticeboard` | [`Noticeboard.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/Noticeboard.tsx) | Parent | `/api/notices` | Fully Functional |
| 40 | `/change-password` | `FirstTimeLoginModal` | [`FirstTimeLoginModal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/FirstTimeLoginModal.tsx) | Authenticated | `POST /api/change-password` | Fully Functional |

---

## 2. Appearance & Theme Compliance

All 40 functional page views adhere strictly to the **Universal Dashboard Appearance System**:
1. **Light Mode:** Canvas `#f8f9fa`, Card surface `#ffffff`, Border `#e2e8f0`, Typography `#002045` (Navy).
2. **Dark Mode:** Canvas `#0f172a`, Card surface `#1e293b`, Border `#334155`, Accents `#FED65B` (Gold).
3. **Contrast Lock:** Any element or button with background `rgb(254, 214, 91)` retains text color `var(--navy)` (`#002045 !important`) to prevent illegibility.

