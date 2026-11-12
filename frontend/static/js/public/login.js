import { $, show } from '../core/dom.js';
import { submit, portalDestination, safeReturnPath } from '../core/api.js';
import { ErrorNotice } from '../core/ui.js';
import { actionButton } from '../components/action-button.js';
import { initTypewriter } from '../components/typewriter.js';

const EYE = '<path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"></path><circle cx="12" cy="12" r="3"></circle>';
const EYE_OFF = '<path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24"></path><line x1="1" y1="1" x2="23" y2="23"></line>';

export function init() {
    initTypewriter($('.typewriter-heading'));
    const form = $('#login-form');
    if (!form) return;
    const submitBtn = $('.liquid-gold-btn', form);
    const fieldset = $('fieldset', form);
    const errorSlot = $('[data-form-error]', form);
    const button = actionButton(submitBtn, { loadingText: 'Signing In...', successText: 'Login Successful' });
    const password = $('#password', form);
    const toggle = $('.auth-toggle-btn', form);
    toggle.addEventListener('click', () => {
        const visible = password.type === 'password';
        password.type = visible ? 'text' : 'password';
        toggle.setAttribute('aria-pressed', String(visible));
        toggle.setAttribute('aria-label', visible ? 'Hide password' : 'Show password');
        // Constant markup from this file, never data.
        toggle.querySelector('svg').innerHTML = visible ? EYE_OFF : EYE;
    });
    let busy = false, succeeded = false;
    form.addEventListener('submit', async event => {
        event.preventDefault();
        if (busy || succeeded) return;
        const data = new FormData(form); // before the fieldset disables its inputs
        busy = true;
        form.setAttribute('aria-busy', 'true');
        show(errorSlot);
        button.setBusy(true);
        fieldset.disabled = true;
        try {
            const result = await submit('/login', { email: data.get('identifier'), password: data.get('password') });
            const portal = portalDestination(result.redirect);
            const returnParam = new URLSearchParams(window.location.search).get('return_to');
            const destination = safeReturnPath(returnParam, portal);
            if (!result.token) throw new Error('Sign-in could not be completed. Please try again.');
            succeeded = true;
            button.setSuccess();
            setTimeout(() => window.location.assign(destination), 600);
        } catch (error) {
            busy = false;
            form.setAttribute('aria-busy', 'false');
            fieldset.disabled = false;
            button.setBusy(false);
            if (submitBtn) {
                submitBtn.disabled = false;
                submitBtn.removeAttribute('disabled');
            }
            show(errorSlot, ErrorNotice(error.message));
            button.shake();
        }
    });
    if (submitBtn) {
        submitBtn.disabled = false;
        submitBtn.removeAttribute('disabled');
    }
}
