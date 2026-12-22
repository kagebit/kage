import { readFileSync } from 'node:fs';
import { describe, expect, test } from 'vitest';
import { withPolicy } from '../scripts/docs-csp.mjs';
import { isOwn } from '../scripts/obfuscate.mjs';

const load = (file: string) =>
  new Function(`${readFileSync(new URL(`../deploy/${file}`, import.meta.url), 'utf8')}; return handler;`)() as (event: unknown) => any;
const request = load('viewer-request.js');
const ask = (uri: string, ua: string | null) =>
  request({ request: { uri, headers: ua === null ? {} : { 'user-agent': { value: ua } } } });
const browser = 'Mozilla/5.0 (X11; Linux x86_64) Chrome/140 Safari/537.36';

describe('edge functions', () => {
  test('a browser gets the page, folders resolve to index.html', () => {
    expect(ask('/', browser).uri).toBe('/index.html');
    expect(ask('/es', browser).uri).toBe('/es/index.html');
    expect(ask('/social.png', browser).uri).toBe('/social.png');
  });
  test('empty and crawler user agents get 403, but may read robots.txt', () => {
    for (const ua of [null, '', 'Mozilla/5.0 (compatible; GPTBot/1.2)', 'CCBot/2.0']) expect(ask('/', ua).statusCode).toBe(403);
    expect(ask('/robots.txt', 'CCBot/2.0').uri).toBe('/robots.txt');
  });
  test('scripts get 403 on pages, not on files', () => {
    expect(ask('/es/', 'python-requests/2.31').statusCode).toBe(403);
    expect(ask('/', 'curl/8.14.1').statusCode).toBe(403);
    expect(ask('/social.png', 'curl/8.14.1').uri).toBe('/social.png');
  });
  test('the trap answers with decoy data', () => {
    const r = ask('/internal-data-map', browser);
    expect(JSON.parse(r.body).data.nodes).toHaveLength(8);
  });
  test('robots.txt forbids the trap and the crawlers', () => {
    const robots = readFileSync(new URL('../public/robots.txt', import.meta.url), 'utf8');
    expect(robots).toContain('User-agent: GPTBot\nDisallow: /\n');
    expect(robots).toContain('Disallow: /internal-data-map');
  });
  test('responses carry the headers', () => {
    const out = load('viewer-response.js')({ response: { headers: {} } });
    expect(out.headers['x-robots-tag'].value).toBe('noai, noimageai, noarchive');
  });
});

test('only our own chunks are obfuscated', () => {
  expect(isOwn(['/x/src/scripts/page.ts'])).toBe(true);
  expect(isOwn(['/x/src/scripts/globe.ts', '/x/node_modules/cobe/dist/index.esm.js'])).toBe(false);
  expect(isOwn(['/x/node_modules/@astrojs/starlight/a.ts'])).toBe(false);
});

test('the docs CSP goes after the charset, which must stay within the first 1024 bytes', () => {
  const out = withPolicy('<html><head><meta charset="utf-8"/><title>x</title></head></html>');
  expect(out).toContain('<head><meta charset="utf-8"/><meta http-equiv="Content-Security-Policy"');
});

describe('cloudflare pages middleware and _headers', () => {
  const call = async (path: string, ua: string | null) => {
    const { onRequest } = await import('../functions/_middleware.js');
    const headers: Record<string, string> = ua === null ? {} : { 'user-agent': ua };
    return onRequest({
      request: new Request(`https://kage.kagebit.qzz.io${path}`, { headers }),
      next: async () => new Response('ok', { status: 200 }),
    });
  };
  test('allows browsers and robots.txt, blocks AI bots and scripts on pages, serves decoy on trap', async () => {
    expect((await call('/', browser)).status).toBe(200);
    expect((await call('/robots.txt', 'CCBot/2.0')).status).toBe(200);
    expect((await call('/', null)).status).toBe(403);
    expect((await call('/', 'GPTBot/1.2')).status).toBe(403);
    expect((await call('/es/', 'curl/8.14.1')).status).toBe(403);
    expect((await call('/social.png', 'curl/8.14.1')).status).toBe(200);
    const trap = await call('/internal-data-map', browser);
    expect(trap.status).toBe(200);
    expect((await trap.json()).data.nodes).toHaveLength(8);
  });
  test('public/_headers sets frame-ancestors, X-Robots-Tag, and immutable /_astro/*', () => {
    const h = readFileSync(new URL('../public/_headers', import.meta.url), 'utf8');
    expect(h).toContain("Content-Security-Policy: frame-ancestors 'none'");
    expect(h).toContain('X-Robots-Tag: noai, noimageai, noarchive');
    expect(h).toMatch(/\/_astro\/\*\r?\n\s+! Cache-Control\r?\n\s+Cache-Control: public, max-age=31536000, immutable/);
  });
});
