/** The shared, cookie-authenticated in-app inbox. No email/SMS or browser storage. */
import { el, show, svgEl } from '../core/dom.js';
import { request } from '../core/api.js';

export function notificationCountLabel(count) {
    if (!Number.isSafeInteger(count) || count < 0) throw new Error('Invalid notification count.');
    return { badge: count > 99 ? '99+' : String(count), label: `Notifications, ${count} unread` };
}

// A notification never navigates to an arbitrary URL, or another role's portal.
export function notificationDestination(href, role) {
    const paths = { admin: '/admin/results', staff: '/admin-staff/result-entry', teacher: '/teacher/score-entry', parent: '/parent/result' };
    if (typeof href !== 'string' || !href.startsWith('/') || href.startsWith('//')) throw new Error('Invalid notification link.');
    const url = new URL(href, 'https://portal.invalid');
    const keys = role === 'parent' ? ['child_id'] : ['class_id', 'session_id', 'term_id'];
    if (!paths[role] || url.origin !== 'https://portal.invalid' || url.pathname !== paths[role] || url.hash ||
        [...url.searchParams.keys()].length !== keys.length || keys.some(key => !/^[1-9]\d*$/.test(url.searchParams.get(key) || ''))) throw new Error('Invalid notification link.');
    return url.pathname + url.search;
}

export function notificationInboxCopy(role, event) {
    if (role === 'parent') return { scope: "Your children's results", empty: 'No published-result updates yet.', action: 'View results' };
    if (role === 'teacher') return { scope: 'Your class results', empty: 'No class-result updates yet.', action: event === 'return' ? 'Make corrections' : 'View class results' };
    return { scope: 'Result reviews', empty: 'No result-review updates yet.', action: 'Review results' };
}

export function mountNotificationBell(host, role) {
    if (!host || !['admin', 'staff', 'teacher', 'parent'].includes(role)) return;
    let loadController = null;
    const inboxCopy = notificationInboxCopy(role);
    let data = null, failure = '', loading = false, changing = false, stopped = true;
    const badge = el('span', { class: 'notification-count', hidden: true, 'aria-hidden': 'true' });
    const icon = svgEl('svg', { width: 21, height: 21, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': 1.8, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' },
        svgEl('path', { d: 'M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4' }));
    const panel = el('section', { id: 'portal-notifications-panel', class: 'notification-panel', hidden: true, role: 'region', 'aria-label': 'Notifications' });
    const announcement = el('span', { class: 'notification-announcement', 'aria-live': 'polite' });
    const toggle = el('button', { type: 'button', class: 'notification-toggle', 'aria-label': 'Notifications', 'aria-expanded': 'false', 'aria-controls': panel.id, onClick: () => {
        if (!panel.hidden) close();
        else { panel.hidden = false; panel.style.top = `${Math.max(12, Math.min(toggle.getBoundingClientRect().bottom + 12, window.innerHeight - 180))}px`; toggle.setAttribute('aria-expanded', 'true'); paint(); refresh(); }
    } }, icon, badge);
    show(host, toggle, panel, announcement);

    function close(refocus = false) {
        panel.hidden = true; toggle.setAttribute('aria-expanded', 'false');
        if (refocus) toggle.focus();
    }
    function paint() {
        if (stopped) return;
        const focused = panel.contains(document.activeElement) ? document.activeElement.dataset.notificationFocus : null;
        const scroll = panel.scrollTop;
        if (data) {
            const count = notificationCountLabel(data.unread_count);
            badge.textContent = count.badge; badge.hidden = data.unread_count === 0;
            if (toggle.getAttribute('aria-label') !== count.label) announcement.textContent = count.label;
            toggle.setAttribute('aria-label', count.label);
        }
        toggle.title = failure ? 'Notifications could not refresh. Open to retry.' : 'Open notifications';
        const items = data?.items || [];
        show(panel,
            el('div', { class: 'notification-heading' }, el('div', null, el('h2', null, 'Notifications'), el('p', null, data ? `${data.unread_count} unread · ${inboxCopy.scope}` : inboxCopy.scope)),
                el('button', { type: 'button', class: 'secondary', onClick: () => close(true), 'aria-label': 'Close notifications', dataset: { notificationFocus: 'close' } }, 'Close')),
            failure ? el('div', { class: 'notification-error', role: 'status' }, el('p', null, failure), el('button', { type: 'button', class: 'secondary', disabled: loading, dataset: { notificationFocus: 'retry' }, onClick: refresh }, 'Retry')) : null,
            loading && !data ? el('p', { role: 'status', class: 'notification-empty' }, 'Loading notifications…') : null,
            data && !items.length ? el('p', { class: 'notification-empty' }, inboxCopy.empty) : null,
            data?.unread_count ? el('button', { type: 'button', class: 'secondary notification-read-all', disabled: changing || loading, dataset: { notificationFocus: 'all' }, onClick: () => acknowledge('/api/notifications/read-all', { through_id: data.latest_id }) }, 'Mark all read') : null,
            items.length ? el('ul', { class: 'notification-list' }, items.map(item => el('li', { class: item.unread ? 'notification-item is-unread' : 'notification-item' },
                el('div', { class: 'notification-item-title' }, el('strong', null, item.title), item.unread ? el('span', { class: 'notification-unread-label' }, 'Unread') : null),
                el('p', null, item.message),
                el('time', { datetime: item.created_at }, new Date(item.created_at).toLocaleString()),
                el('div', { class: 'notification-item-actions' },
                    el('button', { type: 'button', class: 'secondary', disabled: changing, dataset: { notificationFocus: `open:${item.id}` }, onClick: async () => {
                        let href; try { href = notificationDestination(item.href, role); } catch (err) { failure = err.message; paint(); return; }
                        if (await acknowledge(`/api/notifications/${item.id}/read`)) window.location.assign(href);
                    } }, notificationInboxCopy(role, item.event).action),
                    item.unread ? el('button', { type: 'button', class: 'secondary', disabled: changing, dataset: { notificationFocus: `read:${item.id}` }, onClick: () => acknowledge(`/api/notifications/${item.id}/read`) }, 'Mark read') : null)
            ))) : null,
            data && items.length === 30 ? el('p', { class: 'notification-empty' }, 'Showing the latest 30 events. The unread count includes all accessible events; Mark all read also acknowledges older events in this snapshot.') : null);
        panel.scrollTop = scroll;
        if (focused) {
            const controls = [...panel.querySelectorAll('[data-notification-focus]')];
            (controls.find(node => node.dataset.notificationFocus === focused && !node.disabled) || controls.find(node => node.dataset.notificationFocus === 'close'))?.focus({ preventScroll: true });
        }
    }
    async function refresh(afterRead = false) {
        if (loading || stopped || changing && afterRead !== true) return;
        loading = true;
        const current = new AbortController();
        loadController = current;
        try {
            const response = await request('/api/notifications', 'GET', undefined, current.signal);
            if (stopped || loadController !== current) return;
            notificationCountLabel(response.unread_count);
            if (!Array.isArray(response.items) || !Number.isSafeInteger(response.latest_id)) throw new Error('Unexpected notification response. Please retry.');
            data = response; failure = '';
        } catch (error) {
            if (!stopped && loadController === current && error.name !== 'AbortError') failure = `Notifications could not refresh. ${error.message}`;
        } finally {
            if (loadController === current) { loadController = null; loading = false; paint(); }
        }
    }
    async function acknowledge(path, body) {
        if (changing || loading || stopped) return false;
        changing = true; paint();
        try { await request(path, 'POST', body); await refresh(true); return true; }
        catch (error) { failure = `Read status was not confirmed. ${error.message}`; return false; }
        finally { changing = false; paint(); }
    }
    const outside = event => { if (!host.contains(event.target)) close(); };
    const escape = event => { if (event.key === 'Escape' && !panel.hidden) { event.preventDefault(); close(true); } };
    const visible = () => { if (document.visibilityState === 'visible') refresh(); };
    let timer;
    const start = () => {
        if (!stopped) return;
        stopped = false;
        document.addEventListener('pointerdown', outside);
        document.addEventListener('keydown', escape);
        document.addEventListener('visibilitychange', visible);
        timer = window.setInterval(visible, 30000);
    };
    window.addEventListener('pagehide', () => {
        stopped = true; window.clearInterval(timer);
        loadController?.abort(); loadController = null; loading = false;
        document.removeEventListener('pointerdown', outside); document.removeEventListener('keydown', escape); document.removeEventListener('visibilitychange', visible);
    });
    // Back/forward-cache restores the document without rerunning portal.js.
    window.addEventListener('pageshow', event => { if (event.persisted) { start(); refresh(); } });
    start(); refresh();
}
