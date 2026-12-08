/** Classes, fee structures and academic sessions; safe retired-admissions notice. */
import { el, frag, region, show, svgEl, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { createResource, ErrorNotice, Field, Modal, Notice, ResourceState, Table } from '../core/ui.js';

const classRank = name => {
    const match = /^(Primary|JSS|SS)\s*(\d+)$/i.exec(name);
    return match ? ({ primary: 0, jss: 6, ss: 9 }[match[1].toLowerCase()] ?? 100) + Number(match[2]) : 100;
};

export function ClassCards(classes, selected, onSelect) {
    if (!classes.length) return Notice('No classes are available.');
    return el('div', { class: 'class-grid', 'aria-label': 'Official classes' }, [...classes].sort((a, b) => classRank(a.name) - classRank(b.name)).map(item =>
        el('article', { class: `card class-card${selected === item.id ? ' selected' : ''}` },
            svgEl('svg', { 'aria-hidden': 'true', width: 24, height: 24, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': 1.5 }, svgEl('path', { d: 'm2 9 10-5 10 5-10 5L2 9Z' }), svgEl('path', { d: 'M6 11v6c4 3 8 3 12 0v-6M22 9v7' })),
            el('h2', null, item.name),
            el('p', null, `${item.student_count} active students`),
            el('button', { class: 'secondary', type: 'button', 'aria-pressed': String(selected === item.id), onClick: () => onSelect(item) }, 'View students', el('span', { class: 'sr-only' }, ` in ${item.name}`), el('span', { 'aria-hidden': 'true' }, ' →')))));
}

function Roster(item) {
    let view = null;
    const resource = createResource(`/classes/${item.id}/students`, () => view.update());
    view = region(() => [
        el('h2', null, `${item.name} · active students`),
        ResourceState(resource),
        resource.data ? Table({ label: 'Class students', headers: ['Student', 'Reg Number', 'Gender', 'Status', 'Published results'], rows: resource.data.students.map(s => [s.full_name, s.reg_number, s.gender || '—', s.status, s.has_published_results ? 'Available' : 'Not yet']) }) : null,
    ], 'section', { class: 'card' });
    return view.node;
}

export function mountClasses(container) {
    let chosen = null, roster = null;
    const resource = createResource('/classes', () => view.update());
    const view = region(() => [
        el('p', null, 'Official school classes. Select a class to view its active roster.'),
        ResourceState(resource),
        resource.data ? ClassCards(resource.data, chosen?.id, item => { chosen = item; roster = Roster(item); view.update(); }) : null,
        chosen ? frag(el('div', { class: 'actions' }, el('button', { class: 'secondary', type: 'button', onClick: () => { chosen = null; roster = null; view.update(); } }, 'Back to all classes')), roster) : null,
    ], 'div', { class: 'stack' });
    show(container, view.node);
}

/** Keep stale bookmarks safe without restoring retired document verification. */
export function mountPendingRegistrations(container) {
    show(container, Notice('Student self-registration review is retired. No student passport or document upload is required. Add student records and link parent accounts from People.'));
}

export function mountFees(container) {
    let busy = false, message = '', error = '', deleting = null;
    const noticeSlot = place();
    const paintNotices = () => show(noticeSlot, message ? Notice(message) : null, error && !deleting ? ErrorNotice(error) : null);
    const classSelect = el('select', { required: true, name: 'class_id' }, el('option', { value: '' }, 'Select class'));
    const sessionSelect = el('select', { required: true, onChange: () => { termSelect.value = ''; paintTerms(); } }, el('option', { value: '' }, 'Select session'));
    const termSelect = el('select', { required: true, disabled: true }, el('option', { value: '' }, 'Select term'));
    const submitButton = el('button', { type: 'submit' }, 'Create Fee');
    const fieldset = el('fieldset', null, el('legend', { class: 'sr-only' }, 'New fee'),
        el('div', { class: 'form-grid' },
            Field('Class *', classSelect), Field('Academic session *', sessionSelect), Field('Term *', termSelect),
            Field('Fee type *', el('input', { name: 'fee_type', required: true, value: 'School Fees' })),
            Field('Amount (NGN) *', el('input', { type: 'number', name: 'amount', required: true, min: '0.01', step: '0.01' }))),
        submitButton);
    const form = el('form', { onSubmit: create }, fieldset);
    const formState = place();
    const feeList = place();
    const classes = createResource('/classes', paintForm);
    const sessions = createResource('/academic/sessions', paintForm);
    const fees = createResource('/fees', paintFees);

    function paintTerms() {
        const selected = sessions.data?.find(s => String(s.id) === sessionSelect.value);
        termSelect.replaceChildren(el('option', { value: '' }, 'Select term'), ...(selected?.terms || []).map(t => el('option', { value: t.id }, t.name)));
        termSelect.disabled = !sessionSelect.value;
    }
    function paintForm() {
        show(formState, ResourceState(classes), ResourceState(sessions));
        const chosenClass = classSelect.value, chosenSession = sessionSelect.value;
        classSelect.replaceChildren(el('option', { value: '' }, 'Select class'), ...(classes.data || []).map(c => el('option', { value: c.id }, c.name)));
        sessionSelect.replaceChildren(el('option', { value: '' }, 'Select session'), ...(sessions.data || []).map(s => el('option', { value: s.id }, s.name)));
        classSelect.value = chosenClass;
        sessionSelect.value = chosenSession;
        paintTerms();
        fieldset.disabled = busy || classes.loading || sessions.loading || !!classes.error || !!sessions.error;
    }
    function paintFees() {
        show(feeList, ResourceState(fees), fees.data ? Table({
            label: 'Fee structures', headers: ['Class', 'Session', 'Term', 'Fee type', 'Amount (NGN)', 'Action'],
            rows: fees.data.map(f => [f.class_name, f.session_name, f.term_name, f.fee_type, f.amount.toLocaleString('en-NG', { minimumFractionDigits: 2 }),
                el('button', { class: 'secondary', type: 'button', disabled: busy, onClick: () => confirmDelete(f) }, 'Delete')]),
        }) : null);
    }
    async function create(event) {
        event.preventDefault();
        if (busy) return;
        const data = new FormData(form);
        busy = true;
        error = '';
        message = '';
        submitButton.textContent = 'Saving…';
        fieldset.disabled = true;
        paintNotices();
        try {
            await request('/fees', 'POST', { class_id: Number(data.get('class_id')), session_id: Number(sessionSelect.value), term_id: Number(termSelect.value), fee_type: data.get('fee_type'), amount: Number(data.get('amount')) });
            message = 'Fee structure created.';
            form.reset();
            sessionSelect.value = '';
            paintTerms();
            fees.reload();
        } catch (err) {
            error = err.message;
        }
        busy = false;
        submitButton.textContent = 'Create Fee';
        paintForm();
        paintNotices();
    }
    function confirmDelete(fee) {
        deleting = fee;
        error = '';
        paintNotices();
        const slot = place();
        const confirm = el('button', { type: 'button', onClick: remove }, 'Delete fee');
        const cancel = el('button', { type: 'button', class: 'secondary', onClick: dismiss }, 'Cancel');
        function dismiss() { if (!busy) { modal.close(); deleting = null; } }
        async function remove() {
            if (busy) return;
            busy = true;
            confirm.disabled = cancel.disabled = true;
            confirm.textContent = 'Deleting…';
            show(slot);
            try {
                await request(`/fees/${fee.id}`, 'DELETE');
                busy = false;
                modal.close();
                deleting = null;
                message = 'Fee definition removed. Existing payment records are preserved.';
                paintNotices();
                fees.reload();
            } catch (err) {
                busy = false;
                confirm.disabled = cancel.disabled = false;
                confirm.textContent = 'Delete fee';
                show(slot, ErrorNotice(err.message));
            }
        }
        const modal = Modal({ title: 'Delete this fee definition?', onClose: dismiss, children: [
            el('p', null, `${fee.class_name} · ${fee.session_name} · ${fee.term_name} · ${fee.fee_type}`),
            el('p', null, 'This removes the fee definition. It does not delete or refund existing payment records.'),
            slot, el('div', { class: 'actions' }, confirm, cancel)] });
    }
    show(container, el('div', { class: 'stack' },
        el('p', null, 'Configure fees by class, academic session, term and type. Only approved successful payments settle a balance.'),
        noticeSlot,
        el('section', { class: 'card' }, el('h2', null, 'Add fee structure'), formState, form),
        el('section', { class: 'card' }, el('h2', null, 'Configured fees'), feeList)));
    paintForm();
    paintFees();
}

export function mountAcademicSessions(container) {
    let busy = false, message = '', error = '', confirming = null;
    const noticeSlot = place();
    const paintNotices = () => show(noticeSlot, message ? Notice(message) : null, error && !confirming ? ErrorNotice(error) : null);
    const list = place();
    const resource = createResource('/academic/sessions', paintList);

    async function mutate(path, method, body) {
        if (busy) return false;
        busy = true;
        error = '';
        message = '';
        paintNotices();
        paintList();
        let ok = false;
        try {
            const result = await request(path, method, body);
            message = result.message || 'Academic configuration updated.';
            ok = true;
            resource.reload();
        } catch (err) {
            error = err.message;
        }
        busy = false;
        paintNotices();
        paintList();
        return ok;
    }
    function ask(title, description, path, body) {
        error = '';
        confirming = true;
        paintNotices();
        const slot = place();
        const yes = el('button', { type: 'button', onClick: async () => {
            yes.disabled = no.disabled = true;
            yes.textContent = 'Saving…';
            show(slot);
            const ok = await mutate(path, 'PUT', body);
            if (ok) { confirming = null; modal.close(); return; }
            yes.disabled = no.disabled = false;
            yes.textContent = 'Confirm';
            show(slot, ErrorNotice(error));
        } }, 'Confirm');
        const no = el('button', { type: 'button', class: 'secondary', onClick: dismiss }, 'Cancel');
        function dismiss() { if (!busy) { confirming = null; modal.close(); } }
        const modal = Modal({ title, onClose: dismiss, children: [el('p', null, description), slot, el('div', { class: 'actions' }, yes, no)] });
    }
    const createForm = el('form', { onSubmit: event => { event.preventDefault(); void mutate('/academic/sessions', 'POST', { name: new FormData(createForm).get('name') }); } },
        el('fieldset', null, Field('Session name *', el('input', { name: 'name', required: true, placeholder: '2026/2027' })), el('button', { type: 'submit' }, 'Create Session')));

    function sessionCard(s) {
        const termForm = el('form', { onSubmit: event => { event.preventDefault(); void mutate(`/academic/sessions/${s.id}/terms`, 'POST', { name: new FormData(termForm).get('term_name') }); } },
            el('fieldset', { disabled: busy }, Field(`New term in ${s.name}`, el('select', { name: 'term_name', required: true, value: '' }, el('option', { value: '' }, 'Select term'), ['First Term', 'Second Term', 'Third Term'].map(name => el('option', null, name)))), el('button', { class: 'secondary', type: 'submit' }, 'Add Term')));
        return el('section', { class: 'card' },
            el('h2', null, `${s.name} `, el('span', { class: 'badge' }, s.status)),
            el('div', { class: 'actions' },
                el('button', { class: 'secondary', type: 'button', disabled: busy || s.status === 'active', onClick: () => ask('Activate this session?', `Make ${s.name} the current session. The previous active session will be deactivated.`, `/academic/sessions/${s.id}/activate`) }, 'Activate session'),
                el('button', { class: 'secondary', type: 'button', disabled: busy || s.status !== 'active', onClick: () => ask('Close this session?', `Close ${s.name}. Public applications and current academic workflows may become unavailable.`, `/academic/sessions/${s.id}/close`) }, 'Close session'),
                el('button', { type: 'button', disabled: busy || s.status !== 'active' || (!s.registration_open && !s.classes_available), onClick: () => ask(s.registration_open ? 'Close registration?' : 'Open registration?', `Change public application availability for ${s.name}. This is separate from the academic session status.`, `/academic/sessions/${s.id}/registration`, { open: !s.registration_open }) }, s.registration_open ? 'Close registration' : 'Open registration')),
            !s.classes_available ? el('p', null, 'Classes are unavailable. Registration cannot open until the school’s classes are configured.') : null,
            el('h3', null, 'Terms'),
            Table({ label: `Terms for ${s.name}`, headers: ['Term', 'Status', 'Action'], rows: (s.terms || []).map(t => [t.name, t.status, el('button', { class: 'secondary', type: 'button', disabled: busy || t.status === 'active', onClick: () => ask('Activate this term?', `Make ${t.name} active for ${s.name}. Other active terms in this session will close.`, `/academic/terms/${t.id}/activate`) }, 'Activate term')]) }),
            termForm);
    }
    function paintList() {
        createForm.querySelector('fieldset').disabled = busy;
        show(list, ResourceState(resource), (resource.data || []).map(sessionCard), !resource.loading && !resource.error && !resource.data?.length ? Notice('No academic sessions have been configured.') : null);
    }
    show(container, el('div', { class: 'stack' }, noticeSlot, el('section', { class: 'card' }, el('h2', null, 'Create academic session'), createForm), list));
    paintList();
}
