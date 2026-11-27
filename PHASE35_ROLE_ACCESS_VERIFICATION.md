# Richsteve Academy — Phase 35 Role Access & Portal Verification Report

**Database:** `acceptance_test_db`  
**Evidence:** [phase35_acceptance_results.json](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_acceptance_results.json), [browser_bug_remediation.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/browser_bug_remediation.log), [e2e_existing.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/e2e_existing.log)

---

## 1. Portal Coverage Verified in Chromium

| Portal Role | Routes & Workflows Verified | Screenshots Captured | Status |
| :--- | :--- | :--- | :--- |
| **Administrator (`admin`)** | `/admin/dashboard`, `/admin/students`, `/admin/teachers`, `/admin/parents`, `/admin/classes`, `/admin/academic-sessions`, `/admin/promotion` (+ `/promotion/preview`), `/admin/graduated-students` (+ `/promotion/graduated`), `/admin/fees`, `/admin/payments` (+ CSV export + approve/reject), `/admin/feedback` (+ status/notes update), `/admin/notification-queue`, `/admin/settings`, `/admin/attendance`, `/admin/attendance-history`, `/admin/results`, `/admin/noticeboard` | [admin_dashboard.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_dashboard.png), [admin_students.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_students.png), [admin_payments.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_payments.png), [admin_promotion.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_promotion.png), [admin_feedback.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_feedback.png) | **PASS** |
| **Admin Staff (`staff`)** | `/admin-staff/dashboard`, `/admin-staff/pending-students`, `/admin-staff/add-parent`, `/admin-staff/classes`, `/admin-staff/promotion`, `/admin-staff/graduated-students`, `/admin-staff/attendance-history`, `/admin-staff/noticeboard`, `/admin-staff/settings` | [admin_staff_dashboard.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_staff_dashboard.png) | **PASS** |
| **Teacher (`teacher`)** | `/teacher/dashboard`, `/teacher/score-entry`, `/teacher/attendance` (+ morning record & modification), `/teacher/noticeboard`, `/teacher/settings`, plus `e2e.cjs` My Class, CA entry tabs, publish confirm | [teacher_dashboard.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/teacher_dashboard.png), [teacher_score_entry.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/teacher_score_entry.png) | **PASS** |
| **Student (`student`)** | `/student/dashboard`, `/student/result`, `/student/payment-history`, `/student/timetable`, `/student/attendance` (`/student/my-attendance`), `/student/noticeboard`, `/student/settings`, `/activate` | [student_dashboard_after_onboard.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/student_dashboard_after_onboard.png), [student_published_result.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/student_published_result.png), [student_payment_history.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/student_payment_history.png), [student_timetable.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/student_timetable.png) | **PASS** |
| **Parent (`parent`)** | `/parent/dashboard`, `/parent/children` (multi-child verified), `/parent/result`, `/parent/news`, `/parent/noticeboard`, `/parent/result/child-results` isolation | [parent_dashboard.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/parent_dashboard.png), [parent_multi_child.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/parent_multi_child.png), [parent_result.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/parent_result.png) | **PASS** |

---

## 2. Authorization, CSRF & Session Security Matrix

| Security Control | Negative / Boundary Test | Expected Response | Observed | Status |
| :--- | :--- | :--- | :--- | :--- |
| **Unauthenticated Portal Redirect (`BUG-002`)** | Signed-out GET to portal & sub-pages (`/admin/dashboard`, `/student/payment`, `/teacher/score-entry`, etc.) | `303` redirect to `/login?return_to=...`, `Cache-Control: no-store`, clears invalid cookie | `16/16` pass in `TestBrowserBUG002RegressionSuite` | **PASS** |
| **Unauthenticated API / Mutation Block (`BUG-002`)** | JSON `Accept` or `PUT`/`POST` without auth | `401 {"error":"Unauthorized"}` (no HTML redirect) | `PASS` | **PASS** |
| **Cross-Origin CSRF (`SameOriginWrites`)** | `POST /logout` with `Origin: https://evil.example` | Blocked | `403 Forbidden` | **PASS** |
| **Student Cross-Account Read** | `student1` requests `GET /student/2` or `/static/uploads/avatars/fixture.png` | Blocked | `403 Forbidden` (server logged `denied access`) | **PASS** |
| **Parent Cross-Child Read** | Parent requests `GET /result/child-results?child_id=2` (unlinked) or unlinked avatar | Blocked | `403 Forbidden` | **PASS** |
| **Staff Privilege Escalation** | `staff` calls `GET /api/notification-queue`, `POST /academic/sessions`, `PUT /payment/{id}/update` | Admin-only -> Blocked | `403 Forbidden` on all 3 | **PASS** |
| **Teacher Cross-Class Attendance & Scores** | Teacher writes attendance/scores to unassigned `JSS 1` (`class_id=7`) or `GET /registration/{id}/document` | Blocked | `403 Forbidden` on all | **PASS** |
| **Noticeboard Role Isolation (`NEW-001/002`)** | Student requests `GET /api/notices?status=archived&limit=50` | Sees active student-visible notices only (`total == notices.length`) | Teachers-only & archived excluded | **PASS** |
| **Developer Controls Decommissioned** | Admin calls `GET /admin/gallery` -> `404`; Student calls `POST /api/gallery` -> `403` | Cannot bypass developer control | `404` / `403` | **PASS** |
| **Password Reset Single-Use & Revocation** | `POST /password/reset` with valid token -> `200`, replay -> `400`, old password -> `401`, `/logout` revokes JWT -> `401` on `/student/my-attendance` | Token invalidated on reset and logout | All assertions pass (`SEC-CSRF-RBAC-RESET`) | **PASS** |
