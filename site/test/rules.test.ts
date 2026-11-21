import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { parse } from 'yaml';
import { loadRules, SEVERITIES } from '../src/lib/rules';

// The scanner's own file: the page must follow it, never a hand-copied list.
const raw = readFileSync(new URL('../../rules/rules.yaml', import.meta.url), 'utf8');
const doc = parse(raw) as { severities: Record<string, number>; rules: { id: string; severity: string; title: { en: string; es: string } }[] };
const set = loadRules(raw);

describe('rules generated from rules/rules.yaml', () => {
  it('has every rule of the YAML, R1 to R10, with its texts and severity', () => {
    expect(set.rules.map((r) => r.id).sort()).toEqual(doc.rules.map((r) => r.id).sort());
    expect(set.rules).toHaveLength(10);
    for (const r of doc.rules) {
      const got = set.rules.find((x) => x.id === r.id)!;
      expect(got.severity).toBe(r.severity);
      expect(got.title).toEqual(r.title);
      expect(got.penalty).toBe(doc.severities[r.severity]);
    }
  });

  it('sorts by severity, then by rule number', () => {
    const order = set.rules.map((r) => SEVERITIES.indexOf(r.severity));
    expect(order).toEqual([...order].sort((a, b) => a - b));
    expect(set.rules.map((r) => r.id)).toEqual(['R1', 'R2', 'R3', 'R4', 'R5', 'R6', 'R7', 'R8', 'R9', 'R10']);
  });

  it('marks only the rules kagectl fix can rewrite', () => {
    expect(set.rules.filter((r) => r.autofix).map((r) => r.id)).toEqual(['R1', 'R4']);
  });

  it('follows a change in the YAML', () => {
    const changed = raw.replace('id: R10\n    check: no_restart_policy\n    severity: low', 'id: R10\n    check: no_restart_policy\n    severity: critical');
    expect(changed).not.toBe(raw);
    const r = loadRules(changed).rules;
    expect(r.map((x) => x.id).slice(0, 4)).toEqual(['R1', 'R2', 'R3', 'R10']);
  });

  it('rejects an unknown severity or a missing translation', () => {
    expect(() => loadRules(raw.replace('severity: medium', 'severity: huge'))).toThrow(/severity/);
    expect(() => loadRules(raw.replace('es: "Sin healthcheck"', ''))).toThrow(/title/);
  });
});
