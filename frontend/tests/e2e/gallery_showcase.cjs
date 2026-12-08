// Usage: BASE=http://localhost:3000 PLAYWRIGHT_MODULE=/path/to/playwright node frontend/tests/e2e/gallery_showcase.cjs
const assert = require('node:assert/strict');
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
(async () => {
  const browser = await chromium.launch({ headless: true, ...(process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH, args: ['--no-sandbox'] } : {}) });
  try {
    const page = await browser.newPage({ reducedMotion: 'reduce' });
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.goto(`${process.env.BASE || 'http://localhost:3000'}/gallery`);
    await page.waitForSelector('.gallery-editorial .is-active-card');
    for (const width of [1366, 768, 390, 320]) {
      await page.setViewportSize({ width, height: 900 });
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
      const circle = await page.locator('.coverflow-dot').first().evaluate(node => {
        const style = getComputedStyle(node.querySelector('.gallery-pagination-mark'));
        return { width: style.width, height: style.height, radius: style.borderRadius };
      });
      assert.deepEqual(circle, { width: '8px', height: '8px', radius: '50%' });
      assert.equal(await page.locator('.is-active-card').count(), 1);
    }
    const count = await page.locator('.coverflow-dot').count();
    if (count > 1) {
      await page.locator('.coverflow-dot').nth(1).click();
      assert.equal(await page.locator('.coverflow-dot').nth(1).getAttribute('aria-pressed'), 'true');
      await page.locator('.coverflow-arrow-btn.prev').click();
      assert.equal(await page.locator('.coverflow-dot').first().getAttribute('aria-pressed'), 'true');
    }
    await page.locator('.is-active-card').click();
    await page.getByRole('dialog').waitFor();
    assert(await page.getByRole('dialog').getByRole('heading').isVisible());
    await page.keyboard.press('Escape');
    assert.equal(await page.getByRole('dialog').count(), 0);
    assert.deepEqual(errors, []);
    console.log('PASS: responsive layout, circular dots, navigation and enlarged view');
  } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
