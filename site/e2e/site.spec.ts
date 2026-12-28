import { expect, test, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';

// Runs against the production build (astro preview), so the strict CSP is active.
function watch(page: Page) {
  const errors: string[] = [];
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()));
  page.on('pageerror', (e) => errors.push(e.message));
  return errors;
}

/** Scrolls inside the terminal to progress p (0–1) of its own scroll range. */
async function storyAt(page: Page, p: number) {
  await page.locator('.tview').evaluate((v, p) => v.scrollTo(0, p * (v.scrollHeight - v.clientHeight)), p);
  await page.waitForTimeout(150);
}

const pageY = (page: Page) => page.evaluate(() => scrollY);
const termY = (page: Page) => page.locator('.tview').evaluate((v) => v.scrollTop);

const layer = (page: Page, step: string) => page.locator(`.layer[data-step="${step}"]`);

const PANELS = ['check', 'download', 'agents', 'how', 'telegram', 'mobile'] as const;

test('one screen: the page does not scroll and each tab shows only its panel', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto('/');
  await expect(page.locator('#check')).toBeVisible();
  for (const id of PANELS.slice(1)) {
    await page.locator(`.rail a[href="#${id}"]`).click();
    await expect(page.locator(`#${id}`)).toBeVisible();
    await expect(page.locator('#check')).toBeHidden();
    await expect(page.locator(`.rail a[href="#${id}"]`)).toHaveAttribute('aria-current', 'page');
    expect(await page.evaluate(() => document.documentElement.scrollHeight - innerHeight)).toBeLessThanOrEqual(1);
  }
  await expect(page.locator('#mobile .soon')).toHaveText('In development');
});

test('the checker grades the pasted file, a door closes it and undo brings it back', async ({ page }) => {
  await page.goto('/');
  await expect(page.locator('[data-doors] .door.lit')).toHaveCount(4);
  const grade = page.locator('[data-grade]');
  const before = await grade.textContent();
  await page.locator('[data-doors] .door:enabled').first().click();
  await expect(page.locator('[data-doors] .door.lit')).toHaveCount(3);
  await page.locator('[data-fix]').click();
  await expect(page.locator('textarea')).toHaveValue(/127\.0\.0\.1:6379:6379/);
  await expect(grade).not.toHaveText(before!);
  await page.locator('[data-undo]').click();
  await page.locator('[data-undo]').click();
  await expect(page.locator('[data-doors] .door.lit')).toHaveCount(4);
  await page.locator('textarea').fill('services: [');
  await expect(grade).toHaveText('?');
});

test('every download link and the agent instructions really answer', async ({ page, request }) => {
  await page.goto('/#download');
  const links = await page.locator('#download a[href^="/"]').evaluateAll((as) => as.map((a) => a.getAttribute('href')!));
  expect(links.filter((l) => l.endsWith('.tar.gz'))).toHaveLength(4);
  for (const href of links) {
    const res = await request.get(href, { headers: { 'Accept-Encoding': 'identity' } });
    expect(res.status(), href).toBe(200);
    if (href.endsWith('.tar.gz')) expect((await res.body()).length, href).toBeGreaterThan(1_000_000);
  }
  const setup = await request.get('/setup.md');
  expect(await setup.text()).toContain('# Set up Kage');
  await page.goto('/#agents');
  await expect(page.locator('#agents')).toContainText('Set up Kage for me by following instructions:');
});

test('Spanish page at /es/ with a visible switch', async ({ page }) => {
  await page.goto('/es/#mobile');
  await expect(page.locator('html')).toHaveAttribute('lang', 'es');
  await expect(page.locator('#mobile .soon')).toHaveText('En desarrollo');
  await expect(page.locator('.lang a[hreflang="en"]')).toBeVisible();
});

for (const path of ['/', '/es/']) {
  test(`no horizontal scroll at 375 px on ${path}`, async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 });
    for (const id of PANELS) {
      await page.goto(`${path}#${id}`);
      const wide = await page.evaluate((id) => {
        const p = document.getElementById(id)!;
        return Math.max(p.scrollWidth - p.clientWidth, document.documentElement.scrollWidth - innerWidth);
      }, id);
      expect(wide, id).toBeLessThanOrEqual(1);
    }
  });

  test(`axe finds no serious violations on ${path}`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' });
    for (const id of PANELS) {
      await page.goto(`${path}#${id}`);
      await page.reload();
      const { violations } = await new AxeBuilder({ page }).analyze();
      expect(violations.filter((v) => ['serious', 'critical'].includes(v.impact ?? '')).map((v) => `${id}: ${v.id} ${v.nodes[0]?.target}`)).toEqual([]);
    }
  });
}

test('copy button puts the command on the clipboard', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await page.goto('/#agents');
  await page.locator('#agents [data-copy]').first().click();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toMatch(/^Set up Kage for me by following instructions: https:\/\/.+\/setup\.md$/);
});

test('the rules come from rules.yaml, sorted by severity, and Kage follows them', async ({ page }) => {
  await page.goto('/#how');
  await expect(page.locator('#rules .rule')).toHaveCount(10);
  expect(await page.locator('#rules .rule').evaluateAll((r) => r.map((x) => (x as HTMLElement).dataset.rule))).toEqual(
    ['R1', 'R2', 'R3', 'R4', 'R5', 'R6', 'R7', 'R8', 'R9', 'R10'],
  );
  const kage = page.locator('.rules-kage');
  await page.locator('.rule[data-rule="R2"]').evaluate((e) => e.scrollIntoView({ block: 'center' }));
  await expect(kage).toHaveAttribute('data-mood', 'alert');
  await page.locator('.rule[data-rule="R5"]').evaluate((e) => e.scrollIntoView({ block: 'center' }));
  await expect(kage).toHaveAttribute('data-mood', 'warn');
  await page.locator('.rule[data-rule="R9"]').evaluate((e) => e.scrollIntoView({ block: 'center' }));
  await expect(kage).toHaveAttribute('data-mood', 'neutral');
});

test('the built page carries the strict CSP and makes no outside requests', async ({ page, baseURL }) => {
  const urls: string[] = [];
  page.on('request', (r) => urls.push(r.url()));
  await page.goto('/');
  await expect(page.locator('meta[http-equiv="Content-Security-Policy"]')).toHaveAttribute(
    'content',
    /script-src 'self'; style-src 'self'.*frame-src 'none'; manifest-src 'self'/,
  );
  await page.evaluate(() => scrollTo(0, document.body.scrollHeight));
  for (const u of urls) expect(u.startsWith(baseURL!) || u.startsWith('data:'), u).toBe(true);
});
