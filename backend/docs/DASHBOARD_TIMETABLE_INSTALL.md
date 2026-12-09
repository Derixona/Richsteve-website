# Connected dashboards, role-secure timetable and school calendar

## Starting point and scope

Apply `Richsteve-Dashboard-and-Timetable.patch` to `~/Richsteve-website` AFTER the
previous Audit Remediation and Result Bell / Read-only Principal Review patches.
Migration 043 should already be installed. This is incremental: do not reapply
those patches. The local construction baseline b59cfda is not a required remote
commit; `git apply --check` tests your real file contents.

No push, deployment or production database change has been performed. The patch
contains no environment file, credentials, database export or pupil media.

### Delivered

- Shared connected-page sidebar, calm navy/gold styling, compact term-context
  header, icons, avatar/account link, bell, mobile drawer and dark mode.
- At most five primary links. Existing admin charts, reports, fees, result
  workflow, role guards and parent fee gates are retained.
- Class teachers' Teaching / My class page opens their active-pupil roster.
  Multiple assigned classes get a selector; arbitrary class IDs are rejected.
  Roster result/attendance links retain the chosen class. Subject-only teachers
  do not get class-register, class-attendance or class-result capabilities.
- A real term-based weekly timetable plus a separate dated school-calendar tab.
- Configurable day/start/end for lessons and school-wide breaks, including short
  breaks. **No 12-noon or other break time is hard-coded.** All teaching times
  are wall-clock WAT / Africa/Lagos. Teacher Today view uses school timezone.
- Office drafts, save, publish, withdraw, copy another term and audit history.
  Copy retains calendar dates unchanged: review dates and assignments before save.
- Validation of current class/subject/teacher assignments, teacher and class
  clashes, break overlaps, valid times/dates and calendar audience.
- Optimistic revision conflicts stop one office user overwriting another.
  Publication and its history commit together; draft edits do not change live data.

### Access rules (enforced in Go, not just hidden buttons)

| Account | Read | Manage |
| --- | --- | --- |
| Admin | All term drafts, published status, classes and assignment options | Save/publish/withdraw timetable and calendar |
| Admin staff | Same scheduling access as admin | Same scheduling actions; existing admin-only staffing permissions remain unchanged |
| Teacher | Own published lessons, eligible calendar events; full class timetable only for their currently assigned class-teacher classes | No scheduling writes |
| Parent | Published timetable for a selected verified, active linked child in their current active class; eligible calendar events | No scheduling writes |
| Student / visitor | No new schedule API access | None; student portal stays inactive |

Calendar audiences: Everyone, Teachers only, Parents only, Office only, Selected
class. Teachers see selected-class events for classes they currently teach or
lead. Parents see only their linked child's class events, not other-class or
internal events. Parent timetable responses omit teacher IDs/names and never
include a teacher's complete personal schedule or staff contact information.

Timetable/calendar access is independent of fee clearance. Existing **result**
fee-clearance rules are untouched. Result notifications stay result-only: this
release sends no new schedule bell events, SMS, email or browser push.

Removing a teaching assignment immediately removes its lessons from reader
responses. The office draft flags stale assignments and cannot be republished
until fixed. The current published copy is otherwise independent of office drafts.
Withdraw hides BOTH timetable and calendar for that term immediately; the draft,
past snapshots/history and all unrelated school records remain stored.

Timetables use current class membership, not frozen historical result cohorts.
A promoted pupil's old result access is unaffected. This release is not room
booking, exam-room allocation, automatic timetable generation, attendance marking
from lessons or a parent view of internal staff schedules. Calendar events have
an optional start time, not a separate event-end-time scheduler.

## 1. Preserve your local work and take private backups

Stop the local application and any workers first. If a Git push auto-deploys,
arrange the release/migration window before pushing anything.

```bash
cd ~/Richsteve-website
git status --short
git log -1 --oneline
```

Safely commit or preserve the previously installed patches and your own work.
Do not use reset/force/--reject to work around a failed patch check.

```bash
umask 077
BACKUP="$HOME/Richsteve-backups/pre-dashboard-timetable-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$BACKUP"
git rev-parse HEAD > "$BACKUP/base-commit.txt"
git diff --binary HEAD > "$BACKUP/local-changes.patch"
tar --exclude='.git' --exclude='node_modules' --exclude='.cache' \
    -czf "$BACKUP/website-files.tar.gz" -C "$HOME" Richsteve-website
```

Back up UPLOAD_ROOT separately if it is outside the checkout. Keep remote-media
snapshots too. These private backups may contain secrets and pupil information;
do not commit or upload them.

Privately set DATABASE_URL to the intended application database. Verify the
host/database through your normal private configuration process. **Do not point
a test run at the school's live database.**

```bash
: "${DATABASE_URL:?Set the intended database URL privately first}"
pg_dump --format=custom --no-owner --no-acl \
    --file="$BACKUP/database.dump" "$DATABASE_URL"
pg_restore --list "$BACKUP/database.dump" > "$BACKUP/database-contents.txt"
sha256sum "$BACKUP/database.dump" "$BACKUP/website-files.tar.gz" > "$BACKUP/SHA256SUMS"
```

Restore-test the dump on a separate, empty recovery database before proceeding:

```bash
: "${RECOVERY_DATABASE_URL:?Set an empty isolated recovery database URL}"
[ "$RECOVERY_DATABASE_URL" != "$DATABASE_URL" ] || exit 1
pg_restore --no-owner --no-acl --exit-on-error \
    --dbname="$RECOVERY_DATABASE_URL" "$BACKUP/database.dump"
```

## 2. Apply the incremental patch

Assuming the downloaded patch is in Downloads:

```bash
cd ~/Richsteve-website
PATCH="$HOME/Downloads/Richsteve-Dashboard-and-Timetable.patch"
git apply --check "$PATCH"
git apply "$PATCH"
git diff --check
git diff --stat HEAD
```

If `--check` fails, stop. Confirm the two prerequisite patches are installed and
compare changed files. Do not apply this patch a second time if already applied.

## 3. Validate and apply migration 044 explicitly

```bash
cd ~/Richsteve-website/backend
go test ./...
go vet ./...
go run . -migrate-status
```

Normal tests skip opt-in database suites when their dedicated test variables are
unset. Full destructive database tests require an isolated disposable test DB;
see existing safe-testing documentation. Never derive test URLs from a live DB.

Check that 001–043 are already applied and **044_term_schedules.sql** is the
expected pending migration. Stop if unexpected earlier migrations are pending.
On your intended local development/test database:

```bash
go run . -migrate -migrate-target 044
go run . -migrate-status
```

The runner refuses production migrations without its explicit confirmation flag.
Do not bypass it to make a local command work. A production release requires its
own authorized maintenance window, verified backup/restore and deliberate
`-confirm-production-migration` invocation against the intended DB.

Migration 044 only creates `term_schedules`, `term_schedule_history` and their
index. It does not invent schedules or update/delete results, children, links,
fees, uploads, notices or notifications. Re-running the runner is ledger-safe.
Normal server startup never auto-migrates.

```bash
cd ~/Richsteve-website
node --test frontend/tests/*.test.mjs
cd backend
go run .
```

No frontend build step or package install is required for the native ES modules.
Restart your usual service instead of `go run .` if that is how you run locally.
Hard-refresh the browser after updating static files.

## 4. Set up and check the real school schedule

1. Admin ensures academic sessions/terms, official classes, class-subject links
   and teacher subject assignments exist. Class-teacher assignment alone does
   not automatically grant a subject-teaching assignment. Admin-staff can select
   valid assignments but cannot change the existing admin-only staffing rules.
2. Admin/admin-staff: Academics → Timetable & calendar. Select the intended term.
3. Add lessons using the existing teaching-assignment picker. Enter actual days
   and start/end times. Add short and other breaks for each applicable weekday.
4. Calendar tab: add events, dates, optional time/location and a deliberate
   audience. A Selected class event targets one class; create another for another
   class where needed.
5. Save draft. Review the grid and editable list, or copy another term into a
   draft and review all dates/assignments. Saving is NOT publishing.
6. Publish saved draft. Check using a teacher and linked parent account.
7. Teacher: Teaching → My timetable & calendar. Own lessons are read-only; class
   teachers can choose a full timetable for their assigned class(es).
8. Parent: Children & learning → Timetable & calendar. Switch linked children.
   No unrelated class, internal event, draft or editing tools should appear.
9. Check a subject-only teacher: no class-register/result tools. Check My class
   for a class teacher: complete active roster and only assigned class options.
10. Verify existing charts, report printing, bell, result locking, Principal
    review/publication and parent result-fee rules still operate normally.
11. Test light/dark modes and narrow mobile widths. Tables scroll inside their
    panel rather than making the whole page overflow.

If a save returns a revision conflict, reload and reconcile office changes rather
than repeatedly saving an old screen. If assignments changed, re-select affected
lessons in Edit lessons and breaks. If publication must be hidden, use Withdraw
publication (it hides the timetable and calendar together, not school results).

## Recovery

- Stop the app/workers before rollback. Check private backups and release state.
- If only code needs reverting and these exact patch changes are otherwise
  unmodified, `git apply --reverse --check "$PATCH"` then
  `git apply --reverse "$PATCH"` from `~/Richsteve-website` restores the old code.
  Preserve any subsequent local changes before reversing.
- Leave migration 044 tables and ledger intact: old code ignores the additive
  tables, retaining schedules/history for a later corrected release. **Do not
  drop tables or delete migration ledger rows as a routine rollback.**
- For genuine data recovery, restore the verified dump to a NEW isolated recovery
  DB first, check it, then arrange the authorized cutover. Reverting a live DB
  discards writes after the backup; never restore over newer pupil/payment data
  merely to undo a visual update.

## Validation performed for this patch

- Full `go test -race -count=1 -p 1 ./...` with all five dedicated test database
  variables pointed at a private synthetic, local disposable database: PASS.
- `go vet ./...`: PASS. Frontend Node tests: 45/45 PASS. Modified JS syntax: PASS.
- Browser journey: admin, staff, class teacher, subject-only teacher and parent at
  1440/390/320px; light/dark schedule shell, calendar tabs, roster-first landing,
  notification bell and logout: PASS.
- Browser scheduling: staff copy-term draft, add lesson/break/events, save/publish,
  teacher/parent read-only audiences, blocked parent write/unrelated-child read,
  stale-version rejection, outage/retry and immediate withdrawal: PASS.
- Real-DB tests: migration fresh/043 upgrade/repeat, data preservation, draft/live
  separation, clash validation, role denial, revoked assignments/parent links,
  audit rollback, two simultaneous office edits and multi-class roster scope: PASS.
- Existing historical result-cohort, Principal review, correction, promotion,
  parent-result visibility, notification and simulated-payment regressions: PASS.

These checks used synthetic records and stubbed external services, not production.
They do not replace the school's own backup, release and acceptance checks.
