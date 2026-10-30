# RCCU final MVP audit

Audit date: 27 October 2026. Branch: `main`. **Readiness: conditional; production launch is not yet signed off.** Local core workflows pass, but production configuration and several provider-dependent journeys remain unverified.

## A. Audit scope

Inspected repository status and file inventory, Go module/dependencies, application entry point and route wiring, authentication/session helpers, authorization, handlers/services/models, 24 SQL migrations, configuration reads, notification clients, uploads, templates/JavaScript/CSS, tests and ignore rules. Reviewed registration, assignments, results, payments, parent relationships, attendance, feedback, dashboards, startup and shutdown. No deployment manifest was found; actual Render service settings were not accessible.

Architecture: one Go HTTP service using gorilla/mux, server-rendered HTML, PostgreSQL through pgx/database/sql, bcrypt passwords, signed JWTs backed by revocable database sessions. Admin credentials come from environment configuration with database password overrides. Paystack handles gateway payments; Brevo supports email and opt-in SMS; SMTP is an alternative mail transport; Cloudinary supports private avatar storage/delivery.

Testing used synthetic accounts and a disposable PostgreSQL 18 database on localhost. Provider mocks intercepted payment/email/SMS test traffic. Separate minimal read-only checks used locally configured Neon, Brevo and Paystack credentials. **No production writes, migration execution, real charges, messages, credential rotation, commits, pushes or deployment were performed.**

Existing uncommitted work was preserved. This report distinguishes new remediation from fixes already present when the audit began. It is evidence for the tested paths, not a claim that every input combination, concurrent operation or production record has been exhaustively tested.

## B. Remediation completed

New fixes in this audit:

- **Parent deletion left an authenticated session usable.** Reproduced against PostgreSQL: deleting the parent succeeded, but the old token still received HTTP 200 from `/result/sessions`. Parent deletion and role-scoped session revocation now commit in one transaction. A regression test verifies rollback when session cleanup fails.
- **Leading-zero account IDs bypassed session cleanup.** Requests deleting parent/teacher `001` removed numeric account `1`, but the text session lookup used `001`. Both failures were reproduced. IDs are now canonicalized for revocation; the database workflow verifies the old parent and teacher tokens receive HTTP 401 and the student account with a colliding numeric ID remains usable.

Files changed for these fixes: `backend/handlers/parents.go`, the session-cleanup argument in `backend/handlers/teachers.go`, `backend/audit_workflow_db_test.go`, and new `backend/handlers/parent_delete_audit_test.go`.

Already-present uncommitted fixes were retained and tested: unique JWT session IDs, inactive-student denial, logout failure handling, serialized registration approval, score-presence validation, publication completeness, payment pending/balance error handling, exclusive SMS outbox claims, partial Cloudinary configuration rejection, startup validation and frontend escaping/layout changes. These were not newly authored in this audit.

## C. Authentication and authorization

**Actual testing:** invalid login rejection; five-role login/dashboard access; wrong-role administrative access; student ID tampering; unrelated-parent result denial; teacher assignment enforcement; teacher publication denial; staff payment-approval denial; logout invalidation; inactive-student login/session denial; deleted parent/teacher session denial. Browser login, redirects and logout passed for all five roles at 1440px and 390px.

**Code inspection plus existing tests:** bcrypt hashing, JWT signature/expiry validation and database revocation, password changes using the authenticated role, role-scoped account operations, ownership/relationship checks, protected avatars, request/upload limits, generic authentication errors and rate limiting. Cookies use HttpOnly and SameSite=Lax; Secure is enabled unless `APP_DEBUG=true`. Keep debug disabled in production. Bearer tokens are also retained by frontend storage; CSP allows inline scripts, making continued XSS prevention important.

Admin staff remains restricted: no payment approval, fee administration, assignment changes, result deletion or teacher-only score entry. Admin/staff review and publish results; teachers write assigned scores; students read their own published results; parents read linked children only.

Limitations: no deployed proxy/rate-limit test, no full route-by-role Cartesian test, no public forgotten-password/reset workflow found. First-login password setup is advisory UI, not a server-enforced restriction on every endpoint. Password changes do not globally revoke all existing sessions. These should be considered in the school's account-recovery policy.

## D. Teacher and student results

**Actual PostgreSQL/HTTP tests:** pending registration cannot self-promote; concurrent approval issues one set of credentials; approved student can log in; unassigned score submission fails; valid scores persist; repeated saves update rather than duplicate rows; negative scores fail; incomplete publication fails; authorized publication succeeds; published rows reject teacher edits; student/linked parent retrieve published results; unrelated parent is refused. Existing unit/handler tests cover missing/malformed scores, range limits, decimal grades, batch rollback and session/term mismatch.

Established rules retained: CA 0–30, examination 0–70, server-calculated total 0–100; A ≥75, B ≥65, C ≥55, D ≥40, E below 40. Publication checks expected class subjects and uses a repeatable-read transaction. Database uniqueness covers student/subject/session/term; assignment and parent-child relationships have foreign keys/uniqueness.

Browser checks opened teacher score entry, staff/admin review and student/parent result pages; published student scores were visually inspected. **Score typing, registration submission and publication clicks were tested through HTTP workflows, not fully replayed through browser forms.** Assignment editing/removal has handler coverage and per-request checks, but every concurrent assignment/publication race was not exercised.

## E. Payments and notifications

**Actual local tests with simulated providers:** server-derived fee amount ignores a tampered client amount; pending verification can progress to success; signed webhook reconciliation verifies with the provider client; repeated webhook delivery does not duplicate payment; gateway success remains pending office approval; admin-only approval updates outstanding balance. Existing tests cover signature errors, amount/currency mismatches, provider errors, ownership, partial/multiple-payment balance calculations and transaction failures.

The locally configured Paystack **test** key passed a read-only balance-endpoint authentication check (HTTP 200; no balances disclosed). No actual checkout, charge, refund, transfer or externally delivered webhook was tested.

Brevo email's read-only account endpoint returned **HTTP 401 using the local key**. Email delivery is therefore not verified. Student approval depends on successful credential email submission and retains pending state on failure. Teacher creation reports email failure after account creation; establish a controlled recovery process for such accounts before enrollment. Provider acceptance does not prove inbox delivery, and no delivery/bounce tracking was verified.

SMS is Brevo, separately configured and disabled by default. Tests cover consent, normalization, intended notification triggers, provider failures, deduplication and concurrent worker claims. Registration, office-approved payment, and explicitly requested result publication can enqueue SMS. Default attempts = 1 avoids automatic ambiguous retries; increasing this can duplicate messages after timeouts. Provider acceptance is not handset delivery. No live SMS was sent.

## F. External-service verification matrix

All production configuration statuses below mean: **Production configuration not verified — check Render.** Local credential presence is not proof of Render configuration.

| Service | Used by | Code inspected | Local configuration | Safe test performed | Result | Remaining action |
| --- | --- | --- | --- | --- | --- | --- |
| Neon PostgreSQL | All persistent workflows | Yes | URL present | Read-only connection; actual client TLS handshake; migration-ledger count | Connection/TLS passed; 24 ledger entries | Confirm Render uses intended branch/database; verify schema checksums, privileges, backups and deployed queries |
| Paystack | Fee checkout/verification/webhooks | Yes | Test secret/public key present | Read-only authenticated request; local mocked lifecycle | HTTP 200; local lifecycle passed | Complete test checkout and external webhook in staging; verify production account settings |
| Brevo email | Approval credentials, notices, compose | Yes | Key, provider, sender present | Read-only account request; mocked send/error tests | Local key rejected: HTTP 401 | Correct key in intended environment; verify sender/domain; controlled recipient delivery test |
| SMTP | Alternative email transport | Yes | Local settings present | Code/unit coverage only; no SMTP login/send | Not verified | Only needed if selected instead of Brevo; verify host access and credentials |
| Brevo SMS | Consented transactional notifications | Yes | Disabled; SMS key/sender absent | Mock HTTP and real local outbox concurrency tests | Local logic passed; live blocked | Configure separate key/sender/credits, then authorized handset test |
| Cloudinary | Private avatars and proxied delivery | Yes | All three settings absent | Mock upload/delivery/configuration/access tests | Local logic passed; live blocked | Configure durable storage and test an authorized non-personal image upload/read |
| Render | Web service hosting | Startup code inspected | Dashboard unavailable | Local compiled startup/health/static/shutdown | Local passed; deployment unverified | Inspect Environment, Settings, Events and Logs; deploy only when authorized |

Neon note: `pg_stat_ssl` initially reported no TLS on the database backend behind the pooler. A separate check of the application's actual client socket confirmed TLS and a completed handshake. The backend observation was not treated as evidence of an unencrypted client connection. No production student/payment rows were read.

## G. Environment-variable checklist

Every application variable below is documented in `backend/.env.example`. Local presence was inspected without printing values; none was set in the invoking process environment, so the local values described below came from the ignored `backend/.env` file. Presence does not validate a credential.

For every change: open **Render Dashboard → RCCU web service → Environment → Environment Variables**, enter the exact names, then use **Save and deploy** when deployment is authorized. **Save only does not activate values until the next deploy.** See [Render environment-variable documentation](https://render.com/docs/configure-environment-variables). Never paste secret values into chat or Git.

| Variables | Requirement, local status and defaults/validation | Obtain/configure and verify afterward |
| --- | --- | --- |
| `DATABASE_URL` | Required for startup unless complete DB parts supplied. Local present; Neon/TLS connection passed. Missing configuration fails startup. URL TLS policy is not independently enforced by the app. | [Neon connection details](https://neon.com/docs/connect/connect-from-any-app); choose intended branch/database and TLS URL. Verify `/health`, migration checksums and critical queries after authorized deployment. |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE` | Alternative to URL, locally absent. Port defaults 5432 and SSL mode require. No silent localhost database fallback. | Use database administrator's connection details only if not using `DATABASE_URL`; verify connection/TLS. These are unnecessary when URL is supplied. |
| `JWT_SECRET` | Required at startup; local present. Startup rejects missing or fewer than 16 characters. | Generate a strong random secret locally, e.g. `openssl rand -base64 48`; store in Render. Verify login/logout and invalid-token refusal. Changing it invalidates current tokens. |
| `ADMIN_ID`, `ADMIN_PASSWORD_HASH`, `ADMIN_PASSWORD_HASH_B64` | Admin access is mandatory operationally. Local ID/plain hash present; B64 absent. Not comprehensively validated at startup. Plain hash takes precedence over B64. | Choose admin identifier and generate bcrypt with the repository helper; supply either hash form, not a plaintext password. Verify admin login and settings. Existing database override can supersede baseline hash. |
| `ADMIN_STAFF_ID`, `ADMIN_STAFF_PASSWORD_HASH`, `ADMIN_STAFF_PASSWORD_HASH_B64` | Required only for environment-configured staff account; locally absent. Teacher-table office staff is an alternative supported path. | Generate separate staff credentials if using this account. Verify staff login and financial/assignment restrictions. |
| `APP_DEBUG` | Locally absent; production must remain unset/false. True exposes detailed render errors and disables Secure cookie. | Set false or leave unset; inspect deployed cookies and error responses over HTTPS. |
| `PORT` | Optional, locally absent; default 3000. | Use Render-provided port; verify health checks. |
| `AUTO_MIGRATE` | Optional; locally absent; default true. Embedded migrations run on startup. | Choose automatic or explicit release migration policy. If false, run `-migrate` in an authorized release step. Inspect ledger/checksums and logs; never reset production schema. |
| `APP_BASE_URL` | Needed for correct payment callback in production. Local present; deployed domain unverified. Default localhost plus port. | Set canonical public HTTPS origin from Render/custom domain. Verify callback resolves to the deployed app. |
| `PAYSTACK_SECRET_KEY`, `PAYSTACK_PUBLIC_KEY` | Mandatory for online fee payment, not startup. Local test keys present; secret authenticated. No complete startup validation. | Paystack Dashboard → Settings → API Keys & Webhooks. Use matching test keys for staging; approved live account/keys for launch. Set webhook to `https://<school-domain>/payment/webhook`; complete checkout, signature verification, duplicate webhook and office-approval/balance checks. |
| `MAIL_PROVIDER`, `BREVO_API_KEY`, `MAIL_FROM`, `MAIL_FROM_NAME` | Working email is mandatory for student approval. All locally present; API key rejected. Provider auto-selects Brevo when key exists, otherwise SMTP. Sender falls back to `SMTP_USER`; name defaults Richsteve Academy. Validated when used, not comprehensively at startup. | Brevo → SMTP & API → API Keys; configure `MAIL_PROVIDER=brevo`, correct key and verified sender/domain. Check [account authentication](https://developers.brevo.com/reference/get-account), then an authorized school-controlled recipient and actual approval/login. |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD` | Locally present; unverified. Required only if selecting SMTP; port must be explicitly supplied (example uses 587). | Obtain from selected mail provider. Verify hosting allows outbound SMTP, authentication and controlled delivery. Do not configure solely as unused extra credentials when Brevo is selected. |
| `SMS_ENABLED`, `BREVO_SMS_API_KEY`, `BREVO_SMS_SENDER` | Optional feature. All locally absent; disabled unless enabled=true. Enabled configuration is checked by worker/send path. No fallback to email API key. | Brevo account: separate API key, approved sender and sufficient SMS credits/country permissions. Configure and enable only when ready. Test with an explicitly authorized handset; confirm receipt as well as provider acceptance. |
| `SMS_WORKER_INTERVAL_SECONDS`, `SMS_WORKER_BATCH`, `SMS_MAX_ATTEMPTS` | Optional, locally absent. Defaults 10 seconds, 20 messages, 1 attempt; invalid positive integers fall back to defaults. | Retain defaults initially. Inspect outbox outcomes; raising retries accepts duplicate-delivery risk. |
| `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET` | All locally absent. Required if using Cloudinary avatars. All absent selects local storage; partial configuration fails uploads. | Cloudinary Console → product environment/API credentials. Configure all three in Render. Upload a harmless test image, verify authorized delivery and unauthenticated refusal, then persistence across deploy. Do not expose secret in browser. |
| `UPLOAD_ROOT` | Optional local-storage directory; absent; default `../frontend/static/uploads`. | If not using Cloudinary, point at a mounted persistent disk and verify access controls/persistence. Ephemeral storage is unsuitable for durable school avatars. |

Test-only controls are **not production requirements**: `RCCU_AUDIT_TEST_DATABASE_URL`, `REGNUMBER_TEST_DATABASE_URL`, `FEE_TEST_DATABASE_URL`, `PENDING_TEST_DATABASE_URL`, `RCCU_AUDIT_BROWSER`, `RCCU_PLAYWRIGHT_MODULE`, `RCCU_CHROME_PATH`, and generated `RCCU_BROWSER_FIXTURE`. Never point audit database variables at production.

Activation checklist:

- [ ] Confirm Render Environment values above; resolve Brevo authentication and sender verification first.
- [ ] Confirm the Render service is a web service and includes both backend and frontend directories. With repository-root working directory, compatible commands are build `cd backend && go build -o ../richsteve-server .`, start `cd backend && ../richsteve-server`; health path `/health`. These are recommendations from inspected paths, not observed Render settings.
- [ ] Confirm the configured Go toolchain supports `go 1.27.3`, HTTPS domain/callback, migration policy and durable avatars.
- [ ] Complete an authorized staging approval email/login and Paystack test checkout/webhook/approval journey.
- [ ] If enabling SMS or Cloudinary, complete the controlled provider tests above.
- [ ] After deployment authorization, verify all five role logins, ownership denials, score publication/viewing, payment balances, health and provider outcomes on the deployed service.

## H. Test results

Commands were run from `backend/` unless noted. Final full suite used the four test-database variables above, all pointing to disposable localhost PostgreSQL.

| Check actually run | Outcome |
| --- | --- |
| `pwd`, `git status --short`, `git branch --show-current`, `find . -maxdepth 3 -type f` | Completed; existing changes preserved |
| `go version` | go1.27.3 linux/amd64 |
| `gofmt -l .` | Passed, no unformatted files |
| `go test -count=1 ./...` | Passed after final fixes, with workflow/allocator/fee/pending-count/SMS database tests enabled |
| `go vet ./...` | Passed |
| `go build ./...` and `go build -o /tmp/rccu-audit-server .` | Passed |
| `git diff --check` | Passed |
| `go test -race ./...` | Initial parallel run terminated, exit 143; not counted as pass |
| `go test -race -p 1 ./...` and `RCCU_AUDIT_TEST_DATABASE_URL=... go test -race -count=1 -p 1 ./...` | Both passed; final uncached run included real database user journeys and concurrent SMS claims |
| `RCCU_AUDIT_BROWSER=true ... go test -count=1 -run TestAuditDatabaseUserJourneys -v .` | Passed: five roles × desktop/mobile, screenshots, page errors/overflow/escaping checks and logout. Browser run preceded the final ID-normalization change; affected HTTP deletion paths were retested afterward. |
| `go test -count=1 ./handlers -run TestParentDeletionRollsBackWhenSessionRevocationFails` | Passed |
| `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` | No reachable or imported-package vulnerabilities found; three advisories in required modules outside imported vulnerable packages/call paths |
| Compiled-server startup harness | Missing JWT and missing database fail clearly; valid local startup `/health`, `/login`, CSS HTTP 200; SIGTERM exits 0 |
| Read-only provider probes | Neon client TLS/ledger passed; Paystack test authentication HTTP 200; Brevo HTTP 401 |

Initial sandboxed tests could not open mock HTTP listeners; they were rerun successfully with local network access. One regression command was mistakenly invoked from repository root (no go.mod there), then rerun from backend. Regression failures before fixes were retained as evidence, not suppressed.

Secret review: heuristic scanning of tracked files and 56 reachable Git revisions found candidate matches in examples/test fixtures; no live secret was confirmed. This is not a guarantee that all possible secret formats are absent. `.env` and uploads are ignored and not currently tracked. **Historical uploaded photographs remain in Git history.** Restrict repository access and arrange an authorized privacy/history-removal review before sharing it publicly; no history rewrite was performed.

## I. Remaining launch requirements and limitations

**BLOCKER to production sign-off:** deployed registration/approval email is unverified, while the local Brevo key is rejected. Confirm whether Render has a different working key and demonstrate approval → delivered credentials → login. Production startup/configuration and deployed core journeys remain unverified.

**REQUIRED BEFORE FEATURE ACTIVATION:** provider test checkout and external webhook delivery for online payments; separate SMS credential/sender/credits and authorized receipt test if enabling SMS; durable avatar storage and actual upload/delivery test. These are not claims that Render keys are missing.

**Operational checks still required:** Neon backup/restore policy, production schema checksum consistency and data-integrity assessment, deployed database privileges, trusted-proxy behavior, production health/log review, account-recovery procedure and repository privacy review. The read-only database probe checked connectivity and ledger count, not all live constraints or rows.

**Non-blocking improvements:** replace stale README claims about absent integration tests/opaque tokens; progressively add request-context deadlines to remaining plain database calls, stronger CSP without inline scripts, shared rate limiting for multiple instances, notification delivery tracking and fuller browser-form automation. No business rules were changed to make tests pass.

## J. MVP readiness gate

PASS below means the stated local evidence passed, not that production is certified.

| Area | Status | Evidence or gap |
| --- | --- | --- |
| Authentication | PASS | Five-role browser login/logout; signature/session/password unit tests and database revocation checks |
| Authorization | PASS | Role/ownership negatives in handler and database-backed HTTP tests; no exhaustive permutation claim |
| Registration | PARTIAL | Local approval/concurrency/login passed; live credential email blocked/unverified |
| Teacher results | PASS | Real database save/update/validation/assignment tests; browser page loaded |
| Result publication | PASS | Completion refusal, authorized publication and post-publication edit refusal |
| Student results | PASS | Published ownership/linked-parent tests and browser display |
| Payments | PARTIAL | Local mocked lifecycle and test-key authentication pass; actual checkout/webhook delivery unverified |
| SMS | BLOCKED | Optional, disabled locally; provider configuration/handset delivery unverified |
| Email | BLOCKED | Local Brevo authentication rejected; Render/delivery unknown |
| Cloudinary | BLOCKED | Local credentials absent; actual remote upload/delivery unverified |
| Neon | PARTIAL | Client TLS/read-only connection and ledger count pass; full production integrity/permissions/restore unverified |
| Environment | PARTIAL | Actual variable inventory completed; Render values unknown |
| Security | PARTIAL | Confirmed revocation issues fixed, security tests/dependency scan pass; deployed controls/history privacy review outstanding |
| Deployment | PARTIAL | Local compiled startup/static/health/shutdown pass; Render settings and deployed behavior unknown |
| Frontend | PARTIAL | Five roles at two widths pass page checks; full form journeys/provider popup not browser-automated |

**Decision:** the tested local MVP is substantially verified and the newly confirmed session-revocation defects are fixed. Do not call the system fully production-ready until the email, payment activation and deployed-configuration gates above are completed.
