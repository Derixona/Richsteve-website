/** The digital noticeboard: sticky-paper cards, filters, six per page, posting for office and teachers. */
import { el, frag, show, svgEl, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { confirmAction, ErrorNotice, Modal, Notice } from '../core/ui.js';

const PASTEL_PALETTE = [
    { bg: '#FFF9DB', border: '#F5EEA8', pin: '#D97706', rotate: -1.6, tagBg: '#FEF08A', tagColor: '#854D0E' },
    { bg: '#E7F5FF', border: '#D0EBFF', pin: '#0284C7', rotate: 1.4, tagBg: '#BAE6FD', tagColor: '#0369A1' },
    { bg: '#FFF0F6', border: '#FCC2D7', pin: '#DB2777', rotate: -1.2, tagBg: '#FBCFE8', tagColor: '#9D174D' },
    { bg: '#EBFBEE', border: '#D3F9D8', pin: '#16A34A', rotate: 1.8, tagBg: '#BBF7D0', tagColor: '#15803D' },
    { bg: '#F3F0FF', border: '#E5DBFF', pin: '#7C3AED', rotate: -1.4, tagBg: '#DDD6FE', tagColor: '#6D28D9' },
    { bg: '#FFF4E6', border: '#FFE8CC', pin: '#EA580C', rotate: 1.2, tagBg: '#FED7AA', tagColor: '#C2410C' },
];
const PAGE_SIZE = 6;

function Pushpin(color = '#D97706') {
    const id = `pin-shadow-${color}`;
    return svgEl('svg', { class: 'notice-pushpin', width: 28, height: 32, viewBox: '0 0 28 32', fill: 'none', 'aria-hidden': 'true' },
        svgEl('filter', { id, x: '-20%', y: '-20%', width: '150%', height: '150%' }, svgEl('feDropShadow', { dx: 1, dy: 3, stdDeviation: 2, 'flood-color': '#002045', 'flood-opacity': 0.25 })),
        svgEl('g', { filter: `url(#${id})` },
            svgEl('path', { d: 'M14 22L14 30', stroke: '#64748B', 'stroke-width': 2.5, 'stroke-linecap': 'round' }),
            svgEl('ellipse', { cx: 14, cy: 20, rx: 6.5, ry: 3, fill: '#334155' }),
            svgEl('path', { d: 'M9 13C8.5 17 7.5 19 14 19C20.5 19 19.5 17 19 13C18.5 9 17 6 17 4H11C11 6 9.5 9 9 13Z', fill: color }),
            svgEl('ellipse', { cx: 14, cy: 4.5, rx: 5, ry: 3.5, fill: color }),
            svgEl('ellipse', { cx: 12.5, cy: 3.5, rx: 2.5, ry: 1.2, fill: '#FFFFFF', 'fill-opacity': 0.65 }),
            svgEl('path', { d: 'M12 8C12 11 11.5 15 13 17', stroke: '#FFFFFF', 'stroke-width': 1.2, 'stroke-linecap': 'round', 'stroke-opacity': 0.45 })));
}
const iconProps = { width: 15, height: 15, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': 2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' };
const editIcon = () => svgEl('svg', iconProps, svgEl('path', { d: 'M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7' }), svgEl('path', { d: 'M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z' }));
const deleteIcon = () => svgEl('svg', iconProps, svgEl('polyline', { points: '3 6 5 6 21 6' }), svgEl('path', { d: 'M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2' }));

function formatDate(value) {
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? value : date.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' });
}

/** Which notices one role may see, before the on-page filters. */
export function visibleToRole(notice, role) {
    const own = { student: 'students', parent: 'parents', teacher: 'teachers', staff: 'staff' }[role];
    return !own || notice.audience === 'all' || notice.audience === own;
}

export function mount(container, page) {
    const role = page.Role || 'guest';
    const userName = page.ProfileName || 'Faculty Member';
    const canPost = role === 'admin' || role === 'staff' || role === 'teacher';
    const roleLabel = role === 'admin' ? 'Administrator' : role === 'staff' ? 'Admin Staff' : 'Faculty Teacher';
    let notices = [], pageNumber = 1, category = 'All', audience = 'All', loading = true, loadError = '';
    const errorHost = place(), listHost = place();

    const filtered = () => notices.filter(n => visibleToRole(n, role) && (category === 'All' || n.category === category) && (audience === 'All' || n.audience === audience.toLowerCase()));

    function openDetail(notice) {
        const modal = Modal({ title: 'Official School Notice', onClose: () => modal.close(), children: [el('div', { class: 'notice-detail-sheet' },
            el('div', { class: 'notice-detail-header' },
                el('span', { class: 'notice-detail-badge' }, notice.category || 'General'),
                el('span', { class: 'notice-detail-audience' }, `Audience: ${notice.audience === 'all' ? 'All School Community' : notice.audience.toUpperCase()}`),
                el('time', { class: 'notice-detail-date' }, formatDate(notice.created_at))),
            el('h2', { class: 'notice-detail-title' }, notice.subject),
            el('div', { class: 'notice-detail-content' }, notice.content.split('\n\n').map(paragraph => el('p', null, paragraph))),
            el('div', { class: 'notice-detail-signature' },
                el('div', { class: 'notice-stamp', 'aria-hidden': 'true' }, el('span', null, 'RCCU'), el('small', null, 'OFFICIAL')),
                el('div', { class: 'signature-info' }, el('strong', null, notice.author_name), el('span', null, notice.author_role), el('small', null, 'Richsteve Academy · Utonkon'))),
            el('div', { class: 'notice-detail-actions' }, el('button', { type: 'button', class: 'secondary', onClick: () => modal.close() }, 'Close Notice')))] });
    }
    async function remove(notice) {
        const confirmed = await confirmAction({ title: 'Remove this announcement?', message: 'Are you sure you want to remove this announcement from the notice board?', confirmText: 'Remove announcement' });
        if (!confirmed) return;
        show(errorHost);
        try {
            await request(`/api/notices/${notice.id}`, 'DELETE');
            notices = notices.filter(n => n.id !== notice.id);
            paintList();
        } catch (error) {
            show(errorHost, ErrorNotice(error.message));
        }
    }
    function openPost(editing) {
        const slot = place();
        const field = (id, label, control, hint) => el('div', { class: 'field' }, el('label', { for: id }, label), control, hint ? el('small', null, hint) : null);
        const submit = el('button', { type: 'submit' }, editing ? 'Update Announcement' : 'Post to Notice Board');
        const fieldset = el('fieldset', null,
            field('notice-subject', 'Subject / Announcement Title *', el('input', { id: 'notice-subject', name: 'subject', type: 'text', required: true, value: editing?.subject || '', placeholder: 'e.g. Resumption Guidelines for 2026/2027 Academic Term' })),
            el('div', { class: 'form-grid' },
                field('notice-category', 'Category *', el('select', { id: 'notice-category', name: 'category', value: editing?.category || 'General' },
                    [['General', 'General School Announcement'], ['Academic', 'Academic Notice'], ['Event', 'School Event'], ['Sports', 'Sports & Activities'], ['Holiday', 'School Holiday / Break'], ['Important', 'Urgent / Important']].map(([value, label]) => el('option', { value }, label)))),
                field('notice-audience', 'Target Audience *', el('select', { id: 'notice-audience', name: 'audience', value: editing?.audience || 'all' },
                    [['all', 'All School Community'], ['students', 'Students Only'], ['parents', 'Parents Only'], ['teachers', 'Teachers Only'], ['staff', 'Administrative Staff']].map(([value, label]) => el('option', { value }, label))))),
            field('notice-content', 'Full Notice Content *', el('textarea', { id: 'notice-content', name: 'content', rows: 6, required: true, placeholder: 'Type the full announcement message here. Include key instructions, times, locations, and contact points...' }, editing?.content || '')),
            el('div', { class: 'form-grid' },
                field('notice-expiry', 'Expiration Date (Optional)', el('input', { id: 'notice-expiry', name: 'expires_at', type: 'date', value: editing?.expires_at ? editing.expires_at.split('T')[0] : '' }), 'Notices automatically archive after this date.'),
                field('notice-status', 'Publication Status', el('select', { id: 'notice-status', name: 'status', value: editing?.status || 'published' }, el('option', { value: 'published' }, 'Publish Immediately to Notice Board'), el('option', { value: 'draft' }, 'Save as Draft (Private)')))),
            el('div', { class: 'notice-author-preview' }, el('small', null, 'Posting as ', el('strong', null, userName), ` (${roleLabel}). Author identity is certified automatically by your authenticated session.`)),
            el('div', { class: 'actions' }, submit, el('button', { type: 'button', class: 'secondary', onClick: () => modal.close() }, 'Cancel')));
        const form = el('form', { class: 'notice-post-form', onSubmit: async event => {
            event.preventDefault();
            const data = new FormData(form);
            const subject = String(data.get('subject') || '').trim(), content = String(data.get('content') || '').trim();
            show(slot);
            if (!subject || !content) { show(slot, ErrorNotice('Please enter both an announcement title and the full notice content.')); return; }
            const payload = {
                subject, content, category: data.get('category') || 'General', audience: data.get('audience') || 'all',
                status: data.get('status') === 'draft' ? 'draft' : 'published',
                author_name: userName, author_role: roleLabel,
                expires_at: data.get('expires_at') || undefined,
            };
            form.setAttribute('aria-busy', 'true');
            fieldset.disabled = true;
            submit.textContent = 'Saving…';
            try {
                if (editing) {
                    await request(`/api/notices/${editing.id}`, 'PUT', payload);
                    notices = notices.map(n => (n.id === editing.id ? { ...n, ...payload, updated_at: new Date().toISOString() } : n));
                } else {
                    // The reply confirms the save but is not a whole notice, so read the board again.
                    await request('/api/notices', 'POST', payload);
                    await load();
                }
                paintList();
                show(slot, Notice('Announcement successfully saved to the Richsteve Noticeboard.'));
                setTimeout(() => modal.close(), 800);
            } catch (error) {
                // Reported as it is: a failed save never appears on the board as if it had worked.
                show(slot, ErrorNotice(error.message));
                fieldset.disabled = false;
                submit.textContent = editing ? 'Update Announcement' : 'Post to Notice Board';
            } finally {
                form.setAttribute('aria-busy', 'false');
            }
        } }, slot, fieldset);
        const modal = Modal({ title: editing ? 'Edit Announcement' : 'Post School Announcement', onClose: () => modal.close(), children: [form] });
    }
    function card(notice, index) {
        const style = PASTEL_PALETTE[index % PASTEL_PALETTE.length];
        const canEdit = role === 'admin' || ((role === 'teacher' || role === 'staff') && (notice.author_name === userName || notice.author_name === 'Admin Staff'));
        return el('article', {
            class: 'notice-sticky-card', role: 'button', tabindex: 0, 'aria-label': `Read announcement: ${notice.subject}`,
            style: { '--paper-bg': style.bg, '--paper-border': style.border, '--paper-rotate': `${style.rotate}deg` },
            onClick: () => openDetail(notice),
            onKeydown: event => { if (event.target === event.currentTarget && (event.key === 'Enter' || event.key === ' ')) { event.preventDefault(); openDetail(notice); } },
        },
            el('div', { class: 'notice-pin-wrapper' }, Pushpin(style.pin)),
            el('div', { class: 'notice-card-header' },
                el('span', { class: 'notice-category-badge', style: { backgroundColor: style.tagBg, color: style.tagColor } }, notice.category || 'General'),
                el('time', { class: 'notice-date', datetime: notice.created_at }, formatDate(notice.created_at))),
            el('h2', { class: 'notice-card-title' }, notice.subject),
            el('p', { class: 'notice-card-snippet' }, notice.content),
            el('footer', { class: 'notice-card-footer' },
                el('div', { class: 'notice-author-info' }, el('span', { class: 'notice-author-name' }, notice.author_name), el('span', { class: 'notice-author-role' }, notice.author_role)),
                el('div', { class: 'notice-card-actions', onClick: event => event.stopPropagation() },
                    canEdit ? frag(
                        el('button', { type: 'button', class: 'notice-icon-btn edit', 'aria-label': 'Edit announcement', title: 'Edit announcement', onClick: () => openPost(notice) }, editIcon()),
                        el('button', { type: 'button', class: 'notice-icon-btn delete', 'aria-label': 'Delete announcement', title: 'Delete announcement', onClick: () => remove(notice) }, deleteIcon())) : null,
                    el('span', { class: 'notice-read-more', 'aria-hidden': 'true' }, 'Read notice →'))));
    }
    function paintList() {
        if (loading) { show(listHost, el('p', { role: 'status' }, 'Loading notices…')); return; }
        const list = filtered();
        const totalPages = Math.max(1, Math.ceil(list.length / PAGE_SIZE));
        pageNumber = Math.min(pageNumber, totalPages);
        const current = list.slice((pageNumber - 1) * PAGE_SIZE, pageNumber * PAGE_SIZE);
        const goTo = number => { pageNumber = number; paintList(); };
        show(listHost,
            loadError ? ErrorNotice([loadError, el('p', null, el('button', { class: 'secondary', type: 'button', onClick: load }, 'Try again'))]) : null,
            current.length ? el('main', { class: 'noticeboard-grid', 'aria-label': 'Notices grid' }, current.map(card)) : loadError ? null : el('section', { class: 'noticeboard-empty-state' }, el('div', { class: 'empty-paper-sheet' },
                Pushpin('#D97706'),
                el('h2', null, 'Notice Board is Currently Clear'),
                el('p', null, 'No announcements are posted right now. Check back soon for official school news, academic schedules, and upcoming event updates.'),
                canPost ? el('button', { type: 'button', class: 'button', onClick: () => openPost(null) }, 'Post the first announcement') : null)),
            totalPages > 1 ? el('nav', { class: 'noticeboard-pagination', 'aria-label': 'Noticeboard pagination' },
                el('button', { type: 'button', class: 'notice-page-btn nav', disabled: pageNumber <= 1, onClick: () => goTo(Math.max(1, pageNumber - 1)) }, '← Previous'),
                el('div', { class: 'notice-page-numbers' }, Array.from({ length: totalPages }, (_, i) => i + 1).map(number => el('button', { type: 'button', class: `notice-page-btn ${pageNumber === number ? 'active' : ''}`, 'aria-current': pageNumber === number ? 'page' : undefined, onClick: () => goTo(number) }, number))),
                el('button', { type: 'button', class: 'notice-page-btn nav', disabled: pageNumber >= totalPages, onClick: () => goTo(Math.min(totalPages, pageNumber + 1)) }, 'Next →')) : null);
    }
    async function load() {
        loading = true;
        loadError = '';
        paintList();
        try {
            const data = await request('/api/notices?limit=50');
            notices = Array.isArray(data?.notices) ? data.notices : [];
        } catch (error) {
            loadError = error.message;
        }
        loading = false;
        paintList();
    }
    const filterSelect = (label, options, onChange) => el('select', { 'aria-label': label, class: 'noticeboard-filter-select', onChange: e => { onChange(e.target.value); pageNumber = 1; paintList(); } }, options.map(([value, text]) => el('option', { value }, text)));
    show(container, el('div', { class: 'noticeboard-container' },
        el('header', { class: 'noticeboard-header' },
            el('div', { class: 'noticeboard-title-wrap' },
                el('span', { class: 'noticeboard-eyebrow' }, 'Official School Bulletin'),
                el('h1', { class: 'noticeboard-title' }, 'Notice Board'),
                svgEl('svg', { class: 'noticeboard-brush-underline', width: 260, height: 18, viewBox: '0 0 260 18', fill: 'none', 'aria-hidden': 'true' }, svgEl('path', { d: 'M4 11C45 4 105 13 150 7C195 2 230 11 256 6C235 14 185 10 142 15C95 20 40 12 4 11Z', fill: '#FED65B' })),
                el('p', { class: 'noticeboard-subtitle' }, 'Stay informed. Stay connected.')),
            el('div', { class: 'noticeboard-toolbar' },
                el('div', { class: 'noticeboard-filters' },
                    filterSelect('Filter notices by category', [['All', 'All Categories'], ['Academic', 'Academics'], ['Event', 'Events'], ['Sports', 'Sports'], ['Important', 'Important'], ['General', 'General']], value => { category = value; }),
                    canPost ? filterSelect('Filter notices by audience', [['All', 'All Audiences'], ['All', 'General School'], ['Students', 'Students'], ['Parents', 'Parents'], ['Teachers', 'Teachers'], ['Staff', 'Staff']], value => { audience = value; }) : null),
                canPost ? el('button', { type: 'button', class: 'noticeboard-post-button', onClick: () => openPost(null) },
                    svgEl('svg', { width: 18, height: 18, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': 2.2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' }, svgEl('line', { x1: 12, y1: 5, x2: 12, y2: 19 }), svgEl('line', { x1: 5, y1: 12, x2: 19, y2: 12 })),
                    'Post Notice') : null)),
        errorHost, listHost));
    load();
}
