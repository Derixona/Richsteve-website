# RCCU FRONTEND PAGE INVENTORY

**Project:** Richsteve Academy (RCCU) School Management System  
**Framework:** React 19 + TypeScript + Vite  
**Asset Destination:** `frontend/static/react/`  
**Date:** October 30, 2026  
**Status:** CURRENT & VERIFIED  

---

## 1. Public Pages (Light Theme, No Theme Toggle)

All public pages display a clean, permanent light design featuring the Richsteve Academy identity (#002045 navy and #FED65B gold accents). As of Phase 31.14, the theme toggle button has been removed from the public navigation header.

| Route Path | Component / Entry | Title | UI Features & Key Modules |
| :--- | :--- | :--- | :--- |
| `/` | `frontend/react/src/main.tsx` (`HomePage`) | Welcome · Richsteve Academy | Hero section, 5-image slideshow, curriculum preview, floating waves, interactive sticky-paper cards, admissions steps, contact card. |
| `/login` | `frontend/react/src/main.tsx` (`LoginPage`) | Login · Richsteve Academy | Split-panel layout with animated slideshow background, credentials form (email/ID + password), remember me, register navigation. |
| `/register` | `frontend/react/src/forms.tsx` (`RegistrationForm`) | Apply Now · Richsteve Academy | Public student application form, mandatory parent/guardian section, class picker, passport photo upload, previous school result upload. |
| `/gallery` | `frontend/react/src/CurvedGallery.tsx` | Gallery · Richsteve Academy | Curved interactive 3D/canvas image gallery with campus life, sporting events, and cultural day photographs. |
| `/feedback` | `frontend/react/src/main.tsx` (`FeedbackPage`) | Feedback · Richsteve Academy | Visitor inquiry and parent feedback submission form with category selector. |

---

## 2. Authenticated Dashboards & Portals (System Synced / Light & Dark Theme)

All authenticated portals render within the responsive `PortalShell` layout (`frontend/react/src/portal.tsx`), featuring a collapsible sidebar, breadcrumbs, user profile avatar, digital noticeboard badge, and an accessible one-click theme switcher.

### 2.1 Administrator Portal (`role = 'admin'`)
- **Canonical Navigation:**
  - Sidebar: **Onboard** (`/admin/onboard`) — Dedicated teacher account onboarding panel.
  - Legacy Route: `/admin/registration` — Permanently redirected (301) to `/admin/onboard`.
  - Teachers Directory: Contains dedicated **Onboard** action button linking to `/admin/onboard`.
  - Parents Directory: Displays multi-child relationships; obsolete "Register account" button removed.

| Route | Page Name | Primary Actions & Modules |
| :--- | :--- | :--- |
| `/admin/dashboard` | Administrator Dashboard | Term metrics, student population chart, fee collection bars, recent registrations table. |
| `/admin/onboard` | Onboard Teacher | Form to provision new teacher credentials, assign employee number, subject, and class. |
| `/admin/students` | Student Directory | Class filters, search by registration number, status toggle (active/inactive), departure modal. |
| `/admin/pending-students` | Pending Applications | Review public registrations, inspect uploaded passports and results, approve or reject. |
| `/admin/parents` | Parent Directory | Multi-child linkage view, verification status, contact details. |
| `/admin/teachers` | Teacher Directory | Staff list, employee numbers, assigned subjects, attendance status, Onboard shortcut. |
| `/admin/classes` | Classes Management | Canonical class population cards, student roster inspection. |
| `/admin/academic-sessions`| Academic Sessions | Manage sessions and terms, activate current term, open/close admission windows. |
| `/admin/fees` | Fee Structures | Configure tuition, development levies, exam fees per class level. |
| `/admin/payments` | Payment Operations | Review settled payments, approve manual transfers, export CSV/ZIP records. |
| `/admin/results` | Result Review & Approval | Review class terminal reports, principal remarks entry, one-click result publication. |
| `/admin/attendance` | Daily Attendance | Review daily clock-in records for teachers and students. |
| `/admin/attendance-history`| Attendance History | Trailing historical attendance records with date-range filters. |
| `/admin/promotion` | Promotion Workbench | Academic progression preview, bulk student promotion to next grade. |
| `/admin/graduated-students`| Alumni Archive | Graduated student records and historical transcript access. |
| `/admin/emails` | Communication Center | Outbox monitoring, automated notification delivery review. |
| `/admin/feedback` | Visitor Feedback | Review inquiries, update status, record internal administrative notes. |
| `/admin/noticeboard` | Digital Noticeboard | Sticky-paper school notices, create, publish, and pin school announcements. |
| `/admin/settings` | System Settings | Appearance preferences, school configuration, backup status. |

---

### 2.2 Admin Staff Portal (`role = 'staff'`)
Limited administrative operations; restricted from teacher onboarding and financial refunds.

| Route | Page Name | Description |
| :--- | :--- | :--- |
| `/admin-staff/dashboard` | Staff Dashboard | Operational metrics, pending registrations, result review queue. |
| `/admin-staff/pending-students`| Application Review | Inspect documents and review applicant submissions. |
| `/admin-staff/result-entry`| Result Review | Review teacher score entries and verify calculations. |
| `/admin-staff/classes` | Class Rosters | View enrolled students by class. |
| `/admin-staff/promotion` | Promotion Review | Assist with progression verification. |
| `/admin-staff/attendance-history`| Attendance Logs | Inspect student and staff attendance history. |
| `/admin-staff/noticeboard` | Digital Noticeboard | View official notices and post staff alerts. |
| `/admin-staff/settings` | Account Settings | Profile settings and password management. |

---

### 2.3 Teacher Portal (`role = 'teacher'`)
Restricted to assigned classes and subjects.

| Route | Page Name | Description |
| :--- | :--- | :--- |
| `/teacher/dashboard` | Teacher Dashboard | Assigned subjects, daily schedule, pending score entry warnings. |
| `/teacher/score-entry` | Score Entry | Enter Continuous Assessment (CA1, CA2) and terminal exam scores. |
| `/teacher/my-class` | Class Teacher Overview | Class teacher roster, student performance metrics. |
| `/teacher/attendance` | Attendance Marking | Daily roll call marking for assigned class. |
| `/teacher/ca` | CA Assessments | Continuous assessment gradebook with official RCCU grade boundaries. |
| `/teacher/ca-review` | Assessment Review | Pre-publication verification of calculated weighted totals. |
| `/teacher/result-prep` | Result Preparation | Teacher remarks, behavioral assessment, psychomotor evaluation. |
| `/teacher/noticeboard` | Staff Noticeboard | Announcements, timetable updates, term calendar. |
| `/teacher/settings` | Teacher Settings | Profile details, password update, appearance settings. |

---

### 2.4 Student Portal (`role = 'student'`)
Strictly isolated to authenticated student's record (`claims.StudentID`).

| Route | Page Name | Description |
| :--- | :--- | :--- |
| `/student/dashboard` | Student Dashboard | Class timetable, term attendance summary, latest notices, fee balance. |
| `/student/result` | Terminal Results | Official terminal result sheet with grades, positions, and teacher remarks. |
| `/student/payment` | Make Payment | Paystack payment integration for school fees. |
| `/student/payment-history`| Payment History | Historical receipts, download official payment receipt. |
| `/student/timetable` | Class Timetable | Weekly class timetable schedule. |
| `/student/noticeboard` | School Noticeboard | Academic announcements, exam schedules, school events. |
| `/student/settings` | Account Settings | Update profile photo, change password, theme preferences. |

---

### 2.5 Parent Portal (`role = 'parent'`)
Multi-child dashboard; strictly restricted to verified children.

| Route | Page Name | Description |
| :--- | :--- | :--- |
| `/parent/dashboard` | Parent Dashboard | Multi-child switcher, children summary cards, outstanding fee alert. |
| `/parent/children` | Linked Children | View verified linked children, class details, academic standing. |
| `/parent/result` | Child Results | View and download verified child terminal result sheets. |
| `/parent/news` | School Updates | Term news, principal letters, academic calendar. |
| `/parent/noticeboard` | Parent Noticeboard | PTA announcements, resumption dates, fee schedules. |

