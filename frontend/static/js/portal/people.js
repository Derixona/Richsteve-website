import { openStudentParentLink } from './student-parent-link.js';
import { openStudentRecordImport, openParentIdentityAction } from './family-office.js';
/** Teacher onboarding, the student/teacher/parent directories and their detail dialogs. */
import { el, frag, region, show, asset, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { createResource, ErrorNotice, Field, humanDate, Modal, Notice, ResourceState, Table } from '../core/ui.js';

export function avatarURL(path) {
    if (!path) return asset('default-avatar.svg');
    if (path.startsWith('http://') || path.startsWith('https://') || path.startsWith('/')) return path;
    return asset(path);
}

/** Quotes a CSV cell and neutralizes spreadsheet formulas in user-supplied text. */
export function csvCell(value) {
    const text = String(value ?? '');
    return '"' + (/^[=+@\-\t\r\n]/.test(text) ? "'" : '') + text.replaceAll('"', '""') + '"';
}

function GuardianAccountAction() {
    return el('p', null, 'Parents register their own accounts. Use Link parent in the student register to verify and manage the relationship.');
}

export function mountAccountRegistration(container, page) {
    const slot = place();
    const button = el('button', { type: 'submit' }, 'Register Teacher');
    const roleSelect = el('select', { name: 'employee_role', value: 'Subject Teacher', onChange: () => paintClassField() }, el('option', null, 'Class Teacher'), el('option', null, 'Subject Teacher'));
    const classSelect = el('select', { name: 'class_id' }, el('option', { value: '' }, 'Select class'));
    const classState = place();
    const classField = Field('Class to lead (Class Teacher only)', classSelect, 'The class this teacher will lead. Class Teacher privileges start once a class is chosen.');
    classField.hidden = true;
    function paintClassField() { classField.hidden = roleSelect.value !== 'Class Teacher'; }
    const classes = createResource('/classes', () => {
        show(classState, ResourceState(classes));
        const chosen = classSelect.value;
        classSelect.replaceChildren(el('option', { value: '' }, 'Select class'), ...(classes.data || []).map(c => el('option', { value: c.id }, c.name)));
        classSelect.value = chosen;
    });
    const fieldset = el('fieldset', null, el('legend', { class: 'sr-only' }, 'Teacher onboarding registration'),
        Field('Full name *', el('input', { name: 'full_name', required: true, autocomplete: 'off', placeholder: 'e.g. David Okon' })),
        Field('Email address *', el('input', { name: 'email', type: 'email', required: true, autocomplete: 'off', placeholder: 'teacher@rccu.ng' })),
        Field('Phone number *', el('input', { name: 'phone_number', type: 'tel', required: true, placeholder: '08012345678' })),
        Field('Employee role', roleSelect),
        classField, classState,
        button);
    let busy = false;
    const form = el('form', { onSubmit: async event => {
        event.preventDefault();
        if (busy) return;
        const data = new FormData(form);
        const payload = {
            full_name: String(data.get('full_name') || '').trim(),
            email: String(data.get('email') || '').trim(),
            phone_number: String(data.get('phone_number') || '').trim(),
            employee_role: String(data.get('employee_role') || 'Subject Teacher').trim(),
            class_id: String(data.get('employee_role') || '') === 'Class Teacher' ? Number(data.get('class_id') || 0) : 0,
        };
        if (payload.employee_role === 'Class Teacher' && !payload.class_id) {
            show(slot, ErrorNotice('Choose the class this teacher will lead as Class Teacher.'));
            return;
        }
        busy = true;
        fieldset.disabled = true;
        button.textContent = 'Saving…';
        show(slot);
        try {
            const result = await request('/teacher/register', 'POST', payload);
            show(slot, Notice(result.message));
            form.reset(); paintClassField();
        } catch (error) {
            show(slot, ErrorNotice(error.message));
        }
        busy = false;
        fieldset.disabled = false;
        button.textContent = 'Register Teacher';
    } }, fieldset);
    show(container, el('div', { class: 'split' },
        el('section', { class: 'card' }, el('h2', null, 'Teacher onboarding'), slot, form),
        el('aside', { class: 'notice' },
            el('h2', null, 'Account guidance'),
            el('p', null, 'Teachers are onboarded by the school administrator.'),
            el('p', null, 'Admin and adminStaff add or import student records from the Students directory.'),
            el('p', null, 'Parents register and sign in without approval. Only the school office manages verified child relationships from the Parents directory.'),
            el('p', null, 'No password is chosen or sent. Each new teacher receives a single-use activation link at their own email address, and chooses their own password. Subject assignments are managed from the Teachers page after registration.'),
            el('a', { href: '/admin/teachers' }, 'Manage teacher assignments →'))));
}

/** A student's full record in a dialog. Also used by the archive. */
export function openStudentHistory({ id, fallback, onClose, onDepart, onRemove, canManage = true }) {
    let modal = null;
    let guardianAction = null;
    let view = null;
    const resource = createResource(`/promotion/history?student_id=${id}`, () => view.update());
    const close = () => { resource.cancel(); modal.close(); onClose?.(); };
    view = region(() => {
        const d = resource.data;
        const student = d?.student || fallback;
        const guardianEmail = d?.student.guardian_email;
        if (guardianEmail && student?.reg_number && !guardianAction) {
            guardianAction = GuardianAccountAction({ fullName: d.student.guardian_name || '', email: guardianEmail, phone: d.student.guardian_phone || '', regNumber: student.reg_number });
        }
        return [ResourceState(resource), student ? el('div', { class: 'student-detail-profile' },
            el('div', { class: 'student-history-profile-header' },
                el('div', { class: 'student-modal-info' },
                    el('h3', null, student.full_name),
                    el('p', null, el('strong', null, 'Registration Number:'), ` ${student.reg_number || '—'}`),
                    el('p', null, el('strong', null, 'Class & Session:'), ` ${student.class || '—'} ${student.session ? `· ${student.session}` : ''}`),
                    el('p', null, el('strong', null, 'Status:'), ' ', el('span', { class: `student-status-badge status-${(student.status || 'active').toLowerCase()}` }, d?.student.status_label || student.status || 'Active')),
                    d?.student.registered_at ? el('p', null, el('strong', null, 'Registered:'), ` ${d.student.registered_at}`) : null,
                    el('p', null, el('strong', null, 'Contact:'), ` ${[student.email, student.phone_number].filter(Boolean).join(' · ') || 'Not provided'}`))),
            d?.student.departed_at ? Notice([el('strong', null, 'Departure:'), ` ${humanDate(d.student.departed_at)} · ${d.student.departure_reason}`, el('p', null, d.student.departure_notes)]) : null,
            d?.student.graduated_at ? Notice([el('strong', null, 'Graduated:'), ` ${humanDate(d.student.graduated_at)} · ${d.student.graduation_session}`]) : null,
            el('div', { class: 'student-guardian-box' },
                el('h3', null, 'Parent & Guardian Information'),
                el('div', { class: 'student-guardian-grid' },
                    [['Guardian Name', d?.student.guardian_name || 'Not provided'], ['Relationship', d?.student.guardian_relationship || 'Parent/Guardian'], ['Guardian Phone', d?.student.guardian_phone || 'Not provided'], ['Guardian Email', d?.student.guardian_email || 'Not provided']]
                        .map(([label, value]) => el('div', { class: 'student-guardian-item' }, el('span', null, label), el('strong', null, value)))),
                d?.parents?.length ? el('div', { style: { marginTop: '16px' } }, el('h4', null, 'Linked Parent Accounts'), Table({ label: 'Linked parents', headers: ['Name', 'Email', 'Phone'], rows: d.parents.map(p => [p.full_name, p.email, p.phone_number || '—']) })) : null,
                guardianAction),
            d?.history?.length ? frag(el('h3', null, 'Academic History'), Table({ label: 'Academic history', headers: ['Previous class', 'New class', 'Session', 'Date', 'Status'], rows: d.history.map(h => [h.previous_class, h.new_class, h.session, h.promoted_at, h.status]) })) : null,
            canManage && (onDepart || onRemove) ? el('div', { class: 'student-modal-admin-actions' },
                onDepart ? el('button', { type: 'button', class: 'button secondary', onClick: () => { modal.close(); onDepart(); } }, 'Record Departure') : null,
                onRemove ? el('button', { type: 'button', class: 'button secondary remove-btn', onClick: () => { modal.close(); onRemove(); } }, 'Remove Student') : null) : null) : null];
    }, null);
    modal = Modal({ title: fallback?.full_name || 'Student record', onClose: close, children: [view.node] });
}

function openDeparture(student, onSaved) {
    let busy = false;
    const slot = place();
    const select = el('select', { name: 'reason', required: true }, el('option', { value: '' }, 'Choose reason'));
    const button = el('button', { type: 'submit' }, 'Confirm departure');
    const fieldset = el('fieldset', { disabled: true },
        Field('Reason *', select),
        Field('Departure date', el('input', { name: 'departed_at', type: 'date' }), 'Leave blank to use today.'),
        Field('Notes', el('textarea', { name: 'notes', rows: 4 })),
        button);
    const stateHost = place();
    const reasons = createResource('/promotion/departure-reasons', () => {
        show(stateHost, ResourceState(reasons));
        if (reasons.data) select.replaceChildren(el('option', { value: '' }, 'Choose reason'), ...reasons.data.map(r => el('option', { value: r.value }, r.label)));
        fieldset.disabled = busy || reasons.loading || !!reasons.error;
    });
    const form = el('form', { onSubmit: async event => {
        event.preventDefault();
        if (busy) return;
        const data = new FormData(form);
        busy = true;
        fieldset.disabled = true;
        button.textContent = 'Saving…';
        show(slot);
        try {
            await request('/promotion/departure', 'POST', { student_id: student.id, reason: data.get('reason'), notes: data.get('notes'), departed_at: data.get('departed_at') });
            busy = false;
            modal.close();
            onSaved();
        } catch (error) {
            busy = false;
            fieldset.disabled = false;
            button.textContent = 'Confirm departure';
            show(slot, ErrorNotice(error.message));
        }
    } }, fieldset);
    const modal = Modal({ title: 'Record student departure', onClose: () => { if (!busy) modal.close(); }, children: [
        el('p', null, `${student.full_name} · ${student.reg_number}`),
        el('p', null, 'This archives the student while preserving academic and payment history. It does not record graduation.'),
        stateHost, slot, form] });
}

function ParentChildren(parent) {
    let busy = false;
    const slot = place();
    const childHost = place();
    const studentState = place();
    const select = el('select', { name: 'student', required: true }, el('option', { value: '' }, 'Select student'));
    const button = el('button', { type: 'submit' }, 'Link child');
    const fieldset = el('fieldset', null, Field('Add an existing child', select), button);
    const children = createResource(`/parent/${parent.id}/children`, paint);
    const students = createResource('/student/all', paint);
    function paint() {
        show(childHost, ResourceState(children), children.data ? Table({
            label: 'Linked children', headers: ['Student', 'Reg Number', 'Class', 'Session', 'Relationship'],
            rows: children.data.map(c => [c.full_name, c.reg_number, c.class, c.session, c.verification_status === 'verified' ? 'Verified'
                : el('button', { class: 'secondary', type: 'button', disabled: busy, onClick: () => run('/parent/verify-link', { parent_id: parent.id, student_id: c.id }, null) }, 'Verify (parent cannot see this child yet)')]),
        }) : null);
        show(studentState, ResourceState(students));
        const chosen = select.value;
        select.replaceChildren(el('option', { value: '' }, 'Select student'), ...(students.data || []).filter(s => !children.data?.some(c => c.id === s.id)).map(s => el('option', { value: s.id }, `${s.full_name} · ${s.reg_number}`)));
        select.value = chosen;
        fieldset.disabled = busy || students.loading;
    }
    async function run(path, body, fallbackMessage) {
        busy = true;
        button.textContent = path.endsWith('link-child') ? 'Linking…' : 'Link child';
        show(slot);
        paint();
        try {
            const result = await request(path, 'POST', body);
            show(slot, Notice(result.message || fallbackMessage));
            children.reload();
        } catch (error) {
            show(slot, ErrorNotice(error.message));
        }
        busy = false;
        button.textContent = 'Link child';
        paint();
    }
    const form = el('form', { onSubmit: event => {
        event.preventDefault();
        if (!busy) run('/parent/link-child', { parent_id: parent.id, student_id: Number(new FormData(form).get('student')) }, 'Child linked.');
    } }, fieldset);
    paint();
    return frag(el('h3', null, 'Linked children'), childHost, studentState, slot, form);
}

function AssignmentSubject(classID, teacherID, onSaved) {
    let busy = false;
    const stateHost = place();
    const slot = place();
    const select = el('select', { name: 'subject', required: true }, el('option', { value: '' }, 'Select subject'));
    const button = el('button', { type: 'submit' }, 'Add assignment');
    const fieldset = el('fieldset', { disabled: true }, Field('Subject', select), button);
    const empty = el('p', { hidden: true }, 'This class has no subjects on its timetable.');
    const resource = createResource(`/result/subjects-for-class?class_id=${classID}`, paint);
    function paint() {
        show(stateHost, ResourceState(resource));
        select.replaceChildren(el('option', { value: '' }, 'Select subject'), ...(resource.data || []).map(s => el('option', { value: s.id }, s.name)));
        fieldset.disabled = busy || resource.loading || !resource.data?.length;
        empty.hidden = resource.loading || !!resource.error || !!resource.data?.length;
    }
    const form = el('form', { onSubmit: async event => {
        event.preventDefault();
        if (busy) return;
        const data = new FormData(form);
        busy = true;
        fieldset.disabled = true;
        button.textContent = 'Adding…';
        show(slot);
        try {
            await request(`/teacher/${teacherID}/assignments`, 'POST', { class_id: classID, subject_id: Number(data.get('subject')) });
            onSaved();
        } catch (error) {
            show(slot, ErrorNotice(error.message));
        }
        busy = false;
        button.textContent = 'Add assignment';
        fieldset.disabled = false;
    } }, fieldset, empty);
    paint();
    return frag(stateHost, slot, form);
}

function Assignments(teacher) {
    let busy = false, removing = null;
    const slot = place();
    const listHost = place();
    const classState = place();
    const subjectHost = place();
    const classSelect = el('select', { onChange: () => {
        show(subjectHost, classSelect.value ? AssignmentSubject(Number(classSelect.value), teacher.id, () => resource.reload()) : null);
    } }, el('option', { value: '' }, 'Select class'));
    const resource = createResource(`/teacher/${teacher.id}/assignments`, paint);
    const classes = createResource('/classes', () => {
        show(classState, ResourceState(classes));
        const chosen = classSelect.value;
        classSelect.replaceChildren(el('option', { value: '' }, 'Select class'), ...(classes.data || []).map(c => el('option', { value: c.id }, c.name)));
        classSelect.value = chosen;
    });
    async function remove() {
        if (!removing || busy) return;
        busy = true;
        show(slot);
        paint();
        try {
            await request(`/teacher/assignments/${removing.id}`, 'DELETE');
            removing = null;
            resource.reload();
        } catch (error) {
            show(slot, ErrorNotice(error.message));
        }
        busy = false;
        paint();
    }
    function paint() {
        show(listHost, ResourceState(resource), resource.data ? Table({
            label: 'Teaching assignments', headers: ['Class', 'Subject', 'Action'],
            rows: resource.data.assignments.map(a => [a.class_name, a.subject_name, el('button', { class: 'secondary', type: 'button', disabled: busy, onClick: () => { removing = a; paint(); } }, 'Remove')]),
        }) : null, removing ? el('div', { class: 'notice' },
            el('p', null, `Remove access to ${removing.class_name} · ${removing.subject_name}?`),
            el('div', { class: 'actions' }, el('button', { type: 'button', disabled: busy, onClick: remove }, 'Confirm removal'), el('button', { type: 'button', class: 'secondary', disabled: busy, onClick: () => { removing = null; paint(); } }, 'Cancel'))) : null);
    }
    paint();
    return frag(el('h3', null, 'Teaching assignments'), el('p', null, 'Subject teaching assignments authorize score entry only. Choose where the subject is taught; this does not make the teacher the class leader. Class leadership is managed separately under Change employee role.'), slot, listHost, classState, Field('Class where the subject is taught', classSelect), subjectHost);
}

function RoleChange(teacher, onSaved) {
    const slot = place();
    const classState = place();
    const roleSelect = el('select', { name: 'employee_role', value: teacher.employee_role || 'Subject Teacher', onChange: () => paint() }, el('option', null, 'Class Teacher'), el('option', null, 'Subject Teacher'));
    const classSelect = el('select', { name: 'class_id' }, el('option', { value: '' }, 'Select class'));
    const classField = Field('Class to lead', classSelect, 'Required when the new role is Class Teacher.');
    function paint() { classField.hidden = roleSelect.value !== 'Class Teacher'; }
    const classes = createResource('/classes', () => {
        show(classState, ResourceState(classes));
        const chosen = classSelect.value || String(teacher.class_id || '');
        classSelect.replaceChildren(el('option', { value: '' }, 'Select class'), ...(classes.data || []).map(c => el('option', { value: c.id }, c.name)));
        classSelect.value = chosen;
    });
    let busy = false;
    const button = el('button', { type: 'submit' }, 'Save role and class leadership');
    const fieldset = el('fieldset', null, Field('Employee role', roleSelect), classField, classState, button);
    paint();
    const form = el('form', { onSubmit: async event => {
        event.preventDefault();
        if (busy) return;
        const data = new FormData(form);
        const payload = {
            employee_role: String(data.get('employee_role') || '').trim(),
            class_id: String(data.get('employee_role') || '') === 'Class Teacher' ? Number(data.get('class_id') || 0) : 0,
        };
        if (payload.employee_role === 'Class Teacher' && !payload.class_id) {
            show(slot, ErrorNotice('Choose the class this teacher will lead as Class Teacher.'));
            return;
        }
        busy = true;
        fieldset.disabled = true;
        button.textContent = 'Saving…';
        show(slot);
        try {
            const result = await request(`/teacher/${teacher.id}/role`, 'PUT', payload);
            show(slot, Notice(result.message || 'Teacher role updated.'));
            onSaved?.();
        } catch (error) {
            show(slot, ErrorNotice(error.message));
        }
        busy = false;
        fieldset.disabled = false;
        button.textContent = 'Save role and class leadership';
    } }, fieldset);
    return frag(el('h3', null, 'Class leadership / Change employee role'), teacher.class_name ? Notice(`Assigned class to lead: ${teacher.class_name}`) : teacher.employee_role === 'Class Teacher' ? ErrorNotice('This teacher has the Class Teacher title but no assigned class. Select the class below and save to restore class-teacher access.') : null, el('p', null, 'Reassigning between Subject Teacher, Class Teacher and Admin Staff. Class Teacher privileges follow the class chosen here, and an Admin Staff role takes effect at the next sign-in.'), slot, form);
}

function openPersonDetail(kind, person, viewerRole) {
    const body = place();
    const resource = createResource(`/${kind}/${person.id}`, () => {
        const d = resource.data;
        show(body, ResourceState(resource), d ? frag(
            el('p', null, `${d.email} · ${d.phone_number || 'No phone provided'}`),
            kind === 'teacher' ? frag(el('p', null, `${d.employee_number} · ${d.employee_role} · ${d.assigned_subjects || d.subject || 'Subject not assigned'}`), Assignments(d), viewerRole === 'admin' ? RoleChange(d, () => resource.reload()) : null) : ParentChildren(d)) : null);
    });
    const modal = Modal({ title: person.full_name, onClose: () => { resource.cancel(); modal.close(); }, children: [body] });
}

export function mountDirectory(container, page, kind) {
    let search = '', classFilter = '', busy = false, studentPage = 0;
    const pageSize = 25;
    const summary = el('div', { class: 'student-directory-summary', 'aria-live': 'polite' });
    const noticeSlot = place();
    const listHost = place();
    const refresh = el('button', { class: 'secondary', type: 'button', onClick: () => resource.reload() }, 'Refresh');
    const exportButton = kind === 'student' ? el('button', { class: 'secondary', type: 'button', onClick: exportStudents }, 'Export CSV') : null;
    const classSelect = kind === 'student' ? el('select', { onChange: e => { classFilter = e.target.value; studentPage = 0; paintList(); } }, el('option', { value: '' }, 'All classes')) : null;
    const resource = createResource(`/${kind}/all`, paint);

    const setNotice = (message, error) => show(noticeSlot, message ? Notice(message) : null, error ? ErrorNotice(error) : null);
    const filtered = () => (resource.data || []).filter(person => `${person.full_name} ${person.email} ${person.reg_number || ''} ${person.employee_number || ''}`.toLowerCase().includes(search.toLowerCase()) && (!classFilter || person.class === classFilter));

    function exportStudents() {
        const rows = [['Name', 'Registration number', 'Class', 'Session', 'Email', 'Phone'], ...filtered().map(p => [p.full_name, p.reg_number, p.class, p.session, p.email, p.phone_number])];
        const url = URL.createObjectURL(new Blob(['﻿' + rows.map(row => row.map(csvCell).join(',')).join('\r\n')], { type: 'text/csv;charset=utf-8' }));
        const link = el('a', { href: url, download: 'rccu-students.csv' });
        link.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
    }
    async function attendance(person, present) {
        if (busy) return;
        busy = true;
        setNotice();
        paintList();
        try {
            await request(`/teacher/${person.id}/attendance`, 'PUT', { is_present: present });
            resource.reload();
        } catch (error) {
            setNotice('', error.message);
        }
        busy = false;
        paintList();
    }
    async function resendActivation(person) {
        setNotice();
        try {
            setNotice((await request(`/account/${kind}/${person.id}/resend-activation`, 'POST')).message);
        } catch (error) {
            setNotice('', error.message);
        }
    }
    function confirmDelete(person) {
        setNotice();
        const slot = place();
        const yes = el('button', { type: 'button', onClick: remove }, 'Confirm');
        const no = el('button', { type: 'button', class: 'secondary', onClick: dismiss }, 'Cancel');
        function dismiss() { if (!busy) modal.close(); }
        async function remove() {
            if (busy) return;
            busy = true;
            yes.disabled = no.disabled = true;
            yes.textContent = 'Processing…';
            show(slot);
            try {
                const result = await request(`/${kind}/${person.id}`, 'DELETE');
                busy = false;
                modal.close();
                setNotice(result.message || 'Record updated.');
                resource.reload();
            } catch (error) {
                busy = false;
                yes.disabled = no.disabled = false;
                yes.textContent = 'Confirm';
                show(slot, ErrorNotice(error.message));
            }
        }
        const modal = Modal({
            title: kind === 'student' ? 'Remove this student?' : `Delete this ${kind}?`,
            onClose: dismiss,
            children: [
                el('p', null, el('strong', null, person.full_name), ` · ${person.email}`),
                el('p', null, kind === 'student' ? 'This deactivates the student and revokes portal access. Academic and payment history is preserved.'
                    : kind === 'parent' ? 'This deactivates the parent account and revokes its sessions. Family links, audit history and student records are preserved.'
                        : 'This deletes the employee account and revokes its sessions. Existing result records are preserved.'),
                slot, el('div', { class: 'actions' }, yes, no)],
        });
    }
    const personActions = person => el('div', { class: 'actions' },
        el('button', { class: 'secondary', type: 'button', onClick: () => openDetail(person) }, 'View details'),
        kind === 'teacher' ? el('button', { class: 'secondary', type: 'button', onClick: () => resendActivation(person) }, 'Resend activation') : null,
        kind === 'parent' && person.status === 'pending_activation' ? el('button', { class: 'secondary', type: 'button', onClick: () => openParentIdentityAction(person, false, () => resource.reload()) }, 'Verify identity') : null,
        kind === 'parent' && person.status === 'active' ? el('button', { class: 'secondary', type: 'button', onClick: () => openParentIdentityAction(person, true, () => resource.reload()) }, 'Account recovery') : null,
        page.Role === 'admin' ? el('button', { class: 'secondary', type: 'button', onClick: () => confirmDelete(person) }, kind === 'parent' ? 'Deactivate' : 'Delete') : null);
    function openDetail(person) {
        if (kind !== 'student') { openPersonDetail(kind, person, page.Role); return; }
        openStudentHistory({
            id: person.id, fallback: person, canManage: page.Role === 'admin' || page.Role === 'staff',
            onDepart: () => openDeparture(person, () => resource.reload()),
            onRemove: () => confirmDelete(person),
        });
    }
    function teacherCard(person) {
        return el('article', { class: 'teacher-card' },
            el('h3', null, person.full_name),
            el('p', null, `${person.employee_number} · ${person.employee_role}`, el('br'), person.assigned_subjects ? `Subject assigned: ${person.assigned_subjects}` : person.subject || 'Subject not assigned', el('br'), `${person.email} · ${person.phone_number || 'No phone provided'}`),
            el('label', { class: 'check' }, el('input', { 'aria-label': `Mark ${person.full_name} present`, type: 'checkbox', checked: !!person.is_present, disabled: busy, onChange: e => attendance(person, e.target.checked) }), person.is_present ? 'Present' : 'Not marked'),
            personActions(person));
    }
    function studentList(people) {
        const totalPages = Math.max(1, Math.ceil(people.length / pageSize));
        studentPage = Math.min(studentPage, totalPages - 1);
        const start = studentPage * pageSize, visible = people.slice(start, start + pageSize);
        if (!people.length) return el('div', { class: 'student-directory-empty' }, el('h3', null, (resource.data || []).length ? 'No matching students' : 'Your student register is empty'),
            el('p', null, (resource.data || []).length ? 'Try another name, admission number or class.' : 'Add a student record or import a class list to get started. Parents register separately and are linked by the school.'));
        const rows = visible.map(person => el('tr', { 'data-student-id': person.id },
            el('th', { scope: 'row' }, el('button', { class: 'student-name-button', type: 'button', onClick: () => openDetail(person) }, person.full_name)),
            el('td', { 'data-label': 'Admission number' }, el('code', null, person.reg_number || 'Not assigned')),
            el('td', { 'data-label': 'Class' }, person.class || 'Unassigned'),
            el('td', { 'data-label': 'Session' }, person.session || '—'),
            el('td', { 'data-label': 'Status' }, el('span', { class: 'student-status-badge status-active' }, 'Active')),
            el('td', { 'data-label': 'Actions' }, el('div', { class: 'student-row-actions' },
                el('button', { class: 'secondary', type: 'button', 'aria-label': `View details for ${person.full_name}`, onClick: () => openDetail(person) }, 'View details'),
                el('button', { type: 'button', 'aria-label': `Link parent to ${person.full_name}`, onClick: () => openStudentParentLink(person, page.Role, parent => setNotice(`${parent.full_name} is linked and verified for ${person.full_name}.`)) }, 'Link parent')))));
        return el('div', { class: 'student-directory-list' },
            el('div', { class: 'table-scroll', role: 'region', 'aria-label': 'Student register', tabindex: 0 }, el('table', { class: 'student-register-table', 'aria-label': 'All active students' },
                el('thead', null, el('tr', null, ['Student name', 'Admission number', 'Class', 'Session', 'Status', 'Actions'].map(h => el('th', { scope: 'col' }, h)))), el('tbody', null, rows))),
            el('div', { class: 'student-directory-pagination' },
                el('span', { 'aria-live': 'polite' }, `Showing ${start + 1}–${Math.min(start + pageSize, people.length)} of ${people.length} students`),
                el('div', { class: 'actions' },
                    el('button', { class: 'secondary', type: 'button', disabled: studentPage === 0, onClick: () => { studentPage--; paintList(); } }, 'Previous'),
                    el('span', null, `Page ${studentPage + 1} of ${totalPages}`),
                    el('button', { class: 'secondary', type: 'button', disabled: studentPage === totalPages - 1, onClick: () => { studentPage++; paintList(); } }, 'Next'))));
    }
    function paintList() {
        const people = filtered();
        refresh.disabled = resource.loading || busy;
        if (exportButton) exportButton.disabled = !people.length || resource.loading;
        let list = null;
        if (resource.data) {
            if (kind === 'student') {
                list = studentList(people);
            } else if (kind === 'teacher') {
                list = el('div', { class: 'teacher-list' }, people.length ? people.map(teacherCard) : el('p', null, 'No teachers match your search.'));
            } else {
                list = Table({
                    label: `${kind} directory`, headers: ['Name', 'Reference', 'Email / Phone', 'Child reference', 'Actions'],
                    rows: people.map(person => [person.full_name, person.reg_number || person.employee_number || '—', frag(person.email, el('br'), person.phone_number || '—'), person.child_reg_number || 'See linked children', personActions(person)]),
                });
            }
        }
        if (kind === 'student') {
            const all = resource.data || [], classes = new Set(all.map(p => p.class).filter(Boolean));
            show(summary, resource.data ? [el('span', null, el('strong', null, all.length), ' active students'), el('span', null, el('strong', null, classes.size), ' classes'), el('span', null, el('strong', null, people.length), ' matching filters')] : null);
        }
        show(listHost, ResourceState(resource), list);
    }
    function paint() {
        if (classSelect) {
            const names = [...new Set((resource.data || []).map(p => p.class).filter(Boolean))].sort();
            classSelect.replaceChildren(el('option', { value: '' }, 'All classes'), ...names.map(name => el('option', { value: name }, name)));
            classSelect.value = classFilter;
        }
        paintList();
    }
    show(container, el('div', { class: 'stack' }, noticeSlot, el('section', { class: `card${kind === 'student' ? ' student-directory' : ''}` },
        el('h2', null, kind === 'teacher' ? 'Teaching team' : kind === 'student' ? 'Student register' : 'Parent directory'),
        kind === 'student' ? el('p', { class: 'student-directory-intro' }, 'School-managed student records. Search the register, view a record or securely link an existing parent account.') : null,
        kind === 'student' ? summary : null,
        el('div', { class: 'actions' }, refresh, kind === 'student' ? el('button', { type: 'button', onClick: () => openStudentRecordImport(() => resource.reload()) }, 'Add / import students') : null, kind === 'teacher' ? el('a', { class: 'button', href: '/admin/onboard' }, 'Onboard') : null, exportButton),
        el('div', { class: 'form-grid' },
            Field('Search directory', el('input', { type: 'search', placeholder: kind === 'student' ? 'Name or registration number' : 'Name, email or phone', onInput: e => { search = e.target.value; studentPage = 0; paintList(); } })),
            classSelect ? Field('Filter by class', classSelect) : null),
        listHost)));
    paint();
}
