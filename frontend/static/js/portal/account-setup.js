/** First-login setup: the student's required dialog, and a simple one for other accounts. */
import { el, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Field, Modal, Notice } from '../core/ui.js';
import { actionButton, createActionButton } from '../components/action-button.js';
import { createFileUpload } from '../components/file-upload.js';
import { AvatarForm, PasswordForm, setPortalAvatar } from './account-forms.js';

function passwordInput(name, autocomplete, placeholder, minlength) {
    const input = el('input', { name, type: 'password', required: true, autocomplete, placeholder, minlength });
    const toggle = el('button', { type: 'button', class: 'password-toggle-btn', 'aria-label': 'Show password', onClick: () => {
        const showing = input.type === 'password';
        input.type = showing ? 'text' : 'password';
        toggle.textContent = showing ? 'Hide' : 'Show';
        toggle.setAttribute('aria-label', showing ? 'Hide password' : 'Show password');
    } }, 'Show');
    return { input, wrapper: el('div', { class: 'password-input-wrapper' }, input, toggle) };
}

const savedBanner = (title, text) => el('div', { class: 'photo-saved-banner' }, el('span', { class: 'check-icon', 'aria-hidden': 'true' }, '✓'), el('div', null, el('strong', null, title), el('p', null, text)));

/** The student setup dialog. It cannot be dismissed; the only way out is finishing or logging out. */
export function openStudentSetup(page, { logout }) {
    const needsPhotoAtStart = !!page.NeedsPhoto, needsPasswordAtStart = !!page.NeedsPassword;
    const scenario = page.SetupScenario || (!needsPhotoAtStart ? 'A' : 'B');
    const isScenarioA = scenario === 'A' || !needsPhotoAtStart;
    let photoSaved = !needsPhotoAtStart, passwordSaved = !needsPasswordAtStart, busy = false, complete = false;

    const slot = place();
    const current = passwordInput('current_password', 'current-password', 'Enter temporary password received via email');
    const next = passwordInput('new_password', 'new-password', 'Enter your new secure password', 8);
    const confirm = passwordInput('confirm_password', 'new-password', 'Re-enter your new password', 8);
    const passwordFields = el('fieldset', { style: { border: '0', padding: '0', margin: '0' } },
        el('div', { class: 'setup-password-field' }, Field('Current / Temporary Password *', current.wrapper)),
        el('div', { class: 'setup-password-field' }, Field('New Password *', next.wrapper, 'Must be at least 8 characters and different from temporary password.')),
        el('div', { class: 'setup-password-field' }, Field('Confirm New Password *', confirm.wrapper)));
    const passwordHost = el('div', { style: { display: 'contents' } }, passwordSaved ? savedBanner('Password Successfully Updated', 'Your new credentials are saved.') : passwordFields);

    const setError = message => show(slot, message ? ErrorNotice(message) : null);
    const photo = !isScenarioA ? createFileUpload({
        id: 'student-setup-avatar', name: 'avatar', heading: 'Upload Student Passport Photograph *', subtext: 'JPG, JPEG or PNG — Maximum 5 MB', dropText: 'Drag & Drop Your Passport Photograph Here',
        accept: 'image/jpeg,image/png,image/gif', maxSizeBytes: 5 * 1024 * 1024, replaceText: 'Replace Photograph', removeText: 'Remove Photograph', onChange: () => {}, onError: setError,
    }) : null;
    const reason = el('textarea', { id: 'student-uniform-exception-reason', name: 'uniform_exception_reason', class: 'exception-textarea', required: true, rows: 3, placeholder: 'Explain why the student cannot currently provide a photograph wearing the official Richsteve Academy school uniform.' });
    const reasonBox = el('div', { class: 'exception-reason-box', style: { marginTop: '10px' }, hidden: true },
        el('label', { for: 'student-uniform-exception-reason' }, 'Reason for Uniform Exception *'), reason,
        el('div', { class: 'exception-pending-badge' }, el('span', { 'aria-hidden': 'true' }, 'ℹ'), ' Exception Requested — Pending Administrative Review'));
    const uniform = el('input', { type: 'checkbox', name: 'uniform_exception', onChange: () => { reasonBox.hidden = !uniform.checked; if (!uniform.checked) reason.value = ''; } });
    const photoHost = el('div', { style: { display: 'contents' } }, !isScenarioA ? (photoSaved ? savedBanner('Passport Photograph Saved', 'Your photograph has been successfully attached to your student profile.') : [
        el('div', { class: 'passport-requirements-box' },
            el('h4', null, 'Passport Photograph Requirements'),
            el('ul', { class: 'requirements-checklist' }, ['Plain white background', 'Official Richsteve Academy school uniform', 'Clear, front-facing photograph', "Student's face clearly visible", 'Recent photograph', 'Good lighting', 'Only the student appears'].map(text => el('li', null, el('span', { class: 'check-icon', 'aria-hidden': 'true' }, '✓'), ` ${text}`)))),
        photo.node,
        el('div', { class: 'uniform-exception-container' }, el('label', { class: 'uniform-exception-checkbox' }, uniform, el('span', null, 'Student does not yet have the school uniform (exception requested).')), reasonBox),
    ]) : null);

    const submitNode = createActionButton({ className: 'wide setup-submit-btn', text: isScenarioA ? 'Change Password' : 'Complete Setup' });
    const button = actionButton(submitNode, { loadingText: isScenarioA ? 'Updating Password...' : 'Completing Setup...', successText: isScenarioA ? 'Password Updated!' : 'Setup Complete!' });
    const logoutButton = el('button', { type: 'button', class: 'secondary modal-logout-btn', onClick: () => { logoutButton.textContent = 'Signing out…'; logoutButton.disabled = true; logout(); } }, 'Log out');
    const dialog = el('dialog', { class: 'student-first-login-modal', 'aria-labelledby': 'first-login-title', 'aria-describedby': 'first-login-subtitle', onCancel: event => event.preventDefault() });

    function fail(message) {
        setError(message);
        button.shake();
        dialog.classList.remove('shake-animation');
        void dialog.offsetWidth;
        dialog.classList.add('shake-animation');
    }
    function validate() {
        if (!photoSaved && needsPhotoAtStart && !isScenarioA) {
            if (uniform.checked && !reason.value.trim()) return 'Please explain why the student does not yet have the school uniform (reason for uniform exception is required).';
            if (!photo.file && !uniform.checked) return 'Student passport photograph is compulsory. Please select a valid passport photo, or tick the uniform exception box and give your reason.';
        }
        if (!passwordSaved) {
            if (!current.input.value) return 'Please enter your current temporary password.';
            if (!next.input.value) return 'Please enter your new password.';
            if (next.input.value.length < 8) return 'New password must be at least 8 characters.';
            if (next.input.value !== confirm.input.value) return 'New password and confirmation do not match.';
            if (next.input.value === current.input.value) return 'New password must be different from your current temporary password.';
        }
        return '';
    }
    function setBusy(next_) {
        busy = next_;
        button.setBusy(next_);
        passwordFields.disabled = next_;
        logoutButton.disabled = next_;
    }
    const form = el('form', { novalidate: true, onSubmit: async event => {
        event.preventDefault();
        if (busy || complete) return;
        setError('');
        const problem = validate();
        if (problem) { fail(problem); return; }
        setBusy(true);
        if (!photoSaved && needsPhotoAtStart && !isScenarioA && (photo.file || uniform.checked)) {
            const body = new FormData();
            if (photo.file) body.append('avatar', photo.file);
            if (uniform.checked) {
                body.append('uniform_exception', 'true');
                body.append('passport_confirmation_type', 'uniform_exception');
                body.append('uniform_exception_reason', reason.value);
            } else body.append('passport_confirmation_type', 'compliant');
            try {
                const result = await request('/student/avatar', 'POST', body);
                photoSaved = true;
                if (result.avatar_path) setPortalAvatar(result.avatar_path);
                show(photoHost, savedBanner(uniform.checked && !photo.file ? 'Uniform Exception Recorded' : 'Passport Photograph Saved', uniform.checked && !photo.file ? 'Your reason has been recorded and sent for administrative review. You can complete your setup now.' : 'Your photograph has been successfully attached to your student profile.'));
            } catch (error) {
                setBusy(false);
                fail(`Passport photograph upload failed: ${error.message}`);
                return;
            }
        }
        if (!passwordSaved) {
            try {
                await request('/change-password', 'PUT', { old_password: current.input.value, new_password: next.input.value });
                passwordSaved = true;
                show(passwordHost, savedBanner('Password Successfully Updated', 'Your new credentials are saved.'));
            } catch (error) {
                const message = error.message || 'Failed to update password';
                setBusy(false);
                fail(photoSaved && !isScenarioA ? `Password update failed: ${message}. Your uploaded photograph has been preserved.` : message);
                return;
            }
        }
        complete = true;
        busy = false;
        button.setSuccess();
        show(slot, Notice('Your account setup is complete.'));
        setTimeout(() => dialog.close(), 1000);
    } },
        !isScenarioA ? el('div', { class: 'setup-section passport-setup-section' }, el('h3', { class: 'setup-section-heading' }, 'SECTION 1: STUDENT PASSPORT PHOTOGRAPH'), photoHost) : null,
        el('div', { class: 'setup-section password-setup-section' }, el('h3', { class: 'setup-section-heading' }, isScenarioA ? 'CHANGE PASSWORD' : 'SECTION 2: CHANGE PASSWORD'), passwordHost),
        el('div', { class: 'student-modal-actions' }, submitNode, el('div', { class: 'student-modal-secondary-actions' }, logoutButton)));

    dialog.append(el('div', { class: 'student-modal-inner' },
        el('div', { class: 'student-modal-header' },
            el('span', { class: 'badge', style: { marginBottom: '8px' } }, 'First-Time Account Setup'),
            el('h2', { id: 'first-login-title' }, isScenarioA ? 'Welcome to Richsteve Academy' : 'Complete Your Student Account Setup'),
            el('p', { id: 'first-login-subtitle', class: 'student-modal-subtitle' }, isScenarioA ? 'Secure your student account by creating a new password.' : 'Upload your passport photograph and create a secure password to continue.')),
        slot, form));
    document.querySelector('.portal').append(dialog);
    dialog.showModal();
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
