/** Office-only linking, launched from a specific student row. Existing guarded APIs remain authoritative. */
import { el, show } from '../core/dom.js';
import { request } from '../core/api.js';
import { Field, ErrorNotice, Notice, Modal } from '../core/ui.js';

export function matchingParents(parents, search) {
    const needle = search.trim().toLocaleLowerCase();
    const phoneDigits = value => {
        const digits = String(value || '').replace(/\D/g, '');
        return digits.startsWith('0') ? '234' + digits.slice(1) : digits;
    };
    const phoneQuery = /^[+\d()\s-]+$/.test(needle) ? phoneDigits(needle) : '';
    return parents.filter(p => p.status === 'active' && (
        `${p.full_name || ''} ${p.phone_number || ''} ${p.email || ''}`.toLocaleLowerCase().includes(needle)
        || phoneQuery && phoneDigits(p.phone_number).includes(phoneQuery)
    ));
}

export function openStudentParentLink(student, role, onLinked) {
    if (!['admin', 'staff'].includes(role)) return;
    let parents = [], selected = null, children = null, busy = false, closed = false, loading = true, sequence = 0;
    let loadController, childController;
    const errors = el('div'), parentList = el('div'), relationship = el('div'), confirmation = el('div');
    const search = el('input', { type: 'search', placeholder: 'Search parent name, phone or email', autocomplete: 'off', disabled: true, onInput: paintParents });
    const checked = el('input', { type: 'checkbox', required: true, onChange: sync });
    const save = el('button', { type: 'submit', disabled: true }, 'Confirm & link parent');
    const cancel = el('button', { type: 'button', class: 'secondary', onClick: close }, 'Cancel');
    const fieldset = el('fieldset', { class: 'student-link-fields' },
        Field('Find an existing parent', search), parentList, relationship, confirmation, el('div', { class: 'actions' }, save, cancel));
    const form = el('form', { onSubmit: submit }, fieldset);
    const modal = Modal({ title: 'Link parent to student', onClose: close, children: [
        el('div', { class: 'student-link-context' }, el('p', { class: 'eyebrow' }, 'SELECTED STUDENT'), el('strong', null, student.full_name), el('p', null, `${student.reg_number || 'No admission number'} · ${student.class || 'Unassigned class'}`)),
        el('p', null, 'Choose the parent’s existing account. Confirm their identity and relationship before granting access to this student’s records. No account or link is created automatically.'), errors, form,
    ] });
    modal.node.classList.add('student-link-dialog');
    function close() { if (busy) return; closed = true; ++sequence; loadController?.abort(); childController?.abort(); modal.close(); }
    function existing() { return children?.find(c => c.id === student.id); }
    function sync() {
        const link = existing();
        save.disabled = busy || loading || !selected || children === null || !checked.checked || link?.verification_status === 'verified';
        search.disabled = busy || loading;
        fieldset.disabled = busy;
        save.textContent = busy ? 'Saving verified link…' : link && link.verification_status !== 'verified' ? 'Confirm & verify relationship' : 'Confirm & link parent';
    }
    function paintParents() {
        if (loading) { show(parentList, el('p', { role: 'status' }, 'Loading registered parents…')); return; }
        const matches = matchingParents(parents, search.value), visible = matches.slice(0, 40);
        show(parentList, el('p', { class: 'student-link-count', 'aria-live': 'polite' }, `${matches.length} matching active parent account${matches.length === 1 ? '' : 's'}${matches.length > 40 ? ' · showing the first 40; refine your search' : ''}`),
            visible.length ? el('div', { class: 'student-link-options', role: 'group', 'aria-label': 'Parent accounts' }, visible.map(p => {
                const radio = el('input', { type: 'radio', name: 'parent_account', value: p.id, checked: selected?.id === p.id, disabled: busy, onChange: () => choose(p) });
                return el('label', { class: `student-link-option${selected?.id === p.id ? ' is-selected' : ''}` }, radio,
                    el('span', null, el('strong', null, p.full_name), el('small', null, `${p.phone_number || 'No phone'} · ${p.email || 'No email'}`)));
            })) : el('p', { class: 'student-directory-empty' }, parents.some(p => p.status === 'active') ? 'No matching parent. Try their phone number or email.' : 'No active parent accounts yet. Ask the parent to register, or review an existing inactive account in the Parents directory.'));
    }
    async function loadParents() {
        loadController?.abort(); const controller = new AbortController(); loadController = controller;
        loading = true; sync(); paintParents(); show(errors);
        try {
            const data = await request('/parent/all', 'GET', undefined, controller.signal);
            if (closed || loadController !== controller) return;
            if (!Array.isArray(data)) throw new Error('The parent directory returned an unexpected response.');
            parents = data; loading = false; paintParents(); sync(); search.focus();
        } catch (error) {
            if (error.name === 'AbortError' || closed || loadController !== controller) return;
            loading = false; show(parentList); show(errors, ErrorNotice([error.message, el('button', { type: 'button', class: 'secondary', onClick: loadParents }, 'Retry parent list')])); sync();
        }
    }
    async function choose(parent) {
        if (busy || closed) return;
        const turn = ++sequence; childController?.abort(); const controller = new AbortController(); childController = controller;
        selected = parent; children = null; checked.checked = false;
        show(errors); paintParents(); show(confirmation); sync();
        show(relationship, el('p', { role: 'status' }, 'Checking existing links for this parent…'));
        try {
            const data = await request(`/parent/${parent.id}/children`, 'GET', undefined, controller.signal);
            if (closed || turn !== sequence) return;
            if (data !== null && !Array.isArray(data)) throw new Error('Could not verify the parent’s current child links.');
            // The existing API encodes a parent with no child links as JSON null.
            children = data || []; const link = existing();
            show(relationship, el('div', { class: 'student-link-selection' }, el('strong', null, `Parent: ${parent.full_name}`),
                el('p', null, `${parent.phone_number || 'No phone'} · ${parent.email || 'No email'}`),
                el('p', null, link?.verification_status === 'verified' ? 'Already linked and verified. No new link is needed.' : link ? 'This relationship exists but is not yet verified. Confirmation will verify it and grant access.' : `This will link ${student.full_name} to this parent. Existing family links will not be removed.`)));
            if (link?.verification_status !== 'verified') show(confirmation, el('label', { class: 'check student-link-check' }, checked, 'I have checked this parent’s identity and verified their relationship to this student. I understand this grants access to the student’s records.'));
            sync();
        } catch (error) {
            if (error.name === 'AbortError' || closed || turn !== sequence) return;
            show(relationship, ErrorNotice([error.message, el('button', { type: 'button', class: 'secondary', onClick: () => choose(parent) }, 'Retry relationship check')])); sync();
        }
    }
    async function submit(event) {
        event.preventDefault();
        if (save.disabled || !form.reportValidity()) return;
        const parent = selected, link = existing(); busy = true; sync(); show(errors);
        try {
            const result = await request(link ? '/parent/verify-link' : '/parent/link-child', 'POST', { parent_id: parent.id, student_id: student.id });
            // Keep the successful grant visible in this modal; do not silently close
            // it or permit another click to issue a duplicate grant.
            children = [...(children || []).filter(c => c.id !== student.id), { id: student.id, verification_status: 'verified' }];
            show(errors, Notice(`${parent.full_name} is now linked and verified for ${student.full_name}.`));
            show(relationship, el('div', { class: 'student-link-selection' }, el('strong', null, 'Relationship verified'), el('p', null, result.message || 'The parent can now access this student’s records, subject to existing access and fee rules.')));
            show(confirmation); cancel.textContent = 'Done'; onLinked?.(parent);
        } catch (error) {
            show(errors, ErrorNotice([error.message, ' No new link has been confirmed by this screen. Check the relationship again before retrying.']));
            // A conflict or lost response may mean the first request succeeded.
            // Require a fresh relationship check instead of blindly resubmitting.
            children = null; checked.checked = false;
            show(relationship, el('button', { type: 'button', class: 'secondary', onClick: () => choose(parent) }, 'Recheck relationship'));
            show(confirmation);
        } finally { busy = false; sync(); }
    }
    loadParents();
}
