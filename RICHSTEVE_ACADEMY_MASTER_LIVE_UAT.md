# Richsteve Academy — Master Live User Acceptance Test (UAT) Specification
**Document Type:** Master Pre-Delivery UAT & Production Acceptance Specification  
**Version:** 2.0 (Reconciled Baseline — Phase 34)  
**System:** Richsteve Academy School Management System (Go, Supabase PostgreSQL, Render, Cloudinary, Brevo, Paystack)  
**Current Global Status:** **PENDING MANUAL PRODUCTION EXECUTION** (Automated & Isolated Suite Verified)  

---

## 1. UAT Execution Rules & Acceptance Protocol

1. **Statuses Defined:**
   - `VERIFIED (ISOLATED / AUTOMATED)`: Verified via automated unit, integration, and Playwright suites.
   - `PENDING MANUAL PRODUCTION EXECUTION`: Ready for manual execution on the live production deployment.
   - `BLOCKED (EXTERNAL CONFIGURATION)`: Blocked pending third-party account provisioning (e.g., Paystack subaccount).
2. **Priorities:**
   - **P0 (Critical / Blocker):** Must pass before production sign-off.
   - **P1 (High):** Required for standard operations.
   - **P2 (Normal):** Operational convenience or polish.
3. **Core Mandates:**
   - Under no circumstances shall manual production tests be falsely marked as PASSED before actual live execution.
   - Developer-controlled gallery and payment architecture rules remain strictly authoritative: no administrator mutation interfaces exist.
   - All financial tests in production must execute under Paystack test mode until explicit project owner sign-off.

---

## 2. Master Test Case Register

### Section A: Deployment, Environment & Network Security

| Test ID | Feature Name | Role | Preconditions | Exact Manual Testing Steps | Expected Result | Actual Result / Status | Severity |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **ENV-01** | Production Domain Routing | Visitor | Production DNS configured | Open `https://richsteveschool.com.ng` in a clean browser. | Public homepage loads cleanly with valid HTTPS certificate. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **ENV-02** | Canonical Host Enforcement | Visitor | Production DNS active | Navigate to `http://richsteveschool.com.ng` or Render default URL `https://richsteve-academy.onrender.com`. | 301 Permanent Redirect to `https://richsteveschool.com.ng`. Loopback bypass blocked. | VERIFIED (Automated Suite) / PENDING MANUAL EXECUTION | P0 |
| **ENV-03** | Deep Link Routing | Visitor / Student | Valid routes | Directly access `/about`, `/gallery`, `/login`, `/apply`. | Pages render without 404 or blank template errors. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **ENV-04** | Environment Configuration | Operator | Render Dashboard | Inspect environment variables in Render. | `APP_ENV=production`, `APP_DEBUG=false`, secrets masked with `sync: false`. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **ENV-05** | Supabase Migration Baseline | Operator | Supabase Pooler | Query `applied_migrations` table in Supabase. | Migrations 001 through 037 applied; migration 038 pending sign-off. | VERIFIED (Supabase Audit) | P0 |
| **ENV-06** | Database Connectivity & TLS | Operator | Supabase Pooler | Check application startup logs on Render. | Database connects over port 5432 using TLS v1.3 (`sslmode=require`). | VERIFIED (Supabase Audit) | P0 |
| **ENV-07** | Zero-Overhead Liveness Probe | Operator / Render | Web service running | Issue `GET /healthz`. | HTTP 200 JSON returned in <5ms without querying database. | VERIFIED (Automated Suite) | P0 |
| **ENV-08** | Secret Exposure Prevention | Auditor | Clean Browser | Inspect client HTML source, network tab, and console logs. | Zero API keys, database credentials, or secret hashes exposed. | VERIFIED (Security Audit) | P0 |

---

### Section B: Public Website & Developer Gallery

| Test ID | Feature Name | Role | Preconditions | Exact Manual Testing Steps | Expected Result | Actual Result / Status | Severity |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **PUB-01** | Homepage & Branding | Visitor | Web service active | Open `/` and inspect hero, logo, proprietor welcome, and navigation. | Correct school logo, crisp typography, and responsive layout. | PENDING MANUAL PRODUCTION EXECUTION | P1 |
| **PUB-02** | Informational Pages | Visitor | Web service active | Click About, Academics, Admissions, and Contact links. | Clean content rendering with server-rendered templates. | PENDING MANUAL PRODUCTION EXECUTION | P1 |
| **PUB-03** | Developer School Gallery | Visitor | Web service active | Navigate to `/gallery`. Hover cursor over any photo card. Observe navigation row and background. | Stationary school crest watermark visible (5.5% light / 7.5% dark); photo hover pauses autoplay; nav row contains strictly Prev arrow \| Circular dots \| Next arrow; no visible pause button; spacebar toggles pause. | VERIFIED (Playwright + Unit Suite) / PENDING MANUAL EXECUTION | P1 |
| **PUB-04** | Admin Gallery Access Removal | Admin / Visitor | Signed in as Admin | Attempt to open `/admin/gallery` or send `POST /api/gallery`. | `/admin/gallery` returns 404 Not Found; API returns 403 Forbidden. | VERIFIED (Automated Suite) | P0 |
| **PUB-05** | Contact Form Enquiry | Visitor | Web service active | Submit contact enquiry at `/contact` with valid synthetic data. | Confirmation displayed; record saved to `visitor_feedback`. | PENDING MANUAL PRODUCTION EXECUTION | P1 |
| **PUB-06** | Public Student Application | Applicant | Admissions open | Submit complete application at `/apply` with synthetic details and passport photo. | Application submitted; reference displayed; record queued in pending admissions. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **PUB-07** | Admissions Rate Limiting | Attacker | Web service active | Submit >30 application requests within 1 hour from single IP. | 429 Too Many Requests returned; database protected against flood. | VERIFIED (Automated Suite) | P1 |

---

### Section C: Authentication, Roles & Session Invalidation

| Test ID | Feature Name | Role | Preconditions | Exact Manual Testing Steps | Expected Result | Actual Result / Status | Severity |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **AUTH-01** | Admin Authentication | Administrator | Bootstrap admin configured | Log in at `/login` with `ADMIN_ID` and password. | Successful login; redirected to `/admin/dashboard`. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **AUTH-02** | Office Staff Authentication | Admin Staff | Staff account provisioned | Log in with staff email and password. | Redirected to `/admin-staff/dashboard`. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **AUTH-03** | Teacher Authentication | Teacher | Teacher account onboarded | Log in with teacher credentials. | Redirected to `/teacher/dashboard`. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **AUTH-04** | Student Authentication & Onboard | Student | Approved student account | Log in with registration number and temp password. | Forced first-time onboarding: mandatory password update and avatar upload. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **AUTH-05** | Parent Authentication | Parent | Auto-provisioned parent | Log in with parent credentials. | Redirected to `/parent/dashboard` showing linked children. | PENDING MANUAL PRODUCTION EXECUTION | P1 |
| **AUTH-06** | Session Invalidation on Logout | All Roles | Signed in user | Click Logout, then press browser Back button or access `/admin/dashboard`. | Session cookie cleared; redirected to `/login`; server rejects cached token. | VERIFIED (Automated Suite) / PENDING MANUAL EXECUTION | P0 |
| **AUTH-07** | Role Escalation Defense | Student / Teacher | Authenticated student | Send request to `/admin/students` using student JWT. | 403 Forbidden returned; privilege escalation blocked. | VERIFIED (Automated Suite) | P0 |
| **AUTH-08** | CSRF Protection | Attacker | Authenticated user | Submit cross-origin POST request via external script. | Request blocked (`403 Cross-origin requests are not permitted`). | VERIFIED (Automated Suite) | P0 |

---

### Section D: Academic Management & Scoring

| Test ID | Feature Name | Role | Preconditions | Exact Manual Testing Steps | Expected Result | Actual Result / Status | Severity |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **ACA-01** | Academic Session Setup | Admin | Admin signed in | Configure Academic Session (e.g., 2026/2027) and Term. | Session and Term persisted and set as active. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **ACA-02** | Teacher Assignment & Isolation | Teacher | Teacher assigned to JS1 Math | Log in as teacher; navigate to `/teacher/score-entry`. | Only JS1 Mathematics selectable; unassigned classes/subjects blocked. | VERIFIED (Automated Suite) / PENDING MANUAL EXECUTION | P0 |
| **ACA-03** | Continuous Assessment Entry | Teacher | Assigned class | Enter CA score (35/40) for student. | Score saved; boundary validation prevents score > 40. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **ACA-04** | Exam Score Entry & Grading | Teacher | Assigned class | Enter Exam score (55/60). | Total computes to 90; Grade 'A' and Remark 'Excellent' automatically computed. | VERIFIED (Automated Suite) / PENDING MANUAL EXECUTION | P0 |
| **ACA-05** | Result Publication Control | Admin | Results compiled | Review results at `/admin/results` and click Publish. | Results marked published; available to students subject to fee policies. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **ACA-06** | Student Result Fee Restriction | Student | Student with unpaid fees | Student logs in and navigates to `/student/result`. | Result report card blocked until outstanding school fees are settled. | VERIFIED (Automated Suite) / PENDING MANUAL EXECUTION | P0 |

---

### Section E: Fee Charging, Paystack & Split Settlement

| Test ID | Feature Name | Role | Preconditions | Exact Manual Testing Steps | Expected Result | Actual Result / Status | Severity |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **PAY-01** | Student Fee Invoicing | Student | Active fee structure | Log in as student; navigate to `/student/payment`. | Itemized school fees and current outstanding balance displayed accurately. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **PAY-02** | Paystack Checkout Initialization | Student | Paystack test keys active | Click "Pay Now" with Paystack selected. | Checkout initialized with correct total, customer email, and reference. | BLOCKED (Requires Test Subaccount) | P0 |
| **PAY-03** | Developer Split Settlement Allocation | System | Migration 038 applied | Initialize split transaction for ₦50,000 principal + ₦1,500 charges. | Paystack payload sets `subaccount`, `bearer=subaccount`, `transaction_charge=5000000`. | BLOCKED (Requires Test Subaccount) | P0 |
| **PAY-04** | Double-Click & Rapid Button Mash | Student | Checkout modal open | Rapidly click "Pay Now" 5 times in under 1 second. | Exactly 1 checkout session initialized; 0 duplicate invoice charges. | VERIFIED (Concurrency Suite) | P0 |
| **PAY-05** | Successful Test Payment Reconcile | Student | Paystack test card | Complete payment with test card `4084084084084081`. | Verified via Paystack API; payment approved; balance reduced by exact principal. | BLOCKED (Requires Test Subaccount) | P0 |
| **PAY-06** | Concurrent Webhook & Callback Race | System | Concurrent events | Webhook delivery and browser callback arrive simultaneously. | Exactly 1 winner records approval; 1 idempotent no-op; 0 duplicate credits. | VERIFIED (Concurrency Suite) | P0 |
| **PAY-07** | Webhook HMAC-SHA512 Signature Check| System | Webhook endpoint | Deliver webhook with invalid signature. | Request rejected without modifying ledger. | VERIFIED (Automated Suite) | P0 |
| **PAY-08** | Offline Manual Payment Approval | Admin | Pending bank deposit | Admin reviews bank receipt at `/admin/payments` and approves. | Ledger updated, receipt generated, student debt reduced. | PENDING MANUAL PRODUCTION EXECUTION | P0 |

---

### Section F: End-to-End Comprehensive Workflow (E2E)

| Test ID | Scenario | Pass Criteria | Status |
| :--- | :--- | :--- | :--- |
| **E2E-01** | Public Admission to Student Activation | Visitor submits application -> Admin reviews and approves -> Student receives Brevo activation link -> Sets password -> Onboarding complete. | PENDING MANUAL PRODUCTION EXECUTION |
| **E2E-02** | Classroom Instruction to Published Report Card | Teacher enters daily attendance -> Enters CA & Exam marks -> Admin verifies -> Publishes results -> Student with paid fees views report card. | PENDING MANUAL PRODUCTION EXECUTION |
| **E2E-03** | Tuition Billing to Split Settlement & Receipt | Student invoiced ₦50,000 -> Pays via Paystack -> Principal settles to school, fee to developer -> Balance drops to ₦0 -> Branded receipt generated. | PENDING MANUAL PRODUCTION EXECUTION |
| **E2E-04** | Parent Monitoring & Child Academic Overview | Auto-provisioned parent logs in -> Inspects linked child's attendance and academic performance -> Views fee receipt. | PENDING MANUAL PRODUCTION EXECUTION |

---

## 3. Delivery Acceptance Protocol

Production delivery acceptance requires:
1. 100% of P0 tests PASS or have verified automated invariants.
2. Manual acceptance execution performed on the live production URL by authorized representatives.
3. No critical defects open.
