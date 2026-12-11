// Synthetic, exact-shell dashboard printing. No sign-in or live school data.
// From backend: DASHBOARD_PRINT_SNAPSHOT_DIR=/tmp/dashboard-print go test ./handlers -run TestDashboardPrintTemplates -count=1
// From root: DASHBOARD_PRINT_SNAPSHOT_DIR=/tmp/dashboard-print node frontend/tests/e2e/dashboard_printing.cjs
// Requires Playwright, Chromium, pdfinfo and pdftotext (Poppler).
// Optional PLAYWRIGHT_MODULE, CHROMIUM_PATH, DASHBOARD_PRINT_OUTPUT_DIR.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const fs = require('node:fs'), path = require('node:path'), os = require('node:os'), assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const root = path.resolve(__dirname, '../..'), snapshots = process.env.DASHBOARD_PRINT_SNAPSHOT_DIR;
assert(snapshots, 'Generate dashboard snapshots first');
const out = process.env.DASHBOARD_PRINT_OUTPUT_DIR || fs.mkdtempSync(path.join(os.tmpdir(), 'dashboard-printing-'));
fs.mkdirSync(out, { recursive: true });
const origin = 'https://dashboard-print.example.invalid';
const payment = { id: 18, student_name: 'Receipt Test Child', student_reg_number: 'PRINT-REG-018', student_class: 'JSS 1', amount_paid: 60500, fee_amount: 60000, charge_amount: 500, fee_type: 'School Fees', payment_status: 'success', approval_status: 'approved', payment_reference: 'PRINT-REFERENCE-01234567890123456789', date_paid: '2026-12-07T10:00:00Z', academic_session: '2026/2027', term: 'First Term', approved_by: 'Test Bursary', approved_at: '2026-12-07T11:00:00Z' };
const subjects = ['Agricultural Science', 'Basic Science', 'Basic Technology', 'Business Studies', 'C.C.A', 'C.R.S.', 'Civic Education', 'Computer Studies', 'English Language', 'History', 'Home Economics', 'Mathematics', 'P.H.E.', 'Security Education'];
(async () => {
 const browser = await chromium.launch({ headless: true, ...(process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH, args: ['--no-sandbox', '--disable-dev-shm-usage'] } : {}) });
 try {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 1000 }, reducedMotion: 'reduce' });
  const page = await ctx.newPage(), errors = [];
  page.on('pageerror', e => errors.push(e.message));
  let assignmentMode = 'full';
  await ctx.route('**/*', route => {
   const u = new URL(route.request().url());
   if (u.origin !== origin) return route.abort();
   if (u.pathname === '/static/js/portal.js') return route.fulfill({ contentType: 'text/javascript', body: '// Shell only: scenarios mount their own components.' });
   if (u.pathname.startsWith('/static/')) {
    let file = path.join(root, u.pathname);
    // For proving this regression detects the former blank preview, developers
    // may explicitly substitute a saved pre-fix styles.css from their machine.
    if (u.pathname === '/static/css/styles.css' && process.env.PRINT_TEST_STYLES) file = process.env.PRINT_TEST_STYLES;
    return fs.existsSync(file) ? route.fulfill({ contentType: { '.js': 'text/javascript', '.css': 'text/css', '.png': 'image/png', '.svg': 'image/svg+xml' }[path.extname(file)] || 'application/octet-stream', body: fs.readFileSync(file) }) : route.fulfill({ status: 404, body: 'missing' });
   }
   if (u.pathname === '/payment/all' || u.pathname === '/payment/18') return route.fulfill({contentType:'application/json',body:JSON.stringify(u.pathname === '/payment/all' ? [payment] : payment)});
   if (u.pathname === '/result/my-assignments') return route.fulfill({ status: assignmentMode === 'error' ? 503 : 200, contentType: 'application/json', body: JSON.stringify(assignmentMode === 'error' ? { error: 'Assignments temporarily unavailable' } : { assignments: assignmentMode === 'empty' ? [] : [...subjects.map((s, i) => ({ class_id: 1, class_name: 'JSS 1', subject_id: i + 1, subject_name: s })), { class_id: 2, class_name: 'JSS 2', subject_id: 15, subject_name: 'An exceptionally long subject name that must wrap without clipping on a narrow phone screen' }] }) });
   const role = u.pathname.split('/').pop();
   const file = path.join(snapshots, role + '.html');
   return fs.existsSync(file) ? route.fulfill({ contentType: 'text/html', body: fs.readFileSync(file) }) : route.fulfill({ status: 404, body: 'unknown fixture' });
  });
  async function visit(role, theme = 'light') {
   await page.goto(origin + '/fixture/' + role);
   await page.evaluate(t => { document.documentElement.dataset.theme = t; window.printCalls = 0; window.print = () => { window.printCalls++; }; }, theme);
  }
  async function scenario(kind, options = {}) {
   await page.evaluate(async ({ kind, payment, options }) => {
    const { el } = await import('/static/js/core/dom.js');
    const { Modal, Table } = await import('/static/js/core/ui.js');
    const { OfficialPaymentReceipt } = await import('/static/js/portal/receipt.js');
    const { OfficialResultSheet } = await import('/static/js/portal/result-sheet.js');
    const workspace = document.querySelector('.workspace');
    const stack = el('div', { class: 'stack' }, el('section', { class: 'card' }, 'BACKGROUND-DASHBOARD-DO-NOT-PRINT'));
    workspace.replaceChildren(stack);
    const report = name => OfficialResultSheet({ studentName: name, regNumber: 'PRINT-REPORT-001', studentClass: 'JSS 1', session: '2026/2027', term: 'First Term', teacherRemark: 'Teacher print remark', adminRemark: 'Principal print remark', results: Array.from({ length: options.long ? 40 : 15 }, (_, i) => ({ subject: `Report Subject ${i + 1}`, ca_score: 25, exam_score: 60, total_score: 85 })) });
    if (kind.startsWith('receipt')) {
     const receipt = OfficialPaymentReceipt({ payment: { ...payment, ...(options.statuses || {}) } });
     if (kind === 'receipt-inline') stack.append(el('section', { class: 'card' }, el('div', { class: 'payment-detail-body' }, receipt)));
     if (kind === 'receipt-modal') window.testModal = Modal({ title: 'Receipt preview', children: [receipt] });
     if (kind === 'receipt-nested-modal') window.testModal = Modal({ title: 'Payment record', children: [el('div', { class: 'payment-detail-body' }, el('div', { class: 'stack' }, receipt))] });
    }
    if (kind === 'report-inline') stack.append(el('section', { class: 'card' }, el('div', null, report('Direct Report Child'))));
    if (kind === 'report-modal') {
     stack.append(report('BACKGROUND-REPORT-CHILD'));
     window.testModal = Modal({ title: 'Report preview', children: [el('div', { class: 'report-preview-wrapper' }, report('Modal Report Child'))] });
    }
    if (kind === 'generic-table') {
     stack.replaceChildren(el('section', { class: 'card' }, el('h2', null, 'Dashboard register'), Table({ label: 'Print all records', headers: ['Record', 'Details'], rows: Array.from({ length: 85 }, (_, i) => [`Record ${i + 1}`, `REGISTER-ROW-${i + 1}`]) })));
     const table = stack.querySelector('.table-scroll'); table.style.maxHeight = '100px'; table.style.overflow = 'auto';
    }
   }, { kind, payment, options });
  }
  async function pdf(name, expected, excluded = [], onePage = false, printBackground = true) {
   await page.emulateMedia({media:'print'});
   const file = path.join(out, name + '.pdf');
   await page.pdf({ path: file, format: 'A4', preferCSSPageSize: true, printBackground });
   const text = execFileSync('pdftotext', ['-layout', file, '-'], { encoding: 'utf8' });
   for (const value of expected) assert(text.includes(value), `${name}: PDF missing ${value}`);
   for (const value of excluded) assert(!text.includes(value), `${name}: printed unrelated ${value}`);
   const info = execFileSync('pdfinfo', [file], { encoding: 'utf8' }), pages = Number(info.match(/Pages:\s+(\d+)/)[1]);
   if (onePage) assert.equal(pages, 1, `${name}: expected one A4 page`);
   await page.emulateMedia({media:null});
   return pages;
  }
  // All four active roles share the print engine; include the inactive student
  // template without enabling its account flow. Tests use only synthetic data.
  for (const role of ['parent', 'admin', 'staff', 'teacher', 'student']) for (const theme of ['light', 'dark']) {
   for (const kind of ['receipt-inline', 'receipt-modal', 'receipt-nested-modal', 'report-inline', 'report-modal']) {
    await visit(role, theme); await scenario(kind);
    if (kind.startsWith('receipt')) {
     await page.getByRole('button', { name: '⎙ Print Receipt', exact: true }).click();
     assert.equal(await page.evaluate(() => window.printCalls), 1);
     await page.getByRole('button', { name: '⤓ Download Receipt (PDF)', exact: true }).click();
     assert.equal(await page.evaluate(() => window.printCalls), 2);
    } else if (kind === 'report-modal') {
     const target = page.locator('dialog');
     await target.getByRole('button', { name: 'Print report', exact: true }).click();
     await target.getByRole('button', { name: 'Save as PDF', exact: true }).click();
     assert.equal(await page.evaluate(() => window.printCalls), 2);
    }
    await pdf(`${role}-${theme}-${kind}`, kind.startsWith('receipt') ? ['OFFICIAL PAYMENT RECEIPT', 'Receipt Test Child', 'PRINT-REG-018', 'School Fees', '60,500', 'Test Bursary', 'Authorized Bursary', 'Official Financial Record'] : [kind === 'report-modal' ? 'Modal Report Child' : 'Direct Report Child', 'Report Subject 15', 'Teacher print remark', 'Principal print remark', 'Principal’s Signature'], ['BACKGROUND-DASHBOARD-DO-NOT-PRINT', ...(kind === 'report-modal' ? ['BACKGROUND-REPORT-CHILD'] : [])], true);
   }
   await visit(role, theme); await scenario('generic-table');
   await page.emulateMedia({media:'print'});
   assert.equal(await page.locator('.table-scroll td').first().evaluate(n=>getComputedStyle(n).color),'rgb(23, 51, 79)');
   assert.equal(await page.locator('.table-scroll td').first().evaluate(n=>getComputedStyle(n).backgroundColor),'rgb(255, 255, 255)');
   await page.emulateMedia({media:'screen'});
   assert(await pdf(`${role}-${theme}-register`, ['Dashboard register', 'REGISTER-ROW-1', 'REGISTER-ROW-85']) >= 2, 'long dashboard tables paginate');
   console.log(`PASS ${role}/${theme}: inline + direct/nested-dialog receipts; inline/dialog reports; all register rows`);
  }
  // Actual payment-history entry points inside the parent dashboard's nested
  // payment stack: both Receipt and Details -> View Official Receipt.
  for (const role of ['parent', 'admin', 'staff']) {
   await visit(role, 'dark');
   await page.evaluate(async role => {
    const {el} = await import('/static/js/core/dom.js');
    const {mountPaymentHistory} = await import('/static/js/portal/payments.js');
    const host = el('div', {class:'stack'});
    document.querySelector('.workspace').replaceChildren(el('div',{class:'parent-workspace'},el('section',{class:'parent-detail-panel'},host)));
    mountPaymentHistory(host,{Role:role,SelectedChildID:18});
   },role);
   await page.getByRole('button',{name:'Receipt',exact:true}).click();
   await page.getByRole('button',{name:'⎙ Print Receipt',exact:true}).click();
   await pdf(`${role}-actual-receipt`,['OFFICIAL PAYMENT RECEIPT','Receipt Test Child','Test Bursary'],['Payment history'],true);
   await page.getByRole('button',{name:'Close Receipt',exact:true}).click();
   await page.getByRole('button',{name:'Details',exact:true}).click();
   await page.getByRole('button',{name:'View Official Receipt',exact:true}).waitFor();
   await pdf(`${role}-actual-details`,['Receipt Test Child','PRINT-REFERENCE-01234567890123456789','School Fees'],['Payment history'],true);
   await page.getByRole('button',{name:'View Official Receipt',exact:true}).click();
   await pdf(`${role}-actual-details-receipt`,['OFFICIAL PAYMENT RECEIPT','Receipt Test Child','Test Bursary'],['Payment history'],true);
   await page.getByRole('button',{name:'Close Receipt',exact:true}).click();
   await page.getByRole('heading',{name:'Payment record',exact:true}).waitFor();
  }
  // A long report must paginate without losing its final row or remarks.
  await visit('parent', 'dark'); await scenario('report-modal', { long: true });
  assert(await pdf('long-report', ['Report Subject 40', 'Principal print remark', 'Principal’s Signature'], ['BACKGROUND-REPORT-CHILD']) >= 2);
  await visit('parent','dark'); await scenario('receipt-nested-modal');
  await pdf('receipt-backgrounds-disabled',['OFFICIAL PAYMENT RECEIPT','Receipt Test Child','Test Bursary'],[],true,false);
  await visit('teacher','dark'); await scenario('generic-table');
  await pdf('register-backgrounds-disabled',['Dashboard register','REGISTER-ROW-85'],[],false,false);
  // Renderer gates remain unchanged: no document or print buttons for unapproved payments.
  for (const statuses of [{ payment_status: 'pending', approval_status: 'approved' }, { payment_status: 'success', approval_status: 'pending' }]) {
   await visit('parent'); await scenario('receipt-nested-modal', { statuses });
   assert.equal(await page.locator('.receipt-border-frame').count(), 0);
   assert.equal(await page.getByRole('button', { name: /Print Receipt|Download Receipt/ }).count(), 0);
  }
  // The teacher's subjects are grouped rather than repeated table rows.
  for (const theme of ['light', 'dark']) for (const width of [1440, 768, 390, 320]) {
   await page.setViewportSize({ width, height: 1000 }); await visit('teacher', theme);
   await page.evaluate(async () => { const { mountTeacherAssignments } = await import('/static/js/portal/teacher-assignments.js'); mountTeacherAssignments(document.querySelector('[data-my-assignments]')); });
   await page.locator('.teacher-assignment-subjects').first().waitFor();
   assert.equal(await page.locator('.teacher-assignment-heading h3').count(), 2);
   assert.equal(await page.locator('.teacher-assignment-heading h3').first().textContent(), 'JSS 1');
   assert.equal(await page.locator('.teacher-assignment-subjects').first().locator('li').count(), 14);
   assert.equal(await page.locator('[data-my-assignments] table').count(), 0);
   assert.match(await page.locator('.teacher-assignments-summary').textContent(), /2 classes · 15 subject assignments/);
   assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1), `assignments page overflow ${theme}/${width}`);
   assert(await page.locator('.teacher-assignment-subjects').last().evaluate(n => n.scrollWidth <= n.clientWidth + 1), 'long subject wraps');
   await page.locator('.teacher-assignments-card').screenshot({ path: path.join(out, `assignments-${theme}-${width}.png`) });
   await pdf(`assignments-${theme}-${width}`, ['My assignments', 'Agricultural Science', 'Security Education', 'JSS 2']);
  }
  assignmentMode = 'empty'; await visit('teacher');
  await page.evaluate(async () => { const { mountTeacherAssignments } = await import('/static/js/portal/teacher-assignments.js'); mountTeacherAssignments(document.querySelector('[data-my-assignments]')); });
  await page.getByText(/No teaching assignments yet/).waitFor();
  assignmentMode = 'error'; await visit('teacher');
  await page.evaluate(async () => { const { mountTeacherAssignments } = await import('/static/js/portal/teacher-assignments.js'); mountTeacherAssignments(document.querySelector('[data-my-assignments]')); });
  await page.getByRole('button', { name: 'Try again', exact: true }).waitFor();
  assignmentMode = 'full'; await page.getByRole('button', { name: 'Try again', exact: true }).click(); await page.locator('.teacher-assignment-subjects').first().waitFor();
  assert.deepEqual(errors, []);
  console.log('PASS long report + approval gates + teacher assignments responsive/themes/print/empty/retry. Output:', out);
 } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
