import { useEffect, useState, type FormEvent, type ReactNode } from 'react';
import { request } from './api';
import { Field, Notice } from './components';
import { Table } from './dashboards';
import { Modal } from './modal';
export function useResource<T>(path: string) {
    const [data, setData] = useState<T | null>(null), [loading, setLoading] = useState(true), [error, setError] = useState(''), [version, setVersion] = useState(0);
    useEffect(() => {
        const ctrl = new AbortController();
        setLoading(true);
        setError('');
        setData(null);
        request<T>(path, 'GET', undefined, ctrl.signal).then(setData).catch(e => {
            if (e.name !== 'AbortError')
                setError(e.message);
        }).finally(() => {
            if (!ctrl.signal.aborted)
                setLoading(false);
        });
        return () => ctrl.abort();
    }, [path, version]);
    return { data, loading, error, reload: () => setVersion(v => v + 1) };
}
export function ResourceState({ resource }: {
    resource: {
        loading: boolean;
        data?: unknown;
        error: string;
        reload: () => void;
    };
}) { return resource.loading ? <p role="status">Loading…</p> : resource.error ? <Notice error>{resource.error}<p><button className="secondary" onClick={resource.reload}>Try again</button></p></Notice> : resource.data === null ? <p>No records to display.</p> : null; }
interface ClassRow {
    id: number;
    name: string;
    student_count: number;
}
interface ClassStudent {
    id: number;
    full_name: string;
    reg_number: string;
    gender: string;
    status: string;
    has_published_results: boolean;
}
function Roster({ id, name }: {
    id: number;
    name: string;
}) {
    const resource = useResource<{
        students: ClassStudent[];
    }>(`/classes/${id}/students`);
    return <section className="card"><h2>{name} · active students</h2><ResourceState resource={resource}/>{resource.data && <Table label="Class students" headers={['Student', 'Reg Number', 'Gender', 'Status', 'Published results']} rows={resource.data.students.map(s => [s.full_name, s.reg_number, s.gender || '—', s.status, s.has_published_results ? 'Available' : 'Not yet'])}/>}</section>;
}
export function ClassCards({ classes, selected, onSelect }: {
    classes: ClassRow[];
    selected?: number;
    onSelect: (item: ClassRow) => void;
}) {
    if (!classes.length) return <Notice>No classes are available.</Notice>;
    const rank = (name: string) => {
        const match = /^(Primary|JSS|SS)\s*(\d+)$/i.exec(name);
        return match ? ({primary: 0, jss: 6, ss: 9}[match[1].toLowerCase()] ?? 100) + Number(match[2]) : 100;
    };
    return <div className="class-grid" aria-label="Official classes">{[...classes].sort((a, b) => rank(a.name) - rank(b.name)).map(item => <article className={`card class-card${selected === item.id ? ' selected' : ''}`} key={item.id}>
        <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5"><path d="m2 9 10-5 10 5-10 5L2 9Z"/><path d="M6 11v6c4 3 8 3 12 0v-6M22 9v7"/></svg>
        <h2>{item.name}</h2><p>{item.student_count} active students</p>
        <button className="secondary" aria-pressed={selected === item.id} onClick={() => onSelect(item)}>View students<span className="sr-only"> in {item.name}</span><span aria-hidden="true"> →</span></button>
    </article>)}</div>;
}
export function Classes() {
    const resource = useResource<ClassRow[]>('/classes'), [chosen, setChosen] = useState<ClassRow | null>(null);
    return <div className="stack"><p>Official school classes. Select a class to view its active roster.</p><ResourceState resource={resource}/>
        {resource.data && <ClassCards classes={resource.data} selected={chosen?.id} onSelect={setChosen}/>}
        {chosen && <><div className="actions"><button className="secondary" onClick={() => setChosen(null)}>Back to all classes</button></div><Roster key={chosen.id} id={chosen.id} name={chosen.name}/></>}
    </div>;
}

interface Pending {
    ID: number;
    FullName: string;
    Email: string;
    PhoneNumber: string;
    Class: string;
    Session: string;
    Gender: string;
    RegNumber: string;
    SubmittedAt: string;
    GuardianName: string;
    GuardianEmail: string;
    GuardianPhone: string;
    GuardianRelationship: string;
    AvatarPath?: string;
    PassportConfirmationType?: string;
    UniformExceptionReason?: string;
    AcademicResultPath?: string;
    DocumentURL?: string;
    AdmissionType?: string;
    PreviousSchool?: string;
    AcademicExceptionRequested?: boolean;
    AcademicExceptionReason?: string;
}
interface UndeliveredLogin {
    student_id: number;
    full_name: string;
    reg_number: string;
    email: string;
    status: string;
    attempts: number;
    last_error: string;
}
export function PendingRegistrations() {
    const resource = useResource<Pending[]>('/registration/pending'), [search, setSearch] = useState(''), [decision, setDecision] = useState<{
        student: Pending;
        action: 'approve' | 'reject';
    } | null>(null), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');
    const [photoVerified, setPhotoVerified] = useState(false);
    const [uniformExceptionApproved, setUniformExceptionApproved] = useState(false);
    const [academicResultVerified, setAcademicResultVerified] = useState(false);
    const [academicExceptionApproved, setAcademicExceptionApproved] = useState(false);

    const undelivered = useResource<UndeliveredLogin[]>('/registration/undelivered');
    const [deliveryFailed, setDeliveryFailed] = useState(false);
    const [resending, setResending] = useState(0);

    async function resend(studentID: number) {
        setResending(studentID);
        setError('');
        setMessage('');
        setDeliveryFailed(false);
        try {
            const result = await request<{ message: string }>(`/registration/${studentID}/resend-credentials`, 'POST');
            setMessage(result.message);
        }
        catch (err) {
            setMessage((err as Error).message);
            setDeliveryFailed(true);
        }
        finally {
            setResending(0);
            undelivered.reload();
        }
    }

    function resetVerification() {
        setPhotoVerified(false);
        setUniformExceptionApproved(false);
        setAcademicResultVerified(false);
        setAcademicExceptionApproved(false);
        setError('');
    }

    async function decide() {
        if (!decision || busy)
            return;
        if (decision.action === 'approve') {
            if (!photoVerified) {
                setError('Please verify the student passport photograph checklist before approving.');
                return;
            }
            if (decision.student.UniformExceptionReason && !uniformExceptionApproved) {
                setError('Please review and explicitly approve the uniform exception before approving admission.');
                return;
            }
            if (decision.student.AcademicResultPath && !academicResultVerified) {
                setError('Please review and verify the uploaded academic result before approving admission.');
                return;
            }
            if (decision.student.AcademicExceptionReason && !academicExceptionApproved) {
                setError('Please review and explicitly approve the academic result exception before approving admission.');
                return;
            }
        }
        setBusy(true);
        setError('');
        setMessage('');
        try {
            const result = await request<{
                message: string;
                notification_status?: string;
            }>(`/registration/${decision.student.ID}/${decision.action}`, 'POST');
            setMessage(result.message || 'Application updated.');
            setDeliveryFailed(result.notification_status === 'failed');
            setDecision(null);
            resetVerification();
            resource.reload();
            undelivered.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <div className="stack"><p>Review applications submitted through the public registration form.</p>{message && <Notice error={deliveryFailed}>{message}</Notice>}{undelivered.data && undelivered.data.length > 0 && <section className="card"><h2>Activation links not yet delivered</h2><p>These students are admitted but cannot sign in until the email reaches them. Delivery is retried automatically; you can also retry now. Each retry replaces the earlier link.</p><Table label="Undelivered activation links" headers={['Student', 'Reg Number', 'Email', 'Attempts', 'Last problem', 'Action']} rows={undelivered.data.map(n => [n.full_name, n.reg_number, n.email, n.attempts, n.last_error || 'Waiting for first attempt', <button className="secondary" style={{ whiteSpace: 'nowrap' }} disabled={resending !== 0} onClick={() => resend(n.student_id)}>{resending === n.student_id ? 'Sending…' : 'Resend'}</button>])}/></section>}<section className="card"><div className="actions"><button className="secondary" onClick={resource.reload} disabled={resource.loading || busy}>Refresh</button></div><Field label="Find an application"><input type="search" value={search} onChange={e => setSearch(e.target.value)} placeholder="Name, registration number, student email, or guardian details"/></Field><ResourceState resource={resource}/>{resource.data && <Table label="Pending registrations" headers={['Applicant', 'Reg Number', 'Email / Phone', 'Parent / Guardian', 'Class / Session', 'Submitted', 'Actions']} rows={resource.data.filter(s => `${s.FullName} ${s.RegNumber} ${s.Email} ${s.GuardianName || ''} ${s.GuardianEmail || ''}`.toLowerCase().includes(search.toLowerCase())).map(s => [s.FullName, s.RegNumber, <>{s.Email}<br />{s.PhoneNumber || 'No phone provided'}</>, <>{s.GuardianName || '—'}<br /><small>{s.GuardianEmail || 'No email'}{s.GuardianPhone ? ` · ${s.GuardianPhone}` : ''}</small></>, `${s.Class} · ${s.Session}`, new Date(s.SubmittedAt).toLocaleDateString(), <div className="actions"><button onClick={() => { resetVerification(); setDecision({ student: s, action: 'approve' }); }}>Approve</button><button className="secondary" onClick={() => { resetVerification(); setDecision({ student: s, action: 'reject' }); }}>Reject</button></div>])}/>}</section>{decision && <Modal title={decision.action === 'approve' ? 'Approve this application?' : 'Reject this application?'} onClose={() => {
                if (!busy)
                    setDecision(null);
            }}><p><strong>{decision.student.FullName}</strong> · {decision.student.RegNumber}</p>{decision.student.GuardianName && <p><strong>Parent / Guardian:</strong> {decision.student.GuardianName} ({decision.student.GuardianEmail || 'No email'}{decision.student.GuardianPhone ? ` · ${decision.student.GuardianPhone}` : ''})</p>}{decision.action === 'approve' && (
                <>
                    <div className="admin-photo-verification" style={{ margin: '16px 0', padding: '16px', background: '#f8fafc', borderRadius: '12px', border: '1px solid #d2dced' }}>
                        <h4 style={{ margin: '0 0 10px 0', fontSize: '0.92rem', color: 'var(--navy)', textTransform: 'uppercase' }}>PASSPORT PHOTOGRAPH VERIFICATION</h4>
                        <div style={{ display: 'flex', gap: '16px', alignItems: 'flex-start', flexWrap: 'wrap' }}>
                            <div className="passport-preview" style={{ width: '130px', height: '130px', margin: 0, flexShrink: 0 }}>
                                <img src={decision.student.AvatarPath || '/static/assets/img/default-avatar.svg'} alt={decision.student.FullName} />
                            </div>
                            <div style={{ flex: '1', minWidth: '200px', fontSize: '0.84rem' }}>
                                <p style={{ margin: '0 0 6px 0', fontWeight: 600, color: 'var(--navy)' }}>Admin Verification Checklist:</p>
                                <ul style={{ margin: 0, paddingLeft: '16px', lineHeight: 1.5, color: '#334155' }}>
                                    <li>Plain white background confirmed</li>
                                    <li>Official school uniform visible (or approved exception)</li>
                                    <li>Face fully visible, front-facing, and clear</li>
                                </ul>
                                {decision.student.UniformExceptionReason ? (
                                    <div style={{ marginTop: '10px', padding: '8px 10px', background: '#fffbeb', border: '1px solid #fde68a', borderRadius: '6px' }}>
                                        <div style={{ fontWeight: 600, color: '#92400e', fontSize: '0.8rem' }}>⚠️ Uniform Exception Requested (Pending Review)</div>
                                        <div style={{ color: '#78350f', fontSize: '0.8rem', marginTop: '2px' }}>Reason: {decision.student.UniformExceptionReason}</div>
                                        <label className="check" style={{ marginTop: '6px', fontSize: '0.8rem', fontWeight: 600, display: 'flex', gap: '6px' }}>
                                            <input type="checkbox" checked={uniformExceptionApproved} onChange={e => setUniformExceptionApproved(e.target.checked)} />
                                            <span>Approve school uniform exception</span>
                                        </label>
                                    </div>
                                ) : (
                                    <div style={{ marginTop: '8px', fontSize: '0.78rem', color: '#047857' }}>✓ Confirmed compliant with school uniform requirements</div>
                                )}
                                <label className="check" style={{ marginTop: '10px', fontSize: '0.82rem', fontWeight: 600, display: 'flex', gap: '6px' }}>
                                    <input type="checkbox" checked={photoVerified} onChange={e => setPhotoVerified(e.target.checked)} />
                                    <span>I verify that the passport photograph satisfies school criteria.</span>
                                </label>
                            </div>
                        </div>
                    </div>

                    <div className="admin-academic-verification" style={{ margin: '16px 0', padding: '16px', background: '#f8fafc', borderRadius: '12px', border: '1px solid #d2dced' }}>
                        <h4 style={{ margin: '0 0 10px 0', fontSize: '0.92rem', color: 'var(--navy)', textTransform: 'uppercase' }}>PREVIOUS ACADEMIC RESULT VERIFICATION</h4>
                        {decision.student.AcademicResultPath ? (
                            <div style={{ fontSize: '0.84rem' }}>
                                <p style={{ margin: '0 0 6px 0', color: '#334155' }}>
                                    Academic document uploaded: <a href={decision.student.DocumentURL} target="_blank" rel="noopener noreferrer" style={{ fontWeight: 600, color: 'var(--navy)', textDecoration: 'underline' }}>View Document</a>
                                </p>
                                <label className="check" style={{ marginTop: '8px', fontSize: '0.82rem', fontWeight: 600, display: 'flex', gap: '6px' }}>
                                    <input type="checkbox" checked={academicResultVerified} onChange={e => setAcademicResultVerified(e.target.checked)} />
                                    <span>I verify that the academic result satisfies admission criteria.</span>
                                </label>
                            </div>
                        ) : decision.student.AcademicExceptionReason ? (
                            <div style={{ fontSize: '0.84rem', padding: '8px 10px', background: '#fffbeb', border: '1px solid #fde68a', borderRadius: '6px' }}>
                                <div style={{ fontWeight: 600, color: '#92400e', fontSize: '0.8rem' }}>⚠️ Academic Result Exception Requested (Pending Review)</div>
                                <div style={{ color: '#78350f', fontSize: '0.8rem', marginTop: '2px' }}>Reason: {decision.student.AcademicExceptionReason}</div>
                                <label className="check" style={{ marginTop: '6px', fontSize: '0.8rem', fontWeight: 600, display: 'flex', gap: '6px' }}>
                                    <input type="checkbox" checked={academicExceptionApproved} onChange={e => setAcademicExceptionApproved(e.target.checked)} />
                                    <span>Approve academic result exception</span>
                                </label>
                            </div>
                        ) : (
                            <div style={{ fontSize: '0.82rem', color: '#b91c1c', fontWeight: 600 }}>
                                ⚠️ No academic result is on file and no exception was requested. Applications made before document storage was fixed may have lost theirs: contact the applicant before approving.
                            </div>
                        )}
                    </div>
                </>
            )}<p>{decision.action === 'approve' ? `This admits the student, emails an activation link to ${decision.student.Email}, and queues a notice to guardian ${decision.student.GuardianName || ''} (${decision.student.GuardianEmail || ''}). If the email cannot be delivered the student stays admitted but cannot sign in until it is, and it appears under "Activation links not yet delivered" for you to resend.` : 'This permanently removes the pending application. The applicant must register again. This does not remove an admitted student.'}</p>{error && <Notice error>{error}</Notice>}<div className="actions"><button disabled={busy || (decision.action === 'approve' && (!photoVerified || (Boolean(decision.student.UniformExceptionReason) && !uniformExceptionApproved) || (Boolean(decision.student.AcademicResultPath) && !academicResultVerified) || (Boolean(decision.student.AcademicExceptionReason) && !academicExceptionApproved)))} onClick={decide}>{busy ? 'Processing…' : decision.action === 'approve' ? 'Approve and email activation link' : 'Reject application'}</button><button className="secondary" disabled={busy} onClick={() => setDecision(null)}>Cancel</button></div></Modal>}</div>;
}
interface Term {
    id: number;
    name: string;
    status: string;
}
interface Session {
    id: number;
    name: string;
    status: string;
    registration_open: boolean;
    classes_available: boolean;
    terms: Term[];
}
interface Fee {
    id: number;
    class_name: string;
    session_name: string;
    term_name: string;
    fee_type: string;
    amount: number;
}
export function Fees() {
    const fees = useResource<Fee[]>('/fees'), classes = useResource<ClassRow[]>('/classes'), sessions = useResource<Session[]>('/academic/sessions');
    const [session, setSession] = useState(''), [term, setTerm] = useState(''), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState(''), [deleting, setDeleting] = useState<Fee | null>(null);
    async function create(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        const form = e.currentTarget;
        const data = new FormData(form);
        setBusy(true);
        setError('');
        setMessage('');
        try {
            await request('/fees', 'POST', { class_id: Number(data.get('class_id')), session_id: Number(session), term_id: Number(term), fee_type: data.get('fee_type'), amount: Number(data.get('amount')) });
            setMessage('Fee structure created.');
            form.reset();
            setSession('');
            setTerm('');
            fees.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    async function remove() {
        if (!deleting || busy)
            return;
        setBusy(true);
        setError('');
        try {
            await request(`/fees/${deleting.id}`, 'DELETE');
            setDeleting(null);
            setMessage('Fee definition removed. Existing payment records are preserved.');
            fees.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    const selected = sessions.data?.find(s => String(s.id) === session);
    return <div className="stack"><p>Configure fees by class, academic session, term and type. Only approved successful payments settle a balance.</p>{message && <Notice>{message}</Notice>}{error && !deleting && <Notice error>{error}</Notice>}<section className="card"><h2>Add fee structure</h2><ResourceState resource={classes}/><ResourceState resource={sessions}/><form onSubmit={create}><fieldset disabled={busy || classes.loading || sessions.loading || !!classes.error || !!sessions.error}><legend className="sr-only">New fee</legend><div className="form-grid"><Field label="Class *"><select required name="class_id" defaultValue=""><option value="">Select class</option>{classes.data?.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}</select></Field><Field label="Academic session *"><select value={session} required onChange={e => { setSession(e.target.value); setTerm(''); }}><option value="">Select session</option>{sessions.data?.map(s => <option key={s.id} value={s.id}>{s.name}</option>)}</select></Field><Field label="Term *"><select required value={term} onChange={e => setTerm(e.target.value)} disabled={!session}><option value="">Select term</option>{selected?.terms?.map(t => <option key={t.id} value={t.id}>{t.name}</option>)}</select></Field><Field label="Fee type *"><input name="fee_type" required defaultValue="School Fees"/></Field><Field label="Amount (NGN) *"><input type="number" name="amount" required min="0.01" step="0.01"/></Field></div><button type="submit">{busy ? 'Saving…' : 'Create Fee'}</button></fieldset></form></section><section className="card"><h2>Configured fees</h2><ResourceState resource={fees}/>{fees.data && <Table label="Fee structures" headers={['Class', 'Session', 'Term', 'Fee type', 'Amount (NGN)', 'Action']} rows={fees.data.map(f => [f.class_name, f.session_name, f.term_name, f.fee_type, f.amount.toLocaleString('en-NG', { minimumFractionDigits: 2 }), <button className="secondary" disabled={busy} onClick={() => { setError(''); setDeleting(f); }}>Delete</button>])}/>}</section>{deleting && <Modal title="Delete this fee definition?" onClose={() => {
                if (!busy)
                    setDeleting(null);
            }}><p>{deleting.class_name} · {deleting.session_name} · {deleting.term_name} · {deleting.fee_type}</p><p>This removes the fee definition. It does not delete or refund existing payment records.</p>{error && <Notice error>{error}</Notice>}<div className="actions"><button disabled={busy} onClick={remove}>{busy ? 'Deleting…' : 'Delete fee'}</button><button disabled={busy} className="secondary" onClick={() => setDeleting(null)}>Cancel</button></div></Modal>}</div>;
}
export function AcademicSessions() {
    const resource = useResource<Session[]>('/academic/sessions'), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState(''), [confirm, setConfirm] = useState<{
        title: string;
        description: string;
        path: string;
        body?: Record<string, unknown>;
    } | null>(null);
    async function mutate(path: string, method: string, body?: Record<string, unknown>) {
        if (busy)
            return;
        setBusy(true);
        setError('');
        setMessage('');
        try {
            const result = await request<{
                message: string;
            }>(path, method, body);
            setMessage(result.message || 'Academic configuration updated.');
            setConfirm(null);
            resource.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    function ask(title: string, description: string, path: string, body?: Record<string, unknown>) { setError(''); setConfirm({ title, description, path, body }); }
    return <div className="stack">{message && <Notice>{message}</Notice>}{error && !confirm && <Notice error>{error}</Notice>}<section className="card"><h2>Create academic session</h2><form onSubmit={e => { e.preventDefault(); const form = e.currentTarget; void mutate('/academic/sessions', 'POST', { name: new FormData(form).get('name') }); }}><fieldset disabled={busy}><Field label="Session name *"><input name="name" required placeholder="2026/2027"/></Field><button type="submit">Create Session</button></fieldset></form></section><ResourceState resource={resource}/>{resource.data?.map(s => <section className="card" key={s.id}><h2>{s.name} <span className="badge">{s.status}</span></h2><div className="actions"><button className="secondary" disabled={busy || s.status === 'active'} onClick={() => ask('Activate this session?', `Make ${s.name} the current session. The previous active session will be deactivated.`, `/academic/sessions/${s.id}/activate`)}>Activate session</button><button className="secondary" disabled={busy || s.status !== 'active'} onClick={() => ask('Close this session?', `Close ${s.name}. Public applications and current academic workflows may become unavailable.`, `/academic/sessions/${s.id}/close`)}>Close session</button><button disabled={busy || s.status !== 'active' || (!s.registration_open && !s.classes_available)} onClick={() => ask(s.registration_open ? 'Close registration?' : 'Open registration?', `Change public application availability for ${s.name}. This is separate from the academic session status.`, `/academic/sessions/${s.id}/registration`, { open: !s.registration_open })}>{s.registration_open ? 'Close registration' : 'Open registration'}</button></div>{!s.classes_available && <p>Classes are unavailable. Registration cannot open until the school’s classes are configured.</p>}<h3>Terms</h3><Table label={`Terms for ${s.name}`} headers={['Term', 'Status', 'Action']} rows={(s.terms || []).map(t => [t.name, t.status, <button className="secondary" disabled={busy || t.status === 'active'} onClick={() => ask('Activate this term?', `Make ${t.name} active for ${s.name}. Other active terms in this session will close.`, `/academic/terms/${t.id}/activate`)}>Activate term</button>])}/><form onSubmit={e => { e.preventDefault(); const data = new FormData(e.currentTarget); void mutate(`/academic/sessions/${s.id}/terms`, 'POST', { name: data.get('term_name') }); }}><fieldset disabled={busy}><Field label={`New term in ${s.name}`}><select name="term_name" required defaultValue=""><option value="">Select term</option>{['First Term', 'Second Term', 'Third Term'].map(name => <option key={name}>{name}</option>)}</select></Field><button className="secondary" type="submit">Add Term</button></fieldset></form></section>)}{!resource.loading && !resource.error && !resource.data?.length && <Notice>No academic sessions have been configured.</Notice>}{confirm && <Modal title={confirm.title} onClose={() => {
                if (!busy)
                    setConfirm(null);
            }}><p>{confirm.description}</p>{error && <Notice error>{error}</Notice>}<div className="actions"><button disabled={busy} onClick={() => mutate(confirm.path, 'PUT', confirm.body)}>{busy ? 'Saving…' : 'Confirm'}</button><button disabled={busy} className="secondary" onClick={() => setConfirm(null)}>Cancel</button></div></Modal>}</div>;
}
