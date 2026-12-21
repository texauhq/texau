import http from 'node:http';
import https from 'node:https';
import { isIP, type LookupFunction } from 'node:net';
import type { Readable } from 'node:stream';
import {
  createBrotliDecompress,
  createGunzip,
  createInflate,
} from 'node:zlib';

export type ResolvedAddress = { address: string; family: number };

export type LookupAll = (hostname: string) => Promise<ResolvedAddress[]>;

const PRIVATE_MESSAGE =
  'Requests to private or internal addresses are not allowed';

function ipv4Disallowed(a: number, b: number, c: number): boolean {
  return (
    a === 0 || // "this" network
    a === 10 || // private
    a === 127 || // loopback
    (a === 100 && b >= 64 && b <= 127) || // CGNAT, Tailscale, Alibaba metadata
    (a === 169 && b === 254) || // link-local / cloud metadata
    (a === 172 && b >= 16 && b <= 31) || // private
    (a === 192 && b === 0 && c === 0) || // IETF protocol assignments
    (a === 192 && b === 168) || // private
    (a === 198 && (b === 18 || b === 19)) || // benchmarking
    a >= 224 // multicast and reserved
  );
}

function expandGroups(value: string, expected: number): number[] | null {
  const halves = value.split('::');
  if (halves.length > 2) {
    return null;
  }
  const parse = (part: string): number[] | null => {
    if (part === '') {
      return [];
    }
    const groups = part.split(':').map((group) => {
      if (!/^[0-9a-f]{1,4}$/.test(group)) {
        return Number.NaN;
      }
      return Number.parseInt(group, 16);
    });
    return groups.some(Number.isNaN) ? null : groups;
  };
  if (halves.length === 1) {
    const groups = parse(halves[0] ?? '');
    if (!groups || groups.length !== expected) {
      return null;
    }
    return groups;
  }
  const left = parse(halves[0] ?? '');
  const right = parse(halves[1] ?? '');
  if (!left || !right) {
    return null;
  }
  const missing = expected - left.length - right.length;
  if (missing < 0) {
    return null;
  }
  return [...left, ...Array<number>(missing).fill(0), ...right];
}

function expandIpv6(ip: string): number[] | null {
  const lower = ip.toLowerCase().split('%')[0] ?? '';
  if (lower.includes('.')) {
    const lastColon = lower.lastIndexOf(':');
    const v4 = lower.slice(lastColon + 1);
    if (isIP(v4) !== 4) {
      return null;
    }
    const octets = v4.split('.').map(Number);
    const hi = ((octets[0] ?? 0) << 8) | (octets[1] ?? 0);
    const lo = ((octets[2] ?? 0) << 8) | (octets[3] ?? 0);
    const head = expandGroups(lower.slice(0, lastColon), 6);
    return head ? [...head, hi, lo] : null;
  }
  return expandGroups(lower, 8);
}

function embeddedIpv4Disallowed(groups: number[], start: number): boolean {
  const hi = groups[start] ?? 0;
  const lo = groups[start + 1] ?? 0;
  return ipv4Disallowed(hi >> 8, hi & 0xff, lo >> 8);
}

function ipv6Disallowed(ip: string): boolean {
  const groups = expandIpv6(ip);
  if (!groups || groups.length !== 8) {
    return true;
  }
  const allZero = groups.every((group) => group === 0);
  if (allZero || (groups[7] === 1 && groups.slice(0, 7).every((g) => g === 0))) {
    return true; // unspecified or loopback
  }
  const first = groups[0] ?? 0;
  if ((first & 0xffc0) === 0xfe80) {
    return true; // link-local
  }
  if ((first & 0xfe00) === 0xfc00) {
    return true; // unique local
  }
  if ((first & 0xff00) === 0xff00) {
    return true; // multicast
  }
  if ((first & 0xffc0) === 0xfec0) {
    return true; // deprecated site-local
  }
  if (first === 0x2001 && groups[1] === 0) {
    return true; // Teredo
  }
  if (first === 0x64 && groups[1] === 0xff9b) {
    return true; // 64:ff9b::/32, including both NAT64 prefixes
  }
  if (
    groups.slice(0, 4).every((group) => group === 0) &&
    groups[4] === 0xffff &&
    groups[5] === 0
  ) {
    return true; // SIIT
  }
  // IPv4-mapped (::ffff:0:0/96), including the hex form URL.hostname keeps.
  if (
    groups.slice(0, 5).every((group) => group === 0) &&
    groups[5] === 0xffff
  ) {
    return embeddedIpv4Disallowed(groups, 6);
  }
  // Deprecated IPv4-compatible addresses.
  if (groups.slice(0, 6).every((group) => group === 0)) {
    return embeddedIpv4Disallowed(groups, 6);
  }
  // 6to4 embeds an IPv4 address.
  if (first === 0x2002) {
    return embeddedIpv4Disallowed(groups, 1);
  }
  return false;
}

export function isDisallowedIp(ip: string): boolean {
  const bare = ip.startsWith('[') && ip.endsWith(']') ? ip.slice(1, -1) : ip;
  const version = isIP(bare);
  if (version === 4) {
    const octets = bare.split('.').map(Number);
    return ipv4Disallowed(octets[0] ?? 0, octets[1] ?? 0, octets[2] ?? 0);
  }
  if (version === 6) {
    return ipv6Disallowed(bare);
  }
  return true;
}

function literalAddress(hostname: string): string | null {
  const bare =
    hostname.startsWith('[') && hostname.endsWith(']')
      ? hostname.slice(1, -1)
      : hostname;
  return isIP(bare) ? bare : null;
}

export async function vettedAddresses(
  hostname: string,
  lookupAll: LookupAll
): Promise<ResolvedAddress[]> {
  if (hostname === 'localhost') {
    throw new Error('Requests to localhost are not allowed');
  }
  const literal = literalAddress(hostname);
  if (literal) {
    if (isDisallowedIp(literal)) {
      throw new Error(PRIVATE_MESSAGE);
    }
    return [{ address: literal, family: isIP(literal) }];
  }
  let records: ResolvedAddress[];
  try {
    records = await lookupAll(hostname);
  } catch {
    throw new Error('Could not resolve host');
  }
  if (records.length === 0 || records.some((record) => isDisallowedIp(record.address))) {
    throw new Error(PRIVATE_MESSAGE);
  }
  return records;
}

type LookupOptions = { all?: boolean; family?: number };
type LookupCallback = (
  err: NodeJS.ErrnoException | null,
  address?: string | ResolvedAddress[],
  family?: number
) => void;

// Returns only the addresses already vetted. Node must not resolve again.
export function pinnedLookup(records: ResolvedAddress[]) {
  return (
    _hostname: string,
    optionsOrCallback: LookupOptions | LookupCallback,
    maybeCallback?: LookupCallback
  ): void => {
    const options =
      typeof optionsOrCallback === 'function' ? {} : optionsOrCallback;
    const callback =
      typeof optionsOrCallback === 'function' ? optionsOrCallback : maybeCallback;
    if (!callback) {
      return;
    }
    const family = options.family;
    const matched =
      family === 4 || family === 6
        ? records.filter((record) => record.family === family)
        : records;
    const chosen = matched.length > 0 ? matched : [];
    if (chosen.length === 0) {
      const err = new Error('no vetted address') as NodeJS.ErrnoException;
      err.code = 'ENOTFOUND';
      callback(err);
      return;
    }
    if (options.all) {
      callback(
        null,
        chosen.map((record) => ({
          address: record.address,
          family: record.family,
        }))
      );
      return;
    }
    const first = chosen[0];
    if (!first) {
      const err = new Error('no vetted address') as NodeJS.ErrnoException;
      err.code = 'ENOTFOUND';
      callback(err);
      return;
    }
    callback(null, first.address, first.family);
  };
}

function decoderFor(encoding: string | undefined) {
  const enc = encoding?.split(',')[0]?.trim().toLowerCase();
  if (enc === 'gzip' || enc === 'x-gzip') {
    return createGunzip();
  }
  if (enc === 'deflate') {
    return createInflate();
  }
  if (enc === 'br') {
    return createBrotliDecompress();
  }
  return null;
}

export function readCapped(
  stream: Readable,
  maxBytes: number,
  encoding: string | undefined
): Promise<{ ok: true; text: string } | { ok: false; reason: 'too-large' }> {
  const decoder = decoderFor(encoding);
  const source = decoder ? stream.pipe(decoder) : stream;
  return new Promise((resolve) => {
    const chunks: Buffer[] = [];
    let received = 0;
    let settled = false;
    const finish = (
      result: { ok: true; text: string } | { ok: false; reason: 'too-large' }
    ) => {
      if (settled) {
        return;
      }
      settled = true;
      resolve(result);
    };
    source.on('data', (chunk: Buffer | string) => {
      const buf = typeof chunk === 'string' ? Buffer.from(chunk) : chunk;
      received += buf.length;
      if (received > maxBytes) {
        stream.destroy();
        decoder?.destroy();
        finish({ ok: false, reason: 'too-large' });
        return;
      }
      chunks.push(buf);
    });
    source.on('end', () => {
      finish({ ok: true, text: Buffer.concat(chunks).toString('utf8') });
    });
    source.on('error', () => {
      finish({ ok: false, reason: 'too-large' });
    });
  });
}

export type PinnedRequest = {
  url: string;
  method: string;
  headers: Record<string, string>;
  body?: string;
  records: ResolvedAddress[];
  timeoutMs: number;
  maxBytes: number;
};

export type PinnedResponse =
  | { ok: true; status: number; body: string; contentType: string }
  | { ok: false; reason: 'timeout' | 'too-large' | 'redirect' | 'network'; status?: number };

function requestHostname(hostname: string): string {
  if (hostname.startsWith('[') && hostname.endsWith(']')) {
    return hostname.slice(1, -1);
  }
  return hostname;
}

export function pinnedRequest(opts: PinnedRequest): Promise<PinnedResponse> {
  const parsed = new URL(opts.url);
  const hostname = requestHostname(parsed.hostname);
  const isHttps = parsed.protocol === 'https:';
  const lib = isHttps ? https : http;
  const port = parsed.port || (isHttps ? 443 : 80);
  const path = `${parsed.pathname}${parsed.search}`;
  return new Promise((resolve) => {
    let settled = false;
    let activeRes: http.IncomingMessage | null = null;
    let deadline: ReturnType<typeof setTimeout> | undefined;
    const finish = (result: PinnedResponse) => {
      if (settled) {
        return;
      }
      settled = true;
      if (deadline !== undefined) {
        clearTimeout(deadline);
      }
      resolve(result);
    };
    const req = lib.request(
      {
        hostname,
        port,
        path,
        method: opts.method,
        headers: opts.headers,
        lookup: pinnedLookup(opts.records) as unknown as LookupFunction,
        servername: isIP(hostname) ? undefined : hostname,
        timeout: opts.timeoutMs,
      },
      (res) => {
        activeRes = res;
        const status = res.statusCode ?? 0;
        if (status >= 300 && status < 400) {
          res.destroy();
          req.destroy();
          finish({ ok: false, reason: 'redirect', status });
          return;
        }
        const length = Number(res.headers['content-length'] || '0');
        if (length > opts.maxBytes) {
          res.destroy();
          req.destroy();
          finish({ ok: false, reason: 'too-large', status });
          return;
        }
        const encoding = Array.isArray(res.headers['content-encoding'])
          ? res.headers['content-encoding'][0]
          : res.headers['content-encoding'];
        readCapped(res, opts.maxBytes, encoding).then((read) => {
          if (!read.ok) {
            finish({ ok: false, reason: 'too-large', status });
            return;
          }
          const type = res.headers['content-type'];
          finish({
            ok: true,
            status,
            body: read.text,
            contentType: Array.isArray(type) ? (type[0] ?? '') : (type ?? ''),
          });
        });
      }
    );
    deadline = setTimeout(() => {
      finish({ ok: false, reason: 'timeout' });
      activeRes?.destroy();
      req.destroy();
    }, opts.timeoutMs);
    req.on('timeout', () => {
      finish({ ok: false, reason: 'timeout' });
      activeRes?.destroy();
      req.destroy();
    });
    req.on('error', () => {
      finish({ ok: false, reason: 'network' });
    });
    if (opts.body) {
      req.write(opts.body);
    }
    req.end();
  });
}
