import { useEffect, useState, type FormEvent } from 'react';
import { request } from './api';
import { Field, Notice } from './components';
import { Table } from './dashboards';
import { useResource } from './office';
import { type RoyaltyData } from './RoyaltyShowcase';

const EMPTY_ROYALTY: RoyaltyData = {
    academic_session: '',
    mr_name: '',
    mr_photo: '',
    miss_name: '',
    miss_photo: '',
    joint_photo: '',
    // A draft until an administrator decides otherwise. Nothing goes public by default.
    is_published: false,
    consent_confirmed: false,
};

interface RoyaltyRecord extends RoyaltyData {
    id: number;
    updated_at: string;
}

type PhotoField = 'mr_photo' | 'miss_photo' | 'joint_photo';

/**
 * The royalty record. A reported success here means the server has saved the row:
 * every failure, including a server that has not been migrated, is shown as written.
 */
export function RoyaltyManager() {
    const [form, setForm] = useState<RoyaltyData>(EMPTY_ROYALTY);
    const [saving, setSaving] = useState(false), [uploading, setUploading] = useState<PhotoField | null>(null);
    const [error, setError] = useState(''), [message, setMessage] = useState('');
    const records = useResource<RoyaltyRecord[]>('/api/royalty/records');

    async function withdraw(id: number) {
        setError('');
        setMessage('');
        try {
            const result = await request<{ message: string }>(`/api/royalty/records/${id}/unpublish`, 'POST');
            setMessage(result.message);
            records.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
    }

    useEffect(() => {
        const ctrl = new AbortController();
        request<RoyaltyData>('/api/royalty/current', 'GET', undefined, ctrl.signal)
            .then(current => { if (current.is_published) setForm({ ...current, consent_confirmed: false }); })
            .catch(err => { if ((err as Error).name !== 'AbortError') setError((err as Error).message); });
        return () => ctrl.abort();
    }, []);

    async function upload(field: PhotoField, file: File | undefined) {
        if (!file)
            return;
        setUploading(field);
        setError('');
        setMessage('');
        const body = new FormData();
        body.set('photo', file);
        try {
            const result = await request<{ path: string }>('/api/royalty/photo', 'POST', body);
            setForm(current => ({ ...current, [field]: result.path }));
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setUploading(null);
        }
    }

    async function save(e: FormEvent) {
        e.preventDefault();
        setSaving(true);
        setError('');
        setMessage('');
        try {
            const result = await request<{ message: string }>('/api/royalty/publish', 'POST', { ...form });
            setMessage(result.message);
            records.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setSaving(false);
        }
    }

    const photoField = (field: PhotoField, label: string) => (
        <Field label={label} hint="JPG, PNG or GIF, up to 5 MB.">
            <input type="file" accept="image/jpeg,image/png,image/gif" disabled={uploading !== null} onChange={e => upload(field, e.target.files?.[0])} />
            {uploading === field && <small role="status">Uploading…</small>}
            {form[field] && !uploading && <small>Photograph ready: {form[field].split('/').pop()}</small>}
        </Field>
    );

    return (
        <div className="stack">
            <p>Publish the annual Mr. and Miss Richsteve winners. Every save is kept: earlier years stay on record, and the homepage shows the newest published entry.</p>
            {error && <Notice error>{error}</Notice>}
            {message && <Notice>{message}</Notice>}
            <section className="card">
                <form onSubmit={save}>
                    <fieldset disabled={saving}>
                        <legend className="sr-only">Royalty record</legend>
                        <div className="form-grid">
                            <Field label="Academic session *" hint="For example 2026/2027"><input required pattern="\d{4}/\d{4}" value={form.academic_session} onChange={e => setForm({ ...form, academic_session: e.target.value })} /></Field>
                            <Field label="Status">
                                <select value={form.is_published ? 'true' : 'false'} onChange={e => setForm({ ...form, is_published: e.target.value === 'true' })}>
                                    <option value="true">Published (live on the homepage)</option>
                                    <option value="false">Draft (homepage unchanged)</option>
                                </select>
                            </Field>
                            <Field label="Mr. Richsteve"><input maxLength={150} value={form.mr_name} onChange={e => setForm({ ...form, mr_name: e.target.value })} /></Field>
                            <Field label="Miss Richsteve"><input maxLength={150} value={form.miss_name} onChange={e => setForm({ ...form, miss_name: e.target.value })} /></Field>
                            <Field label="Coronation date"><input type="date" value={form.coronation_date || ''} onChange={e => setForm({ ...form, coronation_date: e.target.value })} /></Field>
                        </div>
                        <div className="form-grid">
                            {photoField('mr_photo', 'Mr. Richsteve photograph')}
                            {photoField('miss_photo', 'Miss Richsteve photograph')}
                            {photoField('joint_photo', 'Joint photograph of both winners')}
                        </div>
                        {form.is_published && (
                            <label className="check">
                                <input type="checkbox" required checked={Boolean(form.consent_confirmed)} onChange={e => setForm({ ...form, consent_confirmed: e.target.checked })} />
                                <span>I confirm the school holds consent, from a parent or guardian where the student is a minor, to publish these names and photographs. My confirmation is recorded.</span>
                            </label>
                        )}
                        <div className="actions">
                            <button type="submit" disabled={uploading !== null}>{saving ? 'Saving…' : 'Save'}</button>
                        </div>
                    </fieldset>
                </form>
            </section>
            <section className="card">
                <h2>Saved records</h2>
                <p>Withdrawing removes a record and its photographs from the public site straight away, for example if consent is withdrawn. The record stays here.</p>
                {records.loading && <p role="status">Loading…</p>}
                {records.error && <Notice error>{records.error}</Notice>}
                {records.data && records.data.length === 0 && <p>Nothing saved yet. The homepage is showing neutral artwork.</p>}
                {records.data && records.data.length > 0 && <Table label="Saved royalty records" headers={['Session', 'Mr. Richsteve', 'Miss Richsteve', 'Status', 'Saved', 'Action']} rows={records.data.map(r => [
                    r.academic_session,
                    r.mr_name || '—',
                    r.miss_name || '—',
                    r.is_published ? 'Published' : 'Not public',
                    new Date(r.updated_at).toLocaleDateString(),
                    r.is_published ? <button className="secondary" onClick={() => withdraw(r.id)}>Withdraw</button> : '—',
                ])} />}
            </section>
        </div>
    );
}

interface ManagedPhoto {
    id: number;
    title: string;
    category: string;
    description: string;
    photo_url: string;
}

/** The public gallery. While this list is empty the site shows its bundled images. */
export function GalleryManager() {
    const items = useResource<ManagedPhoto[]>('/api/gallery');
    const [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');

    async function add(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        const formEl = e.currentTarget;
        setBusy(true);
        setError('');
        setMessage('');
        try {
            await request('/api/gallery', 'POST', new FormData(formEl));
            setMessage('Photograph added to the gallery.');
            formEl.reset();
            items.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }

    async function remove(id: number) {
        setBusy(true);
        setError('');
        setMessage('');
        try {
            await request(`/api/gallery/${id}`, 'DELETE');
            setMessage('Photograph removed.');
            items.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }

    return (
        <div className="stack">
            <p>Photographs added here appear publicly on the gallery page straight away.</p>
            {error && <Notice error>{error}</Notice>}
            {message && <Notice>{message}</Notice>}
            <section className="card">
                <h2>Add a photograph</h2>
                <form onSubmit={add}>
                    <fieldset disabled={busy}>
                        <legend className="sr-only">New gallery photograph</legend>
                        <div className="form-grid">
                            <Field label="Photograph *" hint="JPG, PNG or GIF, up to 5 MB."><input name="photo" type="file" required accept="image/jpeg,image/png,image/gif" /></Field>
                            <Field label="Title *"><input name="title" required maxLength={150} /></Field>
                            <Field label="Category"><input name="category" maxLength={80} /></Field>
                            <Field label="Description"><input name="description" maxLength={2000} /></Field>
                        </div>
                        <label className="check">
                            <input name="consent_confirmed" type="checkbox" required />
                            <span>I confirm the school holds consent, from a parent or guardian where a student is a minor, for anyone identifiable in this photograph.</span>
                        </label>
                        <button type="submit">{busy ? 'Saving…' : 'Add to gallery'}</button>
                    </fieldset>
                </form>
            </section>
            <section className="card">
                <h2>Current photographs</h2>
                {items.loading && <p role="status">Loading…</p>}
                {items.error && <Notice error>{items.error}</Notice>}
                {items.data && items.data.length === 0 && <p>None yet. The gallery page is showing its bundled images.</p>}
                {items.data && items.data.length > 0 && <Table label="Gallery photographs" headers={['Photograph', 'Title', 'Category', 'Action']} rows={items.data.map(i => [
                    <img src={i.photo_url} alt={i.title} width={96} />,
                    i.title,
                    i.category,
                    <button className="secondary" disabled={busy} onClick={() => remove(i.id)}>Remove</button>,
                ])} />}
            </section>
        </div>
    );
}

interface QueuedMessage {
    id: number;
    event_type: string;
    recipient_email: string;
    subject: string;
    status: string;
    release_state: string;
    hold_reason: string;
    attempts: number;
    last_error: string;
    created_at: string;
}

/**
 * Guardian messages the system will not send on its own: anything queued before the
 * delivery worker existed, anything that waited too long, and anything that failed
 * for good. Nothing is deleted; suppressing keeps the record and who decided.
 */
export function NotificationQueue() {
    const queue = useResource<QueuedMessage[]>('/api/notification-queue');
    const [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');

    async function act(path: string, done: string) {
        setBusy(true);
        setError('');
        setMessage('');
        try {
            await request(path, 'POST');
            setMessage(done);
            queue.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }

    const heldCount = queue.data?.filter(m => m.release_state === 'held').length ?? 0;
    return (
        <div className="stack">
            <p>Messages here are waiting for your decision and will not be sent until you release them. Read the dates: a notice about an old admission may confuse a family more than it helps.</p>
            {error && <Notice error>{error}</Notice>}
            {message && <Notice>{message}</Notice>}
            <section className="card">
                {queue.loading && <p role="status">Loading…</p>}
                {queue.error && <Notice error>{queue.error}</Notice>}
                {queue.data && queue.data.length === 0 && <p>Nothing is waiting for a decision.</p>}
                {heldCount > 0 && (
                    <div className="actions">
                        <button className="secondary" disabled={busy} onClick={() => act('/api/notification-queue/all-held/suppress', 'All held messages were suppressed. They will not be sent, and the records are kept.')}>Do not send any of the {heldCount} held</button>
                        <button className="secondary" disabled={busy} onClick={() => act('/api/notification-queue/all-held/release', 'All held messages were released. They will be sent within a few minutes.')}>Send all {heldCount} held</button>
                    </div>
                )}
                {queue.data && queue.data.length > 0 && <Table label="Messages awaiting a decision" headers={['Queued', 'To', 'Subject', 'Why it is here', 'Action']} rows={queue.data.map(m => [
                    new Date(m.created_at).toLocaleDateString(),
                    m.recipient_email,
                    m.subject,
                    m.status === 'failed' ? `Failed after ${m.attempts} attempts: ${m.last_error}` : m.hold_reason,
                    <div className="actions">
                        <button disabled={busy} style={{ whiteSpace: 'nowrap' }} onClick={() => act(`/api/notification-queue/${m.id}/release`, 'Released. It will be sent within a few minutes.')}>Send</button>
                        <button className="secondary" disabled={busy} style={{ whiteSpace: 'nowrap' }} onClick={() => act(`/api/notification-queue/${m.id}/suppress`, 'Suppressed. It will not be sent, and the record is kept.')}>Do not send</button>
                    </div>,
                ])} />}
            </section>
        </div>
    );
}
