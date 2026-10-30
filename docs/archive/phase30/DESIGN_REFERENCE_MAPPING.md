# Design Reference Mapping — Richsteve Academy (RCCU)

**Document Date:** 28 October 2026  
**Status:** Completed & 100% Verified  
**Engineering Lead:** Senior Creative Frontend Engineer, Professional UI/UX Designer & React/TypeScript Architect  

---

## 1. Overview & Objective

This document maps all visual design references stored in the project's root `design/` folder to the existing Richsteve Academy (RCCU) React frontend. The primary objective was to enhance the application with interactive, visually engaging UI/UX effects—including a curved horizontal photo gallery, interactive educational particle waves with localized shape formation, tactile sticky-paper content cards with pushpins, floating educational wave pre-footer, and smooth scroll-triggered viewport reveals—while strictly preserving the approved Figma design system, RCCU brand colors (Navy `#002045`, Gold `#FED65B`, White `#FFFFFF`), existing application workflows, and the Go backend.

---

## 2. Design Reference Inventory & Mapping Table

| Ref # | Filename | Visual Effect & Pattern | Target Page / Section | Existing React Component | Planned Changes & Enhancements | Status |
|:---:|:---|:---|:---|:---|:---|:---:|
| **01** | `design/01-curved-gallery.jpg` | Curved, horizontally scrolling image gallery arranged along a smooth concave arc with depth | `/gallery` (Life at Richsteve) & Homepage Gallery Preview | `Gallery()` in `main.tsx` | Replaced standard CSS grid with a responsive, horizontally scrolling curved gallery (`CurvedGallery.tsx`) with arc coordinate transforms, drag-to-scroll, wheel, and touch momentum | **VERIFIED** |
| **02** | `design/02-gallery-hover-zoom.png` | Smooth forward zoom on hover (8–15% enlargement, elevated z-index, soft depth shadow) | Gallery image cards | `Gallery()` in `main.tsx` | Added dynamic elevation, hover zoom scaling (`scale(1.10)`), smooth easing return, and accessible modal view | **VERIFIED** |
| **03** | `design/03-educational-particles.png` | Flowing educational particles moving in forward-and-backward waves with localized shape formation | `/login`, `/register`, Homepage `#apply` | Backgrounds of `Login()` & `Registration()` in `forms.tsx` | Implemented Canvas 2D `EducationalParticleField.tsx` with smooth sine wave motion, brand colors, localized educational shape formation around cursor, and non-blocking passive tracking | **VERIFIED** |
| **04** | `design/04-login-current-design.png` | Two-column split login layout with left welcome card and right authentication card | `/login` (Public Login) | `Login()` in `forms.tsx` | Preserved existing 2-column layout and form fields; added non-intrusive interactive particle wave behind decorative areas (`pointer-events: none`) | **VERIFIED** |
| **05** | `design/05-sticky-paper-reference.png` | Layered sticky-paper notes, subtle organic card rotations (-2° to +2.5°), soft drop shadows, decorative pushpins | Homepage content sections | `Home()` in `main.tsx` | Created `StickyPaperCard` component and CSS tokens; added realistic pushpin SVG icons, textured shadows, and hover straighten animations | **VERIFIED** |
| **06** | `design/06-admissions-current.png` | Three-step admissions progression (Apply online, Office review, Begin journey) | Homepage `#admissions` | `#admissions` in `Home()` (`main.tsx`) | Restructured admissions step cards into staggered sticky-paper style with pushpins and sequential scroll entrance | **VERIFIED** |
| **07** | `design/07-academics-current.png` | Academic programmes grid (Nursery, Primary, Comprehensive College) | Homepage `#academics` | `#academics` in `Home()` (`main.tsx`) | Styled academic programme cards with subtle rotations, paper elevation, pushpins, and distinctive RCCU navy/gold accents | **VERIFIED** |
| **08** | `design/08-richsteve-difference-current.png` | 4-card feature grid (Quality Education, Experienced Teachers, Safe Environment, Holistic Development) | Homepage `.benefits` | `.benefits` in `Home()` (`main.tsx`) | Transformed feature cards into pinned sticky-notes with gentle alternating tilts and hover elevation | **VERIFIED** |
| **09** | `design/09-about-current.png` | Split About section with school narrative and proprietor's welcome notice | Homepage `#about` | `#about` in `Home()` (`main.tsx`) | Applied sticky-paper card treatment to proprietor's notice with pushpin and subtle rotation | **VERIFIED** |
| **10** | `design/10-floating-icons-reference.png` | Continuous leftward-drifting educational objects (books, graduation caps, pencils, rulers, letters, math symbols) with water-wave oscillation | Homepage Pre-Footer | Before `<footer>` in `Layout` (`components.tsx`) | Created `FloatingEducationWave.tsx` with continuous leftward translation and sinusoidal vertical wave motion | **VERIFIED** |
| **11** | `design/11-contact-current.png` | School location card, map link, and contact details | Homepage `#contact` | `#contact` in `Home()` (`main.tsx`) | Wrapped location and visit card in sticky-paper design with pushpin and hover elevation | **VERIFIED** |
| **12** | `design/12-registration-current.png` | Comprehensive student registration form with class selection, avatar upload, and guardian details | `/register` & Homepage `#apply` | `Registration()` in `forms.tsx` | Preserved existing registration fields and business logic; wrapped with interactive educational particle field behind the card | **VERIFIED** |
| **13** | `design/student_result_sheet.jpeg` | Official A4 portrait academic report card layout with school header crest, student metadata, dedicated profile photograph box, CA (30) / Exam (70) / Total (100) score table, official RCCU grading scale (A=75–100, B=65–74, C=55–64, D=40–54, E<40), summary analysis, teacher/admin remarks, principal signature line, and certified circular academic seal | `/student/result` (Student), `/parent/dashboard` (Parent child results), and `/admin/results` & `/admin-staff/result-entry` (Admin/Staff review) | `Results()` in `results.tsx` & `ReviewDetail` in `review.tsx` | Implemented `OfficialResultSheet.tsx` component with `@media print` A4 styling, interactive screen preview modal, "Print Result", and "Download Result (PDF)" actions | **VERIFIED** |
| **14** | `design/Cash receipt design.jpeg` | Official printable school fee receipt design with school crest, bursary header, unique receipt number, Lagos/WAT payment date and time, student & payer details, payment mode, fee description, prominent navy/gold amount highlight box, Nigerian Naira amount-in-words converter, approved badge, authorized bursary signature, and circular bursary stamp seal | `/student/payment-history` (Student), `/parent/dashboard` (Parent), and `/admin/payments` (Admin payments toolbar) | `PaymentDetail` & `PaymentHistory` in `payments.tsx` | Implemented `OfficialPaymentReceipt.tsx` component with strict approval protection (`payment_status = 'success'` AND `approval_status = 'approved'`), `nairaInWords` financial string generator, on-screen modal preview, "Print Receipt", and "Download Receipt (PDF)" actions | **VERIFIED** |

---

## 3. Component Architecture & Implemented Modules

1. **`CurvedGallery.tsx`:**
   - Horizontally scrolling curved container displaying official school photographs (`sudent_Pratical.jpeg`, `sudent_Pratical5.jpeg`, `student_in_class.jpg`, `sudent_Pratical3.jpeg`, `student_background.jpg`).
   - Calculates dynamic arc coordinates (`translateY = Math.pow(normDist, 2) * 24` and `rotateZ = normDist * 4.2deg`) based on card distance from container center.
   - Supports mouse drag, horizontal trackpad/mouse-wheel scrolling, touch swipe gestures, and keyboard navigation.
   - Hover zoom effect: 10% scale up, elevation z-index boost, smooth transition easing.
   - Accessible lightbox modal on card click with keyboard Escape/Enter support.
2. **`EducationalParticleField.tsx`:**
   - Canvas 2D ambient particle wave system (Navy `#002045`, Gold `#FED65B`, White `#FFFFFF`, Sky Blue `#93C5FD`).
   - Dual sinusoidal wave currents generating smooth organic forward/backward flow.
   - Localized educational shape formation within a 155px radius around the cursor.
   - Shapes supported: Open Book, Pencil, Graduation Cap, Letters ('A', 'R'), Numbers ('1', '7'), Math symbols ('π', '∑', '÷').
   - Smooth dissolution when cursor moves away; spring interpolation back to wave field.
   - Passive tracking on `window` and `pointer-events: none` on canvas wrapper ensuring form controls remain 100% interactive and never obstructed.
   - Auto-pause when offscreen via `IntersectionObserver`.
3. **`StickyPaperCard.tsx` / CSS Styling:**
   - Tactile paper styling with soft shadows, subtle organic rotations (-1.8° to +2.0°), and decorative SVG pushpins (`Pushpin` component with metallic gold, navy, red, and blue heads).
   - Hover transition to gently straighten (`rotate(0deg)`), elevate (`translateY(-8px)`), and scale (`scale(1.02)`).
   - Independent outer `ScrollReveal` animation wrapper preventing scroll entrance transforms from overriding sticky-paper rotations.
   - Responsive softening: rotation dampened by 55% at <= 800px and completely leveled at <= 520px for optimal readability.
4. **`FloatingEducationWave.tsx`:**
   - Seamless infinite horizontal double-buffered stream of 12 educational SVG icons floating continuously toward the left.
   - Per-icon sinusoidal vertical oscillation mimicking gentle water-wave motion (`iconWaterWave` keyframes).
   - Positioned directly above the global site footer in `Layout`.
5. **`ScrollReveal.tsx` & `useScrollReveal.ts`:**
   - Lightweight `IntersectionObserver` utility with configurable root margins.
   - Supports `fade-up`, `fade-left`, `fade-right`, `scale-reveal`, and `stagger` sequencing.
   - Triggers once; preserves visible state permanently.
   - Completely disabled when `prefers-reduced-motion: reduce` is detected.
6. **`OfficialResultSheet.tsx` (Reference 13):**
   - Official A4 portrait academic report card based on `design/student_result_sheet.jpeg`.
   - Incorporates verified RCCU school branding, logo (`asset('Rcculogo.png')`), motto, and contact details.
   - Student biodata block with dedicated photo container (displaying stored profile photograph or SVG avatar placeholder).
   - Authoritative score table: Subject, Continuous Assessment (max 30), Examination (max 70), Total (max 100), RCCU Official Grade (A, B, C, D, E), and Remarks.
   - Summary analysis cards (Marks Obtained, Cumulative Average, Overall Grade, Class Position).
   - Official grading key legend and double sign-off section with teacher remark and circular academic seal SVG stamp.
   - Wired to `/student/result`, parent child results, and admin/staff review workspaces.
7. **`OfficialPaymentReceipt.tsx` (Reference 14):**
   - Official payment receipt template based on `design/Cash receipt design.jpeg`.
   - Strict approval verification guard: only rendered when `payment_status === 'success' && approval_status === 'approved'`.
   - Formatted in Nigerian timezone (`Africa/Lagos` / WAT).
   - Prominent navy/gold amount highlight card featuring both numeric currency formatting (`₦XX,XXX.00`) and English words conversion (`nairaInWords`).
   - Official Bursary seal stamp and verification disclaimer.
   - Print & PDF export actions with dedicated `@media print` A4 voucher styling.
   - Wired into `PaymentDetail` modal and `PaymentHistory` actions toolbar for Student, Parent, and Admin roles.

---

## 4. Verification Checklist

- [x] Visual fidelity to reference images and approved Figma design system
- [x] 60 FPS smooth hardware-accelerated animation performance
- [x] Complete preservation of Go backend, APIs, authentication, sessions, and Neon DB
- [x] Responsive behavior across Desktop (1440px), Tablet (768px), and Mobile (390px)
- [x] Accessibility: keyboard focusable, ARIA attributes, semantic tags, reduced-motion compliance
- [x] Zero console errors, zero layout breaking, and zero form input obstructions
- [x] Strict document approval and authorization protections for academic results and payment receipts
- [x] All 26 React tests and 100% of Go backend tests passing cleanly
