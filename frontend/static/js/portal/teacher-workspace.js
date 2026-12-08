/** Assignment-only teachers never mount class result or class-register tools. */
import { el, show } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Table } from '../core/ui.js';

export async function mount(container, page) {
    const view = page.View || new URLSearchParams(location.search).get('view') || 'subjects';
    if (view === 'classroom' && page.IsClassTeacher) {
        show(container, el('section', { class: 'card stack' }, el('p', { class: 'eyebrow' }, 'CLASSROOM'), el('h2', null, 'Your class, in one place'),
            el('p', null, 'Manage your assigned class register, prepare results and view your personal attendance.'),
            el('div', { class: 'actions' },
                el('a', { class: 'button', href: '/teacher/my-class' }, 'Class register'),
                el('a', { class: 'button secondary', href: '/teacher/attendance' }, 'Class attendance'),
                el('a', { class: 'button secondary', href: '/teacher/score-entry' }, 'Prepare results'),
                el('a', { class: 'button secondary', href: '/teacher/dashboard?view=own-attendance' }, 'My attendance'),
                el('a', { class: 'button secondary', href: '/teacher/dashboard?view=subjects' }, 'Assigned subjects'))));
        return;
    }
    const own = view === 'own-attendance';
    show(container, el('p', { role: 'status' }, 'Loading…'));
    try {
        const data = await request(own ? '/teacher/own-attendance' : '/result/my-assignments');
        show(container, el('section', { class: 'card stack' }, el('h2', null, own ? 'My attendance' : 'Assigned subjects'),
            el('p', null, own ? 'Read-only attendance recorded for your own staff account by the school office.' : 'Your class–subject assignments. Subject marks are prepared by each assigned class teacher, not by subject teachers.'),
            own ? Table({ label: 'My recorded attendance', headers: ['Date', 'Status'], rows: (data.dates || []).map(d => [d, 'Present']) })
                : Table({ label: 'My subject assignments', headers: ['Class', 'Subject'], rows: (data.assignments || []).map(a => [a.class_name, a.subject_name]) })));
    } catch (error) { show(container, ErrorNotice([error.message, el('button', { type: 'button', class: 'secondary', onClick: () => mount(container, page) }, 'Retry')])); }
}
