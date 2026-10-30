# Teacher portal

**Evidence labels:** EXISTING means confirmed in the current working-tree source; PARTIAL means a visible shell, API-only capability or observed mismatch; PROPOSED means design guidance, not implemented functionality. This is a static source review, not a live-service test. Use fictional data only in Figma. Source paths are repository-relative.

Each page specification inherits its shared shell and authorization rules below. Where no page-specific form, table, filter or modal is listed, none was found; global navigation and setup/confirmation dialogs are documented separately.

## Scope and permissions

Teachers have three page URLs. Their assigned (class, subject) pairs control score access on every request. A teacher can have multiple assignments; the legacy free-text subject field is not the permission model. Attendance here means the teacher’s own employee attendance, not attendance for pupils.

## EXISTING — navigation and shared behavior

Dashboard; Score Entry; Settings; Logout.

Source: `frontend/templates/dashboard-layout.html`, `frontend/static/js/dashboard.js`, `backend/middleware/auth.go`. The shared shell has school logo, role-specific sidebar, active link, profile card, mobile hamburger/drawer, skip-to-content link and logout. Account setup uses a password/photo modal when server flags require it; see AUTHENTICATION.md. Page guards return 401/403 JSON before rendering; client scripts also redirect missing stored sessions to login. There is no dedicated designed error page.

## Teacher Dashboard

**EXISTING — page and purpose.** Teacher overview of own assignments and employee attendance.

**Page URLs / authorized role:** `GET /teacher/dashboard` — teacher.

**Source:** `frontend/templates/teacher/dashboard.html`; `PageHandler.TeacherDashboard` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Employee number and welcome; Subjects Teaching count from teacher_assignments; employee role; Days Present; Today Present/Not marked; attendance dates list. Navigation to Score Entry and Settings.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** No attendance recorded yet is a real empty state; shared page error if profile/query cannot load. No filters or forms in the body.

**Related backend routes.** GET /teacher/dashboard; assignments counted server-side; API-only PUT /teacher/{id}/attendance restricted to self.

**PARTIAL — limits and mismatches.** No assigned-class dashboard roster, student attendance, homework, timetable editor or messaging. The attendance write API permits teacher self-marking, but no self-mark button is rendered here.

**PROPOSED — responsive requirements and UI/UX improvements.** Keep assignment summary and Score Entry action prominent; distinguish personal attendance from pupil data. Use stacked summary cards and a compact date list on phones. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Score Entry

**EXISTING — page and purpose.** Assigned-teacher subject mark entry, with draft saving and publication lock.

**Page URLs / authorized role:** `GET /teacher/score-entry` — teacher.

**Source:** `frontend/templates/teacher/score-entry.html`; `PageHandler.TeacherScoreEntry` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Cascading academic session, term, assigned class and assigned subject selectors. Grid Student, Reg No, CA/30, Exam/70, Total, Grade, Remark, Save; row Save and Save All; calculated preview. Unsaved changes trigger confirmation when context changes and browser leave protection. Save stores scores; Admin/Staff publish later.

**EXISTING — form controls.** `resultSession` (select); `resultTerm` (select, disabled); `resultClass` (select, disabled); `resultSubject` (select, disabled)

**EXISTING — labels and table columns.** Labels: Academic Session; Term; Class; Subject. Static table headers: Student; Reg No; CA / 30; Exam / 70; Total; Grade; Remark; Save. 

**EXISTING — buttons, filters and search.** Source button labels: Save All. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** CA 0–30, exam 0–70; both values required server-side, maximum two decimal places (UI step .5); teacher must hold the class/subject assignment. Batch validation is all-or-nothing and reports per-entry problems. No assignments/no students, loading, dirty/saving/saved/error and published read-only states. On failure retain entered values.

**Related backend routes.** GET /result/sessions; GET /result/terms; GET /academic/current; GET /result/my-assignments; GET /result/students-for-class; POST /result/save; POST /result/save-batch.

**PARTIAL — limits and mismatches.** No separate Submit for approval endpoint, grade override, CSV import or teacher publication. No score access for unassigned classes. Zero is a valid submitted score; missing score is not zero.

**PROPOSED — responsive requirements and UI/UX improvements.** Use sticky student identity and column headers, clear unsaved indicators and a reachable Save All bar. At mobile widths keep the grid horizontally scrollable or use one student per editor; preserve paired CA/exam context. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Teacher Settings

**EXISTING — page and purpose.** Teacher own avatar and password management.

**Page URLs / authorized role:** `GET /teacher/settings` — teacher.

**Source:** `frontend/templates/teacher/settings.html`; `PageHandler.TeacherSettings` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Photo preview/file input/Upload avatar; current, new and confirmation passwords/Change password. Sidebar avatar refreshes after success.

**EXISTING — form controls.** `avatar` (input, file, accept=image/jpeg,image/png,image/gif, required); `oldPassword` (input, password, required); `newPassword` (input, password, minlength=6, required); `confirmPassword` (input, password, minlength=6, required)

**EXISTING — labels and table columns.** Labels: Choose new avatar; Current password; New password; Confirm new password. No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Upload avatar; Change password. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** JPEG/PNG/GIF, 5 MB; new password minimum 6 and matching confirmation; current password verified; upload/save in progress and request errors.

**Related backend routes.** POST /teacher/avatar; PUT /change-password.

**PARTIAL — limits and mismatches.** No editable teacher biography/name/email or account preference controls. Numeric-ID Admin Staff uses staff portal and cannot use teacher-only avatar route.

**PROPOSED — responsive requirements and UI/UX improvements.** Use independent profile-photo and security cards, persistent input labels and mobile full-width buttons. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## EXISTING — score business rules and lifecycle

Source: `backend/handlers/result.go`, `result_batch.go`, `score_presence.go`, `teacher_assignments.go`, `backend/services/result_service.go`.

The browser’s class and subject selectors derive from GET /result/my-assignments, not the school-wide /result/classes endpoint. That school-wide endpoint is Admin/Staff-only. Every save checks the calling teacher’s assignment, class roster, subject mapping, academic context and publication state. A saved score is not a published report. There is no teacher publish button or separate final-submission state.

Save All sends one transactional batch; a validation failure does not partially persist the sheet. Errors carry the student/subject context so a designer can place row-level feedback without implying some rows succeeded. Published marks are read-only. Grades and automatic subject remarks use A ≥75 Excellent; B ≥65 Very Good; C ≥55 Good; D ≥40 Pass; E below 40 Fail. The Admin remark is a separate whole-term field teachers do not edit.

PARTIAL: Source grid rendering fills absent values with zero and the save logic converts blank input to zero. The backend rejects omitted/null score payload fields, but the current frontend can send explicit zeros for untouched fields. Do not assert that empty-input prevention is already complete. PROPOSED: explicit unentered controls, intentional zero entry and a review count before saving an untouched roster. No unpublish/reopen route was found; the instruction to contact the office is not evidence of a complete correction workflow.

## EXISTING — teacher attendance and profile boundary

Dashboard personal attendance dates and present-day count come from teacher records. PUT /teacher/{id}/attendance permits teacher self-marking after ownership checks, but no teacher marking control is present in the three templates. The school-wide GET /attendance/history remains Admin/Staff-only. There is no pupil attendance capture or class attendance report for teachers.

## PROPOSED — teacher acceptance states

Prepare frames for no assignments, assigned class with no subject, empty roster, partially typed sheet, batch validation failure, failed network save with values retained, saved sheet, and published locked sheet. Use a compact session/term/class/subject summary when the mobile keyboard opens. Do not show successful save merely because a total was calculated locally.

