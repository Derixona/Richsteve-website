# 06 · Security verification

Status values: PASS, FAIL, BLOCKED, NOT TESTED. Evidence is the named test, or a journey in `frontend/tests/e2e/e2e.cjs`.

| Control | Status | Evidence |
|---|---|---|
| Role decided by the server, not the browser | PASS | `TestPortalRoleComesFromTheServerIdentity`; route guards unchanged |
| Portal page refused for wrong role or no session | PASS | `TestPortalPageRequires...`; journey "access" (5 pages, 6 API calls answered 403) |
| Admin staff cannot reach visitor feedback | PASS | Journey; sidebar test |
| Page shows only allowlisted fields; no password hash, temp password or username | PASS | `TestPublicPageShowsOnlyAllowlisted...`, `TestPortalPageRequires...` |
| XSS: hostile name inert in pages and dialogs | PASS | Journey with `<img onerror>` as a real student name; template escaping tests |
| JSON island cannot break out of its script | PASS | `TestPublicPageShowsOnlyAllowlisted...` (`</script>` round trip) |
| CSP unchanged; no violations; the one inline script still allowed | PASS | `TestThemeScriptHashMatchesTheShell`, journey "security" |
| No `eval`, no data in `innerHTML`, no inline handlers | PASS | `source-rules.test.mjs`. One `innerHTML` remains: two constant icons in `login.js` |
| No token or credential in browser storage | PASS | Journey after each login; `source-rules.test.mjs`. Storage holds only the theme |
| Session cookie HttpOnly | PASS | Journey checks a real login |
| Logout ends the session; expired session reported | PASS | Journeys |
| CSRF (same-origin writes) | PASS | Unchanged middleware and its tests; all writes are same-origin |
| Login redirects only to known portals | PASS | `core.test.mjs` |
| Requests cannot leave the origin | PASS | `core.test.mjs` |
| Paystack secret absent from frontend | PASS | `TestNoFrontendFileCarriesThePaystackSecret`, `source-rules.test.mjs` |
| Browser cannot mark a payment successful or set an amount | PASS | `source-rules.test.mjs`, journey "payments" |
| Checkout redirect only to `checkout.paystack.com` over HTTPS | PASS | `pages.test.mjs`, journey with a hostile URL |
| Webhook signature, duplicate protection, independent verification | PASS | Existing Go tests, unchanged code |
| File type and size checks | PASS | Journey (client); existing Go tests (server authoritative) |
| Applicant documents reachable only by office | PASS | Unchanged route and existing tests |
| Admission window enforced by server | PASS | `TestApplicationFormFollowsTheServerAdmissionWindow` (closed window sends no form); existing POST tests |
| CSV export neutralizes spreadsheet formulas | PASS | `pages.test.mjs` |
| Cloudinary against the real service | NOT TESTED | Needs credentials; local storage used |
| Brevo email and SMS against the real service | NOT TESTED | Closed local port used; SMS off |
| Paystack against the test environment | NOT TESTED | Needs test keys |

## Improvements

- False success messages on the noticeboard removed (D7). Invented notices removed (D6).
- Public pages now work without running a script for their content.

## Findings for the owner

1. **Edit notice has no server route** (D10). See the final report.
2. Static legacy route: `GET /student/{id}` and similar wildcards remain ordered ahead of later literals in `main.go`. `/teacher/role-status` is shadowed by `/teacher/{id}` the same way as D1. The frontend does not call it, so it was left alone.
3. The report card and receipt show contact details hard-coded in React (`info@richsteveacademy.com`, `+234 803 000 0000`) that differ from the site's real ones. They were carried over unchanged and should be checked.
