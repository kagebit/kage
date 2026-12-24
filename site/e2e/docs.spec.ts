import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

// Docs (Starlight) under the real built CSP (scripts/docs-csp.mjs): no console or CSP errors, no
// serious axe findings in both themes, every internal link resolves, search works, theme toggle works.
const pages = ['/docs/', '/docs/install/', '/docs/reference/kagectl/', '/docs/rules/', '/docs/legal/privacy/',
  '/es/docs/', '/es/docs/guard/', '/es/docs/legal/cookies/', '/docs/faq/', '/es/docs/faq/'];

function watch(page: Page) {
  const errors: string[] = [];
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('pageerror', (e) => errors.push(e.message));
  return errors;
}

for (const path of pages) {
  for (const colorScheme of ['dark', 'light'] as const) {
    test(`${path} (${colorScheme}): no errors, no serious axe findings`, async ({ page }) => {
      await page.emulateMedia({ colorScheme });
      const errors = watch(page);
      await page.goto(path);
      const r = await new AxeBuilder({ page }).analyze();
      const bad = r.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)).toEqual([]);
      expect(errors).toEqual([]);
    });
  }
}

test('every internal link of the docs resolves', async ({ page, request }) => {
  const seen = new Set<string>();
  const queue = ['/docs/', '/es/docs/'];
  const broken: string[] = [];
  while (queue.length) {
    const path = queue.shift()!;
    if (seen.has(path)) continue;
    seen.add(path);
    const res = await request.get(path);
    if (!res.ok()) { broken.push(`${path} → ${res.status()}`); continue; }
    if (!path.endsWith('/')) continue; // assets are checked for status only
    await page.goto(path);
    const hrefs = await page.$$eval('a[href^="/"]', (as) => as.map((a) => a.getAttribute('href')!.split('#')[0]!));
    for (const h of hrefs) if (h && !seen.has(h) && (h.startsWith('/docs') || h.startsWith('/es/docs') || h === '/' || h === '/es/')) queue.push(h);
  }
  expect(broken).toEqual([]);
  expect(seen.size).toBeGreaterThan(30);
});

test('search finds pages in English and Spanish', async ({ page }) => {
  for (const [path, q] of [['/docs/', 'firewall'], ['/es/docs/', 'telegram']] as const) {
    await page.goto(path);
    await page.keyboard.press('Control+k');
    await page.locator('dialog[open] input').fill(q);
    await expect(page.locator('dialog[open] a[href*="/docs/"]').first()).toBeVisible({ timeout: 10_000 });
  }
});

// src/components/docs/Search.astro overrides Starlight's, whose aria-label left out the visible «Ctrl K» (WCAG 2.5.3)
test('the search button is named by its visible text', async ({ page }) => {
  for (const [path, word] of [['/docs/', 'Search'], ['/es/docs/', 'Buscar']] as const) {
    const button = page.locator('button[data-open-modal]');
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(path);
    await expect(button).toHaveAccessibleName(new RegExp(`^${word}\\s*Ctrl\\s*K$`));
    await page.setViewportSize({ width: 375, height: 812 });
    await expect(button).toHaveAccessibleName(word);
  }
});

test('the sun/moon toggle switches and remembers the theme', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 }); // on phones it lives in the menu
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.goto('/docs/');
  const toggle = page.locator('kage-theme-toggle button').first();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  await toggle.click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
  await expect(toggle).toHaveAttribute('aria-pressed', 'false');
  await page.reload();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
});

test('security.txt is served', async ({ request }) => {
  const res = await request.get('/.well-known/security.txt');
  expect(res.ok()).toBe(true);
  expect(await res.text()).toContain('Contact: https://github.com/kagebit/kage/security/advisories/new');
});

for (const path of ['/docs/legal/privacy/', '/es/docs/legal/privacy/']) {
  test(`tables fit a phone on ${path}`, async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 });
    await page.goto(path);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
  });
}
