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
                label: 'Teaching assignments', headers: ['Class', 'Subject'],
                rows: (data.assignments || []).map(item => [item.class_name, item.subject_name]),
            }));
        } catch (error) {
            show(host, ErrorNotice([error.message, el('button', { class: 'secondary', type: 'button', onClick: load }, 'Try again')]));
        }
    }
    load();
}

export function mount(container, page) {
    // Keep bookmarks from the former all-in-one parent overview useful,
    // including hash-only navigation while already on the overview.
    if (page.Role === 'parent') {
        const routeLegacySection = () => {
            const url = new URL(window.location.href);
            const legacyView = { '#parent-payments': 'payments', '#family-payment-history': 'payments', '#child-attendance': 'learning' }[url.hash];
            if (!legacyView || url.searchParams.has('view')) return false;
            url.pathname = '/parent/dashboard';
            url.searchParams.set('view', legacyView);
            if (Number(page.SelectedChildID) > 0) url.searchParams.set('child_id', page.SelectedChildID);
            window.location.replace(url.pathname + url.search + url.hash);
            return true;
        };
        if (routeLegacySection()) return;
        window.addEventListener('hashchange', routeLegacySection);
    }
    // As before, a status line at the top of the page takes focus so it is read out first.
    $('.notice[tabindex]', container)?.focus();
    initTeacherAttendance(container, page);
    initTeacherAssignments(container);
    const familyPayments = $('[data-parent-payments]', container);
    if (familyPayments && Number(page.SelectedChildID) > 0) {
        import('./payments.js').then(m => {
            m.mountMakePayment(familyPayments, page);
            const history = $('[data-parent-payment-history]', container);
            if (history) m.mountPaymentHistory(history, page);
        }).catch(() => show(familyPayments, ErrorNotice('Unable to load payments. Please reload.')));
    }
    const summary = $('[data-parent-attendance-summary]', container);
    if (summary && Number(page.SelectedChildID) > 0) {
        const loadSummary = async () => {
            show(summary, el('p', { role: 'status' }, 'Loading attendance summary…'));
            try {
                const data = await request(`/parent/child-attendance?child_id=${Number(page.SelectedChildID)}`);
                const known = data.days_present + data.days_absent > 0;
                show(summary, el('div', { class: 'parent-attendance-metrics' },
                    [['Overall rate', known ? `${data.overall_rate ?? 0}%` : '—'], ['Days present', data.days_present ?? 0], ['Days absent', data.days_absent ?? 0]].map(([label, value]) => el('div', null, el('strong', null, value), el('span', null, label)))),
                    el('p', { class: 'parent-fine-print' }, known ? 'Based on recorded attendance. Open full history for daily details.' : 'No present/absent records yet. Open full history for details.'));
            } catch (error) { show(summary, ErrorNotice([error.message, el('button', { type: 'button', class: 'secondary', onClick: loadSummary }, 'Try again')])); }
        };
        loadSummary();
    }
    const attendance = $('[data-child-attendance]', container);
    if (attendance) {
        import('./student-attendance.js').then(m => m.mountParentChildAttendance(attendance, page)).catch(() => {
            show(attendance, ErrorNotice('Unable to load child attendance. Please reload the page.'));
        });
    }
}
