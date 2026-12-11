/** Broadcast email and the visitor feedback inbox. */
import { el, frag, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { createResource, ErrorNotice, Field, Modal, Notice, ResourceState, Table, humanDate } from '../core/ui.js';

const contents = place;

function openDelivery(draft) {
    let sending = false, stopped = false;
    const outcomes = [];
    const progress = contents(), actions = el('div', { class: 'actions' });
    const leaveGuard = event => { event.preventDefault(); event.returnValue = ''; };
    function paint() {
        show(progress, outcomes.length ? frag(
            el('p', { role: 'status' }, `Processed ${outcomes.length} of ${draft.recipients.length} · ${outcomes.filter(o => o.status === 'Sent').length} sent`),
            Table({ label: 'Email delivery outcomes', headers: ['Recipient', 'Outcome'], rows: outcomes.map(o => [o.email, o.status]) }),
            !sending && outcomes.length < draft.recipients.length ? Notice('Stopped. Remaining recipients were not sent a message.') : null) : null);
        show(actions,
            !outcomes.length ? el('button', { type: 'button', disabled: sending, onClick: send }, sending ? 'Sending…' : 'Send email now') : null,
            sending ? el('button', { class: 'secondary', type: 'button', onClick: () => { stopped = true; } }, 'Stop after current request') : el('button', { class: 'secondary', type: 'button', onClick: () => modal.close() }, 'Close'));
    }
    async function send() {
        if (sending) return;
        sending = true;
        stopped = false;
        window.addEventListener('beforeunload', leaveGuard);
        paint();
        // One at a time so each person's outcome is known, and so "stop" can stop.
        for (const email of draft.recipients) {
            if (stopped) break;
            let status = 'Sent';
            try {
                await request('/email/send', 'POST', { to: email, subject: draft.subject, body: draft.body, audience: draft.audience });
            } catch (err) {
                status = `Failed or unconfirmed: ${err.message}`;
            }
            outcomes.push({ email, status });
            paint();
        }
        sending = false;
        window.removeEventListener('beforeunload', leaveGuard);
        paint();
    }
    const modal = Modal({ title: 'Review email delivery', onClose: () => { if (!sending) modal.close(); }, children: [
        el('p', null, el('strong', null, draft.subject)),
        el('p', { class: 'preserve-text' }, draft.body),
        el('details', null, el('summary', null, `${draft.recipients.length} recipients`), el('ul', null, draft.recipients.map(email => el('li', null, email)))),
        progress, actions] });
    paint();
}

export function mountEmails(container) {
    let busy = false;
    const slot = contents();
    const recipientField = Field('Recipient email *', el('input', { name: 'recipient', type: 'email', required: true, disabled: true }));
    recipientField.hidden = true;
    const audience = el('select', { required: true, onChange: () => {
        const individual = audience.value === 'individual';
        recipientField.hidden = !individual;
        recipientField.querySelector('input').disabled = !individual;
    } }, el('option', { value: '' }, 'Choose audience'), el('option', { value: 'parent' }, 'Parents'), el('option', { value: 'teacher' }, 'Teachers'), el('option', { value: 'individual' }, 'Individual'));
    const submitButton = el('button', { type: 'submit' }, 'Review message');
    const fieldset = el('fieldset', null,
        Field('Audience *', audience), recipientField,
        Field('Subject *', el('input', { name: 'subject', required: true })),
        Field('Message *', el('textarea', { name: 'body', maxlength: 2000, required: true, rows: 9 }), 'Maximum 2,000 characters.'),
        el('div', { class: 'actions' }, submitButton, el('button', { class: 'secondary', type: 'reset', onClick: () => { recipientField.hidden = true; recipientField.querySelector('input').disabled = true; } }, 'Clear draft')));
    const form = el('form', { onSubmit: async event => {
        event.preventDefault();
        if (busy) return;
        const data = new FormData(form);
        busy = true;
        fieldset.disabled = true;
        submitButton.textContent = 'Preparing…';
        show(slot);
        try {
            if (!['parent', 'teacher', 'individual'].includes(audience.value)) throw new Error('Choose Parents, Teachers or Individual.');
            let recipients;
            if (audience.value === 'individual') recipients = [String(data.get('recipient') || '').trim()];
            else recipients = ((await request(`/${audience.value}/all`)) || []).map(r => r.email).filter(Boolean);
            recipients = [...new Set(recipients.map(email => email.trim()).filter(Boolean))];
            if (!recipients.length) throw new Error('No recipients were found.');
            openDelivery({ recipients, audience: audience.value, subject: String(data.get('subject')), body: String(data.get('body')) });
        } catch (err) {
            show(slot, ErrorNotice(err.message));
        }
        busy = false;
        fieldset.disabled = false;
        submitButton.textContent = 'Review message';
    } }, fieldset);
    show(container, el('div', { class: 'split' },
        el('section', { class: 'card' }, el('h2', null, 'Compose email'), slot, form),
        el('aside', { class: 'notice' },
            el('h2', null, 'Review before sending'),
            el('p', null, 'Confirm the recipients, subject and message. Messages are sent individually through the existing school email service.'),
            el('p', null, 'Delivery can be partial. Review each outcome before sending another message; an unconfirmed network request may already have reached the provider.'))));
}

function openFeedback(id, statuses) {
    let busy = false, message = '', error = '';
    const body = contents();
    const resource = createResource(`/admin/feedback/${id}`, paint);
    function paint() {
        const d = resource.data;
        if (!d) { show(body, ResourceState(resource)); return; }
        const status = el('select', { name: 'status', value: d.status }, statuses.map(s => el('option', { value: s.Value }, s.Label)));
        const button = el('button', { type: 'submit' }, busy ? 'Saving…' : 'Save review');
        const form = el('form', { onSubmit: async event => {
            event.preventDefault();
            if (busy) return;
            const data = new FormData(form);
            busy = true;
            error = '';
            message = '';
            paint();
            try {
                await request(`/admin/feedback/${id}/status`, 'PUT', { status: data.get('status') });
                message = 'Status saved. Saving internal notes…';
                paint();
                await request(`/admin/feedback/${id}/notes`, 'PUT', { admin_notes: data.get('notes') });
                message = 'Status and internal notes saved. Refresh the list to see updated counts.';
                busy = false;
                resource.reload();
            } catch (err) {
                error = err.message;
                busy = false;
                paint();
            }
        } }, el('fieldset', { disabled: busy },
            Field('Status', status),
            Field('Internal notes', el('textarea', { name: 'notes', rows: 5, maxlength: 4000 }, d.admin_notes), 'These notes are only visible to the main Admin.'),
            button));
        show(body, ResourceState(resource),
            el('p', null, el('strong', null, d.name || 'Anonymous'), d.email ? ` · ${d.email}` : null),
            el('p', null, `${d.category_label} · ${d.rating ? `${d.rating} / 5` : 'No rating'} · ${humanDate(d.submitted_at)}`),
            el('div', { class: 'notice preserve-text' }, d.message),
            d.reviewed_by ? el('p', null, `Reviewed by ${d.reviewed_by} · ${d.reviewed_at}`) : null,
            error ? ErrorNotice(error) : null, message ? Notice(message) : null, form);
    }
    const modal = Modal({ title: 'Visitor feedback', onClose: () => { if (!busy) { resource.cancel(); modal.close(); } }, children: [body] });
    paint();
}

export function mountVisitorFeedback(container, page) {
    const view = page.View;
    const filter = view.Filter;
    const link = number => `/admin/feedback?${view.PageQuery}page=${number}`;
    show(container, el('div', { class: 'stack' },
        el('p', null, 'Private visitor feedback. Only the main Admin can view and review these submissions.'),
        el('div', { class: 'metric-grid' }, Object.entries(view.Summary).map(([label, value]) => el('section', { class: 'card' }, el('p', null, label), el('strong', null, value)))),
        el('section', { class: 'card' }, el('form', { action: '/admin/feedback', method: 'get' },
            el('div', { class: 'form-grid' },
                Field('Search feedback', el('input', { name: 'q', type: 'search', value: filter.Search })),
                Field('Status', el('select', { name: 'status', value: filter.Status }, el('option', { value: '' }, 'All statuses'), view.Statuses.map(s => el('option', { value: s.Value }, s.Label)))),
                Field('Category', el('select', { name: 'category', value: filter.Category }, el('option', { value: '' }, 'All categories'), view.Categories.map(c => el('option', { value: c.Value }, c.Label)))),
                Field('Rating', el('select', { name: 'rating', value: filter.HasRating ? String(filter.RatingValue) : '' }, el('option', { value: '' }, 'All ratings'), [1, 2, 3, 4, 5].map(n => el('option', { value: n }, n))))),
            el('div', { class: 'actions' },
                el('button', { type: 'submit' }, 'Apply filters'),
                el('a', { class: 'button secondary', href: '/admin/feedback' }, 'Clear filters'),
                el('button', { class: 'secondary', type: 'button', onClick: () => window.location.reload() }, 'Refresh')))),
        el('section', { class: 'card' },
            el('h2', null, 'Feedback inbox'),
            el('p', null, `Showing ${view.Shown} of ${view.Total} · Page ${view.Page} of ${Math.max(1, view.TotalPages)}`),
            Table({ label: 'Visitor feedback inbox', headers: ['Visitor', 'Category', 'Rating', 'Message', 'Status', 'Submitted', 'Action'], rows: (view.Rows || []).map(row => [
                row.IsAnonymous ? 'Anonymous' : row.Name, row.CategoryLabel, row.HasRating ? `${row.Rating} / 5` : 'No rating', row.Message, row.StatusLabel, row.SubmittedAt,
                el('button', { class: 'secondary', type: 'button', onClick: () => openFeedback(row.ID, view.Statuses) }, 'View feedback')]) }),
            el('nav', { class: 'actions', 'aria-label': 'Feedback pages' },
                view.Page > 1 ? el('a', { class: 'button secondary', href: link(view.PrevPage) }, 'Previous') : null,
                view.Page < view.TotalPages ? el('a', { class: 'button secondary', href: link(view.NextPage) }, 'Next') : null))));
}
