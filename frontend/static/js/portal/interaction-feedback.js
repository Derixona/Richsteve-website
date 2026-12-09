/** Presentation only: normal navigation/auth, server-confirmed mutations, no data cache. */
import { el } from '../core/dom.js';

export function portalNavigationTarget(anchor, current, prefix, event = {}) {
    if (!anchor || event.defaultPrevented || (event.button !== undefined && event.button !== 0) || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return null;
    if (anchor.target && anchor.target !== '_self' || anchor.hasAttribute('download')) return null;
    let next;
    try { next = new URL(anchor.href, current); } catch { return null; }
    const here = new URL(current);
    if (!prefix || next.origin !== here.origin || !next.pathname.startsWith(`/${prefix}/`)) return null;
    if (next.pathname === here.pathname && next.search === here.search && next.hash) return null;
    return next;
}
export function pendingLabel(reads, writes) {
    return writes ? 'Saving or processing your action…' : reads ? 'Loading…' : '';
}
export function slideIn(node) {
    if (!node?.animate || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
    node.getAnimations?.().forEach(a => a.cancel());
    node.animate([{ opacity: .86, transform: 'translateX(7px)' }, { opacity: 1, transform: 'translateX(0)' }], { duration: 100, easing: 'ease-out' });
}
// Keep only the currently rendered view, not a response cache. It stays clearly
// labelled and non-interactive until its replacement is server-confirmed.
const heldRegions = new WeakMap();
export function keepContentVisible(region, message = 'Updating… Current view is temporarily read-only.') {
    heldRegions.get(region)?.();
    const oldInert = region.inert, oldBusy = region.getAttribute('aria-busy');
    const note = el('p', { class: 'portal-update-note', role: 'status' }, message);
    region.before(note); region.inert = true;
    region.setAttribute('aria-busy', 'true'); region.classList.add('portal-view-updating');
    let finished = false;
    function finish() {
        if (finished) return;
        finished = true; heldRegions.delete(region); note.remove();
        region.inert = oldInert; region.classList.remove('portal-view-updating');
        if (oldBusy === null) region.removeAttribute('aria-busy'); else region.setAttribute('aria-busy', oldBusy);
    }
    heldRegions.set(region, finish);
    return finish;
}
export function initInteractionFeedback(prefix) {
    const portal = document.querySelector('.portal');
    if (!portal) return;
    const status = el('div', { class: 'portal-activity', hidden: true, role: 'status', 'aria-live': 'polite', 'aria-atomic': 'true' });
    const text = el('span');
    status.append(el('span', { class: 'portal-activity-spinner', 'aria-hidden': 'true' }), text);
    portal.append(status);
    const pending = new Map(), buttons = new Map();
    let trigger = null, triggeredAt = -Infinity, navigating = false, navTimer, slowTimer;
    function paint() {
        const writes = [...pending.values()].filter(p => p.write).length;
        const label = navigating ? 'Opening page…' : pendingLabel(pending.size - writes, writes);
        status.hidden = !label;
        if (label && text.textContent !== label) text.textContent = label;
        portal.classList.toggle('is-working', Boolean(label));
        clearTimeout(slowTimer);
        if (label) slowTimer = setTimeout(() => { text.textContent = navigating ? 'Still opening. You can try another link.' : 'Still waiting for the server. Please do not submit again.'; }, 8000);
    }
    function remember(button) { trigger = button; triggeredAt = performance.now(); }
    document.addEventListener('click', event => {
        const button = event.target.closest?.('button,input[type="submit"]');
        if (button) {
            if (buttons.has(button)) { event.preventDefault(); event.stopImmediatePropagation(); return; }
            remember(button);
        }
        const anchor = event.target.closest?.('a[href]');
        if (!portalNavigationTarget(anchor, location.href, prefix, event)) return;
        // Never intercept the link: beforeunload/unsaved-form prompts and all
        // router/session/role guards still run through normal browser navigation.
        navigating = true; paint();
        document.querySelectorAll('.portal-link-pending').forEach(n => n.classList.remove('portal-link-pending'));
        anchor.classList.add('portal-link-pending');
        clearTimeout(navTimer);
        navTimer = setTimeout(resetNavigation, 12000); // cancelled navigation / stalled server
    }, true);
    document.addEventListener('submit', event => {
        const button = event.submitter;
        if (button && buttons.has(button)) { event.preventDefault(); event.stopImmediatePropagation(); return; }
        if (button) remember(button);
    }, true);
    document.addEventListener('rccu:request-start', event => {
        const write = !['GET', 'HEAD'].includes(event.detail.method);
        // Background bell polling must never light up a stale action button.
        const button = performance.now() - triggeredAt < 120 && trigger?.isConnected ? trigger : null;
        if (button) {
            const state = buttons.get(button) || { count: 0, aria: button.getAttribute('aria-busy') };
            state.count++; buttons.set(button, state);
            button.classList.add('portal-button-pending'); button.setAttribute('aria-busy', 'true');
        }
        pending.set(event.detail.id, { write, button }); paint();
    });
    document.addEventListener('rccu:request-end', event => {
        const button = pending.get(event.detail.id)?.button;
        if (button) {
            const state = buttons.get(button);
            if (state && --state.count === 0) {
                button.classList.remove('portal-button-pending');
                if (state.aria === null) button.removeAttribute('aria-busy'); else button.setAttribute('aria-busy', state.aria);
                buttons.delete(button);
            }
        }
        pending.delete(event.detail.id); paint();
    });
    function resetNavigation() {
        navigating = false; clearTimeout(navTimer);
        document.querySelectorAll('.portal-link-pending').forEach(n => n.classList.remove('portal-link-pending'));
        paint();
    }
    window.addEventListener('pageshow', resetNavigation);
    // If the user cancels an unsaved-changes prompt, don't leave a permanent
    // loading state. Actual navigation keeps the old page only until unload.
    window.addEventListener('focus', () => { if (navigating) resetNavigation(); });
}
