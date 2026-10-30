import { useState, type FormEvent } from 'react';
import { request } from './api';
import { Field, Notice } from './components';
import { Table } from './dashboards';
import { Modal } from './modal';
import { ResourceState, useResource } from './office';
import { page, href } from './types';
export interface Person {
    id: number;
    full_name: string;
    email: string;
    phone_number: string;
    reg_number?: string;
    employee_number?: string;
    class?: string;
    session?: string;
    subject?: string;
    employee_role?: string;
    role?: string;
    is_present?: boolean;
    status?: string;
    child_reg_number?: string;
}
export function AccountRegistration() {
    const [kind, setKind] = useState(page.Role === 'staff' || new URLSearchParams(window.location.search).get('category') === 'parent' ? 'parent' : 'teacher'), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');
    async function save(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        const form = e.currentTarget;
        const d = new FormData(form);
        const payload: Record<string, unknown> = { full_name: d.get('full_name'), email: d.get('email'), phone_number: d.get('phone_number') };
        if (kind === 'teacher')
            payload.employee_role = d.get('employee_role');
        else
            Object.assign(payload, { password: d.get('password'), child_reg_number: d.get('child_reg_number'), sms_consent: !!d.get('sms_consent') });
        setBusy(true);
        setMessage('');
        setError('');
        try {
            const result = await request<{
                message: string;
            }>(`/${kind}/register`, 'POST', payload);
            setMessage(result.message);
            form.reset();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <div className="split"><section className="card"><h2>{kind === 'teacher' ? 'Register a teacher' : 'Add a parent'}</h2>{message && <Notice>{message}</Notice>}{error && <Notice error>{error}</Notice>}<form onSubmit={save}><fieldset disabled={busy}><legend className="sr-only">Account registration</legend>{page.Role === 'admin' && <Field label="Account type"><select value={kind} onChange={e => { setKind(e.target.value); setError(''); setMessage(''); }}><option value="teacher">Teacher</option><option value="parent">Parent</option></select></Field>}<Field label="Full name *"><input name="full_name" required autoComplete="off"/></Field><Field label="Email address *"><input name="email" type="email" required autoComplete="off"/></Field><Field label="Phone number *"><input name="phone_number" type="tel" required/></Field>{kind === 'teacher' ? <Field label="Employee role"><select name="employee_role" defaultValue="Subject Teacher"><option>Class Teacher</option><option>Subject Teacher</option><option>Admin Staff</option></select></Field> : <><Field label="Child registration number *"><input name="child_reg_number" required/></Field><Field label="Temporary password *"><input name="password" type="password" minLength={6} required autoComplete="new-password"/></Field><label className="check"><input name="sms_consent" type="checkbox"/> Parent agreed to receive SMS updates</label></>}<button type="submit">{busy ? 'Saving…' : kind === 'teacher' ? 'Register Teacher' : 'Save Parent'}</button></fieldset></form></section><aside className="notice"><h2>Account guidance</h2>{kind === 'teacher' ? <p>A one-time password is generated and emailed by the server. Subject assignments are managed from the Teachers page after registration.</p> : <p>An existing parent email links this child to that account without overwriting its password. Tick SMS consent only if the parent has agreed.</p>}<p>Students apply through the public admissions form and are admitted from Pending Registrations.</p><a href={href(page.Role === 'staff' ? '/admin-staff/pending-students' : '/admin/pending-students')}>Review pending applications →</a></aside></div>;
}
interface StudentHistoryData {
    student: Person & {
        status_label: string;
        registered_at: string;
        departure_reason: string;
        departure_notes: string;
        departed_at: string;
        graduated_at: string;
        graduation_session: string;
    };
    parents: Person[];
    history: {
        previous_class: string;
        new_class: string;
        session: string;
        promoted_at: string;
        status: string;
    }[];
    results: {
        subject: string;
        total_score: number;
        grade: string;
        term: string;
        session: string;
        admin_remark: string;
    }[];
}
export function StudentHistory({ id, onClose }: {
    id: number;
    onClose: () => void;
}) { const resource = useResource<StudentHistoryData>(`/promotion/history?student_id=${id}`), d = resource.data; return <Modal title={d?.student.full_name || 'Student record'} onClose={onClose}><ResourceState resource={resource}/>{d && <><p>{d.student.reg_number} · {d.student.class} · {d.student.status_label}</p><p>{d.student.email} · {d.student.phone_number || 'No phone provided'}</p><p>Registered: {d.student.registered_at}</p>{d.student.departed_at && <Notice>Departure: {d.student.departed_at} · {d.student.departure_reason}<p>{d.student.departure_notes}</p></Notice>}{d.student.graduated_at && <Notice>Graduated: {d.student.graduated_at} · {d.student.graduation_session}</Notice>}<h3>Linked parents</h3><Table label="Linked parents" headers={['Name', 'Email', 'Phone']} rows={(d.parents || []).map(p => [p.full_name, p.email, p.phone_number])}/><h3>Academic history</h3><Table label="Academic history" headers={['Previous class', 'New class', 'Session', 'Date', 'Status']} rows={(d.history || []).map(h => [h.previous_class, h.new_class, h.session, h.promoted_at, h.status])}/><h3>Published results</h3><Table label="Published historical results" headers={['Subject', 'Total', 'Grade', 'Session', 'Term']} rows={(d.results || []).map(r => [r.subject, r.total_score, r.grade, r.session, r.term])}/></>}</Modal>; }
function Departure({ student, onClose, onSaved }: {
    student: Person;
    onClose: () => void;
    onSaved: () => void;
}) {
    const reasons = useResource<{
        value: string;
        label: string;
    }[]>('/promotion/departure-reasons'), [busy, setBusy] = useState(false), [error, setError] = useState('');
    async function save(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        const d = new FormData(e.currentTarget);
        setBusy(true);
        setError('');
        try {
            await request('/promotion/departure', 'POST', { student_id: student.id, reason: d.get('reason'), notes: d.get('notes'), departed_at: d.get('departed_at') });
            onSaved();
            onClose();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <Modal title="Record student departure" onClose={() => {
            if (!busy)
                onClose();
        }}><p>{student.full_name} · {student.reg_number}</p><p>This archives the student while preserving academic and payment history. It does not record graduation.</p><ResourceState resource={reasons}/>{error && <Notice error>{error}</Notice>}<form onSubmit={save}><fieldset disabled={busy || reasons.loading || !!reasons.error}><Field label="Reason *"><select name="reason" required defaultValue=""><option value="">Choose reason</option>{reasons.data?.map(r => <option key={r.value} value={r.value}>{r.label}</option>)}</select></Field><Field label="Departure date" hint="Leave blank to use today."><input name="departed_at" type="date"/></Field><Field label="Notes"><textarea name="notes" rows={4}/></Field><button type="submit">{busy ? 'Saving…' : 'Confirm departure'}</button></fieldset></form></Modal>;
}
function ParentChildren({ parent }: {
    parent: Person;
}) {
    const children = useResource<Person[]>(`/parent/${parent.id}/children`), students = useResource<Person[]>('/student/all');
    const [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');
    async function link(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        const d = new FormData(e.currentTarget);
        setBusy(true);
        setError('');
        try {
            const result = await request<{
                message: string;
            }>('/parent/link-child', 'POST', { parent_id: parent.id, student_id: Number(d.get('student')) });
            setMessage(result.message || 'Child linked.');
            children.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <><h3>Linked children</h3><ResourceState resource={children}/>{children.data && <Table label="Linked children" headers={['Student', 'Reg Number', 'Class', 'Session']} rows={children.data.map(c => [c.full_name, c.reg_number, c.class, c.session])}/>}<ResourceState resource={students}/>{error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}<form onSubmit={link}><fieldset disabled={busy || students.loading}><Field label="Add an existing child"><select name="student" required defaultValue=""><option value="">Select student</option>{students.data?.filter(s => !children.data?.some(c => c.id === s.id)).map(s => <option key={s.id} value={s.id}>{s.full_name} · {s.reg_number}</option>)}</select></Field><button type="submit">{busy ? 'Linking…' : 'Link child'}</button></fieldset></form></>;
}
interface Assignment {
    id: number;
    class_name: string;
    subject_name: string;
}
function AssignmentSubject({ classID, teacherID, onSaved }: {
    classID: number;
    teacherID: number;
    onSaved: () => void;
}) {
    const resource = useResource<{
        id: number;
        name: string;
    }[]>(`/result/subjects-for-class?class_id=${classID}`), [busy, setBusy] = useState(false), [error, setError] = useState('');
    async function save(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        const d = new FormData(e.currentTarget);
        setBusy(true);
        setError('');
        try {
            await request(`/teacher/${teacherID}/assignments`, 'POST', { class_id: classID, subject_id: Number(d.get('subject')) });
            onSaved();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <><ResourceState resource={resource}/>{error && <Notice error>{error}</Notice>}<form onSubmit={save}><fieldset disabled={busy || resource.loading || !resource.data?.length}><Field label="Subject"><select name="subject" required defaultValue=""><option value="">Select subject</option>{resource.data?.map(s => <option key={s.id} value={s.id}>{s.name}</option>)}</select></Field><button type="submit">{busy ? 'Adding…' : 'Add assignment'}</button></fieldset>{!resource.loading && !resource.error && !resource.data?.length && <p>This class has no subjects on its timetable.</p>}</form></>;
}
function Assignments({ teacher }: {
    teacher: Person;
}) {
    const resource = useResource<{
        assignments: Assignment[];
    }>(`/teacher/${teacher.id}/assignments`), classes = useResource<{
        id: number;
        name: string;
    }[]>('/classes');
    const [classID, setClass] = useState(''), [busy, setBusy] = useState(false), [error, setError] = useState(''), [removing, setRemoving] = useState<Assignment | null>(null);
    async function remove() {
        if (!removing || busy)
            return;
        setBusy(true);
        setError('');
        try {
            await request(`/teacher/assignments/${removing.id}`, 'DELETE');
            setRemoving(null);
            resource.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <><h3>Teaching assignments</h3><p>Assignments authorize score entry for a specific class and subject.</p><ResourceState resource={resource}/>{error && <Notice error>{error}</Notice>}{resource.data && <Table label="Teaching assignments" headers={['Class', 'Subject', 'Action']} rows={resource.data.assignments.map(a => [a.class_name, a.subject_name, <button className="secondary" disabled={busy} onClick={() => setRemoving(a)}>Remove</button>])}/>} {removing && <div className="notice"><p>Remove access to {removing.class_name} · {removing.subject_name}?</p><div className="actions"><button disabled={busy} onClick={remove}>Confirm removal</button><button disabled={busy} className="secondary" onClick={() => setRemoving(null)}>Cancel</button></div></div>}<ResourceState resource={classes}/><Field label="Assign class"><select value={classID} onChange={e => setClass(e.target.value)}><option value="">Select class</option>{classes.data?.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}</select></Field>{classID && <AssignmentSubject key={classID} classID={Number(classID)} teacherID={teacher.id} onSaved={resource.reload}/>}</>;
}
function PersonDetail({ kind, person, onClose }: {
    kind: 'teacher' | 'parent';
    person: Person;
    onClose: () => void;
}) { const resource = useResource<Person>(`/${kind}/${person.id}`), d = resource.data; return <Modal title={person.full_name} onClose={onClose}><ResourceState resource={resource}/>{d && <><p>{d.email} · {d.phone_number || 'No phone provided'}</p>{kind === 'teacher' ? <><p>{d.employee_number} · {d.employee_role} · {d.subject}</p><Assignments teacher={d}/></> : <ParentChildren parent={d}/>}</>}</Modal>; }
export function Directory({ kind }: {
    kind: 'student' | 'teacher' | 'parent';
}) {
    const resource = useResource<Person[]>(`/${kind}/all`);
    const [search, setSearch] = useState(''), [classFilter, setClassFilter] = useState(''), [detail, setDetail] = useState<Person | null>(null), [departing, setDeparting] = useState<Person | null>(null), [deleting, setDeleting] = useState<Person | null>(null), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');
    async function remove() {
        if (!deleting || busy)
            return;
        setBusy(true);
        setError('');
        try {
            const result = await request<{
                message: string;
            }>(`/${kind}/${deleting.id}`, 'DELETE');
            setMessage(result.message || 'Record updated.');
            setDeleting(null);
            resource.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    async function attendance(person: Person, present: boolean) {
        if (busy)
            return;
        setBusy(true);
        setError('');
        try {
            await request(`/teacher/${person.id}/attendance`, 'PUT', { is_present: present });
            resource.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    const filtered = (resource.data || []).filter(person => `${person.full_name} ${person.email} ${person.reg_number || ''} ${person.employee_number || ''}`.toLowerCase().includes(search.toLowerCase()) && (!classFilter || person.class === classFilter));
    function exportStudents() {
        const cell = (value: unknown) => {
            const text = String(value ?? '');
            // Neutralize spreadsheet formulas in user-supplied names and contact fields.
            return '"' + (/^[=+@\-\t\r\n]/.test(text) ? "'" : '') + text.replaceAll('"', '""') + '"';
        };
        const rows = [['Name', 'Registration number', 'Class', 'Session', 'Email', 'Phone'], ...filtered.map(person => [person.full_name, person.reg_number, person.class, person.session, person.email, person.phone_number])];
        const url = URL.createObjectURL(new Blob(['\ufeff' + rows.map(row => row.map(cell).join(',')).join('\r\n')], {type: 'text/csv;charset=utf-8'}));
        const link = document.createElement('a'); link.href = url; link.download = 'rccu-students.csv'; link.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
    }
    const actions = (person: Person) => <div className="actions"><button className="secondary" onClick={() => setDetail(person)}>View details</button>{kind === 'student' && <button className="secondary" onClick={() => setDeparting(person)}>Record departure</button>}<button className="secondary" onClick={() => { setError(''); setDeleting(person); }}>{kind === 'student' ? 'Remove' : 'Delete'}</button></div>;
    const attendanceControl = (person: Person) => <label className="check"><input aria-label={`Mark ${person.full_name} present`} type="checkbox" checked={!!person.is_present} disabled={busy} onChange={e => attendance(person, e.target.checked)}/>{person.is_present ? 'Present' : 'Not marked'}</label>;
    return <div className="stack">{message && <Notice>{message}</Notice>}{error && !deleting && <Notice error>{error}</Notice>}<section className="card">
        <h2>{kind === 'teacher' ? 'Teaching team' : kind === 'student' ? 'Active student directory' : 'Parent directory'}</h2>
        <div className="actions"><button className="secondary" disabled={resource.loading || busy} onClick={resource.reload}>Refresh</button>{kind !== 'student' && <a className="button" href={href(`/admin/registration${kind === 'parent' ? '?category=parent' : ''}`)}>Register account</a>}{kind === 'student' && <button className="secondary" disabled={!filtered.length || resource.loading} onClick={exportStudents}>Export CSV</button>}</div>
        <div className="form-grid"><Field label="Search directory"><input type="search" value={search} onChange={e => setSearch(e.target.value)} placeholder="Name, email or registration number"/></Field>{kind === 'student' && <Field label="Filter by class"><select value={classFilter} onChange={e => setClassFilter(e.target.value)}><option value="">All classes</option>{[...new Set(resource.data?.map(person => person.class).filter(Boolean))].sort().map(name => <option key={name} value={name}>{name}</option>)}</select></Field>}</div>
        <ResourceState resource={resource}/>
        {resource.data && (kind === 'teacher' ? <div className="teacher-list">{filtered.length ? filtered.map(person => <article className="teacher-card" key={person.id}><h3>{person.full_name}</h3><p>{person.employee_number} · {person.employee_role}<br/>{person.subject || 'Subject not assigned'}<br/>{person.email} · {person.phone_number || 'No phone provided'}</p>{attendanceControl(person)}{actions(person)}</article>) : <p>No teachers match your search.</p>}</div> : <Table label={`${kind} directory`} headers={['Name', 'Reference', 'Email / Phone', kind === 'student' ? 'Class / Session' : 'Child reference', 'Actions']} rows={filtered.map(person => [person.full_name, person.reg_number || person.employee_number || '—', <>{person.email}<br />{person.phone_number || '—'}</>, kind === 'student' ? `${person.class} · ${person.session}` : person.child_reg_number || 'See linked children', actions(person)])}/>)}</section>{detail && (kind === 'student' ? <StudentHistory id={detail.id} onClose={() => setDetail(null)}/> : <PersonDetail kind={kind} person={detail} onClose={() => setDetail(null)}/>)}{departing && <Departure student={departing} onClose={() => setDeparting(null)} onSaved={resource.reload}/>} {deleting && <Modal title={kind === 'student' ? 'Remove this student?' : `Delete this ${kind}?`} onClose={() => {
                if (!busy)
                    setDeleting(null);
            }}><p><strong>{deleting.full_name}</strong> · {deleting.email}</p><p>{kind === 'student' ? 'This deactivates the student and revokes portal access. Academic and payment history is preserved.' : kind === 'parent' ? 'This deletes the parent account and its child links, and revokes its sessions. Student records are preserved.' : 'This deletes the employee account and revokes its sessions. Existing result records are preserved.'}</p>{error && <Notice error>{error}</Notice>}<div className="actions"><button disabled={busy} onClick={remove}>{busy ? 'Processing…' : 'Confirm'}</button><button className="secondary" disabled={busy} onClick={() => setDeleting(null)}>Cancel</button></div></Modal>}</div>;
}
