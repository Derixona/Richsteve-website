// Local-only UI smoke test. No Paystack transaction is submitted.
// BASE=http://localhost:3000 PLAYWRIGHT_MODULE=/path/to/playwright CHROMIUM_PATH=/usr/bin/chromium node frontend/tests/e2e/parent_portal.cjs
// Optional FAMILY_FIXTURE=/private/path.json adds signed-in tests. The JSON contains
// { parent: 'local parent session token', staff: 'local staff session token', children: [childID1, childID2] }.
// Use two children named 'Child One …' and 'Child Two …' with an outstanding fee.
// Never commit the fixture, use production sessions, or point this at production.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const base = process.env.BASE || 'http://localhost:3000';
if (!['localhost', '127.0.0.1', '[::1]'].includes(new URL(base).hostname)) throw new Error('This smoke test is local-only.');
(async () => {
    const browser = await chromium.launch({ headless: true, ...(process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH, args: ['--no-sandbox'] } : {}) });
    try {
        const context = await browser.newContext({ viewport: { width: 1365, height: 1000 } });
        const page = await context.newPage();
        const errors = [];
        page.on('pageerror', error => errors.push(error.message));
        await page.goto(`${base}/register`);
        await page.locator('input[name="password"]').fill('Strong!2026Aa');
        await page.locator('input[name="confirm_password"]').fill('Strong!2026Aa');
        assert.equal(await page.locator('[data-rule].is-met').count(), 5);
        assert.equal(await page.locator('#parent-signup button[type="submit"]').isEnabled(), true);
        await page.locator('input[name="confirm_password"]').fill('Mismatch');
        assert.equal(await page.locator('#parent-signup button[type="submit"]').isDisabled(), true);
        assert.equal(await page.locator('input[name="phone_number"]').getAttribute('required'), '');
        assert.equal(await page.locator('input[name="email"]').getAttribute('required'), null);
        for (const width of [768, 390, 320]) {
            await page.setViewportSize({ width, height: 900 });
            assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1), false);
        }
        console.log('PASS signup checklist, confirmation, required phone/optional email and responsive layout');
        if (process.env.FAMILY_FIXTURE) {
            const fixture = JSON.parse(fs.readFileSync(process.env.FAMILY_FIXTURE, 'utf8'));
            await context.addCookies([{ name: 'auth_token', value: fixture.parent, url: base }]);
            await page.setViewportSize({ width: 1365, height: 1000 });
            await page.goto(`${base}/parent/dashboard?child_id=${fixture.children[0]}`);
            await page.waitForSelector('[data-parent-payments] table');
            await page.waitForSelector('[data-child-attendance] .cal-day-cell');
            await page.locator('[data-parent-payments]').getByRole('button', { name: 'Pay Now', exact: true }).first().click();
            await page.waitForSelector('dialog input[type="email"]');
            assert.match(await page.locator('dialog').innerText(), /Child One/);
            await page.getByRole('button', { name: 'Cancel', exact: true }).click();
            await page.locator('#family-child').selectOption(String(fixture.children[1]));
            await page.getByRole('button', { name: 'View child', exact: true }).click();
            await page.waitForSelector('[data-parent-payments] table');
            assert.match(await page.locator('.family-child-selector h2').innerText(), /Child Two/);
            await page.getByRole('link', { name: 'Term Results', exact: true }).click();
            assert.equal(new URL(page.url()).searchParams.get('child_id'), String(fixture.children[1]));
            for (const width of [768, 390, 320]) {
                await page.setViewportSize({ width, height: 900 });
                await page.goto(`${base}/parent/dashboard?child_id=${fixture.children[1]}`);
                await page.waitForSelector('[data-parent-payments] table');
                assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1), false);
            }
            await context.addCookies([{ name: 'auth_token', value: fixture.staff, url: base }]);
            await page.setViewportSize({ width: 1365, height: 1000 });
            await page.goto(`${base}/admin-staff/students`);
            await page.getByRole('button', { name: 'Add / import students', exact: true }).click();
            await page.waitForSelector('dialog input[type="file"]');
            await page.goto(`${base}/admin-staff/parents`);
            await page.waitForSelector('table');
            console.log('PASS family child switching, fees, attendance, selected results, responsive dashboard and staff tools');
        }
        assert.deepEqual(errors, []);
    } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
