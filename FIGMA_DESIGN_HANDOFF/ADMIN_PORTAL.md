# Admin portal

**Evidence labels:** EXISTING means confirmed in the current working-tree source; PARTIAL means a visible shell, API-only capability or observed mismatch; PROPOSED means design guidance, not implemented functionality. This is a static source review, not a live-service test. Use fictional data only in Figma. Source paths are repository-relative.

Each page specification inherits its shared shell and authorization rules below. Where no page-specific form, table, filter or modal is listed, none was found; global navigation and setup/confirmation dialogs are documented separately.

## Scope and permissions

Main Admin has 18 page URLs. It owns policy/configuration, staff assignments, financial approval and confidential feedback. It can also carry out intake and result-review workflows. Admin cannot enter subject scores: teacher-only endpoints enforce that boundary even for the highest office role. The role guard does not grant Admin access to other-role page URLs.

## EXISTING — navigation and shared behavior

Dashboard; Registration; Students; Pending Registrations; Parents; Teachers; Classes; Academic Sessions; Fee Structures; Payments; Result Review; Attendance History; Promotion; Graduated Students; Emails; Visitor Feedback; Settings; Logout. /admin/attendance is a direct alias without a separate sidebar item.

Source: `frontend/templates/dashboard-layout.html`, `frontend/static/js/dashboard.js`, `backend/middleware/auth.go`. The shared shell has school logo, role-specific sidebar, active link, profile card, mobile hamburger/drawer, skip-to-content link and logout. Account setup uses a password/photo modal when server flags require it; see AUTHENTICATION.md. Page guards return 401/403 JSON before rendering; client scripts also redirect missing stored sessions to login. There is no dedicated designed error page.

## Dashboard Overview

**EXISTING — page and purpose.** Main administrator overview of enrollment, fee collection, pending work and teacher attendance.

**Page URLs / authorized role:** `GET /admin/dashboard` — admin.

**Source:** `frontend/templates/admin/dashboard.html`; `PageHandler.AdminDashboard` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Current session/term and date/time; counts for active students, teachers present, registrations in the last seven days, verified payments awaiting approval, teachers, parents and total approved money. Quick actions link pending registrations, payments, result review, teachers, email and fees. Twelve-month collection chart, fee status/receipt summaries, needs-attention links, active students by class, teacher attendance switches and five recent registrations.

**EXISTING — form controls.** Attendance checkbox (one per teacher)

**EXISTING — labels and table columns.** Static table headers: Month; Amount received; class name (dynamic row header); Reg Number; Student Name; Class; Registered. 

**EXISTING — buttons, filters and search.** Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Charts include no-data/unavailable states and accessible tabular data. Missing teacher/recent student lists render empty copy. Attendance PUT toggles a teacher and reports failures. Core page query failure uses the generic page error; do not replace a failed query with fictional metrics.

**Related backend routes.** GET /admin/dashboard; PUT /teacher/{id}/attendance; navigation to /admin/payments, /admin/results, /admin/teachers, /admin/fees, /admin/emails and /admin/pending-students.

**PARTIAL — limits and mismatches.** Charts are source-backed CSS/HTML visualizations, not an analytics builder. Teacher attendance uses employee records, not pupil attendance. The attendance list still displays the legacy subject label while assignment counts elsewhere use teacher_assignments.

**PROPOSED — responsive requirements and UI/UX improvements.** Prioritize pending admissions and payment approvals, then trends. Label time windows and monetary scope. On narrow widths stack cards/charts and retain readable chart tables; make attendance switches easy to target. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Parents

**EXISTING — page and purpose.** Admin parent directory and parent-child relationship management.

**Page URLs / authorized role:** `GET /admin/parents` — admin.

**Source:** `frontend/templates/admin/parents.html`; `PageHandler.AdminParents` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Search parent name/email; Add Parent goes to registration category=parent. Table Name, Email, Phone, Children, Actions. View modal loads parent plus all linked children (Child, Reg No, Class, Session). Add Child modal chooses among students not already linked. Delete asks confirmation and removes the parent relationship/account, not student records.

**EXISTING — form controls.** `parentSearch` (input, text)

**EXISTING — labels and table columns.** Static table headers: Name; Email; Phone; Children; Actions. 

**EXISTING — buttons, filters and search.** Source button labels: View; Add Child; Delete. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** No parents found; no linked children; loading details and saving buttons; duplicate link conflict and missing parent/student errors. Add-child request reloads relationships/count after success.

**Related backend routes.** GET /parent/{id}; GET /parent/{id}/children; GET /student/all; POST /parent/link-child; DELETE /parent/{id}.

**PARTIAL — limits and mismatches.** Unlink-child API exists but no visible unlink control in this template. No parent self-link workflow or parent editing page.

**PROPOSED — responsive requirements and UI/UX improvements.** Keep parent identity stable across multiple children; searchable child picker is proposed for large rosters. Use a responsive detail drawer with a clear delete consequence. Distinguish delete parent from unlink child. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Registration

**EXISTING — page and purpose.** Office registration of teacher or parent accounts; excludes direct student creation.

**Page URLs / authorized role:** `GET /admin/registration` — admin.

**Source:** `frontend/templates/admin/registration.html`; `PageHandler.Registration` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Category Teacher/Parent controls conditional fields. Common full name, email and phone. Teacher employee role choices Class Teacher, Subject Teacher, Admin Staff; password input hidden for teachers because the server generates a temporary password. Parent needs child registration number and temporary password, with optional SMS consent. Clear form/Register; query category=parent preselects parent. Success resets the form.

**EXISTING — form controls.** `category` (select, required); `full_name` (input, text, required); `email` (input, email, required); `phone_number` (input, tel, required); `employee_role` (select); `child_reg_number` (input, text); `sms_consent` (input, checkbox); `password` (input, password, minlength=6, required)

**EXISTING — labels and table columns.** Labels: Registration Category *; Full name *; Email address *; Phone number *; Employee role; Child registration number *; Parent agreed to receive SMS updates; Temporary password *. No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Clear form; Register. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Required-field checks and missing child reference messages; duplicate teacher email and unknown child rejected. Teacher credentials are generated and emailed. Parent registration with an existing email links the child without replacing that parent’s credentials. Delivery failures can be reported separately from persisted account creation.

**Related backend routes.** GET /admin/registration; POST /teacher/register; POST /parent/register.

**PARTIAL — limits and mismatches.** Teacher-table employees labelled Admin Staff authenticate as staff, but shared staff settings only accepts the configured admin_staff identity. This account-type mismatch needs implementation work before a redesign can promise working settings to every staff account.

**PROPOSED — responsive requirements and UI/UX improvements.** Use a two-option category switch and clearly separated conditional sections. Explain generated teacher credentials versus parent temporary password. Preserve same-email parent linking behavior and show created versus linked outcomes. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Students

**EXISTING — page and purpose.** Admin active-student directory and lifecycle actions.

**Page URLs / authorized role:** `GET /admin/students` — admin.

**Source:** `frontend/templates/admin/students.html`; `PageHandler.Students` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Search name/email/registration number and filter class; Export CSV; View record modal with student identity and linked guardian details; Record departure modal with reason/date/note; Remove confirmation. Table columns: Reg Number, Name, Class, Gender, Phone, Status, Actions. Departure reasons transfer, withdrawal, relocation, other; other requires explanation. Successful actions remove the row from the active roll.

**EXISTING — form controls.** `studentSearch` (input, text); `classFilter` (select)

**EXISTING — labels and table columns.** Static table headers: Reg Number; Name; Class; Gender; Phone; Status; Actions. 

**EXISTING — buttons, filters and search.** Source button labels: Export CSV; View; Record departure; Remove. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** No student records found; button loading while details/actions run; request failure toast. Departure requires valid student, reason and date; graduation cannot be overwritten by departure. Remove soft-deactivates student and preserves payment/results rather than deleting academic history.

**Related backend routes.** GET /student/{id}; DELETE /student/{id}; GET /promotion/departure-reasons; POST /promotion/departure; GET /admin/students.

**PARTIAL — limits and mismatches.** No office edit-student form; PUT /student/{id} is student self-profile update. Staff has student-list APIs but no staff student-directory page or departure control in its navigation.

**PROPOSED — responsive requirements and UI/UX improvements.** Use an identity column, clear lifecycle badges and a separate destructive menu. Keep search/filter context when opening details; mobile detail drawer and horizontally scrollable roster. Separate Remove from Record departure with precise explanatory copy. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Pending Registrations

**EXISTING — page and purpose.** Admission review queue shared by Admin and Admin Staff under their own page URLs.

**Page URLs / authorized role:** `GET /admin/pending-students` — admin.

**Source:** `frontend/templates/admin/pending-students.html`; `PageHandler.PendingStudents` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Pending count, Refresh and application table: Photo, Reg Number, Name, Class, Contact, Session, Actions. Approve and Reject each ask confirmation. Approval issues an emailed one-time password and activates the student; rejection removes only a pending application. Placeholder avatar is used if absent.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** Static table headers: Photo; Reg Number; Name; Class; Contact; Session; Actions. 

**EXISTING — buttons, filters and search.** Source button labels: Refresh. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Loading applications; no registrations waiting; load/action error; Approving/Rejecting states. Pending-only mutation guards prevent acting on already-admitted students. Credential delivery failure blocks approval; conflict asks the reviewer to refresh/check state.

**Related backend routes.** GET /registration/pending; POST /registration/{id}/approve; POST /registration/{id}/reject.

**PARTIAL — limits and mismatches.** No search/filter, bulk approval, reviewer notes or rejection reason input. Do not invent an approval detail page.

**PROPOSED — responsive requirements and UI/UX improvements.** Give both decision actions explicit context, surface email failure without implying admission succeeded, and show a compact application detail drawer as a proposed enhancement. Mobile cards can expose full contact fields without squeezing seven columns. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Teachers and Attendance (shared view)

**EXISTING — page and purpose.** Admin teacher directory, current attendance and teaching-assignment controls; /admin/attendance renders this same template.

**Page URLs / authorized role:** `GET /admin/teachers`, `GET /admin/attendance` — admin.

**Source:** `frontend/templates/admin/teachers.html`; `PageHandler.Teachers`, `PageHandler.Attendance` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Search teacher or subject; teacher cards/rows with avatar, identity, subject label and attendance checkbox. View opens staff-record modal. Subjects opens assignment list plus Class and Subject dropdowns, Add assignment and Remove. Delete confirms removal. Class subjects are filtered before assignment creation.

**EXISTING — form controls.** `teacherSearch` (input, search); Attendance checkbox (one per teacher)

**EXISTING — labels and table columns.** No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: View; Subjects; Delete. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** No teachers; no subjects assigned means no score-entry permission; loading subject options; invalid/missing assignment and forbidden errors. Teacher deletion may return conflict if referenced records prevent it. Assignment and attendance actions retain local feedback.

**Related backend routes.** GET /teacher/{id}; DELETE /teacher/{id}; PUT /teacher/{id}/attendance; GET /result/classes; GET /result/subjects-for-class; GET/POST /teacher/{id}/assignments; DELETE /teacher/assignments/{assignmentID}.

**PARTIAL — limits and mismatches.** Attendance alias is not a distinct register design and has no own sidebar link. Subject text is legacy data; assignment list is the authority for score permissions. Staff can read assignments via API but cannot grant/remove them.

**PROPOSED — responsive requirements and UI/UX improvements.** Highlight assigned class/subject pairs over the legacy subject string. Put attendance and assignment controls in clear separate groups; fit assignment modal to mobile with scrollable content and fixed action area. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Send Emails

**EXISTING — page and purpose.** Admin communication composer for individual or group email recipients.

**Page URLs / authorized role:** `GET /admin/emails` — admin.

**Source:** `frontend/templates/admin/emails.html`; `PageHandler.Emails` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Audience Students/Parents/Teachers/Individual, direct recipient email, subject, message with 2000-character counter; Clear draft; Prepare message. JavaScript resolves group recipients through directory APIs and sends one POST /email/send per address sequentially; final UI reports sent and failed counts.

**EXISTING — form controls.** `recipientType` (select, required); `recipientEmail` (input, email); `emailSubject` (input, text, required); `emailMessage` (textarea, maxlength=2000, required)

**EXISTING — labels and table columns.** Labels: Audience *; Recipient email; Subject *; Message *. No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Clear draft; Prepare message. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Required audience/subject/message; individual needs recipient; no recipients found; sending state; per-recipient failures counted. Server validates destination address, subject/body and provider outcome.

**Related backend routes.** GET /student/all; GET /parent/all; GET /teacher/all; POST /email/send.

**PARTIAL — limits and mismatches.** Sidecard claims the page only prepares a message, but executable JavaScript actually sends email. Treat this as contradictory copy requiring correction, not a missing send feature. No saved drafts, queue UI, bulk endpoint or delivery receipts. Some recipient lookup/network failures occur before the send try/catch.

**PROPOSED — responsive requirements and UI/UX improvements.** Propose explicit Send wording and a review confirmation with recipient count; avoid suggesting a draft was saved. Show progress and partial delivery truthfully. Stack composer and support panel on phones. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Payments

**EXISTING — page and purpose.** Admin review of gateway-verified payments and school approval.

**Page URLs / authorized role:** `GET /admin/payments` — admin.

**Source:** `frontend/templates/admin/payments.html`; `PageHandler.Payments` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Table Student Name, Reg Number, Class, Amount, Method, Date, Paystack, School approval, Action. Approve/Reject on eligible rows; successful decisions update the row in place. Gateway status and school approval remain separate.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** Static table headers: Student Name; Reg Number; Class; Amount; Method; Date; Paystack; School approval; Action. 

**EXISTING — buttons, filters and search.** Source button labels: Approve; Reject. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** No payments found; approving/rejecting button states; backend permits school approval only after successful gateway verification. Authorization and record-not-found errors. Only successful AND approved payments count toward settled fees and totals; rejection is a school decision and is not a gateway refund.

**Related backend routes.** GET /admin/payments; PUT /payment/{id}/update.

**PARTIAL — limits and mismatches.** No refund, manual payment recording, reconciliation dashboard, search, pagination or export controls here. Staff cannot approve despite payment-list API access.

**PROPOSED — responsive requirements and UI/UX improvements.** Use separate status columns/badges with a concise review summary and confirmation. Proposed filters for gateway/approval/class and an identity-preserving mobile row expansion. Never label unapproved gateway success Paid. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Attendance History

**EXISTING — page and purpose.** Read-only teacher attendance audit for Admin and Admin Staff.

**Page URLs / authorized role:** `GET /admin/attendance-history` — admin.

**Source:** `frontend/templates/admin/attendance-history.html`; `PageHandler.TeacherAttendanceHistory` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Teacher dropdown, status All/Present/Absent, From/To dates; Show records; Reset to last 30 days. Present/absent/total counters and table Teacher, Employee No., Date, Status, Marked By, Time. Historical records before audit fields show dashes.

**EXISTING — form controls.** `attendanceTeacher` (select); `attendanceStatus` (select); `attendanceFrom` (input, date); `attendanceTo` (input, date)

**EXISTING — labels and table columns.** Labels: Teacher; Status; From; To. Static table headers: Teacher; Employee No.; Date; Status; Marked By; Time. 

**EXISTING — buttons, filters and search.** Source button labels: Show records; Reset to last 30 days. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Dates use YYYY-MM-DD; start must not exceed end; maximum 366 days; response capped at 5000 rows. Absence is derived only on dates when attendance was recorded for at least one teacher. Loading, empty range and failure states; failed request preserves previous records with an error explanation.

**Related backend routes.** GET /attendance/history?teacher_id=&status=&from=&to=.

**PARTIAL — limits and mismatches.** No edit, export or pupil-attendance controls. No school calendar inferred from weekdays; absent is not the same as unmarked on an unrecorded day.

**PROPOSED — responsive requirements and UI/UX improvements.** Explain the derived absence rule near the status filter. Stack filters on mobile, preserve date range and distinguish recorded presence from inferred absence using words plus icons. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Result Review

**EXISTING — page and purpose.** Class-wide result review and publication workspace shared by Admin and Admin Staff; the filename does not imply mark entry.

**Page URLs / authorized role:** `GET /admin/results` — admin.

**Source:** `frontend/templates/admin-staff/result-entry.html`; `PageHandler.Results` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Session, term and class cascading selectors; class table Student, Reg No, Subjects, Average, Position, Status, Result. View result modal lists Subject, CA/30, Exam/70, Total, Grade and an admin remark textarea. Save remark; Check completion; Publish Results confirmation. Class overview includes not-started, incomplete, complete and published distinctions. Publication becomes visible to students and linked parents.

**EXISTING — form controls.** `resultSession` (select); `resultTerm` (select, disabled); `resultClass` (select, disabled)

**EXISTING — labels and table columns.** Labels: Academic Session; Term; Class. Static table headers: Student; Reg No; Subjects; Average; Position; Status; Result. 

**EXISTING — buttons, filters and search.** Source button labels: Check completion; Publish Results. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** No mapped subjects and no active students are separate blocking states. Missing scores must remain missing rather than zero. Remark max 1000 characters and can be changed after publication. Completion is checked before confirmation and server publication rechecks it transactionally; publishing requires all expected subject entries. Loading/review/publishing/error states and unavailable rank before publication.

**Related backend routes.** GET /result/sessions; GET /result/terms; GET /result/classes; GET /academic/current; GET /result/class-overview; GET /result/student-result; POST /result/admin-remark; GET /result/compile; POST /result/publish.

**PARTIAL — limits and mismatches.** No subject score edit or manual grade override. DELETE /result/{id} is Admin-only API but has no delete button here. No unpublish/reopen UI. Publish request does not send optional notify_sms although backend supports it.

**PROPOSED — responsive requirements and UI/UX improvements.** Use a completion summary and missing-subject drilldown; make class/session/term visible in modal and confirmation. On mobile keep student identity and result action accessible while scrolling academic columns. An explicit SMS choice would be proposed UI only. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Class Management

**EXISTING — page and purpose.** Read-only official class list and active student roster for Admin and Admin Staff.

**Page URLs / authorized role:** `GET /admin/classes` — admin.

**Source:** `frontend/templates/admin/classes.html`; `PageHandler.ClassManagement` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Class tiles show class name and active-student count. Selecting a tile loads roster columns Reg Number, Name, Gender, Class, Status, Results Published. Back to classes returns to tiles.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** Static table headers: Reg Number; Name; Gender; Class; Status; Results Published. 

**EXISTING — buttons, filters and search.** Source button labels: Back to classes. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Loading students, no active students in selected class and load-error feedback. Official classes are database-backed; no classroom arms are shown as an editable model.

**Related backend routes.** GET /classes; GET /classes/{id}/students.

**PARTIAL — limits and mismatches.** No create/edit/delete class, subject-catalog editor or class-subject mapping UI. Existing migrations/models supply those structures.

**PROPOSED — responsive requirements and UI/UX improvements.** Use consistent ordered class tiles and a persistent selected-class heading; do not imply that a tile is editable. Mobile roster needs contained horizontal scrolling and clear Back navigation. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Academic Sessions

**EXISTING — page and purpose.** Admin-only academic context and public-admission window management.

**Page URLs / authorized role:** `GET /admin/academic-sessions` — admin.

**Source:** `frontend/templates/admin/academic-sessions.html`; `PageHandler.AcademicSessions` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Create session name; session cards display status, admission status and terms. Make current session; Make active term; Add term using a text input. Open/Close registration affects active session intake independently of academic status. Missing official classes produces an unavailable explanation.

**EXISTING — form controls.** `newSessionName` (input, text, required)

**EXISTING — labels and table columns.** Labels: Session name (e.g. 2027/2028). No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Create session. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Empty session/term lists, creating/loading/error feedback; name required; duplicate session or term conflict. Registration open must be boolean and requires active session and available classes. Session/term switching must retain server-confirmed outcome.

**Related backend routes.** GET/POST /academic/sessions; PUT /academic/sessions/{id}/activate; PUT /academic/sessions/{id}/registration; POST /academic/sessions/{id}/terms; PUT /academic/terms/{id}/activate.

**PARTIAL — limits and mismatches.** PUT session close endpoint exists but this template exposes no close-session action. Some activation requests do not inspect response.ok before reload, so success feedback is incomplete. Staff may read session APIs but cannot open this page or mutate settings.

**PROPOSED — responsive requirements and UI/UX improvements.** Visually separate academic activation from admissions open/closed. Proposed confirmation explains the new context and effect on application availability. One-column cards on phones; ensure term actions remain attached to their session. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Promotion

**EXISTING — page and purpose.** Admin and Admin Staff class progression and graduation workflow.

**Page URLs / authorized role:** `GET /admin/promotion` — admin.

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

**Page URLs / authorized role:** `GET /admin/graduated-students` — admin.

**Source:** `frontend/templates/admin/graduated-students.html`; `PageHandler.GraduatedStudents` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Search name or registration number; record-type selector Graduated, Transferred/left, All archived. Table Reg Number, Name, Gender, Last Class, Status, Session, Date, Actions. View history modal contains student identity, parent/guardian table, registration/progression timeline and published-results table.

**EXISTING — form controls.** `graduateSearch` (input, text); `statusFilter` (select)

**EXISTING — labels and table columns.** Static table headers: Reg Number; Name; Gender; Last Class; Status; Session; Date; Actions. 

**EXISTING — buttons, filters and search.** Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Loading records, no archived students, no parent link, no progression history and no published results; fetch failures. Different dates/reasons for graduates and departures. No fabricated historical entries.

**Related backend routes.** GET /promotion/graduated?status=&q=; GET /promotion/history?student_id=.

**PARTIAL — limits and mismatches.** Session column displays departure reason for non-graduates; clarify in redesign. No reactivate/re-enroll workflow or editable archived record. Student removal can be archived as inactive without complete departure metadata.

**PROPOSED — responsive requirements and UI/UX improvements.** Rename navigation to Archived Students as a proposed copy change, with Graduation/Departure tabs or explicit row labels. Mobile history drawer should stack profile, guardians, timeline and result table without clipping. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Fee Structures

**EXISTING — page and purpose.** Admin-only fee definitions by academic session, term, class and fee type.

**Page URLs / authorized role:** `GET /admin/fees` — admin.

**Source:** `frontend/templates/admin/fees.html`; `PageHandler.FeeStructures` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Create form with session, dependent term, class, fee type and NGN amount. Add fee; table Session, Term, Class, Fee Type, Amount, Actions; Delete confirmation. Session/class options loaded from APIs.

**EXISTING — form controls.** `feeSession` (select, required); `feeTerm` (select, required); `feeClass` (select, required); `feeType` (input, text, required); `feeAmount` (input, number, min=1, step=0.01, required)

**EXISTING — labels and table columns.** Labels: Academic session; Term; Class; Fee type; Amount (NGN). Static table headers: Session; Term; Class; Fee Type; Amount; Actions. 

**EXISTING — buttons, filters and search.** Source button labels: Add fee. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Required identifiers; positive amount; term must belong to selected session; duplicate fee for class/session/term/type rejected. No fees configured, load failure and submission errors. Amount input min 1, step .01; backend accepts positive amounts.

**Related backend routes.** GET /academic/sessions; GET /classes; GET/POST /fees; DELETE /fees/{id}.

**PARTIAL — limits and mismatches.** No edit fee or fee-discount/installment control. Staff has read-only /fees API but no fee page. API supports session/term/class filtering beyond the visible list controls.

**PROPOSED — responsive requirements and UI/UX improvements.** Keep monetary units and billing scope explicit; prevent confusing creation selectors with list filters. Proposed scoped filters and deletion impact copy. Stack form fields on mobile and keep table scroll contained. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Visitor Feedback

**EXISTING — page and purpose.** Main Admin confidential visitor-feedback queue.

**Page URLs / authorized role:** `GET /admin/feedback` — admin.

**Source:** `frontend/templates/admin/feedback.html`; `PageHandler.AdminFeedback` in `backend/handlers/feedback.go`.

**EXISTING — sections, interactions, actions and dialogs.** Summary metrics, search by name/email/message, status/category/rating filters and Apply; server pagination. Table Date, Name, Type, Rating, Feedback, Status, Actions. View modal reveals full message, sender when supplied, status selector and internal notes; Save changes performs status and notes updates.

**EXISTING — form controls.** `q` (input, search); `status` (select); `category` (select); `rating` (select)

**EXISTING — labels and table columns.** Labels: Search; Status; Type; Rating. Static table headers: Date; Name; Type; Rating; Feedback; Status; Actions. 

**EXISTING — buttons, filters and search.** Source button labels: Apply. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Anonymous and no-rating values remain explicit; no results/empty queue; missing item and validation errors; notes max 4000; states New, Reviewed, Resolved, Archived. New-count sidebar badge is Admin only. Partial save is possible because status and note use separate requests.

**Related backend routes.** GET /admin/feedback?q=&status=&category=&rating=&page=; GET /admin/feedback/{id}; PUT /admin/feedback/{id}/status; PUT /admin/feedback/{id}/notes.

**PARTIAL — limits and mismatches.** No staff visibility, delete control or reply/email action. Archiving retains feedback. Preserve confidentiality even if navigation is redesigned.

**PROPOSED — responsive requirements and UI/UX improvements.** Create distinct unread/reviewed/resolved presentation with readable full text. Keep search criteria on return from details. Mobile filters may collapse into a panel, but the Admin-only boundary stays unchanged. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Admin Settings

**EXISTING — page and purpose.** Avatar and password settings shared by configured main Admin and configured Admin Staff.

**Page URLs / authorized role:** `GET /admin/settings` — admin.

**Source:** `frontend/templates/admin/settings.html`; `PageHandler.AdminSettings` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Current profile preview, choose avatar and upload; current/new/confirm password and update action. Sidebar preview updates on successful upload. These use dedicated administrator endpoints rather than generic /change-password.

**EXISTING — form controls.** `adminAvatarFile` (input, file, accept=image/jpeg,image/png,image/gif); `currentPassword` (input, password, required); `newPassword` (input, password, required); `confirmPassword` (input, password, required)

**EXISTING — labels and table columns.** Labels: Choose new avatar; Current password; New password; Confirm new password. No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Upload Avatar; Update Password. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Current password required and verified; new password at least 6 characters, confirmation must match; supported avatar JPEG/PNG/GIF and maximum 5 MB. Upload/save feedback, invalid image/current password and missing account configuration errors.

**Related backend routes.** GET /admin/profile; POST /admin/avatar; PUT /admin/password.

**PARTIAL — limits and mismatches.** The page is role-routed for all staff, but currentAdminAccount accepts only user IDs admin/admin_staff. Numeric-ID staff originating in teachers cannot use these settings. No name/email edit or account-management screen.

**PROPOSED — responsive requirements and UI/UX improvements.** Use two simple settings cards with explicit labels and independent submission states; stack on mobile. Display a clear unsupported-account message until the numeric-ID staff flow is implemented. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## EXISTING — additional administrative boundaries

Admin can delete an individual result through DELETE /result/{id}; the handler writes deletion audit information. No visible delete action exists in Result Review, and no audit-log viewer or unpublish/reopen interface was found. This capability is API-only, not an extra page. Admin score-write remains forbidden.

Student Remove is a soft roll removal preserving results/payments. Teacher/parent Delete removes those accounts and revokes role-scoped sessions; referenced teacher data may prevent deletion. Visitor feedback is archived rather than deleted. These four actions must not share ambiguous “Delete record” consequence copy.

PUT /academic/sessions/{id}/close and POST /parent/unlink-child have backend implementations but no visible corresponding control in the inspected templates. Class/subject structures exist in schema but there is no generic class CRUD or subject administration page. Read PAGE_INVENTORY.md before introducing a settings submenu.

## PARTIAL — administrative copy/data mismatches

Email composer sends sequential individual messages despite prepare-only sidecard copy. Archived Students navigation still says Graduated Students, and departure rows use the Session cell for a reason. Dashboard teacher subject labels can come from the legacy single-subject field while permission assignments are relational. Academic activation buttons have incomplete response-status feedback. Result publication supports optional notify_sms server-side but the current form does not expose or submit it. These findings justify interface clarity improvements, not new authority for Admin Staff or teachers.

## PROPOSED — administrative interaction priorities

Keep highest-frequency operations visible: pending admissions, payment approvals and result readiness. Separate configuration (sessions/fees/assignments) from daily operations. Preserve modal focus/return position for directories and avoid making destructive actions the primary button. Prototype partial-success promotion, failed credential email, blocked incomplete publication, unsupported result deletion UI, and payment rejection without implying a refund. Use source-backed charts only; no invented attendance rates, financial forecasts or satisfaction scores.

