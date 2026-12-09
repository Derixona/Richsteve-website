# Smooth portal interactions — incremental patch

## Starting point

Apply `Richsteve-Smooth-Portal-Actions.patch` in `~/Richsteve-website` AFTER the
Dashboard and Timetable patch. That earlier patch and migration 044 remain the
prerequisites. This update contains only the follow-up performance/interaction
changes. Local construction baseline 3bcc671 is not a required remote commit:
`git apply --check` validates your actual files.

**No new database migration.** No production changes, push or deployment have
been performed. No pupil data, secrets or environment configuration are shipped.

## What was added and improved

1. **150 ms slide-in:** dashboard content enters with a small 7px slide and soft
   fade, rather than a long effect. Timetable/calendar tab changes and student
   result-detail changes have the same short local transition. Dialogs enter
   gently. Animation never delays a request, navigation, save or success message.
2. **Immediate navigation feedback:** clicking a normal same-portal link shows
   Opening page immediately and outlines the selected link. Actual navigation
   remains a normal server-authorized page request, not a new SPA/router.
   Ctrl/Cmd clicks, downloads, external/cross-role links and hash jumps are not
   intercepted. Unsaved-change browser prompts still work.
3. **Shared request feedback:** active page loads and actions show a small,
   non-blocking progress indicator. When an initiating button remains present it
   also gets a spinner/aria-busy state; repeated clicks on that pending button
   are suppressed. Existing action-specific disabled/busy guards remain intact.
   A slow-request message advises against resubmission. Progress is not a fake
   percentage and does not claim that a pending mutation has succeeded.
4. **Confirmed saves only:** success still requires a successful server reply.
   Errors/aborts clear pending state and retain normal retry/error handling.
   The common request function adds balanced start/end UI events; it does not
   retry, coalesce, cache or optimistically complete mutations.
5. **Less unnecessary server work:** admin/admin-staff hubs and timetables skip
   home-only dashboard counts/charts. Teacher workspaces skip unused home
   attendance/subject totals. Parent timetable shell skips fee-summary work but
   retains parent identity/requested-child checks. Office directories for students/parents/teachers and the admin payment screen avoid fetching legacy table rows
   that were discarded before the frontend fetched its own authorized API data.
   The actual OVERVIEW still calculates and displays its charts/statistics.
6. **Earlier current-page JavaScript loading:** the server emits a constant,
   allowlisted module-preload URL for the current page. This reduces the import
   discovery waterfall. It does not prefetch other portals or confidential APIs.
7. **Quieter button animation:** per-letter exit/ripple effects are removed on
   portal workflow buttons; public-site CTA styling is unchanged.
8. **Accessibility and layering:** reduced-motion preference disables slides and
   spinner rotation. Status is screen-reader announced. The bell stays above
   entering content; progress is hidden on printed reports. Background bell
   polling and term-context reads stay visually quiet.

No result/approval permissions, timetable audiences, teacher locks, parent links,
fee gates, notification recipients, upload restrictions or inactive student
routes are changed. Every API continues to enforce its existing authorization.
There is no private-response cache, speculative access or persisted client data.

## Speed expectations

The change removes specific unnecessary database work and starts the page module
earlier. The 150ms effects are visual transitions, NOT a promised request time.
Actual save/publish duration still depends on network latency, database load and
hosting/cold starts. No production latency improvement percentage is claimed.

Normal navigation intentionally still requests a fresh authorized page. We did
not add a client-side router that might leave stale permissions, result state,
background listeners or unsaved forms behind.

## Local installation

1. Stop your local app/workers. Preserve/commit your own changes and the previously
   installed Dashboard/Timetable patch. Use your usual private code/database/media
   backup process before releasing; this patch does not modify the schema.
2. Make a private code backup and check/apply the downloaded patch:

```bash
cd ~/Richsteve-website
git status --short
umask 077
BACKUP="$HOME/Richsteve-backups/pre-smooth-portal-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$BACKUP"
git rev-parse HEAD > "$BACKUP/base-commit.txt"
git diff --binary HEAD > "$BACKUP/local-changes.patch"
tar --exclude='.git' --exclude='node_modules' --exclude='.cache' \
  -czf "$BACKUP/website-files.tar.gz" -C "$HOME" Richsteve-website

PATCH="$HOME/Downloads/Richsteve-Smooth-Portal-Actions.patch"
git apply --check "$PATCH"
git apply "$PATCH"
git diff --check
```

If the check fails, stop and compare the prerequisite patch/local modifications.
Do not force or use --reject. Backups may contain private config/pupil records;
keep them outside Git and do not upload them here.

3. Validate and restart locally:

```bash
cd ~/Richsteve-website
node --test frontend/tests/*.test.mjs
cd backend
go test ./...
go vet ./...
go run .
```

Use your normal service restart rather than `go run .` if appropriate. No frontend
build/package install is required. Hard-refresh each browser after updating the
JS/CSS. **Do not run a new migration for this patch.** Keep the existing 044 ledger.

Ordinary Go tests skip dedicated database suites unless their test-only variables
are set. Never aim those variables at the live school database. Full database
validation requires an explicitly isolated disposable DB per the existing safe
DB-testing guide.

For normal browsing, keep APP_DEBUG=false in your intended local configuration
if you do not need live template reparsing. Debug mode deliberately reparses
all templates on requests and is slower; restart after editing templates when
using non-debug mode. No private .env settings are changed by this patch.

## Acceptance checks

- Every role: click sidebar links; page opens with immediate feedback and a short
  slide (or no animation with reduced motion). Normal Back/Forward/logout works.
- Admin/admin staff: directories/payment views still load correct API data;
  overview charts, financial totals and reports remain available.
- Timetable/calendar tabs change locally. Save a draft: pending appears before
  the reply; success appears only after confirmation. Under a test-only simulated
  failure, draft edits remain and a retry can be performed.
- Teacher: correct class/subject-only navigation, result preparation/locks and
  read-only Principal review remain unchanged.
- Parent: only linked-child published schedules/results; fee gates and calendar
  audience restrictions still apply. No internal or draft content appears.
- Bell dropdown, mobile menu and dialogs remain clickable above content.
- Result/attendance edits are never reported as saved simply because a slide or
  spinner finished. Check slow connections using a safe test environment.

## Validation performed

- Go full race suite with five explicit synthetic local test DB URLs: PASS.
- Go vet: PASS. Frontend Node tests: **48/48 PASS**. Changed JS syntax: PASS.
- Query-expectation tests: lean office/teacher pages skip unused home/legacy
  queries while retaining profile and teacher-responsibility checks: PASS.
- Real browser, five role types at 1440/390/320px: overview, directories, payments,
  timetable/calendar, roster, result workflow, light/dark bell and logout: PASS.
- Deliberately held navigation/write: immediate feedback, no early success,
  duplicate save protection; failed-save recovery; 150ms local slide and
  reduced-motion behavior: PASS.
- Existing historical results, Principal review, correction, promotion, parent
  visibility and simulated-payment journeys: PASS.

Tests used synthetic records and simulated external providers, not production.
They do not replace the school's release/backup/acceptance checks.

## Code-only recovery

Stop the app and preserve any changes made after installation. For an otherwise
unmodified application of this exact patch:

```bash
cd ~/Richsteve-website
PATCH="$HOME/Downloads/Richsteve-Smooth-Portal-Actions.patch"
git apply --reverse --check "$PATCH"
git apply --reverse "$PATCH"
```

Restart the previous code and hard-refresh. There is no SQL rollback: this update
has no migration or data rewrite. Never drop timetable/history/notification tables
or restore an older database just to reverse these presentation/code changes.
