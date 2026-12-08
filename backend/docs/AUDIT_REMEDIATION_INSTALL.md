# Audit remediation — incremental patch installation

**Target:** `~/Richsteve-website`, audited main commit
`df06f9cae7e0e70ffbcc1ba631b619acd04cd6c6` (already includes the previous
Principal/student-directory/no-student-upload work). This is an incremental
patch, not a replacement project, archive or deployment instruction.

Do not reapply older patches to this base. Nothing in delivery pushes to GitHub
or changes a deployed server. The student dashboard layout, navy/gold themes,
charts/navigation and unrelated upload features are retained.

## 1. Preflight and backups — before applying or migrating

Stop local application/notification workers and arrange a maintenance window
before modifying a shared/production database. Do not let old/new application
instances write during the upgrade. Verify your working tree and migration state:

```bash
cd ~/Richsteve-website
git status --short
git rev-parse HEAD
(cd backend && go run . -migrate-status)
```

Require a clean worktree, the audited base above, and migrations through 041.
If any differ, stop: preserve your changes and reconcile first; do not force,
reset, edit migration history or run older patches to make the check pass.

Create a private backup outside the checkout. These files include secrets and
pupil information; do not upload them or attach them to a support conversation.

```bash
cd ~/Richsteve-website
umask 077
BACKUP="$HOME/Richsteve-backups/pre-audit-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$BACKUP"
git rev-parse HEAD > "$BACKUP/base-commit.txt"
git diff --binary > "$BACKUP/uncommitted.patch"
tar --exclude='.git' --exclude='node_modules' --exclude='.cache' \
    -czf "$BACKUP/website-files.tar.gz" -C "$HOME" Richsteve-website
# Also back up the configured UPLOAD_ROOT if outside this checkout, and retain
# the Cloudinary/provider backup or snapshot for stored remote files.
```

Use the **intended application database** for the backup only. Supply DATABASE_URL
privately in your shell without printing it. Do not put a real URL in this guide.

```bash
: "${DATABASE_URL:?Set the intended database URL privately before backing up}"
pg_dump --format=custom --no-owner --no-acl \
    --file="$BACKUP/database.dump" "$DATABASE_URL"
pg_restore --list "$BACKUP/database.dump" > "$BACKUP/database-contents.txt"
sha256sum "$BACKUP/database.dump" "$BACKUP/website-files.tar.gz" \
    > "$BACKUP/SHA256SUMS"
```

Retain a provider database snapshot where available. A readable dump is not a
restore test: restore it to a **new, empty isolated recovery database**, confirm
pupil/result/payment counts and inspect representative historical reports there.
Use a separately provisioned RECOVERY_DATABASE_URL, never the application URL:

```bash
: "${RECOVERY_DATABASE_URL:?Set an empty isolated recovery database URL}"
[ "$RECOVERY_DATABASE_URL" != "$DATABASE_URL" ] || exit 1
pg_restore --no-owner --no-acl --exit-on-error \
    --dbname="$RECOVERY_DATABASE_URL" "$BACKUP/database.dump"
```

The string inequality is only an extra check, not proof of isolation. Verify the
actual host/database yourself. Do not restore over a working application database.

## 2. Apply the single incremental patch

Download `Richsteve-Audit-Remediation.patch` to your Downloads folder, then:

```bash
cd ~/Richsteve-website
git apply --check "$HOME/Downloads/Richsteve-Audit-Remediation.patch"
git apply "$HOME/Downloads/Richsteve-Audit-Remediation.patch"
git diff --check
git status --short
```

If checking fails, stop and retain the output; do not use --reject, force or a
hard reset. The patch contains new migration 042, code/tests and these guides.
It contains no credentials, pupil exports, node_modules or database dump.

## 3. Validate code, then deliberately apply migration 042

With Go 1.27+, Node and the application's normal local configuration:

```bash
cd ~/Richsteve-website/backend
go vet ./...
go test -count=1 ./...
(cd .. && node --test frontend/tests/*.test.mjs)
go run . -migrate-status
# LOCAL development/test only:
go run . -migrate -migrate-target 042
go run . -migrate-status
```

For a separately authorized production maintenance step, **instead of** the local
migration command, use:

```bash
go run . -migrate -migrate-target 042 -confirm-production-migration
```

Check the selected DATABASE_URL/APP_ENV before any migration. Target 042 does not
skip earlier pending versions: an expected upgrade from this base applies only
042. Do not continue if status shows an unexpected starting schema. Never run SQL
files manually or remove schema_migrations entries. Do not enable AUTO_MIGRATE.

Migration 042 is additive: it creates historical cohort snapshots/views, a
promotion replay ledger and result-email outbox metadata. Already reviewed cohorts
are backfilled from existing result rows, not today's class roll or curriculum.
It retains existing marks, student files, records and legacy promotion history.
It cannot reconstruct previously deleted/missing marks. Empty historical reviewed
scopes intentionally fail closed; investigate an authorized backup rather than
filling them from current pupils. No destructive down migration is included.

## 4. Start locally and smoke-test

```bash
cd ~/Richsteve-website/backend
go run .
```

Use the configured PORT and normal local accounts. Verify:

- Parent signup accepts a chosen password and immediate sign-in, without a child
  link; only the office links an existing parent after verification.
- Directory CSV preview/confirm uses only full_name, reg_number, class, session,
  optional gender. Student photo/document uploads remain unavailable to all roles.
- Assigned teacher saves all subjects/individual comments and submits; office
  reviews, adds every Principal remark, publishes. Teacher cannot publish/edit
  submitted work. Both admin and admin-staff can review/publish/unpublish.
- With a synthetic pupil, promote once and replay the same request: class advances
  once, session changes with it, and only one new history row is recorded.
- Reopen the original historical class/session/term after promotion. Pupils,
  subjects and marks remain. Unpublish hides parent results but retains teacher
  lock. Explicit return permits correction and invalidates stale Principal review;
  teacher resubmits, office reviews and republishes.
- Verified linked active parents with email are queued, even when student email
  is blank. Phone-only parents retain portal access but cannot receive email.
  No auto-paid result SMS is generated. Check the main-admin Notification Queue
  after a simulated mail failure: first failures show the reason/retry state;
  exhausted failures are retained and can be retried or suppressed.
- Withdrawing before delivery or revoking the relationship suppresses pending
  announcements. A provider-accepted email/downloaded report cannot be recalled.

The outbox is at-least-once: a provider success followed by a DB/network failure
can cause a retry duplicate. Review/link locks span the bounded mail-provider call;
a withdrawal/revocation arriving during a send waits for that in-flight attempt.
After the withdrawal succeeds, parent API visibility is revoked and pending mail
is suppressed. Do not describe this as recall or exactly-once external delivery.

## 5. Automated integration verification (disposable DB only)

See [backend tests](../README.md#tests) for all six opt-in variables and the
explicit destructive-test authorization. Never point them at live/staging data.
The suite creates/drops test schemas and selected tests clean fixture tables.
Do not run it against the backup/recovery copy you need to preserve.

Delivery validation used isolated synthetic PostgreSQL only, captured mail,
simulated Paystack and headless Chromium. Checked regressions include 041→042
backfill without changing existing records/files/marks, fresh/repeated migration,
historical review after promotion/transfer/graduation, atomic/replay/concurrent
promotion, direct-delete denial, queue rollback, failure/retry/withdrawal/revocation,
current-role signup/authorization and parent fee/result visibility.

## Recovery and rollback

Before migration, `git apply -R --check` then `git apply -R` can undo an otherwise
untouched patch. Never reverse code while the new server is running. After 042,
do not drop its columns/tables or erase its ledger entry to roll back. Keep the
matching release or stop the app and use the verified pre-upgrade **database and
files** backup in an isolated recovery environment; reconcile any writes made
since the backup before a separately authorized recovery cutover. Restoring an
old dump over new payments/results loses data. No push, production migration or
deployment is performed by this patch delivery.
