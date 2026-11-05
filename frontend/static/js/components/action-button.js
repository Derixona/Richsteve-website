/**
 * The "liquid gold" submit button over its server-rendered markup: ripple, staggered
 * letter exit on press, spinner while busy, check on success, shake on failure.
 */
import { el, svgEl, show } from '../core/dom.js';

export function actionButton(button, { loadingText = 'Processing...', successText = 'Success!' } = {}) {
    const content = button.querySelector('.liquid-gold-content');
    const idle = Array.from(content.childNodes);
    let busy = false, succeeded = false;
    const inactive = () => button.disabled || busy || succeeded;

    function ripple(clientX, clientY) {
        const rect = button.getBoundingClientRect();
        const hasPoint = clientX > 0 && clientY > 0;
        const size = Math.max(rect.width, rect.height) * 2;
        const span = el('span', { class: 'liquid-gold-ripple', style: { left: `${hasPoint ? clientX - rect.left : rect.width / 2}px`, top: `${hasPoint ? clientY - rect.top : rect.height / 2}px`, width: `${size}px`, height: `${size}px` } });
        button.prepend(span);
        setTimeout(() => span.remove(), 650);
    }
    const press = (x, y) => {
        if (inactive()) return;
        button.classList.add('is-pressed', 'is-text-animating');
        ripple(x, y);
    };
    const release = () => button.classList.remove('is-pressed');
    button.addEventListener('mousedown', e => press(e.clientX, e.clientY));
    button.addEventListener('mouseup', release);
    button.addEventListener('mouseleave', release);
    button.addEventListener('keydown', e => { if (e.key === ' ' || e.key === 'Enter') press(); });
    button.addEventListener('keyup', e => { if (e.key === ' ' || e.key === 'Enter') release(); });
    button.addEventListener('animationend', e => { if (e.animationName === 'liquidGoldShake') button.classList.remove('has-shake'); });

    return {
        setBusy(value) {
            busy = value;
            button.disabled = value;
            if (value) {
                button.setAttribute('aria-busy', 'true');
                show(content, el('span', { class: 'liquid-gold-loading-wrap' }, el('span', { class: 'liquid-gold-spinner', 'aria-hidden': 'true' }), el('span', { class: 'liquid-gold-status-text' }, loadingText)));
            } else {
                button.removeAttribute('aria-busy');
                button.classList.remove('is-text-animating');
                content.replaceChildren(...idle);
            }
        },
        setSuccess() {
            succeeded = true;
            busy = false;
            button.disabled = true;
            button.removeAttribute('aria-busy');
            show(content, el('span', { class: 'liquid-gold-success-wrap' }, svgEl('svg', { class: 'liquid-gold-checkmark', viewBox: '0 0 24 24', fill: 'none', 'aria-hidden': 'true' }, svgEl('polyline', { points: '20 6 9 17 4 12' })), el('span', { class: 'liquid-gold-status-text' }, successText)));
        },
        shake() {
            button.classList.remove('has-shake');
            void button.offsetWidth; // restart the animation if it is already running
            button.classList.add('has-shake');
        },
    };
}

/** Builds the same button for pages rendered in the browser. */
export function createActionButton({ type = 'submit', className = '', text, onClick, disabled = false }) {
    const letters = text.split('').map((char, index) => el('span', { class: 'animated-letter', style: { animationDelay: `${index * 22}ms`, transitionDelay: `${index * 16}ms` } }, char === ' ' ? ' ' : char));
    const button = el('button', { type, class: `liquid-gold-btn ${className}`.trim(), 'aria-label': text, disabled, onClick },
        el('span', { class: 'liquid-gold-content' }, el('span', { class: 'staggered-text-wrap', 'aria-hidden': 'true' }, letters)));
    return button;
}
