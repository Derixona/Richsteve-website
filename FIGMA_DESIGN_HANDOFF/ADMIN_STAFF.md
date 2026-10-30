# Admin Staff portal

**Evidence labels:** EXISTING means confirmed in the current working-tree source; PARTIAL means a visible shell, API-only capability or observed mismatch; PROPOSED means design guidance, not implemented functionality. This is a static source review, not a live-service test. Use fictional data only in Figma. Source paths are repository-relative.

Each page specification inherits its shared shell and authorization rules below. Where no page-specific form, table, filter or modal is listed, none was found; global navigation and setup/confirmation dialogs are documented separately.

## Scope and permissions

Admin Staff has nine page URLs and canonical role staff. Its operational pages reuse Admin templates where explicitly mapped below. Staff is not a teacher and cannot write scores. It cannot access /admin/* pages merely because some underlying APIs allow staff. See the permission and API-only notes after these specifications.

## EXISTING — navigation and shared behavior

Dashboard; Add Parent; Pending Registrations; Result Review; Attendance History; Classes; Promotion; Graduated Students; Account Settings; Logout. Do not add the main Admin sidebar to this role.

Source: `frontend/templates/dashboard-layout.html`, `frontend/static/js/dashboard.js`, `backend/middleware/auth.go`. The shared shell has school logo, role-specific sidebar, active link, profile card, mobile hamburger/drawer, skip-to-content link and logout. Account setup uses a password/photo modal when server flags require it; see AUTHENTICATION.md. Page guards return 401/403 JSON before rendering; client scripts also redirect missing stored sessions to login. There is no dedicated designed error page.

## Admin Staff Dashboard

**EXISTING — page and purpose.** Admin Staff operational entry page with limited quick actions.

**Page URLs / authorized role:** `GET /admin-staff/dashboard` — staff.

**Source:** `frontend/templates/admin-staff/dashboard.html`; `PageHandler.AdminStaffDashboard` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Welcome and workflow cards/actions for Add Parent, Result Entry (destination is Result Review), Teacher Attendance (destination is Attendance History). Sidebar also exposes pending registrations, classes, promotion, archived students and account settings.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Add Parent; Result Entry; Teacher Attendance. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Server-rendered view with shared auth errors, sidebar and profile/setup framework. No standalone data-grid loading or search on this page.

**Related backend routes.** GET /admin-staff/dashboard; links /admin-staff/add-parent, /admin-staff/result-entry, /admin-staff/attendance-history.

**PARTIAL — limits and mismatches.** This is a small task-launch page, not an Admin analytics dashboard. Attendance quick action is review-only despite its generic label. No embedded teacher attendance marking control.

**PROPOSED — responsive requirements and UI/UX improvements.** Use a role-specific task dashboard emphasizing pending admissions and result readiness only when backed by data. Rename result/attendance action copy to match destinations; preserve restricted navigation. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Pending Registrations

**EXISTING — page and purpose.** Admission review queue shared by Admin and Admin Staff under their own page URLs.

**Page URLs / authorized role:** `GET /admin-staff/pending-students` — staff.

**Source:** `frontend/templates/admin/pending-students.html`; `PageHandler.PendingStudents` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Pending count, Refresh and application table: Photo, Reg Number, Name, Class, Contact, Session, Actions. Approve and Reject each ask confirmation. Approval issues an emailed one-time password and activates the student; rejection removes only a pending application. Placeholder avatar is used if absent.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** Static table headers: Photo; Reg Number; Name; Class; Contact; Session; Actions. 

**EXISTING — buttons, filters and search.** Source button labels: Refresh. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Loading applications; no registrations waiting; load/action error; Approving/Rejecting states. Pending-only mutation guards prevent acting on already-admitted students. Credential delivery failure blocks approval; conflict asks the reviewer to refresh/check state.

**Related backend routes.** GET /registration/pending; POST /registration/{id}/approve; POST /registration/{id}/reject.

**PARTIAL — limits and mismatches.** No search/filter, bulk approval, reviewer notes or rejection reason input. Do not invent an approval detail page.

**PROPOSED — responsive requirements and UI/UX improvements.** Give both decision actions explicit context, surface email failure without implying admission succeeded, and show a compact application detail drawer as a proposed enhancement. Mobile cards can expose full contact fields without squeezing seven columns. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Add Parent

**EXISTING — page and purpose.** Admin Staff parent creation and initial child linkage.

**Page URLs / authorized role:** `GET /admin-staff/add-parent` — staff.

**Source:** `frontend/templates/admin-staff/add-parent.html`; `PageHandler.AdminStaffAddParent` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Parent name, email, optional phone, child registration number, temporary password and SMS consent; Clear and Save Parent. POST parent registration; existing email can link another child without resetting credentials.

**EXISTING — form controls.** `parentName` (input, text, required); `parentEmail` (input, email, required); `parentPhone` (input, tel); `childRegNumber` (input, text, required); `parentPassword` (input, password, required); `parentSmsConsent` (input, checkbox)

**EXISTING — labels and table columns.** Labels: Parent name; Email address; Phone number; Child registration number; Temporary password; Parent agreed to receive SMS updates. No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Clear; Save Parent. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Name/email/password/child registration number required; child must exist; request or email-delivery feedback. Unlike the Admin parent form, this template has no password minlength attribute, so do not claim matching client validation.

**Related backend routes.** GET /admin-staff/add-parent; POST /parent/register.

**PARTIAL — limits and mismatches.** No staff parent directory, child unlink interface or parent deletion. No student creation form.

**PROPOSED — responsive requirements and UI/UX improvements.** Explain link-existing-parent result separately from new-account creation. Show consent unselected, retain field values on failures, and use a one-column phone layout. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Result Review

**EXISTING — page and purpose.** Class-wide result review and publication workspace shared by Admin and Admin Staff; the filename does not imply mark entry.

**Page URLs / authorized role:** `GET /admin-staff/result-entry` — staff.

**Source:** `frontend/templates/admin-staff/result-entry.html`; `PageHandler.AdminStaffResultEntry` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Session, term and class cascading selectors; class table Student, Reg No, Subjects, Average, Position, Status, Result. View result modal lists Subject, CA/30, Exam/70, Total, Grade and an admin remark textarea. Save remark; Check completion; Publish Results confirmation. Class overview includes not-started, incomplete, complete and published distinctions. Publication becomes visible to students and linked parents.

**EXISTING — form controls.** `resultSession` (select); `resultTerm` (select, disabled); `resultClass` (select, disabled)

**EXISTING — labels and table columns.** Labels: Academic Session; Term; Class. Static table headers: Student; Reg No; Subjects; Average; Position; Status; Result. 

**EXISTING — buttons, filters and search.** Source button labels: Check completion; Publish Results. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** No mapped subjects and no active students are separate blocking states. Missing scores must remain missing rather than zero. Remark max 1000 characters and can be changed after publication. Completion is checked before confirmation and server publication rechecks it transactionally; publishing requires all expected subject entries. Loading/review/publishing/error states and unavailable rank before publication.

**Related backend routes.** GET /result/sessions; GET /result/terms; GET /result/classes; GET /academic/current; GET /result/class-overview; GET /result/student-result; POST /result/admin-remark; GET /result/compile; POST /result/publish.

**PARTIAL — limits and mismatches.** No subject score edit or manual grade override. DELETE /result/{id} is Admin-only API but has no delete button here. No unpublish/reopen UI. Publish request does not send optional notify_sms although backend supports it.

**PROPOSED — responsive requirements and UI/UX improvements.** Use a completion summary and missing-subject drilldown; make class/session/term visible in modal and confirmation. On mobile keep student identity and result action accessible while scrolling academic columns. An explicit SMS choice would be proposed UI only. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Attendance History

**EXISTING — page and purpose.** Read-only teacher attendance audit for Admin and Admin Staff.

**Page URLs / authorized role:** `GET /admin-staff/attendance-history` — staff.

**Source:** `frontend/templates/admin/attendance-history.html`; `PageHandler.TeacherAttendanceHistory` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Teacher dropdown, status All/Present/Absent, From/To dates; Show records; Reset to last 30 days. Present/absent/total counters and table Teacher, Employee No., Date, Status, Marked By, Time. Historical records before audit fields show dashes.

**EXISTING — form controls.** `attendanceTeacher` (select); `attendanceStatus` (select); `attendanceFrom` (input, date); `attendanceTo` (input, date)

**EXISTING — labels and table columns.** Labels: Teacher; Status; From; To. Static table headers: Teacher; Employee No.; Date; Status; Marked By; Time. 

**EXISTING — buttons, filters and search.** Source button labels: Show records; Reset to last 30 days. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Dates use YYYY-MM-DD; start must not exceed end; maximum 366 days; response capped at 5000 rows. Absence is derived only on dates when attendance was recorded for at least one teacher. Loading, empty range and failure states; failed request preserves previous records with an error explanation.

**Related backend routes.** GET /attendance/history?teacher_id=&status=&from=&to=.

**PARTIAL — limits and mismatches.** No edit, export or pupil-attendance controls. No school calendar inferred from weekdays; absent is not the same as unmarked on an unrecorded day.

**PROPOSED — responsive requirements and UI/UX improvements.** Explain the derived absence rule near the status filter. Stack filters on mobile, preserve date range and distinguish recorded presence from inferred absence using words plus icons. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Class Management

**EXISTING — page and purpose.** Read-only official class list and active student roster for Admin and Admin Staff.

**Page URLs / authorized role:** `GET /admin-staff/classes` — staff.

**Source:** `frontend/templates/admin/classes.html`; `PageHandler.ClassManagement` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Class tiles show class name and active-student count. Selecting a tile loads roster columns Reg Number, Name, Gender, Class, Status, Results Published. Back to classes returns to tiles.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** Static table headers: Reg Number; Name; Gender; Class; Status; Results Published. 

**EXISTING — buttons, filters and search.** Source button labels: Back to classes. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Loading students, no active students in selected class and load-error feedback. Official classes are database-backed; no classroom arms are shown as an editable model.

**Related backend routes.** GET /classes; GET /classes/{id}/students.

**PARTIAL — limits and mismatches.** No create/edit/delete class, subject-catalog editor or class-subject mapping UI. Existing migrations/models supply those structures.

**PROPOSED — responsive requirements and UI/UX improvements.** Use consistent ordered class tiles and a persistent selected-class heading; do not imply that a tile is editable. Mobile roster needs contained horizontal scrolling and clear Back navigation. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Promotion

**EXISTING — page and purpose.** Admin and Admin Staff class progression and graduation workflow.

**Page URLs / authorized role:** `GET /admin-staff/promotion` — staff.

**Source:** `frontend/templates/admin/promotion.html`; `PageHandler.Promotion` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Choose class tile; preview current and next class; table selection checkbox, Reg Number, Name, Current Class. Select all or individual students; Back; Confirm; submit promote or graduate depending on preview. SS 3 preview uses graduation; other classes follow the fixed progression.

**EXISTING — form controls.** `selectAllStudents` (input, checkbox)

**EXISTING — labels and table columns.** Static table headers: Reg Number; Name; Current Class. 

**EXISTING — buttons, filters and search.** Source button labels: Back; Confirm. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** No active students; requires selected student IDs and valid academic session, defaulting to active. Completion reports counts and skipped students. Do not hide partial success or imply every selected record changed.

**Related backend routes.** GET /classes; GET /promotion/preview?class_id=; POST /promotion/promote; POST /promotion/graduate.

**PARTIAL — limits and mismatches.** No configurable promotion criteria or automatic score-based promotion. Graduation endpoint itself is broader than the UI preview and does not enforce SS 3; preserve current UI but flag this backend/UI rule difference. No undo workflow.

**PROPOSED — responsive requirements and UI/UX improvements.** Use a review step naming source class, destination and count before mutation. Keep select-all state obvious and mobile actions reachable. Separate graduation wording and imagery from ordinary promotion. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Archived Students

**EXISTING — page and purpose.** Archived students and preserved academic history for Admin and Admin Staff; navigation says Graduated Students but body says Archived Students.

**Page URLs / authorized role:** `GET /admin-staff/graduated-students` — staff.

**Source:** `frontend/templates/admin/graduated-students.html`; `PageHandler.GraduatedStudents` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Search name or registration number; record-type selector Graduated, Transferred/left, All archived. Table Reg Number, Name, Gender, Last Class, Status, Session, Date, Actions. View history modal contains student identity, parent/guardian table, registration/progression timeline and published-results table.

**EXISTING — form controls.** `graduateSearch` (input, text); `statusFilter` (select)

**EXISTING — labels and table columns.** Static table headers: Reg Number; Name; Gender; Last Class; Status; Session; Date; Actions. 

**EXISTING — buttons, filters and search.** Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Loading records, no archived students, no parent link, no progression history and no published results; fetch failures. Different dates/reasons for graduates and departures. No fabricated historical entries.

**Related backend routes.** GET /promotion/graduated?status=&q=; GET /promotion/history?student_id=.

**PARTIAL — limits and mismatches.** Session column displays departure reason for non-graduates; clarify in redesign. No reactivate/re-enroll workflow or editable archived record. Student removal can be archived as inactive without complete departure metadata.

**PROPOSED — responsive requirements and UI/UX improvements.** Rename navigation to Archived Students as a proposed copy change, with Graduation/Departure tabs or explicit row labels. Mobile history drawer should stack profile, guardians, timeline and result table without clipping. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Admin Staff Settings

**EXISTING — page and purpose.** Avatar and password settings shared by configured main Admin and configured Admin Staff.

**Page URLs / authorized role:** `GET /admin-staff/settings` — staff.

**Source:** `frontend/templates/admin/settings.html`; `PageHandler.AdminSettings` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Current profile preview, choose avatar and upload; current/new/confirm password and update action. Sidebar preview updates on successful upload. These use dedicated administrator endpoints rather than generic /change-password.

**EXISTING — form controls.** `adminAvatarFile` (input, file, accept=image/jpeg,image/png,image/gif); `currentPassword` (input, password, required); `newPassword` (input, password, required); `confirmPassword` (input, password, required)

**EXISTING — labels and table columns.** Labels: Choose new avatar; Current password; New password; Confirm new password. No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Upload Avatar; Update Password. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Current password required and verified; new password at least 6 characters, confirmation must match; supported avatar JPEG/PNG/GIF and maximum 5 MB. Upload/save feedback, invalid image/current password and missing account configuration errors.

**Related backend routes.** GET /admin/profile; POST /admin/avatar; PUT /admin/password.

**PARTIAL — limits and mismatches.** The page is role-routed for all staff, but currentAdminAccount accepts only user IDs admin/admin_staff. Numeric-ID staff originating in teachers cannot use these settings. No name/email edit or account-management screen.

**PROPOSED — responsive requirements and UI/UX improvements.** Use two simple settings cards with explicit labels and independent submission states; stack on mobile. Display a clear unsupported-account message until the numeric-ID staff flow is implemented. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## EXISTING — differences from main Admin

Shared pages above are accessible at /admin-staff/* only. This is not an unrestricted Admin role. The main Admin’s configuration, directories, feedback, payments and email pages remain Admin-only even where an API allows staff.

| API capability allowed to staff | Current interface coverage |
|---|---|
| Teacher registration; teacher/student/parent listing and detail | No staff directory or teacher registration page |
| Parent register and link/unlink child | Add Parent supports initial/existing-email linkage; no staff relationship manager |
| Teacher attendance marking | API allows it; staff sidebar only offers read-only history |
| Read teacher assignments | No staff assignment-management modal; write/remove forbidden |
| Read sessions and fees | Used where needed; no staff configuration page or write permission |
| Payment list and verification | APIs exist; no staff payment page; detail route and approval mutation not allowed |
| Individual email send | API exists; no staff composer page |
| Student departure | API exists; no staff student directory from which to launch departure modal |

Staff must not see controls for student removal, teacher/parent deletion, result deletion, assignment changes, session/term/admission-window changes, fee creation/deletion, payment decisions or visitor feedback. It must not see score inputs: only assigned teachers write scores.

PARTIAL: Two account origins map to staff. The configured admin_staff account is supported by administrator settings; a teacher-table account with employee_role Admin Staff has a numeric user ID and is rejected by those settings handlers. The route may render while profile upload/password actions fail. Proposed design should show a truthful unsupported-state explanation until engineering unifies this account handling. Do not solve it by routing staff to teacher-only endpoints.

Sources: `backend/main.go`, `backend/handlers/auth.go`, `backend/handlers/admin_settings.go`, `backend/handlers/authz.go` and `frontend/templates/dashboard-layout.html`.

## PROPOSED — staff-specific prototype priorities

Prototype Add Parent → existing/new parent outcome; Pending Registrations → approve/reject; Result Review → missing subject → complete → publish; Attendance History → date filter → empty/error; Promotion → preview → partial success → archive. Use the same shared component variants as Admin, with restricted actions absent rather than merely decorative disabled buttons. Preserve a narrow, predictable task menu.

