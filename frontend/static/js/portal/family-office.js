import { el, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { Field, ErrorNotice, Notice, Table, Modal } from '../core/ui.js';

const csvCell = value => '"' + String(value).replaceAll('"', '""') + '"';

export function openStudentRecordImport(onSaved) {
    let busy = false, csv = '', previewCSV = '';
    const slot = place(), preview = place();
    const file = el('input', { type: 'file', accept: '.csv,text/csv' });
    const name = el('input', { required: true, maxlength: 150 });
    const number = el('input', { required: true, maxlength: 50 });
    const cls = el('select', { required: true }, el('option', { value: '' }, 'Select class'));
    const session = el('select', { required: true }, el('option', { value: '' }, 'Select session'));
    const save = el('button', { type: 'button', disabled: true, onClick: async () => {
        if (busy || !previewCSV) return;
        busy = true; save.disabled = true;
        try {
            const result = await request('/student/import', 'POST', { csv: previewCSV, confirm: true });
            onSaved(); show(slot, Notice(result.message)); show(preview); previewCSV = '';
        } catch (error) { show(slot, ErrorNotice(error.message)); }
        finally { busy = false; save.disabled = !previewCSV; }
    } }, 'Confirm import');
    async function review(text) {
        if (busy) return;
        busy = true; save.disabled = true; previewCSV = ''; show(preview); show(slot);
        try {
            const result = await request('/student/import', 'POST', { csv: text, confirm: false });
            previewCSV = text;
            show(preview, Notice(`${result.count} record(s) ready. No accounts or parent links will be created.`), Table({ label: 'Student import preview', headers: ['Name', 'Admission number', 'Class', 'Session'], rows: result.preview.map(r => [r.full_name, r.reg_number, r.class, r.session]) }));
        } catch (error) { show(slot, ErrorNotice(error.message)); }
        finally { busy = false; save.disabled = !previewCSV; }
    }
    const manual = el('form', { onSubmit: event => {
        event.preventDefault();
        void review('full_name,reg_number,class,session\n' + [name.value, number.value, cls.value, session.value].map(csvCell).join(','));
    } }, Field('Full name', name), Field('Admission number', number), Field('Class', cls), Field('Academic session', session), el('button', { type: 'submit' }, 'Preview student record'));
    const upload = el('button', { type: 'button', onClick: async () => {
        if (!file.files[0]) { show(slot, ErrorNotice('Choose a CSV first.')); return; }
        if (file.files[0].size > 900000) { show(slot, ErrorNotice('Use a CSV under 900 KB, with at most 500 rows.')); return; }
        csv = await file.files[0].text(); void review(csv);
    } }, 'Preview CSV');
    const modal = Modal({ title: 'Add / import student records', onClose: () => { if (!busy) modal.close(); }, children: [
        el('p', null, 'Students are school records, not login accounts. After importing, use Link parent in the student register to link an existing parent account.'),
        el('h3', null, 'Add one student'), manual,
        el('h3', null, 'Or import a class CSV'),
        el('p', null, 'Required header: full_name,reg_number,class,session. Optional: gender (male/female). Do not add passport, image, document or file-link columns; student uploads are disabled. Classes and sessions must already exist. Duplicate admission numbers are rejected; the whole import succeeds or none of it is saved.'),
        Field('CSV file', file), upload, slot, preview, save,
    ] });
    Promise.all([request('/classes'), request('/academic/sessions')]).then(([classes, sessions]) => {
        for (const c of classes) cls.append(el('option', { value: c.name }, c.name));
        for (const s of sessions) session.append(el('option', { value: s.name }, s.name));
    }).catch(error => show(slot, ErrorNotice(error.message)));
}

export function openParentIdentityAction(parent, reset, onSaved) {
    let busy = false;
    const slot = place();
    const confirmed = el('input', { type: 'checkbox', required: true });
    const note = el('textarea', { required: true, minlength: 10, maxlength: 500, rows: 3 });
    const button = el('button', { type: 'submit' }, reset ? 'Issue private reset link' : 'Verify parent account');
    const form = el('form', { onSubmit: async event => {
        event.preventDefault(); if (busy) return;
        busy = true; button.disabled = true; show(slot);
        try {
            const result = await request(reset ? '/parent/office-reset' : '/parent/verify-account', 'POST', { parent_id: parent.id, identity_confirmed: confirmed.checked, note: note.value });
            show(slot, Notice(result.message), result.reset_url ? el('p', null, el('a', { href: result.reset_url, target: '_blank', rel: 'noreferrer noopener' }, 'Private single-use reset link (15 minutes)')) : null);
            onSaved(); form.hidden = true;
        } catch (error) { show(slot, ErrorNotice(error.message)); }
        finally { busy = false; button.disabled = false; }
    } }, el('label', { class: 'check' }, confirmed, 'I checked this parent’s identity using the school’s verification process.'), Field('Verification note (do not include passwords or document numbers)', note), button);
    const modal = Modal({ title: `${reset ? 'Account recovery' : 'Verify account'} · ${parent.full_name}`, onClose: () => { if (!busy) modal.close(); }, children: [
        el('p', null, `${parent.phone_number || ''} · ${parent.email || 'No email'}`),
        el('p', null, reset ? 'Deliver the link privately to the verified parent. They choose the new password. Do not retain or publicly share the link.' : 'This activates the parent account only. Child relationships must be checked and linked separately.'), slot, form,
    ] });
}
