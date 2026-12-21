// @vitest-environment node
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import { expect, test } from 'vitest';
import { PEER_HEADER, installPeerStamp, readStampedPeer, stampPeerAddress } from './peer';

test('stampPeerAddress overwrites a client header with the socket address', () => {
  const req = {
    headers: { [PEER_HEADER]: '203.0.113.9' },
    socket: { remoteAddress: '198.51.100.14' },
  };
  stampPeerAddress(req);
  expect(readStampedPeer(req.headers[PEER_HEADER])).toBe('198.51.100.14');
  expect(readStampedPeer(req.headers[PEER_HEADER].replace('198.51.100.14', '192.0.2.1'))).toBeUndefined();
});

test('stampPeerAddress drops a client header when the socket has no address', () => {
  const req = {
    headers: { [PEER_HEADER]: '203.0.113.9' },
    socket: { remoteAddress: undefined },
  };
  stampPeerAddress(req);
  expect(req.headers[PEER_HEADER]).toBeUndefined();
});

test('installPeerStamp overwrites a client x-texau-peer on the live socket', async () => {
  installPeerStamp();
  const seen: string[] = [];
  const server = http.createServer((req, res) => {
    seen.push(String(readStampedPeer(String(req.headers[PEER_HEADER]))));
    res.end('ok');
  });
  await new Promise<void>((resolve) => {
    server.listen(0, '127.0.0.1', () => resolve());
  });
  const port = (server.address() as AddressInfo).port;
  try {
    await fetch(`http://127.0.0.1:${port}/`, {
      headers: { 'x-texau-peer': '203.0.113.9' },
    });
  } finally {
    await new Promise<void>((resolve, reject) => {
      server.close((err) => (err ? reject(err) : resolve()));
    });
  }
  expect(seen).toEqual(['127.0.0.1']);
});
