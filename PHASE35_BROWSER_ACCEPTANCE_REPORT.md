# Richsteve Academy — Phase 35 Browser Acceptance Report

**Browser Engine:** Playwright `playwright-core@1.65.0` driving headless Chromium `158.0.8127.18` (`chromium-1254`)  
**Target Server:** Isolated `http://127.0.0.1:18082` connected to `acceptance_test_db`  
**Runner Output:** [phase35_acceptance_results.json](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/phase35_acceptance_results.json), [browser_bug_remediation.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/browser_bug_remediation.log), [browser_bug003_remediation.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/browser_bug003_remediation.log), [e2e_existing.log](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/logs/e2e_existing.log)

---

## 1. Public Routes & Responsive Layout Checks

| Check | Coverage | Result |
| :--- | :--- | :--- |
| **All 20 Public Routes (`PUB-ALL-ROUTES`)** | `/`, `/about`, `/academics`, `/admissions`, `/apply`, `/gallery`, `/contact`, `/academics/early-years`, `/academics/primary`, `/academics/junior-secondary`, `/academics/senior-secondary`, `/quality-education`, `/experienced-teachers`, `/safe-environment`, `/holistic-development`, `/login`, `/forgot-password`, `/reset-password`, `/activate`, `/feedback` | **PASS** (`200 OK`, `0` uncaught JS errors, `0` 5xx failures, all images loaded & decoded including lazy `/static/assets/img/proprietor.jpg` on `/about`) |
| **Responsive Viewports (`PUB-VIEWPORTS`)** | `320`, `360`, `390`, `768`, `1024`, `1440`, `1920` px across `/`, `/about`, `/admissions`, `/apply`, `/gallery`, `/contact`, `/login` (`49` viewport checks) | **PASS** (`0` horizontal overflow violations > `2px`) |
| **Mobile Navigation (`PUB-VIEWPORTS`)** | `390x844` touch context: `.menu-toggle` opens (`aria-expanded="true"`) & closes on `Escape` (`aria-expanded="false"`) | **PASS** |
| **Light & Dark Theme (`PUB-VIEWPORTS`)** | Dark OS color scheme sets `data-theme="dark"` on `/`; portal `#theme-toggle` toggles light/dark interactively | **PASS** |
| **Header/Footer Links (`PUB-LINKS-CONTACT`)** | All `9` unique internal nav/footer paths return `200 OK`; `/contact` renders cleanly | **PASS** |
| **Console Errors & 5xx Network Failures** | Tracked globally across all `11` acceptance scenarios & portal visits | **`0` console errors, `0` 5xx network failures** |

---

## 2. Browser Regression Suites

| Suite | Result | Details |
| :--- | :--- | :--- |
| `TestBrowserBUG001RegressionSuite` | **PASS (`9/9`, `82.35s`)** | Verified delayed-JS disabled submit buttons, JS-disabled POST safety, Enter-key no-GET-leak, client validation, network abort resilience, 3G throttling, and clean AJAX submissions |
| `TestBrowserBUG002RegressionSuite` | **PASS (`16/16`, `33.61s`)** | Verified `303` `/login?return_to=...` redirects, `Cache-Control: no-store`, cookie clearing, JSON `401`, and `safeReturnPath` open-redirect guard |
| `TestBrowserBUG003RegressionSuite` | **FAIL (`1/7` pass, `6/7` fail)** | Nested interactive check (`1280px`) **PASS**; accessibility name (`Browse Files: ...`), `#application-photo-status` polite live region, `aria-describedby` hint, and Replace/Remove focus return **FAIL** against current [file-upload.js](file:///home/learn2earnlab/Richsteve-website/frontend/static/js/components/file-upload.js) |
| Legacy `frontend/tests/e2e/e2e.cjs` | **FAIL (`43/47` pass, `4/47` fail)** | `43` checks passed cleanly (auth, XSS neutrality, CSP, attendance, results, fee block, payments, parent, network retry). `4` failed due to pre-existing double-seeded fixture collisions (`Seeded feedback`, `Fixture notice`), stale `/admin/gallery` assertion expecting non-404, and `/compulsory/` regex vs `'Please enter your current temporary password.'` |

---

## 3. Captured Screenshot Evidence (`28` PNGs in `phase35-evidence/screenshots/`)

- **Public & Auth (`11`):** [public_360_home_light.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/public_360_home_light.png), [public_360_apply_light.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/public_360_apply_light.png), [public_360_gallery_light.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/public_360_gallery_light.png), [public_360_login_light.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/public_360_login_light.png), [public_1440_home_light.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/public_1440_home_light.png), [public_1440_apply_light.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/public_1440_apply_light.png), [public_1440_gallery_light.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/public_1440_gallery_light.png), [public_1440_login_light.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/public_1440_login_light.png), [public_390_mobile_menu_open.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/public_390_mobile_menu_open.png), [public_390_home_dark.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/public_390_home_dark.png), [public_contact.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/public_contact.png)
- **Admission & Activation (`4`):** [admission_submitted.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admission_submitted.png), [student_activated.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/student_activated.png), [student_dashboard_after_onboard.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/student_dashboard_after_onboard.png), [parent_multi_child.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/parent_multi_child.png)
- **Admin & Admin Staff (`6`):** [admin_dashboard.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_dashboard.png), [admin_students.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_students.png), [admin_payments.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_payments.png), [admin_promotion.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_promotion.png), [admin_feedback.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_feedback.png), [admin_staff_dashboard.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/admin_staff_dashboard.png)
- **Teacher, Student & Parent Portals (`7`):** [teacher_dashboard.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/teacher_dashboard.png), [teacher_score_entry.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/teacher_score_entry.png), [student_published_result.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/student_published_result.png), [student_payment_history.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/student_payment_history.png), [student_timetable.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/student_timetable.png), [parent_dashboard.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/parent_dashboard.png), [parent_result.png](file:///home/learn2earnlab/Richsteve-website/phase35-evidence/screenshots/parent_result.png)
