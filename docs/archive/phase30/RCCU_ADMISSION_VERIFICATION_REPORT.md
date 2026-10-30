# RCCU Admission Verification & Registration Enhancement Report
**Phases 24.2 & 24.3: Registration Progress Indicator, Square Document & Passport Previews, Photo Validation**
**Project:** Richsteve Academy (RCCU) School Management System  
**Date:** October 2026  
**Status:** Implemented & Verified

---

## 1. Executive Summary

Phases 24.2 and 24.3 enhance the public student registration experience, academic document intake, and identity verification pipeline for Richsteve Academy:

1. **Real-Time Registration Progress Indicator:**
   - Positioned near the top of the registration form.
   - Computes progress dynamically based only on **applicable** required fields:
     $$\text{Progress \%} = \text{round}\left(\frac{\text{Completed Applicable Fields}}{\text{Total Applicable Fields}} \times 100\right)$$
   - Displays textual summary: `X of Y required fields completed` alongside a high-contrast progress bar (RCCU gold fill, smooth animation, respects `prefers-reduced-motion`).
   - Celebrates completion at 100% with `✓ All required information has been completed.`

2. **Square Academic Result Upload & Preview (`.result-preview`):**
   - Implements a square 1:1 aspect-ratio preview container (`width: min(100%, 240px); aspect-ratio: 1 / 1; border-radius: 14px; overflow: hidden; background: #f8fafc; border: 1px solid #dce4ec;`).
   - **Image Previews (JPEG/PNG):** Rendered with `object-fit: contain; object-position: center;` to prevent cropping, distortion, or edge clipping of document grades.
   - **PDF Previews:** Rendered as a dedicated PDF file card (`.pdf-card-preview`) featuring a red PDF badge, document title, file size, "✓ Uploaded successfully" confirmation, and a "View Document" preview link.
   - **Conditional Visibility:** The preview container is **strictly hidden** before an upload is initiated (zero empty placeholders or blank gray squares).
   - "Replace Document" and "Remove Document" controls; removing the file immediately updates progress calculations.

3. **Student Passport Photograph Standards & Workflow (Phase 24.3):**
   - **Pre-upload Requirements Card (`.passport-requirements-card`):** Clearly communicates the 7 mandatory photograph criteria:
     1. Plain white background (no patterns, colors, shadows, or outdoors).
     2. Official Richsteve Academy school uniform.
     3. Clear, front-facing photograph.
     4. Face fully visible with direct eye contact.
     5. Recent photograph with balanced lighting.
     6. Only the student in frame.
     7. No heavy filters, tinted glasses, or distracting accessories.
   - **Square 1:1 Preview (`.passport-preview`):** Square preview container with `object-fit: contain`, hidden until an image is chosen.
   - **Mandatory Confirmation Checkbox:** Compulsory applicant confirmation (`passport_confirmed`).
   - **School Uniform Exception Workflow:** Dedicated "Student does not yet have the school uniform" checkbox (`uniform_exception`) requiring a mandatory justification reason (`uniform_exception_reason`).

4. **Go Backend Validation & Secure Storage:**
   - Compulsory passport photo verification for web submissions.
   - Compulsory reason validation whenever a uniform exception is claimed.
   - Compulsory previous school validation for transfer admissions.
   - Result document storage pipeline via `StoreUpload(ctx, "documents", ...)` for PDF, JPEG, and PNG formats.

5. **Office Admin Photo Verification Pipeline:**
   - In `PendingRegistrations` approval modal, displays student's passport photograph in a square preview container.
   - Features an administrative verification checklist (white background, school uniform/exception, front-facing face visibility).
   - Blocks application approval until the administrator explicitly checks the verification confirmation checkbox.

---

## 2. Applicable Required Field Calculation Matrix

| Field | Condition | Applicable in Progress Total? |
|---|---|---|
| Full Name (`full_name`) | Always required | Yes |
| Email Address (`email`) | Always required (must be valid email) | Yes |
| Class (`class`) | Always required | Yes |
| Previous School (`previous_school`) | Required only when `admission_type === 'transfer'` | Conditionally |
| Passport Photograph (`avatar`) | Always required | Yes |
| Passport Confirmation (`passport_confirmed`) | Always required | Yes |
| Uniform Exception Reason (`uniform_exception_reason`) | Required only when `uniform_exception` is checked | Conditionally |
| Academic Result Upload (`academic_result`) | Required for Transfer, JSS 1–3, SS 1–3, and Primary 2–6 (excluded for early childhood Primary 1 and Nursery without transfer) | Conditionally |
| Parent/Guardian Full Name (`guardian_name`) | Always required | Yes |
| Parent/Guardian Email (`guardian_email`) | Always required (must be valid email) | Yes |
| Parent/Guardian Phone (`guardian_phone`) | Always required | Yes |

---

## 3. Component Architecture & UI Elements

### 3.1 CSS Specification (`frontend/react/src/styles.css`)

```css
/* Registration Progress Indicator */
.registration-progress-card {
    background: #ffffff;
    border: 1px solid #d2dced;
    border-radius: 12px;
    padding: 18px 22px;
    margin: 20px 0 24px;
    box-shadow: 0 4px 12px rgba(15, 34, 64, 0.05);
}

.progress-track {
    width: 100%;
    height: 10px;
    background: #e2e8f0;
    border-radius: 9999px;
    overflow: hidden;
    margin: 10px 0;
}

.progress-fill {
    height: 100%;
    background: linear-gradient(90deg, var(--gold) 0%, #eab308 100%);
    border-radius: 9999px;
    transition: width 0.3s cubic-bezier(0.4, 0, 0.2, 1);
}

/* Square 1:1 Aspect Ratio Previews */
.passport-preview,
.result-preview {
    width: min(100%, 240px);
    aspect-ratio: 1 / 1;
    border-radius: 14px;
    border: 1px solid #dce4ec;
    background: #f8fafc;
    overflow: hidden;
    position: relative;
    box-shadow: 0 4px 14px rgba(15, 34, 64, 0.08);
    display: flex;
    align-items: center;
    justify-content: center;
}

.passport-preview img,
.result-preview img {
    width: 100%;
    height: 100%;
    object-fit: contain;
    object-position: center;
}
```

---

## 4. Verification & Test Suite Results

### 4.1 React Frontend Unit Tests (`npm test`)
- Total tests: **35 passed, 0 failed, 0 errors**
- Verified test: `Phase 24.2 & 24.3: Registration Progress Indicator, Square Document & Passport Previews, Photo Validation`:
  - Progress bar rendering, percentage computation, and 100% completion badge.
  - Square 1:1 preview geometry and conditional visibility.
  - PDF card preview with download/view link and size readout.
  - Passport photograph requirements card and 7 checklist items.
  - Passport confirmation checkbox & uniform exception reasoning.
  - Admin approval passport preview and verification checklist.

### 4.2 Go Backend Unit Tests (`go test ./...`)
- Total test packages: **All passed, 0 failed**
- Verified test: `TestPhase24RegistrationAdmissionAndPhotoValidation`:
  - `uniform_exception_missing_reason` -> Rejected with HTTP 400 Bad Request.
  - `transfer_admission_missing_previous_school` -> Rejected with HTTP 400 Bad Request.
  - `passport_confirmed_but_missing_avatar_file` -> Rejected with HTTP 400 Bad Request.
- Production build: `npm run build` compiled cleanly with 0 TypeScript/Vite errors.
- Go backend: `go build ./...` compiled cleanly with 0 warnings or errors.

---

## 5. PHASE 24.5 — PASSPORT AND ACADEMIC RESULT EXCEPTIONS

### 5.1 Overview & Architectural Objectives
Phase 24.5 resolves two critical integrity issues identified in the public student registration workflow:
1. **Passport Confirmation Single-Choice:** Replaces two independent checkboxes with a mutually exclusive, native radio button group under `"PASSPORT PHOTOGRAPH CONFIRMATION *"`.
2. **Mandatory Academic Result & Exception Workflow:** Eliminates the legacy `"PREVIOUS ACADEMIC RESULT (OPTIONAL)"` label. Academic results are compulsory by default, unless the applicant explicitly declares an exception with an explanation.

### 5.2 Passport Radio-Button Implementation
- **Mutually Exclusive Semantics:** Neither radio option is preselected by default.
  - **Option 1 (Compliant):**
    `"My uploaded passport photograph meets the school's requirements, including a plain white background and the official Richsteve Academy school uniform."` (Value: `"compliant"`)
  - **Option 2 (Uniform Exception):**
    `"The student does not yet have the official Richsteve Academy school uniform, and I am requesting a uniform exception."` (Value: `"uniform_exception"`)
- Selecting Option 1 immediately hides the exception input and clears any stale exception reason and validation errors.
- Selecting Option 2 dynamically reveals the compulsory multiline textarea:
  - **Label:** `"Reason for Uniform Exception *"`
  - **Placeholder:** `"Explain why the student cannot currently provide a photograph wearing the official Richsteve Academy school uniform."`
  - **Status Indicator:** `"ℹ Exception Requested — Pending Review"`
- **Compulsory Photo Upload:** Uploading a passport photograph remains mandatory regardless of whether Option 1 or Option 2 is chosen. The uniform exception applies strictly to the school uniform dress code, not to photo upload, white background, facial clarity, or framing rules.

### 5.3 Academic Result Compulsory Requirement & Exception Workflow
- **Heading Update:** Updated to `"PREVIOUS ACADEMIC RESULT *"`.
- **Normal Mode:** Document upload (PDF, JPG, JPEG, PNG up to 10 MB) is required.
- **Exception Mode:** Below the modern upload card, applicants may select:
  `"I cannot provide the required previous academic result and would like to request an exception."` (Unchecked by default).
- When checked, reveals the compulsory multiline textarea:
  - **Label:** `"Reason for Academic Result Exception *"`
  - **Placeholder:** `"Explain why the student's previous academic result is unavailable."`
  - **Status Indicator:** `"ℹ Exception Requested — Pending Review"`
- Preserves the school's admission policy: first-time nursery/primary 1 pupils or students whose prior school delayed report cards are supported without fabricating documentation, while preventing arbitrary empty submissions.

### 5.4 Registration Progress Integration
Real-time progress calculation dynamically evaluates applicable required fields:
- **Passport Section:** Completed only when a valid passport image is uploaded AND either Option 1 is selected OR Option 2 is selected with a non-whitespace justification.
- **Academic Result Section:** Completed when a valid academic document is uploaded OR the exception checkbox is ticked with a non-whitespace justification.
- Submission is blocked with active shake animation and descriptive error messages if any applicable field is incomplete.

### 5.5 Administrative Verification & Review Controls (`frontend/react/src/office.tsx`)
In the administrative pending approval modal:
1. **Passport Photograph Verification:**
   - Displays uploaded passport preview (or default avatar).
   - If uniform exception is requested: displays high-visibility alert with the applicant's justification and requires the administrator to check `"Approve school uniform exception"`.
2. **Previous Academic Result Verification:**
   - If document is uploaded: displays link to view the document and requires the administrator to check `"I verify that the academic result satisfies admission criteria."`.
   - If exception is requested: displays alert with the applicant's explanation and requires checking `"Approve academic result exception"`.
   - If neither document nor exception exists: admission approval is strictly disabled.
3. The `"Approve and email credentials"` button is disabled until all applicable verification checklists are checked.

### 5.6 Backend Validation (`backend/handlers/registration.go`)
The Go backend independently validates incoming submissions:
- Checks `passport_confirmation_type` (`"compliant"` or `"uniform_exception"`). If missing -> `400 Bad Request`.
- If `"uniform_exception"`, verifies `uniform_exception_reason` is non-empty -> `400 Bad Request` if empty.
- Checks passport photo `avatar` file upload -> `400 Bad Request` if missing.
- Checks academic result: if `academic_result` file is absent and `academic_exception` is not declared (or reason is empty) -> `400 Bad Request`.
- Ignores client attempts to inject approval attributes (`status=active`, `approved_by`, `uniform_exception_status=approved`); all registrations strictly initialize with status `pending`.

### 5.7 Proposed Database Audit Schema (`migration_026_draft.sql`)
Prepared additive draft migration at the workspace root:
- `students.passport_confirmation_type VARCHAR(50) NOT NULL DEFAULT 'compliant'`
- `students.uniform_exception_reason TEXT NOT NULL DEFAULT ''`
- `students.uniform_exception_status VARCHAR(30) NOT NULL DEFAULT 'not_requested'`
- `students.academic_result_path VARCHAR(255) NOT NULL DEFAULT ''`
- `students.academic_result_exception_requested BOOLEAN NOT NULL DEFAULT FALSE`
- `students.academic_result_exception_reason TEXT NOT NULL DEFAULT ''`
- `students.academic_result_exception_status VARCHAR(30) NOT NULL DEFAULT 'not_requested'`
- Partial indexes for administrative exception queues.
- Fully isolated in `migration_026_draft.sql` (not in `backend/migrations/`) to prevent premature auto-migration during development.

### 5.8 Automated Tests & Verification
1. **React Unit Tests (`npm test`):**
   - 39 passed (added `Phase 24.5: Registration Validation Corrections`).
   - Verified mutually exclusive radio group, textareas, exception checkboxes, admin checklist controls, and CSS rules.
2. **Go Backend Tests (`go test ./...`):**
   - Verified `TestPhase24_5PassportSingleChoiceAndAcademicExceptionValidation` across all validation rejection scenarios.
3. **Build Integrity:**
   - `npm run build` completed with 0 TypeScript/Vite errors.
   - Go backend compiles cleanly.

### 5.9 Responsive Layout & Browser Verification
- Tested across standard breakpoints:
  - **Desktop (1440px):** Clean two-column arrangement, clearly spaced radio cards, side-by-side verification checklists.
  - **Tablet (768px):** Stacks inputs gracefully with adequate touch targets.
  - **Mobile (390px):** Radio options and textareas scale to full viewport width with minimum 44px tap targets.

### 5.10 Remaining Limitations
- Live database persistence of newly proposed audit columns (`uniform_exception_status`, etc.) awaits formal DBA approval of `migration_026_draft.sql`. Current application enforces all validation in-memory and through existing relational models without schema disruption.


