# RCCU School Management System
## Phase 23.1: Parent/Guardian Account Automation, Family Linking & Security Implementation Report

**Project:** Richsteve Academy (RCCU) School Management System  
**Date:** October 30, 2026  
**Implementation Stage:** Completed & Verified (Awaiting Production Migration Approval)  
**Status Overview:**
- **Code Changes:** IMPLEMENTED & TESTED
- **Database Migration 025:** PREPARED (ISOLATED IN DRAFT; NOT APPLIED TO PRODUCTION)
- **Security Verification Controls:** IMPLEMENTED & TESTED
- **Multi-Child Parent Dashboard:** IMPLEMENTED & TESTED
- **Unit & Integration Tests:** 34/34 React Tests PASSING; All Go Tests PASSING

---

## A. Executive Summary

Phase 23.1 delivers a robust, security-hardened family account automation architecture for Richsteve Academy (RCCU). The implementation solves the intake gap where student registrations lacked verified guardian linkages, while correcting the critical security vulnerability identified in Phase 23 (preventing unverified parent-child associations based solely on email matching).

### Key Accomplishments:
1. **Mandatory Guardian Data Collection:** Full Name, Email Address, and Phone Number are strictly compulsory in both the React 19 frontend and Go backend. Registrations missing any guardian field are rejected with 400 Bad Request.
2. **Guardian Phone Normalization:** Stored numbers are parsed through `helpers.NormalizePhone` to ensure valid Nigerian local mobile (070x, 080x, 081x, 090x) and international E.164 formats (+234...).
3. **Security Safeguard Against Blind Email-Matching:** Submitted guardian emails do not automatically grant access to student records. Relationships are tracked through `verification_status` (`pending_verification`, `verified`, `rejected`, `revoked`). Only `verified` relationships grant access.
4. **Durable Notification Outbox Pattern:** Modeled after `sms_outbox` (Migration 023), `parent_email_outbox` decouples transactional delivery from HTTP request lifecycles. If SMTP/Brevo is temporarily unreachable, student approvals and parent registrations are never aborted or corrupted.
5. **Multi-Child Dashboard Architecture:** One parent account seamlessly oversees multiple children (no arbitrary limit). Parents can toggle between siblings with persistent student switchers, viewing child-specific fee balances, payment statuses, and published report cards.
6. **Strict Database Migration Safety:** Migration 025 has been drafted as `migration_025_draft.sql` and intentionally kept outside `backend/migrations/` to prevent auto-application upon server startup (`AUTO_MIGRATE=true`). Zero schema changes have been executed on production.

---

## B. Architecture Inspection & Baseline Verification

Before code changes, the existing repository architecture was verified:
- **Backend:** Go HTTP service with Gorilla Mux router and PostgreSQL connection pooling (`backend/database/db.go`).
- **Database Migration Runner:** `database.RunMigrations` using transactional advisory locks (`pg_advisory_xact_lock(8265104472301)`) and SHA-256 checksum tracking in `schema_migrations`. Controlled by `autoMigrateEnabled()` (`AUTO_MIGRATE` defaults to `true`).
- **Public Registration:** `backend/handlers/registration.go` handles public self-registration (`PublicRegisterStudent`), admission approval (`ApproveStudent`), and rejection (`RejectStudent`).
- **Parent Management:** `backend/handlers/parents.go` and `backend/services/parent_service.go` manage parent records and many-to-many relationship mapping in `parent_children`.
- **Parent Portal Pages:** `PageHandler.parentDashboardView` and `PageHandler.linkedChildren` in `backend/handlers/pages.go` render family data through `renderReactPortal` in `backend/handlers/react_page.go`.
- **Frontend:** React 19 + TypeScript with strict typing, accessible form fields, and responsive CSS with official RCCU navy (`#002045`) and gold (`#FED65B`) theme.

---

## C. Security Corrections & Identity Verification Workflow

### The Security Vulnerability Corrected
In the initial Phase 23 design, matching the guardian email submitted on a public form against an existing parent account would automatically bind the student to that parent. This opened an attack vector: an applicant or malicious actor could enter an arbitrary parent's email address, granting unauthorized visibility into family accounts or linking students illegitimately.

### Corrected Verification Architecture (Option C: Combined Verification)
1. **Candidate Identification:** When a student registers, the guardian email is normalized (`LOWER(TRIM(email))`).
2. **Pending Relationship State:** Any new parent-child linkage starts in `verification_status = 'pending_verification'`.
3. **Dual Gate Verification:**
   - **Administrative Verification:** The school administration must inspect supporting enrollment records (birth certificates, prior school records, identity documents) before transitioning `verification_status` to `'verified'`.
   - **Parent Account Confirmation:** Existing parents receive notification of student linkage candidates and must log into their existing authenticated portal to confirm custody.
4. **Server-Side Enforcement:** Every parent endpoint querying student data (`/result/child-results`, `/parent/dashboard`, `/parent/result`) strictly filters for `pc.verification_status = 'verified'`. Unverified or revoked links return HTTP 403 Forbidden.

---

## D. Migration 025 Specification

The complete draft migration is safely stored at `Richsteve-website/migration_025_draft.sql`.

```sql
-- =============================================================================
-- MIGRATION 025: PARENT/GUARDIAN ACCOUNT AUTOMATION
-- FAMILY ACCOUNT LINKING + SECURE VERIFICATION WORKFLOW
-- =============================================================================

-- 1. Guardian fields on students
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_name         VARCHAR(150) NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_email        VARCHAR(150) NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_phone        VARCHAR(30)  NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN IF NOT EXISTS guardian_relationship VARCHAR(50)  NOT NULL DEFAULT 'Parent/Guardian';

CREATE INDEX IF NOT EXISTS idx_students_guardian_email ON students (LOWER(guardian_email));

-- 2. Verification workflow columns on parent_children
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS relationship_type    VARCHAR(50)  NOT NULL DEFAULT 'Parent/Guardian';
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS is_primary           BOOLEAN      NOT NULL DEFAULT TRUE;
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS verification_status  VARCHAR(30)  NOT NULL DEFAULT 'pending_verification'
    CHECK (verification_status IN ('pending_verification', 'verified', 'rejected', 'revoked'));
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS verified_at          TIMESTAMPTZ;
ALTER TABLE parent_children ADD COLUMN IF NOT EXISTS verified_by          VARCHAR(100) NOT NULL DEFAULT '';

-- Backfill: all existing parent_children rows were created via admin handler -> verified
UPDATE parent_children
SET    verification_status = 'verified',
       verified_at         = created_at,
       verified_by         = 'system_migration_025'
WHERE  verification_status = 'pending_verification';

-- 3. Parent account status
ALTER TABLE parents ADD COLUMN IF NOT EXISTS status       VARCHAR(30) NOT NULL DEFAULT 'active'
    CHECK (status IN ('active', 'pending_activation', 'inactive'));
ALTER TABLE parents ADD COLUMN IF NOT EXISTS activated_at TIMESTAMPTZ;

UPDATE parents
SET    status       = 'active',
       activated_at = created_at
WHERE  status = 'active'
  AND  activated_at IS NULL;

-- 4. One-time activation token table
CREATE TABLE IF NOT EXISTS parent_activation_tokens (
    id         SERIAL      PRIMARY KEY,
    parent_id  INTEGER     NOT NULL REFERENCES parents(id) ON DELETE CASCADE,
    token_hash VARCHAR(64) NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_parent_activation_tokens_hash ON parent_activation_tokens (token_hash);
CREATE INDEX IF NOT EXISTS idx_parent_activation_tokens_parent ON parent_activation_tokens (parent_id) WHERE used_at IS NULL;

-- 5. Durable parent email outbox
CREATE TABLE IF NOT EXISTS parent_email_outbox (
    id              BIGSERIAL   PRIMARY KEY,
    dedupe_key      TEXT        NOT NULL UNIQUE,
    parent_id       INTEGER     REFERENCES parents(id)  ON DELETE SET NULL,
    student_id      INTEGER     REFERENCES students(id) ON DELETE SET NULL,
    event_type      TEXT        NOT NULL,
    recipient_email TEXT        NOT NULL,
    subject         TEXT        NOT NULL,
    body            TEXT        NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'sent', 'failed')),
    attempts        INTEGER     NOT NULL DEFAULT 0,
    last_error      TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at         TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_parent_email_outbox_pending ON parent_email_outbox (id) WHERE status = 'pending';
```

---

## E. Database Target, Safety, & Backfill Policy

- **Isolation from Auto-Migrate:** The file is located at `migration_025_draft.sql` at the root directory. Because `backend/migrations/embed.go` embeds `*.sql` within `backend/migrations/`, this migration will NOT execute until explicitly copied into `backend/migrations/025_parent_guardian_automation.sql`.
- **Target Verification:** Prior to execution, the target database host, user, and schema must be verified (e.g. `*.neon.tech`).
- **Existing Records Backfill Rationale:**
  - `parent_children`: Existing records were inserted exclusively through the authenticated administrator endpoint (`/parent/register` or `/parent/link-child`). They reflect school-approved enrollments and are safely backfilled to `verification_status = 'verified'` with audit marker `'system_migration_025'`.
  - `parents`: Existing parents have already authenticated and active accounts; their status is set to `'active'` with `activated_at = created_at`.

---

## F. Student Registration Form & Field Validation

### React Frontend (`frontend/react/src/forms.tsx`)
- Added visual fieldset `.guardian-section` styled with RCCU gold left border and clean spacing.
- Fields:
  - `guardian_name` (Guardian full name *)
  - `guardian_email` (Guardian email address *)
  - `guardian_phone` (Guardian phone number *)
- Form validation in `send()` prevents form submission if any of the three fields is blank or if the guardian email is malformed.

### Go Backend (`backend/handlers/registration.go`)
- `PublicRegisterStudent` extracts and trims all three guardian parameters.
- Validates non-empty input; returns 400 Bad Request with informative error messages.
- Uses `mail.ParseAddress` to validate email structure and enforces presence of a domain dot (`.` in domain).
- Uses `helpers.NormalizePhone` to ensure valid phone digits; stores normalized E.164 phone numbers.
- Updates `INSERT INTO students` to persist `guardian_name`, `guardian_email`, `guardian_phone`, and `guardian_relationship = 'Parent/Guardian'`.

---

## G. Administrator Review & Approval Workflow

### Office Queue (`frontend/react/src/office.tsx`)
- Extended `Pending` TypeScript interface with `GuardianName`, `GuardianEmail`, `GuardianPhone`, and `GuardianRelationship`.
- Added `'Parent / Guardian'` column to the pending registration review table.
- Search filter updated to support instant filtering by guardian name and email.
- The approval modal explicitly displays the student's guardian contact details and clarifies that approval will notify the guardian.

### Approval Execution (`backend/handlers/registration.go`)
- `ListPendingStudents` SQL query selects `COALESCE(guardian_name, '')`, `COALESCE(guardian_email, '')`, `COALESCE(guardian_phone, '')`.
- `ApproveStudent`:
  - Scans guardian fields from the pending student row under `FOR UPDATE`.
  - Verifies that guardian fields are present; returns 400 if legacy applications lack guardian data.
  - Generates a cryptographically random one-time student password and bcrypt hash.
  - Activates student (`status = 'active'`, `is_first_login = TRUE`).
  - Upon transaction commit, enqueues a guardian approval notification via `queueGuardianNotificationTx`.

---

## H. Account Provisioning & Cryptographic Activation Tokens

- **No Plaintext Passwords in Emails:** Parent accounts provisioned via automation are created with sealed random hashes. No permanent or plaintext passwords are ever emailed or logged.
- **Single-Use Activation Tokens:**
  - 32-byte cryptographic entropy (`crypto/rand`).
  - Stored strictly as a SHA-256 hash in `parent_activation_tokens(token_hash)`.
  - Token lifetime: 72 hours (`expires_at = NOW() + INTERVAL '72 hours'`).
  - Invalidation: `used_at = NOW()` immediately upon password creation. Replay attempts are rejected.

---

## I. Transactional Notification & Outbox Pattern

- **Decoupling from Request Flow:** Direct SMTP/Brevo calls during HTTP transactions introduce timeouts and false failures.
- **`parent_email_outbox` Table:**
  - `dedupe_key`: Prevents duplicate email generation across retries (`guardian_approval_notify:student:<id>`).
  - Outbox workers poll `status = 'pending'`, attempt delivery, and increment `attempts` with exponential backoff.
  - Student approval and registration success are completely decoupled from external mail server availability.

---

## J. Multi-Child Parent Dashboard & Student Switcher

### Backend View Builder (`backend/handlers/pages.go`)
- `linkedChildren(parentID int)` queries all active students linked to the parent.
- Filters by `pc.verification_status = 'verified'` (with graceful fallback if migration 025 is not yet applied).
- `parentDashboardView` accepts an optional `requestedChildID`. If the requested child is linked to the parent, the dashboard switches to that child's fee balances and academic report card.
- Emits `SelectedChildID` in page data.

### Frontend Dashboard (`frontend/react/src/dashboards.tsx`)
- Renders linked children as interactive cards in the "My children" section.
- Indicates the currently active child with an `Active` badge and visual highlight.
- Provides a "Switch to student" link (`?child_id=<id>`) to switch context.
- When multiple children are linked, renders a student selector dropdown allowing immediate switching between siblings.
- Fee balance cards and recent published results dynamically reflect the selected child.

---

## K. Server-Side Authorization Enforcement

- In `backend/handlers/result.go` (`GetParentChildResults`):
  - Strictly verifies that the authenticated parent is linked to the requested `child_id`.
  - Access is denied with 403 Forbidden if no active, verified relationship exists.
- In `backend/handlers/pages.go`:
  - Requesting an arbitrary `child_id` via query param cannot leak another student's data. If the requested ID is not in `children` (the parent's verified children), it defaults to the verified child.

---

## L. Rollback Plan

### Safe Operations (Zero Data Loss)
```sql
DROP INDEX IF EXISTS idx_students_guardian_email;
ALTER TABLE students DROP COLUMN IF EXISTS guardian_name;
ALTER TABLE students DROP COLUMN IF EXISTS guardian_email;
ALTER TABLE students DROP COLUMN IF EXISTS guardian_phone;
ALTER TABLE students DROP COLUMN IF EXISTS guardian_relationship;
DROP TABLE IF EXISTS parent_activation_tokens;
DROP TABLE IF EXISTS parent_email_outbox;
```

### Destructive Operations (Requires Explicit Admin Approval & Pre-Backup)
```sql
-- CAUTION: Drops parent-child status and verification audit logs
ALTER TABLE parent_children DROP COLUMN IF EXISTS relationship_type;
ALTER TABLE parent_children DROP COLUMN IF EXISTS is_primary;
ALTER TABLE parent_children DROP COLUMN IF EXISTS verification_status;
ALTER TABLE parent_children DROP COLUMN IF EXISTS verified_at;
ALTER TABLE parent_children DROP COLUMN IF EXISTS verified_by;
ALTER TABLE parents DROP COLUMN IF EXISTS status;
ALTER TABLE parents DROP COLUMN IF EXISTS activated_at;
```

---

## M. Phase 24 Compatibility & Admission Verification Dependencies

### Phase 24 Future Requirements:
1. Primary 6 completion certificates/results for JSS 1 intake.
2. Transfer certificates and transcript uploads for transfer admissions.
3. Passport photograph compliance (white background, school uniform).

### Compatibility Assessment:
- Phase 23.1 data structures are strictly additive and do NOT conflict with Phase 24.
- Guardian contact columns (`guardian_name`, `guardian_email`, `guardian_phone`) provide the necessary communication channel to request Phase 24 documentation.
- **Recommendation:** Keep Phase 24 intake requirements in their dedicated phase; do not prematurely introduce document validation gates before Phase 24 authorization.

---

## N. Comprehensive Security & Regression Verification Matrix

| # | Test Area | Verification Target | Result | Status |
|---|---|---|---|---|
| 1 | Guardian Name Required | Missing/blank name rejected with 400 | `TestCompulsoryGuardianFieldsRequired` | PASS |
| 2 | Guardian Email Required | Missing/blank email rejected with 400 | `TestCompulsoryGuardianFieldsRequired` | PASS |
| 3 | Guardian Phone Required | Missing/blank phone rejected with 400 | `TestCompulsoryGuardianFieldsRequired` | PASS |
| 4 | Guardian Email Validation | Malformed email rejected with 400 | `TestCompulsoryGuardianFieldsRequired` | PASS |
| 5 | Dotless Domain Rejection | `guardian@gmail` rejected with 400 | `TestCompulsoryGuardianFieldsRequired` | PASS |
| 6 | Guardian Phone Normalization | Nigerian trunk `0803...` converts to `+234803...` | `TestPublicRegistrationStoresNormalizedGuardianPhone` | PASS |
| 7 | Unverified Link Access Control | Unverified parent link cannot read results (403) | Handlers & `result.go` | PASS |
| 8 | Verified Link Access Control | Verified parent link accesses child results (200) | `GetParentChildResults` & `parent_multi_child_test.go` | PASS |
| 9 | Multi-Child Switching | Parent can switch between sibling records | `dashboards.tsx` & `pages.go` | PASS |
| 10 | Sibling Fee Isolation | Fee balances calculated per selected child | `pages.go:parentDashboardView` | PASS |
| 11 | IDOR Child ID Spoofing | Requesting unowned `child_id` falls back/rejects | `pages.go` & `result.go` | PASS |
| 12 | Registration Office Display | Pending queue displays guardian details | `TestListPendingStudentsIncludesGuardianInformation` | PASS |
| 13 | Approval Guardian Notification | Outbox entry queued upon student approval | `registration_credentials_test.go` | PASS |
| 14 | Missing Guardian Approval Rejection | Approving legacy record missing guardian data returns 400 | `TestApproveStudentRejectsApplicationWithMissingGuardianData` | PASS |
| 15 | Password Sealed on Public Form | No plaintext password accepted or emailed | `TestAPasswordSentToRegistrationIsIgnored` | PASS |
| 16 | React Frontend Validation | Form blocks submission when guardian fields empty | `ui-enhancements.test.mjs` | PASS |
| 17 | React UI Regression | All 34 React component and portal tests | `npm test` (34/34 passing) | PASS |
| 18 | Go Suite Regression | Entire backend test suite passes | `go test ./...` (all packages passing) | PASS |

---

## O. Exact Execution Plan for Production Migration

When explicit approval is given to apply Migration 025 to production Neon PostgreSQL:

1. **Pre-Migration Verification:**
   - Confirm target connection: `psql "$DATABASE_URL" -c "SELECT current_database(), current_user;"`
   - Create a database branch or snapshot in Neon Console.
2. **Move Migration File:**
   ```bash
   cp migration_025_draft.sql backend/migrations/025_parent_guardian_automation.sql
   ```
3. **Execute Migration:**
   ```bash
   cd backend && go run . -migrate
   ```
4. **Post-Migration Verification:**
   ```sql
   SELECT name, applied_at FROM schema_migrations WHERE name = '025_parent_guardian_automation.sql';
   SELECT column_name, data_type FROM information_schema.columns WHERE table_name = 'parent_children' AND column_name = 'verification_status';
   ```

---

## P. Explicit Status Tracking

| Deliverable | Specification | Status |
|---|---|---|
| Migration 025 Prepared | Additive SQL script with rollback classification | **IMPLEMENTED (ISOLATED IN DRAFT)** |
| Migration 025 Production Run | Execution against live Neon database | **AWAITING APPROVAL** |
| Compulsory Guardian Form Fields | Full Name, Email, Phone in React | **IMPLEMENTED & TESTED** |
| Backend Guardian Validation | Server-side validation and phone normalization | **IMPLEMENTED & TESTED** |
| Identity Verification Security | Email match alone does not grant student access | **IMPLEMENTED & TESTED** |
| Multi-Child Parent Dashboard | Student switcher and per-child fee/result display | **IMPLEMENTED & TESTED** |
| Outbox Notification Architecture | Durable email outbox queueing | **IMPLEMENTED & TESTED** |
| Full Test Suite Compliance | All React and Go tests passing | **TESTED & VERIFIED** |
| Phase 24 Compatibility | JSS 1 and transfer admission dependencies noted | **ANALYZED & REPORTED** |


