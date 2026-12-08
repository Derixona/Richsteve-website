// Requires a running local server and a Class Teacher with at least one active
// student. Writes attendance ONLY with ALLOW_ATTENDANCE_WRITE=1; use test data.
// PLAYWRIGHT_MODULE=/path/to/playwright BASE=http://127.0.0.1:3000 \
// TEACHER_EMAIL=... TEACHER_PASSWORD=... ALLOW_ATTENDANCE_WRITE=1 node this-file
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');

(async () => {
    const base = process.env.BASE || 'http://127.0.0.1:3000';
    assert.equal(process.env.ALLOW_ATTENDANCE_WRITE, '1', 'Run only against disposable test data, with ALLOW_ATTENDANCE_WRITE=1');
    assert.ok(process.env.TEACHER_EMAIL && process.env.TEACHER_PASSWORD, 'Supply test teacher credentials');
    const browser = await chromium.launch({ executablePath: process.env.CHROME_BIN || '/usr/bin/chromium', headless: true, args: ['--no-sandbox'] });
    try {
        const context = await browser.newContext();
        const login = await context.request.post(`${base}/login`, { data: { email: process.env.TEACHER_EMAIL, password: process.env.TEACHER_PASSWORD } });
        assert.equal(login.status(), 200, await login.text());
        const page = await context.newPage();
        const errors = [];
        page.on('pageerror', error => errors.push(error.message));
        let saves = 0;
        page.on('request', r => { if (r.url().endsWith('/teacher/attendance/save')) saves++; });
        await page.goto(`${base}/teacher/attendance`);
        const radio = page.locator('input[type=radio]');
        await radio.first().waitFor();
        assert.ok(await radio.count() >= 2);
        assert.equal(await page.locator('input[type=radio]:checked').count(), 0);
        console.log('PASS no default radios checked');
        const history = page.getByRole('heading', { name: 'Saved Student Attendance History' });
        await history.waitFor();
        assert.ok((await history.boundingBox()).y > (await page.locator('form').boundingBox()).y);
        console.log('PASS history appears below marking form');
        const save = () => page.getByRole('button', { name: /^Save (Morning|Closing) Attendance$/ });
        await save().click();
        await page.waitForTimeout(100);
        assert.equal(saves, 0);
        console.log('PASS unmarked attendance cannot be submitted');
        await page.locator('input[type=radio][value=present]').evaluateAll(inputs => inputs.forEach(input => input.click()));
        const saved = page.waitForResponse(r => r.url().endsWith('/teacher/attendance/save') && r.request().method() === 'POST');
        const historyResponse = page.waitForResponse(r => r.url().includes('/teacher/attendance/history?'));
        await save().click();
        assert.equal((await saved).status(), 200);
        assert.equal((await historyResponse).status(), 200);
        await page.getByText(/saved successfully/).waitFor();
        assert.equal(await page.locator('input[type=radio]:checked').count(), 0);
        await page.getByRole('table', { name: 'Saved student attendance history' }).waitFor();
        console.log('PASS saved history refreshes and radios reset');
        await page.reload();
        await radio.first().waitFor();
        assert.equal(await page.locator('input[type=radio]:checked').count(), 0);
        console.log('PASS existing saved marks are not preselected');
        await page.getByLabel('Attendance Session', { exact: true }).selectOption('closing');
        await radio.first().waitFor();
        assert.equal(await page.locator('input[type=radio]:checked').count(), 0);
        console.log('PASS session change leaves radios blank');
        await page.getByLabel('History month', { exact: true }).fill('2000-01');
        await page.getByText('No saved attendance records for this month.').waitFor();
        console.log('PASS history month filter and empty state');
        // Simulate a failed save. The selection must remain available for retry.
        await page.route('**/teacher/attendance/save', route => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"Test save failure"}' }));
        await page.locator('input[type=radio][value=absent]').evaluateAll(inputs => inputs.forEach(input => input.click()));
        await save().click();
        await page.getByText('Test save failure', { exact: true }).waitFor();
        assert.equal(await page.locator('input[type=radio][value=absent]:checked').count(), await page.locator('input[type=radio][value=absent]').count());
        assert.equal(await save().isEnabled(), true);
        console.log('PASS failed save preserves explicit selections for retry');
        assert.deepEqual(errors, []);
        console.log('PASS no browser runtime errors');
    } finally {
        await browser.close();
    }
})().catch(error => { console.error(error); process.exit(1); });
