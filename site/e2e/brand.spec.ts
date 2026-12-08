// kagebit brand B · Sello (manual: _hq/design/marca-nueva): logo as SVG, the two brand typefaces served from this
// site, the icon set, and no violet outside pulse. Runs against the production build.
import { expect, test } from '@playwright/test';

const PAGES = ['/', '/es/'];
const SEAL = { light: 'rgb(200, 16, 46)', dark: 'rgb(255, 59, 92)' };
// previous palette's violets (--kg-kage, --kg-kage-ink, --kg-kage-soft) and cream paper
const BANNED = ['rgb(124, 92, 255)', 'rgb(91, 61, 240)', 'rgb(169, 155, 255)', 'rgb(244, 239, 230)'];

for (const path of PAGES) {
  test(`${path}: the header logo is the brand SVG, big enough; the footer has the wordmark`, async ({ page }) => {
    await page.goto(path);
    const logo = page.locator('header svg.logo-horizontal').first();
    await expect(logo).toHaveAttribute('aria-label', 'kagebit');
    expect((await logo.boundingBox())!.width).toBeGreaterThanOrEqual(96);
    expect(Object.values(SEAL)).toContain(await logo.locator('.seal').evaluate((e) => getComputedStyle(e).fill));
    const word = page.locator('svg.logo-wordmark');
    await expect(word).toHaveCount(1);
    expect((await word.boundingBox())!.width).toBeGreaterThanOrEqual(72);
  });

  test(`${path}: Hanken Grotesk and JetBrains Mono only, from this site; no violet or cream; no outside request`, async ({ page, baseURL }) => {
    const outside: string[] = [];
    page.on('request', (r) => { if (!r.url().startsWith(baseURL!) && !/^(data|blob):/.test(r.url())) outside.push(r.url()); });
    await page.goto(path);
    const r = await page.evaluate(async (banned) => {
      await document.fonts.ready;
      const used = new Set<string>();
      const bad: string[] = [];
      for (const e of document.querySelectorAll('body *')) {
        if (e.closest('svg.kage, svg.logo, canvas')) continue; // Kage's own colours live in his SVG; the logo has its own test
        const s = getComputedStyle(e);
        used.add(s.fontFamily.split(',')[0].replace(/["']/g, '').trim());
        for (const c of [s.color, s.backgroundColor, s.borderTopColor, s.outlineColor]) if (banned.includes(c)) bad.push(`${e.tagName}.${e.getAttribute('class') ?? ''} ${c}`);
      }
      return { fonts: [...used].sort(), faces: [...new Set([...document.fonts].map((f) => f.family.replace(/"/g, '')))].sort(), bad };
    }, BANNED);
    expect(r.faces).toEqual(['Hanken Grotesk', 'JetBrains Mono']);
    for (const f of r.fonts) expect(['Hanken Grotesk', 'JetBrains Mono']).toContain(f);
    expect(r.bad).toEqual([]);
    expect(outside).toEqual([]);
  });
}

test('favicon, avatar and social image are the brand files and are linked', async ({ page, request }) => {
  await page.goto('/');
  await expect(page.locator('link[rel="icon"][type="image/svg+xml"]')).toHaveAttribute('href', '/favicon.svg');
  await expect(page.locator('link[rel="apple-touch-icon"]')).toHaveAttribute('href', '/apple-touch-icon.png');
  await expect(page.locator('meta[property="og:image"]')).toHaveAttribute('content', '/social.png');
  for (const url of ['/favicon.svg', '/favicon.ico', '/favicon-32.png', '/apple-touch-icon.png', '/icon-512.png', '/avatar.svg', '/social.png', '/licenses/hanken-grotesk-OFL.txt', '/licenses/jetbrains-mono-OFL.txt'])
    expect((await request.get(url)).status(), url).toBe(200);
});
