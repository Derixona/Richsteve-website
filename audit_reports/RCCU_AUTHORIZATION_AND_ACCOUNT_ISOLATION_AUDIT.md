# RCCU Security & Authorization Audit (Phase 30.1)

## 1. Authentication Architecture
- **JWT Session Enforcement (`backend/helpers/jwt.go`):** Tokens are signed using HMAC-SHA256 with `JWT_SECRET`. Tokens are transmitted via `HttpOnly`, `SameSite=Lax` cookies, with `Secure` flag enforced in production (`r.TLS != nil` or `X-Forwarded-Proto: https`).
- **Rate Limiting (`backend/middleware/login_ratelimit.go`):** Strict exponential lockout enforced on `/login` to thwart brute-force password guessing.
- **Student Onboarding Guard (`backend/middleware/auth.go`):** Unverified student logins are barred from standard dashboards until mandatory password updates and passport photograph uploads are satisfied.

---

## 2. Authorization Matrix (Role-Based Access Control)

| Resource / Action | Admin | Admin Staff | Class Teacher | Subject Teacher | Student | Parent / Guardian |
|---|---|---|---|---|---|---|
| **View Private Dashboard** | ALLOWED | ALLOWED | ALLOWED | ALLOWED | ALLOWED (Self only) | ALLOWED (Linked only) |
| **View Student Profile** | ALLOWED | ALLOWED | ALLOWED (Assigned class) | DENIED | ALLOWED (Self only) | ALLOWED (Linked child) |
| **Edit Student Profile** | ALLOWED | ALLOWED | DENIED | DENIED | CONDITIONALLY (Contact Info) | DENIED |
| **Class Teacher Assignment** | ALLOWED | DENIED | DENIED | DENIED | DENIED | DENIED |
| **Daily Attendance Recording** | DENIED | DENIED | ALLOWED (Assigned class) | DENIED | DENIED | DENIED |
| **Enter / Modify CA Scores** | DENIED | DENIED | DENIED | ALLOWED (Assigned subject) | DENIED | DENIED |
| **Review Class CA** | DENIED | DENIED | ALLOWED (Assigned class) | DENIED | DENIED | DENIED |
| **Publish Class Results** | DENIED | DENIED | ALLOWED (Assigned class) | DENIED | DENIED | DENIED |
| **View Published Results** | ALLOWED | ALLOWED | ALLOWED (Assigned class) | ALLOWED (Assigned subject) | ALLOWED (If fees cleared) | ALLOWED (If fees cleared) |
| **View Restricted Results (Debt)** | ALLOWED | ALLOWED | ALLOWED | ALLOWED | **DENIED (403 Forbidden)** | **DENIED (403 Forbidden)** |
| **Create Digital Notice** | ALLOWED | ALLOWED | ALLOWED | ALLOWED | DENIED | DENIED |
| **Initialize Online Payment** | DENIED | DENIED | DENIED | DENIED | ALLOWED (Self debt) | ALLOWED (Child debt) |
| **Export Financial Records** | ALLOWED | DENIED | DENIED | DENIED | DENIED | DENIED |

---

## 3. IDOR & Broken Object Level Authorization (BOLA) Findings

1. **Student Record Access (`GET /student/result`, `GET /student/payment-history`):**
   - **Status:** **SECURE (Verified)**. The backend extracts `student_id` strictly from the server-side JWT claims. Any external query parameter or request body attempting to substitute another student ID is completely ignored.
2. **Class Teacher Assignment Isolation (`POST /result/publish`, `GET /teacher/my-class`):**
   - **Status:** **SECURE (Verified)**. The backend checks `TeacherIsClassTeacher(db, teacherID, classID)`. If a teacher alters `class_id` in an API payload to publish results for an unassigned class, the server immediately rejects the write with `403 Forbidden`.
3. **Continuous Assessment Subject Isolation (`POST /teacher/ca/save`):**
   - **Status:** **SECURE (Verified)**. Server verifies teacher's explicit assignment in `teacher_subject_assignments` for that specific subject and class. Unauthorized subject edits return `403 Forbidden`.
4. **Parent Multi-Child Verification (`GET /result/child-results`):**
   - **Status:** **SECURE (Verified)**. Backend executes `SELECT 1 FROM parent_children WHERE parent_id = $1 AND student_id = $2`. Parents cannot query academic results or fee records of unrelated students by cycling student IDs.
5. **Indebted Student Result Protection:**
   - **Status:** **SECURE (Verified)**. Both `/result/my-results` and `/result/child-results` invoke `services.OutstandingForStudent`. If `balance.Outstanding > 0`, the server refuses the payload with `403` and returns zero result data.

