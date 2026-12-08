/** The /gallery photo showcase. School-managed photographs replace the bundled set when there are any. */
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

function positionerStyle(offset) {
    return offset === 0
        ? { opacity: '1', visibility: 'visible', pointerEvents: '', zIndex: '1', transform: 'none' }
        : { opacity: '0', visibility: 'hidden', pointerEvents: 'none', zIndex: '0', transform: `translateX(${offset > 0 ? 18 : -18}px)` };
}

export function initGallery(section) {
    if (!section) return;
    const stage = $('.coverflow-stage', section);
    const dotsHost = $('.coverflow-dots', section);
    const prefersReducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    let items = DEFAULT_ITEMS, active = 0, cards = [], dots = [], touchStart = null, lightbox = null;
    let autoplayTimer = null, isNearPhoto = false;

    function stopAutoplay() {
        if (autoplayTimer !== null) {
            clearInterval(autoplayTimer);
            autoplayTimer = null;
        }
    }
    function startAutoplay() {
        stopAutoplay();
        if (isNearPhoto || prefersReducedMotion || items.length < 2 || document.hidden || lightbox) return;
        autoplayTimer = setInterval(() => {
            active = (active + 1) % items.length;
            layout();
        }, AUTOPLAY_INTERVAL_MS);
    }

    function openLightbox(item) {
        const previousFocus = document.activeElement;
        const previousOverflow = document.body.style.overflow;
        let index = Math.max(0, items.indexOf(item));
        const image = el('img', { class: 'gallery-modal-img' });
        const category = el('span', { class: 'badge' });
        const title = el('h2', { id: 'coverflow-modal-title' });
        const description = el('p', { class: 'gallery-modal-description' });
        const counter = el('span', { class: 'gallery-modal-counter', 'aria-live': 'polite', 'aria-atomic': 'true' });
        const show = delta => {
            index = (index + delta + items.length) % items.length;
            const current = items[index];
            image.src = imageOf(current);
            image.alt = current.title || 'School photograph';
            category.textContent = current.category || 'School Life';
            title.textContent = current.title || 'School photograph';
            description.textContent = current.description || '';
            description.hidden = !current.description;
            counter.textContent = `Photograph ${index + 1} of ${items.length}`;
            active = index;
            layout();
        };
        const close = () => {
            lightbox?.remove();
            lightbox = null;
            document.body.style.overflow = previousOverflow;
            document.removeEventListener('keydown', onKeydown);
            previousFocus?.focus();
            startAutoplay();
        };
        const onKeydown = e => {
            if (e.key === 'Escape') { e.preventDefault(); close(); }
            else if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
                e.preventDefault(); e.stopPropagation();
                show(e.key === 'ArrowLeft' ? -1 : 1);
            } else if (e.key === 'Tab') {
                const buttons = [...lightbox.querySelectorAll('button:not([disabled])')];
                const first = buttons[0], last = buttons[buttons.length - 1];
                if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
                else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
            }
        };
        const previous = el('button', { type: 'button', class: 'gallery-modal-arrow prev', 'aria-label': 'Previous photograph', disabled: items.length < 2, onClick: () => show(-1) }, '‹');
        const next = el('button', { type: 'button', class: 'gallery-modal-arrow next', 'aria-label': 'Next photograph', disabled: items.length < 2, onClick: () => show(1) }, '›');
        lightbox = el('div', { class: 'gallery-modal-backdrop gallery-photo-viewer', role: 'dialog', 'aria-modal': 'true', 'aria-labelledby': 'coverflow-modal-title', onClick: close },
            el('div', { class: 'gallery-modal-content coverflow-modal-content', onClick: e => e.stopPropagation() },
                el('button', { type: 'button', class: 'gallery-modal-close', 'aria-label': 'Close enlarged view', onClick: close }, '✕'),
                el('div', { class: 'gallery-modal-media' }, image, previous, next),
                el('div', { class: 'gallery-modal-info' }, counter, category, title, description)));
        // Attach to body: reveal/coverflow transforms must not clip a fixed dialog.
        document.body.append(lightbox);
        document.body.style.overflow = 'hidden';
        show(0);
        stopAutoplay();
        document.addEventListener('keydown', onKeydown);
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
            card.node.setAttribute('aria-hidden', String(!isActive));
            card.node.tabIndex = isActive ? 0 : -1;
            card.node.setAttribute('aria-label', `${item.title} (${item.category || 'School Life'}) - ${isActive ? 'Active. Click to enlarge.' : 'Click to bring to center.'}`);
            card.badge.hidden = !isActive;
            card.badge.style.display = isActive ? '' : 'none';
        });
        dots.forEach((dot, i) => { dot.classList.toggle('is-active', i === active); dot.setAttribute('aria-pressed', String(i === active)); });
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
                    el('figcaption', { class: 'coverflow-caption' }, item.category ? el('span', { class: 'coverflow-category' }, item.category) : null, el('h3', { class: 'coverflow-title' }, item.title), item.description ? el('p', { class: 'coverflow-description' }, item.description) : null)));
            const node = el('div', { class: 'coverflow-card-positioner', role: 'button', tabindex: 0, onClick: activate, onKeydown: e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); activate(); } } }, hover);
            return { node, badge };
        });
        stage.replaceChildren(...cards.map(card => card.node));
        dots = items.map((item, index) => el('button', { type: 'button', 'aria-pressed': String(index === active), class: 'coverflow-dot', 'aria-label': `Slide ${index + 1}: ${item.title}`, onClick: () => select(index) }, el('span', { class: 'gallery-pagination-mark', 'aria-hidden': 'true' })));
        dotsHost.replaceChildren(...dots);
        layout();
        startAutoplay();
    }
    // Pause only around the photograph, not over the entire gallery section.
    // A small buffer makes approaching its edges feel natural.
    let pointerPosition = null;
    const updatePointerProximity = () => {
        if (!pointerPosition) return;
        const photo = $('.is-active-card .coverflow-img-box', section);
        if (!photo) return;
        const bounds = photo.getBoundingClientRect(), buffer = 24;
        const near = pointerPosition.x >= bounds.left - buffer && pointerPosition.x <= bounds.right + buffer
            && pointerPosition.y >= bounds.top - buffer && pointerPosition.y <= bounds.bottom + buffer;
        if (near === isNearPhoto) return;
        isNearPhoto = near;
        startAutoplay();
    };
    document.addEventListener('pointermove', event => {
        if (event.pointerType !== 'mouse' && event.pointerType !== 'pen') return;
        pointerPosition = { x: event.clientX, y: event.clientY };
        updatePointerProximity();
    }, { passive: true });
    document.documentElement.addEventListener('pointerleave', () => {
        pointerPosition = null;
        isNearPhoto = false;
        startAutoplay();
    });
    window.addEventListener('scroll', updatePointerProximity, { passive: true });
    window.addEventListener('resize', updatePointerProximity);
    $('.coverflow-arrow-btn.prev', section).addEventListener('click', () => select(active - 1));
    $('.coverflow-arrow-btn.next', section).addEventListener('click', () => select(active + 1));
    section.addEventListener('keydown', e => {
        if (lightbox) return;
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
    section.addEventListener('touchcancel', () => { touchStart = null; startAutoplay(); }, { passive: true });
    document.addEventListener('visibilitychange', startAutoplay);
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
