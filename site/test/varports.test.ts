import { describe, expect, it } from 'vitest';
import { scan } from '../src/engine/scan';
import { fixCompose } from '../src/engine/fix';

const one = (port: string) => scan(`services:\n  db:\n    image: postgres:16\n    ports:\n      - ${port}\n`);

describe('a port set by a variable', () => {
  it('counts as open, and is left for a person to fix', () => {
    const report = one('"${DB_PORT}:5432"');
    expect(report.findings.map((f) => f.ruleID)).toContain('R1');
    expect(report.warnings).toEqual([]);
    const fix = fixCompose('', report);
    expect(fix.diff).toEqual([]);
    expect(fix.manual).toContainEqual({ service: 'db', port: 5432 });
  });

  it('stays unread when the address is a variable', () => {
    const report = one('"${BIND:-127.0.0.1}:5432:5432"');
    expect(report.findings.map((f) => f.ruleID)).not.toContain('R1');
    expect(report.warnings).toHaveLength(1);
  });

  it('keeps a loopback address safe', () => {
    expect(one('"127.0.0.1:${DB_PORT}:5432"').findings.map((f) => f.ruleID)).not.toContain('R1');
  });
});
