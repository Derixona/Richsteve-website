# Richsteve Academy — Live User Acceptance Test Cases

**Document type:** Pre-delivery UAT / production readiness test plan  
**Version:** 1.0 · **Prepared:** 2026-11-06  
**System:** Richsteve Academy school management website (Go backend, Neon PostgreSQL, Cloudinary, Brevo, Paystack)  
**Execution status:** NOT TESTED — this document is a test plan, not evidence of passing tests.

> **Scope note:** Tests are derived from the intended functionality discussed for Richsteve Academy. Confirm each feature exists and is included in the client contract before execution. Mark missing or out-of-scope capabilities **BLOCKED** or **N/A**, not PASS. Use synthetic student/parent records and authorized test accounts. Payment tests use Paystack test mode; email/SMS tests require explicit approval and controlled recipients.

## 1. Execution rules

- **Statuses:** PASS / FAIL / BLOCKED / NOT TESTED / N/A.
- **Priorities:** P0 = delivery blocker; P1 = high; P2 = normal.
- **Evidence:** Record timestamp, environment, tester, anonymized screenshot/log, expected vs. actual result, defect ticket, retest outcome.
- **Safety:** Do not execute destructive tests, real payments, bulk SMS, or production database migrations without explicit authorization and backup. Use staging for fault injection and load tests.
- **Preconditions:** Approved test accounts for admin, office staff, teacher, student and parent (if implemented); test admission records; Paystack test keys; verified Brevo sender; Cloudinary test assets; documented production domain.

## 2. Test case register

Each test should be executed using **Steps**, and marked PASS only if the **Expected result** is observed and evidence captured.

### A. Deployment and configuration

| ID | Priority | Steps | Expected result | Status |
|---|---|---|---|---|
| ENV-01 | P0 | Open official domain in a clean browser. | Public homepage loads on correct domain. | NOT TESTED |
| ENV-02 | P0 | Open HTTP URL. | Redirects to HTTPS; certificate valid. | NOT TESTED |
| ENV-03 | P0 | Refresh deep links to public and authorized dashboard pages. | No unexpected 404 or blank page. | NOT TESTED |
| ENV-04 | P0 | Inspect deployment environment without exposing secrets. | `APP_ENV=production`, `APP_DEBUG=false`, required vars present. | NOT TESTED |
| ENV-05 | P0 | Inspect migration status and schema version. | All required migrations applied by authorized release step. | NOT TESTED |
| ENV-06 | P0 | Perform authorized read/write test on Neon. | Database connects and data persists. | NOT TESTED |
| ENV-07 | P0 | Check deployment health and error logs. | No critical startup/runtime errors. | NOT TESTED |
| ENV-08 | P1 | Restart service during maintenance window. | Service recovers; existing data intact. | NOT TESTED |
| ENV-09 | P1 | Open site from mobile network and another browser. | Site accessible externally. | NOT TESTED |
| ENV-10 | P0 | Inspect client assets and environment exposure. | No secrets or server credentials exposed. | NOT TESTED |

### B. Public website

| ID | Priority | Steps | Expected result | Status |
|---|---|---|---|---|
| PUB-01 | P1 | Open homepage and inspect branding. | Correct school name, logo, images, typography. | NOT TESTED |
| PUB-02 | P1 | Read proprietor welcome section. | Approved message and photograph/placeholder shown correctly. | NOT TESTED |
| PUB-03 | P1 | Navigate About, Admissions, Gallery and Contact. | Each page displays correct approved content. | NOT TESTED |
| PUB-04 | P1 | Submit contact enquiry with valid data. | Form accepted; enquiry reaches intended recipient/storage. | NOT TESTED |
| PUB-05 | P1 | Submit empty/invalid contact enquiry. | Appropriate validation; no invalid record. | NOT TESTED |
| PUB-06 | P2 | Click navigation, footer and CTA links. | Correct destinations, no broken links. | NOT TESTED |
| PUB-07 | P1 | View gallery on desktop and mobile. | Approved media loads; no broken assets. | NOT TESTED |
| PUB-08 | P0 | Browse public pages while signed out. | No private student, staff or payment data exposed. | NOT TESTED |

### C. Authentication and roles

| ID | Priority | Steps | Expected result | Status |
|---|---|---|---|---|
| AUTH-01 | P0 | Log in as main admin. | Correct dashboard and permissions. | NOT TESTED |
| AUTH-02 | P0 | Log in as office/admin staff. | Correct dashboard; limited permissions. | NOT TESTED |
| AUTH-03 | P0 | Log in as teacher. | Teacher dashboard; authorized data only. | NOT TESTED |
| AUTH-04 | P0 | Log in as student. | Student dashboard; own records only. | NOT TESTED |
| AUTH-05 | P1 | Log in as parent, if implemented. | Linked children only. | NOT TESTED |
| AUTH-06 | P0 | Use wrong password and unknown ID. | Authentication denied; no account enumeration. | NOT TESTED |
| AUTH-07 | P1 | Submit blank/invalid login form. | Clear validation; no login. | NOT TESTED |
| AUTH-08 | P0 | Log out, then revisit protected URL. | Session unusable; access denied. | NOT TESTED |
| AUTH-09 | P0 | Open another role's URL and API endpoint. | Server denies unauthorized access. | NOT TESTED |
| AUTH-10 | P0 | Attempt role change in browser request. | Server-derived role remains authoritative. | NOT TESTED |
| AUTH-11 | P0 | Request password reset, follow link, set new password. | New password works; old one fails. | NOT TESTED |
| AUTH-12 | P0 | Reuse or expire reset/activation link. | Token rejected. | NOT TESTED |
| AUTH-13 | P1 | Wait for session expiry, refresh, retry protected action. | Reauthentication required. | NOT TESTED |
| AUTH-14 | P0 | Inspect auth cookie attributes over HTTPS. | Secure, HttpOnly and appropriate SameSite policy. | NOT TESTED |
| AUTH-15 | P1 | Attempt repeated failed logins with bounded test volume. | Documented abuse protection activates. | NOT TESTED |

### D. Admission and onboarding

| ID | Priority | Steps | Expected result | Status |
|---|---|---|---|---|
| ADM-01 | P0 | Admin closes admission window; open public form. | Closed status shown. | NOT TESTED |
| ADM-02 | P0 | While closed, attempt direct form/API submission. | Backend rejects application. | NOT TESTED |
| ADM-03 | P0 | Admin opens admission window; refresh public form. | Application becomes available. | NOT TESTED |
| ADM-04 | P0 | Submit complete synthetic application. | Application stored and visible to authorized office user. | NOT TESTED |
| ADM-05 | P1 | Submit missing fields, invalid email/phone. | Validation blocks invalid submission. | NOT TESTED |
| ADM-06 | P1 | Submit duplicate application. | Documented duplicate policy enforced. | NOT TESTED |
| ADM-07 | P0 | Upload valid student photo and required documents. | Uploads stored, linked to correct application. | NOT TESTED |
| ADM-08 | P0 | Upload disallowed type/oversized file. | Rejected without unsafe storage. | NOT TESTED |
| ADM-09 | P0 | Admin approves application. | Correct status; activation/notification workflow triggered. | NOT TESTED |
| ADM-10 | P1 | Admin rejects application. | Correct status, reason/audit if supported. | NOT TESTED |
| ADM-11 | P0 | Activate approved student via single-use link. | Student account becomes usable; reuse rejected. | NOT TESTED |
| ADM-12 | P0 | Log in as newly admitted student. | Correct profile, unique registration number. | NOT TESTED |
| ADM-13 | P0 | Restart app and reload admission status. | Admission settings and records persist. | NOT TESTED |
| ADM-14 | P0 | Attempt to read another applicant's documents. | Unauthorized access denied. | NOT TESTED |

### E. Students, teachers, staff and parents

| ID | Priority | Steps | Expected result | Status |
|---|---|---|---|---|
| STU-01 | P0 | Search student by name and registration ID. | Correct student found. | NOT TESTED |
| STU-02 | P0 | View/edit permitted student profile fields. | Changes saved and visible to authorized roles. | NOT TESTED |
| STU-03 | P0 | Assign/change class. | Correct class assignment; historical records preserved. | NOT TESTED |
| STU-04 | P0 | Attempt duplicate registration number. | Uniqueness enforced. | NOT TESTED |
| STU-05 | P0 | Attempt unauthorized student update. | Server rejects request. | NOT TESTED |
| STF-01 | P0 | Create teacher/staff account; log in. | Account works with correct role. | NOT TESTED |
| STF-02 | P0 | Assign teacher to class/subject. | Assignment persists and controls visibility. | NOT TESTED |
| STF-03 | P0 | Teacher accesses unassigned class. | Unauthorized data/action blocked. | NOT TESTED |
| STF-04 | P1 | Deactivate teacher account. | Access revoked according to policy. | NOT TESTED |
| PAR-01 | P1 | Parent logs in and views linked child. | Only linked student information shown. | NOT TESTED |
| PAR-02 | P0 | Parent tries unrelated student ID. | Access denied. | NOT TESTED |

### F. Academic operations

| ID | Priority | Steps | Expected result | Status |
|---|---|---|---|---|
| ACA-01 | P0 | Create/select academic session and term. | Correct current period persisted. | NOT TESTED |
| ACA-02 | P0 | Create classes and subjects. | Valid records stored; duplicates handled. | NOT TESTED |
| ACA-03 | P0 | Assign subjects/teachers/students. | Correct authorized associations. | NOT TESTED |
| ACA-04 | P0 | Teacher records attendance. | Correct student/date/class entries saved. | NOT TESTED |
| ACA-05 | P0 | Enter CA/exam scores. | Valid scores stored; out-of-range rejected. | NOT TESTED |
| ACA-06 | P0 | Calculate totals and grades from known sample. | Exact school-approved grading rules applied. | NOT TESTED |
| ACA-07 | P0 | Keep results unpublished; log in as student. | Unpublished results inaccessible. | NOT TESTED |
| ACA-08 | P0 | Authorized user publishes results. | Intended student sees correct result. | NOT TESTED |
| ACA-09 | P1 | Correct result with authorized account. | Change saved; audit trail if supported. | NOT TESTED |
| ACA-10 | P1 | View prior term/session report. | Historical grades remain accurate. | NOT TESTED |
| ACA-11 | P1 | Generate report card / promotion, if implemented. | Correct output and school rules. | NOT TESTED |

### G. Fees, Paystack and financial controls

| ID | Priority | Steps | Expected result | Status |
|---|---|---|---|---|
| PAY-01 | P0 | Admin configures fees; student opens payment page. | Correct assigned fees and balance. | NOT TESTED |
| PAY-02 | P0 | Initiate Paystack **test-mode** payment. | Checkout initializes with correct amount/currency/reference. | NOT TESTED |
| PAY-03 | P0 | Complete successful test payment. | Backend independently verifies before crediting. | NOT TESTED |
| PAY-04 | P0 | Cancel or fail test payment. | No successful credit recorded. | NOT TESTED |
| PAY-05 | P0 | Return to `APP_BASE_URL/student/payment` callback. | Reference handled; verified status displayed. | NOT TESTED |
| PAY-06 | P0 | Deliver authorized test webhook. | Signature verified; correct transaction processed. | NOT TESTED |
| PAY-07 | P0 | Send webhook with invalid signature in isolated test. | Rejected without updating records. | NOT TESTED |
| PAY-08 | P0 | Replay same webhook/reference. | Idempotent; no double credit. | NOT TESTED |
| PAY-09 | P0 | Close checkout browser before callback; process webhook. | Payment settles independently of browser return. | NOT TESTED |
| PAY-10 | P0 | Compare verified amount, currency and student association. | Mismatch never credited. | NOT TESTED |
| PAY-11 | P0 | Inspect payment history and admin financial report. | Records match verified transactions. | NOT TESTED |
| PAY-12 | P1 | Generate receipt, if implemented. | Correct receipt for verified payment only. | NOT TESTED |
| PAY-13 | P0 | Attempt unauthorized payment approval/edit. | Server rejects action. | NOT TESTED |
| PAY-14 | P0 | Test annual royalty calculation/publication, if implemented. | Correct rules and authorized workflow. | NOT TESTED |
| PAY-15 | P0 | Test payment approval events/audit, if implemented. | Accurate immutable/reviewable history as designed. | NOT TESTED |

### H. Cloudinary and gallery

| ID | Priority | Steps | Expected result | Status |
|---|---|---|---|---|
| CLD-01 | P0 | Upload valid student/staff image. | Correct Cloudinary asset stored and displayed. | NOT TESTED |
| CLD-02 | P0 | Upload admission PDF through authorized workflow. | Stored and retrieved only by authorized user. | NOT TESTED |
| CLD-03 | P0 | Upload invalid/oversized content. | Rejected with clear message. | NOT TESTED |
| CLD-04 | P1 | Replace image, refresh and restart. | New image persists. | NOT TESTED |
| CLD-05 | P0 | Attempt unrelated user's private file URL. | Access control prevents disclosure. | NOT TESTED |
| CLD-06 | P1 | Configure developer gallery in frontend/data/gallery.json; verify branded watermark, circular dots, photo hover-pause, visible pause button removal (navigation row strictly: Prev arrow \| Circular dots \| Next arrow), accessible motion controls, neutral crest fallback, and administrator access removal. | Public gallery displays stationary school crest watermark (5.5% light / 7.5% dark), circular dots (8px/10px without !important), photograph-specific hover pause, zero visible pause button in nav row, sr-only pause control & spacebar toggle, neutral crest fallback; admin gallery UI removed (404) and mutation endpoints rejected (403). | VERIFIED (Local Playwright + Go Suite) |
| CLD-07 | P0 | Inspect browser requests/source. | Cloudinary API secret never exposed. | NOT TESTED |

### I. Brevo email, SMS and release controls

| ID | Priority | Steps | Expected result | Status |
|---|---|---|---|---|
| NOT-01 | P0 | Approve admission using controlled test recipient. | Correct activation/approval email delivered. | NOT TESTED |
| NOT-02 | P0 | Request password reset. | Single-use reset email delivered. | NOT TESTED |
| NOT-03 | P1 | Simulate provider failure in staging. | Failure recorded; retry behavior correct. | NOT TESTED |
| NOT-04 | P1 | Set `SMS_ENABLED=false`; trigger SMS-eligible event. | No SMS sent. | NOT TESTED |
| NOT-05 | P1 | Enable SMS in approved test environment; send to owned number. | Message accepted/delivered; logs accurate. | NOT TESTED |
| NOT-06 | P1 | Use invalid number / exhausted-credit simulation. | Failure handled; no silent success. | NOT TESTED |
| NOT-07 | P0 | Hold notification behind release control. | Notification not sent before authorized release. | NOT TESTED |
| NOT-08 | P0 | Test consent-restricted publication/notifications. | Consent and authorization rules enforced. | NOT TESTED |

### J. Security and privacy

| ID | Priority | Steps | Expected result | Status |
|---|---|---|---|---|
| SEC-01 | P0 | Access protected page/API while signed out. | Denied. | NOT TESTED |
| SEC-02 | P0 | Change student/parent ID to another record in request. | Object-level authorization enforced. | NOT TESTED |
| SEC-03 | P0 | Attempt teacher/admin role escalation. | Denied by backend. | NOT TESTED |
| SEC-04 | P0 | Submit harmless HTML/script-like text to input fields. | Output escaped; no script execution. | NOT TESTED |
| SEC-05 | P0 | Use SQL metacharacters in search fields. | No injection; safe parameter handling. | NOT TESTED |
| SEC-06 | P0 | Submit state-changing request without valid CSRF protection where applicable. | Rejected. | NOT TESTED |
| SEC-07 | P0 | Test expired/revoked session and logout. | Rejected. | NOT TESTED |
| SEC-08 | P0 | Inspect cookies, headers and HTTPS. | Secure settings, no sensitive debug output. | NOT TESTED |
| SEC-09 | P0 | Attempt unauthorized file download/upload. | Rejected. | NOT TESTED |
| SEC-10 | P0 | Inspect Git-tracked files, frontend assets and logs. | No active secrets exposed. | NOT TESTED |
| SEC-11 | P0 | Review dependency audit and known vulnerabilities. | No unresolved critical/high-risk findings. | NOT TESTED |
| SEC-12 | P0 | Verify access to backups and private student data. | Restricted to authorized operators. | NOT TESTED |

### K. Responsive design and usability

| ID | Priority | Steps | Expected result | Status |
|---|---|---|---|---|
| UI-01 | P1 | Test homepage and dashboards at 360px, 768px, 1280px. | Usable layouts; no clipped controls. | NOT TESTED |
| UI-02 | P1 | Complete admission and payment flows on mobile. | Forms and checkout usable. | NOT TESTED |
| UI-03 | P1 | Test Chrome, Firefox, Edge and Safari where available. | No critical browser-specific defects. | NOT TESTED |
| UI-04 | P1 | Navigate using keyboard and screen-reader checks. | Controls labeled, focus visible, dialogs accessible. | NOT TESTED |
| UI-05 | P1 | Zoom to 200%; test long names and tables. | Content remains usable. | NOT TESTED |
| UI-06 | P1 | Throttle network; test empty/error/loading states. | Clear feedback, no data corruption. | NOT TESTED |
| UI-07 | P1 | Inspect dashboard charts and statistics. | Values correct, responsive and accessible. | NOT TESTED |

### L. Operations, recovery and data integrity

| ID | Priority | Steps | Expected result | Status |
|---|---|---|---|---|
| OPS-01 | P0 | Verify current migration list. | No unapplied required migrations (including previously reported 026–037). | NOT TESTED |
| OPS-02 | P0 | Create backup and restore to isolated database. | Complete, accurate restore demonstrated. | NOT TESTED |
| OPS-03 | P0 | Restart service after writing test records. | Data and uploads remain intact. | NOT TESTED |
| OPS-04 | P1 | Simulate database/provider outage in staging. | Controlled errors and recovery. | NOT TESTED |
| OPS-05 | P0 | Submit concurrent registration/payment events in staging. | No duplicate identifiers or credits. | NOT TESTED |
| OPS-06 | P1 | Check background notification worker restart. | Queued jobs handled according to policy. | NOT TESTED |
| OPS-07 | P1 | Review monitoring, health checks and alerts. | Failures visible to responsible operator. | NOT TESTED |
| OPS-08 | P0 | Practice rollback on staging. | Previous release restored without data loss. | NOT TESTED |

## 3. Mandatory end-to-end client demonstration

Use one synthetic student record through the entire workflow.

| Demo | Scenario | Pass criteria | Status |
|---|---|---|---|
| E2E-01 | Admin opens admissions; visitor applies. | Application stored and visible to office. | NOT TESTED |
| E2E-02 | Office reviews and approves applicant. | Status changes; approved notification queued/sent. | NOT TESTED |
| E2E-03 | Student activates account and logs in. | Secure single-use activation; correct dashboard. | NOT TESTED |
| E2E-04 | Admin assigns student to class; teacher records attendance. | Consistent class and attendance records. | NOT TESTED |
| E2E-05 | Teacher records marks; authorized user publishes result. | Student sees only approved result. | NOT TESTED |
| E2E-06 | Student pays fee with Paystack test mode. | Verified once; receipt/history/balance correct. | NOT TESTED |
| E2E-07 | Parent accesses linked child's data, if implemented. | Only authorized child visible. | NOT TESTED |
| E2E-08 | Admin reviews reports and audit records. | Accurate, consistent records across modules. | NOT TESTED |

## 4. Defect log template

| Defect ID | Test ID | Severity | Actual result | Evidence reference | Owner | Fix status | Retest date |
|---|---|---|---|---|---|---|---|
| BUG-001 | — | — | — | — | — | OPEN | — |

## 5. Test execution record (copy per test)

```text
Test ID:
Tester:
Date/time (WAT):
Environment / release version:
Preconditions / test account:
Steps performed:
Expected result:
Actual result:
Status: PASS / FAIL / BLOCKED / NOT TESTED / N/A
Evidence link (sanitized):
Defect ID (if any):
Retest result:
Approved by:
```

## 6. Delivery acceptance gates

- **All applicable P0 tests PASS.** Any P0 FAIL/BLOCKED prevents sign-off.
- **All P1 tests PASS** or exceptions explicitly accepted in writing by client with mitigation and deadline.
- No unresolved critical/high-risk security issues.
- All required database migrations applied using authorized release procedure; no pending migration warning.
- Admission → activation → academics → Paystack test payment passes end to end.
- Payment webhook verification and duplicate protection demonstrated.
- Private student files and role-based data access verified.
- Backup restore and rollback demonstrated in an isolated environment.
- Production email works; SMS only required if included in contract and enabled.
- Client receives admin training, deployment/rollback instructions, known-issues register and test evidence.
- Client signs acceptance after witnessing the agreed demonstrations.

## 7. Client sign-off

**Project / deployment URL:** ______________________________  
**Release / commit:** ______________________________________  
**Total applicable tests:** ______  **PASS:** ______  **FAIL:** ______  **BLOCKED:** ______  **N/A:** ______  
**Open critical defects:** ______  **Open high defects:** ______  
**Outstanding agreed exceptions:** _________________________  
**Developer representative:** _____________________________  
**Client representative:** ________________________________  
**Date:** __________________  **Decision:** ACCEPT / REJECT / CONDITIONAL ACCEPT

---

**Reminder:** This is a structured acceptance plan, not an audit of the current repository. Validate route names, roles, actual features, and grading/payment business rules against the deployed implementation and signed client scope before marking tests complete.
