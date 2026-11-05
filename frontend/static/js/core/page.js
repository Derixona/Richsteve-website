/** Behaviour every page shares, public or portal. */
import { $, el, asset } from './dom.js';
import './theme.js';

/** A named school photograph that fails to load becomes readable text. */
export function initPhotoFallbacks() {
    const fallback = image => {
        if (image.hasAttribute('data-avatar')) {
            if (!image.src.endsWith('default-avatar.svg')) image.src = asset('default-avatar.svg');
        } else if (image.hasAttribute('data-photo')) {
            image.replaceWith(el('div', { class: `image-fallback ${image.className}`, role: 'img', 'aria-label': image.alt }, `${image.alt} · image unavailable`));
        }
    };
    document.addEventListener('error', event => {
        if (event.target instanceof HTMLImageElement) fallback(event.target);
    }, true);
    // Modules run after parsing, so an image may already have failed before this listener existed.
    for (const image of document.querySelectorAll('img[data-avatar], img[data-photo]')) {
        if (image.complete && image.naturalWidth === 0 && image.getAttribute('src')) fallback(image);
    }
}
export { $ };
