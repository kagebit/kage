// Copied from compose-city/src/lib: kagectl's scan and fix, in the browser.
// TypeScript port of kage's rules engine (../kage/internal/rules/rules.go). The data comes from
import { parse } from 'yaml';
// The file the scanner itself reads.
import raw from '../../../rules/rules.yaml?raw';
const data = parse(raw);
import type { Finding, Port, Service, Source } from './types';

interface Params {
  exposure?: string[];
  ports?: number[];
  paths?: string[];
  exclude_rule?: string;
  web_ports?: number[];
  key_patterns?: string[];
  ignore_suffixes?: string[];
  ignore_values?: string[];
  tags?: string[];
  missing_tag_counts?: boolean;
  accepted?: string[];
}
type Text = { en: string; es: string };
export interface Rule {
  id: string;
  check: string;
  severity: string;
  applies_to: string[];
  params?: Params;
  title: Text;
  why: Text;
  fix: Text;
  autofix: string;
}
export interface RuleSet {
  severities: Record<string, number>;
  scoring: { start: number; once_per_rule?: string[]; grades: Record<string, number> };
  rules: Rule[];
}
export type Lang = 'en' | 'es';

export const defaultRules = data as unknown as RuleSet;

/** R6 ignore_values (settings, not secrets), trimmed and lower-cased for compose.ts. Same as kage's SwitchValues. */
export const switchValues = (defaultRules.rules.find((r) => r.check === 'plaintext_secret')?.params?.ignore_values ?? []).map((v) =>
  v.trim().toLowerCase(),
);

type Partial = Pick<Finding, 'port' | 'vars'>;
type Check = (set: RuleSet, r: Rule, svc: Service) => Partial[];

const portVars = (p: Port) => ({ host_port: String(p.hostPort || p.containerPort), container_port: String(p.containerPort) });

const isDBPort = (r: Rule, p: Port) =>
  (r.params?.exposure ?? []).includes(p.exposure) &&
  ((r.params?.ports ?? []).includes(p.containerPort) || (r.params?.ports ?? []).includes(p.hostPort));

const when = (cond: boolean): Partial[] => (cond ? [{ vars: {} }] : []);

/** path.Clean for absolute POSIX paths. */
function clean(p: string): string {
  const out: string[] = [];
  for (const part of p.split('/')) {
    if (part === '' || part === '.') continue;
    if (part === '..') out.pop();
    else out.push(part);
  }
  return '/' + out.join('/');
}

const checks: Record<string, Check> = {
  db_port_published: (_, r, svc) => svc.ports.filter((p) => isDBPort(r, p)).map((p) => ({ port: p, vars: portVars(p) })),
  port_published: (set, r, svc) => {
    const excluded = set.rules.find((x) => x.id === r.params?.exclude_rule);
    return svc.ports
      .filter(
        (p) =>
          (r.params?.exposure ?? []).includes(p.exposure) &&
          !(excluded && isDBPort(excluded, p)) &&
          !(p.hostPort !== 0 && (r.params?.web_ports ?? []).includes(p.hostPort)),
      )
      .map((p) => ({ port: p, vars: portVars(p) }));
  },
  docker_socket_mounted: (_, r, svc) => {
    for (const m of svc.mounts) {
      if (m.source.includes('docker.sock')) return [{ vars: {} }];
      if (!m.source.startsWith('/')) continue; // a named volume or a relative path
      // Mounting a parent directory (/, /run, /var/run) hands over the socket too.
      const parent = clean(m.source).replace(/\/$/, '') + '/';
      if ((r.params?.paths ?? []).some((p) => p.startsWith(parent))) return [{ vars: {} }];
    }
    return [];
  },
  privileged: (_, __, svc) => when(svc.privileged),
  host_network: (_, __, svc) => when(svc.networkMode === 'host'),
  no_memory_limit: (_, __, svc) => when(svc.memoryLimit === 0),
  no_healthcheck: (_, __, svc) => when(!svc.hasHealthcheck),
  no_restart_policy: (_, r, svc) => when(!(r.params?.accepted ?? []).includes(svc.restartPolicy.split(':')[0])),
  plaintext_secret: (_, r, svc) =>
    svc.env
      .filter((e) => {
        const key = e.key.toUpperCase();
        return (
          e.hasValue &&
          !e.reference &&
          !e.switch &&
          (r.params?.key_patterns ?? []).some((k) => key.includes(k)) &&
          !(r.params?.ignore_suffixes ?? []).some((s) => key.endsWith(s))
        );
      })
      .map((e) => ({ vars: { key: e.key } })),
  image_tag_latest: (_, r, svc) => {
    if (svc.image === '' || /[@$]/.test(svc.image)) return []; // nothing to judge, a digest, or a variable
    const name = svc.image.slice(svc.image.lastIndexOf('/') + 1); // a colon before the last slash is a registry port
    const colon = name.indexOf(':');
    const tag = colon < 0 ? '' : name.slice(colon + 1);
    if ((colon < 0 && r.params?.missing_tag_counts) || (colon >= 0 && (r.params?.tags ?? []).includes(tag))) {
      const image = svc.image.endsWith(':' + tag) ? svc.image.slice(0, -(tag.length + 1)) : svc.image;
      return [{ vars: { image } }];
    }
    return [];
  },
};

const ruleNumber = (id: string) => Number(id.replace(/^R+/, '')) || 0;

/** Runs every applicable rule. Sorted by severity, then service, then rule number, like kage. */
export function evaluate(services: Service[], set: RuleSet = defaultRules): Finding[] {
  const out: Finding[] = [];
  for (const svc of services) {
    for (const r of set.rules) {
      if (!r.applies_to.includes(svc.source)) continue;
      for (const f of checks[r.check](set, r, svc)) {
        out.push({ ...f, ruleID: r.id, severity: r.severity, autofix: r.autofix, service: svc.name, source: svc.source as Source, allowed: false });
      }
    }
  }
  return out.sort(
    (a, b) =>
      set.severities[b.severity] - set.severities[a.severity] ||
      (a.service < b.service ? -1 : a.service > b.service ? 1 : 0) ||
      ruleNumber(a.ruleID) - ruleNumber(b.ruleID),
  );
}

export function score(findings: Finding[], set: RuleSet = defaultRules): { score: number; grade: string } {
  let total = set.scoring.start;
  const counted = new Set<string>();
  for (const f of findings) {
    if (f.allowed || counted.has(f.ruleID)) continue;
    if (set.scoring.once_per_rule?.includes(f.severity)) counted.add(f.ruleID);
    total -= set.severities[f.severity];
  }
  total = Math.max(total, 0);
  let grade = 'F';
  let best = -1;
  for (const [g, minimum] of Object.entries(set.scoring.grades)) {
    if (total >= minimum && minimum > best) [grade, best] = [g, minimum];
  }
  return { score: total, grade };
}

export function ruleText(id: string, field: 'title' | 'why' | 'fix', lang: Lang, vars: Record<string, string> = {}, set: RuleSet = defaultRules): string {
  const r = set.rules.find((x) => x.id === id);
  if (!r) return '';
  let text = r[field][lang] || r[field].en;
  for (const [k, v] of Object.entries(vars)) text = text.split(`{${k}}`).join(v);
  return text;
}
