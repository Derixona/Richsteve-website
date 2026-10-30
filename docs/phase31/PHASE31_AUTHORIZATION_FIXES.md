# Phase 31 — Authorization and Account Isolation Hardening

**Project:** Richsteve Academy (RCCU) School Management System  
**Document:** Authorization, RBAC, and Cross-Account Isolation Specification  
**Location:** [`backend/handlers/authz.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/authz.go), [`backend/middleware/auth.go`](file:///home/learn2earnlab/Richsteve-website/backend/middleware/auth.go)  
**Tests:** [`backend/handlers/authorization_remediation_test.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/authorization_remediation_test.go)  

---

## 1. Threat Model & Isolation Principles

To prevent Broken Object Level Authorization (BOLA / IDOR) and privilege escalation attacks, the following isolation invariants are strictly enforced across all HTTP handlers and database queries:

```
                      +-----------------------------+
                      |   Incoming HTTP Request     |
                      +--------------+--------------+
                                     |
                                     v
                      +-----------------------------+
                      |  JWT Authentication MW      |
                      |  Extract UserID & Role      |
                      +--------------+--------------+
                                     |
         +---------------------------+---------------------------+
         |                           |                           |
         v                           v                           v
+-----------------+         +-----------------+         +-----------------+
| Student Context |         | Teacher Context |         | Parent Context  |
|                 |         |                 |         |                 |
| - Own ID Only   |         | - Assigned Class|         | - Linked Child  |
| - Debt Gates    |         |   (Class Teacher|           Only in         |
| - Onboard Check |         | - Assigned Subj |           parent_children |
+-----------------+         |   (Subject Tchr)|         +-----------------+
                            +-----------------+
```

---

## 2. Invariant Specifications

### A. Student-to-Student Isolation
- **Rule:** A student authenticated with JWT `userID = X` can NEVER read or modify student records where `id != X`.
- **Enforcement:**
  - In [`backend/handlers/authz.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/authz.go#L13-L37), `canAccessStudent(db, r, studentID)` returns `true` for `role == "student"` if and only if `middleware.UserIDFromContext(r) == studentID`.
  - In [`backend/handlers/student.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/student.go#L92-L113), `GetStudentByID` immediately rejects non-matching IDs with `403 Forbidden`.
  - In `UpdateStudent` ([`student.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/student.go#L118-L153)), the update query binds directly to `userID` from context:
    ```sql
    UPDATE students SET full_name = $1, phone_number = $2 WHERE id = $3
    ```
    ignoring any rogue student ID in the payload.
  - In [`backend/handlers/result.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/result.go#L800-L850) (`GetStudentResults`), the student ID is strictly derived from `middleware.UserIDFromContext(r)`.
  - In [`backend/handlers/student_attendance.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/student_attendance.go#L235-L270) (`GetStudentMyAttendance`), the caller's student ID is derived from context, preventing students from inspecting peer streaks or absences.

### B. Teacher-to-Teacher and Academic Duty Isolation
- **Class Teacher Responsibilities:**
  - Assigned dynamically via `class_teacher_assignments (teacher_id, class_id)`.
  - Only the assigned Class Teacher may view class-wide dossiers in `/teacher/my-class`.
  - Only the assigned Class Teacher may compile and publish term results for that class via `/result/publish`. Administrators and staff cannot publish class results directly (they review and approve).
- **Subject Teacher Responsibilities:**
  - Assigned dynamically via `teacher_assignments (teacher_id, class_id, subject_id)`.
  - Continuous Assessment entry (`SaveStudentCAScore` in [`continuous_assessment.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/continuous_assessment.go#L265-L300)) verifies:
    ```sql
    SELECT EXISTS(
      SELECT 1 FROM teacher_assignments 
      WHERE teacher_id = $1 AND class_id = $2 AND subject_id = $3
    )
    ```
  - Unassigned teachers attempting to insert or alter CA marks receive `403 Forbidden: "You are not assigned to enter CA scores for this class and subject"`.

### C. Parent-to-Child Relationship Verification
- **Rule:** A parent account cannot browse or view results, attendance, or fees for any child not explicitly mapped in `parent_children`.
- **Enforcement:**
  - In [`backend/handlers/authz.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/authz.go#L25-L35):
    ```sql
    SELECT COUNT(*) FROM parent_children WHERE parent_id = $1 AND student_id = $2
    ```
  - In [`backend/handlers/result.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/result.go#L860-L920) (`GetParentChildResults`), the handler verifies that `childID` from query string is linked to the authenticated parent in `parent_children`. If not linked, `403 Forbidden` is returned.
  - If the child has outstanding fees, the parent is blocked with:
    `"You are unable to view your child's result. Contact the admin office for more details."`

### D. Administrative Staff Isolation
- **Rule:** Staff accounts (`role == "staff"`) possess academic and operational view/edit capabilities but cannot execute administrative privilege elevation, secret configuration alterations, or deletion of parent accounts.
- **Enforcement:**
  - System settings and deletion endpoints are guarded with `middleware.RequireRole("admin")`.

---

## 3. Automated Verification Evidence

The dedicated test suite [`backend/handlers/authorization_remediation_test.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/authorization_remediation_test.go) executes the following verification scenarios:

```
=== RUN   TestStage31_AuthorizationAndAccountIsolation
=== RUN   TestStage31_AuthorizationAndAccountIsolation/Student_cannot_access_other_student_record
=== RUN   TestStage31_AuthorizationAndAccountIsolation/Teacher_cannot_access_other_teacher_record
=== RUN   TestStage31_AuthorizationAndAccountIsolation/Parent_cannot_access_unlinked_child_record
=== RUN   TestStage31_AuthorizationAndAccountIsolation/Parent_can_access_verified_linked_child
=== RUN   TestStage31_AuthorizationAndAccountIsolation/Admin_and_Staff_can_access_any_student_record
--- PASS: TestStage31_AuthorizationAndAccountIsolation (0.00s)
=== RUN   TestStage31_CAScoreLimitsAndPermissions
=== RUN   TestStage31_CAScoreLimitsAndPermissions/CA_score_greater_than_30_rejected
=== RUN   TestStage31_CAScoreLimitsAndPermissions/Negative_CA_score_rejected
=== RUN   TestStage31_CAScoreLimitsAndPermissions/Teacher_not_assigned_to_subject_rejected_with_403
--- PASS: TestStage31_CAScoreLimitsAndPermissions (0.00s)
PASS
ok      school-backend/handlers 0.018s
```

