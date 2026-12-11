# Richsteve Academy — Website & School Portal

Public school website and parent, teacher and school-office portals. The
student dashboard layout is retained for future use but student sign-in,
self-registration, activation and document/photo uploads are inactive.

## Current roles and workflow

| Role | Supported work |
| --- | --- |
| Parent | Register with a chosen password and sign in immediately; see only office-verified linked children; payments, receipts and published results subject to existing fee rules |
| Teacher | Assigned class score entry, individual teacher remarks, submission and attendance; no result publication |
| Admin staff | Student directory/import, verified parent linking, Principal remarks, publish/unpublish and explicit correction return |
| Main admin | Office functions plus restricted administration and notification-queue review |
| Student | Stored pupil record only; dashboard templates preserved but no active account access |

Parents cannot choose a child during signup. The office verifies the relationship
and links an existing parent from the student's **Link parent** action. Registration
and admission no longer generate student passwords or student activation email.

### Results

1. The assigned class teacher prepares every subject and an individual teacher
   comment, then submits a class/session/term for office review.
2. Submission freezes its pupil cohort and subject list. Promotion, graduation,
   transfer and later curriculum changes cannot rewrite that reviewed term.
3. Teacher editing is locked after submission. Admin **or admin staff** adds
   individual Principal remarks and publishes when all required work is complete.
4. Unpublish immediately hides results from parents after the transaction commits,
   returns them to office review and retains the teacher lock. Only an explicit
   **Return for correction** allows the teacher to edit again, including a returned
   frozen historical term. Correction clears that pupil's stale Principal remark.
5. Publication queues an email for each verified linked active parent with an email
   address. No student email is needed. There is no automatic paid result SMS.
   Delivery failures appear in the main-admin notification queue from the first
   failed attempt, retry automatically, and remain reviewable after exhaustion. Pending announcements are suppressed on withdrawal or
   revoked access. Email already accepted by a provider cannot be recalled.

The old direct result-delete endpoint returns **410**; correction must use the
review workflow. Promotion requires the expected source class and destination
session; pupil class, session, replay ledger and history commit atomically.
Repeated promotion to the same destination session cannot advance the pupil twice.

### Role-based result notifications

Every active portal has a header bell with a persistent unread count and a
dropdown. Admin and admin-staff receive teacher submissions. The assigned class
teacher receives office correction returns and publication/withdrawal updates.
Verified linked active parents receive publication notifications, even without
an email address. Parents still need the existing fee clearance to open results.
Teachers see the saved Principal’s review as plain read-only text; no teacher can
edit that review, and subject-only teachers do not gain class-result access.

Read state belongs to the signed-in role **and account**, not browser storage.
Open results marks that event read; Mark read and Mark all read are also available.
Counts refresh on page load, opening the bell, tab focus/visibility and every
30 seconds in a visible tab. Parent events disappear on withdrawal, version change,
revoked links or inactive status; deassigned class teachers lose event access.
The bell is in-app only: no new email, SMS, browser push or paid notification.
Migration 043 is additive and does not replay old result actions into inboxes.
Installation guides are distributed separately, outside this repository.

### Student records and CSV

Student details are information-only: no passport/photo, admission-document or
Published Results section. Student passport/admission-document uploads are
unavailable to **all roles**, including admin/staff. Existing records/files and
unrelated upload features are preserved.

CSV import is preview then confirm, not an account or file-upload workflow. The
same validation applies to manual office creation. Required CSV headers:

```csv
full_name,reg_number,class,session
Ada Example,RSA-2026-001,Primary 4,2026/2027
```

Use configured class/session names and a nonempty, unique admission number.
The optional gender column accepts male, female or blank. No password, activation, photo or document
columns are accepted. Parent-contact information never creates a relationship link.

## Tech stack

| Layer | Technology |
| --- | --- |
| Backend | Go 1.27.5+ (gorilla/mux, pgx v5, golang-jwt v5, bcrypt) |
| Database | PostgreSQL 17 (44 embedded migrations, applied deliberately — never automatically) |
| Frontend | Server-rendered HTML templates + vanilla CSS/JS (ES modules, no build step) |
| Payments | Paystack (checkout + signed webhooks) |
| Media | Cloudinary (authenticated delivery, signed URLs) |
| Email / SMS | Brevo or SMTP; SMS provider optional (off unless configured) |
| Hosting | Render (`render.yaml`); Neon for PostgreSQL |

## Project structure

```
backend/                 Go service: handlers, services, middleware, models
  migrations/            Numbered SQL migrations (embedded in the binary)
  scripts/check_cloudinary/  One-off Cloudinary health diagnostic
frontend/
  templates/             layouts/, components/, pages/public/, pages/portal/
  static/css/            styles.css (light & dark themes)
  static/js/             core/, public/, portal/, components/
  static/assets/img/     Site images (logo, photos, gallery defaults)
render.yaml              Render service definition
```

## Getting started (local development)

Prerequisites: **Go 1.27.5 or newer patched compatible release**, **PostgreSQL 17**, and **Node 22+** (for JS tests, matching CI).

The minimum Go patch release is security-sensitive. CI reads `backend/go.mod`;
configure the production build toolchain to meet the same minimum and rebuild
the binary when upgrading Go. An already deployed binary is not updated by
changing this file or the toolchain requirement alone.

```bash
git clone https://github.com/Derixona/Richsteve-website.git
cd Richsteve-website/backend

cp .env.example .env        # fill in your local values (see below)

go run . -migrate-status    # see pending migrations (read-only)
go run . -migrate           # apply them to your local database
go run .                    # http://localhost:3000
```

Generate the initial admin password hash:

```bash
go run scripts/generate_admin.go "your-strong-password"
# the helper prints a bcrypt hash; base64-encode the hash for ADMIN_PASSWORD_HASH_B64
```

> **Never commit `backend/.env`.** It is git-ignored; the committed
> templates are `.env.example` (local) and `.env.production.example`.

### Key environment variables

| Variable | Purpose |
| --- | --- |
| `APP_ENV` | `development` / `production` (production boots only with a complete, safe config) |
| `APP_BASE_URL` | Canonical https origin, e.g. `https://richsteveschool.com.ng` |
| `DATABASE_URL` | PostgreSQL connection string |
| `JWT_SECRET` | Session signing secret (32+ chars in production) |
| `ADMIN_ID`, `ADMIN_PASSWORD_HASH_B64` | Bootstrap administrator login |
| `CLOUDINARY_CLOUD_NAME` / `_API_KEY` / `_API_SECRET` | Media storage (required in production) |
| `PAYSTACK_SECRET_KEY` / `PAYSTACK_PUBLIC_KEY` | Payments (both test or both live) |
| `PAYMENT_CHARGE_PERCENT` | Optional school charge at checkout, e.g. `2.5` |
| `MAIL_PROVIDER`, `BREVO_API_KEY`, `MAIL_FROM` | Email delivery |
| `PORT` | Listen port (default 3000) |

## Deployment

The service deploys on **Render** from `render.yaml` (build: Go binary;
health check: `/health`). Before first production deploy:

1. Set every required variable (the server refuses to boot — and Render
   keeps the old instance serving — until the config is complete).
2. Point DNS for the school domain at Render and set `APP_BASE_URL`.
3. Run migrations once, deliberately:
   `go run . -migrate -confirm-production-migration`
4. Set the Paystack webhook URL to `https://<your-domain>/payment/webhook`.
5. Verify media with `go run ./scripts/check_cloudinary`.

## Testing

```bash
cd ~/Richsteve-website/backend
go vet ./...
go test -count=1 ./...
go build ./...
go mod verify

cd ~/Richsteve-website
node --experimental-default-type=module --test frontend/tests/*.test.mjs
```

CI (`.github/workflows/ci.yml`) runs the Go suite on PostgreSQL 17,
`govulncheck`, and the JS tests. Optional Playwright browser suites live
in `frontend/tests/e2e/` and run only with `RUN_BROWSER_TESTS=1`.

## Security notes

- Passwords hashed with bcrypt (cost 14); login uses a dummy-hash timing
  burn so unknown accounts take the same time as wrong passwords.
- JWT sessions (HS256, 24h, unique `jti`); role checks on every API route.
- Score entry is assignment-scoped server-side; the fee gate returns
  **no result data** for an uncleared child to the linked parent (fail-closed).
- Strict CSP and security headers; parameterized SQL throughout;
  uploads allow-listed by type and size; generic error messages (no
  internal details leaked); signed Cloudinary URLs generated server-side.
- Public forms explicitly POST (no credentials or personal data in URLs),
  and signed-out deep links redirect to login with a sanitized return
  path (open-redirect safe).

---

*Richsteve Academy — raising learners with character, curiosity and
excellence.* For enquiries, use the **Contact** page on the website.

## Connected dashboards and term schedules (044)

The shared navy/gold portal shell uses connected active sidebar tabs, compact
term context and five primary destinations. Admin/admin-staff manage termly
lesson schedules, school-wide breaks and audience-scoped calendar events under
Academics. Teachers and linked parents receive published, server-scoped read-only
views; no new student access or schedule notifications are enabled.

Install this incremental update **after migration 043 and its matching bell
patch**. Back up first, inspect migration status, and apply migration 044
explicitly using the runner described in backend/migrations/README.md.

## Smooth portal interactions (follow-up, no new migration)

Snappy transitions use the selected **100 ms** animation preference and respect
reduced motion. The current page stays visible while the next view loads; there
is no replacement skeleton. Immediate action/navigation progress and
current-page module preloading complement lean workspace rendering. These are
UI timings, not a promise of 100 ms server responses. Home charts
still load on the overview; unrelated workspace/directory pages avoid unused
legacy queries. Server-confirmed saves, role guards and fee gates are unchanged.
Use the separately supplied incremental installation guide.


## Repository hygiene and security follow-up

Installation/release guides are kept outside Git; `docs/` directories are ignored.
The root, backend and frontend READMEs and migration instructions remain available.
Ignoring/deleting a directory does not remove earlier Git history; history cleanup
is a separate, coordinated maintenance task performed from a complete clone.

Saving an employee role change revokes that employee's teacher/staff sessions in
the same transaction. They must sign in again. Protected responses and login
responses use `no-store`; private avatars cannot be stored either. Notification
failures log a fixed operation stage and sanitised SQLSTATE, not raw driver errors.


## Current reports, receipts and dashboard layout

Official report cards are passport-free in every supported portal, preview,
print and PDF path; the crest and pupil identification remain. Stored photographs
are not deleted. Teacher photos are not a prerequisite for generating reports.
The parent result page keeps its subject chart and Principal remark without a
second on-screen subject table; the complete table stays in the official report.

The shared print layout retains nested receipt/report containers, prints the
active dialog rather than the dashboard behind it, and lets long tables continue
onto later pages. Receipt approval/verification and parent fee restrictions still
apply. A4 portrait is the default; browser headers and footers are controlled by
the browser print dialog. Validate real printer settings separately from PDF tests.

Teacher Overview groups assigned subjects by class. Class teachers also have a
session/term-filtered Top 5 carousel limited to their current assigned classes and
complete, published result cohorts. Ranking uses raw term averages and competition
ranks; fifth-place ties remain included. Cards are short, sharp-corner rectangles,
flat by default, with a reduced-motion-aware hover lift and no visible Pause
control. Auto-sliding stops for hover/focus, hidden/off-screen pages and reduced
motion. This is read-only; office publication and teacher editing locks are unchanged.

Public navigation remains pinned at the top while scrolling, retaining its normal
space above the content and the existing mobile menu. Dashboard navigation remains
separate and role-scoped.
