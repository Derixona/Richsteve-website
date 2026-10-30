# RCCU React migration report

## Status

Audit date: 28 October 2026.

All 45 existing page URLs have native React implementations: five public pages and 40 pages across all five roles. This is a staged, opt-in migration: append `?ui=react`. The existing frontend remains the default and is available with `?ui=legacy`. No deployment, commit, push, .env edit, production configuration change, or production database operation was performed. No new database migration was added.

Implementation coverage is distinct from workflow verification and pixel-perfect design acceptance. The verification and limitations below identify the remaining release checks.

## Inspection and implementation plan

Before implementation, the repository, Figma PNG exports, ten FIGMA_DESIGN_HANDOFF inventories, Go routes/handlers/middleware, models/migrations, templates/static scripts, and integrations were inspected. The existing application is the functional source of truth. The designs are the visual reference.

The supplied Figma folder contains PNGs, not generated source, components, dependencies, or standalone illustration assets. The user confirmed these are the design inputs. There are 45 existing URLs, mapping to 35 content templates plus shared layouts. About, Academics, Admissions and Contact are home anchors. Nursery, Primary and College are programmes, not independent existing routes. News is an existing empty parent page and timetable content is an existing image.

The plan was: (1) public forms and same-origin renderer; (2) five-role shell, setup and settings; (3) office administration; (4) academic workflows; (5) dashboards, payments and child views; (6) full-route, permission, browser and regression checks. Implementations for milestones 1–5 are present; milestone 6 results are recorded below.

## Architecture

- React 19.2, TypeScript 5.9, Vite 7.2, native CSS and browser dialogs. No component library, Tailwind, chart library or client router was introduced unnecessarily.
- Existing Go server routing remains authoritative. Every page request/refresh passes through its original handler and role guard. There is no SPA catch-all to intercept APIs, webhooks or other server routes.
- Go injects allowlisted JSON into the Vite HTML. JSON HTML escaping prevents script breakout; no-store avoids caching personalized pages. Student and teacher identity objects use explicit projections rather than whole database models. Portal rendering requires the actual middleware role matching the route.
- React requests existing APIs with same-origin cookies. All authorization, ownership checks, validation, transactions, business rules and provider credentials remain in Go.
- Existing JWT/bcrypt/session revocation, HttpOnly/Secure/SameSite cookie rules are preserved. React login also preserves legacy token/role storage behavior (sessionStorage by default, localStorage when remembered) because legacy pages require it during fallback. This is transitional compatibility, not a new authentication implementation.
- Added browser origin/fetch-metadata checking for unsafe methods. Cross-origin and sibling-origin writes are denied. The exact Paystack webhook remains exempt from browser-origin checks and retains its existing HMAC verification. Non-browser API clients without browser metadata retain existing behavior. Existing trusted-proxy HTTPS detection is reused.
- Built assets live at `frontend/static/react/`, served by the existing `/static/` route. Missing build files or invalid bootstrap markers automatically fall back to original templates.

## Page coverage

Every entry below has a React view using existing server data/APIs; normal URLs still retain legacy rendering.

| Area | Routes |
| --- | --- |
| Public (5) | `/`, `/login`, `/register`, `/gallery`, `/feedback` |
| Admin (18) | `/admin/dashboard`, `/admin/registration`, `/admin/students`, `/admin/pending-students`, `/admin/parents`, `/admin/teachers`, `/admin/classes`, `/admin/academic-sessions`, `/admin/fees`, `/admin/payments`, `/admin/results`, `/admin/attendance`, `/admin/attendance-history`, `/admin/promotion`, `/admin/graduated-students`, `/admin/emails`, `/admin/feedback`, `/admin/settings` |
| Admin staff (9) | `/admin-staff/dashboard`, `/admin-staff/pending-students`, `/admin-staff/add-parent`, `/admin-staff/result-entry`, `/admin-staff/attendance-history`, `/admin-staff/classes`, `/admin-staff/promotion`, `/admin-staff/graduated-students`, `/admin-staff/settings` |
| Teacher (3) | `/teacher/dashboard`, `/teacher/score-entry`, `/teacher/settings` |
| Student (6) | `/student/dashboard`, `/student/result`, `/student/payment`, `/student/payment-history`, `/student/timetable`, `/student/settings` |
| Parent (4) | `/parent/dashboard`, `/parent/children`, `/parent/result`, `/parent/news` |

The route-to-role comparison matched all 40 authenticated Go page routes with no missing or extra React mappings.

## Implemented workflows and preserved functionality

- Public home sections, programme information, gallery, real enrollment counts when available, registration-window state, student application, login and visitor feedback. Forms retain backend validation and service behavior.
- Role-specific navigation, responsive drawer, secure logout, first-login setup, separate password/photo saves and student profile editing where the existing APIs support them.
- Student/teacher/parent directories and details; parent-child linking; teacher assignments; pending admission approval/rejection; student departure, removal and academic history.
- Class rosters; session creation/activation/closure; registration windows; term creation/activation; fee creation/removal; payment review and approval.
- Promotion preview, explicit selection and confirmation, graduation and archived records, with server-reported skipped IDs and errors preserved.
- Teacher assigned class/subject score entry, blank-versus-zero handling, individual/batch saving, unsaved-change protection and published-result locking. CA 0–30, Exam 0–70; grades A≥75, B≥65, C≥55, D≥40, otherwise E. Go remains the final validator and grade authority.
- Office result completion checks, per-student detail/remarks and confirmed publication; student and linked-parent published results with selected-term printing. No unpublished results are deliberately exposed by client-side filtering.
- Teacher attendance marking and attendance history; live dashboard metrics/charts use handler data rather than Figma example values.
- Student checkout initializes on the server, resumes the server-issued Paystack transaction, and verifies on the backend. A popup success alone never settles a payment. Approved successful payments are used for balances; webhook reconciliation remains unchanged.
- Email recipient/audience selection, recipient/content review, actual per-recipient submission and outcomes; visitor feedback filters, pagination, status and internal notes.
- Loading, validation, success, error, retry and empty states; accessible field names/descriptions, keyboard-operable native modal dialogs, focus states, responsive tables, mobile navigation, print styles and reduced-motion support.

## Design reconstruction and reuse

There were no Figma-generated components to reuse. Components were reconstructed from the PNGs using navy `#002045`, gold `#FED65B`, white, cream public backgrounds, light portal backgrounds, rounded cards, matching form/sidebar/table patterns and responsive layouts. Shared components include public/portal layouts, fields, notices, dialogs, tables, charts, account forms and API/resource helpers.

The official existing logo, school photographs, timetable and other existing assets are reused. Two copied Figma reference images supply the original home and login illustration regions through CSS background positioning; their surrounding screenshot UI is not displayed or substituted for functional controls. The illustrations were visually checked in rendered browser screenshots. Fonts request Inter and Montserrat with system fallbacks. Automated browser runs block external network access, so their screenshots use fallback fonts. This is a reconstruction, not a claim of pixel-exact parity for every frame.

## Files created and modified

### New files

- `frontend/react/package.json`, `package-lock.json`, `tsconfig.json`, `vite.config.ts`, `index.html`, `.gitignore`, `README.md`.
- `frontend/react/src/main.tsx`, `types.ts`, `api.ts`, `components.tsx`, `forms.tsx`, `portal.tsx`, `modal.tsx`, `dashboards.tsx`, `scoring.ts`, `scores.tsx`, `results.tsx`, `office.tsx`, `review.tsx`, `people.tsx`, `lifecycle.tsx`, `payments.tsx`, `messages.tsx`, `styles.css`.
- `frontend/react/tests/api.test.mjs`, `scoring.test.mjs`, `format-source.mjs`.
- `frontend/static/.gitignore`, `frontend/static/assets/design/home-reference.png`, `login-reference.png`.
- `backend/handlers/react_page.go`, `react_page_test.go`.
- `backend/middleware/csrf.go`, `csrf_test.go`.
- `backend/react_browser.cjs` and this report.
- Generated, Git-ignored production output under `frontend/static/react/`.

### Changes to existing working-tree files

- `backend/handlers/pages.go`: opt-in public/portal rendering after existing data loading; distinguish unavailable home statistics from real zero counts.
- `backend/main.go`: register same-origin write middleware alongside existing security middleware.
- `backend/audit_workflow_db_test.go`: allow the existing disposable-database audit to choose the React browser script with `RCCU_REACT_BROWSER=true`.

The repository already contained substantial modified/untracked backend, frontend, audit and design files. Those unrelated changes were not reverted or attributed to this migration.

## API and integration changes

No JSON endpoint was added or replaced. Existing registration, login/logout, profile/password/avatar, teacher/parent/student, class/academic/fee, result, attendance, promotion/archive, payment, email and feedback APIs are reused. Existing Go page responses gain the optional React renderer, and unsafe browser requests now receive same-origin protection.

Paystack initialization, verification, signatures, idempotent webhook handling and approval logic remain existing backend code. Brevo/SMTP, SMS outbox and local/Cloudinary uploads remain existing services. No secrets are present in frontend build configuration or bootstrap payloads.

## Verification

- React production build and TypeScript checking: passed.
- Frontend API and scoring tests: passed (both test files), including multipart/session behavior, redirect allowlists, API validation details, unreadable/expired responses, abort handling, null lists, blank/zero scores, two-decimal validation and grade thresholds.
- `go test ./...`: passed.
- `go vet ./...`: passed.
- `go build -o /tmp/rccu-react-server .`: passed.
- Bootstrap/security tests cover opt-in/fallback, unsafe bootstrap text, field allowlists, role mismatch, sensitive model fields, origin/referer/fetch-metadata rejection, HTTPS proxy handling and exact webhook exemption.
- Optional local PostgreSQL registration-number, fee/balance/payment-total and pending-registration tests: passed with the three dedicated database environment variables enabled.
- SMS outbox concurrency test: passed against a temporary local table and local fake provider; eight workers produced exactly one delivery attempt.
- Existing legacy browser regression: passed for all five roles at 1440px and 390px.
- Database user journey audit: passed registration/approval with captured mail, all five roles, ownership/assignment enforcement, score save/update/validation, incomplete-publication refusal, publication/read-only, student/parent results, logout/inactive denial, payment initialization/verification, duplicate webhook handling and approval/balance.
- Expanded React browser audit: passed all 45 routes at 1440px, 768px and 390px (135 route/viewport combinations), all five roles, 160 cross-role page denials, login/logout, public application and feedback, office workflows, password changes, published locking, blank/invalid/intentional-zero score entry and persistence, and student/parent print layouts. No page-level horizontal overflow, application runtime/console errors or failed same-origin requests were observed.
- Final focused mobile regression after accessibility and compact-table refinements: pending final check.

Browser fixtures use an isolated local PostgreSQL schema which is removed by the harness, real Go handlers and real browser cookies. All outgoing payment/email calls are intercepted by the audit transport; browser access to external origins is blocked. Logs saying email sent refer to that fake transport, not a real delivery. No live payment was initiated.

## Remaining limitations and unverified functionality

- Render deployment, real Neon connectivity, live Paystack checkout, actual Brevo/SMTP/SMS delivery and Cloudinary uploads were not exercised. These require approved staging credentials and a controlled release check.
- Backend features absent from the existing system were not fabricated: separate CMS/news/events/FAQ routes, parent checkout, student attendance records, additional teacher timetable/notification pages and a separate parent settings page are not invented. Existing empty news and image timetable states are explicit.
- The existing parent dashboard fee summary is for its first linked child; child results support selecting each linked child. The UI states that fee-summary scope.
- Some payment list responses omit reference/fee details. The UI labels unavailable values rather than inventing receipts or references. Existing receipt links/actions are retained only where supplied by the backend.
- The existing office settings API supports the configured admin/admin-staff identities, not numeric employee staff identities. The React UI uses the same backend identity resolver and explicitly explains that self-service settings are unavailable for those staff accounts; it does not offer a form the backend will reject. Browser fixtures cover the configured staff identity.
- Legacy token storage remains for fallback compatibility; removing it requires a separate migration of legacy script authentication.
- Full assistive-technology testing, every destructive/admin action through the browser, all error/provider outage paths and every Figma frame at every breakpoint have not been exhaustively verified. Route coverage alone does not prove these cases.
- Original illustration source assets would allow smaller, cleaner artwork bundles; current copies of the supplied screenshots display only the relevant art regions.

## Deployment compatibility and rollback

No Render manifest or production build configuration was changed. Do not deploy without approval.

1. In an approved release build, install frontend dependencies with `npm ci --prefix frontend/react` using Node 20.19+ or 22.12+, then run `npm run build --prefix frontend/react`.
2. Build Go with the existing production build command. Package the existing templates/assets and the generated `frontend/static/react/` directory. Preserve the relative `backend/` working directory expected by the app.
3. Keep existing environment variables, Neon connection, cookie/proxy settings and payment/email/upload credentials on the server. No Vite secret variables are needed.
4. Serve the existing Go application on its normal origin. Review `/?ui=react`, `/login?ui=react` and all role workflows on that origin. Direct page refreshes are server-routed; APIs and `/payment/webhook` retain their original paths.
5. Keep legacy as default until approved staging verification and visual acceptance. Default rollout is intentionally not enabled by this patch.
6. To return to legacy use the normal URL or `?ui=legacy`. With no React build present the renderer also falls back automatically. Do not remove templates/assets until a separately approved cutover.

Developer commands and preview instructions are also in `frontend/react/README.md`.

### Reproducing browser verification

From `backend/`, configure `RCCU_AUDIT_TEST_DATABASE_URL` to a disposable **local** PostgreSQL database. The test refuses non-local hosts and creates/removes its own schema. Set `RCCU_PLAYWRIGHT_MODULE` to an installed Playwright module and, if needed, `RCCU_CHROME_PATH` to the local Chromium/Chrome executable. Then run:

```sh
RCCU_REACT_BROWSER=true go test -count=1 -run TestAuditDatabaseUserJourneys -v .
RCCU_AUDIT_BROWSER=true go test -count=1 -run TestAuditDatabaseUserJourneys -v .
```

The React script defaults to 1440, 768 and 390 pixels; `RCCU_REACT_WIDTHS=390` selects a focused mobile run. Screenshots are written to `/tmp/rccu-react-browser/`. Provider requests are intercepted by the Go test harness; do not replace that harness with production credentials. The tests exercise fixture identities and do not require real school accounts.

