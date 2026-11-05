import { el, show } from '../core/dom.js';
export function mount(container) {
    show(container, el('section', { class: 'card' }, el('h2', null, 'School news'), el('p', null, 'No announcements are available here at the moment. Contact the school office for current updates.')));
}
