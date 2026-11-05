# 10 · Final migration report

**The application runs with no React at build time or runtime.** It is ready for a controlled deployment to a preview, not yet for production, because real Paystack, Cloudinary and Brevo have not been exercised. Nothing was committed, pushed or deployed.

## Acceptance criteria

| Criterion | Status |
|---|---|
| All React pages have working replacements | PASS |
| All roles retain their functionality | PASS at page level; individual untested actions listed in 02 |
| All dashboards work | PASS |
| All forms submit correctly | PARTIAL: those listed NOT TESTED in 02 were ported but not driven |
| API integrations functional | PASS for this server's API |
| Authentication secure, authorization enforced | PASS |
| Admissions work | PASS locally; final approve and email NOT TESTED in browser |
| Payments in test mode | BLOCKED: needs Paystack test keys |
| Cloudinary works | BLOCKED: needs credentials |
| Brevo email works | BLOCKED: needs a safe test mailbox and key |
| SMS correctly configured | PASS: code and flag unchanged, stays off by default. Delivery NOT TESTED |
| Database records preserved | PASS: no migration; production never touched |
| No required feature removed | PASS |
| No critical security regression | PASS |
| Responsive layouts | PASS at 1440, 768, 390 px, and no overflow at 360 px on admin pages |
| Visual regression checks | PASS, with the gaps listed in 07 |
| Automated tests pass or blockers documented | PASS |
| React not required | PASS: proven with the folders absent |
| Go builds | PASS |
| Ready for controlled deployment | Yes, to a preview first |

## Behaviour that differs from the React build

Each was a defect in React (numbers from 01). Decide if you want any reverted.

| # | Change |
|---|---|
| D1–D3 | Student attendance, My Class, Publish Results and the teacher's Attendance menu now work |
| D4 | Saving a CA score now works. **Teachers can now write CA marks that could not be saved before, so check this workflow is wanted as it stands** |
| D5 | Report card dialog now shows the card, and printing from it prints that card |
| D6 | Invented notices removed, including invented staff names. A failed load now shows an error |
| D7 | Failed notice saves and deletes now show an error instead of success |
| D8 | All current notices (up to 50) can be paged, instead of the first 6 |
| D9 | A new notice appears correctly straight away |
| — | Browser `confirm()` on notice deletion and on discarding marks replaced by the site's dialog, per the repo's conventions test |
| — | The sidebar shows the same items and highlights as before, including Dashboard staying highlighted alongside a `?view=` item |

## Decisions for the owner

1. **Edit notice (D10).** The button is kept but always fails, because the server has no `PUT /api/notices/{id}`. It now says so. Options: add the endpoint, or remove the button. Neither was done, since one invents a feature and the other removes one.
2. **`/admin-staff/add-parent` (D11).** Still a placeholder, as in React. Not in the menu.
3. **Report card and receipt contact details** are hard-coded and differ from the site's (see 06).
4. **Delete React** after committing (see 09).

## An unexplained event

During this work `frontend/static/uploads` (gitignored, untracked) was found empty when it had held 4 local files at the start, along with test files the journeys had written. The folder's timestamps put this at about 10:30 on 2026-11-05. All four were restored from a copy taken at the start, with new modification times. The cause was **not found**: the Go suites and the browser journeys were each re-run afterwards with files in place and removed nothing. Early journey runs did use the real `frontend/` folder, and later ones used a copy.
