# Public website

**Evidence labels:** EXISTING means confirmed in the current working-tree source; PARTIAL means a visible shell, API-only capability or observed mismatch; PROPOSED means design guidance, not implemented functionality. This is a static source review, not a live-service test. Use fictional data only in Figma. Source paths are repository-relative.

Each page specification inherits its shared shell and authorization rules below. Where no page-specific form, table, filter or modal is listed, none was found; global navigation and setup/confirmation dialogs are documented separately.

## Scope and permissions

Public visitors can access five page URLs: /, /gallery, /register, /feedback and /login. Login is specified fully in AUTHENTICATION.md; the other four pages are below. About, Academics, Admissions and Contact are home sections, not separate pages. Public contact details are present in source but deliberately not reproduced here. The contact section has phone/email links and location/map; no contact-message endpoint. Public content is template-authored, not CMS-managed.

## EXISTING — navigation and shared behavior

Home → /; About → /#about; Academics → /#academics; Admissions → /#admissions; Gallery → /gallery; Contact → /#contact; Login → /login; Apply Now → /#apply. Feedback is a home CTA. Login and standalone registration use their own layout.

## Richsteve Academy Nursery/Primary Comprehensive College

**EXISTING — page and purpose.** Public landing page for Richsteve Academy Nursery/Primary Comprehensive College, Utonkon, Ado L.G.A., Benue State. Introduces the school and accepts the same student application as /register.

**Page URLs / authorized role:** `GET /` — public.

**Source:** `frontend/templates/public/home.html`; `PageHandler.Home` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Hero with school name, Apply Now and Learn More; live student/teacher/parent statistics; four benefits (Quality Education, Experienced Teachers, Safe Environment, Holistic Development); about section; proprietor welcome; Nursery, Primary and Comprehensive College programme cards; admission steps and requirements; parent/student login links; feedback CTA; school location/map; shared contact footer. Home anchors are #apply, #about, #academics, #admissions and #contact. The embedded application is fully functional and shares its partial and JavaScript with /register.

**EXISTING — form controls.** `full_name` (input, text, required); `email` (input, email, required); `phone_number` (input, tel); `class` (select, required); `gender` (select); `date_of_birth` (input, date); `avatar` (input, file, accept=image/jpeg,image/png,image/gif); `sms_consent` (input, checkbox)

**EXISTING — labels and table columns.** Labels: Full name; Email address; Phone number; Class; Gender; Date of birth; Passport photograph (optional); Send me SMS updates about this application. No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Remove photo; Submit registration (label may vary by form context). Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Registration has open, closed and unavailable states. A missing class list or failed availability query is unavailable, not closed. Statistics fall back to zero if their query fails; this is not reliable evidence that the school has no people. Application success displays the assigned registration number and pending-review instructions.

**Related backend routes.** GET /; POST /register; GET /register; GET /gallery; GET /feedback; GET /login.

**PARTIAL — limits and mismatches.** Nursery is public programme content but the official operational class list contains Primary 1–6, JSS 1–3 and SS 1–3 only. Decorative student character slots are empty. There are no routed public news, events, newsletter or contact-submission pages.

**PROPOSED — responsive requirements and UI/UX improvements.** Use a clear editorial hierarchy, balanced hero/application layout and restrained educational illustration. Stack hero text, form and statistics on phones. Keep the application available without requiring exploration of the marketing content; distinguish unavailable metrics from zero in a proposed state. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## School Gallery

**EXISTING — page and purpose.** Public school gallery using a fixed set of source asset references.

**Page URLs / authorized role:** `GET /gallery` — public.

**Source:** `frontend/templates/public/gallery.html`; `PageHandler.Gallery` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Banner and five visible image tiles: Practical Session, Lab Work, Classroom Learning, Group Study and Campus Life. The Learning Resources tile is commented out and is not visible. Shared public header/footer and hamburger navigation.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** No data request, search, filter, upload, lightbox or empty-state controller. Images use alt text and overlays. Image loading failures have no dedicated gallery recovery UI.

**Related backend routes.** GET /gallery.

**PARTIAL — limits and mismatches.** No gallery CMS or categorization backend. Do not interpret CSS gallery classes as an upload workflow.

**PROPOSED — responsive requirements and UI/UX improvements.** Use a responsive grid with consistent image aspect ratios and readable captions. A keyboard-accessible lightbox and image error placeholder are proposed enhancements. Reference asset paths only; do not copy pupil photographs into the handoff. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Register

**EXISTING — page and purpose.** Standalone public student application, sharing registration fields with the home hero.

**Page URLs / authorized role:** `GET /register` — public.

**Source:** `frontend/templates/public/register.html`; `PageHandler.RegisterPage` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Full name, email and official class are required; phone, gender (male/female), date of birth, passport photo and SMS consent are optional. No applicant password or session selector. Photo preview/removal; submit to create a pending student and display a registration number. Links back to home and login.

**EXISTING — form controls.** `full_name` (input, text, required); `email` (input, email, required); `phone_number` (input, tel); `class` (select, required); `gender` (select); `date_of_birth` (input, date); `avatar` (input, file, accept=image/jpeg,image/png,image/gif); `sms_consent` (input, checkbox)

**EXISTING — labels and table columns.** Labels: Full name; Email address; Phone number; Class; Gender; Date of birth; Passport photograph (optional); Send me SMS updates about this application. No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Student Registration; Remove photo; Submit registration (label may vary by form context). Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Backend validates email, official class, gender and past birth date; duplicate email returns conflict. Client checks JPEG/PNG/GIF and 5 MB photo size. Intake is checked again on submission. Closed, between-session and temporarily unavailable copy must remain distinct. Submit disables during request; success prevents repeat submission. Approval can fail if credential email cannot be sent; pending application remains reviewable.

**Related backend routes.** GET /register; POST /register; office POST /registration/{id}/approve and /registration/{id}/reject.

**PARTIAL — limits and mismatches.** No application-status tracking page, interview booking, document bundle or online admission fee. Photo is optional during application; approved students without a photo are prompted during setup. A rejected pending row is deleted by the review endpoint; there is no applicant rejection-history portal.

**PROPOSED — responsive requirements and UI/UX improvements.** Group personal details and optional photo/consent; explain review and email delivery before submission. On mobile use one column, persistent labels and a clear success panel with a copyable reference as a proposed convenience. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Share Your Feedback

**EXISTING — page and purpose.** Anonymous or identified visitor feedback, visible to the main Admin only.

**Page URLs / authorized role:** `GET /feedback` — public.

**Source:** `frontend/templates/public/feedback.html`; `PageHandler.FeedbackForm` in `backend/handlers/feedback.go`.

**EXISTING — sections, interactions, actions and dialogs.** Optional name/email, category selector, optional rating 1–5 with No rating, required feedback message, submit and thank-you state. Categories: Suggestion, Complaint, Website Issue, School Service, Compliment, General Feedback, Other. Hidden website honeypot and form-start timestamp are anti-abuse controls, not design fields.

**EXISTING — form controls.** `website` (input, text); `name` (input, text, maxlength=120); `email` (input, email, maxlength=254); `category` (select); `rating` (input, radio); `rating` (input, radio); `rating` (input, radio); `rating` (input, radio); `rating` (input, radio); `rating` (input, radio); `message` (textarea, maxlength=4000)

**EXISTING — labels and table columns.** Labels: Website (leave this empty); Your Name (optional); Your Email (optional); Feedback Type; No rating; 1; 2; 3; 4; 5; Your Feedback (required). No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Source button labels: Give Feedback. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Name max 120, email max 254, message 5–4000 characters; message required and server validates length/category/rating/email. Inline client messages, submitting state, success replaces form. Server also supports ordinary form submission/redirect notices, rate limiting and bot checks.

**Related backend routes.** GET /feedback; POST /feedback.

**PARTIAL — limits and mismatches.** No public comment feed, feedback lookup or public reply thread. No evidence of attachment uploads.

**PROPOSED — responsive requirements and UI/UX improvements.** Preserve anonymous submission and explain who sees the message. Stack field pairs on mobile; give rating choices large targets and textual labels. Keep errors near fields and focus the submission summary. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## EXISTING — admissions information architecture and content discipline

The public header’s Apply Now returns to /#apply even from gallery/feedback; /register remains the standalone equivalent linked from login and admissions content. Keep both entries pointed at the same underlying registration fields and backend workflow. About, Academics, Admissions and Contact are anchor sections, not separate routed page designs. Footer contains school identity, location, phone/email links and decorative artwork. Contact data exists in source but is omitted from this portable handoff to avoid sharing personal contact values.

The public gallery is fixed template content. No image management, news publication, events administration, newsletter subscription, enquiry-ticket tracking, online tour booking, application tracking or tuition calculator route was found. Existing CSS selectors for old/news sections and unused image assets are not proof of live features.

Feedback message must contain 5–4000 characters, not merely be nonempty. Optional identification/rating must stay optional; the school office’s review notes are never public. Server feedback throttling and honeypot may reject a submission, so design a retryable message without exposing anti-spam implementation fields.

## PROPOSED — public responsive and state frames

Provide desktop and phone frames for home with registration open, intentionally closed, between sessions and unavailable; application validation, uploading, submitting and submitted; feedback default/error/success; gallery default and missing-image fallback. Preserve the long school name without horizontal clipping at 320 px. Keep Apply/Login visible in mobile navigation. Reduce motion in hero/footer and ensure captions/contact links are usable without hover. Do not copy enrolled pupil photos or private uploads into Figma fixtures.


## PARTIAL — optional application photo persistence

The registration handler treats the photograph as optional and can continue registration when photo validation/storage fails; the client checks extension and size before submitting, but that does not guarantee server storage success. Do not show “photo saved” solely because the application was accepted. The later approved-student setup prompt requests the still-missing photo. Source: `StudentRegistrationHandler.saveRegistrationAvatar` in `backend/handlers/registration.go` and `frontend/static/js/register.js`.
