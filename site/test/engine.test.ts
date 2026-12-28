import { describe, expect, it } from 'vitest';
import { scan } from '../src/engine/scan';
import { fixCompose } from '../src/engine/fix';

const compose = 'services:\n  db:\n    image: mariadb:11\n    ports:\n      - "3306:3306"\n';

describe('the checker on the landing page', () => {
  it('finds the open database port and closes it', () => {
    const before = scan(compose);
    expect(before.findings.map((f) => f.ruleID)).toContain('R1');
    const { fixed } = fixCompose(compose, before);
    expect(fixed).toContain('"127.0.0.1:3306:3306"');
    expect(scan(fixed).findings.map((f) => f.ruleID)).not.toContain('R1');
  });
});
