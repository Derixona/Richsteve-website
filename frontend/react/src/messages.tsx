import { useEffect, useRef, useState, type FormEvent } from 'react';
import { request } from './api';
import { Field, Notice } from './components';
import { Table } from './dashboards';
import { Modal } from './modal';
import { ResourceState, useResource } from './office';
import { page } from './types';
interface Draft {
    recipients: string[];
    subject: string;
    body: string;
}
export function Emails() {
    const [audience, setAudience] = useState(''), [busy, setBusy] = useState(false), [sending, setSending] = useState(false), [error, setError] = useState(''), [draft, setDraft] = useState<Draft | null>(null), [outcomes, setOutcomes] = useState<{
        email: string;
        status: string;
    }[]>([]);
    const stop = useRef(false);
    useEffect(() => {
        if (!sending)
            return;
        const leave = (e: BeforeUnloadEvent) => { e.preventDefault(); e.returnValue = ''; };
        window.addEventListener('beforeunload', leave);
        return () => window.removeEventListener('beforeunload', leave);
    }, [sending]);
    async function prepare(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        setBusy(true);
        setError('');
        setOutcomes([]);
        const data = new FormData(e.currentTarget);
        try {
            let recipients: string[];
            if (audience === 'individual')
                recipients = [String(data.get('recipient') || '').trim()];
            else {
                const records = await request<{
                    email: string;
                }[]>(`/${audience}/all`);
                recipients = (records || []).map(r => r.email).filter(Boolean);
            }
            recipients = [...new Set(recipients.map(email => email.trim()).filter(Boolean))];
            if (!recipients.length)
                throw new Error('No recipients were found.');
            setDraft({ recipients, subject: String(data.get('subject')), body: String(data.get('body')) });
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    async function send() {
        if (!draft || sending)
            return;
        setSending(true);
        setOutcomes([]);
        stop.current = false;
        for (const email of draft.recipients) {
            if (stop.current)
                break;
            let status = 'Sent';
            try {
                await request('/email/send', 'POST', { to: email, subject: draft.subject, body: draft.body });
            }
            catch (err) {
                status = `Failed or unconfirmed: ${(err as Error).message}`;
            }
            setOutcomes(previous => [...previous, { email, status }]);
        }
        setSending(false);
    }
    return <div className="split"><section className="card"><h2>Compose email</h2>{error && <Notice error>{error}</Notice>}<form onSubmit={prepare}><fieldset disabled={busy || sending}><Field label="Audience *"><select value={audience} required onChange={e => setAudience(e.target.value)}><option value="">Choose audience</option><option value="student">Students</option><option value="parent">Parents</option><option value="teacher">Teachers</option><option value="individual">Individual</option></select></Field>{audience === 'individual' && <Field label="Recipient email *"><input name="recipient" required type="email"/></Field>}<Field label="Subject *"><input name="subject" required/></Field><Field label="Message *" hint="Maximum 2,000 characters."><textarea name="body" maxLength={2000} required rows={9}/></Field><div className="actions"><button type="submit">{busy ? 'Preparing…' : 'Review message'}</button><button className="secondary" type="reset" onClick={() => setAudience('')}>Clear draft</button></div></fieldset></form></section><aside className="notice"><h2>Review before sending</h2><p>Confirm the recipients, subject and message. Messages are sent individually through the existing school email service.</p><p>Delivery can be partial. Review each outcome before sending another message; an unconfirmed network request may already have reached the provider.</p></aside>{draft && <Modal title="Review email delivery" onClose={() => {
                if (!sending)
                    setDraft(null);
            }}><p><strong>{draft.subject}</strong></p><p className="preserve-text">{draft.body}</p><details><summary>{draft.recipients.length} recipients</summary><ul>{draft.recipients.map(email => <li key={email}>{email}</li>)}</ul></details>{outcomes.length > 0 && <><p role="status">Processed {outcomes.length} of {draft.recipients.length} · {outcomes.filter(o => o.status === 'Sent').length} sent</p><Table label="Email delivery outcomes" headers={['Recipient', 'Outcome']} rows={outcomes.map(o => [o.email, o.status])}/>{!sending && outcomes.length < draft.recipients.length && <Notice>Stopped. Remaining recipients were not sent a message.</Notice>}</>}<div className="actions">{!outcomes.length && <button disabled={sending} onClick={send}>{sending ? 'Sending…' : 'Send email now'}</button>}{sending ? <button className="secondary" onClick={() => { stop.current = true; }}>Stop after current request</button> : <button className="secondary" onClick={() => setDraft(null)}>Close</button>}</div></Modal>}</div>;
}
interface FeedbackRow {
    ID: number;
    Name: string;
    Email: string;
    IsAnonymous: boolean;
    CategoryLabel: string;
    HasRating: boolean;
    Rating: number;
    Message: string;
    StatusLabel: string;
    SubmittedAt: string;
}
interface FeedbackView {
    Rows: FeedbackRow[];
    Categories: {
        Value: string;
        Label: string;
    }[];
    Statuses: {
        Value: string;
        Label: string;
    }[];
    Summary: {
        Total: number;
        New: number;
        Reviewed: number;
        Resolved: number;
        Archived: number;
    };
    Filter: {
        Search: string;
        Status: string;
        Category: string;
        RatingValue: number;
        HasRating: boolean;
    };
    Total: number;
    Shown: number;
    Page: number;
    TotalPages: number;
    PrevPage: number;
    NextPage: number;
    PageQuery: string;
}
interface FeedbackDetail {
    id: number;
    name: string;
    email: string;
    category_label: string;
    rating: number;
    message: string;
    status: string;
    admin_notes: string;
    submitted_at: string;
    reviewed_at: string;
    reviewed_by: string;
}
function FeedbackDialog({ id, statuses, onClose }: {
    id: number;
    statuses: {
        Value: string;
        Label: string;
    }[];
    onClose: () => void;
}) {
    const resource = useResource<FeedbackDetail>(`/admin/feedback/${id}`), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');
    async function save(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        const data = new FormData(e.currentTarget);
        setBusy(true);
        setError('');
        setMessage('');
        try {
            await request(`/admin/feedback/${id}/status`, 'PUT', { status: data.get('status') });
            setMessage('Status saved. Saving internal notes…');
            await request(`/admin/feedback/${id}/notes`, 'PUT', { admin_notes: data.get('notes') });
            setMessage('Status and internal notes saved. Refresh the list to see updated counts.');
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
    return <Modal title="Visitor feedback" onClose={() => {
            if (!busy)
                onClose();
        }}><ResourceState resource={resource}/>{d && <><p><strong>{d.name || 'Anonymous'}</strong>{d.email && ` · ${d.email}`}</p><p>{d.category_label} · {d.rating ? `${d.rating} / 5` : 'No rating'} · {d.submitted_at}</p><div className="notice preserve-text">{d.message}</div>{d.reviewed_by && <p>Reviewed by {d.reviewed_by} · {d.reviewed_at}</p>}{error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}<form onSubmit={save}><fieldset disabled={busy}><Field label="Status"><select name="status" defaultValue={d.status} key={d.status}>{statuses.map(s => <option key={s.Value} value={s.Value}>{s.Label}</option>)}</select></Field><Field label="Internal notes" hint="These notes are only visible to the main Admin."><textarea name="notes" key={d.admin_notes} defaultValue={d.admin_notes} rows={5} maxLength={4000}/></Field><button type="submit">{busy ? 'Saving…' : 'Save review'}</button></fieldset></form></>}</Modal>;
}
export function VisitorFeedback() {
    const view = (page as unknown as {
        View: FeedbackView;
    }).View;
    const [detail, setDetail] = useState<number | null>(null);
    const filter = view.Filter;
    const link = (number: number) => `/admin/feedback?${view.PageQuery}page=${number}`;
    return <div className="stack"><p>Private visitor feedback. Only the main Admin can view and review these submissions.</p><div className="metric-grid">{Object.entries(view.Summary).map(([label, value]) => <section className="card" key={label}><p>{label}</p><strong>{value}</strong></section>)}</div><section className="card"><form action="/admin/feedback" method="get"><div className="form-grid"><Field label="Search feedback"><input name="q" type="search" defaultValue={filter.Search}/></Field><Field label="Status"><select name="status" defaultValue={filter.Status}><option value="">All statuses</option>{view.Statuses.map(s => <option key={s.Value} value={s.Value}>{s.Label}</option>)}</select></Field><Field label="Category"><select name="category" defaultValue={filter.Category}><option value="">All categories</option>{view.Categories.map(c => <option key={c.Value} value={c.Value}>{c.Label}</option>)}</select></Field><Field label="Rating"><select name="rating" defaultValue={filter.HasRating ? String(filter.RatingValue) : ''}><option value="">All ratings</option>{[1, 2, 3, 4, 5].map(n => <option key={n} value={n}>{n}</option>)}</select></Field></div><div className="actions"><button type="submit">Apply filters</button><a className="button secondary" href="/admin/feedback">Clear filters</a><button className="secondary" type="button" onClick={() => window.location.reload()}>Refresh</button></div></form></section><section className="card"><h2>Feedback inbox</h2><p>Showing {view.Shown} of {view.Total} · Page {view.Page} of {Math.max(1, view.TotalPages)}</p><Table label="Visitor feedback inbox" headers={['Visitor', 'Category', 'Rating', 'Message', 'Status', 'Submitted', 'Action']} rows={view.Rows.map(row => [row.IsAnonymous ? 'Anonymous' : row.Name, row.CategoryLabel, row.HasRating ? `${row.Rating} / 5` : 'No rating', row.Message, row.StatusLabel, row.SubmittedAt, <button className="secondary" onClick={() => setDetail(row.ID)}>View feedback</button>])}/><nav className="actions" aria-label="Feedback pages">{view.Page > 1 && <a className="button secondary" href={link(view.PrevPage)}>Previous</a>}{view.Page < view.TotalPages && <a className="button secondary" href={link(view.NextPage)}>Next</a>}</nav></section>{detail !== null && <FeedbackDialog id={detail} statuses={view.Statuses} onClose={() => setDetail(null)}/>}</div>;
}
