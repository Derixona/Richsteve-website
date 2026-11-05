import test from 'node:test';
import assert from 'node:assert';
import fs from 'node:fs';
import path from 'node:path';

function read(rel) {
    return fs.readFileSync(path.resolve(process.cwd(), rel), 'utf8');
}

test('Phase 31.31: Homepage 3D Stacked-Card Carousel Implementation', () => {
    const gallerySrc = read('src/CurvedGallery.tsx');
    const mainSrc = read('src/main.tsx');
    const cssSrc = read('src/styles.css');

    // 1. StackedCarouselGallery component exists in CurvedGallery.tsx
    assert.ok(gallerySrc.includes('export function StackedCarouselGallery'), 'StackedCarouselGallery component exists');
    assert.ok(gallerySrc.includes('export function CurvedGallery'), 'CurvedGallery main export exists');
    assert.ok(gallerySrc.includes("variant = 'stacked'"), 'CurvedGallery defaults to stacked layout for homepage');

    // 2. Phase 31.32 replaced the homepage gallery with the royalty showcase. The
    // hidden copy kept "for reference" downloaded seven images for nothing (RSA-019).
    assert.ok(!mainSrc.includes('<CurvedGallery'), 'Homepage no longer mounts a hidden CurvedGallery');
    assert.ok(mainSrc.includes('Life at Richsteve Academy'), 'Homepage section heading preserved');
    assert.ok(mainSrc.includes("href={href('/gallery')}"), 'View Full School Gallery link preserved');
    assert.ok(mainSrc.includes('View Full School Gallery →'), 'Button label preserved');

    // 3. Dedicated /gallery page uses the coverflow (Phase 31.32)
    assert.ok(mainSrc.includes('<GalleryCoverflow />'), 'Dedicated /gallery page mounts the coverflow');

    // 4. Maximum 5 visible cards rule
    assert.ok(gallerySrc.includes('const maxOffset = isDesktop ? 2 : 1;'), 'Desktop displays max 5 visible cards (offsets -2 to +2), tablet/mobile max 3');
    assert.ok(gallerySrc.includes('visibility: \'hidden\''), 'Cards beyond allowed offset are hidden and inert');

    // 5. Hover-to-rise animation
    assert.ok(cssSrc.includes('.stacked-card'), 'Stacked card style exists');
    assert.ok(cssSrc.includes('perspective: 1200px;'), 'Stage has 3D perspective');
    assert.ok(cssSrc.includes('will-change: transform, opacity, box-shadow;'), 'Smooth hardware-accelerated transforms');
    assert.ok(gallerySrc.includes('hoverRise'), 'Hover upward rise calculated');
    assert.ok(gallerySrc.includes('hoverScale'), 'Hover scale calculated');

    // 6. Image selection and click behavior
    assert.ok(gallerySrc.includes('setActiveIndex(idx)'), 'Clicking side card sets it as active card');
    assert.ok(gallerySrc.includes('setSelectedItem(item)'), 'Clicking active card opens enlarged lightbox');

    // 7. Navigation controls and touch/keyboard
    assert.ok(gallerySrc.includes('handlePrev'), 'Previous button handler exists');
    assert.ok(gallerySrc.includes('handleNext'), 'Next button handler exists');
    assert.ok(gallerySrc.includes('handleTouchStart'), 'Touch start handler exists');
    assert.ok(gallerySrc.includes('handleTouchEnd'), 'Touch end handler exists');
    assert.ok(gallerySrc.includes('handleKeyDown'), 'Keyboard arrow handler exists');

    // 8. Card metadata: image, category, title
    assert.ok(gallerySrc.includes('item.category'), 'Card renders category label');
    assert.ok(gallerySrc.includes('item.title'), 'Card renders descriptive title');
    assert.ok(gallerySrc.includes('curved-gallery-caption'), 'Card caption container exists');

    // 9. Responsive and dark mode CSS
    assert.ok(cssSrc.includes('@media (max-width: 900px)'), 'Tablet breakpoint exists');
    assert.ok(cssSrc.includes('@media (max-width: 600px)'), 'Mobile breakpoint exists');
    assert.ok(cssSrc.includes('[data-theme="dark"] .stacked-card'), 'Dark mode styling supported');
});

