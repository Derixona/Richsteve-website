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
                el('td', null, el('a', { href: '/teacher/score-entry', class: 'table-action-link' }, 'Enter Scores')))));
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
    let historyMonth = date.slice(0, 7), historyOffset = 0, historyLoading = false, historyController = null;
    const historyHost = contents();
    const historyMonthInput = el('input', { type: 'month', value: historyMonth, required: true, onChange: () => {
        if (!/^\d{4}-\d{2}$/.test(historyMonthInput.value)) return;
        historyMonth = historyMonthInput.value;
        historyOffset = 0;
        loadHistory();
    } });
    async function loadHistory() {
        historyController?.abort();
        if (!classID) { show(historyHost, Notice('Attendance history will appear once your assigned class is loaded.')); return; }
        const current = new AbortController();
        historyController = current;
        historyLoading = true;
        show(historyHost, el('p', { role: 'status' }, 'Loading saved attendance…'));
        try {
            const result = await request(`/teacher/attendance/history?class_id=${classID}&month=${historyMonth}&offset=${historyOffset}`, 'GET', undefined, current.signal);
            if (historyController !== current) return;
            const records = result.records || [];
            const go = offset => { if (historyLoading) return; historyOffset = offset; loadHistory(); };
            show(historyHost, records.length ? el('div', { class: 'table-scroll' },
                el('table', { class: 'attendance-marking-table', 'aria-label': 'Saved student attendance history' },
                    el('thead', null, el('tr', null, ['Date', 'Session', 'Student Name', 'Registration Number', 'Status', 'Last Saved'].map(h => el('th', null, h)))),
                    el('tbody', null, records.map(rec => el('tr', null,
                        el('td', null, rec.date), el('td', null, rec.period === 'morning' ? 'Morning' : 'Closing'),
                        el('td', null, rec.full_name), el('td', null, rec.reg_number),
                        el('td', null, rec.status === 'present' ? 'Present' : 'Absent'),
                        el('td', null, new Date(rec.marked_at).toLocaleString()))))))
                : el('p', null, 'No saved attendance records for this month.'),
                el('div', { class: 'actions' },
                    el('button', { type: 'button', class: 'secondary', disabled: historyOffset === 0, onClick: () => go(Math.max(0, historyOffset - result.page_size)) }, 'Previous'),
                    el('span', { role: 'status' }, records.length ? `Records ${historyOffset + 1}–${historyOffset + records.length}` : '0 records'),
                    el('button', { type: 'button', class: 'secondary', disabled: !result.has_more, onClick: () => go(historyOffset + result.page_size) }, 'Next')));
        } catch (error) {
            if (error.name === 'AbortError' || historyController !== current) return;
            show(historyHost, ErrorNotice(error.message || 'Failed to load attendance history'),
                el('button', { type: 'button', class: 'secondary', onClick: loadHistory }, 'Retry history'));
        } finally {
            if (historyController === current) historyLoading = false;
        }
    }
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
                        el('input', { type: 'radio', name: `status-${s.student_id}`, value, required: true, disabled: saving, checked: statuses[s.student_id] === value, onChange: () => { statuses[s.student_id] = value; } }),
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
        classID = 0;
        students = [];
        statuses = {};
        setNotice();
        paintTable();
        try {
            const result = await request(`/teacher/attendance/records?date=${date}&period=${period}`, 'GET', undefined, current.signal);
            if (controller !== current) return;
            classID = result.class_id;
            className = result.class_name;
            students = result.students || [];
            statuses = {};
            // No default selections, including when editing a previously saved register.
            paintHeadline();
            loadHistory();
        } catch (error) {
            if (error.name === 'AbortError' || controller !== current) return;
            setNotice('', error.message || 'Failed to load attendance records');
        }
        loading = false;
        paintTable();
    }
    const dateInput = el('input', { type: 'date', value: date, max: today(), required: true, onChange: e => { if (saving || !e.target.value) return; date = e.target.value; load(); } });
    const periodInput = el('select', { value: period, onChange: e => { if (saving) return; period = e.target.value; load(); } }, el('option', { value: 'morning' }, '🌅 Morning Attendance'), el('option', { value: 'closing' }, '🌇 Closing Attendance'));
    const form = el('form', { onSubmit: async event => {
        event.preventDefault();
        if (saving || loading || !classID || !students.length) return;
        const unmarked = students.filter(s => !['present', 'absent'].includes(statuses[s.student_id]));
        if (unmarked.length) {
            setNotice('', `Mark Present or Absent for every student before saving. ${unmarked.length} student(s) still unmarked.`);
            return;
        }
        const savedDate = date, savedPeriod = period;
        saving = true;
        setNotice();
        dateInput.disabled = true;
        periodInput.disabled = true;
        paintTable();
        try {
            await request('/teacher/attendance/save', 'POST', { class_id: classID, date, period, records: students.map(s => ({ student_id: s.student_id, status: statuses[s.student_id] })) });
            setNotice(`Attendance for ${className} (${savedPeriod} session) saved successfully.`);
            statuses = {};
            historyMonth = savedDate.slice(0, 7);
            historyMonthInput.value = historyMonth;
            historyOffset = 0;
            loadHistory();
        } catch (error) {
            setNotice('', error.message || 'Failed to save attendance');
        }
        saving = false;
        dateInput.disabled = false;
        periodInput.disabled = false;
        paintTable();
    } },
        el('div', { class: 'attendance-control-toolbar' },
            Field('Attendance Date', dateInput),
            Field('Attendance Session', periodInput)),
        el('p', null, 'Select Present or Absent for every student. Nothing is selected automatically; saved marks appear in the history below.'),
        tableHost, submitHost);
    paintHeadline();
    show(container, el('div', { class: 'stack' },
        el('div', { class: 'section-header-banner' }, el('div', null, el('h2', null, 'DAILY ATTENDANCE MANAGEMENT'), headline)),
        noticeHost, el('section', { class: 'card' }, form),
        el('section', { class: 'card' }, el('h3', null, 'Saved Student Attendance History'),
            el('p', null, 'Saved marks for your assigned class, newest dates first. Saving again updates the existing student/date/session record.'),
            Field('History month', historyMonthInput), historyHost)));
    load();
}

// CA entry lives on the Score Entry page now -- one place to enter marks,
// with the class/subject pickers scoped to the teacher's assignments. This
// mount stays only so old links/bookmarks to the CA page land somewhere
// useful instead of a dead end. (The former per-student CA modal duplicated
// the score sheet and let teachers file marks outside the batch save path.)
export function mountTeacherCA(container) {
    show(container, el('div', { class: 'stack' },
        banner('CONTINUOUS ASSESSMENT (CA)', 'CA marks are entered on the Score Entry page, for your assigned class and subject only.'),
        el('section', { class: 'card' },
            el('p', null, 'Open Score Entry, choose your assigned class and subject, and enter the CA marks. Saves are confirmed by the school server before they count.'),
            el('div', { class: 'form-submit-row', style: { marginTop: '20px' } }, el('a', { href: '/teacher/score-entry', class: 'primary-gold-btn' }, 'Go to Score Entry →')))));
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
                        el('td', null, el('a', { href: '/teacher/score-entry', class: 'send-to-result-link' }, 'Open Score Entry →'))))))));
    }
    show(container, el('div', { class: 'stack' },
        el('div', { class: 'section-header-banner' }, el('div', null, headline, el('p', null, 'Continuous assessment marks by subject. Class teachers see every subject in their class; subject teachers see only the subjects they are assigned to teach.'))),
        errorHost, tabs, card));
    paint();
    request('/teacher/ca/class-review').then(result => {
        className = result.class_name;
        categories = result.categories || [];
        if (categories.length) selected = categories[0].subject_name;
    }).catch(error => show(errorHost, ErrorNotice(error.message || 'Failed to load class CA review'))).finally(() => { loading = false; paint(); });
}

// Result preparation is score entry plus publication, both on their own pages:
// assigned subject teachers enter CA and exam marks on Score Entry (a class
// teacher assigned a subject enters that subject's marks there too), the
// class teacher reviews the CA sheet under Class CA Review, then publishes.
// This mount replaces a former stub that fetched nothing and only linked
// onward; it now says so plainly and links to the real steps.
export function mountTeacherResultPrep(container) {
    show(container, el('div', { class: 'stack' },
        banner('RESULT PREPARATION', 'Marks are entered by assigned subject teachers on Score Entry; check the CA sheet, then publish.'),
        el('section', { class: 'card' },
            el('h3', null, 'Prepare your class results'),
            el('p', null, 'Each subject\'s assigned teacher enters its CA and exam marks on Score Entry — including you, for any subject you are assigned to teach. As class teacher, review all marks under Class CA Review and publish when the sheet is complete. Nothing is visible to students or parents until you publish.'),
            el('div', { class: 'form-submit-row', style: { marginTop: '20px' } },
                el('a', { href: '/teacher/score-entry', class: 'primary-gold-btn' }, 'Open Score Entry →'),
                el('a', { href: '/teacher/ca-review', class: 'secondary-action-btn' }, 'Review Class CA →'),
                el('a', { href: '/teacher/publish-results', class: 'secondary-action-btn' }, 'Publish Results →')))));
}

export function mountTeacherPublishResults(container) {
    let classID = 0, className = '', sessionID = 0, termID = 0, sessionName = '', termName = '', notifySMS = false, publishing = false;
    const noticeHost = contents(), checklist = el('ul', { class: 'requirements-checklist', style: { margin: '16px 0' } }), subtitle = el('p'), publishHost = el('div', { class: 'form-submit-row' });
    const setNotice = (message, error) => show(noticeHost, error ? ErrorNotice(error) : null, message ? Notice(message) : null);
    const item = (...children) => el('li', null, el('span', { class: 'check-icon', 'aria-hidden': 'true' }, '✓'), ' ', ...children);
    const plainItem = (...children) => el('li', null, ...children);
    function paint() {
        subtitle.textContent = `Authorize and release official term results for ${className || 'your assigned class'}.`;
        show(checklist,
            item('Assigned Class: ', el('strong', null, className || 'Loading…')),
            item('Academic Session: ', el('strong', null, sessionName || 'Loading…')),
            item('Academic Term: ', el('strong', null, termName || 'Loading…')),
            plainItem('Before publishing, check Class CA Review for your class and confirm every subject\'s CA and exam marks are entered on Score Entry by its assigned teacher. Publishing cannot be undone from here.'));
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
