/** Forgot-password, reset-password and account activation. Each posts one token or address. */
import { $, show } from '../core/dom.js';
import { submit } from '../core/api.js';
import { ErrorNotice, Notice } from '../core/ui.js';

export function initForgot() {
    const form = $('#forgot-form');
    if (!form) return;
    const errorSlot = $('[data-form-error]');
    const fieldset = $('fieldset', form);
    const button = $('button[type="submit"]', form);
    let busy = false;
    form.addEventListener('submit', async event => {
        event.preventDefault();
        if (busy) return;
        const email = new FormData(form).get('email');
        busy = true;
        fieldset.disabled = true;
        button.textContent = 'Sending…';
        show(errorSlot);
        try {
            const result = await submit('/password/forgot', { email });
            form.replaceWith(Notice(result.message));
        } catch (error) {
            show(errorSlot, ErrorNotice(error.message));
            fieldset.disabled = false;
            button.textContent = 'Send reset link';
            button.disabled = false;
            button.removeAttribute('disabled');
        } finally {
            busy = false;
        }
    });
    if (button) {
        button.disabled = false;
        button.removeAttribute('disabled');
    }
}

export function initTokenForm() {
    const card = $('[data-token-form]');
    if (!card) return;
    const endpoint = card.dataset.tokenForm;
    const busyLabel = card.dataset.busyLabel;
    const form = $('form', card);
    const token = new URLSearchParams(window.location.search).get('token') || '';
    if (!token) {
        form.hidden = true;
        const missing = $('[data-missing-token]', card);
        missing.hidden = false;
        $('.notice', missing)?.focus();
        return;
    }
    const errorSlot = $('[data-form-error]', card);
    const fieldset = $('fieldset', form);
    const button = $('button[type="submit"]', form);
    const idleLabel = button.textContent;
    let busy = false;
    form.addEventListener('submit', async event => {
        event.preventDefault();
        if (busy) return;
        const data = new FormData(form);
        const password = String(data.get('new_password') || '');
        if (password !== String(data.get('confirm_password') || '')) {
            show(errorSlot, ErrorNotice('The two passwords do not match.'));
            return;
        }
        busy = true;
        fieldset.disabled = true;
        button.textContent = busyLabel;
        show(errorSlot);
        try {
            const result = await submit(endpoint, { token, new_password: password });
            form.hidden = true;
            const done = $('[data-form-done]', card);
            show($('[data-done-message]', done), Notice(result.message));
            done.hidden = false;
        } catch (error) {
            show(errorSlot, ErrorNotice(error.message));
            fieldset.disabled = false;
            button.textContent = idleLabel;
            button.disabled = false;
            button.removeAttribute('disabled');
        } finally {
            busy = false;
        }
    });
    if (button) {
        button.disabled = false;
        button.removeAttribute('disabled');
    }
}
