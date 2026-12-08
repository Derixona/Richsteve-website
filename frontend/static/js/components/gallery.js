/** The /gallery 3D coverflow. School-managed photographs replace the bundled set when there are any. */
import { el, $, asset } from '../core/dom.js';

const DEFAULT_ITEMS = [
    {
        id: 'practical-1',
        filename: 'sudent_Pratical.jpeg',
        title: 'Practical Science Session',
        category: 'Discovery & STEM',
        description: 'Hands-on laboratory experiments fostering inquiry, analytical thinking, and scientific precision.',
    },
    {
        id: 'lab-work',
        filename: 'sudent_Pratical5.jpeg',
        title: 'Advanced Laboratory Exploration',
        category: 'Comprehensive College',
        description: 'Learners applying theoretical principles through guided chemistry and biology lab sessions.',
    },
    {
        id: 'classroom',
        filename: 'student_in_class.jpg',
        title: 'Engaged Classroom Learning',
        category: 'Primary & Secondary',
        description: 'Supportive educators facilitating collaborative discussions, reading mastery, and critical inquiry.',
    },
    {
        id: 'group-study',
        filename: 'sudent_Pratical3.jpeg',
        title: 'Collaborative Group Study',
        category: 'Teamwork & Character',
        description: 'Peer-to-peer problem solving and academic projects building mutual respect and confidence.',
    },
    {
        id: 'campus-life',
        filename: 'student_background.jpg',
        title: 'Campus Life & Community',
        category: 'Richsteve Culture',
        description: 'A disciplined, warm, and inspiring school environment in Utonkon, Ado L.G.A., Benue State.',
    },
    {
        id: 'timetable-preview',
        filename: 'timetable.jpg',
        title: 'Structured Academic Timetable',
        category: 'Academic Excellence',
        description: 'Curriculum structured for comprehensive development across arts, sciences, and technical disciplines.',
    },
    {
        id: 'proprietor-view',
        filename: 'proprietor.jpg',
        title: 'Proprietor’s Leadership',
        category: 'Administration & Vision',
        description: 'Guiding the school with dedication to moral rectitude, academic excellence, and modern infrastructure.',
    },
];

const imageOf = item => item.src || asset(item.filename);

const AUTOPLAY_INTERVAL_MS = 5000;

function positionerStyle(offset, width) {
    const desktop = width > 900, tablet = width <= 900 && width > 600, mobile = width <= 600;
    const hidden = { opacity: '0', pointerEvents: 'none', zIndex: '0', visibility: 'hidden', filter: '' };
    if (Math.abs(offset) > (desktop ? 2 : 1)) return { ...hidden, transform: `translateX(${offset > 0 ? 720 : -720}px) scale(0.48) translateZ(-280px)` };
    const shown = { pointerEvents: '', visibility: '' };
    if (offset === 0) return { ...shown, transform: 'translateX(0px) translateY(0px) scale(1) translateZ(80px) rotateY(0deg)', zIndex: '10', opacity: '1', filter: 'brightness(1)' };
    const dir = offset > 0 ? 1 : -1;
    if (Math.abs(offset) === 1) {
        const x = desktop ? 340 : tablet ? 225 : 135, scale = desktop ? 0.78 : tablet ? 0.74 : 0.7;
        return { ...shown, transform: `translateX(${dir * x}px) scale(${scale}) rotateY(${dir * -24}deg) translateZ(-40px)`, zIndex: '6', opacity: mobile ? '0.68' : '0.95', filter: 'brightness(0.95)' };
    }
    return { ...shown, transform: `translateX(${dir * 555}px) scale(0.58) rotateY(${dir * -32}deg) translateZ(-140px)`, zIndex: '2', opacity: '0.72', filter: 'brightness(0.88)' };
}

export function initGallery(section) {
    if (!section) return;
    const stage = $('.coverflow-stage', section);
    const dotsHost = $('.coverflow-dots', section);
    const prefersReducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    let items = DEFAULT_ITEMS, active = 0, cards = [], dots = [], touchStart = null, lightbox = null;
    let autoplayTimer = null, isHovered = false, isFocused = false;

    function stopAutoplay() {
        if (autoplayTimer !== null) {
            clearInterval(autoplayTimer);
            autoplayTimer = null;
        }
    }
    function startAutoplay() {
        stopAutoplay();
        if (prefersReducedMotion || items.length < 2 || isHovered || isFocused || lightbox) return;
        autoplayTimer = setInterval(() => {
            active = (active + 1) % items.length;
            layout();
        }, AUTOPLAY_INTERVAL_MS);
    }

    function openLightbox(item) {
        const close = () => {
            lightbox?.remove();
            lightbox = null;
            document.removeEventListener('keydown', onEscape);
            startAutoplay();
        };
        const onEscape = e => { if (e.key === 'Escape') close(); };
        lightbox = el('div', { class: 'gallery-modal-backdrop', role: 'dialog', 'aria-modal': 'true', 'aria-labelledby': 'coverflow-modal-title', onClick: close },
            el('div', { class: 'gallery-modal-content coverflow-modal-content', onClick: e => e.stopPropagation() },
                el('button', { type: 'button', class: 'gallery-modal-close', 'aria-label': 'Close enlarged view', onClick: close }, '✕'),
                el('img', { src: imageOf(item), alt: item.title, class: 'gallery-modal-img' }),
                el('div', { class: 'gallery-modal-info' }, el('span', { class: 'badge' }, item.category), el('h2', { id: 'coverflow-modal-title' }, item.title), item.description ? el('p', null, item.description) : null)));
        section.append(lightbox);
        stopAutoplay();
        document.addEventListener('keydown', onEscape);
        lightbox.querySelector('.gallery-modal-close').focus();
    }
    const offsetOf = index => {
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
        active = (index + items.length) % items.length;
        layout();
        startAutoplay();
    };
    function build() {
        cards = items.map((item, index) => {
            const activate = () => { if (offsetOf(index) === 0) openLightbox(item); else select(index); };
            const badge = el('div', { class: 'coverflow-active-badge' }, el('span', null, '⊕ View Photo'));
            const hover = el('div', { class: 'coverflow-card-hover-wrapper', onMouseenter: e => e.currentTarget.classList.add('is-hovered'), onMouseleave: e => e.currentTarget.classList.remove('is-hovered') },
                el('figure', { class: 'coverflow-card' },
                    el('div', { class: 'coverflow-img-box' },
                        el('img', { src: imageOf(item), alt: item.title, class: 'coverflow-img', loading: index === 0 ? 'eager' : 'lazy', draggable: 'false', onError: e => { e.currentTarget.style.display = 'none'; } }),
                        el('div', { class: 'coverflow-overlay' }), badge),
                    el('figcaption', { class: 'coverflow-caption' }, item.category ? el('span', { class: 'coverflow-category' }, item.category) : null, el('h3', { class: 'coverflow-title' }, item.title))));
            const node = el('div', { class: 'coverflow-card-positioner', role: 'button', tabindex: 0, onClick: activate, onKeydown: e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); activate(); } } }, hover);
            return { node, badge };
        });
        stage.replaceChildren(...cards.map(card => card.node));
        dots = items.map((item, index) => el('button', { type: 'button', role: 'tab', class: 'coverflow-dot', 'aria-label': `Slide ${index + 1}: ${item.title}`, onClick: () => select(index) }));
        dotsHost.replaceChildren(...dots);
        layout();
        startAutoplay();
    }
    $('.coverflow-arrow-btn.prev', section).addEventListener('click', () => select(active - 1));
    $('.coverflow-arrow-btn.next', section).addEventListener('click', () => select(active + 1));
    section.addEventListener('mouseenter', () => { isHovered = true; stopAutoplay(); });
    section.addEventListener('mouseleave', () => { isHovered = false; startAutoplay(); });
    section.addEventListener('focusin', () => { isFocused = true; stopAutoplay(); });
    section.addEventListener('focusout', e => {
        if (!section.contains(e.relatedTarget)) {
            isFocused = false;
            startAutoplay();
        }
    });
    section.addEventListener('keydown', e => {
        if (e.key === 'ArrowLeft') { e.preventDefault(); select(active - 1); }
        else if (e.key === 'ArrowRight') { e.preventDefault(); select(active + 1); }
    });
    section.addEventListener('touchstart', e => { touchStart = e.touches[0].clientX; stopAutoplay(); }, { passive: true });
    section.addEventListener('touchend', e => {
        if (touchStart === null) { startAutoplay(); return; }
        const diff = e.changedTouches[0].clientX - touchStart;
        if (Math.abs(diff) > 40) select(active + (diff > 0 ? -1 : 1));
        else startAutoplay();
        touchStart = null;
    });
    window.addEventListener('resize', layout);
    build();

    // A failed or empty answer leaves the bundled set showing, so the page is never blank.
    fetch('/api/gallery', { credentials: 'same-origin' }).then(res => (res.ok ? res.json() : [])).then(list => {
        if (!Array.isArray(list) || !list.length) return;
        items = list.map(i => ({ id: `managed-${i.id}`, filename: '', src: i.photo_url, title: i.title, category: i.category, description: i.description }));
        active = 0;
        build();
    }).catch(() => undefined);
}
