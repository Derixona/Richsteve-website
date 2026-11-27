/** Crossfading image slideshow over server-rendered slides. Pauses on hover, focus and hidden tabs. */
import { $$, prefersReducedMotion } from '../core/dom.js';

const INTERVAL = 5000;

export function initSlideshow(container) {
    const slides = $$('.rccu-slideshow-slide', container);
    const dots = $$('.rccu-slideshow-dot', container);
    if (slides.length <= 1) return;
    let current = 0;
    let timer = null;
    let hovering = false;

    // Preload so a crossfade never shows a half-loaded picture.
    slides.forEach(slide => { const src = slide.querySelector('img')?.src; if (src) new Image().src = src; });

    function applyMotion() {
        const reduced = prefersReducedMotion();
        slides.forEach(slide => { slide.style.transition = reduced ? 'opacity 0.25s ease' : 'opacity 1.00s ease-in-out'; });
    }
    function go(index) {
        current = index;
        slides.forEach((slide, i) => {
            const active = i === current;
            slide.classList.toggle('is-active', active);
            slide.style.opacity = active ? '1' : '0';
            slide.style.pointerEvents = active ? 'auto' : 'none';
            slide.style.zIndex = active ? '2' : '1';
            slide.setAttribute('aria-hidden', String(!active));
        });
        dots.forEach((dot, i) => {
            dot.classList.toggle('is-active', i === current);
            dot.setAttribute('aria-selected', String(i === current));
        });
    }
    function sync() {
        const paused = hovering || document.hidden;
        if (paused && timer !== null) { clearInterval(timer); timer = null; }
        if (!paused && timer === null) timer = setInterval(() => go((current + 1) % slides.length), INTERVAL);
    }
    dots.forEach((dot, i) => {
        dot.addEventListener('click', () => go(i));
        dot.addEventListener('keydown', e => {
            let next = -1;
            if (e.key === 'ArrowRight' || e.key === 'ArrowDown') next = (i + 1) % slides.length;
            else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') next = (i - 1 + slides.length) % slides.length;
            else if (e.key === 'Home') next = 0;
            else if (e.key === 'End') next = slides.length - 1;
            if (next < 0) return;
            e.preventDefault();
            go(next);
            dots[next]?.focus();
        });
    });
    container.addEventListener('mouseenter', () => { hovering = true; sync(); });
    container.addEventListener('mouseleave', () => { hovering = false; sync(); });
    container.addEventListener('focusin', () => { hovering = true; sync(); });
    container.addEventListener('focusout', () => { hovering = false; sync(); });
    document.addEventListener('visibilitychange', sync);
    applyMotion();
    sync();
}
