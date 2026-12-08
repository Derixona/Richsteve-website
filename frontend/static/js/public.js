/** Entry point for public pages. Each page's HTML is already complete; this adds behaviour. */
import { $, $$ } from './core/dom.js';
import { initPhotoFallbacks } from './core/page.js';
import { initScrollReveal } from './components/reveal.js';
import { initSlideshow } from './components/slideshow.js';

function initMobileNav() {
    const toggle = $('.menu-toggle');
    const nav = $('#navigation');
    if (!toggle || !nav) return;
    const icon = $('.menu-toggle-icon', toggle), text = $('.menu-toggle-text', toggle);
    let backdrop = null;
    function setOpen(open) {
        toggle.setAttribute('aria-expanded', String(open));
        toggle.setAttribute('aria-label', open ? 'Close navigation menu' : 'Open navigation menu');
        icon.textContent = open ? '✕' : '☰';
        text.textContent = open ? 'Close' : 'Menu';
        nav.classList.toggle('open', open);
        if (open && !backdrop) {
            backdrop = document.createElement('div');
            backdrop.className = 'mobile-nav-backdrop';
            backdrop.setAttribute('aria-hidden', 'true');
            backdrop.addEventListener('click', () => setOpen(false));
            nav.before(backdrop);
        } else if (!open && backdrop) {
            backdrop.remove();
            backdrop = null;
        }
    }
    const isOpen = () => nav.classList.contains('open');
    toggle.addEventListener('click', () => setOpen(!isOpen()));
    nav.addEventListener('click', event => { if (event.target.closest('a')) setOpen(false); });
    window.addEventListener('keydown', event => {
        if (event.key === 'Escape' && isOpen()) { setOpen(false); toggle.focus(); }
    });
    document.addEventListener('pointerdown', event => {
        if (isOpen() && !nav.contains(event.target) && !toggle.contains(event.target)) setOpen(false);
    });
}

// Loaded only on the pages that use them, so most pages download almost nothing.
const pageScripts = {
    home: () => import('./components/royalty.js').then(m => m.initRoyalty($('.royalty-showcase-section'))),
    gallery: () => import('./components/gallery.js').then(m => m.initGallery($('.coverflow-cinema-container'))),
    login: () => import('./public/login.js').then(m => m.init()),
    apply: () => import('./public/parent-registration.js').then(m => m.init()),
    feedback: () => import('./public/feedback.js').then(m => m.init()),
    'forgot-password': () => import('./public/password-recovery.js').then(m => m.initForgot()),
    'reset-password': () => import('./public/password-recovery.js').then(m => m.initTokenForm()),
    activate: () => import('./public/password-recovery.js').then(m => m.initTokenForm()),
};

initPhotoFallbacks();
initMobileNav();
initScrollReveal();
$$('.rccu-slideshow-container').forEach(initSlideshow);
pageScripts[document.body.dataset.page]?.().catch(error => console.error('Page script failed to load', error));
