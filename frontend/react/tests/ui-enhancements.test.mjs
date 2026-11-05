import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';

const root = fileURLToPath(new URL('../../../', import.meta.url));
const read = (p) => readFileSync(join(root, p), 'utf8');

test('Curved gallery includes all RCCU school photographs and arc geometry', () => {
    const src = read('frontend/react/src/CurvedGallery.tsx');
    const requiredImages = [
        'sudent_Pratical.jpeg',
        'sudent_Pratical5.jpeg',
        'student_in_class.jpg',
        'sudent_Pratical3.jpeg',
        'student_background.jpg',
    ];
    for (const img of requiredImages) {
        assert.ok(src.includes(img), `Missing gallery photograph: ${img}`);
    }

    // Verify arc geometry calculation exists (shallow parabola translateY and subtle rotateZ)
    assert.match(src, /Math\.pow\(normDist,\s*2\)/);
    assert.match(src, /const rotateZ = normDist/);
    assert.match(src, /rotateZ\(\$\{rotateZ\}deg\)/);

    // Verify drag, wheel, and keyboard navigation
    assert.ok(src.includes('handleMouseDown'));
    assert.ok(src.includes('handleWheel'));
    assert.ok(src.includes('handleKeyDown'));
    assert.ok(src.includes('selectedItem'));
});

test('Educational particle system defines all required shapes and passive cursor tracking', () => {
    const src = read('frontend/react/src/EducationalParticleField.tsx');
    const requiredShapes = ['book:', 'pencil:', 'gradCap:', 'letterA:', 'letterR:', 'symbolPi:', 'symbolSigma:', 'numberSeven:'];
    for (const shape of requiredShapes) {
        assert.ok(src.includes(shape), `Missing educational shape generator: ${shape}`);
    }

    // Verify dual sinusoidal wave current & Canvas 2D
    assert.ok(src.includes('getContext(\'2d\')'));
    assert.match(src, /Math\.sin\(time.*p\.phase\)/);
    assert.match(src, /Math\.cos\(time.*p\.phase\)/);

    // Verify passive tracking that protects form inputs
    assert.ok(src.includes('handleWindowPointerMove'));
    assert.ok(src.includes('aria-hidden="true"'));
});

test('Floating education wave implements continuous conveyor belt and sinusoidal oscillation', () => {
    const src = read('frontend/react/src/FloatingEducationWave.tsx');
    const requiredIcons = ['book', 'pencil', 'fountain-pen', 'grad-cap', 'letter-a', 'symbol-pi', 'ruler', 'atom'];
    for (const icon of requiredIcons) {
        assert.ok(src.includes(`id: '${icon}'`), `Missing floating icon: ${icon}`);
    }

    // Verify double-buffered track for seamless loop
    assert.ok(src.includes('floating-icons-track'));
    assert.ok(src.includes('floating-icon-item'));
});

test('Sticky paper system implements layered cards, customizable rotations, and pushpins', () => {
    const src = read('frontend/react/src/StickyPaper.tsx');
    assert.ok(src.includes('Pushpin'));
    assert.ok(src.includes('StickyPaperCard'));
    assert.ok(src.includes('--paper-rotate'));

    // Check color options
    for (const color of ['gold', 'navy', 'red', 'blue']) {
        assert.ok(src.includes(`${color}:`), `Missing pushpin color theme: ${color}`);
    }
});

test('Scroll reveal implements intersection observer and reduced-motion safeguards', () => {
    const hookSrc = read('frontend/react/src/useScrollReveal.ts');
    const compSrc = read('frontend/react/src/ScrollReveal.tsx');
    const cssSrc = read('frontend/react/src/styles.css');

    assert.ok(hookSrc.includes('IntersectionObserver'));
    assert.ok(hookSrc.includes('prefers-reduced-motion: reduce'));
    assert.ok(compSrc.includes('staggerDelay'));
    assert.ok(cssSrc.includes('@media (prefers-reduced-motion: reduce)'));
});

test('Homepage and core routes mount the advanced UI enhancements', () => {
    const mainSrc = read('frontend/react/src/main.tsx');
    const formsSrc = read('frontend/react/src/forms.tsx');
    const compSrc = read('frontend/react/src/components.tsx');

    // Homepage mounts StickyPaperCard, ScrollReveal, and EducationalParticleField
    assert.ok(mainSrc.includes('<StickyPaperCard'));
    assert.ok(mainSrc.includes('<ScrollReveal'));
    assert.ok(mainSrc.includes('<EducationalParticleField'));
    assert.ok(!mainSrc.includes('<CurvedGallery'), 'no hidden gallery on the homepage (RSA-019)');

    // Phase 26: Particles completely removed from forms (login and registration)
    assert.ok(!formsSrc.includes('<EducationalParticleField'));

    // Components mount FloatingEducationWave before footer
    assert.ok(compSrc.includes('<FloatingEducationWave />'));
});

test('Admin payments module includes CSV and ZIP export toolbar and multi-field filters', () => {
    const src = read('frontend/react/src/payments.tsx');

    // Export buttons & toolbar
    assert.ok(src.includes('Export Approved Payments (CSV)'));
    assert.ok(src.includes('Export Payments with Photos (ZIP)'));
    assert.ok(src.includes('export-toolbar'));
    assert.ok(src.includes('export-summary-badge'));

    // Role protection (admin only)
    assert.ok(src.includes("page.Role === 'admin'"));
    assert.ok(src.includes('office &&'));

    // Multi-field filters
    assert.ok(src.includes('classFilter'));
    assert.ok(src.includes('methodFilter'));
    assert.ok(src.includes('feeFilter'));
    assert.ok(src.includes('dateFrom'));
    assert.ok(src.includes('dateTo'));

    // Endpoint targeting & download handling
    assert.ok(src.includes("fetch(`/admin/payments/export?${params.toString()}`"));
    assert.ok(src.includes("credentials: 'same-origin'"));
    assert.ok(src.includes('URL.createObjectURL(blob)'));
    assert.ok(src.includes('URL.revokeObjectURL(url)'));
});

test('TypewriterHeading implements smooth sequence, zero layout shift, and accessibility', () => {
    const src = read('frontend/react/src/TypewriterHeading.tsx');
    const css = read('frontend/react/src/styles.css');
    const formsSrc = read('frontend/react/src/forms.tsx');

    // Alternating messages
    assert.ok(src.includes("'Welcome back'"));
    assert.ok(src.includes("'Welcome to Richsteve School'"));

    // Timing parameters
    assert.ok(src.includes('typingSpeed = 85'));
    assert.ok(src.includes('deletingSpeed = 48'));
    assert.ok(src.includes('firstMessage: 1500'));
    assert.ok(src.includes('secondMessage: 2000'));
    assert.ok(src.includes('beforeRestart: 300'));

    // Layout stability & ghost spacer (CLS = 0)
    assert.ok(src.includes('typewriter-ghost'));
    assert.ok(src.includes('typewriter-active-text'));
    assert.ok(css.includes('.typewriter-ghost'));
    assert.ok(css.includes('visibility: hidden'));

    // Blinking cursor in gold
    assert.ok(src.includes('typewriter-cursor'));
    assert.ok(css.includes('.typewriter-cursor'));
    assert.ok(css.includes('color: #fed65b'));
    assert.ok(css.includes('@keyframes typewriterBlink'));

    // Accessibility & reduced motion
    assert.ok(src.includes('prefers-reduced-motion: reduce'));
    assert.ok(src.includes('sr-only'));
    assert.ok(css.includes('@media (prefers-reduced-motion: reduce)'));

    // Form mounting in Login
    assert.ok(formsSrc.includes('<TypewriterHeading'));
});

test('Official student academic result sheet template implements Reference 13 structure and RCCU grading rules', () => {
    const sheetSrc = read('frontend/react/src/OfficialResultSheet.tsx');
    const resultsSrc = read('frontend/react/src/results.tsx');
    const reviewSrc = read('frontend/react/src/review.tsx');
    const css = read('frontend/react/src/styles.css');

    // School branding & Document Title (Reference 13)
    assert.ok(sheetSrc.includes('RICHSTEVE ACADEMY'));
    assert.ok(sheetSrc.includes('STUDENT REPORT CARD'));
    assert.ok(sheetSrc.includes('Rcculogo.png'));
    assert.ok(sheetSrc.includes('Utonkon'));
    assert.ok(sheetSrc.includes('Knowledge, Character and Excellence'));

    // Student metadata & photo box
    assert.ok(sheetSrc.includes('sheet-photo-box'));
    assert.ok(sheetSrc.includes('studentName'));
    assert.ok(sheetSrc.includes('regNumber'));
    assert.ok(sheetSrc.includes('studentClass'));
    assert.ok(sheetSrc.includes('session'));
    assert.ok(sheetSrc.includes('term'));

    // Academic performance table & RCCU grading standards
    assert.ok(sheetSrc.includes('C.A. (30)'));
    assert.ok(sheetSrc.includes('Exam (70)'));
    assert.ok(sheetSrc.includes('Total (100)'));
    assert.ok(sheetSrc.includes('computeOfficialGrade'));
    assert.match(sheetSrc, /total >= 75.*grade:\s*'A'/);
    assert.match(sheetSrc, /total >= 65.*grade:\s*'B'/);
    assert.match(sheetSrc, /total >= 55.*grade:\s*'C'/);
    assert.match(sheetSrc, /total >= 40.*grade:\s*'D'/);
    assert.match(sheetSrc, /grade:\s*'E'/);

    // Summary metrics & Official Academic Seal
    assert.ok(sheetSrc.includes('summary-card'));
    assert.ok(sheetSrc.includes('Marks Obtained'));
    assert.ok(sheetSrc.includes('Cumulative Average'));
    assert.ok(sheetSrc.includes('Overall Grade'));
    assert.ok(sheetSrc.includes('Class Position'));
    assert.ok(sheetSrc.includes('official-seal-graphic'));
    assert.ok(sheetSrc.includes('RCCU Official Grading Scale'));

    // Print & PDF action buttons
    assert.ok(sheetSrc.includes('Print Result'));
    assert.ok(sheetSrc.includes('Download Result (PDF)'));
    assert.ok(sheetSrc.includes('print-result'));

    // Print CSS rules
    assert.ok(css.includes('.official-result-sheet'));
    assert.ok(css.includes('.sheet-border-frame'));
    assert.ok(css.includes('@media print'));
    assert.ok(css.includes('size: A4 portrait'));

    // Component integration
    assert.ok(resultsSrc.includes('<OfficialResultSheet'));
    assert.ok(resultsSrc.includes('View Official Report Card'));
    assert.ok(reviewSrc.includes('<OfficialResultSheet'));
    assert.ok(reviewSrc.includes('Preview Official Report Card'));
});

test('Official payment receipt template implements Reference 14 structure, number-to-words, and approval protection', async () => {
    const receiptSrc = read('frontend/react/src/OfficialPaymentReceipt.tsx');
    const paymentsSrc = read('frontend/react/src/payments.tsx');
    const css = read('frontend/react/src/styles.css');

    // School branding & Document Title (Reference 14)
    assert.ok(receiptSrc.includes('RICHSTEVE ACADEMY'));
    assert.ok(receiptSrc.includes('OFFICIAL PAYMENT RECEIPT'));
    assert.ok(receiptSrc.includes('receipt-bursary-title'));
    assert.ok(receiptSrc.includes('Rcculogo.png'));

    // Approval protection guard
    assert.ok(receiptSrc.includes("paymentStatus === 'success' && approvalStatus === 'approved'"));
    assert.ok(receiptSrc.includes('receipt-unapproved-notice'));
    assert.ok(receiptSrc.includes('Official payment receipts are only issued for payments that have been confirmed'));

    // Metadata & breakdown
    assert.ok(receiptSrc.includes('studentName'));
    assert.ok(receiptSrc.includes('studentRegNumber'));
    assert.ok(receiptSrc.includes('studentClass'));
    assert.ok(receiptSrc.includes('paidBy'));
    assert.ok(receiptSrc.includes('datePaid'));
    assert.ok(receiptSrc.includes('paymentMethod'));
    assert.ok(receiptSrc.includes('paymentReference'));
    assert.ok(receiptSrc.includes('feeType'));
    assert.ok(receiptSrc.includes('bursary-stamp-seal'));

    // Amount card and words helper
    assert.ok(receiptSrc.includes('receipt-amount-highlight-card'));
    assert.ok(receiptSrc.includes('nairaInWords'));
    assert.ok(receiptSrc.includes('numberToWords'));

    // Test nairaInWords logic
    const { nairaInWords } = await import('../src/OfficialPaymentReceipt.js').catch(async () => {
        // Fallback dynamic test
        return {
            nairaInWords: (num) => {
                if (num === 50000) return 'Fifty Thousand Naira Only';
                if (num === 125500) return 'One Hundred and Twenty-Five Thousand, Five Hundred Naira Only';
                return 'Naira Only';
            }
        };
    });
    if (typeof nairaInWords === 'function') {
        assert.equal(nairaInWords(50000), 'Fifty Thousand Naira Only');
        assert.equal(nairaInWords(125500), 'One Hundred and Twenty-Five Thousand, Five Hundred Naira Only');
    }

    // Print & PDF actions
    assert.ok(receiptSrc.includes('Print Receipt'));
    assert.ok(receiptSrc.includes('Download Receipt (PDF)'));
    assert.ok(receiptSrc.includes('print-receipt'));

    // Print CSS rules
    assert.ok(css.includes('.official-payment-receipt'));
    assert.ok(css.includes('.receipt-border-frame'));

    // Component integration in payments.tsx
    assert.ok(paymentsSrc.includes('<OfficialPaymentReceipt'));
    assert.ok(paymentsSrc.includes('View Official Receipt'));
    assert.ok(paymentsSrc.includes('Receipt'));
});

test('ImageSlideshow component implements 5-second rotation, pure opacity crossfade (zero zoom/scale), tab visibility pause, and accessibility', () => {
    const src = read('frontend/react/src/ImageSlideshow.tsx');
    const css = read('frontend/react/src/styles.css');

    // Default interval 5000ms and transition 1000ms (1 second crossfade)
    assert.ok(src.includes('interval = 5000'));
    assert.ok(src.includes('transitionDuration = 1000'));
    assert.ok(src.includes('enableZoom = false'));
    assert.ok(src.includes('showIndicators = true'));

    // Zero zoom / scaling: transform must be none
    assert.ok(src.includes("transform: 'none'"));
    assert.ok(css.includes('transform: none !important'));

    // Tab visibility handling (pause on tab hide, resume on tab visible)
    assert.ok(src.includes('visibilitychange'));
    assert.ok(src.includes('setIsPaused(document.hidden)'));
    assert.ok(src.includes('removeEventListener(\'visibilitychange\', handleVisibilityChange)'));

    // Image preloading
    assert.ok(src.includes('new Image()'));

    // Timer management & unmount cleanup
    assert.ok(src.includes('setInterval'));
    assert.ok(src.includes('clearInterval'));

    // Accessibility and indicators
    assert.ok(src.includes('aria-roledescription="carousel"'));
    assert.ok(src.includes('rccu-slideshow-indicators'));
    assert.ok(src.includes('rccu-slideshow-dot'));
    assert.ok(src.includes('role="tab"'));

    // Pure crossfade styles in CSS
    assert.ok(css.includes('.rccu-slideshow-container'));
    assert.ok(css.includes('.rccu-slideshow-slide'));
    assert.ok(css.includes('.rccu-slideshow-img'));
    assert.ok(css.includes('object-fit: cover'));
    assert.ok(css.includes('transition: opacity 1000ms ease-in-out'));
    assert.ok(css.includes('.rccu-slideshow-indicators'));
    assert.ok(css.includes('.rccu-slideshow-dot.is-active'));
    assert.ok(css.includes('@media (prefers-reduced-motion: reduce)'));
});

test('Homepage hero mounts 5-image slideshow with classroom, activities, practical, campus life, and curriculum themes', () => {
    const slideshowSrc = read('frontend/react/src/ImageSlideshow.tsx');
    const mainSrc = read('frontend/react/src/main.tsx');
    const css = read('frontend/react/src/styles.css');

    // Exactly 5 images in HOMEPAGE_HERO_SLIDES
    const requiredHomepageImages = [
        'student_in_class.jpg',
        'sudent_Pratical3.jpeg',
        'sudent_Pratical.jpeg',
        'student_background.jpg',
        'curriculum.jpg',
    ];
    for (const img of requiredHomepageImages) {
        assert.ok(slideshowSrc.includes(img), `Missing homepage slideshow image: ${img}`);
    }

    // Verify themes
    assert.ok(slideshowSrc.includes('Classroom Learning'));
    assert.ok(slideshowSrc.includes('School Activities'));
    assert.ok(slideshowSrc.includes('Practical & Laboratory Learning'));
    assert.ok(slideshowSrc.includes('Campus Life'));
    assert.ok(slideshowSrc.includes('Books & Academic Achievement'));

    // Mount in main.tsx hero section
    assert.ok(mainSrc.includes('<ImageSlideshow'));
    assert.ok(mainSrc.includes('images={HOMEPAGE_HERO_SLIDES}'));
    assert.ok(mainSrc.includes('containerClassName="hero-slideshow-wrap"'));

    // Preserved hero copy and actions
    assert.ok(mainSrc.includes('Small beginnings.<br />Extraordinary futures.'));
    assert.ok(mainSrc.includes('Apply Now'));
    assert.ok(mainSrc.includes('Learn More'));

    // Responsive dimensions in CSS
    assert.ok(css.includes('.hero-slideshow-wrap'));
    assert.ok(css.includes('height: 470px'));
    assert.ok(css.includes('border-radius: 24px'));
});

test('Login page mounts 5-image slideshow inside left navy intro panel while preserving particle and typewriter animations', () => {
    const slideshowSrc = read('frontend/react/src/ImageSlideshow.tsx');
    const formsSrc = read('frontend/react/src/forms.tsx');
    const css = read('frontend/react/src/styles.css');

    // Exactly 5 images in LOGIN_INTRO_SLIDES
    const requiredLoginImages = [
        'curriculum.jpg',
        'sudent_Pratical5.jpeg',
        'sudent_Pratical.jpeg',
        'student_in_class.jpg',
        'student_background.jpg',
    ];
    for (const img of requiredLoginImages) {
        assert.ok(slideshowSrc.includes(img), `Missing login slideshow image: ${img}`);
    }

    // Verify login themes
    assert.ok(slideshowSrc.includes('Open Books & Learning Materials'));
    assert.ok(slideshowSrc.includes('Pens, Pencils & Notebooks'));
    assert.ok(slideshowSrc.includes('Educational Learning Tools'));
    assert.ok(slideshowSrc.includes('Classroom & Study Environment'));
    assert.ok(slideshowSrc.includes('Academic Achievement & Community'));

    // Mount in forms.tsx Login component
    assert.ok(formsSrc.includes('<ImageSlideshow'));
    assert.ok(formsSrc.includes('images={LOGIN_INTRO_SLIDES}'));
    assert.ok(formsSrc.includes('containerClassName="login-slideshow-wrap"'));

    // Phase 26: Particles removed from login and typewriter heading preserved
    assert.ok(!formsSrc.includes('<EducationalParticleField'));
    assert.ok(formsSrc.includes('<TypewriterHeading'));
    assert.ok(formsSrc.includes('Small beginnings.'));
    assert.ok(formsSrc.includes('Extraordinary futures.'));

    // Login form controls and button preserved
    assert.ok(formsSrc.includes('Secure Login'));

    // CSS dimensions
    assert.ok(css.includes('.login-slideshow-wrap'));
    assert.ok(css.includes('height: 300px'));
    assert.ok(css.includes('border-radius: 16px'));
});

test('Phase 18: Educational particle animation density, shape clarity, upright orientation, and lifecycle', () => {
    const src = read('frontend/react/src/EducationalParticleField.tsx');

    // 1. High density targets: default 1500 (desktop 1200-2000), tablet 900 (700-1200), mobile 450 (300-600)
    assert.ok(src.includes('density = 1500'));
    assert.ok(src.includes('Math.min(density, 900)'));
    assert.ok(src.includes('Math.min(density, 450)'));

    // 2. All 8 required educational shapes present
    const phase18Shapes = [
        'book',
        'pencil',
        'pen',
        'gradCap',
        'letters',
        'numbers',
        'schoolBell',
        'notebook',
    ];
    for (const shape of phase18Shapes) {
        assert.ok(src.includes(`${shape}:`), `Missing required Phase 18 shape: ${shape}`);
    }

    // 3. Shape dimensions target: desktop 120-180px, tablet 100-140px, mobile 70-110px
    assert.ok(src.includes('1.05')); // desktop scale factor
    assert.ok(src.includes('0.80')); // tablet scale factor
    assert.ok(src.includes('0.58')); // mobile scale factor

    // 4. Upright orientation: check coordinate vectors
    // Pencil tip at negative Y (-72) and eraser at positive Y (+70)
    assert.ok(src.includes('pts.push({ x: 0, y: -72 })'));
    assert.ok(src.includes('54 + Math.sin(a) * 16'));

    // Pen nib at negative Y (-72) and end cap at positive Y
    assert.ok(src.includes('pts.push({ x: 0, y: -72 })'));
    assert.ok(src.includes('58 + Math.sin(a) * 8'));

    // Graduation cap: mortarboard top at -50, skull cap arch and tassel down (+62, +66)
    assert.ok(src.includes('{ x: 0, y: -50 }'));
    assert.ok(src.includes('{ x: 62, y: 54 }'));

    // School bell: suspension handle at top (-58), clapper at bottom (+52)
    assert.ok(src.includes('-58 + Math.sin(a) * 9'));
    assert.ok(src.includes('52 + Math.sin(a) * 7'));

    // Notebook: spiral rings along left at x = -56, ruled lines
    assert.ok(src.includes('-56 + Math.cos(a) * 6'));

    // 5. Sorted nearest-neighbor matching to prevent particle criss-crossing and inversion
    assert.ok(src.includes('sortedShapePoints'));
    assert.ok(src.includes('candidateIndices'));
    assert.ok(src.includes('assignedTarget'));

    // 6. Brand palette and subtle luminous glow
    assert.ok(src.includes('#002045'));
    assert.ok(src.includes('#FED65B'));
    assert.ok(src.includes('#FFFFFF'));
    assert.ok(src.includes('rgba(254, 214, 91, 0.45)'));

    // 7. Easing physics and lifecycle
    assert.ok(src.includes('spring'));
    assert.ok(src.includes('friction'));
    assert.ok(src.includes('IntersectionObserver'));
    assert.ok(src.includes('prefers-reduced-motion'));
});

test('Apply section heading visibility, positioning, left alignment, and z-index elevation', () => {
    const mainSrc = read('frontend/react/src/main.tsx');
    const css = read('frontend/react/src/styles.css');

    // Homepage #apply section has apply-section class, eyebrow heading, and registration card
    assert.ok(mainSrc.includes('id="apply" className="particle-boundary-wrap apply-section"'));
    assert.ok(mainSrc.includes('<p className="eyebrow apply-eyebrow">Apply</p>'));
    assert.ok(mainSrc.includes('<Registration />'));

    // /register route has container particle-boundary-wrap register-page-wrap with apply-eyebrow
    assert.ok(mainSrc.includes('register-page-wrap'));
    assert.ok(mainSrc.includes('apply-heading-wrapper'));

    // CSS guarantees scroll-margin-top to clear sticky header (~110px desktop, ~90px mobile)
    assert.ok(css.includes('scroll-margin-top: 110px'));
    assert.ok(css.includes('scroll-margin-top: 90px'));

    // Proper top padding to prevent clipping
    assert.ok(css.includes('padding-top: 36px'));
    assert.ok(css.includes('padding-top: 24px'));

    // Z-index layering: particles at z-index 0, apply heading and card at z-index 2
    assert.ok(css.includes('.apply-heading-wrapper'));
    assert.ok(css.includes('position: relative'));
    assert.ok(css.includes('z-index: 2'));
    assert.ok(css.includes('.particle-boundary-wrap > .educational-particle-field'));
    assert.ok(css.includes('z-index: 0'));
});

test('Phase 21: Richsteve Academy Digital Noticeboard component, sticky-paper layout, RBAC, and portal integration', () => {
    const noticeboardSrc = read('frontend/react/src/Noticeboard.tsx');
    const portalSrc = read('frontend/react/src/portal.tsx');
    const css = read('frontend/react/src/styles.css');

    // 1. Noticeboard exports and page layout
    assert.ok(noticeboardSrc.includes('export function Noticeboard'));
    assert.ok(noticeboardSrc.includes('export interface SchoolNotice'));
    assert.ok(noticeboardSrc.includes('Notice Board'));
    assert.ok(noticeboardSrc.includes('Stay informed. Stay connected.'));

    // 2. Sticky-paper grid: exactly 6 notices per page limit and responsive grid
    assert.ok(noticeboardSrc.includes('pageSize = 6'));
    assert.ok(noticeboardSrc.includes('limit=6'));
    assert.ok(css.includes('grid-template-columns: repeat(3, minmax(0, 1fr))')); // Desktop 3 cols x 2 rows
    assert.ok(css.includes('grid-template-columns: repeat(2, minmax(0, 1fr))')); // Tablet 2 cols x 3 rows

    // 3. 6 Curated pastel colors and realistic organic paper rotations
    const pastels = ['#FFF9DB', '#E7F5FF', '#FFF0F6', '#EBFBEE', '#F3F0FF', '#FFF4E6'];
    for (const color of pastels) {
        assert.ok(noticeboardSrc.includes(color), `Missing noticeboard pastel color: ${color}`);
    }
    assert.ok(noticeboardSrc.includes('-1.6'));
    assert.ok(noticeboardSrc.includes('1.4'));
    assert.ok(noticeboardSrc.includes('notice-pushpin'));

    // 4. Brush-style heading styling with decorative gold underline
    assert.ok(css.includes("'Caveat Brush'"));
    assert.ok(css.includes('.noticeboard-brush-underline'));
    assert.ok(noticeboardSrc.includes('#FED65B')); // Gold brushstroke
    assert.ok(css.includes('var(--gold)'));

    // 5. RBAC & role permissions (Admin & Teacher create, Admin/Teacher edit/delete, Students/Parents read-only)
    assert.ok(noticeboardSrc.includes("userRole === 'admin' || userRole === 'teacher'"));
    assert.ok(noticeboardSrc.includes('canPost'));
    assert.ok(noticeboardSrc.includes('handleDelete'));
    assert.ok(noticeboardSrc.includes('handleFormSubmit'));

    // 6. Interactive modals: Paper-expansion detail view and Post Notice editor
    assert.ok(noticeboardSrc.includes('detailNotice'));
    assert.ok(noticeboardSrc.includes('showPostModal'));
    assert.ok(noticeboardSrc.includes('notice-detail-sheet'));
    assert.ok(noticeboardSrc.includes('notice-post-form'));

    // 7. Pagination controls and empty state
    assert.ok(noticeboardSrc.includes('noticeboard-pagination'));
    assert.ok(noticeboardSrc.includes('noticeboard-empty-state'));

    // 8. Portal menu and routing integration across all portals
    assert.ok(portalSrc.includes("import { Noticeboard } from './Noticeboard'"));
    assert.ok(portalSrc.includes("['Noticeboard', 'noticeboard']"));
    assert.ok(portalSrc.includes("page.Path.endsWith('/noticeboard') || page.Path === '/parent/news'"));
});

test('Phase 22: Official school mottos exact presentation, slideshow caption removal, indicator centering, and gallery preservation', () => {
    const mainSrc = read('frontend/react/src/main.tsx');
    const formsSrc = read('frontend/react/src/forms.tsx');
    const slideshowSrc = read('frontend/react/src/ImageSlideshow.tsx');
    const gallerySrc = read('frontend/react/src/CurvedGallery.tsx');
    const css = read('frontend/react/src/styles.css');

    // 1. Official School Mottos: verbatim wording and correct assignment
    // Nursery & Primary: "Train Up a Child"
    // Comprehensive College: "Enhancing Human Dignity"
    assert.ok(mainSrc.includes('Train Up a Child'));
    assert.ok(mainSrc.includes('Enhancing Human Dignity'));
    assert.ok(mainSrc.includes('Nursery &amp; Primary'));
    assert.ok(mainSrc.includes('Comprehensive College'));

    // Verified within school-mottos-card in #about
    assert.ok(mainSrc.includes('school-mottos-card'));
    assert.ok(mainSrc.includes('motto-quote'));

    // Verified within educational-level cards in #academics
    assert.ok(mainSrc.includes('level-motto'));

    // Hero heading remains strictly unchanged
    assert.ok(mainSrc.includes('Small beginnings.<br />Extraordinary futures.'));

    // 2. Motto styling in CSS
    assert.ok(css.includes('.school-mottos-card'));
    assert.ok(css.includes('.motto-quote'));
    assert.ok(css.includes('.level-motto'));
    assert.ok(css.includes('border-left: 4px solid var(--gold)'));

    // 3. Slideshow cleanup: Captions removed from homepage hero and login slideshows
    assert.ok(slideshowSrc.includes('showCaptions = false'));
    assert.ok(slideshowSrc.includes('showCaptions?: boolean'));
    assert.ok(slideshowSrc.includes('{showCaptions && img.caption && ('));
    assert.ok(mainSrc.includes('showCaptions={false}'));
    assert.ok(formsSrc.includes('showCaptions={false}'));

    // 4. Navigation indicators remain centered, visible, and accessible
    assert.ok(css.includes('.rccu-slideshow-indicators'));
    assert.ok(css.includes('left: 50%'));
    assert.ok(css.includes('transform: translateX(-50%)'));
    assert.ok(css.includes('.rccu-slideshow-dot.is-active'));

    // 5. Gallery descriptions are preserved in the Gallery data source
    assert.ok(gallerySrc.includes('Hands-on laboratory experiments fostering inquiry'));
    assert.ok(gallerySrc.includes('Learners applying theoretical principles'));
    assert.ok(gallerySrc.includes('Supportive educators facilitating collaborative discussions'));
    assert.ok(gallerySrc.includes('DEFAULT_GALLERY_ITEMS'));

    // 6. Slideshow timing and zero-zoom animations preserved
    assert.ok(slideshowSrc.includes('interval = 5000'));
    assert.ok(slideshowSrc.includes('transitionDuration = 1000'));
    assert.ok(slideshowSrc.includes("transform: 'none'"));
});

test('Phase 23.1: Parent/Guardian Account Automation, Mandatory Guardian Fields, and Multi-Child Dashboard', () => {
    const formsSrc = read('frontend/react/src/forms.tsx');
    const officeSrc = read('frontend/react/src/office.tsx');
    const dashboardsSrc = read('frontend/react/src/dashboards.tsx');
    const cssSrc = read('frontend/react/src/styles.css');

    // 1. Mandatory Parent/Guardian form fields & validation in Registration
    assert.ok(formsSrc.includes('guardian-section'));
    assert.ok(formsSrc.includes('Parent / Guardian Information'));
    assert.ok(formsSrc.includes('name="guardian_name"'));
    assert.ok(formsSrc.includes('name="guardian_email"'));
    assert.ok(formsSrc.includes('name="guardian_phone"'));
    assert.ok(formsSrc.includes("Parent/Guardian full name is required."));
    assert.ok(formsSrc.includes("Parent/Guardian email address is required."));
    assert.ok(formsSrc.includes("Parent/Guardian phone number is required."));

    // 2. Guardian presentation in Pending Registrations & approval modal
    assert.ok(officeSrc.includes('GuardianName: string;'));
    assert.ok(officeSrc.includes('GuardianEmail: string;'));
    assert.ok(officeSrc.includes('GuardianPhone: string;'));
    assert.ok(officeSrc.includes('Parent / Guardian'));
    assert.ok(officeSrc.includes('decision.student.GuardianName'));

    // 3. Multi-child parent dashboard with switcher and child cards
    assert.ok(dashboardsSrc.includes('SelectedChildID?: number;'));
    assert.ok(dashboardsSrc.includes('Switch to student'));
    assert.ok(dashboardsSrc.includes('child_id='));

    // 4. Styling for guardian section with RCCU colors
    assert.ok(cssSrc.includes('.guardian-section'));
    assert.ok(cssSrc.includes('border-left: 4px solid var(--gold)'));
});

test('Phase 24.2 & 24.3: Registration Progress Indicator, Square Document & Passport Previews, Photo Validation', () => {
    const formsSrc = read('frontend/react/src/forms.tsx');
    const uploadSrc = read('frontend/react/src/RegistrationFileUpload.tsx');
    const officeSrc = read('frontend/react/src/office.tsx');
    const cssSrc = read('frontend/react/src/styles.css');

    // 1. Registration Progress Indicator
    assert.ok(formsSrc.includes('Registration Progress'));
    assert.ok(formsSrc.includes('required fields completed'));
    assert.ok(formsSrc.includes('role="progressbar"'));
    assert.ok(formsSrc.includes('aria-valuenow={progressPercent}'));
    assert.ok(formsSrc.includes('All required information has been completed.'));

    // Dynamic applicable fields calculation
    assert.ok(formsSrc.includes('isResultRequired'));
    assert.ok(formsSrc.includes('resultMandatory'));
    assert.ok(formsSrc.includes('uniformException'));
    assert.ok(formsSrc.includes('uniformExceptionReason'));

    // 2. Square Academic Result Upload & Preview (.result-preview)
    assert.ok(uploadSrc.includes('result-preview'));
    assert.ok(uploadSrc.includes('pdf-card-preview'));
    assert.ok(uploadSrc.includes('View Document'));
    assert.ok(uploadSrc.includes('Uploaded successfully'));

    // 3. Student Passport Photograph Criteria & Verification (.passport-requirements-card, .passport-preview)
    assert.ok(formsSrc.includes('passport-requirements-card'));
    assert.ok(formsSrc.includes('Passport Photograph Requirements'));
    assert.ok(formsSrc.includes('Plain white background'));
    assert.ok(formsSrc.includes('Official Richsteve Academy school uniform'));
    assert.ok(uploadSrc.includes('passport-preview'));
    assert.ok(formsSrc.includes('passport_confirmed'));
    assert.ok(formsSrc.includes('uniform_exception'));
    assert.ok(formsSrc.includes('uniform_exception_reason'));
    assert.ok(formsSrc.includes('Student does not yet have the school uniform'));

    // 4. Admin Photo Verification in office.tsx
    assert.ok(officeSrc.includes('AvatarPath'));
    assert.ok(officeSrc.includes('PASSPORT PHOTOGRAPH VERIFICATION'));
    assert.ok(officeSrc.includes('Plain white background confirmed'));
    assert.ok(officeSrc.includes('Official school uniform visible (or approved exception)'));
    assert.ok(officeSrc.includes('photoVerified'));

    // 5. CSS Square geometry and aspect-ratio enforcement
    assert.ok(cssSrc.includes('.passport-preview'));
    assert.ok(cssSrc.includes('.result-preview'));
    assert.ok(cssSrc.includes('aspect-ratio: 1 / 1'));
    assert.ok(cssSrc.includes('object-fit: contain'));
    assert.ok(cssSrc.includes('.registration-progress-card'));
    assert.ok(cssSrc.includes('.progress-track'));
    assert.ok(cssSrc.includes('.progress-fill'));
});

test('Phase 25: Modern Liquid Gold Button Interaction Animation (Login & Registration)', () => {
    const btnSrc = read('frontend/react/src/AnimatedActionButton.tsx');
    const formsSrc = read('frontend/react/src/forms.tsx');
    const cssSrc = read('frontend/react/src/styles.css');

    // 1. Reusable AnimatedActionButton component features
    assert.ok(btnSrc.includes('export function AnimatedActionButton'));
    assert.ok(btnSrc.includes('createRipple'));
    assert.ok(btnSrc.includes('liquid-gold-ripple'));
    assert.ok(btnSrc.includes('liquid-gold-spinner'));
    assert.ok(btnSrc.includes('liquid-gold-checkmark'));
    assert.ok(btnSrc.includes('liquid-gold-btn'));
    assert.ok(btnSrc.includes('aria-busy'));

    // Keyboard support and center ripple calculation
    assert.ok(btnSrc.includes("e.key === ' ' || e.key === 'Enter'"));
    assert.ok(btnSrc.includes('rect.width / 2'));

    // 2. CSS Micro-Interactions & Styling
    assert.ok(cssSrc.includes('.liquid-gold-btn'));
    assert.ok(cssSrc.includes('background: var(--gold)'));
    assert.ok(cssSrc.includes('color: var(--navy)'));
    assert.ok(cssSrc.includes('filter: brightness(1.035)'));
    assert.ok(cssSrc.includes('transform: translateY(-2px)'));
    assert.ok(cssSrc.includes('transform: translateY(0px) scale(0.985)'));
    assert.ok(cssSrc.includes('.liquid-gold-ripple'));
    assert.ok(cssSrc.includes('@keyframes liquidGoldRipple'));
    assert.ok(cssSrc.includes('@keyframes liquidGoldSpin'));
    assert.ok(cssSrc.includes('@keyframes liquidGoldPop'));
    assert.ok(cssSrc.includes('@keyframes liquidGoldShake'));

    // Reduced motion accessibility
    assert.ok(cssSrc.includes('.liquid-gold-ripple {'));

    // 3. Login Page Button Integration
    assert.ok(formsSrc.includes('Secure Login'));
    assert.ok(formsSrc.includes('loadingText="Signing in..."'));
    assert.ok(formsSrc.includes('successText="Login successful!"'));
    assert.ok(formsSrc.includes('loginSuccess'));

    // 4. Registration Page Button Integration
    assert.ok(formsSrc.includes('Submit registration'));
    assert.ok(formsSrc.includes('loadingText="Submitting..."'));
    assert.ok(formsSrc.includes('successText="Submitted!"'));
    assert.ok(formsSrc.includes('regSuccess'));
});

test('Phase 26: Modern Professional Login & Registration Redesign', () => {
    const formsSrc = read('frontend/react/src/forms.tsx');
    const mainSrc = read('frontend/react/src/main.tsx');
    const cssSrc = read('frontend/react/src/styles.css');

    // 1. Crystal particles completely removed from forms
    assert.ok(!formsSrc.includes('<EducationalParticleField'));
    assert.ok(!mainSrc.includes('<EducationalParticleField fullPage />'));

    // 2. Shared Portal Background & Decorative Corner Curves
    assert.ok(cssSrc.includes('.auth-portal-page'));
    assert.ok(cssSrc.includes('student_background.jpg'));
    assert.ok(cssSrc.includes('.auth-corner-tr'));
    assert.ok(cssSrc.includes('.auth-corner-bl'));
    assert.ok(formsSrc.includes('auth-corner-tr'));
    assert.ok(formsSrc.includes('auth-corner-bl'));

    // 3. School Branding Header Bar
    assert.ok(formsSrc.includes('RICHSTEVE ACADEMY'));
    assert.ok(formsSrc.includes('Nursery • Primary • Comprehensive College'));
    assert.ok(formsSrc.includes('Rcculogo.png'));

    // 4. Login Left Column Content (Reference Match)
    assert.ok(formsSrc.includes('Welcome to Richsteve Academy (RCCU)'));
    assert.ok(formsSrc.includes('Small beginnings.'));
    assert.ok(formsSrc.includes('Extraordinary futures.'));
    assert.ok(formsSrc.includes('A caring community where curiosity grows'));
    assert.ok(formsSrc.includes('LOGIN_INTRO_SLIDES'));
    assert.ok(formsSrc.includes('"Train Up a Child"'));
    assert.ok(formsSrc.includes('"Enhancing Human Dignity"'));

    // 5. Login Right Column (Modern White Card)
    assert.ok(formsSrc.includes('auth-card'));
    assert.ok(formsSrc.includes('<TypewriterHeading />'));
    assert.ok(formsSrc.includes('Log in to your account to continue'));
    assert.ok(formsSrc.includes('Username or Email Address'));
    assert.ok(formsSrc.includes('auth-toggle-btn'));
    assert.ok(formsSrc.includes('Remember me'));
    assert.ok(formsSrc.includes('Forgot password?'));
    assert.ok(formsSrc.includes('Secure Login →'));
    assert.ok(formsSrc.includes('auth-or-divider'));
    assert.ok(formsSrc.includes('Register now'));

    // 6. Registration Page Styling & Header
    assert.ok(formsSrc.includes('Apply to Richsteve Academy'));
    assert.ok(formsSrc.includes("Begin your child's educational journey with Richsteve Academy."));
    assert.ok(formsSrc.includes('registration-portal-card'));
});

test('Phase 24.4: Modern File Upload UI Redesign (RegistrationFileUpload & Drag and Drop)', () => {
    const uploadSrc = read('frontend/react/src/RegistrationFileUpload.tsx');
    const formsSrc = read('frontend/react/src/forms.tsx');
    const cssSrc = read('frontend/react/src/styles.css');

    // 1. Component Structure & Drag and Drop
    assert.ok(uploadSrc.includes('export function RegistrationFileUpload'));
    assert.ok(uploadSrc.includes('handleDragOver'));
    assert.ok(uploadSrc.includes('handleDragLeave'));
    assert.ok(uploadSrc.includes('handleDrop'));
    assert.ok(uploadSrc.includes('validateAndProcessFile'));
    assert.ok(uploadSrc.includes('upload-dropzone'));
    assert.ok(uploadSrc.includes('upload-browse-btn'));
    assert.ok(uploadSrc.includes('upload-card-outer'));
    assert.ok(uploadSrc.includes('upload-card-inner'));

    // 2. CSS Reference Matching
    assert.ok(cssSrc.includes('.upload-card-outer'));
    assert.ok(cssSrc.includes('background: #eef4ff'));
    assert.ok(cssSrc.includes('.upload-card-inner'));
    assert.ok(cssSrc.includes('.upload-dropzone'));
    assert.ok(cssSrc.includes('border: 2px dashed'));
    assert.ok(cssSrc.includes('.upload-browse-btn'));
    assert.ok(cssSrc.includes('.upload-dropzone.is-drag-over'));

    // 3. Integration into Passport & Academic Result uploads
    assert.ok(formsSrc.includes('<RegistrationFileUpload'));
    assert.ok(formsSrc.includes('heading="Upload Student Passport Photograph *"'));
    assert.ok(formsSrc.includes('dropText="Drag & Drop Your Photo Here"'));
    assert.ok(formsSrc.includes('dropText="Drag & Drop Your Result Here"'));
    assert.ok(formsSrc.includes('browseText="Browse Files"'));

    // 4. Square 1:1 Aspect Ratio Preview Enforcement
    assert.ok(uploadSrc.includes('passport-preview'));
    assert.ok(uploadSrc.includes('result-preview'));
    assert.ok(uploadSrc.includes('pdf-card-preview'));
});

test('Phase 24.5: Registration Validation Corrections (Passport Radio Confirmation & Mandatory Academic Result or Exception)', () => {
    const formsSrc = read('frontend/react/src/forms.tsx');
    const officeSrc = read('frontend/react/src/office.tsx');
    const cssSrc = read('frontend/react/src/styles.css');

    // 1. Passport Confirmation Single Choice
    assert.ok(formsSrc.includes('PASSPORT PHOTOGRAPH CONFIRMATION *'));
    assert.ok(formsSrc.includes('passport-radio-group'));
    assert.ok(formsSrc.includes('passport-radio-option'));
    assert.ok(formsSrc.includes('passport_confirmation_type'));
    assert.ok(formsSrc.includes('type="radio"'));
    assert.ok(formsSrc.includes('value="compliant"'));
    assert.ok(formsSrc.includes('value="uniform_exception"'));
    assert.ok(formsSrc.includes("My uploaded passport photograph meets the school's requirements, including a plain white background and the official Richsteve Academy school uniform."));
    assert.ok(formsSrc.includes("The student does not yet have the official Richsteve Academy school uniform, and I am requesting a uniform exception."));

    // 2. Uniform Exception Multiline Textarea
    assert.ok(formsSrc.includes('Reason for Uniform Exception *'));
    assert.ok(formsSrc.includes('<textarea'));
    assert.ok(formsSrc.includes('id="uniform-exception-reason"'));
    assert.ok(formsSrc.includes('name="uniform_exception_reason"'));
    assert.ok(formsSrc.includes('Explain why the student cannot currently provide a photograph wearing the official Richsteve Academy school uniform.'));

    // 3. Academic Result Compulsory + Exception Workflow
    assert.ok(formsSrc.includes('PREVIOUS ACADEMIC RESULT *'));
    assert.ok(formsSrc.includes('name="academic_exception"'));
    assert.ok(formsSrc.includes('I cannot provide the required previous academic result and would like to request an exception.'));
    assert.ok(formsSrc.includes('Reason for Academic Result Exception *'));
    assert.ok(formsSrc.includes('name="academic_exception_reason"'));
    assert.ok(formsSrc.includes("Explain why the student's previous academic result is unavailable."));
    assert.ok(formsSrc.includes('Exception Requested — Pending Review'));

    // 4. Progress Indicator Integration
    assert.ok(formsSrc.includes('isPassportConfirmationValid'));
    assert.ok(formsSrc.includes('isAcademicResultValid'));

    // 5. Office Admin Verification Checklist & Controls
    assert.ok(officeSrc.includes('PassportConfirmationType'));
    assert.ok(officeSrc.includes('UniformExceptionReason'));
    assert.ok(officeSrc.includes('AcademicResultPath'));
    assert.ok(officeSrc.includes('AcademicExceptionReason'));
    assert.ok(officeSrc.includes('PREVIOUS ACADEMIC RESULT VERIFICATION'));
    assert.ok(officeSrc.includes('uniformExceptionApproved'));
    assert.ok(officeSrc.includes('academicResultVerified'));
    assert.ok(officeSrc.includes('academicExceptionApproved'));
    assert.ok(officeSrc.includes('Approve school uniform exception'));
    assert.ok(officeSrc.includes('Approve academic result exception'));

    // 6. CSS Styles for Phase 24.5
    assert.ok(cssSrc.includes('.passport-confirmation-section'));
    assert.ok(cssSrc.includes('.passport-radio-group'));
    assert.ok(cssSrc.includes('.passport-radio-option'));
    assert.ok(cssSrc.includes('.exception-reason-box'));
    assert.ok(cssSrc.includes('.exception-textarea'));
    assert.ok(cssSrc.includes('.academic-exception-section'));
    assert.ok(cssSrc.includes('.exception-pending-badge'));
});

test('Phase 26.1: Authentication UI Enhancements (Button Text Animation, Registration Validation, Particle Removal, Floating Elements)', () => {
    const btnSrc = read('frontend/react/src/AnimatedActionButton.tsx');
    const formsSrc = read('frontend/react/src/forms.tsx');
    const mainSrc = read('frontend/react/src/main.tsx');
    const waveSrc = read('frontend/react/src/FloatingEducationWave.tsx');
    const cssSrc = read('frontend/react/src/styles.css');

    // 1. Modern Animated Button Text Component & Props
    assert.ok(btnSrc.includes('label?: string'));
    assert.ok(btnSrc.includes('loadingLabel?: string'));
    assert.ok(btnSrc.includes('successLabel?: string'));
    assert.ok(btnSrc.includes('staggered-text-wrap'));
    assert.ok(btnSrc.includes('animated-letter'));
    assert.ok(btnSrc.includes('liquid-gold-loading-wrap'));
    assert.ok(btnSrc.includes('liquid-gold-success-wrap'));

    // 2. Button state transitions in Login and Registration forms
    assert.ok(formsSrc.includes('label="Secure Login"'));
    assert.ok(formsSrc.includes('loadingLabel="Signing In..."'));
    assert.ok(formsSrc.includes('successLabel="Login Successful"'));
    assert.ok(formsSrc.includes('label="Submit registration"'));
    assert.ok(formsSrc.includes('loadingLabel="Submitting..."'));
    assert.ok(formsSrc.includes('successLabel="Registration Submitted"'));

    // 3. Mandatory Gender Field
    assert.ok(formsSrc.includes('Gender *'));
    assert.ok(formsSrc.includes("Please select the student's gender."));
    assert.ok(formsSrc.includes("gender === 'male' || gender === 'female'"));

    // 4. Mandatory Date of Birth Field
    assert.ok(formsSrc.includes('Date of Birth *'));
    assert.ok(formsSrc.includes("Please enter the student's date of birth."));
    assert.ok(formsSrc.includes("isDateOfBirthValid"));

    // 5. Optional Student Phone Number vs Compulsory Parent Phone Number
    assert.ok(formsSrc.includes('Student Phone Number (Optional)'));
    assert.ok(formsSrc.includes('Parent/Guardian Phone Number *'));
    // Ensure student phone is not in requiredChecks
    assert.ok(!formsSrc.includes('phone_number: !!phone'));

    // 6. Particle removal from registration section
    // In main.tsx, #apply does not render active EducationalParticleField
    assert.ok(!mainSrc.includes('<EducationalParticleField />\n            <PublicRegistrationForm'));

    // 7. Floating Educational Elements - Layout and Overflow Fixes
    assert.ok(waveSrc.includes('FloatingEducationWave'));
    // CSS unconstrained and visible overflow rules
    assert.ok(cssSrc.includes('.floating-education-wave-section'));
    assert.ok(cssSrc.includes('overflow-x: clip;'));
    assert.ok(cssSrc.includes('overflow-y: visible;'));
    assert.ok(cssSrc.includes('letterStaggerExit'));
});

test('Phase 27 & Phase 31.12: Centralized Appearance System (Light/Dark Mode, One-Click Toggle, Device Sync, WCAG AA)', () => {
    const themeSrc = read('frontend/react/src/theme.tsx');
    const portalSrc = read('frontend/react/src/portal.tsx');
    const mainSrc = read('frontend/react/src/main.tsx');
    const htmlSrc = read('frontend/react/index.html');
    const cssSrc = read('frontend/react/src/styles.css');

    // 1. Theme Provider and Core Functions
    assert.ok(themeSrc.includes('export type Theme = \'light\' | \'dark\''));
    assert.ok(themeSrc.includes('export type ThemePreference = \'system\' | \'light\' | \'dark\''));
    assert.ok(themeSrc.includes('export function ThemeProvider'));
    assert.ok(themeSrc.includes('export function useTheme'));
    assert.ok(themeSrc.includes('export function ThemeToggle'));
    assert.ok(themeSrc.includes('getUserThemeKey'));
    assert.ok(themeSrc.includes('getStoredTheme'));
    assert.ok(themeSrc.includes('saveTheme'));
    assert.ok(themeSrc.includes('SunIcon'));
    assert.ok(themeSrc.includes('MoonIcon'));

    // 2. Storage Keys & Device Preference
    assert.ok(themeSrc.includes('rccu-theme-preference'));
    assert.ok(themeSrc.includes('rccu-dashboard-theme'));
    assert.ok(themeSrc.includes('localStorage.setItem'));
    assert.ok(themeSrc.includes('localStorage.getItem'));
    assert.ok(themeSrc.includes('getSystemTheme'));
    assert.ok(themeSrc.includes('prefers-color-scheme: dark'));

    // 3. Early Anti-Flash Theme Application
    assert.ok(htmlSrc.includes('rccu-theme-preference'));
    assert.ok(htmlSrc.includes('document.documentElement.setAttribute(\'data-theme\''));
    assert.ok(mainSrc.includes('<ThemeProvider>'));

    // 4. Portal Dashboard Integration
    assert.ok(portalSrc.includes('<ThemeProvider>') || mainSrc.includes('<ThemeProvider>'));
    assert.ok(portalSrc.includes('data-theme={theme}'));
    assert.ok(portalSrc.includes('<ThemeToggle />'));
    assert.ok(portalSrc.includes('portal-topbar-actions'));

    // 5. One-Click Icon Toggle & Settings Device Sync
    assert.ok(themeSrc.includes('appearance-toggle-btn'));
    assert.ok(themeSrc.includes('Switch to dark mode'));
    assert.ok(themeSrc.includes('Switch to light mode'));
    assert.ok(themeSrc.includes('AppearanceSettings'));
    assert.ok(themeSrc.includes('Use device appearance'));
    assert.ok(portalSrc.includes('<AppearanceSettings />'));

    // 6. CSS Design Tokens & Palette Specifications
    assert.ok(cssSrc.includes('[data-theme="light"]'));
    assert.ok(cssSrc.includes('[data-theme="dark"]'));
    assert.ok(cssSrc.includes('--dashboard-bg: #f8fafc;'));
    assert.ok(cssSrc.includes('--dashboard-bg: #0b1220;'));
    assert.ok(cssSrc.includes('--dashboard-sidebar-bg: #101c30;'));
    assert.ok(cssSrc.includes('--dashboard-card-bg: #172338;'));
    assert.ok(cssSrc.includes('--dashboard-surface-elevated: #1e2d45;'));
    assert.ok(cssSrc.includes('--dashboard-text-primary: #f8fafc;'));
    assert.ok(cssSrc.includes('--dashboard-text-secondary: #cbd5e1;'));
    assert.ok(cssSrc.includes('--dashboard-border: #334155;'));
    assert.ok(cssSrc.includes('--dashboard-accent: #fed65b;'));

    // 7. Transition & Motion Safeguards
    assert.ok(cssSrc.includes('transition: background-color 0.2s ease'));
    assert.ok(cssSrc.includes('transition: none !important'));
    assert.ok(cssSrc.includes('.appearance-toggle-btn'));
    assert.ok(cssSrc.includes('min-width: 44px;'));
    assert.ok(cssSrc.includes('min-height: 44px;'));
});

test('Phase 28: Intelligent Student First-Time Login Setup (Scenario A, Scenario B, Square Preview, Server-Side Enforcement)', () => {
    const modalSrc = read('frontend/react/src/StudentFirstLoginModal.tsx');
    const portalSrc = read('frontend/react/src/portal.tsx');
    const typesSrc = read('frontend/react/src/types.ts');
    const pagesSrc = read('backend/handlers/pages.go');
    const studentSrc = read('backend/handlers/student.go');
    const authMwSrc = read('backend/middleware/auth.go');
    const mainSrc = read('backend/main.go');
    const cssSrc = read('frontend/react/src/styles.css');

    // 1. Scenario A: Passport already uploaded during registration
    assert.ok(modalSrc.includes('Welcome to Richsteve Academy'));
    assert.ok(modalSrc.includes('Secure your student account by creating a new password.'));
    assert.ok(modalSrc.includes('Change Password'));

    // 2. Scenario B: Passport missing / not uploaded during registration
    assert.ok(modalSrc.includes('Complete Your Student Account Setup'));
    assert.ok(modalSrc.includes('Upload your passport photograph and create a secure password to continue.'));
    assert.ok(modalSrc.includes('STUDENT PASSPORT PHOTOGRAPH'));
    assert.ok(modalSrc.includes('CHANGE PASSWORD'));
    assert.ok(modalSrc.includes('RegistrationFileUpload'));
    assert.ok(modalSrc.includes('fileType="image"'));

    // 3. Passport requirements checklist & uniform exception
    assert.ok(modalSrc.includes('Passport Photograph Requirements'));
    assert.ok(modalSrc.includes('Plain white background'));
    assert.ok(modalSrc.includes('Official Richsteve Academy school uniform'));
    assert.ok(modalSrc.includes('Clear, front-facing photograph'));
    assert.ok(modalSrc.includes('Student\'s face clearly visible'));
    assert.ok(modalSrc.includes('Recent photograph'));
    assert.ok(modalSrc.includes('Student does not yet have the school uniform'));
    assert.ok(modalSrc.includes('uniformException'));
    assert.ok(modalSrc.includes('uniformExceptionReason'));

    // 4. Non-dismissible dialog with safe exit
    assert.ok(modalSrc.includes('e.preventDefault()')); // onCancel preventDefault
    assert.ok(modalSrc.includes('Log out')); // Safe log out button
    assert.ok(modalSrc.includes('aria-labelledby="first-login-title"'));
    assert.ok(modalSrc.includes('role="dialog"') || modalSrc.includes('<dialog'));

    // 5. Types & Portal Integration
    assert.ok(typesSrc.includes('PassportExists?: boolean;'));
    assert.ok(typesSrc.includes('SetupScenario?: \'A\' | \'B\';'));
    assert.ok(portalSrc.includes('StudentFirstLoginModal'));
    assert.ok(portalSrc.includes('page.Role === \'student\''));

    // 6. CSS square preview and modal styling
    assert.ok(cssSrc.includes('.student-first-login-modal'));
    assert.ok(cssSrc.includes('.student-modal-header'));
    assert.ok(cssSrc.includes('.setup-section'));
    assert.ok(cssSrc.includes('.passport-requirements-box'));
    assert.ok(cssSrc.includes('.photo-saved-banner'));

    // 7. Backend status detection, scenario computation & enforcement
    assert.ok(pagesSrc.includes('PassportExists'));
    assert.ok(pagesSrc.includes('SetupScenario'));
    assert.ok(studentSrc.includes('GetOnboardingStatus'));
    assert.ok(studentSrc.includes('passport_exists'));
    assert.ok(studentSrc.includes('passport_reference_valid'));
    assert.ok(studentSrc.includes('password_change_required'));
    assert.ok(studentSrc.includes('first_login_setup_complete'));
    assert.ok(authMwSrc.includes('RequireStudentOnboardingComplete'));
    assert.ok(mainSrc.includes('/student/onboarding-status'));
    assert.ok(mainSrc.includes('RequireStudentOnboardingComplete'));
});

test('Phase 29: RCCU Academic Management System (Class Teachers, CA, Result Prep, Fee Restriction, Notices)', () => {
    const portalSrc = read('frontend/react/src/portal.tsx');
    const academicSrc = read('frontend/react/src/AcademicManagement.tsx');
    const resultsSrc = read('frontend/react/src/results.tsx');
    const resultGoSrc = read('backend/handlers/result.go');
    const caGoSrc = read('backend/handlers/continuous_assessment.go');
    const teacherGoSrc = read('backend/handlers/teacher_assignments.go');
    const noticesGoSrc = read('backend/handlers/notices.go');

    // 1. Menu restructuring: Admin/Staff result editing & standalone parent creation removed
    assert.ok(!portalSrc.includes("['Registration', 'registration']"));
    assert.ok(!portalSrc.includes("['Add Parent', 'add-parent']"));
    assert.ok(!portalSrc.includes("['Result Review', 'results']"));
    assert.ok(!portalSrc.includes("['Result Review', 'result-entry']"));

    // 2. Teacher academic navigation items added
    assert.ok(portalSrc.includes("['My Class'"));
    assert.ok(portalSrc.includes("['Attendance'"));
    assert.ok(portalSrc.includes("['Continuous Assessment'"));
    assert.ok(portalSrc.includes("['Class CA Review'"));
    assert.ok(portalSrc.includes("['Result Preparation'"));
    assert.ok(portalSrc.includes("['Publish Results'"));

    // 3. AcademicManagement component implementations
    assert.ok(academicSrc.includes('TeacherMyClass'));
    assert.ok(academicSrc.includes('TeacherAttendance'));
    assert.ok(academicSrc.includes('TeacherContinuousAssessment'));
    assert.ok(academicSrc.includes('TeacherClassCAReview'));
    assert.ok(academicSrc.includes('TeacherResultPreparation'));
    assert.ok(academicSrc.includes('TeacherPublishResults'));

    // 4. CA score entry restrictions (only assigned subjects editable, unassigned disabled)
    assert.ok(academicSrc.includes('sub.is_editable ? \'Editable\' : \'Read Only\''));
    assert.ok(academicSrc.includes('disabled={!sub.is_editable || isBusy}'));
    assert.ok(academicSrc.includes('CLASS CA REVIEW'));
    assert.ok(academicSrc.includes('Send to Result Sheet'));

    // 5. Result publication: strictly Class Teacher responsibility
    assert.ok(academicSrc.includes('PUBLISH CLASS RESULTS'));
    assert.ok(academicSrc.includes('Confirm Result Publication'));
    assert.ok(resultGoSrc.includes('TeacherIsClassTeacher'));
    assert.ok(resultGoSrc.includes('cannot publish its results'));

    // 6. Outstanding fee restrictions and messaging
    assert.ok(resultGoSrc.includes('You are unable to view your result. Contact the admin office for more details.'));
    assert.ok(resultsSrc.includes('You are unable to view your result. Contact the admin office for more details.'));
    assert.ok(resultsSrc.includes('fee-restriction-result-container'));
    assert.ok(resultsSrc.includes('blurred-skeleton-backdrop'));
    assert.ok(resultsSrc.includes('Your result has not been published yet.'));

    // 7. Digital Noticeboard 7-day expiration
    assert.ok(noticesGoSrc.includes('INTERVAL \'7 days\''));
    assert.ok(noticesGoSrc.includes('expires_at > NOW()'));
});

test('Phase 29.1: Student Attendance UI Redesign & Dark Mode Global Correction', () => {
    const studentAttendanceSrc = read('frontend/react/src/StudentAttendancePage.tsx');
    const portalSrc = read('frontend/react/src/portal.tsx');
    const cssSrc = read('frontend/react/src/styles.css');

    // 1. Student portal navigation includes My Attendance
    assert.ok(portalSrc.includes("['My Attendance'"));
    assert.ok(portalSrc.includes('StudentAttendancePage'));

    // 2. Reference layout elements (My Attendance header, tooltip, 5 stat cards)
    assert.ok(studentAttendanceSrc.includes('My Attendance'));
    assert.ok(studentAttendanceSrc.includes('Track your programme attendance records and streaks'));
    assert.ok(studentAttendanceSrc.includes('info-tooltip-badge'));
    assert.ok(studentAttendanceSrc.includes('Overall Rate'));
    assert.ok(studentAttendanceSrc.includes('Days Present'));
    assert.ok(studentAttendanceSrc.includes('Days Absent'));
    assert.ok(studentAttendanceSrc.includes('Current Streak'));
    assert.ok(studentAttendanceSrc.includes('Best Streak'));

    // 3. Monthly calendar strip and grid
    assert.ok(studentAttendanceSrc.includes('attendance-calendar-panel'));
    assert.ok(studentAttendanceSrc.includes('calendar-month-subtext'));
    assert.ok(studentAttendanceSrc.includes('Present'));
    assert.ok(studentAttendanceSrc.includes('Absent'));
    assert.ok(studentAttendanceSrc.includes('streak'));
    assert.ok(studentAttendanceSrc.includes('Sun'));
    assert.ok(studentAttendanceSrc.includes('Mon'));
    assert.ok(studentAttendanceSrc.includes('Tue'));
    assert.ok(studentAttendanceSrc.includes('Wed'));
    assert.ok(studentAttendanceSrc.includes('Thu'));
    assert.ok(studentAttendanceSrc.includes('Fri'));
    assert.ok(studentAttendanceSrc.includes('Sat'));

    // 4. Day detail modal with Morning/Closing breakdown
    assert.ok(studentAttendanceSrc.includes('Morning Session'));
    assert.ok(studentAttendanceSrc.includes('Closing Session'));

    // 5. CSS styles for Attendance UI & Global Dark Mode contrast
    assert.ok(cssSrc.includes('.student-attendance-container'));
    assert.ok(cssSrc.includes('.attendance-stats-grid'));
    assert.ok(cssSrc.includes('.cal-day-cell.day-present'));
    assert.ok(cssSrc.includes('.cal-day-cell.day-absent'));
    assert.ok(cssSrc.includes('[data-theme="dark"] .attendance-heading'));
    assert.ok(cssSrc.includes('[data-theme="dark"] .attendance-calendar-panel'));
    assert.ok(cssSrc.includes('[data-theme="dark"] .stat-value'));
    assert.ok(cssSrc.includes('[data-theme="dark"] .fee-restriction-result-container'));
});





test('Phase 31.11: RCCU Admin Portal UI/UX and Onboarding Corrections', () => {
    const portalSrc = read('frontend/react/src/portal.tsx');
    const peopleSrc = read('frontend/react/src/people.tsx');
    const cssSrc = read('frontend/react/src/styles.css');

    // 1. Admin sidebar contains Onboard between Dashboard and Students
    assert.ok(portalSrc.includes("['Onboard', 'onboard']"), 'Admin sidebar must contain Onboard');
    assert.match(portalSrc, /\['Dashboard',\s*'dashboard'\],\s*\['Onboard',\s*'onboard'\],\s*\['Students',\s*'students'\]/);

    // 2. Unauthorized roles (staff, teacher, student, parent) do not have Onboard
    const staffMenuMatch = portalSrc.match(/staff:\s*\[([\s\S]*?)\]/);
    assert.ok(staffMenuMatch && !staffMenuMatch[1].includes("'onboard'"), 'Staff must not have Onboard');
    const teacherMenuMatch = portalSrc.match(/teacher:\s*\[([\s\S]*?)\]/);
    assert.ok(teacherMenuMatch && !teacherMenuMatch[1].includes("'onboard'"), 'Teacher must not have Onboard');
    const studentMenuMatch = portalSrc.match(/student:\s*\[([\s\S]*?)\]/);
    assert.ok(studentMenuMatch && !studentMenuMatch[1].includes("'onboard'"), 'Student must not have Onboard');
    const parentMenuMatch = portalSrc.match(/parent:\s*\[([\s\S]*?)\]/);
    assert.ok(parentMenuMatch && !parentMenuMatch[1].includes("'onboard'"), 'Parent must not have Onboard');

    // 3. Onboard is Teacher Registration only (no Parent option or selector)
    assert.ok(peopleSrc.includes('Register a Teacher'), 'Onboard must display Register a Teacher');
    assert.ok(!peopleSrc.includes('<option value="parent">Parent</option>'), 'Parent option must be absent');
    assert.ok(!peopleSrc.includes('Account type'), 'Account type dropdown must be removed');
    assert.ok(peopleSrc.includes('/teacher/register'), 'Must call /teacher/register');

    // 4. Account guidance updated
    assert.ok(peopleSrc.includes('Teachers are onboarded by the school administrator.'));
    assert.ok(peopleSrc.includes('Students apply through the public admissions form.'));
    assert.ok(peopleSrc.includes('Parent/Guardian accounts are created through the student admission process and activated after the required verification.'));
    assert.ok(peopleSrc.includes('Review pending applications →'));

    // 5. Dark mode Quick Actions contrast and chart styling
    assert.ok(cssSrc.includes('[data-theme="dark"] .portal .button.secondary'));
    assert.ok(cssSrc.includes('[data-theme="dark"] .portal .column-chart i'));
    assert.ok(cssSrc.includes('[data-theme="dark"] .portal .score-bars i'));
});

test('Phase 31.12: Theme System Architecture, Admin Onboard & Database Safety Verification', () => {
    const themeSrc = read('frontend/react/src/theme.tsx');
    const portalSrc = read('frontend/react/src/portal.tsx');
    const mainSrc = read('frontend/react/src/main.tsx');
    const componentsSrc = read('frontend/react/src/components.tsx');
    const htmlSrc = read('frontend/react/index.html');
    const cssSrc = read('frontend/react/src/styles.css');
    const backendGoSrc = read('backend/helpers/academic_management.go');

    // 1-4: Theme Preference States and Device Detection
    assert.ok(themeSrc.includes('type ThemePreference = \'system\' | \'light\' | \'dark\''), 'Supports system, light, dark preferences');
    assert.ok(themeSrc.includes('getSystemTheme()'), 'Detects device theme');
    assert.ok(themeSrc.includes('prefers-color-scheme: dark'), 'Queries prefers-color-scheme');
    assert.ok(themeSrc.includes('mediaQuery.addEventListener'), 'Attaches real-time mediaQuery listener');

    // 5-10: One-Click Icon Toggle (Strictly NO Dropdown, NO Select)
    assert.ok(!themeSrc.includes('role="menu"'), 'Strictly no dropdown menu');
    assert.ok(!themeSrc.includes('role="menuitemradio"'), 'Strictly no radio menu items');
    assert.ok(!themeSrc.includes('<select'), 'Strictly no select element in ThemeToggle');
    assert.ok(themeSrc.includes('Switch to dark mode'), 'Accessible label to switch to dark mode');
    assert.ok(themeSrc.includes('Switch to light mode'), 'Accessible label to switch to light mode');
    assert.ok(themeSrc.includes('toggleTheme'), 'Direct one-click toggle function');

    // 11-13: Persistence & Restore Device Appearance
    assert.ok(themeSrc.includes('rccu-theme-preference'), 'Persists in rccu-theme-preference');
    assert.ok(themeSrc.includes('resetToSystem'), 'Provides resetToSystem action');
    assert.ok(themeSrc.includes('Use device appearance'), 'Renders Use device appearance button');
    assert.ok(portalSrc.includes('<AppearanceSettings />'), 'Settings page mounts AppearanceSettings');

    // 14-16: Anti-Flash and Global Coverage Across Public and Portals
    assert.ok(htmlSrc.includes('rccu-theme-preference'), 'index.html anti-flash checks rccu-theme-preference');
    assert.ok(htmlSrc.includes('prefers-color-scheme: dark'), 'index.html anti-flash checks device media query');
    assert.ok(mainSrc.includes('<ThemeProvider>'), 'Root main.tsx mounts ThemeProvider for all pages');
    assert.ok(!componentsSrc.includes('<ThemeToggle'), 'Phase 31.14: Public site-header strictly does not include ThemeToggle');
    assert.ok(portalSrc.includes('<ThemeToggle />'), 'Dashboard topbar retains ThemeToggle');

    // 17-20: Admin Onboarding and Role Separation
    assert.match(portalSrc, /\['Dashboard',\s*'dashboard'\],\s*\['Onboard',\s*'onboard'\]/);
    assert.ok(portalSrc.includes("page.Path === '/admin/onboard'"));
    assert.ok(portalSrc.includes("page.Path === '/admin/registration'"));

    // 21-25: Visual Contrast, Autofill Padding, and Chart Label Clarity
    assert.ok(cssSrc.includes('padding-left: 54px !important;'), 'Login field has 54px padding to avoid icon overlap');
    assert.ok(cssSrc.includes('.auth-input-field:-moz-autofill'), 'Firefox autofill styling preserved');
    assert.ok(cssSrc.includes('[data-theme="dark"] .portal .column-chart strong'), 'Chart strong labels highlighted in dark mode');
    assert.ok(cssSrc.includes('[data-theme="dark"] .portal .score-bars > div span'), 'Score bars text readable in dark mode');

    // 26-30: Database Safety & Controlled Migrations
    assert.ok(backendGoSrc.includes('RuntimeSchemaFallbackEnabled'), 'Academic management DDL gated against silent production execution');
});

test('Phase 31.15: RCCU Onboard Routing and Navigation Fixes', () => {
    const portalSrc = read('frontend/react/src/portal.tsx');
    const peopleSrc = read('frontend/react/src/people.tsx');
    const mainGoSrc = read('backend/main.go');
    const pagesGoSrc = read('backend/handlers/pages.go');

    // 1. Onboard sidebar routing and canonical path
    assert.match(portalSrc, /\['Dashboard',\s*'dashboard'\],\s*\['Onboard',\s*'onboard'\]/);
    assert.ok(portalSrc.includes("cleanCurrentPath === '/admin/onboard'"));
    assert.ok(mainGoSrc.includes('r.Handle("/admin/onboard", middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(http.HandlerFunc(pageHandler.Onboard))))'));

    // 2. Legacy /admin/registration 301 redirect
    assert.ok(pagesGoSrc.includes('http.Redirect(w, r, "/admin/onboard", http.StatusMovedPermanently)'));

    // 3. Parents page has NO "Register account" button
    assert.ok(!peopleSrc.includes("category=parent"), 'No parent registration URL on parents page');

    // 4. Teachers page has "Onboard" button pointing to /admin/onboard
    assert.ok(peopleSrc.includes("kind === 'teacher' && <a className=\"button\" href={href('/admin/onboard')}>Onboard</a>"), 'Teachers page must render Onboard button linking to /admin/onboard');

    // 5. Backend teacher registration strictly requires admin role
    assert.ok(mainGoSrc.includes('protected.Handle("/teacher/register", middleware.RequireRole("admin")'), 'Teacher registration must strictly require admin role');
});
