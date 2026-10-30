import { gradeFor, scoresValid, remarkFor } from './scoring';
import { useEffect, useState } from 'react';
import { request } from './api';
import { Field, Notice } from './components';
interface Assignment {
    class_id: number;
    class_name: string;
    subject_id: number;
    subject_name: string;
}
interface Academic {
    id: number;
    name: string;
    status?: string;
}
interface ScoreRow {
    id: number;
    name: string;
    reg_number: string;
    ca_score: number;
    exam_score: number;
    grade: string;
    ca: string;
    exam: string;
    dirty: boolean;
}
interface Sheet {
    students: ScoreRow[];
    published: boolean;
    session: string;
    term: string;
    subject: string;
}
export function ScoreEntry() {
    const [assignments, setAssignments] = useState<Assignment[]>([]), [session, setSession] = useState<Academic | null>(null), [terms, setTerms] = useState<Academic[]>([]);
    const [classID, setClass] = useState(''), [subjectID, setSubject] = useState(''), [termID, setTerm] = useState('');
    const [rows, setRows] = useState<ScoreRow[]>([]), [published, setPublished] = useState(false), [loading, setLoading] = useState(true), [saving, setSaving] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState(''), [retry, setRetry] = useState(0);
    const dirty = rows.some(r => r.dirty);
    useEffect(() => {
        const ctrl = new AbortController();
        setLoading(true);
        setError('');
        Promise.all([request<{
                assignments: Assignment[];
            }>('/result/my-assignments', 'GET', undefined, ctrl.signal), request<{
                session: Academic;
                term?: Academic;
            }>('/academic/current', 'GET', undefined, ctrl.signal)]).then(async ([a, current]) => {
            if (!current.session)
                throw new Error('No active academic session is configured. Contact the school office.');
            const list = await request<Academic[]>(`/result/terms?session_id=${current.session.id}`, 'GET', undefined, ctrl.signal);
            setAssignments(a.assignments || []);
            const query = new URLSearchParams(window.location.search);
            const chosen = a.assignments?.find(item => String(item.class_id) === query.get('class_id') && String(item.subject_id) === query.get('subject_id'));
            if (chosen) { setClass(String(chosen.class_id)); setSubject(String(chosen.subject_id)); }
            setSession(current.session);
            setTerms(list || []);
            setTerm(String(current.term?.id || ''));
        }).catch(e => {
            if (e.name !== 'AbortError')
                setError(e.message);
        }).finally(() => {
            if (!ctrl.signal.aborted)
                setLoading(false);
        });
        return () => ctrl.abort();
    }, [retry]);
    useEffect(() => {
        if (!classID || !subjectID || !termID || !session)
            return;
        const ctrl = new AbortController();
        setLoading(true);
        setError('');
        setMessage('');
        setRows([]);
        const name = assignments.find(a => String(a.class_id) === classID)?.class_name || '';
        const query = new URLSearchParams({ class: name, subject_id: subjectID, session_id: String(session.id), term_id: termID });
        request<Sheet>(`/result/students-for-class?${query}`, 'GET', undefined, ctrl.signal).then(data => {
            if (data.students !== null && !Array.isArray(data.students))
                throw new Error('The server did not return a score sheet.');
            setPublished(data.published);
            setRows((data.students || []).map(row => ({ ...row, ca: row.grade ? String(row.ca_score) : '', exam: row.grade ? String(row.exam_score) : '', dirty: false })));
        }).catch(e => {
            if (e.name !== 'AbortError')
                setError(e.message);
        }).finally(() => {
            if (!ctrl.signal.aborted)
                setLoading(false);
        });
        return () => ctrl.abort();
    }, [classID, subjectID, termID, session, assignments]);
    useEffect(() => {
        if (!dirty)
            return;
        const leave = (e: BeforeUnloadEvent) => { e.preventDefault(); e.returnValue = ''; };
        window.addEventListener('beforeunload', leave);
        return () => window.removeEventListener('beforeunload', leave);
    }, [dirty]);
    function change(action: () => void) {
        if (dirty && !window.confirm('Discard your unsaved marks and change the selection?'))
            return;
        setRows([]);
        setMessage('');
        action();
    }
    function edit(id: number, field: 'ca' | 'exam', value: string) { setMessage(''); setRows(previous => previous.map(row => row.id === id ? { ...row, [field]: value, dirty: true } : row)); }
    async function save(selected: ScoreRow[]) {
        if (saving || published || !session)
            return;
        setError('');
        setMessage('');
        if (selected.length === 0)
            return;
        for (const row of selected) {
            if (!scoresValid(row.ca, row.exam)) {
                setError(`Enter CA (0–30) and exam (0–70) for ${row.name}. Blank marks are not zero.`);
                return;
            }
        }
        setSaving(true);
        try {
            await request('/result/save-batch', 'POST', { class_id: Number(classID), session_id: session.id, term_id: Number(termID), entries: selected.map(row => ({ student_id: row.id, subject_id: Number(subjectID), ca_score: Number(row.ca), exam_score: Number(row.exam) })) });
            const saved = new Set(selected.map(row => row.id));
            setRows(previous => previous.map(row => saved.has(row.id) ? { ...row, dirty: false } : row));
            setMessage(`${selected.length} row${selected.length === 1 ? '' : 's'} saved successfully.`);
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setSaving(false);
        }
    }
    const classes = assignments.filter((a, i, all) => all.findIndex(b => b.class_id === a.class_id) === i);
    const subjects = assignments.filter(a => String(a.class_id) === classID);
    return <div className="stack"><p>Save subject marks for your assigned class–subject pairs only.</p>{error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}<section className="card"><h2>Assigned academic context</h2><fieldset disabled={loading || saving}><legend className="sr-only">Select score sheet</legend><div className="form-grid"><Field label="Academic session" hint="Teacher score entry uses the active academic session."><input readOnly value={session?.name || 'Not configured'}/></Field><Field label="Term"><select value={termID} onChange={e => change(() => setTerm(e.target.value))}><option value="">Select term</option>{terms.map(t => <option key={t.id} value={t.id}>{t.name}</option>)}</select></Field><Field label="Assigned class"><select value={classID} onChange={e => change(() => { setClass(e.target.value); setSubject(''); })}><option value="">Select class</option>{classes.map(a => <option key={a.class_id} value={a.class_id}>{a.class_name}</option>)}</select></Field><Field label="Assigned subject"><select value={subjectID} onChange={e => change(() => setSubject(e.target.value))}><option value="">Select subject</option>{subjects.map(a => <option key={a.subject_id} value={a.subject_id}>{a.subject_name}</option>)}</select></Field></div></fieldset>{!loading && !assignments.length && <Notice>No classes or subjects have been assigned to you. Contact an administrator.</Notice>}{error && !dirty && <button className="secondary" onClick={() => setRetry(n => n + 1)}>Reload academic context</button>}</section>{loading && <p role="status">Loading score sheet…</p>}{!loading && classID && subjectID && termID && <><div className="notice">{published ? 'Published results · editing is locked.' : `${rows.filter(r => r.dirty).length} unsaved rows · local previews only.`}<p>Blank means unentered; an intentional zero is valid. Server confirmation is required before marks are saved.</p></div><button className="save-all" disabled={!dirty || saving || published} onClick={() => save(rows.filter(r => r.dirty))}>{saving ? 'Saving…' : 'Save All'}</button><section className="card"><h2>{subjects.find(s => String(s.subject_id) === subjectID)?.subject_name} · score sheet</h2><p>CA 0–30 · Exam 0–70 · Total 0–100</p>{rows.length === 0 ? <p>No active students found for this selection.</p> : <div className="table-scroll" role="region" aria-label="Student score sheet" tabIndex={0}><table><thead><tr>{['Student', 'Reg No', 'CA / 30', 'Exam / 70', 'Total', 'Grade', 'Remark', 'Status', 'Save'].map(label => <th key={label} scope="col">{label}</th>)}</tr></thead><tbody>{rows.map(row => { const complete = row.ca !== '' && row.exam !== ''; const total = Math.round((Number(row.ca) + Number(row.exam)) * 100) / 100; return <tr key={row.id}><th scope="row">{row.name}</th><td>{row.reg_number}</td><td><input type="number" min={0} max={30} step="0.01" value={row.ca} aria-label={`CA for ${row.name}`} placeholder="Unentered" disabled={published || saving} onChange={e => edit(row.id, 'ca', e.target.value)}/></td><td><input type="number" min={0} max={70} step="0.01" value={row.exam} aria-label={`Exam for ${row.name}`} placeholder="Unentered" disabled={published || saving} onChange={e => edit(row.id, 'exam', e.target.value)}/></td><td>{complete ? Number(total.toFixed(2)) : '—'}</td><td>{complete ? gradeFor(total) : '—'}</td><td>{complete ? remarkFor(gradeFor(total)) : '—'}</td><td>{row.dirty ? 'Unsaved' : complete ? 'Saved' : 'Unentered'}</td><td><button className="secondary" aria-label={`Save marks for ${row.name}`} disabled={published || saving || !row.dirty} onClick={() => save([row])}>Save</button></td></tr>; })}</tbody></table></div>}</section></>}<div className="notice"><strong>Grade scale</strong><p>A ≥75 Excellent · B ≥65 Very Good · C ≥55 Good · D ≥40 Pass · E &lt;40 Fail. Saving a batch is all-or-nothing; failed requests retain your entries.</p></div></div>;
}
