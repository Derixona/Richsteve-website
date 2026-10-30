import { useEffect, useState, type ReactNode } from 'react';
import { request } from './api';
import { Notice } from './components';
import { href, page, type PageData } from './types';
interface DashboardData extends PageData {
    CurrentSession?: string;
    CurrentTerm?: string;
    Session?: string;
    Term?: string;
    TeachersPresent?: number;
    NewRegistrations?: number;
    PendingPayments?: number;
    TotalAmountPaid?: string;
    PendingApplications?: number;
    CollectionThisMonth?: string;
    AwaitingApprovalAmt?: string;
    ReadyResults?: number;
    PendingReview?: number;
    DaysPresent?: number;
    SubjectsTeaching?: number;
    AttendanceDates?: string[];
    FeeCollectionMonths?: {
        FullLabel: string;
        ShortLabel: string;
        Amount: string;
        Percent: number;
    }[];
    ClassPopulation?: {
        ClassName: string;
        Count: number;
        Percent: number;
    }[];
    RecentStudents?: {
        FullName: string;
        RegNumber: string;
        Class: string;
        CreatedAt: string;
    }[];
    Teachers?: {
        ID: number;
        FullName: string;
        Subject: string;
        IsPresent: boolean;
    }[];
    RecentResults?: {
        Subject: string;
        TotalScore: number;
        Grade: string;
        Term?: string;
    }[];
    PublishedCount?: number;
    AverageScore?: string;
    PaymentStatus?: string;
    FeeTotalDue?: number;
    FeeTotalPaid?: number;
    FeeOutstanding?: number;
    FeeStatus?: string;
    FeesAvailable?: boolean;
    FeeOutstandingCard?: string;
    SubjectScores?: {
        Subject: string;
        CA: number;
        Exam: number;
        Total: number;
        Grade: string;
    }[];
    SubjectCount?: number;
    ScoreTermLabel?: string;
    CAAverage?: string;
    ExamAverage?: string;
    HasTermAverage?: boolean;
    TermAverage?: string;
    ChildName?: string;
    ChildClass?: string;
    SelectedChildID?: number;
}
const d = page as DashboardData;
export function Table({ headers, rows, label }: {
    headers: string[];
    rows: ReactNode[][];
    label: string;
}) { return rows.length ? <div className="table-scroll" role="region" aria-label={label} tabIndex={0}><table className={headers.length <= 3 ? 'compact' : undefined}><thead><tr>{headers.map(h => <th scope="col" key={h}>{h}</th>)}</tr></thead><tbody>{rows.map((row, i) => <tr key={i}>{row.map((cell, j) => j === 0 ? <th scope="row" key={j}>{cell}</th> : <td key={j}>{cell}</td>)}</tr>)}</tbody></table></div> : <p>No records to display.</p>; }
function Metrics({ items }: {
    items: [
        string,
        ReactNode
    ][];
}) { return <div className="metric-grid">{items.map(([label, value]) => <section className="card" key={label}><p>{label}</p><strong>{value ?? 'Unavailable'}</strong></section>)}</div>; }
function Actions({ items }: {
    items: string[][];
}) { return <section className="card"><h2>Quick actions</h2><div className="actions">{items.map(([label, path]) => <a className="button secondary" key={path} href={href(path)}>{label}</a>)}</div></section>; }
function Bars({ title, rows }: {
    title: string;
    rows: {
        label: string;
        value: ReactNode;
        percent: number;
    }[];
}) { return <section className="card"><h2>{title}</h2>{rows.length ? <><div className="column-chart" aria-hidden="true">{rows.map(r => <div key={r.label}><strong>{r.value}</strong><div><i style={{ height: `${Math.min(100, Math.max(0, r.percent))}%` }}/></div><span>{r.label}</span></div>)}</div><Table label={title} headers={['Category', 'Value']} rows={rows.map(r => [r.label, r.value])}/></> : <p>These figures are unavailable or there are no records yet.</p>}</section>; }
function Attendance() {
    const [teachers, setTeachers] = useState(d.Teachers || []), [busy, setBusy] = useState<number | null>(null), [error, setError] = useState('');
    async function mark(id: number, present: boolean) {
        if (busy !== null)
            return;
        setBusy(id);
        setError('');
        setTeachers(previous => previous.map(t => t.ID === id ? { ...t, IsPresent: present } : t));
        try {
            await request(`/teacher/${id}/attendance`, 'PUT', { is_present: present });
        }
        catch (err) {
            setTeachers(previous => previous.map(t => t.ID === id ? { ...t, IsPresent: !present } : t));
            setError((err as Error).message);
        }
        finally {
            setBusy(null);
        }
    }
    return <section className="card"><h2>Teacher attendance · today</h2><p>Changes are confirmed by the school server.</p>{error && <Notice error>{error}</Notice>}{teachers.length ? teachers.map(t => <label className="check" key={t.ID}><input type="checkbox" checked={t.IsPresent} disabled={busy !== null} onChange={e => mark(t.ID, e.target.checked)}/>{t.FullName} · {t.Subject} · {busy === t.ID ? 'Saving…' : t.IsPresent ? 'Present' : 'Not marked'}</label>) : <p>No teachers to display.</p>}</section>;
}
function money(value: number | undefined) { return value === undefined ? 'Unavailable' : new Intl.NumberFormat('en-NG', { style: 'currency', currency: 'NGN' }).format(value); }
function TeacherAssignments() {
    const [items, setItems] = useState<{class_id: number; class_name: string; subject_id: number; subject_name: string}[] | null>(null);
    const [error, setError] = useState(''), [retry, setRetry] = useState(0);
    useEffect(() => {
        const controller = new AbortController(); setError(''); setItems(null);
        request<{assignments: NonNullable<typeof items>}>('/result/my-assignments', 'GET', undefined, controller.signal)
            .then(data => setItems(data.assignments || []))
            .catch(err => { if (err.name !== 'AbortError') setError(err.message); });
        return () => controller.abort();
    }, [retry]);
    return <section className="card"><h2>My assignments</h2><p>Assigned class–subject pairs for this term.</p>{error ? <Notice error>{error}<button className="secondary" onClick={() => setRetry(value => value + 1)}>Try again</button></Notice> : items ? <Table label="Teaching assignments" headers={['Class', 'Subject', 'Action']} rows={items.map(item => [item.class_name, item.subject_name, <a className="button" href={href(`/teacher/score-entry?class_id=${item.class_id}&subject_id=${item.subject_id}`)}>Score Entry</a>])}/> : <p role="status">Loading assignments…</p>}</section>;
}
export function Dashboard() {
    if (page.Role === 'admin')
        return <div className="stack"><Notice>{d.CurrentSession} · {d.CurrentTerm}</Notice><Metrics items={[["Active students", d.TotalStudents], ["Teachers present", `${d.TeachersPresent ?? '—'} / ${d.TotalTeachers ?? '—'}`], ["New registrations · last 7 days", d.NewRegistrations], ["Waiting payment approval", d.PendingPayments], ["Teachers", d.TotalTeachers], ["Parents", d.TotalParents], ["Approved collections", d.TotalAmountPaid]]}/><Actions items={[[`Review ${d.PendingApplications ?? ''} applications`, '/admin/pending-students'], ['Review payments', '/admin/payments'], ['Result Review', '/admin/results'], ['Teachers', '/admin/teachers'], ['Emails', '/admin/emails'], ['Fee Structures', '/admin/fees']]}/><Bars title="Collections · trailing 12 months" rows={(d.FeeCollectionMonths || []).map(r => ({ label: r.FullLabel, value: r.Amount, percent: r.Percent }))}/><section className="card"><h2>Fee summary</h2><p>Only gateway-successful, school-approved payments count as settled.</p><Table label="Fee summary" headers={['Metric', 'Amount']} rows={[["Approved collections", d.TotalAmountPaid || 'Unavailable'], ['Collections this month', d.CollectionThisMonth || 'Unavailable'], ['Gateway success · pending approval', d.AwaitingApprovalAmt || 'Unavailable']]}/></section><Bars title="Active students by class" rows={(d.ClassPopulation || []).map(r => ({ label: r.ClassName, value: r.Count, percent: r.Percent }))}/><Attendance /><section className="card"><h2>Recent registrations</h2><Table label="Recent registrations" headers={['Student', 'Reg Number', 'Class', 'Registered']} rows={(d.RecentStudents || []).map(r => [r.FullName, r.RegNumber, r.Class, r.CreatedAt])}/></section></div>;
    if (page.Role === 'staff')
        return <div className="stack"><Metrics items={[["Students", d.TotalStudents], ["Parents", d.TotalParents], ["Published class results", d.ReadyResults], ["Results pending review", d.PendingReview]]}/><Actions items={[["Pending Registrations", '/admin-staff/pending-students'], ['Add Parent', '/admin-staff/add-parent'], ['Result Review', '/admin-staff/result-entry'], ['Classes', '/admin-staff/classes'], ['Promotion', '/admin-staff/promotion'], ['Attendance History', '/admin-staff/attendance-history']]}/></div>;
    if (page.Role === 'teacher')
        return <div className="stack"><section className="card"><h2>Welcome, {page.ProfileName}</h2><p>{page.Teacher?.employee_number} · {page.Teacher?.employee_role}</p></section><Metrics items={[["Days present", d.DaysPresent], ["Subjects teaching", d.SubjectsTeaching], ["Today", page.Teacher?.is_present ? "Present" : "Not marked"]]}/><TeacherAssignments/><Actions items={[["Enter subject scores", '/teacher/score-entry'], ['Account settings', '/teacher/settings']]}/><section className="card"><h2>Recent attendance</h2>{d.AttendanceDates?.length ? <ul>{d.AttendanceDates.map(date => <li key={date}>{date}</li>)}</ul> : <p>No attendance dates recorded.</p>}</section></div>;
    if (page.Role === 'parent') {
        const selectedId = d.SelectedChildID || (page.Children && page.Children[0]?.ID);
        return <div className="stack"><Notice>{d.CurrentSession} · {d.CurrentTerm}</Notice><section className="card"><h2>My children</h2>{page.Children?.length ? <><p>Students linked to this family account. Select a child to view their details.</p><div className="child-grid" aria-label="Linked children">{page.Children.map(c => {
            const isSelected = c.ID === selectedId;
            return <article key={c.ID} className={`child-card${isSelected ? ' active' : ''}`} style={isSelected ? { borderLeft: '4px solid var(--gold)', background: 'rgba(0, 32, 69, 0.03)' } : undefined}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <h3>{c.FullName}</h3>
                    {isSelected && <span className="badge success" style={{ fontSize: '0.75rem', padding: '2px 8px' }}>Active</span>}
                </div>
                <p>{c.RegNumber} · {c.Class}</p>
                <div className="actions" style={{ marginTop: '10px' }}>
                    {!isSelected && <a className="button secondary" href={href('/parent/dashboard') + `?child_id=${c.ID}`}>Switch to student</a>}
                    <a className="button" href={href('/parent/result') + `?child_id=${c.ID}`}>View results</a>
                </div>
            </article>;
        })}</div></> : <p>No children are linked to this account. Contact the school office.</p>}</section>{!!page.Children?.length && <><section className="card"><h2>Fee summary · {d.ChildName}</h2><p>Viewing records for {d.ChildName} ({d.ChildClass || 'Active'}).</p><p>{d.PaymentStatus}</p>{['PAID', 'UNPAID'].includes(d.FeeStatus || '') && <Table label="Child fee summary" headers={['Metric', 'Amount']} rows={[["Total due", money(d.FeeTotalDue)], ['Approved paid', money(d.FeeTotalPaid)], ['Outstanding', money(d.FeeOutstanding)]]}/>}</section><section className="card"><h2>Recent published results · {d.ChildName}</h2><Table label="Child recent results" headers={['Subject', 'Total', 'Grade']} rows={(d.RecentResults || []).map(r => [r.Subject, r.TotalScore, r.Grade])}/></section></>}<Actions items={[["Child Results", href('/parent/result') + (selectedId ? `?child_id=${selectedId}` : '')], ['School News', '/parent/news']]}/></div>;
    }
    return <div className="stack"><Notice>{d.Session} · {d.Term} · {d.Class}</Notice><Metrics items={[["Published subject records", d.PublishedCount], ["Average across published results", d.PublishedCount ? d.AverageScore : '—'], ["Current term average", d.HasTermAverage ? d.TermAverage : '—'], ["Outstanding fees", d.FeeOutstandingCard]]}/><Actions items={[["My Results", '/student/result'], ['Make Payment', '/student/payment'], ['Payment History', '/student/payment-history'], ['Timetable', '/student/timetable'], ['Settings', '/student/settings']]}/><section className="card"><h2>Fee summary</h2><p>{d.PaymentStatus}</p>{d.FeesAvailable && <Table label="Fee summary" headers={['Metric', 'Amount']} rows={[["Total due", money(d.FeeTotalDue)], ['Approved paid', money(d.FeeTotalPaid)], ['Outstanding', money(d.FeeOutstanding)]]}/>}</section><Bars title={`Published subject scores · ${d.ScoreTermLabel || ''}`} rows={(d.SubjectScores || []).map(r => ({ label: r.Subject, value: r.Total, percent: r.Total }))}/><section className="card"><h2>Continuous assessment and examination</h2><p>Current term averages · CA / 30: {d.HasTermAverage ? d.CAAverage : '—'} · Exam / 70: {d.HasTermAverage ? d.ExamAverage : '—'}</p><Table label="Current subject scores" headers={['Subject', 'CA', 'Exam', 'Total', 'Grade']} rows={(d.SubjectScores || []).map(r => [r.Subject, r.CA, r.Exam, r.Total, r.Grade])}/></section><section className="card"><h2>Recent published results</h2><Table label="Recent results" headers={['Subject', 'Total', 'Grade', 'Term']} rows={(d.RecentResults || []).map(r => [r.Subject, r.TotalScore, r.Grade, r.Term])}/></section></div>;
}
