# Richsteve Academy — Phase 35.3 Consolidated Verification, Remediation & Regression Report

**Verification Date:** 2026-11-27  
**Target Database:** Isolated `acceptance_test_db` (`PostgreSQL 18.6`, port `5433`, Unix socket `/tmp/.s.PGSQL.5433`, migrations `001`–`038`)  
**Browser Engine:** Playwright Chromium `158.0.8127.18` (`playwright-core@1.65.0`)  
**Local Server:** `http://127.0.0.1:18082` (ephemeral binary built from working tree; external Brevo Email/SMS, Paystack live/split, and Cloudinary disabled)

---

## Part 1: Full Regression Execution Matrix (`BUG-001`–`003`, Unit, Race, DB, E2E, Acceptance)

### 1.1 Executed Suites (Zero Assumed Passes)

| Layer | Command / Runner | Result | Duration | Evidence Log |
| :--- | :--- | :--- | :---: | :--- |
| **Backend Static Analysis** | `cd backend && go vet ./...` | **PASS** (`0` warnings/errors) | — | [phase35_3_go_vet.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_go_vet.log) |
| **Backend Unit & Handler Suite** | `cd backend && go test -count=1 ./...` | **PASS** (`13/13` tested packages pass; `3` pkgs `[no test files]`) | `~13.2s` sum | [phase35_3_go_test.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_go_test.log) |
| **Backend Race Detector** | `cd backend && go test -race ./...` | **PASS** (`13/13` tested packages pass, `0` data races; `3` pkgs `[no test files]`) | `~50.6s` | [phase35_3_go_race.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_go_race.log) |
| **Frontend Unit & Source Rules** | `node --test frontend/tests/*.test.mjs` | **PASS** (`36/36` tests pass) | `7.02s` | [phase35_3_frontend_unit.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_frontend_unit.log) |
| **Database: Complete Migration 038** | `go test -v ./database -run TestMigration` vs `acceptance_test_db` | **PASS** (`11/11` pass incl. `TestMigration038_CrossSchemaConstraintIsolation` & idempotency) | `11.53s` | [phase35_3_migration038.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_migration038.log) |
| **Database: Payment Concurrency** | `TestPaymentConcurrency_SimultaneousReconcileAndIdempotency` vs `acceptance_test_db` | **PASS** (`1/1`) | `0.45s` | [phase35_3_db_suites.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_db_suites.log) |
| **Database: Pending Queue Count** | `TestPendingApprovalCount*` vs `acceptance_test_db` | **PASS** (`5/5`) | `0.60s` | [phase35_3_db_suites.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_db_suites.log) |
| **Database: Fee Lifecycle & Totals** | `TestFeeBalance*`, `TestTotalAmountPaid*` vs `acceptance_test_db` | **PASS** (`8/8` lifecycle + `12/12` + `11` sub/unit; env-check skip guards logged `FEE_TEST_DATABASE_URL is set` so scenarios ran) | `6.62s` | [phase35_3_db_suites.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_db_suites.log) |
| **Browser: BUG-001 Regression** | `TestBrowserBUG001RegressionSuite` (`RUN_BROWSER_TESTS=1`) | **PASS** (`9/9`) | `77.33s` | [phase35_3_bug001_002.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_bug001_002.log) |
| **Browser: BUG-002 Regression** | `TestBrowserBUG002RegressionSuite` (`RUN_BROWSER_TESTS=1`) | **PASS** (`16/16`) | `38.92s` | [phase35_3_bug001_002.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_bug001_002.log) |
| **Browser: BUG-003 Upload A11y** | `TestBrowserBUG003RegressionSuite` (`RUN_BROWSER_TESTS=1`) | **PASS** (`7/7`) | `32.93s` | [phase35_3_bug003.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_bug003.log) |
| **Browser: UI Fix Probes** | Chromium check (`BUG-004`, `BUG-005`, `BUG-007` `360px` & `520px`, `BUG-008` `h1`) | **PASS** (`4/4` fixes verified; screenshots saved) | — | [phase35_3_ui_fixes_probe.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_ui_fixes_probe.log) |
| **Browser: Legacy E2E Suite** | `node frontend/tests/e2e/e2e.cjs` (clean single-fixture seed) | **PASS** (`47/47`, `0` failed) | — | [phase35_3_e2e.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_e2e.log) |
| **Browser + API: Phase 35 Acceptance** | `node phase35-evidence/run_phase35_acceptance.mjs` | **PASS** (`11/11`, `0` console errors, `0` 5xx failures, `28` screenshots) | — | [phase35_acceptance_results.json](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_acceptance_results.json) |

### 1.2 Tests Explicitly Blocked / Pending External Dependencies (Not Executed Live)

| Scope | Status | Reason & Boundary |
| :--- | :--- | :--- |
| `PAY-02`, `PAY-03`, `PAY-05`, `E2E-03` (Paystack split checkout & test card settle) | **BLOCKED** | No Paystack TEST MODE subaccount (`PAYSTACK_CHARGES_SUBACCOUNT`) provisioned by owner; outbound Paystack calls disabled |
| Live Brevo Email/SMS delivery, Cloudinary live storage, Production Supabase Migration 038, Render `ENV-01`–`ENV-04` | **PENDING** | Intentionally isolated locally; must be verified post-review before cutover |

### 1.3 Reviewed-Only / Deferred Items

| Item | Handling | Status |
| :--- | :--- | :--- |
| `BUG-006` (Large image weights & 181 KB CSS) | Reviewed asset byte sizes; binary image recompression / CSS split deferred | **NOT APPLICABLE** *(deferred low polish; no regression)* |
| `BUG-008` (`.rccu-slideshow-dot` `22×8` / `8×8` pill dot size) | Reviewed; preserved existing visual carousel dots (`112px`/`8px` redesign avoided per non-redesign instruction), fixed duplicate `<h1>` | **PASS** (heading semantics) / **PENDING** (optional dot touch-target polish) |
| `BUG-009` (`CompleteReset`/`CompleteActivation` hash ordering) | Reviewed handler comment (`password_reset.go:243`: intentionally hashes outside DB tx to keep token row locks short) + existing `sqlmock` tests | Reviewed — intentional concurrency trade-off; kept unchanged |

---

## Part 2: Upload Accessibility Report (`DEF-BUG003`)

**Component:** [file-upload.js](file:///home/learn2earnlab/Richsteve-website/frontend/static/js/components/file-upload.js)  
**Stylesheet:** [styles.css](file:///home/learn2earnlab/Richsteve-website/frontend/static/css/styles.css#L5034-L5058)  
**Test Suite:** [bug003_remediation.cjs](file:///home/learn2earnlab/Richsteve-website/frontend/tests/e2e/bug003_remediation.cjs) via `TestBrowserBUG003RegressionSuite`  
**Evidence Log:** [phase35_3_bug003.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_bug003.log)

| # | Assertion in `bug003_remediation.cjs` | Previous Result & Cause | Fix Applied | Phase 35.3 Result |
| :---: | :--- | :--- | :--- | :--- |
| 1 | No nested interactive elements in upload controls on `/apply` (`1280px`) | **PASS** (`.upload-dropzone` had no `role="button"`/`tabindex`) | Preserved clean non-interactive `.upload-dropzone` container | **PASS** (`3126 ms`) |
| 2 | Upload controls expose accessible names, hints and labelled inputs | **FAIL** (`0 !== 1`): `browseBtn` had `aria-label: "${heading}. Choose file"`, `<p class="upload-subtext">` lacked `id` for `aria-describedby`, and `#<id>-status` (`role="status"`, `aria-live="polite"`) did not exist | Set `browseBtn` `aria-label: "Browse Files: ${cleanHeading} (required)"` (visible label `'Browse Files'` preserved), added `id="${id}-hint"` on `.upload-subtext` referenced via `aria-describedby`, and added `#${id}-status` live region in `wrap` | **PASS** (`2868 ms`) |
| 3 | Tab reaches each Browse button with a visible focus ring and `44px` target | **FAIL** (`0 !== 2`): accessible name mismatch + `.upload-browse-btn` rendered under `44px` height (`padding: 8px 20px`) | Updated accessible name matching `^Browse Files:` and added `min-width: 44px; min-height: 44px; padding: 10px 20px;` while keeping existing `:focus-visible` outline (`3px solid #816200`) | **PASS** (`2336 ms`) |
| 4 | Passport photo: `Enter` opens chooser, selection announced, replace & remove by keyboard | **FAIL** (timeout locating Browse button + no live announcement + `setFile` did not move focus to Replace on select or Browse on remove) | Announced `"${file.name} selected"` / `"file removed"` in `#${id}-status`; moved focus cleanly to `Replace` button after selection and back to `Browse Files` after removal | **PASS** (`4827 ms`) |
| 5 | Academic result: `Space` opens chooser; controls independent; size/type limits announced | **FAIL** (`file-upload.js:49` wiped previously accepted file `result.pdf` on rejected replacement `huge.pdf` with `setFile(null)`) | Added `restoreInputFile(file)` so an invalid/oversized replacement error (`role="alert"`) preserves both preview and `input.files[0]` | **PASS** (`5139 ms`) |
| 6 | Required-file validation and submission carry both uploads | **FAIL** (`filechooser` waited on Browse button selector mismatch) | Fixed button accessible name and preserved `.upload-dropzone` click-margin & `.upload-browse-btn` triggers | **PASS** (`6208 ms`) |
| 7 | Mobile (`360px`, touch): no nesting, `44px` targets, tap opens chooser, no overflow | **FAIL** (Browse target + `Remove Photo` target `<44px`) | Added `min-height: 44px` to `.upload-browse-btn` and `.upload-meta-row .actions button, .upload-meta-row .actions .button` | **PASS** (`3703 ms`) |

- `TestBrowserBUG003RegressionSuite`: **7 passed, 0 failed (`32.93s`)** without modifying any assertion in [bug003_remediation.cjs](file:///home/learn2earnlab/Richsteve-website/frontend/tests/e2e/bug003_remediation.cjs).
- Frontend source invariant test `upload components do not nest interactive elements and declare accessible labels (BUG-003)` (`frontend/tests/source-rules.test.mjs`): **PASS**.

---

## Part 3: Legacy E2E Failure Analysis ([e2e.cjs](file:///home/learn2earnlab/Richsteve-website/frontend/tests/e2e/e2e.cjs))

- **Previous Result (Phase 35.2):** `43 passed, 4 failed of 47` ([e2e_existing.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/e2e_existing.log))
- **Phase 35.3 Clean-Baseline Result:** **`47 passed, 0 failed of 47`** ([phase35_3_e2e.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_e2e.log))

| # | Failing Test (`e2e.cjs`) | Exact Error Observed | Root Cause Classification | Fix Applied & Re-Run Result |
| :---: | :--- | :--- | :--- | :--- |
| 1 | `admin: visitor feedback review saves status and notes` (`e2e.cjs:469`) | `strict mode violation: locator('tbody tr').filter({ hasText: 'Seeded feedback' }).getByRole('button', { name: 'View feedback' }) resolved to 2 elements` | **Test Environment Contamination (Duplicate Fixture Load):** Pre-Phase-35 `acceptance_test_db` contained `2` identical `'Seeded feedback'` rows inserted 55 seconds apart (`2026-11-25 16:55:54` and `16:56:49`), because `fixtures.sql` is a non-idempotent seed script | Restored `acceptance_test_db` cleanly to a single `fixtures.sql` execution (`phase35_3_reseed.log`). Re-run: **PASS** |
| 2 | `admin: gallery management decommissioned, royalty requires consent to publish, notification queue loads` (`e2e.cjs:482`) | `'admin gallery is 404'` (`page.url().includes('/404') \|\| locator('h1, h2, p')` returned false) | **Real Application Defect (`BUG-005`):** `backend/main.go` did not register `r.NotFoundHandler`, so `GET /admin/gallery` returned Gorilla `mux`'s raw plain-text `404 page not found` (`<pre>`), containing no `<h1>`/`<h2>`/`<p>` HTML markup | Added `PageHandler.NotFound` + `404.html` + `r.NotFoundHandler` (preserving plain `404` on `/static/*` and JSON `404` on JSON `Accept`). Did **not** modify `e2e.cjs`. Re-run: **PASS** |
| 3 | `noticeboard: staff read, teacher posts and removes through the site dialog; a failed edit says so` (`e2e.cjs:536`) | `strict mode violation: locator('.notice-sticky-card').filter({ hasText: 'Fixture notice' }) resolved to 2 elements` | **Test Environment Contamination (Duplicate Fixture Load):** Same `2026-11-25` double execution of `fixtures.sql` left `2` identical `'Fixture notice'` rows in `notices` | Clean single-seed reset in `acceptance_test_db`. Re-run: **PASS** |
| 4 | `student: first login dialog cannot be dismissed, validates, and completes` (`e2e.cjs:746`) | `The input did not match the regular expression /compulsory/. Input: 'Please enter your current temporary password.'` | **Test Environment Contamination (Duplicate Fixture Load):** `fixtures.sql` inserts `first@example.invalid` (`RCCU/2026/0003`) *without* `avatar_path` after line 28 (`UPDATE students SET avatar_path='...' WHERE reg_number LIKE 'RCCU/2026/%'`). The second Nov-25 run executed line 28 again over existing `id=5` (`first@example.invalid`), giving it `/static/uploads/avatars/fixture.png` and shifting `SetupScenario` from `B` (photo + password) to `A` (password-only) | Clean single-seed reset left `first@example.invalid` with empty `avatar_path` (`first_avatar = \|true`, `SetupScenario = B`). Empty submit then triggered `'Student passport photograph is compulsory...'`. Re-run: **PASS** |

*Note on repeatable test runs:* Because `e2e.cjs` mutates database state (deletes `Rejected Applicant`, approves `RCCU-TEST-REF-2`, saves `Fixture Student Three` scores, creates `2027/2028` session, changes `first@example.invalid` password), re-running `e2e.cjs` cleanly requires starting from a single-seeded `fixtures.sql` state on `acceptance_test_db` (observed mid-Phase 35.3 when running against an already-mutated DB yielded `42/47` until clean single-seed reset was applied, yielding **`47/47 PASS`**).

---

## Part 4: Updated Defect Register (`PHASE35_DEFECT_REGISTER.md` Baseline)

| ID | Severity | Status | Blocks Deploy? | Reproduction & Root Cause | Fix & Test Evidence |
| :--- | :--- | :--- | :---: | :--- | :--- |
| **NEW-001** | HIGH | **PASS** *(Fixed in Phase 35.2, re-verified in 35.3)* | No | `event_date` lacked `00:00 WAT` (`event_date + 2d`) expiration; `DeleteNotice` hard-deleted rows | Fixed in [notices.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/notices.go); verified via `notices_test.go`, `go test -race`, & live `NEW-001-002-VERIFY` |
| **NEW-002** | LOW | **PASS** *(Fixed in Phase 35.2, re-verified in 35.3)* | No | Paginated `total` ignored caller audience filter | Shared `buildNoticeWhere` in [notices.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/notices.go); verified live (`total === notices.length`) |
| **DEF-038-PG** | MEDIUM | **PASS** *(Fixed in Phase 35.3)* | No | Unscoped `SELECT 1 FROM pg_constraint WHERE conname = 'chk_payments_gross_equality'` matched `public.payments` when upgrading a second schema in the same DB (`TestMigration038_FreshInitializationAndUpgrade` failed) | Scoped lookup in [038_payment_charging_engine.sql](file:///home/learn2earnlab/Richsteve-website/backend/migrations/038_payment_charging_engine.sql#L31-L43) to `pg_class` + `pg_namespace` (`current_schema()`); added repeated-exec + `TestMigration038_CrossSchemaConstraintIsolation`; **`11/11 PASS`** ([phase35_3_migration038.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_migration038.log)) |
| **DEF-BUG003** | MEDIUM | **PASS** *(Fixed in Phase 35.3)* | No | [file-upload.js](file:///home/learn2earnlab/Richsteve-website/frontend/static/js/components/file-upload.js) used wrong `aria-label`, missed `#<id>-status` polite live region, lacked `aria-describedby` hint, didn't move focus on replace/remove, wiped prior valid file on rejected replace, and buttons `<44px` (`6/7` failures in `BUG-003`) | Fixed ARIA names, hint association, `role="status"` live region, focus targets, prior-file retention, and `44px` CSS targets; **`7/7 PASS`** ([phase35_3_bug003.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_bug003.log)) |
| **DEF-E2E-DRIFT** | LOW | **PASS** *(Resolved in Phase 35.3)* | No | `e2e.cjs` had `4/47` failures: 3 from `2026-11-25` double-seeded DB contamination (`Seeded feedback`, `Fixture notice`, `first@example.invalid` overwritten `avatar_path`), and 1 from real `BUG-005` missing HTML 404 on `/admin/gallery` | Fixed `BUG-005` (`r.NotFoundHandler`) and restored clean single-fixture `acceptance_test_db` baseline; **`47/47 PASS`** ([phase35_3_e2e.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_e2e.log)) |
| **BUG-004** | LOW | **PASS** *(Fixed in Phase 35.3)* | No | `/admissions` listed Nursery alongside online classes while `/apply` stated Nursery admissions go via the school office | Aligned copy in [admissions.html](file:///home/learn2earnlab/Richsteve-website/frontend/templates/pages/public/admissions.html#L7-L31); verified via Chromium probe ([phase35_3_ui_fixes_probe.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_3_ui_fixes_probe.log)) |
| **BUG-005** | LOW | **PASS** *(Fixed in Phase 35.3)* | No | Unhandled routes (`/admin/gallery`, `/uat-does-not-exist`) served raw plain-text `404 page not found` | Added `PageHandler.NotFound` + [404.html](file:///home/learn2earnlab/Richsteve-website/frontend/templates/pages/public/404.html) + `r.NotFoundHandler`; verified via `TestNotFoundHandlerRendersBrandedHTML404`, `e2e.cjs:482`, and [bug005_404_page.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/bug005_404_page.png) |
| **BUG-006** | LOW | **OPEN** *(Reviewed / Deferred)* | No | Unresized static images (`240–395 KB`) & `styles.css` (`181 KB`) in `frontend/static/` | Verified offline; asset optimization deferred to avoid unrequested media changes; slow-3G form E2E (`BUG-001`) passes |
| **BUG-007** | LOW | **PASS** *(Fixed in Phase 35.3)* | No | `.auth-brand-name` overlapped dark navy `.auth-corner-tr` SVG on `/login` at `360px` | Added responsive breakpoints in [styles.css](file:///home/learn2earnlab/Richsteve-website/frontend/static/css/styles.css#L5058-L5072) (`<=640px` `76px`; `<=440px` hidden); verified `overlaps: false` at `360px` & `520px` ([bug007_login_360px.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/bug007_login_360px.png)) |
| **BUG-008** | LOW | **PASS (h1)** / **OPEN (dots, LOW)** | No | Duplicate `<h1>` on `/apply` & `/gallery`; hero `.rccu-slideshow-dot` `22×8` / `8×8` | Fixed duplicate `<h1>` in [apply.html](file:///home/learn2earnlab/Richsteve-website/frontend/templates/pages/public/apply.html#L41) and [gallery.html](file:///home/learn2earnlab/Richsteve-website/frontend/templates/pages/public/gallery.html#L2) (`1` `<h1>` each verified in Chromium); dot pill geometry preserved without visual redesign |
| **BUG-009** | LOW | **OPEN (Intentional Design Trade-off)** | No | `CompleteReset` ([password_reset.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/password_reset.go#L245)) and `CompleteActivation` ([account_activation.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/account_activation.go#L139)) hash password before `tx` token check | Reviewed comment (`password_reset.go:243`): deliberate design to avoid holding DB row locks during `bcrypt`; handlers suite & reset single-use E2E pass |
| **NEW-003** | LOW | **PASS** *(Fixed in Phase 35.3)* | No | `frontend/tests/pages.test.mjs:46` compared UTC `toISOString().slice(0,10)` to local `isBeforeToday()` (`00:00–01:00 WAT` risk) | Updated to local `YYYY-MM-DD` ([pages.test.mjs](file:///home/learn2earnlab/Richsteve-website/frontend/tests/pages.test.mjs#L46-L48)); `36/36` frontend tests pass |
| **BLK-PAYSTACK-SUB** | **P0** | **BLOCKED** | **Yes** | No Paystack TEST MODE split subaccount provisioned (`PAYSTACK_CHARGES_SUBACCOUNT`) | `PAY-02`, `PAY-03`, `PAY-05`, `E2E-03` remain `BLOCKED` until owner supplies test subaccount and test-mode run passes |
| **BLK-MIG-038-PROD** | **P0** | **PENDING** | **Yes** | Migration `038` intentionally not yet applied to production Supabase | Schema-scoping fix verified in `acceptance_test_db`; awaits owner sign-off for production cutover |
| **BLK-EXT-LIVE** | **P1** | **PENDING** | **Yes** | Live Brevo Email/SMS, Cloudinary private storage, and Render domain/TLS (`ENV-01`–`ENV-04`) isolated locally | Must pass live staging/production smoke checklist prior to launch |

---

## Part 5: Final Verdict

### **CONDITIONALLY READY FOR PRODUCTION-READINESS REVIEW**
*(Not permission to deploy. Paystack split checkout **`PAY-02`**, **`PAY-03`**, **`PAY-05`**, and **`E2E-03`** remain **BLOCKED** pending owner Paystack TEST MODE subaccount provisioning and integration verification, alongside Production Migration `038` sign-off and live external provider verification.)*
