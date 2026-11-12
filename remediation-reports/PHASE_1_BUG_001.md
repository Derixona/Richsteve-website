# Richsteve Academy — Remediation Phase 1: BUG-001

**Defect:** Passwords and personal data can be sent in the URL when a form is submitted before its script loads
**Severity:** HIGH (UI-06, SEC-08)
**Production:** https://richsteveschool.com.ng (not deployed, no production data touched)
**Implemented:** 2026-11-09 (earlier session, uncommitted)
**Re-verified:** 2026-11-12 (this report; every result below comes from a run on 2026-11-12)

---

## 1. Confirmed root cause

The UAT finding was confirmed against the source at `HEAD` (`90eb4c4`). The six public forms had no `method` or `action` attribute:

| Form | Template (at HEAD) | Sensitive fields |
|---|---|---|
| Login | `frontend/templates/pages/public/login.html:75` | identifier, password |
| Forgot password | `frontend/templates/pages/public/forgot-password.html:10` | email |
| Reset password | `frontend/templates/pages/public/reset-password.html:15` | new_password, confirm_password |
| Activate account | `frontend/templates/pages/public/activate.html:15` | new_password, confirm_password |
| Feedback | `frontend/templates/pages/public/feedback.html:16` | name, email, message |
| Admissions | `frontend/templates/pages/public/apply.html:61` | applicant and guardian PII |

A `<form>` with no `method` submits as `GET` to the current URL. Page scripts are ES modules, which are deferred and then load the page module dynamically, so on slow links the form is usable before `addEventListener('submit', …)` and `preventDefault()` run (UAT measured 4.8–6.1 s on 3G). Pressing Enter or clicking Submit in that window made the browser navigate to `GET /login?identifier=…&password=…`.

**Other forms checked:**
- **Portal forms** (`frontend/static/js/portal/*.js`) are created by JavaScript with `onSubmit` attached when the element is built. They don't exist before the script runs, so they can't race.
- **Admin feedback filter** (`portal/messages.js:150`) is an intentional `GET` search form. It sends only search, status, category and rating filters, none of which are sensitive.
- No other template contains a `<form>`.

---

## 2. Files modified for BUG-001

| File | Change |
|---|---|
| `frontend/templates/pages/public/login.html` | `method="post" action="/login"`; submit button `disabled` |
| `frontend/templates/pages/public/forgot-password.html` | `method="post" action="/password/forgot"`; button `disabled` |
| `frontend/templates/pages/public/reset-password.html` | `method="post" action="/password/reset"`; button `disabled` |
| `frontend/templates/pages/public/activate.html` | `method="post" action="/account/activate"`; button `disabled` |
| `frontend/templates/pages/public/feedback.html` | `method="post" action="/feedback"`; button `disabled`, plus a `<noscript>` submit button |
| `frontend/templates/pages/public/apply.html` | `method="post" action="/apply" enctype="multipart/form-data"`; button `disabled` |
| `frontend/static/js/public/login.js` | Enables the button only after the submit handler is bound; re-enables it on error |
| `frontend/static/js/public/password-recovery.js` | Same, for the forgot form and the reset/activate token form |
| `frontend/static/js/public/feedback.js` | Same |
| `frontend/static/js/public/registration.js` | Same |
| `frontend/tests/source-rules.test.mjs` | Two BUG-001 rules: every `<form>` declares `method="post"` and an action; JS-dependent forms start with a disabled submit button |
| `backend/handlers/form_security_test.go` (new) | Template checks, plus native form-encoded POST checks against the real handlers |
| `frontend/tests/e2e/bug001_remediation.cjs` (new) | Playwright suite with 9 scenarios |
| `backend/browser_bug001_test.go` (new) | Runs the Playwright suite against `httptest.Server` with the real router and sqlmock (no database) |

**Changed during re-verification (2026-11-12):** `backend/browser_bug001_test.go`. CI runs `go test -count=1 ./...` without `-short`, and the test hard-coded a local `node_modules` path under `~/.cache/codex-runtimes/...` and `/usr/bin/google-chrome`. It would have **failed every CI run**. It now runs only with `RUN_BROWSER_TESTS=1`. `PLAYWRIGHT_NODE_PATH` and `CHROME_BIN` can be overridden.

Note: the same working tree also contains uncommitted BUG-002 changes (`middleware/auth.go`, `core/api.js`, the `return_to` handling in `login.js`, `core.test.mjs`) and BUG-003 changes (`file-upload.js`, `styles.css`). Those belong to later phases and are not part of this fix.

---

## 3. Changes implemented

1. **Explicit POST.** All six forms declare `method="post"` and an `action` that matches the existing backend POST route (`backend/main.go:332, 488, 498–500, 527`). Even if a form submits natively, the data goes in the request body and never in the URL.
2. **Safe initial state.** JS-dependent submit buttons start out `disabled`. The HTML spec blocks implicit (Enter-key) submission when the form's default button is disabled, so neither a click nor Enter can submit before the handler exists.
3. **Enable after binding.** Each page module removes `disabled` only after it has attached its `submit` handler, and restores the button after any failed submission.
4. **No-JS behaviour.**
   - Login, reset, activate, forgot and apply stay inert. The existing `base.html` `<noscript>` banner tells the user that JavaScript is required.
   - Feedback offers a `<noscript>` submit button. It uses the existing plain-form `POST /feedback`, which redirects with `303` to `/feedback?notice=sent` and puts no user data in the URL.
5. **Forced native POSTs fail safely.** The JSON endpoints reject form-encoded bodies with 400. They don't echo credentials back and don't redirect.
6. **No changes** to backend handlers or routes, the JSON API contracts, CSP (no inline scripts or handlers added), CSRF and same-origin protections, or the security headers.

---

## 4. Tests executed (2026-11-12)

| # | Command | Covers |
|---|---|---|
| 1 | `go vet ./...` | Static checks |
| 2 | `go test ./handlers/ -run 'TestPublicFormsDeclare\|TestJavaScriptDependent\|TestNativeFormPost\|TestValidateFrontend' -v` | Form attributes, disabled buttons, native POST to `/login`, `/password/forgot`, `/password/reset`, `/account/activate` (400, no echo, no `Location`), template compilation |
| 3 | `node --test frontend/tests/*.test.mjs` | Source rules, including the two BUG-001 rules |
| 4 | `RUN_BROWSER_TESTS=1 PLAYWRIGHT_NODE_PATH=… go test . -run TestBrowserBUG001RegressionSuite -v -count=1` | Real Chromium against the local router (sqlmock, no DB) |
| 5 | `go test . -run TestBrowserBUG001 -count=1` (no env var, as CI runs it) | Confirms the browser test skips cleanly in CI |
| 6 | `go test ./... -short -count=1` | Full backend suite, checking for regressions |

The browser suite (row 4) covers these scenarios:

| Scenario | What is asserted |
|---|---|
| Delayed JS (login) | Script requests held back. The user types and presses Enter: no document request carries a query string and the URL is unchanged. Once the script is released, the button enables. |
| Delayed JS (forgot, reset, activate, feedback, apply) | Buttons are disabled while scripts are held. No sensitive query string appears. |
| JavaScript disabled | Forms declare POST and actions. JS-dependent buttons stay disabled. No-JS feedback POSTs and redirects to `/feedback?notice=sent` without name, email or message in the URL. |
| Keyboard Enter | Enter in password, email and text fields does not navigate with a query string. |
| Empty fields | HTML5 validation stops submission. The path is unchanged and there is no query string. |
| Invalid fields | Mismatched passwords show "passwords do not match". No URL change. |
| Network interruption | Aborted API POSTs show an error notice. No fallback to a native GET. |
| Slow mobile (3G emulation) | Forms stay inert during the download window and work after scripts arrive. |
| Normal submission | The API call is a POST with a body. The page URL stays clean. |

A request listener checks every request against `[?&](password\|new_password\|confirm_password\|identifier\|email\|…)=`. Browser history is covered indirectly: no GET navigation with a query string ever happens, so none can enter history. The suite does not read `history` entries directly. All test credentials are dummy values (`@example.com`, `TestPassword123!`), not real accounts.

**Application logs:** the request logger (`middleware/request_limits.go:177`) records `r.URL.Path` only, never the query string. The handlers' error logs do not print passwords.

---

## 5. Passed tests

| Suite | Result |
|---|---|
| `go vet ./...` | Clean |
| BUG-001 Go form security tests | 4 tests / 9 subtests passed |
| Frontend `node --test` | 36 of 36 passed (includes the BUG-002 and BUG-003 rules in the same files) |
| Playwright BUG-001 suite | 9 of 9 passed (62 s) |
| CI-mode skip check | Skipped as intended |
| Full Go suite `-short` | All 12 packages with tests passed |

## 6. Failed tests

None.

Caveat on "Normal submission": with sqlmock and no seeded user, `POST /login` returns 500 and `POST /password/reset` returns 500 (visible in the test log). That scenario therefore proves only the transport: POST body and clean URL. It does not prove that sign-in succeeds end to end. Successful sign-in is covered by the existing handler tests, not by this browser suite.

---

## 7. Remaining risks

1. **Historical exposure.** Before this fix, a real user on a slow connection may have produced `GET /login?identifier=…&password=…`. The app's own logger never recorded query strings, but **Render's platform HTTP logs and any CDN or proxy logs may have**. The UAT's own test requests were aborted in the browser and never reached production.
2. **BUG-002 and BUG-003 browser tests.** These had the same hard-coded paths. They got the same `RUN_BROWSER_TESTS` guard during pre-commit verification on 2026-11-12. When run, the BUG-002 suite passes 16 of 16. The BUG-003 suite passes only 4 of 7, because it waits for the hidden file inputs to become visible. That is a test defect to resolve in Phase 3.
3. **No-JS users** cannot sign in, reset, activate or apply. This is by design and unchanged in practice, because before the fix these forms leaked the data and still did not work.
4. **Cosmetic:** with JS disabled, the feedback page shows the disabled button next to the working `<noscript>` button.
5. **Out of scope:** reset and activation tokens arrive as `?token=` in the emailed link, so they appear in history and logs by design. A separate hardening item could move the token into the URL fragment or swap it for a session on first load.

---

## 8. Production deployment considerations

- Frontend templates and JS only. No migrations, no backend route or handler changes.
- Render deploys from git, so nothing is live until it is committed and pushed. Commit BUG-001 separately from the BUG-002 and BUG-003 changes in the working tree so each can be reviewed and rolled back on its own.
- All three browser tests are now opt-in, so CI's `go test ./...` skips them.
- After deploying, check the live `/login` source for `method="post"` and the `disabled` button. Hard-refresh to bypass cached JS. If the old JS is cached alongside the new HTML, the button stays disabled until the cache refreshes. That fails safe and does not leak.
- Search Render logs over their retention window for `password=`, `new_password=` and `identifier=`. Force a password reset for any account found. Whether and how to do this is the owner's decision.

---

## 9. Notice Board implementation status

Inspected without modification (`backend/handlers/notices.go`, `migrations/027_academic_management.sql`):

| Requirement | Current state | Met? |
|---|---|---|
| Expire one full calendar day after the event date (Nov 9 event: visible Nov 9–10, expired Nov 11 00:00 WAT) | No `event_date` column exists. `CreateNotice` sets `expires_at = NOW() + INTERVAL '7 days'` (line 203), a rolling 7 days from posting. | **No** |
| Timezone Africa/Lagos | No timezone handling. Uses the DB's `NOW()`. | **No** |
| Enforced on the backend, survives restarts | Yes, through SQL `WHERE status='published' AND expires_at > NOW()` in every read (lines 71, 93, 122). No in-memory state. | Yes, but for the wrong rule |
| Consistent across dashboards | All reads go through these handler queries. No other `FROM notices` query exists. | Yes |
| Archive, don't delete | `DeleteNotice` runs `DELETE FROM notices` (line 251), a hard delete. Expired rows stay in the table, but nothing marks them archived. | **Partial** |
| Expired notices never reappear | Only if `expires_at` is never extended. No update path extends it. | Yes |
| Tests for boundaries and restarts | None for event-date semantics | **No** |

**Status: NOT SATISFIED.** Nothing was changed in this phase.

**Backlog item: Notice Board event-date expiry (Africa/Lagos)**
1. A new migration adds `event_date DATE` to `notices`. Existing rows are left alone, with no backfill that changes their visibility unless the owner approves one.
2. Compute `expires_at = ((event_date + 2) AT TIME ZONE 'Africa/Lagos')`, which is midnight WAT at the start of the second day after the event.
3. Replace the hard delete with `status = 'archived'`, and keep expired rows queryable for admins as an archive.
4. Tests: event-day and day-after visibility, 23:59:59 and 00:00:00 WAT boundaries, server running in UTC, month and year rollover, restart (state comes only from the DB), and every role's dashboard.

---

**Awaiting approval before Phase 2.**
