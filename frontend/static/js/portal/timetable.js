import { slideIn, keepContentVisible } from './interaction-feedback.js';
import { el, show } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Field, Notice, Table, Modal, confirmAction } from '../core/ui.js';

const days = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];
const blank = () => ({ lessons: [], breaks: [], events: [] });
export function lessonSlots(doc) {
    return [...new Set([...doc.lessons, ...doc.breaks].map(l => `${l.start}|${l.end}`))].sort().map(s => s.split('|'));
}
export function calendarForDisplay(events) {
    return [...events].sort((a, b) => a.start_date.localeCompare(b.start_date) || a.title.localeCompare(b.title));
}

export async function mount(container, page) {
    let data, doc = blank(), tab = 'timetable', dirty = false, busy = false, term = '', child = '', classID = '', today = false, generation = 0;
    const heading = el('div'), feedback = el('div'), filters = el('div', { class: 'schedule-filters' }), tabs = el('nav', { class: 'schedule-tabs', 'aria-label': 'Schedule views' }), content = el('div');
    const layout = el('div', { class: 'stack schedule-workspace' }, heading, filters, tabs, feedback, content);
    show(container, layout);
    const beforeUnload = e => { if (dirty) { e.preventDefault(); e.returnValue = ''; } };
    window.addEventListener('beforeunload', beforeUnload);
    const select = (options, value, change) => el('select', { value, onChange: change }, options.map(([v, text]) => el('option', { value: String(v), selected: String(v) === String(value) }, text)));
    function fail(error) { show(feedback, ErrorNotice(error.message)); }
    async function mayLeave() { return !dirty || await confirmAction({ title: 'Discard unsaved changes?', message: 'These edits have not been saved to the office draft.', confirmText: 'Discard changes' }); }
    async function load() {
        const current = ++generation;
        busy = true;
        const releaseView = data ? keepContentVisible(content, 'Updating schedule… The previous view remains visible and read-only.') : () => {};
        if (!data) show(content, el('p', { role: 'status' }, 'Loading timetable and calendar…'));
        filters.inert = true; tabs.inert = true;
        try {
            const query = new URLSearchParams();
            if (term) query.set('term_id', term);
            if (child) query.set('child_id', child);
            if (classID && page.Role === 'teacher') query.set('class_id', classID);
            const result = await request(`/api/schedules?${query}`);
            if (current !== generation) return;
            data = result; term = String(data.term_id); child = data.child_id ? String(data.child_id) : '';
            doc = data.document || blank(); dirty = false; busy = false;
            paint();
        } catch (error) {
            if (current !== generation) return;
            busy = false; data = null; doc = blank();
            show(heading); show(filters); show(tabs);
            show(content, ErrorNotice([error.message, el('button', { type: 'button', class: 'secondary', onClick: load }, 'Retry')]));
        } finally { releaseView(); if (current === generation) { filters.inert = false; tabs.inert = false; } }
    }
    async function change(action) {
        if (busy) return;
        if (action !== 'save' && dirty) { fail(new Error('Save the draft before publishing or withdrawing.')); return; }
        if (action !== 'save' && !await confirmAction({ title: action === 'publish' ? 'Publish this term?' : 'Withdraw this term?', message: action === 'publish' ? 'Teachers and linked parents will see the saved timetable and audience-appropriate calendar. This does not send bell, SMS or email notifications.' : 'The timetable and calendar will be hidden from teachers and parents. The office draft and history will be retained.', confirmText: action === 'publish' ? 'Publish' : 'Withdraw' })) return;
        busy = true; paint(); show(feedback, el('p', { role: 'status' }, action === 'save' ? 'Saving draft…' : action === 'publish' ? 'Publishing saved draft…' : 'Withdrawing publication…'));
        try {
            await request(`/api/schedules?term_id=${term}`, 'POST', { revision: data.revision, action, ...(action === 'save' ? { document: doc } : {}) });
            dirty = false;
            await load();
            show(feedback, Notice(action === 'save' ? 'Draft saved. The live schedule has not changed.' : action === 'publish' ? 'Timetable and calendar published.' : 'Publication withdrawn. Draft retained.'));
        } catch (error) { busy = false; paint(); fail(error); }
    }
    function updated() { dirty = true; paint(); show(feedback); }
    function remove(kind, index) {
        if (busy) return;
        confirmAction({ title: 'Remove this draft entry?', message: 'The published schedule will not change until you save and publish.', confirmText: 'Remove' }).then(yes => { if (yes && !busy) { doc[kind].splice(index, 1); updated(); } });
    }
    function edit(kind, index = -1) {
        if (busy) return;
        const existing = index >= 0 ? doc[kind][index] : {};
        let controls, getValue;
        const input = (type, value, extra = {}) => el('input', { type, value: value || '', ...extra });
        const day = select(days.map((d, i) => [i + 1, d]), existing.day || 1);
        const start = input('time', existing.start, { required: true });
        const end = input('time', existing.end, { required: true });
        if (kind === 'lessons') {
            const assignments = data.assignments || [];
            if (!assignments.length) { fail(new Error('No active teaching assignments. Set up class subjects and teacher assignments first.')); return; }
            const assignment = select(assignments.map((a, i) => [i, `${a.class_name} · ${a.subject_name} · ${a.teacher_name}`]), Math.max(0, assignments.findIndex(a => a.class_id === existing.class_id && a.subject_id === existing.subject_id && a.teacher_id === existing.teacher_id)));
            controls = [Field('Day', day), Field('Teaching assignment', assignment), Field('Start time', start), Field('End time', end)];
            getValue = () => { const a = assignments[Number(assignment.value)]; return { day: Number(day.value), start: start.value, end: end.value, class_id: a.class_id, subject_id: a.subject_id, teacher_id: a.teacher_id }; };
        } else if (kind === 'breaks') {
            const label = input('text', existing.label || 'Short break', { required: true, maxlength: 60 });
            controls = [Field('Day', day), Field('Break name', label), Field('Start time', start), Field('End time', end), el('p', { class: 'schedule-muted' }, 'School-wide break. Enter the actual times; no break time is assumed.')];
            getValue = () => ({ day: Number(day.value), start: start.value, end: end.value, label: label.value.trim() });
        } else {
            const title = input('text', existing.title, { required: true, maxlength: 150 });
            const first = input('date', existing.start_date, { required: true });
            const last = input('date', existing.end_date, { required: true });
            const time = input('time', existing.time);
            const location = input('text', existing.location, { maxlength: 180 });
            const classSelect = select([['', 'Choose a class'], ...data.classes.map(c => [c.id, c.name])], existing.class_id || '');
            const classField = Field('Selected class', classSelect); classField.hidden = existing.audience !== 'classes';
            const audience = select([['everyone', 'Everyone'], ['teachers', 'Teachers only'], ['parents', 'Parents only'], ['office', 'Office only'], ['classes', 'Selected class']], existing.audience || 'everyone', () => { classField.hidden = audience.value !== 'classes'; classSelect.required = audience.value === 'classes'; });
            classSelect.required = existing.audience === 'classes';
            first.addEventListener('change', () => { last.min = first.value; if (!last.value || last.value < first.value) last.value = first.value; });
            controls = [Field('Event title', title), Field('Start date', first), Field('End date', last), Field('Time (optional)', time), Field('Location (optional)', location), Field('Audience', audience), classField];
            getValue = () => ({ title: title.value.trim(), start_date: first.value, end_date: last.value, time: time.value, location: location.value.trim(), audience: audience.value, class_id: audience.value === 'classes' ? Number(classSelect.value) : 0 });
        }
        const form = el('form', { class: 'stack', onSubmit: e => {
            e.preventDefault(); const value = getValue();
            if (kind !== 'events' && value.end <= value.start) { show(localError, ErrorNotice('End time must be after start time.')); return; }
            if (index >= 0) doc[kind][index] = value; else doc[kind].push(value);
            modal.close(); updated();
        } });
        const localError = el('div');
        form.append(...controls, localError, el('div', { class: 'actions' }, el('button', { type: 'submit' }, index < 0 ? 'Add to draft' : 'Update draft'), el('button', { type: 'button', class: 'secondary', onClick: () => modal.close() }, 'Cancel')));
        const modal = Modal({ title: `${index < 0 ? 'Add' : 'Edit'} ${kind === 'lessons' ? 'lesson' : kind === 'breaks' ? 'break' : 'calendar event'}`, children: form });
    }
    async function copyTerm() {
        if (busy || !await mayLeave()) return;
        const sources = data.terms.filter(t => String(t.id) !== term);
        if (!sources.length) { fail(new Error('No other academic term is available to copy.')); return; }
        const source = select(sources.map(t => [t.id, `${t.session} · ${t.name}`]), sources[0].id);
        let active = true;
        const localError = el('div');
        const copyButton = el('button', { type: 'button', onClick: async () => {
            copyButton.disabled = true;
            try {
                const previous = await request(`/api/schedules?term_id=${source.value}`);
                if (!active) return;
                active = false; doc = previous.document; modal.close(); updated();
                show(feedback, Notice('Copied into your unsaved draft. Review teaching assignments, breaks and all calendar dates before saving and publishing.'));
            } catch (error) { copyButton.disabled = false; show(localError, ErrorNotice(error.message)); }
        } }, 'Copy into draft');
        const modal = Modal({ title: 'Copy another term', onClose: () => { active = false; modal.close(); }, children: [Field('Source term', source), el('p', null, 'This replaces your local draft only. It does not publish or alter the source term. Calendar dates are copied unchanged and must be reviewed.'), localError, el('div', { class: 'actions' }, copyButton, el('button', { type: 'button', class: 'secondary', onClick: () => { active = false; modal.close(); } }, 'Cancel'))] });
    }
    const rowActions = (kind, i) => el('div', { class: 'actions' }, el('button', { type: 'button', class: 'secondary', disabled: busy, onClick: () => edit(kind, i) }, 'Edit'), el('button', { type: 'button', class: 'secondary', disabled: busy, onClick: () => remove(kind, i) }, 'Remove'));
    function weekly() {
        const classFilter = data.office ? classID : '';
        const lessons = doc.lessons.filter(l => !classFilter || String(l.class_id) === classFilter);
        const slots = lessonSlots({ lessons, breaks: doc.breaks });
        const usedDays = [...new Set([...lessons, ...doc.breaks].map(l => l.day))];
        const columns = today ? [days.findIndex(d => d === new Intl.DateTimeFormat('en-GB', { weekday: 'long', timeZone: 'Africa/Lagos' }).format(new Date())) + 1] : [1, 2, 3, 4, 5, ...[6, 7].filter(d => usedDays.includes(d))];
        const labelFor = l => {
            const a = (data.assignments || []).find(a => a.class_id === l.class_id && a.subject_id === l.subject_id && a.teacher_id === l.teacher_id);
            const c = data.classes.find(c => c.id === l.class_id);
            return el('div', { class: 'schedule-lesson' }, el('strong', null, a?.subject_name || l.subject_name || 'Assignment needs review'), el('small', null, a?.class_name || l.class_name || c?.name || `Class ${l.class_id}`), data.office ? el('small', null, a?.teacher_name || l.teacher_name || 'Re-select teacher') : null);
        };
        if (!slots.length) return el('p', { class: 'schedule-empty' }, data.office ? 'No lessons or breaks in this draft. Add an assigned lesson to begin.' : 'No teaching periods to display for this selection.');
        return el('div', { class: 'table-scroll schedule-table-scroll', role: 'region', tabindex: 0, 'aria-label': 'Weekly teaching timetable' }, el('table', { class: 'schedule-table' },
            el('caption', { class: 'sr-only' }, `Weekly timetable · ${data.session} · ${data.term}`),
            el('thead', null, el('tr', null, el('th', { scope: 'col' }, 'Time'), columns.map(d => el('th', { scope: 'col' }, days[d - 1])))),
            el('tbody', null, slots.map(([start, end]) => el('tr', null, el('th', { scope: 'row' }, `${start}–${end}`), columns.map(d => {
                const breaks = doc.breaks.filter(b => b.day === d && b.start === start && b.end === end);
                return el('td', { class: breaks.length ? 'schedule-break' : '' }, breaks.length ? breaks.map(b => b.label) : lessons.filter(l => l.day === d && l.start === start && l.end === end).map(labelFor).concat(lessons.some(l => l.day === d && l.start === start && l.end === end) ? [] : ['—']));
            }))))));
    }
    function paint() {
        if (!data) return;
        show(heading, el('div', { class: 'schedule-heading' }, el('div', null, el('h2', null, data.office ? 'Plan the school term' : 'Your school schedule'), el('p', { class: 'schedule-muted' }, `${data.session} · ${data.term} · Times in WAT (Lagos)`)), el('span', { class: 'schedule-status' }, data.office ? dirty ? 'Unsaved changes' : data.published ? data.revision === data.published_revision ? 'Published' : 'Draft changes' : 'Draft · not published' : data.published ? 'Published · view only' : 'Not published')));
        const filterNodes = [Field('Academic term', select(data.terms.map(t => [t.id, `${t.session} · ${t.name}${t.active ? ' (current)' : ''}`]), term, async e => { const next = e.target.value; e.target.value = term; if (busy || !await mayLeave()) return; term = next; await load(); }))];
        if (page.Role === 'parent') filterNodes.push(Field('Child', select(data.children.map(c => [c.id, c.name]), child, e => { const next = e.target.value; e.target.value = String(data.child_id || ''); child = next; load(); })));
        if (page.Role === 'teacher') filterNodes.push(Field('Schedule', select([['', 'My teaching timetable'], ...data.classes.map(c => [c.id, `${c.name} · full class timetable`])], classID, e => { const next = e.target.value; e.target.value = classID; classID = next; load(); })));
        if (data.office) filterNodes.push(Field('Timetable class filter', select([['', 'All classes'], ...data.classes.map(c => [c.id, c.name])], classID, e => { classID = e.target.value; paint(); })));
        show(filters, filterNodes);
        show(tabs, ['timetable', 'calendar'].map(t => el('button', { type: 'button', class: 'secondary', 'aria-current': tab === t ? 'page' : undefined, disabled: busy, onClick: () => { if (tab === t) return; tab = t; paint(); slideIn(content); } }, t === 'timetable' ? 'Timetable' : 'School calendar')));
        const toolbar = el('div', { class: 'actions' });
        if (data.office) toolbar.append(el('button', { type: 'button', class: 'secondary', disabled: busy, onClick: copyTerm }, 'Copy another term'), el('button', { type: 'button', disabled: busy || !dirty, onClick: () => change('save') }, 'Save draft'), el('button', { type: 'button', class: 'secondary', disabled: busy || dirty, onClick: () => change('publish') }, 'Publish saved draft'), el('button', { type: 'button', class: 'secondary', disabled: busy || dirty || !data.published, onClick: () => change('withdraw') }, 'Withdraw publication'));
        const panel = el('section', { class: 'card stack schedule-panel' }, el('div', { class: 'schedule-heading' }, el('h2', null, tab === 'timetable' ? 'Weekly timetable' : 'School calendar'), toolbar));
        if (data.office && data.stale_assignments) panel.append(el('p', { class: 'notice error', role: 'alert' }, 'Some teaching assignments have changed. Re-select or remove the affected lessons before saving or publishing.'));
        if (!data.office && !data.published) panel.append(el('p', { class: 'schedule-empty' }, 'The school office has not published a timetable or calendar for this term yet.'));
        else if (tab === 'timetable') {
            if (page.Role === 'teacher') panel.append(el('div', { class: 'actions' }, el('button', { type: 'button', class: 'secondary', onClick: () => { today = !today; paint(); } }, today ? 'Show full week' : 'Show today')));
            panel.append(weekly());
        } else {
            const events = calendarForDisplay(doc.events);
            panel.append(Table({ label: 'School calendar events', headers: ['Event', 'Dates', 'Time (WAT)', 'Location', ...(data.office ? ['Audience', 'Actions'] : [])], rows: events.map(e => [e.title, e.start_date === e.end_date ? e.start_date : `${e.start_date} – ${e.end_date}`, e.time || 'All day', e.location || '—', ...(data.office ? [e.audience === 'classes' ? `Class: ${data.classes.find(c => c.id === e.class_id)?.name || e.class_id}` : e.audience, rowActions('events', doc.events.indexOf(e))] : [])]) }));
            if (data.office) panel.append(el('button', { type: 'button', class: 'secondary', disabled: busy, onClick: () => edit('events') }, 'Add calendar event'));
        }
        if (data.office && tab === 'timetable') {
            panel.append(el('div', { class: 'actions' }, el('button', { type: 'button', class: 'secondary', disabled: busy, onClick: () => edit('lessons') }, 'Add lesson'), el('button', { type: 'button', class: 'secondary', disabled: busy, onClick: () => edit('breaks') }, 'Add break')));
            panel.append(el('details', null, el('summary', null, 'Edit lessons and breaks'), Table({ label: 'Draft lesson entries', headers: ['Day & time', 'Assignment', 'Actions'], rows: doc.lessons.map((l, i) => [ `${days[l.day - 1]} ${l.start}–${l.end}`, (data.assignments || []).filter(a => a.class_id === l.class_id && a.subject_id === l.subject_id && a.teacher_id === l.teacher_id).map(a => `${a.class_name} · ${a.subject_name} · ${a.teacher_name}`).join('') || 'Assignment needs review', rowActions('lessons', i)]) }), Table({ label: 'Draft school breaks', headers: ['Day & time', 'Break', 'Actions'], rows: doc.breaks.map((b, i) => [`${days[b.day - 1]} ${b.start}–${b.end}`, b.label, rowActions('breaks', i)]) })));
        }
        panel.append(el('p', { class: 'schedule-muted' }, data.office ? 'Draft edits stay private until published. Breaks apply school-wide. Calendar audiences control who can see each event.' : 'View only · Managed by the school office. A dash means no period in this view.'));
        show(content, panel);
    }
    const rawChild = new URLSearchParams(location.search).get('child_id');
    if (page.Role === 'parent' && rawChild) child = rawChild;
    await load();
}
