/** Class-teacher drafts and office-only consent/publication. No legacy write endpoints. */
import { slideIn, keepContentVisible } from './interaction-feedback.js';
import { el, show } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Field, Notice, Modal, confirmAction } from '../core/ui.js';
import { OfficialResultSheet } from './result-sheet.js';

// Reject rather than clamp: 31 must never silently become a different CA mark.
export function boundedScoreValue(raw, previous, max) {
    if (raw === '') return '';
    return /^\d{1,3}(\.\d{0,2})?$/.test(raw) && Number.isFinite(Number(raw)) && Number(raw) <= max ? raw : previous;
}
const states = { draft: 'Private draft', submitted: 'Awaiting office review', returned: 'Returned for corrections', published: 'Published to linked parents' };
const option = (value, text) => el('option', { value }, text);

export function mount(container, page) {
    const office = ['admin', 'staff'].includes(page.Role);
    let context, sessions = [], terms = [], scope = {}, roster = null, selected = null, detail = null;
    let dirty = false, busy = false, generation = 0, studentGeneration = 0, controller;
    const flash = el('div', { 'aria-live': 'polite' }), filters = el('fieldset', { class: 'workflow-filters' });
    const overview = el('div'), list = el('div'), editor = el('div'), actions = el('div');
    const classSelect = el('select', { required: true, 'aria-label': 'Class' });
    const sessionSelect = el('select', { required: true, 'aria-label': 'Session' });
    const termSelect = el('select', { required: true, 'aria-label': 'Term' });
    const search = el('input', { type: 'search', placeholder: 'Name or registration number', 'aria-label': 'Find a student', onInput: renderList });
    const warnUnload = e => { if (dirty) { e.preventDefault(); e.returnValue = ''; } };
    window.addEventListener('beforeunload', warnUnload);
    const query = extra => new URLSearchParams({ ...scope, ...extra });
    const tell = (message, error = false) => show(flash, error ? ErrorNotice(message) : Notice(message));
    const editable = () => !office && roster && ['draft', 'returned'].includes(roster.state.status);
    const allowDiscard = async () => !dirty || await confirmAction({ title: 'Unsaved student result', message: 'Discard the changes you have not saved?', confirmText: 'Discard changes', cancelText: 'Keep editing' });
    function syncControls() {
        filters.disabled = busy;
        search.disabled = busy;
        list.querySelectorAll('button').forEach(b => { b.disabled = busy; });
        actions.querySelectorAll('button').forEach(b => { b.disabled = busy || b.dataset.unavailable === 'true'; });
    }
    show(filters, Field('Class', classSelect), Field('Academic session', sessionSelect), Field('Term', termSelect));
    show(container, el('div', { class: 'stack result-workflow' },
        el('header', { class: 'workflow-hero' }, el('p', { class: 'eyebrow' }, office ? 'SCHOOL OFFICE · ACADEMICS' : 'MY CLASS · ACADEMICS'),
            el('h2', null, office ? 'Review. Approve. Publish.' : 'Every student. A complete result.'),
            el('p', null, office ? 'Review class-teacher submissions. Add each student’s Principal’s remark, then publish. Unpublish results to withdraw parent access and return the class to office review.' : 'Select a student, enter every subject and an individual remark. Submit the completed class to the school office — teachers cannot publish.')),
        flash, filters, overview, actions,
        el('div', { class: 'workflow-layout' }, el('section', { class: 'card workflow-roster' }, el('h3', null, 'Class register'), search, list), editor)));
    const resetSelection = () => { ++studentGeneration; selected = null; detail = null; dirty = false; show(editor, el('section', { class: 'card workflow-empty' }, el('h3', null, 'Choose a student'), el('p', null, 'The result cohort is shown here. Reviewed terms retain their original pupils and subjects. Select a student to open their subject marks and individual remark.'))); };
    async function loadTerms() {
        terms = await request(`/result/terms?session_id=${sessionSelect.value}`);
        terms = Array.isArray(terms) ? terms : terms.terms || [];
        show(termSelect, option('', 'Select term'), terms.map(t => option(t.id, t.name)));
        const current = terms.find(t => t.is_current || t.status === 'active');
        termSelect.value = String(current?.id || terms[0]?.id || '');
    }
    async function changeScope(kind) {
        const old = { ...scope };
        if (busy || !await allowDiscard()) {
            classSelect.value = String(old.class_id || ''); sessionSelect.value = String(old.session_id || ''); termSelect.value = String(old.term_id || ''); return;
        }
        dirty = false; busy = true; syncControls();
        try { if (kind === 'session') await loadTerms(); scope = { class_id: classSelect.value, session_id: sessionSelect.value, term_id: termSelect.value }; await loadRoster(); }
        catch (error) { roster = null; show(list); show(overview); show(actions); resetSelection(); tell(error.message, true); }
        finally { busy = false; syncControls(); }
    }
    classSelect.addEventListener('change', () => changeScope('class'));
    sessionSelect.addEventListener('change', () => changeScope('session'));
    termSelect.addEventListener('change', () => changeScope('term'));
    async function loadRoster(keep = false) {
        const turn = ++generation; controller?.abort(); controller = new AbortController();
        if (!scope.class_id || !scope.session_id || !scope.term_id) { roster = null; resetSelection(); show(list); show(overview); show(actions); return; }
        const releaseView = roster ? keepContentVisible(keep ? list : editor.closest('.result-workflow'), 'Updating class register… The previous view remains visible and read-only.') : () => {};
        if (!roster) show(list, el('p', { role: 'status' }, 'Loading class register…'));
        try {
            const data = await request(`/result/workflow/roster?${query()}`, 'GET', undefined, controller.signal);
            if (turn !== generation) return;
            if (!keep) resetSelection();
            roster = data; renderOverview(); renderList(); renderActions();
        } catch (error) { if (error.name !== 'AbortError') { roster = null; if (error.status === 401 || error.status === 403) resetSelection(); show(list, ErrorNotice([error.message, el('button', { type: 'button', class: 'secondary', onClick: () => loadRoster().catch(e => tell(e.message, true)) }, 'Retry')])); show(overview); show(actions); throw error; } } finally { releaseView(); }
    }
    function renderOverview() {
        const pupils = roster.students || [];
        const complete = pupils.filter(s => s.subjects_expected > 0 && s.subjects_entered >= s.subjects_expected).length;
        show(overview, el('section', { class: 'card workflow-summary' },
            el('span', { class: `workflow-state state-${roster.state.status}` }, states[roster.state.status] || roster.state.status),
            el('div', { class: 'workflow-counts' }, el('span', null, el('strong', null, pupils.length), ' students'), el('span', null, el('strong', null, complete), ' with all subject marks'), el('span', null, el('strong', null, roster.subjects_expected), ' subjects each')),
            roster.state.review_note ? el('p', { class: 'notice' }, 'Office note: ', roster.state.review_note) : null,
            office ? el('p', { class: 'workflow-principal-progress' }, `${roster.principal_remarks_complete || 0} of ${pupils.length} Principal’s remarks saved. A remark for every student is required to publish.`) : null,
            el('small', null, 'Submission checks every subject score and a non-empty individual teacher remark. Zero is a valid mark; an empty box is not.')));
    }
    function renderList() {
        if (!roster) return;
        const needle = search.value.trim().toLowerCase();
        const pupils = (roster.students || []).filter(s => `${s.full_name} ${s.reg_number}`.toLowerCase().includes(needle));
        if (!pupils.length) { show(list, el('p', null, (roster.students || []).length ? 'No matching students.' : 'No students in this result cohort.')); return; }
        const entries = pupils.map(s => {
            const identity = el('span', null, el('strong', null, s.full_name), el('small', null, s.reg_number), office ? el('small', { class: 'workflow-remark-indicator' }, s.principal_remark_ready ? 'Principal’s remark saved' : 'Principal’s remark needed') : null);
            const progress = el('span', { class: 'workflow-progress' }, `${s.subjects_entered}/${s.subjects_expected}`, el('small', null, 'subjects'));
            const button = el('button', { class: `workflow-student secondary${s.student_id === selected ? ' is-selected' : ''}`, type: 'button', disabled: busy, 'aria-pressed': s.student_id === selected, onClick: () => selectStudent(s.student_id) }, identity, progress);
            return el('li', null, button);
        });
        show(list, el('ul', { class: 'workflow-students' }, entries));
    }
    async function selectStudent(id) {
        if (busy || id === selected || !await allowDiscard()) return;
        const turn = ++studentGeneration;
        const releaseView = detail ? keepContentVisible(editor, 'Updating result… The previous student remains visible and read-only.') : () => {};
        if (!detail) show(editor, el('section', { class: 'card', role: 'status' }, 'Loading student result…'));
        dirty = false; busy = true; syncControls();
        try {
            const data = await request(`/result/workflow/student?${query({ student_id: id })}`);
            if (turn !== studentGeneration) return;
            selected = id; detail = data; roster.state = data.state; busy = false;
            renderOverview(); renderList(); renderActions(); renderEditor(); slideIn(editor);
        } catch (error) {
            if (turn === studentGeneration) { detail = null; selected = null; show(editor, ErrorNotice([error.message, el('button', { type: 'button', class: 'secondary', onClick: () => selectStudent(id) }, 'Retry')])); }
        } finally { releaseView(); if (turn === studentGeneration) { busy = false; syncControls(); } }
    }
    function renderEditor() {
        const d = detail.result, canEdit = editable();
        const local = d.subjects.map(s => ({ ...s, ca: s.entered ? String(s.ca_score) : '', exam: s.entered ? String(s.exam_score) : '' }));
        const status = el('p', { class: 'workflow-save-status', 'aria-live': 'polite' }, canEdit ? 'Saved values loaded. Changes stay private until office publication.' : 'Read-only · ' + states[roster.state.status]);
        const totals = [], fieldErrors = [];
        const fieldset = el('fieldset', { disabled: !canEdit || busy });
        function numeric(row, key, max, total) {
            const hint = el('small', { class: 'workflow-input-error', 'aria-live': 'polite' });
            fieldErrors.push(hint);
            const input = el('input', { type: 'text', inputmode: 'decimal', value: row[key], required: true, autocomplete: 'off', 'aria-label': `${row.subject} ${key === 'ca' ? 'CA' : 'exam'} out of ${max}`,
                onInput: () => {
                    const raw = input.value, next = boundedScoreValue(raw, row[key], max);
                    input.value = next; hint.textContent = next !== raw ? `Use 0–${max}, up to 2 decimal places.` : '';
                    if (next !== row[key]) { row[key] = next; dirty = true; status.textContent = 'Unsaved changes · save this student before moving on.'; }
                    total.textContent = row.ca === '' || row.exam === '' ? '—' : (Number(row.ca) + Number(row.exam)).toFixed(2).replace(/\.00$/, '');
                } });
            return el('div', null, input, hint);
        }
        const table = el('div', { class: 'table-scroll' }, el('table', { class: 'workflow-marks', 'aria-label': `Subject marks for ${d.full_name}` },
            el('thead', null, el('tr', null, ['Subject', 'CA / 30', 'Exam / 70', 'Total / 100'].map(x => el('th', { scope: 'col' }, x)))),
            el('tbody', null, local.map(row => {
                const total = el('output', null, row.ca === '' || row.exam === '' ? '—' : Number(row.ca) + Number(row.exam)); totals.push(total);
                return el('tr', null, el('th', { scope: 'row' }, row.subject), el('td', null, numeric(row, 'ca', 30, total)), el('td', null, numeric(row, 'exam', 70, total)), el('td', null, total));
            }))));
        const remark = el('textarea', { rows: 4, maxlength: 2000, required: true, value: detail.teacher_remark || '', onInput: () => { dirty = true; status.textContent = 'Unsaved changes · save this student before moving on.'; } });
        const save = el('button', { type: 'submit', disabled: !canEdit || !local.length }, 'Save student draft');
        show(fieldset, table, Field('Individual class teacher’s remark', remark, 'A personal remark is required before the class can be submitted. Maximum 2,000 characters.'), canEdit ? save : null);
        const form = el('form', { onSubmit: async e => {
            e.preventDefault(); if (busy || !canEdit || !form.reportValidity()) return;
            if (!remark.value.trim() || local.some(row => row.ca === '' || row.exam === '')) { tell('Fill every subject and the individual remark. Enter 0 explicitly for a zero mark.', true); return; }
            busy = true; fieldset.disabled = true; save.textContent = 'Saving…'; syncControls();
            try {
                const response = await request('/result/workflow/student', 'POST', { ...scope, class_id: Number(scope.class_id), session_id: Number(scope.session_id), term_id: Number(scope.term_id), student_id: selected, version: detail.state.version,
                    teacher_remark: remark.value.trim(), marks: local.map(row => ({ subject: row.subject, ca_score: Number(row.ca), exam_score: Number(row.exam) })) });
                dirty = false; detail.state.version = response.version; roster.state.version = response.version;
                detail.result.admin_remark = '';
                tell(response.message); status.textContent = 'Saved to the school server · private draft';
                await loadRoster(true);
            } catch (error) { tell(error.message, true); status.textContent = dirty ? 'Your entered values are still here. Save has not been confirmed. Reload the class if it changed elsewhere.' : 'The save succeeded but the class register could not refresh. Reload before submitting.'; }
            finally { busy = false; fieldset.disabled = !editable(); save.textContent = 'Save student draft'; syncControls(); }
        } }, fieldset);
        show(editor, el('section', { class: 'card workflow-editor' }, el('p', { class: 'eyebrow' }, office ? 'STUDENT REVIEW' : 'STUDENT RESULT'),
            el('h3', null, d.full_name), el('p', { class: 'muted' }, `${d.reg_number} · ${d.class} · ${d.term} ${d.session}`), status, form, principalPanel(d),
            office || roster.state.status === 'published' ? el('button', { type: 'button', class: 'secondary', onClick: preview }, 'Preview report card') : null));
    }
    function principalPanel(d) {
        const canWrite = office && roster.state.status === 'submitted';
        if (!office) return el('section', { class: 'workflow-principal-panel workflow-principal-readonly', 'aria-label': 'Principal’s review — read-only' },
            el('h4', null, 'Principal’s review'),
            el('p', { class: 'workflow-review-access' }, 'Read-only · Only admin or admin staff can write or change this review. Teachers cannot edit it.'),
            el('p', { class: 'workflow-review-label' }, 'Principal’s remark'),
            el('p', { class: 'workflow-review-text' }, d.admin_remark || 'No Principal’s remark has been saved for this student yet. The office adds it after teacher submission.'));
        const note = el('p', { class: 'workflow-save-status', 'aria-live': 'polite' }, canWrite ? 'Add the Principal’s individual remark after reviewing this student’s marks.' : roster.state.status === 'published' ? 'Published remark is locked. The office must unpublish the class before changing it.' : 'The Principal’s remark is written by the office after teacher submission.');
        const input = el('textarea', { rows: 4, maxlength: 2000, required: true, value: d.admin_remark || '', onInput: () => { dirty = true; note.textContent = 'Unsaved Principal’s remark · save before switching students or publishing.'; } });
        const save = el('button', { type: 'submit' }, 'Save Principal’s remark');
        const fieldset = el('fieldset', { disabled: !canWrite || busy }, Field('Principal’s remark', input, 'Required for this student before publication. Maximum 2,000 characters.'), canWrite ? save : null);
        const form = el('form', { onSubmit: async event => {
            event.preventDefault(); if (busy || !canWrite || !form.reportValidity()) return;
            if (!input.value.trim()) { tell('Enter the Principal’s remark before saving.', true); return; }
            busy = true; fieldset.disabled = true; save.textContent = 'Saving…'; syncControls();
            try {
                const response = await request('/result/workflow/principal-remark', 'POST', { class_id: Number(scope.class_id), session_id: Number(scope.session_id), term_id: Number(scope.term_id), student_id: selected, version: detail.state.version, remark: input.value.trim() });
                d.admin_remark = response.admin_remark; detail.state.version = response.version; roster.state.version = response.version;
                dirty = false; note.textContent = 'Principal’s remark saved to the school server'; tell(response.message);
                await loadRoster(true);
            } catch (error) { tell(error.message, true); note.textContent = dirty ? 'Save not confirmed. Your entered remark is still here; reload if the class changed elsewhere.' : 'Remark saved; the register could not refresh. Reload before publication.'; }
            finally { busy = false; fieldset.disabled = !canWrite; save.textContent = 'Save Principal’s remark'; syncControls(); }
        } }, fieldset);
        return el('section', { class: 'workflow-principal-panel' }, el('h4', null, 'Principal’s review'), note, form);
    }
    function preview() {
        if (!detail) return;
        if (dirty) { tell('Save the current student’s changes before previewing the report.', true); return; }
        const d = detail.result;
        const modal = Modal({ title: `${d.full_name} · ${roster.state.status === 'published' ? 'Published report' : 'Review preview — not published'}`, children: [] });
        modal.node.append(OfficialResultSheet({ studentName: d.full_name, regNumber: d.reg_number, studentClass: d.class, session: d.session, term: d.term, results: d.subjects, position: d.position, classSize: d.class_size, adminRemark: d.admin_remark, teacherRemark: detail.teacher_remark, onClose: modal.close }));
    }
    function renderActions() {
        show(actions);
        if (!roster) return;
        if (office && roster.state.status === 'submitted') {
            const complete = roster.students?.length > 0 && roster.principal_remarks_complete === roster.students.length;
            show(actions, el('div', { class: 'card workflow-actions' },
                el('p', null, 'Review every student and save their Principal’s remark before approving publication. Parents cannot see results while this class is under office review.'),
                el('div', { class: 'actions' }, el('button', { type: 'button', disabled: busy || !complete, dataset: { unavailable: String(!complete) }, onClick: () => transition('publish') }, 'Approve & publish'), el('button', { type: 'button', class: 'secondary', onClick: returnDialog }, 'Return for corrections'))));
        } else if (office && roster.state.status === 'published') {
            show(actions, el('div', { class: 'card workflow-actions' }, el('p', null, 'Results are published. Unpublishing hides them from parents and returns the class to office review; teachers stay locked until the office returns it for corrections.'),
                el('button', { type: 'button', class: 'secondary', onClick: () => transition('unpublish') }, 'Unpublish results')));
        } else if (editable()) show(actions, el('div', { class: 'card workflow-actions' }, el('p', null, 'Finish and save every student, then send the class to the school office. Submission locks teacher edits until the office returns it.'), el('button', { type: 'button', disabled: busy || !roster.students?.length || !roster.subjects_expected, dataset: { unavailable: String(!roster.students?.length || !roster.subjects_expected) }, onClick: () => transition('submit') }, 'Submit class for review')));
        else if (office) show(actions, el('p', { class: 'notice' }, 'Waiting for the assigned class teacher to submit. Office staff cannot alter subject marks.'));
    }
    function returnDialog() {
        const note = el('textarea', { rows: 4, maxlength: 2000, required: true });
        const form = el('form', { onSubmit: e => { e.preventDefault(); if (note.value.trim()) { modal.close(); transition('return', note.value.trim()); } } }, Field('Tell the class teacher what to correct', note), el('button', { type: 'submit' }, 'Return class'));
        const modal = Modal({ title: 'Return for corrections', children: form }); note.focus();
    }
    async function transition(action, note = '') {
        if (busy || !roster) return;
        if (dirty) { tell('Save the current student’s changes before submitting the class.', true); return; }
        const confirmation = action === 'publish'
            ? { title: 'Approve and publish this class?', message: 'I have reviewed the marks and Principal’s remarks and consent to releasing these results to linked parents. To change a published result later, the office must unpublish it first.', confirmText: 'I approve — publish' }
            : action === 'unpublish'
                ? { title: 'Unpublish this class’s results?', message: 'Hide these results from parent accounts immediately and return them to office review. Existing marks and remarks are preserved. Teacher editing stays locked unless the office returns the class for corrections. Copies already downloaded or printed cannot be recalled.', confirmText: 'Unpublish results now' }
                : { title: 'Submit the complete class?', message: 'The server will check every student’s subjects and individual remark. Teacher editing will be locked during office review.', confirmText: 'Submit for review' };
        if (action !== 'return' && !await confirmAction(confirmation)) return;
        busy = true; syncControls();
        try {
            const result = await request('/result/workflow/transition', 'POST', { class_id: Number(scope.class_id), session_id: Number(scope.session_id), term_id: Number(scope.term_id), version: roster.state.version, action, note });
            tell(result.message); await loadRoster();
        } catch (error) { tell(error.message, true); }
        finally { busy = false; syncControls(); }
    }
    async function init() {
        busy = true; syncControls();
        try {
            [context, sessions] = await Promise.all([request('/result/workflow/context'), request('/result/sessions')]);
            sessions = Array.isArray(sessions) ? sessions : sessions.sessions || [];
            // Historical returned cohorts remain available to their assigned class teacher.
            show(classSelect, option('', 'Select class'), context.classes.map(c => option(c.id, c.name)));
            show(sessionSelect, option('', 'Select session'), sessions.map(s => option(s.id, s.name)));
            const linked = new URLSearchParams(window.location.search);
            classSelect.value = String(context.classes.find(c => String(c.id) === linked.get('class_id'))?.id || context.classes[0]?.id || '');
            sessionSelect.value = String(sessions.find(s => String(s.id) === linked.get('session_id'))?.id || sessions.find(s => s.status === 'active')?.id || sessions[0]?.id || '');
            if (sessionSelect.value) await loadTerms();
            if (terms.some(t => String(t.id) === linked.get('term_id'))) termSelect.value = linked.get('term_id');
            scope = { class_id: classSelect.value, session_id: sessionSelect.value, term_id: termSelect.value }; await loadRoster();
            if (!context.classes.length) tell(office ? 'No classes are configured yet.' : 'No class-teacher assignment. Your assigned subjects and own attendance are available from the navigation.');
        } catch (error) { tell([error.message, el('button', { type: 'button', class: 'secondary', onClick: init }, 'Retry')], true); }
        finally { busy = false; syncControls(); }
    }
    init();
}
