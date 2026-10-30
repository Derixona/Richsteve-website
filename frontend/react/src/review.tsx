import { useState, type FormEvent } from 'react';
import { request } from './api';
import { Field, Notice } from './components';
import { Table } from './dashboards';
import { Modal } from './modal';
import { ResourceState, useResource } from './office';
import { OfficialResultSheet } from './OfficialResultSheet';
interface Named {
    id: number;
    name: string;
}
interface Session extends Named {
    terms: Named[];
}
interface StudentRow {
    student_id: number;
    full_name: string;
    reg_number: string;
    subjects_entered: number;
    subjects_expected: number;
    average: number;
    position: number;
    published: boolean;
}
interface Overview {
    students: StudentRow[];
    subjects_expected: number;
    students_total: number;
    complete_count: number;
    in_progress_count: number;
    not_started_count: number;
    class_has_subjects: boolean;
}
interface Detail {
    student_id: number;
    full_name: string;
    reg_number: string;
    avatar_path?: string;
    class: string;
    session: string;
    term: string;
    subjects: {
        subject: string;
        ca_score: number;
        exam_score: number;
        total_score: number;
        grade: string;
        entered: boolean;
        remark: string;
    }[];
    total_obtained: number;
    total_possible: number;
    average: number;
    position: number;
    class_size: number;
    published: boolean;
    admin_remark: string;
    remark_by: string;
}
interface Completion {
    complete: boolean;
    students_total: number;
    missing_count: number;
    missing_subjects: string[];
}
function ReviewDetail({ id, classID, session, term, onClose }: {
    id: number;
    classID: number;
    session: number;
    term: number;
    onClose: () => void;
}) {
    const resource = useResource<Detail>(`/result/student-result?student_id=${id}&class_id=${classID}&session_id=${session}&term_id=${term}`), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState(''), [showReportCard, setShowReportCard] = useState(false);
    async function save(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        setBusy(true);
        setError('');
        try {
            await request('/result/admin-remark', 'POST', { student_id: id, session_id: session, term_id: term, remark: new FormData(e.currentTarget).get('remark') });
            setMessage('Term remark saved.');
            resource.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    const d = resource.data;
    return <Modal title={d?.full_name || 'Student result'} onClose={() => {
            if (!busy)
                onClose();
        }}><ResourceState resource={resource}/>{d && <><p>{d.reg_number} · {d.class}<br />{d.session} · {d.term}</p><span className="badge">{d.published ? 'Published' : 'Draft'}</span><div style={{ margin: '0 0 16px', display: 'flex', gap: '12px' }}><button type="button" className="secondary" onClick={() => setShowReportCard(!showReportCard)}>{showReportCard ? 'Hide Official Report Card' : 'Preview Official Report Card'}</button></div>{showReportCard && <OfficialResultSheet studentName={d.full_name} regNumber={d.reg_number} studentClass={d.class} session={d.session} term={d.term} avatarUrl={d.avatar_path} results={d.subjects.filter(s => s.entered).map(s => ({ subject: s.subject, ca_score: s.ca_score, exam_score: s.exam_score, total_score: s.total_score, grade: s.grade, remark: s.remark }))} position={d.position} classSize={d.class_size} adminRemark={d.admin_remark} showActions={true} onClose={() => setShowReportCard(false)}/>}<Table label="Student subject results" headers={['Subject', 'CA', 'Exam', 'Total', 'Grade', 'Status']} rows={d.subjects.map(s => [s.subject, s.entered ? s.ca_score : '—', s.entered ? s.exam_score : '—', s.entered ? s.total_score : '—', s.entered ? s.grade : '—', s.entered ? 'Entered' : 'Missing'])}/><p>Total: {d.total_obtained} / {d.total_possible} · Average: {d.average.toFixed(2)} · Position: {d.position ? `${d.position} of ${d.class_size}` : 'Not ranked'}</p>{error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}<form onSubmit={save}><fieldset disabled={busy}><Field label="Admin’s term remark"><textarea name="remark" key={d.admin_remark} defaultValue={d.admin_remark} rows={4} maxLength={2000}/></Field>{d.remark_by && <p>Last edited by {d.remark_by}</p>}<button type="submit">{busy ? 'Saving…' : 'Save remark'}</button></fieldset></form></>}</Modal>;
}
function ReviewWorkspace({ classID, sessionID, termID, label }: {
    classID: number;
    sessionID: number;
    termID: number;
    label: string;
}) {
    const query = new URLSearchParams({ class_id: String(classID), session_id: String(sessionID), term_id: String(termID) });
    const resource = useResource<Overview>(`/result/class-overview?${query}`);
    const [detail, setDetail] = useState<number | null>(null), [completion, setCompletion] = useState<Completion | null>(null), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState(''), [confirm, setConfirm] = useState(false);
    async function check() {
        if (busy)
            return;
        setBusy(true);
        setError('');
        setCompletion(null);
        try {
            setCompletion(await request<Completion>(`/result/compile?${query}`));
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    async function publish() {
        if (busy)
            return;
        setBusy(true);
        setError('');
        try {
            const result = await request<{
                message: string;
            }>('/result/publish', 'POST', { class_id: classID, session_id: sessionID, term_id: termID });
            setMessage(result.message || 'Results published.');
            setConfirm(false);
            setCompletion(null);
            resource.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <><section className="card"><h2>{label}</h2><ResourceState resource={resource}/>{resource.data && <><p>{resource.data.complete_count} complete · {resource.data.in_progress_count} in progress · {resource.data.not_started_count} not started · {resource.data.students_total} students</p>{!resource.data.class_has_subjects && <Notice>This class has no subjects configured. Contact the school administrator.</Notice>}<Table label="Class result review" headers={['Student', 'Reg Number', 'Completion', 'Average', 'Position', 'Status', 'Action']} rows={resource.data.students.map(s => [s.full_name, s.reg_number, `${s.subjects_entered} / ${resource.data!.subjects_expected}`, s.subjects_entered ? s.average.toFixed(2) : '—', s.position || 'Not ranked', s.published ? 'Published' : s.subjects_entered === resource.data!.subjects_expected ? 'Complete' : s.subjects_entered ? 'In progress' : 'Not started', <button className="secondary" onClick={() => setDetail(s.student_id)}>View result</button>])}/></>}</section>{error && !confirm && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}<section className="card"><h2>Completion and publication</h2><p>Publication makes these results visible to students and linked parents. The server checks completion again before publishing.</p><div className="actions"><button className="secondary" disabled={busy || resource.loading || !resource.data?.students_total} onClick={check}>{busy ? 'Processing…' : 'Check completion'}</button><button disabled={busy || !completion?.complete} onClick={() => setConfirm(true)}>Publish results</button></div>{completion && <Notice error={!completion.complete}><strong>{completion.complete ? 'Ready to publish' : 'Not complete'}</strong><p>{completion.complete ? `All ${completion.students_total} students have complete results.` : `${completion.missing_count} scores are still missing across ${completion.students_total} students.`}</p>{!!completion.missing_subjects?.length && <ul>{completion.missing_subjects.map(s => <li key={s}>{s}</li>)}</ul>}</Notice>}</section>{detail !== null && <ReviewDetail id={detail} classID={classID} session={sessionID} term={termID} onClose={() => setDetail(null)}/>} {confirm && <Modal title="Publish class results?" onClose={() => {
                if (!busy)
                    setConfirm(false);
            }}><p>{label}</p><p>Students and linked parents will be able to view and print these results. Published subject scores are locked. There is no unpublish action.</p>{error && <Notice error>{error}</Notice>}<div className="actions"><button disabled={busy} onClick={publish}>{busy ? 'Publishing…' : 'Publish results'}</button><button disabled={busy} className="secondary" onClick={() => setConfirm(false)}>Cancel</button></div></Modal>}</>;
}
export function ResultReview() { const sessions = useResource<Session[]>('/academic/sessions'), classes = useResource<Named[]>('/classes'); const [session, setSession] = useState(''), [term, setTerm] = useState(''), [classID, setClass] = useState(''); const chosen = sessions.data?.find(s => String(s.id) === session); const label = `${classes.data?.find(c => String(c.id) === classID)?.name} · ${chosen?.name} · ${chosen?.terms.find(t => String(t.id) === term)?.name}`; return <div className="stack"><p>Review teacher-entered scores, add term remarks and publish complete class results.</p><section className="card"><h2>Academic context</h2><ResourceState resource={sessions}/><ResourceState resource={classes}/><div className="form-grid"><Field label="Academic session"><select value={session} onChange={e => { setSession(e.target.value); setTerm(''); }}><option value="">Select session</option>{sessions.data?.map(s => <option key={s.id} value={s.id}>{s.name}</option>)}</select></Field><Field label="Term"><select value={term} onChange={e => setTerm(e.target.value)} disabled={!session}><option value="">Select term</option>{chosen?.terms?.map(t => <option key={t.id} value={t.id}>{t.name}</option>)}</select></Field><Field label="Class"><select value={classID} onChange={e => setClass(e.target.value)}><option value="">Select class</option>{classes.data?.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}</select></Field></div></section>{session && term && classID && <ReviewWorkspace key={`${classID}/${session}/${term}`} classID={Number(classID)} sessionID={Number(session)} termID={Number(term)} label={label}/>}</div>; }
interface AttendanceRecord {
    teacher_name: string;
    employee_number: string;
    date: string;
    status: string;
    marked_by: string;
    marked_at: string;
}
interface AttendanceData {
    records: AttendanceRecord[];
    present_count: number;
    absent_count: number;
    count: number;
    truncated: boolean;
    from: string;
    to: string;
}
export function AttendanceHistory() {
    const teachers = useResource<{
        id: number;
        full_name: string;
        role: string;
    }[]>('/teacher/all');
    const [query, setQuery] = useState('');
    const resource = useResource<AttendanceData>(`/attendance/history${query ? '?' + query : ''}`);
    function filter(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        const params = new URLSearchParams();
        for (const [key, value] of new FormData(e.currentTarget))
            if (value)
                params.set(key, String(value));
        setQuery(params.toString());
    }
    return <div className="stack"><section className="card"><h2>Teacher attendance history</h2><form onSubmit={filter}><div className="form-grid"><Field label="From"><input name="from" type="date"/></Field><Field label="To"><input name="to" type="date"/></Field><Field label="Teacher"><select name="teacher_id" defaultValue=""><option value="">All teachers</option>{teachers.data?.filter(t => t.role === 'teacher').map(t => <option key={t.id} value={t.id}>{t.full_name}</option>)}</select></Field><Field label="Status"><select name="status" defaultValue="all"><option value="all">All</option><option value="present">Present</option><option value="absent">Absent</option></select></Field></div><button disabled={resource.loading} type="submit">Apply filters</button></form><ResourceState resource={teachers}/></section><section className="card"><ResourceState resource={resource}/>{resource.data && <><p>{resource.data.from} to {resource.data.to} · {resource.data.present_count} present · {resource.data.absent_count} absent · {resource.data.count} records</p><Table label="Teacher attendance history" headers={['Teacher', 'Employee No.', 'Date', 'Status', 'Marked by', 'Time']} rows={resource.data.records.map(r => [r.teacher_name, r.employee_number, r.date, r.status.toLowerCase(), r.marked_by || '—', r.marked_at || '—'])}/>{resource.data.truncated && <Notice>This result has been truncated. Narrow the date range or select one teacher.</Notice>}</>}<p>Absence is derived only on days the register was taken for someone; it is not stored. Derived absence has no recorded author or time.</p></section></div>;
}
