# Richsteve Academy — Master Live User Acceptance Test (UAT) Specification
**Document Type:** Master Pre-Delivery UAT & Production Acceptance Specification  
**Version:** 3.0 (Reconciled Baseline — Phase 35.3 / Phase 36.1 Technical Review)  
**System:** Richsteve Academy School Management System (Go, Supabase PostgreSQL, Render, Cloudinary, Brevo, Paystack)  
**Current Global Status:** **CONDITIONALLY READY FOR PHASE 36.2 (EXTERNAL SERVICE CONFIGURATION & STAGING READINESS)** *(Phase 36.1 Final Technical Review Verified on Isolated `acceptance_test_db`: `go vet` clean, `13/13` Go packages & `13/13` `-race` packages PASS, `11/11` Migration/038 tests PASS, `9/9` DB Concurrency/Reset/Activation/PendingCount handler tests PASS, `10/10` active Fee/PaymentTotal DB service tests PASS, `32/32` Browser BUG-001/002/003 Chromium assertions PASS, `36/36` frontend JS tests PASS, and `2` consecutive database-reset + `e2e.cjs` runs `47/47` PASS; `PAY-02/03/05` & `E2E-03` remain `BLOCKED` pending Paystack TEST MODE subaccount, and all `ENV-01..08` / live external integrations remain `PENDING MANUAL PRODUCTION EXECUTION`.)*  

---

## 1. UAT Execution Rules & Acceptance Protocol

1. **Verification Layers (Distinct Tracking Required):**
   - `AUTOMATED LOCAL`: Verified offline using Go unit/mock suites, race detector, and `node --test`.
   - `VERIFIED (ISOLATED ACCEPTANCE DB)`: Verified against isolated PostgreSQL `18.6` (`acceptance_test_db` on `/tmp:5433`) with Migrations `001–038` applied and local test process overrides (`CLOUDINARY_*`, `SMTP`, `SMS_ENABLED=false`).
   - `BLOCKED (EXTERNAL CONFIGURATION)`: Blocked pending third-party account provisioning in test/live mode (Paystack `PAYSTACK_CHARGES_SUBACCOUNT`).
   - `PENDING MANUAL PRODUCTION EXECUTION`: Not yet executed on Render / Supabase Production / live Brevo / live Cloudinary / live DNS (`https://richsteveschool.com.ng`).
2. **Statuses Defined:**
   - `VERIFIED (AUTOMATED LOCAL)` / `VERIFIED (ISOLATED ACCEPTANCE DB)`: Verified via automated tests or isolated local execution; does **not** substitute for live production UAT.
   - `PENDING MANUAL PRODUCTION EXECUTION`: Ready for manual execution during Phase 36.2+ staging/production cutover.
   - `BLOCKED (EXTERNAL CONFIGURATION)`: Blocked pending third-party credential or subaccount provisioning.
3. **Priorities:**
   - **P0 (Critical / Blocker):** Must pass before production sign-off.
   - **P1 (High):** Required for standard operations.
   - **P2 (Normal):** Operational convenience or polish.
4. **Core Mandates:**
   - Under no circumstances shall manual production tests be marked PASSED based solely on local/isolated automated runs.
   - Developer-controlled gallery and payment architecture rules remain strictly authoritative: no administrator mutation interfaces exist.
   - All financial tests in production/staging must execute under Paystack test mode until explicit project owner sign-off.

---

## 2. Master Test Case Register

### Section A: Deployment, Environment & Network Security

| Test ID | Feature Name | Role | Preconditions | Exact Manual Testing Steps | Expected Result | Actual Result / Status | Severity |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **ENV-01** | Production Domain Routing | Visitor | Production DNS configured | Open `https://richsteveschool.com.ng` in a clean browser. | Public homepage loads cleanly with valid HTTPS certificate. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **ENV-02** | Canonical Host Enforcement | Visitor | Production DNS active | Navigate to `http://richsteveschool.com.ng` or Render default URL `https://richsteve-academy.onrender.com`. | 301 Permanent Redirect to `https://richsteveschool.com.ng`. Loopback bypass blocked. | VERIFIED (AUTOMATED LOCAL) / PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **ENV-03** | Deep Link Routing | Visitor / Student | Valid routes | Directly access `/about`, `/gallery`, `/login`, `/apply`. | Pages render without 404 or blank template errors. | VERIFIED (ISOLATED ACCEPTANCE DB) / PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **ENV-04** | Environment Configuration | Operator | Render Dashboard | Inspect environment variables in Render. | `APP_ENV=production`, `APP_DEBUG=false`, secrets masked with `sync: false`. | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **ENV-05** | Supabase Migration Baseline | Operator | Supabase Pooler | Query `schema_migrations` table in Supabase. | Migrations 001 through 037 applied in Supabase; Migration 038 (`038_payment_charging_engine.sql`) schema-scoped & verified in `acceptance_test_db` (`11/11`), pending production sign-off. | VERIFIED (ISOLATED ACCEPTANCE DB: 038) / PENDING PRODUCTION CUTOVER | P0 |
| **ENV-06** | Database Connectivity & TLS | Operator | Supabase Pooler | Check application startup logs on Render. | Database connects over port 5432/pooler using TLS (`sslmode=require`). | PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **ENV-07** | Zero-Overhead Liveness Probe | Operator / Render | Web service running | Issue `GET /healthz` and `GET /health`. | HTTP 200 JSON returned in <5ms without querying database (`{"status":"ok"}`). | VERIFIED (AUTOMATED LOCAL & ISOLATED `:18082`) / PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **ENV-08** | Secret Exposure Prevention | Auditor | Clean Browser | Inspect client HTML source, network tab, and console logs. | Zero API keys, database credentials, or secret hashes exposed. | VERIFIED (AUTOMATED LOCAL `frontend/tests`) / PENDING MANUAL PRODUCTION EXECUTION | P0 |

---

### Section B: Public Website & Developer Gallery

| Test ID | Feature Name | Role | Preconditions | Exact Manual Testing Steps | Expected Result | Actual Result / Status | Severity |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **PUB-01** | Homepage & Branding | Visitor | Web service active | Open `/` and inspect hero, logo, proprietor welcome, and navigation. | Correct school logo, crisp typography, responsive layout, `24x24px` slideshow dot hit targets & ARIA tablist keyboard navigation (`BUG-008` resolved in Phase 36.1). | VERIFIED (ISOLATED ACCEPTANCE DB: 320–1920px & Probe) / PENDING MANUAL PRODUCTION EXECUTION | P1 |
| **PUB-02** | Informational Pages | Visitor | Web service active | Click About, Academics, Admissions, and Contact links. | Clean content rendering with server-rendered templates. | VERIFIED (ISOLATED ACCEPTANCE DB: e2e.cjs x2) / PENDING MANUAL PRODUCTION EXECUTION | P1 |
| **PUB-03** | Developer School Gallery | Visitor | Web service active | Navigate to `/gallery`. Hover cursor over any photo card. Observe navigation row and background. | Stationary school crest watermark visible; photo hover pauses autoplay; nav row has Prev arrow (`44x44px`) \| Dots (`36x36px` hit target) \| Next arrow; keyboard arrows & `prefers-reduced-motion` pause supported. | VERIFIED (ISOLATED ACCEPTANCE DB & Probe) / PENDING MANUAL PRODUCTION EXECUTION | P1 |
| **PUB-04** | Admin Gallery Access Removal | Admin / Visitor | Signed in as Admin | Attempt to open `/admin/gallery` or send `POST /api/gallery`. | `/admin/gallery` returns branded HTML 404 Not Found; API returns 403 Forbidden. | VERIFIED (ISOLATED ACCEPTANCE DB: e2e.cjs x2) / PENDING MANUAL PRODUCTION EXECUTION | P0 |
| **PUB-05** | Contact Form Enquiry | Visitor | Web service active | Submit contact enquiry at `/contact` with valid synthetic data. | Confirmation displayed; record saved to `feedback`. | VERIFIED (ISOLATED ACCEPTANCE DB: e2e.cjs x2) / PENDING MANUAL PRODUCTION EXECUTION | P1 |
| **PUB-06** | Public Student Application | Applicant | Admissions open | Submit complete application at `/apply` with synthetic details and passport photo. | Application submitted; reference displayed; record queued in pending admissions (`BUG-003` upload accessibility `7/7` PASS). | VERIFIED (ISOLATED ACCEPTANCE DB: e2e.cjs x2 & BUG-003) / PENDING MANUAL PRODUCTION EXECUTION (Live Cloudinary upload pending) | P0 |
| **PUB-07** | Admissions Rate Limiting | Attacker | Web service active | Submit >30 application requests within 1 hour from single IP. | 429 Too Many Requests returned; database protected against flood. | VERIFIED (AUTOMATED LOCAL) / PENDING MANUAL PRODUCTION EXECUTION | P1 |

---

### Section C: Authentication, Roles & Session Invalidation

| Test ID | Feature Name | Role | Preconditions | Exact Manual Testing Steps | Expected Result | Actual Result / Status | Severity |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **AUTH-01** | Admin Authentication | Administrator | Bootstrap admin configured | Log in at `/login` with `ADMIN_ID` and password. | Successful login; redirected to `/admin/dashboard`. | PASS (Isolated Phase 35: local test credentials) / PENDING LIVE PRODUCTION | P0 |
| **AUTH-02** | Office Staff Authentication | Admin Staff | Staff account provisioned | Log in with staff email and password. | Redirected to `/admin-staff/dashboard`. | PASS (Isolated Phase 35: local test credentials) / PENDING LIVE PRODUCTION | P0 |
| **AUTH-03** | Teacher Authentication | Teacher | Teacher account onboarded | Log in with teacher credentials. | Redirected to `/teacher/dashboard`. | PASS (Isolated Phase 35: teacher@example.invalid) / PENDING LIVE PRODUCTION | P0 |
| **AUTH-04** | Student Authentication & Onboard | Student | Approved student account | Log in with registration number and temp password. | Forced first-time onboarding: mandatory password update and avatar upload. | PASS (Isolated Phase 35.3: e2e.cjs `47/47` Scenario B + /activate) / PENDING LIVE PRODUCTION | P0 |
| **AUTH-05** | Parent Authentication | Parent | Auto-provisioned parent | Log in with parent credentials. | Redirected to `/parent/dashboard` showing linked children. | PASS (Isolated Phase 35: /parent/children multi-child verified) / PENDING LIVE PRODUCTION | P1 |
| **AUTH-06** | Session Invalidation on Logout | All Roles | Signed in user | Click Logout, then press browser Back button or access `/admin/dashboard`. | Session cookie cleared; redirected to `/login`; server rejects cached token. | PASS (Isolated Phase 35: SEC-CSRF-RBAC-RESET 401 on revoked JWT) / PENDING LIVE PRODUCTION | P0 |
| **AUTH-07** | Role Escalation Defense | Student / Teacher | Authenticated student | Send request to `/admin/students` using student JWT. | 403 Forbidden returned; privilege escalation blocked. | PASS (Isolated Phase 35 + BUG-002 Suite) | P0 |
| **AUTH-08** | CSRF Protection | Attacker | Authenticated user | Submit cross-origin POST request via external script. | Request blocked (`403 Cross-origin requests are not permitted`). | PASS (Isolated Phase 35: 403 on evil Origin) | P0 |

---

### Section D: Academic Management & Scoring

| Test ID | Feature Name | Role | Preconditions | Exact Manual Testing Steps | Expected Result | Actual Result / Status | Severity |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **ACA-01** | Academic Session Setup | Admin | Admin signed in | Configure Academic Session (e.g., 2026/2027) and Term. | Session and Term persisted and set as active. | PASS (Isolated Phase 35: e2e.cjs & ADM-VALIDATION-AND-GATE) / PENDING LIVE PRODUCTION | P0 |
| **ACA-02** | Teacher Assignment & Isolation | Teacher | Teacher assigned to Primary 1/2 | Log in as teacher; navigate to `/teacher/score-entry`. | Only assigned classes/subjects selectable; unassigned classes/subjects blocked (`403`). | PASS (Isolated Phase 35: ACA-E2E-WORKFLOW) / PENDING LIVE PRODUCTION | P0 |
| **ACA-03** | Continuous Assessment Entry | Teacher | Assigned class | Enter CA score (`0–30`) for student. | Score saved; boundary validation prevents score `> 30` (implemented scale: `30 CA + 70 Exam`). | PASS (Isolated Phase 35: CA=31 -> 400; 25/30 saved) / PENDING LIVE PRODUCTION | P0 |
| **ACA-04** | Exam Score Entry & Grading | Teacher | Assigned class | Enter Exam score (`0–70`, e.g., `65/70` + `25/30` CA). | Total computes to `90`; Grade `'A'` and Remark `'Excellent'` automatically computed (`Exam > 70 -> 400`). | PASS (Isolated Phase 35: ACA-E2E-WORKFLOW) / PENDING LIVE PRODUCTION | P0 |
| **ACA-05** | Result Publication Control | Class Teacher / Admin | Results compiled | Admin compiles/remarks (`/result/compile`, `/result/admin-remark`); assigned **Class Teacher** calls Publish (`POST /result/publish`). *(Admin receives 403 by design).* | Results marked published; post-publish edits blocked (`409`); visible subject to fee policies. | PASS (Isolated Phase 35: ACA-E2E-WORKFLOW) / PENDING LIVE PRODUCTION | P0 |
| **ACA-06** | Student Result Fee Restriction | Student | Student with unpaid fees | Student logs in and navigates to `/student/result`. | Result report card blocked (`403`) until outstanding school fees are settled. | PASS (Isolated Phase 35 + e2e.cjs) / PENDING LIVE PRODUCTION | P0 |

---

### Section E: Fee Charging, Paystack & Split Settlement

| Test ID | Feature Name | Role | Preconditions | Exact Manual Testing Steps | Expected Result | Actual Result / Status | Severity |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **PAY-01** | Student Fee Invoicing | Student | Active fee structure | Log in as student; navigate to `/student/payment`. | Itemized school fees and current outstanding balance displayed accurately. | PASS (Isolated Phase 35: GET /payment/outstanding) / PENDING LIVE PRODUCTION | P0 |
| **PAY-02** | Paystack Checkout Initialization | Student | Paystack test keys active | Click "Pay Now" with Paystack selected. | Checkout initialized with correct total, customer email, and reference. | BLOCKED (Requires Paystack TEST MODE Subaccount) | P0 |
| **PAY-03** | Developer Split Settlement Allocation | System | Migration 038 applied | Initialize split transaction for ₦50,000 principal + ₦1,500 charges. | Paystack payload sets `subaccount`, `bearer=subaccount`, `transaction_charge=5000000`. | BLOCKED (Requires Paystack TEST MODE Subaccount; unit math PASS) | P0 |
| **PAY-04** | Double-Click & Rapid Button Mash | Student | Checkout modal open | Rapidly click "Pay Now" 5 times in under 1 second. | Exactly 1 checkout session initialized; 0 duplicate invoice charges. | PASS (Isolated Phase 35 DB Concurrency Suite) | P0 |
| **PAY-05** | Successful Test Payment Reconcile | Student | Paystack test card | Complete payment with test card `4084084084084081`. | Verified via Paystack API; payment approved; balance reduced by exact principal. | BLOCKED (Requires Paystack TEST MODE Subaccount) | P0 |
| **PAY-06** | Concurrent Webhook & Callback Race | System | Concurrent events | Webhook delivery and browser callback arrive simultaneously. | Exactly 1 winner records approval; 1 idempotent no-op; 0 duplicate credits. | PASS (Isolated acceptance_test_db Concurrency Suite) | P0 |
| **PAY-07** | Webhook HMAC-SHA512 Signature Check| System | Webhook endpoint | Deliver webhook with invalid signature. | Request rejected without modifying ledger. | PASS (Isolated Phase 35 Live Local + Automated Suite) | P0 |
| **PAY-08** | Offline Manual Payment Approval | Admin | Pending bank deposit | Admin reviews bank receipt at `/admin/payments` and approves. | Ledger updated, receipt generated, student debt reduced. | PASS (Isolated Phase 35: reject/re-approve + audit trail + CSV export) / PENDING LIVE PRODUCTION | P0 |

---

### Section F: End-to-End Comprehensive Workflow (E2E)

| Test ID | Scenario | Pass Criteria | Status |
| :--- | :--- | :--- | :--- |
| **E2E-01** | Public Admission to Student Activation | Visitor submits application -> Admin reviews and approves -> Student receives activation link -> Sets password -> Accesses dashboard. | PASS (Isolated Phase 35 with locally seeded token; Brevo live delivery PENDING) |
| **E2E-02** | Classroom Instruction to Published Report Card | Teacher enters daily attendance -> Enters CA & Exam marks -> Admin remarks -> Class Teacher publishes results -> Student with paid fees views report card. | PASS (Isolated Phase 35: PORTALS + ACA-E2E-WORKFLOW) / PENDING LIVE PRODUCTION |
| **E2E-03** | Tuition Billing to Split Settlement & Receipt | Student invoiced ₦50,000 -> Pays via Paystack -> Principal settles to school, fee to developer -> Balance drops to ₦0 -> Branded receipt generated. | BLOCKED (Requires Paystack TEST MODE Subaccount) |
| **E2E-04** | Parent Monitoring & Child Academic Overview | Activated parent logs in -> Inspects linked children's attendance, academic performance, and fee records. | PASS (Isolated Phase 35: ADM-E2E-JOURNEY + ACA-E2E-WORKFLOW + PORTALS) / PENDING LIVE PRODUCTION |

---

## 3. Delivery Acceptance Protocol

Production delivery acceptance requires:
1. 100% of P0 tests PASS or have verified automated invariants.
2. Manual acceptance execution performed on the live production URL by authorized representatives.
3. No critical defects open.
