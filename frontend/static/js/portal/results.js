/** A student's or a parent's view of published results. */
import { el, frag, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Field, Modal, money } from '../core/ui.js';
import { OfficialResultSheet, subjectPositionLabel } from './result-sheet.js';

const termKey = r => JSON.stringify([r.session, r.term]);

/** Summarise the visible term only; never combine separate academic terms. */
export function resultOverview(records) {
    const total = records.reduce((sum, record) => sum + (Number(record.total_score) || 0), 0);
    const best = records.reduce((top, record) => !top || Number(record.total_score) > Number(top.total_score) ? record : top, null);
    return { total, average: records.length ? total / records.length : null, count: records.length, best };
}
const scoreWidth = value => `${Math.min(100, Math.max(0, Number(value) || 0))}%`;
const gradeBadge = grade => el('span', { class: 'result-grade-tag' }, grade || '—');

function SubjectChart(records) {
    return el('section', { class: 'result-chart', 'aria-label': 'Subject performance: continuous assessment and examination scores' },
        el('div', { class: 'result-section-heading' },
            el('div', null, el('p', { class: 'result-eyebrow' }, 'SUBJECT PERFORMANCE'), el('h3', null, 'Every mark, at a glance'), el('p', { class: 'result-caption' }, 'Each bar represents a total out of 100.')),
            el('div', { class: 'result-chart-legend' }, el('span', null, el('i', { class: 'legend-ca', 'aria-hidden': 'true' }), 'CA · 30 marks'), el('span', null, el('i', { class: 'legend-exam', 'aria-hidden': 'true' }), 'Exam · 70 marks'))),
        el('ol', { class: 'result-subject-list' }, records.map(record => el('li', { class: 'result-subject-row' },
            el('div', { class: 'result-subject-heading' }, el('span', { class: 'result-subject-name' }, record.subject),
                el('div', { class: 'result-subject-total' }, el('strong', null, record.total_score), el('span', null, '/ 100'), gradeBadge(record.grade))),
            el('div', { class: 'result-score-track', 'aria-hidden': 'true' },
                el('span', { class: 'result-score-ca', style: { width: scoreWidth(record.ca_score) } }),
                el('span', { class: 'result-score-exam', style: { width: scoreWidth(record.exam_score) } })),
            el('div', { class: 'result-score-caption' }, el('span', null, `CA ${record.ca_score}/30`, el('span', { 'aria-hidden': 'true' }, ' · '), `Exam ${record.exam_score}/70`),
                el('span', null, `Subject position: ${subjectPositionLabel(record.subject_position, record.subject_entries)}`))))),
        el('div', { class: 'result-chart-scale', 'aria-hidden': 'true' }, ['0', '25', '50', '75', '100'].map(value => el('span', null, value))));
}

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
            session: selected[0]?.session || '', term: selected[0]?.term || '',
            results: selected.map(r => ({ subject: r.subject, ca_score: r.ca_score, exam_score: r.exam_score, total_score: r.total_score, grade: r.grade, remark: r.remark, subject_position: r.subject_position, subject_entries: r.subject_entries })),
            position: selected[0]?.position, adminRemark: selected[0]?.admin_remark, teacherRemark: selected[0]?.teacher_remark, publishedAt: selected[0]?.published_at,
        } };
    }
    function preview() {
        const { name, props } = sheetProps();
        const modal = Modal({ title: `Official Report Card · ${name}`, onClose: () => modal.close(), children: [OfficialResultSheet({ ...props, showActions: true, onClose: () => modal.close() })] });
        modal.node.classList.add('result-preview-dialog');
    }
    function paint() {
        const groups = [...new Set(rows.map(termKey))];
        const { selected, name, props } = sheetProps();
        const overview = resultOverview(selected);
        // The structured code is the signal; the message match is only a
        // fallback for a cached older page talking to the new server.
        const restricted = failure?.code === 'fee_outstanding'
            || Boolean(error && (error.includes('unable to view your result') || error.includes('Contact the admin office')));
        const summary = !loading && !error && (child || !parent);
        show(body,
            loading ? el('p', { role: 'status' }, 'Loading published results…') : null,
            error ? (restricted ? feeRestriction(parent, failure?.outstanding) : ErrorNotice([error, el('p', null, el('button', { class: 'secondary', type: 'button', onClick: load }, 'Try again'))])) : null,
            summary ? el('div', { class: 'result-experience' },
                el('section', { class: 'card result-overview-panel' },
                    el('div', { class: 'result-overview-heading' },
                        el('div', null, el('p', { class: 'result-eyebrow' }, 'ACADEMIC PERFORMANCE'), el('h2', null, name || 'Published results'), el('p', { class: 'result-caption' }, rows.length ? `${props.studentClass} · ${props.session} · ${props.term}` : 'Published term reports will appear here.')),
                        rows.length ? el('span', { class: 'result-published-tag' }, el('span', { 'aria-hidden': 'true' }, '✓'), ' Published report') : null),
                    rows.length ? el('div', { class: 'result-toolbar' },
                        Field('Academic session & term', el('select', { value: term, onChange: event => { term = event.target.value; paint(); } }, groups.map(group => el('option', { value: group }, JSON.parse(group).join(' · '))))),
                        el('div', { class: 'result-toolbar-actions' }, el('button', { type: 'button', class: 'secondary', onClick: preview }, 'Preview report card'), el('button', { type: 'button', onClick: () => window.print() }, 'Print / Save PDF')),
                        el('p', { class: 'result-toolbar-note' }, 'Chart, summary and report card reflect the selected term.')) : null),
                rows.length === 0 ? el('div', { class: 'card unpublished-result-banner' }, el('h3', null, 'No published results yet'), el('p', null, 'Check back once the assigned class teacher compiles and publishes this term’s results.')) : frag(
                    el('div', { class: 'result-stat-grid', 'aria-label': 'Selected term summary' },
                        [['Term average', `${overview.average.toFixed(2)}%`, 'Across the selected subjects'], ['Total marks', `${overview.total.toFixed(1)}`, `Out of ${overview.count * 100} possible marks`], ['Subjects', String(overview.count), 'Published in this term'], ['Class position', selected[0]?.position > 0 ? String(selected[0].position) : '—', selected[0]?.position > 0 ? 'As published by the school' : 'Not ranked']]
                            .map(([label, value, detail], index) => el('section', { class: `result-stat${index === 0 ? ' result-stat-featured' : ''}` }, el('p', null, label), el('strong', null, value), el('small', null, detail)))),
                    el('section', { class: 'card result-chart-card' }, SubjectChart(selected),
                        parent && props.adminRemark ? el('aside', { class: 'result-review-note' }, el('strong', null, 'Administrator’s remark'), el('p', null, props.adminRemark)) : null),
                    parent ? null : el('section', { class: 'card result-details-card' },
                        el('div', { class: 'result-section-heading' }, el('div', null, el('p', { class: 'result-eyebrow' }, 'THE FULL BREAKDOWN'), el('h3', null, 'Subject results')), el('span', { class: 'result-caption' }, `${props.session} · ${props.term}`)),
                        el('div', { class: 'table-scroll', role: 'region', 'aria-label': 'Published results for the selected term', tabindex: 0 }, el('table', { class: 'result-details-table' },
                            el('thead', null, el('tr', null, ['Subject', 'CA / 30', 'Exam / 70', 'Total / 100', 'Grade', 'Subject position', 'Remark'].map(heading => el('th', { scope: 'col' }, heading)))),
                            el('tbody', null, selected.map(record => el('tr', null, el('th', { scope: 'row' }, record.subject),
                                el('td', null, record.ca_score), el('td', null, record.exam_score), el('td', null, el('strong', null, record.total_score)), el('td', null, gradeBadge(record.grade)), el('td', null, subjectPositionLabel(record.subject_position, record.subject_entries)), el('td', null, record.remark || '—')))))),
                        props.adminRemark ? el('aside', { class: 'result-review-note' }, el('strong', null, 'Administrator’s remark'), el('p', null, props.adminRemark)) : null))) : null,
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
            Field('Select a child', el('select', { value: child, disabled: !children.length, onChange: e => { window.location.assign(`/parent/result?child_id=${encodeURIComponent(e.target.value)}`); } }, children.map(c => el('option', { value: c.ID }, `${c.FullName} · ${c.Class}`)))),
            !children.length ? el('p', null, 'No children are linked to your account yet. Contact the school office.') : null) : null,
        body));
    load();
}
