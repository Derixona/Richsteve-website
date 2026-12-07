/** The student application form: live progress, conditional sections and the upload. */
import { $, el, show, asset } from '../core/dom.js';
import { submitWithProgress } from '../core/api.js';
import { ErrorNotice, Notice } from '../core/ui.js';
import { actionButton } from '../components/action-button.js';
import { createFileUpload } from '../components/file-upload.js';

const FIVE_MB = 5 * 1024 * 1024;

export function isValidEmail(address) {
    const parts = address.trim().split('@');
    return parts.length === 2 && parts[1].includes('.') && parts[1].length >= 3;
}

export function isBeforeToday(value) {
    return value.trim().length > 0 && new Date(`${value}T00:00:00`) < new Date(new Date().toDateString());
}

/** Which required items apply and whether each is complete. */
export function requiredChecks(s) {
    const uniform = s.passportType === 'uniform_exception';
    return [
        { label: 'Full name', valid: s.fullName.trim().length > 0, applicable: true },
        { label: 'Email address', valid: isValidEmail(s.email), applicable: true },
        { label: 'Class', valid: s.className.trim().length > 0, applicable: true },
        { label: 'Gender', valid: s.gender === 'male' || s.gender === 'female', applicable: true },
        { label: 'Date of birth', valid: isBeforeToday(s.dateOfBirth), applicable: true },
        { label: 'Previous school', valid: s.previousSchool.trim().length > 0, applicable: s.admissionType === 'transfer' },
        { label: 'Student passport photograph', valid: s.hasPhoto || (uniform && s.uniformReason.trim().length > 0), applicable: true },
        { label: 'Passport requirements confirmation', valid: s.passportType === 'compliant' || (uniform && s.uniformReason.trim().length > 0), applicable: true },
        { label: 'Uniform exception reason', valid: s.uniformReason.trim().length > 0, applicable: uniform },
        { label: 'Previous academic result', valid: s.hasResult || (s.academicException && s.academicReason.trim().length > 0), applicable: true },
        { label: 'Parent/Guardian full name', valid: s.guardianName.trim().length > 0, applicable: true },
        { label: 'Parent/Guardian email address', valid: isValidEmail(s.guardianEmail), applicable: true },
        { label: 'Parent/Guardian phone number', valid: s.guardianPhone.trim().length > 0, applicable: true },
    ].filter(check => check.applicable);
}

/** The first problem with an application, or '' when it may be sent. */
export function firstValidationError(s) {
    if (s.smsConsent && !s.phoneNumber.trim()) return 'Enter a phone number to receive SMS updates.';
    if (s.gender !== 'male' && s.gender !== 'female') return "Please select the student's gender.";
    if (!s.dateOfBirth) return "Please enter the student's date of birth.";
    if (!isBeforeToday(s.dateOfBirth)) return 'Date of birth must be before today.';
    if (s.phoneNumber.trim() && !/^(\+?[0-9\s\-()]{7,20})$/.test(s.phoneNumber.trim())) return 'Please enter a valid student phone number or leave it blank.';
    if (!s.guardianName.trim()) return 'Parent/Guardian full name is required.';
    if (!s.guardianEmail.trim()) return 'Parent/Guardian email address is required.';
    if (!s.guardianEmail.includes('@') || !s.guardianEmail.split('@')[1]?.includes('.')) return 'Please enter a valid parent/guardian email address.';
    if (!s.guardianPhone.trim()) return 'Parent/Guardian phone number is required.';
    if (!s.passportType) return 'Please confirm whether the passport meets the school requirements or requires a school-uniform exception.';
    if (s.passportType === 'uniform_exception' && !s.uniformReason.trim()) return 'Please explain why the student cannot provide a passport photograph in the school uniform.';
    if (!s.hasPhoto && s.passportType !== 'uniform_exception') return 'Student passport photograph is required. If you cannot provide one, choose the school-uniform exception and explain why.';
    if (!s.academicException && !s.hasResult) return 'Previous academic result is required. If unavailable, please request an exception and provide a reason.';
    if (s.academicException && !s.academicReason.trim()) return "Please explain why the student's previous academic result is unavailable.";
    const checks = requiredChecks(s);
    const incomplete = checks.find(check => !check.valid);
    if (incomplete) {
        const percent = Math.round((checks.filter(check => check.valid).length / checks.length) * 100);
        return `Please complete all required fields before submitting. Incomplete: ${incomplete.label} (Progress: ${percent}%)`;
    }
    return '';
}

function brandHeader() {
    return el('header', { class: 'auth-brand-bar' }, el('div', { class: 'auth-brand-container' },
        el('a', { href: '/', class: 'auth-brand-link' },
            el('img', { src: asset('Rcculogo.png'), alt: 'Richsteve Academy Shield', class: 'auth-brand-logo' }),
            el('div', { class: 'auth-brand-text' },
                el('strong', { class: 'auth-brand-name' }, 'RICHSTEVE ACADEMY'),
                el('span', { class: 'auth-brand-divider', 'aria-hidden': 'true' }, '|'),
                el('span', { class: 'auth-brand-levels' }, 'Nursery • Primary • Comprehensive College')))));
}

export function init() {
    const form = $('#registration-form');
    if (!form) return;
    const portal = form.closest('.auth-portal-page');
    const fieldset = $('fieldset', form);
    const errorSlot = $('[data-form-error]', form);
    const statusSlot = $('[data-upload-status]', form);
    const submitBtn = $('.liquid-gold-btn', form);
    const button = actionButton(submitBtn, { loadingText: 'Submitting...', successText: 'Registration Submitted' });
    const field = name => form.elements[name];
    let busy = false, finished = false;

    const showError = message => {
        show(errorSlot, message ? ErrorNotice(message) : null);
        if (message) button.shake();
    };
    const clearError = () => show(errorSlot);

    const photo = createFileUpload({
        id: 'application-photo', name: 'avatar', heading: 'Upload Student Passport Photograph *', subtext: 'JPG, JPEG or PNG — Maximum 5 MB', dropText: 'Drag & Drop Your Photo Here', maxSizeNotice: 'Max. file size 5MB',
        accept: 'image/jpeg,image/png,image/gif', maxSizeBytes: FIVE_MB, replaceText: 'Replace Photo', removeText: 'Remove Photo', onChange: () => update(), onError: message => show(errorSlot, message ? ErrorNotice(message) : null),
    });
    const result = createFileUpload({
        id: 'academic-result-file', name: 'academic_result', heading: 'Upload Previous Academic Result *', subtext: 'PDF, JPG, JPEG or PNG — Maximum 5 MB', dropText: 'Drag & Drop Your Result Here', maxSizeNotice: 'Max. file size 5MB',
        accept: '.pdf,image/jpeg,image/png,image/gif', maxSizeBytes: FIVE_MB, replaceText: 'Replace Document', removeText: 'Remove Document', onChange: () => update(), onError: message => show(errorSlot, message ? ErrorNotice(message) : null),
    });
    $('[data-upload="avatar"]', form).replaceWith(photo.node);
    $('[data-upload="academic_result"]', form).replaceWith(result.node);

    const passportType = () => form.querySelector('input[name="passport_confirmation_type"]:checked')?.value || '';
    const value = name => field(name)?.value || '';
    const readState = () => ({
        fullName: value('full_name'), email: value('email'), phoneNumber: value('phone_number'), className: value('class'),
        admissionType: value('admission_type'), previousSchool: value('previous_school'), gender: value('gender'), dateOfBirth: value('date_of_birth'),
        guardianName: value('guardian_name'), guardianEmail: value('guardian_email'), guardianPhone: value('guardian_phone'), smsConsent: !!field('sms_consent')?.checked,
        passportType: passportType(), uniformReason: value('uniform_exception_reason'), academicException: !!field('academic_exception')?.checked, academicReason: value('academic_exception_reason'),
        hasPhoto: !!photo.file, hasResult: !!result.file,
    });

    function setConditional(box, visible) {
        box.hidden = !visible;
        const control = box.querySelector('input, textarea');
        control.disabled = !visible;
        if (!visible) control.value = '';
    }
    const progressStats = $('.progress-stats'), progressTrack = $('.progress-track'), progressFill = $('.progress-fill'), progressMessage = $('.progress-status-msg'), progressNumber = progressMessage.parentElement.querySelector('strong');
    const previousSchoolBox = $('[data-previous-school]', form), uniformBox = $('[data-uniform-reason]', form), academicBox = $('[data-academic-reason]', form), resultRule = $('[data-result-rule]', form);

    function update() {
        const state = readState();
        setConditional(previousSchoolBox, state.admissionType === 'transfer');
        setConditional(uniformBox, state.passportType === 'uniform_exception');
        setConditional(academicBox, state.academicException);
        for (const radio of form.querySelectorAll('input[name="passport_confirmation_type"]')) radio.closest('.passport-radio-option').classList.toggle('selected', radio.checked);
        field('passport_confirmed').value = state.passportType === 'compliant' ? 'true' : 'false';
        field('uniform_exception').value = state.passportType === 'uniform_exception' ? 'true' : 'false';
        resultRule.textContent = state.className.toUpperCase().startsWith('JSS 1')
            ? 'Primary 6 completion result / certificate is compulsory for admission into JSS 1.'
            : state.admissionType === 'transfer'
                ? "Previous school's last-term academic report card is compulsory for transfer students."
                : 'Most recent academic report card is compulsory for admission into this class. If unavailable, request an exception below.';
        const fresh = readState();
        const checks = requiredChecks(fresh);
        const done = checks.filter(check => check.valid).length;
        const percent = checks.length ? Math.round((done / checks.length) * 100) : 0;
        const complete = percent === 100;
        progressStats.textContent = `${done} of ${checks.length} required fields completed`;
        progressTrack.setAttribute('aria-valuenow', String(percent));
        progressFill.style.width = `${percent}%`;
        progressFill.classList.toggle('complete', complete);
        show(progressMessage, complete ? el('span', { class: 'badge success' }, '✓ All required information has been completed.') : `Progress: ${percent}%`);
        progressNumber.textContent = `${percent}%`;
        progressNumber.classList.toggle('is-complete', complete);
    }
    form.addEventListener('input', update);
    form.addEventListener('change', event => {
        if (event.target.name === 'passport_confirmation_type' || event.target.name === 'academic_exception') clearError();
        update();
    });

    form.addEventListener('submit', async event => {
        event.preventDefault();
        if (busy || finished) return;
        clearError();
        const state = readState();
        const problem = firstValidationError(state);
        if (problem) { showError(problem); return; }
        const body = new FormData(form); // before the fieldset disables its inputs
        if (!body.get('avatar')?.size) body.set('avatar', photo.file);
        if (result.file && !body.get('academic_result')?.size) body.set('academic_result', result.file);
        if (!result.file) body.delete('academic_result');
        body.set('passport_confirmation_type', state.passportType);
        body.set('passport_confirmed', state.passportType === 'compliant' ? 'true' : 'false');
        body.set('uniform_exception', state.passportType === 'uniform_exception' ? 'true' : 'false');
        if (state.passportType === 'uniform_exception') body.set('uniform_exception_reason', state.uniformReason);
        if (state.academicException) {
            body.set('academic_exception', 'true');
            body.set('academic_result_exception_requested', 'true');
            body.set('academic_exception_reason', state.academicReason);
        }
        busy = true;
        form.setAttribute('aria-busy', 'true');
        fieldset.disabled = true;
        button.setBusy(true);
        const bar = el('progress', { max: 100, value: 0, 'aria-label': 'Application upload progress' });
        const label = el('span', null, 'Uploading your application… 0%');
        show(statusSlot, el('div', { role: 'status', 'aria-live': 'polite', class: 'registration-upload-status' }, bar, label));
        try {
            const response = await submitWithProgress('/register', body, percent => {
                bar.value = percent;
                label.textContent = percent < 100 ? `Uploading your application… ${percent}%` : 'Saving your application and documents… please keep this page open.';
            });
            finished = true;
            button.setSuccess();
            show(statusSlot);
            setTimeout(() => {
                show(portal, brandHeader(), el('div', { class: 'registration-portal-wrap' }, el('section', { class: 'registration-portal-card', style: { maxWidth: '640px', margin: '32px auto' } },
                    Notice([
                        el('h2', null, 'Application submitted'),
                        el('p', null, 'Your registration number: ', el('strong', null, response.reg_number)),
                        el('p', null, response.message),
                        el('p', null, 'Keep this reference. Your application awaits office review. Login credentials will be emailed after approval.'),
                        el('p', null, 'Your passport photograph and documents were received with your application.'),
                    ]),
                    el('a', { class: 'button secondary', href: '/login' }, 'Return to login'))));
            }, 600);
        } catch (error) {
            show(statusSlot);
            showError(error.message);
            button.setBusy(false);
            fieldset.disabled = false;
            if (submitBtn) {
                submitBtn.disabled = false;
                submitBtn.removeAttribute('disabled');
            }
            form.setAttribute('aria-busy', 'false');
            update(); // the fieldset re-enabled everything, including hidden conditional fields
        } finally {
            busy = false;
        }
    });
    update();
    if (submitBtn) {
        submitBtn.disabled = false;
        submitBtn.removeAttribute('disabled');
    }
}
