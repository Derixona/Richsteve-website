/** Forms shared by Settings and first-login setup: password, photograph and appearance. */
import { el, region, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Field, Notice } from '../core/ui.js';
import { getTheme, onThemeChange, resetToSystem } from '../core/theme.js';

export function PasswordForm(page, { onSaved } = {}) {
    const slot = place();
    const button = el('button', { type: 'submit' }, 'Update Password');
    const fieldset = el('fieldset', null, el('legend', { class: 'sr-only' }, 'Change password'),
        Field('Current password *', el('input', { name: 'current', type: 'password', required: true, autocomplete: 'current-password' })),
        Field('New password *', el('input', { name: 'new', type: 'password', minlength: 8, required: true, autocomplete: 'new-password' }), page.Role === 'parent' ? 'At least 8 characters, uppercase, lowercase, a number and a special character.' : 'At least 8 characters.'),
        Field('Confirm new password *', el('input', { name: 'confirm', type: 'password', minlength: 8, required: true, autocomplete: 'new-password' })),
        button);
    let busy = false;
    const form = el('form', { onSubmit: async event => {
        event.preventDefault();
        if (busy) return;
        const data = new FormData(form);
        show(slot);
        if (data.get('new') !== data.get('confirm')) { show(slot, ErrorNotice('New password and confirmation do not match.')); return; }
        busy = true;
        form.setAttribute('aria-busy', 'true');
        fieldset.disabled = true;
        button.textContent = 'Saving…';
        try {
            const office = page.Role === 'admin' || page.Role === 'staff';
            const result = await request(office ? '/admin/password' : '/change-password', 'PUT', office
                ? { current_password: data.get('current'), new_password: data.get('new'), confirm_password: data.get('confirm') }
                : { old_password: data.get('current'), new_password: data.get('new') });
            show(slot, Notice(result.message || 'Password updated.'));
            form.reset();
            onSaved?.();
        } catch (error) {
            show(slot, ErrorNotice(error.message));
        } finally {
            busy = false;
            form.setAttribute('aria-busy', 'false');
            fieldset.disabled = false;
            button.textContent = 'Update Password';
        }
    } }, el('h2', null, 'Password'), el('p', null, 'Use your current password to authorize this change.'), slot, fieldset);
    return form;
}

/** Updates every avatar on the page, so the sidebar and top bar follow a new photograph. */
export function setPortalAvatar(src) {
    for (const image of document.querySelectorAll('img[data-avatar]')) image.src = src || '/static/assets/img/default-avatar.svg';
}

export function AvatarForm(page, { onSaved } = {}) {
    // Keep the shared settings layout, but never build a student upload form.
    if (page.Role === 'student') return Notice('Student passport and document uploads are disabled. No photograph or file is required.');
    const slot = place();
    const preview = el('img', { class: 'avatar', src: page.ProfileAvatar || '/static/assets/img/default-avatar.svg', alt: 'Profile photograph', 'data-avatar': '' });
    const button = el('button', { type: 'submit' }, 'Upload Avatar');
    const fieldset = el('fieldset', null, el('legend', { class: 'sr-only' }, 'Upload profile photograph'),
        Field('Choose photo', el('input', { name: 'avatar', type: 'file', accept: 'image/jpeg,image/png,image/gif', required: true }), 'JPEG, PNG or GIF · maximum 5 MB.'),
        button);
    let busy = false;
    const form = el('form', { onSubmit: async event => {
        event.preventDefault();
        if (busy) return;
        const data = new FormData(form);
        const file = data.get('avatar');
        if (!file?.size || !['image/jpeg', 'image/png', 'image/gif'].includes(file.type) || file.size > 5 * 1024 * 1024) {
            show(slot, ErrorNotice('Choose a JPEG, PNG or GIF photograph no larger than 5 MB.'));
            return;
        }
        busy = true;
        form.setAttribute('aria-busy', 'true');
        fieldset.disabled = true;
        button.textContent = 'Uploading…';
        show(slot);
        try {
            const role = page.Role === 'staff' ? 'admin' : page.Role;
            const result = await request(`/${role}/avatar`, 'POST', data);
            setPortalAvatar(result.avatar_path);
            onSaved?.(result.avatar_path);
            form.reset();
            show(slot, Notice('Profile photograph saved.'));
        } catch (error) {
            show(slot, ErrorNotice(error.message));
        } finally {
            busy = false;
            form.setAttribute('aria-busy', 'false');
            fieldset.disabled = false;
            button.textContent = 'Upload Avatar';
        }
    } }, el('h2', null, 'Profile photograph'), el('p', null, 'Save independently from your password.'), slot, preview, fieldset);
    return form;
}

export function AppearanceSettings() {
    const view = region(() => {
        const { preference, resolved } = getTheme();
        const system = preference === 'system';
        return [
            el('p', null, el('strong', null, 'Current appearance:'), ' ', resolved === 'dark' ? 'Dark Mode' : 'Light Mode', ' ', system ? '(Following device appearance)' : '(Manual preference)'),
            system
                ? el('p', { class: 'hint-text' }, el('small', null, 'Your theme automatically syncs with your device settings.'))
                : el('button', { type: 'button', class: 'button secondary', onClick: resetToSystem }, 'Use device appearance'),
        ];
    }, 'div', { class: 'appearance-settings-block' });
    onThemeChange(view.update);
    return view.node;
}
