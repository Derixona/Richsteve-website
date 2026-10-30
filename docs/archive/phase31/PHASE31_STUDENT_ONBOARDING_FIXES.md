# Phase 31 — Student First-Login Security & Onboarding Hardening

**Project:** Richsteve Academy (RCCU) School Management System  
**Document:** First-Time Login Workflow, Passport Photograph Upload, and Password Change Security  
**Location:** [`backend/handlers/student.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/student.go), [`backend/handlers/auth.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/auth.go), [`backend/middleware/auth.go`](file:///home/learn2earnlab/Richsteve-website/backend/middleware/auth.go), [`frontend/react/src/FirstTimeLoginModal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/FirstTimeLoginModal.tsx)  

---

## 1. Onboarding Scenarios & State Machine

Every student account created via public registration or administrative onboarding undergoes strict first-time login enforcement:

```
                            +--------------------------------+
                            |     Student Authenticates      |
                            |       (POST /api/login)        |
                            +---------------+----------------+
                                            |
                                            v
                                 [is_first_login == true?]
                                   /                 \
                             YES  /                   \ NO
                                 v                     v
                +--------------------------------+   +-------------------+
                | Inspect student.avatar_path    |   | Normal Dashboard  |
                +---------------+----------------+   | Access Granted    |
                                |                    +-------------------+
             +------------------+------------------+
             |                                     |
             v                                     v
+-----------------------------+       +-----------------------------+
|         SCENARIO A          |       |         SCENARIO B          |
| Photo exists (from reg.)    |       | Photo missing/empty         |
+-----------------------------+       +-----------------------------+
| REQUIRED ACTIONS:           |       | REQUIRED ACTIONS:           |
| 1. Change Password ONLY     |       | 1. Upload Passport Photo    |
|                             |       | 2. Change Password          |
+-----------------------------+       +-----------------------------+
```

---

## 2. Server-Side Enforcement (Middleware & Handlers)

### A. Endpoint Guard (`RequireStudentOnboardingComplete`)
In [`backend/middleware/auth.go`](file:///home/learn2earnlab/Richsteve-website/backend/middleware/auth.go#L160-L210), any authenticated student request to protected portal features (e.g. results, payments, notices, attendance) is intercepted if `is_first_login = true`:

- **Exempted Paths:**
  - `POST /api/change-password`
  - `POST /api/student/upload-passport`
  - `GET /api/student/onboarding-status`
  - `POST /api/logout`
- **Blocked Paths:** All other API routes return:
  ```json
  {
    "error": "Onboarding required",
    "onboarding_required": true,
    "scenario": "A" or "B"
  }
  ```
  with HTTP `403 Forbidden`.

### B. Password Strength & History
In [`backend/handlers/auth.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/auth.go#L580-L650), `ChangePassword`:
- Minimum length: 8 characters.
- Must include at least 1 uppercase letter, 1 lowercase letter, 1 digit, and 1 special symbol.
- New password cannot match the temporary or default credentials provided at registration.
- After a successful change, `students.is_first_login` is set to `false`.

### C. Passport Upload Validation
- Format: PNG, JPG, JPEG only.
- Dimension check: Square ratio ($1:1$) enforced with maximum file size 2MB.
- Upload destination: Cloudinary secure media storage or local static fallback folder.

---

## 3. UI/UX Workflow & Modal Guarantees

In [`frontend/react/src/FirstTimeLoginModal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/FirstTimeLoginModal.tsx):
- Backdrop is non-dismissible (`backdrop="static"`, Escape key disabled) until all mandatory onboarding steps are confirmed by the backend.
- Scenario A renders clean password fields with liquid gold confirmation.
- Scenario B includes the interactive drag-and-drop avatar uploader with live square preview before unlocking the password submission button.
- Successful completion triggers a smooth reactive toast and redirects the student to the active student dashboard.

