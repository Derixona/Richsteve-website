# Richsteve Academy (RCCU) — redesign project overview

## Evidence and use of this handoff

This handoff describes the current repository working tree, inspected on 27 October 2026. Application source is the sole authority. Existing local changes are included as they currently stand; Git HEAD and earlier audit prose are not substituted for that source. No application, database migration, provider call, email or payment was executed during this review. Runtime availability and live content were not verified.

- **EXISTING:** confirmed executable routes, template markup, client logic or server business logic.
- **PARTIAL:** an implemented shell, an API without a matching interface, or a verified source mismatch.
- **PROPOSED:** a design enhancement or future capability. It must not be represented as already available.

There are **45 existing page URLs**, **35 distinct page-content templates**, **2 shared layouts** and **1 shared form partial**, for **38 HTML template files**. Page URLs include deliberately shared views and placeholder pages; they exclude API endpoints, assets, anchors, dialogs and print fragments. Breakdown: 5 public/authentication, 18 Admin, 9 Admin Staff, 3 Teacher, 6 Student and 4 Parent. PAGE_INVENTORY.md is the definitive enumeration and route catalogue.

## EXISTING — school identity and branding

The source uses Richsteve Academy, RCCU, and Richsteve Academy Nursery/Primary Comprehensive College. Shared metadata expands the identity to Richsteve Academy Nur/Pri & Comprehensive College, Utonkon. Location text identifies Ado L.G.A., Benue State. The public programme presentation includes Nursery, Primary and Comprehensive College. Operational registration and promotion use only Primary 1–6, JSS 1–3 and SS 1–3; do not fabricate nursery class records to reconcile the marketing language.

Primary navy is **#002045**, primary gold is **#FED65B**. Preserve both. The existing school mark is `frontend/static/assets/img/Rcculogo.png`; do not redraw, recolor or crop it to fit a new layout. Existing typography uses Montserrat headings and Inter body text with system fallbacks. Public photos, proprietor portrait, timetable images and reference screenshots exist in the repository; this archive contains no photographs, personal records or image binaries. Refer to paths and use neutral fictional imagery in review mockups.

Sources: `frontend/templates/layout.html`, `frontend/templates/public/home.html`, `frontend/static/assets/css/global.css`, `backend/models/academic.go`.

## EXISTING — architecture and technology

| Layer | Confirmed implementation | Design implication |
|---|---|---|
| HTTP application | Go module `school-backend`; `backend/go.mod` declares Go 1.27.3; Gorilla mux route table in `backend/main.go` | Multi-page application; preserve real URLs and server access guards |
| Rendering | Go `html/template`; PageHandler loads content into public/dashboard layouts; template cache with debug bypass | Shared components should map cleanly to layouts and partials |
| Browser behavior | Plain JavaScript, fetch, inline page scripts and shared utilities | No evidence of React/Vue/Next app; do not assume SPA navigation or client-side persistence |
| Styling | Six first-party CSS files, CSS variables, responsive grids, print stylesheet | Extend a coherent token/component system rather than treating pages as unrelated |
| Data | PostgreSQL through database/sql and pgx; embedded SQL migrations 001–024 | Schema determines available dimensions and relationships |
| Identity | bcrypt password hashes; signed JWT plus revocable database session; cookie and bearer support | Session expiration/forbidden states must be designed without exposing token data |
| Payments | Paystack initialize/verify/webhook; server-calculated amount; separate school approval | Checkout success and settled school balance are different states |
| Email | Brevo or SMTP provider code; individual send API; transactional notifications | Show partial delivery truthfully; no invented inbox or messaging system |
| SMS | Consent-based, optional Brevo-backed SMS with database outbox/worker | Infrastructure exists; no SMS delivery-management portal |
| Uploads | Validated avatars, local or Cloudinary storage, authenticated serving route | Keep identity images private and use neutral missing-avatar states |
| Decorative animation | Bundled Three.js login character and SVG footer drawing animation | Authentication must remain usable with reduced motion or failed WebGL |

Configuration behavior was read in source; configuration secret files were not copied or included. Integration presence does not establish that a provider is configured in a live deployment.

## EXISTING — five-role permission model

Role is determined at login; navigation is presentation, while middleware and handler ownership checks enforce access. Canonical roles are `admin`, `staff`, `teacher`, `student`, `parent`; legacy `admin_staff`/`admin staff` aliases normalize to staff.

| Capability | Admin | Admin Staff | Teacher | Student | Parent |
|---|---|---|---|---|---|
| Own role dashboard | Yes | Yes | Yes | Yes | Yes |
| Review pending applications | Yes | Yes | No | No | No |
| Create teacher/parent accounts | Yes | API allows both; UI adds parents | No | No | No |
| Active student directory | Page + API | API only | No general directory | Own record | Linked child records |
| Manage teaching assignments | Yes | Read API only | Own read API | No | No |
| Write subject marks | No | No | Assigned class/subject only | No | No |
| Review/remark/compile/publish results | Yes | Yes | No | No | No |
| Delete result | API only, audited | No | No | No | No |
| View published family results | Office review workspace | Office review workspace | Own assigned score workspace | Own only | Linked children only |
| Teacher attendance marking | Yes | API allowed, no marking page | Own API only | No | No |
| Teacher attendance history | All staff records | All staff records | Own dates on dashboard, no history endpoint | No | No |
| Classes / progression / archives | Yes | Yes | Assignment-derived classes only | No progression workspace | No progression workspace |
| Sessions, terms, admission window | Manage | Read session API only | Current/lookup context | Current/lookup context | Current/lookup context |
| Fee structures | Manage | Read API only | No | Own due fees | First-child balance summary |
| Initialize checkout | No | No | No | Own configured fee | No |
| Payment list | All | All via API | No | Own | Linked children via API |
| Payment detail | All | No detail route | No | Own | Linked children |
| Verify payment | Yes | Yes | No | Own reference | No |
| Approve/reject payment | Yes | No | No | No | No |
| Student removal / teacher or parent deletion | Yes | No | No | No | No |
| Visitor feedback review | Yes | No | No | No | No |
| Send email | Page + API | API only | No | No | No |
| Change password/photo | Configured account | Configured account; numeric-ID staff gap | Own | Own | During shared setup; APIs exist |

Sources: `backend/main.go`, `backend/middleware/auth.go`, `backend/handlers/authz.go`, `backend/handlers/teacher_assignments.go`, `backend/handlers/payment.go`, `backend/handlers/admin_settings.go`. Teachers do not gain general student-record access merely by having numeric IDs that match students. Parent relationships are checked through `parent_children`.

## EXISTING — end-to-end platform workflows

### Admissions and accounts

Admin activates an academic session and opens its independent registration window. Public application on home or /register creates a pending student and registration number. Admin/Staff reviews the queue. Approval generates and emails one-time credentials before committing activation; email failure leaves the application pending. Rejection deletes the pending application only. On first login a setup modal prompts password change and, for approved applicants without a photo, avatar upload. It can be skipped temporarily; it is not a backend lock on all other workflows.

Teacher accounts receive generated credentials by email. Parent accounts are created with an office-entered temporary password and an initial child registration reference. An existing parent email links the child instead of creating a second account or overwriting the existing password. Only office roles manage these links.

### Teaching and publication

Admin assigns existing class/subject combinations to teachers. Teacher selects academic context and an authorized class/subject, then saves row or batch scores. CA is 0–30, exam is 0–70, total out of 100. Grades: A ≥75, B ≥65, C ≥55, D ≥40, E below 40. Remarks are Excellent, Very Good, Good, Pass and Fail. Admin/Staff reviews all expected subjects for all active class students, writes a term remark, checks completion and publishes. Publication checks completion again and saves calculated positions/averages with the results. Published score editing is locked; remark editing remains possible. Student and parent read endpoints return published results only. There is no supported unpublish workflow.

### Finance

Admin creates a fee for a class/session/term/type. Student reads current due and approved paid amounts. Checkout is priced by the server, not a browser amount input. Paystack verification/webhook confirms transaction status, then Admin independently approves/rejects it. Only gateway `success` plus approval `approved` counts as paid. Verified but pending payments prevent another checkout for the same fee. Current school surcharge is zero. Rejection is not a refund operation. Email/SMS notification infrastructure is separate from an in-app receipt or notification centre.

### Student lifecycle

Active students progress along Primary 1 → … → Primary 6 → JSS 1 → JSS 2 → JSS 3 → SS 1 → SS 2 → SS 3. UI previews graduation for SS 3. Transfer, withdrawal, relocation and other departures are distinct from graduation. Archived students retain history and published results. Main Admin removal soft-deactivates a student; do not draw a destructive-delete student workflow that promises to erase payment/result records.

## PARTIAL — platform boundaries Figma must preserve

- News/notice-board UI is static empty copy; no news/events CMS or public article routes.
- Timetable is a shared image, not personalized structured schedule data.
- My Children reuses the parent dashboard; fee summary is for its first linked child.
- No parent checkout, student attendance, assignments/homework, chat, push inbox or public password recovery.
- Staff has several API capabilities without page counterparts. Do not equate APIs with navigable screens.
- Student payment history expects fee/reference fields its list query does not populate.
- Numeric-ID staff created through teacher registration has an account-settings mismatch.
- Teacher score grid defaults missing values to zero and coerces blank input to zero, although backend payloads require score presence. A redesign should preserve explicit missing-versus-zero semantics rather than visually certify untouched entries.
- Email composer copy says prepare-only while client logic sends; current source behavior takes precedence over stale copy.

The detailed gap register in PAGE_INVENTORY.md is canonical. Do not expand the build scope based on attractive hypothetical features.

## PROPOSED — redesign objectives and delivery structure

Create a premium educational platform with a warm public identity and efficient role-specific workspaces. Preserve navy/gold, clear typography, moderate density, calm surfaces and usable data visualization. Prioritize operational tasks over decorative dashboards. Improve feedback around admission decisions, unsaved marks, publication completeness and financial approval.

In Figma organize pages as: Foundations; Shared Components; Public; Authentication; Admin; Admin Staff; Teacher; Student; Parent; Responsive and States. Reuse shared templates as component instances with role-specific navigation and route annotations. Label every frame EXISTING, PARTIAL or PROPOSED. Show desktop, tablet and mobile variants; include empty, unavailable, loading, error, success, permission-denied and long-content cases. Use clearly fictional identities and amounts without copying repository fixture records.

Read DESIGN_SYSTEM.md before composing screens, PAGE_INVENTORY.md for coverage, and the relevant portal document for detailed controls and workflows. AUTHENTICATION.md is canonical for login/setup behavior; PUBLIC_WEBSITE.md is canonical for the application form. No document authorizes implementation of new backend capabilities.
