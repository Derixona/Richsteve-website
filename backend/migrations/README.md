# PostgreSQL migrations — deliberate, ledgered execution

The 44 numbered SQL files are embedded in the Go binary. **Normal startup never
runs migrations**, including when AUTO_MIGRATE is set. Production startup refuses
pending schema versions; local development warns. Migration authorization is a
separate maintenance action, not server boot.

From `~/Richsteve-website/backend`, with the intended DATABASE_URL configured:

```bash
go run . -migrate-status                  # inspect only
go run . -migrate -migrate-target 044      # local development/test upgrade
# Production only, AFTER backup, review and maintenance authorization:
go run . -migrate -migrate-target 044 -confirm-production-migration
```

Do not paste raw SQL into a provider console or run `for f in migrations/*.sql`.
Not every statement is individually idempotent. Safe repeat execution comes from
the migration ledger, transaction and advisory lock, **not** re-running SQL files.
Never delete ledger rows or edit an applied file to force another execution.

`database.RunMigrationsUpTo` loads files in numeric dependency order, checks recorded
checksums, and runs pending files and ledger inserts in one transaction protected
by a transaction-scoped advisory lock. It uses a bounded migration-lock timeout.
An error rolls back pending work; investigate it before retrying. Targeting 044
also applies **any earlier pending versions**. This incremental timetable release expects
the previous audit and result-bell patches installed and 043 applied; only 044 should be pending. Stop and investigate any different starting state.

## Inventory

001–020 establish records, sessions, academics, payments, assignments and audit
history. Later versions add activation/recovery, office notifications, safety
controls and parent-led access. The filenames in this directory and the output
of `-migrate-status` are the authoritative complete inventory. In particular:

- 036 preserves the historical notification backlog for office review.
- 038–039 correct fee/charge accounting and pending-payment replay handling.
- 040 adds the parent-led/office-record access model.
- 041 adds the class-teacher submission / office Principal review workflow.
- **042_historical_result_cohorts.sql** freezes historical pupil/subject membership,
  adds promotion replay protection and result-parent email scope/version metadata.

- **043_role_result_notifications.sql** adds role-addressed in-app events and
  per-role/account read receipts; new actions only, with no historical replay.

Migration 042 adds tables, views, columns and an index. It does not delete files,
student records, results, promotion history or legacy deletion audit records.
For already reviewed scopes it reconstructs membership **from stored result rows**,
not current enrolment/curriculum. It cannot recover pupils or marks that were never
stored or were already deleted. Reviewed scopes without surviving evidence stay
empty and fail closed; recovery requires authorized historical evidence/backup.
Legacy duplicate promotion history remains intact; the new ledger records one
already-processed operation per pupil/destination session.

Before installation, back up the database, code, private configuration and uploads;
restore-test the database dump into an isolated recovery database. Keep a maintenance
window for migration plus the matching application release. See
[the backup/install/verification guide](../docs/AUDIT_REMEDIATION_INSTALL.md).

New migrations must use a new sequential number; do not change applied SQL. Prefer
additive changes, provide real-DB fresh/upgrade/repeat tests and document recovery.
There is no supported automatic SQL downgrade for 042.

Migration 043 is additive and does not change existing mail/SMS queues, pupil
records or files. Use the matching [043 guide](../docs/RESULT_NOTIFICATIONS_INSTALL.md)
for this incremental release. Keep old 042 instructions as the historical first
upgrade guide, not as the target for installing the bell update.

## Current incremental release: 044

**044_term_schedules.sql** creates revisioned term draft/published snapshots and
append-only application audit history. It does not seed timetables, change result
workflows or delete school data/files. Use the matching
[044 dashboard/timetable guide](../docs/DASHBOARD_TIMETABLE_INSTALL.md) for the
current installation. The 042/043 guides above describe earlier releases, not the
current migration target. Leave additive schedule tables/ledger intact on a
code-only rollback; retain schedules/history for a corrected release.
