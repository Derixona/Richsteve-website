/** The login heading's type/pause/delete loop. Reduced motion shows the final line still. */
import { prefersReducedMotion } from '../core/dom.js';

const MESSAGES = ['Welcome back', 'Welcome to Richsteve School'];
const TYPE_MS = 85, DELETE_MS = 48, PAUSES = [1500, 2000], RESTART_MS = 300;

export function initTypewriter(root) {
    if (!root) return;
    if (prefersReducedMotion()) {
        root.textContent = 'Welcome to Richsteve School';
        return;
    }
    const active = root.querySelector('.typewriter-active-text');
    if (!active) return;
    const text = document.createTextNode('');
    active.prepend(text);
    let message = 0, count = 0;
    function typing() {
        const target = MESSAGES[message];
        if (count < target.length) {
            text.data = target.slice(0, ++count);
            setTimeout(typing, TYPE_MS);
        } else setTimeout(deleting, PAUSES[message === 0 ? 0 : 1]);
    }
    function deleting() {
        if (count > 0) {
            text.data = MESSAGES[message].slice(0, --count);
            setTimeout(deleting, DELETE_MS);
        } else setTimeout(() => { message = (message + 1) % MESSAGES.length; typing(); }, RESTART_MS);
    }
    setTimeout(typing, TYPE_MS);
}
