import { createHmac, randomBytes, timingSafeEqual } from 'node:crypto';
import http from 'node:http';
import process from 'node:process';

export const PEER_HEADER = 'x-texau-peer';

// Instrumentation and routes can be compiled into separate Next.js bundles.
const SECRET = Symbol.for('texau.peerStamp.secret');
const state = process as typeof process & { [SECRET]?: Buffer };
const secret = (state[SECRET] ??= randomBytes(32));

function peerTag(address: string): Buffer {
  return createHmac('sha256', secret).update(address).digest();
}

export function readStampedPeer(value: string | null): string | undefined {
  const match = /^([a-f0-9]{64}):([^,\s]+)$/.exec(value ?? '');
  const [, tag, address] = match ?? [];
  if (tag && address && timingSafeEqual(Buffer.from(tag, 'hex'), peerTag(address))) {
    return address;
  }
}

// Use the nearest proxy's forwarding headers only when the operator trusts it.
export function forwardedFor(
  request: Request,
  trustProxy: boolean
): string | undefined {
  if (trustProxy) {
    const forwarded =
      request.headers.get('x-forwarded-for')?.trim() ||
      request.headers.get('x-real-ip')?.trim();
    if (forwarded) {
      return forwarded;
    }
  }
  return readStampedPeer(request.headers.get(PEER_HEADER));
}

type Stampable = {
  headers: Record<string, string | string[] | undefined>;
  socket?: { remoteAddress?: string | null };
};

export function stampPeerAddress(req: Stampable): void {
  const addr = req.socket?.remoteAddress;
  if (typeof addr === 'string' && addr.length > 0) {
    req.headers[PEER_HEADER] = `${peerTag(addr).toString('hex')}:${addr}`;
    return;
  }
  delete req.headers[PEER_HEADER];
}

const INSTALLED = Symbol.for('texau.peerStamp');

type MarkedServer = typeof http.Server.prototype & { [INSTALLED]?: true };

// https.Server inherits this emit, so one patch covers both.
export function installPeerStamp(): void {
  const proto = http.Server.prototype as MarkedServer;
  if (proto[INSTALLED]) {
    return;
  }
  const emit = proto.emit;
  proto.emit = function (
    this: http.Server,
    event: string | symbol,
    ...args: unknown[]
  ): boolean {
    if (event === 'request') {
      const req = args[0];
      if (req && typeof req === 'object' && 'headers' in req) {
        stampPeerAddress(req as Stampable);
      }
    }
    return Reflect.apply(emit, this, [event, ...args]) as boolean;
  } as typeof emit;
  proto[INSTALLED] = true;
}
