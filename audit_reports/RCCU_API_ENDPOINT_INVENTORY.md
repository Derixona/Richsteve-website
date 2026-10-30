# RCCU Complete API Endpoint Inventory

| HTTP Method | URL Path | Backend Handler | Source File | Auth Role | Database Operations | External Services |
|---|---|---|---|---|---|---|
| `POST` | `/login` | `authHandler.Login` | `backend/handlers/auth.go` | Public (Rate Limited) | `SELECT users, students, teachers, parents` | None |
| `POST` | `/logout` | `authHandler.Logout` | `backend/handlers/auth.go` | Authenticated | Clears cookies/tokens | None |
| `GET` | `/health` | `handlers.Health` | `backend/handlers/health.go` | Public | Ping DB | None |
| `POST` | `/register` | `registrationHandler.Register` | `backend/handlers/registration.go` | Public | `INSERT students` | Cloudinary, Brevo SMS |
| `POST` | `/feedback` | `pageHandler.Feedback` | `backend/handlers/feedback.go` | Public | `INSERT visitor_feedback` | Brevo Email |
| `GET` | `/admin/students` | `pageHandler.Students` | `backend/handlers/pages.go` | Admin | `SELECT students` | None |
| `POST` | `/admin/teachers` | `teacherHandler.CreateTeacher` | `backend/handlers/teachers.go` | Admin | `INSERT teachers, users` | Brevo Email |
| `GET` | `/admin/teachers` | `pageHandler.Teachers` | `backend/handlers/pages.go` | Admin | `SELECT teachers` | None |
| `POST` | `/admin/classes` | `classHandler.CreateClass` | `backend/handlers/class_management.go` | Admin | `INSERT classes` | None |
| `POST` | `/admin/academic-sessions` | `sessionHandler.CreateSession` | `backend/handlers/academic_session.go` | Admin | `INSERT academic_sessions` | None |
| `POST` | `/admin/fees` | `feeHandler.CreateFee` | `backend/handlers/fee_structure.go` | Admin | `INSERT fee_structures` | None |
| `POST` | `/admin/class-teacher-assignment` | `AssignClassTeacher` | `backend/handlers/teacher_assignments.go` | Admin | `INSERT class_teacher_assignments` | None |
| `GET` | `/admin/class-teacher-assignments` | `GetClassTeacherAssignments` | `backend/handlers/teacher_assignments.go` | Admin | `SELECT class_teacher_assignments` | None |
| `GET` | `/teacher/my-class` | `GetMyClass` | `backend/handlers/teacher_assignments.go` | Teacher (Class) | `SELECT students WHERE class_id = ...` | None |
| `GET` | `/teacher/role-status` | `GetTeacherRoleStatus` | `backend/handlers/teacher_assignments.go` | Teacher | `SELECT class_teacher_assignments` | None |
| `POST` | `/teacher/attendance/save` | `SaveClassAttendance` | `backend/handlers/student_attendance.go` | Teacher (Class) | `INSERT INTO student_attendance` | None |
| `GET` | `/teacher/attendance/records` | `GetClassAttendanceRecords` | `backend/handlers/student_attendance.go` | Teacher (Class) | `SELECT student_attendance` | None |
| `GET` | `/student/my-attendance` | `GetStudentMyAttendance` | `backend/handlers/student_attendance.go` | Student | `SELECT student_attendance WHERE student_id = ...` | None |
| `GET` | `/teacher/ca/classes` | `GetCAClasses` | `backend/handlers/continuous_assessment.go` | Teacher | `SELECT classes, student_counts` | None |
| `GET` | `/teacher/ca/students` | `GetCAClassStudents` | `backend/handlers/continuous_assessment.go` | Teacher | `SELECT students WHERE class_id = ...` | None |
| `GET` | `/teacher/ca/student-entry` | `GetStudentCAEntry` | `backend/handlers/continuous_assessment.go` | Teacher | `SELECT subjects, ca_scores` | None |
| `POST` | `/teacher/ca/save` | `SaveStudentCAScore` | `backend/handlers/continuous_assessment.go` | Teacher (Subject) | `INSERT/UPDATE continuous_assessments` | None |
| `GET` | `/teacher/ca/class-review` | `GetClassCAReview` | `backend/handlers/continuous_assessment.go` | Teacher (Class) | `SELECT continuous_assessments BY subject` | None |
| `POST` | `/result/publish` | `PublishResults` | `backend/handlers/result.go` | Teacher (Class) | `UPDATE results SET is_published = true` | Brevo SMS |
| `GET` | `/result/my-results` | `GetStudentResults` | `backend/handlers/result.go` | Student | Checks fee balance, `SELECT results` | None |
| `GET` | `/result/child-results` | `GetParentChildResults` | `backend/handlers/result.go` | Parent | Checks fee balance, `SELECT results` | None |
| `GET` | `/api/notices` | `GetNotices` | `backend/handlers/notices.go` | Authenticated | `SELECT notices WHERE expires_at > NOW()` | None |
| `POST` | `/api/notices` | `CreateNotice` | `backend/handlers/notices.go` | Admin, Staff, Teacher | `INSERT notices` (auto +7 days) | None |
| `POST` | `/payment/initialize` | `paymentHandler.InitializePayment` | `backend/handlers/payment.go` | Student, Parent | `INSERT payments` | Paystack Standard API |
| `POST` | `/payment/webhook` | `paymentHandler.HandleWebhook` | `backend/handlers/payment_webhook.go` | Public (HMAC Verified) | `UPDATE payments` | Paystack Webhook Signature |
| `GET` | `/payment/export` | `paymentHandler.ExportPayments` | `backend/handlers/payment_export.go` | Admin | `SELECT payments` | CSV / ZIP Generator |

