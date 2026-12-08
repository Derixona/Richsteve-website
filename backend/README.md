# Richsteve Academy backend

Go HTTP service, PostgreSQL via pgx/database/sql, gorilla/mux, server-rendered
HTML and static ES modules. Run commands below from `~/Richsteve-website/backend`.
The frontend is the sibling `../frontend` directory, not a build dependency.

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
required. See [migration safety](migrations/README.md) and
[the 042 installation guide](docs/AUDIT_REMEDIATION_INSTALL.md).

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
and existing stored files remain intact. See [CSV and roles](docs/STUDENT_CSV_AND_ROLES.md).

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

## Tests

```bash
go vet ./...
go test -count=1 ./...
# From repo root:
node --test frontend/tests/*.test.mjs
```

The default suite uses SQL mocks and skips real-DB tests unless explicitly enabled.
CI uses disposable PostgreSQL and these **test-only** variables (never point them
at production, staging with real data or a personal working database):

```bash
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
