/** A student's or a parent's view of published results. */
import { el, frag, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Field, Modal, money } from '../core/ui.js';
import { OfficialResultSheet, subjectPositionLabel } from './result-sheet.js';

const termKey = r => JSON.stringify([r.session, r.term]);

function feeRestriction(isParent, outstanding) {
    const amount = Number(outstanding) > 0 ? ` (${money(outstanding)} outstanding)` : '';
    return el('div', { class: 'fee-restriction-result-container' },
        el('div', { class: 'fee-restriction-overlay-card' },
            el('div', { class: 'lock-icon-badge', 'aria-hidden': 'true' }, '🔒'),
            el('h3', null, 'Fee Clearance Required'),
            el('p', { class: 'fee-restriction-message' }, `Your result has been published, but you still have outstanding school fees${amount}. Please contact the school admin to settle your fees and unlock your result.`),
            el('p', { class: 'fee-restriction-sub' }, 'You are unable to view your result until the balance is cleared through the bursary. Contact the admin office for more details.'),
            // Only students have an online payment page; a parent seeing this
            // for their child is directed to the school admin instead.
            isParent ? null : el('div', { class: 'fee-restriction-actions' }, el('a', { href: '/student/payment', class: 'pay-fees-btn' }, 'Make Payment Online →'))),
        // A placeholder only: no real result is ever sent to or drawn by the browser here.
        el('div', { class: 'blurred-skeleton-backdrop', 'aria-hidden': 'true' },
            el('div', { class: 'skeleton-sheet-header' }, el('div', { class: 'skeleton-line title' }), el('div', { class: 'skeleton-line sub' })),
            el('div', { class: 'skeleton-table' }, el('div', { class: 'skeleton-row header' }), [1, 2, 3, 4, 5].map(() => el('div', { class: 'skeleton-row' })))));
}

export function mountResults(container, page) {
    const parent = page.Role === 'parent';
    const children = page.Children || [];
    const requested = new URLSearchParams(window.location.search).get('child_id');
    let child = String(children.find(c => String(c.ID) === requested)?.ID || children[0]?.ID || '');
    let rows = [], loading = false, error = '', failure = null, term = '', controller = null;
    const body = place();

    function sheetProps() {
        const selected = rows.filter(r => termKey(r) === term);
        const identity = parent ? children.find(c => String(c.ID) === child) : undefined;
        const name = identity?.FullName || page.StudentName;
        return { selected, name, props: {
            studentName: name || 'Student', regNumber: identity?.RegNumber || page.RegNumber || '—', studentClass: identity?.Class || selected[0]?.class || page.Class || '—',
            session: selected[0]?.session || '', term: selected[0]?.term || '', avatarUrl: identity?.AvatarPath || page.ProfileAvatar,
            results: selected.map(r => ({ subject: r.subject, ca_score: r.ca_score, exam_score: r.exam_score, total_score: r.total_score, grade: r.grade, remark: r.remark, subject_position: r.subject_position, subject_entries: r.subject_entries })),
            position: selected[0]?.position, adminRemark: selected[0]?.admin_remark,
        } };
    }
    function preview() {
        const { name, props } = sheetProps();
        const modal = Modal({ title: `Official Report Card · ${name}`, onClose: () => modal.close(), children: [OfficialResultSheet({ ...props, showActions: true, onClose: () => modal.close() })] });
    }
    function paint() {
        const groups = [...new Set(rows.map(termKey))];
        const { selected, name, props } = sheetProps();
        const average = rows.length ? rows.reduce((sum, r) => sum + r.total_score, 0) / rows.length : null;
        const best = rows.reduce((top, r) => (!top || r.total_score > top.total_score ? r : top), null);
        // The structured code is the signal; the message match is only a
        // fallback for a cached older page talking to the new server.
        const restricted = failure?.code === 'fee_outstanding'
            || Boolean(error && (error.includes('unable to view your result') || error.includes('Contact the admin office')));
        const summary = !loading && !error && (child || !parent);
        show(body,
            loading ? el('p', { role: 'status' }, 'Loading published results…') : null,
            error ? (restricted ? feeRestriction(parent, failure?.outstanding) : ErrorNotice([error, el('p', null, el('button', { class: 'secondary', type: 'button', onClick: load }, 'Try again'))])) : null,
            summary ? frag(
                el('div', { class: 'metric-grid' }, [['Average score', average === null ? '—' : average.toFixed(1)], ['Best grade', best?.grade || '—'], ['Published subject records', String(rows.length)], ['Latest class position', rows[0]?.position ? `${rows[0].position}` : 'Not ranked']]
                    .map(([label, value]) => el('div', { class: 'card' }, el('p', null, label), el('strong', null, value)))),
                el('section', { class: 'card results-panel' },
                    el('h2', null, `Academic results · ${name}`),
                    rows.length === 0 ? el('div', { class: 'unpublished-result-banner' }, el('p', null, 'Your result has not been published yet.'), el('small', null, "Check back once your assigned class teacher compiles and publishes this term's results.")) : frag(
                        el('div', { class: 'print-controls' },
                            Field('Term to print', el('select', { value: term, onChange: e => { term = e.target.value; paint(); } }, groups.map(group => el('option', { value: group }, JSON.parse(group).join(' · '))))),
                            el('button', { type: 'button', onClick: () => window.print() }, 'Print Result'),
                            el('button', { type: 'button', class: 'secondary', onClick: preview }, 'View Official Report Card')),
                        el('div', { class: 'score-bars', 'aria-hidden': 'true' }, selected.map(r => el('div', null, el('span', null, r.subject), el('div', null, el('i', { style: { width: `${Math.min(100, Math.max(0, r.total_score))}%` } })), el('strong', null, r.total_score)))),
                        el('div', { class: 'table-scroll', role: 'region', 'aria-label': 'Published results', tabindex: 0 }, el('table', null,
                            el('thead', null, el('tr', null, ['Subject', 'CA / 30', 'Exam / 70', 'Total / 100', 'Grade', 'Subject Position', 'Session', 'Term'].map(h => el('th', { scope: 'col' }, h)))),
                            el('tbody', null, rows.map(r => el('tr', null, el('th', { scope: 'row' }, r.subject), [r.ca_score, r.exam_score, r.total_score, r.grade, subjectPositionLabel(r.subject_position, r.subject_entries), r.session, r.term].map(v => el('td', null, v))))))),
                        groups.map(group => {
                            const first = rows.find(r => termKey(r) === group);
                            return first.admin_remark ? el('div', { class: 'notice' }, el('strong', null, `${first.session} · ${first.term} · Admin remark`), el('p', null, first.admin_remark)) : null;
                        })))) : null,
            selected.length > 0 ? OfficialResultSheet({ ...props, showActions: false }) : null);
    }
    async function load() {
        if (parent && !child) { paint(); return; }
        controller?.abort();
        const current = new AbortController();
        controller = current;
        rows = [];
        term = '';
        loading = true;
        error = '';
        failure = null;
        paint();
        try {
            const data = await request(parent ? `/result/child-results?child_id=${child}` : '/result/my-results', 'GET', undefined, current.signal);
            if (controller !== current) return;
            rows = data || [];
            if (rows.length) term = termKey(rows[0]);
        } catch (err) {
            if (err.name === 'AbortError' || controller !== current) return;
            failure = err;
            error = err.message;
        }
        loading = false;
        paint();
    }
    show(container, el('div', { class: 'stack' },
        parent ? el('section', { class: 'card' },
            Field('Select a child', el('select', { value: child, disabled: !children.length, onChange: e => { child = e.target.value; load(); } }, children.map(c => el('option', { value: c.ID }, `${c.FullName} · ${c.Class}`)))),
            !children.length ? el('p', null, 'No children are linked to your account yet. Contact the school office.') : null) : null,
        body));
    load();
}
