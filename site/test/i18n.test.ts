import { describe, expect, it } from 'vitest';
import { fill, ui } from '../src/i18n';

// Every key path, with array lengths, so a missing or extra string in one language fails.
function shape(v: unknown, path = ''): string[] {
  if (Array.isArray(v)) return [`${path}[${v.length}]`, ...v.flatMap((x, i) => shape(x, `${path}[${i}]`))];
  if (v && typeof v === 'object') return Object.entries(v).flatMap(([k, x]) => shape(x, path ? `${path}.${k}` : k));
  return [`${path}:${typeof v}`];
}
function strings(v: unknown): string[] {
  if (typeof v === 'string') return [v];
  if (v && typeof v === 'object') return Object.values(v).flatMap(strings);
  return [];
}

describe('i18n', () => {
  it('EN and ES have the same keys and list lengths', () => {
    expect(shape(ui.es)).toEqual(shape(ui.en));
  });

  it('no string is empty, and placeholders match between languages', () => {
    const en = strings(ui.en);
    const es = strings(ui.es);
    for (const s of [...en, ...es]) expect(s.trim()).not.toBe('');
    const ph = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort().join();
    en.forEach((s, i) => expect(ph(es[i]), s).toBe(ph(s)));
  });

  it('keeps the close-door label that says where that output comes from', () => {
    expect(ui.en.hero.src.door).toBe("From kage's tests, not run on a real machine");
    expect(ui.es.hero.src.door).toMatch(/tests de kage/);
  });

  it('fill replaces known placeholders only', () => {
    expect(fill('a {x} {y}', { x: 1 })).toBe('a 1 {y}');
  });
});
