import test from 'node:test';
import assert from 'node:assert';
import fs from 'node:fs';
import path from 'node:path';

function read(rel) {
    return fs.readFileSync(path.resolve(process.cwd(), rel), 'utf8');
}

test('Phase 31.32: Homepage Royalty Showcase & Main Gallery 3D Coverflow', () => {
    const mainSrc = read('src/main.tsx');
    const royaltySrc = read('src/RoyaltyShowcase.tsx');
    const coverflowSrc = read('src/GalleryCoverflow.tsx');
    const cssSrc = read('src/styles.css');

    // -------------------------------------------------------------
    // PART A: HOMEPAGE ROYALTY SHOWCASE
    // -------------------------------------------------------------
    // 1. Component mounted on Homepage
    assert.ok(mainSrc.includes('<RoyaltyShowcase />'), 'Homepage Section 6 mounts RoyaltyShowcase');
    assert.ok(mainSrc.includes("href={href('/gallery')}"), 'View Full School Gallery link exists below showcase');
    assert.ok(mainSrc.includes('View Full School Gallery →'), 'Button label preserved');

    // 2. Exact three panels in RoyaltyShowcase: Left, Center, Right
    assert.ok(royaltySrc.includes("title: 'MR. RICHSTEVE'"), 'Panel 1 has title MR. RICHSTEVE');
    assert.ok(royaltySrc.includes("title: 'MR. & MISS RICHSTEVE'"), 'Panel 2 has title MR. & MISS RICHSTEVE');
    assert.ok(royaltySrc.includes("title: 'MISS RICHSTEVE'"), 'Panel 3 has title MISS RICHSTEVE');
    assert.ok(royaltySrc.includes('royalty-accordion-container'), 'Accordion container class exists');

    // 3. Hover Expansion calculation (55% active, 22.5% inactive, 33.33% default)
    assert.ok(royaltySrc.includes("flex: '1 1 55%'"), 'Active expanded panel expands to 55%');
    assert.ok(royaltySrc.includes("flex: '1 1 22.5%'"), 'Inactive panels contract to 22.5%');
    assert.ok(royaltySrc.includes("flex: '1 1 33.333%'"), 'Default equal width is 33.33%');

    // 4. Panel styling in CSS
    assert.ok(cssSrc.includes('.royalty-accordion-container'), 'Accordion container CSS exists');
    assert.ok(cssSrc.includes('.royalty-panel'), 'Panel CSS exists');
    assert.ok(cssSrc.includes('.royalty-panel-overlay'), 'Panel gradient overlay exists');
    assert.ok(cssSrc.includes('object-fit: cover;'), 'Images fill panels with cover');

    // 5. Mobile vertical accordion
    assert.ok(cssSrc.includes('flex-direction: column !important;'), 'Mobile collapses to vertical accordion at <= 600px');

    // 6. Admin management interface
    // Public pages never carry a signed-in role, so this lives on a portal page.
    const managerSrc = read('src/ContentManagers.tsx');
    assert.ok(managerSrc.includes('export function RoyaltyManager'), 'Admin management page exists');
    assert.ok(managerSrc.includes('/api/royalty/publish'), 'Admin publish API endpoint integrated');
    assert.ok(read('src/portal.tsx').includes("['Royalty Showcase', 'royalty']"), 'Admin can reach it from the menu');

    // -------------------------------------------------------------
    // PART B: MAIN GALLERY CINEMATIC 3D COVERFLOW (/gallery)
    // -------------------------------------------------------------
    // 1. Mounted on dedicated Gallery page
    assert.ok(mainSrc.includes('<GalleryCoverflow />'), 'Gallery page mounts GalleryCoverflow');

    // 2. 3D Coverflow stage and perspective
    assert.ok(cssSrc.includes('.coverflow-stage'), 'Coverflow stage CSS exists');
    assert.ok(cssSrc.includes('perspective: 1200px;'), 'Coverflow stage has 1200px perspective');
    assert.ok(cssSrc.includes('-webkit-box-reflect'), 'Coverflow cards have realistic floor reflection');
    assert.ok(cssSrc.includes('.coverflow-reflection-floor'), 'Glossy reflection floor surface plane exists');

    // 3. 3D Card Positioning & Transforms
    assert.ok(coverflowSrc.includes('rotateY('), '3D perspective rotateY transform is used');
    assert.ok(coverflowSrc.includes('translateZ('), '3D depth translateZ transform is used');
    assert.ok(coverflowSrc.includes('const maxOffset = isDesktop ? 2 : 1;'), 'Maximum 5 visible cards on desktop, 3 on tablet/mobile');

    // 4. Nested Hover-to-Rise Composition (Requirement B7)
    assert.ok(coverflowSrc.includes('coverflow-card-positioner'), 'Coverflow card positioner exists');
    assert.ok(coverflowSrc.includes('coverflow-card-hover-wrapper'), 'Nested hover wrapper exists for composite hover-to-rise');
    assert.ok(cssSrc.includes('.coverflow-card-hover-wrapper.is-hovered'), 'Hover wrapper has is-hovered rule');
    assert.ok(cssSrc.includes('translateY(-16px) scale(1.04)'), 'Hover rises upward smoothly with scale');

    // 5. Controls and Navigation
    assert.ok(coverflowSrc.includes('coverflow-arrow-btn prev'), 'Previous navigation button exists');
    assert.ok(coverflowSrc.includes('coverflow-arrow-btn next'), 'Next navigation button exists');
    assert.ok(coverflowSrc.includes('coverflow-dots'), 'Indicator dots container exists');
    assert.ok(coverflowSrc.includes('handleTouchStart'), 'Touch swipe supported');
    assert.ok(coverflowSrc.includes('handleKeyDown'), 'Keyboard navigation supported');

    // 6. Metadata: category in gold, readable white title
    assert.ok(cssSrc.includes('.coverflow-category'), 'Coverflow category style exists');
    assert.ok(cssSrc.includes('.coverflow-title'), 'Coverflow title style exists');
    assert.ok(cssSrc.includes('#FED65B'), 'Brand gold color used in gallery styles');
});

