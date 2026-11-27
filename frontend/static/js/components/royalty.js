/** The homepage's Mr. & Miss Richsteve accordion. Shows neutral artwork until the school publishes a year. */
import { $$, asset } from '../core/dom.js';

const PLACEHOLDER = 'royalty-placeholder.svg';

export function royaltyPhotoURL(value) {
    if (!value) return asset(PLACEHOLDER);
    if (value.startsWith('/static/uploads/royalty/')) return `/api/royalty/photo/${value.split('/').pop()}`;
    return asset(value);
}

function panelsFrom(royalty) {
    const named = name => royalty.is_published && name;
    return {
        left: { subtitle: named(royalty.mr_name) || 'Annual Ambassadorship', detail: named(royalty.mr_name) ? `Academic Session ${royalty.academic_session}` : 'Celebrating poise, leadership, and exemplary character in our male scholars.', photo: royalty.mr_photo, alt: named(royalty.mr_name) ? `Mr. Richsteve - ${royalty.mr_name}` : 'Mr. Richsteve Showcase', title: 'MR. RICHSTEVE' },
        center: { subtitle: royalty.academic_session || 'Annual Academic Showcase', detail: royalty.is_published ? 'Official Royalty Coronation · Richsteve Academy, Utonkon' : 'The premier student leadership and academic ambassadorship showcase.', photo: royalty.joint_photo, alt: `Mr. and Miss Richsteve ${royalty.academic_session}`, title: 'MR. & MISS RICHSTEVE' },
        right: { subtitle: named(royalty.miss_name) || 'Annual Ambassadorship', detail: named(royalty.miss_name) ? `Academic Session ${royalty.academic_session}` : 'Celebrating grace, scholastic distinction, and human dignity in our female scholars.', photo: royalty.miss_photo, alt: named(royalty.miss_name) ? `Miss Richsteve - ${royalty.miss_name}` : 'Miss Richsteve Showcase', title: 'MISS RICHSTEVE' },
    };
}

export function initRoyalty(section) {
    if (!section) return;
    const container = section.querySelector('.royalty-accordion-container');
    const panels = $$('.royalty-panel', section);
    let active = null;
    const keyOf = panel => ['left', 'center', 'right'].find(key => panel.classList.contains(`royalty-panel-${key}`));

    function layout() {
        for (const panel of panels) {
            const key = keyOf(panel);
            panel.style.flex = !active ? '1 1 33.333%' : active === key ? '1 1 55%' : '1 1 22.5%';
            panel.classList.toggle('is-expanded', active === key);
            panel.setAttribute('aria-expanded', String(active === key));
        }
    }
    const toggle = key => { active = active === key ? null : key; layout(); };
    const hasHover = typeof window !== 'undefined' && window.matchMedia && window.matchMedia('(hover: hover)').matches;

    for (const panel of panels) {
        const key = keyOf(panel);
        if (hasHover) {
            panel.addEventListener('mouseenter', () => { active = key; layout(); });
        }
        panel.addEventListener('click', () => toggle(key));
        panel.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); toggle(key); } });
        panel.querySelector('img')?.addEventListener('error', e => {
            const placeholder = asset(PLACEHOLDER);
            if (!e.currentTarget.src.endsWith(placeholder)) e.currentTarget.src = placeholder;
        });
    }
    if (hasHover) {
        container?.addEventListener('mouseleave', () => { active = null; layout(); });
    }
    document.addEventListener('click', e => {
        if (container && !container.contains(e.target) && active !== null) {
            active = null;
            layout();
        }
    });

    fetch('/api/royalty/current').then(res => (res.ok ? res.json() : null)).then(royalty => {
        if (!royalty || !royalty.is_published) return;
        const data = panelsFrom(royalty);
        for (const panel of panels) {
            const item = data[keyOf(panel)];
            panel.querySelector('.royalty-subtitle').textContent = item.subtitle;
            panel.querySelector('.royalty-detail').textContent = item.detail;
            panel.setAttribute('aria-label', `${item.title}: ${item.subtitle}`);
            const image = panel.querySelector('img');
            image.src = royaltyPhotoURL(item.photo);
            image.alt = item.alt;
        }
    }).catch(() => { /* keep the neutral defaults */ });
}
