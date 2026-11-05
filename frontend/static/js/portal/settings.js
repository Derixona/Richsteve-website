import { el, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Field, Notice } from '../core/ui.js';
import { AppearanceSettings, AvatarForm, PasswordForm } from './account-forms.js';

function StudentProfile(student) {
    const slot = place();
    const button = el('button', { type: 'submit' }, 'Save Profile');
    const fieldset = el('fieldset', null, el('legend', { class: 'sr-only' }, 'Edit profile'),
        Field('Full name *', el('input', { name: 'full_name', value: student.full_name, required: true })),
        Field('Phone number', el('input', { type: 'tel', name: 'phone_number', value: student.phone_number })),
        button);
    let busy = false;
    const form = el('form', { onSubmit: async event => {
        event.preventDefault();
        if (busy) return;
        const data = new FormData(form);
        busy = true;
        fieldset.disabled = true;
        button.textContent = 'Saving…';
        show(slot);
        try {
            const result = await request(`/student/${student.id}`, 'PUT', { full_name: data.get('full_name'), phone_number: data.get('phone_number') });
            show(slot, Notice(result.message || 'Profile updated.'));
        } catch (error) {
            show(slot, ErrorNotice(error.message));
        } finally {
            busy = false;
            fieldset.disabled = false;
            button.textContent = 'Save Profile';
        }
    } }, fieldset);
    return el('section', { class: 'card' }, el('h2', null, 'Profile information'), el('p', null, `${student.reg_number} · ${student.class} · ${student.email}`), slot, form);
}

export function mount(container, page) {
    if (page.OfficeSettingsAvailable === false) {
        show(container, Notice('Self-service account settings are not available for this staff account. Contact the school administrator for help with your profile or password.'));
        return;
    }
    show(container, el('div', { class: 'stack' },
        page.Student ? StudentProfile(page.Student) : null,
        el('section', { class: 'card' }, el('h2', null, 'Appearance'), AppearanceSettings()),
        el('section', { class: 'card' }, AvatarForm(page)),
        el('section', { class: 'card' }, PasswordForm(page))));
}
