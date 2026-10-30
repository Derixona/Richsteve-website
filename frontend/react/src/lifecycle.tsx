import { useState, type FormEvent } from 'react';
import { request } from './api';
import { Field, Notice } from './components';
import { Table } from './dashboards';
import { Modal } from './modal';
import { ClassCards, ResourceState, useResource } from './office';
import { StudentHistory, type Person } from './people';
interface Preview {
    class: {
        id: string;
        name: string;
    };
    next_class: string;
    action: 'promote' | 'graduate';
    students: Person[];
}
function PromotionPreview({ classID, sessionID, sessionName }: {
    classID: number;
    sessionID: number;
    sessionName: string;
}) {
    const resource = useResource<Preview>(`/promotion/preview?class_id=${classID}`), [selected, setSelected] = useState<number[]>([]), [confirm, setConfirm] = useState(false), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');
    const d = resource.data;
    async function execute() {
        if (!d || busy || !selected.length)
            return;
        setBusy(true);
        setError('');
        try {
            const result = await request<{
                message: string;
                skipped: number[];
            }>(`/promotion/${d.action}`, 'POST', { student_ids: selected, academic_session_id: sessionID });
            setMessage(result.message + (result.skipped?.length ? ` Skipped student IDs: ${result.skipped.join(', ')}.` : ''));
            setConfirm(false);
            setSelected([]);
            resource.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <><ResourceState resource={resource}/>{message && <Notice>{message}</Notice>}{d && <section className="card"><h2>{d.class.name} → {d.next_class}</h2><p>Destination session: {sessionName}. {d.action === 'graduate' ? 'Graduation preserves student records and academic history.' : 'Only active selected students are moved to the next official class.'}</p><label className="check"><input type="checkbox" checked={!!d.students.length && selected.length === d.students.length} onChange={e => setSelected(e.target.checked ? d.students.map(s => s.id) : [])}/> Select all eligible students</label><Table label="Promotion preview" headers={['Select', 'Student', 'Reg Number', 'Class', 'Status']} rows={d.students.map(s => [<input type="checkbox" aria-label={`Select ${s.full_name}`} checked={selected.includes(s.id)} onChange={e => setSelected(list => e.target.checked ? [...list, s.id] : list.filter(id => id !== s.id))}/>, s.full_name, s.reg_number, s.class, s.status])}/><button disabled={!selected.length || busy} onClick={() => setConfirm(true)}>{d.action === 'graduate' ? 'Graduate' : 'Promote'} {selected.length} selected</button></section>}{confirm && d && <Modal title={d.action === 'graduate' ? 'Confirm graduation' : 'Confirm promotion'} onClose={() => {
                if (!busy)
                    setConfirm(false);
            }}><p>{d.class.name} → {d.next_class} · {sessionName}</p><p>{selected.length} students will be processed. Review the selection before continuing.</p><ul>{d.students.filter(s => selected.includes(s.id)).map(s => <li key={s.id}>{s.full_name} · {s.reg_number}</li>)}</ul>{error && <Notice error>{error}</Notice>}<div className="actions"><button disabled={busy} onClick={execute}>{busy ? 'Processing…' : 'Confirm'}</button><button className="secondary" disabled={busy} onClick={() => setConfirm(false)}>Cancel</button></div></Modal>}</>;
}
export function Promotion() {
    const classes = useResource<{
        id: number;
        name: string;
        student_count: number;
    }[]>('/classes'), sessions = useResource<{
        id: number;
        name: string;
    }[]>('/academic/sessions');
    const [classID, setClass] = useState(''), [session, setSession] = useState('');
    return <div className="stack"><Notice>Fixed progression: Primary 1–6 → JSS 1–3 → SS 1–3 → graduation. Review the selected students before confirming.</Notice>{classes.data && <ClassCards classes={classes.data} selected={Number(classID)} onSelect={item => setClass(String(item.id))}/>}<section className="card"><h2>Plan student progression</h2><ResourceState resource={classes}/><ResourceState resource={sessions}/><div className="form-grid"><Field label="Current class"><select value={classID} onChange={e => setClass(e.target.value)}><option value="">Select class</option>{classes.data?.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}</select></Field><Field label="Destination academic session"><select value={session} onChange={e => setSession(e.target.value)}><option value="">Select session</option>{sessions.data?.map(s => <option key={s.id} value={s.id}>{s.name}</option>)}</select></Field></div></section>{classID && session && <PromotionPreview key={`${classID}/${session}`} classID={Number(classID)} sessionID={Number(session)} sessionName={sessions.data?.find(s => String(s.id) === session)?.name || ''}/>}</div>;
}
interface Archived extends Person {
    last_class: string;
    graduation_session: string;
    graduated_at: string;
    departed_at: string;
    departure_reason: string;
    status_label: string;
}
export function Archive() { const [query, setQuery] = useState('status=all'), [detail, setDetail] = useState<number | null>(null); const resource = useResource<Archived[]>(`/promotion/graduated?${query}`); function filter(e: FormEvent<HTMLFormElement>) { e.preventDefault(); const data = new FormData(e.currentTarget); setQuery(new URLSearchParams({ q: String(data.get('q') || ''), status: String(data.get('status') || 'all') }).toString()); } return <div className="stack"><p>Graduation and other departures remain distinct. Student records and published results are preserved.</p><section className="card"><form onSubmit={filter}><div className="form-grid"><Field label="Search archive"><input type="search" name="q" placeholder="Name or registration number"/></Field><Field label="Status"><select name="status" defaultValue="all"><option value="all">All archived students</option><option value="graduated">Graduated</option><option value="left">Left school</option></select></Field></div><button type="submit" disabled={resource.loading}>Apply filters</button></form><ResourceState resource={resource}/>{resource.data && <Table label="Archived students" headers={['Student', 'Reg Number', 'Last class', 'Status', 'Session / Date', 'Reason', 'History']} rows={resource.data.map(s => [s.full_name, s.reg_number, s.last_class, s.status_label, `${s.graduation_session || ''} ${s.graduated_at || s.departed_at || ''}`, s.departure_reason || '—', <button className="secondary" onClick={() => setDetail(s.id)}>View history</button>])}/>}</section>{detail !== null && <StudentHistory id={detail} onClose={() => setDetail(null)}/>}</div>; }
