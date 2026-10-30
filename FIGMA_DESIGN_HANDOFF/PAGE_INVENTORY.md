# Complete page, route, template and feature inventory

## Count definition and verification scope

**45 registered GET page URLs** map to **35 distinct content templates**. Together with public/dashboard layouts and the registration-field partial there are **38 HTML templates**. This count includes shared-view aliases, the static news shell and image timetable, but excludes APIs, fragments, assets, anchors and dialogs. It does not mean 45 independent layouts or 45 complete features.

Source authority: current `backend/main.go` registrations, `backend/handlers/pages.go` and `backend/handlers/feedback.go` render calls, all `frontend/templates/**/*.html`, first-party CSS/JS, server handlers/services/models/helpers and migrations. Test/fixture files were indexed as corroboration only; their invented identities and credentials are not copied. Earlier audit reports, generated fixture servers, design screenshots and shell scaffolding are not evidence of production routes.

EXISTING means confirmed source behavior; PARTIAL identifies a gap or mismatch; PROPOSED is a recommendation. No running database, deployed server, provider account or real records were accessed. No application tests or migrations were executed because this is a documentation-only inspection.

## EXISTING — complete page-to-route map

| # | GET URL | Role | Page handler | Content template (under frontend/templates/) | Specification | Notes |
|---|---|---|---|---|---|---|
| 1 | `/` | public | `Home` | `public/home.html` | [PUBLIC_WEBSITE.md](PUBLIC_WEBSITE.md) | EXISTING; see page specification. |
| 2 | `/feedback` | public | `FeedbackForm` | `public/feedback.html` | [PUBLIC_WEBSITE.md](PUBLIC_WEBSITE.md) | EXISTING; see page specification. |
| 3 | `/gallery` | public | `Gallery` | `public/gallery.html` | [PUBLIC_WEBSITE.md](PUBLIC_WEBSITE.md) | EXISTING; see page specification. |
| 4 | `/login` | public | `LoginPage` | `public/login.html` | [AUTHENTICATION.md](AUTHENTICATION.md) | EXISTING; see page specification. |
| 5 | `/register` | public | `RegisterPage` | `public/register.html` | [PUBLIC_WEBSITE.md](PUBLIC_WEBSITE.md) | EXISTING; see page specification. |
| 6 | `/admin/academic-sessions` | admin | `AcademicSessions` | `admin/academic-sessions.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 7 | `/admin/attendance` | admin | `Attendance` | `admin/teachers.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | Shared teachers view; not separate sidebar item. |
| 8 | `/admin/attendance-history` | admin | `TeacherAttendanceHistory` | `admin/attendance-history.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 9 | `/admin/classes` | admin | `ClassManagement` | `admin/classes.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 10 | `/admin/dashboard` | admin | `AdminDashboard` | `admin/dashboard.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 11 | `/admin/emails` | admin | `Emails` | `admin/emails.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING send logic; contradictory prepare-only copy. |
| 12 | `/admin/feedback` | admin | `AdminFeedback` | `admin/feedback.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 13 | `/admin/fees` | admin | `FeeStructures` | `admin/fees.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 14 | `/admin/graduated-students` | admin | `GraduatedStudents` | `admin/graduated-students.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | Archives include departures. |
| 15 | `/admin/parents` | admin | `AdminParents` | `admin/parents.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 16 | `/admin/payments` | admin | `Payments` | `admin/payments.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 17 | `/admin/pending-students` | admin | `PendingStudents` | `admin/pending-students.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 18 | `/admin/promotion` | admin | `Promotion` | `admin/promotion.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 19 | `/admin/registration` | admin | `Registration` | `admin/registration.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 20 | `/admin/results` | admin | `Results` | `admin-staff/result-entry.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | Shared review template; no mark entry. |
| 21 | `/admin/settings` | admin | `AdminSettings` | `admin/settings.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 22 | `/admin/students` | admin | `Students` | `admin/students.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 23 | `/admin/teachers` | admin | `Teachers` | `admin/teachers.html` | [ADMIN_PORTAL.md](ADMIN_PORTAL.md) | EXISTING; see page specification. |
| 24 | `/admin-staff/add-parent` | staff | `AdminStaffAddParent` | `admin-staff/add-parent.html` | [ADMIN_STAFF.md](ADMIN_STAFF.md) | EXISTING; see page specification. |
| 25 | `/admin-staff/attendance-history` | staff | `TeacherAttendanceHistory` | `admin/attendance-history.html` | [ADMIN_STAFF.md](ADMIN_STAFF.md) | EXISTING; see page specification. |
| 26 | `/admin-staff/classes` | staff | `ClassManagement` | `admin/classes.html` | [ADMIN_STAFF.md](ADMIN_STAFF.md) | EXISTING; see page specification. |
| 27 | `/admin-staff/dashboard` | staff | `AdminStaffDashboard` | `admin-staff/dashboard.html` | [ADMIN_STAFF.md](ADMIN_STAFF.md) | EXISTING; see page specification. |
| 28 | `/admin-staff/graduated-students` | staff | `GraduatedStudents` | `admin/graduated-students.html` | [ADMIN_STAFF.md](ADMIN_STAFF.md) | Archives include departures. |
| 29 | `/admin-staff/pending-students` | staff | `PendingStudents` | `admin/pending-students.html` | [ADMIN_STAFF.md](ADMIN_STAFF.md) | EXISTING; see page specification. |
| 30 | `/admin-staff/promotion` | staff | `Promotion` | `admin/promotion.html` | [ADMIN_STAFF.md](ADMIN_STAFF.md) | EXISTING; see page specification. |
| 31 | `/admin-staff/result-entry` | staff | `AdminStaffResultEntry` | `admin-staff/result-entry.html` | [ADMIN_STAFF.md](ADMIN_STAFF.md) | Review/publish despite filename. |
| 32 | `/admin-staff/settings` | staff | `AdminSettings` | `admin/settings.html` | [ADMIN_STAFF.md](ADMIN_STAFF.md) | PARTIAL for numeric-ID staff; configured identity works. |
| 33 | `/teacher/dashboard` | teacher | `TeacherDashboard` | `teacher/dashboard.html` | [TEACHER_PORTAL.md](TEACHER_PORTAL.md) | EXISTING; see page specification. |
| 34 | `/teacher/score-entry` | teacher | `TeacherScoreEntry` | `teacher/score-entry.html` | [TEACHER_PORTAL.md](TEACHER_PORTAL.md) | EXISTING; see page specification. |
| 35 | `/teacher/settings` | teacher | `TeacherSettings` | `teacher/settings.html` | [TEACHER_PORTAL.md](TEACHER_PORTAL.md) | EXISTING; see page specification. |
| 36 | `/student/dashboard` | student | `StudentDashboard` | `student/dashboard.html` | [STUDENT_PORTAL.md](STUDENT_PORTAL.md) | EXISTING; see page specification. |
| 37 | `/student/payment` | student | `Payment` | `student/payment.html` | [STUDENT_PORTAL.md](STUDENT_PORTAL.md) | EXISTING; see page specification. |
| 38 | `/student/payment-history` | student | `PaymentHistory` | `student/payment-history.html` | [STUDENT_PORTAL.md](STUDENT_PORTAL.md) | PARTIAL: fee/reference query omissions. |
| 39 | `/student/result` | student | `Result` | `student/result.html` | [STUDENT_PORTAL.md](STUDENT_PORTAL.md) | EXISTING; see page specification. |
| 40 | `/student/settings` | student | `Settings` | `student/settings.html` | [STUDENT_PORTAL.md](STUDENT_PORTAL.md) | EXISTING; see page specification. |
| 41 | `/student/timetable` | student | `Timetable` | `student/timetables.html` | [STUDENT_PORTAL.md](STUDENT_PORTAL.md) | PARTIAL: shared static schedule image. |
| 42 | `/parent/children` | parent | `ParentChildren` | `parent/dashboard.html` | [PARENT_PORTAL.md](PARENT_PORTAL.md) | Same body as parent dashboard. |
| 43 | `/parent/dashboard` | parent | `ParentDashboard` | `parent/dashboard.html` | [PARENT_PORTAL.md](PARENT_PORTAL.md) | EXISTING; see page specification. |
| 44 | `/parent/news` | parent | `News` | `parent/news.html` | [PARENT_PORTAL.md](PARENT_PORTAL.md) | PARTIAL: static empty news shell. |
| 45 | `/parent/result` | parent | `ParentResult` | `student/result.html` | [PARENT_PORTAL.md](PARENT_PORTAL.md) | Shared student result template, linked-child scope. |

## EXISTING — page coverage totals

| Area | Page URLs | Distinct templates used in area |
|---|---:|---:|
| public | 5 | 5 |
| admin | 18 | 17 |
| staff | 9 | 9 |
| teacher | 3 | 3 |
| student | 6 | 6 |
| parent | 4 | 3 |

Template counts by area overlap; sum unique template paths to get 35. Every HTML file is accounted for below.

## EXISTING — complete template inventory

| Template | Registered page URLs or consumer |
|---|---|
| `frontend/templates/admin/academic-sessions.html` | `/admin/academic-sessions` |
| `frontend/templates/admin/attendance-history.html` | `/admin/attendance-history`, `/admin-staff/attendance-history` |
| `frontend/templates/admin/classes.html` | `/admin/classes`, `/admin-staff/classes` |
| `frontend/templates/admin/dashboard.html` | `/admin/dashboard` |
| `frontend/templates/admin/emails.html` | `/admin/emails` |
| `frontend/templates/admin/feedback.html` | `/admin/feedback` |
| `frontend/templates/admin/fees.html` | `/admin/fees` |
| `frontend/templates/admin/graduated-students.html` | `/admin/graduated-students`, `/admin-staff/graduated-students` |
| `frontend/templates/admin/parents.html` | `/admin/parents` |
| `frontend/templates/admin/payments.html` | `/admin/payments` |
| `frontend/templates/admin/pending-students.html` | `/admin/pending-students`, `/admin-staff/pending-students` |
| `frontend/templates/admin/promotion.html` | `/admin/promotion`, `/admin-staff/promotion` |
| `frontend/templates/admin/registration.html` | `/admin/registration` |
| `frontend/templates/admin/settings.html` | `/admin-staff/settings`, `/admin/settings` |
| `frontend/templates/admin/students.html` | `/admin/students` |
| `frontend/templates/admin/teachers.html` | `/admin/teachers`, `/admin/attendance` |
| `frontend/templates/admin-staff/add-parent.html` | `/admin-staff/add-parent` |
| `frontend/templates/admin-staff/dashboard.html` | `/admin-staff/dashboard` |
| `frontend/templates/admin-staff/result-entry.html` | `/admin/results`, `/admin-staff/result-entry` |
| `frontend/templates/dashboard-layout.html` | Shared portal shell for all five roles; shared onboarding modal. |
| `frontend/templates/layout.html` | Public shell for /, /gallery, /feedback. |
| `frontend/templates/parent/dashboard.html` | `/parent/dashboard`, `/parent/children` |
| `frontend/templates/parent/news.html` | `/parent/news` |
| `frontend/templates/public/feedback.html` | `/feedback` |
| `frontend/templates/public/gallery.html` | `/gallery` |
| `frontend/templates/public/home.html` | `/` |
| `frontend/templates/public/login.html` | `/login` |
| `frontend/templates/public/partials/register-fields.html` | Registration fields rendered by / and /register. |
| `frontend/templates/public/register.html` | `/register` |
| `frontend/templates/student/dashboard.html` | `/student/dashboard` |
| `frontend/templates/student/payment-history.html` | `/student/payment-history` |
| `frontend/templates/student/payment.html` | `/student/payment` |
| `frontend/templates/student/result.html` | `/student/result`, `/parent/result` |
| `frontend/templates/student/settings.html` | `/student/settings` |
| `frontend/templates/student/timetables.html` | `/student/timetable` |
| `frontend/templates/teacher/dashboard.html` | `/teacher/dashboard` |
| `frontend/templates/teacher/score-entry.html` | `/teacher/score-entry` |
| `frontend/templates/teacher/settings.html` | `/teacher/settings` |

## EXISTING — navigation and destination audit

The following are actual shell links; icon symbol references are not pages. Duplicate occurrences are merged. Page-body actions and quick links are specified in the portal documents.

| Shell | Label | Destination |
|---|---|---|
| Public | RCCU Ado L.G.A Benue State. | `/` |
| Public | Home | `/` |
| Public | About | `/#about` |
| Public | Academics | `/#academics` |
| Public | Admissions | `/#admissions` |
| Public | Gallery | `/gallery` |
| Public | Contact | `/#contact` |
| Public | Login | `/login` |
| Public | Apply Now | `/#apply` |
| Public | School contact link (value omitted) | Phone/email application |
| Public | School contact link (value omitted) | Phone/email application |
| Portal | Skip to main content | `#main-content` |
| Portal | Dashboard | `/admin/dashboard` |
| Portal | Registration | `/admin/registration` |
| Portal | Students | `/admin/students` |
| Portal | Pending Registrations | `/admin/pending-students` |
| Portal | Parents | `/admin/parents` |
| Portal | Teachers | `/admin/teachers` |
| Portal | Classes | `/admin/classes` |
| Portal | Academic Sessions | `/admin/academic-sessions` |
| Portal | Fee Structures | `/admin/fees` |
| Portal | Payments | `/admin/payments` |
| Portal | Result Review | `/admin/results` |
| Portal | Attendance History | `/admin/attendance-history` |
| Portal | Promotion | `/admin/promotion` |
| Portal | Graduated Students | `/admin/graduated-students` |
| Portal | Emails | `/admin/emails` |
| Portal | Visitor Feedback | `/admin/feedback` |
| Portal | Settings | `/admin/settings` |
| Portal | Dashboard | `/admin-staff/dashboard` |
| Portal | Add Parent | `/admin-staff/add-parent` |
| Portal | Pending Registrations | `/admin-staff/pending-students` |
| Portal | Result Review | `/admin-staff/result-entry` |
| Portal | Attendance History | `/admin-staff/attendance-history` |
| Portal | Classes | `/admin-staff/classes` |
| Portal | Promotion | `/admin-staff/promotion` |
| Portal | Graduated Students | `/admin-staff/graduated-students` |
| Portal | Settings | `/admin-staff/settings` |
| Portal | Dashboard | `/student/dashboard` |
| Portal | My Results | `/student/result` |
| Portal | Make Payment | `/student/payment` |
| Portal | Payment History | `/student/payment-history` |
| Portal | Timetable | `/student/timetable` |
| Portal | Settings | `/student/settings` |
| Portal | Dashboard | `/teacher/dashboard` |
| Portal | Score Entry | `/teacher/score-entry` |
| Portal | Settings | `/teacher/settings` |
| Portal | Dashboard | `/parent/dashboard` |
| Portal | My Children | `/parent/children` |
| Portal | Child Results | `/parent/result` |
| Portal | School News | `/parent/news` |
| Portal | Logout (POST handler; not a page) | `#` |

### EXISTING — non-shell page navigation

Home links Apply to #apply and the standalone /register form, Learn More/About anchors, Gallery, Login, Feedback and a school-map destination. School-map/contact values are intentionally omitted. Registration links home/login. Login links registration. Admin quick actions link pending applications/payments/results/teachers/email/fees; directory parent creation preselects `?category=parent`. Staff quick actions link add-parent, result-entry and attendance-history. Student quick actions link result/payment/timetable. Parent dashboard links result/news. Class and promotion detail views use in-page Back actions; history and record details open dialogs rather than new URLs.

Anchor sections #about, #academics, #admissions, #apply and #contact are not additional public pages. Current route matching is exact in dashboard.js; /admin/attendance may not highlight Teachers because the link targets /admin/teachers.

## EXISTING — every explicit endpoint registration

All protected endpoints inherit AuthMiddleWare. Roles shown below are route guards; “authenticated; handler-scoped” is not unrestricted permission. Ownership details immediately follow the table. Static assets and the authenticated avatar-serving prefix are listed separately. HTTP methods matter: GET page and POST action may share the same path.

| Method | Path | Handler | Route-level authorization |
|---|---|---|---|
| GET | `/` | `pageHandler.Home` | public |
| GET | `/academic/current` | `academicSessionHandler.CurrentAcademic` | admin, staff, teacher, student, parent |
| GET | `/academic/sessions` | `academicSessionHandler.ListSessions` | admin, staff |
| POST | `/academic/sessions` | `academicSessionHandler.CreateSession` | admin |
| PUT | `/academic/sessions/{id}/activate` | `academicSessionHandler.ActivateSession` | admin |
| PUT | `/academic/sessions/{id}/close` | `academicSessionHandler.CloseSession` | admin |
| PUT | `/academic/sessions/{id}/registration` | `academicSessionHandler.SetRegistration` | admin |
| POST | `/academic/sessions/{id}/terms` | `academicSessionHandler.CreateTerm` | admin |
| PUT | `/academic/terms/{id}/activate` | `academicSessionHandler.ActivateTerm` | admin |
| GET | `/admin-staff/add-parent` | `pageHandler.AdminStaffAddParent` | staff |
| GET | `/admin-staff/attendance-history` | `pageHandler.TeacherAttendanceHistory` | staff |
| GET | `/admin-staff/classes` | `pageHandler.ClassManagement` | staff |
| GET | `/admin-staff/dashboard` | `pageHandler.AdminStaffDashboard` | staff |
| GET | `/admin-staff/graduated-students` | `pageHandler.GraduatedStudents` | staff |
| GET | `/admin-staff/pending-students` | `pageHandler.PendingStudents` | staff |
| GET | `/admin-staff/promotion` | `pageHandler.Promotion` | staff |
| GET | `/admin-staff/result-entry` | `pageHandler.AdminStaffResultEntry` | staff |
| GET | `/admin-staff/settings` | `pageHandler.AdminSettings` | staff |
| GET | `/admin/academic-sessions` | `pageHandler.AcademicSessions` | admin |
| GET | `/admin/attendance` | `pageHandler.Attendance` | admin |
| GET | `/admin/attendance-history` | `pageHandler.TeacherAttendanceHistory` | admin |
| POST | `/admin/avatar` | `adminSettingsHandler.UpdateAdminAvatar` | admin, staff |
| GET | `/admin/classes` | `pageHandler.ClassManagement` | admin |
| GET | `/admin/dashboard` | `pageHandler.AdminDashboard` | admin |
| GET | `/admin/emails` | `pageHandler.Emails` | admin |
| GET | `/admin/feedback` | `pageHandler.AdminFeedback` | admin |
| GET | `/admin/feedback/{id}` | `feedbackHandler.AdminFeedbackDetail` | admin |
| PUT | `/admin/feedback/{id}/notes` | `feedbackHandler.AdminFeedbackSetNotes` | admin |
| PUT | `/admin/feedback/{id}/status` | `feedbackHandler.AdminFeedbackSetStatus` | admin |
| GET | `/admin/fees` | `pageHandler.FeeStructures` | admin |
| GET | `/admin/graduated-students` | `pageHandler.GraduatedStudents` | admin |
| GET | `/admin/parents` | `pageHandler.AdminParents` | admin |
| PUT | `/admin/password` | `adminSettingsHandler.ChangeAdminPassword` | admin, staff |
| GET | `/admin/payments` | `pageHandler.Payments` | admin |
| GET | `/admin/pending-students` | `pageHandler.PendingStudents` | admin |
| GET | `/admin/profile` | `adminSettingsHandler.GetAdminProfile` | admin, staff |
| GET | `/admin/promotion` | `pageHandler.Promotion` | admin |
| GET | `/admin/registration` | `pageHandler.Registration` | admin |
| GET | `/admin/results` | `pageHandler.Results` | admin |
| GET | `/admin/settings` | `pageHandler.AdminSettings` | admin |
| GET | `/admin/students` | `pageHandler.Students` | admin |
| GET | `/admin/teachers` | `pageHandler.Teachers` | admin |
| GET | `/attendance/history` | `teacherHandler.GetTeacherAttendanceHistory` | admin, staff |
| PUT | `/change-password` | `authHandler.ChangePassword` | authenticated; handler-scoped |
| GET | `/classes` | `classManagementHandler.ListClasses` | admin, staff |
| GET | `/classes/{id}/students` | `classManagementHandler.GetClassStudents` | admin, staff |
| POST | `/email/send` | `emailHandler.SendEmail` | admin, staff |
| GET | `/feedback` | `pageHandler.FeedbackForm` | public |
| POST | `/feedback` | `feedbackHandler.SubmitFeedback` | public |
| GET | `/fees` | `feeStructureHandler.ListFeeStructures` | admin, staff |
| POST | `/fees` | `feeStructureHandler.CreateFeeStructure` | admin |
| DELETE | `/fees/{id}` | `feeStructureHandler.DeleteFeeStructure` | admin |
| GET | `/gallery` | `pageHandler.Gallery` | public |
| GET | `/health` | `handlers.Health` | public |
| GET | `/login` | `pageHandler.LoginPage` | public |
| POST | `/login` | `authHandler.Login` | public |
| POST | `/logout` | `authHandler.Logout` | authenticated; handler-scoped |
| GET | `/parent/all` | `parentHandler.GetAllParents` | admin, staff |
| POST | `/parent/avatar` | `parentHandler.UpdateAvatar` | parent |
| GET | `/parent/children` | `pageHandler.ParentChildren` | parent |
| GET | `/parent/dashboard` | `pageHandler.ParentDashboard` | parent |
| POST | `/parent/link-child` | `parentHandler.LinkParentToChild` | admin, staff |
| GET | `/parent/news` | `pageHandler.News` | parent |
| POST | `/parent/register` | `parentHandler.RegisterParent` | admin, staff |
| GET | `/parent/result` | `pageHandler.ParentResult` | parent |
| POST | `/parent/unlink-child` | `parentHandler.UnlinkParentFromChild` | admin, staff |
| DELETE | `/parent/{id}` | `parentHandler.DeleteParent` | admin |
| GET | `/parent/{id}` | `parentHandler.GetParentByID` | authenticated; handler-scoped |
| GET | `/parent/{id}/children` | `parentHandler.GetParentChildren` | authenticated; handler-scoped |
| GET | `/payment/all` | `paymentHandler.GetAllPayment` | student, admin, staff, parent |
| POST | `/payment/initialize` | `paymentHandler.InitializePayment` | student |
| GET | `/payment/outstanding` | `paymentHandler.GetOutstandingFees` | student |
| GET | `/payment/verify` | `paymentHandler.VerifyPayment` | student, admin, staff |
| POST | `/payment/webhook` | `paymentHandler.PaystackWebhook` | public; signed gateway event |
| GET | `/payment/{id}` | `paymentHandler.GetPayment` | student, admin, parent |
| PUT | `/payment/{id}/update` | `paymentHandler.UpdatePaymentStatus` | admin |
| POST | `/promotion/departure` | `promotionHandler.RecordStudentDeparture` | admin, staff |
| GET | `/promotion/departure-reasons` | `promotionHandler.DepartureReasonOptions` | admin, staff |
| POST | `/promotion/graduate` | `promotionHandler.GraduateStudents` | admin, staff |
| GET | `/promotion/graduated` | `promotionHandler.ListGraduatedStudents` | admin, staff |
| GET | `/promotion/history` | `promotionHandler.StudentAcademicHistory` | admin, staff |
| GET | `/promotion/preview` | `promotionHandler.PromotionPreview` | admin, staff |
| POST | `/promotion/promote` | `promotionHandler.PromoteStudents` | admin, staff |
| GET | `/register` | `pageHandler.RegisterPage` | public |
| POST | `/register` | `registrationHandler.PublicRegisterStudent` | public |
| GET | `/registration/pending` | `registrationHandler.ListPendingStudents` | admin, staff |
| POST | `/registration/{id}/approve` | `registrationHandler.ApproveStudent` | admin, staff |
| POST | `/registration/{id}/reject` | `registrationHandler.RejectStudent` | admin, staff |
| POST | `/result/admin-remark` | `resultHandler.SetAdminRemark` | admin, staff |
| GET | `/result/child-results` | `resultHandler.GetParentChildResults` | parent |
| GET | `/result/class-overview` | `resultHandler.GetClassResultOverview` | admin, staff |
| GET | `/result/classes` | `resultHandler.GetClasses` | admin, staff |
| GET | `/result/compile` | `resultHandler.CompileResults` | admin, staff |
| GET | `/result/my` | `resultHandler.GetStudentResults` | student |
| GET | `/result/my-assignments` | `resultHandler.GetMyTeachingAssignments` | teacher |
| GET | `/result/my-results` | `resultHandler.GetStudentResults` | student |
| POST | `/result/publish` | `resultHandler.PublishResults` | admin, staff |
| POST | `/result/save` | `resultHandler.SaveSubjectResults` | teacher |
| POST | `/result/save-batch` | `resultHandler.SaveResultsBatch` | teacher |
| GET | `/result/sessions` | `resultHandler.GetAcademicSessions` | authenticated; handler-scoped |
| GET | `/result/student-result` | `resultHandler.GetStudentTermResult` | admin, staff |
| GET | `/result/students-for-class` | `resultHandler.GetStudentsForClassAndSubject` | teacher |
| GET | `/result/subjects-for-class` | `resultHandler.GetSubjectsForClass` | admin, staff, teacher |
| GET | `/result/terms` | `resultHandler.GetTerms` | authenticated; handler-scoped |
| DELETE | `/result/{id}` | `resultHandler.DeleteResult` | admin |
| GET, HEAD | `/static/uploads/{rest:.*}` | `avatarHandler.ServeAvatar` | authenticated; handler-scoped |
| GET | `/student/all` | `studentHandler.GetAllStudents` | admin, staff |
| POST | `/student/avatar` | `adminSettingsHandler.UpdateStudentAvatar` | student |
| GET | `/student/dashboard` | `pageHandler.StudentDashboard` | student |
| GET | `/student/payment` | `pageHandler.Payment` | student |
| GET | `/student/payment-history` | `pageHandler.PaymentHistory` | student |
| GET | `/student/result` | `pageHandler.Result` | student |
| GET | `/student/settings` | `pageHandler.Settings` | student |
| GET | `/student/timetable` | `pageHandler.Timetable` | student |
| DELETE | `/student/{id}` | `studentHandler.DeleteStudent` | admin |
| GET | `/student/{id}` | `studentHandler.GetStudentByID` | authenticated; handler-scoped |
| PUT | `/student/{id}` | `studentHandler.UpdateStudent` | student |
| GET | `/teacher/all` | `teacherHandler.GetAllTeachers` | admin, staff |
| DELETE | `/teacher/assignments/{assignmentID}` | `resultHandler.DeleteTeacherAssignment` | admin |
| POST | `/teacher/avatar` | `teacherHandler.UpdateAvatar` | teacher |
| GET | `/teacher/dashboard` | `pageHandler.TeacherDashboard` | teacher |
| POST | `/teacher/register` | `teacherHandler.RegisterTeachers` | admin, staff |
| GET | `/teacher/score-entry` | `pageHandler.TeacherScoreEntry` | teacher |
| GET | `/teacher/settings` | `pageHandler.TeacherSettings` | teacher |
| DELETE | `/teacher/{id}` | `teacherHandler.DeleteTeacherByID` | admin |
| GET | `/teacher/{id}` | `teacherHandler.GetTeacherByID` | authenticated; handler-scoped |
| GET | `/teacher/{id}/assignments` | `resultHandler.GetTeacherAssignments` | admin, staff, teacher |
| POST | `/teacher/{id}/assignments` | `resultHandler.CreateTeacherAssignment` | admin |
| PUT | `/teacher/{id}/attendance` | `teacherHandler.MarkAttendance` | admin, staff, teacher |

Static mounts: `/static/assets/img/` and `/static/` serve repository assets with directory listing disabled. `/static/uploads/{rest:.*}` is intercepted by authenticated avatar serving (GET/HEAD) before static mounts; uploaded images are not generally public. /health is a health probe, not a UI page. /payment/verify is a callback/JSON action, not a new template. /payment/webhook has signature validation and no browser page.

### Handler-level ownership and additional restrictions

- `/student/{id}` GET: Admin/Staff, own student, or linked parent; teacher is not allowed. PUT is student-only and updates the current session student rather than trusting path ID. DELETE is Admin-only soft removal.
- `/teacher/{id}` GET: Admin/Staff or same teacher. Attendance PUT uses the same scope. Teacher assignment reads allow Admin/Staff or the teacher’s own ID; creation/deletion is Admin-only.
- `/parent/{id}` and `/parent/{id}/children` GET: Admin/Staff or same parent. Office linking/unlinking does not grant parents self-link permission.
- `/result/students-for-class`, save and save-batch require teacher assignment, valid roster/subject/context and unpublished scores. `/result/my-results` and `/result/my` require student ownership. Child-results requires a linked child.
- `/payment/all`: Admin/Staff all records; student own; parent linked children. Payment detail excludes staff at route level and verifies ownership for student/parent. Verify checks reference ownership for student; office roles may verify. Initialization is student-only and active-account only.
- `/admin/profile`, avatar and password require configured account context IDs, so a numeric-ID staff account is rejected despite passing the route role guard.
- `/static/uploads/{rest:.*}` resolves owner and role: office access, self access and permitted student-parent/teacher relationships are checked in avatars.go. Never treat a URL string as proof of image authorization.

Sources: `backend/handlers/authz.go`, `teacher_assignments.go`, `payment.go`, `admin_settings.go`, `avatars.go`, `backend/middleware/auth.go`.

## EXISTING / PARTIAL — interface gap register

| Feature | Source-confirmed condition | Design consequence |
|---|---|---|
| Public news/events | No registered public news/events page or content-management API. | PROPOSED only; do not create existing-page inventory entries. |
| School News / notice board | parent/news and dashboard notices are fixed empty copy. | PARTIAL shell; no invented sample live announcements. |
| Timetable | student/timetables.html uses one timetable.jpg. | PARTIAL personalization; structured schedule requires backend work. |
| Parent children | ParentChildren renders parent dashboard. | EXISTING alias; redesign may split presentation using available child list. |
| Parent finance | Linked payment read APIs, first-child summary; no parent checkout route. | PARTIAL parent financial interface; Pay Now not allowed. |
| Parent account settings | Shared first-login setup and APIs; no standalone settings page. | PARTIAL ongoing account-management access. |
| Numeric-ID Admin Staff settings | auth.go maps employee role to staff; admin_settings.go requires configured identity. | PARTIAL account-origin mismatch; no promise of working controls for all staff. |
| Legacy Admin identity | Student-table admin may log in, but dedicated settings require configured admin ID. | PARTIAL nonconfigured Admin settings support. |
| Payment history columns | GetAllPayment omits fee_type/payment_reference in query/scan. | PARTIAL real metadata; fallback School Fees/dash is not authoritative. |
| Payment history intro | Claims every payment verified but includes pending/failed attempts. | PROPOSED copy correction. |
| Payment receipt UI | Email helpers exist; no receipt page/download action. | API/email infrastructure is not an in-app receipt screen. |
| Payment cancellation copy | Popup cancel says nothing charged before server proof. | PROPOSED neutral status copy and verification-aware recovery. |
| Teacher mark defaults | Grid renders/coerces missing/blank values as zero. | PARTIAL missing-score semantics; do not certify unentered zeroes. |
| Result correction | Teacher published lock; Admin delete API exists but no visible deletion/reopen flow. | PARTIAL maintenance interface; no unpublish route. |
| Result SMS | Publish handler accepts notify_sms; current review request omits it. | PARTIAL optional notification control; not current checkbox. |
| Staff API-only operations | Directory reads, teacher registration, attendance write, email, fee reads, payment reads/verify, departure exist without staff pages. | PARTIAL UI coverage; preserve action permissions. |
| Parent unlink | POST /parent/unlink-child exists; no rendered unlink action. | PARTIAL relationship management. |
| Close academic session | PUT /academic/sessions/{id}/close exists; template does not expose close. | PARTIAL session UI. |
| Class and subject management | Read-only class UI; class_subjects/subjects persisted, no CRUD screen. | No editable class/subject manager may be claimed. |
| Graduation scope | UI preview selects SS 3; graduate handler can act on other active selected students. | Source mismatch; do not claim backend final-class enforcement. |
| Email composer | Client sends per-recipient requests despite prepare-only copy. | EXISTING sends; no bulk endpoint, saved drafts or delivery tracking. |
| Attendance scope | Teacher attendance only; absent derived on recorded attendance dates. | No pupil attendance or invented calendar policy. |
| Teacher self-attendance | PUT permits self; dashboard has no marking input. | API-only; no new page counted. |
| Auth recovery | No forgot/reset/MFA/social auth pages/routes. | PROPOSED only. |
| Error pages | Generic server text/JSON errors, no error templates. | PROPOSED branded recovery states. |
| Nursery classes | Marketing says Nursery; operational classes are Primary/JSS/SS. | Do not fabricate nursery selection values. |
| Unused frontend assets | Some image/CSS selectors remain without live-page references. | Asset existence does not prove a page or feature. |
| Unused backend functions | ParentHandler.GetParentDashboard and AdminSettings teacher profile/avatar methods are not wired in main.go. | Do not count as current interfaces. |
| Archived terminology | Graduated navigation serves Archived Students including left/transferred; Session cell may contain reason. | PROPOSED consistent navigation/column names. |
| Configuration/service outcomes | Provider wiring exists but actual email/SMS/Paystack/Cloudinary availability not tested. | Show unavailable/error states; do not assert deployment success. |

### Retired routes — not existing pages

Source comments identify removed `/admin-staff/add-student`, POST `/student/register`, `/admin-staff/results`, `/admin-staff/result-compilation`, `/admin/score-entry`, `/admin-staff/score-entry` and `/payment/record`. No matching registrations/templates remain. Do not resurrect these as current features. `/result/my` remains a guarded compatibility API alias, unlike those retired routes.

## EXISTING — component and workflow coverage

Canonical reusable component definitions and states are in DESIGN_SYSTEM.md. This inventory cross-indexes their use rather than duplicating those specifications.

| Component family | Current consumers |
|---|---|
| Public header/footer + anchors | Home, Gallery, Feedback |
| Shared application partial + preview | Home and Register |
| Standalone login visual/form | Login |
| Five-role sidebar + profile/topbar + logout | All portal templates |
| Setup password/photo modal | Portal shell when NeedsSetup is true |
| Shared toast/button loading/confirmation/modal | Directory, review, settings, promotion, payment and upload actions |
| Office category registration form | Admin Registration |
| Parent-only creation form | Admin Staff Add Parent |
| Student detail/departure modal + CSV | Admin Students |
| Parent detail/child-link modal | Admin Parents |
| Teacher detail/assignment modal | Admin Teachers and Attendance alias |
| Pending registration decisions | Admin and Staff Pending Registrations |
| Teacher attendance switches | Admin Dashboard and Teachers |
| Attendance filter/results table | Admin and Staff Attendance History |
| Class tiles/roster | Admin and Staff Classes |
| Session cards/term creation/intake switch | Admin Academic Sessions |
| Fee creation/list/delete | Admin Fees |
| Gateway/school approval table | Admin Payments |
| Score grid with row/batch save | Teacher Score Entry |
| Class result overview/remark modal/publication | Admin Results and Staff Result Entry |
| Class progression selection | Admin and Staff Promotion |
| Archived profile/guardian/timeline/result modal | Admin and Staff Graduated Students |
| Email audience composer | Admin Emails |
| Feedback filter/detail/status/notes | Admin Feedback |
| Performance/fee/population charts | Admin and Student dashboards |
| Linked-child list/selector | Parent Dashboard/My Children and Child Results |
| Published result table + print report | Student Results and Parent Child Results |
| Fee checkout and gateway handoff | Student Payment |
| Ledger counters/table | Student Payment History |
| Static schedule image | Student Timetable |
| Avatar/password/profile fields | Admin/Staff Settings, Teacher Settings, Student Settings, shared setup |

No dialog, checkout popup or print-generated sheet in this list is an independently registered page.

## Source review coverage index

The following source inventory documents where page/behavior evidence lives. No secret-file contents, fixture values, person names, contact values or image bytes are reproduced. First-party source, schema and tests were surveyed; minified vendor internals and photographs were not treated as feature specifications.

### `backend/handlers`

Source files: `backend/handlers/academic_lookup.go`, `backend/handlers/academic_session.go`, `backend/handlers/admin_settings.go`, `backend/handlers/attendance.go`, `backend/handlers/auth.go`, `backend/handlers/authz.go`, `backend/handlers/avatars.go`, `backend/handlers/class_management.go`, `backend/handlers/email.go`, `backend/handlers/fee_structure.go`, `backend/handlers/feedback.go`, `backend/handlers/health.go`, `backend/handlers/pages.go`, `backend/handlers/parents.go`, `backend/handlers/password.go`, `backend/handlers/payment.go`, `backend/handlers/payment_webhook.go`, `backend/handlers/promotion.go`, `backend/handlers/registration.go`, `backend/handlers/result.go`, `backend/handlers/result_batch.go`, `backend/handlers/rows.go`, `backend/handlers/score_presence.go`, `backend/handlers/student.go`, `backend/handlers/teacher_assignments.go`, `backend/handlers/teachers.go`, `backend/handlers/upload_limits.go`, `backend/handlers/upload_storage.go`.

Corroborating test files (not executed for this handoff): `backend/handlers/academic_lookup_test.go`, `backend/handlers/admin_dashboard_pending_test.go`, `backend/handlers/admin_dashboard_total_paid_test.go`, `backend/handlers/admin_pending_count_db_test.go`, `backend/handlers/admin_remark_test.go`, `backend/handlers/attendance_test.go`, `backend/handlers/avatar_upload_test.go`, `backend/handlers/avatars_test.go`, `backend/handlers/class_list_migration_test.go`, `backend/handlers/cloudinary_conventions_test.go`, `backend/handlers/dashboard_layout_test.go`, `backend/handlers/feedback_test.go`, `backend/handlers/frontend_conventions_test.go`, `backend/handlers/health_test.go`, `backend/handlers/home_page_test.go`, `backend/handlers/inactive_login_audit_test.go`, `backend/handlers/login_page_test.go`, `backend/handlers/login_unified_test.go`, `backend/handlers/logout_audit_test.go`, `backend/handlers/main_test.go`, `backend/handlers/notify_promise_test.go`, `backend/handlers/parent_delete_audit_test.go`, `backend/handlers/parent_link_child_test.go`, `backend/handlers/parent_multi_child_test.go`, `backend/handlers/parent_page_test.go`, `backend/handlers/password_test.go`, `backend/handlers/payment_approval_contract_test.go`, `backend/handlers/payment_approval_test.go`, `backend/handlers/payment_balance_failure_audit_test.go`, `backend/handlers/payment_charge_test.go`, `backend/handlers/payment_history_page_test.go`, `backend/handlers/payment_initialize_test.go`, `backend/handlers/payment_pending_audit_test.go`, `backend/handlers/payment_verify_test.go`, `backend/handlers/payment_webhook_test.go`, `backend/handlers/register_page_test.go`, `backend/handlers/registration_control_test.go`, `backend/handlers/registration_credentials_test.go`, `backend/handlers/registration_email_test.go`, `backend/handlers/registration_panel_test.go`, `backend/handlers/registration_sms_test.go`, `backend/handlers/registration_window_test.go`, `backend/handlers/result_audit_column_test.go`, `backend/handlers/result_batch_test.go`, `backend/handlers/result_compile_params_test.go`, `backend/handlers/result_session_mismatch_test.go`, `backend/handlers/route_guards_test.go`, `backend/handlers/rows_test.go`, `backend/handlers/score_presence_test.go`, `backend/handlers/teacher_authorization_test.go`, `backend/handlers/teacher_registration_test.go`, `backend/handlers/template_render_test.go`, `backend/handlers/testdata/notify_confirm_test.js`, `backend/handlers/upload_config_audit_test.go`, `backend/handlers/upload_limits_test.go`.

### `backend/services`

Source files: `backend/services/cloudinary_service.go`, `backend/services/fee_service.go`, `backend/services/feedback_service.go`, `backend/services/notification_service.go`, `backend/services/parent_service.go`, `backend/services/payment_totals.go`, `backend/services/paystack_service.go`, `backend/services/result_service.go`.

Corroborating test files (not executed for this handoff): `backend/services/cloudinary_service_test.go`, `backend/services/cloudinary_source_test.go`, `backend/services/fee_balance_db_test.go`, `backend/services/fee_service_test.go`, `backend/services/notification_service_test.go`, `backend/services/notification_sms_test.go`, `backend/services/payment_total_db_test.go`, `backend/services/payment_totals_test.go`, `backend/services/result_completion_audit_test.go`, `backend/services/result_publish_test.go`, `backend/services/result_remark_test.go`, `backend/services/result_service_test.go`.

### `backend/models`

Source files: `backend/models/academic.go`, `backend/models/feedback.go`, `backend/models/parent.go`, `backend/models/payments.go`, `backend/models/result.go`, `backend/models/students.go`, `backend/models/teacher.go`.

Corroborating test files (not executed for this handoff): `backend/models/students_test.go`.

### `backend/helpers`

Source files: `backend/helpers/academic.go`, `backend/helpers/admin_credentials.go`, `backend/helpers/hash.go`, `backend/helpers/jwt.go`, `backend/helpers/money.go`, `backend/helpers/notify.go`, `backend/helpers/phone.go`, `backend/helpers/regnumber.go`, `backend/helpers/response.go`, `backend/helpers/roles.go`, `backend/helpers/server.go`, `backend/helpers/static_files.go`, `backend/helpers/token.go`.

Corroborating test files (not executed for this handoff): `backend/helpers/academic_classes_test.go`, `backend/helpers/academic_window_test.go`, `backend/helpers/hash_test.go`, `backend/helpers/jwt_audit_test.go`, `backend/helpers/money_test.go`, `backend/helpers/phone_test.go`, `backend/helpers/regnumber_db_test.go`, `backend/helpers/regnumber_sql_test.go`, `backend/helpers/regnumber_test.go`, `backend/helpers/roles_test.go`, `backend/helpers/server_test.go`, `backend/helpers/static_files_test.go`.

### `backend/middleware`

Source files: `backend/middleware/auth.go`, `backend/middleware/login_ratelimit.go`, `backend/middleware/security.go`.

Corroborating test files (not executed for this handoff): `backend/middleware/auth_test.go`, `backend/middleware/login_ratelimit_test.go`, `backend/middleware/security_test.go`.

### `backend/database`

Source files: `backend/database/db.go`, `backend/database/migrate.go`.

Corroborating test files (not executed for this handoff): `backend/database/config_security_audit_test.go`, `backend/database/migrate_rebaseline_test.go`.

### `backend/migrations`

Source files: `backend/migrations/001_core_tables.sql`, `backend/migrations/002_academic_structure.sql`, `backend/migrations/003_parent_child_relationships.sql`, `backend/migrations/004_result_publication_tracking.sql`, `backend/migrations/005_teacher_attendance.sql`, `backend/migrations/006_seed_data.sql`, `backend/migrations/007_jwt_sessions.sql`, `backend/migrations/008_class_structure_simplification.sql`, `backend/migrations/009_student_lifecycle_and_promotion.sql`, `backend/migrations/010_payments_paystack_and_fees.sql`, `backend/migrations/011_admin_credential_overrides.sql`, `backend/migrations/012_result_deletion_audit.sql`, `backend/migrations/013_profile_and_departure.sql`, `backend/migrations/014_public_student_registration.sql`, `backend/migrations/015_departure_history_and_indexes.sql`, `backend/migrations/016_registration_window.sql`, `backend/migrations/017_restore_official_classes.sql`, `backend/migrations/018_result_remarks.sql`, `backend/migrations/019_teacher_assignments_and_attendance_audit.sql`, `backend/migrations/020_public_feedback.sql`, `backend/migrations/021_restore_official_class_list.sql`, `backend/migrations/022_add_payment_approval_status.sql`, `backend/migrations/023_sms_notifications.sql`, `backend/migrations/024_restore_official_class_list.sql`, `backend/migrations/README.md`, `backend/migrations/embed.go`.

### `backend/email`

Source files: `backend/email/brevo.go`, `backend/email/mailer.go`.

Corroborating test files (not executed for this handoff): `backend/email/brevo_test.go`.

### `backend/sms`

Source files: `backend/sms/brevo.go`, `backend/sms/outbox.go`, `backend/sms/sms.go`.

Corroborating test files (not executed for this handoff): `backend/sms/outbox_claim_audit_test.go`, `backend/sms/outbox_test.go`, `backend/sms/sms_test.go`.

### `frontend/static/js`

Source files: `frontend/static/js/dashboard.js`, `frontend/static/js/footer-doodles.js`, `frontend/static/js/notify.js`, `frontend/static/js/register.js`.

### `frontend/static/assets/js`

Source files: `frontend/static/assets/js/login-scene.js`.

### `frontend/static/assets/css`

Source files: `frontend/static/assets/css/dashboard.css`, `frontend/static/assets/css/global.css`, `frontend/static/assets/css/login.css`, `frontend/static/assets/css/media.css`, `frontend/static/assets/css/page.css`, `frontend/static/assets/css/print.css`.

### Root/runtime and non-production material

`backend/main.go` is the production router; `backend/go.mod`/`go.sum` define dependencies. Root `code.sh` is scaffolding, not executed route authority. `backend/tmp_rccu_render/main.go` is a fixture rendering utility, not the production page inventory. `backend/audit_browser.cjs`, `backend/audit_logout.cjs` and root-level backend test files are verification utilities; they were not run. Existing `PRODUCTION_AUDIT_FINAL.md` and README prose were not used to establish features. Design screenshot files at repository root were not copied or treated as implemented screens. `frontend/static/assets/vendor/three.module.min.js` is a bundled decorative dependency.

SQL migration topics: core identities/payments/results/sessions; academic sessions/terms/classes/subjects; parent-child links; publication/audit records; teacher attendance; class seed/restoration; JWT session upgrades; student lifecycle/promotion; Paystack/fees; admin credential overrides; result deletion audit; profile/departure data; pending public registration; admission window; term remarks; teacher assignments/attendance audit; public feedback; payment approval; SMS consent/outbox. Migrations were not executed.

## EXISTING — repository image asset index (paths only)

These are repository assets, not an assertion that every file is rendered. Gallery/home/timetable templates determine actual usage. No image bytes, private uploads or photographs are included in the handoff. Public content should be reviewed for appropriate image use before new Figma production assets are chosen.

- `frontend/static/assets/img/1.png`
- `frontend/static/assets/img/2.png`
- `frontend/static/assets/img/3.png`
- `frontend/static/assets/img/Rcculogo.png`
- `frontend/static/assets/img/___1_-removebg-preview.png`
- `frontend/static/assets/img/calender.jpg`
- `frontend/static/assets/img/characters/student-boy.png`
- `frontend/static/assets/img/characters/student-girl.png`
- `frontend/static/assets/img/curriculum.jpg`
- `frontend/static/assets/img/default-avatar.svg`
- `frontend/static/assets/img/favicon-256x256.png`
- `frontend/static/assets/img/footer-hand.svg`
- `frontend/static/assets/img/pngwing.com.png`
- `frontend/static/assets/img/proprietor.jpg`
- `frontend/static/assets/img/student_background.jpg`
- `frontend/static/assets/img/student_in_class.jpg`
- `frontend/static/assets/img/sudent_Pratical.jpeg`
- `frontend/static/assets/img/sudent_Pratical1.jpeg`
- `frontend/static/assets/img/sudent_Pratical2.jpeg`
- `frontend/static/assets/img/sudent_Pratical3.jpeg`
- `frontend/static/assets/img/sudent_Pratical4.jpeg`
- `frontend/static/assets/img/sudent_Pratical5.jpeg`
- `frontend/static/assets/img/sudent_Pratical6.jpeg`
- `frontend/static/assets/img/timetable.jpg`
- `frontend/static/assets/img/timetable1.jpg`

## Verification and limits

The page table was generated from actual registrations, then mapped through render functions; every content template has a page consumer. Shared layouts/partial are explicitly excluded from the 35-content-template count. Every guarded role page and direct public PageHandler GET registration is represented. Route methods and role guards were independently catalogued, with handler ownership restrictions added above. The ZIP is required to contain exactly the ten named Markdown documents and no source, fixture, configuration, uploaded image or script files.

Live provider delivery, real class/session configuration, populated records, deployed routing and actual rendered pixel behavior cannot be verified by source inspection alone. Existing test files are supporting source, not a claim that tests passed in this task. The redesign must not invent live content or treat proposed capabilities as implemented.

