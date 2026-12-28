import { readFileSync, readdirSync, statSync } from 'node:fs';
import path from 'node:path';
import { describe, expect, it } from 'vitest';
import { policy } from '../scripts/docs-csp.mjs';

const here = (p: string) => new URL(`../${p}`, import.meta.url).pathname;

// The one address the site publishes: a project alias, never a personal mailbox.
const ALIAS = 'kagebit.factoid863@aleeas.com';

describe('security.txt (RFC 9116)', () => {
  const txt = readFileSync(here('public/.well-known/security.txt'), 'utf8');
  it('has a https Contact and an Expires less than a year ahead', () => {
    expect(txt).toMatch(/^Contact: mailto:kagebit\.factoid863@aleeas\.com$/m);
    const expires = new Date(/^Expires: (.+)$/m.exec(txt)![1]!);
    const days = (expires.getTime() - Date.now()) / 86_400_000;
    expect(days).toBeGreaterThan(30); // renew before it gets close
    expect(days).toBeLessThan(366);
  });
  it('carries no email address but the public alias', () => expect(txt.replace(`mailto:${ALIAS}`, '')).not.toMatch(/@|mailto:/));
});

describe('docs CSP', () => {
  it('hashes inline scripts, styles and style attributes; never unsafe-inline', () => {
    const p = policy('<head><script>a()</script><style>b{}</style></head><div style="--depth: 0;"></div>');
    expect(p).toContain("'wasm-unsafe-eval'");
    expect(p).toContain("'unsafe-hashes'");
    expect(p.match(/'sha256-/g)).toHaveLength(3);
    expect(p).not.toContain('unsafe-inline');
  });
});

describe('docs content', () => {
  const root = here('src/content/docs');
  const files = (dir: string): string[] =>
    readdirSync(dir).flatMap((n) => (statSync(path.join(dir, n)).isDirectory() ? files(path.join(dir, n)) : [path.join(dir, n)]));
  const en = files(path.join(root, 'docs')).map((f) => path.relative(path.join(root, 'docs'), f)).sort();
  const es = files(path.join(root, 'es', 'docs')).map((f) => path.relative(path.join(root, 'es', 'docs'), f)).sort();
  it('has the same pages in English and Spanish', () => expect(es).toEqual(en));
  it.each([...en.map((f) => path.join(root, 'docs', f)), ...es.map((f) => path.join(root, 'es', 'docs', f))])(
    '%s has no personal data or local paths',
    (f) => expect(readFileSync(f, 'utf8').replaceAll(ALIAS, '')).not.toMatch(/\/home\/[a-z]|C:\\Users|~\/kagebit|@[a-z0-9-]+\.(com|me|es|net|org)\b/i),
  );
});
