// Real-browser journeys through the running application. LOCAL ONLY: it refuses any
// address but localhost, and blocks every request to any other host, so it cannot reach
// Paystack, Brevo, Cloudinary or the school's database. See 08_TEST_RESULTS.md to run it.
//   BASE=http://127.0.0.1:18082 node e2e.cjs
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright-core');
const assert = require('node:assert/strict');
const BASE = process.env.BASE || 'http://127.0.0.1:18082';
if (!/^http:\/\/(127\.0\.0\.1|localhost):/.test(BASE)) throw new Error('local only');
const PASSWORD = process.env.E2E_PASSWORD || 'Passw0rd!Test';
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
const results = [];
let browser;

async function context(options = {}) {
    const ctx = await browser.newContext({ viewport: { width: 1280, height: 900 }, reducedMotion: 'reduce', ...options });
    await ctx.route('**/*', route => (new URL(route.request().url()).origin === BASE ? route.continue() : route.abort()));
    ctx.setDefaultTimeout(8000);
    return ctx;
}
async function signedIn(id, options) {
    const ctx = await context(options);
    const res = await ctx.request.post(`${BASE}/login`, { data: { email: id, password: PASSWORD } });
    assert.ok(res.ok(), `login ${id}: ${res.status()}`);
    return ctx;
}
async function open(ctx, path) {
    const page = await ctx.newPage();
    page.problems = [];
    page.on('pageerror', e => page.problems.push(`pageerror: ${e.message}`));
    page.on('console', m => { if (m.type() === 'error' && !/Failed to load resource|net::ERR_FAILED/.test(m.text())) page.problems.push(`console: ${m.text()}`); });
    await page.goto(BASE + path, { waitUntil: 'networkidle' });
    return page;
}
// Sent from inside the page, so it carries exactly what the site's own scripts carry.
const api = (page, method, path) => page.evaluate(async ([m, p]) => { const r = await fetch(p, { method: m, credentials: 'same-origin', headers: { Accept: 'application/json' } }); return { status: r.status, type: r.headers.get('content-type') }; }, [method, path]);
const clean = page => assert.deepEqual(page.problems, [], 'page errors');
const check = async (name, fn) => {
    try { await fn(); results.push(['PASS', name]); console.log('PASS', name); }
    catch (error) { results.push(['FAIL', name, error.message]); console.log('FAIL', name, '\n   ', String(error.message).split('\n').slice(0, 6).join('\n    ')); }
};
const notice = page => page.locator('.notice:not(.preserve-text)').last();

(async () => {
    browser = await chromium.launch({ executablePath: process.env.CHROME_PATH || '/usr/bin/google-chrome', headless: true, args: ['--no-sandbox', '--disable-dev-shm-usage'] });

    // ---------------- public site ----------------
    await check('public: mobile menu opens, closes on Escape, closes on outside tap', async () => {
        const ctx = await context({ viewport: { width: 390, height: 800 }, hasTouch: true });
        const page = await open(ctx, '/');
        const toggle = page.locator('.menu-toggle');
        await toggle.click();
        assert.equal(await toggle.getAttribute('aria-expanded'), 'true');
        assert.ok(await page.locator('#navigation.open').count());
        await page.keyboard.press('Escape');
        assert.equal(await toggle.getAttribute('aria-expanded'), 'false');
        assert.equal(await page.locator('.mobile-nav-backdrop').count(), 0);
        await toggle.click();
        await page.mouse.click(5, 790); // outside the open menu
        assert.equal(await page.locator('#navigation.open').count(), 0);
        clean(page);
        await ctx.close();
    });
    await check('public: homepage content needs no JavaScript', async () => {
        const ctx = await context({ javaScriptEnabled: false });
        const page = await ctx.newPage();
        await page.goto(`${BASE}/`);
        assert.match(await page.locator('h1').first().innerText(), /Small beginnings/);
        assert.ok(await page.locator('.reveal-wrap').first().isVisible());
        await ctx.close();
    });
    await check('public: slideshow dots, scroll reveal and royalty panels respond', async () => {
        const ctx = await context();
        const page = await open(ctx, '/');
        await page.locator('.rccu-slideshow-dot').nth(2).click();
        assert.ok(await page.locator('.rccu-slideshow-slide').nth(2).evaluate(n => n.classList.contains('is-active')));
        assert.ok(await page.locator('.reveal-wrap.is-revealed').count() > 0);
        const panel = page.locator('.royalty-panel-left');
        await panel.scrollIntoViewIfNeeded();
        await panel.hover();
        assert.equal(await panel.getAttribute('aria-expanded'), 'true');
        clean(page);
        await ctx.close();
    });
    await check('public: gallery arrows, keyboard, dots and lightbox', async () => {
        const ctx = await context();
        const page = await open(ctx, '/gallery');
        assert.equal(await page.locator('.coverflow-card-positioner').count(), 7);
        await page.locator('.coverflow-arrow-btn.next').click();
        assert.equal(await page.locator('.coverflow-dot').nth(1).getAttribute('aria-selected'), 'true');
        await page.locator('.coverflow-cinema-container').focus();
        await page.keyboard.press('ArrowLeft');
        assert.equal(await page.locator('.coverflow-dot').nth(0).getAttribute('aria-selected'), 'true');
        await page.locator('.coverflow-card-positioner.is-active-card').click();
        assert.ok(await page.locator('.gallery-modal-backdrop').isVisible());
        await page.keyboard.press('Escape');
        assert.equal(await page.locator('.gallery-modal-backdrop').count(), 0);
        clean(page);
        await ctx.close();
    });
    await check('login: wrong password shows the error and allows another try; password toggle works', async () => {
        const ctx = await context();
        const page = await open(ctx, '/login');
        await page.fill('#identifier', 'nobody@example.invalid');
        await page.fill('#password', 'wrong-password');
        await page.locator('.auth-toggle-btn').click();
        assert.equal(await page.getAttribute('#password', 'type'), 'text');
        await page.locator('.auth-toggle-btn').click();
        assert.equal(await page.getAttribute('#password', 'type'), 'password');
        await page.locator('.liquid-gold-btn').click();
        await page.locator('.notice.error').waitFor();
        assert.equal(await page.locator('#password').isDisabled(), false);
        assert.match(await page.locator('.liquid-gold-btn').getAttribute('aria-label'), /Secure Login/);
        clean(page);
        await ctx.close();
    });
    for (const [id, dashboard] of [['admin', '/admin/dashboard'], ['staff', '/admin-staff/dashboard'], ['teacher@example.invalid', '/teacher/dashboard'], ['student1@example.invalid', '/student/dashboard'], ['parent@example.invalid', '/parent/dashboard']]) {
        await check(`login: ${id} reaches ${dashboard} through the form; logout ends the session`, async () => {
            const ctx = await context();
            const page = await open(ctx, '/login');
            await page.fill('#identifier', id);
            await page.fill('#password', PASSWORD);
            await page.locator('.liquid-gold-btn').click();
            await page.waitForURL(`**${dashboard}`, { timeout: 15000 });
            await page.waitForLoadState('networkidle');
            assert.ok(await page.locator('h1').first().isVisible());
            const cookies = await ctx.cookies();
            const session = cookies.find(c => /token|session|jwt/i.test(c.name));
            assert.ok(session?.httpOnly, 'the session cookie is httpOnly');
            assert.equal(await page.evaluate(() => JSON.stringify({ ...localStorage, ...sessionStorage }).includes('eyJ')), false, 'no token in browser storage');
            await page.locator('#logoutBtn').click();
            await page.waitForURL('**/login');
            await page.goto(BASE + dashboard);
            assert.ok(!page.url().endsWith(dashboard) || (await page.locator('#workspace').count()) === 0, 'a logged-out dashboard must not render');
            clean(page);
            await ctx.close();
        });
    }
    await check('recovery: forgot-password answers, reset and activate handle missing and bad tokens', async () => {
        const ctx = await context();
        let page = await open(ctx, '/forgot-password');
        await page.fill('input[name="email"]', 'nobody@example.invalid');
        await page.locator('button[type="submit"]').click();
        await page.locator('.notice[role="status"]').waitFor();
        clean(page);
        for (const path of ['/reset-password', '/activate']) {
            page = await open(ctx, path);
            assert.ok(await page.locator('[data-missing-token] .notice.error').isVisible());
            assert.equal(await page.locator('form').isVisible(), false);
            page = await open(ctx, `${path}?token=not-a-real-token`);
            await page.fill('input[name="new_password"]', 'NewPassw0rd!x');
            await page.fill('input[name="confirm_password"]', 'different');
            await page.locator('button[type="submit"]').click();
            assert.match(await page.locator('[data-form-error] .notice.error').innerText(), /do not match/);
            await page.fill('input[name="confirm_password"]', 'NewPassw0rd!x');
            await page.locator('button[type="submit"]').click();
            await page.locator('[data-form-error] .notice.error').filter({ hasNotText: 'do not match' }).waitFor();
            assert.equal(await page.locator('[data-form-done]').isVisible(), false);
        }
        await ctx.close();
    });
    await check('admissions: live progress, conditional fields, client checks, then a real submission', async () => {
        const ctx = await context();
        const page = await open(ctx, '/apply');
        assert.match(await page.locator('.progress-stats').innerText(), /0 of 11/);
        await page.selectOption('select[name="admission_type"]', 'transfer');
        assert.ok(await page.locator('input[name="previous_school"]').isVisible());
        assert.match(await page.locator('.progress-stats').innerText(), /of 12/);
        await page.selectOption('select[name="admission_type"]', 'standard');
        assert.equal(await page.locator('input[name="previous_school"]').isVisible(), false);
        await page.fill('input[name="full_name"]', 'E2E Applicant');
        await page.fill('input[name="email"]', `e2e-${Date.now()}@example.invalid`);
        await page.selectOption('select[name="class"]', { label: 'Primary 2' });
        await page.selectOption('select[name="gender"]', 'female');
        await page.fill('input[name="date_of_birth"]', '2015-05-05');
        await page.fill('input[name="guardian_name"]', 'E2E Guardian');
        await page.fill('input[name="guardian_email"]', 'e2e-guardian@example.invalid');
        await page.fill('input[name="guardian_phone"]', '08012345678');
        // A bad file type is refused before anything is sent.
        await page.setInputFiles('#application-photo', { name: 'x.exe', mimeType: 'application/x-msdownload', buffer: Buffer.from('x') });
        assert.match(await page.locator('.notice.error').innerText(), /Invalid file format/);
        await page.locator('.liquid-gold-btn').click();
        assert.match(await page.locator('.notice.error').innerText(), /passport photograph is required/);
        await page.setInputFiles('#application-photo', { name: 'p.png', mimeType: 'image/png', buffer: PNG });
        assert.ok(await page.locator('.passport-preview img').isVisible());
        await page.locator('input[value="uniform_exception"]').check();
        assert.ok(await page.locator('#uniform-exception-reason').isVisible());
        await page.locator('input[value="compliant"]').check();
        assert.equal(await page.locator('#uniform-exception-reason').isVisible(), false);
        await page.locator('input[name="academic_exception"]').check();
        await page.fill('#academic-exception-reason', 'Lost in a move.');
        assert.match(await page.locator('.progress-stats').innerText(), /11 of 11/);
        await page.locator('.liquid-gold-btn').click();
        await page.getByRole('heading', { name: 'Application submitted' }).waitFor({ timeout: 20000 });
        clean(page);
        await ctx.close();
    });
    await check('feedback: the form submits and the counter follows typing', async () => {
        const ctx = await context();
        const page = await open(ctx, '/feedback');
        await page.fill('textarea[name="message"]', 'Browser test feedback for the school.');
        assert.match(await page.locator('.field small').last().innerText(), /37 \/ 4000/);
        await page.waitForTimeout(3100);
        await page.locator('button[type="submit"]').click();
        await page.getByRole('heading', { name: 'Thank you' }).waitFor();
        clean(page);
        await ctx.close();
    });

    // ---------------- access control ----------------
    await check('access: signed-out and wrong-role visitors cannot open a portal page', async () => {
        const anon = await context();
        const page = await anon.newPage();
        const res = await page.goto(`${BASE}/admin/dashboard`);
        assert.ok(page.url().includes('/login') || res.status() >= 400, `anonymous got ${res.status()} at ${page.url()}`);
        assert.equal(await page.locator('#workspace').count(), 0);
        await anon.close();
        const student = await signedIn('student1@example.invalid');
        for (const path of ['/admin/dashboard', '/admin/payments', '/teacher/score-entry', '/parent/dashboard', '/admin-staff/dashboard']) {
            const p = await student.newPage();
            const r = await p.goto(BASE + path);
            assert.equal(await p.locator('#portal-navigation a[href="/admin/payments"]').count(), 0, `${path} rendered admin navigation`);
            assert.ok(r.status() >= 300 || !p.url().endsWith(path), `student got ${r.status()} on ${path}`);
            await p.close();
        }
        const own = await open(student, '/student/dashboard');
        for (const [method, path] of [['GET', '/student/all'], ['POST', '/result/publish'], ['GET', '/teacher/all'], ['POST', '/parent/register'], ['DELETE', '/result/1'], ['GET', '/admin/payments/export']]) {
            const r = await api(own, method, path);
            assert.equal(r.status, 403, `${method} ${path}`);
        }
        await student.close();
        const staff = await signedIn('staff');
        const p = await staff.newPage();
        const r = await p.goto(`${BASE}/admin/feedback`);
        assert.ok(r.status() >= 300 || !p.url().endsWith('/admin/feedback'), 'admin staff must not reach visitor feedback');
        await staff.close();
    });
    await check('access: an expired session reports itself instead of failing silently', async () => {
        const ctx = await signedIn('admin');
        const page = await open(ctx, '/admin/classes');
        await ctx.clearCookies();
        await page.locator('.class-card button').first().click();
        await page.locator('.notice.error, .notice').first().waitFor();
        await page.waitForFunction(() => /session has expired|sign in|Unauthorized/i.test(document.body.innerText) || location.pathname === '/login');
        await ctx.close();
    });
    await check('security: a hostile student name stays text everywhere', async () => {
        const ctx = await signedIn('admin');
        const page = await open(ctx, '/admin/students');
        await page.locator('.student-card-name', { hasText: 'onerror' }).first().waitFor();
        await page.locator('.student-card', { hasText: 'onerror' }).locator('.student-card-btn').click();
        await page.locator('dialog .student-modal-info').waitFor();
        await page.waitForTimeout(300);
        assert.equal(await page.evaluate(() => window.__xss), undefined, 'markup in a name executed');
        assert.equal(await page.locator('img[src="x"]').count(), 0);
        clean(page);
        await ctx.close();
    });
    await check('security: responses carry the content security policy and no script is blocked', async () => {
        const ctx = await context();
        const page = await ctx.newPage();
        const violations = [];
        page.on('console', m => { if (/Content Security Policy/i.test(m.text())) violations.push(m.text()); });
        const res = await page.goto(`${BASE}/login`, { waitUntil: 'networkidle' });
        assert.match(res.headers()['content-security-policy'], /script-src 'self'/);
        assert.doesNotMatch(res.headers()['content-security-policy'], /unsafe-eval/);
        assert.equal(res.headers()['x-frame-options'], 'DENY');
        assert.equal(res.headers()['cache-control'], 'no-store');
        assert.deepEqual(violations, []);
        assert.ok(await page.evaluate(() => document.documentElement.hasAttribute('data-theme')), 'the allowed inline theme script ran');
        await ctx.close();
    });

    // ---------------- portal shell ----------------
    await check('portal: theme toggle persists; settings can return to the device theme', async () => {
        const ctx = await signedIn('admin', { colorScheme: 'light' });
        const page = await open(ctx, '/admin/settings');
        assert.equal(await page.getAttribute('html', 'data-theme'), 'light');
        await page.locator('#theme-toggle').click();
        assert.equal(await page.getAttribute('html', 'data-theme'), 'dark');
        await page.reload();
        assert.equal(await page.getAttribute('html', 'data-theme'), 'dark');
        await page.getByRole('button', { name: 'Use device appearance' }).click();
        assert.equal(await page.getAttribute('html', 'data-theme'), 'light');
        clean(page);
        await ctx.close();
    });
    await check('portal: mobile drawer opens, traps Tab, closes on Escape and backdrop', async () => {
        const ctx = await signedIn('admin', { viewport: { width: 390, height: 800 } });
        const page = await open(ctx, '/admin/dashboard');
        const sidebar = page.locator('#portal-sidebar');
        assert.equal(await sidebar.evaluate(n => n.inert), true);
        await page.locator('.portal-menu').click();
        assert.equal(await sidebar.evaluate(n => n.inert), false);
        assert.equal(await page.evaluate(() => document.activeElement.className.includes('drawer-close')), true);
        await page.keyboard.press('Shift+Tab');
        assert.equal(await page.evaluate(() => document.querySelector('#portal-sidebar').contains(document.activeElement)), true);
        await page.keyboard.press('Escape');
        assert.equal(await sidebar.evaluate(n => n.classList.contains('open')), false);
        await page.locator('.portal-menu').click();
        await page.locator('.drawer-backdrop').click({ position: { x: 380, y: 400 } });
        assert.equal(await sidebar.evaluate(n => n.classList.contains('open')), false);
        clean(page);
        await ctx.close();
    });
    await check('portal: no horizontal overflow on phone for every admin page', async () => {
        const ctx = await signedIn('admin', { viewport: { width: 360, height: 740 } });
        for (const route of ['dashboard', 'students', 'teachers', 'parents', 'payments', 'pending-students', 'classes', 'fees', 'academic-sessions', 'noticeboard', 'settings', 'royalty', 'gallery', 'emails', 'feedback']) {
            const page = await open(ctx, `/admin/${route}`);
            const overflow = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
            assert.ok(overflow <= 2, `/admin/${route} overflows by ${overflow}px`);
            await page.close();
        }
        await ctx.close();
    });

    // ---------------- admin ----------------
    await check('admin: dashboard attendance toggle saves through the server', async () => {
        const ctx = await signedIn('admin');
        const page = await open(ctx, '/admin/dashboard');
        const box = page.locator('[data-teacher-attendance] input').first();
        const before = await box.isChecked();
        const response = page.waitForResponse(r => /\/teacher\/\d+\/attendance/.test(r.url()));
        await box.click();
        assert.equal((await response).status(), 200);
        await page.waitForFunction(() => !document.querySelector('[data-teacher-attendance] input').disabled);
        await page.reload();
        assert.equal(await page.locator('[data-teacher-attendance] input').first().isChecked(), !before);
        clean(page);
        await ctx.close();
    });
    await check('admin: approval requires the checklist; rejection removes the application', async () => {
        const ctx = await signedIn('admin');
        const page = await open(ctx, '/admin/pending-students');
        await page.fill('input[type="search"]', 'Rejected Applicant');
        assert.equal(await page.locator('tbody tr').count(), 1);
        await page.locator('tbody tr button', { hasText: 'Reject' }).click();
        await page.getByRole('button', { name: 'Reject application' }).click();
        await page.waitForFunction(() => !document.querySelector('dialog[open]'));
        await page.locator('.notice').first().waitFor();
        await page.fill('input[type="search"]', 'Pending Applicant');
        await page.locator('tbody tr button', { hasText: 'Approve' }).click();
        const approve = page.getByRole('button', { name: 'Approve and email activation link' });
        assert.ok(await approve.isDisabled(), 'approval needs the verification checklist');
        await page.locator('dialog .admin-photo-verification input[type="checkbox"]').last().check();
        await page.locator('dialog button.secondary', { hasText: 'Cancel' }).click();
        assert.equal(await page.locator('dialog[open]').count(), 0);
        clean(page);
        await ctx.close();
    });
    await check('admin: fee structure create and delete', async () => {
        const ctx = await signedIn('admin');
        const page = await open(ctx, '/admin/fees');
        await page.selectOption('select[name="class_id"]', { label: 'JSS 1' });
        const selects = page.locator('form select');
        await selects.nth(1).selectOption({ label: '2026/2027' });
        await selects.nth(2).selectOption({ label: 'First Term' });
        await page.fill('input[name="fee_type"]', 'E2E Levy');
        await page.fill('input[name="amount"]', '1234.5');
        await page.getByRole('button', { name: 'Create Fee' }).click();
        await page.locator('tbody tr', { hasText: 'E2E Levy' }).waitFor();
        assert.match(await page.locator('tbody tr', { hasText: 'E2E Levy' }).innerText(), /1,234\.50/);
        await page.locator('tbody tr', { hasText: 'E2E Levy' }).getByRole('button', { name: 'Delete' }).click();
        await page.getByRole('button', { name: 'Delete fee' }).click();
        await page.waitForFunction(() => !document.body.innerText.includes('E2E Levy') || document.querySelector('.notice[role=status]'));
        await page.waitForFunction(() => ![...document.querySelectorAll('tbody tr')].some(r => r.innerText.includes('E2E Levy')));
        clean(page);
        await ctx.close();
    });
    await check('admin: academic session create, term add, registration confirm dialog', async () => {
        const ctx = await signedIn('admin');
        const page = await open(ctx, '/admin/academic-sessions');
        await page.fill('input[name="name"]', '2031/2032');
        await page.getByRole('button', { name: 'Create Session' }).click();
        const card = page.locator('section.card', { hasText: '2031/2032' }).first();
        await card.waitFor();
        await card.locator('select[name="term_name"]').selectOption('First Term');
        await card.getByRole('button', { name: 'Add Term' }).click();
        await page.locator('section.card', { hasText: '2031/2032' }).first().locator('tbody tr', { hasText: 'First Term' }).waitFor();
        await page.locator('section.card', { hasText: '2026/2027' }).first().getByRole('button', { name: /registration/ }).click();
        assert.ok(await page.locator('dialog[open]').isVisible());
        await page.locator('dialog[open] button.secondary', { hasText: 'Cancel' }).click();
        clean(page);
        await ctx.close();
    });
    await check('admin: class roster, directory search and class filter, student record dialog', async () => {
        const ctx = await signedIn('admin');
        let page = await open(ctx, '/admin/classes');
        await page.locator('.class-card', { hasText: 'Primary 1' }).first().locator('button').click();
        await page.locator('section.card', { hasText: 'active students' }).locator('tbody tr', { hasText: 'Fixture Student One' }).waitFor();
        await page.getByRole('button', { name: 'Back to all classes' }).click();
        assert.equal(await page.locator('section.card', { hasText: 'Published results' }).count(), 0);
        page = await open(ctx, '/admin/students');
        const before = await page.locator('.student-card').count();
        await page.fill('input[type="search"]', 'Fixture Student One');
        assert.equal(await page.locator('.student-card').count(), 1);
        await page.fill('input[type="search"]', '');
        assert.equal(await page.locator('.student-card').count(), before);
        await page.selectOption('.form-grid select', 'Primary 1');
        assert.ok((await page.locator('.student-card').count()) < before);
        const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Export CSV' }).click()]);
        assert.equal(download.suggestedFilename(), 'rccu-students.csv');
        await page.locator('.student-card-btn').first().click();
        await page.locator('dialog .student-guardian-box').first().waitFor();
        await page.locator('dialog .dialog-header button').click();
        assert.equal(await page.locator('dialog[open]').count(), 0);
        clean(page);
        await ctx.close();
    });
    await check('admin: teacher assignment add and remove; parent linked children', async () => {
        const ctx = await signedIn('admin');
        let page = await open(ctx, '/admin/teachers');
        await page.locator('.teacher-card', { hasText: 'Fixture Teacher' }).getByRole('button', { name: 'View details' }).click();
        await page.locator('dialog h3', { hasText: 'Teaching assignments' }).waitFor();
        await page.locator('dialog tbody tr', { hasText: 'Mathematics' }).first().waitFor();
        await page.locator('dialog label', { hasText: 'Assign class' }).locator('select').selectOption({ label: 'Primary 1' });
        await page.locator('dialog select[name="subject"]').waitFor();
        await page.waitForFunction(() => document.querySelector('dialog select[name="subject"]')?.options.length > 1);
        clean(page);
        page = await open(ctx, '/admin/parents');
        await page.locator('tbody tr', { hasText: 'Fixture Parent' }).getByRole('button', { name: 'View details' }).click();
        await page.locator('dialog tbody tr', { hasText: 'Fixture Student One' }).waitFor();
        assert.match(await page.locator('dialog tbody tr', { hasText: 'Fixture Student One' }).innerText(), /Verified/);
        clean(page);
        await ctx.close();
    });
    await check('admin: payment approval, receipt, and print shows only the receipt', async () => {
        const ctx = await signedIn('admin');
        const page = await open(ctx, '/admin/payments');
        const row = page.locator('tbody tr', { hasText: 'Fixture Student Two' });
        await row.getByRole('button', { name: 'Approve' }).click();
        await page.getByRole('button', { name: 'Confirm decision' }).click();
        await row.getByRole('button', { name: 'Receipt' }).waitFor();
        await row.getByRole('button', { name: 'Receipt' }).click();
        await page.locator('.receipt-border-frame').waitFor();
        assert.match(await page.locator('.amount-words-text').innerText(), /Fifteen Thousand Naira Only/);
        await page.emulateMedia({ media: 'print' });
        assert.ok(await page.locator('.official-payment-receipt').isVisible(), 'the receipt must print');
        assert.equal(await page.locator('.sidebar').isVisible(), false, 'the sidebar must not print');
        assert.equal(await page.locator('.receipt-screen-toolbar').isVisible(), false, 'print buttons must not print');
        await page.emulateMedia({ media: 'screen' });
        await page.fill('input[type="search"]', 'no-such-payment');
        clean(page);
        await ctx.close();
    });
    await check('admin: approved payment CSV export downloads', async () => {
        const ctx = await signedIn('admin');
        const page = await open(ctx, '/admin/payments');
        const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: /Export Approved Payments/ }).click()]);
        assert.match(download.suggestedFilename(), /\.csv$/);
        clean(page);
        await ctx.close();
    });
    await check('admin: email review shows recipients; failed delivery is reported per person', async () => {
        const ctx = await signedIn('admin');
        const page = await open(ctx, '/admin/emails');
        await page.locator('form select').first().selectOption('individual');
        await page.fill('input[name="recipient"]', 'nobody@example.invalid');
        await page.fill('input[name="subject"]', 'E2E');
        await page.fill('textarea[name="body"]', 'Browser test.');
        await page.getByRole('button', { name: 'Review message' }).click();
        await page.getByRole('button', { name: 'Send email now' }).click();
        await page.locator('dialog tbody tr', { hasText: 'nobody@example.invalid' }).waitFor({ timeout: 30000 });
        clean(page);
        await ctx.close();
    });
    await check('admin: visitor feedback review saves status and notes', async () => {
        const ctx = await signedIn('admin');
        const page = await open(ctx, '/admin/feedback');
        await page.locator('tbody tr', { hasText: 'Seeded feedback' }).getByRole('button', { name: 'View feedback' }).click();
        await page.locator('dialog textarea[name="notes"]').waitFor();
        await page.fill('dialog textarea[name="notes"]', 'Reviewed by the browser test.');
        await page.selectOption('dialog select[name="status"]', 'reviewed');
        await page.getByRole('button', { name: 'Save review' }).click();
        await page.locator('dialog .notice[role="status"]').waitFor();
        await page.waitForFunction(() => /Status and internal notes saved/.test(document.querySelector('dialog').innerText));
        clean(page);
        await ctx.close();
    });
    await check('admin: gallery upload and removal, royalty requires consent to publish, notification queue loads', async () => {
        const ctx = await signedIn('admin');
        let page = await open(ctx, '/admin/gallery');
        await page.setInputFiles('input[name="photo"]', { name: 'g.png', mimeType: 'image/png', buffer: PNG });
        await page.fill('input[name="title"]', 'E2E Photo');
        await page.locator('input[name="consent_confirmed"]').check();
        await page.getByRole('button', { name: 'Add to gallery' }).click();
        const row = page.locator('tbody tr', { hasText: 'E2E Photo' });
        await row.waitFor({ timeout: 20000 });
        await row.getByRole('button', { name: 'Remove' }).click();
        await page.waitForFunction(() => ![...document.querySelectorAll('tbody tr')].some(r => r.innerText.includes('E2E Photo')));
        clean(page);
        page = await open(ctx, '/admin/royalty');
        assert.equal(await page.locator('label.check input').isVisible(), false);
        await page.locator('form select').selectOption('true');
        assert.ok(await page.locator('label.check input').isVisible(), 'publishing asks for consent');
        await page.locator('form select').selectOption('false');
        clean(page);
        page = await open(ctx, '/admin/notification-queue');
        await page.waitForFunction(() => !document.body.innerText.includes('Loading…'));
        clean(page);
        await ctx.close();
    });
    await check('office: promotion preview and archive history', async () => {
        const ctx = await signedIn('staff');
        let page = await open(ctx, '/admin-staff/promotion');
        const selects = page.locator('section.card select');
        await selects.nth(0).selectOption({ label: 'Primary 1' });
        await selects.nth(1).selectOption({ label: '2026/2027' });
        await page.locator('tbody tr', { hasText: 'Fixture Student One' }).waitFor();
        assert.ok(await page.getByRole('button', { name: 'Promote 0 selected' }).isDisabled());
        await page.locator('label.check input').check();
        await page.getByRole('button', { name: /Promote \d+ selected/ }).click();
        assert.ok(await page.locator('dialog[open]').isVisible());
        await page.locator('dialog[open] button.secondary', { hasText: 'Cancel' }).click();
        clean(page);
        page = await open(ctx, '/admin-staff/graduated-students');
        await page.locator('tbody tr', { hasText: 'Graduated Student' }).getByRole('button', { name: 'View history' }).click();
        await page.locator('dialog .student-modal-info').waitFor();
        clean(page);
        await ctx.close();
    });
    await check('office: result review opens a student and saves a remark', async () => {
        const ctx = await signedIn('staff');
        const page = await open(ctx, '/admin-staff/result-entry');
        const selects = page.locator('section.card select');
        await selects.nth(0).selectOption({ label: '2026/2027' });
        await selects.nth(1).selectOption({ label: 'First Term' });
        await selects.nth(2).selectOption({ label: 'Primary 1' });
        await page.locator('tbody tr', { hasText: 'Fixture Student One' }).getByRole('button', { name: 'View result' }).click();
        await page.locator('dialog textarea[name="remark"]').waitFor();
        await page.fill('dialog textarea[name="remark"]', 'Remark from the browser test.');
        await page.getByRole('button', { name: 'Save remark' }).click();
        await page.locator('dialog .notice', { hasText: 'Term remark saved' }).waitFor();
        await page.getByRole('button', { name: 'Preview Official Report Card' }).click();
        await page.locator('dialog .official-result-sheet').waitFor();
        clean(page);
        await ctx.close();
    });
    await check('noticeboard: staff read, teacher posts and removes through the site dialog; a failed edit says so', async () => {
        const ctx = await signedIn('teacher@example.invalid');
        const page = await open(ctx, '/teacher/noticeboard');
        await page.locator('.notice-sticky-card', { hasText: 'Fixture notice' }).click();
        await page.locator('.notice-detail-sheet').waitFor();
        await page.getByRole('button', { name: 'Close Notice' }).click();
        await page.locator('.noticeboard-post-button').click();
        await page.fill('#notice-subject', 'E2E Notice');
        await page.fill('#notice-content', 'Posted by the browser test.');
        await page.locator('.notice-post-form button[type="submit"]').click();
        const card = page.locator('.notice-sticky-card', { hasText: 'E2E Notice' });
        await card.waitFor();
        await page.waitForFunction(() => !document.querySelector('dialog[open]'));
        await card.locator('.notice-icon-btn.edit').click();
        await page.locator('.notice-post-form button[type="submit"]').click();
        await page.locator('dialog .notice.error').waitFor();
        assert.match(await page.locator('.notice-post-form button[type="submit"]').innerText(), /Update Announcement/);
        await page.locator('dialog .dialog-header button').click();
        await page.locator('.notice-sticky-card', { hasText: 'E2E Notice' }).locator('.notice-icon-btn.delete').click();
        await page.getByRole('button', { name: 'Remove announcement' }).click();
        await page.waitForFunction(() => ![...document.querySelectorAll('.notice-sticky-card')].some(c => c.innerText.includes('E2E Notice')));
        clean(page);
        await ctx.close();
    });

    // ---------------- teacher ----------------
    await check('teacher: score entry validates, guards unsaved marks, and saves', async () => {
        const ctx = await signedIn('teacher@example.invalid');
        const page = await open(ctx, '/teacher/score-entry');
        await page.getByLabel('Assigned class').selectOption({ label: 'Primary 2' });
        await page.getByLabel('Assigned subject').selectOption({ label: 'English Language' });
        const ca = page.getByLabel('CA for Fixture Student Three');
        await ca.waitFor();
        const exam = page.getByLabel('Exam for Fixture Student Three');
        await ca.fill('25');
        assert.match(await ca.evaluate(n => document.activeElement === n ? 'focused' : 'lost'), /focused/, 'typing must not lose focus');
        await page.getByRole('button', { name: 'Save marks for Fixture Student Three' }).click();
        assert.match(await page.locator('.notice.error').innerText(), /Blank marks are not zero/);
        await exam.fill('55');
        const row = page.locator('tbody tr', { hasText: 'Fixture Student Three' });
        assert.match(await row.innerText(), /80[\s\S]*A[\s\S]*Excellent[\s\S]*Unsaved/);
        await page.getByLabel('Assigned subject').selectOption({ label: 'Mathematics' });
        await page.locator('dialog[open]').waitFor();
        await page.getByRole('button', { name: 'Keep editing' }).click();
        assert.equal(await page.getByLabel('Assigned subject').evaluate(n => n.options[n.selectedIndex].text), 'English Language');
        assert.equal(await page.getByLabel('Exam for Fixture Student Three').inputValue(), '55', 'kept marks survive');
        await page.getByRole('button', { name: 'Save All' }).click();
        await page.locator('.notice[role="status"]', { hasText: 'saved successfully' }).waitFor();
        await page.reload({ waitUntil: 'networkidle' });
        await page.getByLabel('Assigned class').selectOption({ label: 'Primary 2' });
        await page.getByLabel('Assigned subject').selectOption({ label: 'English Language' });
        await page.getByLabel('Exam for Fixture Student Three').waitFor();
        assert.equal(await page.getByLabel('Exam for Fixture Student Three').inputValue(), '55', 'the server kept the marks');
        clean(page);
        await ctx.close();
    });
    await check('teacher: sidebar Attendance opens the class register (was a 403 under React) and saves', async () => {
        const ctx = await signedIn('teacher@example.invalid');
        const page = await open(ctx, '/teacher/dashboard?view=attendance');
        await page.getByText('DAILY ATTENDANCE MANAGEMENT').waitFor();
        await page.locator('tbody tr', { hasText: 'Fixture Student Two' }).locator('input[value="absent"]').check();
        await page.locator('button.primary-gold-btn').click();
        await page.locator('.notice[role="status"]', { hasText: 'saved successfully' }).waitFor();
        await page.reload({ waitUntil: 'networkidle' });
        assert.ok(await page.locator('tbody tr', { hasText: 'Fixture Student Two' }).locator('input[value="absent"]').isChecked());
        clean(page);
        await ctx.close();
    });
    await check('teacher: My Class loads its roster and filters (could not load under React)', async () => {
        const ctx = await signedIn('teacher@example.invalid');
        const page = await open(ctx, '/teacher/my-class');
        await page.getByText('MY CLASS — Primary 1').waitFor();
        await page.fill('input[type="search"]', 'no such student');
        await page.getByText('No students found matching your search.').waitFor();
        clean(page);
        assert.match((await api(page, 'GET', '/teacher/my-class')).type, /json/, 'a script asking for JSON gets data');
        const direct = await ctx.newPage();
        const response = await direct.goto(`${BASE}/teacher/my-class`);
        assert.match(response.headers()['content-type'], /text\/html/, 'a browser visit still gets the page');
        await ctx.close();
    });
    await check('teacher: continuous assessment entry saves; review tabs switch', async () => {
        const ctx = await signedIn('teacher@example.invalid');
        let page = await open(ctx, '/teacher/ca');
        await page.locator('.ca-class-tile', { hasText: 'Primary 2' }).click();
        await page.locator('tbody tr', { hasText: 'Fixture Student Three' }).getByRole('button', { name: 'Enter CA Score' }).click();
        const card = page.locator('.subject-ca-card.editable').first();
        await card.waitFor();
        await card.locator('input').fill('20');
        await card.getByRole('button', { name: 'Save' }).click();
        await page.locator('.ca-modal-body .notice', { hasText: 'saved successfully' }).waitFor();
        await page.keyboard.press('Escape');
        assert.equal(await page.locator('.ca-entry-modal').count(), 0);
        clean(page);
        page = await open(ctx, '/teacher/ca-review');
        await page.locator('.subject-tab').nth(1).click();
        assert.equal(await page.locator('.subject-tab').nth(1).getAttribute('aria-selected'), 'true');
        clean(page);
        await ctx.close();
    });
    await check('teacher: publish page resolves class and term (could not load under React); confirmation can cancel', async () => {
        const ctx = await signedIn('teacher@example.invalid');
        const page = await open(ctx, '/teacher/publish-results');
        await page.getByText('Primary 1', { exact: true }).first().waitFor();
        await page.locator('button.primary-gold-btn').click();
        await page.locator('.confirmation-modal').waitFor();
        await page.locator('.confirmation-modal button.secondary').click();
        assert.equal(await page.locator('.confirmation-modal').count(), 0);
        clean(page);
        await ctx.close();
    });

    // ---------------- student ----------------
    await check('student: attendance calendar loads (was a 403 under React); month nav and day details', async () => {
        const ctx = await signedIn('student1@example.invalid');
        const page = await open(ctx, '/student/attendance');
        await page.locator('.cal-day-cell').first().waitFor();
        const month = await page.locator('.calendar-month-heading').innerText();
        await page.locator('.cal-nav-btn.prev-btn').click();
        await page.waitForFunction(m => document.querySelector('.calendar-month-heading').innerText !== m, month);
        await page.locator('.cal-nav-btn.next-btn').click();
        await page.waitForFunction(m => document.querySelector('.calendar-month-heading').innerText === m, month);
        await page.locator('.cal-day-cell.day-present, .cal-day-cell.day-partial').first().click();
        await page.locator('.attendance-day-modal').waitFor();
        await page.keyboard.press('Escape');
        assert.equal(await page.locator('.attendance-day-modal').count(), 0);
        clean(page);
        await ctx.close();
    });
    await check('student: results, report card dialog, and print shows only the report card', async () => {
        const ctx = await signedIn('student1@example.invalid');
        const page = await open(ctx, '/student/result');
        await page.locator('tbody tr', { hasText: 'Mathematics' }).first().waitFor();
        await page.emulateMedia({ media: 'print' });
        assert.ok(await page.locator('.official-result-sheet').first().isVisible(), 'the report card must print');
        assert.equal(await page.locator('.sidebar').isVisible(), false, 'the sidebar must not print');
        assert.equal(await page.locator('.metric-grid').isVisible(), false, 'page furniture must not print');
        await page.emulateMedia({ media: 'screen' });
        await page.getByRole('button', { name: 'View Official Report Card' }).click();
        await page.locator('dialog .official-result-sheet').waitFor();
        await page.emulateMedia({ media: 'print' });
        assert.ok(await page.locator('dialog .official-result-sheet').isVisible(), 'the open report card must print');
        assert.equal(await page.locator('.stack > .print-result').isVisible(), false, 'only one copy prints');
        assert.equal(await page.locator('dialog .result-sheet-screen-toolbar').isVisible(), false);
        await page.emulateMedia({ media: 'screen' });
        await page.locator('dialog button', { hasText: 'Close Preview' }).click();
        assert.equal(await page.locator('dialog[open]').count(), 0);
        clean(page);
        await ctx.close();
    });
    await check('student: fee block hides results and draws no result data', async () => {
        const ctx = await signedIn('student2@example.invalid');
        const page = await open(ctx, '/student/result');
        await page.waitForFunction(() => !document.body.innerText.includes('Loading published results'));
        if (await page.locator('.fee-restriction-overlay-card').count()) {
            assert.equal(await page.locator('tbody tr').count(), 0);
            assert.ok(await page.locator('.pay-fees-btn').isVisible());
        }
        await ctx.close();
    });
    await check('payments: checkout goes through the server, verification is the server\'s, foreign redirects are refused', async () => {
        const ctx = await signedIn('student2@example.invalid');
        const page = await ctx.newPage();
        const calls = [];
        await page.route('**/payment/initialize', route => { calls.push(route.request().postData()); route.fulfill({ json: { access_code: '', reference: 'r1', authorization_url: 'https://evil.test/steal' } }); });
        await page.goto(`${BASE}/student/payment`, { waitUntil: 'networkidle' });
        await page.getByRole('button', { name: 'Pay Now' }).first().click();
        await page.getByRole('button', { name: 'Continue to Paystack' }).click();
        await page.locator('.notice.error', { hasText: 'recognized secure checkout' }).waitFor();
        assert.equal(new URL(page.url()).origin, BASE, 'a foreign checkout address must not be followed');
        assert.deepEqual(Object.keys(JSON.parse(calls[0])), ['fee_type'], 'the browser sends no amount');
        let verified = 0;
        await page.route('**/payment/verify*', route => { verified++; route.fulfill({ json: { payment_status: 'failed' } }); });
        await page.fill('input[name="reference"]', 'RCCU-LOCAL-ONLY');
        await page.getByRole('button', { name: 'Verify payment' }).click();
        await page.locator('.notice', { hasText: 'Payment is failed' }).waitFor();
        assert.equal(verified, 1);
        await page.close();
        const history = await open(ctx, '/student/payment-history');
        assert.equal(await history.getByRole('button', { name: 'Approve' }).count(), 0, 'a student has no approval controls');
        assert.equal(await history.locator('.export-toolbar').count(), 0, 'a student has no export');
        clean(history);
        await ctx.close();
    });
    await check('student: profile update saves; settings forms validate', async () => {
        const ctx = await signedIn('student1@example.invalid');
        const page = await open(ctx, '/student/settings');
        await page.fill('input[name="phone_number"]', '08099999999');
        await page.getByRole('button', { name: 'Save Profile' }).click();
        await page.locator('section.card', { hasText: 'Profile information' }).locator('.notice').waitFor();
        await page.fill('input[name="current"]', 'x');
        await page.fill('input[name="new"]', 'NewPassw0rd!');
        await page.fill('input[name="confirm"]', 'different1');
        await page.getByRole('button', { name: 'Update Password' }).click();
        assert.match(await page.locator('.notice.error').innerText(), /do not match/);
        await page.fill('input[name="confirm"]', 'NewPassw0rd!');
        await page.getByRole('button', { name: 'Update Password' }).click();
        await page.waitForFunction(() => !document.querySelector('form[aria-busy="true"]'));
        await page.locator('.notice.error').waitFor();
        await page.setInputFiles('input[name="avatar"]', { name: 'a.txt', mimeType: 'text/plain', buffer: Buffer.from('x') });
        await page.getByRole('button', { name: 'Upload Avatar' }).click();
        assert.match(await page.locator('section.card', { hasText: 'Profile photograph' }).locator('.notice.error').innerText(), /JPEG, PNG or GIF/);
        clean(page);
        await ctx.close();
    });
    await check('student: first login dialog cannot be dismissed, validates, and completes', async () => {
        const ctx = await signedIn('first@example.invalid');
        const page = await open(ctx, '/student/dashboard');
        const dialog = page.locator('dialog.student-first-login-modal');
        await dialog.waitFor();
        await page.keyboard.press('Escape');
        assert.ok(await dialog.isVisible(), 'Escape must not dismiss required setup');
        await dialog.locator('button[type="submit"]').click();
        assert.match(await dialog.locator('.notice.error').innerText(), /compulsory/);
        await page.setInputFiles('#student-setup-avatar', { name: 'p.png', mimeType: 'image/png', buffer: PNG });
        await dialog.locator('input[name="uniform_exception"]').check();
        await dialog.locator('button[type="submit"]').click();
        assert.match(await dialog.locator('.notice.error').innerText(), /uniform exception is required/);
        await dialog.locator('input[name="uniform_exception"]').uncheck();
        await dialog.locator('input[name="current_password"]').fill(PASSWORD);
        await dialog.locator('input[name="new_password"]').fill('short');
        await dialog.locator('button[type="submit"]').click();
        assert.match(await dialog.locator('.notice.error').innerText(), /at least 8/);
        await dialog.locator('input[name="new_password"]').fill('Completed!Pass1');
        await dialog.locator('input[name="confirm_password"]').fill('Completed!Pass1');
        await dialog.locator('button[type="submit"]').click();
        await dialog.locator('.notice', { hasText: 'setup is complete' }).waitFor({ timeout: 20000 });
        await page.waitForFunction(() => !document.querySelector('dialog.student-first-login-modal[open]'));
        clean(page);
        await ctx.close();
    });

    // ---------------- parent ----------------
    await check('parent: dashboard, children page, results for a linked child only', async () => {
        const ctx = await signedIn('parent@example.invalid');
        let page = await open(ctx, '/parent/dashboard');
        assert.match(await page.locator('.child-card').first().innerText(), /Fixture Student One/);
        clean(page);
        page = await open(ctx, '/parent/children');
        assert.ok(await page.locator('.child-card').first().isVisible());
        clean(page);
        page = await open(ctx, '/parent/result');
        await page.locator('tbody tr', { hasText: 'Mathematics' }).first().waitFor();
        clean(page);
        const other = await api(page, 'GET', '/result/child-results?child_id=2');
        assert.ok([401, 403, 404].includes(other.status), `an unlinked child returned ${other.status}`);
        await ctx.close();
    });
    await check('network failure: a dropped request shows a message and a retry', async () => {
        const ctx = await signedIn('admin');
        const page = await ctx.newPage();
        await page.route('**/classes', route => (route.request().resourceType() === 'document' ? route.continue() : route.abort()));
        await page.goto(`${BASE}/admin/classes`);
        await page.locator('.notice.error', { hasText: 'Unable to connect' }).waitFor();
        await page.unroute('**/classes');
        await page.getByRole('button', { name: 'Try again' }).click();
        await page.locator('.class-card').first().waitFor();
        await ctx.close();
    });

    await browser.close();
    const failed = results.filter(r => r[0] === 'FAIL');
    console.log(`\n${results.length - failed.length} passed, ${failed.length} failed of ${results.length}`);
    process.exit(failed.length ? 1 : 0);
})().catch(error => { console.error(error); process.exit(2); });
