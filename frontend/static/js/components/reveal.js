/** Fades .reveal-wrap sections in as they scroll into view. */
import { $$, prefersReducedMotion } from '../core/dom.js';

export function initScrollReveal(root = document) {
    const wraps = $$('.reveal-wrap', root);
    if (!wraps.length) return;
    if (!('IntersectionObserver' in window) || prefersReducedMotion()) {
        wraps.forEach(node => node.classList.add('is-revealed'));
        return;
    }
    const observer = new IntersectionObserver(entries => {
        for (const entry of entries) {
            if (!entry.isIntersecting) continue;
            entry.target.classList.add('is-revealed');
            observer.unobserve(entry.target);
        }
    }, { threshold: 0.1, rootMargin: '0px 0px -40px 0px' });
    wraps.forEach(node => observer.observe(node));
}
