// Copied from compose-city/src/lib: kagectl's scan and fix, in the browser.
// TypeScript port of kage's compose parser (../kage/internal/scan/compose.go). Same inputs, same
// results. It never reads .env, judges a variable only by what the file says, and never keeps the value of an environment variable.
import { parseAllDocuments, isMap, isScalar, isSeq, type Document } from 'yaml';
import { classify } from './ip';
import { switchValues } from './rules';
import type { EnvVar, Exposure, Mount, Port, Service } from './types';

export const MAX_COMPOSE_BYTES = 1 << 20;
const MAX_PORTS_PER_ENTRY = 1024;
const MAX_PORTS_PER_FILE = 4096;

const ENV_KEY = /^[A-Za-z_][A-Za-z0-9_.-]*$/;
const PLAIN_REF = /^\$[A-Za-z_][A-Za-z0-9_]*$/;
const BRACED_REF = /^\$\{[A-Za-z_][A-Za-z0-9_]*(:?[-+?])?(.*)\}$/s;

/** A variable that can only stand for a number: no default, a numeric default, or an error message. */
const NUMBER_REF = /\$(?:\{[A-Za-z_][A-Za-z0-9_]*(?::?-([0-9]+)|:?\?[^}]*)?\}|[A-Za-z_][A-Za-z0-9_]*)/g;

export interface ParseResult {
  services: Service[];
  error?: string;
}

type Obj = Record<string, unknown>;
const isObj = (v: unknown): v is Obj => typeof v === 'object' && v !== null && !Array.isArray(v);

/** Go's str(): strings as they are, numbers and booleans printed, anything else empty. */
function str(v: unknown): string {
  if (typeof v === 'string') return v;
  if (typeof v === 'number' || typeof v === 'boolean') return String(v);
  return '';
}

const isTrue = (v: unknown) => ['true', 'yes', 'on'].includes(str(v).toLowerCase());

/** ${VAR:-secret} carries a real default, so it is a value, not a reference. */
function isReference(s: string): boolean {
  if (PLAIN_REF.test(s)) return true;
  const m = BRACED_REF.exec(s);
  if (!m) return false;
  return !(m[1]?.endsWith('-') ?? false) || m[2] === '';
}

/** "256m", "1G" or bytes. 0 and -1 mean no limit; anything unreadable still counts as a limit. */
function parseBytes(v: unknown): number {
  let s = str(v).trim().toLowerCase();
  if (s === '') return 0;
  if (s.endsWith('b')) s = s.slice(0, -1);
  let mult = 1;
  const last = s.at(-1);
  if (last === 'k' || last === 'm' || last === 'g') {
    mult = last === 'k' ? 1 << 10 : last === 'm' ? 1 << 20 : 1 << 30;
    s = s.slice(0, -1);
  }
  if (!/^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/.test(s)) return 1;
  const n = Number(s);
  return n <= 0 ? 0 : Math.trunc(n * mult);
}

function envVar(key: string, value: unknown, present: boolean): EnvVar {
  const s = str(value);
  return { key, hasValue: present && s !== '', reference: isReference(s), switch: switchValues.includes(s.trim().toLowerCase()) };
}

/** The variables it understood, and a note per entry it did not. The note never carries the entry's text. */
function parseEnv(v: unknown): { env: EnvVar[]; odd: string[] } {
  const env: EnvVar[] = [];
  const odd: string[] = [];
  if (Array.isArray(v)) {
    v.forEach((item, i) => {
      const s = str(item);
      const cut = s.indexOf('=');
      const key = cut < 0 ? s : s.slice(0, cut);
      if (!ENV_KEY.test(key)) return void odd.push(`environment entry ${i + 1}`);
      env.push(envVar(key, cut < 0 ? '' : s.slice(cut + 1), cut >= 0));
    });
  } else if (isObj(v)) {
    Object.keys(v)
      .sort()
      .forEach((k, i) => {
        if (!ENV_KEY.test(k)) return void odd.push(`environment entry ${i + 1}`);
        env.push(envVar(k, v[k], v[k] !== null && v[k] !== undefined));
      });
  }
  return { env, odd };
}

function parseMounts(v: unknown): Mount[] {
  if (!Array.isArray(v)) return [];
  const out: Mount[] = [];
  for (const item of v) {
    if (typeof item === 'string') {
      const parts = item.split(':');
      if (parts.length < 2) continue; // anonymous volume
      out.push({ source: parts[0], target: parts[1], readOnly: parts.length > 2 && parts[2].includes('ro') });
    } else if (isObj(item)) {
      out.push({ source: str(item.source), target: str(item.target), readOnly: item.read_only === true });
    }
  }
  return out;
}

function dig(o: unknown, ...keys: string[]): unknown {
  let cur = o;
  for (const k of keys) {
    if (!isObj(cur)) return undefined;
    cur = cur[k];
  }
  return cur;
}

function parseRange(s: string): [number, number] {
  const cut = s.indexOf('-');
  const [a, b] = cut < 0 ? [s, undefined] : [s.slice(0, cut), s.slice(cut + 1)];
  const num = (x: string) => {
    if (!/^[+-]?\d+$/.test(x)) throw new Error(`port "${s}" is not a number`);
    return Number(x);
  };
  const first = num(a);
  const last = b === undefined ? first : num(b);
  if (first < 1 || last > 65535 || last < first) throw new Error(`port "${s}" is out of range`);
  return [first, last];
}

function exposureOf(ip: string): Exposure {
  if (ip === '') return 'all';
  const kind = classify(ip);
  if (kind === null) throw new Error(`host address "${ip}" is not an IP`);
  return kind === 'unspecified' ? 'all' : kind === 'loopback' ? 'loopback' : 'specific';
}

function buildPorts(ip: string, host: string, container: string, proto: string): Port[] {
  const exposure = exposureOf(ip);
  const [cFirst, cLast] = parseRange(container);
  if (cLast - cFirst >= MAX_PORTS_PER_ENTRY) throw new Error(`port range ${container} is larger than ${MAX_PORTS_PER_ENTRY} ports`);
  const port = (hostPort: number, containerPort: number): Port => ({ hostIP: ip, hostPort, containerPort, proto, exposure });
  if (host === '') {
    return Array.from({ length: cLast - cFirst + 1 }, (_, i) => port(0, cFirst + i));
  }
  const [hFirst, hLast] = parseRange(host);
  if (hLast - hFirst >= MAX_PORTS_PER_ENTRY) throw new Error(`port range ${host} is larger than ${MAX_PORTS_PER_ENTRY} ports`);
  if (cLast === cFirst) return Array.from({ length: hLast - hFirst + 1 }, (_, i) => port(hFirst + i, cFirst));
  if (hLast - hFirst !== cLast - cFirst) throw new Error(`port ranges ${host} and ${container} differ in length`);
  return Array.from({ length: cLast - cFirst + 1 }, (_, i) => port(hFirst + i, cFirst + i));
}

function parseShortPort(s: string): Port[] {
  return buildPorts(...splitShortPort(s));
}

/**
 * An entry whose variables only decide port numbers: Docker opens a port with no address to every
 * interface whatever the number is. null means the address or the container port is unknown.
 */
function variablePorts(v: unknown): Port[] | null {
  const mark = (s: string) => s.replace(NUMBER_REF, 'var$1'); // "${X:-8080}" becomes "var8080"
  try {
    let parts: [string, string, string, string];
    if (typeof v === 'string') parts = splitShortPort(mark(v));
    else if (isObj(v)) parts = [str(v.host_ip), mark(str(v.published)), mark(str(v.target)), str(v.protocol) || 'tcp'];
    else return null;
    let [ip, host, container, proto] = parts;
    if (!host.startsWith('var') && !container.startsWith('var')) return null;
    host = host.replace(/^var/, '');
    container = container.replace(/^var/, '');
    return buildPorts(ip, host, container, proto);
  } catch {
    return null;
  }
}

function splitShortPort(s: string): [string, string, string, string] {
  const slash = s.indexOf('/');
  let spec = slash < 0 ? s : s.slice(0, slash);
  const proto = slash < 0 ? 'tcp' : s.slice(slash + 1);
  let ip = '';
  if (spec.startsWith('[')) {
    const end = spec.indexOf(']');
    if (end < 0 || !spec.slice(end + 1).startsWith(':')) throw new Error(`port "${s}": bad IPv6 address`);
    ip = spec.slice(1, end);
    spec = spec.slice(end + 2);
  }
  const parts = spec.split(':');
  if (parts.length === 1) return [ip, '', parts[0], proto];
  if (parts.length === 2) return [ip, parts[0], parts[1], proto];
  if (parts.length === 3 && ip === '') return [parts[0], parts[1], parts[2], proto];
  throw new Error(`port "${s}": too many parts`);
}

/** One entry of `ports:` in short or long syntax. Ranges expand to one Port each. */
export function parsePort(v: unknown): Port[] {
  if (typeof v === 'number' && Number.isInteger(v)) return buildPorts('', '', String(v), 'tcp');
  if (typeof v === 'string') return parseShortPort(v);
  if (isObj(v)) {
    if (v.target === undefined || v.target === null) throw new Error('port needs a target');
    return buildPorts(str(v.host_ip), str(v.published), str(v.target), str(v.protocol) || 'tcp');
  }
  throw new Error(`port ${JSON.stringify(v)}: unsupported form`);
}

/** Source ranges of each short-syntax port scalar, per service, in list order. */
function portRanges(doc: Document.Parsed): Map<string, ([number, number] | undefined)[]> {
  const out = new Map<string, ([number, number] | undefined)[]>();
  const services = doc.get('services', true);
  if (!isMap(services)) return out;
  for (const pair of services.items) {
    const name = isScalar(pair.key) ? String(pair.key.value) : '';
    const def = pair.value;
    if (!isMap(def)) continue;
    const ports = def.get('ports', true);
    if (!isSeq(ports)) continue;
    out.set(name, ports.items.map((n) => (isScalar(n) && (typeof n.value === 'string' || typeof n.value === 'number') && n.range ? [n.range[0], n.range[1]] : undefined)));
  }
  return out;
}

export function parseCompose(text: string): ParseResult {
  // Bytes, not characters, like kage. A cheap length check first spares encoding a huge paste.
  if (text.length > MAX_COMPOSE_BYTES || new TextEncoder().encode(text).length > MAX_COMPOSE_BYTES) {
    return { services: [], error: `larger than ${MAX_COMPOSE_BYTES} bytes` };
  }
  // Like yaml.v3: the first document only, and merge keys (<<: *anchor) applied.
  const docs = parseAllDocuments(text, { uniqueKeys: true, prettyErrors: false, merge: true });
  const doc = (Array.isArray(docs) ? docs[0] : undefined) as Document.Parsed | undefined;
  if (!doc) return { services: [], error: 'no services found' };
  if (doc.errors.length) {
    // Never pass the parser's message on: it quotes the file, and the file may be a secret.
    const line = doc.errors[0].linePos?.[0]?.line;
    return { services: [], error: line ? `not valid YAML (line ${line})` : 'not valid YAML' };
  }
  let root: unknown;
  try {
    root = doc.toJS({ maxAliasCount: 1000 });
  } catch {
    return { services: [], error: 'too many aliases to expand safely' };
  }
  if (root !== null && root !== undefined && !isObj(root)) {
    return { services: [], error: 'not a compose file: the top level must be a mapping with services' };
  }
  const raw = isObj(root) ? root.services : undefined;
  if (!isObj(raw) || Object.keys(raw).length === 0) return { services: [], error: 'no services found' };

  const ranges = portRanges(doc);
  const out: Service[] = [];
  let totalPorts = 0;
  for (const name of Object.keys(raw).sort()) {
    const def = raw[name];
    if (!isObj(def)) return { services: [], error: `service ${name} is not a mapping` };
    const { env, odd } = parseEnv(def.environment);
    const svc: Service = {
      name,
      source: 'compose',
      image: str(def.image),
      build: def.build !== undefined && def.build !== null,
      privileged: isTrue(def.privileged),
      networkMode: str(def.network_mode),
      restartPolicy: str(def.restart),
      memoryLimit: parseBytes(def.mem_limit),
      env,
      unparsed: odd,
      mounts: parseMounts(def.volumes),
      ports: [],
      hasHealthcheck: false,
    };
    if (svc.memoryLimit === 0) svc.memoryLimit = parseBytes(dig(def, 'deploy', 'resources', 'limits', 'memory'));
    const hc = def.healthcheck;
    if (isObj(hc) && !isTrue(hc.disable)) {
      const test = Array.isArray(hc.test) ? hc.test : [];
      svc.hasHealthcheck = test.length === 0 || str(test[0]) !== 'NONE';
    }
    const entries = Array.isArray(def.ports) ? def.ports : [];
    const nameRanges = ranges.get(name) ?? [];
    for (const [i, entry] of entries.entries()) {
      let parsed: Port[];
      let assumed = false;
      try {
        parsed = parsePort(entry);
      } catch (e) {
        const printed = typeof entry === 'string' ? entry : JSON.stringify(entry);
        if (!printed.includes('$')) return { services: [], error: `service ${name}: ${(e as Error).message}` };
        const read = variablePorts(entry);
        if (!read) {
          svc.unparsed.push(printed); // who can reach it depends on the variable: reported, not guessed
          continue;
        }
        parsed = read;
        assumed = true; // no source range: the fix leaves it for a person
      }
      const range = nameRanges[i];
      if (!assumed && (typeof entry === 'string' || typeof entry === 'number') && range) for (const p of parsed) Object.assign(p, { raw: String(entry), range });
      svc.ports.push(...parsed);
      totalPorts += parsed.length;
      if (totalPorts > MAX_PORTS_PER_FILE) return { services: [], error: `more than ${MAX_PORTS_PER_FILE} published ports` };
    }
    out.push(svc);
  }
  return { services: out };
}
