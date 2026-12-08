import { submit } from '../core/api.js';
import { $, el, show } from '../core/dom.js';
import { ErrorNotice, Notice } from '../core/ui.js';

export function passwordRules(value) {
    return {
        length: [...value].length >= 8 && new TextEncoder().encode(value).length <= 72,
        upper: /\p{Lu}/u.test(value), lower: /\p{Ll}/u.test(value),
        number: /\p{Nd}/u.test(value), special: /[\p{P}\p{S}]/u.test(value),
    };
}

export function init() {
    const form = $('#parent-signup');
    if (!form) return;
    const password = form.elements.password, confirm = form.elements.confirm_password;
    const button = $('button[type="submit"]', form), fieldset = $('fieldset', form);
    const slot = $('[data-form-error]');
    let busy = false;
    function paint() {
        const rules = passwordRules(password.value);
        for (const [name, passed] of Object.entries(rules)) {
            const item = $(`[data-rule="${name}"]`, form);
            if (!item.dataset.label) item.dataset.label = item.textContent.slice(2);
            item.textContent = `${passed ? '✓' : '○'} ${item.dataset.label}`;
            item.classList.toggle('is-met', passed);
        }
        const matches = !!confirm.value && password.value === confirm.value;
        $('[data-password-match]', form).textContent = !confirm.value ? 'Enter your password again to confirm.' : matches ? '✓ Passwords match' : 'Passwords do not match';
        confirm.setCustomValidity(confirm.value && !matches ? 'Passwords do not match' : '');
        button.disabled = busy || !matches || !Object.values(rules).every(Boolean);
    }
    form.addEventListener('input', paint);
    form.addEventListener('submit', async event => {
        event.preventDefault();
        if (busy || button.disabled || !form.reportValidity()) return;
        const payload = Object.fromEntries(new FormData(form));
        busy = true; fieldset.disabled = true; show(slot);
        try {
            const result = await submit('/register', payload);
            show(slot, Notice(result.message), el('p', null, el('a', { href: '/login' }, 'Go to sign in →')));
            form.reset(); form.hidden = true;
        } catch (error) { show(slot, ErrorNotice(error.message)); }
        finally { busy = false; fieldset.disabled = false; paint(); }
    });
    paint();
}
