import { $, el, show } from '../core/dom.js';
import { submit } from '../core/api.js';
import { ErrorNotice, Notice } from '../core/ui.js';

export function init() {
    const form = $('#feedback-form');
    if (!form) return;
    const card = form.closest('.card');
    const fieldset = $('fieldset', form);
    const button = $('button[type="submit"]', form);
    const errorSlot = $('[data-form-error]', form);
    const message = form.elements.message;
    const counter = message.closest('.field').querySelector('small');
    const countText = () => { counter.textContent = `5–4000 characters · ${message.value.length} / 4000`; };
    message.addEventListener('input', countText);
    let busy = false;
    form.addEventListener('submit', async event => {
        event.preventDefault();
        if (busy) return;
        const data = Object.fromEntries(new FormData(form));
        busy = true;
        form.setAttribute('aria-busy', 'true');
        fieldset.disabled = true;
        button.textContent = 'Submitting…';
        show(errorSlot);
        form.querySelector('.notice.error')?.remove();
        try {
            const result = await submit('/feedback', data);
            show(card, Notice([el('h2', null, 'Thank you'), result.message || 'Thank you for your feedback.']));
        } catch (error) {
            show(errorSlot, ErrorNotice(error.message));
            fieldset.disabled = false;
            button.textContent = 'Give Feedback';
            button.disabled = false;
            button.removeAttribute('disabled');
            form.setAttribute('aria-busy', 'false');
        } finally {
            busy = false;
        }
    });
    if (button) {
        button.disabled = false;
        button.removeAttribute('disabled');
    }
}
