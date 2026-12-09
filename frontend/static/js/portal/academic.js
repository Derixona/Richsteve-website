/** A teacher's class work: roster, register, continuous assessment, review and publication. */
import { el, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Field, Notice } from '../core/ui.js';
import { createActionButton } from '../components/action-button.js';

const contents = place;
const banner = (title, text, actions) => el('div', { class: 'section-header-banner' }, el('div', null, el('h2', null, title), el('p', null, text)), actions || null);
const today = () => new Date().toISOString().split('T')[0];

export function mountTeacherMyClass(container, selectedClass = '') {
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
                el('td', null, el('a', { href: `/teacher/score-entry?class_id=${data.class_id}`, class: 'table-action-link' }, 'Prepare result')))));
    }
    show(container, el('p', { role: 'status' }, 'Loading your assigned class roster…'));
    request(`/teacher/my-class${selectedClass ? `?class_id=${encodeURIComponent(selectedClass)}` : ''}`).then(result => {
        data = result;
        if (!data) { show(container, Notice('You are not currently assigned as a Class Teacher.')); return; }
        const classChoice = (data.assigned_classes || []).length > 1 ? Field('Assigned class', el('select', { class: 'roster-class-choice', onChange: e => mountTeacherMyClass(container, e.target.value) }, data.assigned_classes.map(c => el('option', { value: c.id, selected: c.id === data.class_id }, c.name)))) : null;
        show(container, el('div', { class: 'stack roster-workspace' }, classChoice,
            banner(`My class · ${data.class_name}`, `${data.student_count} active student${data.student_count === 1 ? '' : 's'} in your assigned class.`,
                el('div', { class: 'header-actions' }, el('a', { href: `/teacher/attendance?class_id=${data.class_id}`, class: 'secondary-action-btn' }, 'Record Attendance →'), el('a', { href: `/teacher/score-entry?class_id=${data.class_id}`, class: 'secondary-action-btn' }, 'Prepare class results →'))),
            el('section', { class: 'card' },
                el('div', { class: 'search-filter-row' }, Field('Search Students', el('input', { type: 'search', placeholder: 'Filter by name or registration number…', onInput: e => { search = e.target.value; paintRows(); } }))),
                el('div', { class: 'table-scroll' }, el('table', { class: 'roster-table', 'aria-label': `Students in ${data.class_name}` },
                    el('thead', null, el('tr', null, ['Student Name', 'Reg Number', 'Class', 'Gender', 'Status', 'Action'].map(h => el('th', null, h)))), rows)))));
        paintRows();
    }).catch(error => show(container, ErrorNotice([error.message || 'Failed to load My Class', el('button', { type: 'button', class: 'secondary', onClick: () => mountTeacherMyClass(container, selectedClass) }, 'Retry')])));
}

export function mountTeacherAttendance(container) {
    let date = today(), period = 'morning', className = '', classID = Number(new URLSearchParams(location.search).get('class_id')) || 0, students = [], statuses = {}, loading = true, saving = false, controller = null;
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
        classID = Number(new URLSearchParams(location.search).get('class_id')) || 0;
        students = [];
        statuses = {};
        setNotice();
        paintTable();
        try {
            const result = await request(`/teacher/attendance/records?date=${date}&period=${period}${classID ? `&class_id=${classID}` : ''}`, 'GET', undefined, current.signal);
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
// Old assessment bookmarks share the class-teacher-only workflow.
export { mount as mountTeacherCA, mount as mountTeacherCAReview, mount as mountTeacherResultPrep, mount as mountTeacherPublishResults } from './class-results.js';
