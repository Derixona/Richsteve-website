# Richsteve Academy — Phase 35 Deployment Blockers Register

**Overall Production Release Readiness:** **NOT READY FOR PRODUCTION DEPLOYMENT**

---

## Mandatory Blockers Before Production Cutover

| Priority | Blocker ID | Description | Owner / Required Action | Impact |
| :---: | :--- | :--- | :--- | :--- |
| **P0** | **BLK-PAYSTACK-SUB** | `PAY-02`, `PAY-03`, `PAY-05`, `E2E-03` **BLOCKED**: No Paystack TEST MODE split subaccount has been provisioned, so Paystack checkout initialization, developer subaccount split allocation, test-card reconcile (`4084084084084081`), and split receipt settlement could not be tested end-to-end. | Project owner creates Paystack **TEST MODE** subaccount, configures `PAYSTACK_CHARGES_SUBACCOUNT` + test keys privately in isolated verification env, then runs Paystack test-mode acceptance. | **Blocks financial split launch** |
| **P0** | **BLK-MIG-038** | Production Migration `038` ([038_payment_charging_engine.sql](file:///home/learn2earnlab/Richsteve-website/backend/migrations/038_payment_charging_engine.sql)) has **not** yet been applied to production Supabase (deferred pending owner sign-off). Additionally, `TestMigration038_FreshInitializationAndUpgrade` failed (`DEF-038-PG`) due to unscoped `pg_constraint` lookup when upgrading a second schema in the same database. | Review & fix `pg_constraint` schema scoping (`conrelid = 'payments'::regclass`) or confirm single-schema production constraint safety; obtain explicit owner sign-off before running Migration `038` on production. | **Blocks charging schema cutover** |
| **P1** | **BLK-BUG003-A11Y** | `TestBrowserBUG003RegressionSuite` failed `6/7` keyboard/ARIA accessibility tests due to drift between [file-upload.js](file:///home/learn2earnlab/Richsteve-website/frontend/static/js/components/file-upload.js) and [bug003_remediation.cjs](file:///home/learn2earnlab/Richsteve-website/frontend/tests/e2e/bug003_remediation.cjs). | Align `createFileUpload` button `aria-label`, `aria-describedby`, `role="status"` announcements, and keyboard focus management with BUG-003 specs, then re-verify `7/7` pass. | **WCAG 2.5.3 / keyboard accessibility gap on `/apply`** |
| **P1** | **BLK-EXT-LIVE** | Live external providers (Brevo transactional email/activation delivery, Brevo SMS delivery, Cloudinary private asset upload/signed proxy, Render production canonical HTTPS/DNS redirects `ENV-01`–`ENV-04`) were intentionally disabled/isolated in Phase 35. | Execute final manual smoke checklist on staging/production (`ENV-01`–`ENV-04`, `E2E-01` Brevo activation link delivery) once P0 blockers clear. | **Unverified live provider wiring** |

---

## Explicitly Out-of-Scope / Restricted Items (Unchanged per Policy)
- Developer-only gallery management remains disabled for admins/staff (`/admin/gallery` -> `404`, `POST /api/gallery` -> `403`).
- Developer-controlled payment split charging configuration remains non-editable from Admin UI.
- `backend/.env` remains untouched; zero connections made to Neon, live Supabase, Render, or live payment/mail/SMS providers during Phase 35.
