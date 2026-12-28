// Copied from compose-city/src/lib: kagectl's scan and fix, in the browser.
// kage's bind_loopback fix, applied to the text: each exposed short-syntax port is rewritten in place
// to 127.0.0.1, using the source range the parser recorded. Comments, order and quotes are kept.
import type { Report } from './types';

export interface DiffLine {
  service: string;
  before: string;
  after: string;
}

export interface FixResult {
  fixed: string;
  diff: DiffLine[];
  /** Ports kage would fix that are written in long syntax: shown as advice, not rewritten. */
  manual: { service: string; port: number }[];
}

/** "3306:3306" → "127.0.0.1:3306:3306", keeping ranges and /udp. */
function loopbackSpec(raw: string): string {
  const slash = raw.indexOf('/');
  const proto = slash < 0 ? '' : raw.slice(slash);
  let spec = slash < 0 ? raw : raw.slice(0, slash);
  if (spec.startsWith('[')) spec = spec.slice(spec.indexOf(']') + 2);
  const parts = spec.split(':');
  const [host, container] = parts.length === 1 ? [parts[0], parts[0]] : parts.slice(-2);
  return `127.0.0.1:${host}:${container}${proto}`;
}

export function fixCompose(text: string, report: Report): FixResult {
  const edits = new Map<number, { end: number; line: DiffLine }>();
  const manual: FixResult['manual'] = [];
  for (const f of report.findings) {
    if (f.autofix !== 'bind_loopback' || !f.port) continue;
    const { range, raw } = f.port;
    if (!range || !raw) {
      const port = f.port.hostPort || f.port.containerPort;
      if (!manual.some((m) => m.service === f.service && m.port === port)) manual.push({ service: f.service, port });
      continue;
    }
    if (edits.has(range[0])) continue; // a range expands to several ports from one entry
    const before = text.slice(range[0], range[1]);
    // A bare number (- 6379) becomes a quoted string: a plain 127.0.0.1:… scalar would be fine,
    // but quoting matches how compose files usually write ports.
    const quote = before[0] === '"' || before[0] === "'" ? before[0] : /^\d+$/.test(before) ? '"' : '';
    edits.set(range[0], { end: range[1], line: { service: f.service, before, after: quote + loopbackSpec(raw) + quote } });
  }
  let fixed = text;
  for (const [start, { end, line }] of [...edits].sort((a, b) => b[0] - a[0])) {
    fixed = fixed.slice(0, start) + line.after + fixed.slice(end);
  }
  const diff = [...edits].sort((a, b) => a[0] - b[0]).map(([, e]) => e.line);
  return { fixed, diff, manual };
}
