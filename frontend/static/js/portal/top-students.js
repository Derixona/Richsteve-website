/** Published class rankings only. No photo requests, browser storage or writes. */
import { el, show } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Field } from '../core/ui.js';

export function rankLabel(value) {
    const n = Number(value);
    if (!Number.isInteger(n) || n < 1) return '—';
    const last = n % 100;
    return `${n}${last >= 11 && last <= 13 ? 'th' : ({ 1: 'st', 2: 'nd', 3: 'rd' }[n % 10] || 'th')}`;
}
export function studentInitials(name) {
    return String(name || '').trim().split(/\s+/u).filter(Boolean).slice(0, 2).map(word => Array.from(word)[0]).join('').toLocaleUpperCase() || '—';
}
export function topStudentPositions(count, visible) {
    return Math.max(1, count - Math.max(1, visible) + 1);
}

export function mountTopStudents(host) {
    let stopped = false, sequence = 0, controller = null, poll = null, rotation = null;
    let classID = '', sessionID = '', termID = '', sessions = [], classes = [], terms = [];
    let items = [], index = 0, hovered = false, focused = false, manual = false, signature = '';
    let onScreen = false;
    let viewport = null, dots = null, range = null, previous = null, next = null;
    const motion = window.matchMedia('(prefers-reduced-motion: reduce)');
    const controls = el('div', { class: 'top-students-filters' });
    const content = el('div'), status = el('p', { class: 'top-students-status', role: 'status', 'aria-live': 'polite' });
    const context = el('p', { class: 'top-students-context' }, 'Published results · Your assigned class only');
    const badge = el('span', { class: 'top-students-published', hidden: true }, 'Published results');
    show(host, el('div', { class: 'top-students-heading' }, el('div', null,
        el('p', { class: 'top-students-eyebrow' }, 'CLASS ACHIEVEMENT'),
        el('h2', { id: 'top-students-title' }, 'Top 5 Students'), context), badge), controls, status, content);

    const selected = (list, id) => list.find(item => String(item.id) === String(id));
    const visibleCards = () => viewport?.firstElementChild ? Math.max(1, Math.round(viewport.clientWidth / (viewport.firstElementChild.getBoundingClientRect().width + 16))) : 1;
    const positions = () => topStudentPositions(items.length, visibleCards());
    function stopRotation() { window.clearInterval(rotation); rotation = null; }
    function startRotation() {
        stopRotation();
        if (stopped || !onScreen || motion.matches || hovered || focused || manual || document.visibilityState !== 'visible' || !viewport || positions() <= 1) return;
        rotation = window.setInterval(() => move(index + 1 >= positions() ? 0 : index + 1, false), 6000);
    }
    function move(to, user = true) {
        if (!viewport || !items.length) return;
        if (user) { manual = true; stopRotation(); }
        index = Math.min(Math.max(0, to), positions() - 1);
        const card = viewport.children[index];
        if (card) viewport.scrollTo({ left: card.offsetLeft, behavior: motion.matches ? 'instant' : 'smooth' });
        updateNavigation();
        if (user) status.textContent = `Showing students ${index + 1} to ${Math.min(items.length, index + visibleCards())} of ${items.length}.`;
    }
    function updateNavigation() {
        if (!dots) return;
        const count = positions();
        // Reuse focused controls during rotation; do not steal keyboard focus.
        if (dots.childElementCount !== count) show(dots, Array.from({ length: count }, (_, i) => el('button', {
            type: 'button', class: 'top-students-dot', 'aria-label': `Show students from ${i + 1}`, onClick: () => move(i),
        })));
        [...dots.children].forEach((dot, i) => dot.setAttribute('aria-current', i === index ? 'true' : 'false'));
        range.textContent = items.length ? `${index + 1}–${Math.min(items.length, index + visibleCards())} of ${items.length}` : '';
        previous.disabled = index === 0;
        next.disabled = index >= count - 1;
        dots.hidden = previous.hidden = next.hidden = count <= 1;
    }
    function render(data) {
        context.textContent = `${data.class_name} · ${data.term_name} · ${data.session_name}`;
        badge.hidden = data.state !== 'published' || !data.items.length;
        const key = JSON.stringify(data);
        if (signature === key) return;
        signature = key;
        stopRotation(); index = 0; manual = false; items = data.items; viewport = null; dots = null;
        if (!items.length) {
            show(content, el('p', { class: 'top-students-empty' }, data.state === 'published'
                ? 'Published rankings are not available for this term yet. The school office can check result completion.'
                : 'Rankings will appear here after the school office publishes this class’s results for the selected term.'));
            return;
        }
        viewport = el('ol', { class: 'top-students-track', tabindex: 0, 'aria-label': 'Ranked students', onKeydown: event => {
            if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') { event.preventDefault(); move(index + (event.key === 'ArrowRight' ? 1 : -1)); }
        }, onPointerdown: () => { manual = true; stopRotation(); } }, items.map(student => el('li', {
            class: `top-student-card top-student-rank-${student.rank}`, 'aria-label': `${rankLabel(student.rank)} place: ${student.name}`,
        }, el('div', { class: 'top-student-card-top' }, el('span', { class: 'top-student-rank' }, rankLabel(student.rank)),
            el('span', { class: 'top-student-initials', 'aria-hidden': 'true' }, studentInitials(student.name))),
        el('h3', null, student.name), el('p', { class: 'top-student-average' }, `${Number(student.average).toFixed(2)}%`),
        el('div', { class: 'top-student-details' }, el('p', { class: 'top-student-label' }, 'Term average'), el('p', { class: 'top-student-subjects' }, `${student.subjects} subjects`)))));
        viewport.addEventListener('scroll', () => {
            const step = viewport?.firstElementChild?.getBoundingClientRect().width + 16;
            if (!step) return;
            const actual = Math.min(positions() - 1, Math.max(0, Math.round(viewport.scrollLeft / step)));
            if (actual !== index) { index = actual; updateNavigation(); }
            if (manual) status.textContent = `Showing students ${index + 1} to ${Math.min(items.length, index + visibleCards())} of ${items.length}.`;
        }, { passive: true });
        dots = el('div', { class: 'top-students-dots', 'aria-label': 'Ranking slide positions' });
        range = el('span', { class: 'top-students-range', 'aria-live': 'off' });
        previous = el('button', { type: 'button', class: 'secondary', 'aria-label': 'Previous students', onClick: () => move(index - 1) }, '←');
        next = el('button', { type: 'button', class: 'secondary', 'aria-label': 'Next students', onClick: () => move(index + 1) }, '→');
        show(content, el('div', { class: 'top-students-carousel', role: 'region', 'aria-roledescription': 'carousel', 'aria-label': 'Top students for the selected term' }, viewport),
            el('div', { class: 'top-students-footer' }, el('p', null, 'Ranked by published term average. Ties share a place; ties at fifth place are included.'), dots,
                el('div', { class: 'top-students-navigation' }, range, previous, next)));
        requestAnimationFrame(() => { if (!stopped) { updateNavigation(); startRotation(); } });
    }
    function paintFilters(disabled = false) {
        const options = (list, value, change) => el('select', { value, disabled, onChange: change }, list.map(item => el('option', { value: item.id }, item.name)));
        show(controls,
            classes.length > 1 ? Field('Class', options(classes, classID, event => { classID = event.target.value; load(); })) : null,
            Field('Session', options(sessions, sessionID, async event => { sessionID = event.target.value; termID = ''; await loadTerms(); })),
            Field('Term', options(terms, termID, event => { termID = event.target.value; load(); })));
    }
    function clearCards() {
        stopRotation(); signature = ''; items = []; viewport = null; dots = null; badge.hidden = true; show(content);
    }
    async function load(background = false) {
        if (stopped || !classID || !sessionID || !termID) return;
        controller?.abort(); const current = new AbortController(); controller = current; const ticket = ++sequence;
        if (!background) {
            clearCards(); context.textContent = `${selected(classes, classID)?.name || ''} · ${selected(terms, termID)?.name || ''} · ${selected(sessions, sessionID)?.name || ''}`;
            status.textContent = 'Loading published term rankings…';
        }
        host.setAttribute('aria-busy', 'true');
        try {
            const data = await request(`/result/class-top-students?class_id=${classID}&session_id=${sessionID}&term_id=${termID}`, 'GET', undefined, current.signal);
            if (stopped || ticket !== sequence) return;
            if (!Array.isArray(data.items)) throw new Error('Unexpected ranking response. Please retry.');
            render(data); status.textContent = '';
        } catch (error) {
            if (stopped || ticket !== sequence || error.name === 'AbortError') return;
            clearCards(); status.textContent = '';
            show(content, ErrorNotice([error.message, el('button', { type: 'button', class: 'secondary', onClick: () => load() }, 'Retry rankings')]));
        } finally { if (ticket === sequence) host.setAttribute('aria-busy', 'false'); }
    }
    async function loadTerms() {
        controller?.abort(); const current = new AbortController(); controller = current; const ticket = ++sequence;
        clearCards(); paintFilters(true); status.textContent = 'Loading terms…';
        try {
            const data = await request(`/result/terms?session_id=${sessionID}`, 'GET', undefined, current.signal);
            if (stopped || ticket !== sequence) return;
            terms = data || []; termID = String(terms.find(term => term.status === 'active')?.id || terms[0]?.id || '');
            paintFilters();
            if (!termID) { status.textContent = 'No terms are configured for this session.'; return; }
            await load();
        } catch (error) {
            if (stopped || ticket !== sequence || error.name === 'AbortError') return;
            status.textContent = ''; show(content, ErrorNotice([error.message, el('button', { type: 'button', class: 'secondary', onClick: loadTerms }, 'Retry terms')]));
        }
    }
    async function initialise() {
        controller?.abort(); const current = new AbortController(); controller = current; const ticket = ++sequence;
        status.textContent = 'Loading published term rankings…';
        try {
            const [scope, years] = await Promise.all([request('/result/workflow/context', 'GET', undefined, current.signal), request('/result/sessions', 'GET', undefined, current.signal)]);
            if (stopped || ticket !== sequence) return;
            classes = scope.classes || []; sessions = years || [];
            classID = String(classes[0]?.id || ''); sessionID = String(sessions.find(session => session.status === 'active')?.id || sessions[0]?.id || '');
            if (!classID || !sessionID) { status.textContent = 'An assigned class and academic session are needed before rankings are available.'; return; }
            await loadTerms();
        } catch (error) {
            if (stopped || ticket !== sequence || error.name === 'AbortError') return;
            status.textContent = ''; show(content, ErrorNotice([error.message, el('button', { type: 'button', class: 'secondary', onClick: initialise }, 'Retry rankings')]));
        }
    }
    host.addEventListener('pointerenter', () => { hovered = true; stopRotation(); });
    host.addEventListener('pointerleave', () => { hovered = false; startRotation(); });
    host.addEventListener('focusin', () => { focused = true; stopRotation(); });
    host.addEventListener('focusout', event => { if (!host.contains(event.relatedTarget)) { focused = false; startRotation(); } });
    motion.addEventListener('change', startRotation);
    const visibility = () => { if (document.visibilityState === 'visible') { load(true); startRotation(); } else stopRotation(); };
    const resize = new ResizeObserver(() => { if (viewport) { index = Math.min(index, positions() - 1); move(index, false); startRotation(); } });
    resize.observe(host);
    const intersection = new IntersectionObserver(entries => { onScreen = entries[0]?.isIntersecting || false; startRotation(); });
    intersection.observe(host);
    function startPolling() { window.clearInterval(poll); poll = window.setInterval(() => { if (document.visibilityState === 'visible') load(true); }, 30000); }
    document.addEventListener('visibilitychange', visibility);
    window.addEventListener('pagehide', () => { stopped = true; ++sequence; controller?.abort(); stopRotation(); window.clearInterval(poll); });
    window.addEventListener('pageshow', event => { if (event.persisted) { stopped = false; hovered = false; focused = host.contains(document.activeElement); if (classID && termID) load(); else initialise(); startPolling(); } });
    initialise(); startPolling();
}
