/** Royalty records, the school gallery and the held-notification queue. */
import { el, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { createResource, ErrorNotice, Field, Notice, Table } from '../core/ui.js';

const contents = place;
const noticeSetter = host => (message, error) => show(host, error ? ErrorNotice(error) : null, message ? Notice(message) : null);

/** A reported success here means the server saved the row; every failure is shown as written. */
export function mountRoyaltyManager(container) {
    const form = { academic_session: '', mr_name: '', mr_photo: '', miss_name: '', miss_photo: '', joint_photo: '', is_published: false, consent_confirmed: false };
    let saving = false, uploading = null;
    const noticeHost = contents(), recordsHost = contents();
    const setNotice = noticeSetter(noticeHost);
    const records = createResource('/api/royalty/records', paintRecords);

    const textInput = (key, props) => {
        const input = el('input', { ...props, onInput: e => { form[key] = e.target.value; } });
        return input;
    };
    const sessionInput = textInput('academic_session', { required: true, pattern: '\\d{4}/\\d{4}' });
    const mrInput = textInput('mr_name', { maxlength: 150 });
    const missInput = textInput('miss_name', { maxlength: 150 });
    const dateInput = textInput('coronation_date', { type: 'date' });
    const consent = el('input', { type: 'checkbox', required: true, onChange: e => { form.consent_confirmed = e.target.checked; } });
    const consentLabel = el('label', { class: 'check' }, consent, el('span', null, 'I confirm the school holds consent, from a parent or guardian where the student is a minor, to publish these names and photographs. My confirmation is recorded.'));
    const statusSelect = el('select', { value: 'false', onChange: e => { form.is_published = e.target.value === 'true'; paintForm(); } },
        el('option', { value: 'true' }, 'Published (live on the homepage)'), el('option', { value: 'false' }, 'Draft (homepage unchanged)'));
    statusSelect.value = 'false';
    const submit = el('button', { type: 'submit' }, 'Save');
    const fieldset = el('fieldset');

    const photoHints = {};
    const photoInputs = {};
    function photoField(key, label) {
        photoHints[key] = contents();
        photoInputs[key] = el('input', { type: 'file', accept: 'image/jpeg,image/png,image/gif', onChange: e => upload(key, e.target.files?.[0]) });
        const field = el('label', { class: 'field' }, el('span', null, label), photoInputs[key], el('small', null, 'JPG, PNG or GIF, up to 5 MB.'), photoHints[key]);
        return field;
    }
    function paintForm() {
        sessionInput.value = form.academic_session;
        mrInput.value = form.mr_name;
        missInput.value = form.miss_name;
        dateInput.value = form.coronation_date || '';
        statusSelect.value = form.is_published ? 'true' : 'false';
        consentLabel.hidden = !form.is_published;
        consent.disabled = !form.is_published;
        consent.checked = !!form.consent_confirmed;
        fieldset.disabled = saving;
        submit.disabled = uploading !== null;
        submit.textContent = saving ? 'Saving…' : 'Save';
        for (const key of Object.keys(photoInputs)) {
            photoInputs[key].disabled = uploading !== null;
            show(photoHints[key],
                uploading === key ? el('small', { role: 'status' }, 'Uploading…') : null,
                form[key] && !uploading ? el('small', null, `Photograph ready: ${form[key].split('/').pop()}`) : null);
        }
    }
    async function upload(key, file) {
        if (!file) return;
        uploading = key;
        setNotice();
        paintForm();
        const body = new FormData();
        body.set('photo', file);
        try {
            form[key] = (await request('/api/royalty/photo', 'POST', body)).path;
        } catch (err) {
            setNotice('', err.message);
        }
        uploading = null;
        paintForm();
    }
    async function withdraw(id) {
        setNotice();
        try {
            setNotice((await request(`/api/royalty/records/${id}/unpublish`, 'POST')).message);
            records.reload();
        } catch (err) {
            setNotice('', err.message);
        }
    }
    function paintRecords() {
        const data = records.data;
        show(recordsHost,
            records.loading ? el('p', { role: 'status' }, 'Loading…') : null,
            records.error ? ErrorNotice(records.error) : null,
            data && data.length === 0 ? el('p', null, 'Nothing saved yet. The homepage is showing neutral artwork.') : null,
            data?.length ? Table({ label: 'Saved royalty records', headers: ['Session', 'Mr. Richsteve', 'Miss Richsteve', 'Status', 'Saved', 'Action'], rows: data.map(r => [
                r.academic_session, r.mr_name || '—', r.miss_name || '—', r.is_published ? 'Published' : 'Not public', new Date(r.updated_at).toLocaleDateString(),
                r.is_published ? el('button', { class: 'secondary', type: 'button', onClick: () => withdraw(r.id) }, 'Withdraw') : '—']) }) : null);
    }
    fieldset.append(el('legend', { class: 'sr-only' }, 'Royalty record'),
        el('div', { class: 'form-grid' },
            Field('Academic session *', sessionInput, 'For example 2026/2027'),
            Field('Status', statusSelect),
            Field('Mr. Richsteve', mrInput),
            Field('Miss Richsteve', missInput),
            Field('Coronation date', dateInput)),
        el('div', { class: 'form-grid' }, photoField('mr_photo', 'Mr. Richsteve photograph'), photoField('miss_photo', 'Miss Richsteve photograph'), photoField('joint_photo', 'Joint photograph of both winners')),
        consentLabel,
        el('div', { class: 'actions' }, submit));
    const formNode = el('form', { onSubmit: async event => {
        event.preventDefault();
        saving = true;
        setNotice();
        paintForm();
        try {
            setNotice((await request('/api/royalty/publish', 'POST', { ...form })).message);
            records.reload();
        } catch (err) {
            setNotice('', err.message);
        }
        saving = false;
        paintForm();
    } }, fieldset);

    request('/api/royalty/current').then(current => {
        if (!current.is_published) return;
        Object.assign(form, current, { consent_confirmed: false });
        paintForm();
    }).catch(err => setNotice('', err.message));

    show(container, el('div', { class: 'stack' },
        el('p', null, 'Publish the annual Mr. and Miss Richsteve winners. Every save is kept: earlier years stay on record, and the homepage shows the newest published entry.'),
        noticeHost,
        el('section', { class: 'card' }, formNode),
        el('section', { class: 'card' },
            el('h2', null, 'Saved records'),
            el('p', null, 'Withdrawing removes a record and its photographs from the public site straight away, for example if consent is withdrawn. The record stays here.'),
            recordsHost)));
    paintForm();
    paintRecords();
}

/** While this list is empty the public gallery shows its bundled images. */
export function mountGalleryManager(container) {
    let busy = false;
    const noticeHost = contents(), listHost = contents();
    const setNotice = noticeSetter(noticeHost);
    const items = createResource('/api/gallery', paintList);
    const button = el('button', { type: 'submit' }, 'Add to gallery');
    const fieldset = el('fieldset', null, el('legend', { class: 'sr-only' }, 'New gallery photograph'),
        el('div', { class: 'form-grid' },
            Field('Photograph *', el('input', { name: 'photo', type: 'file', required: true, accept: 'image/jpeg,image/png,image/gif' }), 'JPG, PNG or GIF, up to 5 MB.'),
            Field('Title *', el('input', { name: 'title', required: true, maxlength: 150 })),
            Field('Category', el('input', { name: 'category', maxlength: 80 })),
            Field('Description', el('input', { name: 'description', maxlength: 2000 }))),
        el('label', { class: 'check' }, el('input', { name: 'consent_confirmed', type: 'checkbox', required: true }), el('span', null, 'I confirm the school holds consent, from a parent or guardian where a student is a minor, for anyone identifiable in this photograph.')),
        button);
    function setBusy(next) { busy = next; fieldset.disabled = busy; button.textContent = busy ? 'Saving…' : 'Add to gallery'; paintList(); }
    const form = el('form', { onSubmit: async event => {
        event.preventDefault();
        const body = new FormData(form);
        setBusy(true);
        setNotice();
        try {
            await request('/api/gallery', 'POST', body);
            setNotice('Photograph added to the gallery.');
            form.reset();
            items.reload();
        } catch (err) {
            setNotice('', err.message);
        }
        setBusy(false);
    } }, fieldset);
    async function remove(id) {
        setBusy(true);
        setNotice();
        try {
            await request(`/api/gallery/${id}`, 'DELETE');
            setNotice('Photograph removed.');
            items.reload();
        } catch (err) {
            setNotice('', err.message);
        }
        setBusy(false);
    }
    function paintList() {
        const data = items.data;
        show(listHost,
            items.loading ? el('p', { role: 'status' }, 'Loading…') : null,
            items.error ? ErrorNotice(items.error) : null,
            data && data.length === 0 ? el('p', null, 'None yet. The gallery page is showing its bundled images.') : null,
            data?.length ? Table({ label: 'Gallery photographs', headers: ['Photograph', 'Title', 'Category', 'Action'], rows: data.map(i => [
                el('img', { src: i.photo_url, alt: i.title, width: 96 }), i.title, i.category, el('button', { class: 'secondary', type: 'button', disabled: busy, onClick: () => remove(i.id) }, 'Remove')]) }) : null);
    }
    show(container, el('div', { class: 'stack' },
        el('p', null, 'Photographs added here appear publicly on the gallery page straight away.'),
        noticeHost,
        el('section', { class: 'card' }, el('h2', null, 'Add a photograph'), form),
        el('section', { class: 'card' }, el('h2', null, 'Current photographs'), listHost)));
    paintList();
}

/** Guardian messages the system will not send on its own. Suppressing keeps the record and who decided. */
export function mountNotificationQueue(container) {
    let busy = false;
    const noticeHost = contents(), body = contents();
    const setNotice = noticeSetter(noticeHost);
    const queue = createResource('/api/notification-queue', paint);
    async function act(path, done) {
        busy = true;
        setNotice();
        paint();
        try {
            await request(path, 'POST');
            setNotice(done);
            queue.reload();
        } catch (err) {
            setNotice('', err.message);
        }
        busy = false;
        paint();
    }
    function paint() {
        const data = queue.data;
        const held = data?.filter(m => m.release_state === 'held').length ?? 0;
        show(body,
            queue.loading ? el('p', { role: 'status' }, 'Loading…') : null,
            queue.error ? ErrorNotice(queue.error) : null,
            data && data.length === 0 ? el('p', null, 'Nothing is waiting for a decision.') : null,
            held > 0 ? el('div', { class: 'actions' },
                el('button', { class: 'secondary', type: 'button', disabled: busy, onClick: () => act('/api/notification-queue/all-held/suppress', 'All held messages were suppressed. They will not be sent, and the records are kept.') }, `Do not send any of the ${held} held`),
                el('button', { class: 'secondary', type: 'button', disabled: busy, onClick: () => act('/api/notification-queue/all-held/release', 'All held messages were released. They will be sent within a few minutes.') }, `Send all ${held} held`)) : null,
            data?.length ? Table({ label: 'Messages awaiting a decision', headers: ['Queued', 'To', 'Subject', 'Why it is here', 'Action'], rows: data.map(m => [
                new Date(m.created_at).toLocaleDateString(), m.recipient_email, m.subject,
                m.status === 'failed' ? `Failed after ${m.attempts} attempts: ${m.last_error}` : m.last_error && m.release_state === 'released' ? `Retry scheduled after ${m.attempts} attempt(s): ${m.last_error}` : m.hold_reason,
                el('div', { class: 'actions' },
                    el('button', { type: 'button', disabled: busy, style: { whiteSpace: 'nowrap' }, onClick: () => act(`/api/notification-queue/${m.id}/release`, 'Released. It will be sent within a few minutes.') }, m.last_error ? 'Retry now' : 'Send'),
                    el('button', { class: 'secondary', type: 'button', disabled: busy, style: { whiteSpace: 'nowrap' }, onClick: () => act(`/api/notification-queue/${m.id}/suppress`, 'Suppressed. It will not be sent, and the record is kept.') }, 'Do not send'))]) }) : null);
    }
    show(container, el('div', { class: 'stack' },
        el('p', null, 'Held and exhausted messages need your decision. Result emails marked “Retry scheduled” retry automatically; Send retries sooner and Do not send cancels pending delivery. Withdrawn results or revoked parent access cannot be overridden here. Read dates carefully before releasing old notices.'),
        noticeHost,
        el('section', { class: 'card' }, body)));
    paint();
}
