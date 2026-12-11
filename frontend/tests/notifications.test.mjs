import test from 'node:test';
import assert from 'node:assert/strict';
import { notificationCountLabel, notificationDestination, notificationInboxCopy } from '../static/js/portal/notification-bell.js';

test('notification badges cap visually but announce the complete unread count', () => {
    assert.deepEqual(notificationCountLabel(0), { badge: '0', label: 'Notifications, 0 unread' });
    assert.deepEqual(notificationCountLabel(99), { badge: '99', label: 'Notifications, 99 unread' });
    assert.deepEqual(notificationCountLabel(123), { badge: '99+', label: 'Notifications, 123 unread' });
    for (const value of [-1, NaN, Infinity, '3', 2.5]) assert.throws(() => notificationCountLabel(value));
});

test('notification destinations remain within the authenticated role and result scope', () => {
    for (const [role, path] of Object.entries({ admin: '/admin/results', staff: '/admin-staff/result-entry', teacher: '/teacher/score-entry' })) {
        const href = `${path}?class_id=1&session_id=2&term_id=3`;
        assert.equal(notificationDestination(href, role), href);
        assert.throws(() => notificationDestination(href, 'parent'));
    }
    assert.equal(notificationDestination('/parent/result?child_id=7', 'parent'), '/parent/result?child_id=7');
});

test('notification links reject external URLs, role swaps, scripts and malformed scopes', () => {
    for (const value of ['https://example.com', '//example.com', 'javascript:alert(1)', '/admin/results?class_id=1&session_id=2&term_id=3', '/parent/result?child_id=0', '/parent/result?child_id=-1', '/parent/result?child_id=1&child_id=2', '/parent/result?child_id=1&redirect=https://example.com', '/parent/result?child_id=1#test', '/parent/result?child_id=1%0a', null]) {
        assert.throws(() => notificationDestination(value, 'parent'));
    }
});


test('notification labels and actions match the recipient without expanding bell scope', () => {
    assert.deepEqual(notificationInboxCopy('parent', 'publish'), { scope: "Your children's results", empty: 'No published-result updates yet.', action: 'View results' });
    assert.equal(notificationInboxCopy('teacher', 'return').action, 'Make corrections');
    assert.equal(notificationInboxCopy('teacher', 'publish').action, 'View class results');
    for (const role of ['admin', 'staff']) {
        assert.equal(notificationInboxCopy(role, 'submit').scope, 'Result reviews');
        assert.equal(notificationInboxCopy(role, 'submit').action, 'Review results');
    }
});
