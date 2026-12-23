// Parses src/fixtures/terminal.txt (written by scripts/gen-terminal.sh, never by hand) into
// sessions of classified lines. The page renders only what this returns: no line is invented.

export type Kind =
  | 'cmd' | 'out' | 'grade' | 'sev' | 'tgt' | 'why' | 'hint' | 'blank'
  | 'path' | 'del' | 'add' | 'ok' | 'cmt' | 'ipt';
export type Sev = 'CRIT' | 'HIGH' | 'MED' | 'LOW';

export interface Line { kind: Kind; text: string; sev?: Sev; rule?: string }
export interface Session { name: string; source: string; fromTests: boolean; lines: Line[] }
export interface Fixture { version: string; sessions: Session[] }

const HEADER = /^### (.+?) {2}\[source: (.+)\]$/;
const FINDING = /^ (CRIT|HIGH|MED|LOW) +(R\d+) +(.+)$/;
const DETAIL: Kind[] = ['tgt', 'why', 'hint'];

export function parseFixture(raw: string): Fixture {
  const rows = raw.replace(/\r\n/g, '\n').split('\n');
  const version = /^# kage(?:ctl)? (\S+) /.exec(rows[0] ?? '')?.[1];
  if (!version) throw new Error('terminal fixture: first line must be "# kagectl <version> ..."');
  const sessions: Session[] = [];
  let cur: Session | undefined;
  let detail = -1; // index into DETAIL after a finding header, -1 outside a finding
  for (const row of rows.slice(1)) {
    const h = HEADER.exec(row);
    if (h) {
      cur = { name: h[1], source: h[2], fromTests: h[2].includes('from tests'), lines: [] };
      sessions.push(cur);
      detail = -1;
      continue;
    }
    if (!cur) {
      if (row.trim()) throw new Error(`terminal fixture: text before the first session: ${row}`);
      continue;
    }
    const f = FINDING.exec(row);
    if (f) {
      cur.lines.push({ kind: 'sev', sev: f[1] as Sev, rule: f[2], text: f[3] });
      detail = 0;
      continue;
    }
    if (detail >= 0 && row.startsWith('           ')) {
      cur.lines.push({ kind: DETAIL[Math.min(detail, DETAIL.length - 1)], text: row.trim() });
      detail++;
      continue;
    }
    detail = -1;
    cur.lines.push({ kind: classify(row), text: row.startsWith('$ ') ? row.slice(2) : row });
  }
  // Trailing blank lines of each session are layout, not output.
  for (const s of sessions) while (s.lines.at(-1)?.kind === 'blank') s.lines.pop();
  if (sessions.length === 0) throw new Error('terminal fixture: no sessions');
  return { version, sessions };
}

function classify(row: string): Kind {
  if (!row.trim()) return 'blank';
  if (row.startsWith('$ ')) return 'cmd';
  if (/^(Grade|Nota) [A-F] /.test(row)) return 'grade';
  if (/^~\/\S+:\d+$/.test(row)) return 'path';
  if (/^-\s/.test(row)) return 'del';
  if (/^\+\s/.test(row)) return 'add';
  if (/^(Written|Restored)\b/.test(row)) return 'ok';
  if (row.startsWith('#')) return 'cmt';
  if (row.startsWith('iptables ')) return 'ipt';
  return 'out';
}

export type Step = 'scan' | 'fix' | 'undo' | 'door';
export const STEPS: Step[] = ['scan', 'fix', 'undo', 'door'];

/** The four sessions the hero plays, in order; the scan in the page's language. */
export function storySessions(fx: Fixture, lang: 'en' | 'es'): Record<Step, Session> {
  const find = (test: (n: string) => boolean, what: string) => {
    const s = fx.sessions.find((x) => test(x.name));
    if (!s) throw new Error(`terminal fixture: no ${what} session`);
    return s;
  };
  return {
    scan: find((n) => n.startsWith('scan') && n.includes('--lang es') === (lang === 'es'), `scan (${lang})`),
    fix: find((n) => n.startsWith('fix'), 'fix'),
    undo: find((n) => n.startsWith('undo'), 'undo'),
    door: find((n) => n.startsWith('guard: Close door'), 'close door'),
  };
}

export interface Door { service: string; port: string; bound: string }
/** The doors of the hero: read from the real `fix` session (one -/+ pair per port) and the services it names. */
export function doors(fix: Session): Door[] {
  const bound = fix.lines.filter((l) => l.kind === 'add').map((l) => /"([\d.]+:\d+):\d+"/.exec(l.text)?.[1] ?? '');
  const services = fix.lines.flatMap((l) => /up -d (.+)$/.exec(l.text)?.[1].split(' ') ?? []);
  if (!bound.length || bound.length !== services.length || bound.includes('')) throw new Error('terminal fixture: the fix session does not name its doors');
  return bound.map((b, i) => ({ service: services[i], port: b.split(':')[1], bound: b }));
}
