# Student portal

**Evidence labels:** EXISTING means confirmed in the current working-tree source; PARTIAL means a visible shell, API-only capability or observed mismatch; PROPOSED means design guidance, not implemented functionality. This is a static source review, not a live-service test. Use fictional data only in Figma. Source paths are repository-relative.

Each page specification inherits its shared shell and authorization rules below. Where no page-specific form, table, filter or modal is listed, none was found; global navigation and setup/confirmation dialogs are documented separately.

## Scope and permissions

Students have six page URLs. Their views are scoped to the signed-in student. They can read published marks, pay configured current fees, inspect their ledger and maintain limited profile details. Pending applicants cannot log in. There is no student attendance, homework, messaging or comprehensive progression-history page.

## EXISTING — navigation and shared behavior

Dashboard; My Results; Make Payment; Payment History; Timetable; Settings; Logout.

Source: `frontend/templates/dashboard-layout.html`, `frontend/static/js/dashboard.js`, `backend/middleware/auth.go`. The shared shell has school logo, role-specific sidebar, active link, profile card, mobile hamburger/drawer, skip-to-content link and logout. Account setup uses a password/photo modal when server flags require it; see AUTHENTICATION.md. Page guards return 401/403 JSON before rendering; client scripts also redirect missing stored sessions to login. There is no dedicated designed error page.

## My Dashboard

**EXISTING — page and purpose.** Student overview of own published performance and current fee status.

**Page URLs / authorized role:** `GET /student/dashboard` — student.

**Source:** `frontend/templates/student/dashboard.html`; `PageHandler.StudentDashboard` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Personal greeting/class/session/term; Term Average, Published Results, Outstanding Fees, Payment Status; subject-score chart and data table; fees card; CA versus exam visualization; My Details; quick actions to results/payment/timetable; latest five results; notice board.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** Static table headers: Subject; Continuous assessment (out of 30); Examination (out of 70); Total (out of 100); Grade; subject name (dynamic row header); Score; Term. 

**EXISTING — buttons, filters and search.** Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** No published results is an empty state rather than zero performance. Fees distinguish paid, unpaid, no fee set and unavailable; client refreshes outstanding API while preserving trustworthy initial values on error.

**Related backend routes.** GET /student/dashboard; GET /payment/outstanding.

**PARTIAL — limits and mismatches.** Published Results count is subject result rows, not report-card documents. Notice board is static empty copy. No attendance or disciplinary record shown.

**PROPOSED — responsive requirements and UI/UX improvements.** Keep score scale visible (CA/30, exam/70, total/100), show time context and expose chart text equivalents. On mobile prioritize fee status and results actions; do not show a fake trend. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## My Results

**EXISTING — page and purpose.** Read and print published academic results; shared student/parent template with ownership-specific API.

**Page URLs / authorized role:** `GET /student/result` — student.

**Source:** `frontend/templates/student/result.html`; `PageHandler.Result` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Student sees own results; parent selects linked child. Table Subject, CA, Exam, Total, Grade, Session, Term; publication summary and term-to-print selector; Print Result creates a printable report sheet with student identity, scores, summary, rank when provided and term admin remark.

**EXISTING — form controls.** `printTermSelect` (select, disabled)

**EXISTING — labels and table columns.** Labels: Term to print. Static table headers: Subject; CA; Exam; Total; Grade; Session; Term. 

**EXISTING — buttons, filters and search.** Source button label: Print Result. The shared child-picker branch is rendered only for parents. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Loading results; no published results; no linked children; fetch error; print disabled until available. Parent selection reloads child-scoped result data. Server never returns draft results through these endpoints.

**Related backend routes.** GET /result/my-results (student); GET /result/child-results?child_id= (parent); /result/my is a guarded compatibility alias.

**PARTIAL — limits and mismatches.** No edit, result appeal, downloadable signed PDF service or full progression history page. Browser print can save PDF but is not a server-generated certificate.

**PROPOSED — responsive requirements and UI/UX improvements.** Group results by session/term and keep print context explicit. Use readable print typography and pagination; mobile term selector and contained score-table scrolling. Keep child identity visible throughout parent use. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Make Payment

**EXISTING — page and purpose.** Student payment of server-defined outstanding fees through Paystack.

**Page URLs / authorized role:** `GET /student/payment` — student.

**Source:** `frontend/templates/student/payment.html`; `PageHandler.Payment` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Fee list Fee Type, Amount Due, Amount Paid, Outstanding, Action. Pay Now creates server transaction; popup resumes its access code, with hosted checkout fallback. Callback asks server to verify reference; reload balances. Paid rows show Fully paid; verified pending rows show Awaiting approval and prevent another checkout.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** Static table headers: Fee Type; Amount Due; Amount Paid; Outstanding; Action. 

**EXISTING — buttons, filters and search.** Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Loading session/fees; no active context/no fee configured; gateway unconfigured/unavailable; outstanding-calculation error; checkout cancel; verification success pending school approval; rejection/failure. Server computes amount and checks active student, current fee and pending verified payments; browser sends only fee_type.

**Related backend routes.** GET /payment/outstanding; POST /payment/initialize; GET /payment/verify?reference=; public signed POST /payment/webhook.

**PARTIAL — limits and mismatches.** No arbitrary payment amount, installment selector, parent checkout, cash/manual recording or refund. Current school surcharge constant is 0%; do not invent Paystack fees. Existing cancel copy says Nothing has been charged, which should be softened in proposed copy until verification confirms status.

**PROPOSED — responsive requirements and UI/UX improvements.** Present fee amount and school-approval step before checkout; show confirmation versus approval as separate stages. Use a mobile fee card with clear balance breakdown and an accessible route to hosted checkout. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Payment History

**EXISTING — page and purpose.** Student own payment ledger with gateway and school-decision semantics.

**Page URLs / authorized role:** `GET /student/payment-history` — student.

**Source:** `frontend/templates/student/payment-history.html`; `PageHandler.PaymentHistory` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Total Paid, Pending, Rejected, Failed counters; table Date, Fee Type, Amount, Reference, Status. Records sorted newest first in browser. Badges Paid, Awaiting approval, Rejected, Failed, Abandoned, Pending.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** Static table headers: Date; Fee Type; Amount; Reference; Status. 

**EXISTING — buttons, filters and search.** Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Loading count, empty history and fetch error. Paid total includes only success plus approved; historical total may differ from amount credited to currently configured fees.

**Related backend routes.** GET /payment/all.

**PARTIAL — limits and mismatches.** List API does not SELECT/Scan fee_type or payment_reference, so table falls back to School Fees and dash despite those model fields existing. Header claims every row verified although pending/failed attempts are listed. No receipt-download, print, search or date-filter controls. Email receipt helpers/approval notifications exist separately.

**PROPOSED — responsive requirements and UI/UX improvements.** Propose accurate ledger intro, separate gateway/approval display, scoped filters and a receipt-detail design only after data contract work. Wrap long references and use horizontal scrolling on small screens. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Timetable

**EXISTING — page and purpose.** Student weekly schedule display.

**Page URLs / authorized role:** `GET /student/timetable` — student.

**Source:** `frontend/templates/student/timetables.html`; `PageHandler.Timetable` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Student name/class and a Weekly Schedule card displaying the same static timetable.jpg asset for all classes. Sidebar entry Timetable.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** No timetable fetch, form, table semantics, loading controller or missing-image message.

**Related backend routes.** GET /student/timetable.

**PARTIAL — limits and mismatches.** Class label is dynamic but schedule image is shared; no verified personalized timetable, calendar feed or schedule editor.

**PROPOSED — responsive requirements and UI/UX improvements.** Retain an image-view fallback with zoom as proposed UI. A responsive accessible day/lesson table requires verified structured timetable data and is proposed future implementation. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Settings

**EXISTING — page and purpose.** Student own profile, avatar and password settings.

**Page URLs / authorized role:** `GET /student/settings` — student.

**Source:** `frontend/templates/student/settings.html`; `PageHandler.Settings` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Upload Avatar; current/new/confirm password and Update Password; full name/phone and Save Profile. Email and registration number are read-only disabled identity fields.

**EXISTING — form controls.** `avatar` (input, file, accept=image/*); `currentPassword` (input, password, required); `newPassword` (input, password, minlength=6, required); `confirmPassword` (input, password, minlength=6, required); `studentFullName` (input, text, required); `studentPhone` (input, tel, required); `studentEmail` (input, email, readonly, disabled); `studentRegNumber` (input, text, readonly, disabled)

**EXISTING — labels and table columns.** Labels: Choose new avatar; Current password; New password; Confirm new password; Full name; Phone number; Email (login identity); Registration number. No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Upload Avatar; Update Password; Save Profile. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Name and phone required; password minimum 6/matching confirmation/current-password verification; file upload errors and progress. UI accepts image/* while server supports JPEG/PNG/GIF and max 5 MB.

**Related backend routes.** PUT /student/{id} (handler updates current user); POST /student/avatar; PUT /change-password.

**PARTIAL — limits and mismatches.** No email/registration-number editing, SMS preference editor or account deletion. Align broad upload accept attribute with supported backend types in proposed UI.

**PROPOSED — responsive requirements and UI/UX improvements.** Separate profile and security cards, explain immutable identity fields and keep labels visible. Mobile one-column fields; avatar preview should not displace save feedback. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## EXISTING — payment state matrix

| Gateway state | School decision | Current UI meaning | Counts toward approved paid total? |
|---|---|---|---|
| success | approved | Paid | Yes |
| success | pending | Awaiting approval | No |
| success | rejected | Rejected | No |
| pending | any/unset | Pending | No |
| failed | any/unset | Failed | No |
| abandoned | any/unset | Abandoned | No |
| unknown/missing | unknown | Conservatively pending | No |

Source: `frontend/templates/student/payment-history.html`, `backend/handlers/payment.go`, `backend/services/payment_totals.go`, `backend/services/fee_service.go`.

Payment History’s approved total covers the student’s historical approved payments. Dashboard outstanding applies payments against the currently billed fee structures/session/term. These are different scopes; do not force them to match visually. No configured fee is not Paid. A balance query error is Not available, not zero owed. The server returns pending approval separately so a recently verified payment is explained without double-counting it.

PARTIAL: The receipt count chip counts payment records, including unsuccessful/pending ones. There is no student receipt detail/download action. Email receipt functions and approval notifications exist server-side but their delivery is deployment-dependent. Proposed receipt functionality requires a verified data contract; the current ledger cannot reliably display fee/reference columns until its API query is completed.

## EXISTING — academic scope and notifications

Only published marks are shown, including historical session/term rows from the results endpoint. The student dashboard’s Published Results count is subject rows; current-term score charts are separate from all-time count/average queries. Parent/student printing uses `notify.js` and `print.css`, not a PDF-generation API. Students cannot edit scores, approve results or read other students’ reports.

School Notice Board is static empty copy. Transactional email and optional consent-based SMS do not constitute an in-app notifications list, unread centre or push settings. No student attendance history, full promotion timeline, learning content or homework workflow was found. Do not invent those pages for design completeness.

## PROPOSED — student prototype priorities

Show pending applicant denial before first login, password/photo setup, results with no publications, a term with published scores and remark, print view, no fee configured, outstanding fee, gateway verification pending, school approval pending, rejection and settled balance. Preserve existing immutable email/registration fields. Use clear language aimed at students without hiding billing scope or publication status.

