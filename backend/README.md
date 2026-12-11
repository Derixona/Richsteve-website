# Richsteve Academy backend

Go HTTP service, PostgreSQL via pgx/database/sql, gorilla/mux, server-rendered
HTML and static ES modules. Run commands below from `~/Richsteve-website/backend`.
The frontend is the sibling `../frontend` directory, not a build dependency.

Use **Go 1.27.5 or a newer patched compatible release**, as required by `go.mod`.
Update the production build toolchain and rebuild before deploying; already-running
binaries do not acquire standard-library security fixes automatically.

## Configuration and local running

Copy `.env.example` to `.env` and configure a local DATABASE_URL, JWT_SECRET,
admin/admin-staff IDs and password hashes. Never commit credentials. Prefer the
base64 password-hash variables documented in the environment example; the helper
`go run ./scripts/generate_admin.go "your-strong-password"` prints a **bcrypt**
hash, not base64. Encode only that hash if using a `_B64` variable.

```bash
go run . -migrate-status
go run . -migrate                 # deliberate LOCAL migration, then exit
go run .                         # PORT setting controls the listener
```

There is **no automatic startup migration** and AUTO_MIGRATE does not authorize
schema changes. Never run a shell loop over migrations/*.sql: use the embedded,
ledgered runner. For production migrations the explicit confirmation flag is
required. See [migration safety](migrations/README.md). Keep private installation
guides outside the repository.

Email uses the configured Brevo or SMTP provider. Result publication persists a
parent-email outbox entry inside its database transaction; it does not contact a
provider in the HTTP request. Missing/failed email delivery does not undo published
results, but a database failure to queue eligible messages rolls publication back.
Failures appear in the main-admin queue from their first failed attempt, with
retry status and a retry/cancel action. No student credentials or automatic paid
result SMS are issued.

## Accounts, student records and CSV

Parents choose a password and sign in immediately; the office controls verified
child links. Teachers use supported onboarding/activation and password recovery.
Admin and admin-staff are school-office roles. Student login, self-registration,
activation and document/photo uploads are inactive for all roles. Student templates
and existing stored files remain intact. CSV fields are described in the root README.

JWT sessions are persisted with the authenticated role; every protected request
checks the session and account status. Ownership is checked separately from role.
A matching email address is never sufficient to grant a parent access to a child.

## Results

Only the assigned class teacher prepares scores (CA 0–30; exam 0–70), adds
individual teacher remarks and submits. Submission locks teacher editing and
freezes pupils/subjects for that class/session/term. Admin **or admin staff** adds
the Principal's individual remarks and publishes. Unpublish hides parent results
while retaining the teacher lock. Only explicit correction return reopens teacher
editing; a corrected pupil needs fresh Principal review before republishing.

Historical review uses frozen cohorts, not current class/status. Promotion,
transfer, graduation and curriculum edits do not remove reviewed pupils/subjects.
Existing fee-clearance checks still apply to parent result APIs. Direct DELETE
/result/{id} is retired (410 for main admin; 403 for other roles).

Promotion requires student_ids, expected_class and academic_session_id. It locks
pupil rows in ID order and commits class/session, history and replay ledger in one
transaction. A previously processed pupil/destination session is a safe replay;
a changed source class aborts the transaction. Missing/inactive pupils are reported
as skipped, not silently promoted. The UI sends its preview's expected class.

Publication queues eligible verified parents, independent of student email/login.
The worker rechecks publication version, active parent, relationship and email;
withdrawal suppresses pending announcements. Review/parent/link share locks span
the bounded provider call, so an already-started send serializes before withdrawal
or revocation. No email can be recalled after provider acceptance. Provider success
followed by transaction/network failure can cause a duplicate retry: this is a
durable **at-least-once** outbox, not a claim of exactly-once external delivery.

## Role-based in-app result bell (043)

`GET /api/notifications` returns the latest 30 accessible events, total visible
unread count and snapshot cutoff. `POST /api/notifications/{id}/read` acknowledges
one accessible event; `POST /api/notifications/read-all` accepts `through_id` from
the last fetched snapshot. A concurrent newer event stays unread. Reads are
persisted per authenticated role+account. Request query/body recipient IDs never
override session identity. Counts and read actions share the same visibility rule.

The transition transaction inserts office events on submit; assigned-class-teacher
events on return, publish and unpublish; and individual verified-linked-parent
events on publish. Failure to persist a required bell event rolls the transition
back. Event keys deduplicate a scope/version/action/recipient. This feature does
not call the mail/SMS outboxes and never sends result marks in notification text.
Parents without email receive the in-app event normally. Existing result APIs
still enforce relationship and fee rules independently.

The shared header bell polls every 30 seconds while visible and refreshes on load,
open and returning to the tab. No websocket/browser-push permission is required.
Opening a dropdown alone does not mark anything read. A read action by one user
cannot clear another user's count. Parent list/read access rechecks the published
version, active parent and verified link; teacher access rechecks class assignment.
Parent announcements are not kept visible after unpublish/revocation, nor do older
publication versions reappear after republication. Already delivered email remains
subject to the separate at-least-once delivery limitations above.

The class teacher sees a plain read-only Principal review panel, including saved
remarks during office review before publication. Subject-only teachers gain no
class access. The existing Principal-write handler rejects **all** teacher requests
before a database write. Admin and admin-staff retain editing in submitted state.

Migration 043 creates only event/read-receipt tables and a recipient index; no
historical event backfill, file deletion or existing record rewrite. Install on
top of the audit-remediation/042 release using the separately supplied guide.

## Tests

```bash
cd ~/Richsteve-website/backend
go vet ./...
go test -count=1 ./...

cd ~/Richsteve-website
node --experimental-default-type=module --test frontend/tests/*.test.mjs
```

The default suite uses SQL mocks and skips real-DB tests unless explicitly enabled.
CI uses disposable PostgreSQL and these **test-only** variables (never point them
at production, staging with real data or a personal working database):

```bash
cd ~/Richsteve-website/backend
export RCCU_ALLOW_DESTRUCTIVE_DB_TESTS=1
export RCCU_MIGRATION_TEST_DATABASE_URL="$TEST_DATABASE_URL"
export RCCU_AUDIT_TEST_DATABASE_URL="$TEST_DATABASE_URL"
export PENDING_TEST_DATABASE_URL="$TEST_DATABASE_URL"
export FEE_TEST_DATABASE_URL="$TEST_DATABASE_URL"
export REGNUMBER_TEST_DATABASE_URL="$TEST_DATABASE_URL"
go test -count=1 -p 1 ./...
```

Set TEST_DATABASE_URL yourself to an isolated synthetic database. Tests create/drop
schemas; some explicitly permitted suites clean their fixture tables. Checked-in
regressions exercise fresh/repeated migration, legacy migration backfill, parent
signup/linking, disabled student access, teacher submission and Principal review,
visibility withdrawal, historical corrections after promotion/transfer/graduation,
concurrent promotion replay, batch rollback, outbox failure/retry/revocation and
simulated Paystack payments. External mail/payment requests are captured, not sent.

Optional current-role browser journey:

```bash
RCCU_AUDIT_BROWSER=true RCCU_PLAYWRIGHT_MODULE=/path/to/node_modules/playwright \
RCCU_CHROME_PATH=/path/to/chromium go test -run TestAuditDatabaseUserJourneys -count=1 -v .
```

It additionally needs the same isolated DB opt-ins. It covers admin, admin-staff,
teacher and parent pages at desktop/mobile widths; no student login is expected.

## Term schedules and connected portal shell (044)

`GET /api/schedules` is authenticated and role-scoped: admin/staff receive drafts
and setup options; teachers receive their own published lessons or their assigned
class-teacher class timetable; parents receive a verified linked child's current
class timetable. Only admin/staff may `POST /api/schedules` to save/publish/withdraw.
Every mutation checks a revision and atomically stores an audit snapshot.
Calendar audiences are filtered on the server. Drafts never leak through query
parameters. Student/visitor access is denied. Schedule access has no fee gate;
existing result fee gates and result-only bell events are unchanged.

Migration 044 is additive. Timetable breaks/times must be configured by the office;
there are no invented live lessons or assumed short-break times.
See migrations/README.md for the explicit migration runner and safety rules.

## Portal interaction/performance follow-up

After the 044 dashboard/timetable release, the separate smooth-actions patch
adds lightweight workspace shells, allowlisted page-module preloads and client
progress/short-slide feedback. It adds **no migration** and no response cache or
client-side auth/router shortcut. Overview calculations are retained.
Installation guides are supplied separately, outside this repository.


## Security follow-up

Every employee role save revokes that employee's `teacher` and `staff` sessions
atomically with the role/leadership changes; the employee must sign in again.
Private responses (including denied requests) and token-bearing login responses
send `Cache-Control: no-store`. Avatar handlers preserve this restriction.

The bell logs `event=portal_notification_failure` with a fixed `stage`, `kind`
and sanitised five-character `sqlstate`. No raw SQL/DSN/recipient data is logged
by this diagnostic. A `42P01` generally means a missing relation: inspect migration
status read-only, do not blindly reapply migrations. `42703` generally means a
missing column; `42501` means insufficient privilege. `unknown` requires further
private investigation; a stage alone does not establish a root cause.
