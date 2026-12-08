// Runs the shipped modules directly: `node --test frontend/tests/*.test.mjs`. No dependencies.
import test from 'node:test';
import assert from 'node:assert/strict';
import { submit, request, portalDestination, safeReturnPath } from '../static/js/core/api.js';
import { gradeFor, scoresValid, remarkFor } from '../static/js/core/scoring.js';

const withFetch = async (fake, run) => {
    const previous = globalThis.fetch;
    globalThis.fetch = fake;
    try { await run(); } finally { globalThis.fetch = previous; }
};

test('login redirects only to the four active portals', () => {
    for (const role of ['admin', 'admin-staff', 'teacher', 'parent']) assert.equal(portalDestination(`/${role}/dashboard`), `/${role}/dashboard`);
    for (const value of ['/student/dashboard', 'https://evil.test', '//evil.test/admin/dashboard', '/admin', '', 'javascript:alert(1)']) assert.throws(() => portalDestination(value));
});

test('safeReturnPath resolves valid role-scoped local paths and blocks open redirects', () => {
    // Valid role-scoped paths
    assert.equal(safeReturnPath('/student/payment', '/student/dashboard'), '/student/payment');
    assert.equal(safeReturnPath('/student/payment?session=2026', '/student/dashboard'), '/student/payment?session=2026');
    assert.equal(safeReturnPath('/admin/payments', '/admin/dashboard'), '/admin/payments');
    assert.equal(safeReturnPath('/teacher/score-entry', '/teacher/dashboard'), '/teacher/score-entry');
    assert.equal(safeReturnPath('/admin-staff/settings', '/admin-staff/dashboard'), '/admin-staff/settings');

    // Mismatched role portal paths fallback safely to role portal
    assert.equal(safeReturnPath('/admin/dashboard', '/student/dashboard'), '/student/dashboard');
    assert.equal(safeReturnPath('/teacher/ca', '/parent/dashboard'), '/parent/dashboard');
    assert.equal(safeReturnPath('/student/payment', '/admin/dashboard'), '/admin/dashboard');

    // Open redirect and scheme injection attempts
    assert.equal(safeReturnPath('https://evil.test/login', '/student/dashboard'), '/student/dashboard');
    assert.equal(safeReturnPath('http://evil.test', '/student/dashboard'), '/student/dashboard');
    assert.equal(safeReturnPath('//evil.test/student/payment', '/student/dashboard'), '/student/dashboard');
    assert.equal(safeReturnPath('/\\evil.test', '/student/dashboard'), '/student/dashboard');
    assert.equal(safeReturnPath('javascript:alert(1)', '/student/dashboard'), '/student/dashboard');

    // Control characters and loopbacks
    assert.equal(safeReturnPath('/student/payment\r\nLocation: evil.test', '/student/dashboard'), '/student/dashboard');
    assert.equal(safeReturnPath('/login', '/student/dashboard'), '/student/dashboard');
    assert.equal(safeReturnPath('/logout', '/student/dashboard'), '/student/dashboard');
    assert.equal(safeReturnPath('/', '/student/dashboard'), '/student/dashboard');
    assert.equal(safeReturnPath('', '/student/dashboard'), '/student/dashboard');
    assert.equal(safeReturnPath(null, '/student/dashboard'), '/student/dashboard');
    assert.equal(safeReturnPath(undefined, '/student/dashboard'), '/student/dashboard');
});

test('requests never leave this origin', async () => {
    await assert.rejects(submit('//evil.test', {}), /Invalid request destination/);
    await assert.rejects(submit('https://evil.test', {}), /Invalid request destination/);
    await assert.rejects(request('//evil.test'), /Invalid request destination/);
});

test('requests use the session cookie and send no token header', async () => {
    await withFetch(async (path, options) => {
        assert.equal(options.credentials, 'same-origin');
        assert.equal(options.headers.Authorization, undefined);
        return new Response('{"ok":true}');
    }, async () => {
        await submit('/x', { a: 1 });
        await request('/y');
    });
});

test('a file upload keeps its multipart boundary', async () => {
    await withFetch(async (path, options) => {
        assert.equal(options.headers['Content-Type'], undefined, 'fetch must set the boundary itself');
        assert.ok(options.body instanceof FormData);
        return new Response('{"ok":true}');
    }, async () => {
        const body = new FormData();
        body.set('a', '1');
        await submit('/x', body);
        await request('/x', 'POST', body);
    });
});

test('server errors and validation details reach the person', async () => {
    await withFetch(async () => new Response('{"error":"Registration is closed"}', { status: 400 }), async () => {
        await assert.rejects(submit('/x', {}), /Registration is closed/);
    });
    await withFetch(async () => new Response(JSON.stringify({ error: 'Invalid', errors: [{ error: 'row 1' }, { message: 'row 2' }] }), { status: 422 }), async () => {
        await assert.rejects(request('/x'), /Invalid row 1; row 2/);
    });
});

test('expired sessions, refusals and rate limits say so', async () => {
    await withFetch(async () => new Response('{}', { status: 401 }), () => assert.rejects(request('/x'), /session has expired/));
    await withFetch(async () => new Response('{}', { status: 403 }), () => assert.rejects(request('/x'), /permission/));
    await withFetch(async () => new Response('{}', { status: 429 }), () => assert.rejects(submit('/x', {}), /Too many attempts/));
});

test('an unreadable response is never reported as success', async () => {
    await withFetch(async () => new Response('<html>error</html>'), () => assert.rejects(request('/x'), /unreadable/));
    await withFetch(async () => new Response('<html>error</html>'), () => assert.rejects(submit('/x', {}), /unexpected response/));
});

test('network failure tells the person nothing was confirmed', async () => {
    await withFetch(async () => { throw new TypeError('offline'); }, async () => {
        await assert.rejects(request('/x', 'POST', {}), /have not been confirmed/);
        await assert.rejects(submit('/x', {}), /Unable to connect/);
    });
});

test('an aborted request stays an AbortError, so a stale reply can be ignored', async () => {
    await withFetch(async () => { throw new DOMException('Stopped', 'AbortError'); }, () => assert.rejects(request('/x'), { name: 'AbortError' }));
});

test('an older null list response stays valid empty data', async () => {
    await withFetch(async () => new Response('null'), async () => assert.equal(await request('/x'), null));
});

test('blank marks are not zero, but zero is a mark', () => {
    assert.equal(scoresValid('', '0'), false);
    assert.equal(scoresValid('0', ''), false);
    assert.equal(scoresValid('  ', '20'), false);
    assert.equal(scoresValid('0', '0'), true);
});

test('CA and exam ranges are enforced', () => {
    for (const [ca, exam] of [['31', '60'], ['20', '71'], ['-1', '30'], ['20', '-1'], ['0.001', '30'], ['10', '30.123'], ['NaN', '30'], ['20', 'Infinity']]) assert.equal(scoresValid(ca, exam), false, `${ca}/${exam}`);
    assert.equal(scoresValid('30', '70'), true);
    assert.equal(scoresValid('12.25', '40.5'), true);
});

test('official grade boundaries and remarks', () => {
    for (const [mark, grade] of [[0, 'E'], [39, 'E'], [40, 'D'], [54, 'D'], [55, 'C'], [64, 'C'], [65, 'B'], [74, 'B'], [75, 'A'], [100, 'A']]) assert.equal(gradeFor(mark), grade);
    assert.equal(remarkFor('A'), 'Excellent');
    assert.equal(remarkFor('Z'), '—');
});
