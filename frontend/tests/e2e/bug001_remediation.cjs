// Automated regression test suite for BUG-001 remediation
// Verifies that credentials and personal data are NEVER transmitted via URL query parameters
// across all conditions: normal submission, delayed scripts, disabled scripts, Enter key,
// empty fields, invalid fields, network failure, and throttled mobile connections.

const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');

const BASE = process.env.BASE || 'http://127.0.0.1:18082';
const CHROME_PATH = process.env.CHROME_BIN || '/usr/bin/google-chrome';

const SENSITIVE_QUERY_PATTERNS = [
    /[?&]password=/i,
    /[?&]identifier=/i,
    /[?&]email=/i,
    /[?&]new_password=/i,
    /[?&]confirm_password=/i,
    /[?&]message=/i,
    /[?&]full_name=/i,
    /[?&]guardian_name=/i,
    /[?&]guardian_email=/i,
    /[?&]guardian_phone=/i,
    /[?&]phone_number=/i,
];

function assertNoSensitiveQuery(urlStr, contextDesc) {
    for (const pattern of SENSITIVE_QUERY_PATTERNS) {
        assert.ok(
            !pattern.test(urlStr),
            `LEAK DETECTED [${contextDesc}]: sensitive data found in URL query parameter!\nURL: ${urlStr}\nPattern: ${pattern}`
        );
    }
}

async function runTests() {
    console.log(`Starting BUG-001 Playwright regression suite against ${BASE}`);
    const launchOptions = {
        headless: true,
        args: ['--no-sandbox', '--disable-setuid-sandbox', '--disable-dev-shm-usage'],
    };
    if (CHROME_PATH) {
        launchOptions.executablePath = CHROME_PATH;
    }

    const browser = await chromium.launch(launchOptions);
    let passed = 0;
    let failed = 0;

    async function test(name, fn) {
        process.stdout.write(`• ${name}... `);
        try {
            await fn();
            console.log('✓ PASS');
            passed++;
        } catch (err) {
            console.log('✗ FAIL');
            console.error(`  Error in "${name}":`, err.message || err);
            failed++;
        }
    }

    try {
        // -------------------------------------------------------------
        // TEST 1: Delayed JavaScript Loading (Login Form)
        // -------------------------------------------------------------
        await test('Delayed JS Loading: Submit button is disabled before scripts load (Login)', async () => {
            const ctx = await browser.newContext();
            const page = await ctx.newPage();

            let releasePublicJs = null;
            const publicJsPromise = new Promise(resolve => { releasePublicJs = resolve; });

            // Delay public.js
            await page.route('**/static/js/public.js', async route => {
                await publicJsPromise;
                await route.continue();
            });

            // Monitor document requests to ensure no native GET with credentials is made
            page.on('request', req => {
                if (req.resourceType() === 'document') {
                    assertNoSensitiveQuery(req.url(), 'Delayed JS document request');
                }
            });

            await page.goto(`${BASE}/login`, { waitUntil: 'commit' });

            // 1. Verify submit button is disabled in HTML while script is loading
            const submitBtn = page.locator('#login-form button[type="submit"]');
            await submitBtn.waitFor({ state: 'attached', timeout: 5000 });
            assert.ok(await submitBtn.isDisabled(), 'submit button must be disabled before JS loads');

            // 2. Type credentials while script is loading
            await page.fill('#identifier', 'test_applicant@example.com');
            await page.fill('#password', 'TestPassword123!');

            // 3. Press Enter on password field before script finishes loading
            await page.locator('#password').press('Enter');

            // 4. Verify no navigation happened and URL is clean
            assertNoSensitiveQuery(page.url(), 'Delayed JS Enter key');
            assert.equal(new URL(page.url()).pathname, '/login');

            // 5. Release script and wait for initialization
            releasePublicJs();
            await page.waitForFunction(() => {
                const btn = document.querySelector('#login-form button[type="submit"]');
                return btn && !btn.disabled;
            }, { timeout: 8000 });

            // 6. Submit button should now be enabled and safe
            assert.ok(!(await submitBtn.isDisabled()), 'submit button must be enabled once JS initializes');
            assertNoSensitiveQuery(page.url(), 'Post-initialization URL');

            await ctx.close();
        });

        // -------------------------------------------------------------
        // TEST 2: Delayed JavaScript Loading (Other Forms)
        // -------------------------------------------------------------
        await test('Delayed JS Loading: Submit button is disabled before scripts load (Forgot, Reset, Activate, Feedback, Apply)', async () => {
            const ctx = await browser.newContext();
            const page = await ctx.newPage();

            // Delay all public JS
            let releaseScripts = null;
            const scriptsPromise = new Promise(resolve => { releaseScripts = resolve; });
            await page.route('**/static/js/public/**', async route => {
                await scriptsPromise;
                await route.continue();
            });
            await page.route('**/static/js/public.js', async route => {
                await scriptsPromise;
                await route.continue();
            });

            const pagesToCheck = [
                { path: '/forgot-password', formId: '#forgot-form' },
                { path: '/reset-password?token=test-sample-token', formId: 'form[data-token-fields]' },
                { path: '/activate?token=test-sample-token', formId: 'form[data-token-fields]' },
                { path: '/feedback', formId: '#feedback-form' },
                { path: '/apply', formId: '#registration-form' },
            ];

            for (const item of pagesToCheck) {
                await page.goto(`${BASE}${item.path}`, { waitUntil: 'commit' });
                const formLocator = page.locator(item.formId);
                const formCount = await formLocator.count();
                if (formCount > 0) {
                    const submitBtn = page.locator(`${item.formId} button[type="submit"]`).first();
                    await submitBtn.waitFor({ state: 'attached', timeout: 5000 });
                    assert.ok(
                        await submitBtn.isDisabled(),
                        `submit button in ${item.path} must be disabled while JS is loading`
                    );
                }
                assertNoSensitiveQuery(page.url(), `Delayed JS on ${item.path}`);
            }

            releaseScripts();
            await ctx.close();
        });

        // -------------------------------------------------------------
        // TEST 3: JavaScript Disabled Completely
        // -------------------------------------------------------------
        await test('JavaScript Disabled: Forms declare method="post" and never leak into GET query parameters', async () => {
            const ctx = await browser.newContext({ javaScriptEnabled: false });
            const page = await ctx.newPage();

            const documentRequests = [];
            page.on('request', req => {
                if (req.resourceType() === 'document') {
                    documentRequests.push({ url: req.url(), method: req.method() });
                    assertNoSensitiveQuery(req.url(), 'No-JS document request');
                }
            });

            // 1. Check Login
            await page.goto(`${BASE}/login`);
            const loginForm = page.locator('#login-form');
            assert.equal(await loginForm.getAttribute('method'), 'post');
            assert.equal(await loginForm.getAttribute('action'), '/login');
            assert.ok(await page.locator('#login-form button[type="submit"]').isDisabled());

            // 2. Check Forgot Password
            await page.goto(`${BASE}/forgot-password`);
            const forgotForm = page.locator('#forgot-form');
            assert.equal(await forgotForm.getAttribute('method'), 'post');
            assert.equal(await forgotForm.getAttribute('action'), '/password/forgot');

            // 3. Check Reset Password
            await page.goto(`${BASE}/reset-password?token=sample-token`);
            const resetForm = page.locator('form[data-token-fields]');
            assert.equal(await resetForm.getAttribute('method'), 'post');
            assert.equal(await resetForm.getAttribute('action'), '/password/reset');

            // 4. Check Activate
            await page.goto(`${BASE}/activate?token=sample-token`);
            const activateForm = page.locator('form[data-token-fields]');
            assert.equal(await activateForm.getAttribute('method'), 'post');
            assert.equal(await activateForm.getAttribute('action'), '/account/activate');

            // 5. Check Apply
            await page.goto(`${BASE}/apply`);
            const applyForm = page.locator('#registration-form');
            assert.equal(await applyForm.getAttribute('method'), 'post');
            assert.equal(await applyForm.getAttribute('action'), '/apply');

            // 6. Test Feedback No-JS submission
            await page.goto(`${BASE}/feedback`);
            const feedbackForm = page.locator('#feedback-form');
            assert.equal(await feedbackForm.getAttribute('method'), 'post');
            assert.equal(await feedbackForm.getAttribute('action'), '/feedback');

            // With JS disabled, fill feedback and submit via noscript button
            await page.fill('input[name="name"]', 'Parent Observer');
            await page.fill('input[name="email"]', 'parent_nojs@example.com');
            await page.fill('textarea[name="message"]', 'This is a test feedback message submitted with JavaScript disabled.');

            const noscriptSubmit = page.locator('noscript button[type="submit"]');
            if (await noscriptSubmit.count() > 0) {
                await Promise.all([
                    page.waitForNavigation(),
                    noscriptSubmit.click(),
                ]);

                // The redirected URL must NOT contain user feedback text in query params
                assertNoSensitiveQuery(page.url(), 'No-JS feedback redirect');
                assert.ok(!page.url().includes('parent_nojs'), 'email leaked in redirect');
                assert.ok(!page.url().includes('Parent+Observer'), 'name leaked in redirect');
            }

            // Verify all document requests had no sensitive queries
            for (const req of documentRequests) {
                assertNoSensitiveQuery(req.url, 'No-JS request audit');
            }

            await ctx.close();
        });

        // -------------------------------------------------------------
        // TEST 4: Keyboard Enter Submission with JS Enabled
        // -------------------------------------------------------------
        await test('Keyboard Enter Submission: Enter key does not create query string parameters', async () => {
            const ctx = await browser.newContext();
            const page = await ctx.newPage();

            page.on('request', req => {
                if (req.resourceType() === 'document') {
                    assertNoSensitiveQuery(req.url(), 'Enter key request');
                }
            });

            // 1. Login with Enter
            await page.goto(`${BASE}/login`, { waitUntil: 'networkidle' });
            await page.fill('#identifier', 'enter_test_user@example.com');
            await page.fill('#password', 'EnterTestPassword123!');
            await page.locator('#password').press('Enter');

            // Wait for AJAX response / shake / error notice
            await page.waitForTimeout(500);
            assertNoSensitiveQuery(page.url(), 'Login after Enter key');
            assert.equal(new URL(page.url()).pathname, '/login');

            // 2. Forgot Password with Enter
            await page.goto(`${BASE}/forgot-password`, { waitUntil: 'networkidle' });
            await page.fill('input[name="email"]', 'enter_forgot@example.com');
            await page.locator('input[name="email"]').press('Enter');
            await page.waitForTimeout(500);
            assertNoSensitiveQuery(page.url(), 'Forgot password after Enter key');
            assert.equal(new URL(page.url()).pathname, '/forgot-password');

            // 3. Reset Password with Enter
            await page.goto(`${BASE}/reset-password?token=fake-token`, { waitUntil: 'networkidle' });
            if (await page.locator('input[name="new_password"]').isVisible()) {
                await page.fill('input[name="new_password"]', 'NewPass12345!');
                await page.fill('input[name="confirm_password"]', 'NewPass12345!');
                await page.locator('input[name="confirm_password"]').press('Enter');
                await page.waitForTimeout(500);
                assertNoSensitiveQuery(page.url(), 'Reset password after Enter key');
            }

            await ctx.close();
        });

        // -------------------------------------------------------------
        // TEST 5: Empty Fields Submission
        // -------------------------------------------------------------
        await test('Empty Fields: Client & HTML5 validation halt submission cleanly without URL leaks', async () => {
            const ctx = await browser.newContext();
            const page = await ctx.newPage();

            await page.goto(`${BASE}/login`, { waitUntil: 'networkidle' });
            const submitBtn = page.locator('#login-form button[type="submit"]');
            await submitBtn.click();
            await page.waitForTimeout(300);

            assertNoSensitiveQuery(page.url(), 'Login empty fields');
            assert.equal(new URL(page.url()).pathname, '/login');

            await page.goto(`${BASE}/forgot-password`, { waitUntil: 'networkidle' });
            await page.locator('#forgot-form button[type="submit"]').click();
            await page.waitForTimeout(300);

            assertNoSensitiveQuery(page.url(), 'Forgot password empty fields');
            assert.equal(new URL(page.url()).pathname, '/forgot-password');

            await page.goto(`${BASE}/feedback`, { waitUntil: 'networkidle' });
            await page.locator('#feedback-form button[type="submit"]').first().click();
            await page.waitForTimeout(300);

            assertNoSensitiveQuery(page.url(), 'Feedback empty fields');
            assert.equal(new URL(page.url()).pathname, '/feedback');

            await ctx.close();
        });

        // -------------------------------------------------------------
        // TEST 6: Invalid Fields Handling
        // -------------------------------------------------------------
        await test('Invalid Fields: Mismatched passwords and invalid formats show errors without URL leaks', async () => {
            const ctx = await browser.newContext();
            const page = await ctx.newPage();

            // Mismatched passwords on Reset Password
            await page.goto(`${BASE}/reset-password?token=sample-test-token`, { waitUntil: 'networkidle' });
            if (await page.locator('input[name="new_password"]').isVisible()) {
                await page.fill('input[name="new_password"]', 'CorrectLengthPassword1!');
                await page.fill('input[name="confirm_password"]', 'DifferentPassword2!');
                await page.locator('form[data-token-fields] button[type="submit"]').click();

                // Expect error notice
                await page.locator('[data-form-error] .notice.error').waitFor({ timeout: 4000 });
                const errorText = await page.locator('[data-form-error] .notice.error').innerText();
                assert.match(errorText, /passwords do not match/i);
                assertNoSensitiveQuery(page.url(), 'Reset password mismatch');
            }

            // Incomplete application form
            await page.goto(`${BASE}/apply`, { waitUntil: 'domcontentloaded' });
            if (await page.locator('#registration-form').count() > 0) {
                await page.fill('input[name="full_name"]', 'Incomplete Applicant');
                await page.fill('input[name="email"]', 'valid@example.com');
                // Deliberately omit required fields (class, gender, DOB, passport)
                await page.locator('#registration-form button[type="submit"]').click();
                await page.waitForTimeout(400);
            }
            assertNoSensitiveQuery(page.url(), 'Apply incomplete fields');
            assert.equal(new URL(page.url()).pathname, '/apply');

            await ctx.close();
        });

        // -------------------------------------------------------------
        // TEST 7: Network Interruption
        // -------------------------------------------------------------
        await test('Network Interruption: Failed or aborted network requests do not trigger native GET', async () => {
            const ctx = await browser.newContext();
            const page = await ctx.newPage();

            // Intercept API POST /login and abort it
            await page.route('**/login', route => {
                if (route.request().method() === 'POST') {
                    return route.abort('failed');
                }
                return route.continue();
            });

            await page.goto(`${BASE}/login`, { waitUntil: 'networkidle' });
            await page.fill('#identifier', 'network_test@example.com');
            await page.fill('#password', 'NetworkTest123!');
            await page.locator('#login-form button[type="submit"]').click();

            // Wait for network error UI
            await page.locator('[data-form-error] .notice.error').waitFor({ timeout: 5000 });
            const errorMsg = await page.locator('[data-form-error] .notice.error').innerText();
            assert.ok(errorMsg.length > 0, 'network error notice should be displayed');

            // Button and form should recover safely
            assert.ok(!(await page.locator('#login-form button[type="submit"]').isDisabled()), 'button should re-enable after network failure');
            assertNoSensitiveQuery(page.url(), 'Login after network interruption');
            assert.equal(new URL(page.url()).pathname, '/login');

            await ctx.close();
        });

        // -------------------------------------------------------------
        // TEST 8: Slow Mobile Connections (Throttled Network)
        // -------------------------------------------------------------
        await test('Slow Mobile Connections: 3G throttling prevents race conditions and URL query leaks', async () => {
            const ctx = await browser.newContext();
            const page = await ctx.newPage();

            // Emulate slow 3G: 400ms latency, 50 KB/s
            const client = await ctx.newCDPSession(page);
            await client.send('Network.emulateNetworkConditions', {
                offline: false,
                latency: 400,
                downloadThroughput: 50 * 1024,
                uploadThroughput: 50 * 1024,
            });

            page.on('request', req => {
                if (req.resourceType() === 'document') {
                    assertNoSensitiveQuery(req.url(), 'Slow 3G document request');
                }
            });

            await page.goto(`${BASE}/login`, { waitUntil: 'domcontentloaded' });

            // Check button state immediately as DOM renders
            const submitBtn = page.locator('#login-form button[type="submit"]');

            // Type credentials quickly
            await page.fill('#identifier', 'mobile_student@example.com');
            await page.fill('#password', 'MobilePass123!');

            // Attempt premature enter
            await page.locator('#password').press('Enter');
            assertNoSensitiveQuery(page.url(), 'Slow 3G immediate Enter');

            // Wait for script to initialize and enable the submit button
            await page.waitForFunction(() => {
                const btn = document.querySelector('#login-form button[type="submit"]');
                return btn && !btn.disabled;
            }, { timeout: 15000 });

            // Now button should be enabled
            assert.ok(!(await submitBtn.isDisabled()), 'button should be enabled after scripts arrive');
            assertNoSensitiveQuery(page.url(), 'Slow 3G settled');

            await ctx.close();
        });

        // -------------------------------------------------------------
        // TEST 9: Normal AJAX Form Submission
        // -------------------------------------------------------------
        await test('Normal Form Submission: AJAX submissions send POST body and keep URL clean', async () => {
            const ctx = await browser.newContext();
            const page = await ctx.newPage();

            let submittedPostData = null;
            let submittedContentType = null;

            await page.route('**/login', async route => {
                const req = route.request();
                if (req.method() === 'POST') {
                    submittedPostData = req.postData();
                    submittedContentType = req.headers()['content-type'];
                    // Mock invalid login response
                    return route.fulfill({
                        status: 401,
                        contentType: 'application/json',
                        body: JSON.stringify({ error: 'Invalid credentials' }),
                    });
                }
                return route.continue();
            });

            await page.goto(`${BASE}/login`, { waitUntil: 'networkidle' });
            await page.fill('#identifier', 'real_user@example.com');
            await page.fill('#password', 'NormalSubmissionPassword999!');
            await page.locator('#login-form button[type="submit"]').click();

            await page.locator('[data-form-error] .notice.error').waitFor({ timeout: 5000 });
            assert.match(await page.locator('[data-form-error] .notice.error').innerText(), /Invalid credentials/);

            // Verify payload was sent as JSON in POST body, NEVER in URL
            assert.ok(submittedPostData, 'POST body should have been sent');
            assert.match(submittedContentType, /application\/json/);
            const parsed = JSON.parse(submittedPostData);
            assert.equal(parsed.email, 'real_user@example.com');
            assert.equal(parsed.password, 'NormalSubmissionPassword999!');

            // URL must remain clean
            assertNoSensitiveQuery(page.url(), 'Normal login AJAX submission');
            assert.equal(new URL(page.url()).pathname, '/login');

            await ctx.close();
        });

    } finally {
        await browser.close();
    }

    console.log(`\n========================================`);
    console.log(`BUG-001 REGRESSION SUITE RESULTS:`);
    console.log(`Total: ${passed + failed} | Passed: ${passed} | Failed: ${failed}`);
    console.log(`========================================\n`);

    if (failed > 0) {
        process.exit(1);
    }
}

runTests().catch(err => {
    console.error('Fatal test error:', err);
    process.exit(1);
});
