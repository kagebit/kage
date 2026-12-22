// Adds a Content-Security-Policy <meta> to every built docs page (dist/docs/**, dist/es/docs/**, 404).
// The landing keeps its own strict policy (src/layouts/Base.astro) and is not touched.
// Starlight inlines a few small scripts (theme before first paint, sidebar state) and Pagefind
// compiles WebAssembly, so the docs policy adds exactly: sha256 hashes of those inline scripts and
// styles, and 'wasm-unsafe-eval'. No 'unsafe-inline', no third-party origin.
// Usage (after astro build): node scripts/docs-csp.mjs [dist]
import { createHash } from 'node:crypto';
import { readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import path from 'node:path';

const dist = process.argv[2] ?? 'dist';
const sha = (s) => `'sha256-${createHash('sha256').update(s, 'utf8').digest('base64')}'`;

function* html(dir) {
  for (const name of readdirSync(dir)) {
    const p = path.join(dir, name);
    if (statSync(p).isDirectory()) yield* html(p);
    else if (name.endsWith('.html')) yield p;
  }
}

const docsPage = (p) => {
  const rel = path.relative(dist, p).split(path.sep).join('/');
  return rel.startsWith('docs/') || rel.startsWith('es/docs/') || rel === '404.html';
};

export function policy(page) {
  const scripts = [...page.matchAll(/<script(?![^>]*\ssrc=)[^>]*>([\s\S]*?)<\/script>/g)].map((m) => sha(m[1]));
  const styles = [...page.matchAll(/<style[^>]*>([\s\S]*?)<\/style>/g)].map((m) => sha(m[1]));
  // Starlight and Expressive Code set CSS variables in style="" attributes (--depth, --sl-icon-size,
  // token colours). 'unsafe-hashes' lets exactly those values through, each by its hash; any other
  // inline style stays blocked. The attribute values are HTML-unescaped before hashing.
  const unescape = (s) => s
    .replace(/&#x([0-9a-f]+);/gi, (_, h) => String.fromCodePoint(parseInt(h, 16)))
    .replace(/&#(\d+);/g, (_, n) => String.fromCodePoint(Number(n)))
    .replaceAll('&quot;', '"').replaceAll('&lt;', '<').replaceAll('&gt;', '>').replaceAll('&amp;', '&');
  const attrs = [...page.matchAll(/\sstyle="([^"]*)"/g)].map((m) => sha(unescape(m[1])));
  const uniq = (a) => [...new Set(a)].join(' ');
  return [
    "default-src 'self'",
    `script-src 'self' 'wasm-unsafe-eval' ${uniq(scripts)}`.trim(),
    `style-src 'self' ${attrs.length ? "'unsafe-hashes' " : ''}${uniq([...styles, ...attrs])}`.trim(),
    "img-src 'self' data:",
    "font-src 'self'",
    "connect-src 'self'",
    "object-src 'none'",
    "base-uri 'none'",
    "form-action 'none'",
    "frame-src 'none'",
    "manifest-src 'self'",
  ].join('; ');
}

// The policy goes right after <meta charset>: it is long, and the charset must stay in the first 1024 bytes.
export function withPolicy(page) {
  const meta = `<meta http-equiv="Content-Security-Policy" content="${policy(page)}">`;
  const after = /<meta charset="utf-8"\s*\/?>/i.test(page) ? /<meta charset="utf-8"\s*\/?>/i : /<head>/;
  return page.replace(after, (tag) => tag + meta);
}

if (import.meta.url === `file://${process.argv[1]}`) {
  let n = 0;
  for (const p of html(dist)) {
    if (!docsPage(p)) continue;
    let page = readFileSync(p, 'utf8');
    if (page.includes('http-equiv="Content-Security-Policy"')) throw new Error(`${p} already has a CSP`);
    writeFileSync(p, withPolicy(page));
    n++;
  }
  if (n === 0) throw new Error('no docs page found: did astro build run?');
  console.log(`docs-csp: policy added to ${n} pages`);
}
