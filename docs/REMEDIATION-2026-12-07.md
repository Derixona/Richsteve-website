# Remediation Summary — 7 December 2026

Work against the 10-point fix list: business flow, deployment readiness,
OWASP/PortSwigger security, `.env`, full testing, teacher responsibilities,
payments/results/CA correctness, payment-charge clarity, duplicate-flow
removal, and charge-at-PayNow.

**Status: implemented and unit-tested locally. Not yet committed.**
`git status` shows the changes; review, then commit.

---

## ⚠️ Actions required from you before deployment

1. **Fill in `backend/.env`** (created for you, git-ignored, all secrets
   blank). Never commit it. Committable templates: `backend/.env.example`
   (local) and `backend/.env.production.example` (production).
2. **Set the payment charge**: `PAYMENT_CHARGE_PERCENT` in `.env` / Render.
   `0` (or unset) = no charge. Example: `2.5` = 2.5% school charge.
   Invalid values (text, negative, >100) now **refuse server startup** in
   deployed environments instead of silently mis-charging families.
3. **Run migration 038** on the production database (`./app -migrate`;
   production also needs `-confirm-production-migration`). It adds
   `payments.fee_amount` / `payments.charge_amount` and backfills existing
   rows (`fee = amount_paid`, `charge = 0` — true, because no charge existed
   when they were written). Additive and safe to re-run.
4. ~~Confirm who enters exam marks~~ — **confirmed by the school**: the
   assigned subject teacher enters CA **and** exam marks for their subject(s)
   (see §6). No action needed.

---

## 1–2. Business flow & deployment readiness

- Startup validation (`ValidateDeploymentConfiguration`) now also validates
  `PAYMENT_CHARGE_PERCENT`.
- `render.yaml` declares `PAYMENT_CHARGE_PERCENT` (sync: false) and points
  at the real `.env.production.example` / deployment docs.
- Production still refuses to boot without JWT ≥32 chars, DB, Cloudinary,
  HTTPS base URL, admin credentials, mail, and matching Paystack keys.

## 3. Security (OWASP / PortSwigger)

Verified already strong: CSP/HSTS/security headers, same-origin write
protection, body limits, rate limits, parameterized SQL everywhere, no XSS
sinks, bcrypt cost 14, HS256 JWT with rotation/revocation, upload
allowlist + content sniffing (GIF included).

Fixed in this pass:

- **Error leakage**: payment export returned raw database errors to the
  client (`Database query error: …`). Now logged server-side with a generic
  message. Other `err.Error()` sites were audited and verified to return
  only fixed validator/sentinel messages.
- **Login timing / account enumeration**: a wrong password for a real
  account cost ~1 bcrypt comparison; a non-existent identifier cost ~0.
  Every no-account login path now burns an equivalent dummy bcrypt
  comparison (`helpers.BurnDummyPasswordCheck`), so timing no longer reveals
  which identifiers exist.
- **Password hashes in list/detail queries**: `password_hashed` was being
  selected into models by student/teacher/parent list and detail endpoints
  (it never reached JSON thanks to `json:"-"`, but defense-in-depth):
  removed from all non-authentication selects.
- **Teacher IDOR holes** (see §6): any teacher could previously list any
  class's students, open any student's CA form, and file CA for a student
  in a class they were not assigned to. All closed server-side.

`govulncheck`: **0 vulnerabilities affecting this code**.

## 4. `.env`

- `backend/.env` — created, blank secrets, git-ignored. **Fill it yourself.**
- `backend/.env.example`, `backend/.env.production.example` — committable
  templates documenting every variable, including the new
  `PAYMENT_CHARGE_PERCENT`.

## 5. Testing

- `go vet ./...` — pass.
- `go test -count=1 ./...` — **pass, all 12 packages** (includes new tests
  for the charge at checkout, multi-subject assignment entry, whole-batch
  refusal when one subject is unassigned, CA access scoping, attendance
  membership, export split, charge validation).
- `node --test frontend/tests/*.test.mjs` — **32/32 pass**.
- `govulncheck ./...` — 0 affecting vulnerabilities.
- ⚠️ Database-backed integration tests (Postgres) could not run in this
  environment — CI runs them (Postgres 17). Migration 038 is simple additive
  SQL, but please let CI/your staging DB be the first real run.

## 6. Teacher responsibilities (enforced server-side, not just UI)

**Score entry follows subject assignment** (confirmed by the school): a
teacher enters **CA and exam marks** for exactly the (class, subject) pairs
an administrator assigned them. One teacher may hold **several subjects** —
in one class or across classes — and each assignment is checked per subject
on every write. A **class teacher assigned a subject enters that subject's
marks like any subject teacher**; class-teacher status by itself confers no
score-entry rights.

| Role | Can do | Cannot do |
|---|---|---|
| **Subject Teacher** (per assigned subject) | Enter CA **and exam** marks for students in their assigned class–subject(s) — as many subjects as assigned | Enter marks for unassigned subjects/classes (whole batch refused if any subject is unassigned) |
| **Class Teacher** (of that class) | Mark attendance for own class; review the CA sheet for own class; publish own class results; **plus** subject-teacher rights for any subject they are assigned to teach | Enter marks for subjects they are not assigned to; anything in other classes |
| **Admin Staff** | Limited office functions as before (records, fees view, notices, etc.) | Enter scores; approve payments; export payments; publish (existing guards unchanged) |

Implementation: `authorizeScoreWrite` / `requireAssignedSubject` in
`backend/handlers/teacher_assignments.go`, applied in both score write
paths (`SaveResultsBatch` checks every distinct subject; `SaveSubjectResults`
checks its one subject) and in the subjects picker
(`GetSubjectsForClass` lists only the teacher's assigned subjects for the
class). The dedicated CA endpoint (`/teacher/ca/save`) remains CA-only by
design and preserves exam marks, but the UI no longer uses it — Score Entry
is the single entry point (see §9).

Also fixed: `SaveClassAttendance` now verifies every named student is
actually in the class being marked (previously only the teacher's class
role was checked), and `GetCAClasses` / `GetCAClassStudents` /
`GetStudentCAEntry` are scoped to classes the teacher works in (class
teacher of the class, or a subject assignment in it).

## 7. Payments, results & CA calculations

- Fee settlement now sums **`fee_amount`** (fee portion only) in outstanding
  balances, initialize-time checks, and the fee service — the charge can
  never settle a fee. Money-received totals (admin dashboard, trends,
  `TotalAmountPaid`) still sum `amount_paid` (the total families paid),
  which is the correct figure for "money taken".
- CA 0–30 / Exam 0–70 / Total / grades verified consistent between Go
  services and `frontend/static/js/core/scoring.js` (A≥75 … E<40).
- Published results remain read-only on every write path.
- **Fee-locked results**: when the class teacher publishes a class result, a
  student who still owes any billed fee — school fees or any other fee type
  billed to their class in the active session/term — cannot see it. A payment
  still awaiting the office's approval does not clear the balance, so
  "pending" payments leave the result locked too. The server refuses
  *before fetching any marks* (403 with code `fee_outstanding` and the amount
  owed; no result data is sent at all), and the student's result page shows a
  blurred placeholder sheet with a lock message directing them to contact
  the school admin to settle their fees (students also get a Make Payment
  button; parents see the same lock for their child, without the button,
  since online payment is student-only). The gate **fails closed**: if fee
  clearance cannot be verified, results are withheld (500) rather than
  released on an assumption of payment. The parent endpoint
  (`/result/child-results`) is gated identically.

## 8 + 10. Payment charge — clear, and added at Pay Now checkout

- **Configurable**: `PAYMENT_CHARGE_PERCENT` (default `0` = no charge),
  parsed in exactly one place (`helpers.PaymentChargePercentValue`),
  validated at startup.
- **At checkout (server-side)**: `InitializePayment` computes
  outstanding fee → charge → total from the database fee structure and sends
  the total to Paystack in kobo, once. The browser never computes amounts.
  Verified by test: ₦25,000 at 2.5% → Paystack charged ₦25,625
  (2,562,500 kobo), row stored as fee 25,000 + charge 625.
- **Clear to the student before paying**: the Pay Now confirmation now shows
  a breakdown — Outstanding fee / School payment charge (x%) / Total to pay —
  and explains the school charge is separate from Paystack's processing fee.
  With 0% it says no charge applies. The fees page also notes the charge
  when configured.
- **Clear afterwards**: payment detail, official receipt (fee line + charge
  line), and the admin CSV/ZIP export (Fee Amount / School Payment Charge /
  Amount Paid columns) all show the split. `amount_paid` remains the total
  for Paystack reconciliation.

## 9. Duplicate flows removed

- **One score-entry page**: the per-student CA modal flow and the stub
  "Result Preparation" page are retired. Score Entry is now the single
  place marks are entered — CA and exam, for each of the teacher's assigned
  subjects. Old CA/result-prep links land on a pointer page instead of a
  dead end, and the two duplicate sidebar entries were removed.
- Publish page no longer claims "CA imported ✓ / calculations finalized ✓"
  without checking — it now directs the class teacher to verify Class CA
  Review and Score Entry before publishing.

---

## Changed areas (for review)

Backend: `handlers/payment.go`, `payment_export.go`,
`continuous_assessment.go`, `student_attendance.go`, `result.go`,
`result_batch.go`, `teacher_assignments.go`, `auth.go`, `pages.go`,
`teachers.go`, `parents.go`, `student.go`, `frontend.go`;
`helpers/deployment_config.go`, `helpers/hash.go`;
`models/payments.go`; `services/fee_service.go`, `payment_totals.go`;
`migrations/038_payment_fee_and_charge_amounts.sql` (new).
Frontend: `portal/scores.js`, `portal/academic.js`, `portal/payments.js`,
`portal/receipt.js`. Config: `render.yaml`, `backend/.env.example`,
`backend/.env.production.example` (new). Tests updated/added throughout.

## 10. Deep audit round 2 + live test (2026-12-07)

A second audit pass looked for dead/time-wasting functionality, edge cases
and fail-open gates, then the app was run for real against a local
PostgreSQL 17 (all 39 migrations applied cleanly) and exercised end to end.

### Critical bug found by the live test: bcrypt hashes mangled by the .env loader

Admin login failed live with a generic "Invalid credentials" while teacher
and student logins worked. Root cause: `godotenv` expands `$VAR` references
in unquoted .env values, and a bcrypt hash (`$2a$14$...`) had its `$2a`/`$14`
segments expanded to empty strings — so `ADMIN_PASSWORD_HASH` arrived
truncated and unreadable (`IsUsablePasswordHash` false, correctly logged
server-side). `.env.example` documented exactly that unquoted form, so the
documented setup path produced an admin account no password could ever
match. Fix in `internal/dotenv`: literal `*_PASSWORD_HASH` values that are
bcrypt-shaped are rescued from the raw file before godotenv runs (platform
values still win), with a regression test; the examples now also recommend
single-quoting or the `_B64` form. Verified live: admin login 200 after the
fix, 401 before it.

### Dead code removed

- `ParentHandler.GetParentDashboard` — never routed, duplicated the
  server-rendered parent dashboard, and its payments query omitted
  `payment_status`/`approval_status` (the exact stale-query hazard its own
  comment warned about). Removed; parent pages render via `pages.go`.
- `AdminSettingsHandler.GetTeacherProfile` / `UpdateTeacherAvatar` — never
  routed; teacher avatars already go through `TeacherHandler.UpdateAvatar`
  (`/teacher/avatar`). Removed.
- Route audit: all remaining duplicate path registrations are
  method-differentiated (GET/POST/PUT/DELETE) or `Accept`-differentiated —
  no true duplicates. No TODO/stub handlers remain. Remaining legacy
  template-file lists in `handlers/feedback.go` are unreachable fallbacks
  (the portal/public renderers short-circuit first) — harmless, left alone.
- Bounded per-row loops (session terms, CA-review subjects, promotion
  roster checks) were reviewed and left: the cardinalities are small
  (sessions, ~15 subjects) or transactional by necessity.

### Payment edge case closed: one live attempt per fee

`InitializePayment` retired superseded attempts then inserted — two
concurrent requests could both pass the retire step and both create live
Paystack checkouts for the same fee (double payment risk). Migration 039
adds a partial unique index (one `pending` row per student/fee/session/
term, retiring pre-existing duplicates to `abandoned` first, which
reconciliation can still revive), and the handler now treats the resulting
23505 as a lost race: retire the winner and retry once. Unit-tested and
verified live (second pending insert refused by the index).

### Cloudinary diagnostic redesigned to respect the secret guards

The first `scripts/check_cloudinary` draft read the API secret and held a
signed URL itself, violating the source-audit tests that confine both to
`services/cloudinary_service.go`. The check now lives inside the service as
`CloudinaryService.HealthCheck` (authenticated upload → signed fetch →
byte verification → delete; returns facts only, never a URL), and the
script merely calls it and prints missing-variable *names*.
`go run ./scripts/check_cloudinary` from `backend/` runs it.

### Live test results (local Postgres, seeded JSS 1 class)

- Migrations 001–039 apply cleanly from empty; server boots, `/health` 200.
- Admin/teacher/student logins 200 (wrong-password path 401, timing-safe);
  unauthenticated protected route 401.
- Teacher (assigned Mathematics + English): assignments 200, mark sheet
  200, batch save of CA+exam for both subjects 200; a student token
  attempting the same save gets 403.
- Scores entered for all 15 class subjects → class-teacher publish 200.
- Paid student: `GET /result/my-results` 200 with all 15 published
  subjects. Owing student (₦50,000 tuition outstanding): 403
  `fee_outstanding` with the amount owed and **no marks in the body** —
  the fee lock works live, with the blurred "contact the school admin"
  overlay on the page.
- Attendance: own-class save 200; student from another class 400 (nothing
  written); invalid status 400.
- `/payment/outstanding`: owing student ₦50,000 UNPAID, paid student PAID.
- Pay Now with no Paystack keys configured: graceful 502, friendly message.
- Avatar upload + fetch works via the local-disk fallback (development).
  Cloudinary itself could **not** be live-verified: `CLOUDINARY_*` are
  still empty in `backend/.env`. Partial config is correctly refused
  (exit 1, names only). Fill the three values into `backend/.env` (never
  paste secrets in chat) and run `go run ./scripts/check_cloudinary` —
  it will upload/fetch/delete a throwaway authenticated asset and report.
- Pages `/`, `/login`, `/admin/dashboard`, `/teacher/score-entry`,
  `/student/result`, `/admin/feedback` all 200; static JS/CSS 200.
- Full suites after all fixes: `go vet` clean, `go test -count=1 ./...`
  PASS (12 packages), node tests 32/32 PASS.

### Dashboard money figures — decision resolved

`pages.go` fee-collection trend and dashboard receipts keep summing
`amount_paid` (total money taken, including any school charge), matching
`services.TotalAmountPaid` and their "Approved collections" labels. Fee
*settlement* sums (`fee_service`, checkout outstanding) remain on
`fee_amount` so a charge can never settle a fee. No change needed.

Still yours to decide/test: the intended `PAYMENT_CHARGE_PERCENT`
(currently 0), email/SMS/Paystack provider credentials, and the live
Cloudinary check above.

## 11. UI contrast pass + repository history purge (2026-12-07)

### Colour contrast (measured in headless Chromium, WCAG ratios)

Audited computed styles on 13 page/theme combinations (home, apply, login,
about, academics, admissions, gallery, contact, admin dashboard/payments,
teacher score entry, student result — light and dark). Initial failures:
52 elements below 4.5:1. Fixes, all token-based in `styles.css` passes 1–9:

- **Light theme**: gold accent *text* (#fed65b on white/cream = 1.3:1) is now
  dark gold #7a5600 (6.0–6.6:1) for eyebrows/gold accents/typewriter cursor;
  `--dashboard-text-muted` darkened #64748b → #4f6378 (4.55 → 5.9:1 on the
  light background); small grey labels on cream (auth brand, registration
  subtitle/session line, field hints, OR divider, brand divider) darkened to
  pass 4.5:1; explicit placeholder colours in both themes.
- **Dark portal**: generic text (p/li/td/labels/small/legends) previously fell
  back to light-theme `--muted` (1.7:1) / `--navy` (1.0:1); now uses the
  dashboard text tokens. The navy Logout button (forced navy by the
  gold-button rule) and the navy CSV export button (same rule) are excluded;
  the gold skip-link got navy text.
- **Dark public pages**: previously no dark scheme at all. Body, headings,
  links, cards, inputs and the cream/white panels (auth card, registration
  card, upload dropzones, passport panels, export toolbar, notices, motto
  card) now have scoped dark surfaces; the auth/apply page's own near-white
  gradient + photo now go dark with a `screen` blend. The navy footer and the
  white official result sheet / payment receipt deliberately stay as they
  are (the receipt is a printed document) with protected descendant colours.
- Inline `style="color:…"` attributes in templates (which override any theme)
  were converted to classes: registration session line, progress percent
  (JS in `registration.js` no longer sets inline colour — it toggles
  `.is-complete`), apply field legends/hints, passport fieldsets, admissions
  status spans.

Result: **0 failures** across all 13 combinations (~1,300 elements), verified
by screenshot in both themes.

### Repository cleanup + history purge

Removed from HEAD: 13 unreferenced images in `frontend/static/assets/img/`
(1.png, 2.png, 3.png, ___1_-removebg-preview.png, calender.jpg,
favicon-256x256.png, pngwing.com.png, sudent_Pratical1/2/4/6.jpeg,
timetable1.jpg, footer-hand.svg — no template/JS/CSS/Go/SQL references;
~950 KB).

Purged from **all git history** (filter-repo rewrite, then aggressive GC):
`pgtest2/` (3,127 files — an extracted PostgreSQL: .deb packages, server
binaries and a `pgdata` database directory incl. WAL), `Figma/` screenshots,
`phase35-evidence/` + `phase36-2-evidence/` logs/screenshots,
`frontend/react/` (the removed React experiment), root `img/` design sources
(incl. a 5.8 MB .eps), `FIGMA_DESIGN_HANDOFF*`, old static copies (`Admin/`,
`Ai-gen/`, `JS/`, `Richsteve/`, `css/`), report clutter (`audit_reports/`,
`database-audit-reports/`, `migration-reports/`, `remediation-reports/`,
`docs/archive/`, `docs/migrations/`, root `RCCU_*`/`PHASE*`/`FIGMA_*`/
`GALLERY_*`/`PAYMENT_LIFECYCLE_*` reports), one-off migration scripts
(`scripts/neon-to-supabase/`), compiled binaries (`backend/app`,
`school-backend/school-backend`, `frontend/static/assets/vendor/three.module.min.js`),
drafts and stray files (`migration_025_draft.sql`, `migration_026_draft.sql`,
`scratch/`, `code.sh`, `design.png`, `studentdashboard.jpeg`, `dashbord.html`,
`.vscode/`), and the 13 unused images above. No `.env` file or real secret was
ever committed (checked across all refs). `.gitignore` now blocks these paths
from returning. **Force-push required** — see the deployment note in the
handoff message; collaborators must re-clone.
