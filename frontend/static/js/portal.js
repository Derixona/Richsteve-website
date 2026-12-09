/** Entry point for signed-in pages: the shell, then the page's own module. */
import { $, $$, appendChildren, place, readPageData, svgEl, el, show } from './core/dom.js';
import { initPhotoFallbacks } from './core/page.js';
import { getTheme, onThemeChange, toggleTheme } from './core/theme.js';
import { request } from './core/api.js';
import { ErrorNotice } from './core/ui.js';
import { initInteractionFeedback } from './portal/interaction-feedback.js';
import { mountNotificationBell } from './portal/notification-bell.js';

const page = readPageData();

function sunIcon() {
    return svgEl('svg', { width: 20, height: 20, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': 2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' },
        svgEl('circle', { cx: 12, cy: 12, r: 5 }),
        ...[[12, 1, 12, 3], [12, 21, 12, 23], [4.22, 4.22, 5.64, 5.64], [18.36, 18.36, 19.78, 19.78], [1, 12, 3, 12], [21, 12, 23, 12], [4.22, 19.78, 5.64, 18.36], [18.36, 5.64, 19.78, 4.22]].map(([x1, y1, x2, y2]) => svgEl('line', { x1, y1, x2, y2 })));
}
function moonIcon() {
    return svgEl('svg', { width: 20, height: 20, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': 2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' }, svgEl('path', { d: 'M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z' }));
}
function initThemeToggle() {
    const button = $('#theme-toggle');
    if (!button) return;
    const paint = ({ resolved }) => {
        const label = resolved === 'dark' ? 'Switch to light mode' : 'Switch to dark mode';
        button.setAttribute('aria-label', label);
        button.title = label;
        button.replaceChildren(resolved === 'dark' ? sunIcon() : moonIcon());
    };
    paint(getTheme());
    onThemeChange(paint);
    button.addEventListener('click', toggleTheme);
}

function initDrawer() {
    const sidebar = $('#portal-sidebar');
    const toggle = $('.portal-menu');
    const portal = $('.portal');
    const closeButton = $('.drawer-close', sidebar);
    const media = window.matchMedia('(max-width: 980px)');
    let open = false, backdrop = null;

    function paint() {
        sidebar.classList.toggle('open', open);
        sidebar.inert = media.matches && !open;
        toggle.setAttribute('aria-expanded', String(open));
        if (open && !backdrop) {
            backdrop = el('button', { class: 'drawer-backdrop', type: 'button', 'aria-label': 'Close navigation', onClick: () => setOpen(false, true) });
            portal.insertBefore(backdrop, sidebar);
        } else if (!open && backdrop) {
            backdrop.remove();
            backdrop = null;
        }
    }
    function setOpen(next, refocus) {
        open = next;
        paint();
        if (open && media.matches) closeButton.focus();
        if (!open && refocus) toggle.focus();
    }
    toggle.addEventListener('click', () => setOpen(!open));
    closeButton.addEventListener('click', () => setOpen(false, true));
    window.addEventListener('keydown', event => {
        if (event.key === 'Escape' && open && !document.querySelector('dialog[open]')) setOpen(false, true);
    });
    media.addEventListener('change', paint);
    sidebar.addEventListener('keydown', event => {
        if (!media.matches || !open || event.key !== 'Tab') return;
        const controls = $$('a[href], button:not([disabled])', sidebar).filter(node => node.getClientRects().length);
        const first = controls[0], last = controls[controls.length - 1];
        if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus(); }
        else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
    });
    paint();
}

/** Logout ends the session on the server; there is no client-side token to trust. */
export async function logout() {
    const button = $('#logoutBtn');
    if (button.disabled) return;
    button.disabled = true;
    button.textContent = 'Signing out…';
    const errorBox = $('#portal-error');
    errorBox.hidden = true;
    try {
        await request('/logout', 'POST');
        for (const store of [sessionStorage, localStorage]) { store.removeItem('token'); store.removeItem('role'); }
        window.location.assign('/login');
    } catch (error) {
        errorBox.hidden = false;
        show(errorBox, ErrorNotice(error.message));
        button.disabled = false;
        button.textContent = '↪ Logout';
    }
}

// Each module exports mount(container, page). Loaded on demand, so a page downloads only what it uses.
const modules = {
    timetable: () => import('./portal/timetable.js'),
    dashboard: () => import('./portal/dashboard.js'),
    settings: () => import('./portal/settings.js'),
    news: () => import('./portal/news.js'),
    noticeboard: () => import('./portal/noticeboard.js'),
    emails: () => import('./portal/messages.js').then(m => ({ mount: m.mountEmails })),
    'visitor-feedback': () => import('./portal/messages.js').then(m => ({ mount: m.mountVisitorFeedback })),
    'royalty-manager': () => import('./portal/content-managers.js').then(m => ({ mount: m.mountRoyaltyManager })),
    'gallery-manager': () => import('./portal/content-managers.js').then(m => ({ mount: m.mountGalleryManager })),
    'notification-queue': () => import('./portal/content-managers.js').then(m => ({ mount: m.mountNotificationQueue })),
    promotion: () => import('./portal/lifecycle.js').then(m => ({ mount: m.mountPromotion })),
    archive: () => import('./portal/lifecycle.js').then(m => ({ mount: m.mountArchive })),
    'make-payment': () => import('./portal/payments.js').then(m => ({ mount: m.mountMakePayment })),
    'payment-history': () => import('./portal/payments.js').then(m => ({ mount: m.mountPaymentHistory })),
    'class-result-workflow': () => import('./portal/class-results.js'),
    'teacher-workspace': () => import('./portal/teacher-workspace.js'),
    'account-registration': () => import('./portal/people.js').then(m => ({ mount: m.mountAccountRegistration })),
    'directory-student': () => import('./portal/people.js').then(m => ({ mount: (c, p) => m.mountDirectory(c, p, 'student') })),
    'directory-parent': () => import('./portal/people.js').then(m => ({ mount: (c, p) => m.mountDirectory(c, p, 'parent') })),
    'directory-teacher': () => import('./portal/people.js').then(m => ({ mount: (c, p) => m.mountDirectory(c, p, 'teacher') })),
    'result-review': () => import('./portal/review.js').then(m => ({ mount: m.mountResultReview })),
    'attendance-history': () => import('./portal/review.js').then(m => ({ mount: m.mountAttendanceHistory })),
    classes: () => import('./portal/office.js').then(m => ({ mount: m.mountClasses })),
    'pending-registrations': () => import('./portal/office.js').then(m => ({ mount: m.mountPendingRegistrations })),
    fees: () => import('./portal/office.js').then(m => ({ mount: m.mountFees })),
    'academic-sessions': () => import('./portal/office.js').then(m => ({ mount: m.mountAcademicSessions })),
    results: () => import('./portal/results.js').then(m => ({ mount: m.mountResults })),
    'score-entry': () => import('./portal/scores.js').then(m => ({ mount: m.mountScoreEntry })),
    'student-attendance': () => import('./portal/student-attendance.js').then(m => ({ mount: m.mountStudentAttendance })),
    'teacher-my-class': () => import('./portal/academic.js').then(m => ({ mount: m.mountTeacherMyClass })),
    'teacher-attendance': () => import('./portal/academic.js').then(m => ({ mount: m.mountTeacherAttendance })),
    'teacher-ca': () => import('./portal/academic.js').then(m => ({ mount: m.mountTeacherCA })),
    'teacher-ca-review': () => import('./portal/academic.js').then(m => ({ mount: m.mountTeacherCAReview })),
    'teacher-result-prep': () => import('./portal/academic.js').then(m => ({ mount: m.mountTeacherResultPrep })),
    'teacher-publish-results': () => import('./portal/academic.js').then(m => ({ mount: m.mountTeacherPublishResults })),
};

async function mountPage() {
    const name = document.body.dataset.module;
    if (!name || !modules[name]) return;
    // Workspace pages swap their loading placeholder for a wrapper-free place, because the
    // print stylesheet needs .stack to be a direct child of .workspace. Server-rendered
    // dashboards are already complete, and their module only finds its hooks inside main.
    const placeholder = $('#portal-module');
    const container = placeholder ? place() : $('#workspace');
    if (placeholder) placeholder.replaceWith(appendChildren(document.createDocumentFragment(), [container]));
    try {
        const module = await modules[name]();
        await module.mount(container, page);
    } catch (error) {
        console.error('Page failed to load', error);
        show(container, el('div', { class: 'container' }, el('h1', null, 'This page could not load'), el('p', null, el('button', { class: 'button', type: 'button', onClick: () => window.location.reload() }, 'Try again'))));
    }
}

async function mountSetup() {
    if (!page.NeedsSetup) return;
    const { openAccountSetup } = await import('./portal/account-setup.js');
    openAccountSetup(page, { logout });
}

async function mountTermContext() {
    try { const data = await request('/academic/current');
        const text = [data.term?.name, data.session?.name].filter(Boolean).join(' · ');
        if (text) $('#portal-term-context').textContent = text;
    } catch { /* Keep the server-rendered role label when context is unavailable. */ }
}
initInteractionFeedback(page.Role === 'staff' ? 'admin-staff' : page.Role);
mountTermContext();
initPhotoFallbacks();
initThemeToggle();
mountNotificationBell($('#portal-notification-bell'), page.Role);
initDrawer();
$('#logoutBtn').addEventListener('click', logout);
mountPage();
mountSetup().catch(error => console.error('Account setup failed to load', error));
