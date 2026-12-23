import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { doors, parseFixture, storySessions, STEPS } from '../src/lib/terminal';

const raw = readFileSync(new URL('../src/fixtures/terminal.txt', import.meta.url), 'utf8');
const fx = parseFixture(raw);

describe('terminal fixture parser', () => {
  it('reads the version and every session, in file order', () => {
    expect(fx.version).toMatch(/^v\d+\.\d+\.\d+/);
    expect(fx.sessions.map((s) => s.name.split(' ')[0])).toEqual(['scan', 'scan', 'fix', 'undo', 'guard:']);
  });

  it('loses no non-blank line of the fixture', () => {
    const body = raw.split('\n').slice(1).filter((l) => l.trim() && !l.startsWith('### '));
    const parsed = fx.sessions.flatMap((s) => s.lines).filter((l) => l.kind !== 'blank');
    expect(parsed).toHaveLength(body.length);
  });

  it('splits findings into severity, rule, target, why and hint', () => {
    const scan = storySessions(fx, 'en').scan;
    const sev = scan.lines.filter((l) => l.kind === 'sev');
    expect(sev.map((l) => l.rule)).toEqual(['R1', 'R2', 'R3', 'R6', 'R4', 'R7', 'R8', 'R9', 'R10']);
    expect(sev[0]).toMatchObject({ sev: 'CRIT', text: 'Database port open to every interface' });
    const i = scan.lines.indexOf(sev[0]);
    expect(scan.lines.slice(i + 1, i + 4).map((l) => l.kind)).toEqual(['tgt', 'why', 'hint']);
    expect(scan.lines.find((l) => l.kind === 'grade')?.text).toBe('Grade F  0/100');
    expect(scan.lines[0]).toEqual({ kind: 'cmd', text: 'kagectl scan --file compose.yml' });
  });

  it('picks the scan in the page language and keeps fix, undo, close door in order', () => {
    const es = storySessions(fx, 'es');
    expect(es.scan.lines.find((l) => l.kind === 'grade')?.text).toBe('Nota F  0/100');
    expect(STEPS.map((s) => storySessions(fx, 'en')[s].name.split(' ')[0])).toEqual(['scan', 'fix', 'undo', 'guard:']);
  });

  it('classifies the fix diff and marks only close door as coming from tests', () => {
    const { fix, door, undo } = storySessions(fx, 'en');
    expect(fix.lines.filter((l) => l.kind === 'del')).toHaveLength(4);
    expect(fix.lines.filter((l) => l.kind === 'add')).toHaveLength(4);
    expect(door.fromTests).toBe(true);
    expect(door.lines.filter((l) => l.kind === 'ipt').length).toBeGreaterThan(0);
    expect([fix, undo, storySessions(fx, 'en').scan].some((s) => s.fromTests)).toBe(false);
  });

  it('rejects a file that is not a fixture', () => {
    expect(() => parseFixture('hello\n')).toThrow();
    expect(() => parseFixture('# kage v1.0.0 · x\nstray\n')).toThrow();
  });
});

describe('the doors of the hero', () => {
  it('are the four ports the real fix session closes, each with its service', () => {
    const fix = storySessions(fx, 'en').fix;
    expect(doors(fix)).toEqual([
      { service: 'cache', port: '6379', bound: '127.0.0.1:6379' },
      { service: 'db', port: '3306', bound: '127.0.0.1:3306' },
      { service: 'nextcloud', port: '8080', bound: '127.0.0.1:8080' },
      { service: 'portainer', port: '9000', bound: '127.0.0.1:9000' },
    ]);
    expect(() => doors({ ...fix, lines: fix.lines.slice(0, 4) })).toThrow(/doors/);
  });
});
