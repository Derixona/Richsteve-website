# 02 · Feature inventory

Status of every page. "Migrated" means a working replacement exists; testing columns say what was actually exercised.

- **Render** = rendered for its role, compared with the React build at 1440, 768 and 390 px (`07_VISUAL_REGRESSION.md`).
- **Journey** = driven in a real browser against a real server and throwaway database (`frontend/tests/e2e/e2e.cjs`). "—" means rendered and compared only.

Styling for every page is the original `styles.css` and class names. Permissions are unchanged: each route keeps its existing guard in `backend/main.go`.

## Public pages (Go templates, content in the HTML)

| Feature | React source | New implementation | Endpoints | Validation | Render | Journey |
|---|---|---|---|---|---|---|
| Home, hero slideshow, royalty showcase | `main.tsx`, `ImageSlideshow`, `RoyaltyShowcase`, `StickyPaper`, `ScrollReveal` | `pages/public/home.html`, `components/slideshow.js`, `royalty.js`, `reveal.js` | `GET /api/royalty/current` | — | PASS | PASS |
| About, Quality Education, Experienced Teachers, Safe Environment, Holistic Development | `PublicPages.tsx` | one template each | — | — | PASS | Render only |
| Academics and four stage pages | `PublicPages.tsx` | one template each | — | — | PASS | Render only |
| Admissions | `PublicPages.tsx` | `admissions.html`; open/closed from server | — | — | PASS | Render only |
| Contact | `PublicPages.tsx` | `contact.html` | — | — | PASS | Render only |
| Gallery coverflow, lightbox | `GalleryCoverflow.tsx` | `gallery.html`, `components/gallery.js` | `GET /api/gallery` | — | PASS | PASS |
| Apply / Register | `main.tsx`, `forms.tsx`, `RegistrationFileUpload` | `apply.html`, `public/registration.js`, `components/file-upload.js` | `POST /register` | Client rules preserved; server authoritative | PASS | PASS |
| Login | `forms.tsx`, `TypewriterHeading`, `AnimatedActionButton` | `login.html`, `public/login.js` | `POST /login` | Allowlisted redirect | PASS | PASS (5 roles) |
| Forgot, reset password, activate | `PasswordRecovery.tsx` | three templates, `public/password-recovery.js` | `POST /password/forgot`, `/password/reset`, `/account/activate` | Match check, min length | PASS | PASS (failures). Successful reset/activate with a real emailed token: NOT TESTED in browser; handlers covered by Go tests |
| Feedback | `forms.tsx` | `feedback.html`, `public/feedback.js` | `POST /feedback` | Honeypot and timing kept | PASS | PASS |
| Header, footer, mobile menu, education wave | `components.tsx`, `FloatingEducationWave` | `components/*.html`, `public.js` | — | — | PASS | PASS |

## Portal shell

| Feature | New implementation | Render | Journey |
|---|---|---|---|
| Sidebar per role, current-page marking, feedback badge | `layouts/portal.html`, `buildPortalMenu` | PASS | PASS |
| Mobile drawer with focus trap, Escape, backdrop | `portal.js` | PASS | PASS |
| Theme toggle, device theme | `core/theme.js`, `portal/account-forms.js` | PASS | PASS |
| Logout | `portal.js` | PASS | PASS (5 roles) |
| First-login setup: student (required) and general | `portal/account-setup.js` | PASS | Student PASS; general dialog NOT TESTED |

## Administrator and admin staff

| Feature | Route(s) | Module | Key endpoints | Render | Journey |
|---|---|---|---|---|---|
| Dashboards, metrics, collection charts | `/admin/dashboard`, `/admin-staff/dashboard` | `dashboard-*.html`, `portal/dashboard.js` | `PUT /teacher/{id}/attendance` | PASS | PASS |
| Onboard teacher | `/admin/onboard`, `/admin/registration` | `people.js` | `POST /teacher/register` | PASS | Render only |
| Student directory, filter, CSV, record, departure, removal | `/admin/students` | `people.js` | `/student/all`, `/promotion/history`, `/promotion/departure`, `DELETE /student/{id}` | PASS | Search, filter, CSV, record PASS; departure and removal NOT TESTED |
| Guardian account creation from a record | record dialog | `people.js` | `POST /parent/register` | — | NOT TESTED in browser |
| Teacher directory, attendance, assignments, resend activation | `/admin/teachers`, `/admin/attendance` | `people.js` | `/teacher/*` | PASS | Assignments read PASS; add/remove NOT TESTED |
| Parent directory, link and verify child | `/admin/parents` | `people.js` | `/parent/*` | PASS | Read PASS; link and verify NOT TESTED |
| Pending registrations, approve checklist, reject, resend | `*/pending-students` | `office.js` | `/registration/*` | PASS | Reject PASS; checklist gate PASS; final approve NOT TESTED in browser (Go-tested) |
| Classes, roster | `*/classes` | `office.js` | `/classes` | PASS | PASS |
| Academic sessions and terms | `/admin/academic-sessions` | `office.js` | `/academic/*` | PASS | Create, add term PASS; activate/close dialogs opened only |
| Fee structures | `/admin/fees` | `office.js` | `/fees` | PASS | PASS |
| Payments, approval, receipt, CSV | `/admin/payments` | `payments.js`, `receipt.js` | `/payment/*`, `/admin/payments/export` | PASS | PASS; ZIP export NOT TESTED in browser |
| Result review, remark, completion, report preview | `/admin/results`, `/admin-staff/result-entry` | `review.js` | `/result/class-overview`, `/student-result`, `/admin-remark`, `/compile` | PASS | Remark and preview PASS |
| Attendance history | `*/attendance-history` | `review.js` | `/attendance/history` | PASS | Render only |
| Promotion, graduation | `*/promotion` | `lifecycle.js` | `/promotion/*` | PASS | Preview, confirm dialog PASS; execution NOT TESTED in browser |
| Archive | `*/graduated-students` | `lifecycle.js` | `/promotion/graduated` | PASS | PASS |
| Emails | `/admin/emails` | `messages.js` | `POST /email/send` | PASS | PASS against a closed local mail port |
| Visitor feedback (admin only) | `/admin/feedback` | `messages.js` | `/admin/feedback/*` | PASS | PASS; staff refused PASS |
| Royalty manager | `/admin/royalty` | `content-managers.js` | `/api/royalty/*` | PASS | Consent gate PASS; publish NOT TESTED in browser |
| Gallery manager | `/admin/gallery` | `content-managers.js` | `/api/gallery` | PASS | PASS (local storage, not Cloudinary) |
| Notification queue | `/admin/notification-queue` | `content-managers.js` | `/api/notification-queue` | PASS | Load only |
| Settings | `*/settings` | `settings.js` | `/admin/avatar`, `/admin/password` | PASS | Student variant PASS |
| Add Parent placeholder | `/admin-staff/add-parent` | `news.js` | — | PASS (matches React's placeholder) | See D11 |

## Teacher

| Feature | Route | Module | Render | Journey |
|---|---|---|---|---|
| Dashboard, assignments | `/teacher/dashboard` | `dashboard-teacher.html`, `dashboard.js` | PASS | Login only |
| My Class | `/teacher/my-class`, `?view=my-class` | `academic.js` | Intentional change (was broken, D2) | PASS |
| Class attendance | `/teacher/attendance`, `?view=attendance` | `academic.js` | Intentional change (D3) | PASS |
| Continuous assessment | `/teacher/ca`, `?view=ca` | `academic.js` | PASS | PASS (D4 fixed) |
| CA review | `/teacher/ca-review` | `academic.js` | PASS | Tabs PASS |
| Result preparation | `/teacher/result-prep` | `academic.js` | PASS | Render only |
| Publish results | `/teacher/publish-results` | `academic.js` | Intentional change (D2) | Dialog PASS; publishing NOT TESTED in browser (Go-tested) |
| Score entry | `/teacher/score-entry` | `scores.js` | PASS | PASS |
| Noticeboard | `*/noticeboard` | `noticeboard.js` | PASS | PASS |

## Student and parent

| Feature | Route | Module | Render | Journey |
|---|---|---|---|---|
| Student dashboard | `/student/dashboard` | `dashboard-student.html` | PASS | Login only |
| Attendance calendar | `/student/attendance` | `student-attendance.js` | Intentional change (D1) | PASS |
| Results, fee block, print | `/student/result` | `results.js`, `result-sheet.js` | PASS | PASS |
| Payment | `/student/payment` | `payments.js` | PASS | PASS with mocked gateway replies; see `08_TEST_RESULTS.md` |
| Payment history | `/student/payment-history` | `payments.js` | PASS | PASS |
| Timetable | `/student/timetable` | `timetable.html` | PASS | Render only |
| Settings, profile | `/student/settings` | `settings.js` | PASS | PASS |
| Parent dashboard, children | `/parent/dashboard`, `/parent/children` | `dashboard-parent.html` | PASS | PASS |
| Child results | `/parent/result` | `results.js` | PASS | PASS; unlinked child refused PASS |
| School news | `/parent/news` | `noticeboard.js` | PASS | Render only |

No feature was removed. The items marked NOT TESTED have working code ported from React and are listed so they can be checked by hand before deployment.
