/** Promotion, graduation and the archive of students who have left. */
import { el, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { createResource, ErrorNotice, Field, humanDate, Modal, Notice, ResourceState, Table } from '../core/ui.js';
import { ClassCards } from './office.js';
import { openStudentHistory } from './people.js';

const contents = place;

function PromotionPreview(classID, sessionID, sessionName) {
    let selected = [], busy = false, message = '';
    const host = contents();
    const resource = createResource(`/promotion/preview?class_id=${classID}`, paint);
    function paint() {
        const d = resource.data;
        const label = d?.action === 'graduate' ? 'Graduate' : 'Promote';
        show(host, ResourceState(resource), message ? Notice(message) : null, d ? el('section', { class: 'card' },
            el('h2', null, `${d.class.name} → ${d.next_class}`),
            el('p', null, `Destination session: ${sessionName}. ${d.action === 'graduate' ? 'Graduation preserves student records and academic history.' : 'Only active selected students are moved to the next official class.'}`),
            el('label', { class: 'check' }, el('input', { type: 'checkbox', checked: !!d.students.length && selected.length === d.students.length, onChange: e => { selected = e.target.checked ? d.students.map(s => s.id) : []; paint(); } }), ' Select all eligible students'),
            Table({ label: 'Promotion preview', headers: ['Select', 'Student', 'Reg Number', 'Class', 'Status'], rows: d.students.map(s => [
                el('input', { type: 'checkbox', 'aria-label': `Select ${s.full_name}`, checked: selected.includes(s.id), onChange: e => { selected = e.target.checked ? [...selected, s.id] : selected.filter(id => id !== s.id); paint(); } }),
                s.full_name, s.reg_number, s.class, s.status]) }),
            el('button', { type: 'button', disabled: !selected.length || busy, onClick: reviewSelection }, `${label} ${selected.length} selected`)) : null);
    }
    function reviewSelection() {
        const d = resource.data;
        const slot = place();
        const yes = el('button', { type: 'button', onClick: execute }, 'Confirm');
        const no = el('button', { type: 'button', class: 'secondary', onClick: dismiss }, 'Cancel');
        function dismiss() { if (!busy) modal.close(); }
        async function execute() {
            if (busy || !selected.length) return;
            busy = true;
            yes.disabled = no.disabled = true;
            yes.textContent = 'Processing…';
            show(slot);
            try {
                const result = await request(`/promotion/${d.action}`, 'POST', { student_ids: selected, academic_session_id: sessionID, expected_class: d.class.name });
                message = result.message + (result.skipped?.length ? ` Skipped: ${result.skipped.join(', ')}.` : '');
                selected = [];
                busy = false;
                modal.close();
                resource.reload();
            } catch (err) {
                busy = false;
                yes.disabled = no.disabled = false;
                yes.textContent = 'Confirm';
                show(slot, ErrorNotice(err.message));
            }
        }
        const modal = Modal({ title: d.action === 'graduate' ? 'Confirm graduation' : 'Confirm promotion', onClose: dismiss, children: [
            el('p', null, `${d.class.name} → ${d.next_class} · ${sessionName}`),
            el('p', null, `${selected.length} students will be processed. Review the selection before continuing.`),
            el('ul', null, d.students.filter(s => selected.includes(s.id)).map(s => el('li', null, `${s.full_name} · ${s.reg_number}`))),
            slot, el('div', { class: 'actions' }, yes, no)] });
    }
    paint();
    return host;
}

export function mountPromotion(container) {
    const cardsHost = contents(), stateHost = contents(), previewHost = contents();
    const classSelect = el('select', { onChange: paintPreview }, el('option', { value: '' }, 'Select class'));
    const sessionSelect = el('select', { onChange: paintPreview }, el('option', { value: '' }, 'Select session'));
    const classes = createResource('/classes', paint);
    const sessions = createResource('/academic/sessions', paint);
    function paintPreview() {
        paintCards();
        if (!classSelect.value || !sessionSelect.value) { show(previewHost); return; }
        const session = sessions.data?.find(s => String(s.id) === sessionSelect.value);
        show(previewHost, PromotionPreview(Number(classSelect.value), Number(sessionSelect.value), session?.name || ''));
    }
    function paintCards() {
        show(cardsHost, classes.data ? ClassCards(classes.data, Number(classSelect.value), item => { classSelect.value = String(item.id); paintPreview(); }) : null);
    }
    function paint() {
        show(stateHost, ResourceState(classes), ResourceState(sessions));
        const c = classSelect.value, s = sessionSelect.value;
        classSelect.replaceChildren(el('option', { value: '' }, 'Select class'), ...(classes.data || []).map(item => el('option', { value: item.id }, item.name)));
        sessionSelect.replaceChildren(el('option', { value: '' }, 'Select session'), ...(sessions.data || []).map(item => el('option', { value: item.id }, item.name)));
        classSelect.value = c;
        sessionSelect.value = s;
        paintCards();
    }
    show(container, el('div', { class: 'stack' },
        Notice('Fixed progression: Primary 1–6 → JSS 1–3 → SS 1–3 → graduation. Review the selected students before confirming.'),
        cardsHost,
        el('section', { class: 'card' }, el('h2', null, 'Plan student progression'), stateHost,
            el('div', { class: 'form-grid' }, Field('Current class', classSelect), Field('Destination academic session', sessionSelect))),
        previewHost));
    paint();
}

export function mountArchive(container) {
    const host = contents();
    const apply = el('button', { type: 'submit' }, 'Apply filters');
    const resource = createResource('/promotion/graduated?status=all', () => {
        apply.disabled = resource.loading;
        show(host, ResourceState(resource), resource.data ? Table({ label: 'Archived students', headers: ['Student', 'Reg Number', 'Last class', 'Status', 'Session / Date', 'Reason', 'History'], rows: resource.data.map(s => [
            s.full_name, s.reg_number, s.last_class, s.status_label, [s.graduation_session, humanDate(s.graduated_at || s.departed_at)].filter(x => x && x !== '\u2014').join(' · ') || '\u2014', s.departure_reason || '—',
            el('button', { class: 'secondary', type: 'button', onClick: () => openStudentHistory({ id: s.id }) }, 'View history')]) }) : null);
    });
    const form = el('form', { onSubmit: event => {
        event.preventDefault();
        const data = new FormData(form);
        resource.setPath(`/promotion/graduated?${new URLSearchParams({ q: String(data.get('q') || ''), status: String(data.get('status') || 'all') })}`);
    } },
        el('div', { class: 'form-grid' },
            Field('Search archive', el('input', { type: 'search', name: 'q', placeholder: 'Name or registration number' })),
            Field('Status', el('select', { name: 'status', value: 'all' }, el('option', { value: 'all' }, 'All archived students'), el('option', { value: 'graduated' }, 'Graduated'), el('option', { value: 'left' }, 'Left school')))),
        apply);
    show(container, el('div', { class: 'stack' },
        el('p', null, 'Graduation and other departures remain distinct. Student records and published results are preserved.'),
        el('section', { class: 'card' }, form, host)));
}
