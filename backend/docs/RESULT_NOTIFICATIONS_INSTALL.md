# Result notifications and read-only Principal review — incremental install

## What this update changes

- Saved Principal remarks are visible to the assigned class teacher as plain,
  read-only text during office review and after publication. No teacher can edit
  the Principal review; subject-only teachers do not gain another class's access.
- The navy results banner keeps readable white text and light-gold accents in
  light and dark themes.
- Every active dashboard (admin, admin-staff, teacher, parent) has the same header
  notification bell. It does not add a main navigation item or activate students.
- New result events are stored transactionally with the result action:

| Event | Recipients |
| --- | --- |
| Teacher submits/resubmits class results | Admin and admin-staff |
| Office returns corrections | Assigned class teacher |
| Office publishes/republishes | Assigned class teacher and each active, verified linked parent |
| Office unpublishes | Assigned class teacher; parent publication entries become inaccessible |

Subject-only teachers keep their bell but receive no class-result events unless
assigned as that class teacher. No school notices or unrelated events are included
in this first version. Saved remarks alone do not generate a new bell event.

Counts/read state are server-side per role and account. Opening the dropdown alone
does not mark messages read. Open results acknowledges that event; Mark read and
Mark all read are explicit alternatives. The dropdown shows the newest 30 events;
the count includes all accessible unread events. Mark all read acknowledges older
events too, but not events arriving after the fetched snapshot's cutoff.

The bell refreshes on page load, when opened, when returning to a visible tab and
every 30 seconds while visible. It is not websocket/browser push. Notification
links select the relevant class/session/term or linked child. Parent fee gates
remain unchanged, and notifications do not expose scores or Principal remarks.
Revoked/unverified links, inactive parents, withdrawn/obsolete publication versions
and deassigned class teachers are rechecked on both list and read requests.

This bell uses **no email, paid SMS or browser-push permission**. Existing email
publication/retry behavior is unchanged. Stored event/read-receipt rows are kept;
migration 043 does not backfill historical actions into new inboxes.

## Required starting point

Install on `~/Richsteve-website` **after** the previous
`Richsteve-Audit-Remediation.patch`, with migration 042 already applied. Do not
reapply that earlier patch. This new patch contains only the follow-up changes.
A local baseline commit used to construct it is not a required GitHub commit hash;
`git apply --check` verifies your actual file contents.

First ensure the previous work is committed or otherwise safely preserved and
review your local changes. Do not use reset, force or --reject to bypass conflicts.
Stop local application/notification workers before changing the shared schema.
If GitHub pushes auto-deploy your app, arrange the migration/release maintenance
window before pushing. No push, production migration or deployment is performed
by this patch delivery.

## 1. Back up before applying/migrating

```bash
cd ~/Richsteve-website
git status --short
git log -1 --oneline
(cd backend && go run . -migrate-status)

umask 077
BACKUP="$HOME/Richsteve-backups/pre-result-bell-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$BACKUP"
git rev-parse HEAD > "$BACKUP/base-commit.txt"
git diff --binary HEAD > "$BACKUP/local-changes.patch"
tar --exclude='.git' --exclude='node_modules' --exclude='.cache' \
    -czf "$BACKUP/website-files.tar.gz" -C "$HOME" Richsteve-website
```

Back up UPLOAD_ROOT separately if outside the checkout, and retain remote-media
provider backups/snapshots. Archives contain private configuration/pupil data;
keep them private, outside Git and outside this conversation.

Supply the intended DATABASE_URL privately, without echoing credentials:

```bash
: "${DATABASE_URL:?Set the intended application database URL privately}"
pg_dump --format=custom --no-owner --no-acl \
    --file="$BACKUP/database.dump" "$DATABASE_URL"
pg_restore --list "$BACKUP/database.dump" > "$BACKUP/database-contents.txt"
sha256sum "$BACKUP/database.dump" "$BACKUP/website-files.tar.gz" > "$BACKUP/SHA256SUMS"
```

Retain a database-provider snapshot if available. Restore-test the dump into a
separately provisioned **empty, isolated recovery database**, not the app database:

```bash
: "${RECOVERY_DATABASE_URL:?Set an empty isolated recovery database URL}"
[ "$RECOVERY_DATABASE_URL" != "$DATABASE_URL" ] || exit 1
pg_restore --no-owner --no-acl --exit-on-error \
    --dbname="$RECOVERY_DATABASE_URL" "$BACKUP/database.dump"
```

Verify the actual destination yourself; string inequality alone is not proof of
isolation. Confirm representative pupil/result/payment records after restoration.

## 2. Apply the follow-up patch

Download `Richsteve-Result-Bell-and-Readonly-Review.patch` to Downloads:

```bash
cd ~/Richsteve-website
git apply --check "$HOME/Downloads/Richsteve-Result-Bell-and-Readonly-Review.patch"
git apply "$HOME/Downloads/Richsteve-Result-Bell-and-Readonly-Review.patch"
git diff --check
```

If checking fails, stop and reconcile the source difference rather than forcing.
The patch includes only source, schema, tests and documentation—not credentials,
node_modules, production data, screenshots or backups.

## 3. Test and deliberately apply migration 043

```bash
cd ~/Richsteve-website/backend
go vet ./...
go test -count=1 ./...
(cd .. && node --test frontend/tests/*.test.mjs)
go run . -migrate-status
# LOCAL development/test only:
go run . -migrate -migrate-target 043
go run . -migrate-status
go run .
```

For a separately authorized production maintenance action, replace the local
migration command with:

```bash
go run . -migrate -migrate-target 043 -confirm-production-migration
```

Check DATABASE_URL/APP_ENV before execution. Starting from the previous audit
release, only 043 should be pending. Target 043 also applies any earlier pending
migrations, so stop if the starting state differs. Never run SQL files manually,
delete/edit migration ledger entries or turn on AUTO_MIGRATE. Deploy/start the
matching new application only after the planned migration succeeds.

Migration 043 creates portal_notifications, portal_notification_reads and a
recipient index. It does not rewrite scores, pupil records/files, promotion
history or mail/SMS queues. Repeat safety comes from the ledgered runner, not
rerunning SQL manually. Normal server startup does not migrate automatically.

## 4. Smoke-test with synthetic records

1. Teacher submits: admin and admin-staff bells each gain an unread event. Subject
   teachers and unrelated parents receive none.
2. Read it as admin: admin-staff's unread count must remain unchanged. Reload to
   confirm persistence; opening the dropdown alone must not acknowledge events.
3. Open results from the office bell: verify the right class/session/term loads.
   Save an individual Principal remark. The class teacher can see it, with no
   Principal textarea/form/save controls, while the class remains under review.
4. Teacher API attempts to save Principal remarks still return 403; no role switch
   in a browser payload can grant editing rights.
5. Return corrections: only the assigned class teacher receives the return event.
   The existing explicit-return teacher editing rule is unchanged.
6. Publish: the class teacher receives a publication event. Each active verified
   linked parent receives one per pupil, including parents with no email address.
   Opening the parent notification selects that child; normal fee rules still apply.
7. Unpublish/revoke the relationship: the parent's matching bell entry and count
   disappear on refresh. Parent result APIs must still deny/hide access immediately;
   a stale bell never grants result access. Deassigning a teacher hides their class
   result events. Republish creates a fresh versioned notification.
8. Simulate a notification API failure: the dropdown reports the failure and offers
   Retry instead of pretending the inbox is empty. Check desktop and 390/320px,
   light/dark themes, badge count, dropdown bounds, keyboard Escape and focus.

Default Go tests do not run opt-in DB regressions. See backend/README.md for the
explicit test-only variables and destructive-test authorization. Use a disposable
synthetic test DB only—never production or the recovery copy you need to retain.
The optional browser journey checks all four roles, persisted counts, scoped links,
read-only Principal review, API denial, contrast, retry and 320/390/1440px layouts.

## Recovery

Before migrating, an otherwise untouched patch can be reversed with
`git apply -R --check` and `git apply -R` while the application is stopped. After
043, do not delete its tables or ledger row to downgrade. Keep the matching code
or stop writes and restore-test the verified code/database/files backup in an
isolated recovery environment before any separately authorized cutover. Reconcile
new payments/results before recovery; restoring an old dump loses later writes.
