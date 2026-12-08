/** Office result review and teacher attendance history. */
import { el, frag, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { createResource, ErrorNotice, Field, Modal, Notice, ResourceState, Table } from '../core/ui.js';
import { OfficialResultSheet, subjectPositionLabel } from './result-sheet.js';

const contents = place;

function openReviewDetail({ id, classID, session, term }) {
    let busy = false, showCard = false, message = '', error = '';
    const body = contents();
    const resource = createResource(`/result/student-result?student_id=${id}&class_id=${classID}&session_id=${session}&term_id=${term}`, paint);
    function paint() {
        const d = resource.data;
        const titleNode = modal?.node.querySelector('.dialog-header h2');
        if (titleNode) titleNode.textContent = d?.full_name || 'Student result';
        if (!d) { show(body, ResourceState(resource)); return; }
        const button = el('button', { type: 'submit' }, busy ? 'Saving…' : 'Save remark');
        const fieldset = el('fieldset', { disabled: busy },
            Field('Admin’s term remark', el('textarea', { name: 'remark', rows: 4, maxlength: 2000 }, d.admin_remark)),
            d.remark_by ? el('p', null, `Last edited by ${d.remark_by}`) : null, button);
        const form = el('form', { onSubmit: async event => {
            event.preventDefault();
            if (busy) return;
            const remark = new FormData(form).get('remark');
            busy = true;
            error = '';
            paint();
            try {
                await request('/result/admin-remark', 'POST', { student_id: id, session_id: session, term_id: term, remark });
                message = 'Term remark saved.';
                busy = false;
                resource.reload();
            } catch (err) {
                error = err.message;
                busy = false;
                paint();
            }
        } }, fieldset);
        show(body, ResourceState(resource),
            el('p', null, `${d.reg_number} · ${d.class}`, el('br'), `${d.session} · ${d.term}`),
            el('span', { class: 'badge' }, d.published ? 'Published' : 'Draft'),
            el('div', { style: { margin: '0 0 16px', display: 'flex', gap: '12px' } }, el('button', { type: 'button', class: 'secondary', onClick: () => { showCard = !showCard; paint(); } }, showCard ? 'Hide Official Report Card' : 'Preview Official Report Card')),
            showCard ? OfficialResultSheet({
                studentName: d.full_name, regNumber: d.reg_number, studentClass: d.class, session: d.session, term: d.term, avatarUrl: d.avatar_path,
                results: d.subjects.filter(s => s.entered).map(s => ({ subject: s.subject, ca_score: s.ca_score, exam_score: s.exam_score, total_score: s.total_score, grade: s.grade, remark: s.remark, subject_position: s.subject_position, subject_entries: s.subject_entries })),
                position: d.position, classSize: d.class_size, adminRemark: d.admin_remark, showActions: true, onClose: () => { showCard = false; paint(); },
            }) : null,
            Table({ label: 'Student subject results', headers: ['Subject', 'CA', 'Exam', 'Total', 'Grade', 'Subject Position', 'Status'], rows: d.subjects.map(s => [s.subject, s.entered ? s.ca_score : '—', s.entered ? s.exam_score : '—', s.entered ? s.total_score : '—', s.entered ? s.grade : '—', s.entered ? subjectPositionLabel(s.subject_position, s.subject_entries) : '—', s.entered ? 'Entered' : 'Missing']) }),
            el('p', null, `Total: ${d.total_obtained} / ${d.total_possible} · Average: ${d.average.toFixed(2)} · Position: ${d.position ? `${d.position} of ${d.class_size}` : 'Not ranked'}`),
            error ? ErrorNotice(error) : null, message ? Notice(message) : null, form);
    }
    const modal = Modal({ title: 'Student result', onClose: () => { if (!busy) { resource.cancel(); modal.close(); } }, children: [body] });
    paint();
}

function ReviewWorkspace({ classID, sessionID, termID, label }) {
    const query = new URLSearchParams({ class_id: String(classID), session_id: String(sessionID), term_id: String(termID) });
    let busy = false, completion = null, error = '', message = '', confirming = false;
    const summary = contents(), notices = contents(), completionHost = contents();
    const checkButton = el('button', { class: 'secondary', type: 'button', onClick: check }, 'Check completion');
    const publishButton = el('button', { type: 'button', onClick: confirmPublish }, 'Publish results');
    const resource = createResource(`/result/class-overview?${query}`, paint);

    function paint() {
        const data = resource.data;
        show(summary, ResourceState(resource), data ? frag(
            el('p', null, `${data.complete_count} complete · ${data.in_progress_count} in progress · ${data.not_started_count} not started · ${data.students_total} students`),
            !data.class_has_subjects ? Notice('This class has no subjects configured. Contact the school administrator.') : null,
            Table({ label: 'Class result review', headers: ['Student', 'Reg Number', 'Completion', 'Average', 'Position', 'Status', 'Action'], rows: data.students.map(s => [
                s.full_name, s.reg_number, `${s.subjects_entered} / ${data.subjects_expected}`, s.subjects_entered ? s.average.toFixed(2) : '—', s.position || 'Not ranked',
                s.published ? 'Published' : s.subjects_entered === data.subjects_expected ? 'Complete' : s.subjects_entered ? 'In progress' : 'Not started',
                el('button', { class: 'secondary', type: 'button', onClick: () => openReviewDetail({ id: s.student_id, classID, session: sessionID, term: termID }) }, 'View result')]) })) : null);
        show(notices, error && !confirming ? ErrorNotice(error) : null, message ? Notice(message) : null);
        checkButton.disabled = busy || resource.loading || !data?.students_total;
        checkButton.textContent = busy ? 'Processing…' : 'Check completion';
        publishButton.disabled = busy || !completion?.complete;
        show(completionHost, completion ? Notice([
            el('strong', null, completion.complete ? 'Ready to publish' : 'Not complete'),
            el('p', null, completion.complete ? `All ${completion.students_total} students have complete results.` : `${completion.missing_count} scores are still missing across ${completion.students_total} students.`),
            completion.missing_subjects?.length ? el('ul', null, completion.missing_subjects.map(s => el('li', null, s))) : null,
        ], { error: !completion.complete }) : null);
    }
    async function check() {
        if (busy) return;
        busy = true;
        error = '';
        completion = null;
        paint();
        try {
            completion = await request(`/result/compile?${query}`);
        } catch (err) {
            error = err.message;
        }
        busy = false;
        paint();
    }
    function confirmPublish() {
        confirming = true;
        const slot = place();
        const yes = el('button', { type: 'button', onClick: publish }, 'Publish results');
        const no = el('button', { type: 'button', class: 'secondary', onClick: dismiss }, 'Cancel');
        function dismiss() { if (!busy) { confirming = false; modal.close(); } }
        async function publish() {
            if (busy) return;
            busy = true;
            error = '';
            yes.disabled = no.disabled = true;
            yes.textContent = 'Publishing…';
            show(slot);
            try {
                const result = await request('/result/publish', 'POST', { class_id: classID, session_id: sessionID, term_id: termID });
                message = result.message || 'Results published.';
                confirming = false;
                completion = null;
                busy = false;
                modal.close();
                resource.reload();
            } catch (err) {
                busy = false;
                yes.disabled = no.disabled = false;
                yes.textContent = 'Publish results';
                show(slot, ErrorNotice(err.message));
            }
        }
        const modal = Modal({ title: 'Publish class results?', onClose: dismiss, children: [
            el('p', null, label),
            el('p', null, 'Students and linked parents will be able to view and print these results. Published subject scores are locked. There is no unpublish action.'),
            slot, el('div', { class: 'actions' }, yes, no)] });
    }
    const node = frag(
        el('section', { class: 'card' }, el('h2', null, label), summary),
        notices,
        el('section', { class: 'card' },
            el('h2', null, 'Completion and publication'),
            el('p', null, 'Publication makes these results visible to students and linked parents. The server checks completion again before publishing.'),
            el('div', { class: 'actions' }, checkButton, publishButton),
            completionHost));
    paint();
    return node;
}

export function mountResultReview(container) {
    const stateHost = contents(), workspace = contents();
    const sessionSelect = el('select', { onChange: () => { termSelect.value = ''; paintTerms(); paintWorkspace(); } }, el('option', { value: '' }, 'Select session'));
    const termSelect = el('select', { disabled: true, onChange: paintWorkspace }, el('option', { value: '' }, 'Select term'));
    const classSelect = el('select', { onChange: paintWorkspace }, el('option', { value: '' }, 'Select class'));
    const sessions = createResource('/academic/sessions', paintChoices);
    const classes = createResource('/classes', paintChoices);
    const chosenSession = () => sessions.data?.find(s => String(s.id) === sessionSelect.value);
    function paintTerms() {
        termSelect.replaceChildren(el('option', { value: '' }, 'Select term'), ...(chosenSession()?.terms || []).map(t => el('option', { value: t.id }, t.name)));
        termSelect.disabled = !sessionSelect.value;
    }
    function paintChoices() {
        show(stateHost, ResourceState(sessions), ResourceState(classes));
        const s = sessionSelect.value, c = classSelect.value;
        sessionSelect.replaceChildren(el('option', { value: '' }, 'Select session'), ...(sessions.data || []).map(item => el('option', { value: item.id }, item.name)));
        classSelect.replaceChildren(el('option', { value: '' }, 'Select class'), ...(classes.data || []).map(item => el('option', { value: item.id }, item.name)));
        sessionSelect.value = s;
        classSelect.value = c;
        paintTerms();
    }
    function paintWorkspace() {
        const session = chosenSession();
        if (!sessionSelect.value || !termSelect.value || !classSelect.value) { show(workspace); return; }
        const label = `${classes.data?.find(c => String(c.id) === classSelect.value)?.name} · ${session?.name} · ${session?.terms.find(t => String(t.id) === termSelect.value)?.name}`;
        show(workspace, ReviewWorkspace({ classID: Number(classSelect.value), sessionID: Number(sessionSelect.value), termID: Number(termSelect.value), label }));
    }
    show(container, el('div', { class: 'stack' },
        el('p', null, 'Review teacher-entered scores, add term remarks and publish complete class results.'),
        el('section', { class: 'card' }, el('h2', null, 'Academic context'), stateHost,
            el('div', { class: 'form-grid' }, Field('Academic session', sessionSelect), Field('Term', termSelect), Field('Class', classSelect))),
        workspace));
    paintChoices();
}

export function mountAttendanceHistory(container) {
    const teacherSelect = el('select', { name: 'teacher_id' }, el('option', { value: '' }, 'All teachers'));
    const teacherState = contents(), results = contents();
    const apply = el('button', { type: 'submit' }, 'Apply filters');
    const teachers = createResource('/teacher/all', () => {
        show(teacherState, ResourceState(teachers));
        const chosen = teacherSelect.value;
        teacherSelect.replaceChildren(el('option', { value: '' }, 'All teachers'), ...(teachers.data || []).filter(t => t.role === 'teacher').map(t => el('option', { value: t.id }, t.full_name)));
        teacherSelect.value = chosen;
    });
    const resource = createResource('/attendance/history', paint);
    function paint() {
        apply.disabled = resource.loading;
        const data = resource.data;
        show(results, ResourceState(resource), data ? frag(
            el('p', null, `${data.from} to ${data.to} · ${data.present_count} present · ${data.absent_count} absent · ${data.count} records`),
            Table({ label: 'Teacher attendance history', headers: ['Teacher', 'Employee No.', 'Date', 'Status', 'Marked by', 'Time'], rows: data.records.map(r => [r.teacher_name, r.employee_number, r.date, r.status.toLowerCase(), r.marked_by || '—', r.marked_at || '—']) }),
            data.truncated ? Notice('This result has been truncated. Narrow the date range or select one teacher.') : null) : null);
    }
    const form = el('form', { onSubmit: event => {
        event.preventDefault();
        const params = new URLSearchParams();
        for (const [key, value] of new FormData(form)) if (value) params.set(key, String(value));
        const query = params.toString();
        resource.setPath(`/attendance/history${query ? `?${query}` : ''}`);
    } },
        el('div', { class: 'form-grid' },
            Field('From', el('input', { name: 'from', type: 'date' })),
            Field('To', el('input', { name: 'to', type: 'date' })),
            Field('Teacher', teacherSelect),
            Field('Status', el('select', { name: 'status', value: 'all' }, el('option', { value: 'all' }, 'All'), el('option', { value: 'present' }, 'Present'), el('option', { value: 'absent' }, 'Absent')))),
        apply);
    show(container, el('div', { class: 'stack' },
        el('section', { class: 'card' }, el('h2', null, 'Teacher attendance history'), form, teacherState),
        el('section', { class: 'card' }, results, el('p', null, 'Absence is derived only on days the register was taken for someone; it is not stored. Derived absence has no recorded author or time.'))));
    paint();
}
