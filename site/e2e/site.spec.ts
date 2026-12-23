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

test('the terminal is the first thing on screen at 375 px', async ({ page }) => {
  const errors = watch(page);
  await page.goto('/');
  const term = page.locator('.term');
  await expect(term).toBeInViewport();
  const box = (await term.boundingBox())!;
  expect(box.y).toBeLessThan(812 / 2);
  await expect(layer(page, 'scan').locator('.ln.cmd')).toHaveText('$ kagectl scan --file compose.yml');
  await expect(layer(page, 'scan').locator('.ln.cmd')).toBeInViewport();
  // Nothing from the later sections sits above it.
  expect((await page.locator('#rules').boundingBox())!.y).toBeGreaterThan(box.y);
  expect(errors).toEqual([]);
});

test('scrolling plays scan, fix, undo and close door in order, and Kage reacts', async ({ page }) => {
  const errors = watch(page);
  await page.goto('/');
  await expect(page.locator('.layer')).toHaveCount(4);
  expect(await page.locator('.layer').evaluateAll((ls) => ls.map((l) => (l as HTMLElement).dataset.step))).toEqual(['scan', 'fix', 'undo', 'door']);
  const eyes = (m: string) => page.locator(`.hero-kage .m-${m}`).evaluate((e) => getComputedStyle(e).opacity);
  const expected: [number, string, string][] = [
    [0.05, 'scan', 'alert'],
    [0.5, 'fix', 'safe'],
    [0.7, 'undo', 'warn'],
    [0.95, 'door', 'safe'],
  ];
  for (const [p, step, mood] of expected) {
    await storyAt(page, p);
    for (const s of ['scan', 'fix', 'undo', 'door']) {
      if (s === step) await expect(layer(page, s), `${s} at ${p}`).toBeVisible();
      else await expect(layer(page, s), `${s} at ${p}`).toBeHidden();
    }
    expect(await eyes(mood)).toBe('1');
    const on = await page.locator(`.t-${step}`).evaluate((e) => getComputedStyle(e).getPropertyValue('--on').trim());
    expect(on).toBe('1');
  }
  expect(errors).toEqual([]);
});

test('the page scrolls normally: nothing is pinned and the terminal only moves with its own scroll', async ({ page }) => {
  // Record every wheel or touch listener that could block scrolling (not passive): there must be none.
  await page.addInitScript(() => {
    const seen: string[] = ((window as unknown as { seen: string[] }).seen = []);
    const add = EventTarget.prototype.addEventListener;
    EventTarget.prototype.addEventListener = function (type: string, ...rest: unknown[]) {
      const passive = (rest[1] as AddEventListenerOptions | undefined)?.passive === true;
      if (/^(wheel|mousewheel|touchstart|touchmove)$/.test(type) && !passive) seen.push(type);
      return (add as (...a: unknown[]) => void).call(this, type, ...rest);
    };
  });
  await page.goto('/');
  // Checked before any interaction: Playwright adds its own touch listeners when it clicks or hovers.
  await page.waitForTimeout(500);
  expect(await page.evaluate(() => (window as unknown as { seen: string[] }).seen)).toEqual([]);
  expect(await page.locator('[data-story]').evaluate((e) => e.clientHeight <= Math.max(innerHeight, 620) + 1)).toBe(true);
  expect(await page.locator('.stage').evaluate((e) => getComputedStyle(e).position)).toBe('relative');

  // Wheel over the headline: the page moves, the terminal does not.
  await page.locator('h1').hover();
  await page.mouse.wheel(0, 300);
  await expect.poll(() => pageY(page)).toBeGreaterThan(200);
  expect(await termY(page)).toBe(0);
  await expect(layer(page, 'scan')).toBeVisible();

  // Wheel over the terminal: the terminal moves, the page stays.
  await page.evaluate(() => scrollTo({ top: 0, behavior: 'instant' }));
  await page.locator('.tview').hover();
  await page.mouse.wheel(0, 200);
  await expect.poll(() => termY(page)).toBeGreaterThan(100);
  expect(await pageY(page)).toBe(0);

  // At the end of the terminal the browser hands the scroll back to the page.
  await storyAt(page, 1);
  await page.mouse.move(0, 0);
  await page.waitForTimeout(400);
  await page.locator('.tview').hover();
  await page.mouse.wheel(0, 300);
  await expect.poll(() => pageY(page)).toBeGreaterThan(0);

  expect(await page.locator('.tview').evaluate((v) => [getComputedStyle(v).touchAction, getComputedStyle(v).overscrollBehaviorY])).toEqual(['auto', 'auto']);
});

test('the room: the doors follow the terminal, can be pressed, and the count tells the truth', async ({ page }) => {
  const errors = watch(page);
  await page.goto('/');
  const shut = () => page.locator('.door').evaluateAll((d) => d.filter((x) => x.getAttribute('aria-pressed') === 'true').map((x) => (x as HTMLElement).dataset.door));
  const tally = page.locator('[data-tally]');
  await expect(tally).toHaveText('4 of 4 doors open');
  await storyAt(page, 0.55); // fix
  await expect.poll(shut).toEqual(['6379', '3306', '8080', '9000']);
  await expect(tally).toHaveText('0 of 4 doors open');
  await storyAt(page, 0.76); // undo
  await expect.poll(shut).toEqual([]);
  await storyAt(page, 0.95); // close door: only db
  await expect.poll(shut).toEqual(['3306']);
  await storyAt(page, 0);
  await expect.poll(shut).toEqual([]);
  const cache = page.getByRole('button', { name: /^Close :6379 ?cache$/ });
  await cache.focus();
  await page.keyboard.press('Enter');
  await expect(cache).toHaveAttribute('aria-pressed', 'true');
  await expect(cache).toContainText('127.0.0.1:6379');
  await expect(tally).toHaveText('3 of 4 doors open');
  expect(errors).toEqual([]);
});

test('close door is labelled as coming from tests', async ({ page }) => {
  await page.goto('/');
  await storyAt(page, 0.95);
  const src = layer(page, 'door').locator('.src');
  await expect(src).toBeVisible();
  await expect(src).toHaveText("From kage's tests, not run on a real machine");
  await expect(layer(page, 'door').locator('.ln.ipt').first()).toContainText('iptables -w -I DOCKER-USER');
});

test('Spanish page at /es/ with a visible switch', async ({ page }) => {
  const errors = watch(page);
  await page.goto('/');
  await page.locator('.lang a[hreflang="es"]').click();
  await expect(page).toHaveURL(/\/es\/$/);
  await expect(page.locator('html')).toHaveAttribute('lang', 'es');
  await expect(page.locator('h1')).toHaveText('Este compose dejó cuatro puertas abiertas.');
  await expect(layer(page, 'scan').locator('.ln.grade')).toHaveText('Nota F  0/100');
  await expect(page.locator('.lang a[aria-current="page"]')).toHaveText('ES');
  await expect(page.locator('.lang a[hreflang="en"]')).toBeVisible();
  await expect(page.locator('#rules h3').first()).toHaveText('Puerto de base de datos abierto en todas las interfaces');
  for (const s of ['fix', 'undo', 'door']) await expect(layer(page, s).locator('.src')).toContainText('en inglés', { useInnerText: false });
  expect(errors).toEqual([]);
});

test.describe('reduced motion', () => {
  test.use({ reducedMotion: 'reduce' });
  test('shows every session resolved and static', async ({ page }) => {
    const errors = watch(page);
    await page.goto('/');
    for (const s of ['scan', 'fix', 'undo', 'door']) await expect(layer(page, s)).toBeVisible();
    expect(await page.locator('.stage').evaluate((e) => getComputedStyle(e).position)).toBe('relative');
    await expect(page.locator('.tabs')).toBeHidden(); // no tab bar that looks clickable in the static stack
    await expect(page.locator('.shint')).toBeHidden();
    expect(await page.locator('.tview').evaluate((v) => v.scrollHeight - v.clientHeight)).toBeLessThanOrEqual(1);
    await expect(layer(page, 'scan').locator('.ln').last()).toBeVisible();
    const anims = await page.evaluate(() => document.getAnimations().length);
    expect(anims).toBe(0);
    const door = layer(page, 'door').locator('.src');
    await door.scrollIntoViewIfNeeded();
    await expect(door).toBeVisible();
    await expect(door).toHaveText("From kage's tests, not run on a real machine");
    expect(await page.locator('.hero-kage .m-alert').evaluate((e) => getComputedStyle(e).opacity)).toBe('1');
    expect(errors).toEqual([]);
  });
});

for (const path of ['/', '/es/']) {
  test(`no horizontal scroll at 375 px on ${path}`, async ({ page }) => {
    await page.goto(path);
    for (const p of [0, 0.5, 1]) {
      await storyAt(page, p);
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
    }
    await page.evaluate(() => scrollTo(0, document.body.scrollHeight));
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
    // main clips overflow, so also check that no content box pokes past the edge and gets cut.
    // Kage's bleed is intentional, and code inside a scrolling <pre> scrolls in its own box.
    const cut = await page.evaluate(() =>
      [...document.querySelectorAll('body *')]
        .filter((e) => !e.closest('.hero-kage, pre'))
        .filter((e) => e.getBoundingClientRect().right > innerWidth + 0.5)
        .map((e) => e.tagName + '.' + e.className),
    );
    expect(cut).toEqual([]);
  });

  // Two resting states: motion on, scrolled to the end (every rule row has risen in and the story
  // shows close door), and reduced motion (all four sessions static). Mid-animation rows are
  // faded on purpose, so they are not a resting state to measure contrast on.
  for (const reducedMotion of ['no-preference', 'reduce'] as const) test.describe(() => {
    test.use({ reducedMotion });
    test(`axe finds no serious violations on ${path} (${reducedMotion})`, async ({ page }) => {
      await page.goto(path);
      await page.waitForTimeout(2600); // the scan has finished printing
      await page.evaluate(() => scrollTo(0, document.body.scrollHeight));
      await page.waitForTimeout(300);
      // A section still skipped by content-visibility reports boxes that overflow onto the next one, which now has
      // another background: lay everything out, as the reader sees it.
      await page.evaluate(() => document.querySelectorAll<HTMLElement>('main > section, footer').forEach((e) => e.style.setProperty('content-visibility', 'visible')));
      const r = await new AxeBuilder({ page }).analyze();
      const bad = r.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)).toEqual([]);
    });
  });
}

test('copy button puts the command on the clipboard', async ({ page, context }) => {
  const errors = watch(page);
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await page.goto('/');
  const btn = page.locator('#install [data-copy]').nth(1);
  await btn.scrollIntoViewIfNeeded();
  await btn.click();
  await expect(btn).toHaveText('Copied');
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('sh scripts/install.sh --from-dir dist');
  await expect(btn).toHaveText('Copy', { timeout: 3000 });
  expect(errors).toEqual([]);
});

test('the rules come from rules.yaml, sorted by severity, and Kage follows them', async ({ page }) => {
  await page.goto('/');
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

test('placeholders do not look real: no link to Compose City or the unpublished repo', async ({ page }) => {
  for (const path of ['/', '/es/']) {
    await page.goto(path);
    await expect(page.locator('a[href*="compose-city"], a[href*="github.com/kagebit"]')).toHaveCount(0);
    await expect(page.locator('#install code', { hasText: 'scripts/install.sh' }).first()).toBeVisible();
    expect(await page.content()).not.toContain('TODO');
  }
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
