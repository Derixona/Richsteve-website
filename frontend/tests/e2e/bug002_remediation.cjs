// Automated regression test suite for BUG-002 remediation
// Verifies that signed-out users navigating to protected dashboard URLs in a browser
// are redirected to /login with a validated return path, rather than receiving
// raw 401 {"error":"Unauthorized"} JSON in the page viewport.
// Also verifies that API requests continue to receive 401 JSON, open redirects
// are strictly neutralized, and Cache-Control headers prevent caching.

const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');

const BASE = process.env.BASE || 'http://127.0.0.1:18082';
const CHROME_PATH = process.env.CHROME_BIN || '/usr/bin/google-chrome';

async function runTests() {
    console.log(`Starting BUG-002 Playwright regression suite against ${BASE}`);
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
            console.log('PASS');
            passed++;
        } catch (err) {
            console.log('FAIL');
            console.error(`  Error in "${name}":`, err.message);
            failed++;
        }
    }

    try {
        // SCENARIO 1: All 5 role dashboards redirect signed-out browser to /login with return_to
        const portals = [
            { path: '/admin/dashboard', expectedReturn: '/admin/dashboard' },
            { path: '/admin-staff/dashboard', expectedReturn: '/admin-staff/dashboard' },
            { path: '/teacher/dashboard', expectedReturn: '/teacher/dashboard' },
            { path: '/student/dashboard', expectedReturn: '/student/dashboard' },
            { path: '/parent/dashboard', expectedReturn: '/parent/dashboard' },
        ];

        for (const portal of portals) {
            await test(`Signed-out GET ${portal.path} redirects to /login with return_to`, async () => {
                const context = await browser.newContext();
                const page = await context.newPage();

                const response = await page.goto(BASE + portal.path, { waitUntil: 'load' });
                assert.equal(response.status(), 200, 'Final page response after redirect should be 200 OK');

                const currentUrl = page.url();
                const expectedPrefix = `${BASE}/login?return_to=`;
                assert.ok(
                    currentUrl.startsWith(expectedPrefix),
                    `Expected URL to start with "${expectedPrefix}", got "${currentUrl}"`
                );

                const urlObj = new URL(currentUrl);
                assert.equal(
                    urlObj.searchParams.get('return_to'),
                    portal.expectedReturn,
                    `return_to parameter should equal ${portal.expectedReturn}`
                );

                // Body must render the HTML login form and NOT raw JSON
                const bodyText = await page.evaluate(() => document.body.innerText);
                assert.ok(
                    !bodyText.includes('{"error":"Unauthorized"}'),
                    'Body must not show raw {"error":"Unauthorized"} JSON'
                );

                const form = await page.$('#login-form');
                assert.ok(form, 'Login form (#login-form) must be present in the document');

                await context.close();
            });
        }

        // SCENARIO 2: Protected sub-pages redirect to /login with return_to
        const subPages = [
            { path: '/student/payment', expectedReturn: '/student/payment' },
            { path: '/admin/payments', expectedReturn: '/admin/payments' },
            { path: '/teacher/score-entry', expectedReturn: '/teacher/score-entry' },
            { path: '/admin-staff/promotion', expectedReturn: '/admin-staff/promotion' },
        ];

        for (const sp of subPages) {
            await test(`Signed-out GET sub-page ${sp.path} redirects to /login with return_to`, async () => {
                const context = await browser.newContext();
                const page = await context.newPage();

                const response = await page.goto(BASE + sp.path, { waitUntil: 'load' });
                assert.equal(response.status(), 200);

                const urlObj = new URL(page.url());
                assert.equal(urlObj.searchParams.get('return_to'), sp.expectedReturn);

                const form = await page.$('#login-form');
                assert.ok(form, 'Login form must be present');

                const bodyText = await page.evaluate(() => document.body.innerText);
                assert.ok(!bodyText.includes('{"error":"Unauthorized"}'));

                await context.close();
            });
        }

        // SCENARIO 3: Deep links with trailing slash redirect cleanly
        await test('Signed-out GET /student/dashboard/ redirects with trailing slash return_to', async () => {
            const context = await browser.newContext();
            const page = await context.newPage();

            const response = await page.goto(BASE + '/student/dashboard/', { waitUntil: 'load' });
            assert.equal(response.status(), 200);

            const urlObj = new URL(page.url());
            assert.equal(urlObj.searchParams.get('return_to'), '/student/dashboard/');

            const form = await page.$('#login-form');
            assert.ok(form);
            await context.close();
        });

        // SCENARIO 4: Query parameters are preserved in return_to
        await test('Deep links with query parameters preserve query string in return_to', async () => {
            const context = await browser.newContext();
            const page = await context.newPage();

            const target = '/student/payment?session=2026-2027&term=1';
            const response = await page.goto(BASE + target, { waitUntil: 'load' });
            assert.equal(response.status(), 200);

            const urlObj = new URL(page.url());
            assert.equal(urlObj.searchParams.get('return_to'), target);

            await context.close();
        });

        // SCENARIO 5: Direct API requests (Accept: application/json) continue returning 401 JSON
        await test('API requests with Accept: application/json return 401 {"error":"Unauthorized"}', async () => {
            const context = await browser.newContext();
            const page = await context.newPage();
            await page.goto(BASE + '/login');

            const apiResponse = await page.evaluate(async (url) => {
                const res = await fetch(url, {
                    headers: { 'Accept': 'application/json' },
                });
                const data = await res.json().catch(() => null);
                return {
                    status: res.status,
                    contentType: res.headers.get('content-type'),
                    data,
                };
            }, BASE + '/student/dashboard');

            assert.equal(apiResponse.status, 401, 'API request must return 401 Unauthorized');
            assert.ok(
                apiResponse.contentType.includes('application/json'),
                'API response must be application/json'
            );
            assert.deepEqual(
                apiResponse.data,
                { error: 'Unauthorized' },
                'API response body must be {"error":"Unauthorized"}'
            );

            await context.close();
        });

        // SCENARIO 6: POST/mutation requests return 401 JSON even if Accept: text/html is sent
        await test('Mutation requests (PUT/POST) never redirect to login, returning 401 JSON', async () => {
            const context = await browser.newContext();
            const page = await context.newPage();
            await page.goto(BASE + '/login');

            const mutationResponse = await page.evaluate(async (url) => {
                const res = await fetch(url, {
                    method: 'PUT',
                    headers: { 'Accept': 'text/html,application/json' },
                    body: JSON.stringify({ old_password: 'x', new_password: 'y' }),
                });
                const data = await res.json().catch(() => null);
                return {
                    status: res.status,
                    contentType: res.headers.get('content-type'),
                    data,
                };
            }, BASE + '/change-password');

            assert.equal(mutationResponse.status, 401, 'Mutation request without session must return 401');
            assert.ok(mutationResponse.contentType.includes('application/json'));
            assert.deepEqual(mutationResponse.data, { error: 'Unauthorized' });

            await context.close();
        });

        // SCENARIO 7: Redirect response includes Cache-Control: no-store
        await test('Initial redirect response contains Cache-Control: no-store and 303 status', async () => {
            const context = await browser.newContext();
            const page = await context.newPage();

            let redirectStatus = null;
            let redirectCacheControl = null;
            let redirectLocation = null;

            page.on('response', (res) => {
                if (res.url().includes('/admin/dashboard') && [302, 303].includes(res.status())) {
                    redirectStatus = res.status();
                    redirectCacheControl = res.headers()['cache-control'];
                    redirectLocation = res.headers()['location'];
                }
            });

            await page.goto(BASE + '/admin/dashboard', { waitUntil: 'load' });

            assert.equal(redirectStatus, 303, 'Redirect status code must be 303 See Other');
            assert.equal(redirectCacheControl, 'no-store', 'Cache-Control header must be no-store');
            assert.ok(
                redirectLocation.startsWith('/login?return_to='),
                `Location header must point to /login?return_to=..., got ${redirectLocation}`
            );

            await context.close();
        });

        // SCENARIO 8: Expired / invalid auth_token cookie clears cookie and redirects
        await test('Invalid auth_token cookie is cleared (MaxAge=-1) upon redirect to /login', async () => {
            const context = await browser.newContext();
            await context.addCookies([
                {
                    name: 'auth_token',
                    value: 'expired.or.tampered.token',
                    domain: new URL(BASE).hostname,
                    path: '/',
                },
            ]);

            const page = await context.newPage();
            const response = await page.goto(BASE + '/student/dashboard', { waitUntil: 'load' });
            assert.equal(response.status(), 200);
            assert.ok(page.url().includes('/login?return_to='));

            // Cookie should be cleared
            const cookies = await context.cookies();
            const authCookie = cookies.find((c) => c.name === 'auth_token');
            assert.ok(!authCookie || authCookie.value === '', 'auth_token cookie must be cleared');

            await context.close();
        });

        // SCENARIO 9: Safe client return_to resolution blocks open redirect phishing
        await test('Client safeReturnPath rejects external origins and falls back to portal', async () => {
            const context = await browser.newContext();
            const page = await context.newPage();
            await page.goto(BASE + '/login');

            const testResults = await page.evaluate(async () => {
                const { safeReturnPath } = await import('/static/js/core/api.js');
                return {
                    validStudent: safeReturnPath('/student/payment', '/student/dashboard'),
                    crossPortal: safeReturnPath('/admin/dashboard', '/student/dashboard'),
                    externalHttp: safeReturnPath('http://evil.com', '/student/dashboard'),
                    externalHttps: safeReturnPath('https://evil.com', '/student/dashboard'),
                    protocolRelative: safeReturnPath('//evil.com', '/student/dashboard'),
                    backslashAttack: safeReturnPath('/\\evil.com', '/student/dashboard'),
                    controlChar: safeReturnPath('/student/payment\r\n', '/student/dashboard'),
                    loginLoopback: safeReturnPath('/login', '/student/dashboard'),
                };
            });

            assert.equal(testResults.validStudent, '/student/payment');
            assert.equal(testResults.crossPortal, '/student/dashboard');
            assert.equal(testResults.externalHttp, '/student/dashboard');
            assert.equal(testResults.externalHttps, '/student/dashboard');
            assert.equal(testResults.protocolRelative, '/student/dashboard');
            assert.equal(testResults.backslashAttack, '/student/dashboard');
            assert.equal(testResults.controlChar, '/student/dashboard');
            assert.equal(testResults.loginLoopback, '/student/dashboard');

            await context.close();
        });

    } finally {
        await browser.close();
    }

    console.log(`\nBUG-002 Regression Suite Summary: ${passed} passed, ${failed} failed.`);
    if (failed > 0) {
        process.exit(1);
    }
}

runTests().catch((err) => {
    console.error('Fatal error during test run:', err);
    process.exit(1);
});
