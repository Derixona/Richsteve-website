import test from 'node:test';
import assert from 'node:assert';
import fs from 'node:fs';
import path from 'node:path';

function read(rel) {
    return fs.readFileSync(path.resolve(process.cwd(), rel), 'utf8');
}

test('Phase 31.29: Mobile Navigation implementation & keyboard/outside-click safeguards', () => {
    const compSrc = read('src/components.tsx');
    const cssSrc = read('src/styles.css');

    // 1. Desktop & Mobile Media Query rules
    assert.ok(cssSrc.includes('@media (min-width: 901px)'), 'Desktop navigation media query exists');
    assert.ok(cssSrc.includes('@media (max-width: 900px)'), 'Mobile navigation media query exists');

    // 2. Mobile navigation hidden by default
    assert.ok(cssSrc.includes('.site-header nav {\n    display: none !important;'), 'Mobile nav is hidden by default');

    // 3. MENU button visible on mobile and hidden on desktop
    assert.ok(cssSrc.includes('.menu-toggle {\n    display: none !important;'), 'Menu toggle is hidden on desktop');
    assert.ok(cssSrc.includes('.menu-toggle {\n    display: inline-flex !important;'), 'Menu toggle is visible on mobile');

    // 4. Mobile dropdown drawer opens when open class is applied
    assert.ok(cssSrc.includes('.site-header nav.open {\n    display: flex !important;\n    flex-direction: column !important;'), 'Mobile nav opens as column dropdown/drawer');
    assert.ok(cssSrc.includes('z-index: 101 !important;'), 'High z-index ensures menu does not appear behind page elements');

    // 5. Accessibility and interaction handlers in components.tsx
    assert.ok(compSrc.includes('aria-expanded={open}'), 'Menu toggle has aria-expanded');
    assert.ok(compSrc.includes("aria-controls=\"navigation\""), 'Menu toggle controls navigation');
    assert.ok(compSrc.includes("e.key === 'Escape'"), 'Escape key handler closes menu');
    assert.ok(compSrc.includes("pointerdown"), 'Pointerdown listener detects outside clicks');
    assert.ok(compSrc.includes("mobile-nav-backdrop"), 'Backdrop element exists for mobile menu');

    // 6. Navigation links exist: Home, About, Academics, Admissions, Gallery, Contact, Login, Apply Now
    const requiredLabels = ['Home', 'About', 'Academics', 'Admissions', 'Gallery', 'Contact', 'Login'];
    for (const label of requiredLabels) {
        assert.ok(compSrc.includes(`'${label}'`), `Layout navigation contains ${label}`);
    }
    assert.ok(compSrc.includes("href={href('/apply')}"), 'Layout navigation contains dedicated Apply Now link');
});

test('Phase 31.29: Dedicated Student Application Page (/apply and /register)', () => {
    const mainSrc = read('src/main.tsx');
    const publicPagesSrc = read('src/PublicPages.tsx');

    // 1. Dedicated ApplyPage component exists
    assert.ok(mainSrc.includes('export function ApplyPage()'), 'ApplyPage component exists');
    assert.ok(mainSrc.includes('case \'/apply\':'), 'App routes /apply to ApplyPage');
    assert.ok(mainSrc.includes('case \'/register\':'), 'App routes /register to ApplyPage');

    // 2. Page title and intro
    assert.ok(mainSrc.includes('Apply to Richsteve Academy'), 'ApplyPage has correct title');
    assert.ok(mainSrc.includes('public-apply-banner'), 'ApplyPage contains admission session banner');

    // 3. Reuses existing Registration form
    assert.ok(mainSrc.includes('<Registration />'), 'ApplyPage reuses official Registration component');

    // 4. Homepage no longer contains the embedded registration form in Home()
    const homeFnMatch = mainSrc.match(/function Home\(\) \{([\s\S]*?)\nfunction Gallery\(\)/);
    assert.ok(homeFnMatch, 'Found Home function');
    const homeFnBody = homeFnMatch[1];
    assert.ok(!homeFnBody.includes('<Registration />'), 'Embedded Registration component removed from Home()');
});

test('Phase 31.29: Homepage statistics counters removed from public Home', () => {
    const mainSrc = read('src/main.tsx');
    const pagesGo = read('../../backend/handlers/pages.go');

    // 1. Home() no longer renders <section className="stats">
    const homeFnMatch = mainSrc.match(/function Home\(\) \{([\s\S]*?)\nfunction Gallery\(\)/);
    assert.ok(homeFnMatch, 'Found Home function');
    const homeFnBody = homeFnMatch[1];
    assert.ok(!homeFnBody.includes('className="stats"'), 'Stats section removed from Home()');
    assert.ok(!homeFnBody.includes('page.TotalStudents'), 'TotalStudents removed from Home()');
    assert.ok(!homeFnBody.includes('page.TotalTeachers'), 'TotalTeachers removed from Home()');
    assert.ok(!homeFnBody.includes('page.TotalParents'), 'TotalParents removed from Home()');

    // 2. PageHandler.Home in Go backend removed SELECT COUNT(*) query
    const homeHandlerMatch = pagesGo.match(/func \(h \*PageHandler\) Home\([\s\S]*?\n\}/);
    assert.ok(homeHandlerMatch, 'Found PageHandler.Home');
    assert.ok(!homeHandlerMatch[0].includes('SELECT COUNT(*) FROM students'), 'COUNT(*) query removed from PageHandler.Home');
});

test('Phase 31.29: Dedicated Information Pages implementation and SEO metadata', () => {
    const publicPagesSrc = read('src/PublicPages.tsx');
    const mainSrc = read('src/main.tsx');

    // 1. All required page components exist
    const requiredPages = [
        'AboutPage',
        'QualityEducationPage',
        'ExperiencedTeachersPage',
        'SafeEnvironmentPage',
        'HolisticDevelopmentPage',
        'AcademicsOverviewPage',
        'EarlyYearsPage',
        'PrimaryPage',
        'JuniorSecondaryPage',
        'SeniorSecondaryPage',
        'AdmissionsPage',
        'ContactPage'
    ];
    for (const pageName of requiredPages) {
        assert.ok(publicPagesSrc.includes(`export function ${pageName}`), `PublicPages.tsx exports ${pageName}`);
        assert.ok(mainSrc.includes(`<${pageName} />`), `main.tsx mounts <${pageName} />`);
    }

    // 2. SEO Helper updates document.title, description, and canonical
    assert.ok(publicPagesSrc.includes('document.title = `${title} · Richsteve Academy`'), 'SEO helper updates document.title');
    assert.ok(publicPagesSrc.includes('canonical.setAttribute(\'href\', `https://richsteveschool.com.ng${canonicalPath}`)'), 'SEO helper sets official domain canonical link');

    // 3. Official School Mottos preserved on About page
    assert.ok(publicPagesSrc.includes('Train Up a Child'), 'Motto "Train Up a Child" present');
    assert.ok(publicPagesSrc.includes('Enhancing Human Dignity'), 'Motto "Enhancing Human Dignity" present');
});

test('Phase 31.29: Go Backend Public Route Registration and React Shell Serving', () => {
    const reactPageGo = read('../../backend/handlers/react_page.go');
    const mainGo = read('../../backend/main.go');

    const expectedRoutes = [
        '/about',
        '/quality-education',
        '/experienced-teachers',
        '/safe-environment',
        '/holistic-development',
        '/academics',
        '/academics/early-years',
        '/academics/primary',
        '/academics/junior-secondary',
        '/academics/senior-secondary',
        '/admissions',
        '/apply',
        '/register',
        '/gallery',
        '/contact',
        '/feedback',
        '/login'
    ];

    for (const r of expectedRoutes) {
        assert.ok(reactPageGo.includes(`"${r}"`), `isPublicReactRoute in react_page.go contains ${r}`);
        assert.ok(mainGo.includes(`"${r}"`), `main.go registers public route ${r}`);
    }
});

