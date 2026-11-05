import { useState, type FormEvent } from 'react';
import { request } from './api';
import { Field, Notice } from './components';
import { Table } from './dashboards';
import { Modal } from './modal';
import { ResourceState, useResource } from './office';
import { page, href, asset } from './types';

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
    avatar_path?: string;
    gender?: string;
    guardian_name?: string;
    guardian_email?: string;
    guardian_phone?: string;
    guardian_relationship?: string;
    result_path?: string;
    verification_status?: string;
}

export function getStudentAvatarUrl(avatarPath?: string): string {
    if (!avatarPath) return asset('default-avatar.svg');
    if (avatarPath.startsWith('http://') || avatarPath.startsWith('https://') || avatarPath.startsWith('/')) {
        return avatarPath;
    }
    return asset(avatarPath);
}
/**
 * Parent accounts come out of the admission record: the office creates one here once it
 * has verified the guardian's relationship with the family, as the guardian's notice asks
 * them to arrange. The guardian gets their own activation link, for their own account.
 * If that email already has an account, the child is linked and its login is left alone.
 */
function GuardianAccountAction({ fullName, email, phone, regNumber }: {
    fullName: string;
    email: string;
    phone: string;
    regNumber: string;
}) {
    const [verified, setVerified] = useState(false), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');
    async function create() {
        setBusy(true);
        setError('');
        setMessage('');
        try {
            const result = await request<{ message: string }>('/parent/register', 'POST', { full_name: fullName, email, phone_number: phone, child_reg_number: regNumber });
            // Not reloading the record here: that would unmount this and lose the message,
            // which may be the only sign that the activation email failed.
            setMessage(result.message);
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return (
        <div style={{ marginTop: '16px' }}>
            <h4>Parent Portal Access</h4>
            {message && <Notice>{message}</Notice>}
            {error && <Notice error>{error}</Notice>}
            <label className="check">
                <input type="checkbox" checked={verified} onChange={e => setVerified(e.target.checked)} />
                <span>I have verified that this person is the student's parent or guardian.</span>
            </label>
            <button className="secondary" disabled={!verified || busy} onClick={create}>{busy ? 'Sending…' : `Create or link parent account for ${email}`}</button>
        </div>
    );
}
export function AccountRegistration() {
    const [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');
    async function save(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        const form = e.currentTarget;
        const d = new FormData(form);
        const payload = {
            full_name: String(d.get('full_name') || '').trim(),
            email: String(d.get('email') || '').trim(),
            phone_number: String(d.get('phone_number') || '').trim(),
            employee_role: String(d.get('employee_role') || 'Subject Teacher').trim()
        };
        setBusy(true);
        setMessage('');
        setError('');
        try {
            const result = await request<{
                message: string;
            }>('/teacher/register', 'POST', payload);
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
    return (
        <div className="split">
            <section className="card">
                <h2>Register a Teacher</h2>
                {message && <Notice>{message}</Notice>}
                {error && <Notice error>{error}</Notice>}
                <form onSubmit={save}>
                    <fieldset disabled={busy}>
                        <legend className="sr-only">Teacher onboarding registration</legend>
                        <Field label="Full name *">
                            <input name="full_name" required autoComplete="off" placeholder="e.g. David Okon" />
                        </Field>
                        <Field label="Email address *">
                            <input name="email" type="email" required autoComplete="off" placeholder="teacher@rccu.ng" />
                        </Field>
                        <Field label="Phone number *">
                            <input name="phone_number" type="tel" required placeholder="08012345678" />
                        </Field>
                        <Field label="Employee role">
                            <select name="employee_role" defaultValue="Subject Teacher">
                                <option>Class Teacher</option>
                                <option>Subject Teacher</option>
                                <option>Admin Staff</option>
                            </select>
                        </Field>
                        <button type="submit">{busy ? 'Saving…' : 'Register Teacher'}</button>
                    </fieldset>
                </form>
            </section>
            <aside className="notice">
                <h2>Account guidance</h2>
                <p>Teachers are onboarded by the school administrator.</p>
                <p>Students apply through the public admissions form.</p>
                <p>Parent/Guardian accounts are created through the student admission process and activated after the required verification.</p>
                <p>No password is chosen or sent. Each new account owner receives a single-use activation link at their own email address, and chooses their own password. Subject assignments are managed from the Teachers page after registration.</p>
                <a href={href(page.Role === 'staff' ? '/admin-staff/pending-students' : '/admin/pending-students')}>Review pending applications →</a>
            </aside>
        </div>
    );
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
        guardian_name?: string;
        guardian_email?: string;
        guardian_phone?: string;
        guardian_relationship?: string;
        academic_result_on_file?: boolean;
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

export function StudentCard({
    student,
    onViewDetails
}: {
    student: Person;
    onViewDetails: (student: Person) => void;
}) {
    const avatarUrl = getStudentAvatarUrl(student.avatar_path);
    const statusText = student.status ? (student.status.charAt(0).toUpperCase() + student.status.slice(1)) : 'Active';
    const statusClass = (student.status || 'active').toLowerCase();

    return (
        <article className="student-card" data-student-id={student.id}>
            <div className="student-card-passport-wrap">
                <img
                    src={avatarUrl}
                    alt={`${student.full_name}'s passport`}
                    className="student-card-passport"
                    loading="lazy"
                    onError={(e) => {
                        if (!e.currentTarget.src.endsWith('default-avatar.svg')) {
                            e.currentTarget.src = asset('default-avatar.svg');
                        }
                    }}
                />
            </div>
            <h3 className="student-card-name" title={student.full_name}>{student.full_name}</h3>
            <div className="student-card-class-status">
                <span>{student.class || 'Unassigned'}</span>
                <span className="dot-sep" aria-hidden="true">·</span>
                <span className={`student-status-badge status-${statusClass}`}>{statusText}</span>
            </div>
            <div className="student-card-reg">{student.reg_number || 'Pending'}</div>
            <div className="student-card-actions">
                <button
                    type="button"
                    className="button student-card-btn"
                    onClick={() => onViewDetails(student)}
                >
                    View Details
                </button>
            </div>
        </article>
    );
}

export function StudentHistory({
    id,
    studentFallback,
    onClose,
    onDepart,
    onRemove,
    canManage = true
}: {
    id: number;
    studentFallback?: Person | null;
    onClose: () => void;
    onDepart?: () => void;
    onRemove?: () => void;
    canManage?: boolean;
}) {
    const resource = useResource<StudentHistoryData>(`/promotion/history?student_id=${id}`);
    const d = resource.data;
    const student = d?.student || studentFallback;
    const avatarUrl = getStudentAvatarUrl(d?.student.avatar_path || studentFallback?.avatar_path);

    return (
        <Modal title={student?.full_name || 'Student record'} onClose={onClose}>
            <ResourceState resource={resource} />
            {student && (
                <div className="student-detail-profile">
                    {/* A. STUDENT INFORMATION */}
                    <div className="student-history-profile-header">
                        <div className="student-modal-avatar-wrap">
                            <img
                                className="student-modal-avatar"
                                src={avatarUrl}
                                alt={`${student.full_name}'s passport`}
                                onError={(e) => {
                                    if (!e.currentTarget.src.endsWith('default-avatar.svg')) {
                                        e.currentTarget.src = asset('default-avatar.svg');
                                    }
                                }}
                            />
                        </div>
                        <div className="student-modal-info">
                            <h3>{student.full_name}</h3>
                            <p><strong>Registration Number:</strong> {student.reg_number || '—'}</p>
                            <p><strong>Class &amp; Session:</strong> {student.class || '—'} {student.session ? `· ${student.session}` : ''}</p>
                            <p>
                                <strong>Status:</strong>{' '}
                                <span className={`student-status-badge status-${(student.status || 'active').toLowerCase()}`}>
                                    {d?.student.status_label || student.status || 'Active'}
                                </span>
                            </p>
                            {d?.student.registered_at && <p><strong>Registered:</strong> {d.student.registered_at}</p>}
                            <p><strong>Contact:</strong> {student.email} · {student.phone_number || 'No phone provided'}</p>
                        </div>
                    </div>

                    {d?.student.departed_at && (
                        <Notice>
                            <strong>Departure:</strong> {d.student.departed_at} · {d.student.departure_reason}
                            <p>{d.student.departure_notes}</p>
                        </Notice>
                    )}
                    {d?.student.graduated_at && (
                        <Notice>
                            <strong>Graduated:</strong> {d.student.graduated_at} · {d.student.graduation_session}
                        </Notice>
                    )}

                    {/* B. PARENT/GUARDIAN INFORMATION */}
                    <div className="student-guardian-box">
                        <h3>Parent &amp; Guardian Information</h3>
                        <div className="student-guardian-grid">
                            <div className="student-guardian-item">
                                <span>Guardian Name</span>
                                <strong>{d?.student.guardian_name || 'Not provided'}</strong>
                            </div>
                            <div className="student-guardian-item">
                                <span>Relationship</span>
                                <strong>{d?.student.guardian_relationship || 'Parent/Guardian'}</strong>
                            </div>
                            <div className="student-guardian-item">
                                <span>Guardian Phone</span>
                                <strong>{d?.student.guardian_phone || 'Not provided'}</strong>
                            </div>
                            <div className="student-guardian-item">
                                <span>Guardian Email</span>
                                <strong>{d?.student.guardian_email || 'Not provided'}</strong>
                            </div>
                        </div>

                        {d?.parents && d.parents.length > 0 && (
                            <div style={{ marginTop: '16px' }}>
                                <h4>Linked Parent Accounts</h4>
                                <Table
                                    label="Linked parents"
                                    headers={['Name', 'Email', 'Phone']}
                                    rows={d.parents.map(p => [p.full_name, p.email, p.phone_number || '—'])}
                                />
                            </div>
                        )}
                        {d?.student.guardian_email && student?.reg_number && (
                            <GuardianAccountAction
                                fullName={d.student.guardian_name || ''}
                                email={d.student.guardian_email}
                                phone={d.student.guardian_phone || ''}
                                regNumber={student.reg_number}
                            />
                        )}
                    </div>

                    {/* C. ADMISSION DOCUMENTS */}
                    <div className="student-guardian-box">
                        <h3>Admission Documents &amp; Verification</h3>
                        <p style={{ margin: '6px 0 12px', fontSize: '0.92rem' }}>
                            Passport photographs and previous academic results are reviewed by the school office during intake approval.
                        </p>
                        {d?.student.academic_result_on_file
                            ? <a className="button secondary" href={`/registration/${d.student.id}/document`} target="_blank" rel="noopener noreferrer">Open academic result</a>
                            : <p style={{ margin: 0, fontSize: '0.9rem' }}>No academic result is on file for this student.</p>}
                    </div>

                    {/* D. ACADEMIC INFORMATION */}
                    {d?.history && d.history.length > 0 && (
                        <>
                            <h3>Academic History</h3>
                            <Table
                                label="Academic history"
                                headers={['Previous class', 'New class', 'Session', 'Date', 'Status']}
                                rows={d.history.map(h => [h.previous_class, h.new_class, h.session, h.promoted_at, h.status])}
                            />
                        </>
                    )}

                    {d?.results && d.results.length > 0 && (
                        <>
                            <h3>Published Results</h3>
                            <Table
                                label="Published historical results"
                                headers={['Subject', 'Total', 'Grade', 'Session', 'Term']}
                                rows={d.results.map(r => [r.subject, r.total_score, r.grade, r.session, r.term])}
                            />
                        </>
                    )}

                    {/* E. ADMINISTRATIVE ACTIONS */}
                    {canManage && (onDepart || onRemove) && (
                        <div className="student-modal-admin-actions">
                            {onDepart && (
                                <button type="button" className="button secondary" onClick={onDepart}>
                                    Record Departure
                                </button>
                            )}
                            {onRemove && (
                                <button type="button" className="button secondary remove-btn" onClick={onRemove}>
                                    Remove Student
                                </button>
                            )}
                        </div>
                    )}
                </div>
            )}
        </Modal>
    );
}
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
    async function verifyLink(studentID: number) {
        setBusy(true);
        setError('');
        setMessage('');
        try {
            const result = await request<{ message: string }>('/parent/verify-link', 'POST', { parent_id: parent.id, student_id: studentID });
            setMessage(result.message);
            children.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <><h3>Linked children</h3><ResourceState resource={children}/>{children.data && <Table label="Linked children" headers={['Student', 'Reg Number', 'Class', 'Session', 'Relationship']} rows={children.data.map(c => [c.full_name, c.reg_number, c.class, c.session, c.verification_status === 'verified' ? 'Verified' : <button className="secondary" disabled={busy} onClick={() => verifyLink(c.id)}>Verify (parent cannot see this child yet)</button>])}/>}<ResourceState resource={students}/>{error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}<form onSubmit={link}><fieldset disabled={busy || students.loading}><Field label="Add an existing child"><select name="student" required defaultValue=""><option value="">Select student</option>{students.data?.filter(s => !children.data?.some(c => c.id === s.id)).map(s => <option key={s.id} value={s.id}>{s.full_name} · {s.reg_number}</option>)}</select></Field><button type="submit">{busy ? 'Linking…' : 'Link child'}</button></fieldset></form></>;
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
    async function resendActivation(person: Person) {
        setError('');
        setMessage('');
        try {
            const result = await request<{ message: string }>(`/account/${kind}/${person.id}/resend-activation`, 'POST');
            setMessage(result.message);
        }
        catch (err) {
            setError((err as Error).message);
        }
    }
    const parentActions = (person: Person) => (
        <div className="actions">
            <button className="secondary" onClick={() => setDetail(person)}>View details</button>
            <button className="secondary" onClick={() => resendActivation(person)}>Resend activation</button>
            <button className="secondary" onClick={() => { setError(''); setDeleting(person); }}>Delete</button>
        </div>
    );
    const teacherActions = (person: Person) => (
        <div className="actions">
            <button className="secondary" onClick={() => setDetail(person)}>View details</button>
            <button className="secondary" onClick={() => resendActivation(person)}>Resend activation</button>
            <button className="secondary" onClick={() => { setError(''); setDeleting(person); }}>Delete</button>
        </div>
    );
    const attendanceControl = (person: Person) => <label className="check"><input aria-label={`Mark ${person.full_name} present`} type="checkbox" checked={!!person.is_present} disabled={busy} onChange={e => attendance(person, e.target.checked)}/>{person.is_present ? 'Present' : 'Not marked'}</label>;

    return (
        <div className="stack">
            {message && <Notice>{message}</Notice>}
            {error && !deleting && <Notice error>{error}</Notice>}
            <section className="card">
                <h2>{kind === 'teacher' ? 'Teaching team' : kind === 'student' ? 'Active student directory' : 'Parent directory'}</h2>
                <div className="actions">
                    <button className="secondary" disabled={resource.loading || busy} onClick={resource.reload}>Refresh</button>
                    {kind === 'teacher' && <a className="button" href={href('/admin/onboard')}>Onboard</a>}
                    {kind === 'student' && <button className="secondary" disabled={!filtered.length || resource.loading} onClick={exportStudents}>Export CSV</button>}
                </div>
                <div className="form-grid">
                    <Field label="Search directory">
                        <input
                            type="search"
                            value={search}
                            onChange={e => setSearch(e.target.value)}
                            placeholder={kind === 'student' ? 'Name or registration number' : 'Name, email or phone'}
                        />
                    </Field>
                    {kind === 'student' && (
                        <Field label="Filter by class">
                            <select value={classFilter} onChange={e => setClassFilter(e.target.value)}>
                                <option value="">All classes</option>
                                {[...new Set(resource.data?.map(person => person.class).filter(Boolean))].sort().map(name => (
                                    <option key={name} value={name}>{name}</option>
                                ))}
                            </select>
                        </Field>
                    )}
                </div>
                <ResourceState resource={resource} />
                {resource.data && (
                    kind === 'student' ? (
                        filtered.length ? (
                            <div className="student-card-grid">
                                {filtered.map(person => (
                                    <StudentCard
                                        key={person.id}
                                        student={person}
                                        onViewDetails={s => setDetail(s)}
                                    />
                                ))}
                            </div>
                        ) : (
                            <div className="empty-directory-notice">
                                <p>No students match your search or selected class.</p>
                            </div>
                        )
                    ) : kind === 'teacher' ? (
                        <div className="teacher-list">
                            {filtered.length ? filtered.map(person => (
                                <article className="teacher-card" key={person.id}>
                                    <h3>{person.full_name}</h3>
                                    <p>
                                        {person.employee_number} · {person.employee_role}<br />
                                        {person.subject || 'Subject not assigned'}<br />
                                        {person.email} · {person.phone_number || 'No phone provided'}
                                    </p>
                                    {attendanceControl(person)}
                                    {teacherActions(person)}
                                </article>
                            )) : <p>No teachers match your search.</p>}
                        </div>
                    ) : (
                        <Table
                            label={`${kind} directory`}
                            headers={['Name', 'Reference', 'Email / Phone', 'Child reference', 'Actions']}
                            rows={filtered.map(person => [
                                person.full_name,
                                person.reg_number || person.employee_number || '—',
                                <>{person.email}<br />{person.phone_number || '—'}</>,
                                person.child_reg_number || 'See linked children',
                                parentActions(person)
                            ])}
                        />
                    )
                )}
            </section>
            {detail && (
                kind === 'student' ? (
                    <StudentHistory
                        id={detail.id}
                        studentFallback={detail}
                        onClose={() => setDetail(null)}
                        onDepart={() => {
                            setDeparting(detail);
                            setDetail(null);
                        }}
                        onRemove={() => {
                            setError('');
                            setDeleting(detail);
                            setDetail(null);
                        }}
                        canManage={page.Role === 'admin' || page.Role === 'staff'}
                    />
                ) : (
                    <PersonDetail kind={kind} person={detail} onClose={() => setDetail(null)} />
                )
            )}
            {departing && <Departure student={departing} onClose={() => setDeparting(null)} onSaved={resource.reload} />}
            {deleting && (
                <Modal
                    title={kind === 'student' ? 'Remove this student?' : `Delete this ${kind}?`}
                    onClose={() => {
                        if (!busy)
                            setDeleting(null);
                    }}
                >
                    <p><strong>{deleting.full_name}</strong> · {deleting.email}</p>
                    <p>
                        {kind === 'student'
                            ? 'This deactivates the student and revokes portal access. Academic and payment history is preserved.'
                            : kind === 'parent'
                            ? 'This deletes the parent account and its child links, and revokes its sessions. Student records are preserved.'
                            : 'This deletes the employee account and revokes its sessions. Existing result records are preserved.'}
                    </p>
                    {error && <Notice error>{error}</Notice>}
                    <div className="actions">
                        <button disabled={busy} onClick={remove}>{busy ? 'Processing…' : 'Confirm'}</button>
                        <button className="secondary" disabled={busy} onClick={() => setDeleting(null)}>Cancel</button>
                    </div>
                </Modal>
            )}
        </div>
    );
}
