/** Classes, pending registrations, fee structures and academic sessions. */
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

const box = { margin: '16px 0', padding: '16px', background: '#f8fafc', borderRadius: '12px', border: '1px solid #d2dced' };
const boxHeading = { margin: '0 0 10px 0', fontSize: '0.92rem', color: 'var(--navy)', textTransform: 'uppercase' };
const warnBox = { background: '#fffbeb', border: '1px solid #fde68a', borderRadius: '6px' };

function decisionDialog(student, action, { onDone, onCancelled }) {
    const approving = action === 'approve';
    const state = { photo: false, uniform: false, result: false, exception: false, busy: false };
    const slot = place();
    const missing = () => approving && (!state.photo || (student.UniformExceptionReason && !state.uniform) || (student.AcademicResultPath && !state.result) || (student.AcademicExceptionReason && !state.exception));
    const confirmButton = el('button', { type: 'button', onClick: decide }, approving ? 'Approve and email activation link' : 'Reject application');
    const cancelButton = el('button', { class: 'secondary', type: 'button', onClick: () => { if (!state.busy) { modal.close(); onCancelled(); } } }, 'Cancel');
    const paintButton = () => { confirmButton.disabled = state.busy || !!missing(); };
    const checkbox = (key, label, style) => el('label', { class: 'check', style: { fontWeight: 600, display: 'flex', gap: '6px', ...style } },
        el('input', { type: 'checkbox', onChange: e => { state[key] = e.target.checked; paintButton(); } }), el('span', null, label));

    async function decide() {
        if (state.busy) return;
        if (approving) {
            const problem = !state.photo ? 'Please verify the student passport photograph checklist before approving.'
                : student.UniformExceptionReason && !state.uniform ? 'Please review and explicitly approve the uniform exception before approving admission.'
                    : student.AcademicResultPath && !state.result ? 'Please review and verify the uploaded academic result before approving admission.'
                        : student.AcademicExceptionReason && !state.exception ? 'Please review and explicitly approve the academic result exception before approving admission.' : '';
            if (problem) { show(slot, ErrorNotice(problem)); return; }
        }
        state.busy = true;
        confirmButton.textContent = 'Processing…';
        cancelButton.disabled = true;
        paintButton();
        show(slot);
        try {
            const result = await request(`/registration/${student.ID}/${action}`, 'POST');
            modal.close();
            onDone(result);
        } catch (error) {
            show(slot, ErrorNotice(error.message));
            state.busy = false;
            confirmButton.textContent = approving ? 'Approve and email activation link' : 'Reject application';
            cancelButton.disabled = false;
            paintButton();
        }
    }
    const guardianContact = `${student.GuardianEmail || 'No email'}${student.GuardianPhone ? ` · ${student.GuardianPhone}` : ''}`;
    const modal = Modal({
        title: approving ? 'Approve this application?' : 'Reject this application?',
        onClose: () => { if (!state.busy) { modal.close(); onCancelled(); } },
        children: [
            el('p', null, el('strong', null, student.FullName), ` · ${student.RegNumber}`),
            student.GuardianName ? el('p', null, el('strong', null, 'Parent / Guardian:'), ` ${student.GuardianName} (${guardianContact})`) : null,
            approving ? el('div', { class: 'admin-photo-verification', style: box },
                el('h4', { style: boxHeading }, 'PASSPORT PHOTOGRAPH VERIFICATION'),
                el('div', { style: { display: 'flex', gap: '16px', alignItems: 'flex-start', flexWrap: 'wrap' } },
                    el('div', { class: 'passport-preview', style: { width: '130px', height: '130px', margin: '0', flexShrink: '0' } }, el('img', { src: student.AvatarPath || '/static/assets/img/default-avatar.svg', alt: student.FullName })),
                    el('div', { style: { flex: '1', minWidth: '200px', fontSize: '0.84rem' } },
                        el('p', { style: { margin: '0 0 6px 0', fontWeight: 600, color: 'var(--navy)' } }, 'Admin Verification Checklist:'),
                        el('ul', { style: { margin: '0', paddingLeft: '16px', lineHeight: 1.5, color: '#334155' } }, el('li', null, 'Plain white background confirmed'), el('li', null, 'Official school uniform visible (or approved exception)'), el('li', null, 'Face fully visible, front-facing, and clear')),
                        student.UniformExceptionReason
                            ? el('div', { style: { marginTop: '10px', padding: '8px 10px', ...warnBox } },
                                el('div', { style: { fontWeight: 600, color: '#92400e', fontSize: '0.8rem' } }, '⚠️ Uniform Exception Requested (Pending Review)'),
                                el('div', { style: { color: '#78350f', fontSize: '0.8rem', marginTop: '2px' } }, `Reason: ${student.UniformExceptionReason}`),
                                checkbox('uniform', 'Approve school uniform exception', { marginTop: '6px', fontSize: '0.8rem' }))
                            : el('div', { style: { marginTop: '8px', fontSize: '0.78rem', color: '#047857' } }, '✓ Confirmed compliant with school uniform requirements'),
                        checkbox('photo', 'I verify that the passport photograph satisfies school criteria.', { marginTop: '10px', fontSize: '0.82rem' })))) : null,
            approving ? el('div', { class: 'admin-academic-verification', style: box },
                el('h4', { style: boxHeading }, 'PREVIOUS ACADEMIC RESULT VERIFICATION'),
                student.AcademicResultPath
                    ? el('div', { style: { fontSize: '0.84rem' } },
                        el('p', { style: { margin: '0 0 6px 0', color: '#334155' } }, 'Academic document uploaded: ', el('a', { href: student.DocumentURL, target: '_blank', rel: 'noopener noreferrer', style: { fontWeight: 600, color: 'var(--navy)', textDecoration: 'underline' } }, 'View Document')),
                        checkbox('result', 'I verify that the academic result satisfies admission criteria.', { marginTop: '8px', fontSize: '0.82rem' }))
                    : student.AcademicExceptionReason
                        ? el('div', { style: { fontSize: '0.84rem', padding: '8px 10px', ...warnBox } },
                            el('div', { style: { fontWeight: 600, color: '#92400e', fontSize: '0.8rem' } }, '⚠️ Academic Result Exception Requested (Pending Review)'),
                            el('div', { style: { color: '#78350f', fontSize: '0.8rem', marginTop: '2px' } }, `Reason: ${student.AcademicExceptionReason}`),
                            checkbox('exception', 'Approve academic result exception', { marginTop: '6px', fontSize: '0.8rem' }))
                        : el('div', { style: { fontSize: '0.82rem', color: '#b91c1c', fontWeight: 600 } }, '⚠️ No academic result is on file and no exception was requested. Applications made before document storage was fixed may have lost theirs: contact the applicant before approving.')) : null,
            el('p', null, approving
                ? `This admits the student, emails an activation link to ${student.Email}, and queues a notice to guardian ${student.GuardianName || ''} (${student.GuardianEmail || ''}). If the email cannot be delivered the student stays admitted but cannot sign in until it is, and it appears under "Activation links not yet delivered" for you to resend.`
                : 'This permanently removes the pending application. The applicant must register again. This does not remove an admitted student.'),
            slot,
            el('div', { class: 'actions' }, confirmButton, cancelButton),
        ],
    });
    paintButton();
}

export function mountPendingRegistrations(container) {
    let search = '', message = '', deliveryFailed = false, resending = 0, deciding = false;
    const messageSlot = place();
    const paintMessage = () => show(messageSlot, message ? Notice(message, { error: deliveryFailed }) : null);
    const resource = createResource('/registration/pending', () => paint());
    const undelivered = createResource('/registration/undelivered', () => paint());

    async function resend(studentID) {
        resending = studentID;
        message = '';
        deliveryFailed = false;
        paintMessage();
        paint();
        try {
            message = (await request(`/registration/${studentID}/resend-credentials`, 'POST')).message;
        } catch (error) {
            message = error.message;
            deliveryFailed = true;
        }
        resending = 0;
        paintMessage();
        undelivered.reload();
    }
    function decide(student, action) {
        deciding = true;
        paint();
        decisionDialog(student, action, {
            onCancelled: () => { deciding = false; paint(); },
            onDone: result => {
                deciding = false;
                message = result.message || 'Application updated.';
                deliveryFailed = result.notification_status === 'failed';
                paintMessage();
                resource.reload();
                undelivered.reload();
            },
        });
    }
    const undeliveredHost = place();
    const stateHost = place();
    const tableHost = place();
    const refresh = el('button', { class: 'secondary', type: 'button', onClick: () => resource.reload() }, 'Refresh');
    const matches = s => `${s.FullName} ${s.RegNumber} ${s.Email} ${s.GuardianName || ''} ${s.GuardianEmail || ''}`.toLowerCase().includes(search.toLowerCase());

    function paintTable() {
        show(tableHost, resource.data ? Table({
            label: 'Pending registrations', headers: ['Applicant', 'Reg Number', 'Email / Phone', 'Parent / Guardian', 'Class / Session', 'Submitted', 'Actions'],
            rows: resource.data.filter(matches).map(s => [
                s.FullName, s.RegNumber,
                frag(s.Email, el('br'), s.PhoneNumber || 'No phone provided'),
                frag(s.GuardianName || '—', el('br'), el('small', null, `${s.GuardianEmail || 'No email'}${s.GuardianPhone ? ` · ${s.GuardianPhone}` : ''}`)),
                `${s.Class} · ${s.Session}`,
                new Date(s.SubmittedAt).toLocaleDateString(),
                el('div', { class: 'actions' }, el('button', { type: 'button', onClick: () => decide(s, 'approve') }, 'Approve'), el('button', { class: 'secondary', type: 'button', onClick: () => decide(s, 'reject') }, 'Reject')),
            ]),
        }) : null);
    }
    function paint() {
        refresh.disabled = resource.loading || deciding;
        show(stateHost, ResourceState(resource));
        paintTable();
        show(undeliveredHost, undelivered.data?.length ? el('section', { class: 'card' },
            el('h2', null, 'Activation links not yet delivered'),
            el('p', null, 'These students are admitted but cannot sign in until the email reaches them. Delivery is retried automatically; you can also retry now. Each retry replaces the earlier link.'),
            Table({
                label: 'Undelivered activation links', headers: ['Student', 'Reg Number', 'Email', 'Attempts', 'Last problem', 'Action'],
                rows: undelivered.data.map(n => [n.full_name, n.reg_number, n.email, n.attempts, n.last_error || 'Waiting for first attempt',
                    el('button', { class: 'secondary', type: 'button', style: { whiteSpace: 'nowrap' }, disabled: resending !== 0, onClick: () => resend(n.student_id) }, resending === n.student_id ? 'Sending…' : 'Resend')]),
            })) : null);
    }
    show(container, el('div', { class: 'stack' },
        el('p', null, 'Review applications submitted through the public registration form.'),
        messageSlot, undeliveredHost,
        el('section', { class: 'card' },
            el('div', { class: 'actions' }, refresh),
            Field('Find an application', el('input', { type: 'search', placeholder: 'Name, registration number, student email, or guardian details', onInput: e => { search = e.target.value; paintTable(); } })),
            stateHost, tableHost)));
    paint();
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
