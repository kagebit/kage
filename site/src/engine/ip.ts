// Copied from compose-city/src/lib: kagectl's scan and fix, in the browser.
// The part of Go's net/netip that kage relies on: parse an address and say whether it is
// unspecified (0.0.0.0, ::) or loopback (127.0.0.0/8, ::1, and ::ffff:127.x).

export type AddrKind = 'unspecified' | 'loopback' | 'other';

function parseV4(s: string): number[] | null {
  const parts = s.split('.');
  if (parts.length !== 4) return null;
  const out: number[] = [];
  for (const p of parts) {
    // netip rejects leading zeros ("01") and anything that is not 0-255.
    if (!/^(0|[1-9]\d{0,2})$/.test(p)) return null;
    const n = Number(p);
    if (n > 255) return null;
    out.push(n);
  }
  return out;
}

/** Returns the 16 bytes of an IPv6 address, or null. Accepts a zone (%eth0) and an embedded IPv4 tail. */
function parseV6(s: string): number[] | null {
  const zone = s.indexOf('%');
  if (zone >= 0) {
    if (zone === s.length - 1) return null;
    s = s.slice(0, zone);
  }
  let tail: number[] = [];
  const lastColon = s.lastIndexOf(':');
  if (s.slice(lastColon + 1).includes('.')) {
    const v4 = parseV4(s.slice(lastColon + 1));
    if (!v4) return null;
    tail = v4;
    s = s.slice(0, lastColon + 1) + '0:0'; // placeholder groups, replaced below
  }
  const halves = s.split('::');
  if (halves.length > 2) return null;
  const group = (h: string) => (h === '' ? [] : h.split(':'));
  const head = group(halves[0]);
  const rest = halves.length === 2 ? group(halves[1]) : [];
  const total = head.length + rest.length;
  if (halves.length === 1 ? total !== 8 : total > 7) return null;
  const groups = [...head, ...Array(8 - total).fill('0'), ...rest];
  const bytes: number[] = [];
  for (const g of groups) {
    if (!/^[0-9a-fA-F]{1,4}$/.test(g)) return null;
    const n = parseInt(g, 16);
    bytes.push(n >> 8, n & 0xff);
  }
  if (tail.length) bytes.splice(12, 4, ...tail);
  return bytes;
}

/** null when the string is not an IP address, like netip.ParseAddr returning an error. */
export function classify(ip: string): AddrKind | null {
  const v4 = parseV4(ip);
  if (v4) {
    if (v4.every((b) => b === 0)) return 'unspecified';
    return v4[0] === 127 ? 'loopback' : 'other';
  }
  if (!ip.includes(':')) return null;
  const v6 = parseV6(ip);
  if (!v6) return null;
  if (v6.every((b) => b === 0)) return 'unspecified';
  if (v6.slice(0, 15).every((b) => b === 0) && v6[15] === 1) return 'loopback';
  const mapped = v6.slice(0, 10).every((b) => b === 0) && v6[10] === 0xff && v6[11] === 0xff;
  if (mapped && v6[12] === 127) return 'loopback'; // IsLoopback unmaps 4-in-6
  return 'other';
}
