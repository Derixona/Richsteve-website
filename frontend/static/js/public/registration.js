/** Retired student application entry point and historical validation helpers. */
import { $, el } from '../core/dom.js';
import { Notice } from '../core/ui.js';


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

/** Legacy student applications are not an upload or registration entry point.
 * The active /apply and /register pages use parent-registration.js instead.
 * Keep the pure legacy validators above for historical regression fixtures only.
 */
export function init() {
    const form = $('#registration-form');
    if (!form) return;
    const message = el('section', { class: 'card' },
        Notice('Student self-registration, passport and document uploads are disabled. Contact the school office to enrol a child. No student photograph or file upload is required.'),
        el('a', { href: '/register', class: 'button' }, 'Register a parent account'));
    form.replaceWith(message);
}
