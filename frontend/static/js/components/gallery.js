/** The /gallery 3D coverflow. School-managed photographs replace the bundled set when there are any. */
import { el, $, asset } from '../core/dom.js';

const DEFAULT_ITEMS = [
    {
        id: 'richsteve-academy-crest',
        filename: 'Rcculogo.png',
        src: '/static/assets/img/Rcculogo.png',
        title: 'Richsteve Academy',
        category: 'Institutional Identity',
        description: 'Fostering excellence, moral rectitude, and academic distinction in Utonkon, Benue State.',
        alt: 'Official Richsteve Academy School Crest'
    }
];

const imageOf = item => item.src || (item.filename ? asset(item.filename) : '');

function positionerStyle(offset, width) {
    const desktop = width > 900, tablet = width <= 900 && width > 600, mobile = width <= 600, smallMobile = width <= 360;
    const hidden = { opacity: '0', pointerEvents: 'none', zIndex: '0', visibility: 'hidden', filter: '' };
    if (Math.abs(offset) > (desktop ? 2 : 1)) return { ...hidden, transform: `translateX(${offset > 0 ? 600 : -600}px) scale(0.5) translateZ(-300px)` };
    const shown = { pointerEvents: '', visibility: '' };
    if (offset === 0) return { ...shown, transform: 'translateX(0px) translateY(0px) scale(1) translateZ(80px) rotateY(0deg)', zIndex: '10', opacity: '1', filter: 'brightness(1)' };
    const dir = offset > 0 ? 1 : -1;
    if (Math.abs(offset) === 1) {
        const x = desktop ? 290 : tablet ? 200 : smallMobile ? 100 : 130, scale = desktop ? 0.82 : tablet ? 0.78 : smallMobile ? 0.70 : 0.74;
        return { ...shown, transform: `translateX(${dir * x}px) scale(${scale}) rotateY(${dir * -25}deg) translateZ(-60px)`, zIndex: '6', opacity: mobile ? '0.6' : '0.88', filter: 'brightness(0.9)' };
    }
    return { ...shown, transform: `translateX(${dir * 510}px) scale(0.65) rotateY(${dir * -35}deg) translateZ(-160px)`, zIndex: '2', opacity: '0.65', filter: 'brightness(0.8)' };
}

export function initGallery(section) {
    if (!section) return;
    const stage = $('.coverflow-stage', section);
    const dotsHost = $('.coverflow-dots', section);
    const srPauseBtn = $('.coverflow-sr-pause-btn', section);
    let items = DEFAULT_ITEMS, active = 0, cards = [], dots = [], touchStart = null, lightbox = null;
    let autoScrollTimer = null;
    let isUserPaused = false;
    let isPhotoHovered = false;
    let isTabHidden = typeof document !== 'undefined' ? document.hidden : false;
    let isOffscreen = false;

    const prefersReducedMotion = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (prefersReducedMotion) {
        isUserPaused = true;
        if (srPauseBtn) {
            srPauseBtn.textContent = 'Resume automatic slideshow';
        }
    }

    function canAutoScroll() {
        return !isUserPaused && !isPhotoHovered && !isTabHidden && !isOffscreen && !lightbox && items.length > 1;
    }

    function startAutoScroll() {
        stopAutoScroll();
        if (!canAutoScroll()) return;
        autoScrollTimer = setInterval(() => {
            select(active + 1);
        }, 5000);
    }

    function stopAutoScroll() {
        if (autoScrollTimer) {
            clearInterval(autoScrollTimer);
            autoScrollTimer = null;
        }
    }

    function resetAutoScroll() {
        stopAutoScroll();
        startAutoScroll();
    }

    function openLightbox(item) {
        stopAutoScroll();
        const close = () => {
            lightbox?.remove();
            lightbox = null;
            document.removeEventListener('keydown', onEscape);
            startAutoScroll();
        };
        const onEscape = e => { if (e.key === 'Escape') close(); };
        lightbox = el('div', { class: 'gallery-modal-backdrop', role: 'dialog', 'aria-modal': 'true', 'aria-labelledby': 'coverflow-modal-title', onClick: close },
            el('div', { class: 'gallery-modal-content coverflow-modal-content', onClick: e => e.stopPropagation() },
                el('button', { type: 'button', class: 'gallery-modal-close', 'aria-label': 'Close enlarged view', onClick: close }, '✕'),
                el('img', { src: imageOf(item), alt: item.alt || item.title, class: 'gallery-modal-img', onError: e => { const fb = asset('student_background.jpg'); if (e.currentTarget.src !== fb) e.currentTarget.src = fb; } }),
                el('div', { class: 'gallery-modal-info' }, el('span', { class: 'badge' }, item.category), el('h2', { id: 'coverflow-modal-title' }, item.title), item.description ? el('p', null, item.description) : null)));
        section.append(lightbox);
        document.addEventListener('keydown', onEscape);
        lightbox.querySelector('.gallery-modal-close').focus();
    }

    const offsetOf = index => {
        if (items.length <= 1) return 0;
        let diff = index - active;
        while (diff > items.length / 2) diff -= items.length;
        while (diff < -items.length / 2) diff += items.length;
        return diff;
    };

    function layout() {
        cards.forEach((card, i) => {
            const offset = offsetOf(i), isActive = offset === 0, item = items[i];
            Object.assign(card.node.style, positionerStyle(offset, window.innerWidth));
            card.node.classList.toggle('is-active-card', isActive);
            card.node.setAttribute('aria-label', `${item.title} (${item.category || 'School Life'}) - ${isActive ? 'Active. Click to enlarge.' : 'Click to bring to center.'}`);
            card.badge.hidden = !isActive;
            card.badge.style.display = isActive ? '' : 'none';
        });
        dots.forEach((dot, i) => { dot.classList.toggle('is-active', i === active); dot.setAttribute('aria-selected', String(i === active)); });
    }

    const select = index => {
        if (!items.length) return;
        active = (index + items.length) % items.length;
        layout();
        resetAutoScroll();
    };

    function build() {
        if (!items.length) {
            stage.replaceChildren(
                el('div', { class: 'coverflow-empty-wrapper', style: 'text-align: center; padding: 48px 20px;' },
                    el('img', { src: asset('Rcculogo.png'), alt: 'Richsteve Academy Crest', style: 'width: 80px; height: auto; opacity: 0.35; margin-bottom: 16px;' }),
                    el('p', { class: 'coverflow-empty-msg', style: 'color: #94a3b8; font-size: 1.05rem; margin: 0;' }, 'No photographs available at this time.')
                )
            );
            dotsHost.replaceChildren();
            stopAutoScroll();
            return;
        }
        cards = items.map((item, index) => {
            const activate = () => { if (offsetOf(index) === 0) openLightbox(item); else select(index); };
            const badge = el('div', { class: 'coverflow-active-badge' }, el('span', null, '⊕ View Photo'));
            const hover = el('div', { class: 'coverflow-card-hover-wrapper', onMouseenter: e => e.currentTarget.classList.add('is-hovered'), onMouseleave: e => e.currentTarget.classList.remove('is-hovered') },
                el('figure', { class: 'coverflow-card' },
                    el('div', { class: 'coverflow-img-box' },
                        el('img', { src: imageOf(item), alt: item.alt || item.title, class: 'coverflow-img', loading: 'lazy', draggable: 'false', onError: e => { const fb = asset('student_background.jpg'); if (e.currentTarget.src !== fb) e.currentTarget.src = fb; else e.currentTarget.style.display = 'none'; } }),
                        el('div', { class: 'coverflow-overlay' }), badge),
                    el('figcaption', { class: 'coverflow-caption' }, item.category ? el('span', { class: 'coverflow-category' }, item.category) : null, el('h3', { class: 'coverflow-title' }, item.title))));
            const node = el('div', { class: 'coverflow-card-positioner', role: 'button', tabindex: 0, onClick: activate, onKeydown: e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); activate(); } } }, hover);

            // TASK 1: Photograph-specific hover pause
            node.addEventListener('mouseenter', () => {
                isPhotoHovered = true;
                stopAutoScroll();
            });
            node.addEventListener('mouseleave', () => {
                isPhotoHovered = false;
                startAutoScroll();
            });
            node.addEventListener('focusin', () => {
                isPhotoHovered = true;
                stopAutoScroll();
            });
            node.addEventListener('focusout', () => {
                isPhotoHovered = false;
                startAutoScroll();
            });

            return { node, badge };
        });
        stage.replaceChildren(...cards.map(card => card.node));
        dots = items.map((item, index) => el('button', { type: 'button', role: 'tab', class: 'coverflow-dot', 'aria-label': `Slide ${index + 1}: ${item.title}`, onClick: () => select(index) }));
        dotsHost.replaceChildren(...dots);
        layout();
        startAutoScroll();
    }

    $('.coverflow-arrow-btn.prev', section).addEventListener('click', () => select(active - 1));
    $('.coverflow-arrow-btn.next', section).addEventListener('click', () => select(active + 1));
    section.addEventListener('keydown', e => {
        if (e.key === 'ArrowLeft') { e.preventDefault(); select(active - 1); }
        else if (e.key === 'ArrowRight') { e.preventDefault(); select(active + 1); }
        else if (e.key === ' ' && e.target === section) {
            e.preventDefault();
            isUserPaused = !isUserPaused;
            if (isUserPaused) {
                stopAutoScroll();
                if (srPauseBtn) srPauseBtn.textContent = 'Resume automatic slideshow';
            } else {
                if (srPauseBtn) srPauseBtn.textContent = 'Pause automatic slideshow';
                startAutoScroll();
            }
        }
    });
    section.addEventListener('touchstart', e => { touchStart = e.touches[0].clientX; stopAutoScroll(); }, { passive: true });
    section.addEventListener('touchend', e => {
        if (touchStart === null) return;
        const diff = e.changedTouches[0].clientX - touchStart;
        if (Math.abs(diff) > 40) select(active + (diff > 0 ? -1 : 1));
        touchStart = null;
        startAutoScroll();
    });

    // Inactive browser tab detection
    document.addEventListener('visibilitychange', () => {
        isTabHidden = document.hidden;
        if (isTabHidden) {
            stopAutoScroll();
        } else {
            startAutoScroll();
        }
    });

    // Offscreen gallery visibility detection
    if (typeof IntersectionObserver !== 'undefined') {
        const observer = new IntersectionObserver(entries => {
            for (const entry of entries) {
                isOffscreen = !entry.isIntersecting;
                if (isOffscreen) {
                    stopAutoScroll();
                } else {
                    startAutoScroll();
                }
            }
        }, { threshold: 0.1 });
        observer.observe(section);
    }

    // Accessible screen-reader pause/resume control outside navigation row
    if (srPauseBtn) {
        srPauseBtn.addEventListener('click', () => {
            isUserPaused = !isUserPaused;
            if (isUserPaused) {
                stopAutoScroll();
                srPauseBtn.textContent = 'Resume automatic slideshow';
            } else {
                srPauseBtn.textContent = 'Pause automatic slideshow';
                startAutoScroll();
            }
        });
    }

    window.addEventListener('resize', layout);
    build();

    // A network failure leaves the bundled set showing; an empty response displays empty state
    fetch('/api/gallery', { credentials: 'same-origin' }).then(res => (res.ok ? res.json() : null)).then(list => {
        if (!list) return; // network error keeps default fallback
        if (!Array.isArray(list)) return;
        if (list.length === 0) {
            items = [];
            active = 0;
            build();
            return;
        }
        items = list.map(i => ({
            id: i.id || `managed-${i.id}`,
            filename: '',
            src: i.image_src || i.photo_url || (i.filename ? asset(i.filename) : ''),
            alt: i.alt_text || i.title,
            title: i.title,
            category: i.category,
            description: i.description,
            featured: Boolean(i.featured),
            display_order: i.display_order ?? 0
        }));
        active = 0;
        build();
    }).catch(() => undefined);
}
