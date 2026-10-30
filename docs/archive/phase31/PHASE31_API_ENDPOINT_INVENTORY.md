# Phase 31 — Complete Backend API Endpoint Inventory

**Project:** Richsteve Academy (RCCU) School Management System  
**Router:** Gorilla Mux (`github.com/gorilla/mux`)  
**Router Registry:** [`backend/main.go`](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L300-L500)  

---

## 1. Authentication & System Endpoints

| Method | Endpoint | Handler | Access Guard | Description |
| :--- | :--- | :--- | :--- | :--- |
| `GET` | `/health` | `HealthCheck` | Public | Server uptime and Neon DB ping |
| `POST` | `/api/login` | `UnifiedLogin` | Public | Multi-role credential check & JWT issuance |
| `POST` | `/api/register` | `RegisterStudent` | Public | Public student admission registration |
| `POST` | `/api/register-parent` | `RegisterParent` | Public | Automatic/explicit parent account creation |
| `POST` | `/api/logout` | `Logout` | Authenticated | Revokes current JWT session |
| `POST` | `/api/change-password` | `ChangePassword` | Authenticated | Password strength check & first-login clearance |
| `GET` | `/api/student/onboarding-status` | `GetOnboardingStatus` | Student | Scenario A vs Scenario B inspection |
| `POST` | `/api/student/upload-passport` | `UploadPassport` | Student | Uploads square photo (Cloudinary/local) |

---

## 2. Academic Management & Results

| Method | Endpoint | Handler | Access Guard | Description |
| :--- | :--- | :--- | :--- | :--- |
| `POST` | `/admin/class-teacher-assignment` | `AssignClassTeacher` | Admin Only | Assigns a teacher as Class Teacher |
| `GET` | `/teacher/my-class` | `GetMyClass` | Teacher (Class Tchr) | Roster of assigned class students |
| `GET` | `/teacher/ca/classes` | `GetCAClasses` | Teacher | Classes available for CA score recording |
| `GET` | `/teacher/ca/students` | `GetCAClassStudents` | Teacher | Class student list with CA entry indicators |
| `GET` | `/teacher/ca/entry` | `GetStudentCAEntry` | Teacher | Subject-by-subject CA breakdown for student |
| `POST` | `/teacher/ca/save` | `SaveStudentCAScore` | Teacher (Subject Tchr) | Saves CA score (max 30, assigned subject only) |
| `GET` | `/teacher/ca/review` | `GetClassCAReview` | Teacher (Class Tchr) | Class-wide CA score matrix |
| `POST` | `/result/save-batch` | `SaveSubjectResults` | Teacher (Subject Tchr) | Batch entry for exam and CA marks |
| `POST` | `/result/compile` | `CompileResults` | Teacher (Class Tchr) | Compiles total scores, ranks, and remarks |
| `POST` | `/result/publish` | `PublishResults` | Teacher (Class Tchr) | Publishes compiled result sheet for a class |
| `GET` | `/result/my-results` | `GetStudentResults` | Student (Debt-Free) | Renders official report card |
| `GET` | `/parent/child-results` | `GetParentChildResults` | Parent (Debt-Free) | Renders verified child's report card |

---

## 3. Attendance & Digital Noticeboard

| Method | Endpoint | Handler | Access Guard | Description |
| :--- | :--- | :--- | :--- | :--- |
| `POST` | `/teacher/attendance/save` | `SaveClassAttendance` | Teacher (Class Tchr) | Records morning/closing attendance |
| `GET` | `/teacher/attendance/records` | `GetClassAttendanceRecords` | Teacher, Staff, Admin | Class attendance history & monthly matrix |
| `GET` | `/student/my-attendance` | `GetStudentMyAttendance` | Student, Parent (Child) | Calendar streaks, present/absent days |
| `GET` | `/api/notices` | `GetNotices` | Authenticated | Non-expired notices (7-day window) |
| `POST` | `/api/notices` | `CreateNotice` | Admin, Staff, Teacher | Creates 7-day auto-expiring notice |
| `PUT` | `/api/notices/{id}` | `UpdateNotice` | Author, Admin | Edits active notice |
| `DELETE` | `/api/notices/{id}` | `DeleteNotice` | Author, Admin | Archives notice |

---

## 4. Financial & Payment Processing

| Method | Endpoint | Handler | Access Guard | Description |
| :--- | :--- | :--- | :--- | :--- |
| `GET` | `/payment/outstanding` | `GetOutstandingFees` | Student, Parent | Computes current term fee debt |
| `POST` | `/payment/initialize` | `InitializePayment` | Student, Parent | Initializes Paystack checkout transaction |
| `GET` | `/payment/verify` | `VerifyPayment` | Authenticated | Verifies transaction reference |
| `POST` | `/payment/webhook` | `PaymentWebhook` | Public (Paystack IP/Sig)| Instant server-to-server payment credit |
| `POST` | `/admin/payment/approve` | `ApprovePayment` | Admin | Manual override / teller payment approval |
| `GET` | `/api/payments/export` | `ExportPayments` | Admin | Generates CSV or ZIP export of payment records |

