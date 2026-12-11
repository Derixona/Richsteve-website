// Reproducible visual/print smoke test using synthetic results, never live pupils.
// Start the local app, then run: BASE=http://localhost:3000 node frontend/tests/e2e/modern_results.cjs
// Optional: PLAYWRIGHT_MODULE, CHROMIUM_PATH, RESULT_TEST_OUTPUT_DIR.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { execFileSync } = require('node:child_process');
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const base = process.env.BASE || 'http://localhost:3000';
if (!['localhost', '127.0.0.1', '[::1]'].includes(new URL(base).hostname)) throw new Error('Use a local test server, not production.');
const out = process.env.RESULT_TEST_OUTPUT_DIR || fs.mkdtempSync(path.join(os.tmpdir(), 'result-ui-'));
fs.mkdirSync(out, { recursive: true });
const scores = [60, 30, 100, 70, 60, 70, 52, 70, 75, 44, 83, 79, 57, 80, 36];
const subjects = ['Agricultural Science', 'Basic Science', 'Basic Technology', 'Business Studies', 'C.C.A', 'C.R.S.', 'Civic Education', 'Computer Studies', 'English Language', 'History', 'Home Economics', 'Mathematics', 'P.H.E.', 'Security Education', 'Social Studies'];
const grade = score => score >= 75 ? 'A' : score >= 65 ? 'B' : score >= 55 ? 'C' : score >= 40 ? 'D' : 'E';
const termRows = subjects.map((subject, i) => ({ subject, ca_score: scores[i] === 100 ? 30 : 20, exam_score: scores[i] - (scores[i] === 100 ? 30 : 20), total_score: scores[i], grade: grade(scores[i]), remark: 'Published remark', subject_position: 1, subject_entries: 2, position: 2, session: '2026/2027', term: 'First Term', class: 'JSS 1', published_at: '2026-12-07T10:00:00Z', admin_remark: 'Synthetic reviewer remark for print testing.' }));
let rows = [...termRows, { ...termRows[0], subject: 'Previous term', session: '2025/2026', term: 'Third Term', total_score: 40, ca_score: 10, exam_score: 30 }];
let locked = false;
let student = false;
const html = `<!doctype html><html lang="en" data-theme="light"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Results UI test</title><link rel="stylesheet" href="/static/css/styles.css"><body><div class="portal" data-theme="light" style="display:block"><main class="workspace" id="fixture" style="max-width:1160px;margin:auto;padding:24px"><h1>Academic results</h1></main></div><script type="module">import {place,appendChildren} from '/static/js/core/dom.js';import {mountResults} from '/static/js/portal/results.js';const slot=place();mountResults(slot,{Role:'parent',Children:[{ID:11,FullName:'Sample Student',Class:'JSS 1',RegNumber:'DEMO-001'}]});appendChildren(document.getElementById('fixture'),[slot]);</script></body></html>`;
function pages(file) {
    try { return Number(execFileSync('pdfinfo', [file], { encoding: 'utf8' }).match(/Pages:\s+(\d+)/)[1]); }
    catch (error) { if (error.code === 'ENOENT') return null; throw error; }
}
(async () => {
    const browser = await chromium.launch({ headless: true, ...(process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH, args: ['--no-sandbox'] } : {}) });
    try {
        const page = await browser.newPage({ viewport: { width: 1440, height: 1100 }, reducedMotion: 'reduce' });
        const errors = [];
        page.on('pageerror', error => errors.push(error.message));
        await page.route('**/__results-ui-test*', route => route.fulfill({ contentType: 'text/html', body: student ? html.replace("Role:'parent'", "Role:'student',StudentName:'Sample Student',RegNumber:'DEMO-001',Class:'JSS 1'") : html }));
        await page.route('**/result/child-results?*', route => route.fulfill({ status: locked ? 403 : 200, contentType: 'application/json', body: JSON.stringify(locked ? { code: 'fee_outstanding', error: 'Fee clearance required', outstanding: 20000 } : rows) }));
        await page.route('**/result/my-results', route => route.fulfill({ contentType: 'application/json', body: JSON.stringify(rows) }));
        const visit = () => page.goto(`${base}/__results-ui-test?child_id=11`);
        await visit();
        await page.waitForSelector('.result-subject-row');
        assert.equal(await page.locator('.result-subject-row').count(), 15);
        assert.match(await page.locator('.result-stat-featured').innerText(), /64\.40%/);
        assert.equal(await page.locator('.result-details-card,.result-details-table').count(), 0, 'parent page must not repeat the subject breakdown');
        assert.equal(await page.locator('.result-chart-card .result-review-note').count(), 1, 'keep the office remark below the chart');
        assert.match(await page.locator('.result-chart-card .result-review-note').innerText(), /Synthetic reviewer remark/);
        for (const width of [768, 390, 320]) {
            await page.setViewportSize({ width, height: 900 });
            assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1), false, `page overflow at ${width}px`);
        }
        await page.setViewportSize({ width: 1440, height: 1100 });
        await page.getByRole('button', { name: 'Preview report card', exact: true }).click();
        await page.emulateMedia({ media: 'print' });
        assert.equal(await page.locator('.official-result-sheet:visible').count(), 1);
        assert.equal(await page.locator('.sheet-footer-section:visible').count(), 1);
        const modalPDF = path.join(out, 'report-modal.pdf');
        await page.pdf({ path: modalPDF, format: 'A4', preferCSSPageSize: true, printBackground: true });
        if (pages(modalPDF) !== null) assert.equal(pages(modalPDF), 1, '15 subjects must fit one A4 page');
        await page.emulateMedia({ media: 'screen' });
        await page.getByRole('button', { name: 'Close preview', exact: true }).click();
        await page.emulateMedia({ media: 'print' });
        assert.equal(await page.locator('.official-result-sheet:visible').count(), 1);
        const directPDF = path.join(out, 'report-direct.pdf');
        await page.pdf({ path: directPDF, format: 'A4', preferCSSPageSize: true, printBackground: true });
        if (pages(directPDF) !== null) assert.equal(pages(directPDF), 1);
        await page.emulateMedia({ media: 'screen' });
        await page.locator('.result-toolbar select').selectOption(JSON.stringify(['2025/2026', 'Third Term']));
        assert.match(await page.locator('.result-stat-featured').innerText(), /40\.00%/);
        assert.equal(await page.locator('.result-details-table').count(), 0);
        assert.equal(await page.locator('.result-subject-row').count(), 1, 'chart follows selected term');
        await page.evaluate(() => import('/static/js/core/theme.js').then(module => module.setTheme('dark')));
        await page.screenshot({ path: path.join(out, 'results-dark.png'), fullPage: true });
        locked = true;
        await visit();
        await page.waitForSelector('.fee-restriction-overlay-card');
        assert.equal(await page.locator('.result-subject-row,.official-result-sheet,.result-review-note').count(), 0);
        locked = false;
        rows = Array.from({ length: 35 }, (_, index) => ({ ...termRows[index % termRows.length], subject: `Long report subject ${index + 1}` }));
        await visit();
        await page.waitForSelector('.result-subject-row');
        await page.emulateMedia({ media: 'print' });
        const longPDF = path.join(out, 'report-long.pdf');
        await page.pdf({ path: longPDF, format: 'A4', preferCSSPageSize: true, printBackground: true });
        if (pages(longPDF) !== null) assert.ok(pages(longPDF) >= 2);
        try {
            const text = execFileSync('pdftotext', [longPDF, '-'], { encoding: 'utf8' });
            assert.match(text, /Long report subject 35/);
            assert.match(text, /Synthetic reviewer remark/);
            assert.match(text, /Principal’s Signature/);
        } catch (error) { if (error.code !== 'ENOENT') throw error; }
        await page.emulateMedia({ media: 'screen' });
        rows = [];
        await visit();
        await page.getByRole('heading', { name: 'No published results yet' }).waitFor();
        assert.equal(await page.locator('.official-result-sheet,.result-subject-row').count(), 0);
        assert.equal(await page.getByRole('button', { name: 'Preview report card', exact: true }).count(), 0);
        student = true;
        rows = termRows;
        await visit();
        await page.waitForSelector('.result-subject-row');
        assert.equal(await page.locator('.result-subject-row').count(), 15);
        assert.equal(await page.getByLabel('Select a child').count(), 0);
        assert.equal(await page.locator('.result-details-table tbody tr').count(), 15, 'retain the inactive student layout');
        assert.equal(await page.locator('.result-review-note').count(), 1, 'do not duplicate remarks');
        assert.match(await page.locator('.result-stat-featured').innerText(), /64\.40%/);
        assert.deepEqual(errors, []);
        console.log('PASS parent duplicate breakdown removed, office remark retained, inactive student layout preserved, responsive charts, selected-term totals, light/dark mode, fee lock, single-copy A4 printing and multipage long reports.');
        console.log(`Test output: ${out}`);
    } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
