/** The one score-entry sheet. A teacher enters CA and exam marks for the
 * class-subject pairs they are assigned to -- one teacher may hold several
 * subjects, and a class teacher assigned a subject enters that subject's
 * marks here too. The pickers are built only from the caller's own
 * assignments, and the server re-checks every subject before writing.
 * Marks stay in the page until the server confirms a save. */
import { el, frag, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { confirmAction, ErrorNotice, Field, Notice } from '../core/ui.js';
import { gradeFor, remarkFor, scoresValid } from '../core/scoring.js';

export function mountScoreEntry(container) {
    let assignments = [], session = null, terms = [], classID = '', subjectID = '', termID = '';
    let rows = [], published = false, loading = true, saving = false, error = '', message = '';
    let sheetController = null;
    const noticeHost = place();
    const contextNote = place();
    const sheetHost = place();
    const sessionInput = el('input', { readOnly: true, value: 'Not configured' });
    const termSelect = el('select', { onChange: e => change(() => { termID = e.target.value; }, () => { e.target.value = termID; }) });
    const classSelect = el('select', { onChange: e => change(() => { classID = e.target.value; subjectID = ''; }, () => { e.target.value = classID; }) });
    const subjectSelect = el('select', { onChange: e => change(() => { subjectID = e.target.value; }, () => { e.target.value = subjectID; }) });
    const fieldset = el('fieldset', null, el('legend', { class: 'sr-only' }, 'Select score sheet'),
        el('div', { class: 'form-grid' },
            Field('Academic session', sessionInput, 'Teacher score entry uses the active academic session.'),
            Field('Term', termSelect), Field('Assigned class', classSelect), Field('Assigned subject', subjectSelect)));

    const isDirty = () => rows.some(row => row.dirty);
    const leaveGuard = event => { event.preventDefault(); event.returnValue = ''; };
    let guarding = false;
    function syncGuard() {
        const dirty = isDirty();
        if (dirty && !guarding) window.addEventListener('beforeunload', leaveGuard);
        if (!dirty && guarding) window.removeEventListener('beforeunload', leaveGuard);
        guarding = dirty;
    }
    async function change(action, revert) {
        if (isDirty() && !await confirmAction({ title: 'Discard unsaved marks?', message: 'Discard your unsaved marks and change the selection?', confirmText: 'Discard marks', cancelText: 'Keep editing' })) { revert(); return; }
        rows = [];
        message = '';
        action();
        syncGuard();
        paintChoices();
        loadSheet();
    }
    const paintNotices = () => show(noticeHost, error ? ErrorNotice(error) : null, message ? Notice(message) : null);
    function paintChoices() {
        const classes = assignments.filter((a, i, all) => all.findIndex(b => b.class_id === a.class_id) === i);
        const subjects = assignments.filter(a => String(a.class_id) === classID);
        sessionInput.value = session?.name || 'Not configured';
        termSelect.replaceChildren(el('option', { value: '' }, 'Select term'), ...terms.map(t => el('option', { value: t.id }, t.name)));
        termSelect.value = termID;
        classSelect.replaceChildren(el('option', { value: '' }, 'Select class'), ...classes.map(a => el('option', { value: a.class_id }, a.class_name)));
        classSelect.value = classID;
        subjectSelect.replaceChildren(el('option', { value: '' }, 'Select subject'), ...subjects.map(a => el('option', { value: a.subject_id }, a.subject_name)));
        subjectSelect.value = subjectID;
        fieldset.disabled = loading || saving;
        show(contextNote,
            !loading && !assignments.length ? Notice('No classes or subjects have been assigned to you. Contact an administrator.') : null,
            error && !isDirty() ? el('button', { class: 'secondary', type: 'button', onClick: loadContext }, 'Reload academic context') : null);
    }
    function rowCells(row) {
        const complete = row.ca !== '' && row.exam !== '';
        const total = Math.round((Number(row.ca) + Number(row.exam)) * 100) / 100;
        return { complete, total: complete ? Number(total.toFixed(2)) : '—', grade: complete ? gradeFor(total) : '—', remark: complete ? remarkFor(gradeFor(total)) : '—', status: row.dirty ? 'Unsaved' : complete ? 'Saved' : 'Unentered' };
    }
    let saveAllButton = null, unsavedLine = null;
    function paintCounts() {
        const dirty = rows.filter(r => r.dirty).length;
        if (unsavedLine) unsavedLine.textContent = published ? 'Published results · editing is locked.' : `${dirty} unsaved row${dirty === 1 ? '' : 's'} · local previews only.`;
        if (saveAllButton) {
            saveAllButton.disabled = !isDirty() || saving || published;
            saveAllButton.textContent = saving ? 'Saving…' : `Save All${dirty ? ` (${dirty})` : ''}`;
        }
    }
    function scoreRow(row) {
        const totalCell = el('td'), gradeCell = el('td'), remarkCell = el('td'), statusCell = el('td');
        const saveButton = el('button', { class: 'secondary', type: 'button', 'aria-label': `Save marks for ${row.name}`, disabled: published || saving || !row.dirty, onClick: () => save([row]) }, 'Save');
        const refresh = () => {
            const cells = rowCells(row);
            totalCell.textContent = cells.total; gradeCell.textContent = cells.grade; remarkCell.textContent = cells.remark; statusCell.textContent = cells.status;
            saveButton.disabled = published || saving || !row.dirty;
        };
        const input = (field, max, label) => el('input', { type: 'number', min: 0, max, step: '0.01', value: row[field], 'aria-label': `${label} for ${row.name}`, placeholder: 'Unentered', disabled: published || saving, onInput: e => {
            row[field] = e.target.value;
            row.dirty = true;
            if (message) { message = ''; paintNotices(); }
            refresh();
            paintCounts();
            syncGuard();
        } });
        refresh();
        return el('tr', null, el('th', { scope: 'row' }, row.name), el('td', null, row.reg_number), el('td', null, input('ca', 30, 'CA')), el('td', null, input('exam', 70, 'Exam')), totalCell, gradeCell, remarkCell, statusCell, el('td', null, saveButton));
    }
    function paintSheet() {
        const subjectName = assignments.find(a => String(a.class_id) === classID && String(a.subject_id) === subjectID)?.subject_name;
        saveAllButton = unsavedLine = null;
        if (loading) { show(sheetHost, el('p', { role: 'status' }, 'Loading score sheet…')); return; }
        if (!classID || !subjectID || !termID) { show(sheetHost); return; }
        unsavedLine = document.createTextNode('');
        saveAllButton = el('button', { class: 'save-all', type: 'button', onClick: () => save(rows.filter(r => r.dirty)) }, saving ? 'Saving…' : 'Save All');
        show(sheetHost, frag(
            el('div', { class: 'score-entry-toolbar' },
                el('div', { class: 'notice score-entry-unsaved' }, unsavedLine, el('p', null, 'Blank means unentered; an intentional zero is valid. Server confirmation is required before marks are saved.')),
                saveAllButton),
            el('section', { class: 'card' },
                el('h2', null, `${subjectName} · score sheet`),
                el('p', null, 'CA 0–30 · Exam 0–70 · Total 0–100'),
                rows.length === 0 ? el('p', null, 'No active students found for this selection.') : el('div', { class: 'table-scroll', role: 'region', 'aria-label': 'Student score sheet', tabindex: 0 }, el('table', null,
                    el('thead', null, el('tr', null, ['Student', 'Reg No', 'CA / 30', 'Exam / 70', 'Total', 'Grade', 'Remark', 'Status', 'Save'].map(label => el('th', { scope: 'col' }, label)))),
                    el('tbody', null, rows.map(scoreRow)))))));
        paintCounts();
    }
    function paintAll() { paintNotices(); paintChoices(); paintSheet(); syncGuard(); }

    async function save(selected) {
        if (saving || published || !session) return;
        error = '';
        message = '';
        if (selected.length === 0) { paintNotices(); return; }
        const invalid = selected.find(row => !scoresValid(row.ca, row.exam));
        if (invalid) {
            error = `Enter CA (0–30) and exam (0–70) for ${invalid.name}. Blank marks are not zero.`;
            paintNotices();
            return;
        }
        saving = true;
        paintAll();
        try {
            await request('/result/save-batch', 'POST', { class_id: Number(classID), session_id: session.id, term_id: Number(termID), entries: selected.map(row => ({ student_id: row.id, subject_id: Number(subjectID), ca_score: Number(row.ca), exam_score: Number(row.exam) })) });
            selected.forEach(row => { row.dirty = false; });
            message = `${selected.length} row${selected.length === 1 ? '' : 's'} saved successfully.`;
        } catch (err) {
            error = err.message; // entries stay on screen: a failed save loses nothing
        }
        saving = false;
        paintAll();
    }
    async function loadSheet() {
        sheetController?.abort();
        if (!classID || !subjectID || !termID || !session) { paintAll(); return; }
        const current = new AbortController();
        sheetController = current;
        loading = true;
        error = '';
        message = '';
        rows = [];
        paintAll();
        try {
            const name = assignments.find(a => String(a.class_id) === classID)?.class_name || '';
            const query = new URLSearchParams({ class: name, subject_id: subjectID, session_id: String(session.id), term_id: termID });
            const data = await request(`/result/students-for-class?${query}`, 'GET', undefined, current.signal);
            if (sheetController !== current) return;
            if (data.students !== null && !Array.isArray(data.students)) throw new Error('The server did not return a score sheet.');
            published = data.published;
            rows = (data.students || []).map(row => ({ ...row, ca: row.grade ? String(row.ca_score) : '', exam: row.grade ? String(row.exam_score) : '', dirty: false }));
        } catch (err) {
            if (err.name === 'AbortError' || sheetController !== current) return;
            error = err.message;
        }
        loading = false;
        paintAll();
    }
    async function loadContext() {
        loading = true;
        error = '';
        paintAll();
        try {
            const [mine, current] = await Promise.all([request('/result/my-assignments'), request('/academic/current')]);
            if (!current.session) throw new Error('No active academic session is configured. Contact the school office.');
            const list = await request(`/result/terms?session_id=${current.session.id}`);
            assignments = mine.assignments || [];
            const query = new URLSearchParams(window.location.search);
            const chosen = assignments.find(item => String(item.class_id) === query.get('class_id') && String(item.subject_id) === query.get('subject_id'));
            if (chosen) { classID = String(chosen.class_id); subjectID = String(chosen.subject_id); }
            session = current.session;
            terms = list || [];
            termID = String(current.term?.id || '');
        } catch (err) {
            error = err.message;
        }
        loading = false;
        paintAll();
        loadSheet();
    }
    show(container, el('div', { class: 'stack' },
        el('p', null, 'Enter CA and exam marks for your assigned class–subject pairs. A teacher may be assigned more than one subject — each appears in the subject list for its class.'),
        noticeHost,
        el('section', { class: 'card' }, el('h2', null, 'Assigned academic context'), fieldset, contextNote),
        sheetHost,
        el('div', { class: 'notice' }, el('strong', null, 'Grade scale'), el('p', null, 'A ≥75 Excellent · B ≥65 Very Good · C ≥55 Good · D ≥40 Pass · E <40 Fail. Saving a batch is all-or-nothing; failed requests retain your entries.'))));
    loadContext();
}
