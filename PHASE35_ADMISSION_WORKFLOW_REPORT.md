# Richsteve Academy — Phase 35 Admission Workflow Report

**Database:** `acceptance_test_db` (`PostgreSQL 18.6`, `:5433` Unix socket `/tmp`)  
**Runner Evidence:** [run_phase35_acceptance.mjs](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/run_phase35_acceptance.mjs), [phase35_acceptance_results.json](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_acceptance_results.json), [e2e_existing.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/e2e_existing.log)

---

## End-to-End 22-Point Verification Matrix

| # | Requirement | Tested Behaviour & Assertion | Status | Evidence |
| :---: | :--- | :--- | :--- | :--- |
| 1 | Required fields | Missing `full_name` / empty form rejected on `/apply` (`400 Bad Request` API + client `role="alert"` check) | **PASS** | `ADM-VALIDATION-AND-GATE`, `e2e.cjs` |
| 2 | Admission categories | `admission_type = 'transfer'` requires `previous_school` (`400` when empty); `new` submits cleanly (`201`) | **PASS** | `ADM-VALIDATION-AND-GATE`, `ADM-E2E-JOURNEY` |
| 3 | Required academic documents | Missing/omitted PDF or missing passport rejected both client-side and server-side | **PASS** | `ADM-VALIDATION-AND-GATE`, `e2e.cjs` |
| 4 | Passport photograph requirements | Checked `passport_confirmation_type=compliant` required by `/apply` form; uploaded PNG preview rendered | **PASS** | `ADM-E2E-JOURNEY`, [admission_submitted.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admission_submitted.png) |
| 5 | File type validation | Rejected `.exe` (`application/octet-stream`) and spoofed `.pdf` (`not-a-pdf-header` failing magic bytes) with `400` | **PASS** | `ADM-VALIDATION-AND-GATE` |
| 6 | File size validation | Rejected `> 5 MB` PDF (`5 MB + 1 KB`) with `400`/`413` | **PASS** | `ADM-VALIDATION-AND-GATE` |
| 7 | Application submission | Complete synthetic child 1 submitted through `/apply` in Chromium (`Application submitted` heading + admission confirmation) | **PASS** | `ADM-E2E-JOURNEY`, [admission_submitted.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admission_submitted.png) |
| 8 | Duplicate application prevention | Re-submitting same `email` (`child1Email`) returned `409 Conflict` | **PASS** | `ADM-E2E-JOURNEY` |
| 9 | Admin application listing | `GET /registration/pending` returned newly submitted `Phase35 Child One` and `Phase35 Reject Applicant` | **PASS** | `ADM-E2E-JOURNEY` |
| 10 | Application details | Admin verified applicant record, class assignment, and generated `reg_number` (`RCCU/2026/00013`) | **PASS** | `ADM-E2E-JOURNEY` |
| 11 | Document previews | `GET /registration/{id}/document` returned `200 OK` with `Content-Type: application/pdf` to authenticated `admin` | **PASS** | `ADM-E2E-JOURNEY` |
| 12 | Correction requests | Dedicated multi-state `"correction_requested"` hold workflow does not exist in [registration.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/registration.go); workflow uses `RejectStudent` + fresh resubmission | **NOT IMPLEMENTED** | Inspected [registration.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/registration.go) |
| 13 | Applicant resubmission | Rejected `Phase35 Reject Applicant` row deleted (`COUNT(*) = 0`), fresh application (`Phase35 Child Two`) accepted (`201`) | **PASS** | `ADM-E2E-JOURNEY` |
| 14 | Application rejection | `POST /registration/{id}/reject` returned `200`, removed pending row cleanly; `e2e.cjs` also verified UI confirmation checklist | **PASS** | `ADM-E2E-JOURNEY`, `e2e.cjs` |
| 15 | Incomplete application approval prevention | Checked in `e2e.cjs` (`admin: approval requires the checklist`), plus registration window closed gate (`PUT /academic/sessions/1/registration` `{"open":false}` -> `403` on `/apply`) | **PASS** | `ADM-VALIDATION-AND-GATE`, `e2e.cjs` |
| 16 | Successful approval | `POST /registration/{id}/approve` returned `200`, updated `students.status = 'active'`, queued `admission_notifications` & `parent_email_outbox` (`1` row each) | **PASS** | `ADM-E2E-JOURNEY` |
| 17 | Admission number generation | Generated unique sequential admission number (`RCCU/2026/00013`) upon approval | **PASS** | `ADM-E2E-JOURNEY` |
| 18 | Student account creation & activation | Inserted synthetic test SHA-256 activation token (`SMTP` isolated locally); completed `/activate` in Chromium (`[data-form-done]`), verified token single-use (`400` on replay), signed in to `/student/dashboard` | **PASS** *(SMTP token seeded locally)* | [student_activated.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/student_activated.png), [student_dashboard_after_onboard.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/student_dashboard_after_onboard.png) |
| 19 | Parent account activation | Admin registered parent (`POST /parent/register` -> `201`), synthetic local test token activated via `POST /account/activate` -> `200`, parent logged in | **PASS** *(SMTP token seeded locally)* | `ADM-E2E-JOURNEY` |
| 20 | Existing parent account handling | `POST /parent/link-child` linked second admitted child to existing parent (`200`); duplicate link attempt returned `409 Conflict` | **PASS** | `ADM-E2E-JOURNEY` |
| 21 | Multiple children linked to one parent | Authenticated parent visited `/parent/children` in Chromium and rendered both `Phase35 Child One` and `Phase35 Child Two` | **PASS** | [parent_multi_child.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/parent_multi_child.png) |
| 22 | Unauthorized document access | Authenticated `teacher` calling `GET /registration/{id}/document` received `403 Forbidden`; `ServeAvatar` logged `denied access` on cross-student/parent requests | **PASS** | `ADM-E2E-JOURNEY`, [backend_phase35_run.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/backend_phase35_run.log) |

## Behavioral Observations
1. **Activation clears `is_first_login`**: When a newly approved student activates via `/activate` ([account_activation.go](file:///home/learn2earnlab/Richsteve-website/backend/handlers/account_activation.go#L175)), `CompleteActivation` sets `is_first_login = FALSE`, so subsequent login lands directly on `/student/dashboard` without triggering the temporary-password first-login dialog (which is reserved for accounts created with `is_first_login = TRUE`).
2. **Activation tokens & local disabled SMTP**: With local SMTP disabled (`SMTP_PORT=1025` closed), `ApproveStudent` transitions the student to `active` and queues `admission_notifications` + `parent_email_outbox`, while live Brevo email delivery of the activation token remains untested outside `httptest` unit suites.
3. **Upload component regression drift**: Functional `/apply` uploads succeed cleanly, while `TestBrowserBUG003RegressionSuite` failed `6/7` keyboard/ARIA accessibility checks due to component drift documented in [PHASE35_DEFECT_REGISTER.md](file:///home/learn2earnlab/Richsteve-website/PHASE35_DEFECT_REGISTER.md).
