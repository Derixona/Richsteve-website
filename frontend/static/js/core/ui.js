/** Shared interface pieces; each returns plain DOM with the site's existing classes. */
import { el, appendChildren, region, asset } from './dom.js';
import { request } from './api.js';

let fieldCounter = 0;

/** A status or error box. Focused when shown, so screen readers and keyboards land on it. */
export function Notice(children, { error = false } = {}) {
    const node = el('div', { tabindex: -1, role: error ? 'alert' : 'status', class: `notice ${error ? 'error' : ''}` });
    appendChildren(node, Array.isArray(children) ? children : [children]);
    queueMicrotask(() => { if (node.isConnected) node.focus(); });
    return node;
}
export const ErrorNotice = children => Notice(children, { error: true });

/** A labelled control. `control` is a single input/select/textarea or any node. */
export function Field(label, control, hint) {
    const id = `f${++fieldCounter}`;
    if (control instanceof Element && ['INPUT', 'SELECT', 'TEXTAREA'].includes(control.tagName)) {
        control.setAttribute('aria-labelledby', `${id}-label`);
        if (hint) control.setAttribute('aria-describedby', `${id}-hint`);
    }
    return el('label', { class: 'field' }, el('span', { id: `${id}-label` }, label), control, hint ? el('small', { id: `${id}-hint` }, hint) : null);
}

export function Table({ headers, rows, label }) {
    if (!rows.length) return el('p', null, 'No records to display.');
    return el('div', { class: 'table-scroll', role: 'region', 'aria-label': label, tabindex: 0 },
        el('table', { class: headers.length <= 3 ? 'compact' : undefined },
            el('thead', null, el('tr', null, headers.map(h => el('th', { scope: 'col' }, h)))),
            el('tbody', null, rows.map(row => el('tr', null, row.map((cell, j) => el(j === 0 ? 'th' : 'td', j === 0 ? { scope: 'row' } : null, cell)))))));
}

/** A modal <dialog>. Returns {node, close, body}. Restores focus to where it was. */
export function Modal({ title, onClose, children }) {
    const previous = document.activeElement;
    const titleId = `dialog-title-${++fieldCounter}`;
    const requestClose = () => { (onClose || close)(); };
    const dialog = el('dialog', { 'aria-labelledby': titleId, onCancel: e => { e.preventDefault(); requestClose(); } },
        el('div', { class: 'dialog-header' }, el('h2', { id: titleId }, title), el('button', { class: 'secondary', type: 'button', 'aria-label': 'Close dialog', onClick: requestClose }, '×')));
    const body = document.createDocumentFragment();
    appendChildren(body, Array.isArray(children) ? children : [children]);
    dialog.append(body);
    // Inside the page's own stack, where the print stylesheet expects report cards and receipts.
    const host = document.querySelector('.workspace .stack') || document.querySelector('.workspace') || document.body;
    host.append(dialog);
    dialog.showModal();
    function close() {
        if (dialog.open) dialog.close();
        dialog.remove();
        previous?.focus?.();
    }
    return { node: dialog, close };
}

/** A yes/no question in the site's own dialog. Resolves true only if the person confirms. */
export function confirmAction({ title, message, confirmText = 'Confirm', cancelText = 'Cancel' }) {
    return new Promise(resolve => {
        const finish = answer => { modal.close(); resolve(answer); };
        const modal = Modal({ title, onClose: () => finish(false), children: [
            el('p', null, message),
            el('div', { class: 'actions' },
                el('button', { type: 'button', onClick: () => finish(true) }, confirmText),
                el('button', { type: 'button', class: 'secondary', onClick: () => finish(false) }, cancelText)),
        ] });
    });
}

/**
 * useResource: fetch a JSON resource, keep its loading/error/data, and notify on change.
 * resource.reload() fetches again; a newer request aborts an older one.
 */
export function createResource(path, onChange) {
    const resource = { data: null, error: '', loading: true, path, reload, setPath, cancel };
    let controller = null;
    function setPath(next) { resource.path = next; return reload(); }
    function cancel() { controller?.abort(); }
    async function reload() {
        controller?.abort();
        const current = new AbortController();
        controller = current;
        resource.loading = true;
        resource.error = '';
        resource.data = null;
        onChange?.(resource);
        try {
            const data = await request(resource.path, 'GET', undefined, current.signal);
            if (controller !== current) return;
            resource.data = data;
        } catch (error) {
            if (error.name === 'AbortError' || controller !== current) return;
            resource.error = error.message;
        }
        resource.loading = false;
        onChange?.(resource);
    }
    // Deferred so the caller's `const resource = createResource(...)` is assigned before
    // onChange can run, whichever order the page declares things in.
    queueMicrotask(reload);
    return resource;
}

/** The loading / error+retry line every data view shows above its data. */
export function ResourceState(resource) {
    if (resource.loading) return el('p', { role: 'status' }, 'Loading…');
    if (resource.error) return ErrorNotice([resource.error, el('p', null, el('button', { class: 'secondary', type: 'button', onClick: () => resource.reload() }, 'Try again'))]);
    if (resource.data === null) return el('p', null, 'No records to display.');
    return null;
}

/** Human-readable date for display ("7 Dec 2026"); pass true for date + time.
 *  Empty/invalid input renders an em dash instead of "Invalid Date", and the
 *  raw ISO value is never shown to a user. Keep ISO in datetime attributes and
 *  form values -- this is display only. */
export function humanDate(value, withTime = false) {
    if (!value) return '\u2014';
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return '\u2014';
    return date.toLocaleDateString('en-NG', withTime
        ? { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' }
        : { day: 'numeric', month: 'short', year: 'numeric' });
}

export function money(value) {
    return value === undefined || value === null ? 'Unavailable' : new Intl.NumberFormat('en-NG', { style: 'currency', currency: 'NGN' }).format(value);
}

export { region, asset };
