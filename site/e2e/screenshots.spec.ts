import { test } from '@playwright/test';

// docs/screenshots/<width>.png: the first screen, as a visitor sees it (motion on).
// docs/screenshots/<width>-full.png: the whole page, reduced motion (the static, resolved story).
const SIZES = [
  [375, 812],
  [768, 1024],
  [1280, 800],
  [1920, 1080],
] as const;

for (const [width, height] of SIZES) {
  test(`screenshot ${width}`, async ({ browser }) => {
    for (const reducedMotion of ['no-preference', 'reduce'] as const) {
      const page = await browser.newPage({ viewport: { width, height }, reducedMotion });
      await page.goto('/');
      await page.evaluate(() => document.fonts.ready);
      await page.waitForTimeout(2800); // the scan has finished printing
      const full = reducedMotion === 'reduce';
      await page.screenshot({ path: `docs/screenshots/${width}${full ? '-full' : ''}.png`, fullPage: full });
      await page.close();
    }
  });
}
