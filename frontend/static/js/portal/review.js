/** Office result workflow and unchanged staff attendance reports. */
import { el, frag, show, place } from '../core/dom.js';
import { createResource, Field, Notice, ResourceState, Table } from '../core/ui.js';
export { mount as mountResultReview } from './class-results.js';
const contents=place;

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
