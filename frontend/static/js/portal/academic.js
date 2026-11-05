/** A teacher's class work: roster, register, continuous assessment, review and publication. */
import { el, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Field, Notice } from '../core/ui.js';
import { actionButton, createActionButton } from '../components/action-button.js';

const contents = place;
const banner = (title, text, actions) => el('div', { class: 'section-header-banner' }, el('div', null, el('h2', null, title), el('p', null, text)), actions || null);
const today = () => new Date().toISOString().split('T')[0];

/** A small dialog over the page; Escape and the backdrop close it. */
function overlay(modalClass, labelledBy, build) {
    const close = () => { backdrop.remove(); document.removeEventListener('keydown', onEscape); };
    const onEscape = event => { if (event.key === 'Escape') close(); };
    const box = el('div', { class: modalClass, role: 'dialog', 'aria-labelledby': labelledBy, onClick: event => event.stopPropagation() });
    const backdrop = el('div', { class: 'attendance-modal-backdrop', onClick: close }, box);
    build(box, close);
    (document.querySelector('.stack') || document.body).append(backdrop);
    document.addEventListener('keydown', onEscape);
    return { box, close };
}

export function mountTeacherMyClass(container) {
    let search = '', data = null;
    const rows = el('tbody');
    function paintRows() {
        const needle = search.toLowerCase();
        const list = (data?.students || []).filter(s => s.full_name.toLowerCase().includes(needle) || s.reg_number.toLowerCase().includes(needle));
        show(rows, list.length === 0
            ? el('tr', null, el('td', { colspan: 6, style: { textAlign: 'center', padding: '24px' } }, 'No students found matching your search.'))
            : list.map(s => el('tr', null,
                el('td', null, el('strong', null, s.full_name)),
                el('td', null, el('code', null, s.reg_number)),
                el('td', null, s.class),
                el('td', null, s.gender || '—'),
                el('td', null, el('span', { class: `status-badge status-${s.status}` }, s.status)),
                el('td', null, el('a', { href: `/teacher/ca?student_id=${s.id}`, class: 'table-action-link' }, 'Enter CA Score')))));
    }
    show(container, el('p', { role: 'status' }, 'Loading your assigned class roster…'));
    request('/teacher/my-class').then(result => {
        data = result;
        if (!data) { show(container, Notice('You are not currently assigned as a Class Teacher.')); return; }
        show(container, el('div', { class: 'stack' },
            banner(`MY CLASS — ${data.class_name}`, `${data.student_count} registered active students under your care.`,
                el('div', { class: 'header-actions' }, el('a', { href: '/teacher/attendance', class: 'secondary-action-btn' }, 'Record Attendance →'), el('a', { href: '/teacher/ca-review', class: 'secondary-action-btn' }, 'Class CA Review →'))),
            el('section', { class: 'card' },
                el('div', { class: 'search-filter-row' }, Field('Search Students', el('input', { type: 'search', placeholder: 'Filter by name or registration number…', onInput: e => { search = e.target.value; paintRows(); } }))),
                el('div', { class: 'table-scroll' }, el('table', { class: 'roster-table', 'aria-label': `Students in ${data.class_name}` },
                    el('thead', null, el('tr', null, ['Student Name', 'Reg Number', 'Class', 'Gender', 'Status', 'Action'].map(h => el('th', null, h)))), rows)))));
        paintRows();
    }).catch(error => show(container, ErrorNotice(error.message || 'Failed to load My Class')));
}

export function mountTeacherAttendance(container) {
    let date = today(), period = 'morning', className = '', classID = 0, students = [], statuses = {}, loading = true, saving = false, controller = null;
    const noticeHost = contents(), tableHost = contents(), headline = el('p');
    const submitHost = el('div', { class: 'form-submit-row', style: { marginTop: '20px' } });
    const setNotice = (message, error) => show(noticeHost, error ? ErrorNotice(error) : null, message ? Notice(message) : null);

    function paintHeadline() { headline.textContent = `Record student attendance twice daily for your assigned class (${className || 'My Class'}).`; }
    function paintSubmit() {
        show(submitHost, createActionButton({ className: 'primary-gold-btn', disabled: saving || loading || students.length === 0, text: saving ? 'Saving Attendance…' : `Save ${period === 'morning' ? 'Morning' : 'Closing'} Attendance` }));
    }
    function paintTable() {
        show(tableHost, loading ? el('p', { role: 'status' }, 'Loading student roster…') : students.length === 0 ? el('p', null, 'No active students found in this class.')
            : el('div', { class: 'table-scroll' }, el('table', { class: 'attendance-marking-table', 'aria-label': 'Student attendance register' },
                el('thead', null, el('tr', null, el('th', null, '#'), el('th', null, 'Student Name'), el('th', null, 'Registration Number'), el('th', { style: { textAlign: 'center' } }, 'Present'), el('th', { style: { textAlign: 'center' } }, 'Absent'))),
                el('tbody', null, students.map((s, index) => {
                    const radio = (value, label, indicator) => el('td', { style: { textAlign: 'center' } }, el('label', { class: 'radio-label' },
                        el('input', { type: 'radio', name: `status-${s.student_id}`, value, checked: statuses[s.student_id] === value, onChange: () => { statuses[s.student_id] = value; } }),
                        el('span', { class: indicator }, label)));
                    return el('tr', null, el('td', null, index + 1), el('td', null, el('strong', null, s.full_name)), el('td', null, el('code', null, s.reg_number)), radio('present', 'Present', 'present-indicator'), radio('absent', 'Absent', 'absent-indicator'));
                })))));
        paintSubmit();
    }
    async function load() {
        controller?.abort();
        const current = new AbortController();
        controller = current;
        loading = true;
        setNotice();
        paintTable();
        try {
            const result = await request(`/teacher/attendance/records?date=${date}&period=${period}`, 'GET', undefined, current.signal);
            if (controller !== current) return;
            classID = result.class_id;
            className = result.class_name;
            students = result.students || [];
            statuses = {};
            for (const s of students) statuses[s.student_id] = s.status === 'absent' ? 'absent' : 'present';
            paintHeadline();
        } catch (error) {
            if (error.name === 'AbortError' || controller !== current) return;
            setNotice('', error.message || 'Failed to load attendance records');
        }
        loading = false;
        paintTable();
    }
    const form = el('form', { onSubmit: async event => {
        event.preventDefault();
        if (saving || !classID) return;
        saving = true;
        setNotice();
        paintSubmit();
        try {
            await request('/teacher/attendance/save', 'POST', { class_id: classID, date, period, records: students.map(s => ({ student_id: s.student_id, status: statuses[s.student_id] || 'present' })) });
            setNotice(`Attendance for ${className} (${period} session) saved successfully.`);
        } catch (error) {
            setNotice('', error.message || 'Failed to save attendance');
        }
        saving = false;
        paintSubmit();
    } },
        el('div', { class: 'attendance-control-toolbar' },
            Field('Attendance Date', el('input', { type: 'date', value: date, max: today(), required: true, onChange: e => { date = e.target.value; load(); } })),
            Field('Attendance Session', el('select', { value: period, onChange: e => { period = e.target.value; load(); } }, el('option', { value: 'morning' }, '🌅 Morning Attendance'), el('option', { value: 'closing' }, '🌇 Closing Attendance')))),
        tableHost, submitHost);
    paintHeadline();
    show(container, el('div', { class: 'stack' },
        el('div', { class: 'section-header-banner' }, el('div', null, el('h2', null, 'DAILY ATTENDANCE MANAGEMENT'), headline)),
        noticeHost, el('section', { class: 'card' }, form)));
    load();
}

function openCAEntry(student, selectedClass) {
    let subjects = [];
    const scores = {};
    const notices = contents(), body = contents();
    const setNotice = (message, error) => show(notices, error ? ErrorNotice(error) : null, message ? Notice(message) : null);
    async function saveScore(subject, input, button) {
        setNotice();
        input.disabled = button.disabled = true;
        button.textContent = 'Saving…';
        const score = scores[subject.subject_id] ?? 0;
        try {
            await request('/teacher/ca/save', 'POST', { student_id: student.id, class_id: selectedClass.id, subject_id: subject.subject_id, ca_score: score });
            subject.ca_score = score;
            subject.has_score = true;
            setNotice(`CA score for ${subject.subject_name} saved successfully.`);
        } catch (error) {
            setNotice('', error.message || 'Failed to save CA score');
        }
        input.disabled = button.disabled = false;
        button.textContent = 'Save';
    }
    function subjectCard(sub) {
        const input = el('input', { id: `ca-score-${sub.subject_id}`, type: 'number', min: 0, max: 30, step: 0.5, disabled: !sub.is_editable, value: scores[sub.subject_id] ?? '', onInput: e => { scores[sub.subject_id] = parseFloat(e.target.value) || 0; } });
        const button = sub.is_editable ? el('button', { type: 'button', class: 'save-ca-score-btn', onClick: () => saveScore(sub, input, button) }, 'Save') : null;
        return el('div', { class: `subject-ca-card ${sub.is_editable ? 'editable' : 'readonly'}` },
            el('div', { class: 'subject-info' }, el('strong', null, sub.subject_name), el('span', { class: 'permission-tag' }, sub.is_editable ? 'Editable' : 'Read Only')),
            el('div', { class: 'subject-score-input-group' }, el('label', { for: `ca-score-${sub.subject_id}` }, 'CA Score (Max 30):'), input, button),
            sub.entered_by ? el('small', { class: 'entered-by-text' }, `Recorded by: ${sub.entered_by}`) : null);
    }
    overlay('ca-entry-modal', 'ca-modal-title', (box, close) => {
        box.append(
            el('div', { class: 'day-modal-header' },
                el('div', null, el('h4', { id: 'ca-modal-title' }, 'Student CA Score Entry'), el('p', { class: 'ca-student-sub' }, `${student.full_name} · `, el('code', null, student.reg_number), ` · ${selectedClass.name}`)),
                el('button', { type: 'button', class: 'day-modal-close', 'aria-label': 'Close', onClick: close }, '✕')),
            el('div', { class: 'ca-modal-body' }, notices, body));
    });
    show(body, el('p', { role: 'status' }, 'Loading subject continuous assessment entries…'));
    request(`/teacher/ca/student-entry?student_id=${student.id}&class_id=${selectedClass.id}`).then(result => {
        subjects = result.subjects || [];
        for (const s of subjects) scores[s.subject_id] = s.ca_score;
        show(body, el('div', { class: 'subjects-ca-list' }, subjects.map(subjectCard)));
    }).catch(error => { show(body); setNotice('', error.message || 'Failed to load student subjects'); });
}

export function mountTeacherCA(container) {
    let classes = [], selected = null, students = [], loadingClasses = true, loadingStudents = false;
    const errorHost = contents(), tilesHost = contents(), studentsHost = contents();
    function paintTiles() {
        show(tilesHost, loadingClasses ? el('p', { role: 'status' }, 'Loading configured classes…') : el('div', { class: 'class-cards-grid' }, classes.map(c =>
            el('button', { type: 'button', class: `ca-class-tile ${selected?.id === c.id ? 'active' : ''}`, onClick: () => selectClass(c) },
                el('span', { class: 'tile-title' }, c.name),
                el('span', { class: 'tile-badge' }, `${c.student_count} Students`),
                c.is_my_class ? el('span', { class: 'my-class-pill' }, 'My Class') : null,
                c.has_subject_assignment ? el('span', { class: 'assigned-pill' }, 'Assigned Subject') : null))));
    }
    function paintStudents() {
        if (!selected) { show(studentsHost); return; }
        show(studentsHost, el('section', { class: 'card' },
            el('div', { class: 'section-header-row' }, el('h3', null, `CONTINUOUS ASSESSMENT — Selected Class: ${selected.name}`), el('span', { class: 'badge' }, `${students.length} Students`)),
            loadingStudents ? el('p', { role: 'status' }, 'Loading student list…') : students.length === 0 ? el('p', null, `No registered students found in ${selected.name}.`)
                : el('div', { class: 'table-scroll' }, el('table', { class: 'ca-students-table', 'aria-label': `Students in ${selected.name}` },
                    el('thead', null, el('tr', null, ['Student Name', 'Reg Number', 'Action'].map(h => el('th', null, h)))),
                    el('tbody', null, students.map(s => el('tr', null, el('td', null, el('strong', null, s.full_name)), el('td', null, el('code', null, s.reg_number)),
                        el('td', null, el('button', { type: 'button', class: 'enter-ca-btn secondary', onClick: () => openCAEntry(s, selected) }, 'Enter CA Score')))))))));
    }
    async function selectClass(c) {
        selected = c;
        loadingStudents = true;
        show(errorHost);
        paintTiles();
        paintStudents();
        try {
            students = (await request(`/teacher/ca/students?class_id=${c.id}`)).students || [];
        } catch (error) {
            show(errorHost, ErrorNotice(error.message || 'Failed to load class students'));
        }
        loadingStudents = false;
        paintStudents();
    }
    show(container, el('div', { class: 'stack' },
        banner('CONTINUOUS ASSESSMENT (CA) MANAGEMENT', 'Select a class to record or review continuous assessment scores.'),
        errorHost,
        el('section', { class: 'card' }, el('h3', null, 'Select Class'), tilesHost),
        studentsHost));
    paintTiles();
    request('/teacher/ca/classes').then(result => { classes = result || []; }).catch(error => show(errorHost, ErrorNotice(error.message || 'Failed to load classes'))).finally(() => { loadingClasses = false; paintTiles(); });
}

export function mountTeacherCAReview(container) {
    let categories = [], selected = '', className = '', loading = true;
    const headline = el('h2', null, 'CLASS CA REVIEW — My Class');
    const errorHost = contents(), tabs = el('div', { class: 'subject-category-tabs', role: 'tablist' }), card = el('section', { class: 'card' });
    function paint() {
        headline.textContent = `CLASS CA REVIEW — ${className || 'My Class'}`;
        show(tabs, categories.map(cat => el('button', { type: 'button', role: 'tab', 'aria-selected': String(selected === cat.subject_name), class: `subject-tab ${selected === cat.subject_name ? 'active' : ''}`, onClick: () => { selected = cat.subject_name; paint(); } }, cat.subject_name)));
        const active = categories.find(c => c.subject_name === selected);
        show(card, el('h3', null, `${className} — ${selected}`),
            loading ? el('p', { role: 'status' }, `Loading CA records for ${selected}…`) : !active || active.records.length === 0 ? el('p', null, 'No student records found for this subject.')
                : el('div', { class: 'table-scroll' }, el('table', { class: 'ca-review-table', 'aria-label': `CA records for ${selected}` },
                    el('thead', null, el('tr', null, ['Student Name', 'Reg Number', 'CA Score', 'Exam Score', 'Total', 'Grade', 'Entered By', 'Action'].map(h => el('th', null, h)))),
                    el('tbody', null, active.records.map(rec => el('tr', null,
                        el('td', null, el('strong', null, rec.full_name)), el('td', null, el('code', null, rec.reg_number)), el('td', null, el('strong', null, rec.ca_score)),
                        el('td', null, rec.exam_score || '—'), el('td', null, rec.total_score || '—'), el('td', null, el('span', { class: 'grade-badge' }, rec.grade || '—')), el('td', null, rec.entered_by),
                        el('td', null, el('a', { href: `/teacher/result-prep?student_id=${rec.student_id}&subject=${encodeURIComponent(selected)}`, class: 'send-to-result-link' }, 'Send to Result Sheet →'))))))));
    }
    show(container, el('div', { class: 'stack' },
        el('div', { class: 'section-header-banner' }, el('div', null, headline, el('p', null, 'Review continuous assessment marks submitted by subject teachers, categorized by subject.'))),
        errorHost, tabs, card));
    paint();
    request('/teacher/ca/class-review').then(result => {
        className = result.class_name;
        categories = result.categories || [];
        if (categories.length) selected = categories[0].subject_name;
    }).catch(error => show(errorHost, ErrorNotice(error.message || 'Failed to load class CA review'))).finally(() => { loading = false; paint(); });
}

export function mountTeacherResultPrep(container) {
    show(container, el('div', { class: 'stack' },
        banner('RESULT SHEET PREPARATION', 'Review imported CA components, examination scores, and calculated term totals.'),
        el('section', { class: 'card' },
            el('h3', null, 'Prepared Class Results (Drafts)'),
            el('p', null, 'Saving prepared result sheets creates drafts for administrative verification and ranking. Results are not visible to students or parents until explicitly released via ', el('strong', null, 'Publish Results'), '.'),
            el('div', { class: 'form-submit-row', style: { marginTop: '20px' } }, el('a', { href: '/teacher/publish-results', class: 'primary-gold-btn' }, 'Go to Publish Results →')))));
}

export function mountTeacherPublishResults(container) {
    let classID = 0, className = '', sessionID = 0, termID = 0, sessionName = '', termName = '', notifySMS = false, publishing = false;
    const noticeHost = contents(), checklist = el('ul', { class: 'requirements-checklist', style: { margin: '16px 0' } }), subtitle = el('p'), publishHost = el('div', { class: 'form-submit-row' });
    const setNotice = (message, error) => show(noticeHost, error ? ErrorNotice(error) : null, message ? Notice(message) : null);
    const item = (...children) => el('li', null, el('span', { class: 'check-icon', 'aria-hidden': 'true' }, '✓'), ' ', ...children);
    function paint() {
        subtitle.textContent = `Authorize and release official term results for ${className || 'your assigned class'}.`;
        show(checklist,
            item('Assigned Class: ', el('strong', null, className || 'Loading…')),
            item('Academic Session: ', el('strong', null, sessionName || 'Loading…')),
            item('Academic Term: ', el('strong', null, termName || 'Loading…')),
            item('All Continuous Assessment components imported'),
            item('Student score calculations finalized'));
        show(publishHost, createActionButton({ type: 'button', className: 'primary-gold-btn', text: `Publish Results for ${className}`, disabled: publishing || !classID || !sessionID || !termID, onClick: askToPublish }));
    }
    function askToPublish() {
        overlay('attendance-day-modal confirmation-modal', 'confirm-modal-title', (box, close) => {
            const yes = createActionButton({ type: 'button', className: 'primary-gold-btn', text: 'Yes, Publish Results Now', onClick: publish });
            actionButton(yes);
            async function publish() {
                if (publishing || !classID || !sessionID || !termID) return;
                publishing = true;
                yes.disabled = true;
                setNotice();
                try {
                    await request('/result/publish', 'POST', { class_id: classID, session_id: sessionID, term_id: termID, notify_sms: notifySMS });
                    setNotice(`Results for ${className} (${sessionName} · ${termName}) published successfully!`);
                } catch (error) {
                    setNotice('', error.message || 'Failed to publish results');
                }
                publishing = false;
                close();
            }
            box.append(
                el('div', { class: 'day-modal-header' }, el('h4', { id: 'confirm-modal-title' }, 'Confirm Result Publication'), el('button', { type: 'button', class: 'day-modal-close', 'aria-label': 'Close', onClick: close }, '✕')),
                el('div', { class: 'day-modal-body' },
                    el('p', null, 'Are you sure you want to publish the official results for ', el('strong', null, className), ` (${sessionName} · ${termName})?`),
                    el('p', { style: { color: '#b91c1c', fontSize: '0.88rem' } }, 'Published results will immediately become visible to eligible students and parents.'),
                    el('div', { class: 'modal-actions', style: { display: 'flex', gap: '12px', marginTop: '20px' } }, yes, el('button', { type: 'button', class: 'secondary', onClick: close }, 'Cancel'))));
        });
    }
    show(container, el('div', { class: 'stack' },
        el('div', { class: 'section-header-banner' }, el('div', null, el('h2', null, 'PUBLISH CLASS RESULTS'), subtitle)),
        noticeHost,
        el('section', { class: 'card' },
            el('h3', null, 'Publication Verification Checklist'),
            checklist,
            el('div', { class: 'sms-notify-checkbox', style: { margin: '18px 0' } }, el('label', null, el('input', { type: 'checkbox', onChange: e => { notifySMS = e.target.checked; } }), el('span', null, ' Send SMS text alert to parents upon publication'))),
            publishHost)));
    paint();
    request('/teacher/my-class').then(result => { classID = result.class_id; className = result.class_name; paint(); }).catch(error => setNotice('', error.message || 'You must be a Class Teacher to publish results'));
    request('/academic/current').then(result => {
        if (result.session) { sessionID = result.session.id; sessionName = result.session.name; }
        if (result.term) { termID = result.term.id; termName = result.term.name; }
        paint();
    }).catch(error => setNotice('', error.message));
}
