# Authentication and account lifecycle

**Evidence labels:** EXISTING means confirmed in the current working-tree source; PARTIAL means a visible shell, API-only capability or observed mismatch; PROPOSED means design guidance, not implemented functionality. This is a static source review, not a live-service test. Use fictional data only in Figma. Source paths are repository-relative.

Each page specification inherits its shared shell and authorization rules below. Where no page-specific form, table, filter or modal is listed, none was found; global navigation and setup/confirmation dialogs are documented separately.

## Scope and permissions

Login is unified across all five roles. Public registration creates students only; office registration creates teacher/parent accounts. No public role selection or arbitrary role assignment exists. The login page is specified below; student application details are canonical in PUBLIC_WEBSITE.md, with its lifecycle summarized later here.

## EXISTING — navigation and shared behavior

Home → /; About → /#about; Academics → /#academics; Admissions → /#admissions; Gallery → /gallery; Contact → /#contact; Login → /login; Apply Now → /#apply. Feedback is a home CTA. Login and standalone registration use their own layout.

## Welcome back

**EXISTING — page and purpose.** One login screen detects all five roles from credentials and redirects to the proper portal.

**Page URLs / authorized role:** `GET /login` — public.

**Source:** `frontend/templates/public/login.html`; `PageHandler.LoginPage` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Identifier labelled Email, ID or username; password; show/hide password button; Keep me signed in checkbox; Secure Login; new-student registration link; optional animated Three.js character and Skip intro. No role picker.

**EXISTING — form controls.** `identifier` (input, text, required); `password` (input, password, required); `rememberMe` (input, checkbox)

**EXISTING — labels and table columns.** Labels: Email, ID or username; Password; Keep me signed in. No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Skip intro; Secure Login. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Required credentials, Invalid credentials, pending-registration denial, inactive-account denial, unknown-role denial, network/server errors and rate-limit response. Button and animated scene have loading/error/success states; live error text accompanies visuals. Authentication response supplies the redirect. Remember choice controls localStorage versus sessionStorage; server also sets a session cookie.

**Related backend routes.** GET /login; POST /login; POST /logout.

**PARTIAL — limits and mismatches.** No forgot-password, reset-link, OTP login, MFA, social login or separate per-role login route. Keep me signed in does not establish a separate server token lifetime. Animation is decorative and may fall back when WebGL is unavailable.

**PROPOSED — responsive requirements and UI/UX improvements.** Make the form immediately usable, keep animation skippable, respect reduced motion and place errors next to their context. Stack or reduce the illustration on mobile. Any password-recovery flow is proposed backend work, not a current screen. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## EXISTING — account identification and role redirects

| Role | Identifier sources recognized by login | Destination |
|---|---|---|
| Admin | Configured Admin ID; legacy student-table Admin role also recognized | /admin/dashboard |
| Admin Staff | Configured Staff ID; teacher email/employee number/username when employee_role is Admin Staff | /admin-staff/dashboard |
| Teacher | Email, employee number or username | /teacher/dashboard |
| Student | Email or registration number | /student/dashboard |
| Parent | Email or username | /parent/dashboard |

`AuthHandler.Login` accepts JSON email or ID and password, not a trusted chosen role. It tries configured Admin, configured Staff, student, teacher and parent identity sources. Identifiers are matched case-insensitively. Unknown roles do not silently become students. The response supplies token, role, user_name and redirect. Password values, hashes and tokens must never appear in design examples.

Sources: `backend/handlers/auth.go`, `backend/helpers/roles.go`, `frontend/templates/public/login.html`.

## EXISTING — session lifecycle and access failures

Signed JWT lifetime is 24 hours (`backend/helpers/jwt.go`). `backend/helpers/token.go` also requires a matching unexpired session record, allowing logout revocation. Bearer header is checked first, with auth_token cookie fallback. Login cookie is HttpOnly, SameSite=Lax and Secure outside debug mode. Browser storage selection follows Keep me signed in; there is no different server expiry controlled by that checkbox.

Middleware rejects absent/invalid sessions with 401 Unauthorized and wrong roles with 403 Forbidden, typically JSON rather than a designed login-expired page. Client scripts also redirect missing stored session/role to /login; cookie and browser storage are therefore distinct dependencies. Students with pending/inactive status are denied login; token validation also rejects pending/inactive students. Graduated/transferred are not blanket-denied by those checks, though active-only operations such as checkout initialization exclude them. Do not impose a new blanket alumni access policy in design.

POST /logout revokes the database session and clears the cookie only after success. Shared logout code clears browser state and redirects after successful logout; a server revocation failure is shown and can be retried. Preserve this truthful failure path. Some individual legacy page scripts define their own logout handler, so consistent shell behavior is a redesign consolidation need.

## EXISTING — first-login setup dialog

This is a shared modal, not an additional page URL. `PageHandler.dashboardProfile` sets NeedsPassword from is_first_login and NeedsPhoto for approved self-registered students lacking an avatar. NeedsSetup is true while either remains outstanding. It is server-derived, so clearing browser storage does not complete setup.

| Element | Existing behavior |
|---|---|
| Password step | Current password, new password (min 6), confirm password; Save & continue |
| Photo step | Preview, Choose photo, file input JPEG/PNG/GIF, Upload; optional for roles not flagged NeedsPhoto |
| Photo route | Student /student/avatar; Teacher /teacher/avatar; Parent /parent/avatar |
| Skip | Skip for now / I’ll add a photo later; closes current dialog without clearing unfinished server flags |
| After password saved | Password step is no longer required; outstanding photo step can remain |
| Done for now | Closes after available steps; not proof all optional profile data is complete |
| Error states | Wrong current password, short/mismatched new password, invalid image/oversize, failed upload/save |
| Accessibility | Dialog label, focus containment, restore focus and status text |

Backend password change is PUT /change-password with old_password and new_password for student/teacher/parent. Password confirmation is a client check there. Admin/Staff use PUT /admin/password with current/new/confirm fields instead. Password hashing has a 72-byte bcrypt ceiling, although the current error copy says 72 characters; proposed copy should make the byte/character mismatch understandable without exposing implementation to users unnecessarily.

PARTIAL: Setup is deferrable and is not a server-enforced barrier to all portal actions. A parent has no dedicated settings page; once setup no longer appears, there is no ordinary navigation path for another password/avatar change despite the APIs. Numeric-ID staff has neither the configured-account settings support nor generic staff password-change support. Do not promise these complete account-management journeys.

## EXISTING — registration lifecycle and error state map

| Trigger | Outcome visible to user/reviewer |
|---|---|
| Applicant submits while intake closed | Registration closed, application not accepted |
| Availability/class query fails | Unavailable; retry/contact school, not Closed |
| Missing name/email/class | Full name, email, and class are required |
| Duplicate applicant email | An account with this email already exists |
| Invalid email | Valid-email message; address is needed for login credentials |
| Date of birth today/future | Date of birth must be in the past |
| Successful application | Registration reference and awaiting-office-review instructions |
| Approval credential email fails | Could not email login details; nothing changed; reviewer can retry |
| Approval state changes concurrently | Already handled; check latest state rather than approve again blindly |
| Teacher/parent created but email fails | Account created but email could not be sent; do not retry as though no account exists |
| Parent created but initial link fails | Account created; submit same registration again to link safely |
| Existing parent email + another child | Links child to existing parent; credentials remain unchanged |

The full public form, fields and photo handling are in PUBLIC_WEBSITE.md. Office category form is in ADMIN_PORTAL.md; the narrower staff parent form is in ADMIN_STAFF.md. There is no account-creation page for arbitrary main administrators.

## EXISTING — login and password error examples

- “Enter your email, ID or username and your password.”
- “Invalid credentials” for unsuccessful matching.
- “Your registration is still awaiting approval by the school office. You will be able to log in once it has been approved.”
- “This account is inactive. Please contact the school office.”
- “Unable to sign you in right now. Please try again.” for lookup/service failure.
- “Too many failed sign-in attempts. Please wait a few minutes and try again.” Login limiter counts failures by client address: 10 within 15 minutes, with Retry-After response.
- “Your current password is incorrect” and “New password must be at least 6 characters” for generic password change.
- “New passwords do not match” for administrator password change.

PROPOSED: design inline credential errors, a persistent expired-session page state and a retryable logout error, all without adding unsupported auth routes. Keep the identifier text after failure, clear sensitive password only when appropriate, avoid role-specific account-existence hints, and never replace a network failure with Invalid credentials.

## PARTIAL / PROPOSED — absent authentication interfaces

No forgot-password route, reset-token email, reset form, OTP verification, MFA, SSO, invitation acceptance page or account recovery console was found. Figma may annotate recovery as a future capability but must not draw it as a working current flow. No generic 401/403/404/500 template exists; proposed branded error surfaces must respect existing server status codes and avoid exposing internal errors.

