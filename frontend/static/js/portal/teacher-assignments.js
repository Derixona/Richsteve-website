/** Compact, read-only view of the signed-in teacher's assigned class/subject pairs. */
import { el, show } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice } from '../core/ui.js';

export function groupTeachingAssignments(assignments) {
    const groups = new Map();
    for (const item of assignments || []) {
        const name = String(item.class_name || '').trim();
        const subject = String(item.subject_name || '').trim();
        if (!name || !subject) continue;
        const key = Number(item.class_id) > 0 ? `id:${item.class_id}` : `name:${name}`;
        if (!groups.has(key)) groups.set(key, { name, subjects: [], seen: new Set() });
        const group = groups.get(key);
        const subjectKey = Number(item.subject_id) > 0 ? `id:${item.subject_id}` : `name:${subject}`;
        if (!group.seen.has(subjectKey)) { group.seen.add(subjectKey); group.subjects.push(subject); }
    }
    return [...groups.values()].map(({ name, subjects }) => ({ name, subjects }));
}

export function mountTeacherAssignments(host) {
    let controller, sequence = 0, stopped = false;
    async function load() {
        controller?.abort(); const current = new AbortController(); controller = current; const ticket = ++sequence;
        host.setAttribute('aria-busy', 'true');
        show(host, el('p', { role: 'status' }, 'Loading assignments…'));
        try {
            const data = await request('/result/my-assignments', 'GET', undefined, current.signal);
            if (stopped || ticket !== sequence) return;
            const groups = groupTeachingAssignments(data.assignments);
            if (!groups.length) {
                show(host, el('p', { class: 'teacher-assignments-empty', role: 'status' }, 'No teaching assignments yet. The school office will assign your classes and subjects.'));
                return;
            }
            const total = groups.reduce((sum, group) => sum + group.subjects.length, 0);
            show(host, el('p', { class: 'teacher-assignments-summary', role: 'status' }, `${groups.length} ${groups.length === 1 ? 'class' : 'classes'} · ${total} subject ${total === 1 ? 'assignment' : 'assignments'}`),
                el('div', { class: 'teacher-assignment-groups' }, groups.map(group => el('section', { class: 'teacher-assignment-group', 'aria-label': `${group.name} teaching assignments` },
                    el('div', { class: 'teacher-assignment-heading' }, el('h3', null, group.name), el('span', { class: 'teacher-assignment-count' }, `${group.subjects.length} ${group.subjects.length === 1 ? 'subject' : 'subjects'}`)),
                    el('ul', { class: 'teacher-assignment-subjects' }, group.subjects.map(subject => el('li', null, subject)))))));
        } catch (error) {
            if (stopped || ticket !== sequence || error.name === 'AbortError') return;
            show(host, ErrorNotice([error.message, el('button', { class: 'secondary', type: 'button', onClick: load }, 'Try again')]));
        } finally { if (ticket === sequence) host.setAttribute('aria-busy', 'false'); }
    }
    window.addEventListener('pagehide', () => { stopped = true; ++sequence; controller?.abort(); });
    window.addEventListener('pageshow', event => { if (event.persisted) { stopped = false; load(); } });
    load();
}
