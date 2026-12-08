/** The dashboards are server-rendered; these are their two live parts. */
import { $, el, show } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Table } from '../core/ui.js';

function initTeacherAttendance(root, page) {
    const list = $('[data-teacher-attendance]', root);
    if (!list) return;
    const teachers = (page.Teachers || []).map(t => ({ ...t }));
    const slot = $('[data-attendance-error]', root);
    let busy = null;
    function row(teacher) {
        return el('label', { class: 'check' },
            el('input', { type: 'checkbox', checked: teacher.IsPresent, disabled: busy !== null, onChange: e => mark(teacher, e.target.checked) }),
            `${teacher.FullName} · ${teacher.Subject} · ${busy === teacher.ID ? 'Saving…' : teacher.IsPresent ? 'Present' : 'Not marked'}`);
    }
    const paint = () => show(list, teachers.length ? teachers.map(row) : el('p', null, 'No teachers to display.'));
    async function mark(teacher, present) {
        if (busy !== null) return;
        busy = teacher.ID;
        teacher.IsPresent = present;
        show(slot);
        paint();
        try {
            await request(`/teacher/${teacher.ID}/attendance`, 'PUT', { is_present: present });
        } catch (error) {
            teacher.IsPresent = !present; // the server did not confirm it
            show(slot, ErrorNotice(error.message));
        } finally {
            busy = null;
            paint();
        }
    }
    paint();
}

function initTeacherAssignments(root) {
    const host = $('[data-my-assignments]', root);
    if (!host) return;
    async function load() {
        show(host, el('p', { role: 'status' }, 'Loading assignments…'));
        try {
            const data = await request('/result/my-assignments');
            show(host, Table({
                label: 'Teaching assignments', headers: ['Class', 'Subject', 'Action'],
                rows: (data.assignments || []).map(item => [item.class_name, item.subject_name, el('a', { class: 'button', href: `/teacher/score-entry?class_id=${item.class_id}&subject_id=${item.subject_id}` }, 'Score Entry')]),
            }));
        } catch (error) {
            show(host, ErrorNotice([error.message, el('button', { class: 'secondary', type: 'button', onClick: load }, 'Try again')]));
        }
    }
    load();
}

export function mount(container, page) {
    // As before, a status line at the top of the page takes focus so it is read out first.
    $('.notice[tabindex]', container)?.focus();
    initTeacherAttendance(container, page);
    initTeacherAssignments(container);
    const attendance = $('[data-child-attendance]', container);
    if (attendance) {
        import('./student-attendance.js').then(m => m.mountParentChildAttendance(attendance, page)).catch(() => {
            show(attendance, ErrorNotice('Unable to load child attendance. Please reload the page.'));
        });
    }
}
