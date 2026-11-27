// Browser regression suite for BUG-003 (admission upload controls).
//
// The upload component deliberately keeps its <input type=file> out of the layout
// (display:none) and exposes a visible "Browse Files" button instead. These tests
// therefore drive the visible button and observe the file chooser, and only touch the
// hidden input through setInputFiles() where a test needs a controlled selection
// (oversized or wrong-type files a real chooser would make awkward to produce).
//
// Covered: no nested interactive elements (1280px and 360px), accessible names that
// include the visible text, hint and label association, Tab reachability with a
// visible focus ring, Enter/Space opening the native chooser, selection announced and
// focus kept, replace and remove by keyboard, size/type/required validation announced
// via role=alert, independent controls, form submission carrying both files, touch
// targets and tapping on a mobile viewport.

const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');

const BASE = process.env.BASE || 'http://127.0.0.1:18082';
const CHROME_PATH = process.env.CHROME_BIN || '/usr/bin/google-chrome';

const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
const png = name => ({ name, mimeType: 'image/png', buffer: PNG });
const pdf = name => ({ name, mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4 test academic result document') });

const PHOTO = { input: '#application-photo', status: '#application-photo-status', name: /^Browse Files: Upload Student Passport Photograph/ };
const RESULT = { input: '#academic-result-file', status: '#academic-result-file-status', name: /^Browse Files: Upload Previous Academic Result/ };

// Interactive elements that contain other focusable/interactive elements.
function nestedInteractive() {
    const outer = '[role=button], [role=link], button, a[href], label';
    const inner = 'button, a[href], input:not([type=hidden]), select, textarea, [tabindex]:not([tabindex="-1"]), [role=button], [role=link]';
    return [...document.querySelectorAll(outer)].flatMap(node => {
        let kids = [...node.querySelectorAll(inner)];
        // A <label> wrapping its own single control is the normal pattern, not nesting.
        if (node.tagName === 'LABEL') kids = kids.filter(k => k !== node.control);
        return kids.length ? [{ tag: node.tagName, cls: node.className, role: node.getAttribute('role'), kids: kids.map(k => k.tagName) }] : [];
    });
}

async function openApply(browser, contextOptions = {}) {
    const context = await browser.newContext(contextOptions);
    const page = await context.newPage();
    // Playwright turns on file-chooser interception the first time something listens
    // for it, asynchronously. A keypress (unlike a click, which waits for actionability)
    // can open the chooser before that finishes, so the event is lost. Listening from
    // the start keeps interception on for the whole page.
    page.on('filechooser', () => {});
    await page.goto(BASE + '/apply', { waitUntil: 'domcontentloaded' });
    await page.locator('.upload-browse-btn').first().waitFor();
    return { context, page };
}

const browseButton = (page, which) => page.getByRole('button', { name: which.name });

async function chooseWithKeyboard(page, button, key, files) {
    await button.focus();
    const [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.keyboard.press(key)]);
    assert.equal(chooser.isMultiple(), false, 'each upload accepts a single file');
    await chooser.setFiles(files);
}

async function runTests() {
    console.log(`Starting BUG-003 Playwright regression suite against ${BASE}`);
    const launchOptions = { headless: true, args: ['--no-sandbox', '--disable-setuid-sandbox', '--disable-dev-shm-usage'] };
    if (CHROME_PATH) launchOptions.executablePath = CHROME_PATH;
    const browser = await chromium.launch(launchOptions);
    let passed = 0, failed = 0;

    async function test(name, fn) {
        process.stdout.write(`• ${name}... `);
        let context;
        const started = Date.now();
        try {
            context = await fn(c => { context = c; });
            console.log(`PASS (${Date.now() - started} ms)`);
            passed++;
        } catch (err) {
            console.log(`FAIL (${Date.now() - started} ms)`);
            console.error(`  Error in "${name}":`, err.message);
            failed++;
        } finally {
            if (context) await context.close().catch(() => {});
        }
    }

    try {
        await test('No nested interactive elements in upload controls on /apply (1280px)', async track => {
            const { context, page } = await openApply(browser, { viewport: { width: 1280, height: 800 } });
            track(context);
            const nested = await page.evaluate(nestedInteractive);
            assert.deepEqual(nested, [], `nested-interactive violations:\n${JSON.stringify(nested, null, 2)}`);
            const zones = await page.$$eval('.upload-dropzone', list => list.map(z => ({ role: z.getAttribute('role'), tabindex: z.getAttribute('tabindex') })));
            assert.equal(zones.length, 2);
            for (const z of zones) assert.deepEqual(z, { role: null, tabindex: null }, 'dropzone must not be a role=button / tab stop');
            return context;
        });

        await test('Upload controls expose accessible names, hints and labelled inputs', async track => {
            const { context, page } = await openApply(browser);
            track(context);
            for (const which of [PHOTO, RESULT]) {
                const button = browseButton(page, which);
                assert.equal(await button.count(), 1, `exactly one button named ${which.name}`);
                // WCAG 2.5.3: the accessible name contains the visible label.
                assert.equal((await button.innerText()).trim(), 'Browse Files');
                assert.match(await button.getAttribute('aria-label'), /\(required\)$/);
                // The format/size hint is programmatically associated.
                const hint = await button.evaluate(b => document.getElementById(b.getAttribute('aria-describedby'))?.textContent || '');
                assert.match(hint, /Maximum 5 MB/);

                // The real input is intentionally hidden: present, labelled, out of the tab order.
                const input = page.locator(which.input);
                await input.waitFor({ state: 'attached' });
                assert.equal(await input.isVisible(), false, 'file input stays hidden behind the Browse button');
                const info = await input.evaluate(i => ({ labels: [...i.labels].map(l => l.textContent.trim()), display: getComputedStyle(i).display, multiple: i.multiple }));
                assert.equal(info.display, 'none');
                assert.equal(info.multiple, false);
                assert.ok(info.labels.length === 1 && /^Upload /.test(info.labels[0]), `input ${which.input} has a <label for>`);

                const status = page.locator(which.status);
                assert.equal(await status.getAttribute('role'), 'status');
                assert.equal(await status.getAttribute('aria-live'), 'polite');
            }
            return context;
        });

        await test('Tab reaches each Browse button with a visible focus ring and 44px target', async track => {
            const { context, page } = await openApply(browser, { viewport: { width: 1280, height: 800 } });
            track(context);
            // Start from the control just before the photo upload and Tab forward like a keyboard user.
            await page.locator('input[name="date_of_birth"]').focus();
            const reached = [];
            for (let i = 0; i < 40 && reached.length < 2; i++) {
                await page.keyboard.press('Tab');
                const label = await page.evaluate(() => document.activeElement?.getAttribute('aria-label') || '');
                if (label.startsWith('Browse Files:')) {
                    const ring = await page.evaluate(() => {
                        const s = getComputedStyle(document.activeElement);
                        return { style: s.outlineStyle, width: parseFloat(s.outlineWidth), visible: document.activeElement.matches(':focus-visible') };
                    });
                    assert.ok(ring.visible && ring.style !== 'none' && ring.width >= 2, `focus ring visible on "${label}": ${JSON.stringify(ring)}`);
                    const box = await page.evaluate(() => { const r = document.activeElement.getBoundingClientRect(); return { w: r.width, h: r.height }; });
                    assert.ok(box.w >= 44 && box.h >= 44, `touch target for "${label}" is ${box.w}x${box.h}`);
                    reached.push(label);
                }
                assert.equal(await page.evaluate(() => document.activeElement?.matches('input[type=file]')), false, 'hidden file input must never take focus');
            }
            assert.equal(reached.length, 2, `both Browse buttons reachable by Tab, got ${JSON.stringify(reached)}`);
            assert.match(reached[0], /Passport/);
            assert.match(reached[1], /Academic Result/);
            return context;
        });

        await test('Passport photo: Enter opens chooser, selection announced, replace and remove by keyboard', async track => {
            const { context, page } = await openApply(browser);
            track(context);
            await chooseWithKeyboard(page, browseButton(page, PHOTO), 'Enter', png('passport-one.png'));

            await page.locator('.passport-preview img').waitFor();
            assert.match(await page.locator(PHOTO.status).textContent(), /passport-one\.png selected/);
            assert.equal(await page.locator(PHOTO.input).evaluate(i => i.files[0]?.name), 'passport-one.png');
            // Focus moves to Replace rather than being dropped on <body>.
            const replace = page.getByRole('button', { name: 'Replace Photo' });
            assert.ok(await replace.evaluate(b => b === document.activeElement), 'focus lands on Replace Photo after selection');

            // Replace with a different file using the keyboard.
            const [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.keyboard.press('Enter')]);
            await chooser.setFiles(png('passport-two.png'));
            await page.locator('.upload-meta-row small', { hasText: 'passport-two.png' }).waitFor();
            assert.match(await page.locator(PHOTO.status).textContent(), /passport-two\.png selected/);
            assert.equal(await page.locator(PHOTO.input).evaluate(i => i.files[0]?.name), 'passport-two.png');

            // Remove by keyboard: dropzone returns, input is cleared, focus returns to Browse.
            await page.getByRole('button', { name: 'Remove Photo' }).focus();
            await page.keyboard.press('Enter');
            await browseButton(page, PHOTO).waitFor();
            assert.match(await page.locator(PHOTO.status).textContent(), /file removed/);
            assert.equal(await page.locator(PHOTO.input).evaluate(i => i.files.length), 0);
            assert.ok(await browseButton(page, PHOTO).evaluate(b => b === document.activeElement), 'focus returns to Browse Files after removal');
            return context;
        });

        await test('Academic result: Space opens chooser; controls independent; size/type limits announced', async track => {
            const { context, page } = await openApply(browser);
            track(context);
            await chooseWithKeyboard(page, browseButton(page, RESULT), 'Space', pdf('result.pdf'));
            await page.locator('.pdf-card-preview .pdf-filename', { hasText: 'result.pdf' }).waitFor();
            assert.match(await page.locator(RESULT.status).textContent(), /result\.pdf selected/);

            // The photo control is untouched by the result selection.
            assert.equal(await browseButton(page, PHOTO).count(), 1, 'photo upload still shows its Browse button');
            assert.equal(await page.locator(PHOTO.input).evaluate(i => i.files.length), 0);
            assert.equal(await page.locator(PHOTO.status).textContent(), '');

            // Oversized replacement: rejected with an alert, the accepted PDF is kept.
            await page.setInputFiles(RESULT.input, { name: 'huge.pdf', mimeType: 'application/pdf', buffer: Buffer.alloc(5 * 1024 * 1024 + 1, 0x20) });
            const sizeAlert = page.locator('[data-form-error] [role=alert]');
            await sizeAlert.waitFor();
            assert.match(await sizeAlert.textContent(), /maximum allowed size of 5 MB/);
            assert.ok(await sizeAlert.evaluate(a => a === document.activeElement), 'error alert takes focus');
            assert.equal(await page.locator('.pdf-card-preview .pdf-filename').textContent(), 'result.pdf');
            assert.equal(await page.locator(RESULT.input).evaluate(i => i.files[0]?.name), 'result.pdf', 'input still holds the accepted file');

            // Wrong type on the photo control: rejected, nothing selected.
            await page.setInputFiles(PHOTO.input, pdf('not-a-photo.pdf'));
            await page.locator('[data-form-error] [role=alert]', { hasText: 'Invalid file format' }).waitFor();
            assert.equal(await page.locator(PHOTO.input).evaluate(i => i.files.length), 0);
            assert.equal(await browseButton(page, PHOTO).count(), 1);
            return context;
        });

        await test('Required-file validation and submission carry both uploads', async track => {
            const { context, page } = await openApply(browser, { viewport: { width: 1280, height: 900 } });
            track(context);
            const form = page.locator('#registration-form');
            await form.locator('[name=full_name]').fill('Test Applicant');
            await form.locator('[name=email]').fill('applicant@example.com');
            await form.locator('[name=class]').selectOption({ index: 1 });
            await form.locator('[name=gender]').selectOption('male');
            await form.locator('[name=date_of_birth]').fill('2015-01-01');
            await form.locator('[name=guardian_name]').fill('Test Guardian');
            await form.locator('[name=guardian_email]').fill('guardian@example.com');
            await form.locator('[name=guardian_phone]').fill('08000000000');
            await form.locator('input[name=passport_confirmation_type][value=compliant]').check();

            let posted = 0;
            await page.route('**/register', route => { posted++; route.fulfill({ status: 500, body: '{}' }); });
            const submit = form.locator('button[type=submit]');
            await submit.click();
            const alert = page.locator('[data-form-error] [role=alert]');
            await alert.waitFor();
            assert.match(await alert.textContent(), /passport photograph is required/i);
            assert.equal(posted, 0, 'no request is sent without the required photo');

            // Choose both files with the mouse: the photo by clicking the dropzone margin
            // (outside the button), the result by clicking its Browse button.
            const zone = page.locator('.upload-dropzone').first();
            let [chooser] = await Promise.all([page.waitForEvent('filechooser'), zone.click({ position: { x: 10, y: 10 } })]);
            await chooser.setFiles(png('passport.png'));
            [chooser] = await Promise.all([page.waitForEvent('filechooser'), browseButton(page, RESULT).click()]);
            await chooser.setFiles(pdf('report.pdf'));
            await page.locator('.passport-preview img').waitFor();
            await page.locator('.pdf-card-preview').waitFor();

            await page.unroute('**/register');
            let body = '';
            await page.route('**/register', async route => {
                body = route.request().postDataBuffer()?.toString('latin1') || '';
                await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ reg_number: 'RCA-TEST-0001', message: 'Received.' }) });
            });
            await submit.click();
            await page.getByText('RCA-TEST-0001').waitFor();
            assert.match(body, /name="avatar"; filename="passport\.png"/);
            assert.match(body, /name="academic_result"; filename="report\.pdf"/);
            return context;
        });

        await test('Mobile (360px, touch): no nesting, 44px targets, tap opens chooser, no overflow', async track => {
            const { context, page } = await openApply(browser, { viewport: { width: 360, height: 740 }, hasTouch: true, isMobile: true });
            track(context);
            const nested = await page.evaluate(nestedInteractive);
            assert.deepEqual(nested, [], `nested-interactive violations at 360px:\n${JSON.stringify(nested, null, 2)}`);
            for (const which of [PHOTO, RESULT]) {
                const button = browseButton(page, which);
                await button.scrollIntoViewIfNeeded();
                const box = await button.boundingBox();
                assert.ok(box.width >= 44 && box.height >= 44, `touch target ${box.width}x${box.height}`);
                const card = await page.locator('.upload-card-outer').first().boundingBox();
                assert.ok(card.x >= 0 && card.x + card.width <= 360 + 0.5, `upload card fits the viewport: ${JSON.stringify(card)}`);
            }
            const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
            assert.ok(overflow <= 0, `no horizontal page scroll (overflow ${overflow}px)`);

            const [chooser] = await Promise.all([page.waitForEvent('filechooser'), browseButton(page, PHOTO).tap()]);
            await chooser.setFiles(png('mobile.png'));
            await page.locator('.passport-preview img').waitFor();
            const remove = page.getByRole('button', { name: 'Remove Photo' });
            const removeBox = await remove.boundingBox();
            assert.ok(removeBox.height >= 44, `Remove Photo target height ${removeBox.height}`);
            await remove.tap();
            await browseButton(page, PHOTO).waitFor();
            return context;
        });
    } finally {
        await browser.close();
    }

    console.log(`\nBUG-003 Regression Suite Summary: ${passed} passed, ${failed} failed.`);
    if (failed > 0) process.exit(1);
}

runTests().catch(err => {
    console.error('Fatal error during test run:', err);
    process.exit(1);
});
