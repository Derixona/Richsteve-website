// Read-only checks against a running portal. Supply a parent with a verified
// child. Optional FORBIDDEN_CHILD_ID must identify an unlinked/pending child.
// PARENT_EMAIL=... PARENT_PASSWORD=... CHILD_ID=... BASE=http://127.0.0.1:3000 \
// PLAYWRIGHT_MODULE=/path/to/playwright node frontend/tests/e2e/parent_attendance.cjs
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');
(async () => {
    assert.ok(process.env.PARENT_EMAIL && process.env.PARENT_PASSWORD && process.env.CHILD_ID, 'Supply test parent credentials and verified CHILD_ID');
    const base = process.env.BASE || 'http://127.0.0.1:3000';
    const childID = Number(process.env.CHILD_ID);
    assert.ok(Number.isInteger(childID) && childID > 0);
    const browser = await chromium.launch({ executablePath: process.env.CHROME_BIN || '/usr/bin/chromium', headless: true, args: ['--no-sandbox'] });
    try {
        const context = await browser.newContext({ viewport: { width: 1440, height: 1000 } });
        const login = await context.request.post(`${base}/login`, { data: { email: process.env.PARENT_EMAIL, password: process.env.PARENT_PASSWORD } });
        assert.equal(login.status(), 200, await login.text());
        const api = await context.request.get(`${base}/parent/child-attendance?child_id=${childID}`);
        assert.equal(api.status(), 200, await api.text());
        const data = await api.json();
        assert.equal(data.student_id, childID);
        if (process.env.FORBIDDEN_CHILD_ID) {
            const forbidden = await context.request.get(`${base}/parent/child-attendance?child_id=${encodeURIComponent(process.env.FORBIDDEN_CHILD_ID)}`);
            assert.equal(forbidden.status(), 403);
        }
        const page = await context.newPage();
        const errors = [];
        page.on('pageerror', e => errors.push(e.message));
        await page.goto(`${base}/parent/dashboard?child_id=${childID}#child-attendance`);
        const widget = page.locator('#child-attendance');
        await widget.getByRole('button', { name: `${data.days[0].date}: ${data.days[0].daily_status}`, exact: true }).waitFor();
        assert.ok((await widget.boundingBox()).width <= 720);
        console.log('PASS verified child attendance loads in compact 720px dashboard widget');
        await widget.getByRole('button', { name: `${data.days[0].date}: ${data.days[0].daily_status}`, exact: true }).click();
        const dialog = page.getByRole('dialog', { name: 'Attendance Details' });
        await dialog.waitFor();
        assert.match(await dialog.innerText(), /Morning Session:/);
        assert.match(await dialog.innerText(), /Closing Session:/);
        await dialog.getByRole('button', { name: 'Close', exact: true }).click();
        const previous = page.waitForResponse(r => r.url().includes('/parent/child-attendance?') && r.url().includes(`month=${data.prev_month}`));
        await widget.getByRole('button', { name: 'Previous month', exact: true }).click();
        assert.equal((await previous).status(), 200);
        console.log('PASS per-day details and historical month navigation');
        for (const width of [390, 320]) {
            await page.setViewportSize({ width, height: 900 });
            const dimensions = await widget.evaluate(el => ({ scroll: el.scrollWidth, width: el.clientWidth }));
            assert.ok(dimensions.width <= width && dimensions.scroll <= dimensions.width + 1, JSON.stringify(dimensions));
        }
        assert.deepEqual(errors, []);
        console.log('PASS narrow mobile widths and no browser runtime errors');
    } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exit(1); });
