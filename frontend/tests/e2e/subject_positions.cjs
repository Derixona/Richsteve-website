// Read-only browser regression. Supply a fee-cleared test student with at least
// one published result. No attendance, scores or accounts are written.
// BASE=http://127.0.0.1:3000 STUDENT_EMAIL=... STUDENT_PASSWORD=... \
// PLAYWRIGHT_MODULE=/path/to/playwright node frontend/tests/e2e/subject_positions.cjs
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');

(async () => {
    assert.ok(process.env.STUDENT_EMAIL && process.env.STUDENT_PASSWORD, 'Supply test student credentials');
    const base = process.env.BASE || 'http://127.0.0.1:3000';
    const browser = await chromium.launch({ executablePath: process.env.CHROME_BIN || '/usr/bin/chromium', headless: true, args: ['--no-sandbox'] });
    try {
        const context = await browser.newContext({ viewport: { width: 1280, height: 900 } });
        const login = await context.request.post(`${base}/login`, { data: { email: process.env.STUDENT_EMAIL, password: process.env.STUDENT_PASSWORD } });
        assert.equal(login.status(), 200, await login.text());
        const response = await context.request.get(`${base}/result/my-results`, { headers: { Accept: 'application/json' } });
        assert.equal(response.status(), 200, await response.text());
        const rows = await response.json();
        assert.ok(rows.length > 0, 'Test student needs a published result');
        const firstTerm = rows.filter(r => r.session === rows[0].session && r.term === rows[0].term);
        assert.ok(firstTerm.every(r => r.subject_position >= 1 && r.subject_entries >= r.subject_position));
        const page = await context.newPage();
        const errors = [];
        page.on('pageerror', e => errors.push(e.message));
        await page.goto(`${base}/student/result`);
        const table = page.getByRole('region', { name: 'Published results', exact: true });
        await table.getByRole('columnheader', { name: 'Subject Position', exact: true }).waitFor();
        const sheet = page.locator('article.official-result-sheet');
        assert.equal(await sheet.locator('thead th').count(), 8);
        // Compare rendered standings against the values returned by the real API.
        for (const row of firstTerm) {
            const cell = sheet.locator('tbody tr').filter({ has: page.getByText(row.subject, { exact: true }) }).locator('td').nth(6);
            const actual = await cell.textContent();
            assert.match(actual, new RegExp(`^${row.subject_position}(st|nd|rd|th) out of ${row.subject_entries}$`));
        }
        console.log('PASS published result table and report card include subject standings');
        await page.getByRole('button', { name: 'View Official Report Card', exact: true }).click();
        const dialog = page.getByRole('dialog');
        await dialog.locator('.sheet-scores-table').waitFor();
        await page.emulateMedia({ media: 'print' });
        const dimensions = await dialog.locator('.sheet-scores-table').evaluate(t => ({ width: t.getBoundingClientRect().width, frame: t.closest('.sheet-border-frame').getBoundingClientRect().width, columns: t.querySelectorAll('thead th').length }));
        assert.equal(dimensions.columns, 8);
        assert.ok(dimensions.width <= dimensions.frame, JSON.stringify(dimensions));
        const pdf = await page.pdf({ format: 'A4', printBackground: true });
        assert.ok(pdf.length > 1000);
        console.log('PASS preview and A4 PDF include the new column without overflowing the frame');
        assert.deepEqual(errors, []);
        console.log('PASS no browser runtime errors');
    } finally {
        await browser.close();
    }
})().catch(error => { console.error(error); process.exit(1); });
