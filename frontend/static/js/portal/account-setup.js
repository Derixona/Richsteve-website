/** Account setup for active roles; student dashboard retained but inactive. */
import { el, show, place } from '../core/dom.js';
import { Modal, Notice } from '../core/ui.js';
import { AvatarForm, PasswordForm } from './account-forms.js';

/** A safe inactive state, not a student onboarding/upload flow.
 * Student dashboard components remain available for future deliberate activation.
 */
export function openStudentSetup(page, { logout }) {
    const modal = Modal({ title: 'Student portal not active', onClose: () => modal.close(), children: [
        Notice('Student accounts are not currently in use. Parents access linked children through the parent portal. Student passport and document uploads are disabled.'),
        el('button', { type: 'button', class: 'secondary', onClick: () => logout() }, 'Log out'),
    ] });
}

function openGeneralSetup(page) {
    const status = place();
    let needsPassword = !!page.NeedsPassword, needsPhoto = !!page.NeedsPhoto;
    const paintDone = () => show(status, !needsPassword && !needsPhoto ? Notice('Your account setup is complete.') : null);
    const modal = Modal({ title: 'Welcome to your school portal', onClose: () => modal.close(), children: [
        el('p', null, 'Complete your account setup. You can return to this on your next visit.'),
        needsPassword ? PasswordForm(page, { onSaved: () => { needsPassword = false; paintDone(); } }) : null,
        needsPhoto ? AvatarForm(page, { onSaved: () => { needsPhoto = false; paintDone(); } }) : null,
        status,
        el('button', { class: 'secondary', type: 'button', onClick: () => modal.close() }, 'Done for now'),
    ] });
    paintDone();
}

export function openAccountSetup(page, actions) {
    if (page.Role === 'student') openStudentSetup(page, actions);
    else openGeneralSetup(page);
}
