# Selected transition preference: Snappy + keep current view

This incremental patch follows `Richsteve-Smooth-Portal-Actions.patch` in
`~/Richsteve-website`. It does not repeat the earlier dashboard/timetable changes.
The local construction baseline 0eb7955 is not a required remote commit hash;
use `git apply --check` against your actual files.

## Your selection

- **Snappy: 100 ms.** Replaces the previous 150ms page/dialog/tab/result-detail
  slide. Reduced-motion users continue to receive no slide animation.
- **Keep current content while updating.** Timetable/calendar refreshes keep the
  current table visible instead of replacing it with a loading paragraph.
  Result-roster refreshes and student-detail changes similarly retain the
  previous rendered view until the next response is ready.
- A small Updating message explicitly identifies the previous view; retained
  controls are temporarily inert/read-only, with aria-busy for assistive tech.
  No marks, pupil identity or class data are relabelled as the new result before
  the server response. Student selection commits only after the response.
- On success the new view replaces the previous one and controls unlock. Error
  states still provide Retry. Timetable failures discard stale in-memory view
  data; result authorization failures clear old details. No old document is
  made into a private-response cache or used to bypass permissions.

The timing is configured to this chosen preference, not a new in-app settings
panel. Nothing here can force a slow database/network to reply in 100ms. Save,
publication and other success messages still require server confirmation.

Ordinary sidebar navigation remains browser/server navigation: the browser keeps
its current document while requesting the next HTML page. There is no new SPA
router, cross-role page cache or speculative request. When visiting a workspace
for the first time there is no previous authorized content to retain, so its
initial loading state may still appear while its API request completes.

This is a presentation/loading-state follow-up. It does not resolve a missing
Cloudinary avatar or diagnose a notifications 503. Those issues still need the
storage/configuration and read-only migration-status checks discussed separately.

## Local install — no migration

Stop your local app, preserve/commit your existing work and take your usual
private backup first. Assuming the downloaded patch is in Downloads:

```bash
cd ~/Richsteve-website
git status --short
PATCH="$HOME/Downloads/Richsteve-Snappy-Keep-Current.patch"
git apply --check "$PATCH"
git apply "$PATCH"
git diff --check
node --test frontend/tests/*.test.mjs
cd backend
go test ./...
go run .
```

If patch checking fails, stop and verify the Smooth Portal Actions prerequisite.
Do not force or use --reject. Restart your normal service instead of `go run .`
where applicable. Hard-refresh the browser to load the new CSS/JavaScript.
**No new SQL migration, database reset, table deletion or configuration secret is
required.** Student portal activation, role permissions, fee gates and the result
workflow are unchanged. Nothing has been pushed or deployed in production.

Ordinary Go tests skip the dedicated database suites unless their test-only
variables are explicitly set. Never point those variables at a live school DB.

## Checks performed

- Frontend Node tests: **50/50 PASS**, including the 100ms/reduced-motion preference
  and retained-view cleanup/reentrant safety.
- Browser journeys on synthetic local data: admin, staff, class teacher,
  subject-only teacher and parent at 1440/390/320px: PASS.
- A deliberately held timetable refresh: the existing table stays visible and
  inert until the response; the Updating label and lock clear after success: PASS.
- Delayed/failed saves, duplicate-save prevention, audience/role restrictions,
  historical result correction, Principal review, promotion, parent visibility,
  bell, logout and simulated-payment regression journeys: PASS.
- Browser verifies the local slide starts with a 100ms duration and reduced
  motion disables it. Changed-JS syntax and patch whitespace checks: PASS.

## Code-only recovery

Stop the app and preserve any work done since applying the patch. If this exact
patch is otherwise unmodified:

```bash
cd ~/Richsteve-website
PATCH="$HOME/Downloads/Richsteve-Snappy-Keep-Current.patch"
git apply --reverse --check "$PATCH"
git apply --reverse "$PATCH"
```

Restart and hard-refresh. No database rollback is involved.
